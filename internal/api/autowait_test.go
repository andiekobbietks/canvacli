package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAutoWaitTransport(t *testing.T) {
	cases := []struct {
		name       string
		statuses   []int
		retryAfter string
		wantCalls  int
		wantSlept  time.Duration
		wantErr    string // "" means success
	}{
		{"429 then 200 retries once", []int{429, 200}, "7", 2, 7 * time.Second, ""},
		{"wait is capped at 60s", []int{429, 200}, "600", 2, MaxAutoWait, ""},
		{"missing Retry-After waits 1s", []int{429, 200}, "", 2, time.Second, ""},
		{"second 429 is returned", []int{429, 429, 200}, "1", 2, time.Second, "rate_limited"},
		{"non-429 untouched", []int{500}, "", 1, 0, "api_unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			var bodies []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				bodies = append(bodies, string(b))
				st := tc.statuses[calls]
				calls++
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				w.WriteHeader(st)
				_, _ = w.Write([]byte(`{}`))
			}))
			defer srv.Close()

			var slept time.Duration
			tr := &AutoWaitTransport{Base: http.DefaultTransport, Sleep: func(_ context.Context, d time.Duration) error {
				slept += d
				return nil
			}}
			c := NewClient("t", WithBaseURL(srv.URL), WithHTTPClient(&http.Client{Transport: tr}))
			err := c.doJSON(context.Background(), http.MethodPost, "/x", map[string]string{"k": "v"}, nil)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr != "" {
				var apiErr *APIError
				if !errors.As(err, &apiErr) || apiErr.Code != tc.wantErr {
					t.Fatalf("err = %v, want %s", err, tc.wantErr)
				}
			}
			if calls != tc.wantCalls || slept != tc.wantSlept {
				t.Fatalf("calls=%d slept=%v, want %d and %v", calls, slept, tc.wantCalls, tc.wantSlept)
			}
			for i, b := range bodies {
				if !strings.Contains(b, `"k":"v"`) {
					t.Fatalf("request %d body not replayed: %q", i, b)
				}
			}
		})
	}
}
