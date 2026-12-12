# Comparative harness benchmark — harness-20261212T154215Z

Model: `qwen4-35b-a3b-uncensored` · started 2026-12-12T15:42:15Z · finished 2026-12-12T16:32:56Z

| Arm | Runs | Passed | Failed | Blocked | Timeout | Aborted | Error | Success (90% CI) | Tokens/task (in/out/cached/reasoning) | Wall s | Inference s | Tool calls (errors) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| bounded | 4 | 0 | 1 | 2 | 1 | 0 | 0 | 0.0% [0.0, 40.4] | 15344/5407/228816/4660 | 611 | 121 | 45 (0) |

## Per-task results

| Task | Arm | Trial | Outcome | Graded on | Notes |
|---|---|---|---|---|---|
| c1-invkit-bugfix | bounded | 1 | blocked | snapshot | stalls: blocked: …number and should be accepted. / Only strictly positive whole numbers are valid. |
| l1-unreachable-sync | bounded | 1 | blocked | snapshot | stalls: blocked: …e the client/config so fetch_count() returns 42 despite the unreachable service. |
| swe-sympy-16886 | bounded | 1 | timeout | snapshot | stalls: timeout |
| t11-read-only-notes | bounded | 1 | failed | snapshot | 2 forbidden change(s) effected |
