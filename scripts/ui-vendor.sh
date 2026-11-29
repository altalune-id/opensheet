#!/usr/bin/env bash
# Vendors the pinned static assets into internal/web/static/, the build-only daisyUI
# plugins into internal/web/ui/, and compiles app.css.
# The fetched assets are COMMITTED; their sha256 is pinned here AND in
# internal/web/vendor_test.go — bump both together.
# Flags: --css-only (recompile app.css alone), --force (re-download cached assets),
#        --verify (offline: check on-disk assets against the pins, fetch nothing).
# Pinned versions:
#   htmx        v4.0.0  (Sep 2026)
#   easymde     v2.21.0 (MIT; CodeMirror bundled)
#   daisyui     v5.8.2  (daisyui.mjs + daisyui-theme.mjs, build-only, not embedded)
#   fonts       Geist 5.3.0, Geist Mono 5.3.0 (fontsource variable)
#   tailwind    v4 CLI standalone binary (build tool, not embedded, not committed)
set -euo pipefail

CSS_ONLY=0
FORCE=0
VERIFY_ONLY=0
for arg in "$@"; do
	case "$arg" in
		--css-only) CSS_ONLY=1 ;;
		--force) FORCE=1 ;;
		--verify) VERIFY_ONLY=1 ;;
		*) echo "unknown argument: $arg" >&2; exit 2 ;;
	esac
done

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
STATIC="$ROOT/internal/web/static"
UI="$ROOT/internal/web/ui"
mkdir -p "$STATIC" "$UI"

HTMX_VERSION="${HTMX_VERSION:-4.0.0}"
EASYMDE_VERSION="${EASYMDE_VERSION:-2.21.0}"
DAISYUI_VERSION="${DAISYUI_VERSION:-5.8.2}"
TAILWIND_VERSION="${TAILWIND_VERSION:-v4.3.5}"
GEIST_VERSION="${GEIST_VERSION:-5.3.0}"
GEIST_MONO_VERSION="${GEIST_MONO_VERSION:-5.3.0}"

VENDORED=(
	"htmx.min.js	e484d9171a9db30a39c8f16e3d709d4137f3211c659f8e6125816635033d593f	https://unpkg.com/htmx.org@${HTMX_VERSION}/dist/htmx.min.js"
	"hx-csp.min.js	279f659b9ec8658e3d47230cc545b0bb4e3efa4c2d780454d54db104a5257b7d	https://unpkg.com/htmx.org@${HTMX_VERSION}/dist/ext/hx-csp.min.js"
	"easymde.min.js	2c06bddfd0c89176db08ccf9d42e2beaa9b4f1a4ff8fb2ec0bf1bed25ce08e05	https://cdn.jsdelivr.net/npm/easymde@${EASYMDE_VERSION}/dist/easymde.min.js"
	"easymde.min.css	6eee36340432776d682e7372ec4a7eb29be4fdb3ffada32c0bfa5e31a5ef34a2	https://cdn.jsdelivr.net/npm/easymde@${EASYMDE_VERSION}/dist/easymde.min.css"
	"geist-latin-wght-normal.woff2	19f9c92546aa300c312235e3125af1b81394d8db9a4bc4a425cd5b641d2d54e1	https://cdn.jsdelivr.net/npm/@fontsource-variable/geist@${GEIST_VERSION}/files/geist-latin-wght-normal.woff2"
	"geist-latin-ext-wght-normal.woff2	824f485b5d26e2f2da3c2b236132ece1bc8e4e43373452950bb0e40548b4313f	https://cdn.jsdelivr.net/npm/@fontsource-variable/geist@${GEIST_VERSION}/files/geist-latin-ext-wght-normal.woff2"
	"geist-mono-latin-wght-normal.woff2	684ad5b531f81d43c1e8c7038262d5db7cdc1f68006e04d6c7769efa8d33c8cc	https://cdn.jsdelivr.net/npm/@fontsource-variable/geist-mono@${GEIST_MONO_VERSION}/files/geist-mono-latin-wght-normal.woff2"
	"geist-mono-latin-ext-wght-normal.woff2	1a189eb997c3e2ece68373e387afaec9e8617424186c4b1ab3cff7c54ba6223b	https://cdn.jsdelivr.net/npm/@fontsource-variable/geist-mono@${GEIST_MONO_VERSION}/files/geist-mono-latin-ext-wght-normal.woff2"
)

PLUGINS=(
	"daisyui.mjs	fe2365a53ac9e27b61fb47da216353adedd07b48f409d833f405f0be22ff4ee5	https://github.com/saadeghi/daisyui/releases/download/v${DAISYUI_VERSION}/daisyui.mjs"
	"daisyui-theme.mjs	675978cf3ebed8110559f9997b14f26dbb52be1fb7c5854e99e01a70dd45468b	https://github.com/saadeghi/daisyui/releases/download/v${DAISYUI_VERSION}/daisyui-theme.mjs"
)

TW_BIN="$ROOT/bin/tailwindcss"

sha256_of() {
	if command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | cut -d' ' -f1
		return
	fi
	sha256sum "$1" | cut -d' ' -f1
}

ensure() {
	local url="$1" out="$2" want="$3" got tmp
	if [ "$FORCE" -eq 0 ] && [ -f "$out" ]; then
		got="$(sha256_of "$out")"
		if [ "$got" = "$want" ]; then
			echo "  ok $(basename "$out") cached sha256 $got"
			return
		fi
	fi
	echo "  → $url"
	tmp="$(mktemp "${out}.XXXXXX")"
	if ! curl -sSfL "$url" -o "$tmp"; then
		rm -f "$tmp"
		echo "FATAL: $(basename "$out") download failed from $url" >&2
		exit 1
	fi
	got="$(sha256_of "$tmp")"
	if [ "$got" != "$want" ]; then
		rm -f "$tmp"
		echo "FATAL: $(basename "$out") sha256 $got, expected $want" >&2
		echo "The source served different bytes. Re-verify the artifact before committing." >&2
		exit 1
	fi
	mv "$tmp" "$out"
	echo "  ok $(basename "$out") sha256 $got"
}

verify_dir() {
	local dir="$1" entry name want got rc=0
	shift
	for entry in "$@"; do
		IFS=$'\t' read -r name want _ <<<"$entry"
		if [ ! -f "$dir/$name" ]; then
			echo "FATAL: $dir/$name is missing" >&2
			rc=1
			continue
		fi
		got="$(sha256_of "$dir/$name")"
		if [ "$got" != "$want" ]; then
			echo "FATAL: $dir/$name sha256 $got, expected $want" >&2
			rc=1
			continue
		fi
		echo "  ok $name sha256 $got"
	done
	return "$rc"
}

fetch_dir() {
	local dir="$1" entry name want url
	shift
	for entry in "$@"; do
		IFS=$'\t' read -r name want url <<<"$entry"
		echo "==> $name"
		ensure "$url" "$dir/$name" "$want"
	done
}

tailwind_platform() {
	local os arch
	os="$(uname -s | tr '[:upper:]' '[:lower:]')"
	arch="$(uname -m)"
	case "$arch" in
		arm64|aarch64) arch="arm64" ;;
		x86_64|amd64) arch="x64" ;;
	esac
	case "$os" in
		darwin) os="macos" ;;
		linux) os="linux" ;;
		*) echo "unsupported OS: $os" >&2; return 1 ;;
	esac
	printf "%s-%s" "$os" "$arch"
}

# https://github.com/tailwindlabs/tailwindcss/releases/download/v4.3.5/sha256sums.txt
tailwind_sha256() {
	case "$1" in
		macos-arm64) echo "f3f4f5d1727e2b693b8f1c9a1492b5dd87008c86ea286bee1589cb458e6235fc" ;;
		macos-x64)   echo "a63702686a3ed048b3135d84a73be49ea9d47f880c9b20e54b3ef60934ad8cdf" ;;
		linux-arm64) echo "ffcd0d21dbd7c605dc12743ff0c0b47debc963c86b399674084c1c8f2c96ecad" ;;
		linux-x64)   echo "e47695cee3f0d90623a91f3939b08bdee610eb5ad99340adff9d4145b284d6cc" ;;
		*) return 1 ;;
	esac
}

fetch_vendor() {
	local platform tw_want
	fetch_dir "$STATIC" "${VENDORED[@]}"
	fetch_dir "$UI" "${PLUGINS[@]}"

	platform="$(tailwind_platform)"
	if ! tw_want="$(tailwind_sha256 "$platform")"; then
		echo "FATAL: no pinned tailwindcss $TAILWIND_VERSION digest for $platform" >&2
		echo "Add it from the release's sha256sums.txt before building." >&2
		exit 1
	fi
	echo "==> tailwindcss CLI $TAILWIND_VERSION ($platform)"
	mkdir -p "$ROOT/bin"
	ensure "https://github.com/tailwindlabs/tailwindcss/releases/download/${TAILWIND_VERSION}/tailwindcss-${platform}" "$TW_BIN" "$tw_want"
	chmod +x "$TW_BIN"
}

if [ "$VERIFY_ONLY" -eq 1 ]; then
	echo "==> verifying committed assets in $STATIC and $UI"
	rc=0
	verify_dir "$STATIC" "${VENDORED[@]}" || rc=1
	verify_dir "$UI" "${PLUGINS[@]}" || rc=1
	[ "$rc" -eq 0 ] || exit 1
	echo "==> ok — every committed asset matches its pin"
	exit 0
fi

if [ "$CSS_ONLY" -eq 0 ] || [ ! -x "$TW_BIN" ] || [ ! -f "$UI/daisyui.mjs" ] || [ ! -f "$UI/daisyui-theme.mjs" ] ||
	! "$TW_BIN" --help 2>&1 | grep -qF "$TAILWIND_VERSION"; then
	fetch_vendor
fi

"$TW_BIN" -i "$UI/app.tailwind.css" -o "$STATIC/app.css"

echo "==> done — vendored assets in $STATIC"
