// Command ecommerce-listing extracts normalized product and search-feed data
// for Amazon, TikTok Shop, Shopee, and general e-commerce marketplaces.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func main() {
	platform := flag.String("platform", "amazon", "marketplace: amazon, tiktok_shop, shopee, marketplace, lazada, taobao, 1688, rakuten")
	targetURL := flag.String("url", "", "live URL (empty = built-in offline fixture)")
	mode := flag.String("mode", "product", "extraction mode: product (metadata/schema_org) or search (multi-item shape)")
	headless := flag.Bool("headless", true, "run browser headless")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	u := *targetURL
	if u == "" {
		html := fixtureHTML(*platform)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(html))
		}))
		defer srv.Close()
		u = srv.URL
	}

	b, err := kite.Launch(ctx, kite.WithHeadless(*headless), kite.WithNoSandbox(true))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, u)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var out any
	if *mode == "search" {
		opts := PlatformSearchOptions(*platform, 20)
		if *targetURL != "" {
			opts.WaitMs = 2500
		}
		out, err = p.Extract(ctx, opts)
	} else {
		out, err = ExtractProduct(ctx, p, *platform)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}

func fixtureHTML(platform string) string {
	switch platform {
	case "tiktok_shop":
		return `<!doctype html><html><head><title>TikTok Shop</title>
<script type="application/ld+json">
{"@context":"https://schema.org","@graph":[{"@type":"Brand","@id":"#b","name":"GlowLab"},{"@type":"Product","name":"Serum Vitamin C 30ml","sku":"TTS-1729","brand":{"@id":"#b"},"offers":{"@type":"Offer","price":"249000","priceCurrency":"VND"}}]}
</script></head><body>
<article data-e2e="product-card"><a href="/p/1729"><h3 data-e2e="product-title">Serum Vitamin C 30ml</h3></a><span data-e2e="product-price">249000 VND</span><img src="/img/s.jpg"></article>
</body></html>`
	case "shopee":
		return `<!doctype html><html><head><title>Shopee</title>
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"Product","name":"Tai Nghe Bluetooth Pro","brand":{"name":"SoundVN"},"offers":{"price":"350000","priceCurrency":"VND"}}
</script></head><body>
<div class="shopee-search-item-result__item"><a href="/item-i.1.2"><div data-sqe="name">Tai Nghe Bluetooth Pro</div></a><span class="price">350000 VND</span><img src="/img/e.jpg"></div>
</body></html>`
	case "marketplace":
		return `<!doctype html><html><head><title>Marketplace</title>
<meta property="og:title" content="Smart Desk Lamp" />
<meta property="og:brand" content="Lumi" />
<meta property="product:price:amount" content="45.50" />
<meta property="product:price:currency" content="USD" />
</head><body>
<div class="product-item"><a href="/p/lamp"><h2 class="title">Smart Desk Lamp</h2></a><span class="price">$45.50</span><img src="/img/lamp.jpg"></div>
</body></html>`
	case "lazada":
		return `<!doctype html><html><head><title>Lazada</title>
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"Product","name":"Bàn Phím Cơ Lazada Mall","sku":"LZD-123","brand":{"name":"KiteTech"},"offers":{"price":"699000","priceCurrency":"VND"}}
</script></head><body>
<div data-qa-locator="product-item"><a href="/products/ban-phim-i123.html"><div class="RfADt"><a href="/products/ban-phim-i123.html">Bàn Phím Cơ Lazada Mall</a></div></a><span class="ooOxS">699000 VND</span><img src="/img/lzd.jpg"></div>
</body></html>`
	case "taobao":
		return `<!doctype html><html><head><title>Taobao</title>
<meta property="og:title" content="无线机械键盘 客制化" />
<meta property="og:brand" content="KiteCN" />
<meta property="product:price:amount" content="299" />
<meta property="product:price:currency" content="CNY" />
</head><body>
<article><a href="/item.htm?id=888999"><h3>无线机械键盘 客制化</h3></a><span class="price">299 CNY</span><img src="/img/tb.jpg"></article>
</body></html>`
	case "1688":
		return `<!doctype html><html><head><title>1688</title>
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"Product","name":"厂家直销 机械键盘轴体 批发","brand":{"name":"ShenzhenKite"},"offers":{"lowPrice":"18.50","priceCurrency":"CNY"},"min_order":10}
</script></head><body>
<article data-offer-id="777666"><a href="/offer/777666.html"><h3 class="title">厂家直销 机械键盘轴体 批发</h3></a><span class="price">18.50 CNY</span><span class="moq">10件起批</span><img src="/img/1688.jpg"></article>
</body></html>`
	case "rakuten":
		return `<!doctype html><html><head><title>楽天市場</title>
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"Product","name":"メカニカルキーボード 日本語配列","sku":"RKT-001","brand":{"name":"KiteJP"},"offers":{"price":"12800","priceCurrency":"JPY"}}
</script></head><body>
<div class="searchresultitem"><div class="title"><a href="/kitejp/kb-001/">メカニカルキーボード 日本語配列</a></div><span class="important">12800 JPY</span><img src="/img/rkt.jpg"></div>
</body></html>`
	default: // amazon
		return `<!doctype html><html><head><title>Amazon</title>
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"Product","name":"Kite Mechanical Keyboard","sku":"B0KITE123","brand":{"name":"KeyTech"},"offers":{"@type":"AggregateOffer","lowPrice":"89.99","priceCurrency":"USD"}}
</script></head><body>
<div class="s-result-item" data-asin="B0KITE123"><h2><a href="/dp/B0KITE123"><span>Kite Mechanical Keyboard</span></a></h2><span class="a-price"><span class="a-offscreen">$89.99</span></span><img class="s-image" src="/img/kb.jpg"></div>
</body></html>`
	}
}
