package mcp

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestSnapshotSaveToStdoutRejected(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	msg := callErrorText(t, h, 2, "snapshot", map[string]any{"save_to": "/dev/stdout"})
	if !strings.Contains(strings.ToLower(msg), "absolute") && !strings.Contains(strings.ToLower(msg), "invalid path") {
		t.Fatalf("stdout save error = %q", msg)
	}
	if got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "1+1"}); got != "2" {
		t.Fatalf("server broken after rejected save_to: %q", got)
	}
}

func TestSnapshotSaveToRejectTable(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	absOutside := filepath.Join(t.TempDir(), "x.txt")
	payloads := []string{
		"../x.txt", `..\x.txt`, "sub/../../x.txt", absOutside, "NUL", "CON.txt",
		"x:stream", "/dev/stdout", `C:\Windows\Temp\x.txt`,
	}
	for i, payload := range payloads {
		msg := callErrorText(t, h, 10+i, "snapshot", map[string]any{"save_to": payload})
		if !strings.Contains(strings.ToLower(msg), "invalid path") &&
			!strings.Contains(strings.ToLower(msg), "absolute") &&
			!strings.Contains(strings.ToLower(msg), "escape") {
			t.Errorf("save_to %q error = %q", payload, msg)
		}
		if got := callOKText(t, h, 100+i, "evaluate", map[string]any{"script": "1+1"}); got != "2" {
			t.Fatalf("server not alive after %q: %q", payload, got)
		}
	}
	if _, err := os.Stat(absOutside); !os.IsNotExist(err) {
		t.Fatalf("outside file created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "tmp", "tmp")); !os.IsNotExist(err) {
		t.Fatalf("unexpected tmp/tmp created: %v", err)
	}
}

func TestSnapshotMaxInlineValidation(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	invalid := []any{-1, 0, 1, 1023, 4194305, 1e12, "abc"}
	for i, v := range invalid {
		msg := callErrorText(t, h, 10+i, "snapshot", map[string]any{"max_inline": v})
		if v == "abc" {
			if !strings.Contains(msg, "max_inline") || !strings.Contains(msg, "expected number") {
				t.Errorf("max_inline %v error = %q", v, msg)
			}
			continue
		}
		if !strings.Contains(msg, "max_inline") || !strings.Contains(msg, "1024") || !strings.Contains(msg, "4194304") {
			t.Errorf("max_inline %v error = %q", v, msg)
		}
	}
	for i, v := range []any{1024, 4194304} {
		got := callOKText(t, h, 100+i, "snapshot", map[string]any{"max_inline": v})
		if strings.Contains(got, "Snapshot saved to") {
			t.Errorf("small form snapshot unexpectedly auto-saved with max_inline=%v: %q", v, got)
		}
	}
	if got := callOKText(t, h, 200, "snapshot", map[string]any{}); strings.Contains(got, "Snapshot saved to") {
		t.Errorf("default max_inline unexpectedly auto-saved: %q", got)
	}
}

func TestSnapshotAutoSaveMode(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/many"})

	got := callOKText(t, h, 2, "snapshot", map[string]any{"max_inline": 1024})
	if !strings.Contains(got, "Snapshot saved to") {
		t.Fatalf("auto-save text = %q", got)
	}
	re := regexp.MustCompile(`Snapshot saved to (.+?) \(\d+ bytes\)`)
	m := re.FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("cannot parse auto-save path from %q", got)
	}
	path := m[1]
	rel, err := filepath.Rel(root, path)
	if err != nil || !strings.HasPrefix(filepath.ToSlash(rel), "snapshots/snap-") {
		t.Fatalf("auto-save path %q not under %s/snapshots", path, root)
	}
	if !regexp.MustCompile(`^snapshots/snap-\d+\.txt$`).MatchString(filepath.ToSlash(rel)) {
		t.Fatalf("auto-save filename = %q", rel)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Size() <= 1024 {
		t.Fatalf("auto-save size = %d, want >1024", st.Size())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `button "btn"`) {
		t.Fatalf("saved snapshot missing buttons: %.200s", data)
	}
	if runtime.GOOS != "windows" {
		if st.Mode().Perm() != 0o600 {
			t.Errorf("snapshot mode = %o, want 600", st.Mode().Perm())
		}
		if dst, err := os.Stat(filepath.Join(root, "snapshots")); err != nil || dst.Mode().Perm() != 0o700 {
			t.Errorf("snapshots dir mode: %v err=%v", dst, err)
		}
	}

	gotSaved := callOKText(t, h, 3, "snapshot", map[string]any{"save_to": "my/snap.txt"})
	if !strings.Contains(gotSaved, filepath.Join("my", "snap.txt")) && !strings.Contains(gotSaved, "my/snap.txt") {
		t.Fatalf("save_to text = %q", gotSaved)
	}
	full, err := os.ReadFile(filepath.Join(root, "my", "snap.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(full), `button "btn"`) {
		t.Fatalf("save_to content truncated: %d bytes", len(full))
	}
}

func TestSnapshotSaveToExclusiveAndOverwrite(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root, Overwrite: false})
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL + "/many"})
	callOKText(t, h, 2, "snapshot", map[string]any{"save_to": "same.txt"})
	path := filepath.Join(root, "same.txt")
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	callErrorText(t, h, 3, "snapshot", map[string]any{"save_to": "same.txt"})
	second, _ := os.ReadFile(path)
	if string(first) != string(second) {
		t.Fatal("failed save overwrote file")
	}
	callOKText(t, h, 4, "evaluate", map[string]any{"script": "document.body.insertAdjacentHTML('afterbegin', '<button>new node</button>')"})
	callErrorText(t, h, 5, "snapshot", map[string]any{"save_to": "same.txt"})
	third, _ := os.ReadFile(path)
	if string(first) != string(third) {
		t.Fatal("failed save overwrote file after DOM change")
	}
	if err := os.MkdirAll(filepath.Join(root, "snapshots"), 0o700); err != nil {
		t.Fatal(err)
	}
	callErrorText(t, h, 6, "snapshot", map[string]any{"save_to": "snapshots"})
	h.stop()

	h2, srvURL2 := newHarnessWith(t, Options{OutputDir: root, Overwrite: true})
	defer h2.stop()
	h2.initialize()
	callOKText(t, h2, 1, "navigate", map[string]any{"url": srvURL2 + "/many"})
	callOKText(t, h2, 2, "evaluate", map[string]any{"script": "document.body.insertAdjacentHTML('afterbegin', '<button>new node</button>')"})
	callOKText(t, h2, 3, "snapshot", map[string]any{"save_to": "same.txt"})
	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(updated) == string(first) || !strings.Contains(string(updated), "new node") {
		t.Fatal("overwrite did not update snapshot")
	}
}

func TestSnapshotSaveToSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink requires Developer Mode or admin on Windows: %v", err)
	}
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	callErrorText(t, h, 2, "snapshot", map[string]any{"save_to": "link/x.txt"})
	if _, err := os.Stat(filepath.Join(outside, "x.txt")); !os.IsNotExist(err) {
		t.Fatalf("outside file created: %v", err)
	}
}
