# Install Datilo

This is an early development build. Do not expose it to the public internet or use it for irreplaceable files. The first-run setup flow is the only application exception to HTTPS: its page, assets, status, optional Tailscale login initiation, Cloudflare Tunnel token entry, and one-time account creation can run over HTTP on a trusted isolated LAN. The administrator password and any entered tunnel token are unencrypted on that connection. Login, files, private status, and all connector changes after setup require HTTPS. The HTTP setup exception closes as soon as the first admin is created; the container health check remains available.

## Requirements

- Docker Engine with Docker Compose v2.
- A browser-trusted HTTPS address for normal use; first-run setup may instead use an isolated trusted LAN.
- Persistent Docker storage for the database, user files, and connector state.

## One-command Docker installer

The [Datilo installer](https://wmatewski.github.io/datilo/install.sh) supports Linux and macOS with `curl`, Docker Engine, and Docker Compose v2. It downloads the latest matching `compose.yaml`, selects the most recent image from the requested channel, starts Datilo and the optional connector profile, and prints `http://localhost:8080` plus the detected LAN address for setup.

Install the latest successful beta build:

```sh
curl -fsSL https://wmatewski.github.io/datilo/install.sh | sh -s -- --channel=beta
```

Install the latest published stable release:

```sh
curl -fsSL https://wmatewski.github.io/datilo/install.sh | sh -s -- --channel=stable
```

The default installation directory is `./datilo`. Set `DATILO_INSTALL_DIR=/path` to choose another directory, or `DATILO_HTTP_PORT=8081` to choose another LAN port. The installer stores the exact image tag in `.env`, so restarting the server does not silently change versions. Run the installer again to update; it preserves Docker volumes. First setup is HTTP-only on a trusted isolated LAN, then all app use requires HTTPS.

The project website detects the browser language (Polish/English) and color scheme and provides the current beta/stable version and channel-specific install command: [wmatewski.github.io/datilo](https://wmatewski.github.io/datilo/).

## Option A: trusted certificate for LAN access

Create a certificate with the server's IP address or local DNS name in its subject alternative names, and install its issuing CA on the browser device. Place the certificate and key in a protected directory on the Docker host. Then:

```sh
cp .env.example .env
# Edit DATILO_TLS_CERT_FILE and DATILO_TLS_KEY_FILE to the real host paths.
docker compose -f compose.yaml -f compose.dev.yaml -f compose.tls.yaml up --build -d
```

Open `https://<server-lan-name-or-ip>:8443` and create the administrator. The browser must trust the certificate; do not bypass certificate warnings.

## First-run over an isolated LAN

If you do not have a certificate or tunnel ready yet, start the default Compose service and open `http://<server-lan-ip>:8080`. The bootstrap wizard can start Tailscale login, enable Tailscale Serve, store a Cloudflare Tunnel token, and then create the first administrator. The password, Tailscale login link, and Cloudflare token traverse the local network without encryption, so use a trusted, isolated LAN and firewall the port. After the first administrator is created, HTTP setup closes permanently. Use a CLI connector command or the TLS overlay to establish HTTPS before signing in.

## Option B: Tailscale

Start the optional connector profile and the app:

```sh
docker compose -f compose.yaml -f compose.dev.yaml --profile remote-access up --build -d
docker compose -f compose.yaml -f compose.dev.yaml exec datilo /datilo tailscale setup
```

Open the one-time Tailscale login URL printed by the command and approve the device in your tailnet. Then run the command again; it configures Tailscale Serve to proxy to Datilo over HTTPS. Enable HTTPS certificates in Tailscale DNS settings if required by your tailnet, then use the device's `https://…ts.net` address. Create the initial administrator through that HTTPS address.

The Tailscale service uses userspace networking and persistent state. It does not need a reusable auth key, host network mode, `/dev/net/tun`, or host capabilities. The `remote-access` profile also starts an idle Cloudflare supervisor; without a token it does not connect a tunnel.

## Option C: Cloudflare Tunnel

Create a remotely managed Cloudflare Tunnel and configure its public hostname to route to `http://datilo:8080`. Start the connector profile:

```sh
docker compose -f compose.yaml -f compose.dev.yaml --profile remote-access up --build -d
```

For first setup without another HTTPS address, store the token from an interactive host terminal. The token prompt does not echo input:

```sh
docker compose -f compose.yaml -f compose.dev.yaml exec -it datilo /datilo cloudflare setup
```

The running `cloudflared` supervisor detects the protected token file and starts the tunnel. Open the public hostname over HTTPS and create the initial administrator. Alternatively, create the administrator using the limited HTTP LAN setup or through a trusted LAN certificate, establish HTTPS, and then enter the tunnel token under **Connections** in Datilo. That form accepts the token only over HTTPS.

The tunnel token is stored in a separate connector volume, outside the database and user-file volume. Datilo does not create DNS routes, hostname mappings, or Cloudflare Access policies. Configure those in the Cloudflare dashboard. A Tunnel token is not a Cloudflare Access service token.

## Local frontend development

```sh
cd web
npm ci
npm run dev
```

The Vite dev server proxies `/api` to `http://localhost:8080`, but backend app routes still reject plain HTTP. For local work, use the TLS Compose overlay or a local HTTPS reverse proxy from one of the trusted connector addresses. To build the embedded UI, run `npm run build`, then build the Go binary with Go 1.26 or newer.

To preview the bilingual static project website locally, run `npm run dev:site` and open `http://localhost:5174`. Build the static GitHub Pages artifact with `npm run build:site`; it is emitted to `web/site-dist` and deployed automatically after changes reach `main`.

## Persistent data and upgrades

Compose keeps SQLite metadata in `datilo_state`, user files in `datilo_data`, Cloudflare tokens in `datilo_connectors`, and Tailscale identity in `tailscale_state`. The Tailscale socket uses a separate runtime volume. Do not delete these volumes when upgrading. A coordinated backup/restore procedure and production migration compatibility have not been implemented yet.

`docker compose down` keeps named volumes. `docker compose down -v` deletes them and permanently removes local data.
