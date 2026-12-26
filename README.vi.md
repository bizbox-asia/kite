<div align="center">

<img src="docs/assets/kite-hero.jpg" alt="Kite — Go Browser Automation & 71-Tool MCP Server" width="760" />

# Kite

**Lõi tự động hóa trình duyệt viết bằng Go hiệu năng cao và MCP server 71 tool giao tiếp trực tiếp qua Chrome DevTools Protocol (CDP).**

*Bay theo tín hiệu của trang — không Node.js runtime, không chờ mù.*

[![Go](https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat&logo=go&logoColor=white)](go.mod) [![License](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-orange?style=flat)](LICENSE) [![MCP](https://img.shields.io/badge/MCP-71_tools-8A2BE2?style=flat)](#tổng-quan-71-mcp-tool) [![OS](https://img.shields.io/badge/OS-Win%20%7C%20macOS%20%7C%20Linux-lightgrey?style=flat)](#yêu-cầu-hệ-thống) [![CDP](https://img.shields.io/badge/CDP-Chromium_Family-4285F4?style=flat)](#yêu-cầu-hệ-thống)

[Tại sao chọn Kite](#-tại-sao-chọn-kite) · [Benchmark](#-benchmark) · [Năng lực lõi](#-năng-lực-lõi) · [Cài đặt nhanh](#-cài-đặt-nhanh) · [Doctor](#doctor) · [Cấu hình MCP](#-cấu-hình-mcp-client) · [Go SDK](#-dùng-từ-go) · [71 MCP Tool](#-tổng-quan-71-mcp-tool)

[English](README.md) · **Tiếng Việt** · [简体中文](README.zh-CN.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Bahasa Indonesia](README.id.md) · [Español](README.es.md) · [Français](README.fr.md) · [Deutsch](README.de.md) · [Português](README.pt-BR.md) · [Русский](README.ru.md)

</div>

---

## Tại sao chọn Kite?

Một binary Go tĩnh duy nhất nói chuyện **WebSocket hoặc Pipe CDP** trực tiếp với Chromium — tối ưu cho AI agent và các tác vụ automation cần độ trễ thấp, ẩn danh tốt:

- **Tích hợp sẵn Anti-detect & `--human-input`** — tắt `Runtime` domain mặc định (không lộ `Runtime.enable`), đồng bộ UA-CH & `navigator.platform`, chặn rò rỉ WebRTC qua proxy, profile `kite-profile.json` fail-closed, cùng tùy chọn quỹ đạo chuột cubic-eased và nhịp gõ phím giống người.
- **Nhanh hơn cả stack Rust & Node.js** — nhanh hơn **3,99×** toàn trình (**37,30×** ở bước đọc trang) so với BrowserOS neo (Rust) trên trang thật, nhờ snapshot cache phía Go và `EvalBatch` gom nhiều script trong 1 roundtrip.
- **Chờ DOM ổn định không đoán mò** — theo dõi mutation counter ngay trong trang thay cho `sleep()` cố định, kết hợp `act` một call (hành động → chờ ổn định → kiểm tra → diff).
- **Thiết kế cho AI agent & tối ưu token** — `read`/`snapshot` hỗ trợ phân trang, lọc phần tử ẩn và 71 MCP tool dùng chung một lõi Go.
- **Không phình Node.js** — chỉ 1 dependency ngoài (`gorilla/websocket`), cô lập file chặt chẽ bằng `os.Root`, và attach mode không phá tab người dùng.

---

## Benchmark

<div align="center">

<img src="docs/assets/kite-architecture.jpg" alt="Kite Architecture & Performance Benchmarks" width="760" />

</div>

### Kite (Go) vs BrowserOS neo (Rust) — Benchmark thực tế qua MCP

<div align="center">

<img src="docs/assets/kite-vs-browseros.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) Benchmark" width="760" />

</div>

Đo công bằng **cùng tái dùng 1 tab** trên **15 repository GitHub live** (30 step: `navigate`/`goto` + `read` toàn trang, 1 pass, 0 lỗi ở cả 2 engine): Kite (Go) vượt trội BrowserOS neo (Rust) ở mọi bước — **nhanh hơn 2,88× khi điều hướng**, **nhanh hơn 37,30× khi đọc trang** (median **45 ms** vs **1.642 ms**) và **nhanh hơn 3,99× toàn trình**:

| Chỉ số | Kite (Go) | BrowserOS neo (Rust) | Chênh lệch |
| :--- | ---: | ---: | :--- |
| **Đọc toàn trang (tổng 15 trang)** | **797 ms** | 29.728 ms | **Nhanh hơn 37,30×** |
| **Trung bình đọc / trang** | **53,1 ms** (median 45 ms) | 1.981,9 ms (median 1.642 ms) | **Nhanh hơn 37,30×** |
| **Điều hướng / Goto (tổng 15 trang)** | **23.911 ms** | 68.897 ms | **Nhanh hơn 2,88×** |
| **Tổng thời gian toàn trình (30 step)** | **24,72 s** | 98,63 s | **Nhanh hơn 3,99×** |
| **Trung bình tổng / trang** | **1,65 s** (median 1,48 s) | 6,58 s (median 6,51 s) | **Nhanh hơn 3,99×** |

*Ghi chú phương pháp: Cả hai engine cùng tái dùng 1 tab (`navigate`/`goto` + `read`) trên cùng 15 URL; số đo 1 lượt trên mạng Internet thật.*

<div align="center">

<img src="docs/assets/kite-vs-browseros-full.jpg" alt="Bảng so sánh Benchmark đầy đủ Kite (Go) vs BrowserOS neo (Rust)" width="760" />

</div>

### Microbenchmark & Obstacle Course

Đo trên Windows 10 (2× Intel Xeon E5-2697 v2, 24 core / 48 logical), Go 1.27.5, Chrome 159.0.8154.113 headless, fixture local qua `httptest`. Thấp hơn là tốt hơn. Chi tiết đầy đủ và lệnh tái lập xem tại [`docs/BENCHMARK.vi.md`](docs/BENCHMARK.vi.md).

| Thao tác | Kite | Đối chiếu | Tỉ lệ |
| :--- | ---: | ---: | ---: |
| `GetAttribute` (cache hit) | **64,58 ns** | Live CDP: 609,23 µs | **9.434×** |
| `EvalBatch` (n=1000, 1 roundtrip) | **7,41 ms** | 1.000 `Eval` tuần tự: 520,92 ms | **70,31×** |
| `Find` (snapshot cache) | **9,0 µs** | — | — |
| `Grep` (snapshot cache) | **9,5 µs** | Content grep: 0,95 ms | **100×** |
| `Snapshot` (500 link) | **14,09 ms** | `AXTree` (500 link): 199,70 ms | **14,17×** |
| `Read` (longread / 500 link) | **1,39 ms** / **8,08 ms** | — | — |
| `Navigate` (settle mặc định vs không settle) | **190,89 ms** | Không settle: 102,43 ms | — |
| MCP `ping` (JSON-RPC stdio) | **29,6 µs** | — | — |
| Obstacle course 33 stage (median) | **136,1 ms** (32,3 ms không settle) | Playwright settle: 153,9 ms | **1,13×** |

---

## Năng lực lõi

- **Tiết kiệm token với `read` & `snapshot`** — hỗ trợ `offset`, `max_chars`, `max_inline`, `save_to`, kèm cắt tỉa phần tử ẩn (`<details>` đóng, `display:none`, `visibility:hidden`, `content-visibility:hidden`).
- **Kiểm tra khả năng tương tác & `wait` tổ hợp** — hit-test che khuất (`pointer-events`/`inert`) trước khi click; `wait` ghép điều kiện AND (`enabled`, `editable`, `checked`, `stable`, `url`, `networkIdle`, custom JS).
- **Iframe, Shadow DOM & mock route không block** — ref ổn định xuyên Shadow DOM và cây frame (`snapshot {frame}`); `route` theo glob (`fulfill`/`abort`/`continue`, `delay_ms` độc lập).
- **Telemetry, audit & media** — ring buffer O(1) cho network/console (`postData`, timing, redirect), CDP trace, heap snapshot, Lighthouse, PDF và MP4 screencast (`ffmpeg`).
- **An toàn mặc định** — cô lập đường dẫn bằng `os.Root` (`0600`/`0700`), che password thành `[redacted]`, kiểm soát upload và attach mode không đóng tab người dùng.

---

## Yêu cầu hệ thống

- **Go 1.27.5+** (xem [`go.mod`](go.mod))
- Trình duyệt họ Chromium: **Chrome**, **Brave**, **Edge** hoặc **Chromium** (tự nhận diện, hoặc đặt `KITE_BROWSER`)
- Tùy chọn: `lighthouse` (cho `lighthouse_audit`), `ffmpeg` (cho `screencast_stop` với `video: true`; cấu hình qua `KITE_FFMPEG` và `KITE_FFMPEG_ENCODER`)

---

## Cài đặt nhanh

### Cài đặt 1 dòng (Khuyên dùng)

**Qua npm / npx (không cần cài Go):**

```bash
npx -y @bizbox/kite-mcp doctor
# hoặc cài global:
npm install -g @bizbox/kite-mcp
```

**Linux / macOS (binary độc lập):**

```bash
curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
```

**Windows (PowerShell binary độc lập):**

```powershell
irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
```

### Cài đặt nhanh dành cho AI Agents

Đăng ký `kite` trực tiếp qua CLI (dùng `npx -y @bizbox/kite-mcp`, không cần cài Go):

```bash
# Claude Code
claude mcp add kite -- npx -y @bizbox/kite-mcp --headless

# Codex CLI
codex mcp add kite -- npx -y @bizbox/kite-mcp --headless
```

Hoặc copy-paste prompt sau vào **Claude Code, Cursor, OpenCode, Codex hoặc Antigravity** để agent tự cài đặt và kiểm tra môi trường:

```text
Chạy `npx -y @bizbox/kite-mcp doctor --json` để kiểm tra trình duyệt/profile, rồi thêm `kite` (`npx -y @bizbox/kite-mcp --headless`) vào cấu hình MCP client của tôi.
```

### Cài bằng Go / Build từ mã nguồn

```bash
go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest
```

Hoặc build từ mã nguồn:

```bash
go build -o bin/kite-mcp ./cmd/kite-mcp
```

Hoặc build bằng `Makefile` đa nền tảng (Linux, macOS, Windows — GNU make):

```bash
make build                # binary cho máy hiện tại -> bin/kite-mcp(.exe)
make build-gendocs       # bộ sinh tài liệu -> bin/gendocs(.exe)
make cross                # mọi nền tảng -> dist/<os>-<arch>/kite-mcp(.exe)
make cross-linux-amd64   # một nền tảng, ví dụ linux/amd64
make help                 # danh sách tất cả target
```

`make cross` build `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`, `windows/arm64` với `CGO_ENABLED=0` và `-trimpath`. Có thể đổi danh sách bằng `PLATFORMS`, ví dụ `make cross PLATFORMS="linux/amd64 windows/amd64"`.

Kiểm tra nhanh MCP stdio server:

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"initialize"}' | kite-mcp
```

Demo Go SDK chạy được cho **thông tin sách**, **thông tin phim** và **tin tức**: [`examples/README.vi.md`](examples/README.vi.md).

---

## Doctor

`kite-mcp doctor` kiểm tra môi trường cục bộ theo đúng cấu hình browser/profile mà server dùng và tự động sửa các lỗi an toàn trước khi chạy server:

```bash
kite-mcp doctor                       # kiểm tra + tự sửa (mặc định)
kite-mcp doctor --json               # báo cáo dạng JSON
kite-mcp doctor --fix=false          # chỉ báo cáo, không thay đổi
kite-mcp doctor --strict             # trả mã lỗi nếu còn cảnh báo
kite-mcp doctor --user-data-dir ./profiles/shop --timezone Asia/Ho_Chi_Minh --locale vi-VN
kite-mcp doctor --cdp ws://127.0.0.1:9222/devtools/browser/<id>
kite-mcp doctor --bin /path/to/chrome --proxy socks5://127.0.0.1:1080 --pipe
kite-mcp doctor --output-dir ./tmp --upload-root ./uploads
```

Các hạng mục kiểm tra:
- Tìm trình duyệt họ Chromium (`--bin`, `KITE_BROWSER`, rồi tự động dò). Ở attach mode (`--cdp`), kiểm tra binary trình duyệt cục bộ được bỏ qua và `--bin` được báo là không có tác dụng.
- Kiểm tra CDP endpoint nếu có (`--cdp ws://...`).
- Các cờ cấu hình trình duyệt: `--proxy` (URL `http`/`https`/`socks4`/`socks5`), `--timezone` (tên IANA), `--locale`, `--user-agent`, `--extra-args`, `--pipe`.
- Thư mục output (`--output-dir`, mặc định `<cwd>/tmp/`) và các upload root (`--upload-root`, mặc định `<cwd>/uploads`).
- Profile bền (`--user-data-dir`): xác thực `kite-profile.json`, sửa metadata còn thiếu, sao lưu file hỏng thành `kite-profile.json.corrupt-<timestamp>` rồi tạo danh tính mới, xoá file tạm `.kite-profile-*.tmp` còn sót, và áp dụng đúng kiểm tra xung đột fail-closed như `Launch` với `--proxy`, `--timezone`, `--locale`, `--user-agent` (xung đột bị báo lỗi, không tự ghi đè). Khi profile còn thiếu và có truyền cờ identity, `kite-profile.json` mới được tạo từ các cờ đó.
- Các temp profile cũ `kite-profile-*` trong thư mục tạm của hệ điều hành (cũ hơn `--stale-profile-age`, mặc định `24h`, và không còn trả lời trên cổng DevTools).
- Công cụ tùy chọn: `lighthouse` (`KITE_LIGHTHOUSE`) và `ffmpeg` (`KITE_FFMPEG`).
- Smoke test headless: khởi chạy trình duyệt với các cờ browser/profile đã cấu hình (`--proxy`, `--timezone`, `--locale`, `--user-agent`, `--extra-args`, `--pipe`), mở tab, đánh giá `1 + 1`; nếu thất bại khi chưa bật no-sandbox sẽ thử lại một lần với `--no-sandbox` để gợi ý (`--smoke=false` để bỏ qua).

Các sửa lỗi tự động an toàn (`--fix`, mặc định `true`): tạo thư mục output/upload/profile còn thiếu với quyền `0700`, siết quyền thư mục output/upload rộng hơn `0700` và file profile rộng hơn `0600` trên Unix, sửa hoặc thay thế JSON profile, xoá temp profile `kite-profile-*` cũ. Exit code: `0` khi không còn lỗi, `1` khi còn lỗi (hoặc còn cảnh báo với `--strict`), `2` khi tham số không hợp lệ.

| Cờ doctor | Mặc định | Ý nghĩa |
| :--- | :--- | :--- |
| `--fix` | `true` | Áp dụng các sửa lỗi tự động an toàn |
| `--json` | `false` | In báo cáo dạng JSON |
| `--strict` | `false` | Trả mã lỗi nếu còn cảnh báo |
| `--output-dir` | `<cwd>/tmp/` | Thư mục output cần kiểm tra |
| `--upload-root` | `<cwd>/uploads/` | Upload root cần kiểm tra (lặp lại hoặc phân cách dấu phẩy) |
| `--user-data-dir` | `""` | Thư mục profile bền cần xác thực/sửa |
| `--bin` | `""` | File thực thi trình duyệt cần kiểm tra (mặc định: tự dò) |
| `--cdp` | `""` | DevTools WebSocket URL cần kiểm tra (attach mode) |
| `--no-sandbox` | `false` | Truyền `--no-sandbox` cho trình duyệt smoke test |
| `--pipe` | `false` | Dùng CDP pipe transport cho trình duyệt smoke test |
| `--proxy` | `""` | Proxy URL của trình duyệt cần kiểm tra và so khớp profile |
| `--timezone` | `""` | Timezone IANA cần kiểm tra và so khớp profile |
| `--locale` | `""` | Locale trình duyệt cần kiểm tra và so khớp profile |
| `--user-agent` | `""` | User-Agent override cần kiểm tra và so khớp profile |
| `--extra-args` | `""` | Các cờ trình duyệt bổ sung (phân cách dấu phẩy) cho smoke test |
| `--smoke` | `true` | Khởi chạy trình duyệt headless và đánh giá `1 + 1` |
| `--timeout` | `30s` | Thời gian timeout cho kiểm tra browser/CDP |
| `--stale-profile-age` | `24h` | Thời gian tối thiểu trước khi xoá temp profile `kite-profile-*` không còn dùng |

---

## Cấu hình MCP Client

`kite-mcp` giao tiếp JSON-RPC 2.0 qua `stdin`/`stdout` (toàn bộ log chẩn đoán đi ra `stderr`).

<details open>
<summary><strong>Claude Desktop</strong></summary>

```json
{
  "mcpServers": {
    "kite": {
      "command": "npx",
      "args": ["-y", "@bizbox/kite-mcp", "--headless"]
    }
  }
}
```

</details>

<details>
<summary><strong>Cursor</strong></summary>

```json
{
  "mcpServers": {
    "kite": {
      "command": "npx",
      "args": ["-y", "@bizbox/kite-mcp", "--headless", "--runtime-events"]
    }
  }
}
```

</details>

<details>
<summary><strong>Codex CLI</strong></summary>

```toml
[mcp_servers.kite]
command = "npx"
args = ["-y", "@bizbox/kite-mcp", "--headless"]
```

</details>

<details>
<summary><strong>OpenCode</strong></summary>

```json
{
  "mcp": {
    "kite": {
      "type": "local",
      "command": ["npx", "-y", "@bizbox/kite-mcp", "--headless"]
    }
  }
}
```

</details>

---

## Dùng từ Go

Nhúng trực tiếp `github.com/bizbox-asia/kite/pkg/kite` vào ứng dụng Go:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func main() {
	ctx := context.Background()
	b, err := kite.Launch(ctx, kite.WithHeadless(true), kite.WithNoSandbox(true))
	if err != nil {
		log.Fatal(err)
	}
	defer b.Close()

	p, err := b.Page(ctx, "https://example.com")
	if err != nil {
		log.Fatal(err)
	}

	title, err := p.Eval(ctx, "document.title")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Title:", title.String())

	snap, err := p.Snapshot(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(snap.String())
}
```

Attach vào trình duyệt đang chạy mà không làm ảnh hưởng các tab sẵn có của người dùng:

```go
b, err := kite.Connect(ctx, "ws://127.0.0.1:9222/devtools/browser/<id>")
```

Ở attach mode, Kite không nhận quản lý hay đóng các tab sẵn có; `close_browser` chỉ detach và để trình duyệt tiếp tục chạy.

Mặc định hành vi với challenge là phát hiện và nhờ người thật (human handoff). Muốn bật auto-bypass phải opt-in rõ ràng bằng `WithAutoBypass(true)` kèm một `BypassStrategy` (nếu không đăng ký strategy nào, Kite dùng strategy có sẵn `ClickCheckboxBypass`):

```go
b, err := kite.Launch(ctx,
	kite.WithHeadless(true),
	kite.WithAutoBypass(true),                           // opt-in rõ ràng; mặc định false
	kite.WithBypassStrategy(kite.ClickCheckboxBypass{}), // tùy chọn: mặc định dùng bản có sẵn khi bỏ trống
	kite.WithBypassTimeout(5*time.Second),              // timeout cứng cho mỗi lần thử
	kite.WithBypassMaxAttempts(1),                      // số lần thử có giới hạn (tối đa 3)
)

p, err := b.Page(ctx, "https://example.com")
rep, err := p.HandleChallenge(ctx)
fmt.Printf("detected=%v provider=%s bypass=%s handoff=%v\n",
	rep.Detected, rep.Provider, rep.BypassStatus, rep.HumanHandoffRequired)
```

`DetectChallenge` luôn chỉ phát hiện (không bao giờ bypass). `HandleChallenge` khi chưa opt-in trả `bypass_attempted=false`, `bypass_status="not_attempted"`, `human_handoff_required=true` và không click, không điều hướng, không gọi solver. Detection coi widget CAPTCHA đã có response token (`cf-turnstile-response`, `g-recaptcha-response`, `h-captcha-response`) là đã solved, không phải challenge đang hoạt động. Strategy trả `nil` vẫn được xác minh bằng cách phát hiện lại trên trang (dấu hiệu challenge đã mất hoặc response token đã có giá trị); nếu challenge vẫn còn thì lần thử đó bị tính là thất bại và `human_handoff_required=true`.

---

## Tổng quan 71 MCP Tool

Kite cung cấp **71 MCP tool** kèm đầy đủ JSON schema và annotations (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`). Xem tài liệu chi tiết tại [`docs/TOOLS.md`](docs/TOOLS.md).

| Nhóm | Công cụ |
| :--- | :--- |
| **Điều hướng & Tab** | `navigate`, `go_back`, `go_forward`, `reload`, `tabs`, `close_browser`, `resize` |
| **Quan sát & Trích xuất** | `snapshot`, `read`, `find`, `grep`, `evaluate`, `get_attribute`, `get_css_styles`, `list_frames`, `get_html`, `list_console_messages` |
| **Tương tác & Form** | `click`, `fill`, `fill_form`, `act`, `press_key`, `key_down`, `key_up`, `mouse`, `hover`, `select_option`, `scroll`, `drag`, `handle_dialog`, `upload_file`, `drop` |
| **Chờ & Kiểm tra** | `wait`, `expect` |
| **Storage & State** | `get_cookies`, `set_cookies`, `clear_cookies`, `local_storage`, `session_storage`, `save_state`, `load_state` |
| **Network & Hiệu năng** | `route`, `unroute`, `list_routes`, `list_network_requests`, `get_network_request`, `trace_start`, `trace_stop`, `trace_analyze`, `trace_export`, `lighthouse_audit`, `heap_snapshot` |
| **Media & Chụp trang** | `screenshot`, `pdf`, `screencast_start`, `screencast_stop` |
| **Giả lập & Profile** | `emulate`, `profile_create`, `profile_show`, `profile_export`, `profile_list` |

`check_challenge` cho biết trang hiện tại có phải trang CAPTCHA/chống bot hay không (Cloudflare Turnstile, reCAPTCHA, hCaptcha, DataDome, PerimeterX, Cloudflare block, HTTP 403) và `human_handoff_required` có `true` hay không. `navigate` và `act` cũng trả `structuredContent.human_handoff_required` + `structuredContent.challenge` (đồng thời nối `[human_handoff_required: provider (reason)]` vào text). `navigate`, `act` và `check_challenge` đều trả kết quả bypass (`bypass_attempted`, `bypass_status`, `bypass_provider`, `bypass_attempts`, `bypass_latency_ms`, `bypass_error`) ở cả cấp cao nhất của `structuredContent` lẫn trong object `challenge`.

Mặc định Kite **không bao giờ tự động vượt challenge**: `bypass_attempted=false`, `bypass_status="not_attempted"`, `human_handoff_required=true`, không click, không điều hướng, không gọi solver. Truyền `--auto-bypass` để opt-in (issue [#24](https://github.com/bizbox-asia/kite/issues/24)): Kite chạy `BypassStrategy` đã đăng ký, mặc định dùng strategy có sẵn `click-checkbox` cho Turnstile/hCaptcha/reCAPTCHA khi chưa đăng ký strategy nào, giới hạn bởi `--bypass-timeout` (mặc định `5s`) và `--bypass-max-attempts` (mặc định `1`, tối đa `3`). Strategy có sẵn chờ widget hiển thị trong phạm vi timeout của lần thử trước khi click. Bypass thành công được xác minh bằng cách phát hiện lại (dấu hiệu challenge đã mất hoặc response token đã có giá trị) và trả `human_handoff_required=false` + `bypass_status="succeeded"`; thất bại, timeout hoặc provider không hỗ trợ vẫn giữ `human_handoff_required=true` kèm lý do đã che bí mật trong `bypass_error`. Lưu ý CAPTCHA tương tác có thể nâng từ checkbox lên thử thách chọn ảnh; khi đó strategy có sẵn sẽ thất bại an toàn và giữ nguyên human handoff. Các trang WAF block/access denied (`cloudflare`, `http-403`, `datadome`, `perimeterx`) không được strategy có sẵn xử lý và vẫn nhờ người thật trừ khi có custom strategy hỗ trợ. Mọi lần thử đều được ghi audit log ra stderr (`challenge_bypass: ...`) với thông tin nhạy cảm được che bởi `RedactCredentials`.

---

## Bảo mật & Cô lập đường dẫn

<div align="center">

<img src="docs/assets/kite-stealth-security.jpg" alt="Built for Stealth & Zero-Trust Automation" width="760" />

</div>

- **Cô lập filesystem (`os.Root`)**: Mọi thao tác đọc/ghi file của MCP đều bị giam trong `--output-dir` (mặc định `<cwd>/tmp`). Đường dẫn tuyệt đối (trừ khi bật `--allow-absolute-paths`), `..` traversal, UNC/device path, tên dành riêng trên Windows, ký tự điều khiển, dấu chấm/khoảng trắng cuối tên và symlink thoát khỏi root đều bị từ chối.
- **Quyền file tối thiểu**: File tạo mới có mode `0600`; thư mục tạo mới có mode `0700`.
- **Kiểm soát upload**: `upload_file` và `drop` chỉ chấp nhận file thường trong `--upload-root` (tối đa 20 file, tối đa 10 MiB/file) và chặn các tên nhạy cảm (`id_rsa`, `.env`, `Login Data`, `Cookies`, `*.pem`...).
- **Che dữ liệu nhạy cảm**: Input password được mask thành `[redacted]` trong `snapshot` và `get_attribute` (trừ khi truyền `--include-secrets`). Dòng audit log auto-bypass và `bypass_error` được làm sạch bằng `kite.RedactCredentials` (userinfo trong URL, tham số bí mật dạng query/form, bearer token).
- **Ẩn danh & vệ sinh runtime**: Domain `Runtime` và `Log` tắt mặc định (`--runtime-events` để bật); chính sách chống rò rỉ WebRTC được tự động áp dụng khi dùng `--proxy`.

---

## Flag CLI & Biến môi trường

<details>
<summary><strong>Danh sách đầy đủ các flag của <code>kite-mcp</code></strong></summary>

| Flag | Mặc định | Mô tả |
| --- | --- | --- |
| `--headless` | `false` | Chạy trình duyệt ở chế độ headless. |
| `--bin` | `""` | Đường dẫn binary trình duyệt (tự dò nếu để trống). |
| `--cdp` | `""` | Attach vào trình duyệt đang chạy tại DevTools WebSocket URL này. |
| `--pipe` | `false` | Dùng CDP pipe transport thay cho WebSocket (lưu ý: pipe có thể lộ `navigator.webdriver`). |
| `--no-sandbox` | `false` | Tắt sandbox của trình duyệt. |
| `--runtime-events` | `false` | Bật CDP `Runtime` + `Log` để bắt console/exception (tắt mặc định để giảm dấu vết anti-bot). |
| `--human-input` | `false` | Mô phỏng quỹ đạo chuột và nhịp gõ phím giống người. |
| `--user-data-dir` | `""` | Dùng lại thư mục profile (bắt buộc khớp `kite-profile.json` trừ khi override). |
| `--keep-profile` | `false` | Giữ lại thư mục profile sau khi đóng trình duyệt. |
| `--timezone` | `""` | Override múi giờ trình duyệt (vd `Asia/Ho_Chi_Minh`). |
| `--locale` | `""` | Override ngôn ngữ trình duyệt (vd `vi-VN`). |
| `--proxy` | `""` | Proxy URL (`http://host:port` hoặc `socks5://host:port`), tự thêm chính sách WebRTC. |
| `--user-agent` | `""` | Override User-Agent kèm Client Hints metadata và `navigator.platform` nhất quán. |
| `--extra-args` | `""` | Các flag Chromium bổ sung, phân cách bằng dấu phẩy. |
| `--output-dir` | `<cwd>/tmp` | Thư mục gốc giam mọi thao tác đọc/ghi file của MCP. |
| `--allow-absolute-paths` | `false` | Cho phép đường dẫn tuyệt đối nhưng vẫn phải nằm trong `--output-dir`. |
| `--overwrite` | `false` | Cho phép ghi đè file output đã tồn tại. |
| `--upload-root` | `<cwd>/uploads` | Thư mục gốc được phép cho `upload_file` và `drop` (lặp flag hoặc phân cách dấu phẩy). |
| `--include-secrets` | `false` | Trả giá trị plaintext của input password trong `snapshot`/`get_attribute` (không khuyến nghị). |
| `--navigate-settle` | `true` | Chờ DOM quiet (`100 ms` idle / `300 ms` mutating) sau `readyState=complete`. |
| `--auto-bypass` | `false` | Opt-in tự động xử lý CAPTCHA/challenge đã phát hiện qua `BypassStrategy` đã đăng ký (mặc định tắt = chỉ phát hiện + nhờ người thật; không bao giờ bypass khi flag này tắt). |
| `--bypass-timeout` | `0` | Timeout cứng cho mỗi lần thử `--auto-bypass` (`0` = mặc định `5s`). |
| `--bypass-max-attempts` | `0` | Số lần thử `--auto-bypass` tối đa cho một challenge (`0` = mặc định `1`, tối đa `3`). |

</details>

| Biến môi trường | Ý nghĩa |
| --- | --- |
| `KITE_BROWSER` | Đường dẫn binary họ Chromium ưu tiên khi tự dò. |
| `KITE_LIGHTHOUSE` | Override đường dẫn Lighthouse CLI. |
| `KITE_FFMPEG` | Override đường dẫn binary `ffmpeg`. |
| `KITE_FFMPEG_ENCODER` | Ghim encoder video cho `ffmpeg` (dùng bởi `screencast_stop`). |

---

## Kiến trúc dự án

```text
kite/
├── cmd/
│   ├── kite-mcp/          # Binary MCP stdio server + subcommand `kite-mcp doctor`
│   └── gendocs/           # Tự động sinh docs/TOOLS.md từ tool definitions
├── pkg/
│   ├── kite/              # Thư viện Go public (Browser, Page, Snapshot, Read, Wait, Act...)
│   └── mcp/               # MCP server 71 tool public, path confinement, annotations, doc generator
├── internal/
│   ├── cdp/               # CDP client tầng thấp (WebSocket/pipe, multiplex, session routing)
│   └── launcher/          # Tự tìm Chromium, launch và quản lý vòng đời profile đa nền tảng
├── examples/              # Demo Go SDK: book-info, movie-info, news
├── Makefile               # Target build/test/docs đa nền tảng (make build, make cross)
├── scripts/               # Script đo benchmark & footprint (//go:build ignore)
└── docs/                  # BENCHMARK.md, TOOLS.md, CHANGELOG.md, CONTRIBUTING.md, assets/
```

---

## Tài liệu

- [`docs/BENCHMARK.vi.md`](docs/BENCHMARK.vi.md) ([English](docs/BENCHMARK.md)) — bộ benchmark đầy đủ, phương pháp đo và lệnh tái lập
- [`docs/TOOLS.md`](docs/TOOLS.md) — tham chiếu 71 MCP tool sinh tự động (`go run ./cmd/gendocs`)
- [`docs/CHANGELOG.md`](docs/CHANGELOG.md) — lịch sử phiên bản
- [`docs/CONTRIBUTING.vi.md`](docs/CONTRIBUTING.vi.md) ([English](docs/CONTRIBUTING.md)) — hướng dẫn báo lỗi, đóng góp, build và chạy kiểm tra trước khi mở PR
- [`examples/README.vi.md`](examples/README.vi.md) ([English](examples/README.md)) — demo Go SDK chạy được: thông tin sách, thông tin phim và tin tức

---

## Dự án liên quan

Các dự án mã nguồn mở cùng bộ của [Bizbox.asia](https://github.com/bizbox-asia):

- **[a2a](https://a2a.bizbox.asia)** — *"Your agents, on every machine."* Một binary Rust duy nhất ~4 MB, nối OpenCode, Antigravity, Claude Code, Codex và Gemini giữa mọi máy: định tuyến công việc theo project, giữ session và stream kết quả. Nói chuẩn A2A kèm cầu MCP — không mở port, không VPN, không Python, không runtime dependency. Kết hợp với Kite để giao việc tự động hóa trình duyệt xuyên máy.
- **[box-adb](https://github.com/bizbox-asia/box-adb)** — ADB viết lại bằng Rust, nhanh hơn tới **823×**: warm session, UI tree có cấu trúc, nhập liệu UTF-8 trực tiếp, chụp màn hình nhanh, truyền file hai chiều, logcat, ghép Wi-Fi và ~30 MCP tool cho AI agent. Dùng được với ADB server sẵn có.
- **[boxscan](https://github.com/bizbox-asia/boxscan)** — ra đời từ câu *"Your startup disk is almost full."* Công cụ phân tích dung lượng ổ đĩa đa nền tảng tốc độ cao kèm TUI tương tác viết bằng Go: quét hàng triệu file trong vài giây, tìm thư mục/file chiếm chỗ nhất và dọn ngay tại chỗ (thay thế `ncdu`).

---

## Bản quyền

Phát hành theo giấy phép [PolyForm Noncommercial License 1.0.0](LICENSE) (miễn phí cho mục đích phi thương mại, cá nhân, học tập và nghiên cứu). Để cấp phép sử dụng thương mại, vui lòng liên hệ [Bizbox.asia](https://bizbox.asia). Copyright © 2026 [Bizbox.asia](https://bizbox.asia).
