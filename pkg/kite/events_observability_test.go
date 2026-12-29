package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIssue55ObserveDialogsSinceAndClear(t *testing.T) {
	b := &Browser{log: NewEventLog()}
	b.recordDialogEvent("s1", "t1", json.RawMessage(`{"type":"alert","message":"hello"}`), DialogPolicy{Accept: false})

	r1 := b.Observe(0, true)
	if len(r1.Dialogs) != 1 {
		t.Fatalf("first Observe dialogs = %d, want 1", len(r1.Dialogs))
	}
	if r1.Dialogs[0].Seq <= 0 {
		t.Fatalf("dialog Seq = %d, want > 0", r1.Dialogs[0].Seq)
	}
	r2 := b.Observe(0, true)
	if len(r2.Dialogs) != 0 {
		t.Fatalf("second Observe with clear=true dialogs = %d, want 0 (dialogs were not cleared)", len(r2.Dialogs))
	}
	cur := b.log.LatestSeq()
	r3 := b.Observe(cur, false)
	if len(r3.Dialogs) != 0 {
		t.Fatalf("Observe(latest seq) dialogs = %d, want 0", len(r3.Dialogs))
	}
}

func TestIssue55ObserveDialogsRespectSinceSeq(t *testing.T) {
	b := &Browser{log: NewEventLog()}
	b.recordDialogEvent("s1", "t1", json.RawMessage(`{"type":"alert","message":"one"}`), DialogPolicy{})
	cursor := b.log.LatestSeq()
	b.recordDialogEvent("s1", "t1", json.RawMessage(`{"type":"alert","message":"two"}`), DialogPolicy{})
	r := b.Observe(cursor, false)
	if len(r.Dialogs) != 1 || r.Dialogs[0].Message != "two" {
		t.Fatalf("Observe(since=%d) dialogs = %+v, want only message two", cursor, r.Dialogs)
	}
}

func TestIssue55NetworkMergeAdvancesSequence(t *testing.T) {
	l := NewEventLog()
	l.UpsertRequest(NetworkEntry{ID: "r1", URL: "https://example.test/a", Status: 0})
	first := l.Network()[0]
	if first.Seq <= 0 {
		t.Fatalf("initial seq = %d, want > 0", first.Seq)
	}
	l.UpsertRequest(NetworkEntry{ID: "r1", Status: 200, Body: "done"})
	updated := l.Network()[0]
	if updated.Seq <= first.Seq {
		t.Fatalf("updated seq = %d, want > initial seq %d", updated.Seq, first.Seq)
	}
	since := l.NetworkSince(first.Seq)
	if len(since) != 1 || since[0].ID != "r1" || since[0].Status != 200 || since[0].Body != "done" {
		t.Fatalf("NetworkSince(%d) = %+v, want updated r1", first.Seq, since)
	}
}

func TestIssue55ObserveTakeAtomicClearConcurrent(t *testing.T) {
	log := NewEventLog()
	const total = 150
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < total; i++ {
			log.AddConsole(ConsoleEntry{Text: fmt.Sprintf("m%d", i)})
		}
	}()
	seen := map[int64]int{}
	drain := func() {
		res := log.Take(0, true)
		for _, e := range res.Console {
			seen[e.Seq]++
		}
	}
	for {
		drain()
		select {
		case <-done:
			for {
				res := log.Take(0, true)
				if len(res.Console) == 0 {
					goto finished
				}
				for _, e := range res.Console {
					seen[e.Seq]++
				}
			}
		default:
		}
	}
finished:
	if len(seen) == 0 {
		t.Fatal("no console events observed")
	}
	for seq, n := range seen {
		if n != 1 {
			t.Fatalf("console seq %d observed %d times, want exactly once", seq, n)
		}
	}
	if len(seen) > total {
		t.Fatalf("observed %d events, want <= %d", len(seen), total)
	}
}

func TestIssue54ObserveDrainsRuntimeFreeConsole(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>Log</title><script>console.log("hello-from-page"); setTimeout(() => { throw new Error("boom"); }, 0);</script>`)
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t, WithRuntimeEvents(false))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := b.Page(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)

	bundle := b.Observe(0, false)
	if len(bundle.Console) == 0 || len(bundle.Errors) == 0 {
		t.Fatalf("Observe in default (runtime-free) mode returned console=%d errors=%d, want drained console+error", len(bundle.Console), len(bundle.Errors))
	}
	cleared := b.Observe(0, true)
	if len(cleared.Console) == 0 || len(cleared.Errors) == 0 {
		t.Fatalf("Observe(clear=true) returned console=%d errors=%d, want existing events then clear", len(cleared.Console), len(cleared.Errors))
	}
	after := b.Observe(0, false)
	if len(after.Console) != 0 || len(after.Errors) != 0 {
		t.Fatalf("Observe after clear returned console=%d errors=%d, want empty", len(after.Console), len(after.Errors))
	}
}

func TestIssue52WithURLPolicyBlocksNavigation(t *testing.T) {
	b, base := newTestBrowser(t, WithURLPolicy(func(raw string) error {
		if strings.Contains(raw, "policy-blocked") {
			return fmt.Errorf("blocked by test policy: %s (pass --allow-private-net to allow)", raw)
		}
		return nil
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatalf("allowed page failed: %v", err)
	}
	err = p.Navigate(ctx, base+"/policy-blocked")
	if err == nil || !strings.Contains(err.Error(), "blocked by test policy") || !strings.Contains(err.Error(), "--allow-private-net") {
		t.Fatalf("blocked Navigate error = %v, want policy error with hint", err)
	}
}

func TestIssue49BuildHARRedactsPostAndResponseBody(t *testing.T) {
	if got := RedactSecrets(`{"user":"alice","password":"hunter2","token":"tok123"}`); strings.Contains(got, "hunter2") || strings.Contains(got, "tok123") {
		t.Fatalf("RedactSecrets leaked JSON secret field: %q", got)
	}
	entries := []NetworkEntry{{
		ID:              "req-1",
		Method:          "POST",
		URL:             "https://example.test/api?token=url-secret",
		PostData:        "password=post-secret",
		PostDataMime:    "application/x-www-form-urlencoded",
		Body:            "token=body-secret",
		MimeType:        "text/plain",
		Status:          200,
		ResponseHeaders: map[string]string{"Location": "https://example.test/next?token=redirect-secret"},
		Redirects:       []RedirectHop{{URL: "https://example.test/prev?token=old-secret", Status: 302}},
	}}
	redacted, err := BuildHAR(entries)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"url-secret", "post-secret", "body-secret", "redirect-secret", "old-secret"} {
		if strings.Contains(string(redacted), secret) {
			t.Fatalf("BuildHAR leaked %q:\n%s", secret, redacted)
		}
	}
	if !strings.Contains(string(redacted), "[redacted]") {
		t.Fatalf("BuildHAR output missing redaction marker:\n%s", redacted)
	}
	raw, err := BuildHAR(entries, HAROptions{IncludeSecrets: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"url-secret", "post-secret", "body-secret"} {
		if !strings.Contains(string(raw), secret) {
			t.Fatalf("BuildHAR(IncludeSecrets=true) missing raw %q:\n%s", secret, raw)
		}
	}
}

func TestIssue53CaptureBodiesMetadata(t *testing.T) {
	const fullBody = `{"hello":"world"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/big":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(strings.Repeat("x", 2048)))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, fullBody)
		}
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t, WithCaptureBodies(1024))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/api")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `fetch('/big').then(r => r.text())`); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	var small, big *NetworkEntry
	for time.Now().Before(deadline) {
		for _, e := range b.Network() {
			e := e
			if strings.HasSuffix(e.URL, "/api") && e.Body != "" {
				small = &e
			}
			if strings.HasSuffix(e.URL, "/big") && e.Body != "" {
				big = &e
			}
		}
		if small != nil && big != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if small == nil {
		t.Fatalf("small request body was not captured: %+v", b.Network())
	}
	if small.Body != fullBody || small.BodySize != len(fullBody) || small.BodyTruncated || small.BodyCaptureStatus != "ok" {
		t.Fatalf("small entry = %+v, want Body=%q BodySize=%d truncated=false status=ok", *small, fullBody, len(fullBody))
	}
	if big == nil {
		t.Fatalf("big request body was not captured: %+v", b.Network())
	}
	if len(big.Body) != 1024 || big.BodySize != 1024 || !big.BodyTruncated || big.BodyCaptureStatus != "truncated" {
		t.Fatalf("big entry len=%d BodySize=%d truncated=%v status=%q, want 1024/1024/true/truncated", len(big.Body), big.BodySize, big.BodyTruncated, big.BodyCaptureStatus)
	}
}

func TestIssue60ReadClipboardUnicodeCap(t *testing.T) {
	// Pure helper check: truncation stops at a UTF-8 boundary and never exceeds max.
	in := strings.Repeat("a", maxClipboardBytes-1) + "é"
	got := truncateUTF8Bytes(in, maxClipboardBytes)
	if len(got) > maxClipboardBytes {
		t.Fatalf("truncateUTF8Bytes returned %d bytes, want <= %d", len(got), maxClipboardBytes)
	}
	if got != strings.Repeat("a", maxClipboardBytes-1) {
		t.Fatalf("truncateUTF8Bytes did not stop at UTF-8 boundary")
	}
}

func TestIssue55ObserveDoesNotLoseEventsWithConcurrentWriters(t *testing.T) {
	b := &Browser{log: NewEventLog()}
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				b.log.AddConsole(ConsoleEntry{Text: fmt.Sprintf("%d-%d", base, j)})
			}
		}(i)
	}
	wg.Wait()
	res := b.Observe(0, true)
	if len(res.Console) != 60 {
		t.Fatalf("Observe returned %d console events, want 60", len(res.Console))
	}
	next := b.Observe(0, false)
	if len(next.Console) != 0 {
		t.Fatalf("Observe after clear returned %d console events, want 0", len(next.Console))
	}
}

func TestIssue57SelectWithFailurePreservesMultiSelection(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '<select id="sel" multiple aria-label="Colors">' +
			'<option value="r" selected>Red</option>' +
			'<option value="g" disabled>Green</option>' +
			'<option value="b">Blue</option>' +
			'</select>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `combobox "Colors"`)

	selected := func() string {
		t.Helper()
		v, err := p.Eval(ctx, `Array.from(document.querySelectorAll('#sel option')).filter(o => o.selected).map(o => o.value).join(',')`)
		if err != nil {
			t.Fatal(err)
		}
		return v.String()
	}

	if _, err := p.SelectWith(ctx, ref, SelectOptions{Values: []string{"missing"}}); err == nil {
		t.Fatal("SelectWith(missing) succeeded, want error")
	}
	if got := selected(); got != "r" {
		t.Fatalf("selection after no-match SelectWith = %q, want %q (previous selection was wiped)", got, "r")
	}
	if _, err := p.SelectWith(ctx, ref, SelectOptions{Values: []string{"g"}}); err == nil {
		t.Fatal("SelectWith(disabled) succeeded, want error")
	}
	if got := selected(); got != "r" {
		t.Fatalf("selection after disabled SelectWith = %q, want %q (previous selection was wiped)", got, "r")
	}
	if _, err := p.SelectWith(ctx, ref, SelectOptions{Values: []string{"b"}}); err != nil {
		t.Fatalf("SelectWith(b) failed: %v", err)
	}
	if got := selected(); got != "b" {
		t.Fatalf("selection after successful SelectWith = %q, want %q", got, "b")
	}
}

func TestIssue60ReadClipboardCapsAt64KiB(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.WriteClipboard(ctx, "seed"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, "async () => { await navigator.clipboard.writeText('a'.repeat(70000)); return true; }"); err != nil {
		t.Fatal(err)
	}
	got, err := p.ReadClipboard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > maxClipboardBytes {
		t.Fatalf("ReadClipboard returned %d bytes, want capped at %d bytes", len(got), maxClipboardBytes)
	}
	if len(got) == 0 {
		t.Fatal("ReadClipboard returned empty text, want capped content")
	}
}

func TestIssue61EmulateDeviceValidationAndTouchReset(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}

	if err := p.EmulateDevice(ctx, DeviceOptions{Width: 400}); err == nil {
		t.Fatal("EmulateDevice(Width=400) returned nil, want validation error (height missing)")
	}
	if err := p.EmulateDevice(ctx, DeviceOptions{Height: 400}); err == nil {
		t.Fatal("EmulateDevice(Height=400) returned nil, want validation error (width missing)")
	}

	if err := p.EmulateDevice(ctx, DeviceOptions{Device: "iphone-15"}); err != nil {
		t.Fatalf("EmulateDevice(iphone-15): %v", err)
	}
	touchOn, err := p.Eval(ctx, "navigator.maxTouchPoints > 0 || 'ontouchstart' in window")
	if err != nil {
		t.Fatal(err)
	}
	if touchOn.String() != "true" {
		t.Fatalf("touch after iphone-15 = %q, want true", touchOn.String())
	}
	if err := p.EmulateDevice(ctx, DeviceOptions{Device: "desktop-1080p"}); err != nil {
		t.Fatalf("EmulateDevice(desktop-1080p): %v", err)
	}
	touchOff, err := p.Eval(ctx, "navigator.maxTouchPoints > 0 || 'ontouchstart' in window")
	if err != nil {
		t.Fatal(err)
	}
	if touchOff.String() != "false" {
		t.Fatalf("touch after desktop-1080p = %q, want false (stale touch emulation not disabled)", touchOff.String())
	}
}

func TestIssue61EmulateDeviceWidthOnlyDoesNotSilentlyNoop(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	before, err := p.Eval(ctx, "window.innerWidth")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.EmulateDevice(ctx, DeviceOptions{Width: 400}); err != nil {
		t.Logf("EmulateDevice(Width only) returned error (acceptable): %v", err)
		return
	}
	after, err := p.Eval(ctx, "window.innerWidth")
	if err != nil {
		t.Fatal(err)
	}
	if after.String() == before.String() {
		t.Fatalf("EmulateDevice(Width=400) returned nil but viewport stayed %s (silent no-op)", after.String())
	}
}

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
