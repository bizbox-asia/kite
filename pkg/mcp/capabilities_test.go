package mcp

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func decodeCapabilities(t *testing.T, tr ToolResult) map[string]any {
	t.Helper()
	if tr.IsError {
		t.Fatalf("kite_capabilities failed: %+v", tr)
	}
	if len(tr.Content) == 0 {
		t.Fatal("kite_capabilities returned no content")
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(tr.Content[0].Text), &out); err != nil {
		t.Fatalf("kite_capabilities text is not JSON: %v (%q)", err, tr.Content[0].Text)
	}
	if tr.StructuredContent == nil {
		t.Fatal("kite_capabilities missing structuredContent")
	}
	return out
}

func callCapabilitiesDirect(t *testing.T, s *Server) (map[string]any, string) {
	t.Helper()
	params, _ := json.Marshal(map[string]any{"name": "kite_capabilities", "arguments": map[string]any{}})
	resp := s.handle(context.Background(), request{JSONRPC: "2.0", ID: json.RawMessage("9"), Method: "tools/call", Params: params})
	if resp == nil || resp.Error != nil {
		t.Fatalf("tools/call kite_capabilities error: %+v", resp)
	}
	tr, ok := resp.Result.(ToolResult)
	if !ok {
		t.Fatalf("result type = %T, want ToolResult", resp.Result)
	}
	return decodeCapabilities(t, tr), tr.Content[0].Text
}

func TestKiteCapabilitiesReportsEffectiveConfiguration(t *testing.T) {
	outDir := t.TempDir()
	opts := Options{
		ServerVersion:   "test-1.2.3",
		OutputDir:       outDir,
		Toolset:         "scrape",
		MaxSessions:     2,
		AllowPrivateNet: true,
		Headless:        true,
		CallTimeout:     15 * time.Second,
		CDPEndpoint:     "ws://user:secretpass@127.0.0.1:9222/devtools/browser/x",
		Stderr:          io.Discard,
	}
	s := New(opts)

	initResp := s.handle(context.Background(), request{
		JSONRPC: "2.0", ID: json.RawMessage("1"), Method: "initialize",
		Params: json.RawMessage(`{"protocolVersion":"2024-11-05"}`),
	})
	initMap, _ := initResp.Result.(map[string]any)
	instructions, _ := initMap["instructions"].(string)
	if instructions == "" {
		t.Fatal("initialize.instructions is empty")
	}

	// tools/list gives the actual exposed tool names.
	listResp := s.handle(context.Background(), request{JSONRPC: "2.0", ID: json.RawMessage("2"), Method: "tools/list"})
	listMap, _ := listResp.Result.(map[string]any)
	var exposed []string
	switch tools := listMap["tools"].(type) {
	case []Tool:
		for _, td := range tools {
			exposed = append(exposed, td.Name)
		}
	default:
		raw, _ := json.Marshal(listMap["tools"])
		var defs []map[string]any
		if err := json.Unmarshal(raw, &defs); err != nil {
			t.Fatalf("decode tools/list: %v", err)
		}
		for _, d := range defs {
			name, _ := d["name"].(string)
			exposed = append(exposed, name)
		}
	}
	sort.Strings(exposed)

	cap, capText := callCapabilitiesDirect(t, s)
	if instructions != capText {
		t.Fatalf("initialize.instructions != kite_capabilities contents\ninstructions=%s\ncapabilities=%s", instructions, capText)
	}
	if strings.Contains(instructions, "secretpass") {
		t.Fatalf("secret leaked into capabilities/instructions: %s", instructions)
	}
	if cap["version"] != "test-1.2.3" {
		t.Fatalf("version = %#v, want test-1.2.3", cap["version"])
	}
	if cap["contract_version"] != float64(1) {
		t.Fatalf("contract_version = %#v, want 1", cap["contract_version"])
	}

	toolsets, _ := cap["toolsets"].(map[string]any)
	if toolsets["active"] != "scrape" {
		t.Fatalf("toolsets.active = %#v, want scrape", toolsets["active"])
	}
	var reported []string
	if arr, ok := toolsets["tools"].([]any); ok {
		for _, v := range arr {
			if name, ok := v.(string); ok {
				reported = append(reported, name)
			}
		}
	}
	sort.Strings(reported)
	if strings.Join(reported, ",") != strings.Join(exposed, ",") {
		t.Fatalf("reported tools = %v, exposed tools = %v", reported, exposed)
	}
	hasCap := false
	for _, name := range reported {
		if name == "kite_capabilities" {
			hasCap = true
		}
	}
	if !hasCap {
		t.Fatalf("scrape toolset missing kite_capabilities: %v", reported)
	}

	flags, _ := cap["flags"].(map[string]any)
	if flags["headless"] != true || flags["allow_private_net"] != true || flags["max_sessions"] != float64(2) ||
		flags["call_timeout"] != "15s" || flags["toolset"] != "scrape" {
		t.Fatalf("flags = %+v", flags)
	}
	if flags["attach_mode"] != true || flags["downloads"] != false || flags["include_secrets"] != false {
		t.Fatalf("extra flags = %+v", flags)
	}

	limits, _ := cap["limits"].(map[string]any)
	if limits["max_pages"] != float64(20) || limits["max_steps"] != float64(25) || limits["max_body_bytes"] != float64(65536) {
		t.Fatalf("limits = %+v", limits)
	}
	policy, _ := cap["policy"].(map[string]any)
	if policy["active"] != false {
		t.Fatalf("policy = %+v, want active=false", policy)
	}
	paths, _ := cap["paths"].(map[string]any)
	if got, _ := paths["output_dir"].(string); filepath.Clean(got) != filepath.Clean(outDir) {
		t.Fatalf("paths.output_dir = %q, want %q", got, outDir)
	}
	if got, _ := paths["profile_root"].(string); got == "" {
		t.Fatal("paths.profile_root is empty")
	}
}

func TestKiteCapabilitiesAlwaysIncludedInEveryToolset(t *testing.T) {
	for _, ts := range []string{"full", "core", "scrape", "interact", "audit"} {
		t.Run(ts, func(t *testing.T) {
			s := New(Options{OutputDir: t.TempDir(), Toolset: ts})
			cap, _ := callCapabilitiesDirect(t, s)
			toolsets, _ := cap["toolsets"].(map[string]any)
			if toolsets["active"] != ts {
				t.Fatalf("active toolset = %#v, want %q", toolsets["active"], ts)
			}
			found := false
			if arr, ok := toolsets["tools"].([]any); ok {
				for _, v := range arr {
					if v == "kite_capabilities" {
						found = true
					}
				}
			}
			if !found {
				t.Fatalf("kite_capabilities missing from %s toolset: %+v", ts, toolsets["tools"])
			}
			if got := len(s.tools); len(toolsets["tools"].([]any)) != got {
				t.Fatalf("reported tools len = %d, server tools len = %d", len(toolsets["tools"].([]any)), got)
			}
		})
	}
}
