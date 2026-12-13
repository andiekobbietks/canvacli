package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPaginate_FollowsContinuation(t *testing.T) {
	pages := [][]map[string]any{
		{{"id": "1"}, {"id": "2"}},
		{{"id": "3"}},
	}
	cursors := []string{"", "next-1", ""}
	idx := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"items":        pages[idx],
			"continuation": cursors[idx+1],
		})
		idx++
	}))
	defer srv.Close()

	c := NewClient("t", WithBaseURL(srv.URL))
	got := []string{}
	err := Paginate[map[string]any](context.Background(), c, "/things", func(item map[string]any) error {
		got = append(got, item["id"].(string))
		return nil
	})
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 items, got %d", len(got))
	}
}

// TestPaginate_ErrorOnLaterPage pins the fix for later pages not being
// status-checked: a 5xx on page 2 must surface as an *APIError, not as an
// empty final page.
func TestPaginate_ErrorOnLaterPage(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		wantCode string
	}{
		{"server error", http.StatusInternalServerError, "api_unavailable"},
		{"auth revoked", http.StatusUnauthorized, "auth_revoked"},
		{"rate limited", http.StatusTooManyRequests, "rate_limited"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Query().Get("continuation") == "" {
					json.NewEncoder(w).Encode(map[string]any{
						"items":        []map[string]any{{"id": "1"}},
						"continuation": "next-1",
					})
					return
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`{}`))
			}))
			defer srv.Close()

			c := NewClient("t", WithBaseURL(srv.URL))
			visited := 0
			err := Paginate[map[string]any](context.Background(), c, "/things", func(map[string]any) error {
				visited++
				return nil
			})
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("expected *APIError, got %v", err)
			}
			if apiErr.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", apiErr.Code, tc.wantCode)
			}
			if visited != 1 || calls != 2 {
				t.Fatalf("visited=%d calls=%d, want 1 and 2", visited, calls)
			}
		})
	}
}
