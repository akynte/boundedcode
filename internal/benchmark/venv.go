package benchmark

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// TaskEnvironment provisions a per-task interpreter and dependencies with
// uv — a venv per checkout. Benchmark tasks pin what their code needs: old
// checkouts break on new system Pythons (removed cgi, ast.Str, numpy.core),
// so a task declares the interpreter and packages instead of inheriting the
// sandbox's. Absent — or an empty Python — means no venv, and the task runs
// against the sandbox's system interpreter as before.
type TaskEnvironment struct {
	// Python is the interpreter version the venv is created with, passed
	// to `uv venv --python` (e.g. "3.12", "3.11", "3.10").
	Python string `yaml:"python"`
	// Deps are packages installed into the venv with `uv pip install`.
	Deps []string `yaml:"deps,omitempty"`
	// Setup are shell commands run after the deps, with the venv's bin on
	// PATH and VIRTUAL_ENV set (building an extension, seeding a database).
	Setup []string `yaml:"setup,omitempty"`
}

// provisionVenv creates repo/.venv with uv, installs the environment's
// deps, then runs its setup commands. It is idempotent: an existing venv is
// reused, but deps and setup still run, so a partially provisioned repo
// completes on a later attempt. uv manages the interpreter, so a Python the
// host lacks is fetched rather than failing.
func provisionVenv(ctx context.Context, repo string, env *TaskEnvironment) error {
	if env == nil || strings.TrimSpace(env.Python) == "" {
		return nil
	}
	venv := filepath.Join(repo, ".venv")
	if !isVenv(venv) {
		if out, err := runUv(ctx, "venv", "--python", env.Python, venv); err != nil {
			return fmt.Errorf("uv venv --python %s: %w (%s)", env.Python, err, tailStr(out, 300))
		}
	}
	py := filepath.Join(venv, "bin", "python")
	if len(env.Deps) > 0 {
		args := append([]string{"pip", "install", "--python", py}, env.Deps...)
		if out, err := runUv(ctx, args...); err != nil {
			return fmt.Errorf("uv pip install %s: %w (%s)", strings.Join(env.Deps, " "), err, tailStr(out, 300))
		}
	}
	for _, command := range env.Setup {
		cmd := exec.CommandContext(ctx, "sh", "-c", command)
		cmd.Dir = repo
		cmd.Env = venvEnv(venv)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("setup %q: %w (%s)", command, err, tailStr(string(out), 300))
		}
	}
	return nil
}

// provisionRepos creates the task's venv in each materialized repository,
// so the agent and the checks run against the interpreter and packages the
// task declares rather than the sandbox's system ones.
func provisionRepos(ctx context.Context, repos map[string]string, env *TaskEnvironment) error {
	for name, repo := range repos {
		if err := provisionVenv(ctx, repo, env); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// venvEnv is the environment a setup command runs in: the venv's bin first
// on PATH and VIRTUAL_ENV set, so `python` and `pip` resolve into the venv.
func venvEnv(venv string) []string {
	bin := filepath.Join(venv, "bin")
	env := append([]string{}, os.Environ()...)
	return append(env,
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"VIRTUAL_ENV="+venv,
	)
}

// runUv runs the uv tool, returning its combined output and error.
func runUv(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "uv", args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// isVenv reports whether dir already holds a virtualenv interpreter.
func isVenv(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, "bin", "python"))
	return err == nil
}
