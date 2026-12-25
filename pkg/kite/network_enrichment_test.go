package kite

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestParseRequestWillBeSent(t *testing.T) {
	raw := json.RawMessage(`{"requestId":"R1","type":"XHR","timestamp":1700000000.5,"wallTime":1700000000.9,"frameId":"F1","loaderId":"L1","request":{"method":"POST","url":"http://example.test/echo","headers":{"Content-Type":"application/json"},"postData":"{\"a\":1}"}}`)
	got := parseRequestWillBeSent(raw)
	if got.ID != "R1" || got.Method != "POST" || got.URL != "http://example.test/echo" {
		t.Fatalf("basic = %+v", got)
	}
	if got.PostData != `{"a":1}` || got.PostDataMime != "application/json" {
		t.Fatalf("post = %q mime=%q", got.PostData, got.PostDataMime)
	}
	if got.StartedAt != 1700000000.5 || got.WallTime != 1700000000.9 {
		t.Fatalf("times = %v %v", got.StartedAt, got.WallTime)
	}
	if got.FrameID != "F1" || got.LoaderID != "L1" {
		t.Fatalf("frame/loader = %q %q", got.FrameID, got.LoaderID)
	}
}

func TestParseResponseReceived(t *testing.T) {
	raw := json.RawMessage(`{"requestId":"R1","type":"XHR","response":{"status":200,"statusText":"OK","url":"http://example.test/x","mimeType":"text/plain","headers":{"Content-Type":"text/plain"},"protocol":"http/1.1","remoteIPAddress":"127.0.0.1","remotePort":8080,"encodedDataLength":123,"fromDiskCache":false,"timing":{"requestTime":1000.0,"sendEnd":0.25,"receiveHeadersEnd":0.75}}}`)
	got := parseResponseReceived(raw)
	if got.Status != 200 || got.StatusText != "OK" || got.Protocol != "http/1.1" {
		t.Fatalf("response = %+v", got)
	}
	if got.RemoteIP != "127.0.0.1" || got.RemotePort != 8080 || got.EncodedDataLength != 123 || got.FromCache {
		t.Fatalf("network metadata = %+v", got)
	}
	if got.Timings == nil || got.Timings.WaitMs != 0.5 {
		t.Fatalf("timings = %+v", got.Timings)
	}
}

func TestUpsertNetworkEnrichment(t *testing.T) {
	l := NewEventLog()
	l.UpsertRequest(parseRequestWillBeSent(json.RawMessage(`{"requestId":"R1","type":"Fetch","timestamp":1.0,"wallTime":100.0,"frameId":"F1","loaderId":"L1","request":{"method":"GET","url":"http://example.test/redir","headers":{}}}`)))
	l.UpsertRequest(parseRequestWillBeSent(json.RawMessage(`{"requestId":"R1","type":"Fetch","timestamp":1.1,"wallTime":101.0,"frameId":"F1","loaderId":"L1","request":{"method":"GET","url":"http://example.test/data","headers":{}},"redirectResponse":{"url":"http://example.test/redir","status":302,"statusText":"Found"}}`)))
	l.UpsertRequest(parseResponseReceived(json.RawMessage(`{"requestId":"R1","type":"Fetch","response":{"status":200,"statusText":"OK","url":"http://example.test/data","mimeType":"text/plain","headers":{},"protocol":"http/1.1","timing":{"requestTime":1.0,"sendStart":0.01,"sendEnd":0.05,"receiveHeadersEnd":0.5}}}`)))
	l.UpsertRequest(NetworkEntry{ID: "R1", FinishedAt: 1.35, EncodedDataLength: 456})
	e, ok := l.NetworkByID("R1")
	if !ok {
		t.Fatal("R1 missing")
	}
	if e.URL != "http://example.test/data" || e.Status != 200 || e.StatusText != "OK" {
		t.Fatalf("R1 final = %+v", e)
	}
	if len(e.Redirects) != 1 || !strings.HasSuffix(e.Redirects[0].URL, "/redir") || e.Redirects[0].Status != 302 || e.Redirects[0].StatusText != "Found" {
		t.Fatalf("redirects = %+v", e.Redirects)
	}
	if math.Abs(e.DurationMs-350) > 1 || e.FinishedAt != 1.35 {
		t.Fatalf("duration = %v finished = %v", e.DurationMs, e.FinishedAt)
	}
	if e.EncodedDataLength != 456 || e.Timings == nil || e.Timings.WaitMs != 0.45 {
		t.Fatalf("enriched = %+v timings=%+v", e, e.Timings)
	}

	l.UpsertRequest(parseRequestWillBeSent(json.RawMessage(`{"requestId":"R2","type":"Fetch","timestamp":2.0,"request":{"method":"POST","url":"http://example.test/echo","headers":{"content-type":"application/json"},"postData":"{\"a\":1}"}}`)))
	l.UpsertRequest(NetworkEntry{ID: "R2", Body: "response-body", BodyBase64: true})
	e2, _ := l.NetworkByID("R2")
	if e2.PostData != `{"a":1}` || e2.Body != "response-body" || !e2.BodyBase64 {
		t.Fatalf("R2 = %+v", e2)
	}
	if c := l.Console(); len(c) != 0 {
		t.Fatalf("console changed: %+v", c)
	}
}

func TestNetworkEnrichmentE2E(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/net")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.WaitNetworkIdle(ctx, 200*time.Millisecond, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = p
	u, _ := url.Parse(base)
	wantPort := 0
	if u.Port() != "" {
		for _, c := range u.Port() {
			wantPort = wantPort*10 + int(c-'0')
		}
	}
	entries := b.Network()
	find := func(suffix string) *NetworkEntry {
		for i := range entries {
			if strings.HasSuffix(entries[i].URL, suffix) {
				return &entries[i]
			}
		}
		return nil
	}
	slow := find("/slow")
	if slow == nil {
		t.Fatalf("no /slow entry in %+v", entries)
	}
	if slow.Status != 200 || slow.StatusText != "OK" || slow.Protocol == "" {
		t.Errorf("/slow status = %d %q protocol=%q", slow.Status, slow.StatusText, slow.Protocol)
	}
	if slow.RemoteIP != "127.0.0.1" || slow.RemotePort != wantPort || slow.EncodedDataLength <= 0 {
		t.Errorf("/slow remote = %s:%d encoded=%v", slow.RemoteIP, slow.RemotePort, slow.EncodedDataLength)
	}
	if slow.DurationMs < 250 || slow.Timings == nil || slow.Timings.WaitMs <= 0 {
		t.Errorf("/slow durations = %v timings=%+v", slow.DurationMs, slow.Timings)
	}
	if slow.FrameID == "" || slow.StartedAt <= 0 || slow.WallTime <= 1e9 {
		t.Errorf("/slow metadata = %+v", *slow)
	}
	echo := find("/echo")
	if echo == nil || echo.Method != "POST" || echo.PostData != `{"a":1}` || !strings.Contains(echo.PostDataMime, "application/json") || echo.Status != 200 {
		t.Errorf("/echo = %+v", echo)
	}
	data := find("/data")
	if data == nil || data.Status != 200 || len(data.Redirects) < 1 || !strings.HasSuffix(data.Redirects[0].URL, "/redir") || data.Redirects[0].Status != 302 {
		t.Errorf("/data redirect = %+v", data)
	}
	missing := find("/missing")
	if missing == nil || missing.Status != 404 || missing.StatusText != "Not Found" || missing.EncodedDataLength <= 0 {
		t.Errorf("/missing = %+v", missing)
	}
}

func TestNetworkRequestFailure(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Route(ctx, "*blocked*", RouteResponse{Action: "abort"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `async () => {
		try { await fetch('http://127.0.0.1:1/nope'); } catch (e) {}
		try { await fetch('/blocked'); } catch (e) {}
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	if err := b.WaitNetworkIdle(ctx, 150*time.Millisecond, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	entries := b.Network()
	var refused, blocked *NetworkEntry
	for i := range entries {
		e := &entries[i]
		if strings.Contains(e.URL, "127.0.0.1:1/nope") {
			refused = e
		}
		if strings.Contains(e.URL, "/blocked") {
			blocked = e
		}
	}
	if refused == nil || !strings.Contains(refused.Failed, "net::ERR_") || refused.FinishedAt <= 0 || refused.DurationMs < 0 {
		t.Fatalf("refused = %+v", refused)
	}
	if blocked == nil || (blocked.Failed == "" && blocked.BlockedReason == "" && !blocked.Canceled) {
		t.Fatalf("blocked = %+v", blocked)
	}
}
