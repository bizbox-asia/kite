package kite_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestReadCacheDiffLazyImagesAndStructureGrep(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser test in -short mode")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/lazy", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<h1>Gallery</h1>
<img alt="Hero" src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw==" data-src="/img/hero.jpg">
<img alt="Lazy" data-lazy-src="/img/lazy.png">
<img alt="Orig" data-original="/img/orig.webp">
<div id="dynamic">Initial line</div>
</body></html>`))
	})
	mux.HandleFunc("/frame-child", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><h2>Frame Title</h2><p>Alpha</p><p>NeedleCase</p><p>Omega</p></body></html>`))
	})
	mux.HandleFunc("/frame-host", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><p>Host</p><iframe id="f" src="/frame-child"></iframe></body></html>`))
	})
	mux.HandleFunc("/scroll", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body style="height:2500px">
<p>Top</p>
<div id="lazy-slot" style="margin-top:1600px"></div>
<script>
window.addEventListener('scroll', () => {
  if (window.scrollY > 200) {
    document.getElementById('lazy-slot').textContent = 'ScrolledContent';
  }
});
</script></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	b, err := kite.Launch(ctx, kite.WithHeadless(true))
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, srv.URL+"/lazy")
	if err != nil {
		t.Fatalf("Page: %v", err)
	}

	// 1. Lazy image fallback
	md, err := p.Read(ctx)
	if err != nil {
		t.Fatalf("Read /lazy: %v", err)
	}
	for _, want := range []string{"![Hero](/img/hero.jpg)", "![Lazy](/img/lazy.png)", "![Orig](/img/orig.webp)"} {
		if !strings.Contains(md, want) {
			t.Errorf("Read missing lazy img %q in:\n%s", want, md)
		}
	}

	// 2. Read cache hit & Diff
	diffSame, err := p.Read(ctx, kite.ReadOptions{Diff: true})
	if err != nil {
		t.Fatalf("Read diff (unchanged): %v", err)
	}
	if strings.TrimSpace(diffSame) != "" {
		t.Errorf("expected empty diff when unchanged, got %q", diffSame)
	}

	if _, err := p.Eval(ctx, `document.getElementById('dynamic').textContent = 'Updated line'`); err != nil {
		t.Fatalf("Eval mutate: %v", err)
	}
	diffChanged, err := p.Read(ctx, kite.ReadOptions{Diff: true})
	if err != nil {
		t.Fatalf("Read diff (changed): %v", err)
	}
	if !strings.Contains(diffChanged, "+ Updated line") {
		t.Errorf("expected '+ Updated line' in diff, got:\n%s", diffChanged)
	}

	// 3. ScrollSteps + WaitMs
	if err := p.Navigate(ctx, srv.URL+"/scroll"); err != nil {
		t.Fatalf("Navigate /scroll: %v", err)
	}
	scrolledMD, err := p.Read(ctx, kite.ReadOptions{ScrollSteps: 2, WaitMs: 150})
	if err != nil {
		t.Fatalf("Read /scroll: %v", err)
	}
	if !strings.Contains(scrolledMD, "ScrolledContent") {
		sy, _ := p.Eval(ctx, "window.scrollY")
		st, _ := p.Eval(ctx, "document.getElementById('lazy-slot').textContent")
		t.Errorf("expected ScrolledContent after ScrollSteps (scrollY=%v, slot=%v), got:\n%s", sy, st, scrolledMD)
	}

	// 4. Grep Over: "read", Context, CaseSensitive, Frame
	if err := p.Navigate(ctx, srv.URL+"/frame-host"); err != nil {
		t.Fatalf("Navigate /frame-host: %v", err)
	}
	frames, err := p.Frames(ctx)
	if err != nil || len(frames) < 2 {
		t.Fatalf("Frames: %v, len=%d", err, len(frames))
	}
	miss, err := p.Grep(ctx, "needlecase", kite.GrepOptions{
		Over:          "read",
		CaseSensitive: true,
		Frame:         "f1",
	})
	if err != nil {
		t.Fatalf("Grep case-sensitive miss: %v", err)
	}
	if len(miss) != 0 {
		t.Errorf("expected 0 matches for wrong case, got %v", miss)
	}
	hits, err := p.Grep(ctx, "NeedleCase", kite.GrepOptions{
		Over:          "read",
		CaseSensitive: true,
		Context:       1,
		Frame:         "f1",
	})
	if err != nil {
		t.Fatalf("Grep hit: %v", err)
	}
	joined := strings.Join(hits, "\n")
	if !strings.Contains(joined, "Alpha") || !strings.Contains(joined, "NeedleCase") || !strings.Contains(joined, "Omega") {
		t.Errorf("expected context lines Alpha/NeedleCase/Omega, got:\n%s", joined)
	}
}
