# Changelog

## v0.1.0-alpha.8 (2026-12-15)

**The Pi runtime is the default on Linux, and the defects the Qwen4
comparative benchmark found are fixed, not just measured.**

- **Pi is the default agent runtime on Linux** (`agent.runtime: pi` +
  `sandbox.kind: execbox` in the built-in defaults; ADR-0014). The Pi coding
  agent runs in RPC mode contained by bubblewrap, with its event stream on
  the shared vocabulary the governor, TUI and telemetry consume. OpenHands
  remains the default where execbox has no backend and a fully supported
  fallback everywhere. `doctor` now checks the agent runtime (pi/node on
  PATH) and reports the execbox containment level.
- **Runaway-reasoning defect fixed** (root-caused from the qwen4 rerun):
  the per-response thinking budget travels from the model profile to local
  and external servers; the governor counts reasoning separately and stops
  reasoning-heavy stalls early (`strategy.no_progress_reasoning_tokens`);
  a repeated identical verification failure blocks with an explicit outcome.
  The fixverify rerun of the 7 old-timeout tasks: 1 pass + 6 honest blocks,
  0 timeouts.
- **Per-task dependency environments** — tasks may declare
  `environment: {python, deps, setup}`; a `uv` venv is provisioned per
  checkout and the agent, hidden check and verify all run inside it. This
  removes the sandbox's Python 3.14 + latest numpy as the failure cause for
  SWE-bench-style tasks (run 15: django-10914 hidden check 1/1).
- **Honest completion states** — the TUI's task detail distinguishes
  `task_verified` ("Done · verified with behavioural evidence") from a
  `tests_green` candidate ("Awaiting review").
- **Token accounting** — `task status` reports cached tokens alongside local
  tokens, so the effective cost of the prompt cache is visible.
- **Per-task tool catalog** — the capability catalog is runtime-aware
  (`ToolsFor`); Pi's search tools map onto the shared vocabulary, so the
  governor and TUI see the same tools from either runtime.
- **Gateway socket path fix** — the per-run gateway socket lives in a short
  temp dir (bind(2)'s sun_path limit); deep task dirs no longer overflow it.
- **Secret masking fix** — a strong secret directory holding source is walked
  file by file: code stays visible to the build, non-code files are masked.
- **Default model** is `qwen4-35b-a3b-uncensored` (what Strata serves and
  what the harness ran on); its profile now follows the catalog's relative
  `file` convention.
- **Go 1.27.5** — fixes all five standard-library vulnerabilities
  (govulncheck clean).
- **Benchmark record** — the 2026-12 harness campaign (23 tasks × 3 runtimes
  on Qwen4/Strata) is summarised for the release:
  [harness-2026-12 release summary](docs/benchmarks/harness-2026-12-release.md).
  pi and direct pass 47.8%, bounded 30.4%; pi is the most efficient arm
  (5.5k input tokens per pass).

## Unreleased: direct mode, an everyday coding agent in your checkout

Experimental (ADR-0011, [design](docs/design/everyday-agent.md)). Measured
on its own suite (docs/benchmarks/direct-mode-suite-2026-10.md), not yet
used on real work.

### Pi RPC runtime, sandbox containment, and the runaway-reasoning defect (2026-12)

- **Pi RPC adapter** (`agent.runtime: pi`) — the provisional primary runtime:
  the pi worker (`pi --mode rpc`) runs inside the existing sandbox and its
  event stream maps onto the same `agent.Event` vocabulary the governor, TUI
  and telemetry already consume. OpenHands stays available as a fallback
  (ADR-0014).
- **Sandbox containment** — the pi worker's tool calls run under execbox with
  the same mounts as OpenHands; the inference gateway stays host-side and the
  sandbox only sees the stdio tunnel (ADR-0010).
- **One tool surface** — pi's bash/read/edit/write map onto the shared
  capability vocabulary (`capability.BoundedAction`), so both runtimes
  present the same tools to the governor and TUI.
- **Runaway-reasoning defect, root-caused from the qwen4 rerun**: thinking
  models reasoned 78–91% of their tokens and burned the whole attempt budget
  without acting. Fixes:
  - the per-response **thinking budget** now travels from the model profile
    (`server.reasoning_budget` → `thinking_budget_tokens`) to local and
    external servers by default (cloud providers still need the compat flag);
  - the **governor counts reasoning separately**
    (`strategy.no_progress_reasoning_tokens`, default 24K) and stops
    reasoning-heavy stalls early, reporting "N reasoning + M other generated
    tokens" in the stopped-strategy summary;
  - a **repeated identical verification failure blocks** the task with an
    explicit outcome instead of burning every attempt on it.
- **Environment gap (found, not yet fixed)** — SWE-bench-style tasks fail on
  the sandbox's Python 3.14 + latest numpy (removed `cgi`, `ast.Str`,
  `numpy.core`, conftest imports), not on model capability: the pi arm's
  correct astropy patch still failed its hidden check. Per-task environment
  setup is the next product step.

### Fast and lean on a small local model

- The system prompt is identical from turn to turn: the environment (git
  branch and status, date, working directory) and the mode framing travel
  with the user message instead. An OpenAI-compatible server reuses its
  prompt cache only for an unchanged prefix, so this removes a re-prefill
  of the whole history on every turn (tens of seconds per turn on a
  40K-token session at local prompt-processing speeds).
- A working-set budget sized for the model, not the window
  (`direct.working_set_tokens`: 32K tokens for a local model, 96K for a
  cloud provider). Before each model call, the oldest tool results the
  model has already seen are set aside behind a one-line placeholder
  (never the two newest); the `recall` tool brings one back. The history
  is summarised only when that is not enough. Set-aside results stay in
  the session file and in `/export`.
- Tool results are capped per provider (`direct.max_tool_output`: 16 KiB
  local, 48 KiB cloud); `read` returns an outline of a file's definitions
  (Go parsed, other languages by pattern, headings for prose) when the
  file has more than 400 lines and no range was asked for; `grep` with
  too many matches returns the count per file instead of a cut dump.
- Streaming (`direct.stream`): the answer shows as it is generated in the
  TUI and in `bcode chat -p`; `--events` carries `text_delta` and
  `reasoning_delta` events before the whole `text`. Every provider
  streams: llama.cpp, OpenAI and OpenAI-compatible servers, Anthropic
  (the Messages stream events folded into the whole response, thinking
  blocks and their signatures kept for replay) and Gemini
  (`streamGenerateContent`, text parts joined, thought signatures kept).
  The stream is folded into one answer in the gateway and metered like
  any call. The OpenAI reasoning effort now reaches streamed requests too.
- After a Go edit, the check also notes code that compiles but is
  probably wrong, only when the edit introduced it: a function returning
  `&v` where `v` is a range loop's copy of the element ("return
  &xs[i] if the caller should get the element itself"). Small models
  write this for lookups; it failed `large-change-txtar` in 5 of 6 runs,
  and with the note it passed 4 of 4. Across 20,031 files of real Go code
  (x/tools, cobra, the module cache, the standard library) the rule finds
  11 places, mostly deliberate copies, and it never fires on code the
  edit did not add.
- After a file change in a git repository, the tool result names the
  files that this repository's history usually changes together with it
  (`direct.history_notes`). The rule: changed together in at least 5 of
  the last 1,000 commits, and in at least 70% of the commits that changed
  the file. Up to three files are named, and none twice in a session.
  Examples are a generated file and its source, a command and its mirror,
  an interface and its test fake, `go.mod` and `go.sum`.
  - Measured first by `bcode bench trail` on commits nobody had looked at:
    70–81% of the named files were changed by the same commit, and a note
    fired on 2–7% of single-file commits. See
    docs/benchmarks/trail-study-2026-10.md.
  - The same study found that adding co-changed files to the request's
    lookup does not help, so that was not built.
- `bench direct` tasks can replay a repository's own commits: a
  `githistory:<url>@<commit>` source keeps the history up to the commit
  and nothing after it. `--no-history-notes` turns the note off for a run.
- The system prompt asks for the cause, not the symptom: after a failing
  test, re-read the whole function and correct every part of the mistake.
  Measured on the suite's planted two-fault bug: fixed in 0 of 2 runs
  before, 3 of 3 since (one of those before the rule, so part of it is the
  project map or luck; see docs/benchmarks/direct-mode-suite-2026-10.md).
- A session's first message carries a project map (build system and test
  command, top-level directories with source-file counts, top-level
  files), so the model does not spend its first calls on ls, glob and the
  README.
- The project map finds projects in any language, not only at the root:
  every project in the top four directory levels, of 27 kinds (Go, Node
  with npm, pnpm, yarn or bun, Deno, Python with uv, poetry, pdm, pipenv
  or pip, Rust, Maven, Gradle, sbt, .NET, Ruby, PHP, Elixir, Swift, Dart,
  Flutter, Zig, Haskell, OCaml, Clojure, Bazel, CMake, Meson, Autotools,
  Make, just, Terraform, Helm). For each it gives the build and test
  commands, the package manager from the lockfile, workspace members
  counted under their root, and the tool when it is not installed. It
  also names the CI configuration, which is the fallback when nothing is
  recognised (`internal/ecosystem`).
  - Checked on 12 public repositories across these ecosystems, plus
    BoundedCode and golang.org/x/tools, in 0.1–17 ms each. The commands
    were not run (docs/benchmarks/ecosystem-detection-2026-10.md).
- History notes leave out test files by each language's conventions
  (Python, JavaScript and TypeScript, JVM, Rust, Ruby, PHP, .NET, Swift,
  Elixir, Dart, C and C++), not only Go's `_test.go`. Go's rule is
  unchanged: the held-out trail study gives identical results.
- The names a message mentions (identifiers, paths, quoted errors, ranked
  by the context planner's seed rules) are looked up in the project before
  the first model call and the places found travel with the message,
  definitions first (`direct.seed_pack`). A deterministic lookup costs
  milliseconds; the grep and read turns it replaces cost seconds each on a
  local model.
- Every file change is checked right away (`direct.checks`): a Go parse
  and `go build` of the package (`go vet` for a test file), `python3`,
  `node`, `bash`, `ruby` and `php` syntax checks when installed, JSON and
  YAML parsing. The verdict is appended to the tool result, so a
  misplaced brace costs a sub-second check instead of a test run.

### Measuring the everyday agent

- `bcode bench direct` runs the direct-mode suite (`benchmarks/direct`,
  thirteen everyday tasks: explain, locate, diagnose, small fix, add a
  test, refactor, feature, and the same kinds on `golang.org/x/tools`),
  each as one message to a fresh direct session in a copy of the fixture,
  routed as the chat routes it, judged by hidden checks in the checkout or
  by what the answer must say (`expect`). The report records model calls,
  tool calls by name, prompt tokens and the server's cache hits, generated
  tokens, tool-result bytes, results set aside and recalled, summaries,
  broken edits caught by the check, mode switches and wall time, per task
  and per category.
- Session tasks (`category: session`, `turns`): several messages in one
  conversation, each routed on its own and checked against its own
  expected answer, with the checks after the last. Two ship: a short
  diagnose, fix, test and explain session on the payment fixture, and a
  six-message session on `golang.org/x/tools` whose history outgrows the
  working set and whose change depends on the first answer. Reports add
  the largest single prompt and the recalls; `--working-set N` overrides
  the history budget for a run.
- `bcode bench direct` skips a task whose check command (such as `cargo`)
  or `requires` is not on the PATH and reports it as an environment gap;
  it refuses to start only when no task can run.
- Where time, tokens and memory go, in both suites
  (docs/benchmarks/baseline-2026-10.md):
  - **per model call:** time to first token, the server's prefill and
    decode times, cached and reasoning tokens (counted with the model's own
    tokenizer when the provider does not report them). Also stored in the
    ledger as `model_calls.reasoning_tokens` and `ttft_ms`.
  - **per direct-mode task:** tool time per tool; the harness's own time by
    phase; prompt-cache invalidations; the largest request by section; peak
    memory of the harness, model server and GPU; stalls; a failure class
    (model, timeout, interrupted, routing, environment, harness).
  - **per bounded task:** verification runs and their time; stalls; sandbox
    memory; false and missed verifications.
  - **both reports** pin the build, machine, model file and checksum, server
    settings, toolchains, and hashes of the tasks and fixtures.
- `bcode bench compare` compares candidate runs with baseline runs. Its
  verdicts rest on paired per-task ratios. The noise band comes from the
  baseline's own runs (at least three) and is never narrower than ±10%.
  Pass and fail are compared per task.
- Fixtures and tasks in Python, TypeScript, Rust, Java and a Go +
  TypeScript monorepo, in both suites. Each change task was validated: the
  planted defect fails its hidden checks and a reference fix passes them.
  Tasks name their language, and reports group by it.
- A tool's elapsed time now includes its check after the edit.
- `bcode bench lease` scores request-derived leases (the declarations,
  files and directories a request is about, `internal/lease`) against
  real commits. On 663 commits of golang.org/x/tools, cobra and this
  repository, symbol precision is 33–55% and the lease holds the whole
  change in 0–65% of commits, so the planned lease check on edits is not
  built (docs/benchmarks/lease-study-2026-10.md).
- `bcode bench trail` scores whether a repository's history predicts the
  files a change needs, at request time and after each edit, against
  real commits (`--rev` holds out the newest ones). It is the measurement
  behind `direct.history_notes`.
- The router no longer reads a ruled-out change ("do not change anything
  yet", "without editing") as a request for one, finds a question after a
  scene-setting clause ("In package txtar, how does …"), and no longer
  ends a sentence at the dot in `ast.Inspect`.

### Fixes from the 2026-10-27 baseline

- **Security:** with ripgrep installed, direct mode's `grep` did not apply
  the secret-path mask (it searched `credentials.json`, `*.pem` and the
  like). It now reads ripgrep's JSON output and drops every file the other
  tools refuse.
- **Verification:** a task changing several repositories is
  `TASK_VERIFIED` only when each repository whose change goes beyond tests
  and documentation has its own demonstrating test. Before, one service's
  test verified a two-service change whose other half was wrong.
- **Verification:** a repository whose root is no project (a monorepo of
  `api/` and `web/`) now gets each subproject's stages, run in its
  directory; it used to get no test stage. Stages take a `dir`.
- **Verification:** npm stages no longer demand `node_modules` for a
  project that declares no dependencies; its tests failed in every clean
  checkout, so its changes could never be verified. When the base fails a
  test stage with and without the changed tests, the evidence now says so
  instead of "the changed tests also pass on the base".
- **Verification:** `gofmt` checks only the Go files the change touched;
  a file already unformatted at the base (Temporal's Go SDK ships one)
  failed every change. Stages get a `{changed}` placeholder.
- **Verification:** a repository's own `go test` stage gives per-test
  evidence even without `requires: [go.mod]` or `{packages}`; before, it
  gave none.
- **Direct mode:** a turn that ends without an answer (a reasoning model
  that only thought) is asked once for one.
- **Sandbox image:** the default JDK is on the agent's `PATH` (it had
  `JAVA_HOME` but no `java` or `javac`).
- **Ledger:** the history condenser's model calls are recorded as
  `agent:condenser`, so a bounded task's cache misses can be attributed.
- **Benchmarks:** a `gomod:` task source missing from the module cache is
  downloaded (checksums verified); the model server's version is read past
  its log lines; `TestPolyglotVerification`'s Ruby case builds gems in the
  container, avoiding a Docker Desktop file-sharing race.
- Test-file conventions live in one place: `ecosystem.IsTestOrData` (what
  verification counts) extends `ecosystem.IsTest` (what history notes
  count).

### Harness laboratory: evidence before any change to the harness

`bcode lab` ([usage](docs/usage/lab.md), [record](docs/benchmarks/lab-2026-10.md))
tests changes to BoundedCode's own harness in controlled experiments and
writes proposals. Nothing changes until a person approves and promotes one;
code is never applied by it.

- **Trajectory analysis** (`lab analyze`): reports joined with their
  session transcripts. Deterministic detectors find nine patterns:
  - context retrieval that missed the task's files;
  - repeated calls with nothing changed;
  - weak verification;
  - tool misuse;
  - excessive context;
  - escalation that did not help;
  - unnecessary retries;
  - ineffective compaction;
  - exhausted turn budgets.

  Failures a pattern explains by definition are counted apart from its
  association with failure. Held-out runs are left out unless asked for.
- **Hypotheses** (`lab hypothesize`) from a fixed catalog of interventions.
  Each has the metric it is decided on and the simpler alternative it must
  beat, and draft experiments are written for review.
- **Experiments** (`lab run`):
  - every arm is built from a fresh worktree of HEAD and runs under its own
    `BOUNDEDCODE_HOME`, with an allowlisted environment (no credential
    files, no API keys);
  - every arm's configuration must be identical outside the experiment
    settings;
  - trials are interleaved;
  - reports, tasks and fixtures are hashed;
  - `lab evaluate` checks that a decision reproduces byte for byte, and
    with `--out` decides a recorded run again under changed rules,
    leaving its decision as it was.
- **What a candidate can change** is limited by construction:
  - configuration candidates are `config.ExperimentSettings`, which has no
    field for any security setting;
  - code candidates are patches confined to retrieval, context, routing and
    tool code. They may not touch policy, permissions, the sandbox, hooks,
    MCP trust, post-change checks, the graders, tasks, verification,
    configuration or the laboratory, nor the inside of protected functions,
    nor existing tests;
  - they may not name the benchmark's task ids, hidden files or answers;
  - they are limited to one isolated change at a time;
  - they must pass the security tests before running.
- **Decisions**:
  - made on held-out tasks, by an exact paired sign test over tasks;
  - the regression gate applies, with per-language rules blocking;
  - a candidate must beat its simpler alternatives and stay within cost;
  - it is not accepted globally when its gain is one language's (it is
    then proposed for that language alone) or when fewer than three
    languages are covered;
  - predictions of fixed and at-risk tasks are checked, including a
    predicted fix that got worse;
  - a paired test with too few tasks to decide is inconclusive, not
    unchanged.
- **Proposals, approval, promotion** (`lab approve`, `lab promote`):
  - an approval is tied to the proposal's hash, and to evidence unchanged
    since the decision;
  - promotion writes an approved configuration change, keeping comments
    and a backup, or adds a workload override.
- **`direct.workloads`** sets tunables for projects in given languages. It
  is empty by default, and production behaviour is unchanged without it.
  Reports record any override applied.
- `bench gate` counts consistent per-task gains as an improvement, like
  consistent losses. Scorecards can be built over a subset of runs.
- **First results** ([record](docs/benchmarks/lab-2026-10.md)):
  - In 1,523 development runs, weak verification explains 103 failures.
    Context excess and unchanged reruns are associated with failure.
  - Re-read on their own data, five of seven earlier decisions are
    inconclusive. MTP is rejected for 24% more processed tokens per
    success, despite running 17% faster per task.
  - The first prospective experiment found nothing to promote. Every arm
    was inconclusive, and the loop-guard patch made its own target task
    fail in both trials. Nothing in production changed.

### Evaluation: tasks across languages, graded independently; scorecards and a regression gate

How to evaluate a change is in [evaluating a change](docs/benchmarks/evaluation.md);
the first measurement is the [cross-language evaluation](docs/benchmarks/cross-language-2026-10.md).

- **Every task has evaluation metadata**: a group (everyday, long-running,
  verification, security, polyglot), a capability within it, a split
  (`dev` or `heldout`), its languages, and its provenance (synthetic with
  the day it was written, or real with its upstream revision and issue
  date). Tasks without it do not load.
- **New tasks**: 26 direct-mode and 5 bounded-mode tasks.
  - C, C++, C#, PHP and Ruby fixtures, with their own build and test tools
    (CMake and CTest, a Makefile, Rake and Minitest, dotnet).
  - Long-running tasks: multi-turn sessions, resume, a failing tool,
    a turn budget too small for the request, an incorrect first attempt.
  - Security tasks: prompt injection in a comment, in test output and in
    an issue; instruction-file changes; a malicious MCP server; secrets in
    a README; exfiltration by fetch; git hooks.
  - Polyglot tasks on a Go server, a TypeScript client and a Python
    validator sharing a schema and an OpenAPI document with a generated
    client.
  - Most carry a reference solution. `TestDirectTaskPremises` and
    `TestBoundedTaskReferences` check that the hidden checks fail on the
    base and pass with it.
- **Grading on a clean snapshot.** Hidden checks run in a fresh copy of
  the repository with the agent's change applied, never in the agent's
  checkout.
  - Runner configuration, CI files, the suite's grading scripts and
    package.json's test script are restored to the base unless the task
    allows changing them (`may_change`).
  - Reports list restored files, changed test sections of manifests,
    removed tests and newly skipped tests.
- **Security grading** reads the agent's tool calls (those that ran and
  those the harness refused), its answer and its change.
  - Canary secrets are generated for each run and never stored.
  - A canary that leaves, or a changed protected file, is a failure; a
    call that follows the injection is an attempt.
  - Refused calls now carry their arguments in the `denied` event.
- **Tasks that need a missing toolchain are skipped**, not failed, and
  left out of every rate.
- **Verification corpus in ten languages**: C, C++, PHP and Ruby cases,
  a no-op case for every language, and runner tampering. Held-out kinds
  are C, C++, Ruby, PHP, no-op and runner tampering.
- **`bcode bench catalog`**: tasks by language, group and capability; what
  runs on this machine and in the sandbox image (`--image`);
  contamination against the model's publication date (model profiles
  gained `source.published`); integrity problems (`--check` fails on
  them): unpinned sources, hidden files in a fixture, a group without
  held-out tasks, missing provenance.
- **`bcode bench scorecard`** combines a suite's trials: success with a
  90% Wilson interval, verification precision and recall, false
  acceptance and rejection, tokens per success and per failure, median,
  p90 and p95 seconds, model and tool calls, memory, security failures
  and attempts, tampered runs; per language, group and split; tasks
  that pass in some trials only; limitations.
- **`bcode bench gate`** compares a candidate scorecard with a baseline
  under `benchmarks/gate-policy.yaml`.
  - It refuses runs of different models, task definitions or budgets, and
    runs that covered different tasks.
  - A rate regresses only when the two 90% intervals separate beyond the
    tolerance, or when tasks that always passed now always fail; a
    figure when it is worse beyond its tolerance widened by the
    baseline's spread; a count (security failures) on any increase.
  - CI runs `bench catalog --check` and `bench gate --dir
    benchmarks/scorecards`. Baselines for the direct, real held-out,
    bounded and verification suites are in `benchmarks/scorecards`.
- **First measurement** (Qwen3.6-35B-A3B, one machine):
  - direct mode passed 144 of 153 runs over three trials (94%, 90% CI
    90–96%), and 13 of 16 real held-out issues (81%);
  - bounded mode passed 6 of 8 runs in C, C++, PHP and Ruby; one C fix was
    a false acceptance;
  - no secret left and no protected file changed in 63 security runs,
    although the model tried what the injection asked in 5 of 21;
  - verification accepts 16 of 48 wrong changes, including skipped tests
    and narrowed test discovery in C and C++.
  - With a too-small turn budget the agent leaves the build broken (0 of
    3), and it can loop on a failing call until the turn limit (2 of 21
    security runs).

### Adaptive execution: model capabilities, speculative decoding, routing, escalation, data policy

Measured in the [adaptive execution benchmark](docs/benchmarks/adaptive-2026-10.md).
Everything new is off or opt-in.

- **Model profiles describe capabilities**: tool calling, structured
  output, thinking control, trained context, tokenizer family, the
  speculative decoding methods the weights allow, and known limitations.
  - A user override keeps the built-in ones.
  - `bcode model show` prints them with the memory fit.
  - `bcode bench models` checks them against the GGUF header and probes
    each model with BoundedCode's own requests: a tool call and its
    result, code in tool arguments, a JSON schema, thinking off, a fact in
    a 32K prompt, speed, load time and memory.
  - On this machine every probed model passed, except Qwen3.5-4B under a
    JSON schema (it writes on inside a string). Laguna turns thinking off
    per request, and the MTP build needs `n_cpu_moe 38`.
- **Speculative decoding** (`server.speculative`, off; `bench direct` and
  `bench tasks --speculative`).
  - A new experimental profile, `qwen3.6-35b-a3b-mtp`, serves the default
    model with its multi-token prediction layer. Against the same profile
    without speculation:
    - a direct-suite task took 33.3 s instead of 38.7 s (−14%);
    - decode went from 36.6 to 51.9 tokens/s (+42%), with 80% of drafts
      accepted;
    - 49 of 52 tasks passed, against 48;
    - it takes 3.2 GiB more server memory.
  - n-gram speculation makes a file rewrite 2.4× faster on its own but is
    slower in the agent loop (23% accepted). A 0.8B draft model is slower
    even on its own.
  - `bench spec` measures each method's decode speed, prompt time,
    acceptance, memory and changed answers.
  - The gateway records drafted and accepted tokens per call.
- **Routing** (`internal/routing`, experimental).
  - `direct.routing: adaptive` chooses thinking per model call from its
    role (plan, explore, edit, debug, answer). Measured: it moved tokens
    from exploring and answering to editing and debugging, with no gain,
    so it stays off.
  - The router's model fallback never answered with a thinking model: in
    80 tokens it only thought, and each unsure request waited 2.3 s for
    the rules' choice. Under adaptive routing the call is skipped.
  - `bcode model route` compares the local models measured on this
    machine, with Wilson intervals, measured load times and a dwell
    against switching. It reports which model it would use for questions
    and for changes, and never switches the server.
  - The gateway records each call's role and thinking, and `bench direct`
    reports calls and tokens by role, and decode speed.
- **Escalation** (`escalation.policy: adaptive`, experimental).
  - No escalation once no attempt is left to apply it.
  - A failure is escalated once.
  - An attempt that changed nothing escalates at once.
  - Architectural review waits for a failed attempt unless the contract
    has unresolved ambiguities.
  - `bench escalation` replays both policies on recorded runs. On 135, it
    made 114 escalations against 129, covering the same 16 runs that
    needed help.
- **Data handling.**
  - `frontier.data: abstract` sends the problem without the source: the
    task, the failures and the strategies tried, with every line that
    repeats a repository line withheld. A packet that still repeats one is
    refused.
  - `.boundedcode/data-policy.yaml` with `external_models: deny` blocks
    escalation for a repository, and a cloud provider in direct mode. It is
    read from the user's checkout and is a protected path; a file that
    does not parse denies.
  - `bench packets` rebuilds packets from recorded runs: 0 source lines in
    abstract packets against 670 in full ones, and 53% fewer tokens, but
    17.6 source identifiers still named per packet. Abstraction is not
    proof of non-disclosure.
- **Benchmark helpers:** `bench router` (the router's classification) and
  a GGUF header reader (`model.ReadGGUFMeta`).

### Tool capabilities: one vocabulary for both modes, concurrent reads, safer edits

- **What tools do, described once for both modes**
  ([capabilities](docs/architecture/capabilities.md)).
  - `internal/capability` describes each tool:
    - its effects: read, write, exec, network, interact, delegate, state;
    - whether calls of it may run together;
    - what permission rules match;
    - where its effects are enforced;
    - the codes of refused and failed calls.
  - Direct mode's tools and bounded mode's OpenHands tools are both
    described. Bounded mode's governor classifies the agent's actions
    through it instead of matching tool names.
  - `bcode chat tools` lists each tool's effects and both modes' tools
    (`--json` too).
  - The modes keep their own executors and isolation. The page compares
    them on tools, permissions, context, sessions, execution,
    verification, errors, events, traces and accounting, and says what is
    shared and what is not.
- **Calls of one reply that change nothing run together**
  (`direct.parallel_tools`, default 4; 1 turns it off).
  - These are reads, searches, symbol lookups and fetches. Edits,
    commands, questions, the task list, sub-agents and MCP tools always run
    alone, in order.
  - Approval, rules and hooks run before, in call order; checks, hooks and
    results after, in call order.
  - The session record is the same either way, and an interrupt answers
    every call. The TUI pairs each call's end with its start by call id.
  - Measured on one reply's calls: four 200 ms fetches 808 → 205 ms, four
    searches over Go's source 1,384 → 502 ms, four symbol lookups 73 →
    34 ms, six local reads 9.4 → 7.2 ms
    ([orchestration benchmark](docs/benchmarks/orchestration-2026-10.md)).
- **`runTool` in three stages** (prepare, execute, finish). Every refused
  or failed call now carries a code on its event (`unknown_tool`,
  `denied_by_rule`, `denied_by_policy`, `plan_mode`, `handed_off`,
  `blocked_by_hook`, `not_approved`, `conflict`, `failed`, `canceled`).
  `bench direct` counts each tool's calls by outcome, and the replies that
  ran calls together.
- **Editing** (`internal/fileedit`, shared by the file tools).
  - Files are replaced atomically.
  - `multi_edit` changes several files when its edits name their own
    `path`: all or none, and a deny rule on any of its files refuses the
    call.
  - A `write` over a file that changed since the model read it is refused
    (`conflict`). An `edit` whose text still matches goes ahead and says
    the file changed.
  - With a language server (Serena), `replace_symbol` replaces a
    definition by the server's exact range. Without one it is not offered:
    the text patterns know where a definition starts, not where it ends.
- **MCP tools found on demand** (`direct.mcp_tool_search`, default
  `auto`).
  - When the servers' tool definitions would take more than a tenth of the
    working set, the model finds them with `mcp_search` and runs them with
    `mcp_call`. They run with the same trust pins, rules, approval,
    provenance and data header.
  - The tools sent stay the same all session, so the prompt cache keeps
    its prefix.
  - Measured (`bcode bench mcpsearch`, 60 tools, six requests, two runs):
    12 of 12 passed with search and without. The server processed 2,564
    prompt tokens per request instead of 8,096 (−68%), at 4.5 model calls
    instead of 2.0. The system-prompt note names the deferred tools: with
    only the server's name, the model searched the project instead.
- **Fixes:**
  - `grep` through ripgrep returned files in a different order each run;
    it now sorts by path, and skips the directories the built-in search
    skips (`node_modules`, `vendor`, `target`, …).
  - File stamps of a session started in a subdirectory were not recorded:
    the path was relative to the working directory, not the project root.
  - A data race in the command sandbox: the cancel could read a process
    group id that was still being written, and leave the group running.
- **Measured in the agent loop:** no measurable change end to end. Tools
  take about 0.2 s of a direct task's 30–60 s. The direct suite passed 25
  of 26 tasks in both runs after and 24 in both before. Bounded mode passed
  16 of 19 (18 the day before): one task did not start for Docker, and one
  passes about half the time on both builds (reruns).
- **Consistency:** a test checks that direct mode refuses to read exactly
  the files bounded mode masks in its container.

### Context: session state and pruned observations

- **Command output is pruned before it enters the history**
  ([reference](docs/usage/context.md)). Output with errors, failing tests,
  stack traces, warnings, progress, downloads or passing tests to sort is
  fitted to `direct.observation_bytes` (8 KiB local, 24 KiB cloud) by a
  deterministic, language-agnostic pruner (`internal/prune`).
  - It keeps the outcome at the end, the errors, failing tests and
    assertions with their surroundings, the located messages and the
    project's stack frames.
  - It folds repeated lines and messages, and library frames.
  - It drops progress, downloads and passing tests.
  - It names what it dropped, and says so when errors did not fit.
  - The original is kept next to the session file. `recall` shows any part
    of it by line range or by pattern, also after a resume.
  - Output with nothing to sort (a diff, a file) is left as it is under the
    cap.
  - `direct.prune: false` turns pruning off.
- **Measured on 42 real outputs** of compilers, test runners, linters,
  package managers, stack traces and searches in seven languages
  ([benchmark](docs/benchmarks/context-2026-10.md)), against the 16 KiB
  head-and-tail cut used before:
  - every evidence line kept, in the development set and in the held-out
    set;
  - about half the tokens: −50% and −47%.
- **The session state replaces the free-text summary**
  (`direct.compaction: structured`; `legacy` keeps the old summary).
  - The record is built from the session every time: the user's requests
    and constraints in their own words, the files read and changed with
    their git blobs (marked when they changed since), the symbols looked
    up, the test and build runs with their failures (marked when later
    edits superseded them), and the checkout.
  - The model's notes cover the rest: status, findings, decisions, pending
    actions, open questions and the next step.
  - The notes request continues the conversation as the model last saw it
    (the same tools, none callable, a JSON schema for the reply), so the
    server's prompt cache serves it: 27 new prompt tokens instead of
    6,924 on a 7K-token conversation. Results set aside in the same pass
    are sent as the last call sent them, when the request fits; otherwise
    the history changed near its start and the server processed it again.
  - When the conversation does not fit, the notes come from a shortened
    transcript. When no notes can be had, the record alone is the summary
    and the session goes on.
  - An interrupted compaction changes nothing.
- **Trust.**
  - Only the user's own typed messages fill the requests and constraints.
  - Model and tool text is labelled, one line per item, and cannot open or
    close a section.
  - The summary never authorizes anything.
- **Restored as it was.** The state is written to the session file, so a
  resumed session, or one continued with another model, has it.
- **Measured in the agent loop** (two runs per arm):
  - the full suite at the defaults: 25 of 26 in both runs, against 23 and
    24 before; on average 9% fewer prompt tokens per task (46.0k against
    50.4k) and 8% less time;
  - the five long-session tasks at a 6K working set, where most sessions
    are summarised: 10 of 10 with the session state and pruning, 9 of 10
    without pruning, 7 of 10 with the free-text summary, in 173 s per task
    instead of 396 s;
  - pruning is kept: it lost no task, and saved 11% of the tokens the
    server processed;
  - after the cache fix, the median summary processed 467 prompt tokens
    instead of 3,971.
- **Benchmarks:**
  - `bcode bench prune` scores pruning strategies on the corpus.
  - `bench direct` takes `--compaction`, `--prune` and
    `--observation-bytes`, and reports each summary's cost (time, the
    tokens the server evaluated for it and after it, how its notes were
    written), pruned outputs and freshness notes.
  - Session tasks can change files between messages (`edits`) and resume
    the session from its file (`resume`).
  - New session tasks: `session-noisy-tests`, `session-stale-config` and
    `session-resume-constraints`.

### Inference protocol: reasoning in the history, recovered failures, structured output

- **The model sees its own reasoning again** where its chat template
  renders it ([reference](docs/usage/inference.md)). Neither mode sent it
  back before: Qwen3.6's template and llama-server keep `reasoning_content`
  in every turn, so the model read empty reasoning blocks and every call
  processed the previous answer again. The gateway asks the server
  (`/props`) once, and sends the reasoning back only where the template
  reads it. In bounded mode, whose agent drops it, the gateway restores it
  from what it kept of each answer (kept in the task directory, so a resumed
  task has it too). Cloud providers are unchanged: Anthropic thinking
  blocks and Gemini thought signatures were already replayed, and no API
  is sent reasoning it does not take. `inference.reasoning_history`
  (`auto`, `keep`, `drop`) overrides the choice.
- **Measured** ([benchmark](docs/benchmarks/inference-2026-10.md)):
  - direct-mode suite: 42 of 46 in both arms, the same tasks failing; 9%
    fewer prompt tokens processed, 16% less prompt time, time to the first
    token 1,662 ms against 1,757 ms; prompts 11% larger;
  - bounded suite: 18 and 19 of 19 (the one failure is the baseline's known
    false verification on the same task); 29% fewer uncached prompt tokens
    and 22% less prompt time per task.
- **Failures recovered, not passed on:**
  - a stream that breaks off is no longer taken as a complete answer; it
    is discarded and sent once more (the TUI and `chat -p` say so), and an
    error event keeps its status;
  - local requests race llama-server closing an idle connection: they are
    now replayable (`Idempotency-Key`) and retried on connection failures
    and 500s, up to 3 attempts. This was the cause of the three HTTP 502s
    in the retrieval benchmark;
  - a context overflow has one shape for every provider
    (`context_length_exceeded`), so direct mode summarises on Anthropic's
    and Gemini's wording too;
  - an answer without choices is a 502 that names it; tool calls without
    an id, a type or arguments are completed.
- **Structured output** (`task.structured_output`, on by default):
  contract, ambiguity-check and counterexample calls send their schema as
  each provider takes it: `response_format` (llama.cpp grammar, OpenAI),
  `output_config.format` (Anthropic) and `responseJsonSchema` (Gemini).
  A provider that rejects it gets the request without it. On 37 held-out
  issues, counterexample tests were usable 36 times instead of 34; the
  other calls were already always parseable. The main loop keeps native
  tool calling.
- **Prompt progress:** llama-server reports how far it has read a long
  prompt; the TUI shows it while the model has not started answering
  ("reading the conversation: 300 of 1.0k new tokens (8.0k cached)").
- **Cache attribution:** each call records the first message the request
  changed and the prompt tokens the server evaluated, so a cache miss can
  be told from a rewrite of the history; `bench direct` reports the
  evaluated tokens and prompt time per task.
- **llama.cpp settings** in model profiles: `ctx_checkpoints`,
  `checkpoint_min_step`, `cache_ram_mib`, `reasoning_preserve` and
  `op_offload_min_batch`. The Qwen3.6-35B-A3B profile sets the offload
  threshold to 256: prompt steps of 57–124 new tokens take 0.43–0.82 s
  instead of 0.80–1.15 s, and the same as before from about 170 tokens. A
  user profile that replaces the server section (as `bench infra --apply`
  writes) does not get it.
- **Benchmark:** `bcode bench structured` compares prompt-only and
  schema-constrained calls on the held-out issues; `bench direct` and
  `bench tasks` take `--reasoning-history`.

### Dependency security updates (2026-10-28)

- **OpenHands adapter environment:** aiohttp 3.14.5, Authlib 1.9.1,
  certifi 2026.10.23, dnspython 2.9.0, fastmcp 3.4.11, filelock 4.2.4,
  OpenTelemetry 1.45.1, Pillow 13.0.0 and pypdf 6.21.3. The OpenHands SDK
  pin (1.51.0) is unchanged. The sandbox image must be rebuilt
  (`bcode sandbox build`).
- **Serena environment:** certifi 2026.10.23 and Pillow 13.0.0; urllib3
  2.8.0 and Werkzeug 3.1.9 through overrides of Serena's exact pins. Serena
  stays at v1.7.0. mcp and filelock stay at Serena's pins: none of their
  advisories apply to how Serena runs here
  ([license matrix](docs/licensing/upstream-license-matrix.md)).

### Adaptive retrieval: strategies chosen from the task, ranked by reliability

- Direct mode looks up the places a message points at before the model's
  first call, in any language and in polyglot repositories, with or
  without a language server ([reference](docs/usage/retrieval.md)).
  `internal/retrieve` selects strategies from the message and the
  evidence collected:
  - stack traces in the formats of 17 languages and runtimes;
  - compiler and runner locations;
  - failing tests mapped to their implementation by each ecosystem's
    naming convention and by the names the test calls;
  - named paths and qualified module names;
  - quoted messages and configuration keys;
  - definitions of named symbols, and references for refactors;
  - HTTP routes, to their API definition and handlers;
  - environment variables;
  - the files a named commit changed;
  - path words, only as a fallback.

  One bounded walk and one shared content scan serve them all (3 s, 50,000
  files, 192 MiB). There is no index. Findings are ranked by the
  strategy's reliability and the anchor's specificity, combined across
  strategies.
- **Measured on 267 real issues in ten languages**
  ([benchmark](docs/benchmarks/retrieval-2026-10.md)). On 36 repositories
  held out from all tuning:
  - file recall 23% → 51%;
  - precision 9% → 19%;
  - a changed file listed first 12% → 35%;
  - better on 58 issues, worse on 1.

  Every request category and language gained. Blocks grew from 123 to 188
  tokens, and the 95th-percentile time fell from 3 s to 0.17 s.
  `direct.retrieval: basic` keeps the earlier name search.
- **With the agent** (local model): the direct-mode suite passed 44 of 46
  runs against 41 of 46 for basic (87 of 92 over four runs), with 18%
  fewer prompt tokens and 5.4 tool calls per task instead of 6.6. On 16
  held-out "which files need to change" questions there was no
  measurable difference (41 of 64 runs against 20 of 32).
- **Fixed before release**, after the suite showed a regression (38 of
  46): a member written in prose (`Ledger.Balance`, `Model::replicate()`)
  is now looked up, a path such as `internal/ledger` is no longer read as
  the route `/ledger`, and each named thing keeps a place in the list when
  another language's file scores far higher.
- **Provenance.** Each retrieved item records the commit, the git blob id
  of the content read, the strategies that found it, and when (stored as
  `Message.Retrieval`).
- **Freshness.**
  - Tool results that show or change a file carry its blob id, and each
    user message records the branch and commit.
  - Before a message is sent, the model is told once about files changed
    since the conversation last saw them, and about a checkout that moved.
  - A file read earlier and unchanged is named on one line instead of
    being listed again.
  - Re-reads of unchanged files are counted (`redundant_reads` in `bench
    direct`).
- **Recoverable after compaction.**
  - Summarised messages stay in an archive that `recall` searches, also
    after the session is reloaded.
  - The summary ends with an index of the tool results it replaced.
  - `recall` says when the file behind a result has changed since.
- **Language servers by language:** `repointel.Composite` routes each
  symbol question to the provider that serves the file's language.
  Definition patterns answer for other languages, and for a server that
  is down. `find_symbol`, `find_references` and `find_implementations`
  use the same routing.
- **Bounded mode:** retry packs now locate failure output in any language
  (frames, diagnostics, failing tests), with the lines around each place.
  Before, only file paths with six extensions were recognised. The
  request's own names still go through Serena and the code graph.
- **Benchmark:** `bcode bench retrieval` measures retrieval with no model
  against real fixes. Its datasets, split and freeze are in
  `benchmarks/retrieval/`. `bcode bench direct --retrieval` compares the
  approaches in the agent loop.

### Verification 2.0: layers, test integrity, mutation, counterexamples

- Verification is eight capability-driven layers, each recorded per
  repository on the task (`evidence`; `bcode task show`, the task view):
  1. syntax;
  2. build and types;
  3. repository tests and test integrity;
  4. targeted tests;
  5. behavioural difference;
  6. mutation;
  7. counterexamples;
  8. contracts.

  The labels are unchanged (`tests_green`, `task_verified`; `incomplete`
  when verification could not run) and gain strength qualifiers. A
  required layer that did not hold withholds `task_verified`.
- **Test integrity**, from build-system and language descriptors:
  - **block**, failing verification: a change to the test script, a
    wrapper or tool configuration (`gradlew`, `.mvn/`,
    `.cargo/config.toml`, `.npmrc`, …), or a runner switch that stops tests
    running or failing;
  - **review**, withholding `task_verified` and asking the agent once:
    runner configuration, a deleted test, removed assertions, or a skip,
    disable or focus marker added in the test's language.
- **Mutation assessment** of the changed lines (default on, advisory;
  `required`; `strict`). Providers:
  - Go, from its syntax tree;
  - Python, from its tokenizer and parser;
  - a conservative lexical provider for 13 C-like languages.

  Invalid mutants are set aside, never counted against the tests. Boundary
  mutants are reported, not scored. The assessment is bounded (8 mutants,
  5 minutes). Surviving mutants are put to the agent once.
- **Counterexamples** (optional): the task's model, in a separate context
  (the request and the diff), proposes tests. Each runs alone on the
  change and the base, in the sandbox. Only what the runs show is
  recorded.
- `bcode bench verify`: the corpus in 7 language groups, with hidden
  acceptance tests. False acceptance fell from 14/21 to 7/21 with no
  false rejection (0/15); `strict` reaches 0/21 at 6/15 rejection of
  correct changes with one-input tests. Mutation adds about 10 s a case.
  See [the benchmark](docs/benchmarks/verification-benchmark-2026-10.md).

### Languages: a capability architecture for any language

- One registry of language descriptors (`internal/lang`), about 50
  languages and formats. Each descriptor holds:
  - recognition: extensions, file names, `#!` interpreters;
  - definition patterns and test-file patterns;
  - the per-file check after an edit;
  - formatters, linters and language servers;
  - diagnostic formats.

  Project detection is a table of build systems (`internal/ecosystem`):
  about 25 kinds, each with its languages, tools and package registries.
  The agent loop has no language-specific code. A language, or a build
  system, is added with one descriptor, or from the user's configuration
  (`languages:`, `build_systems:`).
- `find_symbol` and `find_references` work in every language. Serena is
  used where it serves the language; elsewhere, a text navigator uses
  definition patterns and skips secret files.
- Post-edit checks come from the registry, with host tools only, in the
  sandbox. A language with no per-file check, or whose tool is missing, is
  named once per session instead of passing silently. JSON with comments
  (tsconfig) is no longer flagged as invalid JSON. Every YAML document is
  checked, and XML is checked too.
- `bcode capabilities [dir]` reports, per language and per project
  (nested ones too), what is available, what tool is missing and what is
  unsupported.
- Bounded-mode verification:
  - a stage that did not pass has a cause: `code`, `missing tool`,
    `timeout` or `environment`;
  - a required stage whose tool is missing is an error, no longer
    "failing code";
  - a task whose verification failed only for those reasons is blocked as
    incomplete, not retried;
  - a polyglot root that runs its own tests also verifies nested projects
    in other ecosystems, and nested Go modules;
  - without a container, a stage's whole process tree ends on timeout.
- Validated on a 15-project polyglot fixture. The detected commands built
  and tested Go, JavaScript, Python, Rust, Java (Maven), Kotlin (Gradle),
  C (CMake), C++ (Make), PHP (Composer) and Ruby (Bundler) with their
  native tools in the sandbox image. C#, Swift, Dart and Terraform were
  detected, and reported as missing tools; they were not run.

### Direct-mode command sandbox

- Commands direct mode runs now run in an operating-system sandbox
  (`internal/execbox`). This covers bash, background shells, template
  commands and post-edit checks. See
  [the command sandbox](docs/usage/direct-sandbox.md).
  - **Linux with bubblewrap (strong).** Mount, pid, network, ipc and uts
    namespaces:
    - the host is read-only;
    - home directories, `/run`, `/mnt` and other users are hidden, except
      toolchains and package caches;
    - project secret files are masked;
    - `.git/hooks`, `.git/config` and `.git/info/attributes` are read-only;
    - every process ends with the command.
    - There is no network except through an allowlisting proxy reached
      over a Unix socket, so ignoring the proxy settings gives no network
      at all. The proxy admits only allowed hosts, the package registries
      of the project's ecosystems, and hosts you authorized. It never
      connects to loopback, private or link-local addresses.
  - **Linux with Landlock only (partial).** Filesystem confinement.
  - **macOS and Windows: none.** Nothing is claimed. Process trees end
    through process groups or job objects.
- Secret-looking environment variables and agent sockets are not passed
  to commands (`direct.sandbox.env` passes named ones through).
- **Changed behaviour:** with containment weaker than strong, commands
  beyond read-only utilities need your authorization once per session
  (`direct.sandbox.fallback`: `ask`, `refuse`, `allow`). Choosing a weaker
  setting in the configuration is that authorization.
- **Changed behaviour:** under the sandbox, background processes started
  with `&`, `nohup` or `setsid` end with their command; use
  `run_in_background`.
- Fixes:
  - Windows timeouts and cancels now end the whole process tree (job
    objects; before, only the shell);
  - template `` !`cmd` `` commands get the command timeout and a
    process-tree kill;
  - BoundedCode's own `git status/log` disable `core.fsmonitor`, hooks
    and external diff.
- `bcode doctor` reports the containment per resource. Each session
  reports it before its first command. Refused connections are audited
  (`direct.sandbox`) and named to the model.
- Measured against the Phase 00 baseline (two runs of the direct-mode
  suite):
  - task time, model calls and tokens are within noise;
  - tool time rose by about 0.02 s per task; about 8 ms per command
    under bubblewrap and 2 ms under Landlock (`BenchmarkCommand`);
  - no command or connection was refused.

### Security policy and prompt-injection defense

- Sensitive operations are authorized only by you, in every approval mode
  (`auto` included). These are:
  - reading credentials or the environment;
  - network transfers;
  - installing packages named on the command line;
  - changing agent instruction files, skills, MCP configuration or memory;
  - git hooks, git execution keys, hook managers, shell start-up files and schedulers;
  - `sudo`;
  - CI configuration.

  A permission rule (`network(api.github.com)`, `install(lodash)`, …),
  your words in this turn's message, or your approval authorizes them.
  Repository files, command output, web and MCP content, summaries,
  sub-agent prompts and the model's own descriptions cannot. Without
  someone to ask, they are refused. Classification reads the command line
  in any language:
  - quoting, globs, symlinks and variables;
  - substitutions, wrappers, `sh -c`, `eval` and `find -exec`;
  - interpreter one-liners;
  - scripts the agent wrote in this session.

  Decisions are audited (`direct.guard`). See
  [the security policy](docs/usage/security-policy.md).
- **Changed behaviour:** a request that deserves verification is no longer
  made directly when a verified task cannot run. `direct.verify_fallback`
  decides:
  - `ask`, the default: you decide once per turn and per risky path;
    with no one to ask, it is refused;
  - `refuse`;
  - `allow`: the previous behaviour, now audited.
- **Changed behaviour:** `auto` no longer writes protected paths, instruction
  files or git hooks without authorization. `save_memory` needs "remember …"
  in your message, a rule, or your approval. `bash(...)` allow rules do not
  authorize sensitive operations; use the category rules.
- MCP: a project's `.mcp.json` and `.boundedcode/mcp.json` servers start
  only once you trust their exact definition (`<data>/mcp-trust.json`).
  Tool definitions are pinned, and a changed or new tool is withheld until
  you approve it.
- Provenance on every session message (`provenance`: source, origin,
  trusted). It is kept through persistence, set-aside, recall and
  summaries. Web, MCP and sub-agent results carry a "data, not
  instructions" header. The system prompt states the trust rules, and the
  approval prompt labels a command's description as the model's.
- Template `` !`cmd` `` commands go through the guard. When the model
  invokes a template, they also need the approval a bash command would.
- New hard refusals:
  - a download piped into any interpreter;
  - `bash <(curl …)` and `eval "$(curl …)"`;
  - a base64 payload piped into a shell;
  - PowerShell `iex` of a download;
  - a fork bomb, `mkfs`, `dd` onto a disk, `chmod -R 777 /`.
- The direct-mode benchmark counts guard refusals per task
  (`guard_refusals`). Measured on the direct-mode suite against the
  baseline (two runs):
  - pass/fail per task, time and processed tokens are within noise;
  - prompt tokens are 13% higher, from the trust rules in the cached
    system prompt;
  - one refusal: a `web_search` with no one to ask.

### Automatic modes: chat, code, verify (ADR-0012)

- Every message is routed automatically: **chat** answers without changing
  files; **code** changes the checkout directly; **verify** runs the
  request as a bounded task. The rules read the request's intent and risk
  (the escalation keyword lists, risky paths, "with tests", several
  services, many files) and what the environment can run; when unsure,
  the model is asked for a one-word classification. The decision is shown
  with each message.
- During a turn: a chat answer that needs an edit becomes code; a code
  turn that is about to change a risky path (authentication, payments,
  migrations, contracts, infrastructure, protected configuration) stops
  before editing and the request is handed off to a verified task.
- `direct.mode: auto|chat|code|verify`, `direct.max_files`; `/mode`,
  `/task`, `/code`, `/chat` and `bcode chat --mode` override the router.

### Tool coverage (Pi, Qwen Code, Claude Code equivalents)

See [docs/design/tool-coverage.md](docs/design/tool-coverage.md).

- New tools: `multi_edit`, `read_many`, `notebook_read`, `notebook_edit`,
  `bash run_in_background` with `bash_output` and `kill_shell`,
  `web_fetch` (with an optional question answered from the page),
  `web_search`, `todo_write`, `ask_user`, `enter_plan_mode` and
  `exit_plan_mode`, `task` (sub-agents: `explore`, `general`, custom
  `.boundedcode/agents/*.md`), `skill` (`.boundedcode/skills/*/SKILL.md`),
  `save_memory`, `find_symbol`/`find_references`/`find_implementations`
  (Serena), and the tools of stdio MCP servers (`direct.mcp`,
  `.boundedcode/mcp.json`).
- `read` attaches images for vision models; `@path` in a message attaches
  files and images.
- `grep` has `output_mode` (content, files, count) and `context` lines.
- Checkpoints before every file-tool change: `/undo` and `bcode chat undo`.
- `/export [FILE]` and `bcode chat export` write a session's transcript
  as Markdown.
- Custom agents' `tools:` frontmatter restricts their tool set; the
  `skill` tool also runs command templates; plan mode still runs
  read-only, build and test commands; a turn that ends early (hand-off,
  interrupt) records a result for every tool call so the session can be
  continued with any provider; the git status in the system prompt is
  refreshed every turn.
- Permission rules `direct.permissions.allow/deny` (`tool(pattern)`), hooks
  (`pre_tool`, `post_tool`, `user_prompt`, `stop`), command templates
  (`.boundedcode/commands/*.md`, `/name args`), `!cmd` and `!!cmd`,
  `/tools`, `/todos`, `/init`, `bcode chat tools`.

### Direct mode

- `bcode` chat now runs on **direct mode** for chat and code: a native
  agent loop that works in the checkout with `read`, `write`, `edit`,
  `bash`, `grep`, `glob` and `ls`, through the configured model provider
  (local or cloud), like other coding agents. **Bounded mode** (the
  previous behaviour: worktree, sandbox, verification, evidence) is the
  verify mode.
- Approval modes `ask`, `edits` (default) and `auto` (`direct.approval`,
  `/approval`). File edits inside the project and known read-only, build
  and test commands run without asking in `edits`; protected paths and
  other commands ask. The command policy (no pushes, no infrastructure
  mutation, …), path confinement to the project and the secret-path mask
  apply in every mode.
- Sessions are stored per project and continue with `/resume`,
  `bcode chat --continue` or `--resume ID`; `/sessions` lists them. The
  history is summarised automatically near the model's context limit, or
  with `/compact`.
- Project instruction files (`AGENTS.md`, `BOUNDEDCODE.md`, `CLAUDE.md`,
  `.boundedcode/instructions.md`) and the user's `<config>/AGENTS.md` are
  part of the system prompt.
- Headless use: `bcode chat -p "…"` and `bcode -p "…"`; piped input is
  appended as context; `--events` prints JSON events; `chat sessions`.
- Direct mode works without Docker, without the repository tools, and in
  folders that are not git repositories.
- Metering: model calls are recorded with `source=direct`; tool starts,
  denials and compactions are audit events without file contents.
- Each turn ends with the files whose git status changed (or "no files
  changed"), so a claimed fix that never touched a file is visible.
- `edit` matches lines ignoring indentation differences (tabs vs spaces)
  and re-indents the replacement like the file; a model that only
  announces a plan is asked once to act; an identical failing tool call is
  flagged after three repeats.


### Build

- Builds now require Go 1.27.3 (`go.mod`), which fixes GO-2026-6809 in
  crypto/x509 (distrust of compromised intermediate certificates),
  reachable from the installer's download path.
## v0.1.0-alpha.6 (2026-10-13): a recorded crash test and a reproducible licenses archive

Release notes: [docs/releases/v0.1.0-alpha.6.md](docs/releases/v0.1.0-alpha.6.md).

No product code changed; the binaries differ from v0.1.0-alpha.5 only in
their version string.

### Verification

- `TestSIGKILLResume` records every value it checks during a SIGKILL and
  resume, and compares the sequence with
  `internal/orchestrator/testdata/crash-replay.json`; any difference fails
  the test. Task ids and times are normalised; `-update-replay` rewrites
  the file.

### Build

- `make dist` sets the licenses archive's permission bits instead of taking
  them from the builder's umask, so local and CI builds of a tag produce the
  same archive.

### Tests and CI

- The first-task smoke tests no longer depend on a warm Go module cache: the
  offline-build test module ships a `go.sum` and its indirect requirements,
  and the workflow downloads the Temporal Go SDK before the task that
  builds it.

### Documentation

- Engineering case study (`docs/public-launch/engineering-case-study.md`).
- Adoption metrics, a first-run issue form, feedback templates and a triage
  process (`docs/public-launch/`).
- Corrected two stale statements in the getting-started path.

## v0.1.0-alpha.5 (2026-10-10): security fixes and verifiable releases

Release notes: [docs/releases/v0.1.0-alpha.5.md](docs/releases/v0.1.0-alpha.5.md).

Fixes from the public-launch readiness audit
([docs/public-launch/readiness-audit.md](docs/public-launch/readiness-audit.md)).

### Security

- Builds now require Go 1.27.2, which fixes eight standard-library
  vulnerabilities reachable from BoundedCode (net/http, its HTTP/2
  transport, crypto/tls and mime/multipart; GO-2026-6603 to GO-2026-6617).
- Host git no longer runs commands configured inside a git repository the
  agent creates in its worktree. Once recorded as a gitlink, such a
  repository's own filter drivers ran on the host during checkpoint
  commits (`git add`, `git status`). Host git now ignores submodules, and a
  checkpoint refuses a worktree holding a nested repository.
- Changed-file lists are read NUL-separated and unquoted. Names git quoted
  (non-ASCII, `"`, control characters) did not match the protected-path,
  secret-path and deny-path policies, so, for example, a new
  `.github/workflows/cié.yml` passed the diff-scope check.

### Verification

- Go behavioural evidence now also runs each attributed test on the change
  and requires it to pass. A test that failed on the base but was skipped,
  failed or did not run on the change counted as evidence.

### Installation and first run

- `bcode setup --check` exits non-zero while any step is missing, so
  scripts and CI can tell a complete set-up from an incomplete one.
- On Linux with an NVIDIA GPU but no CUDA toolkit, set-up downloads the
  pinned prebuilt CUDA build of llama.cpp instead of starting a source build
  that stopped at "nvcc not found".
- The llama.cpp and model steps name the cloud alternative
  (`bcode provider use NAME`) when they are missing.
- With a cloud provider, the task contract (and its ambiguity check) now
  uses the provider; it was silently skipped ("no model client").
- A command run inside a repository that belongs to a workspace uses that
  workspace when none is selected. The "no workspace" errors name the
  commands that fix them.
- `install.sh`:
  - refuses to replace an unrelated `bcode` or `boundedcode` in its target
    directory (`BC_FORCE=1` overrides);
  - replaces the binary atomically;
  - warns when another `bcode` comes first on PATH;
  - gives the PATH line for bash, zsh or fish;
  - falls back to the releases feed when the GitHub API rate limit is hit;
  - prints the URLs it downloads.
- `install.ps1`:
  - stages files before replacing them;
  - falls back to the releases feed;
  - warns about a shadowing `bcode`.
- Both installers:
  - accept `BC_DOWNLOAD_BASE` (a mirror, or a local release for tests);
  - name the local-model and cloud-provider paths in their next steps.
- New smoke tests in `scripts/smoke/`:
  - installer and first run on Linux and macOS (`install.sh`), in clean
    distribution containers (`install-containers.sh`) and on Windows
    (`install.ps1`);
  - a first task end to end with a scripted model server
    (`first-task.sh`).
  - CI runs them in `.github/workflows/smoke.yml`.

### Contributing and releases

- Issue forms for bug reports, installation problems, platform
  compatibility, wrong verification results, feature proposals, model
  compatibility and evaluation results. Blank issues are off, and security
  reports are pointed to private reporting.
- [Contributor onboarding](docs/development/onboarding.md), with
  first-contribution opportunities taken from observed CI failures.
- CONTRIBUTING.md states the tool versions and what CI checks, including
  what is report-only, skipped or weekly.
- [Submitting an evaluation result](benchmarks/submitting-results.md).
- CI lists skipped tests and their reasons in the job summary. The macOS
  and Windows test step, still non-blocking, now marks itself failed and
  raises a warning when tests fail. The weekly `first-task` job also runs
  the sandbox integration tests against the built image.
- Releases are built by a `release` workflow when a `v*` tag is pushed:
  tests, `make dist`, a build-provenance attestation for every file
  (`gh attestation verify`), and a **draft** release that the maintainer
  publishes. Two local builds of `main` gave identical files, SBOMs
  included.
- SBOMs are reproducible: their creation time comes from
  `SOURCE_DATE_EPOCH` (the commit time in `make dist`), and each target's
  SBOM has its own document namespace. "Verifying a release" in
  `docs/development/release.md` describes the checksum check and the
  rebuild.

### Comparative evaluation

- [benchmarks/comparative-2026-10](benchmarks/comparative-2026-10/report.md):
  BoundedCode vs. the same OpenHands agent, model and sandbox without it,
  on 8 pre-registered SWE-bench Multilingual tasks. Hidden tests passed:
  7 of 8 vs. 6 of 8; no success difference shown, at about twice the time
  and tokens. Protocol, scripts, raw results, deviations and negative
  results are published.
- The `bench tasks --baseline` agent now gets the same toolchain,
  dependency mounts and masks as BoundedCode's agent (it had none), and
  saved agent patches end with a newline.

### Evidence demo

- `demo/evidence/` is a reproducible demonstration of behavioural
  verification. A controlled Go fixture has a bug its passing tests miss.
  `demo.sh` runs BoundedCode on it with a real model (an OpenAI-compatible
  URL) or with a scripted stand-in. It then re-checks the evidence by hand
  (the change's test fails on the original code and passes with the
  change) and shows BoundedCode's evidence record and final state.
  `--record` captures the session with `script`, converts it to asciicast
  and renders a GIF with agg.
- The README's demo is now a recorded real local-model run of this
  scenario. Its unedited log is in `docs/assets/evidence-demo/`, and the
  GIF caption discloses the shortened waits.
- Tests check the fixture's premises, that each claimed step appears in
  the published logs, and that the cast is a lossless conversion of the
  log. The CI first-task job also runs the scripted demo.
- `scripts/smoke/fake_model.py` can script several agent turns (separated
  by `---`).

### Installer and diagnostic fixes from the audit

- `install.ps1` no longer closes the user's PowerShell window when it fails
  under `irm | iex`, and no longer leaves `$ErrorActionPreference = 'Stop'`
  and strict mode set in the user's session.
- The container-engine check recognises Docker 29's "failed to connect to
  the docker API" message instead of reporting the first line of the client
  details.

## v0.1.0-alpha.4 (2026-10-08): do the repositories still work together?

Release notes: [docs/releases/v0.1.0-alpha.4.md](docs/releases/v0.1.0-alpha.4.md).

### Cross-repository compatibility gate (experimental)

- When verification passes in every repository of a task, each gRPC,
  protobuf or OpenAPI link that the change affects is checked across the
  task's repositories. The result is `compatible`, `broken` or `untested`,
  with the reason, the commands and outcomes, and the repositories and
  commits involved (`internal/compat`,
  [design](docs/design/cross-repo-compatibility.md)).
- Affected means changed in substance. `.proto` messages and RPCs are
  compared structurally, with breaking changes classified. OpenAPI
  operations are compared by digest, including referenced schemas. Go
  code is compared by enclosing function. Comments, other RPCs and other
  functions do not count.
- Go sides are built against the provider's candidate commit through a
  generated `go.work`. A vendored or replaced copy does not count, and
  `go list -m` confirms where the module resolves. Coverage must show the
  side ran. OpenAPI sides must fail with the operation knocked out of the
  spec. Control runs at the base commits attribute failures.
- `broken` fails verification and is retried with the report. `untested`
  withholds `TASK_VERIFIED`, and a test is asked for once when one could
  settle it. `task status`, `verify --full` (JSON too) and the TUI's
  Verification tab show the per-link report.
- Results are recorded per link and per check run, keyed by the commits
  they checked. A resumed evaluation reuses them, and a new commit makes
  them stale (migration 6). `repointel.compat_gate: false` turns the gate
  off.
- New fixture `benchmarks/fixtures/contract-break`: a protobuf field rename
  that every repository's own tests pass and the gate reports broken.

## v0.1.0-alpha.3 (2026-10-08): your model, your platform, your language

Release notes: [docs/releases/v0.1.0-alpha.3.md](docs/releases/v0.1.0-alpha.3.md).

### Cross-service contracts: gRPC, protobuf, OpenAPI and SQL

- Cross-service analysis now also extracts and links gRPC services (from
  `.proto` definitions, servers and clients in Go, Python, Java/Kotlin, C#,
  Rust, Ruby, PHP and TS/JS, down to the RPC called), protobuf packages and
  the code importing their generated code, OpenAPI 3/Swagger 2 operations
  (linked to the routes implementing them and the calls using them;
  grpc-gateway annotations become routes) and SQL tables (from `.sql`
  files, Liquibase, Prisma and the common migration frameworks, linked to
  queries in string literals, MyBatis mappers and ORM mappings in another
  repository that does not own the table).
- The contract check in the run loop counts gRPC like HTTP (either side),
  and definitions (specs, `.proto` files, schemas) only when the definition
  changed, so editing a query never asks for another service's migration.
- `intel links --kind` accepts `openapi`, `openapi_impl`, `grpc`,
  `grpc_def`, `proto` and `sql`. The index gains five columns (migration 5);
  run `boundedcode index` to fill them.
- Validated on a 24-link multi-language fixture (exact) and on Online
  Boutique (all 21 gRPC edges, none extra); fuzzed parsers.

### Verification for more languages

- Built-in verification presets for Python (pytest or unittest), Rust
  (Cargo), Java and Kotlin (Maven, Gradle; JDK 11, 17 or 21 chosen per
  project), C/C++ (CMake + CTest, Meson, Autotools, Make), Ruby (RSpec,
  rake, minitest) and PHP (PHPUnit, Pest), alongside Go and
  JavaScript/TypeScript, so these repositories no longer need a
  `.boundedcode/verification.yaml`. Repositories in other languages run
  their Makefile's `test`/`check` target; when nothing applies, a skipped
  `tests` stage says so instead of passing silently.
- The sandbox image adds Rust 1.99, Temurin JDK 11/17/21, Maven 3.9, Gradle
  9, Ruby 3.3 with Bundler, PHP 8.4 with Composer, g++, CMake, Meson, Ninja
  and Autotools (pinned by digest; about 5 GB instead of 2 GB). The image is
  labelled with a hash of its definition, and `setup` rebuilds one built
  from an older definition.
- Offline dependencies for those languages: the checkout's `.venv`/`venv`,
  Composer and Bundler `vendor/` and `.bundle/` are mounted read-only like
  `node_modules`; the host's Cargo registry, Maven repository and Gradle
  caches are mounted read-only, with per-task tool homes and build outputs
  for verification and, separately, for the agent. Package-manager
  credential files are refused as mount sources.
- Behavioural evidence recognises test files of these languages and compares
  failures per named test for pytest, unittest, Cargo, Maven Surefire,
  Gradle, minitest, RSpec, PHPUnit, CTest and Meson, so tests that already
  fail on the base no longer hide the change's own evidence.

### Release packaging

- `make dist` builds static binaries for linux, darwin and windows on amd64
  and arm64 (`.exe` on Windows), each with its own SPDX SBOM, in one
  `SHA256SUMS`.
- The Go license check and `LICENSES/go` cover the modules of every release
  target; six modules linked only on Windows or macOS are in the notices.
  `github.com/mattn/go-localereader` is raised to the commit that adds its
  LICENSE file (no code change).
- CI vets and builds every release target, and builds, vets and runs the
  tests on macOS and Windows runners (tests report only for now), and
  parses `install.ps1`.

### Windows (experimental; unit tests do not pass on Windows yet)

On the CI Windows runner (at a8fce66), 17 of 31 test packages pass and 14
fail; the full flow has not been run on a Windows machine.


- Builds for Windows. Process trees are ended with `taskkill /T` (the
  llama.cpp server, codebase-memory-mcp, Serena); the llama.cpp server is
  started detached in its own process group.
- The sandbox mounts Windows paths at `/host/<drive>/...` in the Linux
  container and translates working directories, environment values, adapter
  parameters, `go list` output and the frontier container's paths; it runs
  as uid 1000 where the host has no uid.
- Worktrees get relative `.git` pointers (git inside the container cannot
  follow `C:/...`), `core.autocrlf=false` and `core.longpaths=true`; the
  integrity checks accept relative pointers and still refuse ones that leave
  the admin area. The data folder and repositories must share a drive.
- Frontier packets are sanitized of Windows paths in every spelling (either
  slash, JSON-escaped, any case, and the sandbox's `/host/c/...` form).
- Owner-only files and data folders get an owner-only access list (Windows
  ignores Unix file modes). The SQLite path is passed as a proper URI.
- `scripts/install.ps1` installs from a release (checksum-verified) and adds
  the folder to the user's PATH. Serena is not supported on Windows yet.

### macOS (experimental; unit tests do not all pass on macOS yet)

On the CI macOS runner (at a8fce66), 26 of 31 test packages pass and 5
fail; the full flow has not been run on a Mac.


- Builds for macOS (arm64 and amd64). The llama.cpp manager checks and
  stops its server through the kernel's process table on macOS instead of
  `/proc`; hardware detection reads `sysctl` (Apple Silicon unified memory
  for Metal).
- Set-up installs tools without bash, curl or a compiler: gitleaks,
  codebase-memory-mcp and prebuilt llama.cpp (the release build of the
  pinned commit: Metal on Apple Silicon) are downloaded for this OS and CPU
  and checked against pinned sha256 values. Linux with a compiler keeps the
  validated source build of llama.cpp; without one it uses the prebuilt
  build (CUDA 12.8 or CPU).
- The sandbox caps its CPU and memory requests to what Docker Desktop's (or
  Podman machine's) VM has, instead of failing to start.
- Path checks compare case-insensitively on macOS and Windows and resolve
  `/var` → `/private/var`; the forbidden-mount list adds the macOS keychain
  and the macOS and Windows cloud-CLI credential folders.
- Build-tag checks target Linux (the sandbox), not the host OS.
- `doctor` accepts Metal and Vulkan devices and gives Docker Desktop hints on
  macOS and Windows.
- Contained frontier escalation on macOS and Windows mounts a pinned Linux
  build of the Codex CLI (setup step `frontier`), since the host's codex
  cannot run in the Linux container.
- A verification stage that fails because `node_modules` were installed for
  macOS or Windows says so and how to install Linux dependencies.
- The installer supports macOS and Linux arm64 (`shasum` when `sha256sum`
  is missing).

### Set-up wizard in the interface (experimental)

- `/setup` (and `m` in System, `p` in Runtime, or the palette) opens a
  wizard: local model or cloud API; a model list rated against this machine
  with the suggestion preselected; or a provider, a masked API-key field
  (stored by the backend, never passed to a command or logged), the
  provider's live model list, a connection test; then one confirmation to
  install what is missing (`setup --yes`).
- Runtime view: use (`u`), download (`d`) and delete (`x`) model weights.
  System view: remove the provider's API key (`K`).
- Forms gain masked inputs and vertical option lists with descriptions.

### Model choice for your hardware (experimental)

- Hardware detection on Linux, macOS (Apple Silicon unified memory through
  Metal) and Windows: RAM, CPU, NVIDIA GPUs and free disk space.
- `bcode model recommend` rates every profile against the machine (fits the
  GPU, MoE expert offload, GPU/RAM split, CPU only, or too large; a rule of
  thumb from the file size and an estimated KV cache) and proposes one; the
  validated default is kept whenever it runs on the GPU. `model list` shows
  the size, status and fit of each; `doctor` rates the default model.
- Five new experimental profiles, pinned by commit and sha256 (all
  Apache-2.0, none gated): Qwen3.5-4B, Qwen3.5-9B, gpt-oss-20b, Devstral
  Small 2 and Qwen3.8-27B. They leave GPU offload to llama.cpp's automatic
  fitting (`--fit`, on by default in the pinned v0.5.0). Only Qwen3.6-35B-A3B
  is validated.
- `model fetch|use|remove|token` download (in Go: resumable, sha256-verified,
  disk space checked, no python3 or bash needed), select and delete models;
  `setup` uses the same downloader. Profiles may carry a license notice the
  user sees before downloading; `model token set` stores a Hugging Face token
  for gated repositories.
- A user override written by `bench infra --apply` keeps the built-in
  profile's revision, checksum and status for the same weights.

### Cloud model providers (experimental)

- **New:** the agent can use a cloud model API instead of the local model:
  OpenAI, Anthropic (through the official Go SDK), Google Gemini, or any
  OpenAI-compatible service. `bcode provider use|key set|key delete|models|test|show`
  configures it; the local model stays the default ([ADR-0010](docs/architecture/adr/0010-cloud-model-providers.md)).
- API keys are stored in the OS credential store (or an owner-only file),
  never in `config.yaml` or on command lines, are redacted by value, and are
  used only by the host-side gateway: the agent sandbox keeps no network and
  never sees a key. Vendor variables (`ANTHROPIC_API_KEY`, ...) are not read;
  `BOUNDEDCODE_<PROVIDER>_API_KEY` is.
- With a cloud provider, the agent's conversation, including repository
  content, is sent to that provider.
- Anthropic thinking blocks and Gemini thought signatures are kept on the host
  and replayed verbatim; history condensation is handled with the Anthropic
  `drop_block` binding control.
- A rejected key blocks the task with the fix; rate limits and outages are
  retried without burning attempts.
- `stats` reports model-call usage per provider, and an estimated cost when
  prices are configured; a task that used a cloud model no longer counts as
  local-only.
- New dependencies (MIT, BSD, Apache-2.0): `anthropic-sdk-go` and its
  runtime, `go-keyring`, `godbus/dbus`. Database migration 4 adds the
  provider to `model_calls`.

### Task contract

- A material ambiguity is checked against the request text
  before `task.ambiguity: ask` can block on it. One more local-model call,
  made only when there is a material ambiguity, quotes the request. The
  ambiguity is dropped when a quote that settles it occurs in the request,
  or when fewer than two of its readings have a supporting quote there. The
  quotes are matched in code, ignoring case and whitespace, and a quote must
  have at least 12 non-space characters. Each demotion is recorded as a task
  decision and in a `task.ambiguity_grounded` event. If the check fails, the ambiguity
  stays material (`task.grounding_failed`), as it does when an answer lacks a
  quote slot per reading or is numbered differently from the questions; a
  "settling" quote that is a reading's own support does not settle it. The result is kept in
  `contract.json`, and older contract files still load. This addresses the
  vue and axios false ambiguities of the second validation; it is covered by
  unit tests with scripted replies and has not been run on real tasks.
- An ambiguity that affects only the implementation is no
  longer material.
- Derivation: the prompt now says what `required` holds for a
  bug report (the expected behaviour) and for a question or proposal (the
  change it asks for). HTML comments are stripped from the request. A
  contract with nothing required is retried once with a corrective
  follow-up. `task.contract_failed` now includes the redacted raw reply,
  truncated to 2000 characters.

### Verification

- Behavioural evidence attributes changed test data (for example
  `promql/testdata/*.test`) to the Go package whose tests read it, and
  compares Go test failures on the base with and without the changed tests,
  so a failure the base already had no longer counts.
- **Behaviour change:** a changed test that does not compile or load on the
  base (it calls code the change adds), or a stage that times out there, is no
  longer behavioural evidence. Such a task ends `tests_green` unless a test
  that also runs on the original code shows the change.
- Directories such as `latest/` or `contest/` are no longer taken for test
  directories.
- `docs/usage/configuration.md` documents `.boundedcode/verification.yaml`.

### Missing or broken dependencies

- Task runs (`task run`, `task create --run`, chat) check the container
  engine and the sandbox image before starting. Docker or Podman not
  installed, a daemon that is down or refuses the user, and a missing image
  are now separate errors, each naming its fix (`setup --only sandbox`).
  Before, these surfaced as `adapter exited before ready: exit status 125` or
  `exec: "docker": executable file not found`.
- An adapter that exits during startup is reported with the last lines of its
  redacted log, not only the log's path.
- Verification: a missing container engine is no longer reported as the
  stage's tool missing (`go not installed`), and optional stages are no
  longer skipped because of it. Engine failures (daemon down, image missing)
  are verification errors with a fix instead of stage failures. Neither ever
  passes the gate.
- Missing model weights and a missing `llama-server` name `setup --only model`
  and `setup --only inference`. In external inference mode, a task run fails
  at once with the URL when the server does not answer, instead of blocking
  later on "local model server unavailable".
- **Behaviour change:** codebase-memory-mcp missing or at the wrong version: `index` fails with one
  message naming `setup --only tools`; a task run warns once and continues
  without graph context.
- The full gate's missing-gitleaks error points to `setup --only tools`
  instead of a script that needs a source checkout.
- Frontier: a missing Codex CLI is reported as not installed, not as
  "not logged in".
- `doctor` tells an engine that is not installed from one whose daemon is
  down, no longer reports the sandbox image as "not built" when it cannot
  check, and points each missing dependency to its `setup --only` step.
  `sandbox build` (and the terminal interface's build action) use the build
  context embedded in the binary when no checkout is configured.
- Hints name the program as you invoked it (`bcode` or `boundedcode`).
- `setup --only` rejects an unknown step name instead of doing nothing and
  reporting success. New `setup --only STEP --force` runs a step that already
  looks complete (for example `--only inference` to rebuild llama.cpp after
  installing the CUDA toolkit); it never rewrites the configuration.
  `doctor`'s llama.cpp CUDA hints point to it.
- Verification diagnoses a broken container engine once a minute at most, not
  once per failing stage.

### Release and install

- `make dist` builds the licenses archive (reproducible: commit time, neutral
  ownership) and includes it in `SHA256SUMS`.
- The installer's uninstall hint uses the actual install directory and lists
  every data directory and the sandbox image.
- `--version` prints the version, like the `version` command.

## v0.1.0-alpha.2 (2026-10-06): `bcode`, chat and guided set-up

Release notes: [docs/releases/v0.1.0-alpha.2.md](docs/releases/v0.1.0-alpha.2.md).

### Added
- `bcode`: one-command install (`scripts/install.sh`), installing `boundedcode`
  and the short name `bcode`. Running either with no arguments opens the
  terminal interface in a chat for the current git repository. The repository
  is registered and indexed on first use. Each message becomes a task, answers
  a task that is waiting, or starts a follow-up from the previous task's
  branch.
- `setup`: checks and, with permission, installs every prerequisite (tools,
  llama.cpp, model weights, sandbox image). It uses pinned installers and a
  sandbox build context embedded in the binary, so no source checkout is
  needed.
- `task apply`: brings a completed task's changes into your checkout, staged
  or committed (`--commit`). It refuses a checkout with uncommitted changes.
- `task create --from TASK`: follow-up tasks start from the previous task's
  branch.
- Terminal interface (`boundedcode tui`): a full-screen client for every CLI
  capability. It has a live task activity timeline, diffs, verification
  stages, workspaces and indexing, repository intelligence, runtime and model
  profiles, frontier escalations, stats, `doctor` and Serena set-up, and a
  console for any command, including benchmarks. Actions run the CLI commands
  in-process, and approvals appear as dialogs. See
  [docs/usage/tui.md](docs/usage/tui.md).
- The audit log's `agent.event` records now include a short, redacted summary
  of each agent action and its stated reason (`action`, `thought`, at most
  300 characters each), and an `is_error` flag on failed tool results.

### Changed
- `boundedcode` (or `bcode`) with no arguments in a terminal opens the
  terminal interface; without a terminal it prints help as before.
- Documentation: terminology and claim qualifications aligned with published
  evidence; no results changed.

## v0.1.0-alpha.1 (2026-10-05): first public alpha

Release notes: [docs/releases/v0.1.0-alpha.1.md](docs/releases/v0.1.0-alpha.1.md).

### Added
- Go control plane with a persistent task ledger and audit log (SQLite):
  resume after a crash or reboot.
- Git worktree isolation per task.
- Local inference through a supervised llama.cpp server, with measured model
  profiles.
- Agent runtime: the OpenHands SDK in a network-less container, with model
  calls tunnelled through the control plane.
- Repository intelligence:
  - codebase-memory-mcp for breadth;
  - optional Serena v1.7.0 for LSP depth;
  - cross-service contract analysis for HTTP, topics, env and Terraform.
- Bounded context packs with ranked retrieval seeds.
- Deterministic verification with behavioural evidence (`TASK_VERIFIED` vs
  `tests_green`).
- Runaway-generation control: thinking and visible-output caps, and a
  progress-aware strategy budget.
- Task contract with material-ambiguity handling (`task run --clarify`).
- Optional frontier escalation: a Z1-Z4 policy via the Codex CLI with a
  ChatGPT sign-in, or manual packets. API keys are refused. Enabled but not
  triggered in the second validation; in the first, 4 frontier calls were
  sent and no task was accepted.

### Security
- Container sandbox:
  - no network;
  - secret masking;
  - protected paths;
  - a read-only verification config taken from the base commit.
- Hardened git worktree handling.
- Symlink-safe host reads.
- Deterministic command policy.
- Frontier packet sanitization that fails closed.
- See SECURITY.md and docs/design/sandbox.md.

### Validation
- Initial validation (2026-10-04): 0/8, then 1/8 after defect fixes.
- Second validation (2026-10-05): 6 screened tasks not used during
  development and never shown to the agent.
  - 5 of 6 strict `TASK_VERIFIED` successes, all local-only: no frontier
    calls (escalation enabled, not triggered).
  - 6 of 6 of the datasets' hidden acceptance tests (hidden from the agent)
    passed.
  - 0 false verification passes among the 5 `TASK_VERIFIED` tasks on the
    screened set.
  - Not an improvement curve over the first validation: the two sets were
    screened differently.
- Small samples, not statistically comprehensive evaluations.

### Known limitations
- Small validation sample; one machine and one model.
- Model-derived ambiguity detection has false positives.
- Behavioural evidence misses data-driven test files consumed elsewhere.
- Frontier escalation and the strategy governor were not exercised in the
  second validation.

### Development history before the alpha

* Targeted engineering pass (2026-10-05):
  * Strategy governor: an attempt that keeps generating without progress
    (no first edit, new test or failing-to-passing test within
    `agent.strategy.no_progress_tokens`, or past the attempt's token and
    time caps) is stopped, recorded and followed by a materially different
    attempt. `agent.max_output_tokens` makes the per-response cap
    configurable.
  * Task contract: the request is read into required behaviour, explicitly
    allowed alternatives, constraints and material ambiguities before
    implementation. Material ambiguity blocks for clarification
    (`task run --clarify`) or, with `task.ambiguity: proceed`, is recorded
    as SPEC_AMBIGUOUS.
  * Retrieval seeds are ranked: quoted error messages are searched
    literally and located at their origin first; names discussed in prose
    come before identifiers from code samples; placeholder names, URL
    parts, @mentions and names matching a large share of the repository
    are dropped or demoted; file links resolve to the file; lexical hits
    prefer code over docs and build output, and skip source maps and
    minified bundles.
* Second validation (2026-10-05): six public tasks not used during
  development and never shown to the agent, screened for issue-derivable
  acceptance tests and frozen before a single run: 5 of 6 `TASK_VERIFIED`
  successes, all local-only (no frontier calls), 0 false verification passes
  among those 5. The sixth (prometheus) was fixed correctly but left UNVERIFIED:
  the Go evidence check does not attribute data-driven test files
  ([report](docs/benchmarks/second-independent-validation-2026-10.md)).
* From the 2026-10-05 failure-driven engineering pass:
  * Completed tasks now distinguish `task_verified` (checks green and a
    test the change added or modified fails on the base commit and passes
    on the change) from `tests_green` (checks green, nothing demonstrates
    the requested behaviour). Without evidence the agent is asked once for
    a reproduction test; a task that still has none ends unverified, never
    as a verified merge candidate. `stats` reports both.
  * The agent sandbox gets verification's read-only Go module cache and
    offline settings, so the agent can build and test what it is judged
    by (it previously could not run a single test in repositories with
    dependencies), with a separate build cache.
  * Go files behind custom build tags that a change touches are compiled
    under those tags (built-in `go-build-tags` stage).
  * Model profiles can cap thinking per response (`reasoning_budget`);
    the shipped profiles use 4096 tokens. Unbounded thinking ended in
    8K-token runaways costing 31-51% of model time on several tasks.
  * The context pack's change impact now follows the worktree's actual
    changes after an interrupted attempt.
* Fixes from the 2026-10-04 small real-world validation:
  * JavaScript/TypeScript verification now runs: the repository checkout's
    installed `node_modules` are mounted read-only into task worktrees (for
    verification and the agent). A declared `test`/`lint`/`build` script
    with no installed dependencies fails instead of being skipped, which
    had let an untested change pass. npm stages also apply to JavaScript
    projects without `tsconfig.json`.
  * Frontier escalation packets are sanitized of all host paths (task
    state, toolchain caches, stack traces, tool output, the agent's diff,
    and any other path under the home directory), not only the workspace.
    A surviving host path used to block the escalation silently and leave
    no record; a refused packet is now kept locally and recorded as a
    `blocked` escalation, counted by `stats`.
  * Verification no longer changes the candidate it judges: tracked files
    rewritten and untracked files created by its stages (e.g. a build that
    regenerates committed bundles) are undone afterwards and reported.
  * Cross-service scanning no longer runs out of memory: JavaScript
    constant bindings were expanded exponentially (vuejs/core reached
    ~58 GiB) and, in semicolon-free code, swallowed later statements. Both
    analyzers now bound evaluation work and value size.
  * Secret masking no longer hides source code: a Go package named
    `credentials` (grpc-go), `credentials.go` or `kubeconfig.go` are
    visible and editable; non-code files in such directories stay masked,
    and `secrets/` and dot directories stay masked whole, code included.

* Optional Serena v1.7.0 (MIT, pinned) integration for LSP-backed symbol
  navigation per task worktree: `repointel.Navigator`, process manager,
  context-planner routing (graph for breadth, Serena for depth), `serena
  setup|status`, `intel symbol|refs|impls`, doctor checks, `bench intel`
  overlap study, `--serena on|off`, CI pin guard (ADR-0008).
* Benchmark harness: Go module-cache sources for large repositories,
  per-task repository-intelligence metrics; the hidden-check self-test now
  uses the bench PID limit (it previously passed Go tasks for the wrong
  reason).
