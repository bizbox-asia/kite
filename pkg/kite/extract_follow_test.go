package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestExtractFollowEnrichesAndIsolatesErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/":
			_, _ = w.Write([]byte(`<!doctype html><html><body>
<div class="item"><span class="name">One</span><a class="link" href="/d/1">1</a></div>
<div class="item"><span class="name">Two</span><a class="link" href="/d/404">2</a></div>
</body></html>`))
		case "/d/1":
			_, _ = w.Write([]byte(`<!doctype html><html><body><p class="desc">Detail one</p></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	res, err := p.Extract(ctx, ExtractOptions{
		Mode:     "schema",
		Selector: ".item",
		Fields: map[string]ExtractField{
			"name": {Selector: ".name"},
			"url":  {Selector: ".link", Attr: "href"},
		},
		Follow: &FollowOptions{
			URLField:        "url",
			Fields:          map[string]ExtractField{"desc": {Selector: ".desc"}},
			Concurrency:     2,
			PerURLTimeoutMs: 5000,
			OnError:         "record",
		},
	})
	if err != nil {
		t.Fatalf("Extract follow: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("items = %d (%#v), want 2", len(res.Items), res.Items)
	}
	if res.Items[0]["desc"] != "Detail one" {
		t.Fatalf("item[0] = %#v, want desc='Detail one'", res.Items[0])
	}
	if res.Items[1]["follow_error"] == nil || res.Items[1]["follow_error"] == "" {
		t.Fatalf("item[1] = %#v, want recorded follow_error", res.Items[1])
	}
}
