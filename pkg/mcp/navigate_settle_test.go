package mcp

import (
	"testing"
	"time"
)

func TestMCPNavigateSettleOption(t *testing.T) {
	fast := false
	hFast, srvFast := newHarnessWith(t, Options{OutputDir: t.TempDir(), NavigateSettle: &fast})
	defer hFast.stop()
	hFast.initialize()
	callOKText(t, hFast, 1, "navigate", map[string]any{"url": srvFast + "/form"})
	start := time.Now()
	callOKText(t, hFast, 2, "navigate", map[string]any{"url": srvFast + "/timers"})
	fastElapsed := time.Since(start)
	if got := callOKText(t, hFast, 3, "evaluate", map[string]any{"script": "document.title"}); got != "timers" {
		t.Fatalf("title after fast navigate = %q, want timers", got)
	}

	hDefault, srvDefault := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer hDefault.stop()
	hDefault.initialize()
	callOKText(t, hDefault, 1, "navigate", map[string]any{"url": srvDefault + "/form"})
	start = time.Now()
	callOKText(t, hDefault, 2, "navigate", map[string]any{"url": srvDefault + "/timers"})
	slowElapsed := time.Since(start)

	if slowElapsed < 250*time.Millisecond {
		t.Fatalf("default navigate returned before /timers settled: %s", slowElapsed)
	}
	if fastElapsed >= slowElapsed/2 {
		t.Fatalf("fast navigate = %s, default = %s; want fast < half", fastElapsed, slowElapsed)
	}
}
