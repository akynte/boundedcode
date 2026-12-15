# Task ledger — architecture evolution mission

Keep this file current and short: it is injected on the first turn of every
session, and only the first 12,000 characters are injected. Move finished
work to `.pi/ledger/archive/` instead of letting it accumulate here.

History (M0, M1, Phases 1–5, the fixes and their evidence):
`.pi/ledger/archive/TASK-full-20261215-164648.md` (verbatim copy of the
ledger before consolidation, 47,083 chars; also in git at commit 9932c1d).
Read the matching section there before reopening any finished item.

## Objective

Owner directive (2026-12-13, delivery): finish BoundedCode as a reliable,
practical, usable release. Phases: 1 pi RPC adapter, 2 sandbox containment,
3 TUI + capability catalog, 4 evaluation rerun, 5 docs + ADRs, 6 release
polish. Standing directive: verification-driven, runtime-agnostic control
plane; evidence before decisions.

**Status (2026-12-15):** Phases 1–6 done. Release **v0.1.0-alpha.8**
prepared, tagged locally, **not pushed**: owner approval pending for the
tag push and the GitHub release. `main` is 11 commits ahead of
`origin/main`.

## Decisions (owner)

- **D1 (2026-12-12):** Strata support through compat flags inside the
  openai-compatible provider + external-server mode; explicit,
  capability-driven, default-off; no dedicated Strata provider and no
  scattered Strata conditionals.
- **D2 (2026-12-12):** roadmap in `docs/development/implementation-roadmap.md`
  ("Architecture evolution roadmap"). Pin the Pi version in the adapter;
  never switch Pi versions silently.
- **D3:** native worker = extraction of the `internal/direct` loop into an
  `agent.Runtime` (reuse, not rewrite), same containment/verification rules.
- **D4 → superseded 2026-12-13/15:** Pi is the provisional primary runtime;
  since commit 0e1ff8d it is the **Linux default** (`agent.runtime: pi`,
  `sandbox.kind: execbox`); OpenHands + Docker stay default and fallback
  elsewhere. ADR-0014.
- **Containment (2026-12-13):** execbox/Bubblewrap is the default Linux
  containment for the pi worker; fail closed when the box is not strong.
- **Block on ambiguity is a feature:** the bounded arm blocking on
  `SPEC_AMBIGUOUS` is correct; no check softening, no harness clarification.
- **Verify applies the hidden patch too** (`RunOptions.ApplyHidden`).
- **Code default model** is `qwen4-35b-a3b-uncensored` (what Strata serves);
  qwen3.6 stays an explicit `-m` choice. Always pass `-m` to bench runs.
- **Deferred by the owner:** `bench models` GPU probe; runtime upgrade.

## Done (summary; details in the archive)

- M0 Qwen4/Strata compat (ADR-0013, probe artifact
  `docs/benchmarks/strata-probe-2026-12.md`) — accepted.
- M1 harness-neutral benchmark, Stages 1+2
  (`benchmarks/harness-2026-12/analysis.md`, `FINDINGS.md`).
- Phase 1 pi adapter (`internal/agent/pi/`), Phase 2 execbox containment,
  Phase 3 PiTools capability catalog + TUI, Phase 4 rerun
  (`docs/benchmarks/harness-2026-12-release.md`: pi 47.8% / direct 47.8% /
  bounded 30.4%), Phase 5 docs (ADR-0014 and related pages).
- 2026-12-14: no-progress timeout root-caused and fixed (Fix A per-turn
  thinking budget, Fix B reasoning-token governor check, Fix C block on
  repeated identical failure); per-task uv venv environments.
- 2026-12-15 release wave: Linux default switched to pi + execbox; two
  release-blocking defects fixed (fd0467a: pi worker stderr not wired;
  venv interpreter symlink mount broke bwrap); Go 1.27.5 (govulncheck
  clean); all 10 acceptance workflows exercised; CHANGELOG,
  `docs/releases/v0.1.0-alpha.8.md`, `docs/development/backlog.md`,
  status.md; `make dist` (6 binaries, 6 SBOMs, licenses, SHA256SUMS
  verified); project `AGENTS.md` (810c6a2).

## Files changed

See `git log origin/main..HEAD` (11 commits). Key areas of the release
wave: `internal/config` (Linux defaults), `internal/agent/pi`,
`internal/sandbox` / `internal/execbox` (mounts), `internal/benchmark`
(venv), `configs/models/qwen4-35b-a3b-uncensored.yaml`, docs listed above.

## Commits / branches

- `main` HEAD 810c6a2; release commit range ends at 9932c1d.
- Tag `v0.1.0-alpha.8` — local only.
- Not pushed: commits, tag, GitHub release (owner approval required).

## Tests run (latest)

- `make check` green on the release commit (fmt, vet, test, race, lint
  0 issues, licenses); `doctor` all green incl. agent-runtime and
  execbox-containment checks.
- Release binary `--version` = v0.1.0-alpha.8; dist checksums verified.
- Live acceptance (pi + execbox, qwen4/Strata): t20261215-911f73
  tests_green; t20261215-ef41fc clarify → resume → tests_green;
  t20261215-c3a122 new project from spec tests_green (6 attempts, 2h25m);
  c3-go-workspace-refactor success (all six modules green); T11 read-only
  enforced (EROFS) on runs D/E/F; cancel, SIGKILL recovery, TUI pty smoke.

## Risks / known failures

Tracked in `docs/development/backlog.md`: pi under a container sandbox
(macOS/Windows), rough shutdown after a governor stop, T11 runs B/C wrote
despite read-only (unreproduced), T11/T13 over-exploration timeouts,
snapshot grading, engine-version provenance, task patches touching
`go.mod`, `bench models` GPU probe, macOS/Windows full runs.

Not yet in the backlog (from the archive; confirm before acting):
- **Targeted verify runs the BASE test** (verification.yaml python-test
  stage), which fails after a correct fix → Z2 escalation → `blocked`
  despite the hidden check `verified 1/1` (django-10914, todo #17).
- **Pure additions end UNVERIFIED at review:** the base-commit-compatible
  test layer cannot build a test against base for new code.
- **TestCLIAndSession** fails while a codebase-memory-mcp daemon with a
  different cache dir is running (environment, not code).
- Strata engine version drift (0.1.54 vs 0.1.77) — record it in bench
  provenance.

## Next steps

- [ ] Owner decision: push `main` + tag `v0.1.0-alpha.8` and publish the
      GitHub release (do not push without explicit approval).
- [ ] Owner decision: which backlog / open item comes next. Do not start
      new milestone work without a directive.

## Working discipline

- One step at a time: inspect → smallest change → tests → run → review
  diff → ledger.
- "Accepts the field" ≠ "honours it": verify observable effects.
- Preserve pre-existing uncommitted changes; no commit/push/deploy without
  approval. Report passed / failed / could-not-run separately.
