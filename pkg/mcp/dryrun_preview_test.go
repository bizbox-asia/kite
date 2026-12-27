package mcp

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func dryRunPreviewMap(t *testing.T, res ToolResult) map[string]any {
	t.Helper()
	if res.IsError {
		t.Fatalf("dry_run returned tool error: %+v", res)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structuredContent: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode preview: %v (%s)", err, raw)
	}
	return out
}

func TestBatchDryRunReportsArgErrorWithoutLaunchingBrowser(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir(), Stderr: io.Discard})
	defer func() { _ = s.Close() }()
	res, rpcErr := s.callTool(context.Background(), "batch", map[string]any{
		"dry_run": true,
		"steps": []any{
			map[string]any{"tool": "click", "args": map[string]any{"selectr": "#btn"}},
		},
	})
	if rpcErr != nil {
		t.Fatalf("rpcErr = %v", rpcErr)
	}
	preview := dryRunPreviewMap(t, res)
	if preview["valid"] != false {
		t.Fatalf("valid = %v, want false (%+v)", preview["valid"], preview)
	}
	errs, _ := preview["errors"].([]any)
	if len(errs) == 0 {
		t.Fatalf("errors empty: %+v", preview)
	}
	first, _ := errs[0].(map[string]any)
	if first["index"] != float64(0) || first["path"] != "selectr" {
		t.Fatalf("first error = %+v, want index 0 path selectr", first)
	}
	steps, _ := preview["steps"].([]any)
	if len(steps) != 1 {
		t.Fatalf("steps = %+v", steps)
	}
	step, _ := steps[0].(map[string]any)
	if step["args_validated"] != false || step["index"] != float64(0) || step["tool"] != "click" {
		t.Fatalf("step = %+v", step)
	}
	if s.activeBrowser() != nil {
		t.Fatal("dry_run launched a browser")
	}
}

func TestBatchDryRunValidPlanNoBrowserAndSchema(t *testing.T) {
	tools := ToolDefs()
	for _, name := range []string{"batch", "run_flow"} {
		var def Tool
		for _, d := range tools {
			if d.Name == name {
				def = d
				break
			}
		}
		props, _ := def.InputSchema["properties"].(map[string]any)
		if props["dry_run"] == nil {
			t.Fatalf("%s schema missing dry_run", name)
		}
	}
	s := New(Options{OutputDir: t.TempDir(), Stderr: io.Discard})
	defer func() { _ = s.Close() }()
	res, rpcErr := s.callTool(context.Background(), "batch", map[string]any{
		"dry_run": true,
		"steps": []any{
			map[string]any{"tool": "navigate", "args": map[string]any{"url": "https://example.com/"}},
			map[string]any{"tool": "click", "args": map[string]any{"selector": "#go"}},
		},
	})
	if rpcErr != nil {
		t.Fatalf("rpcErr = %v", rpcErr)
	}
	preview := dryRunPreviewMap(t, res)
	if preview["valid"] != true {
		t.Fatalf("valid = %v, want true (%+v)", preview["valid"], preview)
	}
	policy, _ := preview["policy"].(map[string]any)
	if policy["allowed"] != true {
		t.Fatalf("policy = %+v, want allowed=true", policy)
	}
	if s.activeBrowser() != nil || len(s.sessions) != 0 {
		t.Fatal("dry_run created a browser session")
	}
}

func TestRunFlowDryRunReportsTemplateAndPolicyWithoutBrowser(t *testing.T) {
	dir := t.TempDir()
	policyFile := filepath.Join(dir, "kite.policy.json")
	if err := os.WriteFile(policyFile, []byte(`{"version":1,"tools":{"deny":["fill"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(Options{OutputDir: t.TempDir(), PolicyPath: policyFile, Stderr: io.Discard})
	defer func() { _ = s.Close() }()
	res, rpcErr := s.callTool(context.Background(), "run_flow", map[string]any{
		"dry_run": true,
		"steps": []any{
			map[string]any{"tool": "evaluate", "args": map[string]any{"script": "1+1"}},
			map[string]any{"tool": "fill", "args": map[string]any{
				"selector": "#search",
				"value":    "{{steps.9.items.0.title}}",
			}},
		},
	})
	if rpcErr != nil {
		t.Fatalf("rpcErr = %v", rpcErr)
	}
	preview := dryRunPreviewMap(t, res)
	if preview["valid"] != false {
		t.Fatalf("valid = %v, want false (%+v)", preview["valid"], preview)
	}
	errs, _ := preview["errors"].([]any)
	foundTemplateErr := false
	for _, raw := range errs {
		e, _ := raw.(map[string]any)
		if e["index"] == float64(1) && e["path"] == "value" {
			foundTemplateErr = true
			if msg, _ := e["message"].(string); !strings.Contains(msg, "steps.9") {
				t.Fatalf("template error message = %q, want mention of steps.9", msg)
			}
		}
	}
	if !foundTemplateErr {
		t.Fatalf("template error not reported: %+v", errs)
	}
	policy, _ := preview["policy"].(map[string]any)
	if policy["allowed"] != false {
		t.Fatalf("policy = %+v, want allowed=false", policy)
	}
	denials, _ := policy["denials"].([]any)
	if len(denials) == 0 {
		t.Fatalf("policy denials missing: %+v", policy)
	}
	if s.activeBrowser() != nil {
		t.Fatal("dry_run launched a browser")
	}
}

func TestRunFlowDryRunValidPlan(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir(), Stderr: io.Discard})
	defer func() { _ = s.Close() }()
	res, rpcErr := s.callTool(context.Background(), "run_flow", map[string]any{
		"dry_run": true,
		"steps": []any{
			map[string]any{"tool": "extract", "args": map[string]any{
				"mode":     "schema",
				"selector": ".card",
				"fields":   map[string]any{"title": map[string]any{"selector": "h3"}},
			}},
			map[string]any{"tool": "fill", "args": map[string]any{
				"selector": "#search",
				"value":    "{{steps.0.items.0.title}}",
			}},
		},
		"outputs": map[string]any{"title": "{{steps.0.items.0.title}}"},
	})
	if rpcErr != nil {
		t.Fatalf("rpcErr = %v", rpcErr)
	}
	preview := dryRunPreviewMap(t, res)
	if preview["valid"] != true {
		t.Fatalf("valid = %v, want true (%+v)", preview["valid"], preview)
	}
	if s.activeBrowser() != nil {
		t.Fatal("dry_run launched a browser")
	}
}
