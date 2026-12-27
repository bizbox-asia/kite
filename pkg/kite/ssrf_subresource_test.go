package kite

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func subresourceFixture(t *testing.T) (baseURL string, hits *atomic.Int32, closeFn func()) {
	t.Helper()
	var h atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>SSRF subresources</title></head><body><script>
window.__res = {fetch: null, es: null, ws: null};
fetch('/secret').then(r => r.text()).then(t => { window.__res.fetch = 'ok:' + t; }).catch(e => { window.__res.fetch = 'err'; });
try {
  const es = new EventSource('/events');
  es.onopen = () => { window.__res.es = 'open'; };
  es.onerror = () => { window.__res.es = 'error'; };
} catch (e) { window.__res.es = 'error'; }
try {
  const port = location.port;
  const ws = new WebSocket('ws://' + location.hostname + ':' + port + '/ws');
  ws.onopen = () => { window.__res.ws = 'open'; };
  ws.onerror = () => { window.__res.ws = 'error'; };
} catch (e) { window.__res.ws = 'error'; }
</script></body></html>`)
	})
	mux.HandleFunc("/secret", func(w http.ResponseWriter, r *http.Request) {
		h.Add(1)
		_, _ = w.Write([]byte("secret-body"))
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		h.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		fl, _ := w.(http.Flusher)
		fmt.Fprint(w, "data: hello\n\n")
		if fl != nil {
			fl.Flush()
		}
		<-r.Context().Done()
	})
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		h.Add(1)
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	})
	srv := httptest.NewServer(mux)
	return srv.URL, &h, srv.Close
}

func waitSubresourceResults(t *testing.T, p *Page) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var last map[string]any
	for {
		v, err := p.Eval(ctx, "window.__res")
		if err == nil {
			var res map[string]any
			if v.Unmarshal(&res) == nil {
				last = res
				done := true
				for _, k := range []string{"fetch", "es", "ws"} {
					if res[k] == nil {
						done = false
					}
				}
				if done {
					return res
				}
			}
		}
		select {
		case <-ctx.Done():
			t.Fatalf("subresource results did not settle: %+v", last)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func TestSubresourceAndWebSocketURLPolicyBlocksLoopbackWhenPolicyActive(t *testing.T) {
	baseURL, hits, closeSrv := subresourceFixture(t)
	defer closeSrv()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithURLPolicy(func(raw string) error {
		for _, blocked := range []string{"/secret", "/events", "/ws"} {
			if strings.Contains(raw, blocked) {
				return errors.New("blocked by policy")
			}
		}
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, baseURL+"/")
	if err != nil {
		t.Fatal(err)
	}
	res := waitSubresourceResults(t, p)
	for _, key := range []string{"fetch", "es", "ws"} {
		if got := res[key]; got != "err" && got != "error" {
			t.Fatalf("%s = %v, want blocked error (results=%+v)", key, got, res)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("blocked subresource reached the loopback server %d time(s)", hits.Load())
	}
}

func TestSubresourceAndWebSocketURLPolicyAllowsWhenPermitted(t *testing.T) {
	baseURL, _, closeSrv := subresourceFixture(t)
	defer closeSrv()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithURLPolicy(func(string) error { return nil }))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, baseURL+"/")
	if err != nil {
		t.Fatal(err)
	}
	res := waitSubresourceResults(t, p)
	if res["fetch"] != "ok:secret-body" {
		t.Fatalf("fetch = %v, want ok:secret-body (results=%+v)", res["fetch"], res)
	}
	if res["es"] != "open" {
		t.Fatalf("EventSource = %v, want open (results=%+v)", res["es"], res)
	}
	if res["ws"] != "open" {
		t.Fatalf("WebSocket = %v, want open (results=%+v)", res["ws"], res)
	}
}

func TestFetchEnablePolicyPatternsCoverAllResourceTypes(t *testing.T) {
	params := fetchEnableParamsForRoutesAndPolicy([]routeRule{{pattern: "https://api.example/*"}}, true)
	patterns, _ := params["patterns"].([]map[string]any)
	foundAll := false
	for _, p := range patterns {
		if p["urlPattern"] == "*" {
			if _, hasType := p["resourceType"]; !hasType {
				foundAll = true
			}
		}
	}
	if !foundAll {
		t.Fatalf("policy patterns = %v, want a wildcard pattern with no resourceType", patterns)
	}
	// Without a URL policy the old narrowly scoped behavior stays intact.
	noPolicy := fetchEnableParamsForRoutesAndPolicy([]routeRule{{pattern: "https://api.example/*"}}, false)
	if strings.Contains(fmt.Sprint(noPolicy), "Document") {
		t.Fatalf("no-policy patterns unexpectedly include Document: %v", noPolicy)
	}
}
