#!/usr/bin/env bash
# Runs the README quick start against a local image tag and asserts opensheet turns healthy.
set -euo pipefail

tag="${1:?usage: verify-compose-quickstart.sh <image tag already built as ghcr.io/altalune-id/opensheet:<tag>>}"
root="$(cd "$(dirname -- "$0")/.." && pwd)"
dir="$(mktemp -d -t opensheet-quickstart.XXXXXX)"
cd "$dir"

cleanup() {
    docker compose down -v --remove-orphans >/dev/null 2>&1 || true
    rm -rf "$dir"
}
trap cleanup EXIT

cp "$root/compose.yaml" compose.yaml
cp "$root/compose.env.example" .env
echo "OPENSHEET_HTTP_STATE_SECRET=$(openssl rand -hex 32)" >> .env
echo "OPENSHEET_SECURITY_ENCRYPTION_KEY=$(openssl rand -hex 32)" >> .env
perl -pi -e "s/^OPENSHEET_GENESIS_PASSWORD=\$/OPENSHEET_GENESIS_PASSWORD=quickstart-check/; s/^OPENSHEET_VERSION=.*/OPENSHEET_VERSION=${tag}/" .env

if ! docker compose up -d --pull missing --wait --wait-timeout 180; then
    docker compose ps
    docker compose logs --tail=80
    exit 1
fi
curl -fsS "http://127.0.0.1:5150/healthz"
echo
echo "quick start OK"
