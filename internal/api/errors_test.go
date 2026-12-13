package api

import (
	"errors"
	"testing"

	"github.com/catancs/canvacli/internal/output"
)

func TestErrAuthRevoked_HasCorrectExitCode(t *testing.T) {
	e := &APIError{Code: "auth_revoked"}
	if e.ExitCode() != 2 {
		t.Fatalf("expected exit 2, got %d", e.ExitCode())
	}
}

func TestErrNotFound_HasCorrectExitCode(t *testing.T) {
	e := &APIError{Code: "not_found"}
	if e.ExitCode() != 3 {
		t.Fatalf("expected exit 3, got %d", e.ExitCode())
	}
}

func TestErrIs_MatchesByCode(t *testing.T) {
	e := error(&APIError{Code: "rate_limited"})
	if !errors.Is(e, ErrRateLimited) {
		t.Fatal("expected errors.Is(..., ErrRateLimited)")
	}
}

func TestAPIError_ExitCodeMatchesOutputTable(t *testing.T) {
	for _, code := range []string{"auth_revoked", "not_found", "network", "api_unavailable", "validation", "rate_limited", "permission_denied", "http_error"} {
		want := output.ExitCodeFor(code)
		if got := (&APIError{Code: code}).ExitCode(); got != want {
			t.Errorf("%s: APIError.ExitCode() = %d, output.ExitCodeFor = %d", code, got, want)
		}
	}
}

func TestTransportError_OAuthIsAuth(t *testing.T) {
	if got := transportError(errors.New(`Get "x": oauth2: token expired and refresh token is not set`)); got.Code != "auth_revoked" {
		t.Fatalf("oauth2 failure mapped to %q", got.Code)
	}
	if got := transportError(errors.New("dial tcp 127.0.0.1:1: connect: connection refused")); got.Code != "network" {
		t.Fatalf("dial failure mapped to %q", got.Code)
	}
}
