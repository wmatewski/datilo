# Datilo: MVP architecture

Status: proposal, 2026-12-11. This document describes intended behavior; it is not a claim that those features exist yet.

## Product and MVP

Datilo is a single-server private file store for a home server or small team. The MVP starts through Docker Compose with a short documented command, works on a local network without a vendor account or telemetry, and stores user files as ordinary files under an administrator-selected data root. The first-run administrator wizard can be opened through a narrowly constrained HTTP exception on an isolated LAN or through trusted HTTPS. Every normal application route requires browser-trusted HTTPS. Docker cannot reliably infer every host LAN address from inside a bridged container.

The first usable release includes:

1. A polished first-run setup flow available only until an administrator is created; validate the data mount and create the initial admin with username, email, password, language, and light/dark/system theme preferences.
2. Local username/password login, secure server-side sessions, logout, and one administrator role plus regular users.
3. A responsive web file browser: list, sort, search within the current namespace, create folders, rename, move, upload/download, and delete to a trash area with restore.
4. Per-user data isolation, basic storage usage, upload limits, and an administrator-managed user list.
5. Docker Compose deployment with persistent, separate mounts for configuration/database and user data, documented backup/restore, and an explicit upgrade procedure. Provide copyable LAN connection details in the setup UI and useful startup output.
6. A guided first-run choice for Tailscale or Cloudflare Tunnel, with a way to skip both and configure remote access later. A signed-in administrator can finish connector setup after creating the account. If the browser session is lost first, provide the `datilo tailscale setup` and `datilo cloudflare setup` CLI commands as recovery paths.

MVP excludes public file-sharing links, desktop sync, MFA, quotas beyond basic guardrails, previews beyond safe image/text support, online update checks, clustering, and end-to-end encryption. Add each only after its threat model and recovery behavior are defined. Public sharing and desktop sync are later milestones, not implicit MVP promises. Tailscale and Cloudflare Tunnel are optional network connectors, not required dependencies for local use.

## Stack choice

Use Go for the backend, React + TypeScript + Vite for the browser UI, and SQLite for the single-node MVP. Go produces a small deployable server, has a straightforward standard library and broad operational familiarity; it is a good fit for a single binary and modest memory footprint.

Rust is a strong alternative where fine-grained memory and performance control justify additional implementation and hiring complexity. Its ownership model prevents many memory errors, but does not itself solve authorization, path confinement, or secure file lifecycle. For this product's first release, Go's simpler onboarding and operational model outweigh that advantage. Revisit only if measured performance or a concrete security requirement calls for it.

Use SQLite with foreign keys, transactional migrations, and WAL where appropriate. It keeps installation simple and works well for one server. Consider PostgreSQL when concurrent writes, multiple application instances, or operational requirements exceed a single-node database. Keep file bytes outside the database.

## Architecture

```mermaid
flowchart LR
  B[Browser] -->|HTTPS / same-origin| W[Go HTTP server]
  W --> A[Auth and authorization]
  W --> F[File service]
  W --> D[SQLite metadata]
  F --> R[Configured data root]
  W -. optional .-> TS[Tailscale sidecar]
  W -. optional .-> CF[cloudflared sidecar]
  C[Admin backup/restore] -. coordinated snapshot .-> D
  C -. preserve .-> R
```

Run the app on a private Docker network with only its web port published to the host. Remote connectors are separate services on that network and proxy to the app's internal service name. They must not mount the user data directory. Prefer a Tailscale userspace sidecar with persistent state and browser-based login, avoiding `/dev/net/tun` and extra host capabilities. Cloudflare Tunnel uses a separate `cloudflared` container and a tunnel token stored as a secret, never in SQLite or logs.

### HTTPS and first-run transport

Only the constrained first-run setup is available over plain HTTP: the setup page, its static assets, setup status, optional Tailscale login initiation, Cloudflare Tunnel token entry, and one-time first-administrator creation. Keep this on an isolated trusted LAN because the setup password and tunnel token are not encrypted in transit. Login, file operations, cookies, and private status always require trusted HTTPS. After the first administrator is created, the exception closes permanently. The only later HTTP endpoint is the container health check; other HTTP requests receive a polished, non-sensitive "Secure connection required" page or error.

After connector activation, validate the request's HTTPS scheme at the trusted edge and reject direct HTTP application requests. Trust forwarded scheme headers only from the statically assigned connector addresses on the private Docker network, never from arbitrary clients. Cloudflare Tunnel encrypts its connector traffic and serves the public hostname through Cloudflare HTTPS. For Tailscale, use a tailnet HTTPS certificate for its `.ts.net` hostname. Local IP access needs its own trusted certificate (for example, an operator-provided certificate/local CA); a public tunnel certificate does not validate an IP URL. Never silently treat a self-signed certificate as browser-trusted.

Begin as a modular monolith. Suggested backend packages: `internal/config`, `internal/httpapi`, `internal/auth`, `internal/users`, `internal/files`, `internal/storage`, `internal/database`, `internal/audit`. The React app is built as static assets served by the same origin to avoid unnecessary CORS complexity. Keep API contracts versioned under `/api/v1` and document with OpenAPI.

## Data model

- `users`: id, normalized unique username, password hash, role, disabled timestamp, created timestamp.
- `sessions`: hashed opaque token, user id, created/expiry timestamps; revoke on logout and password change.
- `nodes`: id, owner user id, normalized relative path, kind, size, modified time, optional content hash. Paths are relative to that user's storage namespace.
- `trash_entries`: id, owner, original relative path, internal trash object key, deletion time, expiry policy.
- `audit_events`: timestamp, actor id, action, target summary, outcome; exclude secrets and file contents.
- `instance_settings`: locale, theme, display name, setup-complete state, and non-secret integration status/configuration.
- `schema_migrations`: applied migration identifiers.

The database and configuration live in a metadata/config volume; files live under a distinct data root such as `/srv/datilo-data`. Avoid storing absolute host paths in user-controlled metadata. Treat the filesystem as authoritative for bytes and reconcile metadata safely after interrupted operations.

## API sketch

All endpoints are same-origin, JSON unless streaming bytes, and prefixed `/api/v1`.

| Method and route | Purpose |
| --- | --- |
| `GET /setup/status` | Report whether first-run setup is required |
| `POST /setup` | Create the first admin after server-side setup and storage checks |
| `POST /auth/login`, `POST /auth/logout`, `GET /auth/session` | Session lifecycle |
| `GET /files?path=` | List a validated directory |
| `POST /files/directories` | Create a directory |
| `POST /files/operations` | Rename/move/delete/restore using typed operations |
| `POST /files/upload?path=` | Stream a bounded upload; resumable protocol deferred |
| `GET /files/content?path=` | Download or safe inline preview |
| `GET /admin/users`, `POST /admin/users`, `PATCH /admin/users/{id}` | Admin user management |
| `GET /admin/status` | Version, storage mount health, and usage summary |
| `GET /admin/remote-access` | Connector status and safe metadata; never return secrets |
| `POST /admin/remote-access/tailscale/login` | Start login and return a short-lived URL/code from the local connector |
| `POST /admin/remote-access/cloudflare-tunnel` | Store or replace a tunnel token in a protected secret file and start connector |
| `DELETE /admin/remote-access/{provider}` | Stop and disconnect an optional connector |

The host-side CLI is available inside the running app container, for example `docker compose exec datilo datilo tailscale setup` or `docker compose exec datilo datilo cloudflare setup`. Tailscale setup starts the connector and prints a short-lived browser login URL; it must not print reusable secret material. Cloudflare setup prompts for the Tunnel token without echoing it and writes it to a restricted secret mount. The web wizard can offer the same operations through masked fields and status polling. Exact command names and container service name are implementation details to lock down with the Compose scaffold.

Validate request shape and lengths at the boundary. Never trust a client-supplied path, owner id, role, MIME type, or destination. Use stable error codes without leaking host paths.

## Security and privacy model

- Run as a dedicated unprivileged OS user; grant write access only to config/database and data directories.
- Resolve operations beneath a configured root using safe filesystem APIs and reject traversal, symlink escapes, reserved internal paths, and invalid names. Avoid check-then-use path handling; use directory-relative operations where supported.
- If the configured data root is absent, not the expected mount, or unwritable, enter read-only/degraded mode and block mutations. Never silently create a replacement directory at the mount path.
- Hash passwords with Argon2id using a maintained implementation and benchmarked parameters. Generate random session tokens, store only their hashes, set `HttpOnly`, `SameSite` and `Secure` cookies when TLS is active, rotate on login, and enforce expiry and logout revocation.
- Protect cookie-authenticated mutations with same-site checks and CSRF tokens; escape rendered content, apply a restrictive Content Security Policy, and use parameterized SQL.
- Bound request bodies, concurrent uploads, login attempts, and operation time; stream large transfers to temporary files on the same filesystem and atomically finalize without overwriting existing files.
- Require trusted HTTPS for every route except the isolated one-time first-run setup. Plain HTTP is blocked after the first administrator is created (except the internal health check). Files are not end-to-end encrypted; at-rest protection is provided only by host/disk encryption if configured.
- No telemetry, analytics, external account, or background network calls. Updates are administrator initiated.
- Remote access is opt-in. Tailscale requires a Tailscale account and creates a node in that tailnet; prefer its browser login flow over asking users to paste reusable auth keys. Keep its state in a dedicated persistent volume. Cloudflare Tunnel requires a Cloudflare account, an existing remotely managed tunnel, and usually a hostname configured there. The wizard can accept the tunnel token but cannot create DNS or Access policies without additional Cloudflare API credentials. Tunnel tokens are bearer credentials: anyone holding one can run that tunnel. Store the token outside the database with restrictive permissions, redact it from logs, and document replacement and revocation.
- A Cloudflare Tunnel token and a Cloudflare Access service token are different credentials. A Tunnel token connects `cloudflared` to a tunnel. An Access service token is a Client ID/Client Secret pair for machine-to-machine requests, not the normal browser login method. Keep UI labels explicit and do not request Access credentials unless a separately scoped feature needs them.
- A Tailscale `.ts.net` name is provided by the user's tailnet and does not require local DNS. Cloudflare Tunnel exposes a hostname configured in Cloudflare, so it requires account/domain setup. Neither replaces the local IP-and-port URL.
- The one-time HTTP setup exception exposes the administrator password and any entered Cloudflare Tunnel token to the local network. Use an isolated trusted LAN or configure a trusted HTTPS address first. No connector credentials are accepted over HTTP after first setup.
- Publish a `SECURITY.md` with private vulnerability reporting contact/process before public releases.

## Install, upgrade, and recovery

Ship one Compose service with pinned image versions, a read-only root filesystem where practical, dropped Linux capabilities, `no-new-privileges`, and explicit persistent mounts. Debian native packaging can follow once the Compose deployment is stable. Proxmox documentation should describe a Debian VM first; an LXC recipe can follow after mount and privilege boundaries are tested.

Backups must coordinate a SQLite consistent backup with the file tree and preserve ownership/permissions. Restore instructions should require stopping writes, restoring metadata and files from the same backup point, checking the data mount, and verifying the restored version before reopening service. Upgrades are explicit: back up, fetch a versioned image/release, run a compatibility-checked schema migration, and retain a rollback path. Schema migrations must never delete user files. Do not implement self-updating behavior in MVP.

## Repository layout

```text
cmd/datilo/              server entrypoint
internal/{auth,config,database,files,httpapi,storage,users,audit}/
web/                     React + TypeScript + Vite client
docs/                    architecture, install, backup, operations
deploy/                  Compose and example environment
migrations/              versioned SQL migrations
```

## Decisions safely deferred

- Final product name, domains, and trademark review.
- Desktop sync implementation and protocol; later use a documented change cursor and conflict-copy policy, with local deletion disabled until explicitly enabled by the user.
- Public links and password/expiry semantics.
- MFA, quotas, antivirus integration, richer previews, and external authentication.
- PostgreSQL migration, multi-node support, and object storage.
- Debian package versus installer script, after Compose operations are proven.
- TLS termination choices and reverse-proxy support details.
- Whether the first release includes a host-side installer that writes Compose and reports the LAN IP, or starts with a short `docker compose` command from a downloaded release bundle. Avoid piping an unreviewable remote script directly into a shell.
- Whether the Tailscale sidecar ships disabled by default or behind a Compose profile; preserve user intent and explain its outbound access.

## Main risks and open decisions

- Filesystem/database atomicity: design recoverable operations and reconciliation before exposing move/delete broadly.
- Mount detection cannot rely only on path existence; define expected filesystem identity or operator-confirmed sentinel before enabling writes.
- SQLite and database backups must be coordinated with file snapshots to avoid mismatched restore points.
- The first administrator password can traverse the local network unencrypted if the operator chooses HTTP setup; document the HTTPS alternative and limit the exception to first-run routes.
- Define retention and storage accounting semantics before quotas and trash expiry.
- Choose supported Go/Node versions, dependency update cadence, and release signing process during scaffold/release work.
