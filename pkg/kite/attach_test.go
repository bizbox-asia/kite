package kite

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/cdp"
	"github.com/bizbox-asia/kite/internal/launcher"
)

type rawAttached struct {
	conn      *cdp.Conn
	sessionID string
	targetID  string
}

func rawAttachUserPage(t *testing.T, ctx context.Context, wsURL string) *rawAttached {
	t.Helper()
	conn, err := cdp.Dial(ctx, wsURL)
	if err != nil {
		t.Fatal(err)
	}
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
			rawAttached := &rawAttached{conn: conn, targetID: ti.TargetID}
			var attached struct {
				SessionID string `json:"sessionId"`
			}
			if err := conn.Call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": ti.TargetID, "flatten": true}, &attached); err != nil {
				t.Fatal(err)
			}
			rawAttached.sessionID = attached.SessionID
			return rawAttached
		}
	}
	t.Fatal("no page target in external browser")
	return nil
}

func (r *rawAttached) evalTypeof(t *testing.T, ctx context.Context, expr string) string {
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
	return fmt.Sprint(res.Result.Value)
}

func TestAttachModeNoAdopt(t *testing.T) {
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	proc, err := launcher.Launch(ctx, launcher.Options{Headless: true, NoSandbox: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = proc.Close() }()
	raw := rawAttachUserPage(t, ctx, proc.WSURL)
	defer func() { _ = raw.conn.Close() }()
	if got := raw.evalTypeof(t, ctx, "typeof window.__kite_mut"); got != "undefined" {
		t.Fatalf("before connect __kite_mut = %q", got)
	}

	b, err := Connect(ctx, proc.WSURL)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := b.Pages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 0 {
		t.Fatalf("attach mode adopted %d user tabs, want 0", len(pages))
	}
	if got := raw.evalTypeof(t, ctx, "typeof window.__kite_mut"); got != "undefined" {
		t.Fatalf("after Connect __kite_mut = %q (user tab was mutated)", got)
	}
	p, err := b.Page(ctx, "data:text/html,<title>owned</title>")
	if err != nil {
		t.Fatal(err)
	}
	pages, err = b.Pages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0].TargetID != p.TargetID {
		t.Fatalf("owned pages = %+v, want target %s", pages, p.TargetID)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", proc.Port))
	if err != nil {
		t.Fatalf("external browser died after b.Close: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("external browser /json/version = %d", resp.StatusCode)
	}
	if got := raw.evalTypeof(t, ctx, "typeof window.__kite_mut"); got != "undefined" {
		t.Fatalf("user tab mutated after owned page/close: %q", got)
	}
	// User tab still exists.
	var targets struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
		} `json:"targetInfos"`
	}
	if err := raw.conn.Call(ctx, "", "Target.getTargets", nil, &targets); err != nil {
		t.Fatal(err)
	}
	foundUser := false
	for _, ti := range targets.TargetInfos {
		if ti.TargetID == raw.targetID {
			foundUser = true
		}
	}
	if !foundUser {
		t.Fatal("user tab disappeared")
	}
}
