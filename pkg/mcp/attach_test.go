package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/cdp"
	"github.com/bizbox-asia/kite/internal/launcher"
	"github.com/bizbox-asia/kite/pkg/kite"
)

func newAttachHarness(t *testing.T, wsURL string) (*harness, string) {
	t.Helper()
	srvURL := newFixtureServer(t)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	s := New(Options{
		CDPEndpoint:     wsURL,
		AllowPrivateNet: true,
		BrowserOptions: []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
		},
	})
	done := make(chan error, 1)
	go func() {
		err := s.Serve(context.Background(), inR, outW)
		_ = outW.Close()
		done <- err
	}()
	return &harness{t: t, enc: json.NewEncoder(inW), br: bufio.NewReader(outR), inW: inW, done: done}, srvURL
}

func launchExternalBrowser(t *testing.T, ctx context.Context) *launcher.Browser {
	t.Helper()
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	proc, err := launcher.Launch(ctx, launcher.Options{Headless: true, NoSandbox: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proc.Close() })
	return proc
}

type rawMCP struct {
	conn      *cdp.Conn
	sessionID string
	targetID  string
}

func rawAttachMCP(t *testing.T, ctx context.Context, wsURL, targetID string) *rawMCP {
	t.Helper()
	conn, err := cdp.Dial(ctx, wsURL)
	if err != nil {
		t.Fatal(err)
	}
	if targetID == "" {
		var targets struct {
			TargetInfos []struct {
				TargetID string `json:"targetId"`
				Type     string `json:"type"`
			} `json:"targetInfos"`
		}
		if err := conn.Call(ctx, "", "Target.getTargets", nil, &targets); err != nil {
			t.Fatal(err)
		}
		for _, ti := range targets.TargetInfos {
			if ti.Type == "page" {
				targetID = ti.TargetID
				break
			}
		}
	}
	if targetID == "" {
		t.Fatal("no page target")
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := conn.Call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": targetID, "flatten": true}, &attached); err != nil {
		t.Fatal(err)
	}
	return &rawMCP{conn: conn, sessionID: attached.SessionID, targetID: targetID}
}

func (r *rawMCP) eval(t *testing.T, ctx context.Context, expr string) any {
	t.Helper()
	var res struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := r.conn.Call(ctx, r.sessionID, "Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true}, &res); err != nil {
		t.Fatal(err)
	}
	if res.ExceptionDetails != nil {
		t.Fatalf("raw eval %q failed: %+v", expr, res.ExceptionDetails)
	}
	return res.Result.Value
}

func (r *rawMCP) pageTargetCount(t *testing.T, ctx context.Context) int {
	t.Helper()
	var targets struct {
		TargetInfos []struct {
			Type string `json:"type"`
		} `json:"targetInfos"`
	}
	if err := r.conn.Call(ctx, "", "Target.getTargets", nil, &targets); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ti := range targets.TargetInfos {
		if ti.Type == "page" {
			n++
		}
	}
	return n
}

func TestAttachModeTabsListDoesNotAdopt(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	proc := launchExternalBrowser(t, ctx)
	raw := rawAttachMCP(t, ctx, proc.WSURL, "")
	defer raw.conn.Close()
	if got := raw.eval(t, ctx, "typeof window.__kite_mut"); got != "undefined" {
		t.Fatalf("before list __kite_mut = %v", got)
	}
	beforeCount := raw.pageTargetCount(t, ctx)
	h, _ := newAttachHarness(t, proc.WSURL)
	defer h.stop()
	h.initialize()
	resp := h.call(1, "tabs", map[string]any{"action": "list"})
	if h.isError(resp) {
		t.Fatalf("tabs list failed: %s", h.text(resp))
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(h.text(resp)), &rows); err != nil {
		t.Fatalf("tabs list json: %v (%s)", err, h.text(resp))
	}
	foundUser := false
	for _, row := range rows {
		if row["id"] == raw.targetID {
			foundUser = true
			if row["owned"] != false || row["current"] != false {
				t.Fatalf("user tab row = %+v, want owned=false current=false", row)
			}
		}
	}
	if !foundUser {
		t.Fatalf("user tab %s missing from tabs list: %+v", raw.targetID, rows)
	}
	if after := raw.pageTargetCount(t, ctx); after != beforeCount {
		t.Fatalf("tabs list changed target count: %d -> %d", beforeCount, after)
	}
	if got := raw.eval(t, ctx, "typeof window.__kite_mut"); got != "undefined" {
		t.Fatalf("tabs list injected into user tab: __kite_mut=%v", got)
	}
}

func TestAttachModeRejectsUserTabCloseSwitch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	proc := launchExternalBrowser(t, ctx)
	raw := rawAttachMCP(t, ctx, proc.WSURL, "")
	defer raw.conn.Close()
	h, _ := newAttachHarness(t, proc.WSURL)
	defer h.stop()
	h.initialize()
	for i, action := range []string{"close", "switch"} {
		resp := h.call(10+i, "tabs", map[string]any{"action": action, "id": raw.targetID})
		if !h.isError(resp) {
			t.Fatalf("tabs %s on user tab succeeded: %s", action, h.text(resp))
		}
		text := strings.ToLower(h.text(resp))
		if !strings.Contains(text, "not owned") && !strings.Contains(text, "refusing") {
			t.Fatalf("tabs %s error = %q", action, h.text(resp))
		}
	}
	if got := raw.eval(t, ctx, "typeof window.__kite_mut"); got != "undefined" {
		t.Fatalf("user tab mutated: __kite_mut=%v", got)
	}
	if raw.pageTargetCount(t, ctx) < 1 {
		t.Fatal("user tab disappeared")
	}
}

func TestAttachModeNewTabOwnedAndClosable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	proc := launchExternalBrowser(t, ctx)
	raw := rawAttachMCP(t, ctx, proc.WSURL, "")
	defer raw.conn.Close()
	h, srvURL := newAttachHarness(t, proc.WSURL)
	defer h.stop()
	h.initialize()
	text := callOKText(t, h, 1, "tabs", map[string]any{"action": "new", "url": srvURL})
	if !strings.HasPrefix(text, "Opened page ") {
		t.Fatalf("tabs new = %q", text)
	}
	ownedID := strings.TrimPrefix(text, "Opened page ")
	resp := h.call(2, "tabs", map[string]any{"action": "list"})
	if h.isError(resp) {
		t.Fatalf("tabs list = %s", h.text(resp))
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(h.text(resp)), &rows); err != nil {
		t.Fatal(err)
	}
	var ownedRow map[string]any
	for _, row := range rows {
		if row["id"] == ownedID {
			ownedRow = row
		}
	}
	if ownedRow == nil || ownedRow["owned"] != true || ownedRow["current"] != true {
		t.Fatalf("owned row = %+v, all=%+v", ownedRow, rows)
	}
	if url, _ := ownedRow["url"].(string); !strings.HasPrefix(url, srvURL) {
		t.Fatalf("owned row url = %q, want prefix %q", url, srvURL)
	}
	ownedRaw := rawAttachMCP(t, ctx, proc.WSURL, ownedID)
	defer ownedRaw.conn.Close()
	if got := ownedRaw.eval(t, ctx, "typeof window.__kite_mut"); got != "undefined" {
		t.Fatalf("owned tab main-world __kite_mut = %v, want undefined (isolated world)", got)
	}
	if snapText := callOKText(t, h, 2, "snapshot", map[string]any{}); snapText == "" {
		t.Fatal("snapshot on owned tab returned empty")
	}
	closeText := callOKText(t, h, 3, "tabs", map[string]any{"action": "close", "id": ownedID})
	if closeText != "Closed page "+ownedID {
		t.Fatalf("tabs close = %q", closeText)
	}
	resp = h.call(4, "tabs", map[string]any{"action": "list"})
	if h.isError(resp) {
		t.Fatal(h.text(resp))
	}
	rows = nil
	if err := json.Unmarshal([]byte(h.text(resp)), &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row["owned"] == true {
			t.Fatalf("owned tab still listed after close: %+v", row)
		}
	}
	if got := raw.eval(t, ctx, "typeof window.__kite_mut"); got != "undefined" {
		t.Fatalf("user tab mutated: %v", got)
	}
}

func TestAttachModeCloseBrowserDetaches(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	proc := launchExternalBrowser(t, ctx)
	raw := rawAttachMCP(t, ctx, proc.WSURL, "")
	defer raw.conn.Close()
	h, srvURL := newAttachHarness(t, proc.WSURL)
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "tabs", map[string]any{"action": "new", "url": srvURL})
	text := callOKText(t, h, 2, "close_browser", map[string]any{})
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "detach") || !strings.Contains(lower, "running") || text == "Browser closed" {
		t.Fatalf("close_browser text = %q", text)
	}
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", proc.Port))
	if err != nil {
		t.Fatalf("external browser died: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/json/version status = %d", resp.StatusCode)
	}
	if got := raw.eval(t, ctx, "typeof window.__kite_mut"); got != "undefined" {
		t.Fatalf("user tab mutated: %v", got)
	}
	// The server lazily reconnects for the next call.
	respText := callOKText(t, h, 3, "tabs", map[string]any{"action": "list"})
	if !strings.Contains(respText, raw.targetID) {
		t.Fatalf("tabs list after detach = %q, want user target %s", respText, raw.targetID)
	}
	if got := raw.eval(t, ctx, "typeof window.__kite_mut"); got != "undefined" {
		t.Fatalf("user tab mutated after reconnect: %v", got)
	}
}

func TestAttachModeFirstActionCreatesOwnedTab(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	proc := launchExternalBrowser(t, ctx)
	raw := rawAttachMCP(t, ctx, proc.WSURL, "")
	defer raw.conn.Close()
	before := raw.pageTargetCount(t, ctx)
	h, _ := newAttachHarness(t, proc.WSURL)
	defer h.stop()
	h.initialize()
	resp := h.call(1, "snapshot", map[string]any{})
	if h.isError(resp) {
		t.Fatalf("snapshot failed: %s", h.text(resp))
	}
	if got := raw.eval(t, ctx, "typeof window.__kite_mut"); got != "undefined" {
		t.Fatalf("snapshot mutated user tab: __kite_mut=%v", got)
	}
	after := raw.pageTargetCount(t, ctx)
	if after != before+1 {
		t.Fatalf("target count %d -> %d, want +1", before, after)
	}
	listResp := h.call(2, "tabs", map[string]any{"action": "list"})
	var rows []map[string]any
	if err := json.Unmarshal([]byte(h.text(listResp)), &rows); err != nil {
		t.Fatal(err)
	}
	hasUser, hasOwnedCurrent := false, false
	for _, row := range rows {
		if row["id"] == raw.targetID && row["owned"] == false {
			hasUser = true
		}
		if row["owned"] == true && row["current"] == true {
			hasOwnedCurrent = true
		}
	}
	if !hasUser || !hasOwnedCurrent {
		t.Fatalf("tabs list = %+v, want user owned=false and owned current=true", rows)
	}
}
