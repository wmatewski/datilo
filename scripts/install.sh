#!/bin/sh
set -eu

owner=wmatewski
repository=datilo
api="https://api.github.com/repos/$owner/$repository"
channel=stable

usage() {
  cat <<'EOF'
Datilo installer

Usage:
  install.sh [--channel=stable|beta] [--help]

Options:
  --channel=stable   Install the latest published stable release (default)
  --channel=beta     Install the latest successful build from main
EOF
}

for argument in "$@"; do
  case "$argument" in
    --channel=*) channel=${argument#*=} ;;
    --channel)
      echo "Use --channel=stable or --channel=beta." >&2
      exit 2
      ;;
    --help|-h) usage; exit 0 ;;
    *) echo "Unknown option: $argument" >&2; usage >&2; exit 2 ;;
  esac
done

case "$channel" in
  stable|beta) ;;
  *) echo "Unsupported channel '$channel'. Choose stable or beta." >&2; exit 2 ;;
esac

command -v curl >/dev/null 2>&1 || { echo "curl is required." >&2; exit 1; }
command -v docker >/dev/null 2>&1 || { echo "Docker Engine is required: https://docs.docker.com/engine/install/" >&2; exit 1; }
docker compose version >/dev/null 2>&1 || { echo "Docker Compose v2 is required." >&2; exit 1; }

if [ "$channel" = stable ]; then
  release_json=$(curl -fsSL "$api/releases/latest") || { echo "Could not query the latest stable release." >&2; exit 1; }
  version=$(printf '%s' "$release_json" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
  [ -n "$version" ] || { echo "No stable release has been published yet. Try --channel=beta." >&2; exit 1; }
  ref=$version
  image_tag=$version
else
  runs_json=$(curl -fsSL "$api/actions/workflows/container-beta.yml/runs?branch=main&status=success&per_page=1") || { echo "Could not query the latest successful beta build." >&2; exit 1; }
  version=$(printf '%s' "$runs_json" | sed -n 's/.*"head_sha"[[:space:]]*:[[:space:]]*"\([0-9a-f][0-9a-f]*\)".*/\1/p' | head -n 1)
  [ "${#version}" -eq 40 ] || { echo "No successful beta image has been published yet." >&2; exit 1; }
  ref=main
  image_tag="beta-$version"
fi

install_dir=${DATILO_INSTALL_DIR:-"$PWD/datilo"}
mkdir -p "$install_dir"
http_port=${DATILO_HTTP_PORT:-}
if [ -z "$http_port" ] && [ -f "$install_dir/.env" ]; then
  http_port=$(sed -n 's/^DATILO_HTTP_PORT=//p' "$install_dir/.env" | head -n 1)
fi
http_port=${http_port:-8080}
case "$http_port" in
  ''|*[!0-9]*) echo "DATILO_HTTP_PORT must be a number from 1 to 65535." >&2; exit 2 ;;
esac
if [ "$http_port" -lt 1 ] || [ "$http_port" -gt 65535 ]; then
  echo "DATILO_HTTP_PORT must be a number from 1 to 65535." >&2
  exit 2
fi
compose_url="https://raw.githubusercontent.com/$owner/$repository/$ref/compose.yaml"
curl -fsSL "$compose_url" -o "$install_dir/compose.yaml" || { echo "Could not download the Compose file for $ref." >&2; exit 1; }

if [ -f "$install_dir/.env" ]; then
  awk -v channel="$channel" -v tag="$image_tag" -v port="$http_port" '
    BEGIN { has_channel=0; has_tag=0; has_port=0 }
    /^DATILO_CHANNEL=/ { print "DATILO_CHANNEL=" channel; has_channel=1; next }
    /^DATILO_IMAGE_TAG=/ { print "DATILO_IMAGE_TAG=" tag; has_tag=1; next }
    /^DATILO_HTTP_PORT=/ { print "DATILO_HTTP_PORT=" port; has_port=1; next }
    { print }
    END {
      if (!has_channel) print "DATILO_CHANNEL=" channel
      if (!has_tag) print "DATILO_IMAGE_TAG=" tag
      if (!has_port) print "DATILO_HTTP_PORT=" port
    }
  ' "$install_dir/.env" > "$install_dir/.env.tmp"
  mv "$install_dir/.env.tmp" "$install_dir/.env"
else
  printf 'DATILO_CHANNEL=%s\nDATILO_IMAGE_TAG=%s\nDATILO_HTTP_PORT=%s\n' "$channel" "$image_tag" "$http_port" > "$install_dir/.env"
fi
chmod 600 "$install_dir/.env"

printf 'Downloading Datilo %s (%s)…\n' "$channel" "$image_tag"
cd "$install_dir"
docker compose --profile remote-access pull
docker compose --profile remote-access up -d

lan_ip=$(hostname -I 2>/dev/null | awk '{ print $1 }' || true)
if [ -z "$lan_ip" ] && command -v ipconfig >/dev/null 2>&1; then
  lan_ip=$(ipconfig getifaddr en0 2>/dev/null || true)
fi

printf '\nDatilo is running. Complete the one-time setup in a browser:\n'
printf '  http://localhost:%s\n' "$http_port"
if [ -n "$lan_ip" ]; then
  printf '  http://%s:%s\n' "$lan_ip" "$http_port"
else
  printf '  http://<server-lan-ip>:%s\n' "$http_port"
fi
printf '\nHTTP is allowed only for setup before the first administrator is created. Use a trusted, isolated LAN; the password and connector credentials are unencrypted during setup. After setup, use HTTPS only.\n'
printf 'Install directory: %s\n' "$install_dir"
