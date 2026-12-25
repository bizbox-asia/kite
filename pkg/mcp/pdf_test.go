package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestValidatePDFFileName(t *testing.T) {
	valid := map[string]string{
		"x":                      "x.pdf",
		"x.pdf":                  "x.pdf",
		"x.PDF":                  "x.pdf",
		"report_2026-12-24.pdf":  "report_2026-12-24.pdf",
		strings.Repeat("a", 100): strings.Repeat("a", 100) + ".pdf",
	}
	for in, want := range valid {
		got, err := validatePDFFileName(in)
		if err != nil || got != want {
			t.Errorf("validatePDFFileName(%q) = %q, %v; want %q, nil", in, got, err, want)
		}
	}
	invalid := []string{
		"", ".", "..", "../x.pdf", `..\x.pdf`, "sub/x.pdf", `sub\x.pdf`,
		"/etc/x.pdf", `C:\temp\x.pdf`, `\\server\share\x.pdf`,
		"NUL", "CON.pdf", "CON.txt", "COM1.pdf", "LPT9.txt", "x.bat", "x.ps1",
		"x.json", "x.txt", "x.exe", "x:stream.pdf", "x.", "x ", "a\nb.pdf",
		"a\x00b.pdf", strings.Repeat("a", 101) + ".pdf",
	}
	for _, in := range invalid {
		got, err := validatePDFFileName(in)
		if err == nil {
			t.Errorf("validatePDFFileName(%q) = %q, nil; want error", in, got)
		}
		if got != "" {
			t.Errorf("validatePDFFileName(%q) returned %q on error", in, got)
		}
	}
}

func TestMCPPDFSanitizeHappyPath(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})

	got := callOKText(t, h, 2, "pdf", map[string]any{"file_path": "out", "file_name": "x"})
	if !strings.Contains(got, filepath.Join("out", "x.pdf")) && !strings.Contains(got, "out/x.pdf") && !strings.Contains(got, `out\x.pdf`) {
		t.Fatalf("pdf output text = %q", got)
	}
	path := filepath.Join(root, "out", "x.pdf")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 4 || string(data[:4]) != "%PDF" {
		t.Fatalf("PDF header = %q", data[:min(4, len(data))])
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
			t.Errorf("pdf mode = %o, want 600", st.Mode().Perm())
		}
	}
	if _, err := os.Stat(filepath.Join(root, "out", "x.bat")); !os.IsNotExist(err) {
		t.Fatalf("x.bat exists: %v", err)
	}

	got = callOKText(t, h, 3, "pdf", map[string]any{"file_path": "out", "file_name": "report.pdf"})
	if !strings.Contains(got, "report.pdf") {
		t.Fatalf("pdf report output = %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "out", "report.pdf")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "out", "report.pdf.pdf")); !os.IsNotExist(err) {
		t.Fatalf("report.pdf.pdf exists: %v", err)
	}
}

func TestMCPPDFSanitizeFileNameTable(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	if err := os.MkdirAll(filepath.Join(root, "out"), 0o700); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadDir(filepath.Join(root, "out"))
	names := []string{
		"../x.pdf", `..\x.pdf`, "sub/x.pdf", `sub\x.pdf`, "/etc/x.pdf",
		`C:\temp\x.pdf`, `\\server\share\x.pdf`, "NUL", "CON.pdf", "CON.txt",
		"x.bat", "x.ps1", "x.json", "x:stream.pdf", ".", "..", "", "x.", "x ",
		"a\nb.pdf", "a\x00b.pdf", strings.Repeat("a", 101) + ".pdf",
	}
	for i, name := range names {
		msg := callErrorText(t, h, 10+i, "pdf", map[string]any{"file_path": "out", "file_name": name})
		if !strings.Contains(msg, "file_name") && !strings.Contains(strings.ToLower(msg), "invalid") {
			t.Errorf("file_name %q error = %q", name, msg)
		}
		after, _ := os.ReadDir(filepath.Join(root, "out"))
		if len(after) != len(before) {
			t.Fatalf("file created for rejected name %q: before=%d after=%d", name, len(before), len(after))
		}
		if alive := callOKText(t, h, 1000+i, "evaluate", map[string]any{"script": "1+1"}); alive != "2" {
			t.Fatalf("server not alive after %q: %q", name, alive)
		}
	}
}

func TestMCPPDFSanitizeFilePathTable(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	badPaths := []string{"../escape", `..\escape`, "sub/../../escape", "/tmp/escape", `C:\Windows\Temp`, `\\server\share`, "NUL", "CON", "x:stream"}
	for i, dir := range badPaths {
		msg := callErrorText(t, h, 10+i, "pdf", map[string]any{"file_path": dir, "file_name": "x"})
		if !strings.Contains(strings.ToLower(msg), "invalid") && !strings.Contains(strings.ToLower(msg), "escape") && !strings.Contains(strings.ToLower(msg), "absolute") {
			t.Errorf("file_path %q error = %q", dir, msg)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(root), "escape")); !os.IsNotExist(err) {
			t.Fatalf("outside escape dir created: %v", err)
		}
	}
	if got := callOKText(t, h, 100, "pdf", map[string]any{"file_path": "", "file_name": "x"}); !strings.Contains(got, "x.pdf") {
		t.Fatalf("empty file_path output = %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "pdfs", "x.pdf")); err != nil {
		t.Fatalf("default pdfs file: %v", err)
	}
}

func TestMCPPDFDefaults(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	got := callOKText(t, h, 2, "pdf", map[string]any{})
	if !strings.Contains(got, "Saved to") {
		t.Fatalf("pdf default = %q", got)
	}
	entries, err := os.ReadDir(filepath.Join(root, "pdfs"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`^page-\d+\.pdf$`)
	found := ""
	for _, e := range entries {
		if re.MatchString(e.Name()) {
			found = e.Name()
		}
	}
	if found == "" {
		t.Fatalf("no default pdf in %v", entries)
	}
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(filepath.Join(root, "pdfs", found))
		if st.Mode().Perm() != 0o600 {
			t.Errorf("default pdf mode = %o, want 600", st.Mode().Perm())
		}
	}
	for _, tool := range listTools(t, h, 3) {
		if tool["name"] != "pdf" {
			continue
		}
		schema, _ := tool["inputSchema"].(map[string]any)
		if req, ok := schema["required"]; ok {
			b, _ := json.Marshal(req)
			raw := string(b)
			if strings.Contains(raw, "file_path") || strings.Contains(raw, "file_name") {
				t.Fatalf("pdf schema still requires file_path/file_name: %s", raw)
			}
		}
	}
}

func TestMCPPDFOverwritePolicy(t *testing.T) {
	root := t.TempDir()
	h, srvURL := newHarnessWith(t, Options{OutputDir: root})
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srvURL})
	callOKText(t, h, 2, "pdf", map[string]any{"file_path": "out", "file_name": "dup"})
	path := filepath.Join(root, "out", "dup.pdf")
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	callErrorText(t, h, 3, "pdf", map[string]any{"file_path": "out", "file_name": "dup"})
	second, _ := os.ReadFile(path)
	if string(first) != string(second) {
		t.Fatal("failed overwrite changed file")
	}
	h.stop()

	h2, srvURL2 := newHarnessWith(t, Options{OutputDir: root, Overwrite: true})
	defer h2.stop()
	h2.initialize()
	callOKText(t, h2, 1, "navigate", map[string]any{"url": srvURL2})
	callOKText(t, h2, 2, "evaluate", map[string]any{"script": "document.body.innerHTML = '<h1>changed pdf content</h1>'"})
	callOKText(t, h2, 3, "pdf", map[string]any{"file_path": "out", "file_name": "dup"})
	third, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(third) == string(first) {
		t.Fatal("overwrite did not change PDF content")
	}
	if len(third) < 4 || string(third[:4]) != "%PDF" {
		t.Fatal("overwritten file is not a PDF")
	}
}
