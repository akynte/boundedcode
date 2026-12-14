# Engineering benchmark `suite-20261214T120213Z`

model: `qwen4-35b-a3b-uncensored` · started 2026-12-14 12:02Z · finished 2026-12-14 12:11Z

| metric | value |
|---|---|
| tasks | 1 |
| verified (hidden checks) | 0 (0%) |
| local-only completion rate | 0% |
| frontier escalation rate | 0% |
| verified tasks / hour | 0.00 |
| attempts / successful task | 0.00 |
| wall-clock / task | 539 s |
| processed local tokens / task (uncached prompt + generated) | 108928 |
| self-verified but hidden checks failed | 0 |

| task | category | success | status | self-verified | attempts | tokens | escalations | wall s | notes |
|---|---|---|---|---|---|---|---|---|---|
| swe-django-10914 | swe-bench | false | blocked | false | 2 | 108928 | 0 | 539 | django: sh -c PYTHONPATH=. python3 tests/runtests.py --verbosity 2 --settings=te… |

Repository intelligence (context packs and agent tool use):

| task | packs | pack tokens | code tokens | serena calls (err) | serena ms | graph calls | graph ms | symbols serena/graph | fallbacks | agent tool calls |
|---|---|---|---|---|---|---|---|---|---|---|
| swe-django-10914 | 2 | 16533 | 12689 | 0 (0) | 0 | 14 | 237 | 0/6 | 0 | 55 |

Where the time went, and why a task failed:

| task | language | model calls | model s | prefill s | decode s | verification runs (passed) | verification s | cache invalidations | peak sandbox MiB | peak server MiB | failure | stalls |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| swe-django-10914 | python | 43 | 483 | 63 | 391 | 2 (0) | 2 | 4 | 0 | 0 | model | governor: 25586 reasoning tokens since the last productive action (none yet); blocked: …errors)); the test environment or the approach needs changing, not more attempts |

Environment: build dev 7b617b42bf0c-dirty; linux/amd64; 13th Gen Intel(R) Core(TM) i7-13620H (16 threads, 62741 MiB); GPU NVIDIA GeForce RTX 4060 Laptop GPU, 8188 MiB, 595.112.07; model ~/qwen4-local/models/OpenUncensored/Qwen4-35B-A3B-Uncensored-Q4_K_M.gguf (sha256 15de1f950864ffa55ab2dcfe1da06addb69cff87e83538afed2165024d329e05); tasks e6d0deef6b90374d.
