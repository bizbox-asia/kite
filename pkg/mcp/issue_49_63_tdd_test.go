package mcp

import (
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestIssue50DeliverTextOutputDoesNotUseLimitAsMaxChars(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir()})
	data := `{"messages":["hello"],"errors":[]}`
	res := s.deliverTextOutput(map[string]any{"limit": float64(10)}, "console/auto.json", data)
	if res.IsError {
		t.Fatalf("deliverTextOutput error: %+v", res)
	}
	if got := res.Content[0].Text; got != data {
		t.Fatalf("deliverTextOutput(limit=10) returned %q, want full JSON %q (limit is an entry count, not max_chars)", got, data)
	}
}

func TestIssue50MaxCharsStillSlicesByRunes(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir()})
	data := `{"messages":["hello"],"errors":[]}`
	res := s.deliverTextOutput(map[string]any{"max_chars": float64(5)}, "console/auto.json", data)
	if res.IsError {
		t.Fatalf("deliverTextOutput error: %+v", res)
	}
	got := res.Content[0].Text
	if !strings.HasPrefix(got, `{"mes`) {
		t.Fatalf("max_chars=5 output = %q, want prefix %q", got, `{"mes`)
	}
	if !strings.Contains(got, "pass offset=5") {
		t.Fatalf("max_chars=5 output missing pagination footer: %q", got)
	}
}

func TestIssue51SetCookiesJSONStringAcceptedByValidation(t *testing.T) {
	s := New(Options{})
	tool, ok := s.toolByName("set_cookies")
	if !ok {
		t.Fatal("set_cookies tool missing")
	}
	if !strings.Contains(tool.Description, "JSON-encoded string") {
		t.Fatalf("test assumption broken: description = %q", tool.Description)
	}
	if err := validateToolArgs(tool, map[string]any{
		"cookies": `[{"name":"a","value":"b"}]`,
	}); err != nil {
		t.Fatalf("validateToolArgs rejected documented JSON-encoded string form: %v", err)
	}
	if err := validateToolArgs(tool, map[string]any{
		"cookies": []any{map[string]any{"name": "a", "value": "b"}},
	}); err != nil {
		t.Fatalf("validateToolArgs rejected array form: %v", err)
	}
	err := validateToolArgs(tool, map[string]any{"cookies": `[{"name":`})
	if err == nil {
		t.Fatal("validateToolArgs accepted malformed JSON string")
	}
	ke := kite.ClassifyError(err)
	if ke.Code != kite.ErrCodeInvalidArg {
		t.Fatalf("malformed JSON string code = %s, want %s (%v)", ke.Code, kite.ErrCodeInvalidArg, err)
	}
}
