# Architecture

canvacli is a single Go binary (`canva`) with two front ends, a cobra CLI and an MCP stdio server. Both sit on the same API client, auth layer and SQLite cache. This document follows the code as of v2.0.0. Where the code and the original intent differ, it says so.

## Packages

```mermaid
flowchart LR
    subgraph Front ends
        CLI["internal/commands<br/>cobra commands"]
        MCP["internal/mcp<br/>MCP stdio server"]
    end
    CLI --> RES["internal/resolver<br/>name or id to id"]
    MCP --> RES
    CLI --> API
    MCP --> API
    RES --> CACHE
    RES --> API
    CLI --> CACHE
    MCP --> CACHE
    CLI --> OUT["internal/output<br/>JSON / NDJSON"]
    API["internal/api<br/>REST client, errors,<br/>pagination, job poller"] --> AUTH["internal/auth<br/>token source, 401 replay"]
    AUTH --> CFG["internal/config<br/>config dir paths"]
    CACHE[("internal/cache<br/>SQLite + FTS5")] --> CFG
    API -->|HTTPS| CANVA["api.canva.com/rest/v1"]
```

| Package | Responsibility |
|---|---|
| `cmd/canvacli` | `main`. Holds `version`, `commit`, `date` and the OAuth client id/secret, all injected with `-ldflags -X` at release time, and hands the credentials to `commands`. |
| `internal/commands` | One file per command. `clientutil.go` builds the authenticated API client and opens the cache; `auth_config.go` picks embedded credentials first, then `CANVA_CLIENT_ID` / `CANVA_CLIENT_SECRET`; `schema.go` holds the hand-written agent schema. |
| `internal/api` | Thin typed client for the Connect REST API: `doJSON` plus `mapHTTPError`, `Paginate[T]` (continuation cursor), `PollJob[T]` (async jobs), offset paging for the Pages API, multipart-free binary uploads for imports and assets, and `DebugTransport`. |
| `internal/auth` | CSRF `state`, the loopback callback server, atomic `0600` token storage, `PersistingSource` (writes rotated tokens back to disk) and `RefreshOn401Transport`. PKCE itself comes from `golang.org/x/oauth2` (`GenerateVerifier`, `S256ChallengeOption`). |
| `internal/cache` | SQLite schema and migrations, CRUD per resource, FTS5 search, the read-only SQL guard, idempotency records and sync state. |
| `internal/resolver` | Turns `<name\|id>` into an id: cache by id, cache by exact title (case-insensitive), then a full API listing. Ambiguous titles return an error listing the candidate ids. |
| `internal/mcp` | Registers 19 tools on `mark3labs/mcp-go` and calls the same `api` / `cache` functions the CLI uses. |
| `internal/output` | `EmitJSON`, `EmitNDJSON`, `--fields` projection, TTY detection, and an error envelope (see [Output contract](#output-contract-for-agents)). |
| `internal/config` | `os.UserConfigDir()/canvacli`, created with mode `0700`; `token.json` and `cache.db` live there. |

## From command to API call

Every API-backed command follows the same path:

1. `loadClient` reads `token.json`. If it's missing, the command fails with `auth_required: run canva login first`.
2. It builds an `oauth2.Config` with the client credentials and Canva's token URL, wraps `ReuseTokenSource` in `auth.PersistingSource`, and stacks the transports: `RefreshOn401Transport` → `oauth2.Transport` → (`AutoWaitTransport` when `--auto-wait` is set) → (`DebugTransport` when `--debug` is set) → `http.DefaultTransport`.
3. `loadCache` opens `cache.db`. Opening runs the idempotent `CREATE … IF NOT EXISTS` schema, so v1 caches upgrade in place.
4. If the command takes a `<design>` or `<template>`, the resolver turns it into an id (cache first, then the API; API only with `--no-cache`).
5. The `api.Client` method sends the request. JSON endpoints go through `doJSON`; non-2xx responses become an `*api.APIError` with a stable `Code`.
6. Results are written to the cache where relevant (`list`, `folders`, `templates`, `sync`, `pages`, comments, assets) and printed with `output.EmitJSON` or `EmitNDJSON`. Any returned error becomes the JSON error envelope on stderr and a mapped exit code (see [Output contract](#output-contract-for-agents)).

The MCP server runs steps 1–5 once at start-up, so it won't start without a token, and each tool handler then reuses that client and cache.

## OAuth 2.0 with PKCE

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant C as canva login
    participant L as Loopback server 127.0.0.1:8765-8767
    participant B as Browser
    participant A as Canva authorize
    participant T as Canva token endpoint
    C->>C: state = 32 random bytes, verifier = oauth2.GenerateVerifier()
    C->>L: bind first free port, serve /callback
    C->>B: open authorize URL (client_id, scopes, state, S256 code_challenge)
    B->>A: user signs in and approves scopes
    A-->>B: redirect to 127.0.0.1 port /callback?code and state
    B->>L: GET /callback
    L->>L: single-shot handler, reject state mismatch or error param
    L-->>C: code
    C->>T: exchange code + code_verifier (client id and secret)
    T-->>C: access token, refresh token, expiry
    C->>C: SaveToken: temp file 0600, then atomic rename to token.json
    Note over C,T: Afterwards every API call goes through PersistingSource.<br/>A refresh or a 401 replay writes the rotated token back to disk.
```

Details that matter:

- **Scopes requested:** `design:meta:read design:content:read design:content:write brandtemplate:meta:read brandtemplate:content:read folder:read profile:read comment:read comment:write asset:read asset:write`.
- **Callback ports:** the first free one of 8765, 8766 and 8767 on `127.0.0.1`. All three redirect URIs have to be registered on the integration. The browser flow times out after 5 minutes.
- **Confidential client:** Canva's token endpoint takes the client secret together with the PKCE verifier. Release builds embed both id and secret through ldflags (from GitHub Actions secrets, never from the repository). Anyone holding a release binary can therefore extract the secret; the security of user accounts rests on PKCE, `state`, the loopback redirect and the user's consent, not on the secret staying hidden.

## Token storage and refresh

- `token.json` is the JSON form of `oauth2.Token` (access token, refresh token, expiry). It is written to a temp file in the same directory, `chmod 0600` before any bytes are written, then renamed over the old file. The config directory is tightened to `0700`. On Windows `chmod` does nothing and protection comes from the profile directory's ACLs.
- Canva refresh tokens are single-use. `PersistingSource.Token()` saves the token whenever the access token changes; a failed save prints a warning to stderr instead of being swallowed, because losing a rotated refresh token logs the user out.
- `RefreshOn401Transport` buffers the request body. On a `401` it invalidates the cached token (it pushes the expiry into the past so `ReuseTokenSource` really refreshes), fetches a new one and replays the request once.
- Export downloads use a separate plain `http.Client` (5 minute timeout). The URLs are pre-signed S3 URLs, so sending the bearer token there would be rejected and would leak it to a third party.
- `--debug` logs method, redacted URL, status and duration. It never logs headers or bodies.
- `canva logout` deletes `token.json` and `cache.db`. It does not revoke the token on Canva's side.

## Errors, rate limits and retries

`mapHTTPError` turns HTTP statuses into codes, and Canva's own `code` field takes precedence when the body has one:

| HTTP | Code |
|---|---|
| 400, 422 | `validation` |
| 401 (after the single refresh-and-replay) | `auth_revoked` |
| 403 | `permission_denied` (scope missing, or a plan-gated endpoint such as brand templates or autofill) |
| 404 | `not_found` |
| 429 | `rate_limited`, with `WaitSeconds` parsed from `Retry-After` |
| 5xx | `api_unavailable` |
| transport failure | `network` |

Every response is status-checked through `doJSON`/`mapHTTPError`, including each page of `Paginate[T]` and each `PollJob[T]` poll, so an error on page 2 or mid-job surfaces as that error rather than as an empty page or a job timeout. A token refresh that fails inside the transport (an `oauth2:` error) maps to `auth_revoked`, not `network`.

The only automatic retries are the 401 refresh-and-replay and, with `--auto-wait`, `api.AutoWaitTransport`: on a 429 it waits `Retry-After` (1 s if absent, capped at 60 s) and retries once. There is no backoff on 5xx.

### Async jobs

Exports, autofills, imports, resizes and asset uploads are Canva jobs: a `POST` returns `job.id`, and `PollJob[T]` polls `GET /<kind>/{id}` with exponential backoff until `success` or `failed`. On success the result is decoded from the whole `job` object, because Canva inlines results there (`job.urls`, `job.design`, …).

| Job | Initial interval | Max interval | Timeout |
|---|---|---|---|
| export | 250 ms | 5 s | 5 min |
| autofill (`create`) | 250 ms | 2 s | 2 min |
| import | 500 ms | 8 s | 5 min |
| resize | 500 ms | 5 s | 5 min |
| asset upload | 500 ms | 8 s | 60 s |

```mermaid
sequenceDiagram
    participant C as canva export
    participant A as api.canva.com
    participant S as Signed download URL
    C->>A: POST /exports {design_id, format{type, pages}}
    A-->>C: job {id, status: in_progress}
    loop backoff 250ms doubling, capped at 5s, until 5 min
        C->>A: GET /exports/{id}
        A-->>C: job {status}
    end
    A-->>C: job {status: success, urls[]}
    alt --url-only
        C-->>C: print {id, format, urls, warning: 24h expiry}
    else default
        C->>S: GET each URL (no Authorization header)
        S-->>C: file bytes, written as out.ext or out_N.ext
        C-->>C: print {id, format, files}
    end
```

## Local mirror and search

`cache.db` is SQLite (pure Go, `modernc.org/sqlite`, so `CGO_ENABLED=0` cross-compiles everywhere) in WAL mode with a 2 s busy timeout.

- **Tables:** `designs`, `templates`, `folders`, `design_pages`, `comment_threads`, `comment_replies`, `assets` (each keeps the full API object in `raw_json`), plus `idempotency`, `sync_state` and `meta` (`schema_version = 2`).
- **FTS5:** external-content tables over design and template titles, thread and reply text, and asset names, using the `porter unicode61` tokenizer and kept current by insert, update and delete triggers. `Search` runs a `UNION ALL` over the sources and orders by `bm25`. Scores from different sources aren't strictly comparable, so pin `--type` when the order matters.
- **`sync`:** walks folders, designs and templates in full on every run, then re-fetches only the assets and comment threads already in the cache, because Connect has no endpoint to list assets or threads. It prints one JSON line per resource on stderr and a summary on stdout. It is a full re-walk, not incremental, and deleted designs aren't pruned.
- **Read-only SQL (`sql`, `canva_sql`):** two layers. The query must start with `SELECT` or `WITH`, can't contain `;` or mutating keywords (`INSERT`, `UPDATE`, `DELETE`, `ATTACH`, `PRAGMA`, …), is wrapped in `SELECT * FROM (…) LIMIT n` (default 500, capped at 10000) and has a 5 s timeout. It then runs on a second connection opened with `query_only(true)`, so even a query that slips past the text filter can't write.
- **Idempotency:** `create --idempotency-key K` stores the result under `K` together with a SHA-256 of template, title and autofill payload. A repeat with the same key and the same arguments prints the stored result without calling the API.

## Output contract for agents

- **stdout:** always JSON. Single results are one compact object; streams (`list`, `folders`, `templates`, `pages`, `search`, `sql`) are NDJSON. HTML escaping is off, so URLs stay readable. `list --fields` projects keys, and `all` merges the whole API object.
- **stderr:** progress, warnings and errors.
- **Schema:** `canva schema --compact` (small enough for an agent's context; the release workflow checks it stays under 4 KB) and `--full` are hand-written JSON in `internal/commands/schema.go`, with a copy in `internal/mcp/schemas.go`. Change them together with the commands.
- **Errors:** the root command sets `SilenceErrors`/`SilenceUsage`, and `main` exits through `commands.Execute`, which classifies the returned error and writes one `output.ErrorEnvelope` line, `{"error","message","suggestions","fix","wait_seconds","exit_code"}`, to stderr. Classification, in order: `usageError` (cobra flag and argument errors, code `usage`), `*resolver.NotFoundError` (`design_not_found`/`template_not_found`), `*resolver.AmbiguityError` (`ambiguous_name`, ids in `suggestions`), `*api.APIError` (its code and `wait_seconds`), then a `code: message` prefix on plain errors (`auth_required`, `cache_empty`, …), else `error`. `output.ExitCodeFor` is the single exit-code table (`APIError.ExitCode` delegates to it): 2 auth, 3 not found, 4 network/5xx, 5 validation/usage, 6 rate limited, 7 permission, 1 other. `fix` comes from a static code-to-command map (never from upstream data, which guards against prompt injection); usage errors point at `<command> --help`.
- **Global flags:** `--quiet` routes progress lines through `progress(cmd)`, which discards them; `--no-cache` makes `resolver.SkipCache` go straight to the API; `--auto-wait` installs `AutoWaitTransport` under the OAuth transport; `--json` is an accepted no-op because there is no non-JSON format.
- **MCP:** tool results are JSON text. Read-only tools set `readOnlyHint: true`, and only `canva_create` sets `destructiveHint: true`.

## Repository map

```text
.github/workflows/ci.yml        gofmt check, vet, build, race tests, --version smoke test
.github/workflows/release.yml   tag v* -> GoReleaser (credentials from Actions secrets) + schema size check
.goreleaser.yaml                CGO_ENABLED=0; darwin/linux amd64+arm64, windows amd64; Homebrew formula to catancs/homebrew-tap
cmd/canvacli/main.go            entry point, ldflags variables
internal/api/                   client.go, errors.go, job.go, pagination.go, one file per resource, debug.go
internal/api/testdata/cassettes go-vcr recordings (sanitised, fictional ids)
internal/auth/                  pkce.go (state), callback.go, token.go, source.go, transport.go, browser.go
internal/cache/                 db.go (schema), per-resource CRUD, fts.go, sql.go, idempotency.go, sync_state.go
internal/commands/              one cobra command per file, root.go wires them
internal/mcp/                   server.go (tool registration), handlers_*.go, schemas.go
internal/output/ resolver/ config/
docs/ARCHITECTURE.md            this file
docs/media/                     README demo (WebP + stills) and the vhs script that renders it
```

## Testing

- `go test -race ./...` runs fully offline. Most API tests use `httptest` servers with hand-written responses; `cassette_test.go` replays go-vcr recordings of `/users/me`, `/designs`, folder walking and an export job. The cassettes were recorded live and then sanitised: ids, titles and signed URLs were replaced with fictional values.
- Auth tests cover state generation, callback state validation and OAuth error reporting, the `0600` token write and round trip, token persistence on refresh, and the 401 replay (new token, body replayed, only one retry).
- Cache tests cover CRUD, FTS triggers and ranking, sync state, and a bypass matrix that tries to get past the read-only SQL guard (multi-statement, `PRAGMA`, `WITH … DELETE` and similar), then checks the `designs` table survived.
- Not covered: `internal/mcp` and `cmd/canvacli` have no tests, and nothing exercises the end-to-end CLI error output.
- Re-recording cassettes: `CANVACLI_RECORD=1 go test ./internal/api -run TestVCR_…` with a logged-in token. See CONTRIBUTING.md for what has to be scrubbed by hand.
