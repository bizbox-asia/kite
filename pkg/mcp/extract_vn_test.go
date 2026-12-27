package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newVNExtractFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/item", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>VN Item</title></head><body>
<div class="item">
  <span class="name">Giá Bán</span>
  <span class="price">100-200k</span>
  <span class="orig">1.200.000₫ - 1.500.000₫</span>
  <ul class="specs">
    <li><strong>Giá bán:</strong> 1,5 triệu</li>
    <li><strong>Giá Bán:</strong> 1.500.000đ</li>
  </ul>
</div>
</body></html>`)
	})
	mux.HandleFunc("/dedupe", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>VN Dedupe</title></head><body>
<div class="item"><span class="name">Giá Bán</span></div>
<div class="item"><span class="name">Giá bán</span></div>
</body></html>`)
	})
	return httptest.NewServer(mux)
}

func extractResultJSON(t *testing.T, h *harness, resp map[string]any) map[string]any {
	t.Helper()
	if h.isError(resp) {
		t.Fatalf("extract failed: %s", h.text(resp))
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(h.text(resp)), &out); err != nil {
		t.Fatalf("unmarshal extract output: %v (%q)", err, h.text(resp))
	}
	return out
}

func TestExtractVietnameseMoneyRangesMapAndDedupe(t *testing.T) {
	srv := newVNExtractFixture(t)
	defer srv.Close()
	h, _ := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/item"})

	resp := h.call(2, "extract", map[string]any{
		"mode":     "schema",
		"selector": ".item",
		"fields": map[string]any{
			"price_min": map[string]any{"selector": ".price", "type": "money", "range": "min"},
			"price_max": map[string]any{"selector": ".price", "type": "money", "range": "max"},
			"orig_max":  map[string]any{"selector": ".orig", "type": "money", "range": "max"},
			"specs": map[string]any{
				"map":          true,
				"itemSelector": ".specs li",
				"keySelector":  "strong",
				"keyNormalize": "case_ascii",
				"type":         "number",
			},
		},
	})
	out := extractResultJSON(t, h, resp)
	items, _ := out["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1 (%+v)", len(items), out)
	}
	item, _ := items[0].(map[string]any)
	checkMoney := func(field string, wantAmount float64, wantRaw string) {
		t.Helper()
		m, _ := item[field].(map[string]any)
		if m == nil {
			t.Fatalf("%s missing: %+v", field, item)
		}
		if m["amount"] != wantAmount || m["raw"] != wantRaw {
			t.Fatalf("%s = %+v, want amount=%v raw=%q", field, m, wantAmount, wantRaw)
		}
	}
	checkMoney("price_min", 100000, "100-200k")
	checkMoney("price_max", 200000, "100-200k")
	checkMoney("orig_max", 1500000, "1.200.000₫ - 1.500.000₫")
	specs, _ := item["specs"].(map[string]any)
	if len(specs) != 1 {
		t.Fatalf("specs = %+v, want merged single gia_ban", specs)
	}
	if specs["gia_ban"] != float64(1500000) {
		t.Fatalf("specs[gia_ban] = %#v, want 1500000", specs["gia_ban"])
	}

	callOKText(t, h, 3, "navigate", map[string]any{"url": srv.URL + "/dedupe"})
	resp = h.call(4, "extract", map[string]any{
		"mode":      "schema",
		"selector":  ".item",
		"dedupe_by": []any{"name"},
		"fields": map[string]any{
			"name": map[string]any{"selector": ".name", "keyNormalize": "case_ascii"},
		},
	})
	out = extractResultJSON(t, h, resp)
	items, _ = out["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("deduped items = %d, want 1 (%+v)", len(items), out)
	}
}
