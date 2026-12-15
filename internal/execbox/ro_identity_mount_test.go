//go:build linux

package execbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWrapReadOnlyMountEmitted pins the live T11 finding: a read-only
// identity mount must reach the bwrap argv after the derived workspace bind.
func TestWrapReadOnlyMountEmitted(t *testing.T) {
	ws := t.TempDir()
	b := New(ws, Config{Network: NetProxy})
	argv, _, err := bwrapBackend{}.wrap(b, Spec{
		Argv: []string{"true"},
		Dir:  ws,
		Mounts: []Mount{
			{Host: ws, Target: ws, ReadOnly: true},
			{Host: "/nonexistent", Target: "/nonexistent"},
		},
	}, nil, filepath.Join(os.TempDir(), "repro-tmp"))
	if err != nil {
		t.Fatalf("wrap: %v", err)
	}
	joined := strings.Join(argv, "\x00")
	if !strings.Contains(joined, "--ro-bind\x00"+ws+"\x00"+ws) {
		t.Fatalf("ro identity mount missing from bwrap argv:\n%s", strings.Join(argv, " "))
	}
}
