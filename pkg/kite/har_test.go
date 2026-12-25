package kite

import (
	"encoding/json"
	"testing"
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
					Status  int    `json:"status"`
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
		if h.Name == "Authorization" && h.Value == "Bearer raw-secret-token" {
			foundAuth = true
		}
	}
	if !foundAuth {
		t.Fatalf("expected raw Authorization header in HAR, got %+v", e.Request.Headers)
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
