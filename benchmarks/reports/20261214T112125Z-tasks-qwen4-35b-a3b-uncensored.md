# Engineering benchmark `suite-20261214T112125Z`

model: `qwen4-35b-a3b-uncensored` · started 2026-12-14 11:21Z · finished 2026-12-14 11:38Z

| metric | value |
|---|---|
| tasks | 1 |
| verified (hidden checks) | 0 (0%) |
| local-only completion rate | 0% |
| frontier escalation rate | 0% |
| verified tasks / hour | 0.00 |
| attempts / successful task | 0.00 |
| wall-clock / task | 1019 s |
| processed local tokens / task (uncached prompt + generated) | 170878 |
| self-verified but hidden checks failed | 0 |

| task | category | success | status | self-verified | attempts | tokens | escalations | wall s | notes |
|---|---|---|---|---|---|---|---|---|---|
| swe-django-10914 | swe-bench | false | blocked | false | 2 | 170878 | 0 | 1019 | django: sh -c echo DEBUG-PATH=$PATH; command -v python3; python3 --version; ls .… |

Repository intelligence (context packs and agent tool use):

| task | packs | pack tokens | code tokens | serena calls (err) | serena ms | graph calls | graph ms | symbols serena/graph | fallbacks | agent tool calls |
|---|---|---|---|---|---|---|---|---|---|---|
| swe-django-10914 | 2 | 16151 | 13495 | 0 (0) | 0 | 16 | 261 | 0/6 | 0 | 66 |

Where the time went, and why a task failed:

| task | language | model calls | model s | prefill s | decode s | verification runs (passed) | verification s | cache invalidations | peak sandbox MiB | peak server MiB | failure | stalls |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| swe-django-10914 | python | 65 | 929 | 98 | 590 | 2 (0) | 2 | 6 | 0 | 0 | model | governor: 24338 reasoning tokens since the last productive action (none yet); blocked: …0798…); the test environment or the approach needs changing, not more attempts |

Environment: build dev 7b617b42bf0c-dirty; linux/amd64; 13th Gen Intel(R) Core(TM) i7-13620H (16 threads, 62741 MiB); GPU NVIDIA GeForce RTX 4060 Laptop GPU, 8188 MiB, 595.112.07; model ~/qwen4-local/models/OpenUncensored/Qwen4-35B-A3B-Uncensored-Q4_K_M.gguf (sha256 15de1f950864ffa55ab2dcfe1da06addb69cff87e83538afed2165024d329e05); tasks d344e0136bb7701a.
