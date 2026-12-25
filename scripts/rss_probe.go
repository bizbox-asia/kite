//go:build ignore

// Command rss_probe measures the Chrome process-tree working set and Go heap
// of a Kite session so the benchmark report includes memory numbers.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

type rssSample struct {
	Count           int   `json:"count"`
	WorkingSetBytes int64 `json:"working_set_bytes"`
	PrivateBytes    int64 `json:"private_bytes"`
}

type heapSample struct {
	HeapAllocBytes  uint64 `json:"heap_alloc_bytes"`
	HeapSysBytes    uint64 `json:"heap_sys_bytes"`
	TotalAllocBytes uint64 `json:"total_alloc_bytes"`
	NumGC           uint32 `json:"num_gc"`
}

type probeReport struct {
	ProfileDir    string     `json:"profile_dir"`
	LaunchMs      float64    `json:"launch_ms"`
	BlankRSS      rssSample  `json:"blank_rss"`
	PageRSS       rssSample  `json:"after_navigate_snapshot_read_rss"`
	HeapAfterOps  heapSample `json:"go_heap_after_ops"`
	SnapshotNodes int        `json:"snapshot_nodes"`
	ReadChars     int        `json:"read_chars"`
	NavigateMs    float64    `json:"navigate_ms"`
	SnapshotMs    float64    `json:"snapshot_ms"`
	ReadMs        float64    `json:"read_ms"`
	Error         string     `json:"error,omitempty"`
}

const probePage = `<!doctype html><html><head><title>rss-probe</title></head><body>
<h1>RSS probe</h1><ul>
<li><a href="#1">link 1</a></li><li><a href="#2">link 2</a></li><li><a href="#3">link 3</a></li>
</ul><p>Some paragraph text for Read.</p></body></html>`

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func sampleRSS(profileDir string) (rssSample, error) {
	ps := `
$ErrorActionPreference = 'Stop'
$profileDir = ` + psQuote(profileDir) + `
$all = @(Get-CimInstance Win32_Process)
$roots = @($all | Where-Object { $_.Name -eq 'chrome.exe' -and $_.CommandLine -like ('*' + $profileDir + '*') })
if ($roots.Count -eq 0) { Write-Output '{"count":0,"working_set_bytes":0,"private_bytes":0}'; exit 0 }
$ids = New-Object System.Collections.Generic.HashSet[int]
foreach ($r in $roots) { [void]$ids.Add([int]$r.ProcessId) }
$changed = $true
while ($changed) {
  $changed = $false
  foreach ($p in $all) {
    if ($ids.Contains([int]$p.ParentProcessId) -and -not $ids.Contains([int]$p.ProcessId)) {
      [void]$ids.Add([int]$p.ProcessId)
      $changed = $true
    }
  }
}
$procs = @($all | Where-Object { $ids.Contains([int]$_.ProcessId) })
$ws = [int64](($procs | Measure-Object -Property WorkingSetSize -Sum).Sum)
$priv = [int64](($procs | Measure-Object -Property PrivatePageCount -Sum).Sum)
[pscustomobject]@{ count = $procs.Count; working_set_bytes = $ws; private_bytes = $priv } | ConvertTo-Json -Compress
`
	cmd := exec.Command("powershell", "-NoProfile", "-Command", ps)
	out, err := cmd.Output()
	if err != nil {
		return rssSample{}, err
	}
	var s rssSample
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(out))), &s); err != nil {
		return rssSample{}, fmt.Errorf("parse powershell output %q: %w", string(out), err)
	}
	return s, nil
}

func heap() heapSample {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return heapSample{
		HeapAllocBytes:  m.HeapAlloc,
		HeapSysBytes:    m.HeapSys,
		TotalAllocBytes: m.TotalAlloc,
		NumGC:           m.NumGC,
	}
}

func main() {
	report := probeReport{}
	fail := func(err error) {
		report.Error = err.Error()
		raw, _ := json.MarshalIndent(report, "", "  ")
		fmt.Println(string(raw))
		os.Exit(1)
	}
	wd, err := os.Getwd()
	if err != nil {
		fail(err)
	}
	profileDir := filepath.Join(wd, "benchmark", "logs", "kite-rss-probe-profile")
	_ = os.RemoveAll(profileDir)
	report.ProfileDir = profileDir

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	launchStart := time.Now()
	b, err := kite.Launch(ctx,
		kite.WithHeadless(true),
		kite.WithNoSandbox(true),
		kite.WithUserDataDir(profileDir),
		kite.WithIdentityOverride(true),
	)
	if err != nil {
		fail(err)
	}
	report.LaunchMs = float64(time.Since(launchStart).Microseconds()) / 1000
	defer func() { _ = b.Close() }()

	report.BlankRSS, err = sampleRSS(profileDir)
	if err != nil {
		fail(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(probePage))
	}))
	defer srv.Close()

	t0 := time.Now()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		fail(err)
	}
	report.NavigateMs = float64(time.Since(t0).Microseconds()) / 1000

	t0 = time.Now()
	snap, err := p.Snapshot(ctx)
	if err != nil {
		fail(err)
	}
	report.SnapshotMs = float64(time.Since(t0).Microseconds()) / 1000
	report.SnapshotNodes = len(snap.Nodes)

	t0 = time.Now()
	md, err := p.Read(ctx)
	if err != nil {
		fail(err)
	}
	report.ReadMs = float64(time.Since(t0).Microseconds()) / 1000
	report.ReadChars = len(md)

	report.PageRSS, err = sampleRSS(profileDir)
	if err != nil {
		fail(err)
	}
	report.HeapAfterOps = heap()

	raw, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(raw))
	if path := os.Getenv("KITE_RSS_JSON"); path != "" {
		if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
			fail(err)
		}
	}
}
