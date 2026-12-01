# Project Review Fix Status

Started: 16 November 2026.

Repository cleanup, 30 November 2026: [cleanup results and validation](#repository-cleanup-30-november-2026). These changes are unreleased; v1.1.0 remains the published stable baseline.

Download review, 29 November 2026: [confirmed one-minute download cutoff and fix prepared for v1.1.0-rc.2](2026-11-29-download-cutoff.md), including real-time before/after reproduction, private/public resume, 3 GiB Range coverage and preserved stall protection.

Toolchain update, 17 November 2026: Go 1.27.4 is now the minimum supported version and the sole Go version in CI. Tests and vulnerability scans still cover Linux and Windows, including Linux race checks. Earlier dated reports retain the Go 1.26 results recorded during those reviews.

CI policy update, 24 November 2026: Go vulnerability scans and the frontend dependency audit now run only through the separate **Vulnerability checks (optional)** manual workflow. Main CI and release publication retain their tests, lint, build and Compose gates; vulnerability checks are no longer required merge/publication gates. Earlier dated scan results remain historical validation evidence.

Advisory review, 24 November 2026: [GO-2026-6278 assessment](2026-11-24-websocket-mask-advisory.md) explains Gorilla's affected client masking and the application's former server-only usage. The follow-up [migrates command execution to HTTP streaming and removes Gorilla WebSocket](2026-11-24-command-http-streaming.md), including cancellation and real reverse-proxy checks. This migration is included in v1.1.0.

All 28 findings from the [project review](2026-11-16-project-review.md) were accepted as to fix and resolved in the initial remediation. The table and completed-work list below preserve that review's validation snapshot, when the work was local and no remote/release tag had been configured. Later dated updates above supersede those tooling/publication details. See the [completion report](2026-11-16-completion-report.md) for initial results and [releases](../releases.md) for current publication details.

Status values: **To fix**, **In progress**, **Fixed**. A finding is fixed only after its implementation or verified disposition and appropriate checks are recorded.

| Finding | Work                                                              | Status | Evidence                                                                                                                                                                                   |
| ------- | ----------------------------------------------------------------- | ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| SEC01   | Failed upload cleanup can delete existing directories             | Fixed  | Permanent upload integrity tests and existing TUS tests pass on Windows; atomic sibling writes preserve interrupted replacements.                                                          |
| SEC02   | Command WebSocket reads without a size limit before authorization | Fixed  | Authorization precedes upgrade; 16 KiB messages, read/write deadlines, bounded command lifetime/output, and command boundary tests pass.                                                   |
| SEC03   | Content Security Policy does not reach the application HTML       | Fixed  | Outer-router nonce policy, nested-base HTML/static regression and production Chromium login/editor/CSV/image/EPUB/video checks pass with no CSP violations.                                |
| SEC04   | Sessions lack server side revocation                              | Fixed  | Persistent bounded sessions; absolute lifetime, atomic refresh rotation/replay revocation, logout/all and API/CLI password invalidation tested; topology documented in sessions.md.        |
| SEC05   | In scope symlink aliases can bypass path deny rules               | Fixed  | Resolved alias targets and lexical paths both undergo deny rules; read/write/public-share regressions and Linux race suite pass.                                                           |
| SEC06   | Filesystem confinement checks and operations are separate         | Fixed  | Native filesystem operations use os.Root directory handles; concurrent symlink-swap regression, virtual-adapter guard, Windows suite and Linux race suite pass.                            |
| SEC07   | Subtitle conversion has unbounded memory use                      | Fixed  | Subtitle input/output and concurrent conversions are bounded; oversized-input and string-writer limit regressions pass.                                                                    |
| SEC08   | Browser credentials need stronger handling                        | Fixed  | Memory-only access tokens; server-set Secure/HttpOnly path-scoped cookies, explicit loopback opt-in and CSRF checks; production browser reload and logout-all pass.                        |
| SEC09   | Request abuse controls need defined limits                        | Fixed  | Peer throttling, bounded API/auth/work concurrency, metadata/upload caps, streaming idle deadlines, search and CAPTCHA bounds; permanent regressions and Windows suite pass.               |
| FRONT01 | Resolve dependency advisories across the full tree                | Fixed  | Direct upgrades plus tested transitive overrides; full-tree pnpm audit reports zero vulnerabilities (saved final snapshot).                                                                |
| FRONT02 | Separate routine updates from major migrations                    | Fixed  | VueUse 15, Pinia 4, CSV 7, TypeScript 6 and Vitest 5 tested; incompatible TS 7/Video.js 10 disposition documented in frontend-maintenance.md.                                              |
| FRONT03 | Large bundles and old browser data increase asset costs           | Fixed  | Lazy routes/translations/preview tools; main chunk about 209 KB versus 792 KB plus 829 KB translation baseline; modern browser baseline documented.                                        |
| FRONT04 | Ace loads runtime assets from an external CDN                     | Fixed  | Locked Ace modes/themes/workers emitted locally; production editor save/reload works with no external script requests.                                                                     |
| GO01    | Establish a patched and consistent Go toolchain                   | Fixed  | Go 1.27.4 minimum and CI/container compiler aligned in the module and contributor docs; CI tests/scans Linux and Windows.                                                                  |
| GO02    | Update vulnerable compression dependencies                        | Fixed  | Brotli 1.3.0 and compress 1.20.4; Windows tests/vet and govulncheck report no vulnerabilities.                                                                                             |
| GO03    | Other backend updates are available                               | Fixed  | Backend dependency graph updated; full Windows and Linux race suites pass; govulncheck reports no vulnerabilities.                                                                         |
| GO04    | Migrate the direct YAML import to the maintained project          | Fixed  | Direct YAML import uses go.yaml.in/yaml/v3 3.0.6; full tests and vet pass.                                                                                                                 |
| BUG01   | Invalid TUS upload length truncates an existing file              | Fixed  | Permanent upload integrity tests and existing TUS tests pass on Windows; atomic sibling writes preserve interrupted replacements.                                                          |
| BUG02   | Concurrent TUS chunks exceed the declared length                  | Fixed  | Private generation staging, cross-process OS locks, Redis CAS state, expiry/restart cleanup, and two-replica tests; Windows suite and Linux race suite pass.                               |
| BUG03   | Oversized chunk rollback fails on Windows                         | Fixed  | Permanent upload integrity tests and existing TUS tests pass on Windows; atomic sibling writes preserve interrupted replacements.                                                          |
| BUG04   | Editor route navigation can continue after a failed save          | Fixed  | Actual editor setup regression verifies failed save blocks navigation, preserves the buffer, and permits retry; frontend tests pass.                                                       |
| BUG05   | Upload cache backends differ in cleanup and failure behavior      | Fixed  | Private generation staging, cross-process OS locks, Redis CAS state, expiry/restart cleanup, and two-replica tests; Windows suite and Linux race suite pass.                               |
| BUG06   | Long logout timers may survive renewal                            | Fixed  | Cancelable timer follows every scheduled segment; fake-clock renewal tests pass beyond 24 hours.                                                                                           |
| CI01    | Windows failures are invisible to the Linux only test job         | Fixed  | Main CI retains Windows/Linux Go 1.27.4 tests; Linux runs race/POSIX cases. Go vulnerability scans are available in the separate optional workflow.                                        |
| CI02    | Release does not depend on frontend tests                         | Fixed  | Release requires frontend unit/browser checks, backend lint, platform tests, Redis integration, metadata tests and build; optional scans run independently.                                |
| CI03    | Automated dependency security checks are missing                  | Fixed  | Per the 24 November policy, full-tree audit/govulncheck runs in a manual optional workflow. Full-SHA actions, minimal token permissions, pinned tools and weekly Dependabot remain.        |
| OPS01   | Compose defaults need production hardening                        | Fixed  | Digest-pinned local-source build, generated secret files, non-root/read-only/capability limits, private Redis ACLs and persistent volumes; health, TUS, ACL and restart smoke checks pass. |
| OPS02   | New local history has no release metadata                         | Fixed  | Portable untagged build helper emits dev+commit metadata; CI follows main; no remote/tags created; release targets this fork archives rather than inherited upstream registries.           |

## Completed work

1. Protect existing files and serialize uploads, including cleanup and backend failures.
2. Apply bounded request handling, filesystem confinement, and a functional HTML CSP.
3. Implement revocable sessions and secure credential transport.
4. Update frontend/backend dependencies and assets with compatibility checks.
5. Complete editor, CI, deployment, and build metadata fixes.
6. Run the final checks, record before/after results, and write the completion report.

## Repository cleanup (30 November 2026)

The cleanup started from v1.1.0 (`075c7d9a6bbf00ce1b09f36e5ff77b53ceb42348`) and is prepared on `codex/repository-cleanup` for review. It is not part of a published release or production deployment.

| Area | Completed work |
| --- | --- |
| Agent instructions | Replace `.claude` with root `AGENTS.md`; retain project safeguards, pinned tooling and release policy. |
| Dead frontend code | Remove unused cookie/dummy-router stores and Pinia router injection; use Pinia directly. Remove the unused static manifest, empty public placeholder and obsolete Cypress/Nightwatch includes. |
| Frontend dependencies | Replace narrow VueUse and filesize usage with scoped browser-state helpers and shared formatting. Remove Terser and duplicate direct ESLint declarations. Keep required PostCSS/Autoprefixer/KaTeX and align the KaTeX declaration with its supported peer range. |
| Translations | Remove 17 obsolete keys across 33 locales (561 entries), retaining dynamic search/login translations. |
| Go dependencies | Replace `go-homedir`, `samber/lo` and the old semaphore dependency. Preserve all 76 captured flag/environment mappings and image concurrency/memory/cancellation safeguards. |
| Archive downloads | Replace the generic archive package with focused streaming ZIP/TAR writers and required codecs. Keep all nine formats, confinement, safe entry names, metadata and cancellation. Cap reads at captured file sizes when sources grow; propagate truncation and finalization errors. |
| Old docs/tooling | Remove `.versionrc`, superseded overlay probes, historical upstream installation commands and 15 old documentation/branding image assets. Keep review history, permanent regression tests, licenses, attribution and active CLI-doc generation. Update the conduct contact to this fork's maintainers. |
| Local generated files | Remove 1,396,274,012 bytes (1.30 GiB) of downloaded release archives/extracted executables under `build/releases`; retain verification manifests, logs and scripts. Move an old generated Go probe under ignored `build/testdata` so package discovery does not include it. No served files, databases, configuration volumes or bootstrap secrets are removed. |

Measurements: Go module declarations drop **71 → 55**, Windows runtime modules **67 → 51**, and npm lockfile package entries **430 → 420**. The Windows executable drops **48,165,376 → 45,984,768 bytes** (2.08 MiB), and the Linux amd64 executable **47,419,552 → 45,277,344 bytes** (2.04 MiB). Docker-reported image size drops **82,388,443 → 79,378,657 bytes** (2.87 MiB). The candidate uses the same pinned runtime base and release-style SBOM/provenance; Docker CLI image size is a local storage metric, not a registry transfer size. No dependency versions outside the existing locked set were upgraded.

Validation passed: full Windows Go tests, vet and backend lint (zero issues); full Linux race tests; frontend lint, 75 unit tests, production type/build checks and all 11 browser scenarios; app-only and Redis Compose smoke tests; ten release/bootstrap-policy tests. Backend/container checks were repeated successfully after adding final growth/truncation archive regressions. The final module graph is tidy and diff whitespace checks pass. Checks use disposable fixtures. Runtime images retain SBOM/provenance metadata. Ignored detailed evidence is under `build/cleanup-*`.

Coverage deliberately retained: all nine archive formats, all Ace modes/themes/workers, all 33 locales and all 21 release archives. Reducing editor or platform support needs a separate support decision. Active optional features, CLI documentation generation, password-denylist/image regression fixtures, translation-service metadata and dated review evidence remain. Vulnerability scans retain their optional manual workflow policy; no new zero-advisory claim is made by this cleanup.
