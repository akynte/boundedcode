package sandbox

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/akynte/boundedcode/internal/execbox"
)

func TestExecboxReadOnlyMountRepro(t *testing.T) {
	ws := t.TempDir()
	os.WriteFile(filepath.Join(ws, "existing.txt"), []byte("x"), 0o644)
	sb := Execbox{AllowHosts: nil, Registries: false}
	// emulate pi.Runtime.Open: box at the workspace + identity mount ro
	_ = sb
	box := execbox.New(ws, execbox.Config{Network: execbox.NetProxy})
	sb2 := Execbox{Box: box}
	spec := Spec{
		Argv:    []string{"sh", "-c", "touch " + filepath.Join(ws, "probe.txt") + " && echo WRITE-OK || echo WRITE-REFUSED"},
		Workdir: ws,
		Mounts:  []Mount{{Host: ws, Target: ws, ReadOnly: true}},
		Name:    "repro-ro",
	}
	cmd, err := sb2.Command(context.Background(), spec)
	if err != nil {
		t.Fatalf("Command: %v", err)
	}
	out, _ := cmd.Output()
	t.Logf("out=%q", string(out))
	if _, err := os.Stat(filepath.Join(ws, "probe.txt")); err == nil {
		t.Error("write succeeded despite ro identity mount")
	} else {
		t.Log("write refused — ro mount enforced")
	}
}
