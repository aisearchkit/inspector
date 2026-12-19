# Contributing to Inspect

Thanks for considering a contribution. Inspect supports Elasticsearch, OpenSearch and Easysearch; changes should preserve the product-neutral architecture and clearly state which engines and versions were actually verified.

## Before you start

- Search existing issues and pull requests before opening a new one.
- For substantial changes, open an issue first to agree on scope and compatibility expectations.
- Never include credentials, API keys, customer data, private endpoints or unredacted production logs in issues, fixtures or commits.
- Security vulnerabilities must be reported privately as described in [SECURITY.md](SECURITY.md), not in public issues.

## Development environment

- Go 1.27.5 (the module declares Go 1.27.4 and pins toolchain 1.27.5).
- Node.js 22, Corepack and pnpm 10.32.1.
- Use `pnpm install --frozen-lockfile` in `web/`; do not use npm or rewrite the lockfile with another package manager.

Typical commands from the repository root:

```bash
make web
make test
go test ./...
go vet ./...
cd web
pnpm run typecheck
pnpm exec vitest run --config vitest.config.ts --maxWorkers=1
pnpm run check:i18n
pnpm run check:diagnostics-i18n
pnpm run build
pnpm run check:bundle
```

Run the checks relevant to your change; CI is authoritative for the required checks. Add regression tests for bug fixes and behavior changes.

## Architecture and compatibility

- Backend business logic belongs in the appropriate `internal/application`, `internal/domain`, `internal/engines`, `internal/platform` or infrastructure package. Keep domain logic independent of HTTP and persistence implementations.
- Frontend business functionality belongs under `web/src/features/<feature>`; shared behavior belongs in `web/src/shared` or `web/src/components/ui`.
- Use the shared Inspect design system and data-grid/request lifecycle abstractions rather than creating one-off controls or request states.
- Keep Elasticsearch, OpenSearch and Easysearch differences in engine adapters. Do not infer support from a shared API path or a synthetic fixture.
- Distinguish implemented, fixture-tested and live-cluster-verified behavior. Never describe synthetic tests as live compatibility certification.
- Treat API contracts, SQLite migrations, persisted settings and exported offline-analysis formats as compatibility surfaces.
- Do not commit generated frontend bundles unless the change specifically updates the tracked embedded assets as part of the documented release process.

## Code style

- Run `gofmt` on Go changes; keep Go tests deterministic and isolated.
- Use TypeScript types instead of `any` where practical; keep components accessible and keyboard-operable.
- Keep UI text in both `en-US` and `zh-CN` catalogs and run the i18n checks.
- Avoid adding dependencies without explaining why existing platform or shared components are insufficient.
- Keep changes focused. Update docs and `CHANGELOG.md` when user-visible behavior, APIs, configuration or operational requirements change.

## Issues and pull requests

Use the issue forms for reproducible bugs and feature proposals. A good bug report includes Inspect version, engine and version (if relevant), environment, minimal reproduction steps, expected and actual behavior, and sanitized logs.

Pull requests should explain motivation, design, compatibility impact, tests and known limitations. Keep each PR focused and use a descriptive commit subject; the project currently uses Conventional Commit-style prefixes such as `feat:`, `fix:`, `refactor:`, `test:`, `docs:` and `chore:`. Do not claim checks passed unless they were run or CI confirms them.

Maintainers may request changes, narrow scope or defer a contribution to keep the release and compatibility guarantees reliable. Submitting a PR does not imply acceptance or a release commitment.

## License

Inspect is distributed under the [Apache License, Version 2.0](LICENSE). By submitting a contribution, you agree that your contribution is licensed under the same license. You retain the copyright to your contributions; the project does not require copyright assignment. See `NOTICE` for the project attribution notice.
