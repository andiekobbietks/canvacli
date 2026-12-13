#!/usr/bin/env bash
# Sandbox for the README demo. Sourced by demo.tape; never touches a real Canva account.
#
# - builds `canva` from this checkout into a temp dir
# - points HOME at a throwaway directory, so the real token and cache are never read
# - seeds the local SQLite cache with fictional designs (what `canva sync` would normally fill in)
# - writes a dummy token file so `canva mcp serve` starts; no command in the demo calls the API
REPO="$(git rev-parse --show-toplevel)"
SANDBOX="$(mktemp -d)"
mkdir -p "$SANDBOX/bin" "$SANDBOX/home"
(cd "$REPO" && go build -ldflags "-X main.version=2.0.0 -X main.commit=demo -X main.date=demo" -o "$SANDBOX/bin/canva" ./cmd/canvacli)
export HOME="$SANDBOX/home" PATH="$SANDBOX/bin:$PATH"

canva sql --schema >/dev/null   # creates the cache schema
if [ -d "$HOME/Library/Application Support/canvacli" ]; then CFG="Library/Application Support/canvacli"; else CFG=".config/canvacli"; fi
DB="$HOME/$CFG/cache.db"
NOW=$(date +%s)
sqlite3 "$DB" <<SQL
INSERT INTO designs(id,title,updated_at,fetched_at,raw_json) VALUES
 ('DAGxmpl0001','Q3 Launch - Social Banner',$((NOW-3600)),$NOW,'{}'),
 ('DAGxmpl0002','Launch Week Keynote',$((NOW-7200)),$NOW,'{}'),
 ('DAGxmpl0003','Product Launch One-Pager',$((NOW-86400)),$NOW,'{}'),
 ('DAGxmpl0004','Team Offsite Agenda',$((NOW-172800)),$NOW,'{}'),
 ('DAGxmpl0005','Newsletter Header - September',$((NOW-259200)),$NOW,'{}');
INSERT INTO templates(id,title,fetched_at,raw_json) VALUES ('EAGxmpl0001','Launch Announcement Card',$NOW,'{}');
INSERT INTO assets(id,name,type,updated_at,fetched_at,raw_json) VALUES ('MAGxmpl0001','launch-hero.png','image',$NOW,$NOW,'{}');
INSERT INTO comment_threads(id,design_id,author,root_text,created_at,fetched_at,raw_json)
 VALUES ('KAGxmpl0001','DAGxmpl0002','demo','Can we tighten the launch headline on slide 2?',$NOW,$NOW,'{}');
SQL
printf '{"access_token":"demo-not-a-real-token","token_type":"Bearer","expiry":"2099-01-01T00:00:00Z"}' > "$HOME/$CFG/token.json"

# MCP handshake messages used in the last scene
INIT='{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"demo","version":"0"}}}'
LIST='{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
export INIT LIST
export PS1='$ '
cd "$SANDBOX"
