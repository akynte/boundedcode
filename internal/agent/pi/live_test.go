package pi

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/akynte/boundedcode/internal/agent"
	"github.com/akynte/boundedcode/internal/inference"
	"github.com/akynte/boundedcode/internal/sandbox"
)

// TestLiveStrataRoundTrip runs a real task through the real pi binary and
// the live Strata server. It is the adapter's end-to-end proof: argv and
// models.json wiring, the gateway server in front of the gateway, Pi's tool
// loop, session files, Send and Close.
//
// Gated: BOUNDEDCODE_LIVE_PI=1 go test ./internal/agent/pi -run Live -v
func TestLiveStrataRoundTrip(t *testing.T) {
	if os.Getenv("BOUNDEDCODE_LIVE_PI") == "" {
		t.Skip("set BOUNDEDCODE_LIVE_PI=1 to run the live Strata round trip")
	}
	if _, err := exec.LookPath("pi"); err != nil {
		t.Skip("pi not on PATH")
	}
	model := "qwen4-35b-a3b-uncensored-q4_k_m"
	gw := &inference.Gateway{
		Model:  model,
		Client: inference.NewClient("http://127.0.0.1:8080", 5*time.Minute),
	}
	r := &Runtime{
		Sandbox: sandbox.None{},
		Gateway: func(string) *inference.Gateway { return gw },
	}
	workspace := t.TempDir()
	var events []agent.Event
	req := agent.OpenRequest{
		TaskID:         "live-smoke",
		Workspace:      workspace,
		PersistenceDir: filepath.Join(workspace, ".runtime"),
		OnEvent: func(e agent.Event) {
			events = append(events, e)
			t.Logf("event: kind=%s error=%v text=%q raw=%.200s", e.Kind, e.IsError, e.Text, string(e.Raw))
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	// Surface the session's diagnostics on failure.
	defer func() {
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(req.PersistenceDir), "adapter.log")); err == nil {
			lines := strings.Split(strings.TrimSpace(string(b)), "\n")
			if len(lines) > 30 {
				lines = lines[len(lines)-30:]
			}
			t.Logf("adapter.log tail:\n%s", strings.Join(lines, "\n"))
		}
		if entries, err := os.ReadDir(filepath.Join(req.PersistenceDir, "pi-agent", "sessions")); err == nil {
			for _, e := range entries {
				b, err := os.ReadFile(filepath.Join(req.PersistenceDir, "pi-agent", "sessions", e.Name()))
				if err == nil && len(b) > 0 {
					lines := strings.Split(strings.TrimSpace(string(b)), "\n")
					if len(lines) > 20 {
						lines = lines[len(lines)-20:]
					}
					t.Logf("session file %s:\n%s", e.Name(), strings.Join(lines, "\n"))
				}
			}
		}
	}()

	s, err := r.Open(ctx, req)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	if s.ID() == "" {
		t.Error("no session id after handshake")
	}
	t.Logf("pi session %s opened", s.ID())

	res, err := s.Send(ctx, "Create a file named hello.txt in the current directory whose entire content is the word hi (lowercase, no newline needed). Then tell me the absolute path you wrote.")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	t.Logf("result: status=%s events=%d tokens=%d/%d final=%q",
		res.Status, res.EventsNew, res.Usage.PromptTokens, res.Usage.CompletionTokens, res.FinalMessage)
	if res.FinalMessage == "" {
		t.Error("empty final message")
	}
	b, err := os.ReadFile(filepath.Join(workspace, "hello.txt"))
	if err != nil {
		t.Fatalf("hello.txt not written: %v (final=%q)", err, res.FinalMessage)
	}
	if got := string(b); got != "hi" && got != "hi\n" {
		t.Errorf("hello.txt = %q, want %q", got, "hi")
	}
	// The session file must exist under the agent dir.
	agentDir := filepath.Join(req.PersistenceDir, "pi-agent")
	entries, err := os.ReadDir(filepath.Join(agentDir, "sessions"))
	if err != nil || len(entries) == 0 {
		t.Errorf("no session files under %s: %v", agentDir, err)
	}
	t.Logf("live round trip OK: %d events seen", len(events))
}
