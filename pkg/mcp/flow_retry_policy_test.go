package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
)

func decodeFlowOutput(t *testing.T, h *harness, resp map[string]any) map[string]any {
	t.Helper()
	if h.isError(resp) {
		t.Fatalf("run_flow failed: %s", h.text(resp))
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(h.text(resp)), &out); err != nil {
		t.Fatalf("flow output json: %v (%s)", err, h.text(resp))
	}
	return out
}

func TestRunFlowStepRetryAliasesAndCodeMatching(t *testing.T) {
	srv, _, _ := wave4Fixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/retry"})

	// Transient rate_limited errors recover within retry.max using on_codes.
	flowResp := h.call(2, "run_flow", map[string]any{
		"steps": []any{
			map[string]any{
				"tool": "evaluate",
				"args": map[string]any{"script": `(() => {
					window.__attempts = (window.__attempts || 0) + 1;
					if (window.__attempts < 3) throw new Error('rate limit exceeded');
					return 'recovered-' + window.__attempts;
				})()`},
				"retry": map[string]any{
					"max":        4,
					"backoff_ms": 20,
					"on_codes":   []any{"rate_limited"},
				},
			},
		},
	})
	out := decodeFlowOutput(t, h, flowResp)
	steps, _ := out["steps"].([]any)
	step0, _ := steps[0].(map[string]any)
	if attempts, _ := step0["attempts"].(float64); attempts != 3 {
		t.Fatalf("retry attempts = %v, want 3 (%+v)", step0["attempts"], step0)
	}
	if step0["is_error"] == true {
		t.Fatalf("recovered step is_error=true: %+v", step0)
	}
	if got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "String(window.__attempts)"}); got != "3" {
		t.Fatalf("retry attempt counter = %q, want 3", got)
	}
}

func TestRunFlowRetryNonMatchingCodeRunsOnErrorFallback(t *testing.T) {
	srv, _, _ := wave4Fixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/retry"})

	flowResp := h.call(2, "run_flow", map[string]any{
		"steps": []any{
			map[string]any{
				"tool": "evaluate",
				"args": map[string]any{"script": `(() => {
					window.__nonmatch_attempts = (window.__nonmatch_attempts || 0) + 1;
					throw new Error('boom');
				})()`},
				"retry": map[string]any{
					"max":        5,
					"backoff_ms": 10,
					"on_codes":   []any{"rate_limited"},
				},
				"on_error": []any{
					map[string]any{
						"tool": "evaluate",
						"args": map[string]any{"script": "window.__fallback = 'nonmatch'; 'fallback-ok'"},
					},
				},
			},
			map[string]any{
				"tool": "evaluate",
				"args": map[string]any{"script": "window.__after = true; 'after'"},
			},
		},
	})
	out := decodeFlowOutput(t, h, flowResp)
	steps, _ := out["steps"].([]any)
	step0, _ := steps[0].(map[string]any)
	if attempts, _ := step0["attempts"].(float64); attempts != 1 {
		t.Fatalf("non-matching retry attempts = %v, want 1 (fail immediately)", step0["attempts"])
	}
	if got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "String(window.__nonmatch_attempts)"}); got != "1" {
		t.Fatalf("non-matching attempt counter = %q, want 1", got)
	}
	if got := callOKText(t, h, 4, "evaluate", map[string]any{"script": "String(window.__fallback)"}); got != "nonmatch" {
		t.Fatalf("on_error fallback marker = %q, want nonmatch", got)
	}
	if got := callOKText(t, h, 5, "evaluate", map[string]any{"script": "String(window.__after)"}); got != "true" {
		t.Fatalf("flow did not continue after on_error recovery: __after=%q", got)
	}
}

func TestRunFlowRetryExhaustedRunsOnErrorFallback(t *testing.T) {
	srv, _, _ := wave4Fixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/retry"})

	flowResp := h.call(2, "run_flow", map[string]any{
		"steps": []any{
			map[string]any{
				"tool": "evaluate",
				"args": map[string]any{"script": `(() => {
					window.__exhaust_attempts = (window.__exhaust_attempts || 0) + 1;
					throw new Error('rate limit exceeded');
				})()`},
				"retry": map[string]any{
					"max_attempts": 2,
					"backoff_ms":   10,
					"retry_on":     []any{"rate_limited"},
				},
				"on_error": []any{
					map[string]any{
						"tool": "evaluate",
						"args": map[string]any{"script": "window.__fallback_exhausted = true; 'fallback-exhausted'"},
					},
				},
			},
		},
	})
	out := decodeFlowOutput(t, h, flowResp)
	steps, _ := out["steps"].([]any)
	step0, _ := steps[0].(map[string]any)
	if attempts, _ := step0["attempts"].(float64); attempts != 2 {
		t.Fatalf("exhausted retry attempts = %v, want 2", step0["attempts"])
	}
	if got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "String(window.__exhaust_attempts)"}); got != "2" {
		t.Fatalf("exhausted attempt counter = %q, want 2", got)
	}
	if got := callOKText(t, h, 4, "evaluate", map[string]any{"script": "String(window.__fallback_exhausted)"}); got != "true" {
		t.Fatalf("on_error fallback after exhausted retries = %q, want true", got)
	}
}

func TestRunFlowNonMatchingRetryWithoutOnErrorFailsImmediately(t *testing.T) {
	srv, _, _ := wave4Fixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/retry"})

	resp := h.call(2, "run_flow", map[string]any{
		"steps": []any{
			map[string]any{
				"tool": "evaluate",
				"args": map[string]any{"script": `(() => {
					window.__failfast_attempts = (window.__failfast_attempts || 0) + 1;
					throw new Error('boom');
				})()`},
				"retry": map[string]any{
					"max":        5,
					"backoff_ms": 10,
					"on_codes":   []any{"rate_limited"},
				},
			},
			map[string]any{
				"tool": "evaluate",
				"args": map[string]any{"script": "window.__after_fail = true; 'after'"},
			},
		},
	})
	if !h.isError(resp) {
		t.Fatalf("non-matching error without on_error should fail: %s", h.text(resp))
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(h.text(resp)), &out); err != nil {
		t.Fatalf("flow error json: %v (%s)", err, h.text(resp))
	}
	steps, _ := out["steps"].([]any)
	step0, _ := steps[0].(map[string]any)
	if attempts, _ := step0["attempts"].(float64); attempts != 1 {
		t.Fatalf("fail-fast attempts = %v, want 1", step0["attempts"])
	}
	if got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "String(window.__failfast_attempts)"}); got != "1" {
		t.Fatalf("fail-fast attempt counter = %q, want 1", got)
	}
	if got := callOKText(t, h, 4, "evaluate", map[string]any{"script": "String(window.__after_fail)"}); got != "undefined" {
		t.Fatalf("flow continued after fail-fast: __after_fail=%q", got)
	}
}

func TestRunFlowRetryAliasSchema(t *testing.T) {
	for _, toolName := range []string{"run_flow", "batch"} {
		defs := ToolDefs()
		var found *Tool
		for i := range defs {
			if defs[i].Name == toolName {
				found = &defs[i]
				break
			}
		}
		if found == nil {
			t.Fatalf("%s tool missing", toolName)
		}
		props, _ := found.InputSchema["properties"].(map[string]any)
		steps, _ := props["steps"].(map[string]any)
		items, _ := steps["items"].(map[string]any)
		stepProps, _ := items["properties"].(map[string]any)
		if toolName == "run_flow" && stepProps["on_error"] == nil {
			t.Fatalf("run_flow step schema missing on_error")
		}
		retry, _ := stepProps["retry"].(map[string]any)
		retryProps, _ := retry["properties"].(map[string]any)
		for _, key := range []string{"max", "max_attempts", "backoff_ms", "on_codes", "retry_on"} {
			if retryProps[key] == nil {
				t.Errorf("%s retry schema missing %q", toolName, key)
			}
		}
	}
}

func TestBatchStepRetryAliases(t *testing.T) {
	srv, _, _ := wave4Fixture(t)
	defer srv.Close()
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/retry"})
	callOKText(t, h, 3, "evaluate", map[string]any{"script": "setTimeout(() => { document.body.insertAdjacentHTML('beforeend', '<span id=batch-ready>ok</span>'); }, 120); true"})

	resp := h.call(2, "batch", map[string]any{
		"snapshot": false,
		"steps": []any{
			map[string]any{
				"tool": "wait",
				"args": map[string]any{"selector": "#batch-ready", "timeout_ms": 50},
				"retry": map[string]any{
					"max":        4,
					"backoff_ms": 100,
					"on_codes":   []any{"timeout"},
				},
			},
		},
	})
	if h.isError(resp) {
		t.Fatalf("batch retry failed: %s", h.text(resp))
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(h.text(resp)), &out); err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true {
		t.Fatalf("batch output = %+v", out)
	}
	steps, _ := out["steps"].([]any)
	step0, _ := steps[0].(map[string]any)
	if attempts, _ := step0["attempts"].(float64); attempts < 2 {
		t.Fatalf("batch alias attempts = %v, want >= 2", step0["attempts"])
	}
}

func TestRunFlowRetryAndOnErrorDryRunValidation(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir(), Stderr: io.Discard})
	defer func() { _ = s.Close() }()

	validRes, rpcErr := s.callTool(context.Background(), "run_flow", map[string]any{
		"dry_run": true,
		"steps": []any{
			map[string]any{
				"tool": "evaluate", "args": map[string]any{"script": "1+1"},
				"retry":    map[string]any{"max": 3, "backoff_ms": 50, "on_codes": []any{"rate_limited"}},
				"on_error": []any{map[string]any{"tool": "evaluate", "args": map[string]any{"script": "2+2"}}},
			},
		},
	})
	if rpcErr != nil {
		t.Fatalf("rpcErr = %v", rpcErr)
	}
	preview := dryRunPreviewMap(t, validRes)
	if preview["valid"] != true {
		t.Fatalf("valid retry/on_error plan reported invalid: %+v", preview)
	}

	invalidRes, rpcErr := s.callTool(context.Background(), "run_flow", map[string]any{
		"dry_run": true,
		"steps": []any{
			map[string]any{
				"tool": "evaluate", "args": map[string]any{"script": "1+1"},
				"retry":    map[string]any{"max": 99, "backoff_ms": -5, "on_codes": []any{"rate_limited"}},
				"on_error": []any{map[string]any{"tool": "no_such_tool", "args": map[string]any{}}},
			},
		},
	})
	if rpcErr != nil {
		t.Fatalf("rpcErr = %v", rpcErr)
	}
	preview = dryRunPreviewMap(t, invalidRes)
	if preview["valid"] != false {
		t.Fatalf("invalid retry/on_error plan reported valid: %+v", preview)
	}
	errs, _ := preview["errors"].([]any)
	var messages []string
	for _, raw := range errs {
		e, _ := raw.(map[string]any)
		msg, _ := e["message"].(string)
		messages = append(messages, msg)
	}
	joined := strings.Join(messages, " | ")
	if !strings.Contains(joined, "retry") {
		t.Fatalf("dry-run errors missing retry validation: %v", messages)
	}
	if !strings.Contains(joined, "on_error") && !strings.Contains(joined, "no_such_tool") {
		t.Fatalf("dry-run errors missing on_error validation: %v", messages)
	}
	_ = fmt.Sprintf("%v", messages)
	if s.activeBrowser() != nil {
		t.Fatal("dry_run launched a browser")
	}
}
