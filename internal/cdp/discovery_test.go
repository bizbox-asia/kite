package cdp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestDialHTTPDiscovery(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	wsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.Close() }()
		for {
			_, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			var m struct {
				ID int64 `json:"id"`
			}
			if json.Unmarshal(data, &m) != nil {
				continue
			}
			_ = ws.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf(`{"id":%d,"result":{"ok":true}}`, m.ID)))
		}
	}))
	defer wsSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(wsSrv.URL, "http") + "/devtools/browser/x"

	var gotPath atomic.Value
	var mode atomic.Int32
	httpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath.Store(r.URL.Path)
		switch mode.Load() {
		case 1:
			w.WriteHeader(http.StatusNotFound)
		case 2:
			_, _ = w.Write([]byte(`{"webSocketDebuggerUrl":"http://not-a-ws"}`))
		default:
			_ = json.NewEncoder(w).Encode(map[string]string{"webSocketDebuggerUrl": wsURL})
		}
	}))
	defer httpSrv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := Dial(ctx, httpSrv.URL+"/some/path?x=1")
	if err != nil {
		t.Fatalf("Dial(http url): %v", err)
	}
	defer func() { _ = conn.Close() }()
	if got := gotPath.Load(); got != "/json/version" {
		t.Fatalf("discovery path = %v, want /json/version", got)
	}
	var res struct {
		OK bool `json:"ok"`
	}
	if err := conn.Call(ctx, "", "Test", nil, &res); err != nil || !res.OK {
		t.Fatalf("call over discovered websocket = %+v err=%v", res, err)
	}

	mode.Store(1)
	if _, err := Dial(ctx, httpSrv.URL); err == nil || !strings.Contains(err.Error(), "status 404") {
		t.Fatalf("non-200 discovery err = %v, want status 404", err)
	}
	mode.Store(2)
	if _, err := Dial(ctx, httpSrv.URL); err == nil || !strings.Contains(err.Error(), "invalid webSocketDebuggerUrl") {
		t.Fatalf("invalid discovery payload err = %v", err)
	}
}
