package kite

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStateEventsV2CookiesDownloadsMP4AndLoadStateCap(t *testing.T) {
	// 1. P10: RFC 6265 cookie path boundary
	if matchCookieFilter(Cookie{Name: "a", Domain: "example.com", Path: "/a"}, CookieFilter{URL: "https://example.com/admin"}) {
		t.Fatal("cookie path /a must NOT match /admin")
	}
	if !matchCookieFilter(Cookie{Name: "a", Domain: "example.com", Path: "/a"}, CookieFilter{URL: "https://example.com/a/b"}) {
		t.Fatal("cookie path /a must match /a/b")
	}
	if !matchCookieFilter(Cookie{Name: "a", Domain: "example.com", Path: "/a/"}, CookieFilter{URL: "https://example.com/a/b"}) {
		t.Fatal("cookie path /a/ must match /a/b")
	}

	// 2. P08: FramesToMP4 rejects '-' prefixed out path
	if err := FramesToMP4(context.Background(), []string{"frame-0001.png"}, "-evil.mp4", 10); err == nil || !strings.Contains(err.Error(), "-") {
		t.Fatalf("expected FramesToMP4 to reject '-' prefixed out path, got %v", err)
	}

	// 3. P08: recordDownloadProgress enforces maxDownloads
	b := &Browser{}
	for i := 0; i < maxDownloads+25; i++ {
		raw, _ := json.Marshal(map[string]any{"guid": "g-" + string(rune(i)) + "-" + string(rune(i>>8+65)), "state": "completed"})
		b.recordDownloadProgress(raw)
	}
	if got := len(b.Downloads()); got > maxDownloads {
		t.Fatalf("Downloads len = %d, want <= %d", got, maxDownloads)
	}

	// 4. P10: LoadState pre-read stat size cap (>10 MiB)
	bigPath := filepath.Join(t.TempDir(), "big-state.json")
	f, err := os.Create(bigPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Truncate(10*1024*1024 + 10)
	_ = f.Close()
	var p Page
	if err := p.LoadState(context.Background(), bigPath); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected LoadState size limit error, got %v", err)
	}
}
