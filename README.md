# Datilo

Datilo is an early-stage, self-hosted private file cloud. It combines a Go server, React + TypeScript UI built with official shadcn/ui components, SQLite metadata, and ordinary files on a separate persistent Docker volume.

## Security first

Only the first-run setup flow has a narrowly limited HTTP exception. It can configure an optional connector and create one administrator, then closes permanently. Passwords and a Cloudflare Tunnel token are unencrypted over HTTP, so use an isolated trusted LAN. Login, files, settings, and connector changes after setup require trusted HTTPS. Choose one of:

- A browser-trusted LAN certificate with the [TLS Compose overlay](docs/install.md#option-a-trusted-certificate-for-lan-access).
- A Tailscale Serve HTTPS address.
- A Cloudflare Tunnel hostname served through Cloudflare HTTPS.

See the [installation guide](docs/install.md) for each setup path. Remote connectors are optional and start only with the `remote-access` Compose profile.

## Current capabilities

- Administrator bootstrap over HTTPS, Argon2id password hashing, login, revocable server-side sessions, CSRF and same-origin checks, throttling, and security headers.
- Per-user file namespaces with folder creation, upload/download, rename, and trash/restore.
- Tailscale userspace sidecar with browser login and HTTPS Serve, plus a Cloudflare Tunnel supervisor that reads a protected token file.
- Separate persistent volumes for application state, user files, and connector state; read-only non-root application container.
- English and Polish UI, with light/dark/system appearance.

This remains a development build. Mount identity validation, durable filesystem/database reconciliation, coordinated backups, password recovery, and full admin policy still need work. CI, container-release and Pages workflows are configured but need their first successful hosted runs. Review [known gaps](docs/implementation-status.md) before relying on it.

## Start

Install the newest beta build with Docker Compose:

```sh
curl -fsSL https://wmatewski.github.io/datilo/install.sh | sh -s -- --channel=beta
```

The installer starts Datilo with the Tailscale and Cloudflare connectors and prints a local setup URL. After the first administrator is created, all browser access requires HTTPS. To install the newest stable release, use `--channel=stable`.

For a source checkout and trusted LAN certificate:

```sh
git clone https://github.com/wmatewski/datilo.git
cd datilo
cp .env.example .env
# Set certificate paths in .env.
docker compose -f compose.yaml -f compose.dev.yaml -f compose.tls.yaml up --build -d
```

## Project website and documentation

- [Datilo website](https://wmatewski.github.io/datilo/)
- [Quick-start and full installation guide](https://wmatewski.github.io/datilo/#/docs/quick-start)
- [HTTPS and security guide](https://wmatewski.github.io/datilo/#/docs/security)
- [Tailscale setup](https://wmatewski.github.io/datilo/#/docs/tailscale)
- [Cloudflare Tunnel setup](https://wmatewski.github.io/datilo/#/docs/cloudflare)
- [All project documentation](docs/)

## Project documents

- [MVP architecture](docs/architecture.md)
- [Implementation roadmap](docs/implementation-plan.md)
- [Current implementation status](docs/implementation-status.md)
- [Installation and limitations](docs/install.md)
- [Security reporting guidance](SECURITY.md)

The public GitHub repository is [wmatewski/datilo](https://github.com/wmatewski/datilo). Datilo is licensed under [GNU AGPL v3.0 or later](LICENSE).
