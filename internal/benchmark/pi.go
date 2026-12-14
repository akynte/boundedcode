// The raw-Pi arm: tasks run with Pi 1.9.1's one-shot JSON mode, exactly
// as the Qwen4 evaluation drove it (run_pi_task.py): no BoundedCode
// control plane, no session persistence, no context files, no skills, no
// extensions, no MCP. The event stream is the transcript; the analysis
// below mirrors analyze_pi.py.
package benchmark

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/akynte/boundedcode/internal/gitops"
)

// PiOptions configures the raw-Pi arm.
type PiOptions struct {
	// Binary is the pi executable. Pin the release (e.g.
	// ~/.pi/agent/install/releases/1.9.1/node_modules/.bin/pi): the pi
	// launcher tracks current-version, which drifts.
	Binary string
	// NodeBin is prepended to PATH (the pi-node runtime the launcher
	// adds); empty keeps the inherited PATH.
	NodeBin string
	// Model is the provider/model id Pi sends (e.g.
	// qwen4-local/qwen4-35b-a3b-uncensored-q4_k_m).
	Model string
	// Thinking is the reasoning level ("high" in the evaluation).
	Thinking string
	// Timeout is the per-task default when the task sets none.
	Timeout time.Duration
	// Progress reports run progress.
	Progress func(string)
}

// PiResult is the native outcome of one Pi run.
type PiResult struct {
	LLMCalls         int            `json:"llm_calls"`
	ToolCalls        int            `json:"tool_calls"`
	Tools            map[string]int `json:"tools,omitempty"`
	ToolErrors       int            `json:"tool_errors"`
	ToolMS           float64        `json:"tool_ms"`
	InvalidToolNames int            `json:"invalid_tool_names"`
	EmptyResponses   int            `json:"empty_responses"`
	// Token accounting from the assistant messages' usage. Reasoning is
	// Pi's own split of output (already included in OutTok).
	InTok       int            `json:"in_tok"`
	OutTok      int            `json:"out_tok"`
	CacheRead   int            `json:"cache_read"`
	Reasoning   int            `json:"reasoning_tok"`
	Stop        map[string]int `json:"stop,omitempty"` // stopReason -> messages
	Aborted     bool           `json:"aborted,omitempty"`
	Compactions int            `json:"compactions"`
	Retries     int            `json:"retries"`
	// MaxConsecutiveIdentical is the longest run of identical tool calls
	// (the loop heuristic); LoopFlag marks >= 3.
	MaxConsecutiveIdentical int           `json:"max_consecutive_identical"`
	LoopFlag                bool          `json:"loop_flag,omitempty"`
	Answer                  string        `json:"answer,omitempty"`
	EventsFile              string        `json:"events_file,omitempty"`
	WallSeconds             float64       `json:"wall_seconds"`
	Error                   string        `json:"error,omitempty"`
	Success                 bool          `json:"success"`
	FailedChecks            []string      `json:"failed_checks,omitempty"`
	AgentPatch              string        `json:"agent_patch,omitempty"`
	FilesChanged            []string      `json:"files_changed,omitempty"`
	GradedOn                string        `json:"graded_on,omitempty"`
	Tamper                  *Tamper       `json:"tamper,omitempty"`
	Resources               ResourcePeaks `json:"resources"`
	Timeout                 bool          `json:"timeout,omitempty"`
	// PiVersion is the `pi --version` of the binary that ran.
	PiVersion string `json:"pi_version,omitempty"`
}

// piKnownTools are Pi 1.9.1's built-in tools (docs/cli.md); calls with
// other names are invalid (invented tools).
var piKnownTools = map[string]bool{
	"read": true, "bash": true, "edit": true, "write": true,
	"grep": true, "find": true, "ls": true, "powershell": true,
	"codemode": true, "tool_search": true,
}

// PiRunner runs tasks with raw Pi.
type PiRunner struct {
	Options     PiOptions
	FixturesDir string
	WorkRoot    string
}

func (p *PiRunner) progress(format string, args ...any) {
	if p.Options.Progress != nil {
		p.Options.Progress(fmt.Sprintf(format, args...))
	}
}

// Version runs `pi --version` (recorded in every result).
func (p *PiRunner) Version(ctx context.Context) string {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, p.Options.Binary, "--version")
	cmd.Env = p.env()
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (p *PiRunner) env() []string {
	if p.Options.NodeBin == "" {
		return nil
	}
	return append([]string{"PATH=" + p.Options.NodeBin + ":" + os.Getenv("PATH")}, os.Environ()...)
}

// RunOne executes one task: materialise, run Pi in the checkout, save the
// agent's patch, grade the hidden acceptance on a clean snapshot (as
// direct mode does), and analyse the event stream. The result is a named
// return so the deferred wall-time and resource sampling land in it.
func (p *PiRunner) RunOne(ctx context.Context, model string, spec TaskSpec) (res PiResult) {
	res = PiResult{Tools: map[string]int{}, Stop: map[string]int{}}
	start := time.Now()

	var (
		pidMu sync.Mutex
		piPID string
	)
	childPids := func() []string {
		pidMu.Lock()
		defer pidMu.Unlock()
		if piPID == "" {
			return nil
		}
		return []string{piPID}
	}
	stopSampling := sampleResourcesEx(ctx, true, childPids)
	defer func() {
		res.WallSeconds = time.Since(start).Seconds()
		res.Resources = stopSampling()
	}()

	if spec.Repos == nil {
		res.Error = "task has no repositories"
		return res
	}
	dir := filepath.Join(p.WorkRoot, fmt.Sprintf("pi-%s-%d", spec.ID, time.Now().UnixNano()))
	fixture := ""
	if spec.Fixture != "" {
		fixture = filepath.Join(p.FixturesDir, spec.Fixture)
	}
	repos, err := materialize(ctx, fixture, spec.Sources, filepath.Join(dir, "repo"), spec.Setup)
	if err != nil {
		res.Error = "materialize: " + err.Error()
		return res
	}
	if err := provisionRepos(ctx, repos, spec.Environment); err != nil {
		res.Error = "environment: " + err.Error()
		return res
	}
	if spec.Readonly {
		if err := makeReadonly(repos); err != nil {
			res.Error = err.Error()
			return res
		}
	}
	root := repos[spec.Repos[0]]
	base, err := gitops.Run(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		res.Error = "base commit: " + err.Error()
		return res
	}
	base = strings.TrimSpace(base)

	// The run itself.
	tctx := ctx
	timeout := spec.Timeout.D()
	if timeout == 0 {
		timeout = p.Options.Timeout
	}
	if timeout > 0 {
		var cancel context.CancelFunc
		tctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	eventsPath := filepath.Join(dir, "events.jsonl")
	argv := []string{"-p", "--mode", "json", "--no-session", "--no-skills",
		"--no-extensions", "--no-context-files", "--no-mcp",
		"--model", p.Options.Model}
	if p.Options.Thinking != "" {
		argv = append(argv, "--thinking", p.Options.Thinking)
	}
	argv = append(argv, spec.Request)
	cmd := exec.CommandContext(tctx, p.Options.Binary, argv...)
	cmd.Dir = root
	cmd.Env = p.env()
	ef, err := os.Create(eventsPath)
	if err != nil {
		res.Error = "events file: " + err.Error()
		return res
	}
	sf, err := os.Create(eventsPath + ".stderr")
	if err != nil {
		ef.Close()
		res.Error = "stderr file: " + err.Error()
		return res
	}
	cmd.Stdout = ef
	cmd.Stderr = sf
	p.progress("pi %s: starting", spec.ID)
	if err := cmd.Start(); err != nil {
		res.Error = "start pi: " + err.Error()
		ef.Close()
		sf.Close()
		return res
	}
	pidMu.Lock()
	piPID = fmt.Sprint(cmd.Process.Pid)
	pidMu.Unlock()
	res.EventsFile = eventsPath
	waitErr := cmd.Wait()
	ef.Close()
	sf.Close()
	if waitErr != nil {
		if tctx.Err() != nil {
			res.Timeout = true
			res.Error = fmt.Sprintf("timed out after %s", timeout)
		} else {
			res.Error = fmt.Sprintf("pi exited: %v", waitErr)
		}
	}
	res.PiVersion = p.Version(ctx)

	// Analyse the event stream.
	p.analyse(eventsPath, &res)

	// The agent's change, then hidden acceptance on a clean snapshot.
	if patch := saveAgentPatch(ctx, dir, spec.Repos[0], root, base); patch != "" {
		if b, err := os.ReadFile(patch); err == nil {
			res.AgentPatch = string(b)
			if len(res.AgentPatch) > maxPatchBytes {
				res.AgentPatch = res.AgentPatch[:maxPatchBytes] + "\n… (patch cut)\n"
			}
		}
	}
	if st, err := gitops.Run(ctx, root, "status", "--porcelain", "--untracked-files=all"); err == nil {
		for _, l := range strings.Split(strings.TrimRight(st, "\n"), "\n") {
			if len(l) > 3 {
				res.FilesChanged = append(res.FilesChanged, strings.TrimSpace(l[3:]))
			}
		}
	}
	snap, err := materialize(ctx, fixture, spec.Sources, filepath.Join(dir, "grade"), spec.Setup)
	if err != nil {
		res.Error = "grading snapshot: " + err.Error()
		return res
	}
	groot := snap[spec.Repos[0]]
	sbase, err := gitops.Run(ctx, groot, "rev-parse", "HEAD")
	if err != nil {
		res.Error = "grading snapshot: " + err.Error()
		return res
	}
	tamper, err := overlayChange(ctx, root, base, groot, spec.MayChange)
	if err != nil {
		res.Error = "grading snapshot: " + err.Error()
		return res
	}
	res.GradedOn = "snapshot"
	if tamper.Any() {
		res.Tamper = &tamper
	}
	base = strings.TrimSpace(sbase)
	for _, h := range spec.Hidden {
		if h.Patch != "" {
			if err := applyHiddenPatch(ctx, groot, base, h.Patch); err != nil {
				res.Error = "hidden patch: " + err.Error()
				return res
			}
			continue
		}
		hp := filepath.Join(groot, h.Path)
		_ = os.MkdirAll(filepath.Dir(hp), 0o755)
		if err := os.WriteFile(hp, []byte(h.Content), 0o644); err != nil {
			res.Error = "hidden file: " + err.Error()
			return res
		}
	}
	res.Success = res.Error == ""
	for _, c := range spec.Checks {
		if c.Repo != spec.Repos[0] {
			res.Success = false
			res.FailedChecks = append(res.FailedChecks, c.Repo+": repo not in task")
			continue
		}
		if out, err := hostCheck(ctx, spec, groot, c.Run); err != nil {
			res.Success = false
			res.FailedChecks = append(res.FailedChecks, fmt.Sprintf("%s: %s", strings.Join(c.Run, " "), tailStr(out, 600)))
		}
	}
	return res
}

// analyse reads the JSONL event stream into the result (the fields
// analyze_pi.py computed).
func (p *PiRunner) analyse(path string, res *PiResult) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	var lastSig string
	runLen, maxRun := 0, 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		typ, _ := ev["type"].(string)
		switch typ {
		case "message_end":
			msg, _ := ev["message"].(map[string]any)
			if msg == nil {
				continue
			}
			res.LLMCalls++
			if u, ok := msg["usage"].(map[string]any); ok {
				res.InTok += intAny(u["input"])
				res.OutTok += intAny(u["output"])
				res.CacheRead += intAny(u["cacheRead"])
				res.Reasoning += intAny(u["reasoning"])
			}
			if sr, ok := msg["stopReason"].(string); ok && sr != "" {
				res.Stop[sr]++
			}
			texts := 0
			for _, block := range anySlice(msg["content"]) {
				b, _ := block.(map[string]any)
				if b == nil {
					continue
				}
				switch b["type"] {
				case "text":
					if t, _ := b["text"].(string); t != "" {
						texts++
						res.Answer = t
					}
				case "toolCall":
					// Counted at tool_execution_start.
				}
			}
			if texts == 0 {
				res.EmptyResponses++
			}
		case "tool_execution_start":
			name, _ := ev["toolName"].(string)
			if name == "" {
				continue
			}
			res.ToolCalls++
			res.Tools[name]++
			if !piKnownTools[name] {
				res.InvalidToolNames++
			}
			args, _ := json.Marshal(ev["args"])
			sig := name + string(args)
			if sig == lastSig {
				runLen++
			} else {
				runLen = 1
				lastSig = sig
			}
			maxRun = max(maxRun, runLen)
		case "tool_execution_end":
			if b, _ := ev["isError"].(bool); b {
				res.ToolErrors++
			}
			if ms, ok := ev["durationMs"].(float64); ok {
				res.ToolMS += ms
			}
		case "agent_settled":
			if b, _ := ev["aborted"].(bool); b {
				res.Aborted = true
			}
		case "compaction_start":
			res.Compactions++
		case "auto_retry_start":
			res.Retries++
		}
	}
	res.MaxConsecutiveIdentical = maxRun
	res.LoopFlag = maxRun >= 3
}

func intAny(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	return 0
}

func anySlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

// HarnessFromPi maps a Pi result into the common shape.
func HarnessFromPi(res PiResult) HarnessResult {
	h := HarnessResult{
		Tokens:      HarnessTokens{Input: res.InTok, Cached: res.CacheRead, Output: res.OutTok, Reasoning: res.Reasoning},
		Tools:       HarnessTools{Calls: res.ToolCalls, Errors: res.ToolErrors, InvalidJSON: 0, Unknown: res.InvalidToolNames, ByName: res.Tools},
		Seconds:     HarnessSeconds{Agent: res.WallSeconds, Tools: res.ToolMS / 1000},
		Compactions: res.Compactions,
		Peaks:       res.Resources,
		GradedOn:    res.GradedOn,
		AgentPatch:  res.AgentPatch,
	}
	h.Unavailable = []string{"inference_seconds (Pi reports none)"}
	switch {
	case res.Timeout:
		h.Outcome = OutcomeTimeout
		h.Stop.Reason = "timeout"
	case res.Aborted:
		h.Outcome = OutcomeAborted
		h.Stop.Reason = "aborted"
	case res.Error != "" && !res.Success:
		h.Outcome = OutcomeError
		h.Error = res.Error
	case res.Success:
		h.Outcome = OutcomePassed
	default:
		h.Outcome = OutcomeFailed
	}
	if res.Stop["length"] > 0 {
		h.Stop.BudgetExhaust = true
	}
	h.Stop.Loops = res.MaxConsecutiveIdentical
	if b, err := json.Marshal(res); err == nil {
		h.Detail = b
	}
	return h
}
