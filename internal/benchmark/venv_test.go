package benchmark

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// needUV skips the test unless the uv tool is installed: provisionVenv shells
// out to it, so there is nothing to assert without it. The interpreter version
// the tests use matches a system Python, so uv does not download one and the
// tests stay fast and offline.
func needUV(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("uv"); err != nil {
		t.Skip("uv not installed")
	}
}

// TestProvisionVenvAbsentPython: a nil environment and an empty or blank
// Python are no-ops — no venv is created, so the task runs against the
// sandbox's system interpreter exactly as before environments existed.
func TestProvisionVenvAbsentPython(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	for _, env := range []*TaskEnvironment{nil, {}, {Python: "   "}} {
		if err := provisionVenv(ctx, repo, env); err != nil {
			t.Fatalf("provisionVenv(%+v): %v", env, err)
		}
		if isVenv(filepath.Join(repo, ".venv")) {
			t.Fatalf("provisionVenv(%+v) created a venv; want a no-op", env)
		}
	}
}

// TestProvisionVenvUv: with a declared environment the venv is created, the
// deps are installed into it, and the setup commands run with the venv's bin
// on PATH (venvEnv) — so `python` in a setup command resolves into the venv.
func TestProvisionVenvUv(t *testing.T) {
	needUV(t)
	ctx := context.Background()
	repo := t.TempDir()
	env := &TaskEnvironment{
		Python: "3.11",
		Deps:   []string{"six"},
		// The setup command records which interpreter PATH resolves `python`
		// to: it must be the venv's, proving venvEnv put the venv first.
		Setup: []string{`python -c 'import sys; open("which-python", "w").write(sys.executable)'`},
	}
	if err := provisionVenv(ctx, repo, env); err != nil {
		t.Fatalf("provisionVenv: %v", err)
	}
	if !isVenv(filepath.Join(repo, ".venv")) {
		t.Fatal("provisionVenv did not create repo/.venv")
	}
	which, err := os.ReadFile(filepath.Join(repo, "which-python"))
	if err != nil {
		t.Fatalf("setup command did not run: %v", err)
	}
	if want := filepath.Join(".venv", "bin", "python"); !strings.HasSuffix(strings.TrimSpace(string(which)), want) {
		t.Fatalf("setup `python` = %q; want it to resolve into %s", strings.TrimSpace(string(which)), want)
	}
	// The dep was installed into the venv, not the system interpreter.
	py := filepath.Join(repo, ".venv", "bin", "python")
	if out, err := exec.Command(py, "-c", "import six").CombinedOutput(); err != nil {
		t.Fatalf("six not importable from the venv (%s): %v", strings.TrimSpace(string(out)), err)
	}
}

// TestProvisionVenvIdempotent: a second provision reuses the existing venv
// (no re-create) but still runs deps and setup, so a partially provisioned
// repo completes on a later attempt.
func TestProvisionVenvIdempotent(t *testing.T) {
	needUV(t)
	ctx := context.Background()
	repo := t.TempDir()
	env := &TaskEnvironment{Python: "3.11", Setup: []string{"echo ran >> log.txt"}}
	if err := provisionVenv(ctx, repo, env); err != nil {
		t.Fatalf("first provisionVenv: %v", err)
	}
	if err := provisionVenv(ctx, repo, env); err != nil {
		t.Fatalf("second provisionVenv: %v", err)
	}
	out, _ := os.ReadFile(filepath.Join(repo, "log.txt"))
	if n := strings.Count(string(out), "ran"); n != 2 {
		t.Fatalf("setup ran %d times across two provisions; want 2 (venv reused, setup still runs)", n)
	}
}

// TestVenvEnv: the environment a setup command runs in puts the venv's bin
// first on PATH and sets VIRTUAL_ENV.
func TestVenvEnv(t *testing.T) {
	venv := filepath.Join("root", ".venv")
	bin := filepath.Join(venv, "bin")
	var sawPath, sawVirtual bool
	for _, e := range venvEnv(venv) {
		if rest, ok := strings.CutPrefix(e, "PATH="); ok {
			sawPath = strings.HasPrefix(rest, bin+string(os.PathListSeparator))
		}
		if e == "VIRTUAL_ENV="+venv {
			sawVirtual = true
		}
	}
	if !sawPath {
		t.Fatalf("venvEnv: PATH does not begin with %s: %v", bin, venvEnv(venv))
	}
	if !sawVirtual {
		t.Fatalf("venvEnv: VIRTUAL_ENV=%s not set", venv)
	}
}

// TestProvisionRepos: every materialized repository gets the task's venv, and
// an absent environment provisions nothing.
func TestProvisionRepos(t *testing.T) {
	needUV(t)
	ctx := context.Background()
	repos := map[string]string{}
	for _, name := range []string{"alpha", "beta"} {
		repos[name] = t.TempDir()
	}
	if err := provisionRepos(ctx, repos, &TaskEnvironment{Python: "3.11"}); err != nil {
		t.Fatalf("provisionRepos: %v", err)
	}
	for name, dir := range repos {
		if !isVenv(filepath.Join(dir, ".venv")) {
			t.Fatalf("provisionRepos: repo %q has no .venv", name)
		}
	}
	other := map[string]string{"alpha": t.TempDir()}
	if err := provisionRepos(ctx, other, nil); err != nil {
		t.Fatalf("provisionRepos(nil): %v", err)
	}
	for name, dir := range other {
		if isVenv(filepath.Join(dir, ".venv")) {
			t.Fatalf("provisionRepos(nil): repo %q got a venv; want none", name)
		}
	}
}
