# Ví dụ Kite

[English](README.md) | **Tiếng Việt**

Các ví dụ Go chạy thực tế dùng Go SDK của [Kite](../README.vi.md) (`github.com/bizbox-asia/kite/pkg/kite`), minh họa chuẩn hóa `Schema.org` (`BuildSchemaGraph`), bind trực tiếp vào struct Go (`BindMap[T]`), dynamic `schema_map`, và trích xuất danh sách `shape`.

---

## Các nền tảng hỗ trợ

### Social Listing (`examples/social-listing`)
[![TikTok](https://img.shields.io/badge/TikTok-000000?style=flat&logo=tiktok&logoColor=white)](social-listing/schemas/tiktok.json) [![YouTube](https://img.shields.io/badge/YouTube-FF0000?style=flat&logo=youtube&logoColor=white)](social-listing/schemas/youtube.json) [![Threads](https://img.shields.io/badge/Threads-000000?style=flat&logo=threads&logoColor=white)](social-listing/schemas/threads.json) [![Facebook](https://img.shields.io/badge/Facebook-1877F2?style=flat&logo=facebook&logoColor=white)](social-listing/schemas/facebook.json) [![REDnote](https://img.shields.io/badge/REDnote_%E5%B0%8F%E7%BA%A2%E4%B9%A6-FF2442?style=flat&logo=xiaohongshu&logoColor=white)](social-listing/schemas/red.json) [![Douyin](https://img.shields.io/badge/Douyin_%E6%8A%96%E9%9F%B3-111111?style=flat&logo=tiktok&logoColor=white)](social-listing/schemas/douyin.json) [![X](https://img.shields.io/badge/X-000000?style=flat&logo=x&logoColor=white)](social-listing/schemas/x.json) [![Instagram](https://img.shields.io/badge/Instagram-E4405F?style=flat&logo=instagram&logoColor=white)](social-listing/schemas/instagram.json) [![Douyu](https://img.shields.io/badge/Douyu_%E6%96%97%E9%B1%BC-FF5D23?style=flat&logo=twitch&logoColor=white)](social-listing/schemas/douyu.json) [![Baidu](https://img.shields.io/badge/Baidu_%E7%99%BE%E5%BA%A6-2932E1?style=flat&logo=baidu&logoColor=white)](social-listing/schemas/baidu.json)

### E-commerce Listing (`examples/ecommerce-listing`)
[![Amazon](https://img.shields.io/badge/Amazon-232F3E?style=flat&logo=amazon&logoColor=white)](ecommerce-listing/schemas/amazon.json) [![TikTok Shop](https://img.shields.io/badge/TikTok_Shop-000000?style=flat&logo=tiktok&logoColor=white)](ecommerce-listing/schemas/tiktok_shop.json) [![Shopee](https://img.shields.io/badge/Shopee-EE4D2D?style=flat&logo=shopee&logoColor=white)](ecommerce-listing/schemas/shopee.json) [![Lazada](https://img.shields.io/badge/Lazada-0F146D?style=flat&logo=alibabadotcom&logoColor=white)](ecommerce-listing/schemas/lazada.json) [![Taobao](https://img.shields.io/badge/Taobao_%E6%B7%98%E5%AE%9D-FF5000?style=flat&logo=alibabadotcom&logoColor=white)](ecommerce-listing/schemas/taobao.json) [![1688](https://img.shields.io/badge/1688-FF6A00?style=flat&logo=alibabadotcom&logoColor=white)](ecommerce-listing/schemas/1688.json) [![Rakuten](https://img.shields.io/badge/Rakuten_%E6%A5%BD%E5%A4%A9-BF0000?style=flat&logo=rakuten&logoColor=white)](ecommerce-listing/schemas/rakuten.json) [![Marketplace](https://img.shields.io/badge/Marketplace-4F46E5?style=flat&logo=shopify&logoColor=white)](ecommerce-listing/schemas/marketplace.json)

### Developer & Nội dung
[![GitHub](https://img.shields.io/badge/GitHub_Trending-181717?style=flat&logo=github&logoColor=white)](github-trending/schemas/trending.json) [![Go](https://img.shields.io/badge/Kite_Go_SDK-00ADD8?style=flat&logo=go&logoColor=white)](../pkg/kite)

---

## Danh sách các Example

| Ví dụ | Lệnh chạy | Dữ liệu trích xuất | Tài liệu |
| :--- | :--- | :--- | :--- |
| **Thông tin sách** | `go run ./examples/book-info` | tiêu đề, tác giả, ISBN, NXB, ngày xuất bản, số trang, ngôn ngữ, định dạng, giá, tiền tệ, điểm, số review, mô tả, URL | — |
| **Thông tin phim** | `go run ./examples/movie-info` | tiêu đề, năm, ngày phát hành, đạo diễn, thể loại, diễn viên, thời lượng ISO, phút, điểm, lượt bình chọn, mô tả, URL | — |
| **Tin tức** | `go run ./examples/news` | danh sách bài báo: tiêu đề, tóm tắt, ngày đăng, tác giả, chuyên mục, URL | — |
| **Social listing** | `go run ./examples/social-listing` | TikTok, YouTube, Threads, Facebook, REDnote, Douyin, X, Instagram (`SocialListing`, `schema_map`, `Extra` cho field động) | [social-listing/README.md](social-listing/README.md) |
| **E-commerce listing** | `go run ./examples/ecommerce-listing` | Amazon, TikTok Shop, Shopee, Lazada, Taobao, 1688, Rakuten, sàn TMĐT (`ProductListing`, `schema_map` + DOM fallback) | [ecommerce-listing/README.md](ecommerce-listing/README.md) |
| **GitHub trending** | `go run ./examples/github-trending` | Danh sách repo thịnh hành & chi tiết repo (`article.Box-row`, stars, forks, ngôn ngữ, stars_today) | [github-trending/README.md](github-trending/README.md) |

---

## Chạy nhanh (Offline & Live)

Mặc định mỗi ví dụ tự mở một fixture HTML nhúng sẵn qua `httptest`, nên chạy **100% offline** không cần mạng. Truyền `-url` để lấy dữ liệu trang thật:

```bash
# Chạy offline bằng fixture có sẵn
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

# Chạy live trên các trang public (đã kiểm chứng)
go run ./examples/github-trending -mode trending -limit 5 -url "https://github.com/trending"
go run ./examples/github-trending -mode repo -url "https://github.com/bizbox-asia/kite"
go run ./examples/ecommerce-listing -platform amazon -mode search -url "https://www.amazon.com/s?k=mechanical+keyboard"
go run ./examples/ecommerce-listing -platform amazon -mode product -url "https://www.amazon.com/dp/B0C8QYB8W6"
go run ./examples/social-listing -platform tiktok -mode feed -url "https://www.tiktok.com/explore"
go run ./examples/social-listing -platform youtube -mode feed -url "https://www.youtube.com/results?search_query=trending+2026"

# Chạy toàn bộ unit & fixture test cho examples
go test -race ./examples/... -count=1
```

> **Lưu ý cho các trang yêu cầu đăng nhập:** Shopee, Lazada, Taobao, 1688, Threads, X, Instagram, REDnote và Douyin thường chặn phiên headless ẩn danh. Hãy dùng `--user-data-dir` (profile trình duyệt có sẵn phiên đăng nhập) hoặc `save_state`/`load_state` trong Kite MCP.

---

## Các cờ CLI chính

| Cờ | Mặc định | Ý nghĩa |
| :--- | :--- | :--- |
| `-url` | `""` | URL trang cần lấy dữ liệu; để trống = dùng fixture offline |
| `-platform` | tùy example | Chọn sàn (`social-listing`: `tiktok`, `youtube`, `threads`, `facebook`, `red`, `douyin`, `x`, `instagram`; `ecommerce-listing`: `amazon`, `tiktok_shop`, `shopee`, `lazada`, `taobao`, `1688`, `marketplace`) |
| `-mode` | tùy example | `post`/`feed` (`social-listing`), `product`/`search` (`ecommerce-listing`), `trending`/`repo` (`github-trending`) |
| `-lang` / `-since` | `""` / `daily` | Lọc ngôn ngữ và khoảng thời gian (`github-trending`) |
| `-limit` | `10`–`15` | Số lượng mục tối đa trả về (`news`, `github-trending`) |
| `-headless` | `true` | Chạy Chromium ở chế độ ẩn |
| `-no-sandbox` | `false` | Tắt sandbox của Chromium |
| `-read` | `false` | In markdown từ `Page.Read` thay vì JSON (`book-info`, `movie-info`, `news`) |

---

## Dùng trực tiếp qua Kite MCP

Khởi chạy MCP server (có thể bật `--toolset=scrape` để giảm dung lượng schema gửi LLM):

```bash
kite-mcp --headless --toolset=scrape
```

### 1. Gọi 1 lượt `navigate` + `extract` (`schema_org` + `schema_map`)

```json
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"demo","version":"1.0"}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"navigate","arguments":{"url":"https://github.com/trending?since=daily","extract":{"mode":"schema","result":"shape","selector":"article.Box-row","limit":5,"fields":{"repo":{"selector":"h2 a","attr":"href","transforms":["strip_prefix:/"]},"language":{"selector":"[itemprop='programmingLanguage']"},"stars":{"selector":"a[href$='/stargazers']","type":"int"}}}}}}
```

### 2. Chạy chuỗi nhiều bước trong 1 lượt (`run_flow`)

Gộp `navigate` -> `wait` -> `extract` trong 1 lần gọi MCP:

```json
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"run_flow","arguments":{"steps":[{"tool":"navigate","args":{"url":"https://www.amazon.com/s?k=mechanical+keyboard"}},{"tool":"wait","args":{"selector":"[data-component-type='s-search-result']"}},{"tool":"extract","args":{"schema_ref":"amazon"}}]}}}
```

---

## Yêu cầu hệ thống

- Go 1.27.5+ (xem [`go.mod`](../go.mod))
- Trình duyệt họ Chromium: **Chrome**, **Brave**, **Edge** hoặc **Chromium** (tự nhận diện, hoặc đặt `KITE_BROWSER`)
- Tùy chọn: `lighthouse` và `ffmpeg` cho các MCP tool audit/screencast
