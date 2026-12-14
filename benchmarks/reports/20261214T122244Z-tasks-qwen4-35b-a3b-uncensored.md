# Engineering benchmark `suite-20261214T122244Z`

model: `qwen4-35b-a3b-uncensored` · started 2026-12-14 12:22Z · finished 2026-12-14 12:37Z

| metric | value |
|---|---|
| tasks | 1 |
| verified (hidden checks) | 1 (100%) |
| local-only completion rate | 100% |
| frontier escalation rate | 0% |
| verified tasks / hour | 4.16 |
| attempts / successful task | 2.00 |
| wall-clock / task | 866 s |
| processed local tokens / task (uncached prompt + generated) | 130504 |
| self-verified but hidden checks failed | 0 |

| task | category | success | status | self-verified | attempts | tokens | escalations | wall s | notes |
|---|---|---|---|---|---|---|---|---|---|
| swe-django-10914 | swe-bench | true | blocked | false | 2 | 130504 | 0 | 866 |  |

Repository intelligence (context packs and agent tool use):

| task | packs | pack tokens | code tokens | serena calls (err) | serena ms | graph calls | graph ms | symbols serena/graph | fallbacks | agent tool calls |
|---|---|---|---|---|---|---|---|---|---|---|
| swe-django-10914 | 2 | 15508 | 12344 | 0 (0) | 0 | 14 | 239 | 0/6 | 0 | 55 |

Where the time went, and why a task failed:

| task | language | model calls | model s | prefill s | decode s | verification runs (passed) | verification s | cache invalidations | peak sandbox MiB | peak server MiB | failure | stalls |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| swe-django-10914 | python | 56 | 799 | 74 | 573 | 2 (0) | 2 | 3 | 0 | 0 | verification missed | governor: 25596 reasoning tokens since the last productive action (none yet); blocked: …e_fi…); the test environment or the approach needs changing, not more attempts |

Environment: build dev 7b617b42bf0c-dirty; linux/amd64; 13th Gen Intel(R) Core(TM) i7-13620H (16 threads, 62741 MiB); GPU NVIDIA GeForce RTX 4060 Laptop GPU, 8188 MiB, 595.112.07; model ~/qwen4-local/models/OpenUncensored/Qwen4-35B-A3B-Uncensored-Q4_K_M.gguf (sha256 15de1f950864ffa55ab2dcfe1da06addb69cff87e83538afed2165024d329e05); tasks 1256114e2e2fa581.
