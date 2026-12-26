package kite

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestApplyRouteDelaySaturatedBoundsGoroutines(t *testing.T) {
	var fulfillCount atomic.Int32
	conn := newMockCDP(t, func(method string, n int) mockCDPResponse {
		if method == "Fetch.fulfillRequest" {
			fulfillCount.Add(1)
		}
		return mockCDPResponse{result: map[string]any{}}
	})

	sem := make(chan struct{}, 1)
	sem <- struct{}{} // saturate the delay scheduler
	b := &Browser{conn: conn, routeDelaySem: sem, stopEvents: make(chan struct{})}

	returned := make(chan struct{})
	go func() {
		b.applyRoute("sess-1", "req-1", RouteResponse{
			Action:  "fulfill",
			Status:  200,
			Body:    "delayed",
			DelayMs: 60,
		})
		close(returned)
	}()

	// While the scheduler is saturated, applyRoute must wait instead of
	// dropping the delay or spawning an unbounded goroutine.
	select {
	case <-returned:
		t.Fatal("applyRoute returned while delay semaphore was saturated (delay dropped)")
	case <-time.After(120 * time.Millisecond):
	}
	if got := fulfillCount.Load(); got != 0 {
		t.Fatalf("Fetch.fulfillRequest called %d times while saturated, want 0", got)
	}

	releaseAt := time.Now()
	<-sem // free one slot
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("applyRoute did not complete after a delay slot was freed")
	}
	deadline := time.Now().Add(2 * time.Second)
	for fulfillCount.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := fulfillCount.Load(); got != 1 {
		t.Fatalf("Fetch.fulfillRequest calls = %d, want 1", got)
	}
	if elapsed := time.Since(releaseAt); elapsed < 40*time.Millisecond {
		t.Fatalf("delayed route fulfilled after %s, want >= DelayMs", elapsed)
	}

	// With no semaphore configured the delay still applies without dropping.
	var fulfill2 atomic.Int32
	conn2 := newMockCDP(t, func(method string, n int) mockCDPResponse {
		if method == "Fetch.fulfillRequest" {
			fulfill2.Add(1)
		}
		return mockCDPResponse{result: map[string]any{}}
	})
	b2 := &Browser{conn: conn2, stopEvents: make(chan struct{})}
	start := time.Now()
	b2.applyRoute("sess-2", "req-2", RouteResponse{Action: "fulfill", Status: 200, Body: "x", DelayMs: 40})
	if elapsed := time.Since(start); elapsed < 30*time.Millisecond {
		t.Fatalf("nil-sem applyRoute returned after %s, want delayed", elapsed)
	}
	if got := fulfill2.Load(); got != 1 {
		t.Fatalf("nil-sem Fetch.fulfillRequest calls = %d, want 1", got)
	}
}

func TestRouteFulfillPayloadCapsBase64(t *testing.T) {
	raw := bytes.Repeat([]byte("x"), maxRouteBodyBytes+1024)
	b64 := base64.StdEncoding.EncodeToString(raw)
	headers, body := routeFulfillPayload(RouteResponse{
		IsBase64: true,
		Body:     b64,
		Headers:  map[string]string{"Content-Length": "999", "X-Keep": "1"},
	})
	if len(body) > maxRouteBase64Len {
		t.Fatalf("base64 body len = %d, want <= %d", len(body), maxRouteBase64Len)
	}
	if _, err := base64.StdEncoding.DecodeString(body); err != nil {
		t.Fatalf("truncated base64 body is invalid: %v", err)
	}
	hasKeep := false
	for _, h := range headers {
		if h["name"] == "Content-Length" {
			t.Fatalf("stale Content-Length header kept after base64 truncation: %v", headers)
		}
		if h["name"] == "X-Keep" && h["value"] == "1" {
			hasKeep = true
		}
	}
	if !hasKeep {
		t.Fatalf("X-Keep header missing: %v", headers)
	}
}

func TestRouteContinueOverridesHeadersAndPostData(t *testing.T) {
	var mu sync.Mutex
	var gotHeader, gotBody string
	mux := http.NewServeMux()
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		hdr := r.Header.Get("X-Injected")
		bodyStr := string(body)
		mu.Lock()
		gotHeader = hdr
		gotBody = bodyStr
		mu.Unlock()
		w.Header().Set("Content-Type", "text/plain")
		_, _ = fmt.Fprintf(w, "hdr=%s;body=%s", hdr, bodyStr)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div id="out">pending</div>
<script>
fetch('/api', { method: 'POST', headers: { 'X-Orig': 'orig' }, body: 'orig-body' })
  .then(r => r.text()).then(t => { document.getElementById('out').textContent = t; });
</script></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	if err := b.Route(ctx, srv.URL+"/api", RouteResponse{
		Action:           "continue",
		ContinueHeaders:  map[string]string{"X-Injected": "yes", "Content-Type": "application/json"},
		ContinuePostData: `{"override":true}`,
	}); err != nil {
		t.Fatal(err)
	}
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	const want = "hdr=yes;body={\"override\":true}"
	if err := p.Wait(ctx, WaitOptions{Selector: "#out", Text: want, Timeout: 10 * time.Second}); err != nil {
		v, _ := p.Eval(ctx, `document.getElementById('out').textContent`)
		mu.Lock()
		hdr, body := gotHeader, gotBody
		mu.Unlock()
		t.Fatalf("continue overrides not applied: out=%q err=%v (server saw header=%q body=%q)", v.String(), err, hdr, body)
	}
	mu.Lock()
	hdr, body := gotHeader, gotBody
	mu.Unlock()
	if hdr != "yes" || body != `{"override":true}` {
		t.Fatalf("server saw header=%q body=%q, want overrides", hdr, body)
	}
	if !strings.Contains(body, "override") {
		t.Fatalf("unexpected body: %q", body)
	}
}
