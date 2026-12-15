package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func mkdirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDependencyMounts(t *testing.T) {
	src, wt := t.TempDir(), t.TempDir()
	mkdirs(t, src, "node_modules/.bin", "packages/a/node_modules/x", "apps/web/ui/node_modules", ".git/node_modules", "node_modules/y/node_modules")
	// A symlinked dependency dir in the checkout is not followed.
	if err := os.Symlink(t.TempDir(), filepath.Join(src, "packages", "linked")); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, wt, "packages/a/node_modules/agent-planted")
	// A cache directory that is a symlink in the checkout gets no scratch.
	if err := os.Symlink(t.TempDir(), filepath.Join(src, "packages/a/node_modules/.cache")); err != nil {
		t.Fatal(err)
	}
	deps, err := DependencyMounts(src, wt)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range deps.Mounts {
		if !m.ReadOnly || !strings.HasPrefix(m.Host, src) {
			t.Fatalf("mount must be read-only from the checkout: %+v", m)
		}
		rel, _ := filepath.Rel(wt, m.Target)
		got = append(got, rel)
	}
	// Root and workspace packages; not deeper than 3 levels, not inside
	// .git or other dependency dirs. The agent-planted directory is shadowed.
	if strings.Join(got, ",") != "node_modules,packages/a/node_modules" {
		t.Fatalf("got %v", got)
	}
	// Tool caches get writable scratch layers; missing cache dirs are created
	// empty in the checkout so the layer has a mount point.
	var scratch []string
	for _, p := range deps.Scratch {
		rel, _ := filepath.Rel(wt, p)
		scratch = append(scratch, rel)
	}
	want := "node_modules/.cache,node_modules/.vite,node_modules/.vitest,packages/a/node_modules/.vite,packages/a/node_modules/.vitest"
	if strings.Join(scratch, ",") != want {
		t.Fatalf("scratch = %v", scratch)
	}
	if fi, err := os.Stat(filepath.Join(src, "node_modules/.vite")); err != nil || !fi.IsDir() {
		t.Fatalf("cache dir not created in the checkout: %v", err)
	}
	if d, _ := DependencyMounts(src, src); len(d.Mounts)+len(d.Scratch) != 0 {
		t.Fatal("no mounts for the checkout itself")
	}
	if d, _ := DependencyMounts("", wt); len(d.Mounts)+len(d.Scratch) != 0 {
		t.Fatal("no mounts without a source")
	}
}

// TestDependencyMountsRefuseSymlinkTargets: the worktree is agent-writable.
// A planted link at (or above) the mount point must not redirect the mount
// elsewhere in the sandbox, e.g. over the image's tools.
func TestDependencyMountsRefuseSymlinkTargets(t *testing.T) {
	cases := map[string]func(wt string){
		"link at target": func(wt string) { _ = os.Symlink("/usr/local/bin", filepath.Join(wt, "node_modules")) },
		"link above target": func(wt string) {
			_ = os.Symlink("/usr", filepath.Join(wt, "packages"))
		},
		"file at target": func(wt string) { _ = os.WriteFile(filepath.Join(wt, "node_modules"), nil, 0o644) },
	}
	for name, plant := range cases {
		t.Run(name, func(t *testing.T) {
			src, wt := t.TempDir(), t.TempDir()
			mkdirs(t, src, "node_modules", "packages/a/node_modules")
			plant(wt)
			if _, err := DependencyMounts(src, wt); !errors.Is(err, ErrUnsafeDependencyTarget) {
				t.Fatalf("want ErrUnsafeDependencyTarget, got %v", err)
			}
		})
	}
}

func TestDependencyMountsLimit(t *testing.T) {
	src, wt := t.TempDir(), t.TempDir()
	for i := 0; i <= MaxDependencyMounts; i++ {
		mkdirs(t, src, filepath.Join("packages", "p"+strings.Repeat("x", i), "node_modules"))
	}
	if _, err := DependencyMounts(src, wt); err == nil {
		t.Fatal("expected an error above the mount limit")
	}
}

// TestDependencyMountsResolveVenvInterpreterSymlink: uv writes the symlink
// path (cpython-3.13-…) into pyvenv.cfg. A bwrap bind whose source AND
// destination are that symlink path fails once the parent tool dir is also
// bound (the destination is then a symlink in the new namespace), so the
// interpreter mount must resolve to the real directory.
func TestDependencyMountsResolveVenvInterpreterSymlink(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("venvInterpreter is linux-only")
	}
	src, wt := t.TempDir(), t.TempDir()
	real := filepath.Join(src, "cpython-3.13.15-linux-x86_64-gnu")
	mkdirs(t, real, "bin")
	link := filepath.Join(src, "cpython-3.13-linux-x86_64-gnu")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	venv := filepath.Join(src, ".venv")
	mkdirs(t, venv, "bin")
	if err := os.WriteFile(filepath.Join(venv, "pyvenv.cfg"),
		[]byte("home = "+filepath.Join(link, "bin")+"\nversion = 3.13.15\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deps, err := DependencyMounts(src, wt)
	if err != nil {
		t.Fatal(err)
	}
	var got string
	for _, m := range deps.Mounts {
		if m.Host == real || m.Host == link {
			got = m.Host
		}
	}
	if got != real {
		t.Fatalf("interpreter mount = %q; want the resolved real dir %q", got, real)
	}
}
