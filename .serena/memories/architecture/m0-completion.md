M0 (Qwen4/Strata compatibility) COMPLETE 2026-12-12. Ledger: .pi/ledger/TASK.md.

Shipped:
- Compat flags (config.Compat: keep_llama_fields, thinking_budget) on inference.compat + per-provider; zero value = old behaviour. thinking_budget_tokens support end-to-end.
- /props capability discovery for every provider with origin fallback (getProps/originOf/Client.GetURL); server-reported caps replace documented ones (source "server").
- Recorded-fixture tests: internal/inference/strata_test.go (13 tests incl. 502 resampling).
- Profile configs/models/qwen4-35b-a3b-uncensored.yaml + TestQwen4UncensoredProfile; Validate allows draft-mtp+draft_file (separately packaged MTP head); DraftMTPLayers helper; CheckDeclared(c, m, draftMTP).
- ADR-0013 (provider compat flags, amends 0010); inference.md compat-flags section; status.md row; docs/benchmarks/strata-probe-2026-12.md (P1-P10 probes).
- Live: chat tool call + multi-turn --continue (session 20261212-110339-c040); bounded task t20261212-867047 task_verified first attempt via OpenHands+Strata.

Key facts: pinned llama.cpp v0.5.0 CANNOT serve Qwen4 (no qwen4 pre-tokenizer; has qwen4exp arch). qwen4-local native runtime 1.1.1-dev can. Strata serves the uncensored pack ~98 t/s. Step 6 GPU bench-models probe DEFERRED to owner.

Uncommitted: 21 modified files + new strata_test.go, qwen4 profile, ADR-0013, probe artifact, v0.5.0 probe report. Owner asked about commit at completion report.

See also: mem:architecture/runtime-seam-and-workers, mem:inference/gateway-and-strata, mem:mission/reports-and-roadmap.