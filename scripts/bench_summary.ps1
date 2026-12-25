# Summarize repeated Go benchmark lines (median/min/mean/max) and derived ratios.
# Usage: powershell -NoProfile -File benchmark\logs\bench_summary.ps1
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$logs = @('benchmark\logs\bench-core-count3.log', 'benchmark\logs\bench-layers-core-count3.log', 'benchmark\logs\bench-mcp-count3.log')
$rows = @()
foreach ($log in $logs) {
    foreach ($line in Get-Content $log -Encoding UTF8) {
        if ($line -match '^(Benchmark\S+?)-48\s+(\d+)\s+([\d\.]+) ns/op\s+(\d+) B/op\s+(\d+) allocs/op') {
            $rows += [pscustomobject]@{ Name = $Matches[1]; Ns = [double]$Matches[3]; Bytes = [int64]$Matches[4]; Allocs = [int]$Matches[5] }
        }
    }
}
$out = @()
$v = @{}
foreach ($g in ($rows | Group-Object Name)) {
    $vals = @($g.Group | ForEach-Object { $_.Ns } | Sort-Object)
    $n = $vals.Count
    $med = if ($n % 2 -eq 1) { $vals[($n - 1) / 2] } else { ($vals[$n / 2 - 1] + $vals[$n / 2]) / 2 }
    $mean = ($vals | Measure-Object -Average).Average
    $bb = ($g.Group | Select-Object -First 1)
    $v[$g.Name] = $med
    $out += ("{0,-48} runs={1} min={2,10:F0} med={3,10:F0} mean={4,10:F0} max={5,10:F0} ns/op  B={6} allocs={7}" -f $g.Name, $n, $vals[0], $med, $mean, $vals[$n - 1], $bb.Bytes, $bb.Allocs)
}
$out += "--- derived ratios from medians ---"
$out += ("GetAttributeLive/GetAttributeCache = {0:F1}x" -f ($v['BenchmarkGetAttributeLive'] / $v['BenchmarkGetAttributeCache']))
$out += ("Eval20/EvalBatch20 = {0:F2}x" -f ($v['BenchmarkEval20'] / $v['BenchmarkEvalBatch20']))
$out += ("AXTree/Snapshot = {0:F2}x" -f ($v['BenchmarkAXTree'] / $v['BenchmarkSnapshot']))
foreach ($n in 1, 20, 100, 1000) {
    $out += ("EvalSequential/EvalBatch n={0} = {1:F2}x (batch={2:F0} ns, seq={3:F0} ns)" -f $n, ($v["BenchmarkLayerEvalSequentialSizes/n=$n"] / $v["BenchmarkLayerEvalBatchSizes/n=$n"]), $v["BenchmarkLayerEvalBatchSizes/n=$n"], $v["BenchmarkLayerEvalSequentialSizes/n=$n"])
}
foreach ($n in 2, 4, 8) {
    $round = $v["BenchmarkLayerParallelPages/pages=$n"]
    $out += ("ParallelPages pages={0}: round={1:F0} ns, per-page={2:F0} ns, aggregate-vs-Eval={3:F2}x" -f $n, $round, ($round / $n), (($n * $v['BenchmarkEval']) / $round))
}
$out += ("MCPFindCached/CallToolFindDirect = {0:F2}x (framing diff {1:F0} ns)" -f ($v['BenchmarkMCPFindCached'] / $v['BenchmarkCallToolFindDirect']), ($v['BenchmarkMCPFindCached'] - $v['BenchmarkCallToolFindDirect']))
$out += ("Navigate default/no-settle (bench) = {0:F2}x ({1:F0}/{2:F0} ns)" -f ($v['BenchmarkNavigate'] / $v['BenchmarkLayerNavigateNoSettle']), $v['BenchmarkNavigate'], $v['BenchmarkLayerNavigateNoSettle'])
$out += ("Obstacle default/no-settle = {0:F2}x" -f (136.1 / 32.3))
$out += ("Obstacle max E2E vs Playwright raw = {0:F2}x (136.1/22.1)" -f (136.1 / 22.1))
$out += ("Navigate default/no-settle phase medians = {0:F2}x (174.289/78.974)" -f (174.289 / 78.974))
$out | Tee-Object -FilePath benchmark\logs\bench-summary.txt
