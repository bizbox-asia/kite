package kite

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func TestRouteMock(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Route(ctx, "*mock*", RouteResponse{Status: 200, Body: "mocked", ContentType: "text/plain"}); err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "fetch('/mock').then(r => r.text())")
	if err != nil || v.String() != "mocked" {
		t.Fatalf("mocked fetch = %q err=%v", v.String(), err)
	}
	if err := b.Unroute(ctx, "*mock*"); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "fetch('/mock').then(r => r.text())")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() == "mocked" {
		t.Fatal("route still active after Unroute")
	}

	// Advanced route actions.
	if err := b.Route(ctx, "*aborted*", RouteResponse{Action: "abort"}); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "fetch('/aborted').then(() => 'resolved').catch(() => 'aborted')")
	if err != nil || v.String() != "aborted" {
		t.Fatalf("abort = %q err=%v", v.String(), err)
	}

	if err := b.Route(ctx, "*delayed*", RouteResponse{Body: "late", DelayMs: 300}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	v, err = p.Eval(ctx, "fetch('/delayed').then(r => r.text())")
	if err != nil || v.String() != "late" {
		t.Fatalf("delayed = %q err=%v", v.String(), err)
	}
	if elapsed := time.Since(start); elapsed < 250*time.Millisecond {
		t.Fatalf("delay not applied: %s", elapsed)
	}

	if err := b.Route(ctx, "*hdr*", RouteResponse{Body: "ok", Headers: map[string]string{"X-Kite": "yes"}}); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "fetch('/hdr').then(r => r.headers.get('x-kite'))")
	if err != nil || v.String() != "yes" {
		t.Fatalf("headers = %q err=%v", v.String(), err)
	}

	if err := b.Route(ctx, "*data*", RouteResponse{Action: "continue"}); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "fetch('/data').then(r => r.text())")
	if err != nil || v.String() != "payload" {
		t.Fatalf("continue = %q err=%v", v.String(), err)
	}

	routes := b.RouteList()
	if len(routes) < 4 {
		t.Fatalf("routes = %+v", routes)
	}
	hasPattern := func(pat string) bool {
		for _, r := range routes {
			if r.Pattern == pat {
				return true
			}
		}
		return false
	}
	if !hasPattern("*aborted*") || !hasPattern("*data*") {
		t.Fatalf("routes = %+v", routes)
	}
}

func TestBlockResourcesRejectsOversizedBatchWithoutMutating(t *testing.T) {
	b := &Browser{}
	for i := 0; i < maxRouteRules-1; i++ {
		b.routes = append(b.routes, routeRule{
			pattern: fmt.Sprintf("https://example.com/%d", i),
			resp:    RouteResponse{Action: "abort"},
		})
	}
	before := len(b.routes)
	err := b.BlockResources(context.Background(), ResourceBlockOptions{Types: []string{"Image", "Script"}})
	if err == nil {
		t.Fatal("expected max route limit error")
	}
	if len(b.routes) != before {
		t.Fatalf("b.routes mutated on rejected batch: %d -> %d", before, len(b.routes))
	}
	if b.routesSnap.Load() != nil {
		t.Fatal("routesSnap published for rejected batch")
	}
	if b.fetchEnabled {
		t.Fatal("fetchEnabled set for rejected batch")
	}
}

func TestBlockResourcesCountsDuplicateTypesOnce(t *testing.T) {
	b := &Browser{}
	for i := 0; i < maxRouteRules-1; i++ {
		b.routes = append(b.routes, routeRule{
			pattern: fmt.Sprintf("https://example.com/%d", i),
			resp:    RouteResponse{Action: "abort"},
		})
	}
	if err := b.BlockResources(context.Background(), ResourceBlockOptions{Types: []string{"Image", "Image"}}); err != nil {
		t.Fatalf("duplicate types should count once, got %v", err)
	}
	if len(b.routes) != maxRouteRules {
		t.Fatalf("len(b.routes) = %d, want %d", len(b.routes), maxRouteRules)
	}
	if b.routesSnap.Load() == nil || !b.fetchEnabled {
		t.Fatal("accepted batch did not publish routesSnap/fetchEnabled")
	}
}

func TestRouteFulfillPayloadTruncatesBodyAndDropsContentLength(t *testing.T) {
	// maxRouteBodyBytes-1 'a' + 2-byte rune: truncation lands mid-rune and
	// must back off to a valid UTF-8 boundary.
	big := strings.Repeat("a", maxRouteBodyBytes-1) + "á"
	resp := RouteResponse{
		ContentType: "text/plain",
		Headers: map[string]string{
			"Content-Length": strconv.Itoa(len(big)),
			"X-Test":         "1",
		},
		Body: big,
	}
	headers, body := routeFulfillPayload(resp)
	if len(body) > maxRouteBodyBytes {
		t.Fatalf("body len = %d, want <= %d", len(body), maxRouteBodyBytes)
	}
	if !utf8.ValidString(body) {
		t.Fatal("truncated body is not valid UTF-8")
	}
	if len(body) == 0 {
		t.Fatal("truncated body is empty")
	}
	seen := map[string]string{}
	for _, h := range headers {
		seen[h["name"]] = h["value"]
	}
	if _, ok := seen["Content-Length"]; ok {
		t.Fatal("stale Content-Length kept for truncated body")
	}
	if seen["Content-Type"] != "text/plain" || seen["X-Test"] != "1" {
		t.Fatalf("headers = %+v", headers)
	}

	// Small body: headers are deterministic (sorted) and Content-Length kept.
	small := RouteResponse{
		ContentType: "text/plain",
		Headers: map[string]string{
			"X-Test":         "1",
			"Content-Length": "5",
		},
		Body: "hello",
	}
	headers, body = routeFulfillPayload(small)
	if body != "hello" {
		t.Fatalf("body = %q, want hello", body)
	}
	wantOrder := []string{"Content-Type", "Content-Length", "X-Test"}
	if len(headers) != len(wantOrder) {
		t.Fatalf("headers = %+v, want %v", headers, wantOrder)
	}
	for i, name := range wantOrder {
		if headers[i]["name"] != name {
			t.Fatalf("headers[%d] = %q, want %q (headers=%+v)", i, headers[i]["name"], name, headers)
		}
	}
}

func TestUnrouteNormalizesGlobPattern(t *testing.T) {
	b := &Browser{}
	ctx := context.Background()
	if err := b.Route(ctx, "**/api/*", RouteResponse{Action: "abort"}); err != nil {
		t.Fatal(err)
	}
	if got := len(b.RouteList()); got != 1 {
		t.Fatalf("routes = %d, want 1", got)
	}
	if err := b.Unroute(ctx, "**/api/*"); err != nil {
		t.Fatal(err)
	}
	if got := len(b.RouteList()); got != 0 {
		t.Fatalf("routes after Unroute = %d, want 0 (pattern not normalized)", got)
	}
}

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

func TestUnrouteRuleRespectsMethodAndResourceType(t *testing.T) {
	conn := newMockCDP(t, nil)
	b := &Browser{conn: conn}
	ctx := context.Background()

	if err := b.Route(ctx, "https://example.com/api", RouteResponse{Action: "fulfill", Method: "GET", Body: "get"}); err != nil {
		t.Fatal(err)
	}
	if err := b.Route(ctx, "https://example.com/api", RouteResponse{Action: "fulfill", Method: "POST", Body: "post"}); err != nil {
		t.Fatal(err)
	}
	if err := b.Route(ctx, "https://example.com/img", RouteResponse{Action: "fulfill", ResourceType: "Image", Body: "img"}); err != nil {
		t.Fatal(err)
	}

	if err := b.UnrouteRule(ctx, "https://example.com/api", "POST", ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.matchRoute("https://example.com/api", "POST", "Fetch"); ok {
		t.Fatal("POST /api route should have been removed")
	}
	if r, ok := b.matchRoute("https://example.com/api", "GET", "Fetch"); !ok || r.Body != "get" {
		t.Fatalf("GET /api route should be preserved, got ok=%v r=%+v", ok, r)
	}

	if err := b.UnrouteRule(ctx, "https://example.com/img", "", "Image"); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.matchRoute("https://example.com/img", "GET", "Image"); ok {
		t.Fatal("Image resource type route should have been removed")
	}
}

func TestRouteSpecificityOverridesBlockResources(t *testing.T) {
	conn := newMockCDP(t, nil)
	b := &Browser{conn: conn}
	ctx := context.Background()

	if err := b.BlockResources(ctx, ResourceBlockOptions{Types: []string{"Image"}}); err != nil {
		t.Fatal(err)
	}
	if r, ok := b.matchRoute("https://example.com/other.png", "GET", "Image"); !ok || r.Action != "abort" {
		t.Fatalf("block resources route not matched: ok=%v r=%+v", ok, r)
	}
	png1x1 := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="
	if err := b.Route(ctx, "https://example.com/logo.png", RouteResponse{
		Action:   "fulfill",
		Status:   200,
		IsBase64: true,
		Body:     png1x1,
		Headers:  map[string]string{"Content-Type": "image/png"},
	}); err != nil {
		t.Fatal(err)
	}
	r, ok := b.matchRoute("https://example.com/logo.png", "GET", "Image")
	if !ok || r.Action != "fulfill" || !r.IsBase64 || r.Body != png1x1 {
		t.Fatalf("specific fulfill route should override block, got ok=%v r=%+v", ok, r)
	}
	if _, err := base64.StdEncoding.DecodeString(r.Body); err != nil {
		t.Fatalf("base64 route body invalid: %v", err)
	}
}

func TestRouteBinaryBase64AndContinueOverrides(t *testing.T) {
	png1x1 := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="
	mux := http.NewServeMux()
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = fmt.Fprintf(w, "hdr=%s;body=%s", r.Header.Get("X-Injected"), string(body))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div id="out">pending</div>
<script>
const img = new Image();
img.onload = () => {
  fetch('/api', { method: 'POST', headers: { 'X-Orig': 'orig' }, body: 'orig-body' })
    .then(r => r.text())
    .then(t => { document.getElementById('out').textContent = img.naturalWidth + ':' + t; });
};
img.src = '/logo.png';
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
	if err := b.Route(ctx, srv.URL+"/logo.png", RouteResponse{
		Action:   "fulfill",
		Status:   200,
		IsBase64: true,
		Body:     png1x1,
		Headers:  map[string]string{"Content-Type": "image/png"},
	}); err != nil {
		t.Fatal(err)
	}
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
	const want = `1:hdr=yes;body={"override":true}`
	if err := p.Wait(ctx, WaitOptions{Selector: "#out", Text: want, Timeout: 10 * time.Second}); err != nil {
		v, _ := p.Eval(ctx, `document.getElementById('out').textContent`)
		t.Fatalf("binary/continue route mismatch: out=%q err=%v", v.String(), err)
	}
}
