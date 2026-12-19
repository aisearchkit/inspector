# Release Readiness 0.1.0

- Repository: https://github.com/aisearchkit/inspector
- Release tag: `v0.1.0`
- Release date: 2026-12-19
- Release line: first public release in the new repository; legacy development tags are not carried forward.

## Validation

- Go: `go test -race ./...` passed.
- Go static analysis: `go vet ./...` passed.
- Frontend typecheck: passed.
- Localization catalog and diagnostics catalog checks: passed.
- UI quality gate: 19/19 passed.
- Legacy UI dependency check: passed.
- GC and slow-log parser tests: passed.
- Frontend unit tests: 22 files, 92 tests passed.
- Production frontend build: passed; frontend assets are embedded into the Go executable at build time.
- Playwright release acceptance: 12/12 passed.
- GitHub Actions workflow lint (`actionlint`): passed.
- Versioned Go binary build and `scripts/release-smoke.sh`: passed for `0.1.0`.

## Repository migration

- Go module path and active repository links now point to `github.com/aisearchkit/inspector`.
- The new repository starts with one clean root commit and only the `v0.1.0` release tag.
- The original `sdevit/esinspector` repository and its history are not modified.
