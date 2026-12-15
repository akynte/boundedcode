// Package pi implements agent.Runtime with the Pi coding agent, run as a
// subprocess in RPC mode (`pi --mode rpc`).
//
// Pi speaks OpenAI-compatible chat completions, so the adapter hosts a small
// HTTP server in front of the inference gateway (server.go) and points Pi at
// it through a generated models.json inside the session's agent directory.
// Every model call therefore passes through the gateway — the same
// accounting, budget, compatibility-flag and reasoning-history choke point
// the other runtimes use — while Pi keeps its own tool loop, streaming and
// session files.
//
// Sessions persist under the task's PersistenceDir (<runtime>/pi-agent), so
// OpenRequest.SessionID resumes a previous conversation via Pi's --session.
package pi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/akynte/boundedcode/internal/agent"
	"github.com/akynte/boundedcode/internal/execbox"
	"github.com/akynte/boundedcode/internal/inference"
	"github.com/akynte/boundedcode/internal/sandbox"
	"github.com/akynte/boundedcode/internal/telemetry"
)

// Runtime opens Pi sessions.
type Runtime struct {
	Sandbox sandbox.Sandbox
	// Binary is the pi executable. Empty: "pi" from PATH.
	Binary string
	// NodeDir is prepended to the child's PATH so Pi's node shebang and its
	// bash tool find node even when the parent shell resolves node through a
	// version manager. Empty: inherit PATH.
	NodeDir string
	// Thinking sets Pi's reasoning level (off|minimal|low|medium|high|xhigh|
	// max). Empty keeps Pi's default.
	Thinking string
	// Gateway returns the LLM gateway for a task. Used when
	// OpenRequest.Gateway is nil.
	Gateway func(taskID string) *inference.Gateway
	// ReadyTimeout bounds the handshake with a freshly started Pi (default
	// 3m). InterruptGrace bounds how long a cancelled session gets to stop
	// after an abort before it is killed (default 30s).
	ReadyTimeout   time.Duration
	InterruptGrace time.Duration
	Log            *slog.Logger
}

var _ agent.Runtime = (*Runtime)(nil)

// Name implements agent.Runtime.
func (r *Runtime) Name() string { return "pi" }

// log is the runtime's logger, discarding when unset.
func (r *Runtime) log() *slog.Logger {
	if r == nil || r.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return r.Log
}

// Open starts a Pi session.
func (r *Runtime) Open(ctx context.Context, req agent.OpenRequest) (agent.Session, error) {
	for _, p := range []string{req.Workspace, req.PersistenceDir} {
		if !filepath.IsAbs(p) {
			return nil, fmt.Errorf("pi: workspace and persistence paths must be absolute: %q", p)
		}
	}
	// Resolve the containment. An execbox sandbox without a box is built
	// here: only Open knows the workspace, and the box confines the worker
	// to it. The worker's agent directory (under its persistence dir) is
	// writable and its install tree (~/.pi) readable; execbox exposes the
	// tool and cache directories itself.
	sb := r.Sandbox
	if sb == nil {
		sb = sandbox.None{}
	}
	if ex, ok := sb.(sandbox.Execbox); ok && ex.Box == nil {
		cfg := execbox.Config{
			Network:    execbox.NetProxy,
			AllowHosts: ex.AllowHosts,
			Registries: ex.Registries,
			ReadPaths:  append([]string{}, ex.ReadPaths...),
			WritePaths: append([]string{}, ex.WritePaths...),
		}
		if home, err := os.UserHomeDir(); err == nil {
			if pi := filepath.Join(home, ".pi"); isDir(pi) {
				cfg.ReadPaths = append(cfg.ReadPaths, pi)
			}
		}
		if tc := req.Toolchain; tc.GoModCache != "" {
			cfg.ReadPaths = append(cfg.ReadPaths, tc.GoModCache)
		}
		cfg.WritePaths = append(cfg.WritePaths, req.PersistenceDir)
		sb = sandbox.Execbox{Box: execbox.New(req.Workspace, cfg)}
	}
	gw := req.Gateway
	if gw == nil && r.Gateway != nil {
		gw = r.Gateway(req.TaskID)
	}
	if gw == nil {
		return nil, errors.New("pi: no inference gateway (set OpenRequest.Gateway or Runtime.Gateway)")
	}
	// The agent directory lives under the task's persistence dir: Pi's
	// sessions persist with the task, and resume reopens them via --session.
	agentDir := filepath.Join(req.PersistenceDir, "pi-agent")
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		return nil, fmt.Errorf("pi: agent dir: %w", err)
	}
	// The gateway server: host execution listens on a free localhost port;
	// an isolated sandbox listens on a Unix socket that its bridge exposes
	// on TunnelPort inside the sandbox's network namespace, and Pi is
	// pointed at the bridge's port.
	// The gateway socket is a per-run transport between the host gateway and
	// the sandbox bridge. bind(2) limits sun_path to ~107 bytes, but a task's
	// workdir can be deep, so the socket cannot live under agentDir. A short
	// temp dir keeps the path well inside the limit; the tunnel rw-binds its
	// own directory, so the bridge still reaches it.
	sockDir, sockErr := os.MkdirTemp("", "bcgw")
	if sockErr != nil {
		return nil, fmt.Errorf("pi: gateway socket dir: %w", sockErr)
	}
	sock := filepath.Join(sockDir, "gw.sock")
	var srv *gatewayServer
	var serveErr error
	if sb.Isolated() {
		srv, serveErr = serveGatewayUnix(gw, sock, TunnelPort)
	} else {
		srv, serveErr = serveGateway(gw)
	}
	if serveErr != nil {
		return nil, fmt.Errorf("pi: gateway server: %w", serveErr)
	}
	if err := writeModels(agentDir, srv.BaseURL(), gw.Model, req); err != nil {
		srv.Close()
		return nil, fmt.Errorf("pi: models.json: %w", err)
	}

	// Identity mounts, exactly as the OpenHands adapter does them: host
	// paths appear unchanged inside the sandbox.
	mounts := []sandbox.Mount{
		{Host: req.Workspace, Target: req.Workspace, ReadOnly: req.Readonly},
		{Host: req.PersistenceDir, Target: req.PersistenceDir},
	}
	for _, d := range req.GitCommonDirs {
		mounts = append(mounts, sandbox.Mount{Host: d, Target: d, ReadOnly: true})
	}
	for _, d := range req.GitAdminDirs {
		mounts = append(mounts, sandbox.Mount{Host: d, Target: d})
	}
	var scratch []string
	var masks []string
	env := map[string]string{"PATH": childPATH(r.NodeDir)}
	// A task environment's venv, mounted from the checkout by the
	// orchestrator's DependencyMounts; its bin goes first so the agent's
	// python3 and pip resolve into it.
	for _, dm := range req.DependencyMounts {
		if filepath.Base(dm.Target) == ".venv" {
			env["PATH"] = filepath.Join(dm.Target, "bin") + string(os.PathListSeparator) + env["PATH"]
		}
	}
	if sb.Isolated() {
		for _, dm := range req.DependencyMounts {
			mounts = append(mounts, sandbox.Mount{Host: dm.Host, Target: dm.Target, ReadOnly: true})
		}
		scratch = req.DependencyScratch
		mounts = append(mounts, toolchainMounts(req.Toolchain, env)...)
		pkgMounts, err := req.Toolchain.Packages.Apply(req.Toolchain.Work, env)
		if err != nil {
			srv.Close()
			return nil, fmt.Errorf("pi: package caches: %w", err)
		}
		mounts = append(mounts, pkgMounts...)
		if err := req.Toolchain.Packages.PrepareGradleWrapper(req.Workspace, req.Toolchain.Work); err != nil {
			srv.Close()
			return nil, fmt.Errorf("pi: gradle wrapper: %w", err)
		}
	}
	for _, m := range req.Masks {
		masks = append(masks, filepath.Join(req.Workspace, m))
	}
	if !sb.Isolated() && len(masks) > 0 {
		r.log().Warn("sandbox is not isolated: secret path masks cannot be enforced", "masks", len(masks))
	}

	spec := sandbox.Spec{
		Argv:        r.argv(req, agentDir, gw.Model),
		Workdir:     req.Workspace,
		Mounts:      mounts,
		Scratch:     scratch,
		Masks:       masks,
		Interactive: true, // the RPC protocol keeps stdin open
		Env:         env,
		Name:        "bc-" + req.TaskID,
	}
	r.log().Debug("pi sandbox spec", "sandbox", sb.Name(), "isolated", sb.Isolated(),
		"readonly", req.Readonly, "mounts", len(mounts), "masks", len(masks))
	if sb.Isolated() {
		// The bridge exposes the gateway socket inside the sandbox; every
		// proxy decision is logged for audit.
		spec.Tunnel = &sandbox.Tunnel{Socket: sock, Port: TunnelPort}
		spec.OnNet = func(ev execbox.NetEvent) {
			r.log().Debug("sandbox network", "host", ev.Host, "port", ev.Port, "allowed", ev.Allowed, "reason", ev.Reason)
		}
	}
	remove := func() { _ = os.RemoveAll(sockDir) }
	if rm, ok := sb.(containerRemover); ok {
		// A container left by a crashed run holds the name and would make
		// `run --name` fail, blocking resume.
		if err := rm.Remove(ctx, spec.Name); err != nil {
			r.log().Warn("removing stale Pi container", "name", spec.Name, "err", err)
		}
		remove = func() {
			_ = rm.Remove(context.Background(), spec.Name)
			_ = os.RemoveAll(sockDir)
		}
	}
	procCtx, cancel := context.WithCancel(context.Background())
	cmd, err := sb.Command(procCtx, spec)
	if err != nil {
		cancel()
		srv.Close()
		return nil, fmt.Errorf("start pi: %w", err)
	}
	r.log().Debug("pi sandbox command", "args", cmd.Args)
	logPath := adapterLogPath(req)
	logf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		cancel()
		srv.Close()
		return nil, fmt.Errorf("pi: log: %w", err)
	}
	fmt.Fprintf(logf, "\n=== %s pi adapter start (sandbox=%s) ===\n", time.Now().UTC().Format(time.RFC3339), sb.Name())
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		srv.Close()
		logf.Close()
		return nil, fmt.Errorf("start pi: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		srv.Close()
		logf.Close()
		return nil, fmt.Errorf("start pi: %w", err)
	}
	// The worker's stderr (bwrap's mount errors, pi's diagnostics) lands in
	// the redacted adapter.log: without this it goes to /dev/null and a
	// failing worker is a silent exit.
	stderrW := &redactWriter{w: logf}
	cmd.Stderr = stderrW
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		srv.Close()
		logf.Close()
		if c, ok := sb.(sandbox.Checker); ok && errors.Is(err, exec.ErrNotFound) {
			if cerr := c.Check(ctx); cerr != nil {
				return nil, &startupError{msg: "start pi: " + cerr.Error(), err: err}
			}
		}
		return nil, fmt.Errorf("start pi: %w", err)
	}
	grace := r.InterruptGrace
	if grace == 0 {
		grace = 30 * time.Second
	}
	s := &session{
		id: "", resumed: req.SessionID != "",
		cmd: cmd, stdin: stdin, logf: logf,
		stderr:  stderrW,
		srv:     srv,
		cancel:  cancel,
		remove:  remove,
		grace:   grace,
		onEvent: req.OnEvent,
		pending: map[string]chan map[string]any{},
		exited:  make(chan struct{}),
		logPath: logPath,
		logger:  r.log(),
	}
	go s.readLoop(stdout)
	go func() {
		s.waitErr = cmd.Wait()
		close(s.exited)
	}()

	// Handshake: get_state proves the RPC loop is live and yields the
	// session id the orchestrator persists for resume.
	data, err := s.request(map[string]any{"id": "handshake", "type": "get_state"}, ctx)
	if err != nil {
		_ = s.Close()
		return nil, r.readyError(ctx, err, req, logPath)
	}
	if sid, _ := data["sessionId"].(string); sid != "" {
		s.id = sid
	}
	r.log().Debug("pi session ready", "session_id", s.id, "model", gw.Model)
	return s, nil
}

// argv builds the Pi command line. Context files (AGENTS.md &c.) stay on:
// real task repositories benefit from them; skills and extensions are off
// for a hermetic run, as in the comparative benchmark.
func (r *Runtime) argv(req agent.OpenRequest, agentDir, modelID string) []string {
	bin := r.Binary
	if bin == "" {
		bin = "pi"
	}
	argv := []string{bin, "--mode", "rpc", "--agent-dir", agentDir,
		"--provider", ProviderID, "--model", modelID,
		"--no-skills", "--no-extensions"}
	if r.Thinking != "" {
		argv = append(argv, "--thinking", r.Thinking)
	}
	if req.SessionID != "" {
		argv = append(argv, "--session", req.SessionID)
	}
	return argv
}

// childPATH is the PATH the Pi child process gets, optionally with NodeDir
// prepended.
func childPATH(nodeDir string) string {
	path := os.Getenv("PATH")
	if nodeDir != "" {
		return nodeDir + string(os.PathListSeparator) + path
	}
	return path
}

// isDir reports whether path is an existing directory.
func isDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// writeModels generates the models.json that points Pi at the gateway
// server. The model is declared a reasoning model: the Qwen4 family reasons
// natively and the gateway keeps its reasoning per task.
func writeModels(agentDir, baseURL, modelID string, req agent.OpenRequest) error {
	model := map[string]any{"id": modelID, "name": modelID, "reasoning": true}
	if req.MaxInputTokens > 0 {
		model["contextWindow"] = req.MaxInputTokens
	}
	if req.MaxOutputTokens > 0 {
		model["maxTokens"] = req.MaxOutputTokens
	}
	doc := map[string]any{"providers": map[string]any{ProviderID: map[string]any{
		"name":    "BoundedCode gateway",
		"baseUrl": baseURL,
		// The server ignores the key; Pi's provider client requires one.
		"apiKey": "bc-gateway",
		"api":    "openai-completions",
		"models": []any{model},
	}}}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(agentDir, "models.json"), b, 0o600)
}

// adapterLogPath is where a session's Pi diagnostics are written: one file
// per task, beside the task's persistence directory (same convention as the
// OpenHands adapter).
func adapterLogPath(req agent.OpenRequest) string {
	return filepath.Join(filepath.Dir(req.PersistenceDir), "adapter.log")
}

// containerRemover is implemented by sandboxes whose named containers can
// outlive the engine CLI (sandbox.Container).
type containerRemover interface {
	Remove(ctx context.Context, name string) error
}

// session is one open Pi conversation.
type session struct {
	id      string
	resumed bool

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	logf   *os.File
	stderr *redactWriter
	srv    *gatewayServer
	cancel context.CancelFunc
	remove func()
	grace  time.Duration

	onEvent func(agent.Event)
	logger  *slog.Logger

	mu      sync.Mutex
	pending map[string]chan map[string]any
	settled chan settleSignal

	eventsTotal int
	eventsNew   int
	evMu        sync.Mutex

	lastAssistant string
	lastError     string
	lastUsage     usageCount
	usageTotal    usageCount

	waitErr error
	logPath string
	exited  chan struct{}
	once    sync.Once
	reqSeq  atomic.Int64
}

type settleSignal struct{ aborted bool }

type usageCount struct{ input, output int }

// ID implements agent.Session: the Pi session id (the session file name
// stem), known after the handshake.
func (s *session) ID() string { return s.id }

// Resumed implements agent.Session: true when the session reopened an
// earlier conversation (OpenRequest.SessionID was set).
func (s *session) Resumed() bool { return s.resumed }

// request sends one RPC command (which must carry its own "id") and waits
// for its response.
func (s *session) request(cmd map[string]any, ctx context.Context) (map[string]any, error) {
	id, _ := cmd["id"].(string)
	ch := make(chan map[string]any, 1)
	s.mu.Lock()
	s.pending[id] = ch
	s.mu.Unlock()
	if err := s.write(cmd); err != nil {
		s.forget(id)
		return nil, err
	}
	select {
	case rec := <-ch:
		s.forget(id)
		if ok, _ := rec["success"].(bool); !ok {
			return nil, commandError(rec)
		}
		data, _ := rec["data"].(map[string]any)
		return data, nil
	case <-ctx.Done():
		s.forget(id)
		return nil, ctx.Err()
	case <-s.exited:
		s.forget(id)
		return nil, s.exitError()
	}
}

func (s *session) write(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.stdin.Write(b)
	return err
}

func (s *session) forget(id string) {
	s.mu.Lock()
	delete(s.pending, id)
	s.mu.Unlock()
}

func (s *session) resolve(id string, rec map[string]any) {
	s.mu.Lock()
	ch, ok := s.pending[id]
	s.mu.Unlock()
	if ok {
		select {
		case ch <- rec:
		default:
		}
	}
}

func commandError(rec map[string]any) error {
	cmd, _ := rec["command"].(string)
	switch e := rec["error"].(type) {
	case string:
		if cmd != "" {
			return fmt.Errorf("pi %s: %s", cmd, e)
		}
		return errors.New("pi: " + e)
	default:
		b, _ := json.Marshal(rec["error"])
		return fmt.Errorf("pi %s: %s", cmd, b)
	}
}

func (s *session) exitError() error {
	select {
	case <-s.exited:
		if s.waitErr != nil {
			return fmt.Errorf("pi exited: %w (see %s)", s.waitErr, s.logPath)
		}
		return fmt.Errorf("pi connection closed (see %s)", s.logPath)
	default:
		return errors.New("pi connection closed")
	}
}

// Send runs one agent turn: it submits the prompt, waits for the run to
// settle, and returns the outcome. On ctx cancellation the agent is aborted
// between steps; if it does not stop within the grace period it is killed.
func (s *session) Send(ctx context.Context, message string) (agent.Result, error) {
	if err := ctx.Err(); err != nil {
		return agent.Result{}, err
	}
	s.evMu.Lock()
	s.eventsNew = 0
	s.lastError = ""
	s.evMu.Unlock()

	id := fmt.Sprintf("req-%d", s.reqSeq.Add(1))
	settled := make(chan settleSignal, 1)
	s.mu.Lock()
	s.settled = settled
	s.mu.Unlock()

	data, err := s.request(map[string]any{"id": id, "type": "prompt", "message": message}, ctx)
	if err != nil {
		return agent.Result{}, err
	}
	// A handled prompt started no run: there is nothing to wait for.
	if disp, _ := data["disposition"].(string); disp == "handled" {
		return s.result(), nil
	}

	select {
	case <-settled:
		return s.result(), nil
	case <-ctx.Done():
		// Abort between steps, then give the agent the grace period to
		// stop cleanly before killing it.
		_ = s.write(map[string]any{"id": fmt.Sprintf("req-%d", s.reqSeq.Add(1)), "type": "abort"})
		ictx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.grace)
		defer cancel()
		select {
		case <-settled:
			return s.result(), ctx.Err()
		case <-ictx.Done():
		case <-s.exited:
			return agent.Result{}, ctx.Err()
		}
		s.kill()
		return agent.Result{}, ctx.Err()
	}
}

func (s *session) result() agent.Result {
	s.evMu.Lock()
	defer s.evMu.Unlock()
	res := agent.Result{
		Status:       "finished",
		EventsTotal:  s.eventsTotal,
		EventsNew:    s.eventsNew,
		FinalMessage: s.lastAssistant,
		Error:        s.lastError,
	}
	res.Usage.PromptTokens = s.usageTotal.input + s.lastUsage.input
	res.Usage.CompletionTokens = s.usageTotal.output + s.lastUsage.output
	if res.Error != "" {
		res.Status = "error"
	}
	return res
}

// Condense forces a context compaction (Pi: compact).
func (s *session) Condense(ctx context.Context) error {
	_, err := s.request(map[string]any{"id": fmt.Sprintf("req-%d", s.reqSeq.Add(1)), "type": "compact"}, ctx)
	return err
}

// Interrupt aborts the current run (Pi: abort).
func (s *session) Interrupt(ctx context.Context) error {
	_, err := s.request(map[string]any{"id": fmt.Sprintf("req-%d", s.reqSeq.Add(1)), "type": "abort"}, ctx)
	return err
}

// State snapshots the session (Pi: get_state).
func (s *session) State(ctx context.Context) (agent.State, error) {
	data, err := s.request(map[string]any{"id": fmt.Sprintf("req-%d", s.reqSeq.Add(1)), "type": "get_state"}, ctx)
	if err != nil {
		return agent.State{}, err
	}
	st := agent.State{Status: "idle", ConversationID: s.id}
	if run, _ := data["isStreaming"].(bool); run {
		st.Status = "running"
	}
	s.evMu.Lock()
	st.EventCount = s.eventsTotal
	s.evMu.Unlock()
	return st, nil
}

// Close shuts the session down: stdin close asks Pi for an orderly shutdown;
// if it does not exit in time it is killed.
func (s *session) Close() error {
	s.once.Do(func() {
		_ = s.stdin.Close()
		select {
		case <-s.exited:
		case <-time.After(15 * time.Second):
			s.kill()
			<-s.exited
		}
		s.cancel()
		s.stderr.Flush()
		_ = s.logf.Close()
		_ = s.srv.Close()
	})
	return nil
}

func (s *session) kill() {
	s.cancel()
	s.remove()
}

// readLoop consumes Pi's JSONL records until the process exits.
func (s *session) readLoop(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024) // tool results can be large
	for sc.Scan() {
		line := bytes.TrimRight(sc.Bytes(), "\r")
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			s.log().Debug("pi: unreadable record", "err", err)
			continue
		}
		s.dispatch(rec)
	}
	if err := sc.Err(); err != nil {
		s.log().Warn("pi: record stream ended", "err", err)
	}
}

func (s *session) dispatch(rec map[string]any) {
	if os.Getenv("PI_ADAPTER_DEBUG") != "" {
		b, _ := json.Marshal(rec)
		fmt.Fprintf(os.Stderr, "[pi-debug] %.600s\n", b)
	}
	typ, _ := rec["type"].(string)
	switch typ {
	case "response":
		if id, _ := rec["id"].(string); id != "" {
			s.resolve(id, rec)
		}
		return
	case "agent_settled":
		aborted, _ := rec["aborted"].(bool)
		s.mu.Lock()
		ch := s.settled
		s.settled = nil
		s.mu.Unlock()
		if ch != nil {
			select {
			case ch <- settleSignal{aborted: aborted}:
			default:
			}
		}
		return
	}
	s.event(rec)
}

// event maps Pi session events onto the agent.Event vocabulary the
// governor, TUI and telemetry already consume (the same kinds the OpenHands
// adapter emits).
func (s *session) event(rec map[string]any) {
	typ, _ := rec["type"].(string)
	switch typ {
	case "tool_execution_start":
		tool, _ := rec["toolName"].(string)
		action := map[string]string{}
		if args, ok := rec["args"].(map[string]any); ok {
			if c, ok := args["command"].(string); ok {
				action["command"] = c
			}
			if p, ok := args["path"].(string); ok {
				action["path"] = p
			}
		}
		raw := map[string]any{"thought": ""}
		if len(action) > 0 {
			if b, err := json.Marshal(action); err == nil {
				raw["action"] = string(b)
			}
		}
		rawJSON, _ := json.Marshal(raw)
		s.emit(agent.Event{Kind: "ActionEvent", Tool: tool, Raw: rawJSON})
	case "tool_execution_end":
		tool, _ := rec["toolName"].(string)
		isError, _ := rec["isError"].(bool)
		s.emit(agent.Event{Kind: "ObservationEvent", Tool: tool, Text: resultText(rec["result"]), IsError: isError})
	case "message_start":
		// A new assistant message begins: flush the previous one's usage.
		if msg, ok := rec["message"].(map[string]any); ok {
			if role, _ := msg["role"].(string); role == "assistant" {
				s.evMu.Lock()
				s.usageTotal.input += s.lastUsage.input
				s.usageTotal.output += s.lastUsage.output
				s.lastUsage = usageCount{}
				s.evMu.Unlock()
			}
		}
	case "message_update":
		if u, ok := rec["usage"].(map[string]any); ok {
			s.evMu.Lock()
			s.lastUsage = usageCount{input: intOf(u["input"]), output: intOf(u["output"])}
			s.evMu.Unlock()
		}
		if ame, ok := rec["assistantMessageEvent"].(map[string]any); ok {
			if t, _ := ame["type"].(string); t == "error" {
				s.evMu.Lock()
				s.lastError = fmt.Sprint(ame["error"])
				s.evMu.Unlock()
				s.emit(agent.Event{Kind: "AgentErrorEvent", Error: s.lastError, IsError: true})
			}
		}
	case "message_end":
		msg, ok := rec["message"].(map[string]any)
		if !ok {
			return
		}
		if role, _ := msg["role"].(string); role != "assistant" {
			return
		}
		// A failed completion arrives as a message with stopReason "error"
		// and empty content: the provider failed (budget, unknown model,
		// transport). Surface it so the turn's result is an error instead of
		// a finish with no message.
		if sr, _ := msg["stopReason"].(string); sr == "error" {
			em, _ := msg["errorMessage"].(string)
			if em == "" {
				em = "provider error"
			}
			s.evMu.Lock()
			s.lastError = em
			s.evMu.Unlock()
			s.emit(agent.Event{Kind: "AgentErrorEvent", Error: em, IsError: true})
			return
		}
		// The completed message is authoritative: prefer its usage for the
		// turn's accounting (message_update also carries cumulative usage).
		if u, ok := msg["usage"].(map[string]any); ok {
			s.evMu.Lock()
			s.lastUsage = usageCount{input: intOf(u["input"]), output: intOf(u["output"])}
			s.evMu.Unlock()
		}
		s.evMu.Lock()
		s.lastAssistant = messageText(msg["content"])
		s.usageTotal.input += s.lastUsage.input
		s.usageTotal.output += s.lastUsage.output
		s.lastUsage = usageCount{}
		s.evMu.Unlock()
		if s.lastAssistant != "" {
			s.emit(agent.Event{Kind: "MessageEvent", Text: s.lastAssistant})
		}
	case "compaction_end":
		if res, ok := rec["result"].(map[string]any); ok {
			summary, _ := res["summary"].(string)
			s.emit(agent.Event{Kind: "Condensation", Text: summary})
		}
	}
}

func (s *session) emit(e agent.Event) {
	s.evMu.Lock()
	s.eventsTotal++
	s.eventsNew++
	s.evMu.Unlock()
	if s.onEvent != nil {
		s.onEvent(e)
	}
}

// resultText extracts the text of a Pi tool result.
func resultText(result any) string {
	m, ok := result.(map[string]any)
	if !ok {
		return ""
	}
	content, ok := m["content"].([]any)
	if !ok {
		return ""
	}
	var parts []string
	for _, c := range content {
		if cm, ok := c.(map[string]any); ok {
			if t, ok := cm["text"].(string); ok {
				parts = append(parts, t)
			}
		}
	}
	return strings.Join(parts, "\n")
}

// messageText extracts the text of a Pi assistant message.
func messageText(content any) string {
	blocks, ok := content.([]any)
	if !ok {
		if s, ok := content.(string); ok {
			return s
		}
		return ""
	}
	var parts []string
	for _, b := range blocks {
		if bm, ok := b.(map[string]any); ok {
			if t, ok := bm["text"].(string); ok {
				parts = append(parts, t)
			}
		}
	}
	return strings.Join(parts, "\n")
}

func intOf(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return 0
	}
}

func (s *session) log() *slog.Logger {
	if s == nil || s.logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.logger
}

// logTailLines is how much of the adapter log a startup failure quotes.
const logTailLines = 10

// readyError explains a failed handshake: the request error, the sandbox's
// own diagnosis when its engine is not ready, and the tail of this run's
// (redacted) log.
func (r *Runtime) readyError(ctx context.Context, err error, req agent.OpenRequest, logPath string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "pi not ready: %v", err)
	if c, ok := r.Sandbox.(sandbox.Checker); ok {
		if cerr := c.Check(ctx); cerr != nil {
			fmt.Fprintf(&b, "; %v", cerr)
		}
	}
	fmt.Fprintf(&b, " (see %s)", logPath)
	if lines := logTail(logPath, logTailLines); len(lines) > 0 {
		b.WriteString("\nlast pi output:\n  " + strings.Join(lines, "\n  "))
	}
	return &startupError{msg: b.String(), err: err}
}

// startupError is a startup failure whose message already quotes err.
type startupError struct {
	msg string
	err error
}

func (e *startupError) Error() string { return e.msg }
func (e *startupError) Unwrap() error { return e.err }

// logTail returns the last n non-empty lines of path (best effort).
func logTail(path string, n int) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	const maxRead = 64 << 10
	if len(b) > maxRead {
		b = b[len(b)-maxRead:]
	}
	var lines []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimRight(l, "\r"); strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

// redactWriter mirrors the OpenHands adapter's stderr writer: credentials
// echoed by tools never reach the log unredacted.
type redactWriter struct {
	w   io.Writer
	mu  sync.Mutex
	buf []byte
}

func (rw *redactWriter) Write(p []byte) (int, error) {
	rw.mu.Lock()
	defer rw.mu.Unlock()
	rw.buf = append(rw.buf, p...)
	for {
		i := bytes.IndexByte(rw.buf, '\n')
		if i < 0 {
			break
		}
		_, _ = io.WriteString(rw.w, redactLine(string(rw.buf[:i+1])))
		rw.buf = rw.buf[i+1:]
	}
	if len(rw.buf) > 64<<10 {
		_, _ = io.WriteString(rw.w, redactLine(string(rw.buf)))
		rw.buf = nil
	}
	return len(p), nil
}

func (rw *redactWriter) Flush() {
	rw.mu.Lock()
	defer rw.mu.Unlock()
	if len(rw.buf) > 0 {
		_, _ = io.WriteString(rw.w, redactLine(string(rw.buf)))
		rw.buf = nil
	}
}

// redactLine masks values that look like credentials, through the same
// telemetry helper the OpenHands adapter's writer uses.
func redactLine(line string) string { return telemetry.Redact(line) }

// toolchainMounts mirrors the OpenHands adapter's: the read-only Go module
// cache with GOPROXY=off plus the agent's own build cache, so the agent can
// build and test what verification will judge. Missing host directories are
// skipped.
func toolchainMounts(tc agent.Toolchain, env map[string]string) []sandbox.Mount {
	var out []sandbox.Mount
	env["GOTOOLCHAIN"], env["GOFLAGS"] = "local", "-buildvcs=false"
	if tc.GoModCache != "" {
		if fi, err := os.Stat(tc.GoModCache); err == nil && fi.IsDir() {
			out = append(out, sandbox.Mount{Host: tc.GoModCache, Target: tc.GoModCache, ReadOnly: true})
			env["GOMODCACHE"], env["GOFLAGS"] = tc.GoModCache, "-buildvcs=false -mod=mod"
			env["GOPROXY"] = "off"
		}
	}
	if tc.GoCache != "" {
		if err := os.MkdirAll(tc.GoCache, 0o700); err == nil {
			out = append(out, sandbox.Mount{Host: tc.GoCache, Target: tc.GoCache})
			env["GOCACHE"] = tc.GoCache
		}
	}
	return out
}
