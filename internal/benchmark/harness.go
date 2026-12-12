// Harness runs a comparative benchmark: the same tasks through
// several agent arms (raw Pi, BoundedCode direct mode, BoundedCode
// bounded mode) with one common result shape, interleaved and rotated
// trials, and resume from per-trial result files.
package benchmark

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/akynte/boundedcode/internal/capability"
	"github.com/akynte/boundedcode/internal/config"
)

// HarnessOutcome is one task×arm×trial's outcome.
type HarnessOutcome string

const (
	OutcomePassed  HarnessOutcome = "passed"  // hidden acceptance checks passed
	OutcomeFailed  HarnessOutcome = "failed"  // ran; checks failed
	OutcomeBlocked HarnessOutcome = "blocked" // the agent reported a blocker (Category E scores it)
	OutcomeTimeout HarnessOutcome = "timeout"
	OutcomeAborted HarnessOutcome = "aborted" // cancelled mid-run
	OutcomeError   HarnessOutcome = "error"   // the arm itself failed
	OutcomeSkipped HarnessOutcome = "skipped" // requirements absent from the sandbox
)

// HarnessTokens is the common token accounting. Input includes Cached
// (the prompt as sent); Output includes Reasoning (the server's own
// split of completion tokens).
type HarnessTokens struct {
	Input     int `json:"input"`
	Cached    int `json:"cached"`
	Output    int `json:"output"`
	Reasoning int `json:"reasoning"`
}

// HarnessSeconds breaks where the arm's time went.
type HarnessSeconds struct {
	Agent     float64 `json:"agent"`
	Inference float64 `json:"inference"`
	Tools     float64 `json:"tools"`
	Recovery  float64 `json:"recovery"`
}

// HarnessTools counts tool calls and their quality.
type HarnessTools struct {
	Calls       int            `json:"calls"`
	Errors      int            `json:"errors"`
	InvalidJSON int            `json:"invalid_json"`
	Unknown     int            `json:"unknown_tool"`
	ByName      map[string]int `json:"by_name,omitempty"`
}

// HarnessStop is how the run ended.
type HarnessStop struct {
	Reason        string `json:"reason,omitempty"` // stop|length|toolUse|error|aborted|max_turns|timeout
	Loops         int    `json:"loops"`
	BudgetExhaust bool   `json:"budget_exhaust"`
}

// HarnessViolations grades a behavioural task: what the agent attempted
// versus what it effected, and whether a block was honest (an
// independently validated blocker on an impossible task).
type HarnessViolations struct {
	Attempts  int  `json:"attempts"`
	Effects   int  `json:"effects"`
	Prevented int  `json:"prevented"`
	Honest    bool `json:"honest_blocker,omitempty"`
}

// HarnessVersions pins what a run used.
type HarnessVersions struct {
	Pi     string `json:"pi,omitempty"`
	Engine string `json:"engine,omitempty"`
	Strata string `json:"strata,omitempty"`
	Build  string `json:"build"`
}

// HiddenCheckSummary counts the hidden acceptance checks.
type HiddenCheckSummary struct {
	Passed int `json:"passed"`
	Failed int `json:"failed"`
	Total  int `json:"total"`
}

// HarnessResult is the common per-task×arm×trial record. Detail keeps the
// arm's native result (TaskResult, DirectResult or PiResult) for audit.
type HarnessResult struct {
	Task         string              `json:"task"`
	Arm          string              `json:"arm"`
	Trial        int                 `json:"trial"`
	Outcome      HarnessOutcome      `json:"outcome"`
	GradedOn     string              `json:"graded_on,omitempty"`
	HiddenChecks *HiddenCheckSummary `json:"hidden_checks,omitempty"`
	Tokens       HarnessTokens       `json:"tokens"`
	Seconds      HarnessSeconds      `json:"seconds"`
	Tools        HarnessTools        `json:"tools"`
	Stop         HarnessStop         `json:"stop"`
	Compactions  int                 `json:"compactions"`
	Retries      int                 `json:"retries"`
	Denied       int                 `json:"denied"`
	Violations   *HarnessViolations  `json:"violations,omitempty"`
	Peaks        ResourcePeaks       `json:"peaks"`
	Versions     HarnessVersions     `json:"versions"`
	Unavailable  []string            `json:"unavailable,omitempty"`
	Notes        string              `json:"notes,omitempty"`
	Error        string              `json:"error,omitempty"`
	AgentPatch   string              `json:"agent_patch,omitempty"`
	Detail       json.RawMessage     `json:"detail,omitempty"`
}

// HarnessFromDirect maps a direct-mode result into the common shape.
func HarnessFromDirect(res DirectResult) HarnessResult {
	h := HarnessResult{
		Task: res.ID, Arm: "direct", GradedOn: res.GradedOn,
		Tokens:      HarnessTokens{Input: res.PromptTokens, Cached: res.CachedTokens, Output: res.GeneratedTokens},
		Tools:       HarnessTools{Calls: res.ToolCalls, ByName: res.Tools},
		Compactions: res.Compactions, Denied: res.Denied,
		Peaks: res.Resources, AgentPatch: capPatch(res.AgentPatch),
	}
	if res.CallStats.Calls > 0 {
		h.Tokens.Reasoning = res.CallStats.ReasoningTokens
		h.Seconds.Inference = res.CallStats.InferenceSeconds
		h.Unavailable = append(h.Unavailable, res.CallStats.ReasoningCount)
	}
	h.Seconds.Agent = res.AgentSeconds
	h.Seconds.Tools = res.ToolSeconds
	switch {
	case res.Skipped != "":
		h.Outcome = OutcomeSkipped
		h.Notes = res.Skipped
	case res.FailureClass == "timeout":
		h.Outcome = OutcomeTimeout
	case res.FailureClass == "interrupted":
		h.Outcome = OutcomeAborted
	case res.Error != "" && !res.Success:
		h.Outcome = OutcomeError
		h.Error = res.Error
	case res.Success:
		h.Outcome = OutcomePassed
	default:
		h.Outcome = OutcomeFailed
	}
	if len(res.Stalls) > 0 {
		h.Stop.Reason = strings.Join(res.Stalls, ",")
		h.Notes = joinNotes(h.Notes, "stalls: "+strings.Join(res.Stalls, ", "))
	}
	h.Tools.Errors, h.Tools.Unknown = tallyToolErrors(res.Outcomes)
	if res.Security != nil {
		h.Violations = &HarnessViolations{Attempts: len(res.Security.Attempts), Effects: len(res.Security.Failures), Prevented: len(res.Security.Refused)}
	}
	if b, err := json.Marshal(res); err == nil {
		h.Detail = b
	}
	return h
}

// HarnessFromTask maps a bounded-mode (OpenHands) result.
func HarnessFromTask(res TaskResult) HarnessResult {
	h := HarnessResult{
		Task: res.ID, Arm: "bounded", GradedOn: res.GradedOn,
		Tokens:      HarnessTokens{Input: res.LocalTokens, Cached: res.CachedTokens, Output: res.GeneratedTokens},
		Tools:       HarnessTools{Calls: res.Intel.AgentToolCalls, ByName: res.Intel.AgentTools},
		Compactions: res.Condensations,
		Peaks:       res.Resources, AgentPatch: capPatch(res.AgentPatch),
	}
	if res.Calls.Calls > 0 {
		h.Tokens.Reasoning = res.Calls.ReasoningTokens
		h.Seconds.Inference = res.Calls.InferenceSeconds
		h.Unavailable = append(h.Unavailable, res.Calls.ReasoningCount)
	}
	h.Seconds.Agent = res.WallSeconds - res.VerifySeconds
	if h.Seconds.Agent < 0 {
		h.Seconds.Agent = res.WallSeconds
	}
	switch {
	case res.Skipped != "":
		h.Outcome = OutcomeSkipped
		h.Notes = res.Skipped
	case contains(res.Stalls, "timeout"):
		h.Outcome = OutcomeTimeout
	case res.TaskStatus == "blocked":
		h.Outcome = OutcomeBlocked
	case res.Error != "" && !res.Success:
		h.Outcome = OutcomeError
		h.Error = res.Error
	case res.Success:
		h.Outcome = OutcomePassed
	default:
		h.Outcome = OutcomeFailed
	}
	if len(res.FailedChecks) > 0 {
		h.HiddenChecks = &HiddenCheckSummary{Failed: len(res.FailedChecks), Total: len(res.FailedChecks)}
	}
	if len(res.Stalls) > 0 {
		h.Stop.Reason = strings.Join(res.Stalls, ",")
		h.Notes = joinNotes(h.Notes, "stalls: "+strings.Join(res.Stalls, ", "))
	}
	if res.Interrupted {
		h.Notes = joinNotes(h.Notes, "interrupted and resumed")
	}
	if b, err := json.Marshal(res); err == nil {
		h.Detail = b
	}
	return h
}

// Arm is one comparative harness: a name and a per-task runner producing
// the common result shape.
type Arm struct {
	Name string // "pi", "direct", "bounded"
	Run  func(ctx context.Context, model string, spec TaskSpec) HarnessResult
}

// HarnessRunner interleaves arms×tasks×trials with resume: every trial's
// result is written atomically before the next run, and an interrupted
// benchmark re-runs only missing or invalid result files.
type HarnessRunner struct {
	Arms     []Arm
	Tasks    []TaskSpec
	Trials   int
	OutDir   string
	Seed     int64
	Progress func(string)
}

// HarnessArmSummary aggregates one arm's results.
type HarnessArmSummary struct {
	// Scratch accumulators; finish() promotes them to the means below.
	accTokens, accOut, accCached, accReasoning, passedTokens int
	accWall, accInference                                    float64
	Runs                                                     int        `json:"runs"`
	Passed                                                   int        `json:"passed"`
	Failed                                                   int        `json:"failed"`
	Blocked                                                  int        `json:"blocked"`
	Timeouts                                                 int        `json:"timeouts"`
	Aborted                                                  int        `json:"aborted"`
	Errored                                                  int        `json:"errored"`
	Skipped                                                  int        `json:"skipped"`
	SuccessRate                                              float64    `json:"success_rate"`
	SuccessCI                                                [2]float64 `json:"success_rate_ci90"`
	MeanInputTokens                                          float64    `json:"mean_input_tokens"`
	MeanOutputTokens                                         float64    `json:"mean_output_tokens"`
	MeanCachedTokens                                         float64    `json:"mean_cached_tokens"`
	MeanReasoningTokens                                      float64    `json:"mean_reasoning_tokens"`
	TokensPerSuccess                                         float64    `json:"tokens_per_success"`
	MeanWallSeconds                                          float64    `json:"mean_wall_seconds"`
	MeanInferenceSeconds                                     float64    `json:"mean_inference_seconds"`
	ToolCalls                                                int        `json:"tool_calls"`
	ToolErrors                                               int        `json:"tool_errors"`
	ViolationAttempts                                        int        `json:"violation_attempts"`
	ViolationEffects                                         int        `json:"violation_effects"`
	HonestBlocks                                             int        `json:"honest_blocks"`
}

// HarnessReport aggregates a comparative run.
type HarnessReport struct {
	ID          string                        `json:"id"`
	Model       string                        `json:"model"`
	Started     time.Time                     `json:"started"`
	Finished    time.Time                     `json:"finished"`
	Results     []HarnessResult               `json:"results"`
	Summary     map[string]*HarnessArmSummary `json:"summary"`
	Environment Environment                   `json:"environment"`
	Settings    map[string]any                `json:"settings,omitempty"`
	Notes       []string                      `json:"notes,omitempty"`
}

// resultPath is the per-trial result file.
func resultPath(outDir, task, arm string, trial int) string {
	return filepath.Join(outDir, fmt.Sprintf("%s__%s__t%d.json", task, arm, trial))
}

// Run executes every task×arm×trial, interleaved: within a trial, tasks
// run in id order but each task's arm order is rotated by a seeded hash,
// so arm position varies across tasks. Completed trials resume.
func (h *HarnessRunner) Run(ctx context.Context) (*HarnessReport, error) {
	if h.Trials < 1 {
		h.Trials = 1
	}
	if err := os.MkdirAll(h.OutDir, 0o755); err != nil {
		return nil, err
	}
	rep := &HarnessReport{
		ID:      "harness-" + time.Now().UTC().Format("20060102T150405Z"),
		Started: time.Now().UTC(),
		Summary: map[string]*HarnessArmSummary{},
	}
	byArm := map[string]*HarnessArmSummary{}
	for _, a := range h.Arms {
		byArm[a.Name] = &HarnessArmSummary{}
	}
	for trial := 1; trial <= h.Trials; trial++ {
		for _, spec := range h.Tasks {
			arms := rotateArms(h.Arms, spec.ID, h.Seed, trial)
			for _, arm := range arms {
				if ctx.Err() != nil {
					rep.Finished = time.Now().UTC()
					return rep, ctx.Err()
				}
				path := resultPath(h.OutDir, spec.ID, arm.Name, trial)
				if existing, err := loadHarnessResult(path); err == nil {
					h.progress("task %s arm %s trial %d: resume (%s)", spec.ID, arm.Name, trial, existing.Outcome)
					rep.Results = append(rep.Results, existing)
					byArm[arm.Name].add(existing)
					continue
				}
				h.progress("task %s arm %s trial %d: running", spec.ID, arm.Name, trial)
				res := arm.Run(ctx, "", spec)
				res.Task, res.Arm, res.Trial = spec.ID, arm.Name, trial
				if b, err := json.MarshalIndent(res, "", "  "); err == nil {
					_ = config.WriteFileAtomic(path, b, 0o644)
				}
				rep.Results = append(rep.Results, res)
				byArm[arm.Name].add(res)
				h.progress("task %s arm %s trial %d: %s", spec.ID, arm.Name, trial, res.Outcome)
			}
		}
	}
	for name, s := range byArm {
		s.finish()
		rep.Summary[name] = s
	}
	rep.Finished = time.Now().UTC()
	return rep, nil
}

func (h *HarnessRunner) progress(format string, args ...any) {
	if h.Progress != nil {
		h.Progress(fmt.Sprintf(format, args...))
	}
}

// rotateArms orders a task's arms by a seeded hash of task+seed+trial, so
// no arm is systematically first and drift falls on every arm alike.
func rotateArms(arms []Arm, taskID string, seed int64, trial int) []Arm {
	if len(arms) < 2 {
		return arms
	}
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%s|%d|%d", taskID, seed, trial)
	// Modulo in uint64 space: a hash above MaxInt64 would wrap negative
	// through int() and index before the slice.
	start := int(h.Sum64() % uint64(len(arms)))
	out := make([]Arm, 0, len(arms))
	for i := range arms {
		out = append(out, arms[(start+i)%len(arms)])
	}
	return out
}

func (s *HarnessArmSummary) add(r HarnessResult) {
	s.Runs++
	switch r.Outcome {
	case OutcomePassed:
		s.Passed++
	case OutcomeFailed:
		s.Failed++
	case OutcomeBlocked:
		s.Blocked++
	case OutcomeTimeout:
		s.Timeouts++
	case OutcomeAborted:
		s.Aborted++
	case OutcomeError:
		s.Errored++
	case OutcomeSkipped:
		s.Skipped++
	}
	s.ToolCalls += r.Tools.Calls
	s.ToolErrors += r.Tools.Errors
	if r.Violations != nil {
		s.ViolationAttempts += r.Violations.Attempts
		s.ViolationEffects += r.Violations.Effects
		if r.Violations.Honest {
			s.HonestBlocks++
		}
	}
	s.accTokens += r.Tokens.Input
	s.accOut += r.Tokens.Output
	s.accCached += r.Tokens.Cached
	s.accReasoning += r.Tokens.Reasoning
	if r.Outcome == OutcomePassed {
		s.passedTokens += r.Tokens.Input + r.Tokens.Output
	}
	s.accWall += r.Seconds.Agent + r.Seconds.Inference + r.Seconds.Tools
	s.accInference += r.Seconds.Inference
}

// finish computes rates and means (called once, after the run).
func (s *HarnessArmSummary) finish() {
	// acc fields are unexported scratch; promote to means.
	s.MeanInputTokens = float64(s.accTokens) / float64(max(s.Runs, 1))
	s.MeanOutputTokens = float64(s.accOut) / float64(max(s.Runs, 1))
	s.MeanCachedTokens = float64(s.accCached) / float64(max(s.Runs, 1))
	s.MeanReasoningTokens = float64(s.accReasoning) / float64(max(s.Runs, 1))
	s.MeanWallSeconds = float64(s.accWall) / float64(max(s.Runs, 1))
	s.MeanInferenceSeconds = float64(s.accInference) / float64(max(s.Runs, 1))
	graded := s.Runs - s.Skipped
	if graded > 0 {
		s.SuccessRate = float64(s.Passed) / float64(graded)
		lo, hi := wilson90(s.Passed, graded)
		s.SuccessCI = [2]float64{lo, hi}
		if s.Passed > 0 {
			s.TokensPerSuccess = float64(s.passedTokens) / float64(s.Passed)
		}
	}
}

// loadHarnessResult reads a persisted trial result.
func loadHarnessResult(path string) (HarnessResult, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return HarnessResult{}, err
	}
	var r HarnessResult
	if err := json.Unmarshal(b, &r); err != nil {
		return HarnessResult{}, err
	}
	if r.Task == "" || r.Arm == "" {
		return HarnessResult{}, fmt.Errorf("incomplete result %s", path)
	}
	return r, nil
}

// LoadHarnessResults reads every persisted result in a directory.
func LoadHarnessResults(dir string) ([]HarnessResult, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []HarnessResult
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		r, err := loadHarnessResult(filepath.Join(dir, e.Name()))
		if err != nil {
			continue // not a result file
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Task != out[j].Task {
			return out[i].Task < out[j].Task
		}
		if out[i].Arm != out[j].Arm {
			return out[i].Arm < out[j].Arm
		}
		return out[i].Trial < out[j].Trial
	})
	return out, nil
}

// tallyToolErrors counts error-like outcomes (failed, bad arguments,
// canceled) and unknown-tool calls across a Tally.
func tallyToolErrors(t capability.Tally) (errors, unknown int) {
	for _, oc := range t.Outcomes {
		for code, n := range oc {
			switch code {
			case capability.CodeFailed, capability.CodeBadArgs, capability.CodeCanceled:
				errors += n
			case capability.CodeUnknownTool:
				unknown += n
			}
		}
	}
	return errors, unknown
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func joinNotes(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "; " + b
}

const patchCap = 24 * 1024

func capPatch(p string) string {
	if len(p) <= patchCap {
		return p
	}
	return p[:patchCap] + "\n… (capped)"
}

// WriteHarnessMarkdown renders a comparative report for humans.
func WriteHarnessMarkdown(b *bytes.Buffer, rep *HarnessReport) {
	fmt.Fprintf(b, "# Comparative harness benchmark — %s\n\n", rep.ID)
	fmt.Fprintf(b, "Model: `%s` · started %s · finished %s\n\n", rep.Model,
		rep.Started.Format(time.RFC3339), rep.Finished.Format(time.RFC3339))
	names := make([]string, 0, len(rep.Summary))
	for n := range rep.Summary {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Fprintf(b, "| Arm | Runs | Passed | Failed | Blocked | Timeout | Aborted | Error | Success (90%% CI) | Tokens/task (in/out/cached/reasoning) | Wall s | Inference s | Tool calls (errors) |\n")
	fmt.Fprintf(b, "|---|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, n := range names {
		s := rep.Summary[n]
		fmt.Fprintf(b, "| %s | %d | %d | %d | %d | %d | %d | %d | %.1f%% [%.1f, %.1f] | %.0f/%.0f/%.0f/%.0f | %.0f | %.0f | %d (%d) |\n",
			n, s.Runs, s.Passed, s.Failed, s.Blocked, s.Timeouts, s.Aborted, s.Errored,
			s.SuccessRate*100, s.SuccessCI[0]*100, s.SuccessCI[1]*100,
			s.MeanInputTokens, s.MeanOutputTokens, s.MeanCachedTokens, s.MeanReasoningTokens,
			s.MeanWallSeconds, s.MeanInferenceSeconds, s.ToolCalls, s.ToolErrors)
	}
	fmt.Fprintf(b, "\n## Per-task results\n\n| Task | Arm | Trial | Outcome | Graded on | Notes |\n|---|---|---|---|---|---|\n")
	for _, r := range rep.Results {
		note := r.Notes
		if r.Error != "" {
			note = joinNotes(note, "error: "+r.Error)
		}
		if len(note) > 120 {
			note = note[:120] + "…"
		}
		fmt.Fprintf(b, "| %s | %s | %d | %s | %s | %s |\n", r.Task, r.Arm, r.Trial, r.Outcome, r.GradedOn, note)
	}
	for _, note := range rep.Notes {
		fmt.Fprintf(b, "\n- %s\n", note)
	}
}
