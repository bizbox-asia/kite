package kite

import (
	"context"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/internal/cdp"
)

func TestUnifiedRedactSecretsAndBuildHAR(t *testing.T) {
	cases := []struct {
		in      string
		notWant string
	}{
		{"https://alice:s3cr3t@example.com/a", "s3cr3t"},
		{"Authorization: Bearer tok_12345678", "tok_12345678"},
		{"Authorization: Basic dXNlcjpwYXNz", "dXNlcjpwYXNz"},
		{"?api_key=k123&pwd=my_pw&authorization=authval&cookie=cval", "my_pw"},
		{"token=sk-proj-abcdef123456", "sk-proj-abcdef123456"},
		{"ghp_1234567890abcdefghijklmnop", "ghp_1234567890abcdefghijklmnop"},
		{"AKIAIOSFODNN7EXAMPLE", "AKIAIOSFODNN7EXAMPLE"},
	}
	for _, tc := range cases {
		if got := RedactSecrets(tc.in); strings.Contains(got, tc.notWant) {
			t.Errorf("RedactSecrets(%q) leaked %q -> %q", tc.in, tc.notWant, got)
		}
		if got := RedactCredentials(tc.in); strings.Contains(got, tc.notWant) {
			t.Errorf("RedactCredentials(%q) leaked %q -> %q", tc.in, tc.notWant, got)
		}
	}

	// BuildHAR redacts sensitive headers by default, preserves when IncludeSecrets=true
	entries := []NetworkEntry{{
		URL:             "https://example.com/api?token=secret123",
		Method:          "GET",
		Status:          200,
		RequestHeaders:  map[string]string{"Authorization": "Bearer secret_tok", "Cookie": "sid=xyz"},
		ResponseHeaders: map[string]string{"Set-Cookie": "sid=abc; HttpOnly"},
	}}
	redactedHAR, err := BuildHAR(entries)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(redactedHAR), "secret_tok") || strings.Contains(string(redactedHAR), "sid=xyz") || strings.Contains(string(redactedHAR), "sid=abc") {
		t.Fatalf("BuildHAR leaked sensitive headers:\n%s", string(redactedHAR))
	}
	rawHAR, err := BuildHAR(entries, HAROptions{IncludeSecrets: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawHAR), "secret_tok") {
		t.Fatalf("BuildHAR with IncludeSecrets=true should preserve token:\n%s", string(rawHAR))
	}

	// cdp.Dial error must redact query token in wsURL
	_, dialErr := cdp.Dial(context.Background(), "ws://127.0.0.1:1/devtools/browser?token=supersecret99")
	if dialErr == nil || strings.Contains(dialErr.Error(), "supersecret99") {
		t.Fatalf("cdp.Dial leaked wsURL token: %v", dialErr)
	}
}
