package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEventLogSeqCursorAndReset(t *testing.T) {
	l := NewEventLog()
	l.UpsertRequest(NetworkEntry{ID: "r1", URL: "https://a.test"})
	l.AddConsole(ConsoleEntry{Type: "log", Text: "c1"})
	l.UpsertRequest(NetworkEntry{ID: "r2", URL: "https://b.test"})
	l.AddConsole(ConsoleEntry{Type: "warn", Text: "c2"})

	nets := l.Network()
	if len(nets) != 2 || nets[0].Seq <= 0 || nets[1].Seq <= nets[0].Seq {
		t.Fatalf("expected monotonic Seq on NetworkEntry, got %+v", nets)
	}
	sinceNet := l.NetworkSince(nets[0].Seq)
	if len(sinceNet) != 1 || sinceNet[0].ID != "r2" {
		t.Fatalf("NetworkSince(%d) = %+v", nets[0].Seq, sinceNet)
	}

	cons := l.Console()
	if len(cons) != 2 || cons[0].Seq <= 0 || cons[1].Seq <= cons[0].Seq {
		t.Fatalf("expected monotonic Seq on ConsoleEntry, got %+v", cons)
	}
	sinceCon := l.ConsoleSince(cons[0].Seq)
	if len(sinceCon) != 1 || sinceCon[0].Text != "c2" {
		t.Fatalf("ConsoleSince(%d) = %+v", cons[0].Seq, sinceCon)
	}

	l.Reset()
	if len(l.Network()) != 0 || len(l.Console()) != 0 {
		t.Fatalf("expected empty EventLog after Reset")
	}
}

func TestWebSocketCaptureRing(t *testing.T) {
	l := NewEventLog()
	l.RecordWSCreated("s1", "t1", json.RawMessage(`{"requestId":"ws1","url":"wss://echo.test/ws"}`))
	l.RecordWSFrame("s1", "t1", "sent", json.RawMessage(`{"requestId":"ws1","timestamp":10.5,"response":{"opcode":1,"payloadData":"hello"}}`))
	l.RecordWSFrame("s1", "t1", "received", json.RawMessage(`{"requestId":"ws1","timestamp":11.5,"response":{"opcode":1,"payloadData":"world"}}`))

	ws := l.WebSockets()
	if len(ws) != 2 {
		t.Fatalf("WebSockets len = %d, want 2", len(ws))
	}
	if ws[0].URL != "wss://echo.test/ws" || ws[0].Direction != "sent" || ws[0].Payload != "hello" {
		t.Fatalf("ws[0] = %+v", ws[0])
	}
	if ws[1].Direction != "received" || ws[1].Payload != "world" {
		t.Fatalf("ws[1] = %+v", ws[1])
	}
}

func TestRouteMethodResourceTypeAndBlockResources(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html>
			<img id="im" src="/pic.png">
			<script>
				window.runPost = () => fetch('/api', {method:'POST'}).then(r => r.text());
				window.runGet = () => fetch('/api', {method:'GET'}).then(r => r.text());
				window.runTracker = () => fetch('/tracker.js').then(() => 'ok').catch(() => 'blocked');
			</script>`)
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, "real-"+r.Method)
	})
	mux.HandleFunc("/pic.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("png"))
	})
	mux.HandleFunc("/tracker.js", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, "console.log('tracked')")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Mock only POST /api, let GET /api pass through; block images and *tracker*.
	if err := b.Route(ctx, "*/api*", RouteResponse{Method: "POST", Status: 200, Body: "mocked-post"}); err != nil {
		t.Fatal(err)
	}
	if err := b.BlockResources(ctx, ResourceBlockOptions{Types: []string{"image"}, URLs: []string{"*tracker*"}}); err != nil {
		t.Fatal(err)
	}

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Eval(ctx, `window.runPost()`); v.String() != "mocked-post" {
		t.Fatalf("POST /api = %q, want mocked-post", v.String())
	}
	if v, _ := p.Eval(ctx, `window.runGet()`); v.String() != "real-GET" {
		t.Fatalf("GET /api = %q, want real-GET", v.String())
	}
	if v, _ := p.Eval(ctx, `window.runTracker()`); v.String() != "blocked" {
		t.Fatalf("tracker = %q, want blocked", v.String())
	}
}
