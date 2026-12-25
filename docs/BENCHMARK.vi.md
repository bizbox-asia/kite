# Kết quả Benchmark Kite

[English](BENCHMARK.md) | **Tiếng Việt**

Cập nhật: 2026-12-25

- **Phiên bản:** Kite v2 (Go 1.27.5)
- **Máy đo:** Windows 10 Pro for Workstations (10.0.19045), 2× Intel Xeon E5-2697 v2 @ 2.70 GHz (24 core / 48 logical, Go báo `-48`)
- **Browser:** Chrome 159.0.8154.113 headless (trừ khi ghi chú khác)
- **Fixture:** local qua `httptest` (trang 500 link, trang 500 `<li>`, form, longread); obstacle course dùng fixture từ `https://github.com/h4ckf0r0day/obscura-benchmark`, commit `2d7bc304fbb7ebefc44f770938192e3cede87dbd`, Apache-2.0
- **Phương pháp:** median của 3 lần chạy cho Go benchmark (`-benchtime=500ms -count=3`); obstacle course: 5 lần chạy sau 1 warmup; BrowserOS neo: 1 pass 15 URL GitHub. Thấp hơn là tốt hơn. Đây là số đo trên một máy, fixture local, không phải hằng số.
- **Nguồn so sánh:** các con số vendor công bố (Obscura, Lightpanda, BrowserOS, Playwright) được giữ tách biệt và không được dùng làm bằng chứng cùng máy.

---

## 1. Tổng quan

| Thao tác | Kết quả | So sánh |
| :--- | ---: | :--- |
| `GetAttribute` cache hit | **64,58 ns** | live CDP 609,23 µs → **9.434×** |
| `Eval` warm roundtrip | **0,500 ms** | — |
| `Snapshot` 500 link | **14,09 ms** | — |
| `EvalBatch` n=1000 (1 roundtrip) | **7,41 ms** | 1000 `Eval` tuần tự 520,92 ms → **70,31×** |
| `Navigate` mặc định (settle) | **190,89 ms** | không settle 102,43 ms → **1,86×** |
| Navigate phase — settle | **100,972 ms** | chiếm phần lớn `Navigate` trên fixture |
| `Read` longread / links500 | **1,39 ms** / **8,08 ms** | — |
| MCP `ping` (stdio) | **29,6 µs** | — |
| Obstacle course 33 stage — median | **136,1 ms** | Playwright raw 22,1 ms · Lightpanda 123,6 ms · Obscura 66,8 ms |
| Kite MCP vs BrowserOS neo (15 URL GitHub, cùng 1 tab) | **24,72 s** | BrowserOS neo 98,63 s → **3,99×** |

---

## 2. Core primitives

`go test ./pkg/kite -run '^$' -bench '^(BenchmarkEventLogUpsertNew|BenchmarkRouteMatch|BenchmarkEval|BenchmarkSnapshot|BenchmarkAXTree|BenchmarkClick|BenchmarkFill|BenchmarkGetAttributeCache|BenchmarkGetAttributeLive|BenchmarkFind|BenchmarkEval20|BenchmarkEvalBatch20|BenchmarkEvalPipe|BenchmarkNavigate)$' -benchmem -benchtime=500ms -count=3 -timeout 15m`

| Benchmark | Median | Min–Max | B/op | allocs/op |
| :--- | ---: | ---: | ---: | ---: |
| `BenchmarkEventLogUpsertNew` (ring) | 163,1 ns | 162,0–165,8 ns | 0 | 0 |
| `BenchmarkRouteMatch` (glob → regex) | 46,26 ns | 45,77–50,03 ns | 0 | 0 |
| `BenchmarkEval` (warm, WebSocket) | 499.949 ns (0,500 ms) | 496.683–544.198 ns | 1.138 | 13 |
| `BenchmarkEvalPipe` (warm, pipe) | 595.152 ns (0,595 ms) | 517.058–600.966 ns | 705 | 11 |
| `BenchmarkSnapshot` (500 link) | 14.089.480 ns (14,09 ms) | 13,51–15,76 ms | 590.960 | 2.865 |
| `BenchmarkAXTree` (500 link) | 199.700.567 ns (199,70 ms) | 186,97–211,19 ms | 5.434.752 | 27.259 |
| `BenchmarkClick` (native) | 32.600.761 ns (32,60 ms) | 29,67–56,57 ms | 12.798 | 66 |
| `BenchmarkFill` (ref) | 2.592.331 ns (2,59 ms) | 2,26–2,66 ms | 6.355 | 53 |
| `BenchmarkGetAttributeCache` | **64,58 ns** | 62,79–64,88 ns | 0 | 0 |
| `BenchmarkGetAttributeLive` | **609.231 ns (609,23 µs)** | 606.492–646.256 ns | 2.715 | 23 |
| `BenchmarkFind` (snapshot cache) | 9.005 ns (9,0 µs) | 7.946–9.077 ns | 896 | 1 |
| `BenchmarkEval20` (20 roundtrip) | 11.050.613 ns (11,05 ms) | 10,09–11,90 ms | 22.728 | 260 |
| `BenchmarkEvalBatch20` (1 roundtrip) | 741.561 ns (0,742 ms) | 671.935–745.828 ns | 17.409 | 51 |
| `BenchmarkNavigate` (mặc định, settle) | 190.889.750 ns (190,89 ms) | 168,61–192,38 ms | 227.416 | 922 |

Tỉ lệ suy ra:
- `GetAttribute` live / cache: 609.231 / 64,58 = **9.434×**.
- `Eval` × 20 / `EvalBatch20`: 11.050.613 / 741.561 = **14,90×**.
- `AXTree` / `Snapshot`: 199.700.567 / 14.089.480 = **14,17×**.

---

## 3. Lifecycle, navigation, Read, Grep, Wait, Act

`go test ./pkg/kite -run '^$' -bench '^BenchmarkLayer' -benchmem -benchtime=500ms -count=3 -timeout 15m`

| Benchmark | Median | Min–Max | B/op | allocs/op |
| :--- | ---: | ---: | ---: | ---: |
| `BenchmarkLayerLaunch` | **516.082.500 ns (516,08 ms)** | 508,22–567,81 ms | 427.808 | 2.033 |
| `BenchmarkLayerNewPage` | **64.037.925 ns (64,04 ms)** | 51,93–118,56 ms | 22.084 | 155 |
| `BenchmarkLayerNavigateNoSettle` | **102.426.150 ns (102,43 ms)** | 91,21–102,64 ms | 200.612 | 768 |
| `BenchmarkLayerRead/longread` | **1.392.137 ns (1,39 ms)** | 1,36–1,57 ms | 46.948 | 41 |
| `BenchmarkLayerRead/links500` | **8.077.220 ns (8,08 ms)** | 7,93–8,40 ms | 130.716 | 46 |
| `BenchmarkLayerGrepContent` | **949.342 ns (0,95 ms)** | 0,91–1,03 ms | 22.332 | 86 |
| `BenchmarkLayerGrepSnapshot` | **9.473 ns (9,5 µs)** | 7.857–10.236 ns | 960 | 3 |
| `BenchmarkLayerWaitSelector` | **728.221 ns (0,73 ms)** | 710.362–846.813 ns | 11.853 | 38 |
| `BenchmarkLayerActFillSnapshot` | **109.715.140 ns (109,72 ms)** | 108,10–110,69 ms | 68.272 | 268 |

Ghi chú:
- `BenchmarkLayerActFillSnapshot` gồm fill + chờ adaptive settle (~100 ms) + snapshot + diff.
- `BenchmarkLayerRead/links500` đọc trang 500 link; `longread` là 10 heading + 50 đoạn văn.
- `BenchmarkNavigate` mặc định (settle) 190,89 ms so với `BenchmarkLayerNavigateNoSettle` 102,43 ms
  = **1,86×**; phần settle đo trực tiếp là **100,972 ms** (mục 4).

---

## 4. Navigate phase breakdown

Lệnh:

```powershell
$env:KITE_PHASE_BREAKDOWN='1'
$env:KITE_PHASE_JSON=(Join-Path (Get-Location) 'benchmark\logs\kite-phase-breakdown.json')
go test ./pkg/kite -run '^TestNavigatePhaseBreakdown$' -v -count=1 -timeout 5m
```

Fixture `/` = 500 `<li>`, 1 warmup + 5 lần đo, đơn vị ms:

| Phase | Median | Min | Mean | Max |
| :--- | ---: | ---: | ---: | ---: |
| `Page.navigate` CDP call | 11,996 | 11,513 | 12,010 | 12,962 |
| Loader commit (poll 5 ms) | 43,963 | 41,731 | 50,027 | 61,372 |
| `readyState=complete` (poll 25 ms) | 1,649 | 1,266 | 2,677 | 7,179 |
| Adaptive settle | **100,972** | 100,689 | 101,135 | 101,595 |
| Tổng các phase | **164,734** | 155,954 | 165,849 | 175,614 |
| `Navigate` thực tế, no-settle | **78,974** | 57,274 | 71,611 | 83,876 |
| `Navigate` thực tế, default (settle) | **174,289** | 158,824 | 174,138 | 189,658 |

Ghi chú: adaptive settle là 100 ms quiet khi trang im lặng, 300 ms khi có mutation, poll 25 ms,
tối đa 10 s. Tắt settle bằng `--navigate-settle=false` hoặc `kite.WithNavigateSettle(false)`.

---

## 5. EvalBatch scaling

| N | `EvalBatch` (1 roundtrip) | `Eval` × N (N roundtrip) | Sequential / Batch |
| ---: | ---: | ---: | ---: |
| 1 | 601.327 ns (0,601 ms) | 567.372 ns (0,567 ms) | **0,94×** |
| 20 | 666.338 ns (0,666 ms) | 10.686.045 ns (10,69 ms) | **16,04×** |
| 100 | 1.242.609 ns (1,24 ms) | 51.709.520 ns (51,71 ms) | **41,61×** |
| 1000 | 7.408.581 ns (7,41 ms) | 520.915.800 ns (520,92 ms) | **70,31×** |

Ghi chú: batch có overhead cố định ~0,5–0,6 ms/roundtrip; ở n=1000 chi phí thêm khoảng
(7,409 − 0,601) ms / 999 ≈ 6,8 µs/task, so với mỗi `Eval` tuần tự ~500–570 µs.

---

## 6. Nhiều trang song song

| Pages | 1 round (mỗi trang 1 `Eval`) | /trang | Throughput so với 1 `Eval` |
| ---: | ---: | ---: | ---: |
| 2 | 553.012 ns (0,553 ms) | 276.506 ns | **1,81×** |
| 4 | 755.175 ns (0,755 ms) | 188.794 ns | **2,65×** |
| 8 | 936.611 ns (0,937 ms) | 117.076 ns | **4,27×** |

---

## 7. MCP layer

`go test ./pkg/mcp -run '^$' -bench '^Benchmark' -benchmem -benchtime=500ms -count=3 -timeout 10m`

| Benchmark MCP | Median | Min–Max | B/op | allocs/op |
| :--- | ---: | ---: | ---: | ---: |
| `BenchmarkMCPPing` (JSON-RPC stdio, không browser) | **29.649 ns (29,6 µs)** | 28.114–30.680 ns | 1.240 | 32 |
| `BenchmarkMCPToolsList` (61 tool) | **1.855.109 ns (1,86 ms)** | 1,63–2,02 ms | 271.791 | 5.282 |
| `BenchmarkMCPNavigateNoSettle` | 44.496.200 ns (44,50 ms) | 44,22–65,87 ms | 81.314 | 458 |
| `BenchmarkMCPEval` | 664.097 ns (0,664 ms) | 586.605–716.229 ns | 4.746 | 78 |
| `BenchmarkMCPFindCached` | **78.030 ns (78,0 µs)** | 69.664–79.881 ns | 4.849 | 73 |
| `BenchmarkMCPGetAttributeCached` | 70.531 ns (70,5 µs) | 63.802–80.394 ns | 3.465 | 65 |
| `BenchmarkMCPRead` | 2.952.058 ns (2,95 ms) | 2,93–3,29 ms | 104.405 | 145 |
| `BenchmarkMCPActFill` | 125.909.840 ns (125,91 ms) | 110,10–126,17 ms | 96.000 | 383 |
| `BenchmarkCallToolFindDirect` (không stdio) | **6.969 ns (6,97 µs)** | 6.236–7.159 ns | 1.312 | 11 |

Ghi chú:
- Framing stdio + encode/decode phía client cho `find`: 78,030 − 6,969 = **71,06 µs**
  (`BenchmarkMCPFindCached` so với `BenchmarkCallToolFindDirect`; 11,20×).
- `tools/list` trả **32.520 byte JSON** cho 61 tool (đo bằng `go run scripts/tools_size.go`).

---

## 8. Memory / footprint

Lệnh: `$env:KITE_RSS_JSON=(Join-Path (Get-Location) 'benchmark\logs\rss-probe.json'); go run scripts\rss_probe.go`

| Chỉ số | Sau launch (about:blank) | Sau navigate + snapshot + read |
| :--- | ---: | ---: |
| Số process Chrome trong cây | 11 | 12 |
| Working set | 538.791.936 B (513,8 MiB) | 605.175.808 B (577,1 MiB) |
| Private bytes | 362.426.368 B (345,6 MiB) | 396.988.416 B (378,6 MiB) |

- Go heap sau thao tác: 1.591.536 B (1,5 MiB) heap alloc, 11.894.784 B (11,3 MiB) heap sys,
  2.071.192 B total alloc, 1 GC.
- Một mẫu đơn (1 lần chạy): launch 588,7 ms; navigate 191,5 ms; snapshot 5,1 ms; read 2,4 ms;
  snapshot 4 node; read 90 ký tự.

---

## 9. Obstacle course (33 stage)

Cùng máy, 5 lần chạy sau 1 warmup. Nguồn fixture:
`https://github.com/h4ckf0r0day/obscura-benchmark`, commit
`2d7bc304fbb7ebefc44f770938192e3cede87dbd`, Apache-2.0.

| Engine / chế độ | Pass | Median stage | Mean | Min | Max | Stage fail |
| :--- | ---: | ---: | ---: | ---: | ---: | :--- |
| Kite + Chrome, default (settle) | 30/33 | **136,1 ms** | 273,7 ms | 129,8 ms | 3.156,0 ms | `selection`, `extract-article`, `extract-markdown` |
| Kite + Chrome, `KITE_OBSTACLE_SETTLE=0` | 30/33 | **32,3 ms** | 140,8 ms | 25,4 ms | 3.055,3 ms | `selection`, `extract-article`, `extract-markdown` |
| Playwright 1.60 + Chrome, raw (`goto` load) | 29/33 | **22,1 ms** | 216,9 ms | 14,5 ms | 3.047,0 ms | `selection`, `extract-article`, `extract-markdown`, `fingerprint` |
| Playwright 1.60 + Chrome, settle giống Kite | 29/33 | **153,9 ms** | 362,7 ms | 124,5 ms | 3.171,4 ms | như trên |
| Kite + Lightpanda 1.0.10 (CDP, WSL) | 30/33 | 123,6 ms | 259,9 ms | 114,4 ms | 3.126,1 ms | `extract-article`, `extract-markdown`, `fingerprint` |
| Obscura 0.2.9 no-render (adaptive) | 32/33 | 66,8 ms | 88,8 ms | 54,9 ms | 341,5 ms | `fingerprint` (host timezone `Asia/Saigon`) |

So sánh trực tiếp:
- Kite default / Kite no-settle: 136,1 / 32,3 = **4,21×**.
- Kite default / Playwright raw: 136,1 / 22,1 = **6,16×**.
- Playwright settle giống Kite / Kite default: 153,9 / 136,1 = **1,13×** (Kite nhanh hơn).

Ghi chú về 3 stage Kite fail ở chế độ raw:
- `selection`: Chrome `Selection.toString()` chèn newline giữa các block `<p>`, Obscura/Lightpanda nối liền.
- `extract-article`: Kite `Read` không có readability stripping.
- `extract-markdown`: Kite `Read` dùng fence `~~~` thay vì ba backtick.
- Playwright chỉ fail thêm `fingerprint` vì `navigator.webdriver=true`.
- Lightpanda fail thêm `fingerprint` vì platform/UA Linux; Obscura fail `fingerprint` vì host timezone.

---

## 10. Kite MCP vs BrowserOS neo (15 URL GitHub, cùng 1 tab)

1 pass, 2026-12-25. Cả hai engine đều tái dùng **cùng 1 tab** (navigate/goto + read toàn trang) trên cùng 15 URL GitHub (30 step, 0 lỗi ở cả 2 bên).
Log gốc: benchmark/logs/kite-vs-browseros-kite-2026-12-25.json và benchmark/logs/kite-vs-browseros-neo-2026-12-25.json.

| Chỉ số | Kite (Go) | BrowserOS neo (Rust) | Tỷ lệ |
| :--- | ---: | ---: | :--- |
| Nav/Goto tổng | **23.911 ms** | 68.897 ms | Kite nhanh hơn **2,88×** |
| Read tổng | **797 ms** | 29.728 ms | Kite nhanh hơn **37,30×** |
| Tổng step (30 step) | **24.715 ms (24,72 s)** | 98.625 ms (98,63 s) | Kite nhanh hơn **3,99×** |
| Trung bình nav (median) | 1.594,1 ms (1.379 ms) | 4.593,1 ms (4.656 ms) | — |
| Trung bình read (median) | 53,1 ms (45 ms) | 1.981,9 ms (1.642 ms) | — |
| Trung bình total (median) | 1.647,7 ms (1.475 ms) | 6.575,0 ms (6.506 ms) | — |

Ghi chú: Đây là snapshot 1 lần chạy trên mạng Internet thật, không phải hằng số.

---
## 11. Tái lập và nguồn log

```powershell
# 1) Core primitives (14 benchmark)
go test ./pkg/kite -run '^$' -bench '^(BenchmarkEventLogUpsertNew|BenchmarkRouteMatch|BenchmarkEval|BenchmarkSnapshot|BenchmarkAXTree|BenchmarkClick|BenchmarkFill|BenchmarkGetAttributeCache|BenchmarkGetAttributeLive|BenchmarkFind|BenchmarkEval20|BenchmarkEvalBatch20|BenchmarkEvalPipe|BenchmarkNavigate)$' -benchmem -benchtime=500ms -count=3 -timeout 15m

# 2) Lifecycle, navigation, Read, Grep, Wait, Act, EvalBatch scaling, parallel pages (21 leaf benchmark)
go test ./pkg/kite -run '^$' -bench '^BenchmarkLayer' -benchmem -benchtime=500ms -count=3 -timeout 15m

# 3) MCP layer (9 benchmark)
go test ./pkg/mcp -run '^$' -bench '^Benchmark' -benchmem -benchtime=500ms -count=3 -timeout 10m

# 4) Navigate phase breakdown
$env:KITE_PHASE_BREAKDOWN='1'
$env:KITE_PHASE_JSON=(Join-Path (Get-Location) 'benchmark\logs\kite-phase-breakdown.json')
go test ./pkg/kite -run '^TestNavigatePhaseBreakdown$' -v -count=1 -timeout 5m

# 5) Memory / RSS probe
$env:KITE_RSS_JSON=(Join-Path (Get-Location) 'benchmark\logs\rss-probe.json')
go run scripts\rss_probe.go

# 6) Obstacle course (Kite default / no-settle)
$env:KITE_OBSTACLE='1'
$env:KITE_OBSTACLE_JSON=(Join-Path (Get-Location) 'benchmark\logs\kite-obscura-obstacle.json')
go test ./pkg/kite -run '^TestObscuraObstacleCourse$' -v -count=1 -timeout 10m

$env:KITE_OBSTACLE_SETTLE='0'
$env:KITE_OBSTACLE_JSON=(Join-Path (Get-Location) 'benchmark\logs\kite-nosettle-obstacle.json')
go test ./pkg/kite -run '^TestObscuraObstacleCourse$' -v -count=1 -timeout 10m

# 7) Toàn bộ test suite
go test ./... -count=1 -timeout 15m
```

Log bằng chứng:
- `benchmark/logs/bench-core-count3.log`
- `benchmark/logs/bench-layers-core-count3.log`
- `benchmark/logs/bench-mcp-count3.log`
- `benchmark/logs/bench-summary.txt`
- `benchmark/logs/kite-phase-breakdown.log` / `benchmark/logs/kite-phase-breakdown.json`
- `benchmark/logs/rss-probe.log` / `benchmark/logs/rss-probe.json`
- `benchmark/logs/bench-obstacle-summary.txt`
- `benchmark/logs/kite-obscura-obstacle.json` / `benchmark/logs/kite-nosettle-obstacle.json`
- `benchmark/logs/playwright-obstacle.json` / `benchmark/logs/playwright-settled-obstacle.json`
- `benchmark/logs/kite-via-lightpanda-obstacle.json` / `benchmark/logs/obscura-obstacle-adaptive-full.json`
- `benchmark/logs/bench-go-test-all.log`
- `benchmark/logs/bench-final-fmt-vet.log`

Raw output đầy đủ của các lệnh trên được lưu trong tài liệu nội bộ `docs/internal/BENCHMARK-EVIDENCE.md`
(không đưa vào bản public). Các file log gốc nằm trong `benchmark/logs/` và được giữ public cùng kho mã nguồn.
