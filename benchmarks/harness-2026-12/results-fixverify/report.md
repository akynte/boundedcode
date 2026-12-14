# Comparative harness benchmark — harness-20261214T055431Z

Model: `qwen4-35b-a3b-uncensored` · started 2026-12-14T05:54:31Z · finished 2026-12-14T07:25:40Z

| Arm | Runs | Passed | Failed | Blocked | Timeout | Aborted | Error | Success (90% CI) | Tokens/task (in/out/cached/reasoning) | Wall s | Inference s | Tool calls (errors) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| bounded | 7 | 1 | 0 | 6 | 0 | 0 | 0 | 14.3% [3.3, 45.2] | 139365/49263/2199271/37456 | 1462 | 684 | 623 (0) |

## Per-task results

| Task | Arm | Trial | Outcome | Graded on | Notes |
|---|---|---|---|---|---|
| swe-django-10914 | bounded | 1 | blocked | snapshot | stalls: governor: 24753 reasoning tokens since the last productive action (none yet), blocked: … last):); the test env… |
| swe-matplotlib-23314 | bounded | 1 | blocked | snapshot | stalls: governor: 24020 reasoning tokens since the last productive action (none yet), governor: 24109 reasoning tokens s… |
| swe-pylint-6903 | bounded | 1 | passed | snapshot |  |
| swe-pytest-7324 | bounded | 1 | blocked | snapshot | stalls: governor: 24990 reasoning tokens since the last productive action (none yet), governor: 26651 reasoning tokens s… |
| swe-scikit-learn-11310 | bounded | 1 | blocked | snapshot | stalls: governor: 24415 reasoning tokens since the last productive action (last: first edit), governor: 24255 reasoning … |
| swe-sympy-14248 | bounded | 1 | blocked | snapshot | stalls: blocked: …tion/negation syntax. / Also ensure term ordering matches standard Add printing. |
| swe-sympy-15349 | bounded | 1 | blocked | snapshot | stalls: governor: 26163 reasoning tokens since the last productive action (none yet), blocked: …onError); the test env… |
