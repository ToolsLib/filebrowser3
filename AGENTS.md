# File Browser 3 repository guidance

This is ToolsLib/filebrowser3, an independent fork of archived upstream File Browser v2.63.23. These instructions apply throughout the repository.

## Project and tooling

- The application release line is v1.x. The inherited Go module path, `github.com/filebrowser/filebrowser/v2`, remains an internal build identity.
- Backend: Go. Frontend: Vue/TypeScript in `frontend/`, embedded into the Go binary.
- Use Go 1.27.4 and Node 26.13.1, matching CI. Use the integrity-pinned pnpm version in `frontend/package.json`; bootstrap with `npm --prefix frontend run setup:pnpm`, without Corepack.
- Follow `CONTRIBUTING.md` and `docs/frontend-maintenance.md` for build and development details.

## Validation

Run checks appropriate to the change. Documentation-only changes do not require an application rebuild.

- Frontend: run `pnpm lint`, `pnpm test` and `pnpm build` from `frontend/` as appropriate.
- Build the embedded app: run `pnpm build` from `frontend/`, then `go run ./tools/build` from the repository root.
- Browser tests: after rebuilding the embedded app, run `pnpm test:e2e` from `frontend/`. The fixture uses disposable data; avoid port conflicts with a running test instance.
- Backend: `go test ./...`, `go vet ./...` and `golangci-lint run --timeout 5m` (v2.15.0). Retain Linux race coverage for filesystem and upload changes.
- Container changes: test both app-only and optional Redis Compose setups. See `docker/local/smoke-test.mjs` and `docs/deployment.md`.
- Vulnerability scans run separately through the optional manual workflow; they are not main CI or release gates.

## Boundaries to preserve

- Preserve filesystem confinement, alias-aware authorization, session revocation and durable upload staging.
- Keep command execution and external symlinks disabled by default. Do not remove safeguards to improve benchmarks.
- Download budgets are process-local. Redis upload coordination does not provide distributed download limits or replicate accounts/sessions. See `docs/download-limits.md` and `docs/sessions.md`.
- Never commit local bootstrap secrets, databases, private file data, tokens or generated build/test output.
- Keep `LICENSE`, `NOTICE` and upstream attribution.
- Report vulnerabilities privately through this fork's GitHub security reporting channel, not the upstream issue tracker.

## Releases

- Publish only to the ToolsLib/filebrowser3 GitHub repository and Docker Hub `toolslib/filebrowser3`. Follow `docs/releases.md`.
- Release candidates never update stable Docker aliases. Stable aliases move only after required validation succeeds.
- Never retarget published Git tags or exact-version image tags. Preserve existing file, database and configuration volumes during upgrades.
