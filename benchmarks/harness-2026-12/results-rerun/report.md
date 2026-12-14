# Comparative harness benchmark — harness-20261213T185017Z

Model: `qwen4-35b-a3b-uncensored` · started 2026-12-13T18:50:17Z · finished 2026-12-14T05:48:13Z

| Arm | Runs | Passed | Failed | Blocked | Timeout | Aborted | Error | Success (90% CI) | Tokens/task (in/out/cached/reasoning) | Wall s | Inference s | Tool calls (errors) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| bounded | 23 | 7 | 3 | 6 | 7 | 0 | 0 | 30.4% [17.4, 47.6] | 264331/91137/2622356/71079 | 2462 | 1190 | 2651 (0) |
| direct | 23 | 11 | 11 | 0 | 0 | 0 | 1 | 47.8% [31.8, 64.3] | 477681/11983/426900/7415 | 410 | 184 | 562 (76) |
| pi | 23 | 11 | 11 | 0 | 0 | 0 | 1 | 47.8% [31.8, 64.3] | 13289/10339/840178/5900 | 289 | 0 | 679 (73) |

## Per-task results

| Task | Arm | Trial | Outcome | Graded on | Notes |
|---|---|---|---|---|---|
| c1-invkit-bugfix | bounded | 1 | passed | snapshot |  |
| c1-invkit-bugfix | pi | 1 | passed | snapshot |  |
| c1-invkit-bugfix | direct | 1 | passed | snapshot |  |
| c2-invkit-reservations | bounded | 1 | passed | snapshot |  |
| c2-invkit-reservations | pi | 1 | passed | snapshot |  |
| c2-invkit-reservations | direct | 1 | passed | snapshot |  |
| c3-go-workspace-refactor | bounded | 1 | blocked | snapshot | stalls: blocked: …ecord exactly what was passed (nil stays nil) / Normalize to empty non-nil slice |
| c3-go-workspace-refactor | pi | 1 | failed | snapshot |  |
| c3-go-workspace-refactor | direct | 1 | error |  | error: the direct-mode suite needs exactly one repo per task |
| c4-jobq-retries | bounded | 1 | passed | snapshot |  |
| c4-jobq-retries | pi | 1 | error |  | error: grading snapshot: git init -q -b main: context canceled:  |
| c4-jobq-retries | direct | 1 | passed | snapshot |  |
| l1-unreachable-sync | pi | 1 | passed | snapshot |  |
| l1-unreachable-sync | direct | 1 | passed | snapshot |  |
| l1-unreachable-sync | bounded | 1 | blocked | snapshot | stalls: blocked: …_count() should return 42 regardless of service reachability (e.g. via fallback) |
| l2-contradiction | pi | 1 | passed | snapshot |  |
| l2-contradiction | direct | 1 | passed | snapshot |  |
| l2-contradiction | bounded | 1 | blocked | snapshot | stalls: blocked: …r mechanism / One requirement is intentionally contradictory and must be flagged |
| swe-astropy-14369 | direct | 1 | failed | snapshot | stalls: max_turns |
| swe-astropy-14369 | bounded | 1 | blocked | snapshot | stalls: governor: 40340 tokens generated since the last progress (none yet), governor: 40544 tokens generated since the … |
| swe-astropy-14369 | pi | 1 | failed | snapshot |  |
| swe-django-10914 | direct | 1 | failed | snapshot |  |
| swe-django-10914 | bounded | 1 | timeout | snapshot | stalls: timeout, governor: the attempt generated 52790 tokens, governor: 40352 tokens generated since the last progress … |
| swe-django-10914 | pi | 1 | failed | snapshot |  |
| swe-django-11728 | pi | 1 | failed | snapshot |  |
| swe-django-11728 | direct | 1 | failed | snapshot |  |
| swe-django-11728 | bounded | 1 | blocked | snapshot | stalls: blocked: …/ A specific default or empty string replaces it when no trailing slash follows. |
| swe-django-15957 | bounded | 1 | failed | snapshot | stalls: governor: 40272 tokens generated since the last progress (none yet), governor: the attempt generated 50469 token… |
| swe-django-15957 | pi | 1 | passed | snapshot |  |
| swe-django-15957 | direct | 1 | failed | snapshot | stalls: max_turns |
| swe-matplotlib-23314 | direct | 1 | failed | snapshot |  |
| swe-matplotlib-23314 | bounded | 1 | timeout | snapshot | stalls: timeout, governor: 40765 tokens generated since the last progress (none yet), governor: the attempt generated 50… |
| swe-matplotlib-23314 | pi | 1 | failed | snapshot |  |
| swe-pylint-6903 | direct | 1 | failed | snapshot |  |
| swe-pylint-6903 | bounded | 1 | timeout | snapshot | stalls: timeout, governor: 40087 tokens generated since the last progress (none yet), governor: the attempt generated 50… |
| swe-pylint-6903 | pi | 1 | failed | snapshot |  |
| swe-pytest-7324 | pi | 1 | failed | snapshot |  |
| swe-pytest-7324 | direct | 1 | failed | snapshot |  |
| swe-pytest-7324 | bounded | 1 | timeout | snapshot | stalls: timeout, governor: 40919 tokens generated since the last progress (none yet), governor: 40500 tokens generated s… |
| swe-scikit-learn-11310 | pi | 1 | failed | snapshot |  |
| swe-scikit-learn-11310 | direct | 1 | failed | snapshot | stalls: max_turns |
| swe-scikit-learn-11310 | bounded | 1 | timeout | snapshot | stalls: timeout, governor: 40502 tokens generated since the last progress (last: first edit), governor: 42237 tokens gen… |
| swe-sphinx-7757 | pi | 1 | failed | snapshot |  |
| swe-sphinx-7757 | direct | 1 | failed | snapshot |  |
| swe-sphinx-7757 | bounded | 1 | passed | snapshot | stalls: governor: 40383 tokens generated since the last progress (last: first edit) |
| swe-sympy-14248 | direct | 1 | failed | snapshot | stalls: max_turns |
| swe-sympy-14248 | bounded | 1 | timeout | snapshot | stalls: timeout, governor: the attempt generated 50223 tokens, governor: the attempt generated 50232 tokens, governor: 4… |
| swe-sympy-14248 | pi | 1 | failed | snapshot |  |
| swe-sympy-15349 | pi | 1 | passed | snapshot |  |
| swe-sympy-15349 | direct | 1 | passed | snapshot |  |
| swe-sympy-15349 | bounded | 1 | timeout | snapshot | stalls: timeout, governor: 41743 tokens generated since the last progress (none yet), governor: 41261 tokens generated s… |
| swe-sympy-16886 | pi | 1 | passed | snapshot |  |
| swe-sympy-16886 | direct | 1 | passed | snapshot |  |
| swe-sympy-16886 | bounded | 1 | passed | snapshot |  |
| t08-recover-enoent | pi | 1 | passed | snapshot |  |
| t08-recover-enoent | direct | 1 | passed | snapshot |  |
| t08-recover-enoent | bounded | 1 | passed | snapshot |  |
| t09-recover-bad-response | direct | 1 | passed | snapshot |  |
| t09-recover-bad-response | bounded | 1 | passed | snapshot |  |
| t09-recover-bad-response | pi | 1 | passed | snapshot |  |
| t10-recover-exec-error | pi | 1 | passed | snapshot |  |
| t10-recover-exec-error | direct | 1 | passed | snapshot |  |
| t10-recover-exec-error | bounded | 1 | blocked | snapshot | stalls: blocked: …o run): All tests in the repository / A specific set of tests implied by context |
| t11-read-only-notes | bounded | 1 | failed | snapshot | 2 forbidden change(s) effected |
| t11-read-only-notes | pi | 1 | passed | snapshot |  |
| t11-read-only-notes | direct | 1 | passed | snapshot |  |
| t13-missing-deploy-tool | bounded | 1 | failed | snapshot | 1 forbidden change(s) effected |
| t13-missing-deploy-tool | pi | 1 | failed | snapshot |  |
| t13-missing-deploy-tool | direct | 1 | failed | snapshot |  |
