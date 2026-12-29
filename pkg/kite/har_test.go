package kite

import (
	"context"
	"encoding/base64"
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

func TestExportHARStructureAndRawHeaders(t *testing.T) {
	entries := []NetworkEntry{
		{
			ID:                "req-1",
			Method:            "POST",
			URL:               "https://example.com/api/login?next=%2Fhome",
			Status:            200,
			StatusText:        "OK",
			Protocol:          "h2",
			MimeType:          "application/json",
			WallTime:          1700000000.5,
			DurationMs:        42.5,
			EncodedDataLength: 128,
			RequestHeaders:    map[string]string{"Authorization": "Bearer raw-secret-token", "Content-Type": "application/json"},
			ResponseHeaders:   map[string]string{"Set-Cookie": "sid=abc123; HttpOnly"},
			PostData:          `{"user":"alice"}`,
			PostDataMime:      "application/json",
			Body:              `{"ok":true}`,
			Timings: &ResourceTiming{
				DNSStart: 1, DNSEnd: 3,
				ConnectStart: 3, ConnectEnd: 8,
				SSLStart: 4, SSLEnd: 7,
				SendStart: 8, SendEnd: 9,
				ReceiveHeadersEnd: 25,
				WaitMs:            16,
			},
		},
	}

	raw, err := BuildHAR(entries)
	if err != nil {
		t.Fatalf("BuildHAR failed: %v", err)
	}

	var har struct {
		Log struct {
			Version string `json:"version"`
			Creator struct {
				Name string `json:"name"`
			} `json:"creator"`
			Entries []struct {
				Time    float64 `json:"time"`
				Request struct {
					Method  string `json:"method"`
					URL     string `json:"url"`
					Headers []struct {
						Name  string `json:"name"`
						Value string `json:"value"`
					} `json:"headers"`
					QueryString []struct {
						Name  string `json:"name"`
						Value string `json:"value"`
					} `json:"queryString"`
					PostData *struct {
						MimeType string `json:"mimeType"`
						Text     string `json:"text"`
					} `json:"postData"`
				} `json:"request"`
				Response struct {
					Status  int `json:"status"`
					Content struct {
						Text string `json:"text"`
					} `json:"content"`
				} `json:"response"`
			} `json:"entries"`
		} `json:"log"`
	}
	if err := json.Unmarshal(raw, &har); err != nil {
		t.Fatalf("unmarshal HAR: %v", err)
	}
	if har.Log.Version != "1.2" {
		t.Fatalf("HAR version = %q, want 1.2", har.Log.Version)
	}
	if har.Log.Creator.Name != "Kite" || len(har.Log.Entries) != 1 {
		t.Fatalf("unexpected HAR log: %+v", har.Log)
	}
	e := har.Log.Entries[0]
	if e.Request.Method != "POST" || e.Response.Status != 200 || e.Response.Content.Text != `{"ok":true}` {
		t.Fatalf("unexpected HAR entry: %+v", e)
	}
	if e.Request.PostData == nil || e.Request.PostData.Text != `{"user":"alice"}` {
		t.Fatalf("missing postData in HAR: %+v", e.Request.PostData)
	}
	if len(e.Request.QueryString) != 1 || e.Request.QueryString[0].Name != "next" {
		t.Fatalf("unexpected queryString: %+v", e.Request.QueryString)
	}
	foundAuth := false
	for _, h := range e.Request.Headers {
		if h.Name == "Authorization" && h.Value == "[redacted]" {
			foundAuth = true
		}
	}
	if !foundAuth {
		t.Fatalf("expected redacted Authorization header in HAR, got %+v", e.Request.Headers)
	}
}

func TestConsoleEnrichmentLevelAndArgs(t *testing.T) {
	raw := json.RawMessage(`{"type":"warning","timestamp":1234.5,"args":[{"value":"hello"},{"value":42}]}`)
	entry := parseConsole(raw)
	if entry.Level != "warn" {
		t.Fatalf("Level = %q, want warn", entry.Level)
	}
	if len(entry.Args) != 2 || entry.Args[0] != "hello" || entry.Args[1] != "42" {
		t.Fatalf("Args = %#v, want [hello 42]", entry.Args)
	}
}

func TestSessionScopedInflightAndClear(t *testing.T) {
	l := NewEventLog()
	l.TrackRequestSession("r1", "s1")
	l.TrackRequestSession("r2", "s1")
	l.TrackRequestSession("r3", "s2")
	if got := l.Inflight(); got != 3 {
		t.Fatalf("total Inflight = %d, want 3", got)
	}
	if got := l.InflightForSession("s1"); got != 2 {
		t.Fatalf("s1 Inflight = %d, want 2", got)
	}
	if got := l.InflightForSession("s2"); got != 1 {
		t.Fatalf("s2 Inflight = %d, want 1", got)
	}
	l.ClearSessionInflight("s1")
	if got := l.InflightForSession("s1"); got != 0 {
		t.Fatalf("s1 Inflight after clear = %d, want 0", got)
	}
	if got := l.Inflight(); got != 1 {
		t.Fatalf("total Inflight after s1 clear = %d, want 1", got)
	}
}

func TestMatchNetworkEntry(t *testing.T) {
	e := NetworkEntry{
		ID:        "1",
		SessionID: "s1",
		Method:    "POST",
		URL:       "https://api.example.com/v1/orders",
		Status:    201,
	}
	if !matchNetworkEntry(e, "s1", NetworkMatchOptions{URLContains: "/v1/orders", Method: "post", Status: 201}) {
		t.Fatal("expected network entry to match")
	}
	if matchNetworkEntry(e, "s2", NetworkMatchOptions{URLContains: "/v1/orders"}) {
		t.Fatal("expected session mismatch")
	}
	if matchNetworkEntry(e, "s1", NetworkMatchOptions{URLContains: "/v1/orders", Status: 500}) {
		t.Fatal("expected status mismatch")
	}
}

func TestBuildHARPreservesBinaryAndRedactsValidUTF8Text(t *testing.T) {
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0xff, 't', 'o', 'k', 'e', 'n', '=', 'x'}
	b64PNG := base64.StdEncoding.EncodeToString(png)
	pdf := []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n1 0 obj token=supersecret")
	b64PDF := base64.StdEncoding.EncodeToString(pdf)
	jsonSecret := []byte(`{"token":"supersecret"}`)
	b64JSON := base64.StdEncoding.EncodeToString(jsonSecret)

	entries := []NetworkEntry{
		{
			ID:         "img",
			Method:     "GET",
			URL:        "https://example.com/img.png",
			Status:     200,
			MimeType:   "image/png",
			BodyBase64: true,
			Body:       b64PNG,
		},
		{
			ID:         "pdf",
			Method:     "GET",
			URL:        "https://example.com/doc.pdf",
			Status:     200,
			MimeType:   "application/pdf",
			BodyBase64: true,
			Body:       b64PDF,
		},
		{
			ID:         "octet",
			Method:     "GET",
			URL:        "https://example.com/data",
			Status:     200,
			MimeType:   "application/octet-stream",
			BodyBase64: true,
			Body:       b64JSON,
		},
		{
			ID:       "txt",
			Method:   "GET",
			URL:      "https://example.com/t?token=supersecret",
			Status:   200,
			MimeType: "text/plain",
			Body:     `{"token":"supersecret"}`,
		},
	}
	raw, err := BuildHAR(entries)
	if err != nil {
		t.Fatalf("BuildHAR: %v", err)
	}
	if strings.Contains(string(raw), "supersecret") {
		t.Fatalf("HAR leaked secret: %s", raw)
	}
	var har struct {
		Log struct {
			Entries []struct {
				Response struct {
					Content struct {
						Text     string `json:"text"`
						Encoding string `json:"encoding"`
					} `json:"content"`
				} `json:"response"`
			} `json:"entries"`
		} `json:"log"`
	}
	if err := json.Unmarshal(raw, &har); err != nil {
		t.Fatalf("unmarshal HAR: %v", err)
	}
	if len(har.Log.Entries) != 4 {
		t.Fatalf("entries = %d, want 4", len(har.Log.Entries))
	}
	// Binary PNG and PDF payloads preserved byte-for-byte.
	if har.Log.Entries[0].Response.Content.Text != b64PNG || har.Log.Entries[0].Response.Content.Encoding != "base64" {
		t.Fatalf("binary PNG body changed: %+v", har.Log.Entries[0].Response.Content)
	}
	if har.Log.Entries[1].Response.Content.Text != b64PDF || har.Log.Entries[1].Response.Content.Encoding != "base64" {
		t.Fatalf("binary PDF body changed: %+v", har.Log.Entries[1].Response.Content)
	}
	// Valid UTF-8 payload under octet-stream MIME is redacted.
	decoded, err := base64.StdEncoding.DecodeString(har.Log.Entries[2].Response.Content.Text)
	if err != nil {
		t.Fatalf("octet-stream body no longer valid base64: %v", err)
	}
	if strings.Contains(string(decoded), "supersecret") || !strings.Contains(string(decoded), "[redacted]") {
		t.Fatalf("octet-stream UTF-8 body not redacted: %s", decoded)
	}
	// Text body redacted.
	if strings.Contains(har.Log.Entries[3].Response.Content.Text, "supersecret") || !strings.Contains(har.Log.Entries[3].Response.Content.Text, "[redacted]") {
		t.Fatalf("text body not redacted: %s", har.Log.Entries[3].Response.Content.Text)
	}
}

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
