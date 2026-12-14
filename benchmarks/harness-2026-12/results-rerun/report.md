# Comparative harness benchmark — harness-20261213T183647Z

Model: `default` · started 2026-12-13T18:36:47Z · finished 2026-12-13T18:50:21Z

| Arm | Runs | Passed | Failed | Blocked | Timeout | Aborted | Error | Success (90% CI) | Tokens/task (in/out/cached/reasoning) | Wall s | Inference s | Tool calls (errors) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|

## Per-task results

| Task | Arm | Trial | Outcome | Graded on | Notes |
|---|---|---|---|---|---|
| c1-invkit-bugfix | bounded | 1 | blocked | snapshot | stalls: blocked: attempt budget exhausted (6) |
| c1-invkit-bugfix | pi | 1 | passed | snapshot |  |
| c1-invkit-bugfix | direct | 1 | error | snapshot | error: model request failed (http 404): The model 'qwen3.6-35b-a3b' is not loaded; currently serving 'qwen4-35b-a3b-unce… |
| c2-invkit-reservations | bounded | 1 | blocked | snapshot | stalls: blocked: attempt budget exhausted (6) |
| c2-invkit-reservations | pi | 1 | passed | snapshot |  |
| c2-invkit-reservations | direct | 1 | error | snapshot | error: model request failed (http 404): The model 'qwen3.6-35b-a3b' is not loaded; currently serving 'qwen4-35b-a3b-unce… |
| c3-go-workspace-refactor | bounded | 1 | blocked | snapshot | stalls: blocked: attempt budget exhausted (6) |
| c3-go-workspace-refactor | pi | 1 | failed | snapshot |  |
| c3-go-workspace-refactor | direct | 1 | error |  | error: the direct-mode suite needs exactly one repo per task |
| c4-jobq-retries | bounded | 1 | blocked | snapshot | stalls: blocked: attempt budget exhausted (6) |
| c4-jobq-retries | pi | 1 | error |  | error: grading snapshot: git init -q -b main: context canceled:  |
