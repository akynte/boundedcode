package benchmark

import "testing"

// TestHarness202612TasksLoad proves every comparative-harness task parses
// and loads (the Stage 2 suite in benchmarks/harness-2026-12/tasks).
func TestHarness202612TasksLoad(t *testing.T) {
	tasks, err := LoadTasks("../../benchmarks/harness-2026-12/tasks")
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) < 20 {
		t.Fatalf("only %d tasks loaded", len(tasks))
	}
	ids := map[string]bool{}
	for _, tk := range tasks {
		if ids[tk.ID] {
			t.Errorf("duplicate task id %q", tk.ID)
		}
		ids[tk.ID] = true
	}
	t.Logf("loaded %d tasks", len(tasks))
}
