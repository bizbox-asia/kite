package mcp

import (
	"strings"
	"testing"
)

func TestSchemaContractAlignment(t *testing.T) {
	srv := New(Options{})

	validCases := []struct {
		tool string
		args map[string]any
	}{
		{"click", map[string]any{"selector": "#btn"}},
		{"fill", map[string]any{"selector": "#inp", "value": "hello"}},
		{"fill_form", map[string]any{
			"fields": []any{map[string]any{"name": "email", "value": "a@b.c"}},
			"submit": true,
		}},
		{"act", map[string]any{
			"action": "click",
			"ref":    "e1",
			"force":  true,
			"expect": map[string]any{"visible": true, "timeout_ms": 1000.0},
		}},
		{"profile_create", map[string]any{"dir": "shop", "profile_id": "p1"}},
	}
	for _, tc := range validCases {
		tool, ok := srv.toolByName(tc.tool)
		if !ok {
			t.Fatalf("missing tool %q", tc.tool)
		}
		if err := validateToolArgs(tool, tc.args); err != nil {
			t.Errorf("validateToolArgs(%s, %+v) = %v, want nil", tc.tool, tc.args, err)
		}
	}

	// read max_inline=1 must be rejected (< 1024)
	txt := callWithValidation(t, srv, "1", "read", map[string]any{"max_inline": 1})
	if !strings.Contains(txt, `"isError":true`) || !strings.Contains(txt, "1024") {
		t.Fatalf("expected read max_inline=1 error mentioning 1024, got %s", txt)
	}
}
