// Package verify is the deterministic verification engine. The LLM is never
// the judge of its own work: stages are commands with exit codes, run in the
// sandbox, with structured and persisted results.
package verify

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/akynte/boundedcode/internal/buildinfo"
	"github.com/akynte/boundedcode/internal/config"
	"github.com/akynte/boundedcode/internal/gitops"
	"github.com/akynte/boundedcode/internal/policy"
	"github.com/akynte/boundedcode/internal/sandbox"
	"github.com/akynte/boundedcode/internal/telemetry"
)

// Scope selects which stages run.
type Scope string

// Scopes.
const (
	// Targeted runs fast, impact-selected checks during iteration.
	Targeted Scope = "targeted"
	// Full is the merge-candidate gate.
	Full Scope = "full"
)

// Stage is one verification step.
type Stage struct {
	Name string `yaml:"name"`
	// Run is argv. Placeholders: {packages} (impact-selected Go packages or
	// ./... in full scope); {changed} (the change's files, relative to the
	// stage's directory; per-file checks such as formatting judge only what
	// the change touched).
	Run []string `yaml:"run"`
	// Scope: targeted, full, or always (default).
	Scope   string          `yaml:"scope"`
	Timeout config.Duration `yaml:"timeout"`
	// Optional stages are skipped (not failed) when their tool is missing.
	Optional bool `yaml:"optional"`
	// Requires lists files that must exist for the stage to apply (e.g. go.mod).
	Requires []string `yaml:"requires"`
	// Tests marks a stage that runs tests; behavioural evidence reruns such
	// stages on the base commit with the change's tests (see delta.go).
	// Without it, a stage whose name or command mentions "test" counts.
	Tests bool `yaml:"tests"`
	// Dir is the directory the stage runs in, relative to the repository
	// root (a project inside a monorepo); Requires are relative to it, and
	// {packages} lists the packages under it. "" is the root.
	Dir string `yaml:"dir,omitempty"`
	// Kind is the layer the stage serves (kinds.go): syntax, build, test,
	// lint; "" infers it from the name.
	Kind string `yaml:"kind,omitempty"`

	preset bool // built in (presetFor): Tests is authoritative
}

// Config is a repository's verification configuration
// (.boundedcode/verification.yaml, or a preset chosen by language).
type Config struct {
	Version int     `yaml:"version"`
	Stages  []Stage `yaml:"stages"`
	// MaxChangedFiles bounds diff scope (0 = 200).
	MaxChangedFiles int `yaml:"max_changed_files"`
	// DenyPaths are extra workspace-relative globs the change must not touch.
	DenyPaths []string `yaml:"deny_paths"`

	preset bool // chosen by language, not configured by the repository
}

// StageResult is the outcome of one stage.
type StageResult struct {
	Name   string `json:"name"`
	Status string `json:"status"` // pass | fail | skipped | error
	// Cause says why a stage did not pass: "code" (the project's own
	// build or tests failed), "missing tool", "timeout" (not verified:
	// the change or the environment may be slow), "environment" (the
	// sandbox or engine). "" for a stage that passed.
	Cause      string `json:"cause,omitempty"`
	ExitCode   int    `json:"exit_code"`
	DurationMS int64  `json:"duration_ms"`
	Command    string `json:"command"`
	Output     string `json:"output,omitempty"` // tail, redacted
	// Digest are the failure-identifying lines of the whole output
	// (FailureDigest), for failed stages.
	Digest string `json:"digest,omitempty"`
}

// Result is one verification run of one repository.
type Result struct {
	ID         int64         `json:"id"`
	Repository string        `json:"repository"`
	Scope      Scope         `json:"scope"`
	Passed     bool          `json:"passed"`
	Stages     []StageResult `json:"stages"`
	Started    time.Time     `json:"started"`
	Duration   time.Duration `json:"duration_ns"`
	Packages   []string      `json:"packages,omitempty"`
	// Integrity are the ways the change may weaken verification
	// (integrity.go); blocking ones also fail the test-integrity stage.
	Integrity []IntegrityFinding `json:"integrity,omitempty"`
}

// Failures returns the failing stages.
func (r Result) Failures() []StageResult {
	var out []StageResult
	for _, s := range r.Stages {
		if s.Status == "fail" || s.Status == "error" {
			out = append(out, s)
		}
	}
	return out
}

// Signature is a stable fingerprint of the failure set, used to detect loops
// (the same failure repeating across attempts).
func (r Result) Signature() string {
	var parts []string
	for _, f := range r.Failures() {
		parts = append(parts, f.Name+":"+f.Headline())
	}
	return strings.Join(parts, "|")
}

// Engine runs verification.
type Engine struct {
	Sandbox sandbox.Sandbox
	// CacheDir holds per-task build caches mounted into the sandbox.
	CacheDir string
	// GoModCache is mounted read-only so builds work with --network none.
	GoModCache string
	// Packages are the host's other package caches (Cargo, Maven, Gradle),
	// likewise read-only (see sandbox.PackageCaches).
	Packages sandbox.PackageCaches
	DB       *sql.DB
	Rec      *telemetry.Recorder
	// Gitleaks is the secret scanner binary ("" = gitleaks on PATH).
	Gitleaks string

	// engineCheck caches the sandbox's diagnosis of a failed stage start
	// (engineCheckTTL), so a daemon that hangs costs one probe, not one per
	// stage.
	engineMu      sync.Mutex
	engineChecked time.Time
	engineErr     error
}

// engineCheckTTL is how long a sandbox diagnosis is reused.
const engineCheckTTL = time.Minute

// checkSandbox diagnoses the sandbox (nil: ready, or not diagnosable),
// reusing a recent result.
func (e *Engine) checkSandbox(ctx context.Context) error {
	c, ok := e.Sandbox.(sandbox.Checker)
	if !ok {
		return nil
	}
	e.engineMu.Lock()
	defer e.engineMu.Unlock()
	if !e.engineChecked.IsZero() && time.Since(e.engineChecked) < engineCheckTTL {
		return e.engineErr
	}
	err := c.Check(ctx)
	if ctx.Err() != nil {
		return err // cancelled: do not cache
	}
	e.engineChecked, e.engineErr = time.Now(), err
	return err
}

// RepoTarget identifies what to verify.
type RepoTarget struct {
	Name     string
	Worktree string
	Base     string // base commit for diff scope
	TaskID   string
	// Source is the repository's own checkout (from the task ledger, never
	// derived from the agent-writable worktree). Dependencies installed there
	// (node_modules) are mounted read-only into the worktree's sandbox.
	Source string
	// Changed are the change's files (repository-relative), for stages
	// that use {changed}; Run sets them.
	Changed []string
}

// ConfigPath is the repository-relative verification config.
const ConfigPath = ".boundedcode/verification.yaml"

// LoadConfig returns the verification config of a task worktree. It is read
// from the base commit, never from the worktree: the agent can write the
// worktree, and must not be able to redefine how its own work is judged.
// Without a config at base, the language preset for the files at base is
// used. An empty base (no task context) falls back to the working tree.
func LoadConfig(ctx context.Context, worktree, base string) (Config, error) {
	var (
		b   []byte
		err error
	)
	if base == "" {
		b, err = os.ReadFile(filepath.Join(worktree, ConfigPath))
	} else {
		var out string
		out, err = gitops.Run(ctx, worktree, "cat-file", "blob", base+":"+ConfigPath)
		b = []byte(out)
		if err != nil && !blobMissing(ctx, worktree, base, ConfigPath) {
			return Config{}, fmt.Errorf("read %s at %s: %w", ConfigPath, short(base), err)
		}
		if err != nil {
			err = os.ErrNotExist
		}
	}
	if err == nil {
		var c Config
		if err := config.DecodeStrict(b, &c); err != nil {
			return c, fmt.Errorf("%s: %w", ConfigPath, err)
		}
		return c, c.validate()
	}
	if !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}
	files, err := baseFiles(ctx, worktree, base)
	if err != nil {
		return Config{}, err
	}
	return presetFor(files), nil
}

func blobMissing(ctx context.Context, worktree, base, path string) bool {
	_, err := gitops.Run(ctx, worktree, "cat-file", "-e", base+":"+path)
	if err == nil {
		return false
	}
	// cat-file -e fails both for a missing path and a bad commit; tell them apart.
	_, cerr := gitops.Run(ctx, worktree, "cat-file", "-e", base+"^{commit}")
	return cerr == nil
}

// baseFiles lists the repository files at base (or in the working tree when
// base is empty).
func baseFiles(ctx context.Context, worktree, base string) (map[string]bool, error) {
	files := map[string]bool{}
	var out string
	var err error
	if base == "" {
		// The tracked files, or the root's marker files outside a repository.
		if out, err = gitops.Run(ctx, worktree, "ls-files"); err != nil {
			ents, _ := os.ReadDir(worktree)
			for _, e := range ents {
				files[e.Name()] = true
			}
			return files, nil
		}
	} else if out, err = gitops.Run(ctx, worktree, "ls-tree", "-r", "--name-only", base); err != nil {
		return nil, err
	}
	for f := range strings.SplitSeq(out, "\n") {
		if f != "" {
			files[f] = true
		}
	}
	return files, nil
}

func short(sha string) string { return sha[:min(len(sha), 12)] }

func (c Config) validate() error {
	for _, s := range c.Stages {
		if s.Name == "" || len(s.Run) == 0 {
			return fmt.Errorf("verification stage needs name and run: %+v", s)
		}
		switch s.Scope {
		case "", "always", "targeted", "full":
		default:
			return fmt.Errorf("stage %s: invalid scope %q", s.Name, s.Scope)
		}
		if err := policy.CheckCommand(s.Run); err != nil {
			return fmt.Errorf("stage %s: %w", s.Name, err)
		}
		if err := validStageDir(s.Dir); err != nil {
			return fmt.Errorf("stage %s: %w", s.Name, err)
		}
	}
	return nil
}

// validStageDir accepts "" (the root) or a clean, relative, slash-separated
// path that stays inside the repository.
func validStageDir(dir string) error {
	if dir == "" {
		return nil
	}
	if path.IsAbs(dir) || strings.Contains(dir, `\`) || path.Clean(dir) != dir || dir == "." || dir == ".." || strings.HasPrefix(dir, "../") {
		return fmt.Errorf("dir %q must be a clean relative path inside the repository", dir)
	}
	return nil
}

// stageDir is the directory a stage runs in, refusing one that leaves the
// worktree through a symbolic link.
func stageDir(worktree, dir string) (string, error) {
	if dir == "" {
		return worktree, nil
	}
	if err := validStageDir(dir); err != nil {
		return "", err
	}
	abs := filepath.Join(worktree, filepath.FromSlash(dir))
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(worktree)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(root, real); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("dir %q leaves the repository", dir)
	}
	return abs, nil
}

// stageFiles maps the change's repository-relative files to a stage
// running in dir: the files under it, relative to it.
func stageFiles(dir string, files []string) []string {
	var out []string
	for _, f := range files {
		f = filepath.ToSlash(f)
		if dir == "" {
			out = append(out, f)
		} else if rest, ok := strings.CutPrefix(f, dir+"/"); ok {
			out = append(out, rest)
		}
	}
	return out
}

// stagePackages maps repository-relative {packages} arguments to a stage
// running in dir: packages under dir become relative to it, packages
// elsewhere are dropped (all of the project's run when none is left), and
// flags pass through (-run takes a value).
func stagePackages(dir string, args []string) []string {
	if dir == "" {
		return args
	}
	prefix := "./" + dir
	var out []string
	pkgs := 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-run" && i+1 < len(args):
			out = append(out, a, args[i+1])
			i++
		case strings.HasPrefix(a, "-"):
			out = append(out, a)
		case a == "./..." || a == prefix+"/...":
			out = append(out, "./...")
			pkgs++
		case a == prefix:
			out = append(out, ".")
			pkgs++
		case strings.HasPrefix(a, prefix+"/"):
			out = append(out, "./"+strings.TrimPrefix(a, prefix+"/"))
			pkgs++
		}
	}
	if pkgs == 0 {
		out = append(out, "./...")
	}
	return out
}

// Run verifies one repository at the given scope. Built-in stages
// (diff-scope, secret-scan) always run.
func (e *Engine) Run(ctx context.Context, t RepoTarget, scope Scope) (Result, error) {
	cfg, err := LoadConfig(ctx, t.Worktree, t.Base)
	if err != nil {
		return Result{}, err
	}
	res := Result{Repository: t.Name, Scope: scope, Started: time.Now().UTC(), Passed: true}
	changed, err := gitops.ChangedFiles(ctx, t.Worktree, t.Base)
	if err != nil {
		return res, err
	}
	t.Changed = changed
	res.Stages = append(res.Stages, diffScope(changed, cfg))
	res.Integrity = e.Integrity(ctx, t, changed)
	res.Stages = append(res.Stages, integrityStage(res.Integrity))
	res.Stages = append(res.Stages, e.secretScan(ctx, t, scope))
	if st, ok := e.buildTagsStage(ctx, t, changed); ok {
		res.Stages = append(res.Stages, st)
	}

	packages := []string{"./..."}
	if scope == Targeted {
		if pk, err := e.goImpactedPackages(ctx, t, changed); err == nil && len(pk) > 0 {
			packages = pk
		}
	}
	res.Packages = packages
	before, snapErr := snapshotWorktree(ctx, t.Worktree)
	if snapErr != nil {
		res.Stages = append(res.Stages, sideEffectsStage(nil, fmt.Errorf("snapshot before verification: %w", snapErr)))
	} else {
		for _, st := range cfg.Stages {
			if st.Scope == "full" && scope != Full || st.Scope == "targeted" && scope != Targeted {
				continue
			}
			res.Stages = append(res.Stages, e.runStage(ctx, t, st, packages))
		}
		if cfg.preset && !cfg.runsTests() {
			// Say so instead of passing silently with nothing tested.
			res.Stages = append(res.Stages, StageResult{Name: "tests", Status: "skipped", Command: "(built-in)",
				Output: "no test runner was found for this repository's languages; add stages to " + ConfigPath + " to run its tests"})
		}
		// Undo what the stages changed (see sideeffects.go).
		undone, err := undoSideEffects(ctx, t.Worktree, before)
		if err != nil || len(undone) > 0 {
			res.Stages = append(res.Stages, sideEffectsStage(undone, err))
			e.Rec.Emit(ctx, t.TaskID, "verify.side_effects", map[string]any{"repo": t.Name, "undone": len(undone), "error": errString(err)})
		}
	}
	for _, s := range res.Stages {
		if s.Status == "fail" || s.Status == "error" {
			res.Passed = false
		}
	}
	res.Duration = time.Since(res.Started)
	if e.DB != nil {
		b, _ := json.Marshal(res.Stages)
		r, err := e.DB.ExecContext(ctx, `INSERT INTO verification_runs(task_id, repository, scope, passed, stages, started_at, duration_ms) VALUES(?,?,?,?,?,?,?)`,
			t.TaskID, t.Name, string(scope), res.Passed, string(b), res.Started.Format(time.RFC3339Nano), res.Duration.Milliseconds())
		if err != nil {
			return res, err
		}
		res.ID, _ = r.LastInsertId()
	}
	e.Rec.Emit(ctx, t.TaskID, "verify.result", map[string]any{"repo": t.Name, "scope": scope, "passed": res.Passed,
		"failures": names(res.Failures()), "ms": res.Duration.Milliseconds()})
	return res, nil
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func names(s []StageResult) []string {
	var out []string
	for _, x := range s {
		out = append(out, x.Name)
	}
	return out
}

func diffScope(changed []string, cfg Config) StageResult {
	sr := StageResult{Name: "diff-scope", Status: "pass", Command: "(built-in)"}
	limit := cfg.MaxChangedFiles
	if limit == 0 {
		limit = 200
	}
	var problems []string
	if len(changed) > limit {
		problems = append(problems, fmt.Sprintf("%d files changed (limit %d)", len(changed), limit))
	}
	for _, f := range changed {
		if policy.IsSecretPath(f) {
			problems = append(problems, "touches secret path: "+f)
		}
		if policy.IsProtectedPath(f) {
			problems = append(problems, "touches protected path: "+f+" (verification, CI and ownership config cannot be changed by a task)")
		}
		for _, g := range cfg.DenyPaths {
			if ok, _ := filepath.Match(g, f); ok {
				problems = append(problems, "touches denied path: "+f)
			}
		}
	}
	if len(problems) > 0 {
		sr.Status, sr.ExitCode, sr.Output = "fail", 1, strings.Join(problems, "\n")
	}
	return sr
}

// secretScan pipes the task diff to gitleaks on the host (it never needs the
// network). Without gitleaks it is skipped during iteration but is an error
// in the full gate: a merge candidate is never produced unscanned.
func (e *Engine) secretScan(ctx context.Context, t RepoTarget, scope Scope) StageResult {
	sr := StageResult{Name: "secret-scan", Command: "git diff | gitleaks stdin"}
	name := e.Gitleaks
	if name == "" {
		name = "gitleaks"
	}
	bin, err := exec.LookPath(name)
	if err != nil {
		sr.Status, sr.Output = "skipped", "gitleaks not installed"
		if scope == Full {
			sr.Status, sr.Output = "error", "gitleaks not installed: the full gate requires a secret scan (run `"+buildinfo.Command()+" setup --only tools` to install it)"
		}
		return sr
	}
	diff, err := gitops.Diff(ctx, t.Worktree, t.Base, false)
	if err != nil {
		sr.Status, sr.Output = "error", err.Error()
		return sr
	}
	start := time.Now()
	cmd := exec.CommandContext(ctx, bin, "stdin", "--no-banner", "--redact", "--exit-code", "1")
	cmd.Stdin = strings.NewReader(diff)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	sr.DurationMS = time.Since(start).Milliseconds()
	sr.Output = tail(telemetry.Redact(out.String()), 3000)
	var ee *exec.ExitError
	switch {
	case err == nil:
		sr.Status = "pass"
	case errors.As(err, &ee) && ee.ExitCode() == 1:
		sr.Status, sr.ExitCode = "fail", 1
	default:
		sr.Status = "error"
	}
	return sr
}

func (e *Engine) runStage(ctx context.Context, t RepoTarget, st Stage, packages []string) StageResult {
	sr, _ := e.runStageFull(ctx, t, st, packages)
	return sr
}

// runStageFull is runStage that also returns the stage's whole (redacted)
// output; StageResult keeps only its tail.
func (e *Engine) runStageFull(ctx context.Context, t RepoTarget, st Stage, packages []string) (StageResult, string) {
	sr := StageResult{Name: st.Name}
	full := ""
	dir := t.Worktree
	if st.Dir != "" {
		if _, err := os.Stat(filepath.Join(t.Worktree, filepath.FromSlash(st.Dir))); err != nil {
			if t.Base != "" && !blobMissing(ctx, t.Worktree, t.Base, st.Dir) {
				sr.Status, sr.ExitCode, sr.Output = "fail", 1, st.Dir+" exists at the base commit but was removed by the change"
				return sr, full
			}
			sr.Status, sr.Output = "skipped", "missing "+st.Dir
			return sr, full
		}
		d, err := stageDir(t.Worktree, st.Dir)
		if err != nil {
			sr.Status, sr.Output = "error", err.Error()
			return sr, full
		}
		dir = d
	}
	for _, req := range st.Requires {
		if _, err := os.Stat(filepath.Join(dir, req)); err != nil {
			// A stage that applied at base cannot be switched off by deleting
			// its required file.
			if t.Base != "" && !blobMissing(ctx, t.Worktree, t.Base, path.Join(st.Dir, req)) {
				sr.Status, sr.ExitCode, sr.Output = "fail", 1, path.Join(st.Dir, req)+" exists at the base commit but was removed by the change"
				return sr, full
			}
			sr.Status, sr.Output = "skipped", "missing "+path.Join(st.Dir, req)
			return sr, full
		}
	}
	var argv []string
	for _, a := range st.Run {
		if a == "{packages}" {
			argv = append(argv, stagePackages(st.Dir, packages)...)
			continue
		}
		if a == "{changed}" {
			argv = append(argv, stageFiles(st.Dir, t.Changed)...)
			continue
		}
		argv = append(argv, a)
	}
	sr.Command = strings.Join(argv, " ")
	if err := policy.CheckCommand(argv); err != nil {
		sr.Status, sr.Output = "error", err.Error()
		return sr, full
	}
	spec, err := e.specIn(t, dir, argv)
	if err != nil {
		sr.Status, sr.Output = "error", err.Error()
		return sr, full
	}
	return e.execStage(ctx, st, argv, spec, sr)
}

// Causes of a stage that did not pass.
const (
	CauseCode        = "code"
	CauseMissingTool = "missing tool"
	CauseTimeout     = "timeout"
	CauseEnvironment = "environment"
	// CauseIntegrity: the change redefines how its own tests run.
	CauseIntegrity = "integrity"
)

// execStage runs a stage's expanded command with a prepared sandbox spec and
// classifies the outcome.
func (e *Engine) execStage(ctx context.Context, st Stage, argv []string, spec sandbox.Spec, sr StageResult) (StageResult, string) {
	full := ""
	timeout := st.Timeout.D()
	if timeout == 0 {
		timeout = 10 * time.Minute
	}
	sctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd, err := e.Sandbox.Command(sctx, spec)
	if err != nil {
		sr.Status, sr.Output = "error", err.Error()
		return sr, full
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 10 * time.Second
	start := time.Now()
	err = cmd.Run()
	sr.DurationMS = time.Since(start).Milliseconds()
	full = telemetry.Redact(out.String())
	sr.Output = tail(full, 6000)
	var ee *exec.ExitError
	switch {
	case err == nil:
		sr.Status = "pass"
	case errors.Is(err, exec.ErrNotFound) && e.Sandbox.Isolated():
		// The container engine itself is missing: an environment error,
		// never the stage's tool, and never skipped.
		sr.Status, sr.Cause, sr.Output = "error", CauseEnvironment, e.engineMissing(ctx, err)
	case errors.Is(err, exec.ErrNotFound):
		// Host execution (sandbox none) of a tool that is not installed.
		sr.Cause = CauseMissingTool
		if st.Optional {
			sr.Status, sr.Output = "skipped", argv[0]+" not installed"
		} else {
			sr.Status, sr.Output = "error", argv[0]+" not installed (required by stage "+st.Name+")"
		}
	case sctx.Err() != nil:
		sr.Status, sr.Cause, sr.Output = "fail", CauseTimeout, "timeout after "+timeout.String()+" (not verified)\n"+sr.Output
	case errors.As(err, &ee) && ee.ExitCode() == 125 && e.Sandbox.Isolated():
		sr.ExitCode = ee.ExitCode()
		// The engine could not start the stage (daemon down, image missing):
		// an environment error, not the change's fault. Either way the
		// stage does not pass.
		if msg, ok := e.engineFailure(ctx, err, full); ok {
			sr.Status, sr.Cause, sr.Output = "error", CauseEnvironment, msg+"\n"+sr.Output
		} else {
			sr.Status, sr.Cause = "fail", CauseCode
		}
	case errors.As(err, &ee):
		sr.ExitCode = ee.ExitCode()
		// 127 = command not found (in the sandbox, docker reports 127 too):
		// the tool is missing, which says nothing about the code.
		notFound := sr.ExitCode == 127 || strings.Contains(sr.Output, "executable file not found")
		switch {
		case notFound && st.Optional:
			sr.Status, sr.Cause = "skipped", CauseMissingTool
		case notFound:
			sr.Status, sr.Cause = "error", CauseMissingTool
		default:
			sr.Status, sr.Cause = "fail", CauseCode
		}
	default:
		sr.Status = "error"
	}
	if sr.Status == "fail" || sr.Status == "error" {
		sr.Digest = FailureDigest(full, 3000)
		if hint := foreignDependencyHint(full, e.Sandbox); hint != "" {
			sr.Output = hint + "\n" + sr.Output
			sr.Digest = hint + "\n" + sr.Digest
		}
	}
	return sr, full
}

// engineFailure explains a stage that exited 125 in a container sandbox
// when the engine, not the stage, failed: the engine is not ready, or its
// own error is what the stage printed. A stage's own exit 125 stays a
// failure (ok false).
func (e *Engine) engineFailure(ctx context.Context, runErr error, output string) (string, bool) {
	if _, ok := e.Sandbox.(sandbox.Checker); !ok {
		return "", false
	}
	if err := e.checkSandbox(ctx); err != nil {
		return "sandbox unavailable: " + err.Error(), true
	}
	if sandbox.EngineFailure(e.Sandbox.Name(), 125, output) {
		return "container engine " + e.Sandbox.Name() + " could not run the stage: " + runErr.Error(), true
	}
	return "", false
}

// engineMissing explains a container sandbox whose engine binary is not
// installed, with its fix when the engine can be diagnosed.
func (e *Engine) engineMissing(ctx context.Context, runErr error) string {
	if err := e.checkSandbox(ctx); err != nil {
		return "sandbox unavailable: " + err.Error()
	}
	return "sandbox " + e.Sandbox.Name() + " could not run the stage: " + runErr.Error()
}

func (e *Engine) spec(t RepoTarget, argv []string) (sandbox.Spec, error) {
	return e.specIn(t, t.Worktree, argv)
}

// specIn is spec for a command run in workdir, a directory inside the
// worktree.
func (e *Engine) specIn(t RepoTarget, workdir string, argv []string) (sandbox.Spec, error) {
	mounts := []sandbox.Mount{{Host: t.Worktree, Target: t.Worktree}}
	env := map[string]string{"GOFLAGS": "-buildvcs=false", "GOTOOLCHAIN": "local", "CI": "1"}
	if common, err := gitops.CommonDir(context.Background(), t.Worktree); err == nil {
		mounts = append(mounts, sandbox.Mount{Host: common, Target: common, ReadOnly: true})
		if admin, err := gitops.AdminDir(context.Background(), t.Worktree); err == nil && admin != common {
			mounts = append(mounts, sandbox.Mount{Host: admin, Target: admin, ReadOnly: true})
		}
	}
	if e.CacheDir != "" {
		// One build cache per task: a cache shared across tasks could be
		// poisoned by code one task's tests write into it.
		key := t.TaskID
		if key == "" {
			key = "_adhoc"
		}
		gc := filepath.Join(e.CacheDir, "gocache", key)
		_ = os.MkdirAll(gc, 0o700)
		mounts = append(mounts, sandbox.Mount{Host: gc, Target: gc})
		env["GOCACHE"] = gc
	}
	if e.GoModCache != "" {
		if _, err := os.Stat(e.GoModCache); err == nil {
			mounts = append(mounts, sandbox.Mount{Host: e.GoModCache, Target: e.GoModCache, ReadOnly: true})
			env["GOMODCACHE"] = e.GoModCache
			env["GOPROXY"] = "off"
			// -mod=mod lets a module resolve from the cache offline, but it
			// ignores vendor/: a vendored module builds from its vendor
			// directory (Go's default when vendor/modules.txt exists).
			if !goVendored(workdir) {
				env["GOFLAGS"] = "-buildvcs=false -mod=mod"
			}
		}
	}
	var scratch []string
	if e.Sandbox != nil && e.Sandbox.Isolated() && e.CacheDir != "" {
		// Tool homes and build outputs, one set per task like the Go build
		// cache, and never the agent's (see sandbox.PackageCaches.Apply).
		key := t.TaskID
		if key == "" {
			key = "_adhoc"
		}
		work := filepath.Join(e.CacheDir, "toolchains", key)
		pm, err := e.Packages.Apply(work, env)
		if err != nil {
			return sandbox.Spec{}, fmt.Errorf("package caches: %w", err)
		}
		mounts = append(mounts, pm...)
		build := filepath.Join(work, "build")
		if err := os.MkdirAll(build, 0o700); err != nil {
			return sandbox.Spec{}, err
		}
		env["BC_BUILD_DIR"] = build
		if err := e.Packages.PrepareGradleWrapper(t.Worktree, work); err != nil {
			return sandbox.Spec{}, err
		}
	}
	if e.Sandbox != nil && e.Sandbox.Isolated() {
		deps, err := sandbox.DependencyMounts(t.Source, t.Worktree)
		if err != nil {
			return sandbox.Spec{}, fmt.Errorf("dependency mounts: %w", err)
		}
		mounts = append(mounts, deps.Mounts...)
		scratch = deps.Scratch
	}
	// A task environment's venv lives in the materialized repo (t.Source).
	// Inside the sandbox only the worktree is bound, so mount the venv at the
	// worktree to make it visible; on the host the mount is ignored and the
	// venv is reached through t.Source/.venv. Put both bins ahead of the host
	// PATH so the verification's python3 and pip resolve into the venv
	// whichever way the command runs. This is gated on IsVenv, not Isolated():
	// an Execbox with no Box reports Isolated() false, yet Command still
	// sandboxes with bwrap.
	if t.Source != "" && sandbox.IsVenv(filepath.Join(t.Source, ".venv")) {
		mounts = append(mounts, sandbox.Mount{
			Host:     filepath.Join(t.Source, ".venv"),
			Target:   filepath.Join(t.Worktree, ".venv"),
			ReadOnly: true,
		})
		venvBins := strings.Join([]string{
			filepath.Join(t.Worktree, ".venv", "bin"),
			filepath.Join(t.Source, ".venv", "bin"),
		}, string(os.PathListSeparator))
		env["PATH"] = venvBins + string(os.PathListSeparator) + os.Getenv("PATH")
	}
	var masks []string
	secrets, err := policy.FindSecretPaths(t.Worktree, policy.MaxSecretMasks)
	if err != nil {
		return sandbox.Spec{}, fmt.Errorf("secret masks: %w", err)
	}
	for _, s := range secrets {
		masks = append(masks, filepath.Join(t.Worktree, s))
	}
	return sandbox.Spec{Argv: argv, Workdir: workdir, Mounts: mounts, Scratch: scratch, Env: env, Masks: masks}, nil
}

// goVendored reports whether a tree's root module is vendored
// (vendor/modules.txt is a regular file).
func goVendored(root string) bool {
	fi, err := os.Lstat(filepath.Join(root, "vendor", "modules.txt"))
	return err == nil && fi.Mode().IsRegular()
}

// goImpactedPackages returns the Go packages containing changed files plus
// every package in the module that (transitively) imports them, including
// via tests. Deterministic and cheap; independent of the code graph.
func (e *Engine) goImpactedPackages(ctx context.Context, t RepoTarget, changed []string) ([]string, error) {
	worktree := t.Worktree
	if _, err := os.Stat(filepath.Join(worktree, "go.mod")); err != nil {
		return nil, err
	}
	var goFiles []string
	for _, f := range changed {
		if strings.HasSuffix(f, ".go") || filepath.Base(f) == "go.mod" || filepath.Base(f) == "go.sum" {
			goFiles = append(goFiles, f)
		}
	}
	if len(goFiles) == 0 {
		return nil, nil
	}
	for _, f := range goFiles {
		if filepath.Base(f) == "go.mod" || filepath.Base(f) == "go.sum" {
			return []string{"./..."}, nil
		}
	}
	argv := []string{"go", "list", "-e", "-f", "{{.ImportPath}}\t{{.Dir}}\t{{join .Imports \",\"}},{{join .TestImports \",\"}},{{join .XTestImports \",\"}}", "./..."}
	spec, err := e.spec(t, argv)
	if err != nil {
		return nil, err
	}
	cmd, err := e.Sandbox.Command(ctx, spec)
	if err != nil {
		return nil, err
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	// go list reports directories as the sandbox sees them.
	root := worktree
	if e.Sandbox.Isolated() {
		root = sandbox.ContainerPath(worktree)
	}
	return impacted(string(out), root, goFiles), nil
}

// impacted computes the reverse-dependency closure from `go list` output.
func impacted(listing, worktree string, changedFiles []string) []string {
	type pkg struct {
		dir     string
		imports []string
	}
	pkgs := map[string]pkg{}
	for line := range strings.SplitSeq(strings.TrimSpace(listing), "\n") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 {
			continue
		}
		pkgs[f[0]] = pkg{dir: f[1], imports: strings.Split(f[2], ",")}
	}
	seed := map[string]bool{}
	for _, cf := range changedFiles {
		dir := filepath.Join(worktree, filepath.Dir(cf))
		if strings.HasPrefix(worktree, "/") && filepath.Separator != '/' {
			// A container path on a Windows host: slash-separated.
			dir = path.Join(worktree, filepath.ToSlash(filepath.Dir(cf)))
		}
		for ip, p := range pkgs {
			if p.dir == dir {
				seed[ip] = true
			}
		}
	}
	affected := map[string]bool{}
	for ip := range seed {
		affected[ip] = true
	}
	for changed := true; changed; {
		changed = false
		for ip, p := range pkgs {
			if affected[ip] {
				continue
			}
			if slices.ContainsFunc(p.imports, func(i string) bool { return affected[i] }) {
				affected[ip] = true
				changed = true
			}
		}
	}
	out := make([]string, 0, len(affected))
	for ip := range affected {
		out = append(out, ip)
	}
	sort.Strings(out)
	return out
}

func tail(s string, n int) string {
	if len(s) > n {
		return "…" + s[len(s)-n:]
	}
	return s
}

// Headline is the first line that says why a failed stage failed: from the
// digest when there is one, else the first informative output line.
func (s StageResult) Headline() string {
	if l := firstErrorLine(strings.TrimPrefix(s.Digest, "…\n")); l != "" {
		return l
	}
	return firstErrorLine(s.Output)
}

func firstErrorLine(s string) string {
	for l := range strings.SplitSeq(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "ok ") || strings.HasPrefix(l, "?") || strings.HasPrefix(l, "…") {
			continue
		}
		if len(l) > 120 {
			l = l[:120]
		}
		return l
	}
	return ""
}

// LoadRuns returns persisted verification results for a task.
func LoadRuns(ctx context.Context, db *sql.DB, taskID string, limit int) ([]Result, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, repository, scope, passed, stages, started_at, duration_ms FROM verification_runs
		WHERE task_id = ? ORDER BY id DESC LIMIT ?`, taskID, max(limit, 1))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Result
	for rows.Next() {
		var r Result
		var stages, started string
		var ms int64
		if err := rows.Scan(&r.ID, &r.Repository, &r.Scope, &r.Passed, &stages, &started, &ms); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(stages), &r.Stages)
		r.Started, _ = time.Parse(time.RFC3339Nano, started)
		r.Duration = time.Duration(ms) * time.Millisecond
		out = append(out, r)
	}
	return out, rows.Err()
}

// foreignDeps match JavaScript dependencies installed for another platform
// failing to load in the Linux sandbox (esbuild, rollup, swc and other
// native addons).
var foreignDeps = regexp.MustCompile(`installed esbuild for another platform|Cannot find module '@rollup/rollup-linux|` +
	`Failed to load native binding|invalid ELF header|not a valid Win32 application|Exec format error|` +
	`@[a-z0-9-]+/[a-z0-9-]*-(darwin|win32)-(arm64|x64)`)

// foreignDependencyHint explains a stage that failed because the checkout's
// node_modules were installed on macOS or Windows: verification mounts them
// read-only into a Linux container, where native packages do not load.
func foreignDependencyHint(out string, sb sandbox.Sandbox) string {
	if runtime.GOOS == "linux" || sb == nil || !sb.Isolated() || !foreignDeps.MatchString(out) {
		return ""
	}
	return "hint: the repository's node_modules were installed on " + runtime.GOOS +
		"; packages with native code do not load in the Linux sandbox. Install Linux dependencies into the checkout, " +
		"for example `docker run --rm -v \"$PWD\":/w -w /w node:22 npm ci` (this replaces node_modules; reinstall for this machine afterwards if you also run the project here)."
}
