# Lộ trình phát triển Kite (Roadmap)

> [English](ROADMAP.md) | [Tiếng Việt](ROADMAP.vi.md)

Tài liệu này tổng hợp các cột mốc đã phát hành và lộ trình tính năng tiếp theo của Kite trên `pkg/kite`, `pkg/mcp` và `cmd/kite-mcp`.

---

## Nền tảng đã phát hành & Đang hoàn thiện

- **`v0.1.2`–`v0.1.3` (Ổn định & Bảo mật)**: Hệ thống mã lỗi có cấu trúc, cô lập đồng thời theo từng trang, proxy auth forwarder, kiểm tra SSRF/redirect trước khi điều hướng, che kín bí mật, ghi tệp atomic `0600` và kiểm tra schema MCP chặt chẽ (`#9`–`#79`).
- **`v0.1.4` (Dữ liệu có cấu trúc & Ánh xạ động)**: Field DSL có kiểu dữ liệu, thu thập metadata (`JSON-LD`, `OpenGraph`, `Microdata`), đồ thị `Schema.org` & `BindMap[T]`, `AutoExtract`, `ReadStructured` một lượt, phân trang, xuất `CSV`/`JSONL`, `--toolset`, `run_flow` và MCP prompts (`#80`–`#87`).
- **`v0.1.5` (Phục hồi lỗi, Quản trị & Pipeline)**: `next_actions` trong lỗi, phân loại trạng thái trang `diagnose`, `wait` nhận diện CAPTCHA tiếng Việt, tự phục hồi stale-ref, `handoff` chuyển giao người dùng, `items_from`, chuẩn hóa `outputSchema`/`structuredContent`, `--policy`, `--audit-log`, ghi đè route, chặn SSRF subresource/WebSocket và `kite_capabilities` (`#96`–`#112`).
- **Hạng mục Wave 3 còn mở (`#113`–`#115`)**:
  - [ ] Thu thập phân trang dạng streaming có checkpoint ([#113](https://github.com/bizbox-asia/kite/issues/113))
  - [ ] Trích xuất nhiều URL với cô lập lỗi theo từng URL ([#114](https://github.com/bizbox-asia/kite/issues/114))
  - [ ] Thao tác `act {action:"choose"}` cho ARIA combobox ([#115](https://github.com/bizbox-asia/kite/issues/115))

---

## Lộ trình chính (`#116`–`#135`)

### Quy ước mặc định cho Human Action & Slow Mouse
- **Nhanh theo mặc định**: Các lệnh `click`, `hover`, `drag`, `scroll`, `type`, `fill` và `act` giữ tốc độ tức thì khi không bật `--human-input` và không truyền override theo từng lệnh (`human: true`, `human_profile`, `move_ms`).
- **Các mức tốc độ**: `natural` (~250–650 ms, mặc định khi bật), `slow` (~600–1400 ms), `careful` (~1000–2200 ms kèm overshoot nhẹ và dừng hover trước khi bấm).

### Wave 1 — Thao tác giống người & Di chuyển chuột chậm
- [ ] **Di chuyển chuột Bezier chậm, Overshoot & Dwell** (`pkg/kite`, `pkg/mcp`) — Quỹ đạo Bezier bậc 3 theo định luật Fitts, rung tay sub-pixel, overshoot/chỉnh tâm và preset `--human-profile` / override per-call ([#116](https://github.com/bizbox-asia/kite/issues/116))
- [ ] **Nhịp nhấn–giữ chuột tự nhiên** (`pkg/kite`) — Dừng hover trước khi bấm (`pre_click_dwell_ms`) và giữ chuột `mousePressed` → `mouseReleased` theo thời lượng thực tế ([#117](https://github.com/bizbox-asia/kite/issues/117))
- [ ] **Kéo thả đường cong (Curved Drag & Slider)** (`pkg/kite`, `pkg/mcp`) — Kéo theo cung cong giảm tốc kèm `grab_dwell` và `release_dwell` ([#118](https://github.com/bizbox-asia/kite/issues/118))
- [ ] **Cuộn chuột quán tính mượt** (`pkg/kite`, `pkg/mcp`) — Chia thành nhiều xung `mouseWheel` giảm tốc kèm độ trễ tự nhiên ([#119](https://github.com/bizbox-asia/kite/issues/119))
- [ ] **Nhịp gõ phím giống người & sửa lỗi gõ nhầm** (`pkg/kite`, `pkg/mcp`) — Nhịp gõ theo cụm/khoảng trắng và tùy chọn `typo_rate` tự bấm `Backspace` sửa lại ([#120](https://github.com/bizbox-asia/kite/issues/120))
- [ ] **Tạm dừng đọc trang & Micro-drift** (`pkg/kite`, `pkg/mcp`) — Lệnh `human_pause` / `read_dwell` kèm rê chuột nhẹ trong viewport ([#121](https://github.com/bizbox-asia/kite/issues/121))

### Wave 2 — Ẩn danh & Luồng Agent cốt lõi
- [ ] **Đồng bộ Fingerprint theo Session & Locale/Timezone** (`pkg/kite`) — Seed cố định cho Canvas/WebGL/Audio/ClientRects khớp với `locale`, `timezone`, `Intl` và `Accept-Language` ([#122](https://github.com/bizbox-asia/kite/issues/122))
- [ ] **Đo lường Telemetry & Trust Probe** (`pkg/kite`, `pkg/mcp`) — `behavior_probe` kiểm tra `isTrusted`, phương sai `movementX/Y` và độ tự nhiên của thao tác ([#123](https://github.com/bizbox-asia/kite/issues/123))
- [ ] **Retry theo bước & nhánh `on_error` trong `run_flow`** (`pkg/mcp`) — Chính sách `retry: {max, backoff_ms, on_codes}` và bước dự phòng ([#124](https://github.com/bizbox-asia/kite/issues/124))
- [ ] **Rẽ nhánh có điều kiện `if`/`else` trong `run_flow`** (`pkg/mcp`) — Kiểm tra điều kiện dựa trên `diagnose`, `extract` hoặc URL, hỗ trợ kiểm tra tĩnh trong `dry_run` ([#125](https://github.com/bizbox-asia/kite/issues/125))
- [ ] **Điền biểu mẫu thông minh (`fill_form`)** (`pkg/mcp`) — Tự khớp theo `label`, `placeholder`, `aria-label`, `name` và đọc lại lỗi validation ([#126](https://github.com/bizbox-asia/kite/issues/126))
- [ ] **Tự đóng Banner Cookie / Consent** (`pkg/kite`, `pkg/mcp`) — `dismiss_consent` và chế độ tự đóng ưu tiên nút từ chối/chỉ dùng thiết yếu ([#127](https://github.com/bizbox-asia/kite/issues/127))

### Wave 3 — Độ ổn định, Quy mô & Pipeline trích xuất
- [ ] **Chờ DOM & Network ổn định (`wait_idle`)** (`pkg/kite`, `pkg/mcp`) — Kết hợp hết request mạng đang chạy và hết biến động DOM `__kite_mut` ([#128](https://github.com/bizbox-asia/kite/issues/128))
- [ ] **Giới hạn ngân sách Session & Token** (`pkg/mcp`) — Áp trần `max_calls`, `max_bytes_out`, `max_wall_ms` theo session trước khi thực thi ([#129](https://github.com/bizbox-asia/kite/issues/129))
- [ ] **Worker Pool đa tab song song (`parallel_tabs`)** (`pkg/mcp`) — Chạy song song giới hạn concurrency qua nhiều tab với cô lập lỗi và SSRF guard ([#130](https://github.com/bizbox-asia/kite/issues/130))
- [ ] **Thu thập cuộn vô hạn (`scroll_collect`)** (`pkg/kite`, `pkg/mcp`) — Tự cuộn feed/danh sách ảo, gộp và khử trùng lặp đến khi hết dữ liệu ([#131](https://github.com/bizbox-asia/kite/issues/131))
- [ ] **Làm giàu trang chi tiết qua `follow`** (`pkg/kite`, `pkg/mcp`) — Tự mở URL chi tiết song song từ danh sách item và gộp thêm trường ([#132](https://github.com/bizbox-asia/kite/issues/132))

### Wave 4 — Đối chiếu, Tải tệp & Biểu thức tính toán
- [ ] **So sánh Baseline & `watch_extract`** (`pkg/kite`, `pkg/mcp`) — Đối chiếu dữ liệu hiện tại với bản lưu qua `PathPolicy` (`added`, `removed`, `changed`) ([#133](https://github.com/bizbox-asia/kite/issues/133))
- [ ] **Tải hàng loạt Media/Asset (`download_assets`)** (`pkg/kite`, `pkg/mcp`) — Tải ảnh/PDF qua kiểm tra SSRF + `PathPolicy` và khử trùng lặp SHA-256 ([#134](https://github.com/bizbox-asia/kite/issues/134))
- [ ] **Mini-DSL `expr` cho trường tính toán an toàn** (`pkg/kite`) — Hỗ trợ `concat`, `split`, `math`, `fallback`, `regex_replace` không dùng `eval` JS tùy ý ([#135](https://github.com/bizbox-asia/kite/issues/135))

---

## Quyết định kiến trúc

- [`.decisions/D-001-kite-next-20-features.md`](../.decisions/D-001-kite-next-20-features.md)
- [`.decisions/D-002-crash-recovery-already-shipped.md`](../.decisions/D-002-crash-recovery-already-shipped.md)
- [`.decisions/D-003-defer-frame-parity-http-transport-protocol-upgrade.md`](../.decisions/D-003-defer-frame-parity-http-transport-protocol-upgrade.md)
