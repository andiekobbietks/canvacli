# canvacli for Claude Code

`canva` is an agent-first CLI for the Canva Connect API (unofficial, not affiliated with Canva). Copy this file into your project's `CLAUDE.md` so an agent knows how to drive it.

## Rules of thumb

- stdout is always JSON: single results are one object, lists / `search` / `sql` are NDJSON. Progress goes to stderr.
- Run `canva schema --compact` once to learn the commands, args and required flags.
- Prefer the local mirror: `canva sync`, then `canva search` / `canva sql` (no API calls, no rate limits).
- `<design>` / `<template>` arguments accept an id or an exact title (case-insensitive).
- Errors: one JSON line on stderr, `{"error","message","fix","exit_code"}` (plus `suggestions` for ambiguous names and `wait_seconds` for rate limits). Branch on `error` or the exit code: 2 auth (`canva login`), 3 not found / `cache_empty`, 4 network or Canva 5xx, 5 validation or usage, 6 `rate_limited`, 7 `permission_denied`, 1 anything else. Run the `fix` command when there is one.
- `--auto-wait` waits out one 429 (Retry-After, max 60s) and retries; `--quiet` drops progress lines; `--no-cache` resolves names through the API instead of the cache.

## Commands

| Command | Purpose |
|---|---|
| `canva login` / `logout` / `whoami` | OAuth 2.0 PKCE browser login; logout clears token and cache |
| `canva list [--limit 20] [--fields id,title,updated_at\|all]` | Designs (NDJSON) |
| `canva folders` | Folders (NDJSON) |
| `canva pages <design>` | Pages with dimensions/thumbnails (NDJSON) |
| `canva export <design> --format pdf\|png\|jpg\|mp4\|gif [--pages 1,3] [--output f] [--url-only]` | Export; downloads by default |
| `canva templates` / `templates show <template>` | Brand templates / autofill fields (Enterprise only) |
| `canva create --template T --autofill data.json\|- [--title] [--idempotency-key K] [--dry-run]` | Design from brand template (Enterprise only) |
| `canva resize <design> --to doc\|email\|presentation\|whiteboard` | Resized copy (new design) |
| `canva import <file>` | Import a document as a design; images/videos go to asset upload |
| `canva assets upload <file>` | Upload to the asset library |
| `canva comments add <design> "text" [--reply-to <thread>]` / `thread <id>` / `archive` | Comment threads |
| `canva sync` | Mirror account into local SQLite |
| `canva search "<fts5 query>" [--type design\|template\|comment_thread\|comment_reply\|asset]` | Full-text search over the mirror |
| `canva sql "SELECT ..."` / `sql --schema` | Read-only SQL over the mirror |
| `canva schema [--compact\|--full]` | CLI surface as JSON |
| `canva mcp serve` | MCP server over stdio (19 tools: `canva_list`, `canva_export`, `canva_search`, `canva_sql`, ...) |

## Common patterns

- Don't know the design id: `canva search "q3 banner" --type design` (after `canva sync`) or `canva list --limit 100`.
- Need a field the CLI doesn't print: `canva sql "SELECT raw_json FROM designs WHERE id = '...'"`.
- Retrying a create: always pass `--idempotency-key`.
- Auth errors: `canva whoami`; if it fails, a human must run `canva login` (opens a browser).
