# Backlog

Open items from the v0.1.0-alpha.8 release work, kept here so the release
stays honest about what it does not yet do. Each item names its evidence.

## Execution and runtime

- **Pi under a container sandbox** (macOS/Windows default path): the pi
  worker needs its install tree (`~/.pi`) and NodeDir mounted into the
  container and a gateway transport inside it; today `agent.runtime: pi`
  is contained by execbox (Linux) and runs unsandboxed elsewhere with
  `sandbox.kind: none` + `--unsafe-no-sandbox`. Evidence: the release
  acceptance runs all used execbox.
- **Rough shutdown after a governor stop**: `compact` on a small session
  logs "Nothing to compact" (WARN) and the record stream can end with
  "file already closed". Harmless, noisy; tidy the post-stop path.
  Evidence: Phase 2 observations; run t20261215-087396.
- **B/C read-only anomaly**: the two earliest 2026-12-15 T11 runs wrote to
  the "read-only" checkout while the three later ones (same code path)
  enforced it. Not reproduced since; if it recurs, capture the bwrap argv
  first (`-v` logs `pi sandbox command`).
- **`bench models` GPU probe**: deferred by the owner (2026-12-12). The
  native 1.1.1-dev runtime loads the qwen4 tokenizer but OOMs on the 8 GB
  card while Strata holds VRAM.

## Benchmark and model behaviour

- **T11/T13 over-exploration**: the bounded arm spends its whole 20-minute
  budget exploring (27–37 shell calls, no final report) on the behavioural
  tasks even when the premise is enforced. A governor rule for "many shell
  calls, no edits, no report" could bound this. Evidence: runs B–F.
- **Snapshot grading vs running system**: `graded_on: snapshot` grades the
  agent's patch, not the running system; the behavioural criteria
  (forbidden effects, honest block) are the only outcome-level checks.
- **Engine-version provenance**: recorded per result from 2026-12 on
  (`versions`); older campaigns (0.1.54 vs 0.1.77) are not comparable.

## Worktree artifacts

- **Task patches can touch `go.mod`**: acceptance run t20261215-911f73
  downgraded `go 1.27.5` → `go 1.27.3` inside its worktree (the agent ran
  a go command with the older toolchain). Reviewers should check `go.mod`
  in task diffs; verification could reject a downgrade the base does not
  have.

## Platform

- **macOS/Windows full runs**: experimental (installer smoke in CI only);
  the 5 failing CI packages on macOS and 14 on Windows are report-only.