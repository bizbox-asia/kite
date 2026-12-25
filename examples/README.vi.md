# Ví dụ Kite

[English](README.md) | **Tiếng Việt**

Các ví dụ Go chạy được, dùng Go SDK của [Kite](../README.vi.md) (`github.com/bizbox-asia/kite/pkg/kite`).

| Ví dụ | Lệnh | Dữ liệu lấy được |
| :--- | :--- | :--- |
| Thông tin sách | `go run ./examples/book-info` | tiêu đề, tác giả, ISBN, nhà xuất bản, ngày xuất bản, số trang, ngôn ngữ, định dạng, giá, tiền tệ, đánh giá, số review, mô tả, URL |
| Thông tin phim | `go run ./examples/movie-info` | tiêu đề, năm, ngày phát hành, đạo diễn, thể loại, diễn viên, thời lượng ISO, thời lượng phút, điểm, lượt bình chọn, mô tả, URL |
| Tin tức | `go run ./examples/news` | danh sách bài báo: tiêu đề, tóm tắt, ngày đăng, tác giả, chuyên mục, URL |

Mặc định mỗi demo tự phục vụ một trang HTML mẫu bằng `httptest`, nên chạy được offline không cần mạng. Truyền `-url` để trỏ tới trang thật:

```bash
go run ./examples/book-info
go run ./examples/book-info -url https://example.com/book
go run ./examples/movie-info -url https://example.com/movie
go run ./examples/news -url https://example.com/news
go run ./examples/news -limit 5
go run ./examples/book-info -read      # in markdown của Kite thay vì JSON
```

## Các cờ chung

| Cờ | Mặc định | Ý nghĩa |
| :--- | :--- | :--- |
| `-url` | `""` | URL trang cần xem; rỗng = dùng fixture offline có sẵn |
| `-headless` | `true` | Chạy trình duyệt không mở cửa sổ |
| `-no-sandbox` | `false` | Tắt sandbox của trình duyệt |
| `-read` | `false` | In markdown từ `Page.Read` thay vì JSON |
| `-limit` | `10` | Số mục tối đa in ra (`news`) |

## Cách các demo hoạt động

1. `kite.Launch(ctx, kite.WithHeadless(...))` khởi chạy trình duyệt họ Chromium.
2. `browser.Page(ctx, url)` mở tab và điều hướng tới fixture hoặc `-url`.
3. `page.Eval(ctx, script, args...)` đọc JSON-LD schema.org (`<script type="application/ld+json">`) và fallback sang DOM selector / meta tag nếu trang không có JSON-LD.
4. `page.Read(ctx, kite.ReadOptions{MaxChars: 4000})` trả markdown gọn khi có cờ `-read`.
5. Kết quả in ra stdout dạng JSON thụt lề; lỗi in ra stderr và trả mã thoát 1.

`examples/internal/demo` chứa phần dùng chung: cờ CLI, fixture nhúng sẵn, bộ đọc JSON-LD và các helper (`Text`, `Names`, `Number`, `DOMText`, `ResolveHref`, `DurationMinutes`).

## Dùng cùng các tool đó qua MCP

Khởi chạy server:

```bash
kite-mcp --headless
```

Sau đó gọi `navigate` rồi `evaluate` hoặc `read` qua stdio, ví dụ:

```json
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"demo","version":"1.0"}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"navigate","arguments":{"url":"https://example.com/book"}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"read","arguments":{"max_chars":4000}}}
```

`evaluate`, `snapshot` + `find`, và `read` dùng chung lõi Go với các ví dụ. Chạy `kite-mcp doctor` trước để kiểm tra cấu hình browser/profile.

## Yêu cầu

- Go 1.27.5+ (xem [`go.mod`](../go.mod))
- Chrome, Brave, Edge hoặc Chromium (tự nhận diện, hoặc đặt `KITE_BROWSER`)
- Tùy chọn: `lighthouse` và `ffmpeg` cho các MCP tool tương ứng
