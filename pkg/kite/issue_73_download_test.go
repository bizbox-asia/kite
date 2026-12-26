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

func captureCDPRequests(t *testing.T) (*cdp.Conn, func() []map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var calls []map[string]any
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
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
				ID     int64          `json:"id"`
				Method string         `json:"method"`
				Params map[string]any `json:"params"`
			}
			if json.Unmarshal(data, &req) != nil {
				continue
			}
			mu.Lock()
			calls = append(calls, map[string]any{"method": req.Method, "params": req.Params})
			mu.Unlock()
			resp, _ := json.Marshal(map[string]any{"id": req.ID, "result": map[string]any{}})
			_ = c.WriteMessage(websocket.TextMessage, resp)
		}
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := cdp.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn, func() []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		out := make([]map[string]any, len(calls))
		copy(out, calls)
		return out
	}
}

func TestSetDownloadDirEmptyDenies(t *testing.T) {
	conn, calls := captureCDPRequests(t)
	b := &Browser{conn: conn, downloadDir: "/previous/dir"}
	ctx := context.Background()
	if err := b.SetDownloadDir(ctx, ""); err != nil {
		t.Fatalf("SetDownloadDir(\"\") error: %v", err)
	}
	b.downloadsMu.Lock()
	dir := b.downloadDir
	b.downloadsMu.Unlock()
	if dir != "" {
		t.Fatalf("downloadDir = %q, want cleared", dir)
	}
	got := calls()
	if len(got) != 1 || got[0]["method"] != "Browser.setDownloadBehavior" {
		t.Fatalf("CDP calls = %+v, want one Browser.setDownloadBehavior", got)
	}
	params, _ := got[0]["params"].(map[string]any)
	if params["behavior"] != "deny" || params["eventsEnabled"] != false {
		t.Fatalf("deny params = %+v", params)
	}
	if _, hasPath := params["downloadPath"]; hasPath {
		t.Fatalf("deny must not include downloadPath: %+v", params)
	}

	// Enabling a dir configures allow + downloadPath + events.
	if err := b.SetDownloadDir(ctx, t.TempDir()); err != nil {
		t.Fatalf("SetDownloadDir(dir) error: %v", err)
	}
	got = calls()
	if len(got) != 2 {
		t.Fatalf("CDP calls = %d, want 2", len(got))
	}
	params, _ = got[1]["params"].(map[string]any)
	if params["behavior"] != "allow" || params["eventsEnabled"] != true || params["downloadPath"] == "" {
		t.Fatalf("allow params = %+v", params)
	}
}
