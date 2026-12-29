package mcp

import "fmt"

var toolTitles = map[string]string{
	"navigate":              "Navigate to URL",
	"snapshot":              "Snapshot page",
	"list_frames":           "List frames",
	"evaluate":              "Evaluate JavaScript",
	"evaluate_batch":        "Evaluate JavaScript batch",
	"click":                 "Click element",
	"fill":                  "Fill input",
	"type":                  "Type text",
	"get_attribute":         "Get attribute",
	"get_css_styles":        "Get CSS styles",
	"expect":                "Expect page state",
	"find":                  "Find in snapshot",
	"read":                  "Read page as markdown",
	"extract":               "Extract structured data",
	"grep":                  "Grep page text",
	"wait":                  "Wait for condition",
	"human_pause":           "Human reading pause",
	"tabs":                  "Manage tabs",
	"get_cookies":           "Get cookies",
	"set_cookies":           "Set cookies",
	"local_storage":         "Local storage",
	"session_storage":       "Session storage",
	"save_state":            "Save storage state",
	"load_state":            "Load storage state",
	"route":                 "Mock network route",
	"unroute":               "Remove network route",
	"list_routes":           "List routes",
	"screenshot":            "Capture screenshot",
	"pdf":                   "Print page to PDF",
	"trace_start":           "Start trace",
	"trace_stop":            "Stop trace",
	"trace_analyze":         "Analyze trace",
	"trace_export":          "Export trace",
	"screencast_start":      "Start screencast",
	"screencast_stop":       "Stop screencast",
	"heap_snapshot":         "Capture heap snapshot",
	"lighthouse_audit":      "Run Lighthouse audit",
	"list_network_requests": "List network requests",
	"get_network_request":   "Get network request",
	"list_console_messages": "List console messages and errors",
	"go_back":               "Go back",
	"go_forward":            "Go forward",
	"reload":                "Reload page",
	"press_key":             "Press key",
	"key_down":              "Key down",
	"key_up":                "Key up",
	"mouse":                 "Mouse event",
	"drop":                  "Drop files or text",
	"select_option":         "Select option",
	"hover":                 "Hover element",
	"scroll":                "Scroll page or element",
	"drag":                  "Drag element",
	"handle_dialog":         "Handle dialog",
	"upload_file":           "Upload files",
	"get_html":              "Get HTML",
	"clear_cookies":         "Clear cookies",
	"fill_form":             "Fill form",
	"resize":                "Resize viewport",
	"emulate":               "Emulate device or network",
	"permissions":           "Manage browser permissions",
	"clipboard":             "Read or write clipboard",
	"observe":               "Observe unified telemetry",
	"close_browser":         "Close browser",
	"act":                   "Act on page and verify",
	"profile_create":        "Create profile",
	"profile_show":          "Show profile",
	"profile_export":        "Export profile",
	"profile_list":          "List profiles",
	"export_har":            "Export HAR",
	"performance_metrics":   "Get performance metrics",
	"downloads":             "Manage downloads",
	"fingerprint_report":    "Get fingerprint report",
	"behavior_probe":        "Probe behavioral trust",
	"session":               "Manage browser sessions",
	"check_challenge":       "Check bot challenge",
	"diagnose":              "Diagnose page state",
	"handoff":               "Handoff to human",
	"kite_capabilities":     "Kite capabilities",
	"web_vitals":            "Get Web Vitals",
	"run_flow":              "Run tool flow",
	"batch":                 "Run action batch",
	"dismiss_consent":       "Dismiss consent banner",
	"wait_idle":             "Wait for DOM and network idle",
	"parallel_tabs":         "Run tasks across parallel tabs",
	"scroll_collect":        "Collect infinite scroll list",
	"watch_extract":         "Diff extract against baseline",
	"download_assets":       "Download media assets",
}

var readOnlyTools = map[string]bool{
	"snapshot": true, "read": true, "extract": true, "find": true, "grep": true, "expect": true,
	"wait": true, "wait_idle": true, "get_html": true, "get_attribute": true, "get_css_styles": true,
	"get_cookies": true, "list_frames": true, "list_routes": true,
	"list_network_requests": true, "get_network_request": true,
	"list_console_messages": true, "trace_analyze": true,
	"profile_show": true, "profile_list": true,
	"performance_metrics": true, "fingerprint_report": true, "behavior_probe": true, "check_challenge": true, "web_vitals": true, "observe": true, "diagnose": true, "kite_capabilities": true, "handoff": true,
}

var destructiveTools = map[string]bool{
	"close_browser": true, "clear_cookies": true, "unroute": true,
	"upload_file": true, "drag": true, "drop": true, "evaluate": true, "evaluate_batch": true,
	"handle_dialog": true, "load_state": true, "tabs": true, "session": true,
	"profile_create": true, "clipboard": true, "permissions": true, "batch": true,
}

var idempotentTools = map[string]bool{
	"resize": true, "emulate": true, "route": true, "set_cookies": true,
	"local_storage": true, "session_storage": true,
}

var localWorldTools = map[string]bool{
	"human_pause": true, "behavior_probe": true, "trace_analyze": true, "trace_export": true, "export_har": true, "performance_metrics": true, "web_vitals": true, "downloads": true, "fingerprint_report": true, "check_challenge": true, "session": true, "route": true, "unroute": true, "kite_capabilities": true, "handoff": true,
	"list_routes": true, "resize": true, "emulate": true, "permissions": true, "clipboard": true,
	"profile_create": true, "profile_show": true, "profile_export": true, "profile_list": true,
}

func annotationsFor(name string) *ToolAnnotations {
	return &ToolAnnotations{
		ReadOnlyHint:    readOnlyTools[name],
		DestructiveHint: destructiveTools[name],
		IdempotentHint:  idempotentTools[name],
		OpenWorldHint:   !localWorldTools[name],
	}
}

func annotateTools(tools []Tool) {
	for i := range tools {
		t := &tools[i]
		if t.Title == "" {
			t.Title = toolTitles[t.Name]
		}
		if t.Annotations == nil {
			t.Annotations = annotationsFor(t.Name)
		}
	}
}

func validateToolDefs(tools []Tool) error {
	for _, t := range tools {
		if t.Name == "" {
			return fmt.Errorf("tool with empty name")
		}
		if t.Title == "" || t.Annotations == nil {
			return fmt.Errorf("tool %q is missing a title or annotations", t.Name)
		}
	}
	return nil
}

// ValidateToolDefs validates that every tool definition has a title and
// explicit annotations.
func ValidateToolDefs(tools []Tool) error { return validateToolDefs(tools) }
