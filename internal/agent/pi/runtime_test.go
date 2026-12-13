package pi

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/akynte/boundedcode/internal/agent"
	"github.com/akynte/boundedcode/internal/inference"
	"github.com/akynte/boundedcode/internal/sandbox"
)

// foldedCompletion is what the gateway answers: one complete message with
// content, reasoning and a tool call.
func foldedCompletion() map[string]any {
	return map[string]any{
		"id":      "chatcmpl-1",
		"object":  "chat.completion",
		"created": 1,
		"model":   "test-model",
		"choices": []any{map[string]any{
			"index": 0,
			"message": map[string]any{
				"role": "assistant", "content": "Hello there", "reasoning_content": "Thinking it over",
				"tool_calls": []any{map[string]any{
					"id": "call_1", "type": "function",
					"function": map[string]any{"name": "bash", "arguments": `{"command":"echo hi"}`},
				}},
			},
			"finish_reason": "stop",
		}},
		"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5},
	}
}

// fakeModel is an OpenAI-compatible model endpoint behind the gateway.
func fakeModel(t *testing.T, resp map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		if len(body) > 0 {
			_ = json.Unmarshal(body, &req)
		}
		if stream, _ := req["stream"].(bool); stream {
			writeFakeSSE(w, resp)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// writeFakeSSE streams resp the way an OpenAI-compatible server does:
// reasoning and content as deltas, then a final chunk carrying tool_calls,
// finish_reason and usage, then [DONE].
func writeFakeSSE(w http.ResponseWriter, resp map[string]any) {
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	chunk := func(delta map[string]any, finish string, usage any) {
		ch := map[string]any{
			"id": "chatcmpl-1", "object": "chat.completion.chunk", "created": 1, "model": "test-model",
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}},
		}
		if usage != nil {
			ch["usage"] = usage
		}
		b, _ := json.Marshal(ch)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		if flusher != nil {
			flusher.Flush()
		}
	}
	chunk(map[string]any{"role": "assistant", "reasoning_content": "Thinking it over"}, "", nil)
	chunk(map[string]any{"content": "Hello there"}, "", nil)
	var toolCalls any
	if msg := firstMessage(resp); msg != nil {
		toolCalls = msg["tool_calls"]
	}
	chunk(map[string]any{"tool_calls": toolCalls}, "stop", resp["usage"])
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
}

func testGateway(t *testing.T, model *httptest.Server) *inference.Gateway {
	t.Helper()
	return &inference.Gateway{Model: "test-model", Client: inference.NewClient(model.URL, 10*time.Second)}
}

func TestGatewayServerStreamsFoldedResponse(t *testing.T) {
	model := fakeModel(t, foldedCompletion())
	gw := testGateway(t, model)
	srv, err := serveGateway(gw)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// /v1/models lists the gateway's model.
	resp, err := http.Get(srv.BaseURL() + "/models")
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	body := readAll(t, resp)
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("models list %q: %v", body, err)
	}
	if len(list.Data) != 1 || list.Data[0].ID != "test-model" {
		t.Fatalf("models list = %s", body)
	}

	// A streaming request is answered as SSE: each delta arrives as the
	// gateway receives it, and a final chunk carries tool_calls,
	// finish_reason and usage.
	req, _ := http.NewRequest(http.MethodPost, srv.BaseURL()+"/chat/completions",
		strings.NewReader(`{"model":"test-model","messages":[{"role":"user","content":"hi"}],"stream":true}`))
	req.Header.Set("Content-Type", "application/json")
	httpResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if ct := httpResp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type = %q", ct)
	}
	chunks := parseSSE(t, readAll(t, httpResp))
	var content, reasoning string
	var final map[string]any
	for _, ch := range chunks {
		choices, _ := ch["choices"].([]any)
		if len(choices) == 0 {
			continue
		}
		choice, _ := choices[0].(map[string]any)
		if fr, _ := choice["finish_reason"].(string); fr != "" {
			final = ch
		}
		delta, _ := choice["delta"].(map[string]any)
		if s, _ := delta["content"].(string); s != "" {
			content += s
		}
		if s, _ := delta["reasoning_content"].(string); s != "" {
			reasoning += s
		}
	}
	if content != "Hello there" {
		t.Errorf("streamed content = %q, want %q", content, "Hello there")
	}
	if reasoning != "Thinking it over" {
		t.Errorf("streamed reasoning = %q, want it carried", reasoning)
	}
	if final == nil {
		t.Fatal("no final chunk with finish_reason")
	}
	choices, _ := final["choices"].([]any)
	choice, _ := choices[0].(map[string]any)
	delta, _ := choice["delta"].(map[string]any)
	if tc := delta["tool_calls"]; tc == nil {
		t.Error("final chunk missing tool_calls")
	}
	if u := final["usage"]; u == nil {
		t.Error("final chunk missing usage")
	}
}

func TestGatewayServerNonStreamPassesThrough(t *testing.T) {
	model := fakeModel(t, foldedCompletion())
	srv, err := serveGateway(testGateway(t, model))
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodPost, srv.BaseURL()+"/chat/completions",
		strings.NewReader(`{"model":"test-model","messages":[{"role":"user","content":"hi"}]}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(readAll(t, resp), &got); err != nil {
		t.Fatal(err)
	}
	if choices, _ := got["choices"].([]any); len(choices) != 1 {
		t.Fatalf("choices = %v, want the folded completion", got["choices"])
	}
}

func TestGatewayServerBudgetExhausted(t *testing.T) {
	model := fakeModel(t, foldedCompletion())
	gw := testGateway(t, model)
	gw.MaxTokens = 3 // the folded response reports 5 completion tokens
	srv, err := serveGateway(gw)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	post := func() int {
		req, _ := http.NewRequest(http.MethodPost, srv.BaseURL()+"/chat/completions",
			strings.NewReader(`{"model":"test-model","messages":[{"role":"user","content":"hi"}]}`))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	if got := post(); got != http.StatusOK {
		t.Fatalf("first call = %d, want 200", got)
	}
	if got := post(); got != http.StatusTooManyRequests {
		t.Fatalf("second call = %d, want 429 (budget)", got)
	}
}

func TestArgv(t *testing.T) {
	req := agent.OpenRequest{SessionID: "sess-7"}
	r := &Runtime{Binary: "/x/pi", Thinking: "high"}
	got := strings.Join(r.argv(req, "/agentdir", "test-model"), "\x00")
	want := "/x/pi\x00--mode\x00rpc\x00--agent-dir\x00/agentdir\x00--provider\x00bc-gateway\x00--model\x00test-model\x00--no-skills\x00--no-extensions\x00--thinking\x00high\x00--session\x00sess-7"
	if got != want {
		t.Errorf("argv = %q, want %q", got, want)
	}
	// Defaults: "pi" from PATH, no thinking, no resume.
	got = strings.Join((&Runtime{}).argv(agent.OpenRequest{}, "/agentdir", "test-model"), " ")
	if !strings.HasPrefix(got, "pi --mode rpc ") || strings.Contains(got, "--thinking") || strings.Contains(got, "--session") {
		t.Errorf("default argv = %q", got)
	}
}

func TestWriteModels(t *testing.T) {
	dir := t.TempDir()
	if err := writeModels(dir, "http://127.0.0.1:9/v1", "test-model",
		agent.OpenRequest{MaxInputTokens: 262144, MaxOutputTokens: 8192}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "models.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Providers map[string]struct {
			BaseURL string `json:"baseUrl"`
			API     string `json:"api"`
			Models  []struct {
				ID            string `json:"id"`
				Reasoning     bool   `json:"reasoning"`
				ContextWindow int    `json:"contextWindow"`
				MaxTokens     int    `json:"maxTokens"`
			} `json:"models"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	p, ok := doc.Providers[ProviderID]
	if !ok {
		t.Fatalf("provider %q missing from %s", ProviderID, b)
	}
	if p.API != "openai-completions" || p.BaseURL != "http://127.0.0.1:9/v1" {
		t.Errorf("provider = %+v", p)
	}
	if len(p.Models) != 1 || p.Models[0].ID != "test-model" || !p.Models[0].Reasoning {
		t.Fatalf("models = %+v", p.Models)
	}
	if p.Models[0].ContextWindow != 262144 || p.Models[0].MaxTokens != 8192 {
		t.Errorf("model limits = %+v", p.Models[0])
	}
}

// fakePiScript is a python3 stand-in for the pi binary: it answers every
// RPC command and, for prompts, emits one tool call, one assistant message
// and agent_settled.
const fakePiScript = `#!/usr/bin/env python3
import json, sys
for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    try:
        rec = json.loads(line)
    except Exception:
        continue
    id = rec.get("id")
    typ = rec.get("type")
    if typ == "get_state":
        print(json.dumps({"type": "response", "id": id, "command": "get_state", "success": True,
                          "data": {"sessionId": "sess-fake", "isStreaming": False}}), flush=True)
    elif typ == "prompt":
        print(json.dumps({"type": "response", "id": id, "command": "prompt", "success": True,
                          "data": {"promptId": "p1", "disposition": "started"}}), flush=True)
        print(json.dumps({"type": "tool_execution_start", "toolName": "bash",
                          "args": {"command": "echo hi"}}), flush=True)
        print(json.dumps({"type": "tool_execution_end", "toolName": "bash", "isError": False,
                          "result": {"content": [{"type": "text", "text": "hi"}], "details": {}}}), flush=True)
        print(json.dumps({"type": "message_end", "message": {"role": "assistant",
                          "content": [{"type": "text", "text": "Hello there"}],
                          "usage": {"input": 10, "output": 5}, "stopReason": "stop"}}), flush=True)
        print(json.dumps({"type": "agent_settled", "aborted": False}), flush=True)
    elif typ == "abort":
        print(json.dumps({"type": "response", "id": id, "command": "abort", "success": True, "data": {}}), flush=True)
        print(json.dumps({"type": "agent_settled", "aborted": True}), flush=True)
    elif typ == "compact":
        print(json.dumps({"type": "response", "id": id, "command": "compact", "success": True,
                          "data": {"compacted": True, "summary": None}}), flush=True)
`

func fakePiBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "fake-pi")
	if err := os.WriteFile(bin, []byte(fakePiScript), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestOpenHandshakeAndSend(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	model := fakeModel(t, foldedCompletion())
	r := &Runtime{Sandbox: sandbox.None{}, Binary: fakePiBinary(t),
		Gateway: func(string) *inference.Gateway { return testGateway(t, model) }}

	workspace := t.TempDir()
	var events []agent.Event
	req := agent.OpenRequest{TaskID: "t1", Workspace: workspace, PersistenceDir: filepath.Join(workspace, ".runtime"),
		OnEvent: func(e agent.Event) { events = append(events, e) }}

	s, err := r.Open(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.ID() != "sess-fake" {
		t.Errorf("session ID = %q, want sess-fake (handshake)", s.ID())
	}
	if s.Resumed() {
		t.Error("Resumed() = true for a fresh session")
	}

	res, err := s.Send(context.Background(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "finished" {
		t.Errorf("status = %q, want finished", res.Status)
	}
	if res.FinalMessage != "Hello there" {
		t.Errorf("final message = %q", res.FinalMessage)
	}
	if res.Usage.PromptTokens != 10 || res.Usage.CompletionTokens != 5 {
		t.Errorf("usage = %+v, want 10/5", res.Usage)
	}
	var sawAction, sawObs bool
	for _, e := range events {
		switch {
		case e.Kind == "ActionEvent" && strings.Contains(string(e.Raw), "echo hi"):
			sawAction = true
		case e.Kind == "ObservationEvent" && e.Text == "hi":
			sawObs = true
		}
	}
	if !sawAction {
		t.Error("tool_execution_start did not map to an ActionEvent")
	}
	if !sawObs {
		t.Error("tool_execution_end did not map to an ObservationEvent")
	}
	if err := s.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
}

// TestSendSurfacesProviderError covers issue 1: a failed completion arrives
// as a message_end carrying stopReason "error" and an errorMessage (unknown
// model, exhausted budget, transport failure). The turn's result must be an
// error, not a finish with no message.
func TestSendSurfacesProviderError(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	bin := filepath.Join(t.TempDir(), "fake-pi-error")
	script := strings.Replace(fakePiScript,
		`"stopReason": "stop"}}), flush=True)`,
		`"stopReason": "error", "errorMessage": "404: model not found"}}), flush=True)`, 1)
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	model := fakeModel(t, foldedCompletion())
	r := &Runtime{Sandbox: sandbox.None{}, Binary: bin,
		Gateway: func(string) *inference.Gateway { return testGateway(t, model) }}
	workspace := t.TempDir()
	var events []agent.Event
	s, err := r.Open(context.Background(), agent.OpenRequest{TaskID: "t1", Workspace: workspace,
		PersistenceDir: filepath.Join(workspace, ".runtime"),
		OnEvent:        func(e agent.Event) { events = append(events, e) }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	res, err := s.Send(context.Background(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "error" {
		t.Errorf("status = %q, want error", res.Status)
	}
	if !strings.Contains(res.Error, "404: model not found") {
		t.Errorf("error = %q, want the provider's message surfaced", res.Error)
	}
	if res.FinalMessage != "" {
		t.Errorf("final message = %q, want empty for an errored turn", res.FinalMessage)
	}
	var sawError bool
	for _, e := range events {
		if e.Kind == "AgentErrorEvent" && strings.Contains(e.Error, "404") {
			sawError = true
		}
	}
	if !sawError {
		t.Error("the provider error did not map to an AgentErrorEvent")
	}
}

func TestSendCancelAbortsAndKills(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	model := fakeModel(t, foldedCompletion())
	// A slow fake pi: it answers the prompt at once but settles only after
	// 300ms, so the test's cancellation lands while the run is running.
	slow := strings.Replace(fakePiScript,
		"        print(json.dumps({\"type\": \"agent_settled\", \"aborted\": False}), flush=True)",
		"        import time as _t; _t.sleep(0.3)\n        print(json.dumps({\"type\": \"agent_settled\", \"aborted\": False}), flush=True)", 1)
	bin := filepath.Join(t.TempDir(), "fake-pi")
	if err := os.WriteFile(bin, []byte(slow), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &Runtime{Sandbox: sandbox.None{}, Binary: bin, InterruptGrace: 5 * time.Second,
		Gateway: func(string) *inference.Gateway { return testGateway(t, model) }}
	workspace := t.TempDir()
	req := agent.OpenRequest{TaskID: "t2", Workspace: workspace, PersistenceDir: filepath.Join(workspace, ".runtime")}
	s, err := r.Open(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// A cancelled Send aborts the run; the fake pi stops cleanly, so Send
	// returns the partial result plus ctx's error.
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-time.After(50 * time.Millisecond)
		cancel()
	}()
	res, err := s.Send(ctx, "hi")
	if err == nil {
		t.Fatal("Send should return ctx's error after cancellation")
	}
	if res.Status != "finished" && res.Status != "error" {
		t.Errorf("status = %q", res.Status)
	}

	// Kill path: a session whose process never exits is killed once the
	// grace period elapses.
	cmdR, cmdW := io.Pipe() // session writes commands; the drain reads them
	evR, evW := io.Pipe()   // the drain answers here; the session reads back
	s2 := &session{
		stdin:   cmdW,
		pending: map[string]chan map[string]any{},
		exited:  make(chan struct{}),
		once:    sync.Once{},
		grace:   50 * time.Millisecond,
	}
	go s2.readLoop(evR)
	killed := false
	s2.remove = func() { killed = true }
	procCtx, cancelProc := context.WithCancel(context.Background())
	s2.cancel = cancelProc
	cmd := exec.CommandContext(procCtx, "sleep", "60")
	s2.cmd = cmd
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Drain commands so Send's writes do not block on the pipe, and answer
	// the prompt so Send reaches the run-waiting phase.
	go func() {
		sc := bufio.NewScanner(cmdR)
		for sc.Scan() {
			var rec map[string]any
			if json.Unmarshal(sc.Bytes(), &rec) != nil {
				continue
			}
			if rec["type"] == "prompt" {
				id, _ := rec["id"].(string)
				_, _ = io.WriteString(evW, `{"type":"response","id":"`+id+`","command":"prompt","success":true,"data":{"promptId":"p","disposition":"started"}}`+"\n")
			}
		}
	}()
	go func() { s2.waitErr = cmd.Wait(); close(s2.exited) }()
	ctx2, cancel2 := context.WithCancel(context.Background())
	go func() {
		<-time.After(20 * time.Millisecond)
		cancel2()
	}()
	if _, err := s2.Send(ctx2, "hi"); err == nil {
		t.Error("Send should return ctx's error after the grace period")
	}
	if !killed {
		t.Error("session was not killed after the grace period")
	}
}

func TestSendHandledDisposition(t *testing.T) {
	// A prompt answered "handled" starts no run: Send returns at once.
	cmdR, cmdW := io.Pipe()
	evR, evW := io.Pipe()
	s := &session{stdin: cmdW, pending: map[string]chan map[string]any{}, exited: make(chan struct{})}
	go s.readLoop(evR)
	go func() {
		sc := bufio.NewScanner(cmdR)
		for sc.Scan() {
			var rec map[string]any
			if json.Unmarshal(sc.Bytes(), &rec) != nil {
				continue
			}
			if rec["type"] == "prompt" {
				id, _ := rec["id"].(string)
				_, _ = io.WriteString(evW, `{"type":"response","id":"`+id+`","command":"prompt","success":true,"data":{"promptId":"p","disposition":"handled"}}`+"\n")
			}
		}
	}()
	res, err := s.Send(context.Background(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "finished" {
		t.Errorf("status = %q, want finished", res.Status)
	}
}

func readAll(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return b
}

// parseSSE extracts the JSON chunks from an SSE body.
func parseSSE(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, block := range strings.Split(string(body), "\n\n") {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		data := strings.TrimPrefix(block, "data: ")
		if data == "[DONE]" {
			continue
		}
		var chunk map[string]any
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			t.Fatalf("unreadable SSE chunk %q: %v", data, err)
		}
		out = append(out, chunk)
	}
	return out
}
