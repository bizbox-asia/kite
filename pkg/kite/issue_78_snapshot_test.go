package kite

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSnapshotDefaultAttrsExcludesBloat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<div id="card" class="a b c" style="color:red" data-random="xyz" data-testid="card" role="button" aria-label="Card" title="CardTitle">Card</div>
<label for="em">Email</label><input id="em" name="email" />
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
	var card *Node
	for i := range snap.Nodes {
		if snap.Nodes[i].Role == "button" && snap.Nodes[i].Name == "Card" {
			card = &snap.Nodes[i]
		}
	}
	if card == nil {
		t.Fatalf("card node missing:\n%s", snap.Tree)
	}
	for _, keep := range []string{"role", "aria-label", "data-testid", "title"} {
		if _, ok := card.Attrs[keep]; !ok {
			t.Errorf("default snapshot attrs missing semantic attribute %q: %v", keep, card.Attrs)
		}
	}
	for _, drop := range []string{"class", "style", "data-random"} {
		if _, ok := card.Attrs[drop]; ok {
			t.Errorf("default snapshot attrs kept non-semantic attribute %q: %v", drop, card.Attrs)
		}
	}

	// <label for> is pre-indexed and still resolves the accessible name.
	emailRef := refAfter(t, snap.Tree, `textbox "Email"`)
	if emailRef == "" {
		t.Fatalf("label[for] name not resolved:\n%s", snap.Tree)
	}
	// Attributes omitted from the cache fall back to a live read.
	if got, err := p.GetAttribute(ctx, card.Ref, "class"); err != nil || got != "a b c" {
		t.Fatalf("GetAttribute(class) = %q err=%v, want live a b c", got, err)
	}

	// Opt-in keeps every attribute.
	all, err := p.Snapshot(ctx, SnapshotOptions{IncludeAllAttrs: true})
	if err != nil {
		t.Fatal(err)
	}
	var cardAll *Node
	for i := range all.Nodes {
		if all.Nodes[i].Role == "button" && all.Nodes[i].Name == "Card" {
			cardAll = &all.Nodes[i]
		}
	}
	if cardAll == nil {
		t.Fatalf("card node missing with IncludeAllAttrs:\n%s", all.Tree)
	}
	for _, keep := range []string{"class", "style", "data-random", "aria-label"} {
		if _, ok := cardAll.Attrs[keep]; !ok {
			t.Errorf("IncludeAllAttrs missing %q: %v", keep, cardAll.Attrs)
		}
	}
}

func BenchmarkDiffReadLines3000(b *testing.B) {
	linesA := make([]string, 3000)
	linesB := make([]string, 3000)
	for i := range linesA {
		s := fmt.Sprintf("line %04d", i)
		linesA[i] = s
		linesB[i] = s
	}
	linesB[100] = "changed 100"
	linesB[2500] = "changed 2500"
	prev := strings.Join(linesA, "\n")
	curr := strings.Join(linesB, "\n")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if out := diffReadLines(prev, curr); out == "" {
			b.Fatal("empty diff")
		}
	}
}
