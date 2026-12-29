package mcp

import (
	"encoding/json"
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

func TestIssue62MCPEvaluateFrame(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/frames"})
	callOKText(t, h, 2, "list_frames", map[string]any{})
	got := callOKText(t, h, 3, "evaluate", map[string]any{
		"frame":  "f1",
		"script": "document.querySelector('#fi').placeholder",
	})
	if got != "Frame field" {
		t.Fatalf("evaluate frame f1 = %q, want Frame field", got)
	}
	msg := callErrorText(t, h, 4, "evaluate", map[string]any{"frame": "f99", "script": "1+1"})
	if !strings.Contains(msg, "not found") {
		t.Fatalf("unknown frame error = %q, want not found", msg)
	}
}

func TestIssue63MCPGrepMetadata(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/form"})
	raw := callOKText(t, h, 2, "grep", map[string]any{
		"pattern":  "Form",
		"metadata": true,
	})
	var matches []struct {
		Line   int    `json:"line"`
		Offset int    `json:"offset"`
		Text   string `json:"text"`
	}
	if err := json.Unmarshal([]byte(raw), &matches); err != nil {
		t.Fatalf("grep metadata json: %v (%s)", err, raw)
	}
	if len(matches) == 0 {
		t.Fatalf("grep metadata returned no matches: %s", raw)
	}
	found := false
	for _, m := range matches {
		if strings.Contains(m.Text, "Form") {
			found = true
			if m.Line <= 0 || m.Offset < 0 {
				t.Errorf("grep metadata = %+v, want line > 0 and offset >= 0", m)
			}
		}
	}
	if !found {
		t.Fatalf("grep metadata missing Form match: %s", raw)
	}
	plain := callOKText(t, h, 3, "grep", map[string]any{"pattern": "Form"})
	var lines []string
	if err := json.Unmarshal([]byte(plain), &lines); err != nil {
		t.Fatalf("grep default output is not []string: %v (%s)", err, plain)
	}
	if len(lines) == 0 {
		t.Fatalf("grep default output empty: %s", plain)
	}
}
