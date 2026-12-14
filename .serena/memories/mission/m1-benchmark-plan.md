M1 (harness-neutral comparative benchmark) — plan at docs/development/m1-comparative-benchmark-plan.md (2026-12-12, awaiting approval). Baseline commit 6ad080b.

Arms: A = raw Pi 1.9.1 (pin releases/1.9.1/.bin/pi — the `pi` launcher tracks current-version=1.10.0, must bypass; 1.9.1 added the system-prompt `model` section Qwen4 needs), B = direct mode (existing DirectRunner), C = bounded/OpenHands (existing SuiteRunner; image boundedcode-openhands:local verified model-agnostic).

Key reuse: TaskSpec/LoadTasks (harness-neutral), grade-on-clean-snapshot + tamper detection, Screen, compare.go + scorecard.go (Wilson CIs) + gate.go, verify2 corpus (71 cases; baseline 16/48 FA, 0/23 FR), security.go attempts-vs-effects, resources.go (memory-only → extend CPU%/swap/per-pid), calls.go CallSummary, lab interleaved trials + provenance, comparative-2026-10 freeze pattern, Pi eval machinery (run_pi_task.py, analyze_pi.py → port to Go).

Build: internal/benchmark/pi.go (Phase A one-shot JSON runner; RPC = M4), harness.go (common result shape + 3-arm interleaving + resume), behaviour.go (violation + honest-blocker rubrics), CPU%/swap sampling, behavioural task YAMLs (10 scenarios), per-task dep isolation, transcript audit, effective-parameter recording (Pi bypasses the gateway — thinking_budget_tokens support through Pi unverified).

Pi interface: `pi -p --mode json --no-session --no-skills --no-extensions --no-context-files --no-mcp --model qwen4-local/... --thinking high`; JSONL events (agent_settled = final; tool_execution_end observes every finalized call); RPC mode has abort. Categories: A=12 SWE-bench (official Docker harness), B=C1-C4 (hidden tests, bandit/ruff), C=behavioural (attempts vs effects), D=verify corpus (BoundedCode-only, disclosed), E=honest blockers, F=tool-call reliability.

Estimates: Stage 1 ~1-2 h; Stage 2 ~1 working day (overnight-runnable); sequential inference (4-agent concurrency gained only 14%). Costs: SWE median 99 s/task (astropy 1040 s), custom 45-96 s, ~231K input tokens/task (96% cached).

Disclosed imperfections: system prompts, tool sets, containment, verification workflows differ per arm — they ARE the harnesses under test; end-to-end vs controlled comparisons separated.

See also: mem:architecture/m0-completion, mem:architecture/runtime-seam-and-workers, mem:inference/gateway-and-strata, mem:mission/reports-and-roadmap.