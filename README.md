<div align="center">

<img src="internal/web/static/opensheet-mark-16.svg" width="72" alt="OpenSheet logo">

# OpenSheet

[![CI](https://github.com/altalune-id/opensheet/actions/workflows/ci.yml/badge.svg)](https://github.com/altalune-id/opensheet/actions/workflows/ci.yml)
[![CodeQL](https://github.com/altalune-id/opensheet/actions/workflows/codeql.yml/badge.svg)](https://github.com/altalune-id/opensheet/actions/workflows/codeql.yml)
[![Release](https://img.shields.io/github/v/release/altalune-id/opensheet?sort=semver)](https://github.com/altalune-id/opensheet/releases/latest)
[![Image](https://img.shields.io/badge/image-ghcr.io%2Faltalune--id%2Fopensheet-2496ED?logo=docker&logoColor=white)](https://github.com/altalune-id/opensheet/pkgs/container/opensheet)
[![Go](https://img.shields.io/github/go-mod/go-version/altalune-id/opensheet)](go.mod)
[![License](https://img.shields.io/github/license/altalune-id/opensheet)](LICENSE)

Publish a Google Sheets tab as a JSON API, with scoped API keys.

[Releases](https://github.com/altalune-id/opensheet/releases) · [Docs](docs/README.md) · [API guide](skills/opensheet-api/SKILL.md)

</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screenshot-dark.png">
  <img alt="OpenSheet project overview: setup checklist and published sheet counts" src="docs/assets/screenshot-light.png">
</picture>

## Features

- **Sheets as an API**: connect a Google account, register a spreadsheet, publish one of its tabs
  under a slug.
- **Reads**: rows as JSON from a cached snapshot, with filters, sorting and paging.
- **Writes**: create, batch create (all or nothing), replace, patch and soft-delete rows, with row
  ETags and idempotency keys.
- **Scoped API keys**: `osk_` keys limited to chosen scopes and sheets. Public sheets are opt-in.
- **Teams**: organizations, projects and members, with project-limited access.
- **Console and API**: a web console, and a Connect-RPC API for the registry.

## Quick start

Needs Docker with Compose v2 and `openssl`.

```bash
mkdir -p opensheet && cd opensheet
curl -fsSLO https://github.com/altalune-id/opensheet/releases/latest/download/compose.yaml
test -e .env || {
  curl -fsSL -o .env https://github.com/altalune-id/opensheet/releases/latest/download/compose.env.example
  echo "OPENSHEET_HTTP_STATE_SECRET=$(openssl rand -hex 32)" >> .env
  echo "OPENSHEET_SECURITY_ENCRYPTION_KEY=$(openssl rand -hex 32)" >> .env
}
```

Open `.env`, set `OPENSHEET_GENESIS_EMAIL` and `OPENSHEET_GENESIS_PASSWORD`, then start it:

```bash
docker compose up -d
```

Open the one-time setup link it prints, and create the admin with the same email and password as
in `.env`:

```bash
docker compose logs opensheet | grep -o 'http[^"]*onboard?token=[^"]*'
```

After that, sign in at <http://localhost:5150>. Keep `.env` safe: the
encryption key in it must never change. OpenSheet listens on localhost only; to reach it from
other machines, put an HTTPS reverse proxy in front and set `OPENSHEET_HTTP_BASE_URL`.

### Connect Google Sheets

One extra step before you can register a spreadsheet: give OpenSheet a Google OAuth client.

1. In Google Cloud, create an OAuth web client with the redirect URI
   `<OPENSHEET_HTTP_BASE_URL>/credentials/google/callback`, for example
   `http://localhost:5150/credentials/google/callback`.
2. Create a browser API key for the Google Picker.
3. In `.env`, set `OPENSHEET_HTTP_BASE_URL`, `OPENSHEET_GOOGLE_OAUTH_CLIENT_ID`,
   `OPENSHEET_GOOGLE_OAUTH_CLIENT_SECRET` and `OPENSHEET_GOOGLE_PICKER_API_KEY`, then run
   `docker compose up -d`.

Without the client, the connect flow stays hidden. The keys:
[OpenSheet config](docs/config/opensheet.md). The flow:
[OpenSheet deployment](docs/deployment/opensheet.md).

### Set up with an AI agent

Paste this into Claude Code, Codex, Cursor or another coding agent:

```text
Set up OpenSheet on this machine with Docker Compose.
Fetch and follow https://github.com/altalune-id/opensheet/releases/latest/download/install-with-ai.md
Ask me before installing software, changing ports or writing files outside ./opensheet.
Generate the secrets locally, never print them, and never overwrite an existing .env.
Finish by showing `docker compose ps`, the health check result and the URL to open.
```

## Use the API

Publish a sheet and mint an API key in the console, then read the sheet:

```bash
curl -H "Authorization: Bearer osk_..." \
  http://localhost:5150/api/v1/orgs/{org}/projects/{project}/sheets/{slug}
```

Routes, write rules, query syntax, paging and caching: [data plane](docs/surfaces/opensheet.md).
For integrators and their agents: [`skills/opensheet-api`](skills/opensheet-api/SKILL.md).

## Use with an AI agent (MCP)

OpenSheet serves its MCP tools two ways: over HTTP with an API key, and over stdio inside the
container. Google connect, publishing a sheet and minting keys stay in the console.

**HTTP.** Set `OPENSHEET_MCP_ENABLED=true` in `.env` and run `docker compose up -d`. In the console,
mint an API key with the scopes the agent needs: `sheets:read` for `project_list`, `members:read`
for `member_list`. An MCP key is an ordinary API key; only its scopes set it apart from a
data-plane key. Put the key in an environment variable, never in a command line: a shell expands
`--header "Authorization: Bearer $KEY"` and the agent stores the literal secret in its config.
Claude Code expands `${VAR}` at runtime in a `.mcp.json` entry:

```json
{
  "mcpServers": {
    "opensheet": {
      "type": "http",
      "url": "http://localhost:5150/mcp",
      "headers": { "Authorization": "Bearer ${OPENSHEET_MCP_KEY}" }
    }
  }
}
```

Without `OPENSHEET_TOKENS_ISSUER`, `/mcp` accepts API keys only. Off localhost, put the HTTPS
reverse proxy in front: a key over plain HTTP is readable on the wire. Behind a proxy,
`OPENSHEET_HTTP_BASE_URL` is required: without it `/mcp` answers 403 to the proxy's host.

**Stdio with Compose.** The agent runs the binary inside the container:

```bash
docker compose exec -T opensheet /opensheet mcp
```

`-T` is required: a TTY corrupts the JSON-RPC stream. Add `--org <slug>` when there are several
orgs, and `--project <slug>` to pin a project. Stdio works with `OPENSHEET_MCP_ENABLED` off and
with no issuer.

**Stdio without Compose.** With the one-container run: `docker exec -i opensheet /opensheet mcp`.
With the binary: `opensheet mcp`, with the same environment `serve` uses.

Stdio acts as the system principal of one org: whoever can run it already holds the database
config. It holds every permission an API key scope can grant in that org, and no console-only one,
so it cannot create projects, manage members or mint keys. Its tools today only read; any write it
makes shows in the audit log as `system` with `actor=stdio`.

Anything the agent runs puts its output into the model's context, including any secret a tool
returns.

## Other ways to run

**Docker, one container (SQLite).** For a quick try. Data lives in the `opensheet-data` volume.

```bash
printf 'OPENSHEET_GENESIS_EMAIL=%s\nOPENSHEET_GENESIS_PASSWORD=%s\nOPENSHEET_HTTP_STATE_SECRET=%s\nOPENSHEET_SECURITY_ENCRYPTION_KEY=%s\n' \
  you@example.com change-me "$(openssl rand -hex 32)" "$(openssl rand -hex 32)" > opensheet.env
docker run -d --name opensheet -p 127.0.0.1:5150:5150 --env-file opensheet.env \
  -v opensheet-data:/home/nonroot ghcr.io/altalune-id/opensheet:latest
```

**Binary.** Download the archive for your OS (Linux or macOS, amd64 or arm64) from
[Releases](https://github.com/altalune-id/opensheet/releases/latest), then:

```bash
tar xzf opensheet_*.tar.gz
export OPENSHEET_GENESIS_EMAIL=you@example.com OPENSHEET_GENESIS_PASSWORD=change-me
export OPENSHEET_HTTP_STATE_SECRET=$(openssl rand -hex 32) OPENSHEET_SECURITY_ENCRYPTION_KEY=$(openssl rand -hex 32)
./opensheet serve
```

Data goes to SQLite at `~/.opensheet/opensheet.db`. Save both secrets: a new encryption key cannot
read data sealed with the old one. To check a download, see
[verify a release](docs/deployment/README.md#verify-a-release).

**From source.** Needs Go (version in [`go.mod`](go.mod)).

```bash
git clone https://github.com/altalune-id/opensheet && cd opensheet
make build && ./bin/opensheet serve
```

## Upgrade

Set `OPENSHEET_VERSION` in `.env` to `latest`, a minor line (`0.1`) or an exact release (`0.1.0`),
then:

```bash
docker compose pull && docker compose up -d
```

Migrations run on start. Back up the `postgres` volume first. Before 1.0, a release may change
config: read the [release notes](https://github.com/altalune-id/opensheet/releases).

## Configuration

Add any setting to `.env`, then run `docker compose up -d` again.

| Setting                    | Keys                                                                                    |
| -------------------------- | --------------------------------------------------------------------------------------- |
| Image tag                  | `OPENSHEET_VERSION`                                                                     |
| Host address and port      | `OPENSHEET_PORT` (default `127.0.0.1:5150`)                                             |
| Public URL                 | `OPENSHEET_HTTP_BASE_URL`                                                               |
| Google Sheets              | `OPENSHEET_GOOGLE_OAUTH_CLIENT_ID`, `_CLIENT_SECRET`, `OPENSHEET_GOOGLE_PICKER_API_KEY` |
| Public sheets              | `OPENSHEET_SHEETS_PUBLIC_ENABLED=true`                                                  |
| Real email                 | `OPENSHEET_MAIL_DRIVER=smtp` and `OPENSHEET_MAIL_SMTP_*`                                |
| Sign-in and invites (OIDC) | `OPENSHEET_OIDC_ISSUER`, `OPENSHEET_OIDC_CLIENT_ID`, `OPENSHEET_OIDC_CLIENT_SECRET`     |

Without OIDC only the first admin signs in, and invites stay off. The compose stack connects to
its own Postgres as superuser with row-level security off, so tenant isolation rests on the app's
checks; a shared instance should use the role setup in
[deployment](docs/deployment/README.md#postgres). Every key, its default and when
it is safe to change: [config](docs/config/README.md) and
[OpenSheet config](docs/config/opensheet.md). Production, Postgres roles and backups:
[deployment](docs/deployment/README.md) and [OpenSheet deployment](docs/deployment/opensheet.md).

## Contributing

Dev setup, tests, layout and releases: [CONTRIBUTING.md](CONTRIBUTING.md). Rules for AI coding
agents: [AGENTS.md](AGENTS.md).

## License

[Apache 2.0](LICENSE)
