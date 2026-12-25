# Summarize the obstacle-course JSON results (median/min/mean/max across stages).
# Usage: powershell -NoProfile -File benchmark\logs\bench_obstacle_summary.ps1
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$files = @(
    'benchmark\logs\kite-obscura-obstacle.json',
    'benchmark\logs\kite-nosettle-obstacle.json',
    'benchmark\logs\playwright-obstacle.json',
    'benchmark\logs\playwright-settled-obstacle.json',
    'benchmark\logs\kite-via-lightpanda-obstacle.json',
    'benchmark\logs\obscura-obstacle-adaptive-full.json'
)
$lines = @()
foreach ($f in $files) {
    $r = Get-Content $f -Raw -Encoding UTF8 | ConvertFrom-Json
    $all = @($r.results | ForEach-Object { [double]$_.median_ms } | Sort-Object)
    $n = $all.Count
    $med = if ($n % 2 -eq 1) { $all[($n - 1) / 2] } else { ($all[$n / 2 - 1] + $all[$n / 2]) / 2 }
    $mean = ($all | Measure-Object -Average).Average
    $fails = @($r.results | Where-Object { -not $_.pass } | ForEach-Object { $_.name })
    $lines += ("{0,-42} pass={1}/{2} median={3,7:F1}ms mean={4,7:F1}ms min={5,6:F1}ms max={6,7:F1}ms fails=[{7}]" -f (Split-Path $f -Leaf), $r.passed, $r.stages, $med, $mean, $all[0], $all[$n - 1], ($fails -join ','))
}
$lines | Tee-Object -FilePath benchmark\logs\bench-obstacle-summary.txt
