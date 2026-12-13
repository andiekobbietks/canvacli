package commands

import (
	"github.com/spf13/cobra"
)

var (
	flagJSON     bool // accepted no-op: output is always JSON; see README "Configuration"
	flagNoCache  bool
	flagQuiet    bool
	flagAutoWait bool
	flagDebug    bool
)

// FlagDebug is read by the API client to enable HTTP request/response logging.
func FlagDebug() bool { return flagDebug }

func NewRoot(version, commit, date string) *cobra.Command {
	root := &cobra.Command{
		Use:     "canva",
		Short:   "Agent-first CLI for the Canva Connect API",
		Version: version + " (commit " + commit + ", built " + date + ")",
	}
	root.PersistentFlags().BoolVar(&flagJSON, "json", false, "no-op: output is always JSON/NDJSON (kept as an accepted alias)")
	root.PersistentFlags().BoolVar(&flagNoCache, "no-cache", false, "resolve names via the API, ignoring cached designs/templates")
	root.PersistentFlags().BoolVar(&flagQuiet, "quiet", false, "suppress progress/status lines on stderr (errors and warnings still print)")
	root.PersistentFlags().BoolVar(&flagAutoWait, "auto-wait", false, "on 429, wait Retry-After (capped at 60s) and retry once")
	root.PersistentFlags().BoolVar(&flagDebug, "debug", false, "log HTTP requests/responses to stderr")

	root.AddCommand(NewLogin())
	root.AddCommand(NewLogout())
	root.AddCommand(NewWhoami())
	root.AddCommand(NewTemplates())
	root.AddCommand(NewCreate())
	root.AddCommand(NewList())
	root.AddCommand(NewExport())
	root.AddCommand(NewFolders())
	root.AddCommand(NewSchema())
	root.AddCommand(NewSQL())
	root.AddCommand(NewMCP())

	// v2 surface — stubs in Phase 3a, replaced by per-resource Phase 3b agents.
	root.AddCommand(NewSync())
	root.AddCommand(NewSearch())
	root.AddCommand(NewPages())
	root.AddCommand(NewImport())
	root.AddCommand(NewResize())
	root.AddCommand(NewAssets())
	root.AddCommand(NewComments())

	installErrorHandling(root)
	return root
}
