# Kite Examples

**English** | [Tiếng Việt](README.vi.md)

Runnable Go examples powered by the [Kite](../README.md) Go SDK (`github.com/bizbox-asia/kite/pkg/kite`), demonstrating `Schema.org` normalization (`BuildSchemaGraph`), generic struct binding (`BindMap[T]`), dynamic `schema_map`, and multi-item `shape` extraction.

---

## Supported Platforms

### Social Listing (`examples/social-listing`)
[![TikTok](https://img.shields.io/badge/TikTok-000000?style=flat&logo=tiktok&logoColor=white)](social-listing/schemas/tiktok.json) [![YouTube](https://img.shields.io/badge/YouTube-FF0000?style=flat&logo=youtube&logoColor=white)](social-listing/schemas/youtube.json) [![Threads](https://img.shields.io/badge/Threads-000000?style=flat&logo=threads&logoColor=white)](social-listing/schemas/threads.json) [![Facebook](https://img.shields.io/badge/Facebook-1877F2?style=flat&logo=facebook&logoColor=white)](social-listing/schemas/facebook.json) [![REDnote](https://img.shields.io/badge/REDnote_%E5%B0%8F%E7%BA%A2%E4%B9%A6-FF2442?style=flat&logo=xiaohongshu&logoColor=white)](social-listing/schemas/red.json) [![Douyin](https://img.shields.io/badge/Douyin_%E6%8A%96%E9%9F%B3-111111?style=flat&logo=tiktok&logoColor=white)](social-listing/schemas/douyin.json) [![X](https://img.shields.io/badge/X-000000?style=flat&logo=x&logoColor=white)](social-listing/schemas/x.json) [![Instagram](https://img.shields.io/badge/Instagram-E4405F?style=flat&logo=instagram&logoColor=white)](social-listing/schemas/instagram.json) [![Douyu](https://img.shields.io/badge/Douyu_%E6%96%97%E9%B1%BC-FF5D23?style=flat&logo=twitch&logoColor=white)](social-listing/schemas/douyu.json) [![Baidu](https://img.shields.io/badge/Baidu_%E7%99%BE%E5%BA%A6-2932E1?style=flat&logo=baidu&logoColor=white)](social-listing/schemas/baidu.json)

### E-commerce Listing (`examples/ecommerce-listing`)
[![Amazon](https://img.shields.io/badge/Amazon-232F3E?style=flat&logo=amazon&logoColor=white)](ecommerce-listing/schemas/amazon.json) [![TikTok Shop](https://img.shields.io/badge/TikTok_Shop-000000?style=flat&logo=tiktok&logoColor=white)](ecommerce-listing/schemas/tiktok_shop.json) [![Shopee](https://img.shields.io/badge/Shopee-EE4D2D?style=flat&logo=shopee&logoColor=white)](ecommerce-listing/schemas/shopee.json) [![Lazada](https://img.shields.io/badge/Lazada-0F146D?style=flat&logo=alibabadotcom&logoColor=white)](ecommerce-listing/schemas/lazada.json) [![Taobao](https://img.shields.io/badge/Taobao_%E6%B7%98%E5%AE%9D-FF5000?style=flat&logo=alibabadotcom&logoColor=white)](ecommerce-listing/schemas/taobao.json) [![1688](https://img.shields.io/badge/1688-FF6A00?style=flat&logo=alibabadotcom&logoColor=white)](ecommerce-listing/schemas/1688.json) [![Rakuten](https://img.shields.io/badge/Rakuten_%E6%A5%BD%E5%A4%A9-BF0000?style=flat&logo=rakuten&logoColor=white)](ecommerce-listing/schemas/rakuten.json) [![Marketplace](https://img.shields.io/badge/Marketplace-4F46E5?style=flat&logo=shopify&logoColor=white)](ecommerce-listing/schemas/marketplace.json)

### Developer & Content
[![GitHub](https://img.shields.io/badge/GitHub_Trending-181717?style=flat&logo=github&logoColor=white)](github-trending/schemas/trending.json) [![Go](https://img.shields.io/badge/Kite_Go_SDK-00ADD8?style=flat&logo=go&logoColor=white)](../pkg/kite)

---

## Examples Catalog

| Example | Command | What it extracts | Guide |
| :--- | :--- | :--- | :--- |
| **Book info** | `go run ./examples/book-info` | title, authors, ISBN, publisher, published date, pages, language, format, price, currency, rating, reviews, description, URL | — |
| **Movie info** | `go run ./examples/movie-info` | title, year, release date, directors, genres, actors, duration, runtime in minutes, rating, votes, description, URL | — |
| **News** | `go run ./examples/news` | list of articles: title, summary, published, author, category, URL | — |
| **Social listing** | `go run ./examples/social-listing` | TikTok, YouTube, Threads, Facebook, REDnote, Douyin, X, Instagram (`SocialListing`, `schema_map`, `Extra` dynamic fields) | [social-listing/README.md](social-listing/README.md) |
| **E-commerce listing** | `go run ./examples/ecommerce-listing` | Amazon, TikTok Shop, Shopee, Lazada, Taobao, 1688, Rakuten, marketplaces (`ProductListing`, `schema_map` + DOM fallback) | [ecommerce-listing/README.md](ecommerce-listing/README.md) |
| **GitHub trending** | `go run ./examples/github-trending` | GitHub Trending repos & repo metadata (`article.Box-row`, stars, forks, language, stars_today) | [github-trending/README.md](github-trending/README.md) |

---

## Quick Start (Offline & Live)

By default, every example serves an embedded HTML fixture via `httptest`, so it runs **100% offline** with zero network access. Pass `-url` to scrape a live page:

```bash
# Offline built-in fixtures
go run ./examples/book-info
go run ./examples/movie-info
go run ./examples/news -limit 5
go run ./examples/social-listing -platform red
go run ./examples/social-listing -platform douyin
go run ./examples/social-listing -platform x
go run ./examples/social-listing -platform instagram
go run ./examples/ecommerce-listing -platform lazada
go run ./examples/ecommerce-listing -platform taobao
go run ./examples/ecommerce-listing -platform 1688
go run ./examples/github-trending -mode trending

# Live public URLs (verified)
go run ./examples/github-trending -mode trending -limit 5 -url "https://github.com/trending"
go run ./examples/github-trending -mode repo -url "https://github.com/bizbox-asia/kite"
go run ./examples/ecommerce-listing -platform amazon -mode search -url "https://www.amazon.com/s?k=mechanical+keyboard"
go run ./examples/ecommerce-listing -platform amazon -mode product -url "https://www.amazon.com/dp/B0C8QYB8W6"
go run ./examples/social-listing -platform tiktok -mode feed -url "https://www.tiktok.com/explore"
go run ./examples/social-listing -platform youtube -mode feed -url "https://www.youtube.com/results?search_query=trending+2026"

# Run all example unit & fixture tests
go test -race ./examples/... -count=1
```

> **Note for login-gated platforms:** Shopee, Lazada, Taobao, 1688, Threads, X, Instagram, REDnote, and Douyin often restrict anonymous headless sessions. Use `--user-data-dir` (persistent browser profile) or `save_state`/`load_state` in Kite MCP when scraping authenticated feeds/storefronts.

---

## Shared Flags

| Flag | Default | Meaning |
| :--- | :--- | :--- |
| `-url` | `""` | Target URL; empty = built-in offline `httptest` fixture |
| `-platform` | varies | Platform preset (`social-listing`: `tiktok`, `youtube`, `threads`, `facebook`, `red`, `douyin`, `x`, `instagram`; `ecommerce-listing`: `amazon`, `tiktok_shop`, `shopee`, `lazada`, `taobao`, `1688`, `marketplace`) |
| `-mode` | varies | `post`/`feed` (`social-listing`), `product`/`search` (`ecommerce-listing`), `trending`/`repo` (`github-trending`) |
| `-lang` / `-since` | `""` / `daily` | Language and window filter (`github-trending`) |
| `-limit` | `10`–`15` | Max items returned (`news`, `github-trending`) |
| `-headless` | `true` | Run Chromium headless |
| `-no-sandbox` | `false` | Disable Chromium sandbox |
| `-read` | `false` | Print `Page.Read` markdown instead of JSON (`book-info`, `movie-info`, `news`) |

---

## Using the Same Schemas via Kite MCP

Start the MCP server (optionally with `--toolset=scrape` to cut schema token overhead):

```bash
kite-mcp --headless --toolset=scrape
```

### 1. Single-Roundtrip `navigate` + `extract` (`schema_org` + `schema_map`)

```json
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"demo","version":"1.0"}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"navigate","arguments":{"url":"https://github.com/trending?since=daily","extract":{"mode":"schema","result":"shape","selector":"article.Box-row","limit":5,"fields":{"repo":{"selector":"h2 a","attr":"href","transforms":["strip_prefix:/"]},"language":{"selector":"[itemprop='programmingLanguage']"},"stars":{"selector":"a[href$='/stargazers']","type":"int"}}}}}}
```

### 2. Multi-Step Pipeline (`run_flow`)

Chain `navigate` -> `wait` -> `extract` in a single MCP call:

```json
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"run_flow","arguments":{"steps":[{"tool":"navigate","args":{"url":"https://www.amazon.com/s?k=mechanical+keyboard"}},{"tool":"wait","args":{"selector":"[data-component-type='s-search-result']"}},{"tool":"extract","args":{"schema_ref":"amazon"}}]}}}
```
