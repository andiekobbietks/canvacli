<div align="center">

# canvacli

**An agent-first command line for the Canva Connect API.**
List, search, export, import and generate Canva designs from a terminal, an AI coding agent or an MCP client.

[Install](#install) · [Auth setup](#auth-setup) · [Commands](#commands) · [Agent usage](#agent-usage) · [MCP](#mcp-server) · [Architecture](docs/ARCHITECTURE.md)

[![CI](https://github.com/catancs/canvacli/actions/workflows/ci.yml/badge.svg)](https://github.com/catancs/canvacli/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/catancs/canvacli)](https://github.com/catancs/canvacli/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/catancs/canvacli)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

<img src="docs/media/demo.webp" alt="Terminal demo: canva --help, canva schema, canva search, canva sql and the MCP tool list" width="900">

<sub>Recorded offline with <a href="https://github.com/charmbracelet/vhs">vhs</a> against a local cache seeded with fictional designs. No Canva account is involved. Script: <a href="docs/media/demo/">docs/media/demo/</a></sub>

</div>

> [!NOTE]
> canvacli is an unofficial, independent project. It uses Canva's public [Connect API](https://www.canva.dev/docs/connect/) and is not affiliated with, endorsed by or supported by Canva. "Canva" is a trademark of Canva Pty Ltd.

I kept wanting my coding agents to reach into Canva the same way they reach into everything else, through a terminal, and there wasn't really a way to do that: the official Canva CLI is for building Canva apps, not for using Canva. So I wrote this, a small Go binary over the Connect API that answers in JSON -> an agent can find a design, export it or fill a brand template without anyone opening a browser (I still open the browser, mostly out of habit).

Most of the effort went into the dull parts: OAuth with PKCE, refresh tokens that only work once, export jobs you have to poll, and a local SQLite mirror so searching doesn't eat into rate limits. What I still haven't worked out is how much of a design tool you actually want an agent to drive, or whether finding things is already most of the value.

## What it does

- **Reads your account.** `whoami`, `list`, `folders`, `pages`, `templates`, with name-or-id resolution through a local cache.
- **Mirrors it locally.** `sync` walks designs, folders, brand templates and the comments and assets canvacli already knows about into SQLite. `search` runs FTS5 full-text search over the mirror, and `sql` runs read-only SQL against it.
- **Produces things.** `export` (PDF/PNG/JPG/MP4/GIF, optional page selection; downloads the files by default), `create` (brand template plus autofill data), `resize` (to the doc, email, presentation or whiteboard preset; always a new design), `import` (PDF/PPTX/DOCX/Keynote/… as a new design), `assets upload`, and `comments add/thread/archive`.
- **Talks to agents.** Results are always JSON or NDJSON on stdout. `canva schema` prints the whole CLI surface as JSON, and `canva mcp serve` exposes 19 tools over MCP stdio.

## Install

**Homebrew** (macOS, Linux). Installs a binary named `canva`:

```bash
brew install catancs/tap/canvacli
```

**Release binaries** for macOS (arm64, amd64), Linux (amd64, arm64) and Windows (amd64) are on the [releases page](https://github.com/catancs/canvacli/releases). Release builds have the integration's OAuth client credentials embedded, so `canva login` works straight away.

**From source** (Go 1.25+). Source builds have no embedded credentials, so you need your own Canva integration; see [Auth setup](#auth-setup).

```bash
git clone https://github.com/catancs/canvacli && cd canvacli
go build -o canva ./cmd/canvacli

# or, without cloning (the binary is named canvacli; rename it or alias it to canva)
go install github.com/catancs/canvacli/cmd/canvacli@master
```

## Auth setup

`canva login` runs an OAuth 2.0 authorization-code flow with PKCE (S256) and a random `state`. It starts a callback server on the first free port among `127.0.0.1:8765`, `8766` and `8767`, opens your browser at Canva's consent page, exchanges the code for tokens and saves them to `token.json` in the config directory, with mode `0600` on Unix. Refresh is automatic: rotated refresh tokens are written back to disk every time they change, and a `401` triggers one forced refresh and a single replay of the request.

With a **source build**, create your own integration in the [Canva developer portal](https://www.canva.com/developers/integrations/connect-api) first:

1. Add the redirect URLs `http://127.0.0.1:8765/callback`, `http://127.0.0.1:8766/callback` and `http://127.0.0.1:8767/callback`.
2. Enable the scopes that `canva login` requests:
   `design:meta:read design:content:read design:content:write brandtemplate:meta:read brandtemplate:content:read folder:read profile:read comment:read comment:write asset:read asset:write`
3. Export the credentials and log in (see [.env.example](.env.example)):

```bash
export CANVA_CLIENT_ID=...
export CANVA_CLIENT_SECRET=...
./canva login
```

`canva logout` deletes both the token and the local cache.

> Brand templates and autofill (`canva templates`, `canva create`) are only available to Canva Enterprise accounts on Canva's side. The other commands work on any account the integration can access.

## Commands

| Command | What it does | Output |
|---|---|---|
| `canva login` / `logout` | OAuth PKCE login; logout removes the token and the cache | messages on stderr |
| `canva whoami` | Current user (`/users/me` plus profile) | JSON |
| `canva list [--limit 20] [--fields id,title,updated_at\|all]` | Your designs; also refreshes the cache | NDJSON |
| `canva folders` | Folder tree, walked from `root` and `uploads` | NDJSON |
| `canva pages <design> [--limit N]` | Pages of a design with dimensions and thumbnails (Canva preview API) | NDJSON |
| `canva export <design> --format pdf\|png\|jpg\|mp4\|gif [--pages 1,3] [--output f] [--url-only]` | Async export job: polls it, then downloads the files (or prints the URLs, which expire in 24h) | JSON |
| `canva templates` / `templates show <template>` | Brand templates and their autofill fields (Enterprise) | NDJSON / JSON |
| `canva create --template T --autofill data.json\|- [--title] [--idempotency-key K] [--dry-run]` | New design from a brand template; `--dry-run` prints the request instead of sending it | JSON |
| `canva resize <design> --to doc\|email\|presentation\|whiteboard` | Resized copy; the original is unchanged | JSON |
| `canva import <file> [--mime-type] [--id-only] [--list-formats]` | Documents go to `/imports`; images and videos are routed to asset upload | JSON |
| `canva assets upload <file>` | Upload to the asset library; returns the asset id | JSON |
| `canva comments add <design> "text" [--reply-to <thread>]`, `comments thread <id>`, `comments archive` | Comment threads (Connect has no "list threads", so archive covers the threads canvacli has seen) | JSON |
| `canva sync` | Mirrors folders, designs, templates, known assets and known comments into SQLite (a full walk each run) | per-resource lines on stderr, summary JSON on stdout |
| `canva search <fts5 query> [--type design\|template\|comment_thread\|comment_reply\|asset] [--limit 50]` | BM25-ranked FTS5 search over the mirror | NDJSON |
| `canva sql "SELECT …" [--limit 500]` / `sql --schema` | Read-only SQL against the cache | NDJSON |
| `canva schema [--compact\|--full\|--command NAME]` | The CLI surface as JSON, for agent context | JSON |
| `canva mcp serve` | MCP server over stdio | JSON-RPC |

`<design>` and `<template>` accept an id or an exact title (case-insensitive). The cache is checked first, then the API. Ambiguous titles fail and list the matching ids.

## Agent usage

- **stdout is always machine-readable.** Commands that return one thing print a single JSON object; lists, `search` and `sql` print NDJSON, one object per line. Progress and status messages go to stderr. There is no separate human table mode.
- **Discover the surface once.** `canva schema --compact` is a small JSON document listing commands, arguments, required flags and exit codes; `--full` adds flags, types and examples.
- **Search before you hit the API.** After a `canva sync`, `search` and `sql` answer locally, and the `designs.raw_json` column keeps the full API object for fields the CLI doesn't print.
- **Retries are safe for `create`.** Pass `--idempotency-key`; a repeated call with the same key and arguments returns the cached result instead of creating a second design.
- **Errors are JSON too.** A failure prints one JSON line on stderr and nothing else (no usage dump), and the exit code tells you the class:

  ```json
  {"error":"auth_required","message":"run `canva login` first","fix":"canva login","exit_code":2}
  ```

  | Exit | Class | Codes |
  |---|---|---|
  | 0 | success | |
  | 1 | other | anything not listed below |
  | 2 | auth | `auth_required`, `auth_revoked` (also a failed token refresh) |
  | 3 | not found | `not_found`, `design_not_found`, `template_not_found`, `cache_empty`, `comment_thread_not_in_cache` |
  | 4 | network | `network`, `api_unavailable` (Canva 5xx) |
  | 5 | validation | `validation`, `bad_request`, `usage` (unknown flag/command, wrong arg count), `ambiguous_name`, `import_unsupported_format` |
  | 6 | rate limited | `rate_limited`, with `wait_seconds` from `Retry-After` |
  | 7 | permission | `permission_denied`, `scope_insufficient` |

  `fix`, when present, is a literal command from a fixed table (never text from the API). `ambiguous_name` lists the matching ids in `suggestions`. A code Canva returns in its error body takes precedence over the HTTP-status code.

```bash
canva search "launch*" --type design | jq -r .id | head -1 \
  | xargs -I{} canva export {} --format pdf --output launch.pdf
```

<img src="docs/media/search-sql.png" alt="canva search and canva sql returning NDJSON from the local cache" width="720">

### MCP server

```json
{ "mcpServers": { "canva": { "command": "canva", "args": ["mcp", "serve"] } } }
```

<img src="docs/media/mcp-tools.png" alt="The 19 MCP tools listed by canva mcp serve" width="720">

Put this in Claude Desktop's `claude_desktop_config.json` or Cursor's `~/.cursor/mcp.json`. Run `canva login` in a terminal first; the server reads the same token and cache as the CLI and won't start without a token. It exposes 19 tools: `canva_whoami`, `canva_list`, `canva_folders`, `canva_pages`, `canva_export`, `canva_resize`, `canva_import`, `canva_assets_upload`, `canva_create`, `canva_templates_list`, `canva_templates_show`, `canva_comments_add`, `canva_comments_reply`, `canva_comments_thread`, `canva_comments_archive`, `canva_sync`, `canva_search`, `canva_sql` and `canva_schema`. The read-only ones carry `readOnlyHint`. [CLAUDE.md](CLAUDE.md) is a short brief you can copy into an agent's context.

## Configuration

| | |
|---|---|
| Config directory | `os.UserConfigDir()/canvacli`: `~/Library/Application Support/canvacli` (macOS), `$XDG_CONFIG_HOME/canvacli` or `~/.config/canvacli` (Linux), `%AppData%\canvacli` (Windows). Created with mode `0700`. |
| Files | `token.json` (OAuth token, `0600`), `cache.db` (SQLite in WAL mode, pure Go via `modernc.org/sqlite`, no CGo) |
| `CANVA_CLIENT_ID`, `CANVA_CLIENT_SECRET` | Used only when the binary has no embedded credentials (source builds) |
| `CANVACLI_RECORD=1` | Tests only: re-record the HTTP cassettes against live Canva |
| `--debug` | Logs method, URL, status and duration for each HTTP call to stderr; never bodies or headers |
| `--quiet` | Drops progress and status lines on stderr (`sync` per-resource lines, login/logout confirmations, the import-as-asset note). Warnings, the login URL and error envelopes still print |
| `--no-cache` | `<design>` / `<template>` names are resolved through the API instead of the cache (results are still written to the cache). `comments thread` then needs `--design`. Cache-only commands (`search`, `sql`, `comments archive`) and `create --idempotency-key` are unaffected |
| `--auto-wait` | On a 429, waits for `Retry-After` (1 s if absent, at most 60 s) and retries the request once; a second 429 fails with `rate_limited` |
| `--json` | Accepted no-op: output is always JSON/NDJSON, there is no human format |

## Project layout

```text
cmd/canvacli/        main: version info and ldflags-injected client credentials
internal/commands/   one cobra command per file; schema.go holds the agent schema
internal/api/        Connect REST client, error mapping, pagination, async job poller
internal/auth/       PKCE state, loopback callback server, token storage, refresh and 401-replay transport
internal/cache/      SQLite schema, CRUD, FTS5 search, read-only SQL guard, idempotency
internal/resolver/   name-or-id resolution (cache first, then API)
internal/mcp/        MCP stdio server and tool handlers
internal/output/     JSON/NDJSON writers, field projection, error envelope
internal/config/     platform config paths
docs/                ARCHITECTURE.md, demo media and the vhs script
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the request flow, the OAuth sequence, token handling and the testing approach.

## Development

```bash
go vet ./... && go test -race ./...
```

The API tests replay recorded HTTP cassettes (`internal/api/testdata/cassettes`, sanitised to fictional ids), so they run offline; [CONTRIBUTING.md](CONTRIBUTING.md) explains how to re-record them. CI runs the gofmt check, vet, build and tests on every push and pull request. Tagged releases are built by GoReleaser.

## Disclaimer

canvacli is not an official Canva product. It is not affiliated with, sponsored or endorsed by Canva, and it relies only on Canva's publicly documented Connect API. Using it is subject to Canva's terms for the Connect API and to the permissions on your own Canva account. API behaviour, including the preview Pages API and plan-gated endpoints, can change on Canva's side without notice.

## License

[MIT](LICENSE) © 2026 Catalin Niculescu
