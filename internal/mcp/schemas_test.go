package mcp

import (
	"encoding/json"
	"testing"
)

func TestSchemasAreValidJSON(t *testing.T) {
	for name, s := range map[string]string{"compact": schemaCompact, "full": schemaFull} {
		if !json.Valid([]byte(s)) {
			t.Errorf("%s schema is not valid JSON", name)
		}
	}
	if len(schemaCompact) > 4096 {
		t.Errorf("compact schema is %d bytes, over 4 KB", len(schemaCompact))
	}
}
