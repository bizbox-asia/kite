# E-commerce Listing Example (`examples/ecommerce-listing`)

Extracts normalized product and search-feed data across **Amazon, TikTok Shop, Shopee, Lazada, Taobao, 1688, Rakuten, and general marketplaces** using Kite's metadata cascade (`JSON-LD @graph/@id` -> `OpenGraph` -> `Meta`) with automatic DOM fallback for sites without JSON-LD (e.g. Amazon product detail pages).

## Run

```bash
# Offline built-in fixtures (no internet required)
go run ./examples/ecommerce-listing -platform amazon
go run ./examples/ecommerce-listing -platform tiktok_shop
go run ./examples/ecommerce-listing -platform shopee
go run ./examples/ecommerce-listing -platform lazada
go run ./examples/ecommerce-listing -platform taobao
go run ./examples/ecommerce-listing -platform 1688
go run ./examples/ecommerce-listing -platform rakuten
go run ./examples/ecommerce-listing -platform marketplace

# Live Amazon search & product detail
go run ./examples/ecommerce-listing -platform amazon -mode search -url "https://www.amazon.com/s?k=mechanical+keyboard"
go run ./examples/ecommerce-listing -platform amazon -mode product -url "https://www.amazon.com/dp/B0C8QYB8W6"
```

## Using with Kite MCP

Copy any template from [`schemas/`](schemas/) (`amazon.json`, `tiktok_shop.json`, `shopee.json`, `marketplace.json`) into `<output-dir>/extract-schemas/`, or pass `schema_map` inline:

```json
{
  "name": "navigate",
  "arguments": {
    "url": "https://shop.example/product/1",
    "extract": {
      "mode": "schema_org",
      "schema_type": "Product",
      "schema_map": {
        "name": ["schema:name", "og:title", "auto:title"],
        "brand": ["schema:brand.name", "schema:brand", "auto:brand"],
        "price": {"schema": ["offers.lowPrice", "offers.price", "price"], "auto": "price", "type": "money"}
      }
    }
  }
}
```

## Verified Live Outputs (Amazon)

### Amazon Search (`https://www.amazon.com/s?k=mechanical+keyboard`, `-mode search`)
- `containerCount`: `35`, `matchedVisible`: `35`, `returned`: `20`, `durationMs`: `2619`

```json
{
  "items": [
    {
      "asin": "B0GJSFDKXM",
      "image": "https://m.media-amazon.com/images/I/61VAI19Rs6L._AC_UY218_.jpg",
      "price": { "amount": 937161, "currency": "VND", "raw": "VND 937,161" },
      "rating": 4.7,
      "reviews": 677,
      "title": "Ajazz AK820 75% Mechanical Gaming Keyboard, Wired Gasket Mount Hot-Swappable Keyboard with Volume Knob, 5-Layer Sound Dampening, PBT Keycaps, 82 Keys, Gray White",
      "url": "https://www.amazon.com/sspa/click?..."
    },
    {
      "asin": "B0C8QYB8W6",
      "image": "https://m.media-amazon.com/images/I/71m+Xv1JKML._AC_UY218_.jpg",
      "price": { "amount": 2213097, "currency": "VND", "raw": "VND 2,213,097" },
      "rating": 4.4,
      "reviews": 515,
      "title": "Razer BlackWidow V4 X Mechanical Gaming Keyboard, Yellow Switches, Black",
      "url": "https://www.amazon.com/Razer-BlackWidow-Mechanical-Doubleshot-Stabilizers/dp/B0C8QYB8W6/..."
    }
  ],
  "stats": { "totalMatched": 35, "returned": 20 }
}
```

### Amazon Product Detail (`https://www.amazon.com/dp/B0C8QYB8W6`, `-mode product`)

```json
{
  "platform": "amazon",
  "name": "Razer BlackWidow V4 X Mechanical Gaming Keyboard, Yellow Switches, Black",
  "price": {
    "amount": 2213097,
    "raw": "VND2,213,097"
  },
  "availability": "In Stock",
  "rating": 4.4,
  "reviewCount": 515,
  "url": "https://www.amazon.com/Razer-BlackWidow-Mechanical-Doubleshot-Stabilizers/dp/B0C8QYB8W6",
  "image": "https://m.media-amazon.com/images/I/71m+Xv1JKML._AC_SY450_.jpg"
}
```

### Offline Fixtures & Live Notes (`tiktok_shop`, `shopee`, `lazada`, `taobao`, `1688`, `rakuten`, `marketplace`)
- `go run ./examples/ecommerce-listing -platform tiktok_shop -mode product`:
  `{"platform":"tiktok_shop","name":"Serum Vitamin C 30ml","brand":"GlowLab","sku":"TTS-1729","price":{"amount":249000,"currency":"VND"}}`
- `go run ./examples/ecommerce-listing -platform shopee -mode product`:
  `{"platform":"shopee","name":"Tai Nghe Bluetooth Pro","brand":"SoundVN","price":{"amount":350000,"currency":"VND"}}`
- `go run ./examples/ecommerce-listing -platform lazada -mode product`:
  `{"platform":"lazada","name":"Bàn Phím Cơ Lazada Mall","brand":"KiteTech","sku":"LZD-123","price":{"amount":699000,"currency":"VND"}}`
- `go run ./examples/ecommerce-listing -platform taobao -mode product`:
  `{"platform":"taobao","name":"无线机械键盘 客制化","brand":"KiteCN","price":{"amount":299,"currency":"CNY"}}`
- `go run ./examples/ecommerce-listing -platform 1688 -mode product`:
  `{"platform":"1688","name":"厂家直销 机械键盘轴体 批发","brand":"ShenzhenKite","price":{"amount":18.5,"currency":"CNY"},"extra":{"min_order":10}}`
- `go run ./examples/ecommerce-listing -platform rakuten -mode product`:
  `{"platform":"rakuten","name":"メカニカルキーボード 日本語配列","brand":"KiteJP","sku":"RKT-001","price":{"amount":12800,"currency":"JPY"}}`
- `go run ./examples/ecommerce-listing -platform marketplace -mode product`:
  `{"platform":"marketplace","name":"Smart Desk Lamp","brand":"Lumi","price":{"amount":45.5,"currency":"USD"}}`
- **Live anonymous note:** Shopee (`shopee.vn/search?...`) closes/redirects unauthenticated headless targets (`cdp -32000`), and TikTok Shop (`shop.tiktok.com/`) redirects to `/us` (`matched 0 elements` without session). Lazada, Taobao, and 1688 also typically require `--user-data-dir` or `load_state` in Kite MCP for authenticated storefronts.

## Tests

```bash
go test -race -v ./examples/ecommerce-listing -count=1
```
