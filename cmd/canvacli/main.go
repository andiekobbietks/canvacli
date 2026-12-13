package main

import (
	"os"

	"github.com/catancs/canvacli/internal/commands"
)

// Set at build time via -ldflags. Falls back to env vars at runtime if empty.
var (
	version           = "dev"
	commit            = "none"
	date              = "unknown"
	canvaClientID     = ""
	canvaClientSecret = ""
)

func main() {
	// Propagate build-time values into the commands package.
	commands.CanvaClientID = canvaClientID
	commands.CanvaClientSecret = canvaClientSecret

	// Failures print the JSON error envelope to stderr and exit with the
	// mapped code (see output.ExitCodeFor).
	os.Exit(commands.Execute(commands.NewRoot(version, commit, date), os.Stderr))
}
