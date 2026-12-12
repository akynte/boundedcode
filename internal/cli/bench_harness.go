package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/akynte/boundedcode/internal/benchmark"
	"github.com/akynte/boundedcode/internal/buildinfo"
	"github.com/akynte/boundedcode/internal/config"
	"github.com/akynte/boundedcode/internal/direct"
	"github.com/akynte/boundedcode/internal/model"
	"github.com/akynte/boundedcode/internal/orchestrator"
	"github.com/akynte/boundedcode/internal/store"
)

// newBenchHarnessCmd runs the comparative harness benchmark: raw Pi,
// BoundedCode direct mode and BoundedCode bounded mode (OpenHands) over
// the same tasks, with interleaved rotated trials and resume.
func newBenchHarnessCmd(app *App) *cobra.Command {
	var (
		tasksDir, outDir, fixtures string
		trials                     int
		armsFlag                   string
		seed                       int64
		piVersion, piModel         string
		thinking                   string
		timeout                    time.Duration
		approval                   string
		rf                         runFlags
	)
	cmd := &cobra.Command{
		Use:   "harness",
		Short: "Comparative harness benchmark: Pi vs direct vs bounded (OpenHands), interleaved resumable trials",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			tasks, err := benchmark.LoadTasks(tasksDir)
			if err != nil {
				return err
			}
			if len(tasks) == 0 {
				return fmt.Errorf("no tasks in %s", tasksDir)
			}
			want := func(name string) bool {
				for _, a := range strings.Split(armsFlag, ",") {
					if strings.TrimSpace(a) == name {
						return true
					}
				}
				return false
			}
			arms := []benchmark.Arm{}

			// The direct and bounded arms need the model endpoint and the
			// profile; the Pi arm its pinned release binary.
			var ep *directEndpoint
			if want("direct") || want("bounded") {
				ep, err = app.directEndpoint(ctx, rf.model)
				if err != nil {
					return err
				}
			}

			if want("pi") {
				home, _ := os.UserHomeDir()
				piBin := filepath.Join(home, ".pi", "agent", "install", "releases", piVersion, "node_modules", ".bin", "pi")
				if _, err := os.Stat(piBin); err != nil {
					return fmt.Errorf("pi %s: %w (installed releases: %s)", piVersion, err, installedReleases(home))
				}
				nodeBin := filepath.Join(home, ".local", "share", "pi-node", "current", "bin")
				pr := &benchmark.PiRunner{
					Options: benchmark.PiOptions{
						Binary: piBin, NodeBin: nodeBin, Model: piModel,
						Thinking: thinking, Timeout: timeout,
					},
					FixturesDir: fixtures, WorkRoot: work(app),
				}
				piVer := pr.Version(ctx)
				if piVer == "" {
					app.printf("warning: %s --version failed; results will not carry the Pi version\n", piBin)
				}
				arms = append(arms, benchmark.Arm{Name: "pi", Run: func(ctx context.Context, model string, spec benchmark.TaskSpec) benchmark.HarnessResult {
					res := pr.RunOne(ctx, model, spec)
					hr := benchmark.HarnessFromPi(res)
					hr.Versions.Pi = piVer
					benchmark.ApplyBehaviour(spec, &hr, res.FilesChanged, benchmark.WriteCalls(res.Tools))
					return hr
				}})
			}

			if want("direct") {
				dr := &benchmark.DirectRunner{
					FixturesDir: fixtures, WorkRoot: work(app), Rules: app.riskRules(), Timeout: timeout,
					Tokenize: ep.tokenize, Model: ep.pin, TaskDirs: []string{tasksDir},
					Settings: map[string]any{"approval": approval, "timeout": timeout.String()},
					NewRunner: func(ctx context.Context, root, stateDir string) (*direct.Runner, func(), error) {
						sess, err := direct.NewSession(filepath.Join(stateDir, "sessions"), root, ep.provider, ep.model)
						if err != nil {
							return nil, nil, err
						}
						opts := app.directOptions(root, root, approval, ep)
						// A benchmark is the project and the model alone:
						// no personal instructions, notes, commands, hooks
						// or servers.
						opts.UserInstructions, opts.MemoryFile, opts.UserDir = "", "", ""
						opts.Hooks, opts.MCP = nil, nil
						opts.SkillDirs = opts.SkillDirs[:len(opts.SkillDirs)-1]
						opts.AgentDirs = opts.AgentDirs[:len(opts.AgentDirs)-1]
						opts.CheckpointDir = filepath.Join(stateDir, "checkpoints")
						r := &direct.Runner{Gateway: ep.newGateway(sess.ID), Session: sess, Opts: opts}
						return r, func() { r.Close() }, nil
					},
				}
				arms = append(arms, benchmark.Arm{Name: "direct", Run: func(ctx context.Context, model string, spec benchmark.TaskSpec) benchmark.HarnessResult {
					res := dr.RunOne(ctx, ep.model, spec)
					hr := benchmark.HarnessFromDirect(res)
					hr.Versions.Build = buildinfo.Version + "@" + buildinfo.Commit()
					benchmark.ApplyBehaviour(spec, &hr, res.FilesChanged, benchmark.WriteCalls(res.Tools))
					return hr
				}})
			}

			if want("bounded") {
				p, err := app.profile(rf.model)
				if err != nil {
					return err
				}
				sb, err := app.sandbox(rf.unsafeNoSandbox)
				if err != nil {
					return err
				}
				sr := &benchmark.SuiteRunner{
					FixturesDir: fixtures, WorkRoot: work(app), Sandbox: sb,
					Model: modelPin(p), ServerBinary: app.serverBinary(), TaskDirs: []string{tasksDir},
					Settings: map[string]any{"timeout": timeout.String()},
					NewRunner: func(ctx context.Context, stateDir string) (*orchestrator.Runner, func(), error) {
						paths := config.Paths{Runtime: app.Paths.Runtime, Config: app.Paths.Config, Data: filepath.Join(stateDir, "data"), Cache: filepath.Join(stateDir, "cache"), State: filepath.Join(stateDir, "state")}
						if err := paths.Ensure(); err != nil {
							return nil, nil, err
						}
						st, err := store.Open(ctx, paths.StateDB())
						if err != nil {
							return nil, nil, err
						}
						r, cleanup, err := app.buildRunnerWith(ctx, rf, st.DB, paths)
						if err != nil {
							st.Close()
							return nil, nil, err
						}
						return r, func() { cleanup(); st.Close() }, nil
					},
				}
				arms = append(arms, benchmark.Arm{Name: "bounded", Run: func(ctx context.Context, model string, spec benchmark.TaskSpec) benchmark.HarnessResult {
					res := sr.RunOne(ctx, p.Name, spec)
					hr := benchmark.HarnessFromTask(res)
					hr.Versions.Build = buildinfo.Version + "@" + buildinfo.Commit()
					benchmark.ApplyBehaviour(spec, &hr, benchmark.FilesFromPatch(res.AgentPatch), benchmark.WriteCalls(res.Intel.AgentTools))
					return hr
				}})
			}

			if len(arms) == 0 {
				return fmt.Errorf("no arms selected (--arms %q)", armsFlag)
			}
			hb := &benchmark.HarnessRunner{
				Arms: arms, Tasks: tasks, Trials: trials, OutDir: outDir, Seed: seed,
			}
			rep, err := hb.Run(ctx)
			if rep != nil {
				modelName := rf.model
				if modelName == "" {
					modelName = "default"
				}
				rep.Model = modelName
				rep.Environment = benchmark.CaptureEnvironment(ctx, modelPin(mustProfile(app, rf.model)), app.serverBinary(), tasks, []string{tasksDir}, fixtures)
				rep.Settings = map[string]any{"trials": trials, "arms": armsFlag, "seed": seed,
					"pi_version": piVersion, "pi_model": piModel, "thinking": thinking, "timeout": timeout.String()}
				if err := writeHarnessReport(cmd, app, rep, outDir); err != nil {
					return err
				}
			}
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&tasksDir, "tasks", "benchmarks/harness-2026-12/tasks", "task definitions directory")
	f.StringVar(&outDir, "out", "benchmarks/harness-2026-12/results", "results directory (report.json and report.md written here)")
	f.StringVar(&fixtures, "fixtures", "benchmarks/fixtures", "fixtures directory")
	f.IntVar(&trials, "trials", 1, "trials per task×arm (interleaved, rotated, resumable)")
	f.StringVar(&armsFlag, "arms", "pi,direct,bounded", "arms to run: any of pi,direct,bounded")
	f.Int64Var(&seed, "seed", 20261212, "arm-order seed (rotation depends on task, seed and trial)")
	f.StringVar(&piVersion, "pi-version", "1.9.1", "Pi release to pin (never the launcher's current-version)")
	f.StringVar(&piModel, "pi-model", "qwen4-local/qwen4-35b-a3b-uncensored-q4_k_m", "Pi provider/model id")
	f.StringVar(&thinking, "thinking", "high", "Pi thinking level")
	f.DurationVar(&timeout, "timeout", 45*time.Minute, "per-task timeout")
	f.StringVar(&approval, "approval", direct.ApprovalAuto, "direct-mode approval policy: ask|edits|auto")
	addRunFlags(cmd, &rf)
	return cmd
}

// work is the benchmark's scratch root (shared with the container engine).
func work(app *App) string {
	w := filepath.Join(app.Paths.Cache, "bench-harness")
	_ = os.MkdirAll(w, 0o700)
	return w
}

// mustProfile resolves a profile for the environment record; an
// unresolvable name yields an empty pin rather than failing the run.
func mustProfile(app *App, name string) model.Profile {
	p, err := app.profile(name)
	if err != nil {
		return model.Profile{}
	}
	return p
}

func installedReleases(home string) string {
	entries, err := os.ReadDir(filepath.Join(home, ".pi", "agent", "install", "releases"))
	if err != nil {
		return "?"
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return strings.Join(names, ", ")
}

func writeHarnessReport(cmd *cobra.Command, app *App, rep *benchmark.HarnessReport, outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	jsonPath := filepath.Join(outDir, "report.json")
	if err := os.WriteFile(jsonPath, benchmark.RedactHome(b), 0o644); err != nil {
		return err
	}
	var md bytes.Buffer
	benchmark.WriteHarnessMarkdown(&md, rep)
	if err := os.WriteFile(strings.TrimSuffix(jsonPath, ".json")+".md", benchmark.RedactHome(md.Bytes()), 0o644); err != nil {
		return err
	}
	_ = recordBenchmark(cmd, app, rep.ID, "harness", rep.Model, map[string]any{"results": len(rep.Results)}, rep)
	names := make([]string, 0, len(rep.Summary))
	for n := range rep.Summary {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		s := rep.Summary[n]
		app.printf("%-8s %d runs: %d passed, %d failed, %d blocked, %d timeout, %d aborted, %d error (%.0f%% success, 90%% CI [%.0f, %.0f])\n",
			n, s.Runs, s.Passed, s.Failed, s.Blocked, s.Timeouts, s.Aborted, s.Errored,
			100*s.SuccessRate, 100*s.SuccessCI[0], 100*s.SuccessCI[1])
	}
	app.printf("report: %s\n", jsonPath)
	return nil
}
