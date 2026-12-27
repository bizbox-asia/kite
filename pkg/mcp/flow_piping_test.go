package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newFlowPipingFixture(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Flow Pipe</title></head><body>
<div class="card"><h3>Kite One</h3></div>
<div class="card"><h3>Kite Two</h3></div>
<input id="search" aria-label="Search" value="">
</body></html>`)
	}))
}

func TestRunFlowPipesExtractItemsAndOutputs(t *testing.T) {
	srv := newFlowPipingFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})

	resp := h.call(2, "run_flow", map[string]any{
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
		"outputs": map[string]any{
			"filled_from": "{{steps.0.items.1.title}}",
		},
	})
	if h.isError(resp) {
		t.Fatalf("run_flow piping failed: %s", h.text(resp))
	}
	if got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "document.querySelector('#search').value"}); got != "Kite One" {
		t.Fatalf("filled value = %q, want Kite One", got)
	}
	resMap, _ := resp["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	raw, _ := json.Marshal(h.text(resp))
	var decoded map[string]any
	if err := json.Unmarshal([]byte(h.text(resp)), &decoded); err != nil {
		t.Fatalf("flow output is not JSON: %v (%s)", err, h.text(resp))
	}
	outputs, _ := decoded["outputs"].(map[string]any)
	if outputs["filled_from"] != "Kite Two" {
		t.Fatalf("outputs = %+v (sc=%+v raw=%s), want filled_from=Kite Two", outputs, sc, raw)
	}
}

func TestRunFlowLastTextAndNestedArrayResolution(t *testing.T) {
	srv := newFlowPipingFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})

	resp := h.call(2, "run_flow", map[string]any{
		"steps": []any{
			map[string]any{"tool": "evaluate", "args": map[string]any{"script": "'from-prev'"}},
			map[string]any{"tool": "fill", "args": map[string]any{
				"selector": "#search",
				"value":    "{{steps.last.text}}",
			}},
		},
	})
	if h.isError(resp) {
		t.Fatalf("run_flow last.text failed: %s", h.text(resp))
	}
	if got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "document.querySelector('#search').value"}); got != "from-prev" {
		t.Fatalf("filled value = %q, want from-prev", got)
	}
}

func TestRunFlowUnresolvedReferenceFailsInvalidArgBeforeSideEffect(t *testing.T) {
	srv := newFlowPipingFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})

	cases := []map[string]any{
		{
			"steps": []any{
				map[string]any{"tool": "fill", "args": map[string]any{
					"selector": "#search",
					"value":    "{{steps.5.items.0.title}}",
				}},
			},
		},
		{
			"steps": []any{
				map[string]any{"tool": "extract", "args": map[string]any{
					"mode":     "schema",
					"selector": ".card",
					"fields":   map[string]any{"title": map[string]any{"selector": "h3"}},
				}},
				map[string]any{"tool": "fill", "args": map[string]any{
					"selector": "#search",
					"value":    "{{steps.0.items.99.title}}",
				}},
			},
		},
	}
	for i, flow := range cases {
		resp := h.call(2+i, "run_flow", flow)
		if !h.isError(resp) {
			t.Fatalf("case %d succeeded, want invalid_arg: %s", i, h.text(resp))
		}
		sc := diagnoseStructured(t, h, resp)
		if sc["code"] != "invalid_arg" {
			t.Fatalf("case %d code = %v, want invalid_arg (%+v)", i, sc["code"], sc)
		}
		if got := callOKText(t, h, 10+i, "evaluate", map[string]any{"script": "String(document.querySelector('#search').value)"}); got != "" && got != `""` {
			t.Fatalf("case %d mutated input before validation: %q", i, got)
		}
	}
	// Static syntax errors must be rejected before executing step 0.
	bad := h.call(30, "run_flow", map[string]any{"steps": []any{
		map[string]any{"tool": "fill", "args": map[string]any{"selector": "#search", "value": "{{steps.0.text}}"}},
	}})
	if !h.isError(bad) {
		t.Fatalf("self-reference succeeded: %s", h.text(bad))
	}
	if sc := diagnoseStructured(t, h, bad); sc["code"] != "invalid_arg" {
		t.Fatalf("self-reference code = %v, want invalid_arg (%+v)", sc["code"], sc)
	}
}
