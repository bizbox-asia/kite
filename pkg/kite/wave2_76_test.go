package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestActCollectsStealthConsoleErrorsScopesToTargetAndVerifiesCheck(t *testing.T) {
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
