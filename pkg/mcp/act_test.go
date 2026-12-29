package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

type actJSON struct {
	Action   string `json:"action"`
	Result   string `json:"result"`
	ExpectOK bool   `json:"expectOk"`
	Snapshot string `json:"snapshot"`
	Diff     string `json:"diff"`
}

func TestMCPActOneCall(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/act"})
	snap := callOKText(t, h, 2, "snapshot", map[string]any{})
	ref := refFor(t, snap, `button "Go"`)
	start := time.Now()
	text := callOKText(t, h, 3, "act", map[string]any{
		"action": "click", "ref": ref,
		"expect":     map[string]any{"selector": ".toast"},
		"timeout_ms": 3000,
	})
	elapsed := time.Since(start)
	var res actJSON
	if err := json.Unmarshal([]byte(text), &res); err != nil {
		t.Fatalf("act json: %v (%s)", err, text)
	}
	if res.Action != "click" || !res.ExpectOK || res.Result != "Clicked "+ref {
		t.Fatalf("act result = %+v", res)
	}
	if !strings.Contains(res.Snapshot, `button "Saved"`) || !strings.Contains(res.Diff, "Saved") {
		t.Fatalf("snapshot/diff missing Saved: %+v", res)
	}
	if elapsed < 140*time.Millisecond || elapsed >= 3*time.Second {
		t.Fatalf("act elapsed = %s", elapsed)
	}
}

func TestMCPActExpectFailure(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/act"})
	snap := callOKText(t, h, 2, "snapshot", map[string]any{})
	ref := refFor(t, snap, `button "Go"`)
	msg := callErrorText(t, h, 3, "act", map[string]any{
		"action": "click", "ref": ref,
		"expect":     map[string]any{"selector": ".never"},
		"timeout_ms": 400,
	})
	for _, want := range []string{".never", "expect"} {
		if !strings.Contains(msg, want) {
			t.Errorf("act error %q missing %q", msg, want)
		}
	}
	if !strings.Contains(msg, "diff") && !strings.Contains(msg, "Snapshot") && !strings.Contains(msg, "Saved") {
		t.Errorf("act error lacks debug diff/snapshot: %q", msg)
	}
	if got := callOKText(t, h, 4, "evaluate", map[string]any{"script": "2+2"}); got != "4" {
		t.Fatalf("server not alive: %q", got)
	}
}

func TestMCPActSchemaAndValidation(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/act"})
	tools := listTools(t, h, 2)
	act := toolByName(tools, "act")
	if act == nil {
		t.Fatal("act tool missing")
	}
	schema, _ := act["inputSchema"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	for _, key := range []string{"action", "ref", "value", "expect", "timeout_ms", "snapshot", "max_chars"} {
		if props[key] == nil {
			t.Errorf("act schema missing property %q", key)
		}
	}
	actionProp, _ := props["action"].(map[string]any)
	enumRaw, _ := actionProp["enum"].([]any)
	enum := make([]string, 0, len(enumRaw))
	for _, v := range enumRaw {
		enum = append(enum, v.(string))
	}
	if strings.Join(enum, ",") != "click,fill,press,select,check,uncheck,toggle,choose" {
		t.Errorf("act action enum = %v", enum)
	}
	expectProp, _ := props["expect"].(map[string]any)
	expectProps, _ := expectProp["properties"].(map[string]any)
	for _, key := range []string{"selector", "text", "count", "value"} {
		if expectProps[key] == nil {
			t.Errorf("act expect schema missing %q", key)
		}
	}
	callErrorText(t, h, 3, "act", map[string]any{"action": "nope"})
	callErrorText(t, h, 4, "act", map[string]any{"action": "click"})
	callErrorText(t, h, 5, "act", map[string]any{"action": "click", "ref": "e999", "timeout_ms": 150})

	snap := callOKText(t, h, 6, "snapshot", map[string]any{})
	ref := refFor(t, snap, `button "Go"`)
	noSnap := callOKText(t, h, 7, "act", map[string]any{"action": "click", "ref": ref, "snapshot": false})
	var res actJSON
	if err := json.Unmarshal([]byte(noSnap), &res); err != nil {
		t.Fatal(err)
	}
	if res.Snapshot != "" {
		t.Fatalf("snapshot:false returned snapshot: %q", res.Snapshot)
	}
	truncatedText := callOKText(t, h, 8, "act", map[string]any{"action": "click", "ref": ref, "max_chars": 20})
	var trunc actJSON
	if err := json.Unmarshal([]byte(truncatedText), &trunc); err != nil {
		t.Fatal(err)
	}
	if trunc.Snapshot == "" || len([]rune(trunc.Snapshot)) > 20+len([]rune("…[truncated]")) {
		t.Fatalf("truncated snapshot rune len = %d (text %q)", len([]rune(trunc.Snapshot)), trunc.Snapshot)
	}
}
