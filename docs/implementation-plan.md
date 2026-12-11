# Datilo implementation plan

Status: working plan, updated 2026-12-11. Implementation status is tracked separately in `implementation-status.md`.

## Product decisions carried into implementation

- One Docker Compose deployment, one Go server, React + TypeScript web UI, SQLite metadata, and ordinary files on a separate persistent data mount.
- A narrowly scoped first-run exception allows the administrator setup page, its static assets/status, one-time account creation, and optional Tailscale/Cloudflare setup over a trusted isolated LAN. HTTPS setup is also supported.
- Every other route requires trusted HTTPS from the first request. The HTTP setup exception closes immediately after the first administrator is created; afterwards plain HTTP displays only a non-sensitive secure-connection page, apart from the container health check.
- Remote access choices: Tailscale browser login link or Cloudflare Tunnel token. Connector state and secrets remain outside the file data directory and are never logged. Provide `datilo tailscale setup` and `datilo cloudflare setup` for recovery/administration.
- Two distribution channels: beta builds for every successful push to `main`; stable builds for each published GitHub Release with a version tag. Neither channel auto-updates a running server.
- Public source repository, open-source license, security reporting policy, and a narrow repository-owner bypass for `main` protections.

## Delivery phases

### Phase 0 — Repository and project foundation

The public GitHub repository `wmatewski/datilo` is created and the project license is selected as GNU AGPL-3.0-or-later. Keep `main` as the only long-lived development branch. Add:

- `LICENSE` (GNU AGPL-3.0-or-later, so network users can receive corresponding source for modified versions), `README.md`, `SECURITY.md`, `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, and support guidance.
- `.github/` workflows, Dependabot configuration, issue/PR templates, and documented repository settings.
- Go backend module and executable, React + TypeScript + Vite frontend, Dockerfile, Compose file, example environment file with no secrets, and dev instructions.
- Separate persistent volumes for application state/database, user data, Tailscale state, and Cloudflare secret/config state. Make the LAN port and data mount explicit.

**Exit criteria:** a clean checkout can build and start via the documented Docker command; the container runs unprivileged; restart preserves state; no sample secret is usable; the repository contains license and vulnerability-reporting instructions.

### Phase 1 — HTTPS boundary and first-run setup

Implement the setup state machine before file operations:

1. Detect an uninitialized instance and validate config/data mounts without creating a fallback data directory.
2. Show the polished wizard over HTTPS or the constrained first-run LAN route: admin username, email, password, language, and theme.
3. Keep the bootstrap exception limited to setup routes and static assets; allow only setup-time connector configuration there, never login, files, or private status.
4. Offer Tailscale and Cloudflare setup in the first-run flow and Connections page. If no HTTPS address exists after account creation, use the connector CLI recovery commands.
5. Close the setup exception permanently after the first administrator is created. Serve only a polished secure-connection error on plain HTTP afterwards.

Implement and document the CLI recovery commands. Tailscale setup starts the userspace connector, saves state, and displays its one-time login URL. Cloudflare setup accepts a tunnel token through a masked UI or no-echo terminal prompt, stores it in a restricted secret mount, and starts `cloudflared`. Do not conflate Cloudflare Tunnel tokens with Access service-token credentials.

**Exit criteria:** repeated/restarted setup cannot create a second administrator; only the narrow bootstrap endpoints work over HTTP before account creation; all normal routes require valid HTTPS; after setup HTTP serves only the secure-connection error page.

### Phase 2 — Identity, sessions, and admin controls

- Argon2id password hashing, opaque random server-side sessions, rotation at login, expiry, logout revocation, secure cookie flags, CSRF defenses, login throttling, and security headers.
- Admin user creation, disable/reactivate, role checks, audit events, and safe password-reset/recovery design.
- Store locale/theme and non-secret settings; keep credentials in protected secret files or runtime secret mounts.

**Exit criteria:** authorization is enforced in backend handlers, not only hidden in the UI; sessions and CSRF behavior are covered by automated checks; audit output contains no credentials.

### Phase 3 — Safe storage and file manager

- Confirm data-root mount identity and health before writes. Missing/unexpected storage forces read-only/degraded mode.
- Implement isolated per-user namespaces, safe path resolution, symlink escape rejection, size/type limits, collision-safe uploads, and atomic rename/move/delete flows.
- Build file listing, folders, upload/download, rename/move, trash/restore, search/sort, and disk usage UI.
- Use a reconciliation strategy for operations interrupted between SQLite and filesystem changes.

**Exit criteria:** tests demonstrate user isolation, traversal/symlink rejection, mount-loss write blocking, and recoverable file operations. No operation can write outside the configured data root.

### Phase 4 — Backups, install, and operations

- Ship a pinned-version Compose deployment and a host-side launcher only if it can be audited, report the LAN URL, and avoid unsafe shell piping. Otherwise start with a release bundle plus `docker compose up -d`.
- Document Debian Docker setup, Proxmox Debian VM setup, firewall/TLS choices, disk mounts, permissions, backup, restore, upgrades, and rollback.
- Coordinate SQLite online backup and file snapshot; record matching backup metadata/version. Restore by stopping writes and restoring a consistent pair.
- Add health/readiness endpoints without exposing private data. No telemetry or automatic update checks.

**Exit criteria:** a new install and a restore from a documented backup both succeed on a clean host; upgrades preserve user data and can be rolled back.

### Phase 5 — Release hardening and beta/stable channels

Build the delivery pipeline only after the app has a reproducible build:

**Beta:** every push to `main` starts CI. After required checks pass, build/publish an immutable versioned container such as `ghcr.io/<owner>/datilo:0.1.0-beta.<run-number>` and a commit-SHA tag; update the moving `beta` tag to that digest. Publish checksums, SBOM, and provenance/attestation. A failed check publishes no beta image.

**Stable:** a maintainer publishes a GitHub Release for a matching `vMAJOR.MINOR.PATCH` tag. The stable workflow validates the tag/version, reruns the release checks, builds once, and publishes versioned GHCR image tags and release assets. Update the moving `stable` tag/channel manifest only after the release artifacts are verified. Sign artifacts or publish GitHub artifact attestations and checksums. Users install exact versions or digests; `stable` is a convenience pointer, not an automatic updater.

Never reuse or move a released version tag. Block tag update/deletion through a tag ruleset. Separate beta and stable release notes, and label beta builds as potentially breaking. Users select a channel explicitly in their deployment config.

## Public GitHub repository security configuration

These are server-side GitHub settings and cannot be guaranteed merely by committing workflow YAML. Configure them in repository settings, export/review them where supported, and record a verification checklist in the repo.

### Access and branch/tag rules

- Keep the repository public and grant write/admin access only to named maintainers. Use a dedicated owner account with MFA and recovery methods; use least-privilege GitHub Apps for automation.
- Make `main` the default branch. Branch ruleset: require a pull request, require one maintainer approval for community PRs, require the named CI/security status checks, dismiss stale approvals, require approval of the latest reviewable push, require linear history, block force pushes and deletion.
- Add a bypass entry for the repository owner only, with `Always allow`, so the owner can push straight to `main` or merge their own PR without being blocked by their own review requirement. Do not grant the bypass to all collaborators or GitHub Actions. Keep CI workflows running on bypassed pushes, and only publish beta images after checks succeed. This is an explicit trust exception: bypass can skip branch rules and should be used sparingly; direct pushes and merges remain visible in Git history/audit context.
- If GitHub's personal-repository UI only offers the repository-admin role rather than a single-user actor, ensure the owner is the only admin; do not make collaborators admins. Verify the effective bypass actor and mode in Rulesets before enabling enforcement.
- Add a `v*` tag ruleset: restrict creation to the owner/release maintainers; prohibit updates and deletion. Protect release artifacts and do not let routine CI tokens create releases/tags.
- Permit squash merges for PRs; enforce a clean, linear history. Avoid long-lived release branches unless a supported maintenance policy later requires them.

### Security features and repository files

- Enable dependency graph, Dependabot alerts and security updates, secret scanning and push protection, CodeQL/code scanning, and dependency review for pull requests. Some GitHub features depend on plan/ownership; use available public-repository features and document any unavailable control instead of claiming it is active.
- Add `.github/dependabot.yml` for Go modules, npm/pnpm, GitHub Actions, and Docker; group routine updates conservatively, but keep security updates prompt and reviewed.
- Add `SECURITY.md` with supported versions, private reporting route, response expectations, and coordinated disclosure guidance. Never ask reporters to disclose exploitable details in public issues.
- Add `CODEOWNERS` for security-sensitive code, workflows, release configuration, and Docker files. Require owner review for those paths on community PRs.
- Keep secrets out of the repo and images. Use GitHub Actions OIDC/short-lived credentials where available, minimal workflow `permissions`, no write token on untrusted fork PRs, pin third-party Actions to full commit SHAs, set job timeouts, and avoid `pull_request_target` for workflows that execute contributor code.
- Scan the built image and dependencies, generate an SBOM, attach provenance, and publish checksums/signatures. Use immutable image digests in deployment docs. Do not put user data, runtime secrets, or production credentials in CI.
- Consider enabling immutable GitHub Releases when available for the repository/account. Regardless, protect version tags, retain checksums/signatures, and never replace an existing release artifact silently.

### CI checks required before merge

Required checks should be stable-named and run on every PR and push to `main`:

1. Go formatting, lint, type/build, and unit/integration security tests.
2. Frontend formatting/lint, TypeScript checks, and production build.
3. Compose/Dockerfile validation and container vulnerability scan.
4. CodeQL, dependency review, secret scan, and license/dependency policy check.
5. Reproducible release build and SBOM generation (publishing is gated separately).

Do not mark an optional or flaky workflow as required. Fix CI before changing required-check names; otherwise the ruleset can become impossible to satisfy.

## GitHub repository bootstrap checklist

1. Repository owner/name and license are selected: `wmatewski/datilo`, GNU AGPL-3.0-or-later.
2. Create public repository without generated starter files that would conflict with the local plan.
3. Push the initial reviewed scaffold to `main`; README, license, security policy, and contributor docs are included before inviting contributors.
4. Enable security features and configure Actions to read-only by default.
5. Configure `main` ruleset and owner-only bypass; verify with a test PR, owner push/bypass, and a collaborator permission review.
6. Configure protected `v*` tags and release permissions; test in a disposable repository before the first production release.
7. Add beta pipeline, publish an explicitly marked beta, then add stable release pipeline after beta has been exercised.
8. Review repository access, required checks, secret alerts, and dependency alerts on each release and at least quarterly.

## Deferred until the core is stable

- Public sharing links, desktop sync, MFA, advanced quotas, PostgreSQL, multi-node support, native Debian packages, unattended upgrades, and automatic recovery from arbitrary filesystem corruption.
- Whether to provide Cloudflare Access API integration. Tunnel setup alone accepts a tunnel token; it does not create DNS routes or Access policies.
- Trademark/domain research and long-term release support windows.

## Release risk notes

- Owner bypass intentionally weakens `main` protections. Required checks still gate beta publication, but cannot prevent an owner from placing unreviewed code on `main`.
- A public beta pushed after every main update can expose regressions quickly; keep stable installs pinned and do not auto-upgrade.
- GitHub Actions workflows are privileged supply-chain code. Changes under `.github/workflows`, Docker build definitions, and release scripts need careful review.
- GitHub settings and feature availability can change; verify effective settings in the GitHub UI/API when creating the repo and before first stable release.
