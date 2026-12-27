package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const shapeFixtureHTML = `<!doctype html>
<html>
<head>
  <title>Shape Test</title>
  <script type="application/json" id="other-state">{"sku":"OTHER","price":1}</script>
  <script type="application/json" id="product-state">{"sku":"BK-1001","unit_price":1999.5,"stock":12,"authors":[{"name":"Alice Nguyen","slug":"alice-nguyen"},{"name":"Bob Tran","slug":"bob-tran"}]}</script>
</head>
<body>
  <article class="product" data-id="p1">
    <h2 class="title">Dynamic Widget</h2>
    <ul class="specs">
      <li><strong>Publisher:</strong> Acme Press</li>
      <li><strong>Pages:</strong> 320</li>
      <li><strong>Dimensions:</strong> 14 x 20 cm</li>
    </ul>
    <div class="price-box"><span class="price">199.000đ</span></div>
  </article>
  <article class="product" data-id="p2">
    <h2 class="title">Second Widget</h2>
    <ul class="specs">
      <li><strong>Publisher:</strong> Beta Press</li>
    </ul>
    <div class="price-box"><span class="price">99.000đ</span></div>
  </article>
</body>
</html>`

func launchShapeFixture(t *testing.T) *Page {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(shapeFixtureHTML))
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExtractDynamicShapeFromDOMJSONMapTemplateConst(t *testing.T) {
	p := launchShapeFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: "article.product",
		Result:   "shape",
		Fields: map[string]ExtractField{
			"title":     {Selector: "h2.title"},
			"sku":       {Source: "json", JSONSource: "product-state", JSONPath: "sku"},
			"stock":     {Source: "json", JSONSource: "product-state", JSONPath: "stock", Type: "int"},
			"unitPrice": {Source: "json", JSONSource: "product-state", JSONPath: "unit_price", Type: "number"},
			"authors": {
				Source:     "json",
				JSONSource: "product-state",
				JSONPath:   "authors",
				All:        true,
				Fields: map[string]ExtractField{
					"name": {Source: "json", JSONPath: "name"},
					"slug": {Source: "json", JSONPath: "slug"},
				},
			},
			"authorNames": {Source: "json", JSONSource: "product-state", JSONPath: "authors[*].name"},
			"specs": {
				Map:          true,
				ItemSelector: ".specs li",
				KeySelector:  "strong",
			},
			"badge":     {Source: "const", Value: "featured"},
			"label":     {Source: "template", Template: "{title} - {sku}"},
			"deepLabel": {Source: "template", Template: "{specs.Publisher} / {authors.0.name}"},
			"missing":   {Source: "json", JSONSource: "product-state", JSONPath: "does.not.exist", NullOnMiss: true},
			"fallback":  {Source: "json", JSONSource: "product-state", JSONPath: "does.not.exist", Default: "n/a"},
		},
	})
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("items len=%d, want 2", len(res.Items))
	}
	shape, ok := res.Shape.([]map[string]any)
	if !ok || len(shape) != 2 {
		t.Fatalf("shape=%#v, want []map[string]any of len 2", res.Shape)
	}
	it := shape[0]
	if it["title"] != "Dynamic Widget" {
		t.Fatalf("title=%#v", it["title"])
	}
	if it["sku"] != "BK-1001" {
		t.Fatalf("sku=%#v (jsonSource filter should pick product-state, not other-state)", it["sku"])
	}
	if it["stock"] != int64(12) {
		t.Fatalf("stock=%#v", it["stock"])
	}
	if it["unitPrice"] != 1999.5 {
		t.Fatalf("unitPrice=%#v", it["unitPrice"])
	}
	authors, ok := it["authors"].([]map[string]any)
	if !ok || len(authors) != 2 || authors[0]["name"] != "Alice Nguyen" || authors[1]["slug"] != "bob-tran" {
		t.Fatalf("authors=%#v", it["authors"])
	}
	names, ok := it["authorNames"].([]any)
	if !ok || len(names) != 2 || names[0] != "Alice Nguyen" || names[1] != "Bob Tran" {
		t.Fatalf("authorNames=%#v", it["authorNames"])
	}
	specs, ok := it["specs"].(map[string]any)
	if !ok || specs["Publisher"] != "Acme Press" || specs["Pages"] != "320" || specs["Dimensions"] != "14 x 20 cm" {
		t.Fatalf("specs=%#v", it["specs"])
	}
	if it["badge"] != "featured" {
		t.Fatalf("badge=%#v", it["badge"])
	}
	if it["label"] != "Dynamic Widget - BK-1001" {
		t.Fatalf("label=%#v", it["label"])
	}
	if it["deepLabel"] != "Acme Press / Alice Nguyen" {
		t.Fatalf("deepLabel=%#v", it["deepLabel"])
	}
	if v, exists := it["missing"]; !exists || v != nil {
		t.Fatalf("missing=%#v exists=%v, want nil", v, exists)
	}
	if it["fallback"] != "n/a" {
		t.Fatalf("fallback=%#v", it["fallback"])
	}
	// Second container resolves its own DOM map.
	it2 := shape[1]
	if it2["title"] != "Second Widget" || it2["specs"].(map[string]any)["Publisher"] != "Beta Press" {
		t.Fatalf("second item=%#v", it2)
	}
}

func TestExtractShapeSingleContainerIsObject(t *testing.T) {
	p := launchShapeFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: "article.product[data-id='p1']",
		Result:   "shape",
		Fields: map[string]ExtractField{
			"title": {Selector: "h2.title"},
			"price": {Selector: ".price", Type: "money"},
		},
	})
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}
	shape, ok := res.Shape.(map[string]any)
	if !ok {
		t.Fatalf("shape=%#v, want map[string]any for one container", res.Shape)
	}
	if shape["title"] != "Dynamic Widget" {
		t.Fatalf("shape title=%#v", shape["title"])
	}
	if mv, ok := shape["price"].(MoneyValue); !ok || mv.Currency != "VND" {
		t.Fatalf("shape price=%#v", shape["price"])
	}
}

func TestExtractShapeValidationErrors(t *testing.T) {
	p := launchShapeFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cases := []struct {
		name string
		opts ExtractOptions
		want string
	}{
		{
			name: "unknown source",
			opts: ExtractOptions{Mode: "schema", Fields: map[string]ExtractField{"a": {Source: "magic"}}},
			want: "unknown source",
		},
		{
			name: "template without template",
			opts: ExtractOptions{Mode: "schema", Fields: map[string]ExtractField{"a": {Source: "template"}}},
			want: "requires template",
		},
		{
			name: "map without selector",
			opts: ExtractOptions{Mode: "schema", Fields: map[string]ExtractField{"a": {Map: true}}},
			want: "map requires itemSelector or selector",
		},
		{
			name: "map with fields",
			opts: ExtractOptions{Mode: "schema", Fields: map[string]ExtractField{"a": {
				Map: true, Selector: ".specs li",
				Fields: map[string]ExtractField{"k": {Selector: "strong"}},
			}}},
			want: "cannot combine map with fields",
		},
		{
			name: "unknown result",
			opts: ExtractOptions{Mode: "schema", Result: "tree", Fields: map[string]ExtractField{"a": {Selector: ".title"}}},
			want: "unknown result",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := p.Extract(ctx, tc.opts)
			if err == nil {
				t.Fatalf("expected error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestExtractJSONFieldWithoutFieldsUsesEmbeddedJSONOnly(t *testing.T) {
	p := launchShapeFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: "body",
		Result:   "shape",
		Fields: map[string]ExtractField{
			"sku": {Source: "json", JSONSource: "product-state", JSONPath: "sku"},
		},
	})
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}
	shape, ok := res.Shape.(map[string]any)
	if !ok || shape["sku"] != "BK-1001" {
		t.Fatalf("shape=%#v", res.Shape)
	}
}
