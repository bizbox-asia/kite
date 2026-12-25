package mcp

import (
	"strings"
	"testing"
)

func TestMCPKeyTools(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/keys"})
	if got := callOKText(t, h, 2, "key_down", map[string]any{"key": "Shift"}); got != "Key event sent: Shift" {
		t.Fatalf("key_down = %q", got)
	}
	if got := callOKText(t, h, 3, "key_down", map[string]any{"key": "a"}); got != "Key event sent: a" {
		t.Fatalf("key_down a = %q", got)
	}
	if got := callOKText(t, h, 4, "key_up", map[string]any{"key": "a"}); got != "Key event sent: a" {
		t.Fatalf("key_up a = %q", got)
	}
	if got := callOKText(t, h, 5, "key_up", map[string]any{"key": "Shift"}); got != "Key event sent: Shift" {
		t.Fatalf("key_up Shift = %q", got)
	}
	if got := callOKText(t, h, 6, "press_key", map[string]any{"key": "Control+a"}); got != "Pressed Control+a" {
		t.Fatalf("press_key = %q", got)
	}
	ev := callOKText(t, h, 7, "evaluate", map[string]any{"script": "JSON.stringify(window.__ev)"})
	for _, want := range []string{`down:a:KeyA:ctrl=0:shift=1`, `down:a:KeyA:ctrl=1:shift=0`} {
		if !strings.Contains(ev, want) {
			t.Errorf("events missing %q: %s", want, ev)
		}
	}
}

func TestMCPKeyToolValidation(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/keys"})
	tools := listTools(t, h, 2)
	for _, name := range []string{"press_key", "key_down", "key_up"} {
		tool := toolByName(tools, name)
		if tool == nil {
			t.Fatalf("tool %s missing", name)
		}
		schema, _ := tool["inputSchema"].(map[string]any)
		props, _ := schema["properties"].(map[string]any)
		mods, _ := props["modifiers"].(map[string]any)
		if mods == nil || mods["type"] != "array" {
			t.Errorf("%s modifiers schema = %+v", name, mods)
			continue
		}
		items, _ := mods["items"].(map[string]any)
		enum, _ := items["enum"].([]any)
		got := make([]string, 0, len(enum))
		for _, v := range enum {
			got = append(got, v.(string))
		}
		if strings.Join(got, ",") != "Alt,Control,Meta,Shift" {
			t.Errorf("%s modifiers enum = %v", name, got)
		}
	}
	if msg := callErrorText(t, h, 3, "press_key", map[string]any{"key": "Hyper+a"}); !strings.Contains(strings.ToLower(msg), "unknown") {
		t.Errorf("Hyper+a error = %q", msg)
	}
	if msg := callErrorText(t, h, 4, "key_down", map[string]any{"key": "a", "modifiers": []string{"Hyper"}}); !strings.Contains(strings.ToLower(msg), "unknown") {
		t.Errorf("Hyper modifier error = %q", msg)
	}
	if got := callOKText(t, h, 5, "evaluate", map[string]any{"script": "1+1"}); got != "2" {
		t.Fatalf("server not alive: %q", got)
	}
}
