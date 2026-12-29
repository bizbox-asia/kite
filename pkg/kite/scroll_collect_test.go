package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestScrollCollectInfiniteFeedAndStopsAtEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body style="margin:0">
<div id="feed"></div>
<div style="height:1200px"></div>
<script>
let batch = 0;
const feed = document.getElementById('feed');
function append(items) {
  for (const id of items) {
    const el = document.createElement('div');
    el.className = 'card';
    el.innerHTML = '<span class="id">' + id + '</span><span class="title">Item ' + id + '</span>';
    feed.appendChild(el);
  }
}
append([1, 2]);
window.addEventListener('scroll', () => {
  if (batch === 0) { batch = 1; append([2, 3, 4]); }
  else if (batch === 1) { batch = 2; append([4, 5]); }
});
</script></body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	res, err := p.ScrollCollect(ctx, ScrollCollectOptions{
		Selector:      ".card",
		Fields:        map[string]ExtractField{"id": {Selector: ".id"}, "title": {Selector: ".title"}},
		DedupeBy:      []string{"id"},
		MaxScrolls:    6,
		MaxItems:      10,
		ScrollPauseMs: 50,
	})
	if err != nil {
		t.Fatalf("ScrollCollect: %v", err)
	}
	if len(res.Items) != 5 {
		t.Fatalf("items = %d (%#v), want 5 unique items", len(res.Items), res.Items)
	}
	if res.StopReason == "" {
		t.Fatalf("expected non-empty StopReason, got %+v", res)
	}
}
