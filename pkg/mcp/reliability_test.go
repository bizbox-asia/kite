package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestMCPCrashAutoRecovery(t *testing.T) {
	srv := New(Options{
		OutputDir:       t.TempDir(),
		AllowPrivateNet: true,
		BrowserOptions: []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
		},
	})
	defer func() { _ = srv.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	srvHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><html><body>ok</body></html>"))
	}))
	defer srvHTTP.Close()

	if _, rpcErr := srv.callTool(ctx, "navigate", map[string]any{"url": srvHTTP.URL}); rpcErr != nil {
		t.Fatalf("initial navigate rpcErr: %v", rpcErr)
	}

	srv.mu.Lock()
	b := srv.browser
	srv.mu.Unlock()
	if b == nil {
		t.Fatal("expected active browser")
	}
	// Simulate abrupt browser crash by closing the underlying managed browser.
	_ = b.Close()
	if b.Alive() {
		t.Fatal("browser should be dead after Close()")
	}

	// Next tool call should automatically detect the dead browser and relaunch cleanly.
	res, rpcErr := srv.callTool(ctx, "evaluate", map[string]any{"script": "1+1"})
	if rpcErr != nil {
		t.Fatalf("recovery evaluate rpcErr: %v", rpcErr)
	}
	if res.IsError || len(res.Content) == 0 || res.Content[0].Text != "2" {
		t.Fatalf("after recovery evaluate = %+v, want 2", res)
	}
}
