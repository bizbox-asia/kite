package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
	"github.com/gorilla/websocket"
)

func mcpSubresourceFixture(t *testing.T) (base string, hits *atomic.Int32, closeFn func()) {
	t.Helper()
	var h atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/secret", func(w http.ResponseWriter, r *http.Request) {
		h.Add(1)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write([]byte("secret"))
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		h.Add(1)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		if fl, ok := w.(http.Flusher); ok {
			fmt.Fprint(w, "data: hi\n\n")
			fl.Flush()
		}
		<-r.Context().Done()
	})
	up := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		h.Add(1)
		conn, err := up.Upgrade(w, r, nil)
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

func runMCPSubresourceScript(t *testing.T, allowPrivate bool) (map[string]any, int32) {
	t.Helper()
	base, hits, closeSrv := mcpSubresourceFixture(t)
	defer closeSrv()
	s := New(Options{
		OutputDir:       t.TempDir(),
		AllowPrivateNet: allowPrivate,
		BrowserOptions: []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
		},
		Stderr: io.Discard,
	})
	defer func() { _ = s.Close() }()
	wsBase := strings.Replace(base, "http://", "ws://", 1)
	script := fmt.Sprintf(`(() => {
  window.__res = { fetch: null, es: null, ws: null };
  fetch(%q).then(r => r.text()).then(t => { window.__res.fetch = 'ok:' + t; }).catch(e => { window.__res.fetch = 'err'; });
  try { const es = new EventSource(%q); es.onopen = () => { window.__res.es = 'open'; }; es.onerror = () => { window.__res.es = 'error'; }; } catch (e) { window.__res.es = 'error'; }
  try { const ws = new WebSocket(%q); ws.onopen = () => { window.__res.ws = 'open'; }; ws.onerror = () => { window.__res.ws = 'error'; }; } catch (e) { window.__res.ws = 'error'; }
  return 'started';
})()`, base+"/secret", base+"/events", wsBase+"/ws")
	res, rpcErr := s.callTool(context.Background(), "evaluate", map[string]any{"script": script})
	if rpcErr != nil || res.IsError {
		t.Fatalf("evaluate setup failed: rpc=%v res=%+v", rpcErr, res)
	}
	deadline := time.Now().Add(10 * time.Second)
	var last map[string]any
	for time.Now().Before(deadline) {
		v, err := s.callTool(context.Background(), "evaluate", map[string]any{"script": "window.__res"})
		if err == nil && !v.IsError && len(v.Content) > 0 {
			var cur map[string]any
			if json.Unmarshal([]byte(v.Content[0].Text), &cur) == nil {
				last = cur
				if last["fetch"] != nil && last["es"] != nil && last["ws"] != nil {
					return last, hits.Load()
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("subresource script did not settle: %+v", last)
	return nil, 0
}

func TestMCPSubresourcesAndWebSocketBlockedByDefaultAllowedWithPrivateNet(t *testing.T) {
	blocked, hits := runMCPSubresourceScript(t, false)
	if blocked["fetch"] != "err" || blocked["es"] != "error" || blocked["ws"] != "error" {
		t.Fatalf("default flags results = %+v, want all blocked", blocked)
	}
	if hits != 0 {
		t.Fatalf("blocked subresource reached server %d times", hits)
	}
	allowed, _ := runMCPSubresourceScript(t, true)
	if allowed["fetch"] != "ok:secret" || allowed["es"] != "open" || allowed["ws"] != "open" {
		t.Fatalf("allow-private-net results = %+v, want all allowed", allowed)
	}
}
