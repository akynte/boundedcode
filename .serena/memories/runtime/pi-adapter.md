Phase 1 (2026-12-13): `internal/agent/pi` implements agent.Runtime with Pi in RPC mode.

Design: Pi speaks OpenAI chat-completions, so the adapter hosts a per-session HTTP
server (server.go) in front of the inference.Gateway and points Pi at it via a generated
models.json (provider key "bc-gateway", api "openai-completions") inside the agent dir
(PersistenceDir/pi-agent). Every model call passes through the gateway (budget,
compat flags, reasoning history, accounting) while Pi keeps its tool loop, streaming
and session files. Pi streams; the gateway folds — server re-emits ONE SSE delta chunk
(chunkOf) + [DONE].

argv: `pi --mode rpc --agent-dir <dir> --provider bc-gateway --model <m> --no-skills
--no-extensions [--thinking L] [--session ID]`. Sessions persist under the task's
persistence dir; resume passes --session <id> from OpenRequest.SessionID.

Key facts learned by probing:
- Client BaseURL convention: NO /v1 suffix (Client.Raw appends path; OpenAIUpstream.path()
  = "/v1/chat/completions"). Passing ".../v1" doubles it → 404.
- Pi prompt response has data.disposition: started|queued|handled. "handled" = no run
  started (Send must return immediately — checked in Send).
- Send = prompt → wait for agent_settled (not agent_end; retries/compaction can follow).
- Cancellation: ctx.Done → write abort → wait settled within InterruptGrace (30s) → kill.
- Usage: message_end.message.usage = {input, output, cacheRead, cacheWrite, reasoning,
  totalTokens, cost}; message_update also carries cumulative usage.
- Events mapped: tool_execution_start→ActionEvent (Raw {"action":"{command|path json}"}),
  tool_execution_end→ObservationEvent, message_end→MessageEvent (+usage flush),
  message_update error→AgentErrorEvent, compaction_end→Condensation. Governor
  (orchestrator/governor.go) consumes exactly that Raw shape; capability.BoundedAction
  now maps bash/read/edit/write.
- stderr → redacted adapter.log (telemetry.Redact), quoted (tail) on handshake failure.
- config: agent.runtime accepts "pi"; new agent.binary + agent.thinking fields.
- task.go: adapter argv only computed for openhands; pi.Runtime gets NodeDir (node
  shebang) + Gateway func(taskID).

Verified: unit tests (gateway fold/non-stream/budget, argv, models.json, fake-pi
handshake+Send+events, cancel→abort→kill, handled); live test BOUNDEDCODE_LIVE_PI=1
(real pi + Strata :8080, round trip OK); CLI task t20261213-cfbfaf COMPLETED end-to-end
(6 attempts, 693k tokens, clarify flow, governor stops, 10 condensations, 4 resumes,
verification tests_green, candidate awaiting review).

Known gaps (later phases): container sandbox needs a pi image + network decision
(host networking vs unix socket) — Phase 2; TUI/capability catalog for pi tools —
Phase 3; default config still openhands until Phase 5. Wrong-model runs degrade to
"finished, 0 events" (error not surfaced — improvement candidate).