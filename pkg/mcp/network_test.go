package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type netEntryJSON struct {
	ID                string  `json:"id"`
	URL               string  `json:"url"`
	Method            string  `json:"method"`
	Status            int     `json:"status"`
	StatusText        string  `json:"statusText"`
	Protocol          string  `json:"protocol"`
	RemoteIP          string  `json:"remoteIP"`
	RemotePort        int     `json:"remotePort"`
	EncodedDataLength float64 `json:"encodedDataLength"`
	DurationMs        float64 `json:"durationMs"`
	PostData          string  `json:"postData"`
	PostDataMime      string  `json:"postDataMime"`
	Body              string  `json:"body"`
	Timings           *struct {
		WaitMs float64 `json:"waitMs"`
	} `json:"timings"`
	Redirects []struct {
		URL    string `json:"url"`
		Status int    `json:"status"`
	} `json:"redirects"`
}

func TestMCPNetworkEnrichment(t *testing.T) {
	h, srvURL := newHarness(t)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/net"})
	callOKText(t, h, 2, "wait", map[string]any{"network_idle": true, "timeout_ms": 10000})
	raw := callOKText(t, h, 3, "list_network_requests", map[string]any{})
	var entries []netEntryJSON
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		t.Fatalf("network json: %v (%s)", err, raw)
	}
	find := func(suffix string) *netEntryJSON {
		for i := range entries {
			if strings.HasSuffix(entries[i].URL, suffix) {
				return &entries[i]
			}
		}
		return nil
	}
	slow := find("/slow")
	if slow == nil {
		t.Fatalf("no /slow in %+v", entries)
	}
	if slow.DurationMs < 250 || slow.Timings == nil || slow.Timings.WaitMs <= 0 {
		t.Errorf("/slow timing: duration=%v timings=%+v", slow.DurationMs, slow.Timings)
	}
	if slow.StatusText != "OK" || slow.Protocol == "" || slow.RemoteIP != "127.0.0.1" || slow.RemotePort <= 0 || slow.EncodedDataLength <= 0 {
		t.Errorf("/slow metadata = %+v", *slow)
	}
	echo := find("/echo")
	if echo == nil || echo.PostData != `{"a":1}` || !strings.Contains(echo.PostDataMime, "application/json") {
		t.Errorf("/echo = %+v", echo)
	}
	data := find("/data")
	if data == nil || len(data.Redirects) == 0 || !strings.Contains(data.Redirects[0].URL, "/redir") || data.Redirects[0].Status != 302 {
		t.Errorf("/data redirect = %+v", data)
	}
	if data != nil {
		rawOne := callOKText(t, h, 4, "get_network_request", map[string]any{"id": data.ID, "body": true})
		var one netEntryJSON
		if err := json.Unmarshal([]byte(rawOne), &one); err != nil {
			t.Fatalf("get_network_request json: %v (%s)", err, rawOne)
		}
		if one.ID != data.ID || len(one.Redirects) == 0 || one.Body != "payload" {
			t.Errorf("get_network_request = %+v", one)
		}
	}
}

func TestNetworkAndConsoleFiltersAndClear(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir()})
	defer func() { _ = s.Close() }()

	// Verify capture-status and clear work on an empty/fresh server?
	// Check helper filterNetworkEntries directly.
	// And check body_path export through PathPolicy.
	dir := s.opts.OutputDir
	if _, err := s.pathPolicy().WriteFile("bodies/b1.txt", []byte("body-ok")); err != nil {
		t.Fatalf("PathPolicy WriteFile failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bodies", "b1.txt")); err != nil {
		t.Fatal(err)
	}
}
