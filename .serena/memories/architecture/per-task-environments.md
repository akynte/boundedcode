BoundedCode per-task environments (M0 follow-on, 2026-12-14): benchmark tasks can declare
`environment: {python: "3.11", deps: [...], setup: [...]}` (TaskSpec.Environment,
internal/benchmark/tasks.go). Provisioning (internal/benchmark/venv.go):
- `provisionVenv` runs `uv venv --python <ver> <repo>/.venv`, then
  `uv pip install --python <venv>/bin/python <deps>`, then setup commands with the
  venv's bin on PATH + VIRTUAL_ENV set (venvEnv). uv manages interpreters.
- `provisionRepos` creates the venv in EACH materialized repo; wired into all three
  runners (SuiteRunner/DirectRunner/PiRunner) right after `materialize`.

THREE paths run python3 and all need the venv on PATH:
1. Agent (internal/agent/pi/runtime.go): prepend `<dm.Target>/bin` for each
   DependencyMount whose Base == ".venv" to the child PATH.
2. Acceptance check (checkSpec, tasks.go): `env["PATH"] = <dir>/.venv/bin + hostPATH`
   when spec.Environment.Python != ""; withDependencies mounts the venv at <dir>/.venv.
3. Verification (internal/verify/verify.go specIn): see the Isolated() bug below.

KEY ARCHITECTURE GOTCHA #1 — execbox does NOT forward sandbox.Spec.Mounts by default
(derived visibility from project root + git). FIXED (2026-12-14): execbox.Spec gained
`Mounts []Mount`; sandbox.Execbox.Command forwards s.Mounts → es.Mounts; bwrap wrap
applies them as --ro-bind/--bind AFTER the derived-visibility binds (explicit wins).
None.Command + execbox.environment() use mergeEnv (a key in s.Env REPLACES the host's).

KEY ARCHITECTURE GOTCHA #2 — `Execbox.Isolated()` returns `e.Box != nil &&
Level==Strong`. The verify/bench Engines construct `Execbox{AllowHosts, Registries}`
with **Box == nil**, so Isolated() == false — yet `Command` builds a box per task and
sandboxes with bwrap anyway. Consequence: the `if Isolated()`-gated DependencyMounts
in specIn was SKIPPED for verify, so the venv (in t.Source, under hidden home) was never
mounted into the sandbox → python3 fell back to /usr/bin/python3 (host 3.14). FIX: in
specIn, add the venv mount gated on `IsVenv(t.Source/.venv)` (NOT Isolated()), and put
BOTH `<worktree>/.venv/bin` (sandbox-visible) and `<source>/.venv/bin` (host) on PATH so
python3/pip resolve into the venv whichever way the command runs. (Don't un-gate the
whole DependencyMounts — sandbox.None tests then hit "unsafe dependency mount target".)

Django SWE-bench task (swe-django-10914): needs python 3.11 (cgi removed in 3.13; host
is 3.14) + deps pytz,sqlparse. The agent (Qwen4/Strata via pi runtime) produced the
correct fix (`FILE_UPLOAD_PERMISSIONS = None → 0o644` in global_settings.py); run 15 =
**verified 1/1**. Two environment notes found while debugging:
- test_parsing_errors fails on ALL pythons 3.8–3.14: html.parser `endtagopen = </[a-zA-Z]`
  makes `</ div>` (space) a parse_bogus_comment, so the expected "Unexpected end tag" never
  fires. Environment-version failure, not the task.
- test_skip_if/unless_db_feature fail (ValueError: databases allowlist). Also version-y.
- DESIGN TENSION: the targeted verify (verification.yaml python-test stage) runs the BASE
  test (assertIsNone), which FAILS after the agent's fix (420 is not None) → Z2 escalation
  → status=blocked despite verified 1/1. Resolution pending: verify should run the
  patched/FAIL_TO_PASS test or a smoke check.