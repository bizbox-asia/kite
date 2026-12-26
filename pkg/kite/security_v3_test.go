package kite

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/internal/launcher"
)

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
