package kite

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEvalInFrameCachesWorldAndReadsMainWorld(t *testing.T) {
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><title>In</title></head><body><input id="ii" placeholder="In field"></body></html>`)
	}))
	defer inner.Close()
	innerURL := strings.Replace(inner.URL, "127.0.0.1", "localhost", 1)
	outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprintf(w, `<!doctype html><html><head><title>Out</title></head><body><iframe id="f" src="%s"></iframe></body></html>`, innerURL)
	}))
	defer outer.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, outer.URL)
	if err != nil {
		t.Fatal(err)
	}

	// Poll until the OOPIF execution world is reachable.
	var first string
	deadline := time.Now().Add(10 * time.Second)
	for {
		v, err := p.EvalInFrame(ctx, "f1", "document.getElementById('ii').placeholder")
		if err == nil && v.String() == "In field" {
			first = v.String()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("EvalInFrame on OOPIF never succeeded: v=%q err=%v", v.String(), err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if first != "In field" {
		t.Fatalf("EvalInFrame placeholder = %q, want In field", first)
	}

	// resolveFrameSessionAndWorld must have cached the child-session world.
	p.worldMu.Lock()
	worlds := make(map[string]int, len(p.frameWorlds))
	for k, v := range p.frameWorlds {
		worlds[k] = v
	}
	p.worldMu.Unlock()
	if len(worlds) == 0 {
		t.Fatal("EvalInFrame did not cache the frame execution world")
	}
	foundChildWorld := false
	for k := range worlds {
		if k != p.SessionID+":*" && strings.HasPrefix(k, "") && strings.Contains(k, ":") {
			if !strings.HasPrefix(k, p.SessionID+":") {
				foundChildWorld = true
			}
		}
	}
	if !foundChildWorld {
		t.Fatalf("expected a cached world in the OOPIF child session, got %v", worlds)
	}

	// Second call reuses the cached world (map unchanged).
	if v, err := p.EvalInFrame(ctx, "f1", "document.title"); err != nil || v.String() != "In" {
		t.Fatalf("second EvalInFrame = %q err=%v", v.String(), err)
	}
	p.worldMu.Lock()
	for k, v := range p.frameWorlds {
		if got, ok := worlds[k]; !ok || got != v {
			t.Errorf("frame world cache changed on second call: key=%s before=%v after=%v", k, worlds[k], v)
		}
	}
	p.worldMu.Unlock()

	// EvalInFrame("main") reads the page's main world, and the frame ref can be
	// resolved through Dom queries. First verify main world globals.
	if _, err := p.Eval(ctx, "window.__kiteMainVar = 'main-ok'"); err != nil {
		t.Fatal(err)
	}
	if v, err := p.EvalInFrame(ctx, "main", "window.__kiteMainVar"); err != nil || v.String() != "main-ok" {
		t.Fatalf("EvalInFrame main = %q err=%v", v.String(), err)
	}
}

func TestOOPIFSnapshotReadAndClick(t *testing.T) {
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><title>Inner OOPIF</title></head><body>
<h1>Inner Heading</h1>
<input id="name" placeholder="Inner Name" />
<button id="btn" onclick="document.getElementById('out').textContent='clicked:' + document.getElementById('name').value">Inner Button</button>
<div id="out">none</div>
</body></html>`)
	}))
	defer inner.Close()
	innerURL := strings.Replace(inner.URL, "127.0.0.1", "localhost", 1)

	outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprintf(w, `<!doctype html><html><head><title>Outer</title></head><body>
<h1>Outer Heading</h1>
<iframe id="child" src="%s" style="margin:40px;width:400px;height:300px;border:5px solid black"></iframe>
</body></html>`, innerURL)
	}))
	defer outer.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	p, err := b.Page(ctx, outer.URL)
	if err != nil {
		t.Fatal(err)
	}

	// Wait for the OOPIF child session and snapshot to become available.
	var snap Snapshot
	deadline := time.Now().Add(10 * time.Second)
	for {
		snap, err = p.Snapshot(ctx, SnapshotOptions{Frame: "f1"})
		if err == nil && strings.Contains(snap.Tree, "Inner Button") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("OOPIF snapshot never returned Inner Button: err=%v tree=%q", err, snap.Tree)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if snap.RefCount != len(snap.Nodes) || snap.RefCount == 0 {
		t.Fatalf("snapshot refs=%d nodes=%d", snap.RefCount, len(snap.Nodes))
	}
	if strings.Contains(snap.Tree, "Outer Heading") {
		t.Fatalf("OOPIF snapshot leaked main-frame content:\n%s", snap.Tree)
	}

	// Read in the OOPIF.
	md, err := p.Read(ctx, ReadOptions{Frame: "f1"})
	if err != nil {
		t.Fatalf("OOPIF Read failed: %v", err)
	}
	if !strings.Contains(md, "Inner Heading") || !strings.Contains(md, "Inner Button") {
		t.Fatalf("OOPIF read missing content:\n%s", md)
	}
	if strings.Contains(md, "Outer Heading") {
		t.Fatalf("OOPIF read leaked main-frame content:\n%s", md)
	}

	// Wait inside the OOPIF.
	if err := p.Wait(ctx, WaitOptions{Selector: "#btn", Frame: "f1", State: StateVisible, Timeout: 5 * time.Second}); err != nil {
		t.Fatalf("OOPIF Wait failed: %v", err)
	}

	// Fill and click refs produced by the OOPIF snapshot.
	nameRef := refAfter(t, snap.Tree, `textbox "Inner Name"`)
	btnRef := refAfter(t, snap.Tree, `button "Inner Button"`)
	if err := p.Fill(ctx, nameRef, "Alice"); err != nil {
		t.Fatalf("OOPIF Fill failed: %v", err)
	}
	// The cached nodes from the OOPIF are searchable locally (Fill keeps cache).
	if found, err := p.Find("Inner Name"); err != nil || len(found) == 0 {
		t.Fatalf("Find after OOPIF snapshot = %v err=%v", found, err)
	}
	if found, err := p.Find("Alice"); err != nil || len(found) == 0 {
		t.Fatalf("Find typed value after OOPIF Fill = %v err=%v", found, err)
	}
	if v, err := p.EvalInFrame(ctx, "f1", "document.getElementById('name').value"); err != nil || v.String() != "Alice" {
		t.Fatalf("OOPIF input value = %q err=%v", v.String(), err)
	}

	// Wait until the OOPIF has painted a frame so input is routed to it.
	if _, err := p.EvalInFrame(ctx, "f1", "new Promise(r => requestAnimationFrame(() => requestAnimationFrame(() => r(true))))"); err != nil {
		t.Fatalf("wait frame paint: %v", err)
	}
	if err := p.Click(ctx, btnRef); err != nil {
		t.Fatalf("OOPIF Click failed: %v", err)
	}
	if v, err := p.EvalInFrame(ctx, "f1", "document.getElementById('out').textContent"); err != nil || v.String() != "clicked:Alice" {
		t.Fatalf("OOPIF click result = %q err=%v", v.String(), err)
	}
}

func TestTypeInvalidatesLastSnapCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><input id="q" placeholder="Search products" /></body></html>`))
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
	if snap.CacheHit {
		t.Fatal("first snapshot should not be a cache hit")
	}
	ref := refAfter(t, snap.Tree, `textbox "Search products"`)
	if err := p.Type(ctx, ref, "hello"); err != nil {
		t.Fatal(err)
	}
	p.mu.RLock()
	hasLastSnap := p.hasLastSnap
	p.mu.RUnlock()
	if hasLastSnap {
		t.Fatal("Type must invalidate hasLastSnap")
	}
	snap2, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snap2.CacheHit {
		t.Fatalf("snapshot after Type returned stale cache: %+v", snap2)
	}
	if !strings.Contains(snap2.Tree, `value="hello"`) {
		t.Fatalf("snapshot tree after Type missing typed value:\n%s", snap2.Tree)
	}
}

func TestReadWithRefsRegistersRefGen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
<button id="btn" onclick="this.textContent='clicked'">Go</button>
<input id="q" placeholder="Search products" />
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
	md, err := p.Read(ctx, ReadOptions{WithRefs: true})
	if err != nil {
		t.Fatal(err)
	}
	m := refRe.FindStringSubmatch(md)
	if len(m) != 2 {
		t.Fatalf("read with refs returned no ref marker:\n%s", md)
	}
	btnRef := m[1]

	p.mu.RLock()
	gen, ok := p.refGen[btnRef]
	cur := p.snapGen
	hasCache := p.cache != nil
	p.mu.RUnlock()
	if !ok || gen == 0 || gen != cur {
		t.Fatalf("Read(WithRefs) ref %s not registered at current gen: ok=%v gen=%d cur=%d", btnRef, ok, gen, cur)
	}
	if !hasCache {
		t.Fatal("Read(WithRefs) did not merge refs into the snapshot cache")
	}
	if err := p.checkRefGen(btnRef); err != nil {
		t.Fatalf("checkRefGen(%s) = %v, want nil", btnRef, err)
	}
	found, err := p.Find("Go")
	if err != nil || len(found) == 0 {
		t.Fatalf("Find after Read(WithRefs) = %v, %v", found, err)
	}
	if err := p.Click(ctx, btnRef); err != nil {
		t.Fatalf("Click on Read(WithRefs) ref failed: %v", err)
	}
	got, err := p.Eval(ctx, `document.getElementById('btn').textContent`)
	if err != nil || got.String() != "clicked" {
		t.Fatalf("button text = %q err=%v", got.String(), err)
	}

	// Navigation advances the generation, making Read refs stale.
	if err := p.Navigate(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}
	if err := p.checkRefGen(btnRef); !errors.Is(err, ErrStaleRef) {
		t.Fatalf("checkRefGen after Navigate = %v, want ErrStaleRef", err)
	}
}

func TestSetFilesAcceptsResolvedTargetRef(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><input type="file" id="f" /></body></html>`))
	}))
	defer srv.Close()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "ok.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	b.SetUploadRoots(root)
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	ref, err := p.ResolveTargetRef(ctx, "", "#f", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ref, "t") {
		t.Fatalf("expected tN ref from ResolveTargetRef, got %q", ref)
	}
	if err := p.SetFiles(ctx, ref, []string{"ok.txt"}); err != nil {
		t.Fatalf("SetFiles(%s) failed: %v", ref, err)
	}
	v, err := p.Eval(ctx, `() => { const f = document.getElementById('f'); return f.files.length + ':' + (f.files[0] ? f.files[0].name : ''); }`)
	if err != nil || v.String() != "1:ok.txt" {
		t.Fatalf("files = %q err=%v", v.String(), err)
	}
	if err := p.SetFiles(ctx, "x1", []string{"ok.txt"}); !errors.Is(err, ErrUnknownRef) {
		t.Fatalf("SetFiles(x1) = %v, want ErrUnknownRef", err)
	}
}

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
