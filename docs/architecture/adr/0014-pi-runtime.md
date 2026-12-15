# ADR-0014: Pi RPC adapter as the provisional primary runtime

Status: accepted (2026-12-13). Amends ADR-0004 (adapter protocol); relates to
ADR-0003 (container sandbox) and ADR-0011 (direct mode).

> **Update (release, v0.1.0-alpha.8):** the contained execution path passed
> the release checks, so Pi is now the **default** runtime on Linux
> (`agent.runtime: pi` + `sandbox.kind: execbox` in the built-in defaults).
> OpenHands remains the default on platforms without an execbox backend and
> remains a fully supported fallback everywhere.

## Context

The runtime seam (ADR-0004) had one implementation: the OpenHands adapter,
driven over JSON-RPC/stdio with an LLM tunnel. The Qwen4 evaluation
(`/home/ali/ai-coding-env/docs/10-qwen4-uncensored-agentic-eval.md`) and the
architecture decision report (`11-boundedcode-architecture-decision.md`) both
ran their agentic arm through the Pi coding agent, and the owner's delivery
directive (2026-12-13) named Pi the **provisional primary runtime**, with
OpenHands kept available until the replacement is operational.

Pi speaks its own RPC protocol (`pi --mode rpc`: NDJSON over stdio, an event
stream of `tool_execution_*`, `message_end`, `compaction_end`, …), resolves
models through a `models.json` provider table, and runs its own agent loop,
condensation and reasoning-budget machinery. Three questions had to be
answered: how the adapter speaks Pi's protocol, where containment comes from
for a Pi worker, and how its model calls reach BoundedCode's inference layer.

## Decision

1. **`agent.runtime: pi` drives `pi --mode rpc`.** The adapter
   (`internal/agent/pi`) maps Pi's event vocabulary onto BoundedCode's
   existing `agent.Event` vocabulary (`tool_execution_*` → Action/Observation
   events, `message_end` → MessageEvent + usage, `compaction_end` →
   Condensation), Send = prompt → wait `agent_settled`, cancel = abort →
   grace → kill, and a `handled` disposition short-circuits Pi's own handling.
   Stderr goes to a redacted `adapter.log`, tailed on failure. The binary is
   resolved from PATH and overridable (`agent.binary`); the adapter was
   evaluated against the Pi release the evaluation used (1.9.1), and contract
   tests + the live smoke record the version in use.
2. **Pi's model calls flow through BoundedCode's inference gateway.** A
   per-run gateway server (`internal/agent/pi/server.go`) serves
   `/v1/models` + `/v1/chat/completions` from the task's `models.json`; Pi
   streams, the gateway folds (SSE deltas as they arrive via
   `Gateway.StreamFor`, final chunk with tool_calls/finish/usage at the end),
   and budget 429s pass through. Every mode therefore keeps one choke point:
   metering, compat flags (ADR-0013), `/props` capabilities, reasoning
   round-trip.
3. **Execbox/Bubblewrap is the default Linux containment for the Pi worker**
   (`sandbox.kind: execbox`), failing closed when the box is not strong
   instead of falling back silently. Docker stays optional (the OpenHands
   adapter needs its image's toolchain); `none` is explicit dev mode. The Pi
   worker's `~/.pi` is bound readable, its PersistenceDir writable, secrets
   masked; the network is the execbox proxy with an explicit allow-list
   (`sandbox.allow_hosts`).
4. **Isolated sandboxes get a Unix-socket gateway the bridge tunnels into the
   netns** (`sandbox.Spec.Tunnels`). The socket lives in a short temp dir, not
   under the task's deep `agentDir`: bind(2) limits `sun_path` to ~107 bytes.
5. **Provider errors surface as task errors.** Pi reports a failed provider
   call in `message_end` (`stopReason:"error"` + `errorMessage`); the adapter
   maps it to `Result.Status "error"` + an `AgentErrorEvent`, so a 404/502
   ends the attempt visibly instead of looking like model silence.

OpenHands is untouched: same config surface, same runtime seam, selectable
with `agent.runtime: openhands`. The switch is a config flip.

## Consequences

- The Pi worker runs contained (bwrap `--unshare-{pid,ipc,uts,net,cgroup}`)
  with live SSE streaming and mid-generation abort; the TUI renders its tool
  calls (the capability catalog gained a Pi tools mapping, `ToolsFor`).
- Two runtime stacks coexist until OpenHands is retired; the seam keeps the
  orchestrator, verification and budgeting runtime-agnostic (owner directive:
  verification-driven, runtime-agnostic control plane).
- Pi's own condensation/reasoning machinery is used as-is (thinking budget
  per model profile); BoundedCode's governor still bounds each attempt
  (`strategy.no_progress_tokens`), and stopped attempts are checkpointed.
- The gateway-server indirection means a Pi bug in streaming shows up as a
  gateway fold, not a Pi protocol detail — one place to test (unit tests:
  SSE fold, non-stream, budget 429, argv, models.json, fake-pi
  handshake/Send/events, cancel→abort→kill, handled disposition,
  provider-error surfacing, streaming deltas).

## Evidence

- Unit tests green (`internal/agent/pi`); full suite + race + vet green.
- Live test (`BOUNDEDCODE_LIVE_PI=1`): real Pi + Strata round trip — session
  opened, write+bash tool calls mapped, usage accounted, final message
  correct, session file persisted.
- Live contained run (task t20261213-1a33f5, qwen4-35b-a3b-uncensored,
  bwrap 0.11.1): Pi streamed deltas live and drove its bash/go tool loop
  inside the sandbox; targeted + full verification passed; task completed
  `tests_green` (candidate → review).
- Live post-fix run (task t20261213-d87f74): socket-path fix verified —
  session, 88 agent events, tool calls, turn completion, targeted verify
  green on attempt 3.
