package kite

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExtractRichDSLAndNested(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html>
<html>
<head><base href="https://cdn.example.com/store/"></head>
<body>
  <article class="product">
    <h3>Widget Pro</h3>
    <span class="sale-price">$1,299.99</span>
    <span class="sku">SKU-42</span>
    <a class="link" href="items/42">Details</a>
    <img class="thumb" data-src="img/42.png" />
    <span class="stock">In Stock</span>
    <div class="variant"><span class="color">Red</span><span class="qty">5</span></div>
    <div class="variant"><span class="color">Blue</span><span class="qty">0</span></div>
  </article>
</body>
</html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	res, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: "article.product",
		Fields: map[string]ExtractField{
			"title": {XPath: ".//h3"},
			"price": {Selectors: []string{".missing-price", ".sale-price"}, Type: "money"},
			"sku":   {Selector: ".sku", Regex: `SKU-(\d+)`, Type: "int"},
			"url":   {Selector: "a.link", Attr: "href", Type: "url"},
			"image": {Selector: "img.thumb", TextMode: "src_lazy", ResolveURL: true},
			"stock": {Selector: ".stock", Type: "bool"},
			"variants": {
				ItemSelector: ".variant",
				All:          true,
				Fields: map[string]ExtractField{
					"color": {Selector: ".color"},
					"qty":   {Selector: ".qty", Type: "int"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Extract failed: %v", err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("items len=%d, want 1", len(res.Items))
	}
	it := res.Items[0]
	if it["title"] != "Widget Pro" {
		t.Fatalf("title=%v", it["title"])
	}
	mv, ok := it["price"].(MoneyValue)
	if !ok || mv.Amount != 1299.99 || mv.Currency != "USD" {
		t.Fatalf("price=%#v", it["price"])
	}
	if it["sku"] != 42 {
		t.Fatalf("sku=%#v", it["sku"])
	}
	if it["url"] != "https://cdn.example.com/store/items/42" {
		t.Fatalf("url=%v", it["url"])
	}
	if it["image"] != "https://cdn.example.com/store/img/42.png" {
		t.Fatalf("image=%v", it["image"])
	}
	if it["stock"] != true {
		t.Fatalf("stock=%#v", it["stock"])
	}
	vars, ok := it["variants"].([]map[string]any)
	if !ok || len(vars) != 2 || vars[0]["color"] != "Red" || vars[0]["qty"] != 5 {
		t.Fatalf("variants=%#v", it["variants"])
	}

	if _, err := p.Extract(ctx, ExtractOptions{Mode: "schema", Selector: "div[[[", Fields: map[string]ExtractField{"a": {Selector: "span"}}}); err == nil {
		t.Fatalf("expected error on invalid CSS selector")
	}

	_ = p.Close(ctx)
	if _, err := p.Extract(ctx, ExtractOptions{Mode: "tables"}); !errors.Is(err, ErrPageClosed) {
		t.Fatalf("expected ErrPageClosed, got %v", err)
	}
}

func TestExtractPageMetadataAndRichFrontmatter(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html>
<html lang="en">
<head>
  <title>Test Product</title>
  <meta name="description" content="Great widget">
  <meta name="author" content="Alice">
  <meta property="og:image" content="/img/1.png">
  <meta property="og:image" content="/img/2.png">
  <meta name="twitter:card" content="summary_large_image">
  <link rel="canonical" href="/products/widget">
  <link rel="next" href="/products/widget?page=2">
  <link rel="alternate" type="application/rss+xml" title="Feed" href="/rss.xml">
  <script type="application/ld+json">{"@graph":[{"@type":"Product","name":"Widget"}]}</script>
  <script type="application/ld+json">{bad json</script>
</head>
<body>
  <div itemscope itemtype="https://schema.org/Offer">
    <span itemprop="price">19.99</span>
    <a itemprop="url" href="/offer">Buy</a>
  </div>
  <p>Body text</p>
</body>
</html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	meta, err := p.Metadata(ctx)
	if err != nil {
		t.Fatalf("Metadata failed: %v", err)
	}
	if meta.Lang != "en" || meta.Author != "Alice" || meta.Description != "Great widget" {
		t.Fatalf("meta=%+v", meta)
	}
	if meta.Canonical != srv.URL+"/products/widget" || meta.Links.Next != srv.URL+"/products/widget?page=2" {
		t.Fatalf("links=%+v canonical=%q", meta.Links, meta.Canonical)
	}
	if len(meta.Links.Feeds) != 1 || meta.Links.Feeds[0].Href != srv.URL+"/rss.xml" {
		t.Fatalf("feeds=%+v", meta.Links.Feeds)
	}
	if len(meta.JSONLD) != 2 || meta.JSONLD[1].Error == "" {
		t.Fatalf("jsonld=%+v", meta.JSONLD)
	}
	if len(meta.Microdata) != 1 || meta.Microdata[0].Properties["price"] != "19.99" {
		t.Fatalf("microdata=%+v", meta.Microdata)
	}

	md, err := p.Read(ctx, ReadOptions{Metadata: true, MetadataFormat: "rich"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "canonical:") || !strings.Contains(md, "author:") || !strings.Contains(md, "schema_types:") {
		t.Fatalf("rich frontmatter missing fields:\n%s", md)
	}
}

func TestExtractTablesKVAutoCardsAndDiagnostics(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html>
<html><body>
  <table id="main-tbl">
    <caption>Pricing</caption>
    <thead>
      <tr><th colspan="2">Group</th></tr>
      <tr><th>Value</th><th>Value</th></tr>
    </thead>
    <tbody>
      <tr><td rowspan="2">RowA</td><td>10&#160;&#8203;</td></tr>
      <tr><td>20<table><tr><td>Nested</td></tr></table></td></tr>
    </tbody>
  </table>

  <dl id="specs">
    <dt>Weight</dt><dd>1.2 kg</dd>
    <dt>Color</dt><dd>Black</dd>
  </dl>

  <div class="grid">
    <article class="card"><h3>Card 1</h3><a href="/1">View</a><img src="/1.png"><p>$10</p></article>
    <article class="card"><h3>Card 2</h3><a href="/2">View</a><img src="/2.png"><p>$20</p></article>
    <article class="card"><h3>Card 3</h3><a href="/3">View</a><img src="/3.png"><p>$30</p></article>
  </div>

  <div class="hidden-card" style="display:none"><span class="name">Hidden</span></div>
  <div class="vis-card"><span class="alt">Fallback</span><span class="bad-num">N/A</span></div>
</body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	tblRes, err := p.Extract(ctx, ExtractOptions{Mode: "tables", Selector: "#main-tbl", TableFormat: "both"})
	if err != nil {
		t.Fatal(err)
	}
	if len(tblRes.Tables) != 1 {
		t.Fatalf("tables len=%d, want 1", len(tblRes.Tables))
	}
	tbl := tblRes.Tables[0]
	if tbl.Caption != "Pricing" || tbl.ColCount != 2 || len(tbl.Rows) != 2 {
		t.Fatalf("tbl=%+v", tbl)
	}
	if tbl.Rows[1][0] != "RowA" || tbl.Rows[1][1] != "20" {
		t.Fatalf("spanned/nested row=%#v", tbl.Rows)
	}
	if len(tbl.HeaderKeys) != 2 || tbl.HeaderKeys[0] == tbl.HeaderKeys[1] {
		t.Fatalf("headerKeys=%#v", tbl.HeaderKeys)
	}
	if len(tbl.Records) != 2 {
		t.Fatalf("records=%#v", tbl.Records)
	}

	kvRes, err := p.Extract(ctx, ExtractOptions{Mode: "kv"})
	if err != nil {
		t.Fatal(err)
	}
	if len(kvRes.KeyValues) == 0 || kvRes.KeyValues[0].Pairs["Weight"] != "1.2 kg" {
		t.Fatalf("keyValues=%+v", kvRes.KeyValues)
	}

	cardsRes, err := p.Extract(ctx, ExtractOptions{Mode: "cards"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cardsRes.DetectedLists) == 0 || cardsRes.DetectedLists[0].Count != 3 {
		t.Fatalf("detectedLists=%+v", cardsRes.DetectedLists)
	}

	diagRes, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: ".hidden-card, .vis-card",
		Fields: map[string]ExtractField{
			"label":   {Selectors: []string{".primary", ".alt"}},
			"missing": {Selector: ".nope", NullOnMiss: true},
			"num":     {Selector: ".bad-num", Type: "number"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if diagRes.Diagnostics == nil || diagRes.Diagnostics.SkippedHidden != 1 {
		t.Fatalf("diagnostics=%+v", diagRes.Diagnostics)
	}
	if diagRes.Items[0]["label"] != "Fallback" || diagRes.Items[0]["missing"] != nil {
		t.Fatalf("item=%#v", diagRes.Items[0])
	}
	fd := diagRes.Diagnostics.Fields["label"]
	if fd.FallbackUsed[".alt"] != 1 {
		t.Fatalf("fallbackUsed=%+v", fd)
	}
	if diagRes.Diagnostics.Fields["num"].CoercionErrors != 1 {
		t.Fatalf("num diag=%+v", diagRes.Diagnostics.Fields["num"])
	}
}
