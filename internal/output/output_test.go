package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestEmitJSON_Compact(t *testing.T) {
	var buf bytes.Buffer
	if err := EmitJSON(&buf, map[string]any{"a": 1, "b": "x"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "\n  ") {
		t.Fatalf("output contains pretty-printing: %q", buf.String())
	}
}

func TestEmitError_AuthRevoked_Exit2(t *testing.T) {
	var buf bytes.Buffer
	got := EmitError(&buf, "auth_revoked", "expired", nil)
	if got != 2 {
		t.Fatalf("expected exit 2, got %d", got)
	}
	if !strings.Contains(buf.String(), `"fix":"canva login"`) {
		t.Fatalf("missing fix: %q", buf.String())
	}
}

func TestProjectFields_Filters(t *testing.T) {
	got := ProjectFields(map[string]any{"a": 1, "b": 2, "c": 3}, "a,c")
	if _, has := got["b"]; has {
		t.Fatal("b should be filtered out")
	}
}

func TestProjectFields_AllReturnsMap(t *testing.T) {
	in := map[string]any{"a": 1, "b": 2}
	got := ProjectFields(in, "all")
	if len(got) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(got))
	}
}

// TestExitCodeFor_Table pins the documented exit-code contract
// (README, ARCHITECTURE, `canva schema`).
func TestExitCodeFor_Table(t *testing.T) {
	cases := []struct {
		code string
		exit int
		fix  string
	}{
		{"auth_required", 2, "canva login"},
		{"auth_revoked", 2, "canva login"},
		{"not_found", 3, ""},
		{"design_not_found", 3, "canva list --json | jq '.title'"},
		{"template_not_found", 3, "canva templates --json"},
		{"cache_empty", 3, "canva sync"},
		{"comment_thread_not_in_cache", 3, ""},
		{"network", 4, ""},
		{"api_unavailable", 4, ""},
		{"validation", 5, ""},
		{"bad_request", 5, ""},
		{"usage", 5, ""},
		{"ambiguous_name", 5, ""},
		{"import_unsupported_format", 5, "canva import --list-formats"},
		{"rate_limited", 6, "retry after wait_seconds (or pass --auto-wait)"},
		{"permission_denied", 7, "verify your account has the required scopes via canva whoami"},
		{"scope_insufficient", 7, ""},
		{"job_timeout", 1, ""},
		{"error", 1, ""},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			if got := ExitCodeFor(tc.code); got != tc.exit {
				t.Errorf("ExitCodeFor(%q) = %d, want %d", tc.code, got, tc.exit)
			}
			if got := FixForCode(tc.code); got != tc.fix {
				t.Errorf("FixForCode(%q) = %q, want %q", tc.code, got, tc.fix)
			}
		})
	}
}

func TestEmitEnvelope_Shape(t *testing.T) {
	var buf bytes.Buffer
	got := EmitEnvelope(&buf, ErrorEnvelope{Error: "rate_limited", Message: "slow down", WaitSeconds: 7})
	if got != 6 {
		t.Fatalf("exit = %d, want 6", got)
	}
	var env map[string]any
	if err := json.Unmarshal(buf.Bytes(), &env); err != nil {
		t.Fatalf("not JSON: %q", buf.String())
	}
	if !strings.HasSuffix(buf.String(), "}\n") || strings.Count(buf.String(), "\n") != 1 {
		t.Fatalf("want one compact line, got %q", buf.String())
	}
	want := map[string]any{
		"error": "rate_limited", "message": "slow down",
		"fix":          "retry after wait_seconds (or pass --auto-wait)",
		"wait_seconds": float64(7), "exit_code": float64(6),
	}
	for k, v := range want {
		if env[k] != v {
			t.Errorf("%s = %v, want %v", k, env[k], v)
		}
	}
	// An explicit Fix wins over the static map.
	buf.Reset()
	EmitEnvelope(&buf, ErrorEnvelope{Error: "usage", Fix: "canva list --help"})
	if !strings.Contains(buf.String(), `"fix":"canva list --help"`) {
		t.Fatalf("explicit fix lost: %q", buf.String())
	}
}
