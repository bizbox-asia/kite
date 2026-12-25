package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestParseExceptionThrown(t *testing.T) {
	raw := json.RawMessage(`{"timestamp":1700000000.123,"exceptionDetails":{"text":"Uncaught","lineNumber":12,"columnNumber":4,"url":"https://example.test/app.js","stackTrace":{"callFrames":[{"functionName":"boom","url":"https://example.test/app.js","lineNumber":10,"columnNumber":2}]},"exception":{"type":"object","subtype":"error","className":"Error","description":"Error: boom\n    at boom (https://example.test/app.js:11:3)"}}}`)
	got := parseExceptionThrown(raw)
	if got.Kind != "exception" || got.Source != "js" || got.Level != "error" {
		t.Fatalf("kind/source/level = %+v", got)
	}
	if !strings.Contains(got.Text, "boom") {
		t.Fatalf("text = %q", got.Text)
	}
	if got.URL != "https://example.test/app.js" || got.Line != 13 || got.Column != 5 {
		t.Fatalf("location = %q:%d:%d", got.URL, got.Line, got.Column)
	}
	if !strings.Contains(got.Stack, "Error: boom") || !strings.Contains(got.Stack, "at boom") {
		t.Fatalf("stack = %q", got.Stack)
	}
	if got.Timestamp != 1700000000.123 {
		t.Fatalf("timestamp = %v", got.Timestamp)
	}
}

func TestParseLogEntryAdded(t *testing.T) {
	raw := json.RawMessage(`{"entry":{"source":"network","level":"error","text":"Failed to load resource: the server responded with a status of 404 (Not Found)","url":"http://127.0.0.1:1234/missing-404.png","lineNumber":0,"timestamp":1700000001.234,"networkRequestId":"123.4"}}`)
	got := parseLogEntryAdded(raw)
	if got.Kind != "log" || got.Source != "network" || got.Level != "error" {
		t.Fatalf("kind/source/level = %+v", got)
	}
	if got.Text != "Failed to load resource: the server responded with a status of 404 (Not Found)" {
		t.Fatalf("text = %q", got.Text)
	}
	if got.URL != "http://127.0.0.1:1234/missing-404.png" || got.Line != 0 || got.Column != 0 {
		t.Fatalf("url/line/col = %q %d %d", got.URL, got.Line, got.Column)
	}
	if got.Timestamp != 1700000001.234 {
		t.Fatalf("timestamp = %v", got.Timestamp)
	}
}

func TestEventLogErrorsRing(t *testing.T) {
	l := NewEventLog()
	for i := 0; i < 250; i++ {
		l.AddError(PageError{Kind: "exception", Text: fmt.Sprint(i)})
	}
	errs := l.Errors()
	if len(errs) != eventCap {
		t.Fatalf("len = %d, want %d", len(errs), eventCap)
	}
	if errs[0].Text != "50" || errs[len(errs)-1].Text != "249" {
		t.Fatalf("range = %q..%q", errs[0].Text, errs[len(errs)-1].Text)
	}
	for i := 1; i < len(errs); i++ {
		if errs[i].Seq <= errs[i-1].Seq {
			t.Fatalf("seq not increasing at %d: %d then %d", i, errs[i-1].Seq, errs[i].Seq)
		}
	}
	if len(l.Console()) != 0 {
		t.Fatalf("console should remain empty: %v", l.Console())
	}
}

func TestPageErrorsCapture(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/errors")
	if err != nil {
		t.Fatal(err)
	}
	var errs []PageError
	var console []ConsoleEntry
	for i := 0; i < 60; i++ {
		errs = b.Errors()
		console = b.Console()
		hasBad := false
		for _, c := range console {
			if c.Type == "error" && c.Text == "bad" {
				hasBad = true
			}
		}
		if len(errs) >= 2 && hasBad {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	foundBad := false
	for _, c := range console {
		if c.Type == "error" && c.Text == "bad" {
			foundBad = true
			if c.TargetID != p.TargetID || c.SessionID != p.SessionID {
				t.Errorf("console target/session = %q/%q want %q/%q", c.TargetID, c.SessionID, p.TargetID, p.SessionID)
			}
		}
	}
	if !foundBad {
		t.Fatalf("console does not contain error 'bad': %+v", console)
	}
	var exception, log404 *PageError
	for i := range errs {
		e := &errs[i]
		if e.Kind == "exception" && strings.Contains(e.Text, "boom") {
			exception = e
		}
		if e.Kind == "log" && e.Source == "network" && strings.Contains(e.Text, "404") {
			log404 = e
		}
	}
	if exception == nil {
		t.Fatalf("no exception entry in %+v", errs)
	}
	if exception.URL != base+"/errors" || !strings.Contains(exception.Stack, "Error: boom") {
		t.Errorf("exception = %+v", *exception)
	}
	if exception.SessionID != p.SessionID || exception.TargetID != p.TargetID {
		t.Errorf("exception owner = %q/%q", exception.TargetID, exception.SessionID)
	}
	if log404 == nil || !strings.Contains(log404.URL, "/missing-404.png") || log404.Level != "error" {
		t.Fatalf("404 log = %+v (all %+v)", log404, errs)
	}
	for _, e := range errs {
		if e.Timestamp <= 0 {
			t.Errorf("entry has non-positive timestamp: %+v", e)
		}
	}
	for i := 1; i < len(errs); i++ {
		if errs[i].Seq <= errs[i-1].Seq {
			t.Errorf("seq not increasing: %d then %d", errs[i-1].Seq, errs[i].Seq)
		}
	}
}

func TestPageErrorsDisabledByDefault(t *testing.T) {
	b, base := newTestBrowser(t, WithRuntimeEvents(false))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := b.Page(ctx, base+"/errors"); err != nil {
		t.Fatal(err)
	}
	if err := Sleep(ctx, 300*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if len(b.Errors()) != 0 {
		t.Fatalf("errors with runtime events disabled: %+v", b.Errors())
	}
	if len(b.Console()) != 0 {
		t.Fatalf("console with runtime events disabled: %+v", b.Console())
	}
}

func TestExceptionStackTraceLine(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `(src) => { const s = document.createElement('script'); s.src = src; document.body.appendChild(s); return true; }`, base+"/throws.js"); err != nil {
		t.Fatal(err)
	}
	var found *PageError
	for i := 0; i < 60; i++ {
		for _, e := range b.Errors() {
			if e.Kind == "exception" && strings.Contains(e.Text, "kaboom") {
				copy := e
				found = &copy
				break
			}
		}
		if found != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if found == nil {
		t.Fatalf("no kaboom exception in %+v", b.Errors())
	}
	if !strings.HasSuffix(found.URL, "/throws.js") || found.Line != 2 || found.Column <= 0 {
		t.Fatalf("exception location = %s:%d:%d", found.URL, found.Line, found.Column)
	}
	if !strings.Contains(found.Stack, "at boom") {
		t.Fatalf("stack = %q", found.Stack)
	}
}

func TestCSPViolationLog(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := b.Page(ctx, base+"/csp"); err != nil {
		t.Fatal(err)
	}
	var found *PageError
	for i := 0; i < 60; i++ {
		for _, e := range b.Errors() {
			if e.Kind == "log" && e.Source == "security" {
				copy := e
				found = &copy
				break
			}
		}
		if found != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if found == nil {
		t.Fatalf("no CSP security log in %+v", b.Errors())
	}
	if found.Level != "error" || (!strings.Contains(found.Text, "Content Security Policy") && !strings.Contains(found.Text, "img-src")) {
		t.Fatalf("csp entry = %+v", *found)
	}
	if !strings.Contains(found.URL, "/csp") {
		t.Fatalf("csp url = %q", found.URL)
	}
}
