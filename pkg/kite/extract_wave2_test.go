package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAutoMapCascadeAndProvenance(t *testing.T) {
	meta := PageMetadata{
		URL:   "https://shop.test/p/1",
		Title: "OG Title",
		OpenGraph: map[string]any{
			"og:title":       "OG Title",
			"og:description": "OG Desc",
		},
		JSONLD: []JSONLDBlock{
			{
				Type: []string{"Product"},
				Data: map[string]any{
					"name": "JSON-LD Widget",
					"sku":  "SKU-99",
					"offers": map[string]any{
						"price":         "49.99",
						"priceCurrency": "USD",
					},
				},
			},
		},
	}
	domCands := map[string]FieldCandidate{
		"title": {Value: "DOM Title", Raw: "DOM Title", Source: "semantic_dom", Path: "h1", Confidence: 0.65},
		"price": {Value: MoneyValue{Amount: 59.99, Currency: "USD", Raw: "$59.99"}, Raw: "$59.99", Source: "semantic_dom", Path: ".price", Confidence: 0.65},
	}
	mapped := resolveAutoMappedFields(meta, domCands, nil, []string{"title", "price", "sku", "description"})
	if mapped["title"].Value != "JSON-LD Widget" || mapped["title"].Source != "jsonld" || mapped["title"].Confidence < 0.90 {
		t.Fatalf("title=%+v", mapped["title"])
	}
	if len(mapped["title"].Candidates) < 2 {
		t.Fatalf("expected multiple candidates for title, got %+v", mapped["title"].Candidates)
	}
	mv, ok := mapped["price"].Value.(MoneyValue)
	if !ok || mv.Amount != 49.99 || mv.Currency != "USD" || mapped["price"].Source != "jsonld" {
		t.Fatalf("price=%+v", mapped["price"])
	}
	if mapped["description"].Value != "OG Desc" || mapped["description"].Source != "opengraph" {
		t.Fatalf("description=%+v", mapped["description"])
	}
}

func TestAutoExtractDiscoverPaginationAndSingleRoundtrip(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html>
<html lang="en">
<head>
  <title>Catalog Page 2</title>
  <link rel="canonical" href="/catalog?page=2">
  <link rel="prev" href="/catalog?page=1">
  <link rel="next" href="/catalog?page=3">
  <meta property="og:title" content="Catalog Page 2">
  <script type="application/ld+json">{"@type":"Product","name":"Pro Chair","sku":"CHR-1","offers":{"price":"199.00","priceCurrency":"USD"}}</script>
</head>
<body>
  <article>
    <h1>Pro Chair</h1>
    <time datetime="2026-05-01">May 1, 2026</time>
    <a rel="author" href="/authors/bob">Bob</a>
    <form id="login" action="/login" method="post">
      <input name="email" type="email" required />
      <input name="secret" type="password" value="hunter2" />
    </form>
    <table><thead><tr><th>Spec</th><th>Val</th></tr></thead><tbody><tr><td>Height</td><td>80cm</td></tr></tbody></table>
    <div class="grid">
      <div class="card"><h3>Item 1</h3><a href="/i/1">Go</a><img src="/1.png"><span>$10</span></div>
      <div class="card"><h3>Item 2</h3><a href="/i/2">Go</a><img src="/2.png"><span>$20</span></div>
      <div class="card"><h3>Item 3</h3><a href="/i/3">Go</a><img src="/3.png"><span>$30</span></div>
    </div>
    <p>Showing 21–40 of 120</p>
    <button id="more">Load more</button>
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

	mapped, err := p.AutoExtract(ctx, "title", "price", "sku", "published_at", "author")
	if err != nil {
		t.Fatalf("AutoExtract failed: %v", err)
	}
	if mapped["title"].Value != "Pro Chair" || mapped["sku"].Value != "CHR-1" {
		t.Fatalf("mapped=%+v", mapped)
	}
	if mapped["published_at"].Value != "2026-05-01" || mapped["published_at"].Source != "semantic_dom" {
		t.Fatalf("published_at=%+v", mapped["published_at"])
	}
	if mapped["author"].Value != "Bob" {
		t.Fatalf("author=%+v", mapped["author"])
	}

	disc, err := p.Extract(ctx, ExtractOptions{Mode: "auto", IncludePagination: true})
	if err != nil {
		t.Fatalf("Discover/auto failed: %v", err)
	}
	if len(disc.Forms) != 1 || len(disc.Links) == 0 || len(disc.SuggestedSchemas) == 0 {
		t.Fatalf("discover missing fields: forms=%d links=%d schemas=%d", len(disc.Forms), len(disc.Links), len(disc.SuggestedSchemas))
	}
	if disc.Pagination == nil || !disc.Pagination.HasMore || disc.Pagination.NextURL != srv.URL+"/catalog?page=3" || disc.Pagination.TotalItems != 120 {
		t.Fatalf("pagination=%+v", disc.Pagination)
	}

	// Single-roundtrip ReadStructured + Extract cache check
	lr1, err := p.ReadStructured(ctx, LoadOptions{
		IncludeMarkdown:   true,
		IncludeMetadata:   true,
		IncludeTables:     true,
		IncludePagination: true,
	})
	if err != nil {
		t.Fatalf("ReadStructured failed: %v", err)
	}
	if lr1.Markdown == "" || lr1.Metadata == nil || lr1.Extract == nil || lr1.Pagination == nil {
		t.Fatalf("lr1 missing fields: %+v", lr1)
	}
	lr2, err := p.ReadStructured(ctx, LoadOptions{
		IncludeMarkdown:   true,
		IncludeMetadata:   true,
		IncludeTables:     true,
		IncludePagination: true,
	})
	if err != nil || !lr2.CacheHit {
		t.Fatalf("expected CacheHit on 2nd ReadStructured, err=%v cacheHit=%v", err, lr2.CacheHit)
	}
}
