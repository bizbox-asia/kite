package mcp

import (
	"strings"
	"testing"
	"time"
)

func TestMCPWaitValidation(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})

	for i, args := range []map[string]any{
		{"time": 0.2, "selector": "#x"},
		{"time": 0.2, "state": "visible", "selector": "#x"},
	} {
		msg := callErrorText(t, h, 10+i, "wait", args)
		if !strings.Contains(msg, "time") || !strings.Contains(msg, "cannot be combined") {
			t.Errorf("time combo error = %q", msg)
		}
	}
	if got := callOKText(t, h, 20, "wait", map[string]any{"time": 0.2}); got != "Waited 200ms" {
		t.Errorf("time-only wait = %q", got)
	}
	if msg := callErrorText(t, h, 21, "wait", map[string]any{}); !strings.Contains(msg, "wait requires") {
		t.Errorf("empty wait error = %q", msg)
	}
	if msg := callErrorText(t, h, 22, "wait", map[string]any{"state": "visible"}); !strings.Contains(msg, "state requires selector") {
		t.Errorf("state without selector error = %q", msg)
	}
	if msg := callErrorText(t, h, 23, "wait", map[string]any{"selector": "#x", "state": "bogus"}); !strings.Contains(msg, "state") || !strings.Contains(msg, "bogus") {
		t.Errorf("bogus state error = %q", msg)
	}
	if msg := callErrorText(t, h, 24, "wait", map[string]any{"selector": "#x", "text_hidden": true}); !strings.Contains(msg, "text") {
		t.Errorf("text_hidden without text error = %q", msg)
	}
	if got := callOKText(t, h, 25, "wait", map[string]any{"text": "NotThere", "text_hidden": true, "timeout_ms": 300}); got != "Wait succeeded" {
		t.Errorf("valid text_hidden wait = %q", got)
	}
}

func TestMCPWaitURLAndTextHidden(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/url-text"})
	callErrorText(t, h, 2, "wait", map[string]any{"url": "/next", "timeout_ms": 300})
	callOKText(t, h, 3, "evaluate", map[string]any{"script": "setTimeout(() => history.pushState({}, '', '/next'), 100)"})
	if got := callOKText(t, h, 4, "wait", map[string]any{"url": "/next", "timeout_ms": 2000}); got != "Wait succeeded" {
		t.Fatalf("url wait = %q", got)
	}
	callErrorText(t, h, 5, "wait", map[string]any{"text": "Loading", "text_hidden": true, "timeout_ms": 300})
	callOKText(t, h, 6, "evaluate", map[string]any{"script": "setTimeout(() => document.getElementById('loading').remove(), 100)"})
	if got := callOKText(t, h, 7, "wait", map[string]any{"text": "Loading", "text_hidden": true, "timeout_ms": 2000}); got != "Wait succeeded" {
		t.Fatalf("text_hidden wait = %q", got)
	}
	if got := callOKText(t, h, 8, "wait", map[string]any{"text": "NotThere", "text_hidden": true, "timeout_ms": 300}); got != "Wait succeeded" {
		t.Fatalf("text_hidden absent wait = %q", got)
	}
}

func TestMCPWaitDeepShadowAndFrame(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/deep"})
	if got := callOKText(t, h, 2, "wait", map[string]any{"selector": "#deep", "state": "visible", "timeout_ms": 2000}); got != "Wait succeeded" {
		t.Fatalf("deep shadow wait = %q", got)
	}
	callOKText(t, h, 3, "navigate", map[string]any{"url": srvURL + "/frames"})
	if got := callOKText(t, h, 4, "wait", map[string]any{"selector": "#fi", "frame": "f1", "state": "visible", "timeout_ms": 2000}); got != "Wait succeeded" {
		t.Fatalf("frame wait = %q", got)
	}
	callErrorText(t, h, 5, "wait", map[string]any{"selector": "#fi", "state": "visible", "timeout_ms": 300})
}

func TestMCPWaitStable(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/stable"})
	start := time.Now()
	if got := callOKText(t, h, 2, "wait", map[string]any{"selector": "#stable", "state": "stable", "timeout_ms": 3000}); got != "Wait succeeded" {
		t.Fatalf("stable wait = %q", got)
	}
	if elapsed := time.Since(start); elapsed < 400*time.Millisecond {
		t.Fatalf("stable returned while element was moving: %s", elapsed)
	}
}
