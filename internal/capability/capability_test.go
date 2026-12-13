package capability

import "testing"

// TestBoundedActionPiTools verifies the governor grades Pi's tools from the
// same catalog as OpenHands': bash runs a command, read/edit/write map to
// their effects, and Pi's search tools (find, grep, ls) only read.
func TestBoundedActionPiTools(t *testing.T) {
	cases := []struct {
		tool string
		want Effect
	}{
		{"bash", Exec},
		{"read", Read},
		{"edit", Write},
		{"write", Write},
		{"find", Read},
		{"grep", Read},
		{"ls", Read},
	}
	for _, c := range cases {
		if got := BoundedAction(c.tool, ""); got != c.want {
			t.Errorf("BoundedAction(%q) = %v, want %v", c.tool, got, c.want)
		}
	}
	if got := BoundedAction("nosuchtool", ""); got != 0 {
		t.Errorf("BoundedAction(unknown) = %v, want 0", got)
	}
}

// TestToolsFor checks the catalog is selected by the agent runtime.
func TestToolsFor(t *testing.T) {
	if got := ToolsFor("pi"); len(got) == 0 || got[0].Source != "pi" {
		t.Errorf(`ToolsFor("pi") = %+v, want Pi's tools`, got)
	}
	if got := ToolsFor("openhands"); len(got) == 0 || got[0].Source != "openhands" {
		t.Errorf(`ToolsFor("openhands") = %+v, want OpenHands' tools`, got)
	}
	// An unknown runtime falls back to OpenHands' built-ins.
	if got := ToolsFor(""); len(got) == 0 || got[0].Source != "openhands" {
		t.Errorf(`ToolsFor("") = %+v, want OpenHands' tools`, got)
	}
}

// TestPiToolsCatalog checks every Pi tool is cataloged with its effect, so
// the TUI and `bcode capabilities tools` describe them and the governor can
// grade them.
func TestPiToolsCatalog(t *testing.T) {
	// bash's descriptor carries every effect it can have (as OpenHands'
	// terminal does); BoundedAction returns the primary effect (Exec) for the
	// governor. The catalog test checks the descriptor.
	want := map[string]Effect{
		"bash": Exec | Read | Write, "read": Read, "edit": Write, "write": Write,
		"find": Read, "grep": Read, "ls": Read,
	}
	for _, d := range PiTools {
		w, ok := want[d.Name]
		if !ok {
			t.Errorf("unexpected Pi tool %q in the catalog", d.Name)
			continue
		}
		if d.Effects != w {
			t.Errorf("Pi tool %q effects = %v, want %v", d.Name, d.Effects, w)
		}
		if d.Source != "pi" {
			t.Errorf("Pi tool %q source = %q, want pi", d.Name, d.Source)
		}
		delete(want, d.Name)
	}
	for name := range want {
		t.Errorf("Pi tool %q is missing from the catalog", name)
	}
}
