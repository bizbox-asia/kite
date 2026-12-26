package kite

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBlockResourcesRejectsOversizedBatchWithoutMutating(t *testing.T) {
	b := &Browser{}
	for i := 0; i < maxRouteRules-1; i++ {
		b.routes = append(b.routes, routeRule{
			pattern: fmt.Sprintf("https://example.com/%d", i),
			resp:    RouteResponse{Action: "abort"},
		})
	}
	before := len(b.routes)
	err := b.BlockResources(context.Background(), ResourceBlockOptions{Types: []string{"Image", "Script"}})
	if err == nil {
		t.Fatal("expected max route limit error")
	}
	if len(b.routes) != before {
		t.Fatalf("b.routes mutated on rejected batch: %d -> %d", before, len(b.routes))
	}
	if b.routesSnap.Load() != nil {
		t.Fatal("routesSnap published for rejected batch")
	}
	if b.fetchEnabled {
		t.Fatal("fetchEnabled set for rejected batch")
	}
}

func TestBlockResourcesCountsDuplicateTypesOnce(t *testing.T) {
	b := &Browser{}
	for i := 0; i < maxRouteRules-1; i++ {
		b.routes = append(b.routes, routeRule{
			pattern: fmt.Sprintf("https://example.com/%d", i),
			resp:    RouteResponse{Action: "abort"},
		})
	}
	if err := b.BlockResources(context.Background(), ResourceBlockOptions{Types: []string{"Image", "Image"}}); err != nil {
		t.Fatalf("duplicate types should count once, got %v", err)
	}
	if len(b.routes) != maxRouteRules {
		t.Fatalf("len(b.routes) = %d, want %d", len(b.routes), maxRouteRules)
	}
	if b.routesSnap.Load() == nil || !b.fetchEnabled {
		t.Fatal("accepted batch did not publish routesSnap/fetchEnabled")
	}
}

func TestRouteFulfillPayloadTruncatesBodyAndDropsContentLength(t *testing.T) {
	// maxRouteBodyBytes-1 'a' + 2-byte rune: truncation lands mid-rune and
	// must back off to a valid UTF-8 boundary.
	big := strings.Repeat("a", maxRouteBodyBytes-1) + "á"
	resp := RouteResponse{
		ContentType: "text/plain",
		Headers: map[string]string{
			"Content-Length": strconv.Itoa(len(big)),
			"X-Test":         "1",
		},
		Body: big,
	}
	headers, body := routeFulfillPayload(resp)
	if len(body) > maxRouteBodyBytes {
		t.Fatalf("body len = %d, want <= %d", len(body), maxRouteBodyBytes)
	}
	if !utf8.ValidString(body) {
		t.Fatal("truncated body is not valid UTF-8")
	}
	if len(body) == 0 {
		t.Fatal("truncated body is empty")
	}
	seen := map[string]string{}
	for _, h := range headers {
		seen[h["name"]] = h["value"]
	}
	if _, ok := seen["Content-Length"]; ok {
		t.Fatal("stale Content-Length kept for truncated body")
	}
	if seen["Content-Type"] != "text/plain" || seen["X-Test"] != "1" {
		t.Fatalf("headers = %+v", headers)
	}

	// Small body: headers are deterministic (sorted) and Content-Length kept.
	small := RouteResponse{
		ContentType: "text/plain",
		Headers: map[string]string{
			"X-Test":         "1",
			"Content-Length": "5",
		},
		Body: "hello",
	}
	headers, body = routeFulfillPayload(small)
	if body != "hello" {
		t.Fatalf("body = %q, want hello", body)
	}
	wantOrder := []string{"Content-Type", "Content-Length", "X-Test"}
	if len(headers) != len(wantOrder) {
		t.Fatalf("headers = %+v, want %v", headers, wantOrder)
	}
	for i, name := range wantOrder {
		if headers[i]["name"] != name {
			t.Fatalf("headers[%d] = %q, want %q (headers=%+v)", i, headers[i]["name"], name, headers)
		}
	}
}

func TestUnrouteNormalizesGlobPattern(t *testing.T) {
	b := &Browser{}
	ctx := context.Background()
	if err := b.Route(ctx, "**/api/*", RouteResponse{Action: "abort"}); err != nil {
		t.Fatal(err)
	}
	if got := len(b.RouteList()); got != 1 {
		t.Fatalf("routes = %d, want 1", got)
	}
	if err := b.Unroute(ctx, "**/api/*"); err != nil {
		t.Fatal(err)
	}
	if got := len(b.RouteList()); got != 0 {
		t.Fatalf("routes after Unroute = %d, want 0 (pattern not normalized)", got)
	}
}
