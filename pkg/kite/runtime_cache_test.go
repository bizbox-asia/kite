package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEvalRuntimeHelperCachesPerWorld(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><h1>RT</h1><p class="v">hello</p></body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	const fnBody = `(x) => x + 1`
	v1, err := p.evalRuntimeHelper(ctx, "", "add_one", fnBody, 41)
	if err != nil {
		t.Fatalf("first evalRuntimeHelper failed: %v", err)
	}
	var n1 int
	if err := v1.Unmarshal(&n1); err != nil || n1 != 42 {
		t.Fatalf("first result = %v (err=%v), want 42", n1, err)
	}

	// Second call reuses cached helper in same isolated world.
	v2, err := p.evalRuntimeHelper(ctx, "", "add_one", fnBody, 99)
	if err != nil {
		t.Fatalf("second evalRuntimeHelper failed: %v", err)
	}
	var n2 int
	if err := v2.Unmarshal(&n2); err != nil || n2 != 100 {
		t.Fatalf("second result = %v (err=%v), want 100", n2, err)
	}

	// Navigate destroys the world; helper must automatically re-inject.
	if err := p.Navigate(ctx, srv.URL+"?nav=2"); err != nil {
		t.Fatal(err)
	}
	v3, err := p.evalRuntimeHelper(ctx, "", "add_one", fnBody, 7)
	if err != nil {
		t.Fatalf("post-navigate evalRuntimeHelper failed: %v", err)
	}
	var n3 int
	if err := v3.Unmarshal(&n3); err != nil || n3 != 8 {
		t.Fatalf("third result = %v (err=%v), want 8", n3, err)
	}
}
