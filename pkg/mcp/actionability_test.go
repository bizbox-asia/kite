package mcp

import (
	"strings"
	"testing"
)

func TestMCPClickOcclusionForce(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/occlusion"})
	snap := callOKText(t, h, 2, "snapshot", map[string]any{})
	ref := refFor(t, snap, `button "Target"`)

	msg := callErrorText(t, h, 3, "click", map[string]any{"ref": ref, "timeout_ms": 300})
	if !strings.Contains(msg, "obscured") {
		t.Fatalf("click error = %q", msg)
	}
	if msg := callErrorText(t, h, 4, "hover", map[string]any{"ref": ref, "timeout_ms": 300}); !strings.Contains(msg, "obscured") {
		t.Fatalf("hover error = %q", msg)
	}
	if got := callOKText(t, h, 5, "click", map[string]any{"ref": ref, "force": true}); got != "Clicked "+ref {
		t.Fatalf("force click = %q", got)
	}
	if got := callOKText(t, h, 6, "evaluate", map[string]any{"script": "JSON.stringify([window.__targetClicks, window.__overlayClicks])"}); got != "[0,1]" {
		t.Fatalf("counters = %q, want [0,1]", got)
	}
	tools := listTools(t, h, 7)
	click := toolByName(tools, "click")
	schema, _ := click["inputSchema"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	force, _ := props["force"].(map[string]any)
	if force == nil || force["type"] != "boolean" {
		t.Fatalf("click force schema = %+v", force)
	}
	if got := callOKText(t, h, 8, "evaluate", map[string]any{"script": "1+1"}); got != "2" {
		t.Fatalf("server not alive: %q", got)
	}
}
