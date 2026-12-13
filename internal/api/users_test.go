package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestMe_StatusChecked: /users/me used to decode any body regardless of
// status, so a 401 printed an empty user and exited 0.
func TestMe_StatusChecked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	c := NewClient("t", WithBaseURL(srv.URL))
	_, err := c.MeWithProfile(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "auth_revoked" {
		t.Fatalf("expected auth_revoked, got %v", err)
	}
}
