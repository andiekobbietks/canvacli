package api

import "github.com/catancs/canvacli/internal/output"

type APIError struct {
	Code        string `json:"error"`
	Message     string `json:"message"`
	HTTPStatus  int    `json:"-"`
	WaitSeconds int    `json:"wait_seconds,omitempty"`
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

// ExitCode returns the process exit code for this error's code. The table
// lives in output.ExitCodeFor so the CLI and the API layer cannot drift.
func (e *APIError) ExitCode() int { return output.ExitCodeFor(e.Code) }

func (e *APIError) Is(target error) bool {
	t, ok := target.(*APIError)
	if !ok {
		return false
	}
	return e.Code == t.Code
}

var (
	ErrAuthRevoked      = &APIError{Code: "auth_revoked"}
	ErrNotFound         = &APIError{Code: "not_found"}
	ErrRateLimited      = &APIError{Code: "rate_limited"}
	ErrValidation       = &APIError{Code: "validation"}
	ErrPermissionDenied = &APIError{Code: "permission_denied"}
)
