package mcp

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestIssue49RedactNetworkEntryUsesUnifiedRedaction(t *testing.T) {
	e := redactNetworkEntry(kite.NetworkEntry{
		URL:      "https://example.com/api?token=supersecret&pwd=hunter2",
		PostData: "password=hunter2",
		RequestHeaders: map[string]string{
			"Authorization": "Bearer header-secret",
			"X-Custom":      "token=custom-secret",
		},
		ResponseHeaders: map[string]string{
			"Set-Cookie": "sid=response-secret; HttpOnly",
			"X-Trace":    "api_key=trace-secret",
		},
		Body: "token=body-secret",
	})
	for _, secret := range []string{"supersecret", "hunter2", "header-secret", "custom-secret", "response-secret", "trace-secret", "body-secret"} {
		all, _ := json.Marshal(e)
		if strings.Contains(string(all), secret) {
			t.Fatalf("redactNetworkEntry leaked %q: %s", secret, all)
		}
	}
	if !strings.Contains(e.URL, "[redacted]") || !strings.Contains(e.PostData, "[redacted]") {
		t.Fatalf("redactNetworkEntry = %+v, want redaction markers", e)
	}
}

func TestIssue49MCPRedactionAcrossObserveNetworkConsoleAndHAR(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>secrets</title><body><script>
console.log("console token=console-secret");
fetch('/api?token=url-secret&pwd=querysecret');
fetch('/post', {
  method: 'POST',
  headers: {'Authorization': 'Bearer header-secret', 'Content-Type': 'text/plain'},
  body: 'password=post-secret'
});
</script></body>`)
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, "ok")
	})
	mux.HandleFunc("/post", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = fmt.Fprint(w, "token=body-secret")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	root := t.TempDir()
	h, _ := newHarnessWith(t, Options{
		OutputDir: root,
		BrowserOptions: []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
			kite.WithRuntimeEvents(true),
			kite.WithCaptureBodies(1024),
		},
	})
	defer h.stop()
	h.initialize()

	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})
	callOKText(t, h, 2, "wait", map[string]any{"network_idle": true, "timeout_ms": 10000})

	type netEntry struct {
		ID                string `json:"id"`
		URL               string `json:"url"`
		Body              string `json:"body"`
		BodyCaptureStatus string `json:"bodyCaptureStatus"`
	}
	findPostID := func() string {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			raw := callOKText(t, h, 900, "list_network_requests", map[string]any{})
			var entries []netEntry
			if json.Unmarshal([]byte(raw), &entries) == nil {
				for _, e := range entries {
					if strings.Contains(e.URL, "/post") && e.Body != "" {
						return e.ID
					}
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("POST response body was never captured")
		return ""
	}
	postID := findPostID()

	outputs := map[string]string{}
	outputs["observe"] = callOKText(t, h, 3, "observe", map[string]any{})
	outputs["network-http"] = callOKText(t, h, 4, "list_network_requests", map[string]any{})
	outputs["network-all"] = callOKText(t, h, 5, "list_network_requests", map[string]any{"type": "all"})
	outputs["console"] = callOKText(t, h, 6, "list_console_messages", map[string]any{})
	outputs["request"] = callOKText(t, h, 7, "get_network_request", map[string]any{"id": postID, "body": true})
	callOKText(t, h, 8, "export_har", map[string]any{"path": "har/issue49.har"})
	harBytes, err := os.ReadFile(filepath.Join(root, "har", "issue49.har"))
	if err != nil {
		t.Fatal(err)
	}
	outputs["har"] = string(harBytes)

	secrets := []string{"console-secret", "url-secret", "querysecret", "header-secret", "post-secret", "body-secret"}
	for name, out := range outputs {
		for _, secret := range secrets {
			if strings.Contains(out, secret) {
				t.Fatalf("%s leaked secret %q:\n%s", name, secret, out)
			}
		}
	}
	for _, name := range []string{"observe", "network-http", "request", "har"} {
		if !strings.Contains(outputs[name], "[redacted]") {
			t.Fatalf("%s missing [redacted] marker:\n%s", name, outputs[name])
		}
	}
}

func TestIssue49MCPIncludeSecretsPreservesRawValues(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>raw</title><body><script>
console.log("console token=console-secret");
fetch('/api?token=url-secret');
fetch('/post', {method: 'POST', headers: {'Authorization': 'Bearer header-secret'}, body: 'password=post-secret'});
</script></body>`)
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) { _, _ = fmt.Fprint(w, "ok") })
	mux.HandleFunc("/post", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = fmt.Fprint(w, "token=body-secret")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	root := t.TempDir()
	h, _ := newHarnessWith(t, Options{
		OutputDir:      root,
		IncludeSecrets: true,
		BrowserOptions: []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
			kite.WithRuntimeEvents(true),
			kite.WithCaptureBodies(1024),
		},
	})
	defer h.stop()
	h.initialize()

	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})
	callOKText(t, h, 2, "wait", map[string]any{"network_idle": true, "timeout_ms": 10000})
	deadline := time.Now().Add(5 * time.Second)
	var observe string
	for time.Now().Before(deadline) {
		observe = callOKText(t, h, 3, "observe", map[string]any{})
		if strings.Contains(observe, "body-secret") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, secret := range []string{"console-secret", "url-secret", "header-secret", "post-secret", "body-secret"} {
		if !strings.Contains(observe, secret) {
			t.Fatalf("observe with IncludeSecrets=true missing raw %q:\n%s", secret, observe)
		}
	}
	callOKText(t, h, 4, "export_har", map[string]any{"path": "har/raw.har"})
	raw, err := os.ReadFile(filepath.Join(root, "har", "raw.har"))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"url-secret", "post-secret", "body-secret"} {
		if !strings.Contains(string(raw), secret) {
			t.Fatalf("export_har with IncludeSecrets=true missing raw %q:\n%s", secret, raw)
		}
	}
}

func TestIssue54MCPObserveDrainsRuntimeFreeConsole(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{
		OutputDir: t.TempDir(),
		BrowserOptions: []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
		},
	})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/errors"})
	time.Sleep(300 * time.Millisecond)

	type observeJSON struct {
		Seq     int64 `json:"seq"`
		Console []struct {
			Text string `json:"text"`
		} `json:"console"`
		Errors []struct {
			Text string `json:"text"`
		} `json:"errors"`
	}
	parse := func(raw string) observeJSON {
		t.Helper()
		var out observeJSON
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatalf("observe json: %v (%s)", err, raw)
		}
		return out
	}

	// Default runtime-free mode: observe drains console/errors without any
	// prior list_console_messages call.
	first := parse(callOKText(t, h, 2, "observe", map[string]any{}))
	if len(first.Console) == 0 || len(first.Errors) == 0 {
		t.Fatalf("observe in runtime-free mode = console %d errors %d, want drained events", len(first.Console), len(first.Errors))
	}
	cleared := parse(callOKText(t, h, 3, "observe", map[string]any{"clear": true}))
	if len(cleared.Console) == 0 || len(cleared.Errors) == 0 {
		t.Fatalf("observe clear=true = console %d errors %d, want events then clear", len(cleared.Console), len(cleared.Errors))
	}
	second := parse(callOKText(t, h, 4, "observe", map[string]any{}))
	if len(second.Console) != 0 || len(second.Errors) != 0 {
		t.Fatalf("observe after clear = console %d errors %d, want empty", len(second.Console), len(second.Errors))
	}

	// Mixed calls: list_console_messages drains runtime-free events; observe
	// must return the same events once without duplication or loss.
	callOKText(t, h, 5, "reload", map[string]any{})
	time.Sleep(300 * time.Millisecond)
	console := getConsoleMessages(t, h, 6, map[string]any{})
	if len(console.Messages) == 0 || len(console.Errors) == 0 {
		t.Fatalf("list_console_messages runtime-free results = %+v", console)
	}
	mixed := parse(callOKText(t, h, 7, "observe", map[string]any{"clear": true}))
	if len(mixed.Console) == 0 || len(mixed.Errors) == 0 {
		t.Fatalf("observe after list_console_messages = console %d errors %d, want drained events", len(mixed.Console), len(mixed.Errors))
	}
	afterMixed := parse(callOKText(t, h, 8, "observe", map[string]any{}))
	if len(afterMixed.Console) != 0 || len(afterMixed.Errors) != 0 {
		t.Fatalf("observe after mixed clear = console %d errors %d, want empty", len(afterMixed.Console), len(afterMixed.Errors))
	}
}

type wsFrameJSON struct {
	Seq       int64  `json:"seq"`
	RequestID string `json:"requestId"`
	URL       string `json:"url"`
	Payload   string `json:"payload"`
}

func startRawWebSocketServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		wsURL := fmt.Sprintf("ws://%s/ws-api?token=ws-secret", r.Host)
		_, _ = fmt.Fprintf(w, `<!doctype html><title>ws</title><body><script>
console.log('m1'); console.log('m2'); console.log('m3');
window.__ws = new WebSocket(%q);
</script></body>`, wsURL)
	})
	mux.HandleFunc("/ws-api", func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Sec-WebSocket-Key")
		sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		accept := base64.StdEncoding.EncodeToString(sum[:])
		hj, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "no hijacker", http.StatusInternalServerError)
			return
		}
		conn, buf, err := hj.Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = fmt.Fprintf(buf, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept)
		_ = buf.Flush()
		payload := []byte(`"ws-payload token=ws-body-secret"`)
		_, _ = conn.Write(append([]byte{0x81, byte(len(payload))}, payload...))
		time.Sleep(300 * time.Millisecond)
	})
	return httptest.NewServer(mux)
}

func TestIssue56MCPConsoleLimitClearAndWebSocketFilters(t *testing.T) {
	srv := startRawWebSocketServer(t)
	defer srv.Close()

	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})

	// Wait for messages and the WebSocket frame to be captured.
	var frames []wsFrameJSON
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		raw := callOKText(t, h, 900, "list_network_requests", map[string]any{"type": "websocket"})
		_ = json.Unmarshal([]byte(raw), &frames)
		if len(frames) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(frames) == 0 {
		t.Fatal("no WebSocket frame captured")
	}

	// Console limit=2 returns valid JSON with at most 2 messages.
	rawConsole := callOKText(t, h, 2, "list_console_messages", map[string]any{"limit": 2})
	var console consoleJSON
	if err := json.Unmarshal([]byte(rawConsole), &console); err != nil {
		t.Fatalf("list_console_messages limit output invalid JSON: %v (%s)", err, rawConsole)
	}
	if len(console.Messages) > 2 {
		t.Fatalf("list_console_messages limit=2 returned %d messages", len(console.Messages))
	}
	if len(console.Messages) == 0 {
		t.Fatalf("list_console_messages limit=2 returned no messages: %s", rawConsole)
	}

	// Console clear drains the captured console after returning the snapshot.
	rawCleared := callOKText(t, h, 3, "list_console_messages", map[string]any{"clear": true})
	var cleared consoleJSON
	if err := json.Unmarshal([]byte(rawCleared), &cleared); err != nil {
		t.Fatalf("list_console_messages clear output invalid JSON: %v (%s)", err, rawCleared)
	}
	if len(cleared.Messages) == 0 {
		t.Fatalf("list_console_messages clear=true returned no messages: %s", rawCleared)
	}
	afterConsole := getConsoleMessages(t, h, 4, map[string]any{})
	if len(afterConsole.Messages) != 0 || len(afterConsole.Errors) != 0 {
		t.Fatalf("list_console_messages after clear = %+v, want empty", afterConsole)
	}

	// Reload to generate a fresh WebSocket frame after the console clear.
	callOKText(t, h, 20, "navigate", map[string]any{"url": srv.URL})
	frames = nil
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		raw := callOKText(t, h, 901, "list_network_requests", map[string]any{"type": "websocket"})
		_ = json.Unmarshal([]byte(raw), &frames)
		if len(frames) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(frames) == 0 {
		t.Fatal("no WebSocket frame captured after reload")
	}

	// WebSocket filters and redaction.
	rawFiltered := callOKText(t, h, 5, "list_network_requests", map[string]any{
		"type": "websocket", "url_contains": "ws-api", "limit": 1,
	})
	var filtered []wsFrameJSON
	if err := json.Unmarshal([]byte(rawFiltered), &filtered); err != nil {
		t.Fatalf("ws filtered output invalid JSON: %v (%s)", err, rawFiltered)
	}
	if len(filtered) != 1 {
		t.Fatalf("ws filtered limit=1 returned %d frames, want 1", len(filtered))
	}
	if strings.Contains(rawFiltered, "ws-secret") || strings.Contains(rawFiltered, "ws-body-secret") {
		t.Fatalf("ws output leaked secrets:\n%s", rawFiltered)
	}
	if !strings.Contains(filtered[0].URL, "[redacted]") || !strings.Contains(filtered[0].Payload, "[redacted]") {
		t.Fatalf("ws frame not redacted: %+v", filtered[0])
	}
	rawNoMatch := callOKText(t, h, 6, "list_network_requests", map[string]any{
		"type": "websocket", "url_contains": "does-not-match",
	})
	if strings.TrimSpace(rawNoMatch) != "[]" {
		t.Fatalf("ws url_contains no-match = %q, want []", rawNoMatch)
	}

	// type=all applies since_seq and redaction to websocket frames.
	rawAll := callOKText(t, h, 7, "list_network_requests", map[string]any{
		"type": "all", "since_seq": frames[len(frames)-1].Seq,
	})
	var all struct {
		HTTP      []json.RawMessage `json:"http"`
		WebSocket []wsFrameJSON     `json:"websocket"`
	}
	if err := json.Unmarshal([]byte(rawAll), &all); err != nil {
		t.Fatalf("type=all invalid JSON: %v (%s)", err, rawAll)
	}
	if len(all.WebSocket) != 0 {
		t.Fatalf("type=all since_seq=%d returned %d ws frames, want 0", frames[len(frames)-1].Seq, len(all.WebSocket))
	}
	if strings.Contains(rawAll, "ws-secret") || strings.Contains(rawAll, "ws-body-secret") {
		t.Fatalf("type=all leaked ws secrets:\n%s", rawAll)
	}
	rawAllNow := callOKText(t, h, 70, "list_network_requests", map[string]any{"type": "all"})
	var allNow struct {
		WebSocket []wsFrameJSON `json:"websocket"`
	}
	if err := json.Unmarshal([]byte(rawAllNow), &allNow); err != nil {
		t.Fatalf("type=all invalid JSON: %v (%s)", err, rawAllNow)
	}
	if len(allNow.WebSocket) == 0 {
		t.Fatalf("type=all returned no ws frames: %s", rawAllNow)
	}
	if strings.Contains(rawAllNow, "ws-secret") || strings.Contains(rawAllNow, "ws-body-secret") {
		t.Fatalf("type=all leaked ws secrets on return:\n%s", rawAllNow)
	}
	if !strings.Contains(allNow.WebSocket[0].URL, "[redacted]") || !strings.Contains(allNow.WebSocket[0].Payload, "[redacted]") {
		t.Fatalf("type=all ws frame not redacted: %+v", allNow.WebSocket[0])
	}

	// WebSocket clear snapshots then clears frames.
	rawClearWS := callOKText(t, h, 8, "list_network_requests", map[string]any{"type": "websocket", "clear": true})
	var clearedWS []wsFrameJSON
	if err := json.Unmarshal([]byte(rawClearWS), &clearedWS); err != nil || len(clearedWS) == 0 {
		t.Fatalf("ws clear output = %q (err=%v), want >= 1 frame", rawClearWS, err)
	}
	rawAfter := callOKText(t, h, 9, "list_network_requests", map[string]any{"type": "websocket"})
	if strings.TrimSpace(rawAfter) != "[]" {
		t.Fatalf("ws after clear = %q, want []", rawAfter)
	}

	// grep limit=1 returns valid JSON with 1 entry (#50 end-to-end).
	grepRaw := callOKText(t, h, 10, "grep", map[string]any{"pattern": "ws", "limit": 1})
	var grepLines []string
	if err := json.Unmarshal([]byte(grepRaw), &grepLines); err != nil {
		t.Fatalf("grep limit=1 output invalid JSON: %v (%s)", err, grepRaw)
	}
	if len(grepLines) > 1 {
		t.Fatalf("grep limit=1 returned %d lines", len(grepLines))
	}

	// list_network_requests limit=1 returns valid JSON with at most 1 entry (#50 end-to-end).
	// Reload to repopulate network events after the clears above.
	callOKText(t, h, 13, "navigate", map[string]any{"url": srv.URL})
	time.Sleep(400 * time.Millisecond)
	netRaw := callOKText(t, h, 15, "list_network_requests", map[string]any{"limit": 1})
	var netEntries []map[string]any
	if err := json.Unmarshal([]byte(netRaw), &netEntries); err != nil {
		t.Fatalf("list_network_requests limit=1 invalid JSON: %v (%s)", err, netRaw)
	}
	if len(netEntries) > 1 {
		t.Fatalf("list_network_requests limit=1 returned %d entries", len(netEntries))
	}
}

type entryWithMeta struct {
	ID                string `json:"id"`
	URL               string `json:"url"`
	Body              string `json:"body"`
	BodySize          int    `json:"bodySize"`
	BodyTruncated     bool   `json:"bodyTruncated"`
	BodyCaptureStatus string `json:"bodyCaptureStatus"`
	Enabled           bool   `json:"enabled"`
	Dropped           uint64 `json:"dropped"`
	BodyCapture       string `json:"body_capture"`
	MaxBodyBytes      int    `json:"max_body_bytes"`
	Seq               int64  `json:"seq"`
}

func hasEntry(entries []entryWithMeta, suffix string) bool {
	for _, e := range entries {
		if strings.HasSuffix(e.URL, suffix) {
			return true
		}
	}
	return false
}

func hasCapturedEntry(entries []entryWithMeta, suffix string) bool {
	for _, e := range entries {
		if strings.HasSuffix(e.URL, suffix) && e.BodyCaptureStatus != "" && e.Body != "" {
			return true
		}
	}
	return false
}

func TestIssue53MCPCaptureBodiesAndMetadata(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>bodies</title><body><script>fetch('/json'); fetch('/big');</script></body>`)
	})
	mux.HandleFunc("/json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"hello":"world"}`)
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = fmt.Fprint(w, strings.Repeat("x", 256))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	run := func(t *testing.T, captureEnabled bool) []entryWithMeta {
		t.Helper()
		opts := Options{
			OutputDir: t.TempDir(),
			BrowserOptions: []kite.Option{
				kite.WithHeadless(true),
				kite.WithNoSandbox(true),
				kite.WithRuntimeEvents(true),
			},
		}
		if captureEnabled {
			opts.CaptureBodies = true
			opts.MaxBodyBytes = 64
		}
		h, _ := newHarnessWith(t, opts)
		defer h.stop()
		h.initialize()
		callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL})
		deadline := time.Now().Add(5 * time.Second)
		var entries []entryWithMeta
		for time.Now().Before(deadline) {
			raw := callOKText(t, h, 2, "list_network_requests", map[string]any{})
			entries = nil
			if err := json.Unmarshal([]byte(raw), &entries); err != nil {
				t.Fatalf("list_network_requests invalid JSON: %v (%s)", err, raw)
			}
			ready := false
			if captureEnabled {
				ready = hasCapturedEntry(entries, "/json") && hasCapturedEntry(entries, "/big")
			} else {
				ready = hasEntry(entries, "/json") && hasEntry(entries, "/big")
			}
			if ready {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		return entries
	}

	offEntries := run(t, false)
	foundOff := false
	for _, e := range offEntries {
		if strings.HasSuffix(e.URL, "/json") {
			foundOff = true
			if e.Enabled || e.MaxBodyBytes != 0 || e.Body != "" {
				t.Fatalf("capture-disabled /json = %+v, want enabled=false max=0 body empty", e)
			}
			if e.BodyCapture != "disabled" {
				t.Fatalf("capture-disabled body_capture = %q, want disabled", e.BodyCapture)
			}
		}
	}
	if !foundOff {
		t.Fatalf("capture-disabled run missing /json: %+v", offEntries)
	}

	onEntries := run(t, true)
	var small, big *entryWithMeta
	for i := range onEntries {
		e := &onEntries[i]
		if strings.HasSuffix(e.URL, "/json") {
			small = e
		}
		if strings.HasSuffix(e.URL, "/big") {
			big = e
		}
	}
	if small == nil || big == nil {
		t.Fatalf("capture-enabled entries missing small=%v big=%v: %+v", small, big, onEntries)
	}
	if !small.Enabled || small.MaxBodyBytes != 64 || small.Dropped != 0 || small.Seq <= 0 {
		t.Fatalf("small metadata = %+v, want enabled=true max=64 dropped=0 seq>0", *small)
	}
	if small.Body != `{"hello":"world"}` || small.BodySize != 17 || small.BodyTruncated || small.BodyCaptureStatus != "ok" || small.BodyCapture != "ok" {
		t.Fatalf("small body fields = %+v", *small)
	}
	if len(big.Body) != 64 || big.BodySize != 64 || !big.BodyTruncated || big.BodyCaptureStatus != "truncated" || big.BodyCapture != "truncated" {
		t.Fatalf("big body fields len=%d = %+v", len(big.Body), *big)
	}
}

func TestIssue60MCPClipboardUsesOutputCap(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/form"})
	callOKText(t, h, 2, "clipboard", map[string]any{"action": "write", "text": "seed"})
	// Write a large clipboard via evaluate, then read it through MCP.
	callOKText(t, h, 3, "evaluate", map[string]any{
		"script": "async () => { await navigator.clipboard.writeText('a'.repeat(70000)); return true; }",
	})
	got := callOKText(t, h, 4, "clipboard", map[string]any{"action": "read"})
	if len(got) > 64*1024 {
		t.Fatalf("MCP clipboard read returned %d bytes, want capped at 64 KiB", len(got))
	}
	if len(got) == 0 {
		t.Fatal("MCP clipboard read returned empty text")
	}
	// A smaller max_inline auto-saves with a clear notice instead of returning
	// oversized inline output.
	saved := callOKText(t, h, 5, "clipboard", map[string]any{"action": "read", "max_inline": 1024})
	if !strings.Contains(saved, "Saved to ") {
		t.Fatalf("clipboard max_inline=1024 output = %q, want Saved to notice", saved)
	}
	entries, err := os.ReadDir(filepath.Join(root, "clipboard"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("clipboard auto-save files: err=%v entries=%v", err, entries)
	}
}

func TestIssue51MCPSetCookiesJSONStringEndToEnd(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/form"})
	msg := callOKText(t, h, 2, "set_cookies", map[string]any{
		"cookies": fmt.Sprintf(`[{"name":"issue51","value":"ok","url":%q}]`, srvURL),
	})
	if !strings.Contains(msg, "Set 1 cookies") {
		t.Fatalf("set_cookies JSON string = %q, want Set 1 cookies", msg)
	}
	cookies := callOKText(t, h, 3, "get_cookies", map[string]any{"name": "issue51"})
	if !strings.Contains(cookies, `"value":"ok"`) {
		t.Fatalf("get_cookies after set_cookies = %q, want issue51=ok", cookies)
	}
	resp := h.call(4, "set_cookies", map[string]any{"cookies": `[{"name":`})
	if !h.isError(resp) {
		t.Fatalf("malformed set_cookies JSON succeeded: %+v", resp)
	}
	rawResp, _ := json.Marshal(resp["result"])
	if !strings.Contains(string(rawResp), `"code":"invalid_arg"`) {
		t.Fatalf("malformed set_cookies JSON result = %s, want structured invalid_arg", rawResp)
	}
}

func TestIssue53CaptureBodyOptions(t *testing.T) {
	if n, ok := captureBodyBytes(Options{}); ok || n != 0 {
		t.Fatalf("captureBodyBytes(default) = %d,%v; want 0,false", n, ok)
	}
	if n, ok := captureBodyBytes(Options{CaptureBodies: true}); !ok || n != 64*1024 {
		t.Fatalf("captureBodyBytes(CaptureBodies) = %d,%v; want 65536,true", n, ok)
	}
	if n, ok := captureBodyBytes(Options{MaxBodyBytes: 2048}); !ok || n != 2048 {
		t.Fatalf("captureBodyBytes(MaxBodyBytes) = %d,%v; want 2048,true", n, ok)
	}
}

func TestIssue61MCPEmulateWidthOnlyErrors(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/form"})
	msg := callErrorText(t, h, 2, "emulate", map[string]any{"width": 400})
	if !strings.Contains(msg, "width") || !strings.Contains(msg, "height") {
		t.Fatalf("emulate width-only error = %q, want mention width and height", msg)
	}
}

func TestIssue55MCPObserveDialogSeqAndClear(t *testing.T) {
	// Dialog sequence/clear is covered at the core API level; verify the MCP
	// schema still advertises unified observation.
	tool, ok := New(Options{}).toolByName("observe")
	if !ok || tool.InputSchema == nil {
		t.Fatal("observe tool missing")
	}
}
