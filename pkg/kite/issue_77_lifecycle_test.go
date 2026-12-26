package kite

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/cdp"
	"github.com/gorilla/websocket"
)

// newEventMockCDP starts a CDP WebSocket endpoint whose respond callback can
// return a result map (sent as the call result), nil (leave the call pending),
// and use send to push events to the browser connection.
func newEventMockCDP(t *testing.T, respond func(send func(any), method string, n int) map[string]any) *cdp.Conn {
	t.Helper()
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var mu sync.Mutex
	calls := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		var writeMu sync.Mutex
		send := func(v any) {
			writeMu.Lock()
			defer writeMu.Unlock()
			_ = c.WriteJSON(v)
		}
		for {
			_, data, err := c.ReadMessage()
			if err != nil {
				return
			}
			var req struct {
				ID     int64  `json:"id"`
				Method string `json:"method"`
			}
			if json.Unmarshal(data, &req) != nil {
				continue
			}
			mu.Lock()
			calls[req.Method]++
			n := calls[req.Method]
			mu.Unlock()
			var res map[string]any
			if respond != nil {
				res = respond(send, req.Method, n)
			}
			if res != nil {
				send(map[string]any{"id": req.ID, "result": res})
			}
		}
	}))
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := cdp.Dial(ctx, wsURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestBrowserCloseCancelsInflightWorkerPromptly(t *testing.T) {
	conn := newMockCDP(t, nil)
	b := newBrowser(conn)
	if b.lifeCtx == nil || b.lifeCancel == nil {
		t.Fatal("newBrowser did not initialize lifeCtx/lifeCancel")
	}
	started := make(chan struct{})
	b.workerWG.Add(1)
	go func() {
		defer b.workerWG.Done()
		close(started)
		<-b.lifeCtx.Done()
	}()
	<-started

	start := time.Now()
	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Close took %s, want prompt cancellation", elapsed)
	}
	if b.lifeCtx.Err() == nil {
		t.Fatal("lifeCtx was not canceled by Close")
	}
	done := make(chan struct{})
	go func() {
		b.workerWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("tracked worker did not exit promptly after Close")
	}
}

func TestBrowserCloseCancelsDialogHandler(t *testing.T) {
	dialogCall := make(chan struct{}, 1)
	conn := newEventMockCDP(t, func(send func(any), method string, n int) map[string]any {
		if method == "Page.handleJavaScriptDialog" {
			select {
			case dialogCall <- struct{}{}:
			default:
			}
			return nil // hang until the life context is canceled or conn closes
		}
		return map[string]any{}
	})
	b := newBrowser(conn)
	b.dispatchEvent(cdp.Event{
		Method:    "Page.javascriptDialogOpening",
		SessionID: "sess-dialog",
		Params:    json.RawMessage(`{"type":"alert","message":"hi"}`),
	})
	select {
	case <-dialogCall:
	case <-time.After(3 * time.Second):
		t.Fatal("dialog handler did not call Page.handleJavaScriptDialog")
	}

	start := time.Now()
	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Close took %s with in-flight dialog handler, want prompt", elapsed)
	}
	done := make(chan struct{})
	go func() {
		b.workerWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("dialog worker did not exit after Close")
	}
}

func TestBrowserCloseCancelsPopupAdoption(t *testing.T) {
	attachCall := make(chan struct{}, 1)
	conn := newEventMockCDP(t, func(send func(any), method string, n int) map[string]any {
		if method == "Target.attachToTarget" {
			select {
			case attachCall <- struct{}{}:
			default:
			}
			return nil // hang until the life context is canceled or conn closes
		}
		return map[string]any{}
	})
	b := newBrowser(conn)
	b.ownedTargets["opener-1"] = true
	b.dispatchEvent(cdp.Event{
		Method: "Target.targetCreated",
		Params: json.RawMessage(`{"targetInfo":{"targetId":"popup-1","type":"page","openerId":"opener-1"}}`),
	})
	select {
	case <-attachCall:
	case <-time.After(3 * time.Second):
		t.Fatal("adoptPopupTarget did not call Target.attachToTarget")
	}

	start := time.Now()
	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Close took %s with in-flight popup adoption, want prompt", elapsed)
	}
	done := make(chan struct{})
	go func() {
		b.workerWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("popup adoption worker did not exit after Close")
	}
}
