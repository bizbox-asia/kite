package kite

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWaitIdleWaitsForNetworkAndDOMQuiet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/slow":
			time.Sleep(350 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html><body><div id="out">loading</div>
<script>
fetch('/slow').then(() => {
  setTimeout(() => {
    document.getElementById('out').textContent = 'settled';
  }, 120);
});
</script></body></html>`))
		}
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p, err := b.Page(ctx, "about:blank")
	if err != nil {
		t.Fatal(err)
	}
	p.b.SetNavigateSettle(false)
	if err := p.Navigate(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := p.WaitIdle(ctx, WaitIdleOptions{IdleMs: 250, Timeout: 5 * time.Second}); err != nil {
		t.Fatalf("WaitIdle: %v", err)
	}
	elapsed := time.Since(start)
	if elapsed < 500*time.Millisecond {
		t.Fatalf("WaitIdle returned too early (%v), expected >= 500ms", elapsed)
	}
	out, err := p.Eval(ctx, "document.getElementById('out').textContent")
	if err != nil || out.String() != "settled" {
		t.Fatalf("out = %q (err=%v), want settled", out.String(), err)
	}
}

func TestWaitIdleTimesOutWhenDOMKeepsMutating(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><div id="tick">0</div>
<script>
let i = 0;
setInterval(() => { document.getElementById('tick').textContent = String(++i); }, 40);
</script></body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p, err := b.Page(ctx, "about:blank")
	if err != nil {
		t.Fatal(err)
	}
	p.b.SetNavigateSettle(false)
	if err := p.Navigate(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}
	err = p.WaitIdle(ctx, WaitIdleOptions{IdleMs: 250, Timeout: 700 * time.Millisecond})
	if err == nil {
		t.Fatal("expected WaitIdle timeout while DOM keeps mutating")
	}
	var ke *KiteError
	if !errors.As(err, &ke) || ke.Code != ErrCodeTimeout {
		t.Fatalf("err = %T (%v), want KiteError timeout", err, err)
	}
}

func TestWaitIdleValidatesOptions(t *testing.T) {
	var p Page
	if err := p.WaitIdle(context.Background(), WaitIdleOptions{MaxInflight: -1}); err == nil {
		t.Fatal("expected error for negative MaxInflight")
	}
	if err := p.WaitIdle(context.Background(), WaitIdleOptions{IdleMs: -5}); err == nil {
		t.Fatal("expected error for negative IdleMs")
	}
}
