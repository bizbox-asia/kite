package mcp

import (
	"strings"
	"testing"
)

func TestMCPReadSnapshotVisibility(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/visibility"})

	md := callOKText(t, h, 2, "read", map[string]any{})
	for _, want := range []string{"HiddenAnswer", "Sign in"} {
		if !strings.Contains(md, want) {
			t.Errorf("read {} missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "Secret") {
		t.Errorf("read {} leaked hidden Secret:\n%s", md)
	}
	omit := callOKText(t, h, 3, "read", map[string]any{"closed_details": "omit"})
	if strings.Contains(omit, "HiddenAnswer") {
		t.Errorf("read closed_details=omit leaked HiddenAnswer:\n%s", omit)
	}
	hidden := callOKText(t, h, 4, "read", map[string]any{"include_hidden": true})
	if !strings.Contains(hidden, "Secret") {
		t.Errorf("read include_hidden missing Secret:\n%s", hidden)
	}

	snap := callOKText(t, h, 5, "snapshot", map[string]any{})
	if !strings.Contains(snap, `link "Sign in"`) || strings.Contains(snap, "Secret button") {
		t.Errorf("snapshot {} wrong:\n%s", snap)
	}
	snapOmit := callOKText(t, h, 6, "snapshot", map[string]any{"closed_details": "omit"})
	if strings.Contains(snapOmit, `button "Answer button"`) {
		t.Errorf("snapshot closed_details=omit leaked Answer button:\n%s", snapOmit)
	}
	snapHidden := callOKText(t, h, 7, "snapshot", map[string]any{"include_hidden": true})
	if !strings.Contains(snapHidden, `button "Secret button"`) {
		t.Errorf("snapshot include_hidden missing Secret button:\n%s", snapHidden)
	}

	tools := listTools(t, h, 8)
	for _, name := range []string{"read", "snapshot"} {
		tool := toolByName(tools, name)
		if tool == nil {
			t.Fatalf("tool %s missing", name)
		}
		schema, _ := tool["inputSchema"].(map[string]any)
		props, _ := schema["properties"].(map[string]any)
		cd, _ := props["closed_details"].(map[string]any)
		if cd == nil {
			t.Errorf("%s has no closed_details property", name)
			continue
		}
		enumRaw, _ := cd["enum"].([]any)
		enum := make([]string, 0, len(enumRaw))
		for _, v := range enumRaw {
			enum = append(enum, v.(string))
		}
		if strings.Join(enum, ",") != "expand,mark,omit" {
			t.Errorf("%s closed_details enum = %v", name, enum)
		}
		ih, _ := props["include_hidden"].(map[string]any)
		if ih == nil || ih["type"] != "boolean" {
			t.Errorf("%s include_hidden = %+v", name, ih)
		}
	}
}
