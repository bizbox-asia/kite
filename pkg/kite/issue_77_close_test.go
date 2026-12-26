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
