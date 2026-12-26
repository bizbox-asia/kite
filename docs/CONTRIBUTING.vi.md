# Đóng góp cho Kite

[English](CONTRIBUTING.md) · **Tiếng Việt**

Cảm ơn bạn đã thử nghiệm **Kite** và giúp trình tự động hóa trình duyệt qua CDP chạy nhanh, ổn định hơn trên Windows, macOS và Linux. Chúng tôi rất hoan nghênh các báo lỗi, phản hồi tương thích trình duyệt, đề xuất tính năng, kết quả benchmark và Pull Request cho mã nguồn, tài liệu, Makefile/build tooling cũng như bản dịch.

---

## Các hình thức đóng góp

### 1. Báo lỗi & Tương thích trình duyệt/Hệ điều hành

Nếu gặp lỗi crash, treo hoặc kết quả sai lệch, vui lòng mở issue kèm theo:
- **Hệ điều hành & Kiến trúc:** ví dụ Windows 11 (amd64), macOS (Intel / Apple Silicon) hoặc Linux (distro/kernel, amd64/arm64).
- **Phiên bản:** kết quả chạy `go version`, commit hash của Kite (hoặc `go version -m bin/kite-mcp` với binary đã build), và phiên bản trình duyệt (Chrome / Brave / Edge / Chromium, ví dụ `159.0.8154.113`).
- **Thiết lập trình duyệt:** headless hay headed, kiểu kết nối CDP (`--pipe`, `--cdp URL` hoặc WebSocket khởi chạy mặc định), và các cờ liên quan (`--proxy`, `--user-data-dir`, `--runtime-events`, `--navigate-settle`, ...).
- **Cách tái hiện:** câu lệnh hoặc lời gọi MCP tool chính xác (request JSON-RPC thô hoặc tên tool + tham số), kèm kết quả thực tế so với kỳ vọng và log `stderr`.

### 2. Đề xuất tính năng & Benchmark

- Chia sẻ các tác vụ mà tự động hóa trình duyệt vẫn còn chậm/bất tiện, hoặc các công cụ MCP mà AI agent của bạn đang cần.
- Nếu bạn chạy đối chiếu theo [`BENCHMARK.vi.md`](BENCHMARK.vi.md) trên phần cứng, trình duyệt hoặc trang khác, hãy chia sẻ CPU/RAM/OS, phiên bản trình duyệt, lệnh chính xác và số đo thô qua issue. Vui lòng ghi rõ số liệu nào đo trên cùng một máy và số liệu nào do nhà cung cấp công bố.
- MCP tool mới phải có schema, annotations, test và tài liệu được sinh lại (`make docs`); xem [`pkg/mcp/`](../pkg/mcp/).

### 3. Tài liệu, Makefile & Bản dịch

Chào đón các Pull Request cho:
- Sửa lỗi chính tả, làm rõ ví dụ hoặc cải thiện [`README.md`](../README.md), [`docs/TOOLS.md`](TOOLS.md), [`docs/BENCHMARK.md`](BENCHMARK.md) và [`Makefile`](../Makefile) đa nền tảng.
- Cập nhật hoặc bổ sung tài liệu đa ngôn ngữ (`README.vi.md`, `docs/BENCHMARK.vi.md`, `docs/CONTRIBUTING.vi.md`, ...), đảm bảo giữ nguyên cờ lệnh, số lượng tool (`71 tool`) và số liệu benchmark đồng nhất với bản tiếng Anh.

---

## Quy ước phát triển & Workspace

Clone kho mã nguồn và đảm bảo đã cài đặt Go toolchain:

- **Toolchain:** Go `1.27.5+` (xem [`go.mod`](../go.mod)).
- **Module:** `github.com/bizbox-asia/kite` (một Go module duy nhất; dependency ngoài duy nhất là `github.com/gorilla/websocket v1.5.3`).
- **Yêu cầu cho integration test:** trình duyệt họ Chromium (Chrome, Brave, Edge hoặc Chromium; tự nhận diện hoặc đặt `KITE_BROWSER`), kèm tùy chọn `lighthouse` (cho `lighthouse_audit`) và `ffmpeg` (cho MP4 screencast; xem `KITE_FFMPEG` / `KITE_FFMPEG_ENCODER`).
- **Các package:**
  - `pkg/kite/` — thư viện Go public: core tự động hóa trình duyệt (`Browser`, `Page`, `Snapshot`, `Read`, `Wait`, `Act`, input, events, routing, storage, profile, media, trace, Lighthouse).
  - `pkg/mcp/` — MCP stdio server: 71 tool, annotations, path confinement, bộ sinh tài liệu tool.
  - `internal/cdp/` — CDP client tầng thấp (WebSocket/pipe, multiplex request, session routing).
  - `internal/launcher/` — tự tìm Chromium, launch và quản lý vòng đời profile đa nền tảng.
  - `cmd/kite-mcp/` — binary MCP server; `cmd/gendocs/` — sinh và kiểm tra `docs/TOOLS.md`.
  - `examples/` — demo Go SDK chạy được: `book-info`, `movie-info`, `news` (xem [`examples/README.vi.md`](../examples/README.vi.md)).
  - `scripts/` — script đo benchmark & footprint (`//go:build ignore`).

Chạy các bước kiểm tra sau trước khi mở PR. Mọi target đều chạy trên Linux, macOS và Windows với GNU make:

```bash
make fmt-check      # gofmt -l . phải rỗng
make vet            # go vet ./...
make docs-check     # docs/TOOLS.md phải còn đúng
make test           # go test ./... -count=1 -timeout 10m
make test-mcp       # go test ./pkg/mcp/ -v -count=1
make check          # lint (fmt-check + vet + docs-check) + test
```

Nếu muốn chạy trực tiếp bằng Go:

```bash
gofmt -l .
go vet ./...
go mod tidy -diff
go run ./cmd/gendocs -check
go test ./... -count=1 -timeout 10m
go test ./pkg/mcp/ -v -count=1
go test -race ./... -count=1 -timeout 20m
```

Để chẩn đoán môi trường chạy cục bộ (trình duyệt, thư mục output/upload, profile, công cụ tùy chọn, smoke test headless):

```bash
make doctor
kite-mcp doctor --help
```

Doctor nhận cùng các cờ cấu hình browser/profile identity như `kite-mcp` (`--user-data-dir`, `--bin`, `--cdp`, `--proxy`, `--timezone`, `--locale`, `--user-agent`, `--extra-args`, `--pipe`, `--no-sandbox`), nên có thể kiểm tra đúng cấu hình profile/browser mà bạn truyền cho server.

Để kiểm tra ma trận build đa nền tảng (Linux, macOS, Windows trên amd64/arm64):

```bash
make cross        # -> dist/<os>-<arch>/kite-mcp(.exe)
make clean        # xóa bin/ và dist/
```

Lưu ý khi mở PR:
- Giữ mỗi PR tập trung vào một mục tiêu rõ ràng. Cập nhật [`docs/CHANGELOG.md`](CHANGELOG.md) khi có thay đổi hành vi người dùng.
- `docs/TOOLS.md` được sinh từ định nghĩa tool: chạy `make docs` (không sửa tay). `TestToolDocsUpToDate` sẽ fail nếu tài liệu lệch.
- `pkg/mcp/tool_docs_test.go` kiểm tra [`README.md`](../README.md) có đủ mọi cờ của `kite-mcp`, lệnh cài đặt, số lượng tool hiện tại (`71 tool`) và từng đoạn cấu hình MCP client. Hãy cập nhật README khi thêm/bớt cờ hoặc tool.
- Test auto-bypass (`pkg/kite/challenge_bypass_test.go`, `pkg/mcp/challenge_bypass_test.go`) chỉ được dùng `BypassStrategy` mock — không gọi dịch vụ giải CAPTCHA thật hoặc mạng ngoài trong CI — và phải luôn giữ test cho hợp đồng mặc định tắt (không gọi strategy, không click, `human_handoff_required=true`).
- Mọi tuyên bố về benchmark/hiệu năng phải kèm lệnh chính xác và output thô; so sánh trên cùng một máy và tách riêng số liệu do nhà cung cấp công bố.
- CI ([`.github/workflows/ci.yml`](../.github/workflows/ci.yml)) chạy kiểm tra gofmt/vet/tidy, `go test ./...` trên Windows/Ubuntu/macOS, `go test -race ./...` trên Ubuntu, và build `kite-mcp` cho `linux`, `darwin`, `windows`.
- Test sẽ khởi chạy tiến trình trình duyệt thật; hãy chắc chắn không còn tiến trình Chrome/Chromium mồ côi sau khi test lỗi và dọn file tạm trong `tmp/` (đã nằm trong `.gitignore`).

---

## Bảo mật & Giấy phép

- **Bảo mật:** Vui lòng báo cáo lỗ hổng bảo mật riêng tư qua email `security@bizbox.asia`, không mở issue công khai.
- **Giấy phép:** Kite phát hành theo giấy phép Apache License 2.0 ([`LICENSE`](../LICENSE)); file [`LICENSE-LGPL-2.1`](../LICENSE-LGPL-2.1) (GNU Lesser General Public License v2.1) được kèm theo.
