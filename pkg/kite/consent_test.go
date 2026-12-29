package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDismissConsentPrefersRejectOverAccept(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<button id="target" onclick="document.getElementById('out').textContent='target-clicked'">Go</button>
<div id="out"></div>
<div id="cookie-banner" role="dialog" style="position:fixed;inset:0;background:rgba(0,0,0,0.6);z-index:9999;">
  <p>We value your privacy and use cookies.</p>
  <button id="accept" onclick="window.__clicked='accept';this.closest('#cookie-banner').remove()">Accept All</button>
  <button id="reject" onclick="window.__clicked='reject';this.closest('#cookie-banner').remove()">Reject All</button>
</div>
</body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	res, err := p.DismissConsent(ctx)
	if err != nil {
		t.Fatalf("DismissConsent: %v", err)
	}
	if !res.Detected || !res.Dismissed {
		t.Fatalf("expected detected+dismissed, got %+v", res)
	}
	if res.Action != "reject" {
		t.Fatalf("action = %q, want reject (got %+v)", res.Action, res)
	}
	v, err := p.Eval(ctx, "window.__clicked || ''")
	if err != nil || v.String() != "reject" {
		t.Fatalf("clicked = %q (err=%v), want reject", v.String(), err)
	}
	// Target button should now be unobstructed and clickable.
	snap, err := p.Snapshot(ctx, SnapshotOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ref := ""
	for _, n := range snap.Nodes {
		if n.Name == "Go" && n.Ref != "" {
			ref = n.Ref
			break
		}
	}
	if ref == "" {
		t.Fatal("target Go button ref missing")
	}
	if err := p.Click(ctx, ref); err != nil {
		t.Fatalf("click target after dismiss: %v", err)
	}
	out, err := p.Eval(ctx, "document.getElementById('out').textContent")
	if err != nil || out.String() != "target-clicked" {
		t.Fatalf("out = %q (err=%v), want target-clicked", out.String(), err)
	}
}

func TestDismissConsentPrefersNecessaryOnlyAndHandlesNoBanner(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/clean" {
			_, _ = w.Write([]byte(`<!doctype html><html><body><h1>Clean Page</h1><button>Accept All</button></body></html>`))
			return
		}
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="cookie-banner" role="dialog">
  <p>We use cookies to improve experience.</p>
  <button onclick="window.__clicked='accept';this.parentElement.remove()">Accept All</button>
  <button onclick="window.__clicked='necessary';this.parentElement.remove()">Only Necessary</button>
</div>
</body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.DismissConsent(ctx)
	if err != nil {
		t.Fatalf("DismissConsent: %v", err)
	}
	if !res.Detected || !res.Dismissed || res.Action != "necessary" {
		t.Fatalf("got %+v, want detected+dismissed+necessary", res)
	}

	if err := p.Navigate(ctx, srv.URL+"/clean"); err != nil {
		t.Fatal(err)
	}
	clean, err := p.DismissConsent(ctx)
	if err != nil {
		t.Fatalf("DismissConsent clean: %v", err)
	}
	if clean.Detected || clean.Dismissed {
		t.Fatalf("clean page should not dismiss anything, got %+v", clean)
	}
}

func TestDismissConsentVietnameseAndAllowAccept(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/accept-only" {
			_, _ = w.Write([]byte(`<!doctype html><html><body>
<div id="onetrust-banner-sdk">
  <p>This site uses cookies.</p>
  <button onclick="window.__clicked='accept';this.parentElement.remove()">Accept All Cookies</button>
</div></body></html>`))
			return
		}
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div id="cookie-banner" role="dialog">
  <p>Chúng tôi sử dụng cookie để cải thiện trải nghiệm.</p>
  <button onclick="window.__clicked='accept';this.parentElement.remove()">Đồng ý tất cả</button>
  <button onclick="window.__clicked='reject';this.parentElement.remove()">Từ chối</button>
</div></body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	vn, err := p.DismissConsent(ctx)
	if err != nil || !vn.Dismissed || vn.Action != "reject" {
		t.Fatalf("VN consent got %+v err=%v", vn, err)
	}

	if err := p.Navigate(ctx, srv.URL+"/accept-only"); err != nil {
		t.Fatal(err)
	}
	// Default refuses to click accept-only banner.
	def, err := p.DismissConsent(ctx)
	if err != nil || !def.Detected || def.Dismissed {
		t.Fatalf("accept-only default got %+v err=%v, want detected=true dismissed=false", def, err)
	}
	// With AllowAccept=true it dismisses via accept.
	acc, err := p.DismissConsentWith(ctx, ConsentOptions{AllowAccept: true})
	if err != nil || !acc.Dismissed || acc.Action != "accept" {
		t.Fatalf("accept-only AllowAccept got %+v err=%v", acc, err)
	}
}
