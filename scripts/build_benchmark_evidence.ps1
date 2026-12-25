$docPath = Join-Path (Split-Path -Parent $PSScriptRoot) 'docs\internal\BENCHMARK-EVIDENCE.md'
$Text = New-Object System.Text.StringBuilder
function Add-Line([string]$s) { [void]$Text.AppendLine($s) }
Add-Line '# Kite Benchmark Evidence — 2026-12-25'
Add-Line ''
Add-Line 'Bản ghi đầy đủ lệnh và output thô cho các bảng trong [`docs/BENCHMARK.md`](../BENCHMARK.md).'
Add-Line 'Tất cả số liệu chạy trên một máy: Windows 10 Pro for Workstations 10.0.19045, 2× Intel Xeon'
Add-Line 'E5-2697 v2 @ 2.70 GHz (24 core / 48 logical), Go 1.27.5 windows/amd64, Chrome 159.0.8154.113'
Add-Line 'headless, fixture local qua `httptest` (trừ BrowserOS neo dùng GitHub thật).'
Add-Line ''
Add-Line 'Ghi chú:'
Add-Line '- `-count=3` với `-benchtime=500ms` cho các Go benchmark.'
Add-Line '- Obstacle course: 5 runs sau 1 warmup.'
Add-Line '- Các file log gốc nằm trong `benchmark/logs/`; tên file và tên benchmark đã dùng tên trung lập.'
Add-Line '- Không dùng số liệu vendor công bố làm bằng chứng cùng máy.'
Add-Line '- Các log này được ghi trước khi đổi `lib/` → `internal/` và chuyển core/MCP sang `pkg/kite/`, `pkg/mcp/`; layout hiện tại xem `GO-LAYOUT.md`.'
Add-Line ''
function Add-Block([string]$title, [string]$cmd, [string]$path) {
  Add-Line "## $title"
  Add-Line ''
  if ($cmd) {
    Add-Line 'Command:'
    Add-Line '```powershell'
    Add-Line $cmd
    Add-Line '```'
    Add-Line ''
  }
  Add-Line "Source file: ``$path``"
  Add-Line ''
  Add-Line '```text'
  foreach ($line in Get-Content -Path (Join-Path (Split-Path -Parent $PSScriptRoot) $path) -Encoding UTF8) { Add-Line $line }
  Add-Line '```'
  Add-Line ''
}
Add-Block '1. Core primitives (14 benchmarks)' "go test ./pkg/kite -run '^$' -bench '^(BenchmarkEventLogUpsertNew|BenchmarkRouteMatch|BenchmarkEval|BenchmarkSnapshot|BenchmarkAXTree|BenchmarkClick|BenchmarkFill|BenchmarkGetAttributeCache|BenchmarkGetAttributeLive|BenchmarkFind|BenchmarkEval20|BenchmarkEvalBatch20|BenchmarkEvalPipe|BenchmarkNavigate)$' -benchmem -benchtime=500ms -count=3 -timeout 15m" 'benchmark/logs/bench-core-count3.log'
Add-Block '2. Layer benchmarks (21 leaf benchmarks)' "go test ./pkg/kite -run '^$' -bench '^BenchmarkLayer' -benchmem -benchtime=500ms -count=3 -timeout 15m" 'benchmark/logs/bench-layers-core-count3.log'
Add-Block '3. MCP layer (9 benchmarks)' "go test ./pkg/mcp -run '^$' -bench '^Benchmark' -benchmem -benchtime=500ms -count=3 -timeout 10m" 'benchmark/logs/bench-mcp-count3.log'
Add-Block '4. Median/ratio summary' 'powershell -NoProfile -File scripts\bench_summary.ps1' 'benchmark/logs/bench-summary.txt'
Add-Block '5. Navigate phase breakdown' '$env:KITE_PHASE_BREAKDOWN=''1''; $env:KITE_PHASE_JSON=(Join-Path (Get-Location) ''benchmark\logs\kite-phase-breakdown.json''); go test ./pkg/kite -run ''^TestNavigatePhaseBreakdown$'' -v -count=1 -timeout 5m' 'benchmark/logs/kite-phase-breakdown.log'
Add-Block '6. Memory / RSS probe' '$env:KITE_RSS_JSON=(Join-Path (Get-Location) ''benchmark\logs\rss-probe.json''); go run scripts\rss_probe.go' 'benchmark/logs/rss-probe.json'
Add-Block '7. tools/list JSON size' 'go run scripts\tools_size.go' 'benchmark/logs/tools-size.log'
Add-Block '8. pprof CPU — local Find/GrepSnapshot' 'go tool pprof -top -nodecount=12 benchmark\logs\cpu-find.prof' 'benchmark/logs/pprof-cpu-find.txt'
Add-Block '9. pprof alloc_space — local Find/GrepSnapshot' 'go tool pprof -top -nodecount=12 benchmark\logs\mem-find.prof' 'benchmark/logs/pprof-mem-find.txt'
Add-Block '10. pprof CPU — MCP' 'go tool pprof -top -nodecount=12 benchmark\logs\cpu-mcp.prof' 'benchmark/logs/pprof-cpu-mcp.txt'
Add-Block '11. pprof alloc_space — MCP' 'go tool pprof -top -nodecount=12 benchmark\logs\mem-mcp.prof' 'benchmark/logs/pprof-mem-mcp.txt'
Add-Block '12. Obstacle course summary (5 runs, 1 warmup)' 'powershell -NoProfile -File scripts\bench_obstacle_summary.ps1' 'benchmark/logs/bench-obstacle-summary.txt'
Add-Block '13. Full test suite' 'go test ./... -count=1 -timeout 15m' 'benchmark/logs/bench-go-test-all.log'
Add-Block '14. gofmt / go vet / gendocs / compile / README tests' 'gofmt -l .; go vet ./...; go run ./cmd/gendocs -check; go test ./... -run ''^$'' -count=1; go test ./pkg/mcp -run ''TestReadmeClientConfigs|TestReadmeFlagsMatchMain|TestToolDocsUpToDate'' -v -count=1' 'benchmark/logs/bench-final-fmt-vet.log'
[System.IO.File]::WriteAllText($docPath, $Text.ToString(), (New-Object System.Text.UTF8Encoding($false)))
Write-Output "written lines=$(($Text.ToString() -split "`n").Count)"
