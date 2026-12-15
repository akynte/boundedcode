# BoundedCode — agent notes

BoundedCode is a Go control plane that runs a coding agent on a repository
inside a network-less sandbox and reports a change as verified only when a
test the change adds fails on the original code and passes with the change.
Public alpha (see README.md).

## Layout

- `cmd/boundedcode` — the only binary (`make build` → `bin/boundedcode`).
- `internal/` — all Go packages. The package map is in
  `docs/architecture/system-architecture.md` §9; read it instead of
  surveying `internal/` file by file. ADRs: `docs/architecture/adr/`.
- `adapters/openhands` — the reference agent adapter (Python, Dockerfile);
  protocol in ADR-0004.
- `configs/models/` — model profiles (YAML).
- `scripts/` — license, SBOM, smoke and benchmark tooling.

## Data, not code

Exclude these from unrelated searches (grep glob '!benchmarks/**'):

- `benchmarks/` — 1,374 tracked files: reports, fixtures,
  comparative-2026-10, harness-2026-12, scorecards. Fixture projects
  contain tests that fail on purpose (see `pytest.ini`).
- `bench-results/`, `dist/`, `bin/`.

## Commands

- Build: `make build`
- Format check: `make fmt` (gofmt)
- Vet: `go vet ./...`
- Tests: `go test ./...`; race: `make race`
- Lint: `make lint` (golangci-lint v2.14.0; skipped locally if not
  installed)
- Full local gate: `make check` (fmt, vet, test, race, lint, licenses;
  about 6 minutes per CONTRIBUTING.md). `make licenses` rewrites
  `LICENSES/go`.
- Sandbox and security tests against the real image:
  `BC_TEST_DOCKER_IMAGE=boundedcode-openhands:local go test -count=1 ./...`
- CI also runs `go run ./scripts/serenaguard`,
  `go run ./cmd/boundedcode bench catalog --check` and
  `go run ./cmd/boundedcode bench gate --dir benchmarks/scorecards`.

## Rules from CONTRIBUTING.md

- Every commit needs a DCO sign-off (`git commit -s`).
- Changes to `internal/sandbox`, `internal/policy`, git worktree handling,
  `internal/verify`, `internal/compat` or `internal/frontier` need tests
  that try to break them. Never weaken a test or an exclusion to make CI
  green.
- No copied upstream code without a provenance header and a
  THIRD_PARTY_NOTICES.md entry; no GPL, AGPL, SSPL or source-available
  code in the core.
- No model weights, credentials or proprietary source in commits,
  fixtures or test logs.
- Benchmark history is never rewritten or deleted; a new run or method
  gets a new report directory. Numeric claims in docs must link to a raw
  report.
