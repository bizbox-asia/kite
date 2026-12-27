package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type testBindItem struct {
	SchemaThing
	Price     MoneyValue     `kite:"schema:offers.price,type:money"`
	AltPrice  *MoneyValue    `kite:"auto:alt_price,type:money"`
	Count     int            `kite:"selector:.count,type:int"`
	Rating    float64        `kite:"auto:rating,type:number"`
	InStock   bool           `kite:"auto:in_stock,type:bool"`
	Published time.Time      `kite:"auto:published_at,type:date"`
	Tags      []string       `kite:"selector:.tag,all"`
	Code      string         `kite:"regex:ID-([0-9]+)"`
	Link      string         `kite:"selector:a,attr:href,resolveUrl"`
	Extra     map[string]any `kite:"extra"`
	Ignored   string         `kite:"-"`
}

func TestBindMapTypedAndExtra(t *testing.T) {
	src := map[string]any{
		"name":         "  Super   Widget ",
		"url":          "/items/42",
		"offers":       map[string]any{"price": "$1,250.50"},
		"alt_price":    "99 EUR",
		"count":        "17",
		"rating":       "4.75",
		"in_stock":     "In Stock",
		"published_at": "2026-12-25T08:00:00Z",
		"tags":         []any{"go", "cdp"},
		"code":         "SKU ID-9081 end",
		"link":         "/buy/42",
		"ignored":      "should-not-bind",
		"vendor":       "Acme",
	}

	got, err := BindMap[testBindItem](src, "https://shop.example/catalog")
	if err != nil {
		t.Fatalf("BindMap error: %v", err)
	}
	if got.Name != "Super Widget" {
		t.Fatalf("Name = %q, want Super Widget", got.Name)
	}
	if got.Price.Amount != 1250.50 || got.Price.Currency != "USD" {
		t.Fatalf("Price = %+v, want 1250.50 USD", got.Price)
	}
	if got.AltPrice == nil || got.AltPrice.Amount != 99 || got.AltPrice.Currency != "EUR" {
		t.Fatalf("AltPrice = %+v, want 99 EUR", got.AltPrice)
	}
	if got.Count != 17 || got.Rating != 4.75 || !got.InStock {
		t.Fatalf("Count=%d Rating=%v InStock=%v", got.Count, got.Rating, got.InStock)
	}
	if got.Published.Year() != 2026 || got.Published.Month() != 12 || got.Published.Day() != 25 {
		t.Fatalf("Published = %v", got.Published)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "go" || got.Tags[1] != "cdp" {
		t.Fatalf("Tags = %v", got.Tags)
	}
	if got.Code != "9081" {
		t.Fatalf("Code = %q, want 9081", got.Code)
	}
	if got.Link != "https://shop.example/buy/42" {
		t.Fatalf("Link = %q", got.Link)
	}
	if got.Ignored != "" {
		t.Fatalf("Ignored = %q, want empty", got.Ignored)
	}
	if got.Extra["vendor"] != "Acme" {
		t.Fatalf("Extra[vendor] = %v, want Acme", got.Extra["vendor"])
	}
}

func TestBindMapInvalidTargetReturnsError(t *testing.T) {
	if _, err := BindMap[int](map[string]any{"a": 1}, ""); err == nil {
		t.Fatal("expected error for non-struct target int")
	}
}

func TestExtractAsAndAutoExtractAs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
<title>Catalog</title>
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"Product","name":"Pro Kite","sku":"PK-1","offers":{"price":"120.00","priceCurrency":"USD"}}
</script>
</head><body>
<div class="card"><h2 class="title">Item A</h2><span class="price">$10.50</span><a href="/a">Buy</a></div>
<div class="card"><h2 class="title">Item B</h2><span class="price">$25.00</span><a href="/b">Buy</a></div>
</body></html>`))
	}))
	defer srv.Close()

	type card struct {
		Title string     `kite:"selector:.title"`
		Price MoneyValue `kite:"selector:.price,type:money"`
		URL   string     `kite:"selector:a,attr:href,resolveUrl"`
	}
	type pageProduct struct {
		Title string     `kite:"auto:title,required"`
		SKU   string     `kite:"auto:sku"`
		Price MoneyValue `kite:"auto:price,type:money"`
	}

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	cards, _, err := ExtractAs[card](ctx, p, ExtractOptions{Selector: ".card"})
	if err != nil {
		t.Fatalf("ExtractAs error: %v", err)
	}
	if len(cards) != 2 || cards[0].Title != "Item A" || cards[0].Price.Amount != 10.50 || cards[1].Price.Amount != 25.00 {
		t.Fatalf("cards = %+v", cards)
	}

	prod, _, err := AutoExtractAs[pageProduct](ctx, p)
	if err != nil {
		t.Fatalf("AutoExtractAs error: %v", err)
	}
	if prod.Title != "Pro Kite" || prod.SKU != "PK-1" || prod.Price.Amount != 120.00 || prod.Price.Currency != "USD" {
		t.Fatalf("prod = %+v", prod)
	}
}

func BenchmarkBindMap(b *testing.B) {
	src := map[string]any{
		"name":         "Aero Kite",
		"url":          "/items/1",
		"offers":       map[string]any{"price": "$49.90"},
		"count":        "5",
		"rating":       "4.9",
		"in_stock":     "true",
		"published_at": "2026-12-25",
		"tags":         []any{"a", "b"},
		"code":         "ID-123",
		"link":         "/go",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := BindMap[testBindItem](src, "https://shop.example"); err != nil {
			b.Fatal(err)
		}
	}
}
