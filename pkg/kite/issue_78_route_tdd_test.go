package kite

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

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
