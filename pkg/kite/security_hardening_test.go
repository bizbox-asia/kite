package kite

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
)

func TestEvalInfiniteLoopTerminates(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base)
	if err != nil {
		t.Fatal(err)
	}

	loopCtx, loopCancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer loopCancel()
	_, err = p.Eval(loopCtx, "(() => { while (true) {} })()")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}

	// Renderer must recover immediately thanks to Runtime.terminateExecution.
	afterCtx, afterCancel := context.WithTimeout(ctx, 2*time.Second)
	defer afterCancel()
	v, err := p.Eval(afterCtx, "1 + 1")
	if err != nil {
		t.Fatalf("Eval after terminated loop failed (renderer wedged): %v", err)
	}
	if v.String() != "2" {
		t.Fatalf("got %q, want 2", v.String())
	}
}

func TestGrepUsesGoRE2(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
		  <p>AlphaToken123</p>
		  <p>aaaaaaaaaaaaaaaaaaaaaaaaaaaaab</p>
		</body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	// Go RE2 inline flag syntax (?i) is invalid in JS RegExp, proving Go RE2 is used.
	hits, err := p.Grep(ctx, "(?i)alphatoken\\d+", GrepOptions{Regex: true})
	if err != nil {
		t.Fatalf("RE2 grep err=%v", err)
	}
	if len(hits) != 1 || !strings.Contains(hits[0], "AlphaToken123") {
		t.Fatalf("unexpected grep hits: %+v", hits)
	}

	// Classic catastrophic backtracking pattern must finish rapidly in linear time.
	start := time.Now()
	_, err = p.Grep(ctx, "(a+)+$", GrepOptions{Regex: true})
	if err != nil {
		t.Fatalf("ReDoS pattern err=%v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("grep took %s, expected linear-time RE2", elapsed)
	}
}

func TestLoadStateEnvelopeValidation(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	badVersion := filepath.Join(dir, "badver.json")
	if err := os.WriteFile(badVersion, []byte(`{"version":99,"origins":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.LoadState(ctx, badVersion); err == nil {
		t.Fatal("expected error for unsupported state version 99")
	}

	badOrigin := filepath.Join(dir, "badorigin.json")
	if err := os.WriteFile(badOrigin, []byte(`{"origins":[{"origin":"file:///etc/passwd"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.LoadState(ctx, badOrigin); err == nil {
		t.Fatal("expected error for non-http(s) origin in state file")
	}
}

func TestSecurityV3RedactionAtomicWriteUploadsAndFlags(t *testing.T) {
	// 1. Extended RedactSecrets patterns
	cases := []struct {
		in      string
		notWant string
	}{
		{`{"token":"tok_abc12345","password":"pw123","api_key":"k999"}`, "tok_abc12345"},
		{`{"client_secret":"cs_xyz987"}`, "cs_xyz987"},
		{`eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c`, "SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"},
		{`xoxb-1234567890-abcdef`, "1234567890-abcdef"},
		{`glpat-abcdefghij123456`, "abcdefghij123456"},
		{`sk_live_abcdefghij123456`, "abcdefghij123456"},
	}
	for _, tc := range cases {
		if got := RedactSecrets(tc.in); strings.Contains(got, tc.notWant) {
			t.Errorf("RedactSecrets(%q) leaked %q -> %q", tc.in, tc.notWant, got)
		}
	}

	// 2. BuildHAR redacts PostData, Body, and redirectURL
	harBytes, err := BuildHAR([]NetworkEntry{{
		URL:             "https://example.com/auth",
		Method:          "POST",
		Status:          302,
		PostData:        `{"password":"my-secret-pw"}`,
		Body:            `{"access_token":"resp-tok-123"}`,
		ResponseHeaders: map[string]string{"Location": "https://example.com/cb?token=loc-secret"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	harStr := string(harBytes)
	for _, leak := range []string{"my-secret-pw", "resp-tok-123", "loc-secret"} {
		if strings.Contains(harStr, leak) {
			t.Fatalf("BuildHAR leaked %q:\n%s", leak, harStr)
		}
	}

	// 3. writeFileAtomic0600
	dst := filepath.Join(t.TempDir(), "sub", "out.txt")
	if err := writeFileAtomic0600(dst, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic0600(dst, []byte("world")); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dst)
	if string(got) != "world" {
		t.Fatalf("writeFileAtomic0600 content = %q, want world", string(got))
	}
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(dst)
		if st.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %o, want 0600", st.Mode().Perm())
		}
	}

	// 4. deniedUploadBase
	for _, base := range []string{"id_ed25519", "id_ecdsa", ".env.local", "tls.key", "cert.pfx", ".npmrc", "credentials", "Web Data"} {
		if !deniedUploadBase(base) {
			t.Errorf("deniedUploadBase(%q) = false, want true", base)
		}
	}

	// 5. launcher.ValidateExtraArgs
	for _, flag := range []string{"--no-sandbox", "--ignore-certificate-errors", "--host-resolver-rules=MAP * 127.0.0.1", "--proxy-pac-url=http://x"} {
		if err := launcher.ValidateExtraArgs([]string{flag}, false); err == nil {
			t.Errorf("ValidateExtraArgs(%q, false) = nil, want error", flag)
		}
	}
}
