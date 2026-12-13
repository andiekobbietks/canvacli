package output

import (
	"encoding/json"
	"io"
)

// ErrorEnvelope is the JSON object written to stderr when a command fails.
type ErrorEnvelope struct {
	Error       string   `json:"error"`
	Message     string   `json:"message,omitempty"`
	Suggestions []string `json:"suggestions,omitempty"`
	Fix         string   `json:"fix,omitempty"`
	WaitSeconds int      `json:"wait_seconds,omitempty"`
	ExitCode    int      `json:"exit_code"`
}

// EmitError prints a structured error envelope and returns the appropriate
// exit code. Fix is selected by code from a static map (never from upstream
// data) — defends against prompt injection.
func EmitError(w io.Writer, code, message string, suggestions []string) int {
	return EmitEnvelope(w, ErrorEnvelope{Error: code, Message: message, Suggestions: suggestions})
}

// EmitEnvelope fills in ExitCode (always) and Fix (when empty) from the
// static tables for env.Error, writes the envelope as one compact JSON line
// and returns the exit code.
func EmitEnvelope(w io.Writer, env ErrorEnvelope) int {
	env.ExitCode = ExitCodeFor(env.Error)
	if env.Fix == "" {
		env.Fix = FixForCode(env.Error)
	}
	b, _ := json.Marshal(env)
	_, _ = w.Write(append(b, '\n'))
	return env.ExitCode
}

// FixForCode returns the literal command an agent can run to recover from
// code, or "" when there is no generic fix.
func FixForCode(code string) string {
	switch code {
	case "auth_revoked", "auth_required":
		return "canva login"
	case "design_not_found":
		return "canva list --json | jq '.title'"
	case "template_not_found":
		return "canva templates --json"
	case "cache_empty":
		return "canva sync"
	case "rate_limited":
		return "retry after wait_seconds (or pass --auto-wait)"
	case "permission_denied":
		return "verify your account has the required scopes via canva whoami"
	case "import_unsupported_format":
		return "canva import --list-formats"
	default:
		return ""
	}
}

// ExitCodeFor maps a stable error code to the process exit code. This is
// the single source of truth; api.APIError.ExitCode delegates here.
func ExitCodeFor(code string) int {
	switch code {
	case "auth_revoked", "auth_required":
		return 2
	case "design_not_found", "template_not_found", "not_found",
		"cache_empty", "comment_thread_not_in_cache":
		return 3
	case "network", "api_unavailable":
		return 4
	case "validation", "bad_request", "usage", "ambiguous_name", "import_unsupported_format":
		return 5
	case "rate_limited":
		return 6
	case "permission_denied", "scope_insufficient":
		return 7
	default:
		return 1
	}
}
