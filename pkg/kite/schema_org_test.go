package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBuildSchemaGraphAndResolveID(t *testing.T) {
	meta := PageMetadata{
		URL:     "https://shop.example/p/1",
		BaseURI: "https://shop.example/p/1",
		JSONLD: []JSONLDBlock{
			{
				Type: []string{"https://schema.org/Brand"},
				Data: map[string]any{
					"@type": "https://schema.org/Brand",
					"@id":   "#brand-1",
					"name":  "KiteGear",
				},
			},
			{
				Type: []string{"http://schema.org/Offer"},
				Data: map[string]any{
					"@type":         "http://schema.org/Offer",
					"@id":           "#offer-1",
					"price":         "49.90",
					"priceCurrency": "USD",
					"availability":  "https://schema.org/InStock",
				},
			},
			{
				Type: []string{"https://schema.org/Product"},
				Data: map[string]any{
					"@type":       "https://schema.org/Product",
					"@id":         "#prod-1",
					"name":        "Aero Kite",
					"sku":         "AK-001",
					"description": "Carbon fiber kite",
					"image":       "/img/kite.png",
					"brand":       map[string]any{"@id": "#brand-1"},
					"offers":      map[string]any{"@id": "#offer-1"},
					"aggregateRating": map[string]any{
						"ratingValue": "4.8",
						"reviewCount": 42,
					},
					"color": "Cobalt",
				},
			},
			{
				// Cycle test: self-referencing @id must not cause infinite recursion.
				Type: []string{"Organization"},
				Data: map[string]any{
					"@type":  "Organization",
					"@id":    "#cycle",
					"name":   "LoopOrg",
					"parent": map[string]any{"@id": "#cycle"},
				},
			},
		},
	}

	g := BuildSchemaGraph(meta)
	if g == nil {
		t.Fatal("BuildSchemaGraph returned nil")
	}
	res := g.ToResult("")
	if res.PrimaryType != "Product" {
		t.Fatalf("PrimaryType = %q, want Product", res.PrimaryType)
	}
	prod, ok := res.Entity.(SchemaProduct)
	if !ok {
		t.Fatalf("Entity type = %T, want SchemaProduct", res.Entity)
	}
	if prod.Name != "Aero Kite" || prod.SKU != "AK-001" || prod.Brand != "KiteGear" {
		t.Fatalf("unexpected product fields: %+v", prod)
	}
	if len(prod.Image) != 1 || prod.Image[0] != "https://shop.example/img/kite.png" {
		t.Fatalf("Image = %v, want resolved URL", prod.Image)
	}
	if len(prod.Offers) != 1 || prod.Offers[0].Price == nil || prod.Offers[0].Price.Amount != 49.90 || prod.Offers[0].Currency != "USD" {
		t.Fatalf("Offers = %+v, want 49.90 USD", prod.Offers)
	}
	if prod.AggregateRating == nil || prod.AggregateRating.RatingValue != 4.8 || prod.AggregateRating.ReviewCount != 42 {
		t.Fatalf("AggregateRating = %+v", prod.AggregateRating)
	}
	if prod.Extra["color"] != "Cobalt" {
		t.Fatalf("Extra[color] = %v, want Cobalt", prod.Extra["color"])
	}
}

func TestBuildSchemaGraphMicrodataAndOpenGraph(t *testing.T) {
	meta := PageMetadata{
		URL:     "https://news.example/a/1",
		BaseURI: "https://news.example/a/1",
		OpenGraph: map[string]any{
			"og:type":        "article",
			"og:title":       "OG Headline",
			"og:description": "OG Desc",
			"og:image":       "https://news.example/cover.jpg",
		},
		Microdata: []MicrodataItem{
			{
				Type: []string{"https://schema.org/NewsArticle"},
				Properties: map[string]any{
					"headline":      "Microdata Headline",
					"author":        "Alice",
					"datePublished": "2026-12-20T10:00:00Z",
				},
			},
		},
	}
	g := BuildSchemaGraph(meta)
	res := g.ToResult("")
	if res.PrimaryType != "NewsArticle" {
		t.Fatalf("PrimaryType = %q, want NewsArticle", res.PrimaryType)
	}
	art, ok := res.Entity.(SchemaArticle)
	if !ok {
		t.Fatalf("Entity type = %T, want SchemaArticle", res.Entity)
	}
	if art.Headline != "Microdata Headline" {
		t.Fatalf("Headline = %q, want Microdata Headline", art.Headline)
	}
	if len(art.Author) != 1 || art.Author[0] != "Alice" {
		t.Fatalf("Author = %v, want [Alice]", art.Author)
	}
	if art.DatePublished != "2026-12-20T10:00:00Z" {
		t.Fatalf("DatePublished = %q", art.DatePublished)
	}
}

func TestAutoExtractResolvesGraphIDAndMicrodata(t *testing.T) {
	meta := PageMetadata{
		URL:     "https://shop.example/item",
		BaseURI: "https://shop.example/item",
		JSONLD: []JSONLDBlock{
			{
				Type: []string{"Brand"},
				Data: map[string]any{"@type": "Brand", "@id": "#b1", "name": "GraphBrand"},
			},
			{
				Type: []string{"Person"},
				Data: map[string]any{"@type": "Person", "@id": "#a1", "name": "GraphAuthor"},
			},
			{
				Type: []string{"https://schema.org/Product"},
				Data: map[string]any{
					"@type":  "https://schema.org/Product",
					"name":   "Graph Product",
					"brand":  map[string]any{"@id": "#b1"},
					"author": map[string]any{"@id": "#a1"},
				},
			},
		},
		Microdata: []MicrodataItem{
			{
				Type: []string{"https://schema.org/Product"},
				Properties: map[string]any{
					"description": "Microdata desc",
					"ratingValue": "4.5",
					"reviewCount": "19",
				},
			},
		},
	}

	got := resolveAutoMappedFields(meta, nil, nil, nil)
	if got["brand"].Value != "GraphBrand" {
		t.Fatalf("brand = %+v, want GraphBrand", got["brand"])
	}
	if got["author"].Value != "GraphAuthor" {
		t.Fatalf("author = %+v, want GraphAuthor", got["author"])
	}
	if got["description"].Value != "Microdata desc" {
		t.Fatalf("description = %+v, want Microdata desc", got["description"])
	}
	if got["rating"].Value != 4.5 {
		t.Fatalf("rating = %+v, want 4.5", got["rating"])
	}
	if got["review_count"].Value != 19 {
		t.Fatalf("review_count = %+v, want 19", got["review_count"])
	}
}

func TestExtractSchemaOrgLivePage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
<title>Live Product</title>
<script type="application/ld+json">
{
  "@context": "https://schema.org",
  "@graph": [
    {"@type": "Brand", "@id": "#br", "name": "LiveBrand"},
    {"@type": "Product", "name": "Live Widget", "sku": "LW-9", "brand": {"@id": "#br"}, "offers": {"@type": "Offer", "price": "19.50", "priceCurrency": "USD"}}
  ]
}
</script>
</head><body><h1>Live Widget</h1></body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.ExtractSchemaOrg(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.PrimaryType != "Product" {
		t.Fatalf("PrimaryType = %q, want Product", res.PrimaryType)
	}
	prod, ok := res.Entity.(SchemaProduct)
	if !ok || prod.Name != "Live Widget" || prod.Brand != "LiveBrand" || prod.SKU != "LW-9" {
		t.Fatalf("unexpected entity: %+v", res.Entity)
	}
}
