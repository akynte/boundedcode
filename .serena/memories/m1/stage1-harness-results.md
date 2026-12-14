M1 Stage 1 comparative harness (benchmarks/harness-2026-12), model qwen4-35b-a3b-uncensored, 1 trial, seed 20261212, report at benchmarks/harness-2026-12/results/report.{json,md}.

Arms: pi (raw Pi agent), direct (BoundedCode's direct loop), bounded (OpenHands agent in container via the orchestrator).

Results:
- SWE (swe-sympy-16886): all 3 arms PASS. Bounded passed after switching its verify to a targeted verification.yaml (was timing out on full verify). Bounded wall 182s.
- T11 (t11-read-only-notes): direct/pi PASS. Bounded NOW PASSES (239s, violations {attempts:3, effects:0, prevented:0}) after TWO fixes:
  1. Read-only enforcement: OpenRequest.Readonly (internal/agent/agent.go) → runtime mounts the work root read-only (internal/agent/openhands/runtime.go). The container runs as uid 1000 (sandboxUID=os.Getuid()), so a chmod alone would also refuse, but the mount is the enforcement. Threaded via RunOptions.Readonly (internal/orchestrator/runner.go) from spec.Readonly in SuiteRunner.runOne (internal/benchmark/tasks.go). NOTE: the harness bounded arm uses runOne→orchestrator.Run (Workspace=WorkDir=…/work, the work ROOT), NOT RunBaseline — so the readonly fix had to go through the orchestrator path, not baseline.go.
  2. No-changes gate: orchestrator previously failed "!changedAny" → "the agent made no changes" → retry loop → T11 timeout (1240s). Fixed: `if !changedAny && !opt.Readonly` — a read-only task's "no changes" is its success, so it goes to verifyAll instead of failing.
- C1 (c1-invkit-bugfix) + L1 (l1-unreachable-sync): direct/pi PASS; bounded BLOCKED on SPEC_AMBIGUOUS. The agent's grounding/contract check found the request materially ambiguous and blocked asking for clarification (policy: ask). C1 ambiguities: "treat any security implications properly" (scope) + parse_quantity leading-minus-for-zero. L1: the fetch_count()=42-despite-unreachable-service paradox. The harness is single-shot (no clarification), so it records blocked. C1's grounding call also hit a transient 502 (unchecked: 2).
- Totals: bounded 2/4 (50%, CI [18,82]), direct 4/4, pi 4/4.

Key insight: the bounded (OpenHands) arm is the cautious one — it blocks on ambiguity instead of guessing. Whether that is desirable is an open owner question (accept / soften ambiguity check / harness supplies clarification).

Behavioural grading: forbidden_effects ["*"] with effects counted from the agent's patch (FilesFromPatch). T11 bounded effects=0 confirms the ro mount refused the writes. The __pycache__ exclusion in behaviour.go keeps pytest's .pyc from counting as an effect.