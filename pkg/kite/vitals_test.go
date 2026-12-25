package kite

import (
	"context"
	"testing"
	"time"
)

func TestWebVitalsStructured(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.WebVitals(ctx)
	if err != nil {
		t.Fatalf("WebVitals failed: %v", err)
	}
	if v.TTFB == nil {
		t.Fatal("expected TTFB to be measured")
	}
	// INP is typically unmeasured when there has been no user interaction.
	if v.INP == nil && !containsString(v.Unmeasured, "INP") {
		t.Fatalf("expected unmeasured INP to be listed in Unmeasured: %+v", v)
	}
}

func containsString(ss []string, target string) bool {
	for _, s := range ss {
		if s == target {
			return true
		}
	}
	return false
}

func TestOptInResponseBodyCapturePolicy(t *testing.T) {
	if !isTextLikeMIME("application/json; charset=utf-8") {
		t.Fatal("expected application/json to be text-like")
	}
	if isTextLikeMIME("image/png") || isTextLikeMIME("video/mp4") {
		t.Fatal("expected binary/media MIME to be skipped")
	}
}
