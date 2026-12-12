# ADR-0013: Provider compatibility flags, not per-server providers

Status: accepted (2026-12-12). Amends ADR-0010 (cloud model providers).

## Context

Strata 0.1.77 — a llama.cpp-compatible server serving Qwen4-35B-A3B — speaks
OpenAI chat-completions, but not the OpenAI *documented shape*: it accepts and
honours llama.cpp-only request fields (`top_k`, `chat_template_kwargs`,
`thinking_budget_tokens`), serves its capability report (`GET /props`) at the
URL's origin rather than under `/v1`, and its chat template reads
`reasoning_content` back from assistant history. The openai-compatible provider
(ADR-0010) stripped every llama.cpp-only field from its requests and assumed
the documented capabilities of every non-local provider, so pointing it at
Strata lost fields the server honoured and never learned what the server
reported.

Three options were considered: a dedicated Strata provider type; a capability
probe on every request; or compatibility flags in configuration. The
maintainer chose flags (decision D1): explicit, capability-driven,
backward-compatible, default-off, no scattered provider-name conditionals.

## Decision

1. **Compatibility flags in configuration, never provider-name conditionals.**
   `inference.providers.<name>.compat` (and `inference.compat` for the local
   path) declares which non-documented request fields a provider honours:
   `keep_llama_fields` sends the llama.cpp-only fields (top_k, min_p,
   repeat_penalty, chat_template_kwargs, cache_prompt, ignore_eos,
   timings_per_token, id_slot); `thinking_budget` enables
   `thinking_budget_tokens` plus an optional per-provider default. The zero
   value keeps the documented shape, so every existing provider behaves
   exactly as before.
2. **Capabilities are discovered, then documented.** A provider's capabilities
   come from its API's documentation (`provider` source) or the documented
   assumptions (`assumed`); where the server answers `GET /props` — retried at
   the URL's origin, because a server may serve it outside the API's path —
   the server's own report replaces them and the source becomes `server`. The
   probe happens once per provider (cached). A provider that does not report
   keeps its documented assumptions: the probe never downgrades.
3. **Reasoning round-trips are template-driven.** `reasoning_history: auto`
   keeps a turn's reasoning in history when the server's chat template renders
   `reasoning_content` back; `keep`/`drop` override. Strata's template is
   template-native, so auto is right for it, as for llama.cpp.
4. **No new provider type.** Strata is an openai-compatible provider with
   flags set. The local-external path (`inference.external_url`) keeps
   llama.cpp fields by default, because its server is llama.cpp or a
   llama.cpp-compatible fork (Cloud=false keeps the fields unconditionally).

## Consequences

- Adding a server that speaks OpenAI chat-completions is configuration
  (base URL, model, flags), never code.
- The first request to a provider may carry one extra `/props` round trip
  (two when the base URL has a path); the result is cached per provider.
- Backward compatibility is structural, not maintained by hand: the zero-value
  flags reproduce the pre-M0 request shape, pinned by
  `TestCompatOffStripsLlamaFieldsForCloud`.
- `thinking_budget_tokens` is sent only when the provider declares it honours
  the field, and a caller-set budget is stripped for providers that do not —
  a field no longer leaks to a server that would reject it.

## Evidence

- Probes (2026-12-12): [strata-probe-2026-12.md](../../benchmarks/strata-probe-2026-12.md)
  — `/props` at the origin; `thinking_budget_tokens` honoured (49 vs 292
  reasoning tokens, answer still produced); `enable_thinking` honoured;
  `finish_reason: length` inside thinking; reasoning round-trip accepted by
  the template; temperature 0 deterministic.
- Recorded-fixture tests: `internal/inference/strata_test.go` — completion
  accounting (reasoning_tokens, cached_tokens, timings), stream folding of
  tool calls, length finish, error bodies, 502 resampling, compat on/off,
  thinking-budget forward/strip/inject, `/props` discovery and origin
  fallback, reasoning round-trip.
- Live end-to-end (2026-12-12, session 20261212-110339-c040): `bcode
  provider test`, `bcode chat` — tool call (`read NOTE.txt`) folded through
  the gateway, reasoning kept in history (`reasoning` on the assistant
  message), multi-turn `--continue` recalling the earlier turn.
