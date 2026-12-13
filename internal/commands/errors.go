package commands

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/catancs/canvacli/internal/api"
	"github.com/catancs/canvacli/internal/output"
	"github.com/catancs/canvacli/internal/resolver"
	"github.com/spf13/cobra"
)

// usageError marks a command-line usage mistake (unknown flag, wrong number
// of arguments, unknown command). It maps to code "usage", exit 5.
type usageError struct {
	cmdPath string
	err     error
}

func (e *usageError) Error() string { return e.err.Error() }
func (e *usageError) Unwrap() error { return e.err }

// validationError is a bad flag value or missing required flag detected in
// a command's RunE. It maps to code "validation", exit 5.
func validationError(format string, args ...any) error {
	return &api.APIError{Code: "validation", Message: fmt.Sprintf(format, args...)}
}

// errStopWalk is returned from a pagination visitor once --limit is
// reached, so later pages are not fetched; callers treat it as success.
var errStopWalk = errors.New("stop walk")

// codePrefix matches the stable "code: message" convention used by plain
// errors such as "auth_required: run `canva login` first".
var codePrefix = regexp.MustCompile(`(?s)^([a-z][a-z0-9_]*): (.*)$`)

// classify turns any error returned by a command into the error envelope.
func classify(err error) output.ErrorEnvelope {
	var (
		usage    *usageError
		apiErr   *api.APIError
		notFound *resolver.NotFoundError
		ambig    *resolver.AmbiguityError
	)
	switch {
	case errors.As(err, &usage):
		return output.ErrorEnvelope{
			Error:   "usage",
			Message: usage.err.Error(),
			Fix:     usage.cmdPath + " --help",
		}
	case errors.As(err, &notFound):
		return output.ErrorEnvelope{
			Error:   notFound.Resource + "_not_found",
			Message: notFound.Error(),
		}
	case errors.As(err, &ambig):
		return output.ErrorEnvelope{
			Error:       "ambiguous_name",
			Message:     ambig.Error() + "; pass one of the ids in suggestions",
			Suggestions: ambig.Suggestions,
		}
	case errors.As(err, &apiErr):
		msg := apiErr.Message
		if msg == "" {
			msg = apiErr.Code
		}
		return output.ErrorEnvelope{
			Error:       apiErr.Code,
			Message:     msg,
			WaitSeconds: apiErr.WaitSeconds,
		}
	}
	msg := err.Error()
	// Only known codes count, so library errors such as "json: ..." or
	// "x509: ..." don't masquerade as stable codes.
	if m := codePrefix.FindStringSubmatch(msg); m != nil && output.ExitCodeFor(m[1]) != 1 {
		return output.ErrorEnvelope{Error: m[1], Message: m[2]}
	}
	// cobra's own argument errors are plain strings.
	if strings.HasPrefix(msg, "unknown command ") {
		return output.ErrorEnvelope{Error: "usage", Message: msg, Fix: "canva --help"}
	}
	return output.ErrorEnvelope{Error: "error", Message: msg}
}

// HandleError writes the JSON error envelope for err to w and returns the
// process exit code. A nil err returns 0 and writes nothing.
func HandleError(w io.Writer, err error) int {
	if err == nil {
		return 0
	}
	return output.EmitEnvelope(w, classify(err))
}

// Execute runs root, writes the error envelope to stderr on failure and
// returns the process exit code.
func Execute(root *cobra.Command, stderr io.Writer) int {
	return HandleError(stderr, root.Execute())
}

// installErrorHandling silences cobra's own error/usage printing and tags
// flag and positional-argument errors as usage errors, for every command.
func installErrorHandling(root *cobra.Command) {
	root.SilenceErrors = true
	root.SilenceUsage = true
	root.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		return &usageError{cmdPath: c.CommandPath(), err: err}
	})
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Args != nil {
			validate := c.Args
			c.Args = func(cmd *cobra.Command, args []string) error {
				if err := validate(cmd, args); err != nil {
					return &usageError{cmdPath: cmd.CommandPath(), err: err}
				}
				return nil
			}
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}
