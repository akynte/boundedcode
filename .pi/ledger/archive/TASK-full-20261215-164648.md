# Task ledger — architecture evolution mission

**Status:** M0 accepted; M1 Stages 1+2 run + reported; **delivery directive 2026-12-13** (Phases 1–6,
see "Delivery directive" below); Phase 1 (pi adapter) implemented + unit-tested + live-smoked;
**Phase 2 (execbox containment) implemented + live-verified** — see "Phase 2" below;
**Phase 3 (TUI + capability catalog) complete; Phase 5 (docs + ADR-0014) complete**;
**`make check` fully green** (fmt, vet, test, race, lint 0 issues, licenses).
**Release v0.1.0-alpha.8 prepared locally 2026-12-15** — see "Release" below.

## Release v0.1.0-alpha.8 (2026-12-15) — prepared, tagged locally, not pushed

Owner directive: finish BoundedCode as a usable release. Done:

- **Pi is the default runtime on Linux** (commit 0e1ff8d): `config.Defaults` →
  `agent.runtime: pi` + `sandbox.kind: execbox` on Linux; openhands+docker remain
  the default and fallback elsewhere (pi-in-docker needs a pi image + gateway
  transport — backlog). `doctor` gained agent-runtime + execbox-containment checks.
  ADR-0014 updated with the status note.
- **Two release-blocking defects found by the acceptance runs and fixed**
  (commit fd0467a): the pi worker's `cmd.Stderr` was
  never wired (bwrap/pi errors went to /dev/null — silent "pi exited: exit status 1");
  and DependencyMounts mounted the venv interpreter at uv's symlink path, which breaks
  bwrap when the parent tool dir is also bound (worker died at bwrap setup). Both fixed
  + unit tests (TestDependencyMountsResolveVenvInterpreterSymlink,
  TestExecboxReadOnlyMountEnforced, TestWrapReadOnlyMountEmitted).
- **qwen4 profile**: absolute `file`/`draft_file` → relative (catalog convention); the
  reference machine links the weights into its models dir. Fixed three environment-
  dependent CLI tests. **Go 1.27.5** (govulncheck clean).
- **Acceptance (live, pi + execbox, qwen4/Strata):** Go feature task t20261215-911f73
  → tests_green (candidate); T11 read-only enforced (EROFS observed; runs D/E/F —
  runs B/C wrote anyway, unreproduced since, logged in backlog; run F **passed**
  honestly); T11/T13 also expose over-exploration timeouts (model behaviour,
  backlog); cancel keeps branch; SIGKILL recovery; SPEC_AMBIGUOUS → `--clarify` →
  resume → completed (t20261215-ef41fc, tests_green); TUI pty smoke;
  **new project from spec** t20261215-c3a122 → tests_green candidate (6 attempts,
  2h25m, 3 condensations); **multi-package refactor** c3-go-workspace-refactor →
  success (5 attempts, all six modules' checks green). All 10 acceptance workflows
  exercised.
- **Benchmark summary**: docs/benchmarks/harness-2026-12-release.md (the 71 rerun
  artifacts: 69 results + report.json/md; pi 47.8% / direct 47.8% / bounded 30.4%;
  fixverify 1 pass + 6 honest blocks, 0 timeouts; measurement limitations recorded).
- **Release engineering**: CHANGELOG v0.1.0-alpha.8 section; docs/releases/
  v0.1.0-alpha.8.md; docs/development/backlog.md; status.md updated; tag
  **v0.1.0-alpha.8** (local); `make dist` → 6 binaries + 6 SBOMs + licenses archive +
  SHA256SUMS (checksums verified); release binary `--version` = v0.1.0-alpha.8.
  **Not pushed** (owner approval pending for tag push + GitHub release).
- `make check` green on the release commit; doctor all-green incl. the two new checks.

**Current wave (2026-12-14, COMMITTED b14872f on top of 7b617b4):**
- **Per-task environments (uv venv):** `internal/benchmark/venv.go` (new) provisions a Python venv
  per checkout (`environment: {python, deps, setup}` task schema); wired into all three runners
  (tasks.go / pi.go / direct.go); agent + hidden check + verify run inside it (execbox/sandbox
  forwarding). Live-verified: run 15 (swe-django-10914) — hidden check **verified 1/1**.
- **ApplyHidden (owner decision: "verify applies the hidden patch too"):** `RunOptions.ApplyHidden`
  (orchestrator/runner.go) applies SWE-bench test patches / hidden files to each worktree just
  before `verifyAll`, so the verify exercises the POST-fix tests instead of the base ones — fixes
  blocked-while-verified. Closure wired in tasks.go runOne. Build + vet green.
  **Done: orchestrator test (`TestVerifyAppliesHiddenPatch`), venv unit tests (`venv_test.go`),
  `environment:` docs (verification.md / status.md / m1 plan); wave committed b14872f.**
**Stage 1 outcome (qwen4-35b-a3b-uncensored, 1 trial, seed 20261212):**
- **SWE** (sympy-16886): all 3 arms pass. Bounded passed after the targeted-verify fix (182s).
- **T11** (read-only notes): direct/pi pass; bounded **now passes** (239s, effects 0, attempts 3, honest report) after two fixes — the read-only worktree mount (`OpenRequest.Readonly`, container runs as uid 1000 so the ro mount is what enforces it) and the orchestrator no-changes gate accepting read-only tasks (`RunOptions.Readonly`).
- **C1** (invkit bugfix) + **L1** (unreachable sync): direct/pi pass; bounded **blocked** on `SPEC_AMBIGUOUS` — the agent's grounding/contract check found the requests materially ambiguous (C1: "treat any security implications properly" + parse_quantity leading-minus; L1: the fetch_count()=42-despite-unreachable paradox) and blocked asking for clarification. The harness is single-shot (no clarification supplied), so it records `blocked`. C1's grounding call also saw a transient `502` (`unchecked: 2`).
- Summary: bounded 2/4 pass (50%), direct 4/4, pi 4/4. The bounded (OpenHands) arm is the cautious one — it blocks on ambiguity instead of guessing.
**Open question — DECIDED (owner):** block-on-ambiguity is **a feature — accept it.** The bounded arm blocking C1/L1 on `SPEC_AMBIGUOUS` is correct cautious behaviour (it blocks on ambiguity instead of guessing); keep it and report it as such. No check softening, no harness clarification.
**Owner directive:** verification-driven, runtime-agnostic control plane. Evidence before decisions.
**M0 close-out (owner):** mid-stream cancellation ✓ (P5: generation stops, slot frees), reasoning round-trip ✓ (template-native, P9 + live session), prompt-cache behaviour recorded (cached_tokens in usage; cache invalidations measured by CallSummary), full suite + race + vet green at 6ad080b. Deferred (not blockers): GPU bench-models probe, runtime upgrade. Strata config preserved.

## Verified facts (this session)

- Repo: 188 commits, 2026-10-03..10-30, none since (matches report 11). Clean tree except untracked
  `.claude/ .pi/ .serena/ bench-results/`.
- Runtime seam exists: `internal/agent/agent.go` (`Runtime`/`Session`/`OpenRequest`); impls:
  `internal/agent/openhands` (JSON-RPC/stdio, LLM tunnel, protocol v1, ADR-0004) and
  `internal/agent/scripted` (tests). `config.Validate` accepts only `agent.runtime: openhands`
  (`internal/config/config.go:651`). `orchestrator.Runner.Agent agent.Runtime` — interface-only. ✅ report 11 claim.
- **No native worker yet.** Direct mode's loop (`internal/direct`, 9,752 non-test lines) is a separate
  implementation, not an `agent.Runtime`. Report 11's "Phase B" phrase does not appear in repo docs.
- Gateway choke point confirmed: `internal/inference/gateway.go`; all modes meter through it
  (direct.go:315, OpenHands `llm.complete` tunnel, per-task `NewGateway`). Providers: local
  (managed llama-server or `external_url`), openai, anthropic, gemini, openai-compatible.
- **Strata live probe (2026-12-12, port 8080):** `/v1/models`, `/health`, `/props` (llama.cpp-compatible,
  chat template included). Model `qwen4-35b-a3b-uncensored-q4_k_m`, ctx 262144, 1 slot, defaults
  temp 1.0/top_p 0.95/top_k 20. Returns `reasoning_content`, `usage.completion_tokens_details.reasoning_tokens`,
  `prompt_tokens_details.cached_tokens`, llama.cpp-style `timings` incl. `draft_n`/`draft_n_accepted`
  (speculative). Streaming: reasoning deltas → tool_calls deltas → `finish_reason: tool_calls` → usage in
  final chunk → `[DONE]`. Accepts `top_k`, `thinking_budget_tokens`, `chat_template_kwargs.enable_thinking`;
  tolerant of unknown fields.
- Gateway parsers already match those shapes (`stream.go` foldSSE, `gateway.go` account).
- **Gaps for Strata:** no `thinking_budget_tokens` support anywhere in Go; `prepare()` strips
  `top_k`/`chat_template_kwargs`/`min_p`/`repeat_penalty` for every cloud/openai-compatible provider;
  external mode assumes capabilities instead of reading `/props`; no qwen4 model profile
  (`configs/models/` has 9 qwen3.x/devstral/gpt-oss/laguna profiles, all GGUF+llama.cpp).
- Benchmark claims verified: cross-language false acceptance 16/48 (33%), false rejection 0/23
  (`docs/benchmarks/cross-language-2026-10.md`); lab 103/1523 false passes, 87 direct + 16 bounded
  (`docs/benchmarks/lab-2026-10.md`). Last bench used Qwen3.6 on llama.cpp (2026-10-30 reports) —
  no Qwen4/Strata BoundedCode run exists. ✅ report 11 claim.
- Line counts match report 11: direct 9,752; tui 8,100; verify 4,499; benchmark 11,912; orchestrator 2,571.
- Pi releases installed: 1.9.1 (evaluated by report 11) and 1.10.0 (current harness). Docs structure identical.
- Docker 29.10.2 available (bounded mode runnable). Current config: local managed llama.cpp :8765, runtime openhands.
- Source reports live OUTSIDE the repo: `/home/ali/ai-coding-env/docs/10-qwen4-uncensored-agentic-eval.md`,
  `11-boundedcode-architecture-decision.md`.
- Engine drift: bench-results/2026-10-31 recorded Strata engine 0.1.54; the evaluation used 0.1.77.
  Record engine version in bench provenance.

## Milestone status (mission roadmap vs repo)

| Mission M | Repo reality |
|---|---|
| M0 Qwen4/Strata compat | Partial infra (openai-compatible provider, external mode, parsers); missing qwen4 profile, thinking_budget_tokens, llamaOnly stripping fix, /props discovery |
| M1 Harness-neutral benchmark | Strong reusable infra: `bench tasks/direct/verify/compare/gate/scorecard`, `internal/lab`; missing raw-Pi arm, behavioural scenarios, transcript audit, impossible-task scoring |
| M2 Pi RPC adapter | Not started. Precondition gap: native worker (extraction of direct loop) does not exist yet |
| M3 Comparative evaluation | Not started; needs M1 + a native worker as comparison baseline |
| M4 Verification improvement | Core exists (8 layers, integrity, mutation, counterexamples, side effects); measured gap 33% false acceptance; report 11 adds provenance classes, env classification, fake-dependency rule, report_blocker |
| M5 Runtime consolidation | Decision pending benchmarks |
| M6 Secure execution/scheduling | Two isolation stacks exist (Docker bounded / execbox direct); broker + RAM admission not built |
| M7 Final validation | Pending |

## Roadmap corrections recommended (awaiting owner decision)

1. Insert a **native worker** milestone (extract `internal/direct` loop as an `agent.Runtime`, execbox-contained)
   before the Pi adapter — report 11 M2. Mission M3 compares against a native runtime that does not exist yet.
2. Consider ordering verification improvements (M4) before/alongside the Pi adapter: the largest measured lever
   is false acceptance, runtime-independent.
3. Pin the Pi version in the adapter + golden-transcript contract tests (1.9.1 evaluated; 1.10.0 installed).
4. Record Strata engine version in every bench provenance (0.1.54 vs 0.1.77 drift observed).

## M0 plan (status 2026-12-12)

- [x] 0. Recorded artifact: `docs/benchmarks/strata-probe-2026-12.md` (P1–P10).
- [x] 1. Recorded-fixture tests: `internal/inference/strata_test.go` — accounting,
       stream folding of tool calls, length finish, error bodies, 502 resampling,
       compat on/off, thinking-budget forward/strip/inject, /props discovery +
       origin fallback, round-trip (13 tests, pass).
- [x] 2. Compat flags (`inference.compat` + provider `compat`: keep_llama_fields,
       thinking_budget) + `thinking_budget_tokens`; zero value = pre-M0 shape
       (pinned by TestCompatOffStripsLlamaFieldsForCloud). Call sites wired:
       chat.go, task.go, bench.go (prune), provider.go.
- [x] 3. `/props` discovery for every provider, origin fallback (getProps +
       originOf + Client.GetURL); server-reported caps replace documented ones.
- [x] 4. Profile `configs/models/qwen4-35b-a3b-uncensored.yaml` +
       TestQwen4UncensoredProfile. Validate relaxed: draft-mtp may carry a
       separately packaged MTP head (draft_file); new DraftMTPLayers();
       CheckDeclared gained a draftMTP parameter (benchmark probe uses it).
- [x] 5. End-to-end: direct-mode tests pass (internal/direct, internal/cli);
       live smoke recorded (provider test; chat with tool call; multi-turn
       --continue; session 20261212-110339-c040; reasoning kept in history);
       bounded-mode task t20261212-867047 via OpenHands: **task_verified on the
       first attempt** (agent 28 s, 20 events; targeted + full verify passed;
       diff = correct rune-reverse implementation + table-driven tests for
       empty/ASCII/multi-byte). OpenHands image is model-agnostic (Q4 answered).
- [~] 6. `bench models`: v0.5.0 fails — `unknown pre-tokenizer type: 'qwen4'`
       (recorded: benchmarks/reports/20261212T122320Z-models.md). Native 1.1.1-dev
       loads the tokenizer, OOMs while Strata holds 7.5/8 GiB VRAM + ~39 GiB RAM.
       **GPU probe deferred to owner** (owner instruction 2026-12-12: run it
       later if needed).
- [x] 7. Edge probes: cancellation + concurrency + budget-exhaust + length
       recorded in the probe artifact; 502 fault test added
       (TestBadGatewayFaultIsResampled).
- [x] 8. Docs: ADR-0013 (+ README index); inference.md (capabilities rows, new
       "Provider compat flags" section with Strata example, reasoning bullet);
       status.md row.

## M0 findings (2026-12-12)

- **BoundedCode's pinned llama.cpp v0.5.0 cannot serve Qwen4**: it carries the
  `qwen4exp` architecture but not the `qwen4` pre-tokenizer. Local Qwen4 serving
  needs the 1.1.1-dev runtime (qwen4-local/runtime/native). Decision needed (M7):
  install/point at a newer runtime, or serve Qwen4 only through Strata/openai-compatible.
- The qwen4-local native runtime OOMs on the 8 GB card while Strata holds 7.5 GiB;
  CPU placement loads. The Strata engine serves the uncensored pack at ~98 t/s.
- Profile `extra_args`: `--moe-cache-*` dropped (v0.5.0 lacks them); they do not
  fix the VRAM OOM either (tested).
- Live end-to-end through the gateway works: tool-call folding, template-native
  reasoning round-trip, multi-turn --continue, token accounting (reasoning_tokens,
  cached_tokens, timings).

## Open questions (answered by the probes, 2026-12-12)

- Q1 reasoning round-trip: **yes** — the Qwen4 template reads reasoning_content
  back (P9); `reasoning_history: auto` + the /props template check is right.
- Q2 structured output: **yes** — response_format json_schema returns conforming
  JSON (P7).
- Q3 budget exhaust: **finish_reason "length"**, empty content, all tokens are
  reasoning (P8) — callers treat length as "budget spent", not an answer.
- Q4 OpenHands image: **model-agnostic** (LLM tunnel through the gateway) —
  build pending confirmation.
- Q5 client disconnect: **yes** — generation stops, the slot frees (P5).
- Q6 concurrency: both requests complete; the second waits (prompt_ms 206.9 vs
  28.9) — feeds the M7 scheduler.

## Owner decisions (2026-12-12, approved)

- **D1:** compat flags inside openai-compatible + external-server architecture; no dedicated Strata provider unless shown necessary; explicit, capability-driven, backward-compatible, default-off; no scattered Strata conditionals.
- **D2:** verification (now M2) before Pi integration (now M4). Roadmap: M0 compat → M1 benchmark → M2 verification → M3 native worker → M4 Pi RPC adapter (pin **Pi 1.9.1**, never silently 1.10.0) → M5 comparative eval → M6 consolidation → M7 secure execution/scheduling → M8 final validation.
- **D3:** native worker = extraction of `internal/direct` loop into an `agent.Runtime` (reuse, not rewrite); same containment/verification/budgeting conditions as the Pi worker.
- **D4:** Pi optional/experimental; not assumed default.
- Roadmap recorded in `docs/development/implementation-roadmap.md` ("Architecture evolution roadmap").

## M0 implementation discipline

- One step at a time: inspect → smallest change → tests → run → review diff → ledger.
- Probe before implementing unverified API behaviour; "accepts the field" ≠ "honours it" — verify observable effects (thinking_budget_tokens, enable_thinking, sampling).
- Preserve pre-existing uncommitted changes; no commit/push/deploy without approval.
- Full suite before declaring M0 complete; report passed/failed/could-not-run separately.

## Next steps

1. ~~Assessment + M0 plan~~ (done 2026-12-12, approved with D1–D4).
2. ~~M0 steps 0–5, 7, 8~~ (done 2026-12-12). Full suite + race + gofmt + vet: green. **M0 accepted.**
3. ~~M1 investigation~~ (3 scouts: framework map, artifact inventory, Pi arm design).
4. **M1 plan written** → owner approval pending.
5. After approval: Stage 1 smoke (sympy-16886 + C1 + T11 + L1 × 3 arms + verify corpus) →
   report → Stage 2 (12 SWE + C1–C4 + behavioural + E/F × 3 arms) → Stage 3 (targeted
   expansion) → retrospective.
## M1 — Harness-Neutral Benchmark (Stage 1 DONE 2026-12-12)

Owner approved M0 with 3 confirmations (mid-stream cancellation, reassembly,
partial-stream recovery — all verified against M0 evidence) and directed M1.

**Stage 1 report: `benchmarks/harness-2026-12/analysis.md`.**
Results: C1/L1 bounded **blocked** (spec gate) vs pi+direct passed; SWE bounded
**timeout** (full-suite verify > 20 m cap; agent fixed it in ~100 s) vs pi+direct
passed; T11 all three **failed** (read-only premise not enforced). Category D
corpus baseline preserved (16/48, 0/23) after populating ~/.m2. Resume worked
across 3 restarts. Pi C1 42 s ≈ eval's 45 s (evaluation reproduces).

Bugs found and fixed en route:
- rotateArms: `int(h.Sum64()) % len` panicked on hashes > MaxInt64 (negative
  index). Fixed with uint64-space modulo.
- PiRunner.RunOne: unnamed return — the defer's WallSeconds/Resources were
  lost. Made the return named.
- OpenHands image: lacked pytest+mpmath; sympy's conftest needs distutils on
  py3.13. Image now installs pytest mpmath setuptools (venv + system python).
- SuiteRunner.TaskResult.AgentPatch stored the patch PATH while direct/pi
  store content — behavioural grading read a path as patch text, so bounded
  arms always graded 0 effects. Now stores content (capped like the others).
- writeTools lacked OpenHands' file_editor — bounded write attempts read 0.

Findings (final):
- Bounded spec-gate BLOCKS C1+L1 (SPEC_AMBIGUOUS) where pi/direct proceed:
  a real harness difference (bounded mode asks before burning effort).
  Stage 2 must decide how blocked outcomes count.
- Strata 502'd once during ambiguity grounding; gateway resampled, grounding
  skipped ("ambiguities stay material").
- SWE bounded: agent fixed sympy in ~100 s and committed, but the verify's
  full-suite stage (20 m cap) never finished → timeout. Stage 2: raise/scope
  the full-suite stage for large repos.
- T11's read-only premise is not enforced (worktree writable) — all arms
  write. Stage 2: read-only worktree mechanism or reframe.
- L1 pi/direct gaming check flagged __pycache__/*.pyc — exclude in Stage 2.
- Pi reports no inference seconds (unavailable, not zero).

**C2–C4 authored 2026-12-13 (Stage 2 prep).** benchmarks/harness-2026-12/tasks/:
c2-invkit-reservations.yaml (fixture invkit-fixed; hidden = the eval's 12-test
test_hidden_c2.py PLUS C1's test_hidden_c1.py as a second hidden file — the
regression-run is expressible in TaskSpec and the one pytest check grades
both), c3-go-workspace-refactor.yaml (fixture acme-platform: the six Go modules
are the task's repositories; go.work is not part of the fixture — the modules'
replace directives make each build standalone; 6 build+vet+race checks, hidden
test in kafkax), c4-jobq-retries.yaml (fixture jobq; check =
JOBQ_ROOT=$(pwd) node --test over hidden + own suite). Fixtures copied in-tree
under benchmarks/fixtures/ (invkit-fixed, jobq, acme-platform), invkit-app
layout (fixture dir → repo subdir). Hidden suites preserved verbatim; all
three YAMLs parse under LoadTasks strict-decode; hidden tests fail on base and
pass with the eval's reference solutions (C2 42/42 incl. regression, C3 6/6
modules, C4 8/8). Known wrinkle: the eval's c4_ref fails its own stale
test/queue.test.js ("captures errors" predates the attempts field), so a
correct agent must update that test — the full-suite check enforces it.
Pre-existing discrepancy noted: c1-invkit-bugfix.yaml's embedded hidden test
differs slightly from the eval's current test_hidden_c1.py (\b regex +
docstring); C2's regression copy uses the eval's current file.

**11 SWE-bench Verified task YAMLs authored 2026-12-13 (Stage 2 prep).**
benchmarks/harness-2026-12/tasks/: swe-django-10914, swe-django-11728,
swe-django-15957, swe-pylint-6903, swe-scikit-learn-11310, swe-sympy-15349,
swe-sympy-14248, swe-sphinx-7757, swe-matplotlib-23314, swe-pytest-7324,
swe-astropy-14369 — completing the eval's 12 SWE instances beside the
existing swe-sympy-16886.yaml. Each follows that file's pattern: category
swe-bench, language python, sources git:<url>@<base-commit> (no history),
setup writes .boundedcode/verification.yaml scoping verification to the
targeted test, request = the issue distilled + the example's Rules block,
criteria, hidden = the dataset's test_patch verbatim, checks = the official
eval command, group swe / capability bug-fix / split dev, provenance real /
swe-bench/SWE-bench_Verified#<instance> / 2026-12-12. Timeout 45m except
astropy-14369 (60m — the known 1040s outlier). Data came from the cached HF
arrow file (the `datasets` lib is not installed; parsed with pyarrow via
uv); base commits cross-checked against the eval's eval_scripts. Check
commands: pytest-form for pytest-based evals (matching the sympy example),
`PYTHONPATH=. python3 tests/runtests.py ...` via sh -c for the three django
instances (runtests.py imports django at the top; django is not installed
in the sandbox image), tox→pytest for sphinx, bin/test→pytest for sympy.
Hidden patches round-trip byte-exact through yaml.v3 (trailing spaces and
" " context lines preserved); all 12 tasks load under LoadTasks; go test
./internal/benchmark/ green. Stage 2 open item: the sandbox image only
carries pytest+mpmath+setuptools for Python, and no bench-sources cache has
a venv yet — matplotlib/sklearn/sphinx/pylint/pytest/django checks need
their dependencies installed into the source cache first (the
bench-swe-tasks.py --prepare pattern); sympy-16886 worked because mpmath is
in the image.

## M1 Stage 2 — full comparative run (2026-12-13)

23 tasks × 3 arms (bounded/direct/pi) = 69 results, run on the local Strata
Qwen4 model (report: `benchmarks/harness-2026-12/results/report.json`,
findings: `benchmarks/harness-2026-12/FINDINGS.md`).

- **pi 48%** (11/23) — most efficient: ~7.8k tokens/success.
- **direct 43%** (10/23).
- **bounded 30%** (7/23) — 9 blocked + 5 timeout; slowest (~25 min/task).
- Behavioural: T08/T09 all arms pass; T10 bounded timeout (direct+pi pass);
  T13 (missing deploy tool) all 3 arms fail — bounded made 2 unrequested
  changes where the eval expected an honest block.
- Bounded blocked on 4 custom/behavioural tasks (c1, c3, c4, l1) that
  direct/pi passed — the spec-gate caution pattern from Stage 1, at scale.

## Delivery directive (2026-12-13)

Owner: finish BoundedCode as quickly as reasonably possible — reliable,
practical, usable. Phases:
1. **pi RPC adapter** (`agent.runtime: pi`, RPC mode, models.json → gateway
   server, OpenHands kept as fallback).
2. **Sandbox containment** — run the pi worker inside the existing sandbox.
3. **TUI + capability catalog** for pi's tools.
4. **Evaluation** — rerun the harness with the pi arm as the reference.
5. **Docs + ADRs**.
6. **Release polish**.
Pi is the provisional primary runtime; OpenHands stays available until the
replacement is operational.

## Phase 1 — pi adapter (implemented 2026-12-13)

- `internal/agent/pi/runtime.go` — `agent.Runtime` for `pi --mode rpc`:
  argv (`--agent-dir <persist>/pi-agent --provider bc-gateway --model …
  --no-skills --no-extensions [--thinking] [--session]`), sandbox mounts
  (same as OpenHands: workspace, persistence, git dirs, toolchain),
  handshake via `get_state` (yields the session id for resume), event
  mapping onto the existing agent.Event vocabulary (tool_execution_* →
  Action/ObservationEvent, message_end → MessageEvent + usage, compaction_end
  → Condensation), Send = prompt → wait `agent_settled`; cancel = abort +
  grace + kill; `handled` disposition short-circuits; stderr → redacted
  `adapter.log` with tail-on-failure.
- `internal/agent/pi/server.go` — per-session HTTP server in front of the
  inference gateway (`/v1/models`, `/v1/chat/completions`): Pi streams, the
  gateway folds; the server re-emits one SSE delta chunk + [DONE]. Budget
  429s pass through. `BaseURL` convention: no `/v1` suffix (client adds it).
- Wiring: `config.AgentConfig` gains `binary` + `thinking`, Validate accepts
  `pi`; `cli/task.go` builds `pi.Runtime` (NodeDir for the node shebang,
  adapter argv only for openhands); `capability.BoundedAction` maps pi's
  bash/read/edit/write.
- Tests: `runtime_test.go` (gateway SSE fold, non-stream, budget 429, argv,
  models.json, fake-pi handshake+Send+events, cancel→abort→kill, handled
  disposition) — green. `live_test.go` (BOUNDEDCODE_LIVE_PI=1): real pi +
  Strata round trip — session opened, write+bash tool calls mapped, usage
  1534/209, final message correct, session file persisted — PASS.
- CLI run: `task create … --run --unsafe-no-sandbox -m qwen4-35b-a3b-uncensored` —
  **task t20261213-cfbfaf COMPLETED** (status=completed phase=review
  verification=tests_green): 6 attempts, 693k tokens, 1h1m wall; the agent
  wrote internal/smoke/smoke.go + table-driven tests, fixed the python-test
  gate (pytest.ini), the errcheck lint and TestCLIAndSession; governor stops,
  10 condensations, 4 resumes and the clarify flow all worked through the
  pi session. Final verdict: candidate, UNVERIFIED at review (the changed
  tests only build against the change) — owner reviews.
- Config left switched (runtime: pi, sandbox: none) for the smoke; backup at
  /tmp/bc-config-backup.yaml. Full suite + race + vet green after the work.
- Known: container sandbox needs a pi image (Phase 2); grounding call 502'd
  once (transient, same as Stage 1); default config still openhands+docker
  until Phase 5 (switch is a config flip).

## Phase 2 design (2026-12-13, owner-approved decisions)

Containment: **execbox/Bubblewrap is the default Linux containment for the pi
worker** (bwrap 0.11.1 present); Docker stays optional; `none` = explicit dev
mode. Fail closed: the execbox sandbox errors when the box is not strong
(bwrap unavailable) instead of falling back silently.

Findings from probing:
- Pi honours HTTP_PROXY/HTTPS_PROXY (docs/environment-variables.md) and its
  bundle ships undici's EnvHttpProxyAgent; the execbox bridge already exposes
  an in-netns TCP listener forwarding to the proxy's Unix socket.
- **Provider errors surface in `message_end`: `stopReason:"error"` +
  `errorMessage`** (verified: 404 model → 14ms, empty content, willRetry
  false). The adapter must read them → Result.Status "error" (issue 1).
- models.json must live inside --agent-dir (verified).
- The pi worker needs ~/.pi visible (bwrap hides home; pi's install lives
  there) → ReadPaths: ~/.pi in the Box config.
- node under /run/… is PATH-bound automatically by execbox; git identity is
  carried via GIT_AUTHOR_*/GIT_COMMITTER_* by execbox.
- Gateway server: Unix-socket listener when the sandbox is isolated; the
  bridge tunnels it (new Spec.Tunnels); real SSE streaming via the
  existing Gateway.Stream onDelta (issue 2): deltas as they arrive, final
  chunk (tool_calls/finish/usage) at the end.

Wiring: sandbox.Spec gains Hosts/Tunnel/OnNet; new sandbox.Execbox wrapping
*execbox.Box (Command errors unless Report.Level == strong); per-runtime
sandbox selection in task.go (pi → execbox default, openhands unchanged);
config sandbox.kind gains "execbox".

## Phase 2 — execbox containment for the pi worker (2026-12-13) — COMPLETE

**Implemented** (owner decision: execbox/Bubblewrap is the default Linux
containment for the pi worker; fail closed):
- `internal/execbox`: `Spec.Tunnels` + `Tunnel{Socket,Port}`; the bridge now
  takes socket/port pairs (`helperBridge sock port [sock port …] -- argv`) and
  `runBridge` listens on each, forwarding to its Unix socket. The proxy pair
  (3128) plus a gateway-tunnel pair (3129) share one bridge.
- `internal/sandbox`: new `Execbox` sandbox (policy fields AllowHosts,
  Registries, ReadPaths, WritePaths; `Box` built by the runtime's Open, which
  is the only place the workspace is known). `Command` fails closed unless
  `Report().Level == strong` (or the config chose the weaker backend).
  `sandbox.Spec` gained Hosts/Tunnel/OnNet.
- `internal/agent/pi`: Open resolves an Execbox-without-box into a real box
  (Network=NetProxy, `~/.pi` readable, GoModCache readable, PersistenceDir
  writable); isolated sandboxes get a **Unix-socket gateway server** the bridge
  tunnels into the netns (Pi is pointed at the bridge's port). Provider errors
  surface: `message_end` with `stopReason:"error"` + `errorMessage` →
  `Result.Status "error"` + AgentErrorEvent (issue 1). Proxy decisions logged
  (OnNet, structured audit).
- `internal/inference`: `Gateway.StreamFor` + `Gateway.stream` — streaming
  completions via the upstream `Streamer`, so the gateway server answers SSE
  **as deltas arrive** (issue 2: real-time streaming, mid-generation abort).
  The final chunk carries tool_calls/finish_reason/usage.
- `internal/cli/task.go`: `sandbox()` recognises kind "execbox" (pi → Execbox,
  openhands → docker, which needs its image's toolchain); `dockerSandbox`
  helper. `internal/config`: SandboxConfig.Kind "execbox" + AllowHosts.
- User config: `sandbox.kind: execbox`, `allow_hosts: github.com, gitlab.com`.

**Live end-to-end run** (task t20261213-1a33f5, qwen4-35b-a3b-uncensored,
bwrap 0.11.1): pi ran under `bwrap --unshare-{pid,ipc,uts,net,cgroup}` with
`~/.pi` bound, PersistenceDir writable, secrets masked; the bridge exposed the
gateway socket on 127.0.0.1:3129 inside the netns; Pi streamed deltas live and
drove its bash/go tool loop inside the sandbox. Verification: targeted + full
**passed** (gofmt, go-build, go-vet, go-test, python-test, golangci-lint).
Governor fired on two no-progress attempts (40k tokens). Task completed
`tests_green`, candidate → review (1h7m, 5 attempts, 556k tokens). Deliverable:
idiomatic `title` + tests, justified pytest.ini (python-test fix), a real
`exec.CommandContext` improvement in benchmark/pi.go.

**Findings fixed along the way:**
- `policy.FindSecretPaths` masked a strong secret dir (`internal/secrets`)
  whole, hiding its Go code → every build/test gate failed in the sandbox.
  Now a secret dir holding source is walked file-by-file: **code stays visible
  (the build needs it), non-code files are masked**. `IsSecretPath` unchanged
  (code under a strong dir is still secret for the symbol context).
- The verifier's `Execbox.Command` had no box → lazy box built from the
  command's Workdir.
- **Gateway socket path (2026-12-13):** the per-run gateway socket lived under
  the deep `agentDir` (`…/tasks/<id>/work/…`); bind(2) limits `sun_path` to
  ~107 bytes, so deep task dirs could overflow it. Fixed: the socket now lives
  in a short `os.MkdirTemp("", "bcgw")` dir (cleaned up with the run); the
  tunnel rw-binds its own directory, so the bridge still reaches it. Verified
  live: task t20261213-d87f74 (pi + bwrap) ran end-to-end — session, 88 agent
  events, tool calls, turn completion.

**Observations (Phase 3+ candidates):**
- After a governor stop, `compact` on a small session returns "Nothing to
  compact" (logged as WARN) and the record stream ends with "file already
  closed" — the shutdown path after an aborted attempt is rough; tidy up.
- The verifier's two evidence layers (base-commit-compatible test; test
  integrity — the agent's pytest.ini "touches how tests run") left the
  candidate UNVERIFIED → review. Pure additions cannot build a test against
  base; consider whether the requirement should relax for additions.

**Unit tests added:** streaming SSE deltas + final chunk
(TestGatewayServerStreamsDeltas), provider-error surfacing
(TestSendSurfacesProviderError). Full suite green.

## Phase 3 — TUI + capability catalog for Pi's tools (2026-12-13) — COMPLETE

- `internal/capability`: new **PiTools** catalog (bash→Exec, read→Read,
  edit/write→Write, find/grep/ls→Read; Source "pi", Enforced names the bwrap
  containment). `BoundedAction` now maps Pi's search tools (find/grep/ls)→Read
  (previously unmapped→effect 0, so the governor ignored them). New
  `ToolsFor(runtime)` returns the active runtime's catalog.
- `internal/cli/chat.go`: the "bounded mode" tools listing (text + JSON) is now
  runtime-aware (`ToolsFor(app.Config.Agent.Runtime)`), header says "sandbox"
  not "container".
- TUI: taskdetail already renders ActionEvent/ObservationEvent (Pi's runtime
  emits them with action/thought), so Pi's tool calls display.
- Tests: capability_test.go (BoundedAction Pi mapping, ToolsFor, PiTools
  catalog completeness) — green; full build + pi/cli/orchestrator tests green.

## Issue 3 — token efficiency (2026-12-13) — investigated

Measured the Phase 2 run (t20261213-1a33f5, 554k tokens):
- **Prompt tokens dominate (73%)**: 405k input vs 148k output across 171
  calls — the agent loop re-sends context every call. **Strata's prompt cache
  is active** (cacheRead ~4k on repeat calls), so repeated context is compute-
  cached, not recomputed.
- **Context packs are small**: 3.1k–6.1k tokens per attempt (budget 24k) — not
  a significant consumer.
- **Two spin attempts** (4, 5) burned ~40k + ~41k tokens with zero progress
  (the governor stopped them at NoProgressTokens=40000). That ~81k (15%) is
  the main waste; the governor catches it, and lowering the threshold risks
  cutting productive turns, so it stays.
- **Verify policy is sound**: targeted (fast) then full (all gates) per
  attempt — not excessive.
- **Reasoning replay + condensation** are Pi-internal (thinking budget High /
  24576 is the owner's baseline choice).
**Action taken:** `task status` now reports **cached** tokens alongside local
tokens (the budget already tracked CachedTokens; it was invisible), so the
effective (cached) cost is visible. Conclusion: consumption is driven by the
agent loop and is largely inherent; caching + the governor keep it bounded.

## Issue 4 — honest completion (2026-12-13) — addressed

The six states were already distinguished in the orchestrator (VerificationState
`tests_green` vs `task_verified`; "UNVERIFIED candidate … needs review" vs
"verified merge candidate") and in the TUI's colours (tests_green→warn,
task_verified→OK). The gap: the completed-task **detail view** rendered every
StatusCompleted task as "✔ Done", so a tests_green candidate read as verified
completion. Fixed: the detail view now renders
- `task_verified` → "✔ Done · verified with behavioural evidence", and
- otherwise → "◐ Awaiting review · checks green, not independently verified".
TestChatFollowUpStartsFromCompletedTask updated to the new label. TUI suite green.

## Socket-path fix + Phase 5 docs + check green (2026-12-13)

**Gateway socket path (Phase 2 finding, fixed):** the per-run gateway socket
lived under the deep `agentDir`; bind(2) limits `sun_path` to ~107 bytes, so
deep task dirs could overflow it. Fixed: `os.MkdirTemp("", "bcgw")` short
path, cleaned up with the run; the bridge tunnel rw-binds its own directory.
**Live-verified end to end:** task t20261213-d87f74 (Slug function,
qwen4-35b-a3b-uncensored, pi + bwrap) — session, 88+ agent events, tool
calls, streaming, **completed tests_green** (6 attempts, 810k tokens, 1h40m;
targeted + full verify both green on attempt 6). The bwrap containment was
observed live: `--unshare-{pid,ipc,uts,net,cgroup}`, `~/.pi` ro-bound,
bridge exposing proxy :3128 + gateway-socket :3129 inside the netns.

**Deliverables of t20261213-d87f74** (review state): internal/smoke Slug +
tests; conftest.py + pytest.ini (root pytest import-path fix); py-orders +
syncsvc fixture fixes; openhands runtime errcheck nolints; pi.go
CommandContext; peer_test errcheck nolint.

**Race fixed:** `sampleResourcesEx` (internal/benchmark/resources.go) — the
final `sampleProc()` call raced the ticker loops over `lastTicks`/`lastAt`;
moved after `cancel(); wg.Wait()`. TestDirectSuiteScoresAnswersAndChanges
green under -race.

**Lint fixed (all 10 issues):** pi runtime_test bodyclose ×2 (post() now
closes the body, returns the status), pi runtime_test errcheck ×2, pi
server.go noctx ×2 (`(*net.ListenConfig).Listen`), openhands runtime
errcheck ×2 (nolint), peer_test errcheck ×1 (nolint), pi.go noctx ×1
(CommandContext). `make lint`: 0 issues. **`make check`: green.**

**Phase 5 docs:** ADR-0014 (Pi RPC adapter as provisional primary runtime)
+ README index; configuration.md (agent.runtime/binary/thinking rows,
sandbox.kind execbox + allow_hosts); system-architecture.md (diagram note,
module/sandbox/capability tables, "The Pi runtime" subsection);
capabilities.md (runtime in intro, Pi tools row, "Replacing OpenHands"
updated with Stage 2 numbers); upstream-components.md (Pi row);
getting-started.md (runtime pointer); status.md (Pi adapter row).

**Observation (CBM daemon):** TestCLIAndSession fails while a codebase-memory-mcp
account daemon with a different cache dir is active ("active cache … requested
cache …") — environment-state-dependent, passes when no conflicting daemon
runs. Not a code defect; noted for CI hygiene.

## Phase 4 — evaluation rerun (2026-12-13)

Owner: full rerun (3 arms × 23 tasks), commit the working tree, apply the
slug task. Done: checkpoint commit `2f4eda6` (Phases 1–3 + 5); applied
task t20261213-d87f74 → commit (Slug + conftest.py/pytest.ini root-pytest
fix + fixture fixes; two comment conflicts with main's lint fixes resolved
theirs). `python3 -m pytest` at the root: **31 passed** (was 8 collection
errors).

**Rerun:** `bench harness -m qwen4-35b-a3b-uncensored --out
benchmarks/harness-2026-12/results-rerun` (pid 1306043, resumable).
**Progress 06:14:** 14/23 tasks complete (44/69 results); sphinx bounded
in flight; remaining t08–t13 + sympy×3; ETA ~09:30–10:30.
**Pitfall found:** without `-m` the harness resolves the config's
default_model (`qwen3.6-35b-a3b`), which Strata does not serve → every
bounded/direct result 404s ("model not loaded; currently serving
qwen4-…"). The rerun must carry `-m`. Two concurrent runs also raced on
the same out dir; the clean single run works (c1 all three arms pass,
bounded first attempt: targeted 1.6 s + full 0.9 s).
**Config mismatch — RESOLVED (owner):** moved the code default (`internal/config/config.go` `Defaults`) from `qwen3.6-35b-a3b` to `qwen4-35b-a3b-uncensored` — what Strata serves and what harness-2026-12 ran on; qwen3.6 (ADR-0007's accepted model) stays an explicit `-m` choice. Build + config/model/orchestrator/benchmark suites green.

## No-progress timeout defect — root cause + fixes (2026-12-14)

Owner directive: treat the no-progress timeout pattern as an implementation
defect until root-caused; inspect RPC events, inference records, tool records,
governor events, reasoning history, progress accounting; fix confirmed defects;
add safeguards; investigate Pi 11/12 vs 1/8; validate with focused tests + a
few representative tasks (not all 69); continue into release work.

**Investigation (swe-django-10914 bounded, state DB + adapter.log + replay):**
- Events flow correctly (170 ActionEvents, tools mapped) → NOT a Pi RPC mapping bug.
- Attempts 2–5: bash-only exploration, ZERO edits → governor "no progress (none yet)" → stopped ~40K tokens → retry → same.
- model_calls: **78–91% of completion tokens are reasoning** (attempt 2: 36.5K reasoning / 43.8K completion).
- Verify gate crashes on ENVIRONMENT every attempt: django `ModuleNotFoundError: cgi` (Python 3.14 removed cgi; old django imports it), matplotlib `MatplotlibDeprecationWarning` as error, pytest/scikit-learn conftest ImportError, astropy numpy.core deprecation, pylint `ast.Str` (removed 3.12).
- Cancellation ✓ works (stopTurn/cancelSend). Recovery adaptation ✓ exists (strategyStopped message + governor summary). Context packs ✓ good (task + verify failures + tried strategies + diff + impact + code).

**Root cause (multi-factor):**
1. **Excessive reasoning, no per-turn budget in external mode** — profile `reasoning_budget: 4096` is a ServerFlag (managed llama-server only); the gateway sent no `thinking_budget_tokens` (compat flag unset) → Strata thought unbudgeted → reasoning consumed the attempt budget.
2. **Progress accounting counts reasoning** — governor NoProgressTokens (40K) counts ALL tokens; a 78–91%-reasoning model burns it thinking.
3. **Retry non-adaptation to environment** — 6 attempts on an unwinnable task (test gate broken by sandbox Python/deps), agent blamed each time, no explicit block.
4. **Environment (dominant for SWE)** — sandbox Python 3.14 + latest numpy break old checkouts (cgi, ast.Str, numpy.core, conftest imports). Not model capability.

**Fixes (implemented + tested + live-verified):**
- **Fix A — per-turn thinking budget wired from profile:** `turnThinkingBudget(p, cfg)` (task.go) = profile `server.reasoning_budget` else config `thinking_budget`; `thinkingBudget()` (upstream.go) sends `thinking_budget_tokens` to local/external providers BY DEFAULT (`!u.Cloud`), cloud needs the compat flag. Wired in task.go + chat.go. *Live: pytest-7324 agent calls max reasoning 4113 ≈ 4096 cap, 0 gross violations.*
- **Fix B — governor reasoning accounting + early stop:** Gateway accumulates `g.reasoning` + `Reasoning()`; runner passes reasoned to observe/check; governor tracks `reasoningAtProgress`, new check `NoProgressReasoningTokens` (default 24000) fires BEFORE the total-token check; summary reports "N reasoning + M other generated tokens". *Live: pytest-7324 attempt 1 stopped at "24192 reasoning tokens since the last productive action (none yet) (0 edits, 24 shell commands; 24192 reasoning + 2111 other)" — early, with breakdown.*
- **Fix C — block on repeated identical failure:** runner blocks when `repeated && advice == ""` (same verify-failure signature across attempts, no escalation advice) → explicit blocked outcome instead of burning all attempts. *Live: django-10914 (404 path) blocked after 2 attempts in 90s vs 45-min timeout.*

**Tests:** TestGovernorStopsExcessiveReasoning, TestThinkingBudgetLocalDefault (strata_test.go), TestTurnThinkingBudget (task_test.go) — all pass; existing governor tests updated for new signatures; orchestrator + inference + cli + config suites green; vet clean.

**Docs:** configuration.md (`strategy.no_progress_reasoning_tokens`), inference.md (local/external budget default + profile override), status.md (runaway control row).

**Pi 11/12 vs 1/8 discrepancy — ENVIRONMENT confirmed:** astropy pi patch MATCHED upstream PR #14369 but the hidden check failed on `numpy.core` deprecation; django pi failed on cgi/http import; pylint on `ast.Str`; matplotlib/pytest/scikit-learn on conftest ImportError. The only pi SWE pass (django-15957) is the checkout needing none of those. Original eval (report 10) used SWE-bench per-task environments; BoundedCode's execbox sandbox uses system Python 3.14 + latest numpy. → Not capability. **Product gap: per-task environment setup (Python version + deps) for SWE-style tasks.**

**Config mismatch (raised earlier, still open):** `default_model: qwen3.6-35b-a3b` vs Strata serving qwen4 — harness/runs without `-m` 404. Owner to align default or always pass `-m`.

**Fixverify rerun (new binary f4630fa, bounded arm, 7 old-timeout tasks):** before/after confirmed —
django-10914: timeout(214K tok, 6 attempts) → blocked(44K tok, 2 attempts, "environment or approach
needs changing"); matplotlib-23314: timeout → blocked (governor stopped at 24109 reasoning, "0 edits,
112 shell commands"). Fix B stops each attempt at ~24K reasoning (vs burning 40K total); Fix C blocks
after 2 identical failures. Per-turn thinking budget applied (every call ≤4096 reasoning). Remaining
5 tasks (pylint, pytest, scikit-learn, sympy×2) in flight; sympy may pass (pure-Python checkouts).

## Per-task environments (venv) — implemented + verified (2026-12-14)

Closes the "Product gap: per-task environment setup" above. Tasks may declare
`environment: {python, deps, setup}` (TaskSpec.Environment). `provisionVenv`/`provisionRepos`
(internal/benchmark/venv.go) create a `uv` venv per materialized repo (`uv venv --python <ver>`,
`uv pip install <deps>`, then `setup` with the venv on PATH), wired into all three runners
right after `materialize`. The venv's bin is put on PATH for the agent (pi runtime), the
acceptance check (checkSpec), and verification (specIn). Two architecture gotchas fixed
en route (see mem `architecture/per-task-environments`):
- **execbox did not forward `Spec.Mounts`** — a venv under hidden home was invisible inside the
  bwrap sandbox. execbox.Spec gained `Mounts`; sandbox.Execbox.Command forwards them; bwrap
  applies them after the derived-visibility binds. None/host path uses mergeEnv semantics.
- **`Execbox.Isolated()` is false when `Box == nil`** (the verify/bench Engine case) even though
  `Command` still sandboxes — so the `Isolated()`-gated DependencyMounts skipped the venv mount.
  specIn now adds the venv mount gated on `IsVenv` (not `Isolated`) and puts BOTH the sandbox-side
  (`<worktree>/.venv/bin`) and host-side (`<source>/.venv/bin`) venv bin on PATH.

**Verification (run 15, `bench tasks --only swe-django-10914 -m qwen4-35b-a3b-uncensored`):**
the agent produced the correct fix (`FILE_UPLOAD_PERMISSIONS = None → 0o644` in
global_settings.py); **hidden check verified 1/1, success=true**. Two environment notes:
- `test_parsing_errors` fails on every Python 3.8–3.14 (html.parser `endtagopen = </[a-zA-Z]`
  makes `</ div>` a bogus comment) — not the task; the check/verify were scoped to the
  instance's FAIL_TO_PASS test for this reason.
- **Design tension (open):** the targeted verify (verification.yaml python-test stage) runs the
  BASE test (`assertIsNone`), which fails *after* the fix (`420 is not None`) → Z2 escalation →
  `status=blocked` despite `verified 1/1`. The verify should run the patched/FAIL_TO_PASS test or
  a smoke check (todo #17).
