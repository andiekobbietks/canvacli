package commands

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/catancs/canvacli/internal/cache"
)

func TestFlag_Quiet(t *testing.T) {
	cases := []struct {
		args      []string
		wantLines bool
	}{
		{[]string{"logout"}, true},
		{[]string{"logout", "--quiet"}, false},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			isolateHome(t)
			stderr, code := runCLI(t, tc.args...)
			if code != 0 {
				t.Fatalf("exit = %d (stderr %q)", code, stderr)
			}
			if got := strings.Contains(stderr, "Logged out"); got != tc.wantLines {
				t.Fatalf("progress line printed = %v, want %v (stderr %q)", got, tc.wantLines, stderr)
			}
		})
	}
	// --quiet never hides the error envelope.
	t.Run("errors still print", func(t *testing.T) {
		isolateHome(t)
		stderr, code := runCLI(t, "whoami", "--quiet")
		if code != 2 || lastEnvelope(t, stderr)["error"] != "auth_required" {
			t.Fatalf("exit=%d stderr=%q", code, stderr)
		}
	})
}

func TestFlag_JSONIsAcceptedNoOp(t *testing.T) {
	isolateHome(t)
	plain := captureStdout(t, func() {
		if _, code := runCLI(t, "schema"); code != 0 {
			t.Fatalf("exit %d", code)
		}
	})
	withFlag := captureStdout(t, func() {
		if _, code := runCLI(t, "schema", "--json"); code != 0 {
			t.Fatalf("exit %d", code)
		}
	})
	if plain == "" || plain != withFlag {
		t.Fatalf("--json changed output:\n%q\n%q", plain, withFlag)
	}
}

// TestFlag_NoCache: a design title cached as D_CACHED resolves from the
// cache by default; with --no-cache the API listing (D_API) wins.
func TestFlag_NoCache(t *testing.T) {
	cases := []struct {
		args   []string
		wantID string
	}{
		{[]string{"pages", "Q3"}, "D_CACHED"},
		{[]string{"pages", "Q3", "--no-cache"}, "D_API"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var mu sync.Mutex
			var pagePaths []string
			fakeCanva(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/designs":
					_, _ = w.Write([]byte(`{"items":[{"id":"D_API","title":"Q3"}]}`))
				case strings.HasSuffix(r.URL.Path, "/pages"):
					mu.Lock()
					pagePaths = append(pagePaths, r.URL.Path)
					mu.Unlock()
					_, _ = w.Write([]byte(`{"items":[]}`))
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			ch, err := loadCache()
			if err != nil {
				t.Fatal(err)
			}
			if err := ch.UpsertDesign(cache.Design{ID: "D_CACHED", Title: "Q3"}); err != nil {
				t.Fatal(err)
			}
			ch.Close()

			stderr, code := runCLI(t, tc.args...)
			if code != 0 {
				t.Fatalf("exit = %d (stderr %q)", code, stderr)
			}
			if len(pagePaths) != 1 || pagePaths[0] != "/designs/"+tc.wantID+"/pages" {
				t.Fatalf("pages requested for %v, want %s", pagePaths, tc.wantID)
			}
		})
	}
	t.Run("comments thread needs --design", func(t *testing.T) {
		fakeCanva(t, http.NotFoundHandler())
		stderr, code := runCLI(t, "comments", "thread", "T1", "--no-cache")
		if code != 5 || lastEnvelope(t, stderr)["error"] != "validation" {
			t.Fatalf("exit=%d stderr=%q", code, stderr)
		}
	})
}

// TestFlag_AutoWait: one 429 then success. Without --auto-wait the 429 is
// the result (exit 6); with it the CLI waits Retry-After and succeeds.
func TestFlag_AutoWait(t *testing.T) {
	cases := []struct {
		args      []string
		wantExit  int
		wantSlept time.Duration
	}{
		{[]string{"whoami"}, 6, 0},
		{[]string{"whoami", "--auto-wait"}, 0, 3 * time.Second},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			limited := true
			fakeCanva(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/users/me" && limited {
					limited = false
					w.Header().Set("Retry-After", "3")
					w.WriteHeader(http.StatusTooManyRequests)
					return
				}
				if r.URL.Path == "/users/me" {
					_, _ = w.Write([]byte(`{"team_user":{"user_id":"U1","team_id":"T1"}}`))
					return
				}
				_, _ = w.Write([]byte(`{"profile":{"display_name":"Test"}}`))
			}))
			var slept time.Duration
			autoWaitSleep = func(_ context.Context, d time.Duration) error { slept += d; return nil }
			t.Cleanup(func() { autoWaitSleep = nil })

			stderr, code := runCLI(t, tc.args...)
			if code != tc.wantExit {
				t.Fatalf("exit = %d, want %d (stderr %q)", code, tc.wantExit, stderr)
			}
			if slept != tc.wantSlept {
				t.Fatalf("slept %v, want %v", slept, tc.wantSlept)
			}
		})
	}
}

// TestFlag_NoCacheTemplatesShow: `templates show <name> --no-cache` resolves
// the name through the API listing instead of the cache.
func TestFlag_NoCacheTemplatesShow(t *testing.T) {
	cases := []struct {
		args   []string
		wantID string
	}{
		{[]string{"templates", "show", "Social"}, "T_CACHED"},
		{[]string{"templates", "show", "Social", "--no-cache"}, "T_API"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var datasetPaths []string
			fakeCanva(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/brand-templates":
					_, _ = w.Write([]byte(`{"items":[{"id":"T_API","title":"Social"}]}`))
				case strings.HasSuffix(r.URL.Path, "/dataset"):
					datasetPaths = append(datasetPaths, r.URL.Path)
					_, _ = w.Write([]byte(`{"dataset":{}}`))
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			ch, err := loadCache()
			if err != nil {
				t.Fatal(err)
			}
			if err := ch.UpsertTemplate(cache.Template{ID: "T_CACHED", Title: "Social"}); err != nil {
				t.Fatal(err)
			}
			ch.Close()

			_ = captureStdout(t, func() {
				if stderr, code := runCLI(t, tc.args...); code != 0 {
					t.Fatalf("exit = %d (stderr %q)", code, stderr)
				}
			})
			if len(datasetPaths) != 1 || datasetPaths[0] != "/brand-templates/"+tc.wantID+"/dataset" {
				t.Fatalf("dataset requested for %v, want %s", datasetPaths, tc.wantID)
			}
		})
	}
}
