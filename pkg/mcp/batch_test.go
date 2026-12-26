package mcp

import (
	"strings"
	"testing"
)

func TestBatchStopOnErrorAndStepLimit(t *testing.T) {
	h, baseURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": baseURL})

	// stop_on_error defaults to true: execution stops at the failing step.
	res := h.call(2, "batch", map[string]any{
		"steps": []any{
			map[string]any{"tool": "fill", "args": map[string]any{"selector": "#q", "value": "first"}},
			map[string]any{"tool": "expect", "args": map[string]any{"selector": ".missing", "timeout_ms": 100}},
			map[string]any{"tool": "fill", "args": map[string]any{"selector": "#q", "value": "third"}},
		},
		"snapshot": false,
	})
	if !h.isError(res) {
		t.Fatal("expected batch with failing step to return isError=true")
	}
	sc, _ := res["result"].(map[string]any)["structuredContent"].(map[string]any)
	steps, _ := sc["steps"].([]any)
	if len(steps) != 2 {
		t.Fatalf("stop_on_error=true ran %d steps, want 2 (stopped at failure)", len(steps))
	}
	if ok, _ := steps[0].(map[string]any)["ok"].(bool); !ok {
		t.Fatalf("first step should succeed: %+v", steps[0])
	}
	if ok, _ := steps[1].(map[string]any)["ok"].(bool); ok {
		t.Fatalf("second step should fail: %+v", steps[1])
	}
	if got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "document.getElementById('q').value"}); got != "first" {
		t.Fatalf("input value after stopped batch = %q, want first", got)
	}

	// stop_on_error=false keeps going after a failure.
	res2 := h.call(4, "batch", map[string]any{
		"steps": []any{
			map[string]any{"tool": "fill", "args": map[string]any{"selector": "#q", "value": "second"}},
			map[string]any{"tool": "expect", "args": map[string]any{"selector": ".missing", "timeout_ms": 100}},
			map[string]any{"tool": "fill", "args": map[string]any{"selector": "#q", "value": "final"}},
		},
		"stop_on_error": false,
		"snapshot_mode": "none",
	})
	if !h.isError(res2) {
		t.Fatal("expected batch with failing step to return isError=true")
	}
	sc2, _ := res2["result"].(map[string]any)["structuredContent"].(map[string]any)
	steps2, _ := sc2["steps"].([]any)
	if len(steps2) != 3 {
		t.Fatalf("stop_on_error=false ran %d steps, want 3", len(steps2))
	}
	if got := callOKText(t, h, 5, "evaluate", map[string]any{"script": "document.getElementById('q').value"}); got != "final" {
		t.Fatalf("input value after continue batch = %q, want final", got)
	}
	if snap, _ := sc2["snapshot"].(string); snap != "" {
		t.Fatalf("snapshot_mode=none produced snapshot: %q", snap)
	}

	// 26 steps exceeds the limit.
	many := make([]any, 26)
	for i := range many {
		many[i] = map[string]any{"tool": "wait", "args": map[string]any{"time": 0}}
	}
	if res := h.call(6, "batch", map[string]any{"steps": many}); !h.isError(res) || !strings.Contains(h.text(res), "1..25") {
		t.Fatalf("batch with 26 steps = isError=%v text=%q, want 1..25 error", h.isError(res), h.text(res))
	}
	// Empty steps rejected.
	if res := h.call(7, "batch", map[string]any{"steps": []any{}}); !h.isError(res) {
		t.Fatal("batch with empty steps should error")
	}
}
