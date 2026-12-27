package kite

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newItemsFromFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/items.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"items":[{"name":"Net A"},{"name":"Net B"}]}}`))
	})
	mux.HandleFunc("/graph", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Graph</title>
<script type="application/ld+json">{"@context":"https://schema.org","@graph":[
 {"@type":"Product","sku":"A-1","name":"Alpha","offers":{"price":"$10.00","priceCurrency":"USD"}},
 {"@type":"Product","sku":"B-2","name":"Beta","offers":{"price":"$20.00","priceCurrency":"USD"}},
 {"@type":"Product","sku":"C-3","name":"Gamma","offers":{"price":"$30.00","priceCurrency":"USD"}}
]}</script>
</head><body><h1 class="page-title">Catalogue</h1></body></html>`)
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>State</title></head><body>
<script type="application/json" id="other-state">{"data":{"items":[{"name":"Wrong"}]}}</script>
<script type="application/json" id="product-state">{"data":{"items":[{"name":"Emb A"},{"name":"Emb B"}]}}</script>
</body></html>`)
	})
	mux.HandleFunc("/bad-shape", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Bad</title></head><body>
<script type="application/json" id="state">{"data":{"items":{"name":"NotArray"}}}</script>
</body></html>`)
	})
	mux.HandleFunc("/network", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Network</title></head><body>
<script>fetch('/api/items.json');</script>
</body></html>`)
	})
	return httptest.NewServer(mux)
}

func TestExtractItemsFromJSONLDGraph(t *testing.T) {
	srv := newItemsFromFixture(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/graph")
	if err != nil {
		t.Fatal(err)
	}

	res, err := p.Extract(ctx, ExtractOptions{
		Mode:      "schema",
		ItemsFrom: &ExtractItemSource{Kind: "jsonld", Path: "@graph"},
		Fields: map[string]ExtractField{
			"sku":    {Source: "json", JSONPath: "sku"},
			"title":  {Source: "json", JSONPath: "name"},
			"price":  {Source: "json", JSONPath: "offers.price", Type: "money"},
			"nested": {Source: "json", JSONPath: "offers", Fields: map[string]ExtractField{"currency": {Source: "json", JSONPath: "priceCurrency"}}},
			"dom":    {Selector: ".page-title"},
		},
	})
	if err != nil {
		t.Fatalf("Extract items_from jsonld: %v", err)
	}
	if len(res.Items) != 3 {
		t.Fatalf("items = %d, want 3 (%+v)", len(res.Items), res.Items)
	}
	wantSKUs := []string{"A-1", "B-2", "C-3"}
	wantNames := []string{"Alpha", "Beta", "Gamma"}
	for i, item := range res.Items {
		if item["sku"] != wantSKUs[i] || item["title"] != wantNames[i] {
			t.Fatalf("item[%d] = %+v, want sku=%s title=%s", i, item, wantSKUs[i], wantNames[i])
		}
		price, _ := item["price"].(MoneyValue)
		if price.Currency != "USD" || price.Amount == 0 {
			t.Fatalf("item[%d].price = %+v, want USD money", i, item["price"])
		}
		nested, _ := item["nested"].(map[string]any)
		if nested["currency"] != "USD" {
			t.Fatalf("item[%d].nested = %+v, want currency USD relative to element", i, nested)
		}
		if item["dom"] != "Catalogue" {
			t.Fatalf("item[%d].dom = %#v, want container-scoped Catalogue", i, item["dom"])
		}
	}
}

func TestExtractItemsFromEmbeddedJSONStateWithSourceFilter(t *testing.T) {
	srv := newItemsFromFixture(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/state")
	if err != nil {
		t.Fatal(err)
	}

	res, err := p.Extract(ctx, ExtractOptions{
		Mode:      "schema",
		ItemsFrom: &ExtractItemSource{Kind: "embedded_json", Path: "data.items", JSONSource: "product-state"},
		Fields: map[string]ExtractField{
			"name": {Source: "json", JSONPath: "name"},
		},
	})
	if err != nil {
		t.Fatalf("Extract items_from embedded_json: %v", err)
	}
	if len(res.Items) != 2 || res.Items[0]["name"] != "Emb A" || res.Items[1]["name"] != "Emb B" {
		t.Fatalf("items = %+v, want Emb A/B from product-state", res.Items)
	}
}

func TestExtractItemsFromNetworkJSON(t *testing.T) {
	srv := newItemsFromFixture(t)
	defer srv.Close()
	b, _ := newTestBrowser(t, WithCaptureBodies(64*1024))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/network")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		captured := false
		for _, ne := range b.Network() {
			if strings.Contains(ne.URL, "/api/items.json") && ne.Body != "" {
				captured = true
				break
			}
		}
		if captured {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("network body not captured: %#v", b.Network())
		}
		time.Sleep(50 * time.Millisecond)
	}

	res, err := p.Extract(ctx, ExtractOptions{
		Mode:      "schema",
		ItemsFrom: &ExtractItemSource{Kind: "network_json", Path: "data.items", JSONSource: "/api/items.json"},
		Fields: map[string]ExtractField{
			"name": {Source: "json", JSONPath: "name"},
		},
	})
	if err != nil {
		t.Fatalf("Extract items_from network_json: %v", err)
	}
	if len(res.Items) != 2 || res.Items[0]["name"] != "Net A" || res.Items[1]["name"] != "Net B" {
		t.Fatalf("items = %+v, want Net A/B", res.Items)
	}
}

func TestExtractItemsFromErrorsAndValidation(t *testing.T) {
	srv := newItemsFromFixture(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/bad-shape")
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Extract(ctx, ExtractOptions{
		Mode:      "schema",
		ItemsFrom: &ExtractItemSource{Kind: "embedded_json", Path: "data.items"},
		Fields:    map[string]ExtractField{"name": {Source: "json", JSONPath: "name"}},
	})
	var ke *KiteError
	if !errors.As(err, &ke) || ke.Code != ErrCodeInvalidArg {
		t.Fatalf("non-array path err = %v, want invalid_arg KiteError", err)
	}

	// Missing path returns empty result + warning, not an error.
	if err := p.Navigate(ctx, srv.URL+"/graph"); err != nil {
		t.Fatal(err)
	}
	res, err := p.Extract(ctx, ExtractOptions{
		Mode:      "schema",
		ItemsFrom: &ExtractItemSource{Kind: "jsonld", Path: "missing.graph"},
		Fields:    map[string]ExtractField{"sku": {Source: "json", JSONPath: "sku"}},
	})
	if err != nil {
		t.Fatalf("missing path returned error: %v", err)
	}
	if len(res.Items) != 0 {
		t.Fatalf("missing path items = %+v, want empty", res.Items)
	}
	if res.Diagnostics == nil || len(res.Diagnostics.Warnings) == 0 {
		t.Fatalf("missing path diagnostics = %+v, want warning", res.Diagnostics)
	}
	foundWarn := false
	for _, w := range res.Diagnostics.Warnings {
		if strings.Contains(strings.ToLower(w), "items_from") {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Fatalf("warnings = %v, want items_from warning", res.Diagnostics.Warnings)
	}

	// Unknown kind rejected.
	_, err = p.Extract(ctx, ExtractOptions{
		Mode:      "schema",
		ItemsFrom: &ExtractItemSource{Kind: "unknown_kind", Path: "x"},
		Fields:    map[string]ExtractField{"x": {Source: "json", JSONPath: "x"}},
	})
	if !errors.As(err, &ke) || ke.Code != ErrCodeInvalidArg {
		t.Fatalf("unknown kind err = %v, want invalid_arg KiteError", err)
	}
}
