package kite

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/cdp"
)

func TestErrorTaxonomyHARRedirectScreenshotBoundsAndScopedFetch(t *testing.T) {
	// 1. N13: ClassifyError taxonomy
	if ke := ClassifyError(&cdp.Error{Code: -32000, Message: "Cannot find context with specified id"}); ke.Code != ErrCodeCDPError || !ke.Retryable {
		t.Fatalf("cdp.Error = %+v, want ErrCodeCDPError retryable=true", ke)
	}
	if ke := ClassifyError(errors.New("HTTP 429 rate limit exceeded")); ke.Code != ErrCodeRateLimited || !ke.Retryable {
		t.Fatalf("429 = %+v, want ErrCodeRateLimited retryable=true", ke)
	}
	if ke := ClassifyError(errors.New("xpath evaluation failed")); ke.Code == ErrCodePathRejected {
		t.Fatalf("xpath error misclassified as ErrCodePathRejected")
	}

	// 2. N13: HAR RedirectURL uses Location header
	harBytes, err := BuildHAR([]NetworkEntry{{
		URL:             "https://example.com/final",
		Method:          "GET",
		Status:          302,
		Redirects:       []RedirectHop{{URL: "https://example.com/start"}},
		ResponseHeaders: map[string]string{"Location": "https://example.com/next"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(harBytes), `"redirectURL": "https://example.com/next"`) {
		t.Fatalf("HAR redirectURL did not use Location header:\n%s", string(harBytes))
	}

	// 3. N13: CaptureScreenshot format validation
	var p Page
	if _, err := p.CaptureScreenshot(context.Background(), ScreenshotOptions{Format: "bmp"}); err == nil {
		t.Fatal("expected unsupported screenshot format 'bmp' error")
	}

	// 4. N19: Scoped Fetch.enable patterns
	scoped := fetchEnableParamsForRoutes([]routeRule{
		{pattern: "https://api.example.com/v1/*", resp: RouteResponse{ResourceType: "Fetch"}},
	})
	b, _ := json.Marshal(scoped)
	if !strings.Contains(string(b), `"urlPattern":"https://api.example.com/v1/*"`) || !strings.Contains(string(b), `"resourceType":"Fetch"`) {
		t.Fatalf("expected narrow Fetch.enable patterns, got %s", string(b))
	}
	fallback := fetchEnableParamsForRoutes([]routeRule{
		{pattern: "https://example.com/a?b=1"},
	})
	fb, _ := json.Marshal(fallback)
	if !strings.Contains(string(fb), `"urlPattern":"*"`) {
		t.Fatalf("expected fallback urlPattern '*' for '?' rule, got %s", string(fb))
	}
}

func TestReadLinkFidelityAndWithRefs(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '' +
			'<a href="/home" title="Home Title"><img src="/logo.png" alt="LogoAlt"></a> ' +
			'<a href="javascript:alert(1)">BadLink</a> ' +
			'<button id="act">Go</button>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}

	plain, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plain, "[LogoAlt](/home \"Home Title\")") {
		t.Fatalf("expected image-alt link with title, got %q", plain)
	}
	if strings.Contains(plain, "javascript:") {
		t.Fatalf("javascript: href should be neutralized, got %q", plain)
	}
	if strings.Contains(plain, "[ref=") {
		t.Fatalf("default Read should not emit refs: %q", plain)
	}

	withRefs, err := p.Read(ctx, ReadOptions{WithRefs: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(withRefs, "[ref=e") {
		t.Fatalf("Read(WithRefs: true) missing inline refs: %q", withRefs)
	}
}

func TestContentEditableSnapshotAndFill(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '<div id="ed" contenteditable="true" aria-label="Bio">old</div>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(snap.Tree, `textbox "Bio"`) {
		t.Fatalf("expected contenteditable in snapshot: %s", snap.Tree)
	}
	ref := refAfter(t, snap.Tree, `textbox "Bio"`)
	if err := p.Fill(ctx, ref, "new bio text"); err != nil {
		t.Fatalf("Fill on contenteditable failed: %v", err)
	}
	if v, _ := p.Eval(ctx, `document.getElementById('ed').innerText`); strings.TrimSpace(v.String()) != "new bio text" {
		t.Fatalf("contenteditable text = %q, want new bio text", v.String())
	}
}

func TestScopedSnapshotPreservesExistingRefs(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.innerHTML = '<button id="out">Outside</button><div id="box"><button id="in">Inside</button></div>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	full, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	outRef := refAfter(t, full.Tree, `button "Outside"`)

	scoped, err := p.Snapshot(ctx, SnapshotOptions{Selector: "#box"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(scoped.Tree, "Outside") || !strings.Contains(scoped.Tree, "Inside") {
		t.Fatalf("scoped tree unexpected: %s", scoped.Tree)
	}
	// Existing ref from outside the subtree must still be clickable.
	if err := p.Click(ctx, outRef); err != nil {
		t.Fatalf("existing ref %s broken after scoped snapshot: %v", outRef, err)
	}
}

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
