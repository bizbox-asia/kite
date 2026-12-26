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
