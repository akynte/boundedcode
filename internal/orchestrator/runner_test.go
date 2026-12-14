package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akynte/boundedcode/internal/agent/scripted"
	"github.com/akynte/boundedcode/internal/config"
	"github.com/akynte/boundedcode/internal/frontier"
	"github.com/akynte/boundedcode/internal/gitops"
	"github.com/akynte/boundedcode/internal/inference"
	"github.com/akynte/boundedcode/internal/repointel"
	"github.com/akynte/boundedcode/internal/sandbox"
	"github.com/akynte/boundedcode/internal/store"
	"github.com/akynte/boundedcode/internal/task"
	"github.com/akynte/boundedcode/internal/telemetry"
	"github.com/akynte/boundedcode/internal/verify"
	"github.com/akynte/boundedcode/internal/workspace"
)

type fakeFrontier struct{ asked []string }

func (f *fakeFrontier) Name() string { return "fake" }
func (f *fakeFrontier) Ask(_ context.Context, packet, _ string) (string, error) {
	f.asked = append(f.asked, packet)
	return "Root cause: the settlement entry must be the negated amount so postings balance.", nil
}

// addReproTest writes a test that fails on the planted bug (unbalanced
// posting) and passes once it is fixed: behavioural evidence for the fix.
func addReproTest(ws string) error {
	return os.WriteFile(filepath.Join(ws, "ledger-service/internal/consumer/repro_test.go"), []byte(`package consumer

import (
	"testing"

	"example.com/ledger-service/internal/ledger"
)

func TestChargePostingBalances(t *testing.T) {
	l := &ledger.Ledger{}
	c := &Consumer{Ledger: l}
	if err := c.HandlePaymentCharged(&ConsumerMessage{Topic: TopicPaymentCharged, Value: []byte(`+"`"+`{"payment_id":"p1","account_id":"a","amount_cents":500,"currency":"USD"}`+"`"+`)}); err != nil {
		t.Fatal(err)
	}
	if l.Balance("a") != 500 || l.Balance(SettlementAccount) != -500 {
		t.Fatalf("a=%d settlement=%d", l.Balance("a"), l.Balance(SettlementAccount))
	}
}
`), 0o644)
}

func replaceIn(path, old, new string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !strings.Contains(string(b), old) {
		return os.ErrNotExist
	}
	return os.WriteFile(path, []byte(strings.Replace(string(b), old, new, 1)), 0o644)
}

func setup(t *testing.T) (*Runner, workspace.Workspace, *store.Store, string) {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil || testing.Short() {
		t.Skip("needs go toolchain")
	}
	ctx := context.Background()
	root := t.TempDir()
	repo := filepath.Join(root, "repos", "ledger-service")
	if err := os.MkdirAll(filepath.Dir(repo), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cp", "-r", "../../benchmarks/fixtures/payment-platform/ledger-service", repo).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	// Plant the bug the task must fix: an unbalanced settlement posting.
	if err := replaceIn(filepath.Join(repo, "internal/consumer/consumer.go"), "AmountCents: -ev.AmountCents", "AmountCents: ev.AmountCents"); err != nil {
		t.Fatal(err)
	}
	for _, a := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "i"}} {
		if _, err := gitops.Run(ctx, repo, a...); err != nil {
			t.Fatal(err)
		}
	}
	dbPath := filepath.Join(root, "state.db")
	s, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ws := workspace.Store{DB: s.DB}
	w, _ := ws.Create(ctx, "pp")
	if _, err := ws.AddRepo(ctx, w, repo, ""); err != nil {
		t.Fatal(err)
	}
	return nil, w, s, root
}

func newRunner(s *store.Store, root string, rt *scripted.Runtime, fr frontier.Provider) *Runner {
	cfg := config.Defaults()
	cfg.Frontier.RequireApproval = true
	cfg.Escalation.FailedAttempts = 2
	log := slog.New(slog.DiscardHandler)
	rec := telemetry.New(s.DB, log)
	return &Runner{DB: s.DB, Ledger: task.Ledger{DB: s.DB}, WS: workspace.Store{DB: s.DB}, Rec: rec,
		Agent: rt, Verify: &verify.Engine{Sandbox: sandbox.None{}, CacheDir: filepath.Join(root, "cache"), DB: s.DB, Rec: rec,
			Gitleaks: fakeGitleaks(root)},
		Frontier: fr, Approve: func(context.Context, frontier.Trigger, string, int) bool { return true },
		NewGateway: func(string, int) *inference.Gateway { return &inference.Gateway{Model: "m"} },
		Cfg:        cfg, Paths: config.Paths{Data: filepath.Join(root, "data")}, Model: "m", CtxSize: 65536, Log: log, Out: io.Discard}
}

const consumerFile = "ledger-service/internal/consumer/consumer.go"

// fakeGitleaks writes a secret scanner that finds nothing, so tests don't
// depend on gitleaks being installed (the full gate requires a scanner).
func fakeGitleaks(dir string) string {
	p := filepath.Join(dir, "fake-gitleaks")
	_ = os.WriteFile(p, []byte("#!/bin/sh\ncat >/dev/null\nexit 0\n"), 0o755)
	return p
}

func TestRunFailEscalateCrashResumeAndComplete(t *testing.T) {
	_, w, s, root := setup(t)
	defer s.Close()
	ctx := context.Background()

	wrongFix := func(ws, _ string) (string, error) {
		return "renamed variable", replaceIn(filepath.Join(ws, consumerFile), "var ev PaymentCharged", "var ev PaymentCharged // decoded event")
	}
	rt := &scripted.Runtime{Steps: []scripted.Step{wrongFix, wrongFix}}
	fr := &fakeFrontier{}
	r := newRunner(s, root, rt, fr)
	tk, err := r.Create(ctx, w, "Fix the unbalanced ledger posting in HandlePaymentCharged", nil, []string{"go test ./... passes"})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a crash after two attempts: the budget stops the first run.
	tk.Budget.MaxAttempts = 2
	if err := r.Ledger.Save(ctx, tk); err != nil {
		t.Fatal(err)
	}
	got, err := r.Run(ctx, tk.ID, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != task.StatusBlocked || got.AttemptCount != 2 {
		t.Fatalf("after first run: status=%s attempts=%d", got.Status, got.AttemptCount)
	}
	if len(fr.asked) != 1 || !strings.Contains(fr.asked[0], "ESCALATION Z2") || !strings.Contains(fr.asked[0], "go-test") {
		t.Fatalf("expected one Z2 escalation with verification evidence, got %d", len(fr.asked))
	}

	// "Restart": brand-new runner and runtime; only the DB, git and files survive.
	rightFix := func(ws, msg string) (string, error) {
		if !strings.Contains(msg, "resuming a task") || !strings.Contains(msg, "STRATEGIES ALREADY TRIED") {
			return "", os.ErrInvalid // resume pack must be rebuilt from the ledger
		}
		if err := addReproTest(ws); err != nil {
			return "", err
		}
		return "negated the settlement amount", replaceIn(filepath.Join(ws, consumerFile), "AmountCents: ev.AmountCents, Currency: ev.Currency},\n\t)", "AmountCents: -ev.AmountCents, Currency: ev.Currency},\n\t)")
	}
	rt2 := &scripted.Runtime{Steps: []scripted.Step{rightFix}}
	r2 := newRunner(s, root, rt2, fr)
	tk2, _ := r2.Ledger.Get(ctx, tk.ID)
	tk2.Budget.MaxAttempts = 5
	_ = r2.Ledger.Save(ctx, tk2)
	got, err = r2.Run(ctx, tk.ID, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != task.StatusCompleted || got.VerificationState != task.VerificationTaskVerified || got.Phase != task.PhaseReview {
		t.Fatalf("expected completed merge candidate, got status=%s phase=%s verify=%s; messages:\n%s", got.Status, got.Phase, got.VerificationState, strings.Join(rt2.Messages, "\n----\n"))
	}
	if rt2.Requests[0].Gateway == nil {
		t.Fatal("runner did not pass its metering gateway to the runtime")
	}
	strats, _ := r2.Ledger.Strategies(ctx, tk.ID)
	for _, st := range strats {
		if st.Outcome == "active" {
			t.Errorf("strategy %d left active: %+v", st.ID, st)
		}
	}
	if rt2.Resumes != 1 || got.Budget.SessionsResumed < 1 {
		t.Fatalf("session was not resumed: resumes=%d", rt2.Resumes)
	}
	// The fix is committed on the task branch; main is untouched.
	wts, _ := r2.Ledger.Worktrees(ctx, tk.ID)
	log, _ := gitops.Run(ctx, wts[0].Path, "log", "--oneline", "main..HEAD")
	if !strings.Contains(log, "attempt 3") {
		t.Fatalf("checkpoint commits missing: %s", log)
	}
	mainSrc, _ := gitops.Run(ctx, wts[0].RepoPath, "show", "main:internal/consumer/consumer.go")
	if strings.Contains(mainSrc, "-ev.AmountCents") {
		t.Fatal("main branch was modified")
	}
	// Z2 (repeated failure) in the first run, then Z3 (pre-merge review: the
	// change touches ledger code) in the second.
	rows, _ := s.DB.QueryContext(ctx, `SELECT trigger, outcome FROM escalations WHERE task_id = ? AND status = 'answered' ORDER BY id`, tk.ID)
	var got2 []string
	for rows.Next() {
		var trig, outcome string
		_ = rows.Scan(&trig, &outcome)
		got2 = append(got2, trig+"="+outcome)
	}
	rows.Close()
	if strings.Join(got2, ",") != "Z2=helped,Z3=helped" {
		t.Fatalf("escalations = %v", got2)
	}
	evs, _ := telemetry.Events(ctx, s.DB, tk.ID, 0, 1000)
	kinds := map[string]int{}
	for _, e := range evs {
		kinds[e.Kind]++
	}
	for _, k := range []string{"task.created", "context.pack", "agent.turn", "verify.result", "frontier.answered", "task.blocked", "task.completed", "agent.session"} {
		if kinds[k] == 0 {
			t.Errorf("audit log missing %s (have %v)", k, kinds)
		}
	}
}

// TestVerifyAppliesHiddenPatch: SWE-bench-style hidden acceptance. The base
// test asserts the buggy behaviour, so it fails once the agent's fix lands;
// the hidden test patch asserts the post-fix behaviour. ApplyHidden applies
// that patch to the worktree just before the verify runs, so the verify
// exercises the post-fix test and the task completes verified instead of
// escalating on the base test the fix just invalidated (owner decision
// 2026-12-14: "verify applies the hidden patch too").
func TestVerifyAppliesHiddenPatch(t *testing.T) {
	_, w, s, root := setup(t)
	defer s.Close()
	ctx := context.Background()

	repoDir := filepath.Join(root, "repos", "ledger-service")
	testFile := filepath.Join(repoDir, "internal", "consumer", "consumer_test.go")
	// The base test asserts the buggy settlement (+500): it passes before the
	// fix and fails after it — the tension ApplyHidden resolves.
	if err := replaceIn(testFile, "-500 {\n\t\tt.Fatalf(\"settlement", "500 {\n\t\tt.Fatalf(\"settlement"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitops.Run(ctx, repoDir, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitops.Run(ctx, repoDir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "base test"); err != nil {
		t.Fatal(err)
	}
	// The hidden test patch (the post-fix assertion), generated with git so
	// its context is exact.
	if err := replaceIn(testFile, "SettlementAccount); got != 500", "SettlementAccount); got != -500"); err != nil {
		t.Fatal(err)
	}
	patch, err := gitops.Run(ctx, repoDir, "diff", "HEAD", "--", "internal/consumer/consumer_test.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(patch, "-500") || !strings.Contains(patch, "got != 500") {
		t.Fatalf("hidden patch lacks the expected change:\n%s", patch)
	}
	t.Logf("hidden patch:\n%s", patch)
	// Restore the base test in the repo; the worktree checks out the base.
	if err := replaceIn(testFile, "SettlementAccount); got != -500", "SettlementAccount); got != 500"); err != nil {
		t.Fatal(err)
	}

	rightFix := func(ws, _ string) (string, error) {
		return "negated the settlement amount", replaceIn(filepath.Join(ws, consumerFile),
			"AmountCents: ev.AmountCents, Currency: ev.Currency},\n\t)",
			"AmountCents: -ev.AmountCents, Currency: ev.Currency},\n\t)")
	}
	rt := &scripted.Runtime{Steps: []scripted.Step{rightFix}}
	r := newRunner(s, root, rt, nil)
	tk, err := r.Create(ctx, w, "Fix the unbalanced ledger posting in HandlePaymentCharged", nil, []string{"go test ./... passes"})
	if err != nil {
		t.Fatal(err)
	}
	var applied int
	applyHidden := func(ctx context.Context, repoName, worktreePath, base string) error {
		if repoName != "ledger-service" {
			return nil
		}
		// Reset the patched file to its base state first (mirrors
		// applyHiddenPatch) so re-applying on a later attempt is a no-op.
		if _, err := gitops.Run(ctx, worktreePath, "checkout", base, "--", "internal/consumer/consumer_test.go"); err != nil {
			return err
		}
		f, err := os.CreateTemp("", "hidden-*.patch")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		if _, err := f.WriteString(patch + "\n"); err != nil { // gitops.Run trims the trailing newline; git apply needs it
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		if _, err := gitops.Run(ctx, worktreePath, "apply", "--whitespace=nowarn", f.Name()); err != nil {
			return err
		}
		applied++
		return nil
	}
	got, err := r.Run(ctx, tk.ID, RunOptions{ApplyHidden: applyHidden})
	if err != nil {
		t.Fatal(err)
	}
	if applied == 0 {
		t.Fatal("ApplyHidden was never called — the verify would have run the base test")
	}
	// The targeted verify ran the post-fix hidden test (ApplyHidden applied it
	// to the worktree before verification) and passed: the agent's correct fix
	// is verified, instead of the verify failing on the base test it invalidated.
	if !passedVerify(ctx, s, tk.ID, "targeted") {
		t.Fatalf("targeted verify did not pass — ApplyHidden did not let the verify see the post-fix test (status=%s verify=%s)", got.Status, got.VerificationState)
	}

	// Counter-case: without ApplyHidden the verify runs the base test, which the
	// fix just invalidated — it fails and never reports a passed verify.
	tk2, err := r.Create(ctx, w, "Fix the unbalanced ledger posting in HandlePaymentCharged", nil, []string{"go test ./... passes"})
	if err != nil {
		t.Fatal(err)
	}
	rt2 := &scripted.Runtime{Steps: []scripted.Step{rightFix}}
	r2 := newRunner(s, root, rt2, nil)
	if _, err := r2.Run(ctx, tk2.ID, RunOptions{}); err != nil {
		t.Fatal(err)
	}
	if passedVerify(ctx, s, tk2.ID, "targeted") {
		t.Fatalf("without ApplyHidden the targeted verify should fail on the base test, but it passed")
	}
}

// passedVerify reports whether a verify.result event of the given scope passed
// for the task.
func passedVerify(ctx context.Context, s *store.Store, taskID, scope string) bool {
	evs, _ := telemetry.Events(ctx, s.DB, taskID, 0, 1000)
	for _, e := range evs {
		if e.Kind != "verify.result" {
			continue
		}
		var v struct {
			Scope  string `json:"scope"`
			Passed bool   `json:"passed"`
		}
		if json.Unmarshal(e.Data, &v) == nil && v.Scope == scope && v.Passed {
			return true
		}
	}
	return false
}

// TestContractCheck: the agent changes the event producer only; the
// cross-service analyzer finds the consumer in another task repository and
// the runner asks for one targeted contract-check round before completing.
func TestContractCheck(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil || testing.Short() {
		t.Skip("needs go toolchain")
	}
	ctx := context.Background()
	root := t.TempDir()
	s, err := store.Open(ctx, filepath.Join(root, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ws := workspace.Store{DB: s.DB}
	w, _ := ws.Create(ctx, "pp")
	for _, name := range []string{"payment-service", "ledger-service"} {
		dir := filepath.Join(root, "repos", name)
		_ = os.MkdirAll(filepath.Dir(dir), 0o755)
		if out, err := exec.Command("cp", "-r", "../../benchmarks/fixtures/payment-platform/"+name, dir).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
		for _, a := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "i"}} {
			if _, err := gitops.Run(ctx, dir, a...); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := ws.AddRepo(ctx, w, dir, name); err != nil {
			t.Fatal(err)
		}
	}
	touchProducer := func(wsDir, _ string) (string, error) {
		return "documented the producer", replaceIn(filepath.Join(wsDir, "payment-service/internal/events/kafka.go"),
			"// PaymentCharged publishes", "// PaymentCharged (v2 schema) publishes")
	}
	checked := func(wsDir, msg string) (string, error) {
		if !strings.Contains(msg, "Contract check") || !strings.Contains(msg, "ledger-service") || !strings.Contains(msg, "topic payments.charged") {
			return "", os.ErrInvalid
		}
		return "consumer unaffected", nil
	}
	rt := &scripted.Runtime{Steps: []scripted.Step{touchProducer, checked}}
	r := newRunner(s, root, rt, nil)
	r.CrossService = true
	tk, err := r.Create(ctx, w, "Document the payment event schema in payment-service", []string{"payment-service", "ledger-service"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Run(ctx, tk.ID, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// A documentation change has no behavioural test: one evidence request,
	// then an honest tests_green (unverified) result.
	if got.Status != task.StatusCompleted || len(rt.Messages) != 3 || got.VerificationState != task.VerificationTestsGreen ||
		!strings.Contains(rt.Messages[2], "nothing yet shows") {
		t.Fatalf("status=%s verify=%s messages=%d\n%s", got.Status, got.VerificationState, len(rt.Messages), strings.Join(rt.Messages, "\n---\n"))
	}
	if !strings.Contains(rt.Messages[0], "CROSS-SERVICE CONTRACTS") || !strings.Contains(rt.Messages[0], "topic payments.charged") {
		t.Fatalf("initial pack lacks contracts:\n%s", rt.Messages[0])
	}
}

// flakyNav is a navigator that works, then dies (as when Serena crashes).
type flakyNav struct {
	dead              bool
	finds             int
	ignored, released []string
}

func (n *flakyNav) Name() string { return "flaky" }
func (n *flakyNav) FindSymbol(_ context.Context, root, name string, _ repointel.FindOptions) ([]repointel.Symbol, error) {
	n.finds++
	if n.dead {
		return nil, fmt.Errorf("%w: serena exited", repointel.ErrUnavailable)
	}
	return []repointel.Symbol{{NamePath: name, Kind: "Method", File: "internal/consumer/consumer.go", StartLine: 1, EndLine: 2, Body: "// from serena " + root}}, nil
}
func (n *flakyNav) References(context.Context, string, repointel.Symbol) ([]repointel.Reference, error) {
	if n.dead {
		return nil, repointel.ErrUnavailable
	}
	return nil, nil
}
func (n *flakyNav) Implementations(context.Context, string, repointel.Symbol) ([]repointel.Symbol, error) {
	return nil, repointel.ErrUnavailable
}
func (n *flakyNav) Ignore(root string, _ []string) { n.ignored = append(n.ignored, root) }
func (n *flakyNav) Release(roots ...string)        { n.released = append(n.released, roots...) }

// TestNavigatorFailureDoesNotBlockTask: Serena answers for the task
// worktree, dies mid-task, and the task still completes.
func TestNavigatorFailureDoesNotBlockTask(t *testing.T) {
	_, w, s, root := setup(t)
	defer s.Close()
	ctx := context.Background()
	nav := &flakyNav{}
	var packs []string
	wrongFix := func(ws, msg string) (string, error) {
		packs = append(packs, msg)
		nav.dead = true // Serena crashes after the first pack
		return "renamed variable", replaceIn(filepath.Join(ws, consumerFile), "var ev PaymentCharged", "var ev PaymentCharged // decoded event")
	}
	rightFix := func(ws, msg string) (string, error) {
		packs = append(packs, msg)
		return "negated the settlement amount", replaceIn(filepath.Join(ws, consumerFile), "AmountCents: ev.AmountCents, Currency: ev.Currency},\n\t)", "AmountCents: -ev.AmountCents, Currency: ev.Currency},\n\t)")
	}
	r := newRunner(s, root, &scripted.Runtime{Steps: []scripted.Step{wrongFix, rightFix}}, nil)
	r.Nav = nav
	tk, err := r.Create(ctx, w, "Fix the unbalanced ledger posting in HandlePaymentCharged", nil, []string{"go test ./... passes"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Run(ctx, tk.ID, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != task.StatusCompleted {
		t.Fatalf("status %s", got.Status)
	}
	wts, _ := r.Ledger.Worktrees(ctx, tk.ID)
	if len(packs) != 2 || !strings.Contains(packs[0], "// from serena "+wts[0].Path) {
		t.Fatalf("first pack must carry Serena context from the task worktree %s", wts[0].Path)
	}
	if strings.Contains(packs[1], "from serena") || nav.finds < 2 {
		t.Fatalf("second pack must be built without Serena after it died (finds=%d)", nav.finds)
	}
	if len(nav.ignored) != 1 || nav.ignored[0] != wts[0].Path || len(nav.released) != 1 || nav.released[0] != wts[0].Path {
		t.Fatalf("ignore/release not applied to the task worktree: %+v", nav)
	}
}
