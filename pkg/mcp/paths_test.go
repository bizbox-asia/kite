package mcp

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func pathPolicyPayloads() []string {
	return []string{
		"../escape",
		`..\escape`,
		"sub/../../escape",
		"/etc/passwd",
		`\Windows\win.ini`,
		`C:\Windows\Temp\x.txt`,
		`\\server\share\x.txt`,
		`\\?\C:\Windows\x.txt`,
		"NUL",
		"CON",
		"CON.txt",
		"con.json",
		"PRN.txt",
		"AUX",
		"COM1.log",
		"LPT9",
		"x:stream",
		"a\x00b",
		"a\nb",
		"x.",
		"x ",
		strings.Repeat("a", 300),
	}
}

func TestPathPolicyRejectOutputTable(t *testing.T) {
	root := t.TempDir()
	policy := PathPolicy{Root: root}
	for _, payload := range pathPolicyPayloads() {
		got, err := policy.OutputPath(payload)
		if err == nil {
			t.Errorf("OutputPath(%q) succeeded with %q, want error", payload, got)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, "invalid") && !strings.Contains(msg, "absolute") &&
			!strings.Contains(msg, "escape") && !strings.Contains(msg, "reserved") &&
			!strings.Contains(msg, "too long") {
			t.Errorf("OutputPath(%q) error %q has no reason", payload, msg)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("root not empty after rejected paths: %v", entries)
	}
}

func TestPathPolicyHappyPathModes(t *testing.T) {
	root := t.TempDir()
	policy := PathPolicy{Root: root}
	abs, err := policy.OutputPath("a/b/c.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(abs, root) {
		t.Fatalf("path %q not under root %q", abs, root)
	}
	if _, err := os.Stat(filepath.Join(root, "a")); !os.IsNotExist(err) {
		t.Fatalf("OutputPath created a directory: %v", err)
	}
	written, err := policy.WriteFile("a/b/c.txt", []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if written != abs {
		t.Fatalf("written path = %q, want %q", written, abs)
	}
	data, err := os.ReadFile(abs)
	if err != nil || string(data) != "hello" {
		t.Fatalf("content = %q err=%v", data, err)
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(abs)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Errorf("file mode = %o, want 600", st.Mode().Perm())
		}
		for _, dir := range []string{"a", "a/b"} {
			dst, err := os.Stat(filepath.Join(root, dir))
			if err != nil {
				t.Fatal(err)
			}
			if dst.Mode().Perm() != 0o700 {
				t.Errorf("dir %s mode = %o, want 700", dir, dst.Mode().Perm())
			}
		}
	}
	plain, err := policy.OutputPath("plain.txt")
	if err != nil || !strings.HasSuffix(plain, "plain.txt") {
		t.Fatalf("plain path = %q err=%v", plain, err)
	}
}

func TestPathPolicyOverwrite(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "exists.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	policy := PathPolicy{Root: root}
	if _, err := policy.WriteFile("exists.txt", []byte("new")); err == nil {
		t.Fatal("overwrite=false should fail for existing file")
	}
	data, _ := os.ReadFile(filepath.Join(root, "exists.txt"))
	if string(data) != "old" {
		t.Fatalf("content changed: %q", data)
	}
	policy.AllowOverwrite = true
	if _, err := policy.WriteFile("exists.txt", []byte("new")); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(root, "exists.txt"))
	if string(data) != "new" {
		t.Fatalf("content = %q, want new", data)
	}
}

func TestPathPolicySymlinkEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink requires Developer Mode or admin on Windows: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "linkfile")); err != nil {
		t.Skipf("symlink requires Developer Mode or admin on Windows: %v", err)
	}
	policy := PathPolicy{Root: root}
	if _, err := policy.OutputPath("link/x.txt"); err == nil {
		t.Fatal("OutputPath through escaping symlink should fail")
	}
	if _, err := policy.ReadPath("linkfile"); err == nil {
		t.Fatal("ReadPath through escaping symlink should fail")
	}
	if _, err := os.Stat(filepath.Join(outside, "x.txt")); !os.IsNotExist(err) {
		t.Fatalf("outside file was created: %v", err)
	}
}

func TestPathPolicyReadPath(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "readme.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "some"), 0o700); err != nil {
		t.Fatal(err)
	}
	policy := PathPolicy{Root: root}
	for _, payload := range pathPolicyPayloads() {
		if _, err := policy.ReadPath(payload); err == nil {
			t.Errorf("ReadPath(%q) should fail", payload)
		}
	}
	abs, err := policy.ReadPath("readme.txt")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(abs); err != nil || string(data) != "hello" {
		t.Fatalf("read = %q err=%v", data, err)
	}
	if _, err := policy.ReadPath("missing.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing read err = %v, want os.ErrNotExist", err)
	}
	if _, err := policy.ReadPath("some"); err == nil {
		t.Fatal("directory read should fail")
	}
}

func TestPathPolicyReservedNames(t *testing.T) {
	root := t.TempDir()
	policy := PathPolicy{Root: root}
	longPath := strings.Repeat("abc/", 300) + "x"
	payloads := []string{
		"con", "CON.txt", "nul.json", "COM1", "LPT9.log", "aux", "prn",
		"x:stream", "sub/CON/x", "trailing.", "trailing ", "a\tb", "a\nb",
		"a\x00b", strings.Repeat("a", 256), longPath,
	}
	for _, payload := range payloads {
		if _, err := policy.OutputPath(payload); err == nil {
			t.Errorf("OutputPath(%q) should fail", payload)
		}
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Fatalf("filesystem was touched: %v", entries)
	}
}

func TestPathPolicyAllowAbsoluteWithinRoot(t *testing.T) {
	root := t.TempDir()
	policy := PathPolicy{Root: root}
	abs := filepath.Join(root, "abs.txt")
	if _, err := policy.OutputPath(abs); err == nil {
		t.Fatal("absolute path should be rejected by default")
	}
	policy.AllowAbsolute = true
	written, err := policy.WriteFile(abs, []byte("ok"))
	if err != nil {
		t.Fatal(err)
	}
	if written != abs {
		t.Fatalf("written = %q, want %q", written, abs)
	}
	outside := filepath.Join(filepath.Dir(root), "outside.txt")
	if _, err := policy.OutputPath(outside); err == nil {
		t.Fatal("absolute path outside root should be rejected even when AllowAbsolute is true")
	}
}

func TestPathPolicyWriteFileAtomicAndNoTempLeftover(t *testing.T) {
	root := t.TempDir()
	p := PathPolicy{Root: root, AllowOverwrite: true}
	if _, err := p.WriteFile("sub/a.txt", []byte("first")); err != nil {
		t.Fatal(err)
	}
	if _, err := p.WriteFile("sub/a.txt", []byte("second")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "sub", "a.txt"))
	if err != nil || string(got) != "second" {
		t.Fatalf("got %q err=%v", string(got), err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "sub"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "a.txt" {
		t.Fatalf("unexpected entries in sub dir: %+v err=%v", entries, err)
	}
}

func TestPathPolicyWriteFileNoOverwriteConcurrent(t *testing.T) {
	root := t.TempDir()
	p := PathPolicy{Root: root, AllowOverwrite: false}
	const workers = 16
	var okCount atomic.Int32
	var existCount atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			<-start
			_, err := p.WriteFile("race.txt", []byte{byte('A' + id)})
			if err == nil {
				okCount.Add(1)
				return
			}
			if errors.Is(err, fs.ErrExist) {
				existCount.Add(1)
				return
			}
			t.Errorf("unexpected error: %v", err)
		}(i)
	}
	close(start)
	wg.Wait()
	if okCount.Load() != 1 {
		t.Fatalf("expected exactly 1 successful exclusive write, got %d", okCount.Load())
	}
	if existCount.Load() != workers-1 {
		t.Fatalf("expected %d fs.ErrExist errors, got %d", workers-1, existCount.Load())
	}
}
