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

type mockCDPResponse struct {
	result  any
	errCode int
	errMsg  string
}

// newMockCDP starts a minimal CDP WebSocket endpoint whose responses are
// controlled per method by respond.
func newMockCDP(t *testing.T, respond func(method string, n int) mockCDPResponse) *cdp.Conn {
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
			resp := mockCDPResponse{result: map[string]any{}}
			if respond != nil {
				resp = respond(req.Method, n)
			}
			msg := map[string]any{"id": req.ID}
			if resp.errMsg != "" {
				code := resp.errCode
				if code == 0 {
					code = -32000
				}
				msg["error"] = map[string]any{"code": code, "message": resp.errMsg}
			} else if resp.result != nil {
				msg["result"] = resp.result
			} else {
				msg["result"] = map[string]any{}
			}
			payload, _ := json.Marshal(msg)
			_ = c.WriteMessage(websocket.TextMessage, payload)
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

func newMockBrowser(t *testing.T, conn *cdp.Conn) *Browser {
	t.Helper()
	b := newBrowser(conn)
	t.Cleanup(func() { _ = b.Close() })
	b.ownedTargets["tgt-1"] = true
	p := &Page{b: b, TargetID: "tgt-1", SessionID: "sess-1"}
	b.pages["tgt-1"] = p
	b.sessionTargets["sess-1"] = "tgt-1"
	return b
}

func TestPageCloseFailureDoesNotPoisonClosedFlag(t *testing.T) {
	var mu sync.Mutex
	closeCalls := 0
	conn := newMockCDP(t, func(method string, n int) mockCDPResponse {
		switch method {
		case "Target.closeTarget":
			mu.Lock()
			closeCalls++
			cur := closeCalls
			mu.Unlock()
			if cur == 1 {
				return mockCDPResponse{errMsg: "browser busy"}
			}
			return mockCDPResponse{result: map[string]any{"success": true}}
		case "Target.getTargets":
			return mockCDPResponse{result: map[string]any{"targetInfos": []any{}}}
		}
		return mockCDPResponse{result: map[string]any{}}
	})
	b := newMockBrowser(t, conn)
	p := b.pages["tgt-1"]

	if err := p.Close(context.Background()); err == nil {
		t.Fatal("expected first Close to fail")
	}
	if p.Closed() {
		t.Fatal("failed Target.closeTarget must not mark the page closed")
	}
	if err := p.Close(context.Background()); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !p.Closed() {
		t.Fatal("expected page closed after successful Target.closeTarget")
	}
}

func TestPageCloseTreatsGoneTargetAsClosed(t *testing.T) {
	t.Run("error no target", func(t *testing.T) {
		conn := newMockCDP(t, func(method string, n int) mockCDPResponse {
			if method == "Target.closeTarget" {
				return mockCDPResponse{errMsg: "No target with given id"}
			}
			return mockCDPResponse{result: map[string]any{}}
		})
		b := newMockBrowser(t, conn)
		p := b.pages["tgt-1"]
		if err := p.Close(context.Background()); err != nil {
			t.Fatalf("Close on gone target returned error: %v", err)
		}
		if !p.Closed() {
			t.Fatal("expected page closed when target is gone")
		}
	})
	t.Run("success false and target gone", func(t *testing.T) {
		conn := newMockCDP(t, func(method string, n int) mockCDPResponse {
			switch method {
			case "Target.closeTarget":
				return mockCDPResponse{result: map[string]any{"success": false}}
			case "Target.getTargets":
				return mockCDPResponse{result: map[string]any{"targetInfos": []any{}}}
			}
			return mockCDPResponse{result: map[string]any{}}
		})
		b := newMockBrowser(t, conn)
		p := b.pages["tgt-1"]
		if err := p.Close(context.Background()); err != nil {
			t.Fatalf("Close returned error: %v", err)
		}
		if !p.Closed() {
			t.Fatal("expected page closed when target is gone")
		}
	})
	t.Run("success false and target exists", func(t *testing.T) {
		conn := newMockCDP(t, func(method string, n int) mockCDPResponse {
			switch method {
			case "Target.closeTarget":
				return mockCDPResponse{result: map[string]any{"success": false}}
			case "Target.getTargets":
				return mockCDPResponse{result: map[string]any{"targetInfos": []any{
					map[string]any{"targetId": "tgt-1"},
				}}}
			}
			return mockCDPResponse{result: map[string]any{}}
		})
		b := newMockBrowser(t, conn)
		p := b.pages["tgt-1"]
		if err := p.Close(context.Background()); err == nil {
			t.Fatal("expected error when browser refuses to close a live target")
		}
		if p.Closed() {
			t.Fatal("refused close must not mark the page closed")
		}
	})
}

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

func TestChildSessionAttributionAndReloadResetsGen(t *testing.T) {
	// 1. Target.attachedToTarget -> childSessions -> targetForSession -> pruneTarget
	b := &Browser{
		pages:          map[string]*Page{"t1": {TargetID: "t1", SessionID: "s1"}},
		sessionTargets: map[string]string{"s1": "t1"},
		ownedTargets:   map[string]bool{"t1": true},
		childSessions:  map[string]string{},
		log:            NewEventLog(),
	}
	b.recordChildSession("s1", "child-sess-1", "oopif-1")
	if got := b.targetForSession("child-sess-1"); got != "t1" {
		t.Fatalf("targetForSession(child-sess-1) = %q, want t1", got)
	}
	b.pruneTarget("t1", "s1")
	if got := b.targetForSession("child-sess-1"); got != "" {
		t.Fatalf("after pruneTarget, targetForSession(child-sess-1) = %q, want empty", got)
	}

	// 2. Reload bumps snapGen so prior refs become stale
	br, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := br.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	if len(snap.Nodes) > 0 {
		if err := p.checkRefGen(snap.Nodes[0].Ref); err == nil {
			t.Fatal("expected checkRefGen to reject ref after Reload")
		}
	}
}

func TestCriticalAttachedToTargetAndRouteDefaults(t *testing.T) {
	if !isCriticalCDPEvent("Target.attachedToTarget") {
		t.Fatal("Target.attachedToTarget must be classified as critical CDP event")
	}

	b := newBrowser(nil)
	if b.routeDelaySem == nil {
		t.Fatal("expected per-Browser routeDelaySem to be initialized")
	}
}
