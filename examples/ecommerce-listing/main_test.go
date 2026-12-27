package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestEcommerceSchemasMetadataAndBind(t *testing.T) {
	cases := []struct {
		platform  string
		wantName  string
		wantBrand string
		wantPrice float64
		wantCurr  string
		meta      kite.PageMetadata
	}{
		{
			platform:  "amazon",
			wantName:  "Kite Mechanical Keyboard",
			wantBrand: "KeyTech",
			wantPrice: 89.99,
			wantCurr:  "USD",
			meta: kite.PageMetadata{
				URL:     "https://www.amazon.com/dp/B0KITE123",
				BaseURI: "https://www.amazon.com/dp/B0KITE123",
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"https://schema.org/Product"},
					Data: map[string]any{
						"@type": "https://schema.org/Product",
						"name":  "Kite Mechanical Keyboard",
						"sku":   "B0KITE123",
						"brand": map[string]any{"@type": "Brand", "name": "KeyTech"},
						"offers": map[string]any{
							"@type":         "AggregateOffer",
							"lowPrice":      "89.99",
							"highPrice":     "119.99",
							"priceCurrency": "USD",
							"availability":  "https://schema.org/InStock",
						},
						"aggregateRating": map[string]any{
							"ratingValue": "4.7",
							"reviewCount": 1240,
						},
					},
				}},
			},
		},
		{
			platform:  "tiktok_shop",
			wantName:  "Serum Vitamin C 30ml",
			wantBrand: "GlowLab",
			wantPrice: 249000,
			wantCurr:  "VND",
			meta: kite.PageMetadata{
				URL:     "https://shop.tiktok.com/view/product/1729",
				BaseURI: "https://shop.tiktok.com/view/product/1729",
				JSONLD: []kite.JSONLDBlock{
					{
						Type: []string{"Brand"},
						Data: map[string]any{"@type": "Brand", "@id": "#tts-brand", "name": "GlowLab"},
					},
					{
						Type: []string{"Offer"},
						Data: map[string]any{"@type": "Offer", "@id": "#tts-offer", "price": "249000", "priceCurrency": "VND"},
					},
					{
						Type: []string{"Product"},
						Data: map[string]any{
							"@type":      "Product",
							"name":       "Serum Vitamin C 30ml",
							"sku":        "TTS-1729",
							"brand":      map[string]any{"@id": "#tts-brand"},
							"offers":     map[string]any{"@id": "#tts-offer"},
							"flash_sale": true,
							"sold_count": 1520,
						},
					},
				},
			},
		},
		{
			platform:  "shopee",
			wantName:  "Tai Nghe Bluetooth Pro",
			wantBrand: "SoundVN",
			wantPrice: 350000,
			wantCurr:  "VND",
			meta: kite.PageMetadata{
				URL:     "https://shopee.vn/item-i.123.456",
				BaseURI: "https://shopee.vn/item-i.123.456",
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"Product"},
					Data: map[string]any{
						"@type": "Product",
						"name":  "Tai Nghe Bluetooth Pro",
						"brand": map[string]any{"name": "SoundVN"},
						"offers": []any{
							map[string]any{"price": "350000", "priceCurrency": "VND"},
						},
						"shop_location": "TP. Hồ Chí Minh",
					},
				}},
			},
		},
		{
			platform:  "marketplace",
			wantName:  "Smart Desk Lamp",
			wantBrand: "Lumi",
			wantPrice: 45.50,
			wantCurr:  "USD",
			meta: kite.PageMetadata{
				URL:     "https://store.example/p/lamp",
				BaseURI: "https://store.example/p/lamp",
				OpenGraph: map[string]any{
					"og:title":               "Smart Desk Lamp",
					"og:brand":               "Lumi",
					"product:price:amount":   "45.50",
					"product:price:currency": "USD",
					"og:image":               "/img/lamp.jpg",
				},
			},
		},
		{
			platform:  "lazada",
			wantName:  "Bàn Phím Cơ Lazada Mall",
			wantBrand: "KiteTech",
			wantPrice: 699000,
			wantCurr:  "VND",
			meta: kite.PageMetadata{
				URL:     "https://www.lazada.vn/products/ban-phim-i123.html",
				BaseURI: "https://www.lazada.vn/products/ban-phim-i123.html",
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"Product"},
					Data: map[string]any{
						"@type": "Product",
						"name":  "Bàn Phím Cơ Lazada Mall",
						"sku":   "LZD-123",
						"brand": map[string]any{"name": "KiteTech"},
						"offers": map[string]any{
							"price":         "699000",
							"priceCurrency": "VND",
						},
					},
				}},
			},
		},
		{
			platform:  "taobao",
			wantName:  "无线机械键盘 客制化",
			wantBrand: "KiteCN",
			wantPrice: 299,
			wantCurr:  "CNY",
			meta: kite.PageMetadata{
				URL:     "https://item.taobao.com/item.htm?id=888999",
				BaseURI: "https://item.taobao.com/item.htm?id=888999",
				OpenGraph: map[string]any{
					"og:title":               "无线机械键盘 客制化",
					"og:brand":               "KiteCN",
					"product:price:amount":   "299",
					"product:price:currency": "CNY",
				},
			},
		},
		{
			platform:  "1688",
			wantName:  "厂家直销 机械键盘轴体 批发",
			wantBrand: "ShenzhenKite",
			wantPrice: 18.50,
			wantCurr:  "CNY",
			meta: kite.PageMetadata{
				URL:     "https://detail.1688.com/offer/777666.html",
				BaseURI: "https://detail.1688.com/offer/777666.html",
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"Product"},
					Data: map[string]any{
						"@type": "Product",
						"name":  "厂家直销 机械键盘轴体 批发",
						"brand": map[string]any{"name": "ShenzhenKite"},
						"offers": map[string]any{
							"lowPrice":      "18.50",
							"priceCurrency": "CNY",
						},
						"min_order": 10,
					},
				}},
			},
		},
		{
			platform:  "rakuten",
			wantName:  "メカニカルキーボード 日本語配列",
			wantBrand: "KiteJP",
			wantPrice: 12800,
			wantCurr:  "JPY",
			meta: kite.PageMetadata{
				URL:     "https://item.rakuten.co.jp/kitejp/kb-001/",
				BaseURI: "https://item.rakuten.co.jp/kitejp/kb-001/",
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"Product"},
					Data: map[string]any{
						"@type": "Product",
						"name":  "メカニカルキーボード 日本語配列",
						"sku":   "RKT-001",
						"brand": map[string]any{"name": "KiteJP"},
						"offers": map[string]any{
							"price":         "12800",
							"priceCurrency": "JPY",
						},
					},
				}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.platform, func(t *testing.T) {
			prod, err := ExtractProductFromMetadata(tc.platform, tc.meta)
			if err != nil {
				t.Fatalf("ExtractProductFromMetadata(%s): %v", tc.platform, err)
			}
			if prod.Platform != tc.platform {
				t.Fatalf("Platform = %q, want %q", prod.Platform, tc.platform)
			}
			if prod.Name != tc.wantName || prod.Brand != tc.wantBrand {
				t.Fatalf("Name=%q Brand=%q, want %q / %q", prod.Name, prod.Brand, tc.wantName, tc.wantBrand)
			}
			if prod.Price == nil || prod.Price.Amount != tc.wantPrice || prod.Price.Currency != tc.wantCurr {
				t.Fatalf("Price = %+v, want %v %s", prod.Price, tc.wantPrice, tc.wantCurr)
			}
		})
	}
}

func TestEcommerceTemplatesJSONValid(t *testing.T) {
	for _, p := range []string{"amazon", "tiktok_shop", "shopee", "marketplace", "lazada", "taobao", "1688", "rakuten"} {
		b, err := SchemaTemplateJSON(p)
		if err != nil {
			t.Fatalf("SchemaTemplateJSON(%s): %v", p, err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("invalid JSON for %s: %v", p, err)
		}
		if m["mode"] != "schema_org" || m["schema_map"] == nil {
			t.Fatalf("template %s missing mode=schema_org or schema_map: %+v", p, m)
		}
	}
}

func TestEcommerceListingLiveFixtures(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser integration test in -short mode")
	}
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	b, err := kite.Launch(ctx, kite.WithHeadless(true), kite.WithNoSandbox(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	for _, platform := range []string{"amazon", "tiktok_shop", "shopee", "marketplace", "lazada", "taobao", "1688", "rakuten"} {
		html := fixtureHTML(platform)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(html))
		}))
		p, err := b.Page(ctx, srv.URL)
		if err != nil {
			srv.Close()
			t.Fatal(err)
		}
		prod, err := ExtractProduct(ctx, p, platform)
		if err != nil {
			srv.Close()
			t.Fatalf("ExtractProduct(%s): %v", platform, err)
		}
		if prod.Name == "" || prod.Price == nil {
			srv.Close()
			t.Fatalf("unexpected %s product: %+v", platform, prod)
		}
		feed, err := p.Extract(ctx, PlatformSearchOptions(platform, 10))
		srv.Close()
		if err != nil {
			t.Fatalf("PlatformSearchOptions(%s): %v", platform, err)
		}
		if len(feed.Items) == 0 {
			t.Fatalf("expected search items for %s, got 0", platform)
		}
	}
}
