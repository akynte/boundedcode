# Strata compatibility probes: Qwen4-35B-A3B on Strata 0.1.77 (2026-12-12)

Live, controlled probes of the running Strata server before Milestone 0 changed any
production code. Purpose: establish what the server *honours*, not merely what it
accepts — an HTTP 200 for an unfamiliar field proves nothing on its own.

Machine: Lenovo LOQ 15IRH8 — Intel i7-13620H (6P+4E, 16 threads), 61 GiB RAM + 32 GiB
swap, NVIDIA RTX 4060 Laptop 8 GB. Server: Strata `strata-q4-lite` **0.1.77**
(`/props` `build_info`), control 0.1.78, port 8080, **1 slot** (`total_slots: 1`),
unchanged by this milestone. Model: OpenUncensored Qwen4-35B-A3B Q4_K_M (abliterated),
weights `/home/ali/qwen4-local/models/strata-prep/trunk40-unc-Q4_K_M.gguf`,
model id `qwen4-35b-a3b-uncensored-q4_k_m`, context 262144, max output 262136.

## P1 — API surface and capability reporting

| Endpoint | Result |
|---|---|
| `GET /v1/models` | 200; the model with `status: loaded`, context 262144, limit output 262136 |
| `GET /health` | 200 `{"status":"ok", ..., "service":"strata"}` |
| `GET /props` | 200, **llama.cpp-compatible**: `default_generation_settings.params` (temperature 1.0, top_p 0.95, top_k 20, n_predict -1), `total_slots: 1`, `model_alias`, full Jinja `chat_template`, `chat_template_caps`, `modalities`, `models_autoload`, `is_sleeping`, `model_path`, `build_info` |
| `GET /v1/props`, `GET /v1/health` | **404** — both live at the server root, not under `/v1` |

`chat_template_caps`: `supports_tools: true`, `supports_tool_calls: true`,
`supports_system_role: true`, `supports_parallel_tool_calls: true`,
`supports_preserve_reasoning: true`.

> Consequence for BoundedCode: an external-server `BaseURL` ending in `/v1` must not
> rely on `BaseURL + "/props"`; capability discovery needs the root path.

## P2 — `thinking_budget_tokens` is honoured (not merely accepted)

Reasoning-heavy prompt ("how many primes are below 40?"), `max_tokens: 2048`:

| Variant | `reasoning_tokens` | `reasoning_content` chars | `finish_reason` | Answer |
|---|---|---|---|---|
| `thinking_budget_tokens: 32` | **49** | 106 | `stop` | complete and correct |
| no budget field | **292** | 389 | `stop` | complete and correct |

The budget truncates reasoning (the engine wraps up and answers; report 10's engine log
names this "thinking budget reached: wrapping up"). With a 32-token budget the observed
reasoning was 49 tokens — the budget bounds, not hard-caps, reasoning.

## P3 — `chat_template_kwargs: {enable_thinking: false}` is honoured

Response carries **no** `reasoning_content`, `reasoning_tokens: 0`, answer correct
("144"). The field arrives inside `chat_template_kwargs`, which BoundedCode's cloud
path strips today (see P10).

## P4 — Sampling: determinism at temperature 0

Two identical requests at `temperature: 0` returned byte-identical content
("Python, Java, C++, JavaScript, Rust"). Deterministic decoding works.

## P5 — Cancellation on client disconnect

A long request (`max_tokens: 3000`, thinking budget 1500 — ~20 s+ of decode) was killed
client-side after 3 s and after 8 s. An immediately following small request completed in
**0.59 s** and **0.75 s** wall — the single slot was free, so generation stopped on
disconnect. (Caveat: the killed stream's bytes were not yet observable at kill time;
the evidence is the freed slot, not a partial stream.)

## P5b — Sampling: `top_k: 1` is honoured, with engine non-determinism

Two identical requests at `top_k: 1, temperature: 1.0` returned the **same first line**
("**Juniper**") but different continuations. `top_k` truncates the candidate set, yet
repeats are not byte-identical — the engine has small non-determinism (expert-cache /
floating-point state). For reproducible checks use temperature 0 (P4).

## P6 — Concurrency at 1 slot

Two identical mid-size requests dispatched simultaneously both completed (`finish: stop`;
`prompt_ms` 28.9 and 206.9, `predicted_ms` 6015 and 4729). No error, no rejection; the
second waits inside the engine. Queueing behaviour feeds M7's scheduler work.

## P7 — Structured output

`response_format: {type: json_schema, ...}` returned schema-conforming JSON
(`{"name":"Blue","hex":"#0000FF"}`). `response_format` works.

## P8 — `max_tokens` exhausted inside thinking

`max_tokens: 24` with a reasoning-heavy prompt: `finish_reason: "length"`, empty
content, all 24 completion tokens reasoning. Callers must treat `length` as
"budget spent", not as an answer.

## P9 — Reasoning round-trip in history

Turn 1 captured `reasoning_content` (60 chars). Turn 2 sent the assistant message back
**with** `reasoning_content` plus `tool_calls`, followed by a tool result: accepted,
correct answer ("25 × 4 = 100"), no error. The Qwen4 chat template reads
`reasoning_content`/`reasoning` from assistant history (template lines 190–193) and
supports `reasoning_effort` (xhigh/high/low/off) and `preserve_thinking`
("with preserve_thinking=false, reasoning survives only on and after the last user
turn"). `cached_tokens` was 0 on the small new prompt — cache validity across
round-trips was not measurable at this size and remains to be measured on real runs.

## P10 — Tolerance and error shapes

- Unknown body field (`totally_unknown_field`): **200**, ignored.
- Unknown model id (`no-such-model`): **200** with a completion — the server serves the
  loaded model regardless of the requested id.
- Malformed JSON body: 400 with OpenAI-style body
  `{"error":{"type":"invalid_request_error","message":"..."}}`.
- `return_progress: true`: accepted (200). Whether it produces progress events was not
  probed.

## Consequences for Milestone 0

1. **Capability discovery** can read `/props` (root path) — Strata reports the same
   `chat_template_caps` shape llama.cpp does, including tool-call support and
   `supports_preserve_reasoning`.
2. **`thinking_budget_tokens`** must be forwarded when the provider honours it
   (compat flag) and stripped when it does not.
3. **`top_k`/`chat_template_kwargs`** reach Strata intact on the local-external path
   (Cloud=false keeps llama.cpp fields) but are stripped on the openai-compatible path
   — a compat flag is needed there.
4. **Reasoning round-trip** is template-native: `reasoning_history: auto` is the right
   policy for Strata, as for llama.cpp.
5. **`finish_reason: length`** inside thinking needs caller handling (retry with a
   larger budget or classify as infrastructure).
6. **Reproducibility**: temperature 0 is deterministic; `top_k: 1` alone is not.
   Record the engine version (0.1.77) in every benchmark's provenance.