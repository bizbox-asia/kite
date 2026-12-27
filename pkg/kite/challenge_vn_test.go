package kite

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDetectChallengeVietnameseMarkers(t *testing.T) {
	mux := http.NewServeMux()
	page := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = fmt.Fprintf(w, "<!doctype html><html><head><meta charset=\"utf-8\"><title>%s</title></head><body>%s</body></html>", "Verify", body)
		}
	}
	mux.HandleFunc("/vn-text", page("Vui lòng xác minh bạn là người dùng thật"))
	mux.HandleFunc("/vn-slider", page(`<div class="slider-verify"><span>Kéo để xác minh</span></div>`))
	mux.HandleFunc("/article", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprintf(w, "<!doctype html><html><head><meta charset=\"utf-8\"><title>Account guide</title></head><body><p>%s</p></body></html>",
			strings.Repeat("Nội dung bài viết hướng dẫn cách xác minh tài khoản. ", 80))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL+"/vn-text")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		path     string
		want     bool
		provider string
	}{
		{"/vn-text", true, ChallengeProviderGenericVerification},
		{"/vn-slider", true, ChallengeProviderGenericVerification},
		{"/article", false, ""},
	} {
		if err := p.Navigate(ctx, srv.URL+tc.path); err != nil {
			t.Fatal(err)
		}
		rep, err := p.DetectChallenge(ctx)
		if err != nil {
			t.Fatalf("%s: %v", tc.path, err)
		}
		if rep.Detected != tc.want {
			t.Fatalf("%s: detected = %v, want %v (%+v)", tc.path, rep.Detected, tc.want, rep)
		}
		if tc.provider != "" && rep.Provider != tc.provider {
			t.Fatalf("%s: provider = %q, want %q", tc.path, rep.Provider, tc.provider)
		}
	}
}
