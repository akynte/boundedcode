# Implementation Roadmap

Each phase ends with tests passing, a recorded benchmark where relevant,
updated docs/ADRs, and small local commits. Progress is tracked in
[status.md](status.md).

| Phase | Goal | Exit criteria |
|---|---|---|
| 0 | Bootstrap and upstream audit | repo builds; tests and CI run; LICENSE, NOTICE, THIRD_PARTY_NOTICES; upstream versions and licenses verified and pinned; ADR-0001..n |
| 1 | Local runtime and hardware benchmark | `model`/`runtime` commands discover, start, health-check and stop llama-server; infrastructure benchmark sweeps flags for Qwen3.6-35B-A3B; results persisted under `benchmarks/reports/` |
| 2 | OpenHands adapter | JSON-RPC adapter; local-model tool calls work; task ↔ conversation id mapping; kill → restart → resume continues the same task |
| 3 | Workspace and repository intelligence | workspace commands; codebase-memory-mcp integration; index and impact measured on Go, TS and mixed workspaces; written gap report |
| 4 | Task ledger and context planner | full ledger; deterministic context packs; multi-condensation/resume test stays coherent |
| 5 | Verification engine | configurable stages (Go, TS, generic); structured, persisted results; impact selection; full gate |
| 6 | Sandbox and safety | worktrees, containerized execution, mounts, command/path policy, gitleaks, adversarial tests, residual-risk doc |
| 7 | Frontier escalation | Z1–Z4 policy; compact packets; approval; persistence; local → fail → frontier → local → verify loop measured |
| 8 | Model evaluation | engineering suite on candidate models; default selected from measurements |
| 9 | Cross-service intelligence | analyzers only for gaps proven by Phase 3/8 failures, each with fixtures, tests and a measured improvement |
| 10 | OSS readiness | README, docs, benchmark report, install script, release process, DCO, license scan, secret scan, SBOM. **No publishing without maintainer approval.** |
| 11–16 | Model choice, cloud providers, TUI set-up, macOS and native Windows | see [multiplatform-plan.md](multiplatform-plan.md) |
| 17 | Direct mode: a native agent loop for everyday development in the checkout (ADR-0011) | **done (experimental)**: `internal/direct`, `bcode chat` / `bcode -p`, the chat defaults to direct mode with `/task` for bounded mode; unit, TUI and CLI tests; see [everyday-agent.md](../design/everyday-agent.md) |
| 18–23 | Streaming and transcript; extensibility (commands, skills, MCP, hooks); repository intelligence in direct mode; session-to-task hand-off; editor integration; an everyday-development benchmark | see [everyday-agent.md](../design/everyday-agent.md#3-phases) |

## Architecture evolution roadmap (approved 2026-12-12)

Evolution toward a verification-driven, runtime-agnostic control plane, after the
Qwen4/Strata evaluation (`~/ai-coding-env/docs/10-qwen4-uncensored-agentic-eval.md`)
and the architecture decision report (`11-boundedcode-architecture-decision.md`).
Each milestone ends with tests passing, recorded evidence, updated docs/ADRs, and a
ledger update. Decisions D1–D4 below were made by the maintainer on 2026-12-12.

| Milestone | Goal | Exit criteria |
|---|---|---|
| M0 | Qwen4 and Strata compatibility: BoundedCode drives Qwen4-35B-A3B on Strata 0.1.77 reliably in both modes, via capability-driven compatibility flags inside the existing gateway (no dedicated Strata provider unless shown necessary) | Live end-to-end tasks in direct and bounded modes; recorded-fixture tests; `thinking_budget_tokens`, `enable_thinking` and sampling effects verified against the live server; no llama.cpp behaviour change; ADR-0013 |
| M1 | Harness-neutral benchmark: one grader across raw Pi, BoundedCode direct, BoundedCode bounded, on identical Qwen4/Strata conditions | Raw-Pi arm reproduces the evaluation within noise; behavioural scenarios (read-only workspace, missing deploy tool, unreachable server, contradictory requirements) and transcript audit scored by the same gate |
| M2 | Verification engine improvement: reduce the measured 33% false acceptance (16/48) without raising false rejection above 0/23 | Acceptance-from-spec, fake-dependency rule, environment classification and `report_blocker` measured on the existing corpus |
| M3 | Native Go runtime worker: extract the `internal/direct` loop into an `agent.Runtime` implementation in execbox, reusing existing components (no rewrite) | Bounded suite at least equal to the OpenHands baseline (paired); adversarial execbox tests pass with the worker inside |
| M4 | Experimental Pi RPC adapter: Pi 1.9.1 pinned (the evaluated version; 1.10.0 not silently substituted), whole process inside bubblewrap, model traffic through the gateway, shim for policy/approvals/`report_blocker` | Golden-transcript contract tests per Pi version; adapter optional, deleting it changes nothing else |
| M5 | Comparative runtime evaluation: raw Pi vs native worker vs Pi worker vs BoundedCode-as-is, 3 trials, paired comparison | Decision rules from the architecture report applied; Pi promoted only on paired significance with no containment or gaming regression |
| M6 | Runtime consolidation: retire OpenHands/Docker defaults if M5 evidence allows; remove duplicated functionality | One release with no OpenHands use in benchmarks; tag kept |
| M7 | Secure execution and resource-aware scheduling: one inference broker (priority queue), concurrency 2 with RAM admission, role-based reasoning budgets | Wall time ≤ 0.9× sequential at concurrency 2 with correctness within noise; `MemAvailable` never < 8 GB |
| M8 | Final validation: reproducible evidence of correctness, reliability, security, efficiency, interoperability, maintainability against the original baselines | Documented limitations; all acceptance criteria measured |

**Decisions (2026-12-12):**

- **D1 Provider modeling:** compatibility flags inside the existing OpenAI-compatible
  provider and external-server architecture. No dedicated Strata provider unless
  implementation or testing demonstrates concrete necessity. Flags explicit,
  capability-driven, backward-compatible, disabled by default; no Strata-specific
  conditionals scattered through the codebase.
- **D2 Sequencing:** verification improvement (M2) takes priority over Pi runtime
  integration (M4).
- **D3 Native runtime:** dedicated milestone (M3) extracts the existing native Go
  agent loop into an `agent.Runtime` implementation; extract and reuse, do not
  rewrite; same containment, verification, budgeting and measurement conditions as
  the Pi worker.
- **D4 Pi integration:** Pi stays an optional experimental runtime. Pin Pi 1.9.1 as
  the comparative baseline (the evaluated version); newer versions only through
  explicit compatibility tests and reproducible comparisons. Not assumed default.
