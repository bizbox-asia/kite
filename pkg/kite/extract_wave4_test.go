package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReadArticleScoringAndAriaHidden(t *testing.T) {
	longBody := strings.Repeat("This is a detailed investigative journalism paragraph with rich factual content. ", 10)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
  <aside id="sidebar">
    <article class="teaser"><a href="/1">Teaser One</a> <a href="/2">Teaser Two</a></article>
    <article class="teaser"><a href="/3">Teaser Three</a></article>
  </aside>
  <section id="story">
    <h1>Main Story Title</h1>
    <span aria-hidden="true">IconNoise</span>
    <p>` + longBody + `</p>
  </section>
</body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	md, err := p.Read(ctx, ReadOptions{Mode: "article"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "Main Story Title") || strings.Contains(md, "Teaser One") || strings.Contains(md, "IconNoise") {
		t.Fatalf("unexpected article output:\n%s", md)
	}
}

func TestExtractWithRefClickable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
  <div class="item"><h3>First</h3><button class="buy" onclick="document.getElementById('out').textContent='bought-1'">Add</button></div>
  <div class="item"><h3>Second</h3><button class="buy" onclick="document.getElementById('out').textContent='bought-2'">Add</button></div>
  <div id="out"></div>
</body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	res, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: ".item",
		WithRefs: true,
		Fields: map[string]ExtractField{
			"title":   {Selector: "h3"},
			"buy_ref": {Selector: "button.buy", Ref: true},
		},
	})
	if err != nil || len(res.Items) != 2 {
		t.Fatalf("Extract WithRefs failed: err=%v items=%#v", err, res.Items)
	}
	ref, _ := res.Items[1]["buy_ref"].(string)
	if !strings.HasPrefix(ref, "e") {
		t.Fatalf("expected eN ref, got %#v", res.Items[1]["buy_ref"])
	}
	if err := p.Click(ctx, ref); err != nil {
		t.Fatalf("Click(%q) failed: %v", ref, err)
	}
	v, err := p.Eval(ctx, `() => document.getElementById('out').textContent`)
	if err != nil || v.String() != "bought-2" {
		t.Fatalf("expected bought-2, got %q (err=%v)", v.String(), err)
	}
}
