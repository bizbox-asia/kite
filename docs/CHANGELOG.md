# Changelog

## 2026-12-26

- Triển khai #24: opt-in auto-bypass cho trang challenge (mặc định vẫn tắt và không auto-bypass):
  - `pkg/kite/bypass.go`: thêm interface `BypassStrategy` (`Name`, `Supports`, `Bypass`),
    `BypassRegistry`, `AutoBypassConfig`, `BypassAuditEvent`, strategy có sẵn
    `ClickCheckboxBypass` (chỉ hỗ trợ `cloudflare-turnstile`, `hcaptcha`, `recaptcha`),
    `Browser.ConfigureAutoBypass`, `Browser.SetBypassAudit`, `RedactCredentials`, và
    `Page.HandleChallenge`.
  - `Page.HandleChallenge` mặc định giống `DetectChallenge` (không tương tác, không click,
    không điều hướng, không gọi strategy); chỉ khi opt-in mới chạy strategy khớp provider,
    timeout cứng mỗi lần thử (`DefaultBypassTimeout = 5s`), số lần thử có giới hạn
    (`DefaultBypassMaxAttempts = 1`, tối đa `MaxBypassAttempts = 3`), và xác minh lại bằng
    `DetectChallenge` sau khi strategy trả `nil`.
  - `ChallengeReport` thêm `bypass_attempted`, `bypass_status`
    (`not_attempted` / `succeeded` / `failed` / `unsupported`), `bypass_provider`,
    `bypass_attempts`, `bypass_latency_ms`, `bypass_error`; `ActResult` và
    `navigateResult` phơi các field tương ứng.
  - Go options: `WithAutoBypass`, `WithBypassStrategy`, `WithBypassTimeout`,
    `WithBypassMaxAttempts`, `WithBypassAudit`. CLI: `--auto-bypass`,
    `--bypass-timeout`, `--bypass-max-attempts`. MCP `Options`: `AutoBypass`,
    `BypassStrategies`, `BypassTimeout`, `BypassMaxAttempts`.
  - MCP `navigate`, `act`, và `check_challenge` dùng `HandleChallenge`;
    `structuredContent` trả kết quả bypass; text thêm
    `[challenge bypassed: provider via strategy]` khi thành công hoặc
    `[human_handoff_required: provider (reason)] [bypass_failed|bypass_unsupported: ...]`;
    mọi lần thử đều ghi audit log ra stderr (`challenge_bypass: ...`) với credentials đã che.
  - `DetectChallenge` vẫn thuần phát hiện và không bao giờ gọi bypass; widget đã có response token
    (`cf-turnstile-response`, `g-recaptcha-response`, `h-captcha-response`) được coi là đã solved,
    nhận diện hCaptcha trước wrapper `.g-recaptcha`; `ClickCheckboxBypass` chờ widget hiển thị trong
    timeout và click đúng vùng checkbox Turnstile; verify sau bypass chấp nhận token đã được điền.
  - Test mới: `pkg/kite/challenge_bypass_test.go` và `pkg/mcp/challenge_bypass_test.go`
    (off-by-default, mock success, failure + redaction, timeout không treo, retry + cap,
    unsupported provider, 403 Cloudflare/HTTP 403, built-in click-checkbox, solved widget,
    token/offset verification, audit log, verify failure).
  - Cập nhật `README.md`, `README.vi.md` (đồng bộ 71 tool), `docs/TOOLS.md`,
    `docs/CONTRIBUTING.md`, `docs/CONTRIBUTING.vi.md`.

## 2026-12-25

- Hoàn thiện S19 (Challenge Detection & Human-Handoff, không auto-bypass):
  - `pkg/kite/challenge.go`: phát hiện thêm trang HTTP 403/Cloudflare block (`provider: "http-403"` /
    `"cloudflare"`, `kind: "access_denied"` / `"challenge"`, `status_code`); fallback lấy status từ
    network log nếu browser không trả `PerformanceNavigationTiming.responseStatus`.
  - `ToolResult` MCP có thêm `structuredContent`; `navigate` và `act` trả
    `human_handoff_required` + `challenge` (và `ActResult` có cùng field), văn bản vẫn kèm
    `[human_handoff_required: provider (reason)]`; `check_challenge` cũng trả `structuredContent`.
  - Thêm test cho 403/Cloudflare block, `act` challenge, và E2E MCP (`pkg/mcp/challenge_test.go`).
  - Tạo issue #24 cho hạng mục opt-in auto-bypass (mặc định vẫn không auto-bypass).
- Cập nhật mục Related Projects / Dự án liên quan trong `README.md` và `README.vi.md` để giới thiệu
  các dự án cùng bộ Bizbox: `a2a`, `box-adb`, `boxscan`.
- Đổi Go module/import path sang `github.com/bizbox-asia/kite` (remote
  `git@github.com:bizbox-asia/kite.git`); cập nhật toàn bộ import trong `cmd/`, `pkg/`,
  `internal/`, `scripts/`, `README.md`, `README.vi.md` và tài liệu.
- Thêm thư mục `examples/` gồm hướng dẫn sử dụng (`README.md`, `README.vi.md`) và 3 demo Go SDK
  chạy được: `examples/book-info`, `examples/movie-info`, `examples/news` (đọc JSON-LD schema.org,
  fallback DOM/meta, fixture HTML nhúng sẵn chạy offline qua `httptest`; hỗ trợ `-url`, `-headless`,
  `-no-sandbox`, `-read`, `-limit`; helper và test chung trong `examples/internal/demo`).
- Cập nhật `.gitignore` và dọn tài nguyên nội bộ:
  - `benchmark/` (log benchmark công khai) được phép public và không bị ignore; chuyển toàn bộ
    research nội bộ từ `benchmark/logs/research/` sang `docs/internal/research/` (nằm trong
    `docs/internal/`, không public).
  - Ignore runtime profile (`kite-profile.json*`, `DevToolsActivePort`), `tmp/`, `docs/internal/`,
    `testdata/`, `uploads/`, build/test artifacts, secrets, file tạm/backup/editor.
  - Chuyển 26 log/tài liệu benchmark UTF-16LE của PowerShell sang UTF-8, sửa lỗi encoding
    không hợp lệ trong `docs/BENCHMARK.md`, `docs/BENCHMARK.vi.md`,
    `scripts/build_benchmark_evidence.ps1`, và ẩn đường dẫn máy cá nhân trong benchmark logs.
- Thêm `LICENSE-LGPL-2.1` (GNU Lesser General Public License v2.1, cùng nội dung với `box-adb`)
  bên cạnh `LICENSE` (Apache License 2.0, Copyright 2026 Bizbox.asia).
- Tổ chức lại mã nguồn Go theo layout chuẩn (không đổi public API của từng package):
  - Chuyển toàn bộ core package `kite` vào `pkg/kite/`, package MCP vào `pkg/mcp/`,
    fixture obstacle vào `pkg/kite/testdata/`. Root repo không còn file `.go`.
  - Import path mới: `github.com/bizbox-asia/kite/pkg/kite`, `github.com/bizbox-asia/kite/pkg/mcp`.
  - `kite.go` tách thành `doc.go`, `options.go`, `browser.go`, `page.go`, `eval.go`.
  - `input.go` tách thành `input.go`, `keyboard.go`, `actionability.go`.
  - Gộp `frames.go` → `page.go`; `query.go` → `snapshot.go` + `wait.go`; `visibility.go` → `snapshot.go`;
    `video.go` → `screencast.go`; `heap.go` → `performance.go`; `page_errors.go` → `events.go`.
  - `lib/cdp` → `internal/cdp`; `lib/launcher` → `internal/launcher`.
  - `pkg/mcp/tools_extra.go` tách thành `tools_observe.go`, `tools_interact.go`, `tools_state.go`,
    `tools_media.go`; `pkg/mcp/mcp.go` tách phần dispatch lõi sang `tools_core.go`.
  - Test fixture gom vào `pkg/kite/fixtures_test.go`; toàn bộ benchmark gom vào
    `pkg/kite/benchmarks_test.go`.
- Thêm `docs/CONTRIBUTING.md` và `docs/CONTRIBUTING.vi.md` (theo mẫu `box-adb`): hướng dẫn
  báo lỗi, đóng góp, quy ước phát triển, bộ lệnh kiểm tra trước khi mở PR, bảo mật và giấy phép.
- Thêm `doctor` (`kite-mcp doctor`, `kite.RunDoctor`) để kiểm tra và tự động sửa lỗi môi trường:
  - Kiểm tra browser họ Chromium (`--bin`, `KITE_BROWSER`, auto-detect), CDP endpoint (`--cdp`),
    output dir (`--output-dir`, mặc định `<cwd>/tmp/`), upload roots (`--upload-root`, mặc định
    `<cwd>/uploads`), profile (`--user-data-dir`), temp profile `kite-profile-*` cũ trong thư mục
    tạm, `lighthouse`/`ffmpeg`, và smoke test headless (`1 + 1`).
  - Cấu hình browser/profile: nhận `--proxy`, `--timezone`, `--locale`, `--user-agent`,
    `--extra-args`, `--pipe`; validate proxy URL (`http`/`https`/`socks4`/`socks5`), IANA timezone,
    locale/user-agent; áp dụng các cờ này vào smoke test; so khớp profile với identity đã yêu cầu
    theo đúng luật fail-closed của `Launch` (xung đột báo lỗi, không ghi đè); tạo `kite-profile.json`
    từ các cờ identity khi profile còn thiếu; ở attach mode (`--cdp`) bỏ qua kiểm tra binary trình
    duyệt và cảnh báo `--bin` bị bỏ qua.
  - Tự sửa an toàn khi `--fix` (mặc định bật): tạo thư mục còn thiếu với quyền `0700`, siết quyền
    quá rộng (`0700` cho output/upload, `0600` cho `kite-profile.json` trên Unix), sửa hoặc thay
    `kite-profile.json` lỗi (có backup `kite-profile.json.corrupt-*`), xoá `.kite-profile-*.tmp`
    và `kite-profile-*` cũ không còn trả lời trên cổng DevTools.
  - Hỗ trợ `--json`, `--strict`, `--fix=false`, `--smoke=false`, `--timeout`,
    `--stale-profile-age`; exit code `0`/`1`/`2`; thêm target `make doctor`.
- Thêm `Makefile` build/test/docs đa nền tảng (GNU make trên Linux, macOS, Windows):
  `make build`, `make build-gendocs`, `make cross` (linux/darwin/windows × amd64/arm64,
  `CGO_ENABLED=0 -trimpath`, xuất ra `dist/<os>-<arch>/`), `make cross-<os>-<arch>`,
  `make test`, `make test-mcp`, `make race`, `make fmt`, `make fmt-check`, `make vet`,
  `make docs`, `make docs-check`, `make lint`, `make check`, `make install`, `make tidy`,
  `make clean`, `make help`.
- Thêm `docs/internal/GO-LAYOUT.md` và `.gitignore` cho các file/thư mục không public
  (`docs/internal/`, `tmp/`, `pkg/kite/testdata/`, `uploads/`, build/test artifacts, secrets).

## v2 — 2026-12-24

Hoàn thiện top 20 hạng mục trong [`docs/internal/PLAN-TOP-20.md`](internal/PLAN-TOP-20.md):
- Path confinement bằng `os.Root` cho toàn bộ tool đọc/ghi file; output/upload roots; mode `0600`/`0700`.
- Hardening PDF filename/path, snapshot `save_to`/`max_inline`/auto-save.
- Lighthouse URL validation và chặn command injection qua `cmd /c` trên Windows.
- Password masking mặc định trong `snapshot`/`get_attribute`; opt-in `--include-secrets`.
- Attach mode không adopt/đóng tab sẵn có của người dùng; `close_browser` chỉ detach.
- Visibility pruning cho `<details>` đóng, `display:contents`, `display:none`, `visibility:hidden`, `content-visibility:hidden`.
- Bắt JS exception/Log entry; network entry enrichment (timing, postData, statusText, protocol, redirects, sizes).
- Read pagination: `offset`, `max_chars`, `save_to`, `max_inline`, footer truncation.
- Keyboard modifiers/chords và key table đầy đủ; occlusion hit-test + `pointer-events`/`inert` + `force`.
- `act` composite (action + settle + expect + snapshot/diff + lỗi mới).
- Profile-bound identity bundle `kite-profile.json` (fail-closed).
- Wait semantics: AND nhiều điều kiện, state `enabled`/`editable`/`checked`/`stable`/`url`.
- Tool annotations (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`) + titles.
- `.github/workflows/ci.yml`; unit test cho `internal/cdp`; `cmd/gendocs` sinh `docs/TOOLS.md`.
- `NavigateSettle` option: `kite.WithNavigateSettle(bool)`, `Browser.SetNavigateSettle(bool)`,
  `mcp.Options.NavigateSettle *bool`, CLI `--navigate-settle` (default `true`).

## v1.1 — 2026-12-23

- Bộ tool MCP; `list_frames` + `snapshot {frame}`.
- Anti-detect #1–#7 + flag `--proxy`, `--user-agent`; xem [`docs/internal/ANTIDETECT.md`](internal/ANTIDETECT.md).

## v1.0 — 2026-12-23

- MCP stdio adapter (`mcp/`) + binary `cmd/kite-mcp`; E2E với Chrome thật.

## v0.3 — 2026-12-23

- Pipe transport (`--pipe`), `EvalBatch`, adaptive settle (100 ms idle / 300 ms busy / cap 10 s).

## v0.2 — 2026-12-23

- DOM cache + query local (`GetAttribute`, `Find`); console/network ring buffer O(1);
  cookies/localStorage/save-load state; route mocking.

## v0.1 — 2026-12-23

- Snapshot gọn + ref map; click/fill/type/press/hover/scroll/select/drag; get attribute;
  test form/iframe/stale ref; benchmark so sánh.

## v0 — 2026-12-23

- Launch/attach, quản lý page, navigate + settle bằng mutation counter, eval (tự gọi function + args),
  accessibility tree, focus emulation, tự accept dialog, test và benchmark.
