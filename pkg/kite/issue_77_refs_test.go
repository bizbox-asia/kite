package kite

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
