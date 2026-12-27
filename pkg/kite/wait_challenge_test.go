package kite

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newChallengeWaitServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/persistent", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, "<!doctype html><html><head><meta charset=\"utf-8\"><title>Verify</title></head><body>Vui lòng xác minh bạn là người dùng thật</body></html>")
	})
	mux.HandleFunc("/cleared", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Verify</title></head><body>
<div id="gate">Vui lòng xác minh bạn là người dùng thật</div>
<script>setTimeout(() => { document.getElementById('gate').remove(); const d = document.createElement('div'); d.id = 'app'; d.textContent = 'Ready'; document.body.appendChild(d); }, 400);</script>
</body></html>`)
	})
	return httptest.NewServer(mux)
}

func TestWaitFailOnChallengeAbortsFast(t *testing.T) {
	srv := newChallengeWaitServer(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/persistent")
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	err = p.Wait(ctx, WaitOptions{Selector: "#app", FailOnChallenge: true, Timeout: 10 * time.Second})
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("wait succeeded, want challenge error")
	}
	if elapsed >= 2*time.Second {
		t.Fatalf("wait took %s, want < 2s", elapsed)
	}
	var ke *KiteError
	if !errors.As(err, &ke) {
		t.Fatalf("error = %T (%v), want *KiteError", err, err)
	}
	if ke.Code != ErrCodeChallengeRequired {
		t.Fatalf("code = %q, want %q", ke.Code, ErrCodeChallengeRequired)
	}
	if ke.Provider != ChallengeProviderGenericVerification || ke.Kind != ChallengeKindCaptcha {
		t.Fatalf("provider/kind = %q/%q, want %q/%q", ke.Provider, ke.Kind, ChallengeProviderGenericVerification, ChallengeKindCaptcha)
	}
	if !strings.Contains(strings.ToLower(ke.Hint), "human") {
		t.Fatalf("hint = %q, want a human handoff hint", ke.Hint)
	}
}

func TestWaitResumesWhenChallengeClears(t *testing.T) {
	srv := newChallengeWaitServer(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/cleared")
	if err != nil {
		t.Fatal(err)
	}

	if err := p.Wait(ctx, WaitOptions{Selector: "#app", Timeout: 5 * time.Second}); err != nil {
		t.Fatalf("wait after cleared challenge: %v", err)
	}
}

func TestWaitTimeoutOnPersistentChallengeReportsChallenge(t *testing.T) {
	srv := newChallengeWaitServer(t)
	defer srv.Close()
	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/persistent")
	if err != nil {
		t.Fatal(err)
	}

	err = p.Wait(ctx, WaitOptions{Selector: "#app", Timeout: 300 * time.Millisecond})
	var ke *KiteError
	if !errors.As(err, &ke) {
		t.Fatalf("error = %T (%v), want *KiteError", err, err)
	}
	if ke.Code != ErrCodeChallengeRequired {
		t.Fatalf("code = %q, want challenge_required", ke.Code)
	}
	if ke.Provider == "" || ke.Kind == "" || ke.Hint == "" {
		t.Fatalf("challenge error missing provider/kind/hint: %+v", ke)
	}
}
