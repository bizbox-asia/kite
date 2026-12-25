package mcp

import (
	"strings"
	"testing"
)

var originalToolNames = map[string]bool{
	"navigate": true, "snapshot": true, "list_frames": true, "evaluate": true,
	"click": true, "fill": true, "get_attribute": true, "get_css_styles": true,
	"expect": true, "find": true, "read": true, "grep": true, "wait": true,
	"tabs": true, "get_cookies": true, "set_cookies": true,
	"local_storage": true, "session_storage": true,
	"save_state": true, "load_state": true,
	"route": true, "unroute": true, "list_routes": true,
	"screenshot": true, "pdf": true,
	"trace_start": true, "trace_stop": true, "trace_analyze": true, "trace_export": true,
	"screencast_start": true, "screencast_stop": true,
	"heap_snapshot": true, "lighthouse_audit": true,
	"list_network_requests": true, "get_network_request": true,
	"list_console_messages": true,
	"go_back":               true, "go_forward": true, "reload": true,
	"press_key": true, "key_down": true, "key_up": true,
	"mouse": true, "drop": true, "select_option": true,
	"hover": true, "scroll": true, "drag": true,
	"handle_dialog": true, "upload_file": true, "get_html": true,
	"clear_cookies": true, "fill_form": true, "resize": true,
	"emulate": true, "close_browser": true,
}

func TestToolAnnotationsComplete(t *testing.T) {
	defs := toolDefs()
	if len(defs) != 70 {
		t.Fatalf("tools = %d, want 70", len(defs))
	}
	for _, d := range defs {
		if d.Title == "" {
			t.Errorf("tool %q has empty title", d.Name)
		}
		if d.Annotations == nil {
			t.Errorf("tool %q has nil annotations", d.Name)
		}
	}
	if err := validateToolDefs(defs); err != nil {
		t.Fatalf("validateToolDefs: %v", err)
	}
}

func TestToolAnnotationClassification(t *testing.T) {
	readOnly := map[string]bool{
		"snapshot": true, "read": true, "find": true, "grep": true, "expect": true,
		"wait": true, "get_html": true, "get_attribute": true, "get_css_styles": true,
		"get_cookies": true, "list_frames": true, "list_routes": true,
		"list_network_requests": true, "get_network_request": true,
		"list_console_messages": true, "trace_analyze": true,
	}
	destructive := map[string]bool{
		"close_browser": true, "clear_cookies": true, "unroute": true,
		"upload_file": true, "drag": true, "drop": true, "evaluate": true,
		"handle_dialog": true, "load_state": true, "tabs": true,
	}
	idempotent := map[string]bool{
		"resize": true, "emulate": true, "route": true, "set_cookies": true,
		"local_storage": true, "session_storage": true,
	}
	local := map[string]bool{
		"trace_analyze": true, "trace_export": true, "route": true, "unroute": true,
		"list_routes": true, "resize": true, "emulate": true,
	}
	counts := map[string]int{}
	byName := map[string]Tool{}
	for _, d := range toolDefs() {
		byName[d.Name] = d
	}
	for name := range originalToolNames {
		d := byName[name]
		if d.Annotations == nil {
			t.Fatalf("tool %q missing annotations", name)
		}
		a := d.Annotations
		if a.ReadOnlyHint != readOnly[name] {
			t.Errorf("%s readOnlyHint = %v, want %v", name, a.ReadOnlyHint, readOnly[name])
		}
		if a.DestructiveHint != destructive[name] {
			t.Errorf("%s destructiveHint = %v, want %v", name, a.DestructiveHint, destructive[name])
		}
		if a.IdempotentHint != idempotent[name] {
			t.Errorf("%s idempotentHint = %v, want %v", name, a.IdempotentHint, idempotent[name])
		}
		wantOpen := !local[name]
		if a.OpenWorldHint != wantOpen {
			t.Errorf("%s openWorldHint = %v, want %v", name, a.OpenWorldHint, wantOpen)
		}
		if a.ReadOnlyHint {
			counts["readOnly"]++
		}
		if a.DestructiveHint {
			counts["destructive"]++
		}
		if a.IdempotentHint {
			counts["idempotent"]++
		}
	}
	if counts["readOnly"] != 16 || counts["destructive"] != 10 || counts["idempotent"] != 6 {
		t.Fatalf("original counts = %+v, want readOnly=16 destructive=10 idempotent=6", counts)
	}
	act := byName["act"].Annotations
	if act == nil || act.ReadOnlyHint || act.DestructiveHint || act.IdempotentHint || !act.OpenWorldHint {
		t.Errorf("act annotations = %+v", act)
	}
	show := byName["profile_show"].Annotations
	if show == nil || !show.ReadOnlyHint || show.OpenWorldHint {
		t.Errorf("profile_show annotations = %+v", show)
	}
	create := byName["profile_create"].Annotations
	if create == nil || !create.DestructiveHint {
		t.Errorf("profile_create annotations = %+v", create)
	}
}

func TestMCPToolsAnnotations(t *testing.T) {
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	tools := listTools(t, h, 1)
	if len(tools) != 70 {
		t.Fatalf("tools = %d, want 70", len(tools))
	}
	counts := map[string]int{}
	byName := map[string]map[string]any{}
	for _, tool := range tools {
		name, _ := tool["name"].(string)
		byName[name] = tool
		title, _ := tool["title"].(string)
		if title == "" {
			t.Errorf("tool %q missing title", name)
		}
		ann, ok := tool["annotations"].(map[string]any)
		if !ok {
			t.Errorf("tool %q missing annotations object", name)
			continue
		}
		for _, key := range []string{"readOnlyHint", "destructiveHint", "idempotentHint", "openWorldHint"} {
			if _, ok := ann[key].(bool); !ok {
				t.Errorf("tool %q annotation %s missing or not bool", name, key)
			}
		}
		if ro, _ := ann["readOnlyHint"].(bool); ro {
			counts["readOnly"]++
		}
		if de, _ := ann["destructiveHint"].(bool); de {
			counts["destructive"]++
		}
		if id, _ := ann["idempotentHint"].(bool); id {
			counts["idempotent"]++
		}
	}
	if counts["readOnly"] != 22 || counts["destructive"] != 13 || counts["idempotent"] != 6 {
		t.Fatalf("annotation counts = %+v, want readOnly=22 destructive=13 idempotent=6", counts)
	}
	ann := func(name string) map[string]any {
		a, _ := byName[name]["annotations"].(map[string]any)
		return a
	}
	if ann("snapshot")["readOnlyHint"] != true {
		t.Error("snapshot.readOnlyHint != true")
	}
	if ann("close_browser")["destructiveHint"] != true {
		t.Error("close_browser.destructiveHint != true")
	}
	if ann("navigate")["openWorldHint"] != true {
		t.Error("navigate.openWorldHint != true")
	}
	if ann("tabs")["destructiveHint"] != true {
		t.Error("tabs.destructiveHint != true")
	}
}

func TestToolAnnotationsValidation(t *testing.T) {
	defs := toolDefs()
	bad := make([]Tool, len(defs))
	copy(bad, defs)
	for i := range bad {
		if bad[i].Name == "snapshot" {
			bad[i].Annotations = nil
		}
	}
	err := validateToolDefs(bad)
	if err == nil || !strings.Contains(err.Error(), "snapshot") {
		t.Fatalf("missing annotation error = %v", err)
	}
	withFake := append(append([]Tool{}, defs...), Tool{
		Name: "fake_tool", Description: "x", InputSchema: map[string]any{"type": "object"},
	})
	err = validateToolDefs(withFake)
	if err == nil || !strings.Contains(err.Error(), "fake_tool") {
		t.Fatalf("fake_tool validation error = %v", err)
	}
}
