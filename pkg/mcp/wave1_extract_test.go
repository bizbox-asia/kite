package mcp

import (
	"strings"
	"testing"
)

func TestOutputDeliveryParamsAcceptedByValidation(t *testing.T) {
	defs := toolDefs()
	byName := make(map[string]Tool, len(defs))
	for _, d := range defs {
		byName[d.Name] = d
	}
	tools := []string{
		"extract", "grep", "get_html", "observe",
		"list_console_messages", "list_network_requests",
		"get_network_request", "fingerprint_report",
		"clipboard", "evaluate", "evaluate_batch",
	}
	for _, name := range tools {
		tool, ok := byName[name]
		if !ok {
			t.Fatalf("missing tool %q", name)
		}
		args := map[string]any{
			"save_to":    "out.txt",
			"max_inline": 2048.0,
			"offset":     0.0,
			"max_chars":  500.0,
		}
		switch name {
		case "grep":
			args["pattern"] = "foo"
		case "get_network_request":
			args["id"] = "req-1"
		case "clipboard":
			args["action"] = "read"
		case "evaluate":
			args["script"] = "1+1"
		case "evaluate_batch":
			args["scripts"] = []any{"1+1"}
		}
		if err := validateToolArgs(tool, args); err != nil {
			t.Errorf("%s rejected outputDeliveryProps: %v", name, err)
		}
	}
	if err := validateToolArgs(byName["extract"], map[string]any{"mode": "tables", "max_inline": 512.0}); err == nil {
		t.Errorf("expected extract max_inline=512 to fail validation")
	}
}

func TestToolOutputSchemaPublished(t *testing.T) {
	h, _ := newHarness(t)
	h.initialize()
	h.send(map[string]any{"jsonrpc": "2.0", "id": 10, "method": "tools/list"})
	resp := h.recv()
	result, _ := resp["result"].(map[string]any)
	rawTools, _ := result["tools"].([]any)

	need := map[string]bool{
		"extract":        false,
		"read":           false,
		"grep":           false,
		"snapshot":       false,
		"evaluate":       false,
		"evaluate_batch": false,
		"observe":        false,
	}
	for _, item := range rawTools {
		tl, _ := item.(map[string]any)
		name, _ := tl["name"].(string)
		if _, ok := need[name]; ok {
			osMap, _ := tl["outputSchema"].(map[string]any)
			if len(osMap) == 0 || osMap["type"] != "object" {
				t.Errorf("tool %q missing valid outputSchema: %#v", name, tl["outputSchema"])
			}
			need[name] = true
		}
	}
	for name, seen := range need {
		if !seen {
			t.Errorf("tool %q missing from tools/list", name)
		}
	}
}

func TestExtractSaveToAndEvaluateDeliverTextOutput(t *testing.T) {
	h, baseURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": baseURL + "/tables"})

	res := h.call(2, "extract", map[string]any{
		"mode":    "tables",
		"save_to": "tables.json",
	})
	if h.isError(res) {
		t.Fatalf("extract save_to failed: %v", h.text(res))
	}
	rMap, _ := res["result"].(map[string]any)
	sc, _ := rMap["structuredContent"].(map[string]any)
	if sc["saved_to"] == nil {
		t.Fatalf("expected structuredContent.saved_to, got %#v", rMap["structuredContent"])
	}

	esc := h.call(3, "extract", map[string]any{
		"mode":    "tables",
		"save_to": "../escape.json",
	})
	if !h.isError(esc) {
		t.Fatalf("expected path escape error")
	}

	ev := h.call(4, "evaluate", map[string]any{
		"script":     "() => 'x'.repeat(5000)",
		"max_inline": 1024,
	})
	if h.isError(ev) {
		t.Fatalf("evaluate failed: %s", h.text(ev))
	}
	if !strings.Contains(h.text(ev), "Saved to ") {
		t.Fatalf("expected auto-save message, got %q", h.text(ev))
	}
	evMap, _ := ev["result"].(map[string]any)
	evSC, _ := evMap["structuredContent"].(map[string]any)
	if evSC["truncated"] != true {
		t.Fatalf("expected truncated structuredContent, got %#v", evMap["structuredContent"])
	}
}
