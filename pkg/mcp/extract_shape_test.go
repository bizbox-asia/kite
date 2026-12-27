package mcp

import (
	"encoding/json"
	"testing"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestFormatExtractOutputShapeJSON(t *testing.T) {
	shape := map[string]any{
		"title": "Dynamic Widget",
		"specs": map[string]any{"Publisher": "Acme Press"},
		"authors": []any{
			map[string]any{"name": "Alice Nguyen"},
			map[string]any{"name": "Bob Tran"},
		},
	}
	res := kite.ExtractResult{
		Items: []map[string]any{{"title": "Dynamic Widget"}},
		Shape: shape,
	}
	out, err := formatExtractOutput(res, "", true)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("shape JSON did not decode: %v (%s)", err, out)
	}
	if decoded["title"] != "Dynamic Widget" {
		t.Fatalf("decoded=%v", decoded)
	}
	if _, hasItems := decoded["items"]; hasItems {
		t.Fatalf("shape JSON must not be wrapped in the items envelope: %s", out)
	}
	// JSONL still serialises the items list.
	out, err = formatExtractOutput(res, "jsonl", true)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "{\"title\":\"Dynamic Widget\"}\n" {
		t.Fatalf("jsonl=%q", out)
	}
}

func TestExtractToolShapeResult(t *testing.T) {
	h, baseURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	h.initialize()
	h.call(1, "navigate", map[string]any{"url": baseURL + "/shape"})

	res := h.call(2, "extract", map[string]any{
		"mode":     "schema",
		"selector": "article.product",
		"result":   "shape",
		"fields": map[string]any{
			"title": map[string]any{"selector": "h2.title"},
			"sku":   map[string]any{"source": "json", "jsonPath": "sku"},
			"stock": map[string]any{"source": "json", "jsonPath": "stock", "type": "int"},
			"authors": map[string]any{
				"source": "json", "jsonPath": "authors", "all": true,
				"fields": map[string]any{
					"name": map[string]any{"source": "json", "jsonPath": "name"},
				},
			},
			"specs": map[string]any{
				"map": true, "itemSelector": ".specs li", "keySelector": "strong",
			},
			"price": map[string]any{"selector": ".price", "type": "money"},
			"label": map[string]any{"source": "template", "template": "{title} ({sku})"},
			"badge": map[string]any{"source": "const", "value": "featured"},
		},
	})
	if h.isError(res) {
		t.Fatalf("extract shape failed: %s", h.text(res))
	}

	var shape []map[string]any
	if err := json.Unmarshal([]byte(h.text(res)), &shape); err != nil {
		t.Fatalf("extract text is not the shape array: %v (%s)", err, h.text(res))
	}
	if len(shape) != 2 {
		t.Fatalf("shape len=%d, want 2", len(shape))
	}
	first := shape[0]
	if first["title"] != "Dynamic Widget" || first["sku"] != "BK-1001" || first["label"] != "Dynamic Widget (BK-1001)" || first["badge"] != "featured" {
		t.Fatalf("first shape=%#v", first)
	}
	specs, _ := first["specs"].(map[string]any)
	if specs["Publisher"] != "Acme Press" || specs["Pages"] != "320" {
		t.Fatalf("specs=%#v", specs)
	}
	authors, _ := first["authors"].([]any)
	if len(authors) != 2 {
		t.Fatalf("authors=%#v", authors)
	}
	price, _ := first["price"].(map[string]any)
	if price["currency"] != "VND" {
		t.Fatalf("price=%#v", price)
	}
	if first["stock"] != float64(12) {
		t.Fatalf("stock=%#v", first["stock"])
	}

	resMap, _ := res["result"].(map[string]any)
	sc, _ := resMap["structuredContent"].(map[string]any)
	if sc["shape"] == nil {
		t.Fatalf("structuredContent.shape missing: %#v", sc)
	}

	// output_schema applies to the shape when result=shape.
	schemaRes := h.call(3, "extract", map[string]any{
		"mode":     "schema",
		"selector": "article.product",
		"result":   "shape",
		"fields": map[string]any{
			"title": map[string]any{"selector": "h2.title"},
			"sku":   map[string]any{"source": "json", "jsonPath": "sku"},
		},
		"output_schema": map[string]any{
			"type":     "object",
			"required": []any{"title", "sku", "missing_field"},
			"properties": map[string]any{
				"title": map[string]any{"type": "string"},
				"sku":   map[string]any{"type": "string"},
			},
		},
	})
	if h.isError(schemaRes) {
		t.Fatalf("non-strict shape schema validation should not fail: %s", h.text(schemaRes))
	}
	schemaMap, _ := schemaRes["result"].(map[string]any)
	schemaSC, _ := schemaMap["structuredContent"].(map[string]any)
	sv, _ := schemaSC["schemaViolations"].([]any)
	if len(sv) == 0 {
		t.Fatalf("expected schemaViolations for shape output, got %#v", schemaSC)
	}

	// strict_schema rejects a shape that misses a required field.
	strictRes := h.call(4, "extract", map[string]any{
		"mode":     "schema",
		"selector": "article.product",
		"result":   "shape",
		"fields": map[string]any{
			"title": map[string]any{"selector": "h2.title"},
		},
		"output_schema": map[string]any{
			"type":     "object",
			"required": []any{"sku"},
		},
		"strict_schema": true,
	})
	if !h.isError(strictRes) {
		t.Fatalf("expected strict_schema error, got %#v", strictRes)
	}
}
