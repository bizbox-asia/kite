package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/internal/launcher"
	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestFileToolsConfinement(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			h.stop()
		}
	}
	defer stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})

	id := 10
	checkErr := func(name string, args map[string]any) {
		t.Helper()
		msg := callErrorText(t, h, id, name, args)
		id++
		if !strings.Contains(strings.ToLower(msg), "invalid path") &&
			!strings.Contains(strings.ToLower(msg), "absolute") &&
			!strings.Contains(strings.ToLower(msg), "escape") {
			t.Errorf("%s error %q lacks path-policy reason", name, msg)
		}
		if alive := callOKText(t, h, id, "evaluate", map[string]any{"script": "1+1"}); alive != "2" {
			t.Fatalf("server not alive after %s: %q", name, alive)
		}
		id++
	}

	checkErr("snapshot", map[string]any{"save_to": "../escape.txt"})
	checkErr("pdf", map[string]any{"file_path": "../escape", "file_name": "x"})
	checkErr("save_state", map[string]any{"path": "../escape.json"})
	checkErr("load_state", map[string]any{"path": "../escape.json"})
	callOKText(t, h, id, "trace_start", map[string]any{})
	id++
	checkErr("trace_stop", map[string]any{"path": "../escape.json"})
	checkErr("trace_analyze", map[string]any{"path": "../escape.json"})
	callOKText(t, h, id, "trace_start", map[string]any{})
	id++
	callOKText(t, h, id, "trace_stop", map[string]any{"path": "safe-trace.json"})
	id++
	checkErr("trace_export", map[string]any{"path": "safe-trace.json", "out": "../escape.json"})
	callOKText(t, h, id, "screencast_start", map[string]any{})
	id++
	checkErr("screencast_stop", map[string]any{"dir": "../escape"})
	checkErr("heap_snapshot", map[string]any{"path": "../escape.json"})
	checkErr("lighthouse_audit", map[string]any{"url": srvURL, "path": "../escape.json"})

	parent := filepath.Dir(root)
	for _, name := range []string{"escape.txt", "escape.json", "escape"} {
		if _, err := os.Stat(filepath.Join(parent, name)); !os.IsNotExist(err) {
			t.Errorf("outside path %s was created (err=%v)", name, err)
		}
	}
}

func TestDefaultOutputRoot(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser integration test in -short mode")
	}
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	work := t.TempDir()
	t.Chdir(work)
	srvURL := newFixtureServer(t)

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	s := New(Options{
		AllowPrivateNet: true,
		BrowserOptions: []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
			kite.WithRuntimeEvents(true),
		},
	})
	done := make(chan error, 1)
	go func() {
		err := s.Serve(context.Background(), inR, outW)
		_ = outW.Close()
		done <- err
	}()
	h := &harness{t: t, enc: json.NewEncoder(inW), br: bufio.NewReader(outR), inW: inW, done: done}
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})

	snapRel := "snapshots/t01-default.txt"
	if got := callOKText(t, h, 2, "snapshot", map[string]any{"save_to": snapRel}); !strings.Contains(got, "Snapshot saved to") {
		t.Fatalf("snapshot = %q", got)
	}
	if _, err := os.Stat(filepath.Join(work, "tmp", filepath.FromSlash(snapRel))); err != nil {
		t.Fatalf("snapshot file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(work, "tmp", "tmp", filepath.FromSlash(snapRel))); !os.IsNotExist(err) {
		t.Fatalf("doubled tmp path exists: %v", err)
	}

	traceRel := "traces/t01-default.json"
	callOKText(t, h, 3, "trace_start", map[string]any{})
	callOKText(t, h, 4, "wait", map[string]any{"time": 0.05})
	if got := callOKText(t, h, 5, "trace_stop", map[string]any{"path": traceRel}); !strings.Contains(got, "Saved trace") {
		t.Fatalf("trace_stop = %q", got)
	}
	if _, err := os.Stat(filepath.Join(work, "tmp", filepath.FromSlash(traceRel))); err != nil {
		t.Fatalf("trace file: %v", err)
	}

	heapRel := "heap/t01-default.json"
	if got := callOKText(t, h, 6, "heap_snapshot", map[string]any{"path": heapRel}); !strings.Contains(got, "Saved heap snapshot") {
		t.Fatalf("heap = %q", got)
	}
	if _, err := os.Stat(filepath.Join(work, "tmp", filepath.FromSlash(heapRel))); err != nil {
		t.Fatalf("heap file: %v", err)
	}

	if got := callOKText(t, h, 7, "screenshot", map[string]any{"name": "t01-conf"}); !strings.Contains(got, "Saved to") {
		t.Fatalf("screenshot = %q", got)
	}
	if _, err := os.Stat(filepath.Join(work, "tmp", "screenshots", "t01-conf.png")); err != nil {
		t.Fatalf("screenshot file: %v", err)
	}
}

func TestPathPolicyFlags(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			h.stop()
		}
	}
	defer stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})

	abs := filepath.Join(root, "abs.txt")
	callErrorText(t, h, 2, "snapshot", map[string]any{"save_to": abs})
	if _, err := os.Stat(abs); !os.IsNotExist(err) {
		t.Fatalf("abs file created: %v", err)
	}
	callOKText(t, h, 3, "snapshot", map[string]any{"save_to": "rel.txt"})
	first, err := os.ReadFile(filepath.Join(root, "rel.txt"))
	if err != nil {
		t.Fatal(err)
	}
	callErrorText(t, h, 4, "snapshot", map[string]any{"save_to": "rel.txt"})
	after, _ := os.ReadFile(filepath.Join(root, "rel.txt"))
	if string(after) != string(first) {
		t.Fatal("failed overwrite changed content")
	}
	stop()

	h2, srvURL2 := newHarnessWith(t, Options{OutputDir: root, AllowAbsolutePaths: true, Overwrite: true})
	defer h2.stop()
	h2.initialize()
	callOKText(t, h2, 1, "navigate", map[string]any{"url": srvURL2})
	callOKText(t, h2, 2, "snapshot", map[string]any{"save_to": abs})
	if st, err := os.Stat(abs); err != nil || st.Size() == 0 {
		t.Fatalf("abs file: %v", err)
	}
	if resp := h2.call(3, "evaluate", map[string]any{"script": "document.body.insertAdjacentHTML('beforeend','<button>new</button>')"}); h2.isError(resp) {
		t.Fatalf("evaluate failed: %s", h2.text(resp))
	}
	callOKText(t, h2, 4, "snapshot", map[string]any{"save_to": "rel.txt"})
	updated, err := os.ReadFile(filepath.Join(root, "rel.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(updated) == string(first) {
		t.Fatal("overwrite did not change content")
	}
}
