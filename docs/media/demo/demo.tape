# Renders docs/media/demo.gif plus two stills. Run from the repo root:
#   vhs docs/media/demo/demo.tape
#   gif2webp -m 6 docs/media/demo.gif -o docs/media/demo.webp   # README uses the WebP; the GIF is not committed
# Everything runs offline against a fictional local cache (see seed.sh).

Output docs/media/demo.gif

Require go
Require jq
Require sqlite3

Set Shell "bash"
Set FontFamily "JetBrains Mono"
Set FontSize 17
Set Width 1280
Set Height 760
Set Padding 28
Set Margin 16
Set MarginFill "#1e1e2e"
Set BorderRadius 10
Set WindowBar Colorful
Set Theme "Catppuccin Mocha"
Set TypingSpeed 35ms

Hide
Type "source docs/media/demo/seed.sh && clear" Enter
Sleep 8s
Show

Type "# canvacli: Canva Connect from the terminal, shaped for agents" Enter
Sleep 600ms
Type "canva --help" Sleep 300ms Enter
Sleep 4s
Hide
Type "clear" Enter
Show

Type "# one call gives an agent every command, its args and required flags" Enter
Type "canva schema --compact | jq -c '.commands[] | select(.required_flags)'" Sleep 300ms Enter
Sleep 4s
Hide
Type "clear" Enter
Show

Type "# full-text search over the local mirror that 'canva sync' keeps" Enter
Type "canva search launch | jq -c '{type, id, match: (.title // .text)}'" Sleep 300ms Enter
Sleep 2500ms
Type "# or plain read-only SQL against the same cache" Enter
Type `canva sql "SELECT id, title FROM designs ORDER BY updated_at DESC LIMIT 3"` Sleep 300ms Enter
Sleep 2s
Screenshot docs/media/search-sql.png
Sleep 1500ms
Hide
Type "clear" Enter
Show

Type "# or skip the shell: the same features as MCP tools over stdio" Enter
Type `printf '%s\n' "$INIT" "$LIST" | canva mcp serve | jq -r '.result.tools[]?.name' | column -c 110` Sleep 300ms Enter
Sleep 2500ms
Screenshot docs/media/mcp-tools.png
Sleep 2s
