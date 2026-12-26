package kite

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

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
