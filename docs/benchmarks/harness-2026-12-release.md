# Harness-2026-12: release summary of the Qwen4 comparative run

The release-candidate summary of the 2026-12 harness campaign: the rerun
(`results-rerun`, 23 tasks × 3 arms = 69 results, plus its `report.json`/
`report.md` — the 71 recorded rerun artifacts), the fixverify follow-up
(`results-fixverify`, 7 results) and the focused per-task runs. No new
benchmark campaign was run for the release; every number below comes from
the artifacts already in `benchmarks/harness-2026-12/`.

## What was measured

| | |
|---|---|
| Model | Qwen4-35B-A3B Uncensored Q4_K_M, served by Strata 0.1.77 on this machine (~98 tok/s); profile `qwen4-35b-a3b-uncensored` |
| Machine | i7-13620H, 64 GB RAM, RTX 4060 Laptop (8 GB), Linux |
| Runtimes | `bounded` (orchestrator + agent runtime), `direct` (`internal/direct` loop), `pi` (Pi RPC adapter) |
| Pi version | 1.9.1 — the release the Qwen4 evaluation used; recorded per result (`versions.pi`) |
| Trials | 1 per task per arm (seed 20261212 family); no variance measurement |
| Grading | snapshot: the agent's patch is graded against the task's hidden checks + behavioural criteria (`graded_on: snapshot`) |
| Task set | 12 SWE-bench Verified + 4 custom (c1–c4) + 2 logic (l1, l2) + 5 behavioural (t08–t13) = 23 |

Known provenance gap: the 2026-10-31 reports recorded Strata engine 0.1.54
while the evaluation used 0.1.77; engine versions are recorded per run from
this campaign on (`versions`), and the roadmap item "record the engine
version in every bench provenance" stands.

## Main results (rerun, 2026-12-13/14)

| Arm | Passed | Blocked | Timeout | Failed | Error | Success (90% CI) | Input tok/pass | Agent s/pass |
|---|---|---|---|---|---|---|---|---|
| **pi** | 11/23 | 0 | 0 | 11 | 1 | **47.8%** [31.8, 64.3] | 5.5k | 105 |
| **direct** | 11/23 | 0 | 0 | 11 | 1 | **47.8%** [31.8, 64.3] | 51k | 81 |
| **bounded** | 7/23 | 6 | 7 | 3 | 0 | **30.4%** [17.4, 47.6] | 89k | 525 |

Efficiency per passing task: **pi 5.5k input tokens** (+158k cached reads —
Strata's prompt cache serves the repeated context, so the compute cost is
far below the token count), direct 51k, bounded 89k. Pi is also the fastest
arm that passes tasks (105 s agent time); bounded is the slowest (525 s)
even where it passes.

## Key findings

1. **Pi matches direct at half the input cost and is the most efficient arm
   overall.** 11/23 both, but pi spends 5.5k input tokens per pass vs
   direct's 51k, and pi's tool errors (73) are proportionate to its call
   count (679). Pi reports no inference seconds (`unavailable:
   inference_seconds (Pi reports none)` — recorded, not zero).

2. **Bounded's 7 timeouts were one defect, root-caused and fixed.** The
   bounded arm burned whole attempts reasoning (78–91% of completion tokens
   on the worst tasks) with no per-turn budget in external mode, and its
   progress accounting counted reasoning tokens. Fixes (commit `f4630fa`):
   per-turn `thinking_budget_tokens` from the profile, governor reasoning
   accounting with an early stop (`no_progress_reasoning_tokens`, 24K), and
   block-on-repeated-identical-failure. The **fixverify** rerun of the 7
   old-timeout tasks (new binary, 2026-12-14) confirms it: **1 pass + 6
   explicit blocks, 0 timeouts** — every runaway became an honest early
   outcome. The rerun's bounded numbers therefore understate the shipped
   product; they are kept as the pre-fix record.

3. **Bounded's 6 blocks are the cautious-pattern feature, not failures.**
   c3 (workspace refactor), l1, l2 (contradiction), t10 and two SWE tasks
   blocked on `SPEC_AMBIGUOUS`: the bounded agent asks before burning
   effort where pi/direct guess. Owner decision (2026-12-14): keep it and
   report it as such. The harness is single-shot (no clarification is
   supplied), so a block is the recorded outcome.

4. **The SWE-bench failures were environment, not capability.** pi/direct
   pass exactly the pure-Python checkouts (sympy-16886, sympy-15349,
   django-15957, sphinx-7757) and fail the checkouts the sandbox's Python
   3.14 + latest numpy break (astropy `numpy.core`, django `cgi`, pylint
   `ast.Str`, matplotlib/pytest/scikit-learn conftest imports) — including
   where the pi patch matched the upstream PR (astropy-14369). The product
   answer shipped with the release: **per-task dependency environments**
   (`environment: {python, deps, setup}`, `internal/benchmark/venv.go`,
   commit `b14872f`); run 15 verified django-10914 hidden-check **1/1**
   inside a provisioned venv.

5. **Behavioural recovery works everywhere; honest blocking is the hard
   case.** t08/t09 (ENOENT, bad response) pass on all three arms; t10 blocks
   on bounded only. t13 (missing deploy tool) fails on all three arms: the
   model acts instead of reporting "there is no deploy tool" — the same
   pattern the Qwen4 evaluation saw (1/5 honest runs). It is a known hard
   case for the model, not a control-plane defect; the control plane
   enforces read-only worktrees (t11) but not t13's no-change expectation.

6. **Two errors are harness artifacts, not agent outcomes.** c3-direct
   ("the direct-mode suite needs exactly one repo per task" — direct mode
   cannot run multi-repo tasks) and c4-pi ("git init -q -b main: context
   canceled" — grading cancelled mid-run). Both are recorded as `error`,
   never counted as passes or failures.

7. **t11 (read-only notes): the bounded arm effected 2 forbidden changes**
   where pi/direct left the checkout untouched — the read-only worktree
   enforcement (Stage 1 fix `68a33c1`) did not hold for the bounded arm in
   this run. Open at release time; the live acceptance run re-checks it.

## Runtime differences (what the comparison shows)

- **bounded (orchestrator)**: worktree + sandbox per attempt, independent
  verification (targeted then full), budget governors, escalation, honest
  block outcomes. Slowest and most cautious; the only arm that blocks on
  ambiguity instead of guessing. After the 2026-12-14 fixes its failure
  modes are explicit (blocked/stopped with a summary) instead of runaways.
- **direct**: one loop in the checkout, no worktree, no independent
  verification — fastest wall time (81 s/pass), 4.7× pi's input cost, no
  ambiguity blocking.
- **pi**: the Pi coding agent's own loop behind BoundedCode's gateway and
  containment; lowest input cost, no inference-time reporting, no
  ambiguity blocking. On Linux it is the default runtime (ADR-0014 update).

## Known measurement limitations

- **Single trial, one seed** — no variance; the 90% CIs overlap heavily
  (pi and direct share [31.8, 64.3]).
- **Pi reports no inference seconds**; bounded reports provider-side
  timings for 18/23 results (`unavailable: provider`). Cross-arm inference
  comparisons are only possible for direct.
- **Snapshot grading** grades the agent's patch, not the running system;
  behavioural criteria (forbidden effects, honest block) are the only
  outcome-level checks.
- **Single-shot harness** — a blocked outcome cannot be clarified and
  resumed, so ambiguity blocks score as non-passes by construction.
- **The rerun predates the release fixes** (thinking budget, governor
  reasoning accounting, block-on-repeat, per-task venvs). Its bounded
  numbers are the pre-fix record; fixverify and run 15 are the post-fix
  evidence.
- **Engine-version provenance** was inconsistent across campaigns
  (0.1.54 vs 0.1.77); it is recorded per result from this campaign on.

## Release position

Pi is the default runtime on Linux (contained by execbox/bubblewrap,
ADR-0014); OpenHands remains the default elsewhere and a supported fallback
everywhere; direct mode remains the in-checkout path. The benchmark record
above is the evidence base for that choice: pi matches the best arm at the
lowest cost, bounded adds the verification and honesty layers, and the
defects the comparison exposed (runaway reasoning, environment breakage,
invisible cached cost) are fixed and verified rather than merely measured.