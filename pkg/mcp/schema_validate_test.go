package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func callWithValidation(t *testing.T, srv *Server, id string, name string, args map[string]any) string {
	t.Helper()
	p, _ := json.Marshal(map[string]any{"name": name, "arguments": args})
	resp := srv.handle(context.Background(), request{
		JSONRPC: "2.0",
		ID:      json.RawMessage(id),
		Method:  "tools/call",
		Params:  p,
	})
	if resp == nil {
		t.Fatal("nil response")
	}
	if resp.Error != nil {
		t.Fatalf("unexpected rpcErr: %+v", resp.Error)
	}
	b, _ := json.Marshal(resp.Result)
	return string(b)
}

func TestStrictSchemaValidation(t *testing.T) {
	srv := New(Options{})

	// 1. Unknown key with nearest-key suggestion
	txt := callWithValidation(t, srv, "1", "navigate", map[string]any{"urll": "https://example.com"})
	if !strings.Contains(txt, `"isError":true`) || !strings.Contains(txt, "invalid_arg") || !strings.Contains(txt, "url") {
		t.Fatalf("expected invalid_arg with suggestion 'url', got %s", txt)
	}

	// 2. Wrong type (string instead of number, no coercion)
	txt2 := callWithValidation(t, srv, "2", "read", map[string]any{"max_chars": "100"})
	if !strings.Contains(txt2, `"isError":true`) || !strings.Contains(txt2, "invalid_arg") {
		t.Fatalf("expected invalid_arg for string->number, got %s", txt2)
	}

	// 3. Invalid enum
	txt3 := callWithValidation(t, srv, "3", "read", map[string]any{"mode": "bogus"})
	if !strings.Contains(txt3, `"isError":true`) || !strings.Contains(txt3, "invalid_arg") {
		t.Fatalf("expected invalid_arg for invalid enum, got %s", txt3)
	}

	// 4. Missing required field
	txt4 := callWithValidation(t, srv, "4", "navigate", map[string]any{})
	if !strings.Contains(txt4, `"isError":true`) || !strings.Contains(txt4, "invalid_arg") {
		t.Fatalf("expected invalid_arg for missing required 'url', got %s", txt4)
	}

	// 5. Nested array items enum validation (N17)
	txt5 := callWithValidation(t, srv, "5", "press_key", map[string]any{"key": "a", "modifiers": []string{"Bogus"}})
	if !strings.Contains(txt5, `"isError":true`) || !strings.Contains(txt5, "invalid_arg") {
		t.Fatalf("expected invalid_arg for nested invalid modifier, got %s", txt5)
	}
}
