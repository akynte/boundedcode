package orchestrator

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/akynte/boundedcode/internal/agent"
	"github.com/akynte/boundedcode/internal/capability"
	"github.com/akynte/boundedcode/internal/config"
	"github.com/akynte/boundedcode/internal/verify"
)

// The strategy governor stops an attempt that keeps generating without
// progress. In the 2026-10 runs an attempt could spend an hour and ~100K
// generated tokens re-reading the same files and re-trying near-identical
// edits; a per-response thinking budget does not bound that, since every
// response stays under it. The governor is deterministic: it watches the
// agent's tool events and the gateway's generated-token count, and never
// asks a model whether the model is stuck.
//
// Progress is evidence the attempt is moving towards a verifiable change:
//   - its first edit to the repository,
//   - creating a test file (a reproduction),
//   - an agent-run test passing after a test failed in this attempt.
// Reading new files is useful but is not progress: an attempt can read
// forever.

// governorTick is how often the governor checks the attempt's budgets.
var governorTick = 5 * time.Second

// errNoProgress is the turn's cancellation cause when the governor stops it.
type errNoProgress struct{ reason string }

func (e errNoProgress) Error() string { return "strategy stopped: " + e.reason }

var (
	exitCodeRE = regexp.MustCompile(`exit code (\d+)`)
	testCmdRE  = regexp.MustCompile(`\b(go test|npm (run )?test|npx (vitest|jest|mocha)|vitest|jest|mocha|pytest|cargo test|yarn test|pnpm (run )?test)\b`)
)

type governor struct {
	cfg   config.StrategyBudget
	start time.Time

	mu                  sync.Mutex
	genStart            int // gateway generated tokens when the attempt started
	genAtProgress       int
	reasonStart         int // gateway reasoning count when the attempt started
	reasoningAtProgress int
	lastGen             int // latest observed generated count (for the summary)
	lastReasoned        int // latest observed reasoning count (for the summary)
	edits               int
	testFailed          bool
	lastCmd             string
	progress            []string
	inspected           map[string]int
	commands            int
}

func newGovernor(cfg config.StrategyBudget, generated, reasoned int, now time.Time) *governor {
	return &governor{cfg: cfg, start: now, genStart: generated, genAtProgress: generated,
		reasonStart: reasoned, reasoningAtProgress: reasoned, inspected: map[string]int{}}
}

// observe updates the governor from one agent event. It is called from the
// runtime's event callback, so the generated- and reasoning-token counts of
// the moment are passed in by the caller.
func (g *governor) observe(e agent.Event, generated, reasoned int) {
	if e.Kind != "ActionEvent" && e.Kind != "ObservationEvent" {
		return
	}
	var raw struct {
		Action string `json:"action"`
		Text   string `json:"text"`
	}
	_ = json.Unmarshal(e.Raw, &raw)
	g.mu.Lock()
	defer g.mu.Unlock()
	switch e.Kind {
	case "ActionEvent":
		var act struct {
			Command string `json:"command"`
			Path    string `json:"path"`
		}
		_ = json.Unmarshal([]byte(raw.Action), &act)
		// The action's effect, from the same catalog that describes both
		// modes' tools (internal/capability).
		switch eff := capability.BoundedAction(e.Tool, act.Command); {
		case eff.Has(capability.Exec):
			g.commands++
			g.lastCmd = act.Command
		case eff == capability.Read:
			g.inspected[act.Path]++
		case eff.Has(capability.Write):
			if g.edits == 0 {
				g.mark(generated, reasoned, "first edit")
			}
			g.edits++
			if act.Command == "create" && verify.IsTestFile(act.Path) {
				g.mark(generated, reasoned, "created test file "+act.Path)
			}
		}
	case "ObservationEvent":
		if !capability.BoundedAction(e.Tool, "").Has(capability.Exec) || !testCmdRE.MatchString(g.lastCmd) {
			return
		}
		m := exitCodeRE.FindAllStringSubmatch(raw.Text, -1)
		if len(m) == 0 {
			return
		}
		passed := m[len(m)-1][1] == "0"
		if !passed {
			g.testFailed = true
		} else if g.testFailed {
			g.testFailed = false
			g.mark(generated, reasoned, "a failing test now passes")
		}
	}
}

func (g *governor) mark(generated, reasoned int, what string) {
	g.genAtProgress = generated
	g.reasoningAtProgress = reasoned
	g.progress = append(g.progress, what)
}

// check reports whether the attempt must stop, and why. The reasoning check
// fires first: a thinking model that burns its no-progress allowance on
// reasoning alone is stopped before the total-token allowance is spent, so
// excessive reasoning without productive action ends the attempt early.
func (g *governor) check(generated, reasoned int, now time.Time) (bool, string) {
	g.mu.Lock()
	g.lastGen = generated
	g.lastReasoned = reasoned
	g.mu.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case g.cfg.NoProgressReasoningTokens > 0 && reasoned-g.reasoningAtProgress >= g.cfg.NoProgressReasoningTokens:
		return true, fmt.Sprintf("%d reasoning tokens since the last productive action (%s)", reasoned-g.reasoningAtProgress, g.lastProgressLocked())
	case g.cfg.NoProgressTokens > 0 && generated-g.genAtProgress >= g.cfg.NoProgressTokens:
		return true, fmt.Sprintf("%d tokens generated since the last progress (%s)", generated-g.genAtProgress, g.lastProgressLocked())
	case g.cfg.MaxTokens > 0 && generated-g.genStart >= g.cfg.MaxTokens:
		return true, fmt.Sprintf("the attempt generated %d tokens", generated-g.genStart)
	case g.cfg.MaxDuration > 0 && now.Sub(g.start) >= g.cfg.MaxDuration.D():
		return true, fmt.Sprintf("the attempt ran %s", now.Sub(g.start).Round(time.Minute))
	}
	return false, ""
}

func (g *governor) lastProgressLocked() string {
	if len(g.progress) == 0 {
		return "none yet"
	}
	return "last: " + g.progress[len(g.progress)-1]
}

// summary describes the stopped strategy for the ledger and the next attempt.
func (g *governor) summary() string {
	g.mu.Lock()
	type kv struct {
		path string
		n    int
	}
	var files []kv
	for p, n := range g.inspected {
		files = append(files, kv{p, n})
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].n > files[j].n || files[i].n == files[j].n && files[i].path < files[j].path
	})
	edits, commands := g.edits, g.commands
	lastGen, lastReasoned := g.lastGen, g.lastReasoned
	progress := append([]string(nil), g.progress...)
	g.mu.Unlock()
	var b strings.Builder
	fmt.Fprintf(&b, "%d edits, %d shell commands, %d files read", edits, commands, len(files))
	if lastReasoned > 0 || lastGen > 0 {
		fmt.Fprintf(&b, "; %d reasoning + %d other generated tokens", lastReasoned, max(0, lastGen-lastReasoned))
	}
	if len(files) > 0 {
		b.WriteString("; most re-read: ")
		for i, f := range files[:min(5, len(files))] {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "%s (%d×)", relWork(f.path), f.n)
		}
	}
	if len(progress) > 0 {
		b.WriteString("; progress: " + strings.Join(progress, ", "))
	}
	return b.String()
}

// relWork shortens a worktree path to its repository-relative part.
func relWork(p string) string {
	if i := strings.Index(p, "/work/"); i >= 0 {
		return p[i+len("/work/"):]
	}
	return p
}
