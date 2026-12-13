package commands

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/catancs/canvacli/internal/auth"
	"github.com/catancs/canvacli/internal/config"
	"golang.org/x/oauth2"
)

// Tests in this package share package-level flag variables and the
// apiBaseURL/canvaTokenURL seams, so they must not call t.Parallel.

// isolateHome points the config dir at a fresh temp dir (no token, no cache).
func isolateHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	return dir
}

// fakeCanva starts an httptest server, points the CLI's API and token URLs
// at it and writes a valid-looking token so loadClient succeeds.
func fakeCanva(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	isolateHome(t)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	oldBase, oldTok := apiBaseURL, canvaTokenURL
	apiBaseURL, canvaTokenURL = srv.URL, srv.URL+"/oauth/token"
	t.Cleanup(func() { apiBaseURL, canvaTokenURL = oldBase, oldTok })

	p, err := config.TokenPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveToken(p, &oauth2.Token{
		AccessToken: "bogus", TokenType: "Bearer", Expiry: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	return srv
}

// runCLI executes the real command tree and returns stderr and exit code.
// Command results go to os.Stdout and are not captured.
func runCLI(t *testing.T, args ...string) (string, int) {
	t.Helper()
	root := NewRoot("test", "none", "unknown")
	var stderr bytes.Buffer
	root.SetArgs(args)
	root.SetOut(&stderr)
	root.SetErr(&stderr)
	code := Execute(root, &stderr)
	return stderr.String(), code
}

// lastEnvelope parses the last stderr line as the JSON error envelope.
func lastEnvelope(t *testing.T, stderr string) map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	var env map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &env); err != nil {
		t.Fatalf("last stderr line is not a JSON envelope: %q", stderr)
	}
	return env
}

func statusHandler(status int, header map[string]string, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k, v := range header {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
}

// TestCLI_ErrorEnvelopeAndExitCodes drives the real binary's command tree
// against an httptest server and checks the envelope on stderr, the exit
// code and that cobra's usage text is not printed.
func TestCLI_ErrorEnvelopeAndExitCodes(t *testing.T) {
	cases := []struct {
		name     string
		handler  http.Handler // nil: no token, no server
		args     []string
		wantCode string
		wantExit int
		wantWait float64
	}{
		{"no token", nil, []string{"whoami"}, "auth_required", 2, 0},
		{"401 after failed refresh", statusHandler(401, nil, `{}`), []string{"whoami"}, "auth_revoked", 2, 0},
		{"403", statusHandler(403, nil, `{}`), []string{"whoami"}, "permission_denied", 7, 0},
		{"404 resolving design", statusHandler(404, nil, `{}`), []string{"export", "Q3", "--format", "pdf"}, "not_found", 3, 0},
		{"429 with Retry-After", statusHandler(429, map[string]string{"Retry-After": "12"}, `{}`), []string{"whoami"}, "rate_limited", 6, 12},
		{"400", statusHandler(400, nil, `{"code":"bad_request","message":"nope"}`), []string{"whoami"}, "bad_request", 5, 0},
		{"500", statusHandler(500, nil, ``), []string{"whoami"}, "api_unavailable", 4, 0},
		{"design not in account", statusHandler(200, nil, `{"items":[]}`), []string{"export", "Missing", "--format", "pdf"}, "design_not_found", 3, 0},
		{"missing required flag", statusHandler(200, nil, `{}`), []string{"export", "x"}, "validation", 5, 0},
		{"unknown flag", nil, []string{"list", "--bogus"}, "usage", 5, 0},
		{"wrong arg count", nil, []string{"export"}, "usage", 5, 0},
		{"unknown command", nil, []string{"bogus"}, "usage", 5, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.handler != nil {
				fakeCanva(t, tc.handler)
			} else {
				isolateHome(t)
			}
			stderr, code := runCLI(t, tc.args...)
			if code != tc.wantExit {
				t.Errorf("exit = %d, want %d (stderr %q)", code, tc.wantExit, stderr)
			}
			if strings.Contains(stderr, "Usage:") || strings.Contains(stderr, "Error:") {
				t.Errorf("cobra usage/error text leaked: %q", stderr)
			}
			env := lastEnvelope(t, stderr)
			if env["error"] != tc.wantCode {
				t.Errorf("error = %v, want %q", env["error"], tc.wantCode)
			}
			if env["exit_code"] != float64(tc.wantExit) {
				t.Errorf("exit_code = %v, want %d", env["exit_code"], tc.wantExit)
			}
			if tc.wantWait != 0 && env["wait_seconds"] != tc.wantWait {
				t.Errorf("wait_seconds = %v, want %v", env["wait_seconds"], tc.wantWait)
			}
		})
	}
}

// TestCLI_PaginationErrorSurfaces: an API error on page 2 of `list` reaches
// the envelope instead of ending the stream silently.
func TestCLI_PaginationErrorSurfaces(t *testing.T) {
	fakeCanva(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("continuation") == "" {
			_, _ = w.Write([]byte(`{"items":[{"id":"D1","title":"one"}],"continuation":"c2"}`))
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	stdout := captureStdout(t, func() {
		stderr, code := runCLI(t, "list")
		if code != 4 {
			t.Errorf("exit = %d, want 4 (stderr %q)", code, stderr)
		}
		if env := lastEnvelope(t, stderr); env["error"] != "api_unavailable" {
			t.Errorf("error = %v, want api_unavailable", env["error"])
		}
	})
	if !strings.Contains(stdout, `"id":"D1"`) {
		t.Errorf("page 1 item not printed before the error: %q", stdout)
	}
}

// captureStdout swaps os.Stdout for a pipe while fn runs.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		var b bytes.Buffer
		_, _ = b.ReadFrom(r)
		done <- b.String()
	}()
	defer func() { os.Stdout = old }()
	fn()
	w.Close()
	os.Stdout = old
	return <-done
}

// TestCLI_ListLimitStopsPaging: once --limit is reached, later pages are not
// fetched, so an error there cannot fail a request that is already satisfied.
func TestCLI_ListLimitStopsPaging(t *testing.T) {
	later := 0
	fakeCanva(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("continuation") == "" {
			_, _ = w.Write([]byte(`{"items":[{"id":"D1"},{"id":"D2"}],"continuation":"c2"}`))
			return
		}
		later++
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	_ = captureStdout(t, func() {
		if stderr, code := runCLI(t, "list", "--limit", "1"); code != 0 {
			t.Fatalf("exit = %d (stderr %q)", code, stderr)
		}
	})
	if later != 0 {
		t.Fatalf("fetched %d later pages after --limit was reached", later)
	}
}
