#!/usr/bin/env bash
# Runs `opensheet mcp` over stdio on ephemeral SQLite and asserts stdout carries only JSON-RPC.
set -uo pipefail

cd "$(dirname -- "$0")/.."

for tool in go jq python3; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        echo "verify-mcp-stdio-smoke: ${tool} is required but not on PATH" >&2
        exit 1
    fi
done

tmpdir=$(mktemp -d -t opensheet-mcp-stdio-smoke.XXXXXX)
trap 'rm -rf "$tmpdir"' EXIT

BIN="${tmpdir}/opensheet"
if ! go build -o "$BIN" ./cmd/opensheet; then
    echo "go build ./cmd/opensheet failed" >&2
    exit 1
fi

stdout="${tmpdir}/stdout.jsonl"
stderr="${tmpdir}/stderr.log"

fail() {
    for f in "$stderr" "$stdout"; do
        if [ -s "$f" ]; then
            echo "--- ${f##*/} ---" >&2
            cat "$f" >&2
        fi
    done
    echo "verify-mcp-stdio-smoke: $*" >&2
    exit 1
}

export OPENSHEET_MODE=selfhosted
export OPENSHEET_DB_DRIVER=sqlite
export OPENSHEET_DB_DSN="${tmpdir}/opensheet.db"
export OPENSHEET_DB_AUTO_MIGRATE=true
export OPENSHEET_HTTP_ADDR="127.0.0.1:0"
export OPENSHEET_SESSION_PATH="${tmpdir}/session.json"
export OPENSHEET_MAIL_DRIVER=console
export OPENSHEET_MAIL_FROM="no-reply@opensheet.local"
export OPENSHEET_SECURITY_ENCRYPTION_KEY="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
export OPENSHEET_MCP_ENABLED=false

if ! "$BIN" init --email admin@opensheet.local --org-slug smoke-org --org-name "Smoke Org" \
    --project-slug smoke >"${tmpdir}/init.log" 2>&1; then
    cat "${tmpdir}/init.log" >&2
    fail "opensheet init failed"
fi

python3 -I - "$BIN" "$stdout" "$stderr" <<'PY' || fail "the stdio session did not complete"
import json, select, subprocess, sys

binary, out_path, err_path = sys.argv[1:4]
messages = [
    {"jsonrpc": "2.0", "id": 1, "method": "initialize",
     "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "smoke", "version": "0"}}},
    {"jsonrpc": "2.0", "method": "notifications/initialized"},
    {"jsonrpc": "2.0", "id": 2, "method": "tools/list"},
    {"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": {"name": "project_list", "arguments": {}}},
    {"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": {"name": "member_list", "arguments": {}}},
]
with open(out_path, "wb") as out, open(err_path, "wb") as err:
    proc = subprocess.Popen([binary, "mcp"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=err)
    for msg in messages:
        proc.stdin.write((json.dumps(msg) + "\n").encode())
        proc.stdin.flush()
        if "id" not in msg:
            continue
        while True:
            ready, _, _ = select.select([proc.stdout], [], [], 10)
            if not ready:
                sys.exit("no answer to request %d within 10s" % msg["id"])
            line = proc.stdout.readline()
            if not line:
                sys.exit("stdout closed before request %d was answered" % msg["id"])
            out.write(line)
            if json.loads(line).get("id") == msg["id"]:
                break
    proc.stdin.close()
    try:
        code = proc.wait(timeout=10)
    except subprocess.TimeoutExpired:
        proc.kill()
        sys.exit("no clean exit within 10s of stdin EOF")
    out.write(proc.stdout.read())
    if code != 0:
        sys.exit("exit status %d on stdin EOF" % code)
PY

while IFS= read -r line; do
    printf '%s' "$line" | jq -e '.jsonrpc == "2.0"' >/dev/null 2>&1 || fail "a stdout line is not a JSON-RPC message: ${line}"
done <"$stdout"

want='["member_list","project_list"]'
got=$(jq -c 'select(.id == 2) | [.result.tools[].name] | sort' "$stdout")
[ "$got" = "$want" ] || fail "tools/list = ${got}, want ${want}"

for id in 3 4; do
    jq -e "select(.id == ${id}) | .result.isError != true" "$stdout" >/dev/null || fail "request ${id} failed"
done
jq -e 'select(.id == 3) | .result.structuredContent.projects | map(.slug) | index("smoke") != null' "$stdout" >/dev/null \
    || fail "project_list does not return the pinned project"
jq -e 'select(.id == 4) | .result.structuredContent.members | map(.email) | index("admin@opensheet.local") != null' "$stdout" >/dev/null \
    || fail "member_list does not return the admin"

grep -q "mcp: stdio serving as system" "$stderr" || fail "stderr carries no start line"

echo "verify-mcp-stdio-smoke: ok"
