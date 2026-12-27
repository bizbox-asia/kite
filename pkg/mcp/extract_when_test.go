package mcp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newWhenFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/cards", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Cards</title></head><body>
<div class="card sale">
  <span class="title">Sale Book</span>
  <span class="old-price">120.000đ</span>
  <span class="badge sale">Sale</span>
  <span class="salary">Negotiable</span>
</div>
<div class="card">
  <span class="title">Normal Book</span>
  <span class="badge">Normal</span>
</div>
</body></html>`)
	})
	return httptest.NewServer(mux)
}

func TestExtractWhenConditionalFieldsTool(t *testing.T) {
	srv := newWhenFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/cards"})

	resp := h.call(2, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".card",
		"fields": map[string]any{
			"title":  map[string]any{"selector": ".title"},
			"salary": map[string]any{"selector": ".salary"},
			"sale": map[string]any{
				"selector": ".badge",
				"when":     map[string]any{"when_selector": ".badge.sale"},
			},
			"salary_present": map[string]any{
				"selector": ".title",
				"when":     map[string]any{"field": "salary", "present": true},
			},
			"note": map[string]any{
				"selector": ".title",
				"when":     map[string]any{"field": "title", "matches": "^Sale"},
				"else":     "n/a",
			},
			"direct_selector": map[string]any{
				"selector":      ".badge",
				"when_selector": ".badge.sale",
			},
		},
	})
	out := extractResultJSON(t, h, resp)
	items, _ := out["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2 (%+v)", len(items), out)
	}
	sale, _ := items[0].(map[string]any)
	normal, _ := items[1].(map[string]any)
	if sale["sale"] != "Sale" || sale["salary_present"] != "Sale Book" || sale["note"] != "Sale Book" || sale["direct_selector"] != "Sale" {
		t.Fatalf("sale card = %+v", sale)
	}
	if _, ok := sale["old_price_should_omit"]; ok {
		t.Fatalf("unexpected old_price_should_omit in sale card: %+v", sale)
	}
	if _, ok := normal["sale"]; ok {
		t.Fatalf("normal card contains conditional sale key: %+v", normal)
	}
	if _, ok := normal["salary_present"]; ok {
		t.Fatalf("normal card contains salary_present key: %+v", normal)
	}
	if _, ok := normal["direct_selector"]; ok {
		t.Fatalf("normal card contains direct_selector key: %+v", normal)
	}
	if normal["note"] != "n/a" {
		t.Fatalf("normal card note = %#v, want else value n/a", normal["note"])
	}
}

func TestExtractWhenValidationTool(t *testing.T) {
	srv := newWhenFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/cards"})

	unknownOp := h.call(2, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".card",
		"fields": map[string]any{
			"x": map[string]any{
				"selector": ".title",
				"when":     map[string]any{"field": "title", "bogus": true},
			},
		},
	})
	sc := waitErrorStructured(t, h, unknownOp)
	if sc["code"] != "invalid_arg" {
		t.Fatalf("unknown operator code = %#v, want invalid_arg (%+v)", sc["code"], sc)
	}
	if msg := fmt.Sprint(sc["message"]); !strings.Contains(msg, "unknown parameter") {
		t.Fatalf("unknown operator message = %q", msg)
	}

	selfRef := h.call(3, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".card",
		"fields": map[string]any{
			"price": map[string]any{
				"selector": ".title",
				"when":     map[string]any{"field": "price", "present": true},
			},
		},
	})
	sc = waitErrorStructured(t, h, selfRef)
	if sc["code"] != "invalid_arg" {
		t.Fatalf("self-reference code = %#v, want invalid_arg (%+v)", sc["code"], sc)
	}
}
