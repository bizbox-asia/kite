package mcp

import (
	"strings"
	"testing"
)

func TestMCPPasswordMasking(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/password"})
	snap := callOKText(t, h, 2, "snapshot", map[string]any{})
	if strings.Contains(snap, "hunter2") {
		t.Fatalf("snapshot leaked hunter2: %s", snap)
	}
	ref := refFor(t, snap, `textbox "Password"`)
	if got := callOKText(t, h, 3, "get_attribute", map[string]any{"ref": ref, "name": "value"}); got != "[redacted]" {
		t.Fatalf("initial get_attribute = %q", got)
	}
	callOKText(t, h, 4, "fill", map[string]any{"ref": ref, "value": "topsecret"})
	snap2 := callOKText(t, h, 5, "snapshot", map[string]any{})
	if strings.Contains(snap2, "hunter2") || strings.Contains(snap2, "topsecret") {
		t.Fatalf("snapshot after fill leaked password: %s", snap2)
	}
	ref2 := refFor(t, snap2, `textbox "Password"`)
	if got := callOKText(t, h, 6, "get_attribute", map[string]any{"ref": ref2, "name": "value"}); got != "[redacted]" {
		t.Fatalf("get_attribute after fill = %q", got)
	}
	if got := callOKText(t, h, 7, "evaluate", map[string]any{"script": "document.getElementById('pw').value"}); got != "topsecret" {
		t.Fatalf("DOM value = %q", got)
	}
	if got := callOKText(t, h, 8, "evaluate", map[string]any{"script": "1+1"}); got != "2" {
		t.Fatalf("server not alive: %q", got)
	}
}

func TestMCPPasswordMaskingIncludeSecrets(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root, IncludeSecrets: true})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/password"})
	snap := callOKText(t, h, 2, "snapshot", map[string]any{})
	if !strings.Contains(snap, "hunter2") {
		t.Fatalf("IncludeSecrets snapshot missing hunter2: %s", snap)
	}
	ref := refFor(t, snap, `textbox "Password"`)
	if got := callOKText(t, h, 3, "get_attribute", map[string]any{"ref": ref, "name": "value"}); got != "hunter2" {
		t.Fatalf("IncludeSecrets get_attribute = %q, want hunter2", got)
	}
}
