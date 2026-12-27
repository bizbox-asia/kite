package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPExtractSchemaOrgAndDynamicMap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
<title>MCP Schema Product</title>
<meta property="og:title" content="OG Fallback Title" />
<script type="application/ld+json">
{
  "@context": "https://schema.org",
  "@graph": [
    {"@type": "Brand", "@id": "#b", "name": "KiteBrand"},
    {
      "@type": "Product",
      "name": "MCP Aero Kite",
      "sku": "MAK-1",
      "brand": {"@id": "#b"},
      "offers": {"@type": "Offer", "price": "79.00", "priceCurrency": "USD"},
      "secretNote": "https://user:supersecret@api.example.com/v1"
    }
  ]
}
</script>
</head><body><h1>MCP Aero Kite</h1></body></html>`))
	}))
	defer srv.Close()

	h, _ := newHarness(t)
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})

	// 1. Preset schema_org mode
	res := h.call(2, "extract", map[string]any{
		"mode":        "schema_org",
		"schema_type": "Product",
	})
	if h.isError(res) {
		t.Fatalf("extract schema_org failed: %s", h.text(res))
	}
	txt := h.text(res)
	if strings.Contains(txt, "supersecret") {
		t.Fatalf("extract schema_org leaked secret: %s", txt)
	}
	var out struct {
		PrimaryType string         `json:"primaryType"`
		Entity      map[string]any `json:"entity"`
		Confidence  float64        `json:"confidence"`
	}
	if err := json.Unmarshal([]byte(txt), &out); err != nil {
		t.Fatalf("decode schema_org output: %v\nraw: %s", err, txt)
	}
	if out.PrimaryType != "Product" {
		t.Fatalf("primaryType = %q, want Product", out.PrimaryType)
	}
	if out.Entity["name"] != "MCP Aero Kite" || out.Entity["brand"] != "KiteBrand" || out.Entity["sku"] != "MAK-1" {
		t.Fatalf("unexpected entity: %+v", out.Entity)
	}
	if out.Confidence <= 0 {
		t.Fatalf("confidence = %v, want > 0", out.Confidence)
	}

	// 2. Dynamic schema_map mode
	res2 := h.call(3, "extract", map[string]any{
		"mode":        "schema_org",
		"schema_type": "Product",
		"schema_map": map[string]any{
			"title": []any{"schema:name", "og:title"},
			"cost":  map[string]any{"schema": []any{"offers.price", "price"}, "type": "money"},
			"brand": []any{"schema:brand.name", "auto:brand"},
		},
	})
	if h.isError(res2) {
		t.Fatalf("extract schema_org with schema_map failed: %s", h.text(res2))
	}
	var out2 struct {
		PrimaryType string         `json:"primaryType"`
		Mapped      map[string]any `json:"mapped"`
	}
	if err := json.Unmarshal([]byte(h.text(res2)), &out2); err != nil {
		t.Fatalf("decode schema_map output: %v", err)
	}
	if out2.Mapped["title"] != "MCP Aero Kite" || out2.Mapped["brand"] != "KiteBrand" {
		t.Fatalf("unexpected mapped: %+v", out2.Mapped)
	}
	cost, _ := out2.Mapped["cost"].(map[string]any)
	if cost == nil || cost["amount"] != 79.0 {
		t.Fatalf("unexpected mapped cost: %+v", out2.Mapped["cost"])
	}
}
