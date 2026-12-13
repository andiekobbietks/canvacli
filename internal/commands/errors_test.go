package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/catancs/canvacli/internal/api"
	"github.com/catancs/canvacli/internal/resolver"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		wantCode    string
		wantExit    int
		wantMsg     string
		wantSuggest int
	}{
		{"api error", &api.APIError{Code: "permission_denied", Message: "nope"}, "permission_denied", 7, "nope", 0},
		{"wrapped api error", fmt.Errorf("ctx: %w", &api.APIError{Code: "rate_limited", Message: "slow", WaitSeconds: 3}), "rate_limited", 6, "slow", 0},
		{"design not found", &resolver.NotFoundError{Resource: "design", Query: "Q3"}, "design_not_found", 3, `design "Q3" not found`, 0},
		{"template not found", &resolver.NotFoundError{Resource: "template", Query: "T"}, "template_not_found", 3, `template "T" not found`, 0},
		{"ambiguous", &resolver.AmbiguityError{Resource: "design", Suggestions: []string{"D1", "D2"}}, "ambiguous_name", 5, "", 2},
		{"code prefix", errors.New("auth_required: run `canva login` first"), "auth_required", 2, "run `canva login` first", 0},
		{"cache_empty prefix", errors.New("cache_empty: no rows"), "cache_empty", 3, "no rows", 0},
		{"comment not cached", &commentNotInCacheError{ThreadID: "T1"}, "comment_thread_not_in_cache", 3, "", 0},
		{"import format", &api.APIError{Code: "import_unsupported_format", Message: "x"}, "import_unsupported_format", 5, "x", 0},
		{"validation", validationError("--format is required"), "validation", 5, "--format is required", 0},
		{"usage", &usageError{cmdPath: "canva list", err: errors.New("unknown flag: --x")}, "usage", 5, "unknown flag: --x", 0},
		{"path-like prefix is not a code", errors.New("remove /tmp/x: permission denied"), "error", 1, "remove /tmp/x: permission denied", 0},
		{"plain", errors.New("boom"), "error", 1, "boom", 0},
		{"library json prefix", errors.New("json: cannot unmarshal string"), "error", 1, "json: cannot unmarshal string", 0},
		{"library x509 prefix", errors.New("x509: certificate signed by unknown authority"), "error", 1, "x509: certificate signed by unknown authority", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := classify(tc.err)
			if env.Error != tc.wantCode {
				t.Errorf("code = %q, want %q", env.Error, tc.wantCode)
			}
			if tc.wantMsg != "" && env.Message != tc.wantMsg {
				t.Errorf("message = %q, want %q", env.Message, tc.wantMsg)
			}
			if len(env.Suggestions) != tc.wantSuggest {
				t.Errorf("suggestions = %v", env.Suggestions)
			}
			if got := HandleError(&discard{}, tc.err); got != tc.wantExit {
				t.Errorf("exit = %d, want %d", got, tc.wantExit)
			}
		})
	}
	if HandleError(&discard{}, nil) != 0 {
		t.Error("nil error must exit 0")
	}
}

type discard struct{}

func (*discard) Write(p []byte) (int, error) { return len(p), nil }

func TestSchemaConstantsAreValidJSON(t *testing.T) {
	for name, s := range map[string]string{"compact": schemaCompactJSON, "full": schemaFullJSON} {
		if !json.Valid([]byte(s)) {
			t.Errorf("%s schema is not valid JSON", name)
		}
	}
}
