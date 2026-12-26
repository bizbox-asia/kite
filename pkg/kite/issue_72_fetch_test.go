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

func newMockCDPConn(t *testing.T, onMethod func(method string)) *cdp.Conn {
	t.Helper()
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
				ID     int64  `json:"id"`
				Method string `json:"method"`
			}
			if json.Unmarshal(data, &req) != nil {
				continue
			}
			if onMethod != nil {
				onMethod(req.Method)
			}
			resp, _ := json.Marshal(map[string]any{"id": req.ID, "result": map[string]any{}})
			_ = c.WriteMessage(websocket.TextMessage, resp)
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

func TestHandleRequestPausedQueueSaturatedStillChecksURLPolicy(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	conn := newMockCDPConn(t, func(method string) {
		mu.Lock()
		calls = append(calls, method)
		mu.Unlock()
	})
	b := &Browser{
		conn:       conn,
		stopEvents: make(chan struct{}),
		routeJobs:  make(chan routeJob, 1),
		urlPolicy:  func(raw string) error { return ErrPageClosed },
		routes:     []routeRule{{pattern: "*", resp: RouteResponse{Action: "continue"}}},
	}
	b.routeJobs <- routeJob{sessionID: "s0", requestID: "r0", requestURL: "https://ok.test"}

	raw, _ := json.Marshal(map[string]any{
		"requestId":    "r1",
		"resourceType": "Document",
		"request":      map[string]any{"url": "http://127.0.0.1/secret", "method": "GET"},
	})
	b.handleRequestPaused("s1", raw)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(calls)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 1 || calls[0] != "Fetch.failRequest" {
		t.Fatalf("expected Fetch.failRequest when queue saturated, got %v", calls)
	}
}

func TestInitializeChildSessionEnablesFetchBeforeResume(t *testing.T) {
	var mu sync.Mutex
	var order []string
	conn := newMockCDPConn(t, func(method string) {
		mu.Lock()
		order = append(order, method)
		mu.Unlock()
	})
	b := &Browser{
		conn:      conn,
		urlPolicy: func(raw string) error { return nil },
	}
	b.initializeChildSession("child-1", "iframe", true)

	mu.Lock()
	defer mu.Unlock()
	fetchIdx, resumeIdx := -1, -1
	for i, m := range order {
		if m == "Fetch.enable" {
			fetchIdx = i
		}
		if m == "Runtime.runIfWaitingForDebugger" {
			resumeIdx = i
		}
	}
	if fetchIdx == -1 || resumeIdx == -1 || fetchIdx > resumeIdx {
		t.Fatalf("expected Fetch.enable before Runtime.runIfWaitingForDebugger, got %v", order)
	}
}

func TestOOPIFAndWorkerRespectURLPolicyAndRoute(t *testing.T) {
	blockedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("blocked-secret"))
	}))
	defer blockedSrv.Close()

	mockedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("original"))
	}))
	defer mockedSrv.Close()

	// Use a different site (localhost vs 127.0.0.1) so the iframe is a true
	// out-of-process iframe (separate renderer + child CDP session).
	blockedURL := strings.Replace(blockedSrv.URL, "127.0.0.1", "localhost", 1)

	mainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<iframe src="` + blockedURL + `/frame"></iframe>
<div id="wout"></div>
<script>
  const blob = new Blob([
    'fetch(' + JSON.stringify(` + "`" + mockedSrv.URL + `/api` + "`" + `) + ').then(r=>r.text()).then(t=>postMessage(t)).catch(e=>postMessage("err"))'
  ], {type: 'application/javascript'});
  const w = new Worker(URL.createObjectURL(blob));
  w.onmessage = (e) => { document.getElementById('wout').textContent = e.data; };
</script></body></html>`))
	}))
	defer mainSrv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithURLPolicy(func(raw string) error {
		if strings.HasPrefix(raw, blockedURL) {
			return ErrPageClosed
		}
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	if err := b.Route(ctx, mockedSrv.URL+"/*", RouteResponse{
		Action:  "fulfill",
		Status:  200,
		Headers: map[string]string{"Access-Control-Allow-Origin": "*"},
		Body:    "mocked-worker",
	}); err != nil {
		t.Fatal(err)
	}
	p, err := b.Page(ctx, mainSrv.URL)
	if err == nil || !strings.Contains(err.Error(), blockedURL) {
		t.Fatalf("expected OOPIF URLPolicy error attributed to page, got p=%v err=%v", p, err)
	}
	// Now verify Worker fetch route fulfillment on a clean page
	workerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div id="wout"></div>
<script>
  const blob = new Blob([
    'fetch(' + JSON.stringify(` + "`" + mockedSrv.URL + `/api` + "`" + `) + ').then(r=>r.text()).then(t=>postMessage(t)).catch(e=>postMessage("err"))'
  ], {type: 'application/javascript'});
  const w = new Worker(URL.createObjectURL(blob));
  w.onmessage = (e) => { document.getElementById('wout').textContent = e.data; };
</script></body></html>`))
	}))
	defer workerSrv.Close()
	p2, err := b.Page(ctx, workerSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := p2.Wait(ctx, WaitOptions{Selector: "#wout", Text: "mocked-worker", Timeout: 5 * time.Second}); err != nil {
		v, _ := p2.Eval(ctx, `() => document.getElementById('wout').textContent`)
		t.Fatalf("worker route not fulfilled (wout=%q): %v", v.String(), err)
	}
}
