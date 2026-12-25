package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type uploadFixture struct {
	root    string
	outside string
	files   []string
	symlink string
}

func setupMCPUploadFixtures(t *testing.T) uploadFixture {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	for _, d := range []string{root, outside, filepath.Join(root, "subdir")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "ok.txt"), []byte("hello-upload"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret-content-xyz"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "huge.bin"), make([]byte, 10*1024*1024+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	var many []string
	for i := 1; i <= 21; i++ {
		p := filepath.Join(root, fmt.Sprintf("f%d.txt", i))
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		many = append(many, p)
	}
	symlink := filepath.Join(root, "link.txt")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), symlink); err != nil {
		symlink = ""
	}
	return uploadFixture{root: root, outside: outside, files: many, symlink: symlink}
}

func TestMCPUploadFileConfinement(t *testing.T) {
	fx := setupMCPUploadFixtures(t)
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir(), UploadRoots: []string{fx.root}})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	snap := callOKText(t, h, 2, "snapshot", map[string]any{})
	uploadRef := refFor(t, snap, `textbox "Upload"`)

	callOKText(t, h, 3, "upload_file", map[string]any{"ref": uploadRef, "paths": []any{filepath.Join(fx.root, "ok.txt")}})
	if got := callOKText(t, h, 4, "evaluate", map[string]any{"script": "document.getElementById('f').files.length"}); got != "1" {
		t.Fatalf("files.length = %q", got)
	}
	if got := callOKText(t, h, 5, "evaluate", map[string]any{"script": "document.getElementById('f').files[0].name"}); got != "ok.txt" {
		t.Fatalf("file name = %q", got)
	}
	if got := callOKText(t, h, 6, "evaluate", map[string]any{"script": "document.getElementById('f').files[0].text()"}); got != "hello-upload" {
		t.Fatalf("file text = %q", got)
	}

	type badCase struct {
		name   string
		paths  []any
		substr string
	}
	bad := []badCase{
		{"outside", []any{filepath.Join(fx.outside, "secret.txt")}, "outside upload root"},
		{"directory", []any{filepath.Join(fx.root, "subdir")}, "regular file"},
		{"too large", []any{filepath.Join(fx.root, "huge.bin")}, "too large"},
		{"too many", func() []any {
			out := make([]any, len(fx.files))
			for i, f := range fx.files {
				out[i] = f
			}
			return out
		}(), "too many"},
		{"denied", []any{filepath.Join(fx.root, ".env")}, "denied"},
	}
	if fx.symlink != "" {
		bad = append(bad, badCase{"symlink", []any{fx.symlink}, "outside upload root"})
	}
	for i, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			if resp := h.call(700+i, "evaluate", map[string]any{"script": "document.getElementById('f').value = ''"}); h.isError(resp) {
				t.Fatalf("clear input failed: %s", h.text(resp))
			}
			msg := callErrorText(t, h, 100+i, "upload_file", map[string]any{"ref": uploadRef, "paths": tc.paths})
			if !strings.Contains(msg, tc.substr) {
				t.Errorf("error %q does not contain %q", msg, tc.substr)
			}
			if got := callOKText(t, h, 200+i, "evaluate", map[string]any{"script": "document.getElementById('f').files.length"}); got != "0" {
				t.Errorf("files.length after rejection = %q, want 0", got)
			}
			if got := callOKText(t, h, 300+i, "evaluate", map[string]any{"script": "1+1"}); got != "2" {
				t.Errorf("server not alive: %q", got)
			}
		})
	}
}

func TestMCPDropConfinement(t *testing.T) {
	fx := setupMCPUploadFixtures(t)
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir(), UploadRoots: []string{fx.root}})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	callOKText(t, h, 2, "evaluate", map[string]any{"script": `() => {
		document.body.insertAdjacentHTML('afterbegin', '<button id="drop" style="width:100px;height:100px">Drop</button>');
		const d = document.getElementById('drop');
		window.__dropped = { files: 0, names: [], text: '' };
		const reset = () => { window.__dropped = { files: 0, names: [], text: '' }; };
		d.addEventListener('dragenter', e => e.preventDefault());
		d.addEventListener('dragover', e => e.preventDefault());
		d.addEventListener('drop', e => {
			e.preventDefault();
			window.__dropped = { files: e.dataTransfer.files.length, names: [...e.dataTransfer.files].map(f => f.name), text: e.dataTransfer.getData('text/plain') };
		});
		window.__resetDropped = reset;
		return true;
	}`})
	snap := callOKText(t, h, 3, "snapshot", map[string]any{})
	dropRef := refFor(t, snap, `button "Drop"`)

	callOKText(t, h, 4, "drop", map[string]any{"ref": dropRef, "files": []any{filepath.Join(fx.root, "ok.txt")}})
	raw := callOKText(t, h, 5, "evaluate", map[string]any{"script": "JSON.stringify(window.__dropped)"})
	var dropped struct {
		Files int      `json:"files"`
		Names []string `json:"names"`
		Text  string   `json:"text"`
	}
	if err := json.Unmarshal([]byte(raw), &dropped); err != nil {
		t.Fatal(err)
	}
	if dropped.Files != 1 || len(dropped.Names) != 1 || dropped.Names[0] != "ok.txt" {
		t.Fatalf("dropped = %+v", dropped)
	}

	type badCase struct {
		name   string
		files  []any
		substr string
	}
	bad := []badCase{
		{"outside", []any{filepath.Join(fx.outside, "secret.txt")}, "outside upload root"},
		{"directory", []any{filepath.Join(fx.root, "subdir")}, "regular file"},
		{"too large", []any{filepath.Join(fx.root, "huge.bin")}, "too large"},
		{"too many", func() []any {
			out := make([]any, len(fx.files))
			for i, f := range fx.files {
				out[i] = f
			}
			return out
		}(), "too many"},
		{"denied", []any{filepath.Join(fx.root, ".env")}, "denied"},
	}
	if fx.symlink != "" {
		bad = append(bad, badCase{"symlink", []any{fx.symlink}, "outside upload root"})
	}
	for i, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			callOKText(t, h, 700+i, "evaluate", map[string]any{"script": "window.__resetDropped()"})
			msg := callErrorText(t, h, 100+i, "drop", map[string]any{"ref": dropRef, "files": tc.files})
			if !strings.Contains(msg, tc.substr) {
				t.Errorf("error %q does not contain %q", msg, tc.substr)
			}
			got := callOKText(t, h, 200+i, "evaluate", map[string]any{"script": "window.__dropped.files"})
			if got != "0" {
				t.Errorf("dropped files after rejection = %q, want 0", got)
			}
		})
	}

	callOKText(t, h, 400, "evaluate", map[string]any{"script": "window.__resetDropped()"})
	callOKText(t, h, 401, "drop", map[string]any{"ref": dropRef, "text": "hello"})
	raw = callOKText(t, h, 402, "evaluate", map[string]any{"script": "JSON.stringify(window.__dropped)"})
	if err := json.Unmarshal([]byte(raw), &dropped); err != nil {
		t.Fatal(err)
	}
	if dropped.Files != 0 || dropped.Text != "hello" {
		t.Fatalf("text drop = %+v", dropped)
	}
}

func TestMCPDefaultUploadRoot(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	uploadDir := filepath.Join(cwd, "uploads")
	if err := os.MkdirAll(uploadDir, 0o700); err != nil {
		t.Fatal(err)
	}
	okFile := filepath.Join(uploadDir, "ok-default-test.txt")
	if err := os.WriteFile(okFile, []byte("default-root"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = os.Remove(okFile)
		_ = os.Remove(uploadDir)
	}()
	outside := filepath.Join(t.TempDir(), "outside-upload.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}

	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	snap := callOKText(t, h, 2, "snapshot", map[string]any{})
	uploadRef := refFor(t, snap, `textbox "Upload"`)
	callOKText(t, h, 3, "upload_file", map[string]any{"ref": uploadRef, "paths": []any{okFile}})
	if got := callOKText(t, h, 4, "evaluate", map[string]any{"script": "document.getElementById('f').files.length"}); got != "1" {
		t.Fatalf("files.length = %q, want 1", got)
	}
	callOKText(t, h, 5, "evaluate", map[string]any{"script": "document.getElementById('f').value = ''"})
	callErrorText(t, h, 6, "upload_file", map[string]any{"ref": uploadRef, "paths": []any{outside}})
	if got := callOKText(t, h, 7, "evaluate", map[string]any{"script": "document.getElementById('f').files.length"}); got != "0" {
		t.Fatalf("files.length after outside = %q, want 0", got)
	}
	callErrorText(t, h, 8, "drop", map[string]any{"ref": uploadRef, "files": []any{outside}})
}

func TestUploadAuditStderr(t *testing.T) {
	fx := setupMCPUploadFixtures(t)
	var audit bytes.Buffer
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir(), UploadRoots: []string{fx.root}, Stderr: &audit})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	snap := callOKText(t, h, 2, "snapshot", map[string]any{})
	uploadRef := refFor(t, snap, `textbox "Upload"`)
	outsidePath := filepath.Join(fx.outside, "secret.txt")
	callErrorText(t, h, 3, "upload_file", map[string]any{"ref": uploadRef, "paths": []any{outsidePath}})
	callErrorText(t, h, 4, "drop", map[string]any{"ref": uploadRef, "files": []any{outsidePath}})
	logged := audit.String()
	for _, want := range []string{"upload_file", "drop", outsidePath, "outside upload root"} {
		if !strings.Contains(logged, want) {
			t.Errorf("audit log %q missing %q", logged, want)
		}
	}
	if strings.Contains(logged, "secret-content-xyz") {
		t.Fatalf("audit log leaked file contents: %q", logged)
	}
	if got := callOKText(t, h, 5, "evaluate", map[string]any{"script": "1+1"}); got != "2" {
		t.Fatalf("server not alive: %q", got)
	}
}
