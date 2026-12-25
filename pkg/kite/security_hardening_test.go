package kite

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
