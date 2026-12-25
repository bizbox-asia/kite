package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setupUploadFixtures(t *testing.T) (base, rootA, rootB, outside string) {
	t.Helper()
	base = t.TempDir()
	rootA = filepath.Join(base, "rootA")
	rootB = filepath.Join(base, "rootB")
	outside = filepath.Join(base, "outside")
	for _, d := range []string{rootA, rootB, outside, filepath.Join(rootA, "subdir")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite := func(path string, size int) {
		t.Helper()
		if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(rootA, "ok.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootA, "subdir", "inner.txt"), []byte("inner"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootB, "other.txt"), []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustWrite(filepath.Join(rootA, "huge.bin"), maxUploadBytes+1)
	mustWrite(filepath.Join(rootA, "exact10mb.bin"), maxUploadBytes)
	for i := 1; i <= 20; i++ {
		mustWrite(filepath.Join(rootA, fmt.Sprintf("f%d.txt", i)), i)
	}
	for _, name := range []string{"id_rsa", ".env", "Login Data", "Cookies", "cert.pem"} {
		if err := os.WriteFile(filepath.Join(rootA, name), []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(rootA, "link.txt"))
	_ = os.Symlink(filepath.Join(rootA, "ok.txt"), filepath.Join(rootA, "alias.txt"))
	return
}

func TestResolveUploadFilesRejectTable(t *testing.T) {
	_, rootA, _, outside := setupUploadFixtures(t)
	tooMany := make([]string, 21)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("f%d.txt", i%20+1)
	}
	cases := []struct {
		name   string
		paths  []string
		substr string
	}{
		{"empty list", nil, "no files"},
		{"outside absolute", []string{filepath.Join(outside, "secret.txt")}, "outside upload root"},
		{"relative escape", []string{"../outside/secret.txt"}, "outside upload root"},
		{"directory", []string{"subdir"}, "regular file"},
		{"empty path", []string{""}, "empty"},
		{"nul path", []string{"a\x00b"}, "NUL"},
		{"too large", []string{"huge.bin"}, "too large"},
		{"too many", tooMany, "too many"},
		{"id_rsa", []string{"id_rsa"}, "denied"},
		{"dotenv", []string{".env"}, "denied"},
		{"login data", []string{"Login Data"}, "denied"},
		{"cookies", []string{"Cookies"}, "denied"},
		{"pem", []string{"cert.pem"}, "denied"},
	}
	if _, err := os.Lstat(filepath.Join(rootA, "link.txt")); err == nil {
		cases = append(cases, struct {
			name   string
			paths  []string
			substr string
		}{"symlink escape", []string{"link.txt"}, "outside upload root"})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveUploadFiles([]string{rootA}, tc.paths)
			if err == nil {
				t.Fatalf("ResolveUploadFiles succeeded with %v, want error", got)
			}
			if !strings.Contains(err.Error(), tc.substr) {
				t.Fatalf("error %q does not contain %q", err, tc.substr)
			}
			if len(got) != 0 {
				t.Fatalf("got %v, want empty slice", got)
			}
		})
	}
}

func TestResolveUploadFilesHappyPath(t *testing.T) {
	_, rootA, rootB, _ := setupUploadFixtures(t)
	got, err := ResolveUploadFiles([]string{rootA}, []string{"ok.txt"})
	if err != nil || len(got) != 1 || got[0] != filepath.Join(rootA, "ok.txt") {
		t.Fatalf("relative ok = %v err=%v", got, err)
	}
	got, err = ResolveUploadFiles([]string{rootA}, []string{filepath.Join(rootA, "ok.txt")})
	if err != nil || len(got) != 1 || got[0] != filepath.Join(rootA, "ok.txt") {
		t.Fatalf("absolute ok = %v err=%v", got, err)
	}
	got, err = ResolveUploadFiles([]string{rootA}, []string{"exact10mb.bin"})
	if err != nil || len(got) != 1 {
		t.Fatalf("exact 10MiB = %v err=%v", got, err)
	}
	all := make([]string, 20)
	for i := range all {
		all[i] = fmt.Sprintf("f%d.txt", i+1)
	}
	if got, err = ResolveUploadFiles([]string{rootA}, all); err != nil || len(got) != 20 {
		t.Fatalf("20 files = %d err=%v", len(got), err)
	}
	if _, err = ResolveUploadFiles([]string{rootA, rootB}, []string{"other.txt"}); err == nil {
		t.Fatal("relative path must resolve against the first root only")
	}
	got, err = ResolveUploadFiles([]string{rootA, rootB}, []string{filepath.Join(rootB, "other.txt")})
	if err != nil || len(got) != 1 || got[0] != filepath.Join(rootB, "other.txt") {
		t.Fatalf("second root = %v err=%v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(rootA, "alias.txt")); err == nil {
		got, err = ResolveUploadFiles([]string{rootA}, []string{"alias.txt"})
		if err != nil || len(got) != 1 || got[0] != filepath.Join(rootA, "ok.txt") {
			t.Fatalf("alias = %v err=%v", got, err)
		}
	}
}

func TestResolveUploadFilesDefaultRoot(t *testing.T) {
	base := t.TempDir()
	t.Chdir(base)
	if err := os.MkdirAll(filepath.Join(base, "uploads"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "uploads", "ok.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "not-uploads.txt"), []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveUploadFiles(nil, []string{"ok.txt"})
	if err != nil || len(got) != 1 || got[0] != filepath.Join(base, "uploads", "ok.txt") {
		t.Fatalf("default root ok = %v err=%v", got, err)
	}
	if _, err := ResolveUploadFiles(nil, []string{filepath.Join(base, "not-uploads.txt")}); err == nil || !strings.Contains(err.Error(), "outside upload root") {
		t.Fatalf("default root reject err = %v", err)
	}
	if _, err := ResolveUploadFiles(nil, []string{"not-uploads.txt"}); err == nil {
		t.Fatal("relative path missing from first root should be rejected")
	}
}

func TestDownloadTrackingLifecycle(t *testing.T) {
	b := &Browser{
		downloads:   map[string]*DownloadEntry{},
		downloadDir: filepath.Join(t.TempDir(), "dl"),
	}
	b.recordDownloadBegin("s1", json.RawMessage(`{"guid":"g1","url":"https://example.com/a.zip","suggestedFilename":"a.zip"}`))
	list := b.Downloads()
	if len(list) != 1 || list[0].GUID != "g1" || list[0].State != "inProgress" {
		t.Fatalf("Downloads after begin = %+v", list)
	}
	b.recordDownloadProgress(json.RawMessage(`{"guid":"g1","state":"completed","receivedBytes":128,"totalBytes":128}`))
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got, err := b.WaitDownload(ctx, time.Second)
	if err != nil {
		t.Fatalf("WaitDownload failed: %v", err)
	}
	if got.State != "completed" || got.Path != filepath.Join(b.downloadDir, "a.zip") || got.ReceivedBytes != 128 {
		t.Fatalf("WaitDownload = %+v", got)
	}
}

func TestHiddenFileInputAndChooser(t *testing.T) {
	root := t.TempDir()
	okFile := filepath.Join(root, "ok.txt")
	if err := os.WriteFile(okFile, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html>
			<input id="hid" type="file" style="display:none">
			<button id="btn" onclick="document.getElementById('hid').click()">Choose</button>`)
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	b.SetUploadRoots(root)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetFilesBySelector(ctx, "#hid", []string{okFile}); err != nil {
		t.Fatalf("SetFilesBySelector failed: %v", err)
	}
	v, err := p.Eval(ctx, `document.getElementById('hid').files[0].name`)
	if err != nil || v.String() != "ok.txt" {
		t.Fatalf("hidden input file = %q err=%v", v.String(), err)
	}

	// Reset and test file chooser interception via button click.
	if _, err := p.Eval(ctx, `document.getElementById('hid').value = ''`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var btnRef string
	for _, n := range snap.Nodes {
		if n.Role == "button" && n.Name == "Choose" {
			btnRef = n.Ref
			break
		}
	}
	if btnRef == "" {
		t.Fatalf("Choose button not found in snapshot: %+v", snap.Nodes)
	}
	if err := p.SetFilesViaChooser(ctx, btnRef, []string{okFile}); err != nil {
		t.Fatalf("SetFilesViaChooser failed: %v", err)
	}
	v, err = p.Eval(ctx, `document.getElementById('hid').files[0].name`)
	if err != nil || v.String() != "ok.txt" {
		t.Fatalf("chooser input file = %q err=%v", v.String(), err)
	}
}
