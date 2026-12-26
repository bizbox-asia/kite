package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestActCollectsStealthConsoleErrorsAndScopesToTarget(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<button id="err" onclick="console.error('tab-a-err')">Err</button>
<input id="cb" type="checkbox" onclick="return false" />
</body></html>`))
	})
	mux.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><script>console.error('tab-b-err')</script></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithRuntimeEvents(false))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	pA, err := b.Page(ctx, srv.URL+"/a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pA.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := b.NewPage(ctx, srv.URL+"/b", false); err != nil {
		t.Fatal(err)
	}

	res, err := pA.Act(ctx, "click", ActOptions{Ref: "e1", Snapshot: true})
	if err != nil {
		t.Fatalf("Act failed: %v", err)
	}
	foundA := false
	for _, ce := range res.ConsoleErrors {
		if strings.Contains(ce.Text, "tab-a-err") {
			foundA = true
		}
		if strings.Contains(ce.Text, "tab-b-err") {
			t.Fatalf("tab-b-err leaked into tab A ActResult: %+v", res.ConsoleErrors)
		}
	}
	if !foundA {
		t.Fatalf("expected tab-a-err in stealth ConsoleErrors, got %+v", res.ConsoleErrors)
	}

	if _, err := pA.Act(ctx, "check", ActOptions{Ref: "e2", Timeout: 400 * time.Millisecond}); err == nil {
		t.Fatalf("expected Act check on onclick='return false' checkbox to fail")
	}
}

func TestActCheckVerifiesPostClickState(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<input id="ok" type="checkbox" onclick="this.checked = !this.checked" />
<input id="stuck" type="checkbox" onclick="return false" />
<input id="ch" type="checkbox" />
<input id="un" type="checkbox" checked />
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	refBySelector := func(sel string) string {
		for _, n := range snap.Nodes {
			if n.Selector == sel {
				return n.Ref
			}
		}
		t.Fatalf("selector %s not in snapshot:\n%s", sel, snap.Tree)
		return ""
	}

	// onclick flips the checkbox back; post-click verification must fail.
	if _, err := p.Act(ctx, "check", ActOptions{Ref: refBySelector("#ok"), Timeout: 300 * time.Millisecond}); err == nil || !strings.Contains(err.Error(), "checked=false") {
		t.Fatalf("check on reverted checkbox err = %v, want checked=false verification error", err)
	}
	// onclick returns false; state never changes; verification must fail.
	if _, err := p.Act(ctx, "check", ActOptions{Ref: refBySelector("#stuck"), Timeout: 300 * time.Millisecond}); err == nil {
		t.Fatal("check on stuck checkbox should fail verification")
	}
	// Normal checkbox: check then uncheck both verified.
	if res, err := p.Act(ctx, "check", ActOptions{Ref: refBySelector("#ch"), Timeout: time.Second}); err != nil {
		t.Fatalf("check normal checkbox failed: %v", err)
	} else if res.Result == "" {
		t.Fatal("check returned empty result")
	}
	if v, err := p.Eval(ctx, "document.getElementById('ch').checked"); err != nil || v.String() != "true" {
		t.Fatalf("normal checkbox checked = %q err=%v", v.String(), err)
	}
	if _, err := p.Act(ctx, "uncheck", ActOptions{Ref: refBySelector("#un"), Timeout: time.Second}); err != nil {
		t.Fatalf("uncheck normal checkbox failed: %v", err)
	}
	if v, err := p.Eval(ctx, "document.getElementById('un').checked"); err != nil || v.String() != "false" {
		t.Fatalf("un checkbox checked = %q err=%v", v.String(), err)
	}
}

func TestDiffSnapshotsStableAcrossInsertedElement(t *testing.T) {
	before := []Node{
		{Ref: "e1", Role: "button", Name: "A", Selector: "#a"},
		{Ref: "e2", Role: "button", Name: "B", Selector: "#b"},
	}
	after := []Node{
		{Ref: "e1", Role: "heading", Name: "Banner", Selector: "#banner"},
		{Ref: "e2", Role: "button", Name: "A", Selector: "#a"},
		{Ref: "e3", Role: "button", Name: "B", Selector: "#b"},
	}
	diff := diffSnapshots(before, true, after)
	if !strings.Contains(diff, "+ ") || !strings.Contains(diff, "Banner") || strings.Contains(diff, "\n- ") || strings.HasPrefix(diff, "- ") {
		t.Fatalf("unexpected diff on inserted element:\n%s", diff)
	}
}
