package sandbox

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/akynte/boundedcode/internal/execbox"
)

// TestExecboxReadOnlyMountEnforced: an execbox sandbox with a read-only
// identity mount refuses writes to the mounted path — the enforcement the
// read-only task type (T11) relies on. The ro mount is what enforces it
// (the container case runs as the invoking uid).
func TestExecboxReadOnlyMountEnforced(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "existing.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	sb := Execbox{Box: execbox.New(ws, execbox.Config{Network: execbox.NetProxy})}
	spec := Spec{
		Argv:    []string{"sh", "-c", "touch " + filepath.Join(ws, "probe.txt")},
		Workdir: ws,
		Mounts:  []Mount{{Host: ws, Target: ws, ReadOnly: true}},
		Name:    "bc-ro-mount",
	}
	cmd, err := sb.Command(context.Background(), spec)
	if err != nil {
		t.Skipf("containment unavailable in this environment: %v", err)
	}
	_ = cmd.Run() // fails with EROFS when the mount is enforced
	if _, err := os.Stat(filepath.Join(ws, "probe.txt")); err == nil {
		t.Error("write succeeded despite the read-only identity mount")
	}
}
