# Implementation status

Updated: 2026-12-11. This file records current code, not the full product target in [implementation-plan.md](implementation-plan.md).

## Implemented

- Go server with an embedded React + TypeScript frontend, SQLite metadata, health endpoint, restrictive response headers, non-root distroless runtime, and separate persistent volumes.
- First administrator setup, including optional Tailscale/Cloudflare setup in the same constrained bootstrap flow, English/Polish UI, Argon2id password hashing, local login, opaque server-side sessions, logout revocation, secure HttpOnly/SameSite cookies, CSRF and same-origin checks, login throttling, and security audit events.
- Trusted HTTPS listener for an operator-provided certificate. Normal pages and API routes require direct TLS or `X-Forwarded-Proto: https` from statically configured connector addresses. Only the first-run setup page, its assets/status, and one-time administrator creation are allowed over HTTP; that exception closes immediately after setup. The internal health check remains available.
- Tailscale userspace Docker sidecar with persistent state, one-time browser login URL from the CLI, HTTPS Serve setup, status, and disconnect operations.
- Cloudflare Tunnel supervisor in a versioned container image. The bootstrap UI can accept a tunnel token over the explicitly limited setup connection; post-setup connector changes require HTTPS. The token is stored with restrictive permissions in a dedicated connector volume, and the CLI accepts it without terminal echo. It is never stored in SQLite or application logs.
- Per-user filesystem namespaces using Go `os.Root`, folder creation, bounded uploads, downloads, rename/move APIs, and trash/restore APIs.
- Responsive file manager, login, first-run setup, user administration, and connection settings composed from official shadcn/ui components.
- Bilingual project website and detailed Polish/English operational documentation. GitHub Actions build and deploy it to GitHub Pages, with browser-detected language/theme and live stable/beta version data.
- `install.sh --channel=beta|stable` selects a published image, downloads the matching Compose file, starts the app and remote-access connectors, and prints the local setup address.
- GitHub Actions workflows publish immutable SHA-pinned beta images after successful main CI and versioned stable images for published non-prerelease releases. Images include SBOM and provenance attestations.
- Read-only application container root, dropped Linux capabilities, `no-new-privileges`, health check, and separate Compose profile for optional connectors.
- Basic contributor and security reporting guidance.

## Remaining work from the implementation plan

- First hosted Pages, CI, and container publication workflow runs; confirm GHCR packages are public after the initial beta image is published.
- Checksums for container releases, branch/tag rules for versioned release tags, and automated dependency-review enforcement.
- Versioned database migrations and compatibility guarantees for upgrade/rollback.
- Confirming data mount identity. Current readiness checks only that the configured path exists and is a directory.
- Reconciliation for filesystem/database operations interrupted between metadata and file changes; durable trash recovery; mount-loss read-only mode; disk usage and storage quotas.
- Coordinated SQLite/file backups and tested restore procedures.
- File search/sort on the server, move UI, password recovery, complete admin auditing controls, and user preference persistence after a browser refresh.
- A resumable post-admin bootstrap session. If the administrator is created before HTTPS is ready, use the documented CLI recovery commands to activate a connector.
- Connector liveness status. Tailscale status reflects the tailnet device state; Cloudflare status currently reflects whether a token is configured, not whether the tunnel is connected.
- Automated unit/integration and security coverage. Builds were checked locally; tests have not been added or run.
- First-run connector service health verification. Setup can request Tailscale login, enable Serve, and store a Cloudflare token; it does not yet verify that the Cloudflare tunnel has connected.

## GitHub repository settings

- The empty public repository exists at `wmatewski/datilo`.
- Private vulnerability reporting, Dependabot alerts/security updates, secret scanning, and secret scanning push protection are enabled.
- `main` ruleset requires pull requests, one approval from someone other than the latest pusher, resolved review threads, passing CI, and prevents deletion/force-push. Repository admins have an always-bypass exception. Only users with repository write access can merge; current access is limited to the owner.
- GitHub Pages is built and deployed by Actions. Verify its first deployment and repository Pages setting after enabling the workflow.
- Beta and stable GHCR image workflows are configured. Verify package visibility and first successful images before advertising channel availability.

## Operational limits

- The first administrator wizard can be used over HTTP on a trusted isolated LAN, but the password is unencrypted in transit. After it closes, use HTTPS only. Start a connector with `docker compose --profile remote-access up -d` and use the CLI setup command, or configure the TLS Compose overlay.
- Cloudflare setup needs an existing remotely managed tunnel and public hostname mapping to `http://datilo:8080`. Datilo does not create DNS routes or Cloudflare Access policies. A Tunnel token and an Access service token are different credentials.
- Forwarded HTTPS is accepted only from `172.30.40.2` and `.3` on the `172.30.40.0/24` Compose network. If changing this network, update both static connector IPs and `DATILO_TRUSTED_PROXY_IPS`; do not trust arbitrary forwarded headers.
- The app container has supplemental group 0 solely to access the Tailscale LocalAPI socket mounted from its sidecar. Keep that socket volume shared only with Datilo and the Tailscale service.
- The data-root check does not prove that the expected persistent mount is attached. Do not treat this build as production-ready for irreplaceable files.
- The health endpoint verifies SQLite responsiveness only; it does not certify storage or connector readiness.
