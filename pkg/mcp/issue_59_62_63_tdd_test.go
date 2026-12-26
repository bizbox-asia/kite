package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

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
