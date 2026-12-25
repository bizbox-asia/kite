package kite

import (
	"context"
	"testing"
	"time"
)

func TestRouteMock(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Route(ctx, "*mock*", RouteResponse{Status: 200, Body: "mocked", ContentType: "text/plain"}); err != nil {
		t.Fatal(err)
	}
	v, err := p.Eval(ctx, "fetch('/mock').then(r => r.text())")
	if err != nil || v.String() != "mocked" {
		t.Fatalf("mocked fetch = %q err=%v", v.String(), err)
	}
	if err := b.Unroute(ctx, "*mock*"); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "fetch('/mock').then(r => r.text())")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() == "mocked" {
		t.Fatal("route still active after Unroute")
	}

	// Advanced route actions.
	if err := b.Route(ctx, "*aborted*", RouteResponse{Action: "abort"}); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "fetch('/aborted').then(() => 'resolved').catch(() => 'aborted')")
	if err != nil || v.String() != "aborted" {
		t.Fatalf("abort = %q err=%v", v.String(), err)
	}

	if err := b.Route(ctx, "*delayed*", RouteResponse{Body: "late", DelayMs: 300}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	v, err = p.Eval(ctx, "fetch('/delayed').then(r => r.text())")
	if err != nil || v.String() != "late" {
		t.Fatalf("delayed = %q err=%v", v.String(), err)
	}
	if elapsed := time.Since(start); elapsed < 250*time.Millisecond {
		t.Fatalf("delay not applied: %s", elapsed)
	}

	if err := b.Route(ctx, "*hdr*", RouteResponse{Body: "ok", Headers: map[string]string{"X-Kite": "yes"}}); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "fetch('/hdr').then(r => r.headers.get('x-kite'))")
	if err != nil || v.String() != "yes" {
		t.Fatalf("headers = %q err=%v", v.String(), err)
	}

	if err := b.Route(ctx, "*data*", RouteResponse{Action: "continue"}); err != nil {
		t.Fatal(err)
	}
	v, err = p.Eval(ctx, "fetch('/data').then(r => r.text())")
	if err != nil || v.String() != "payload" {
		t.Fatalf("continue = %q err=%v", v.String(), err)
	}

	routes := b.RouteList()
	if len(routes) < 4 {
		t.Fatalf("routes = %+v", routes)
	}
	hasPattern := func(pat string) bool {
		for _, r := range routes {
			if r.Pattern == pat {
				return true
			}
		}
		return false
	}
	if !hasPattern("*aborted*") || !hasPattern("*data*") {
		t.Fatalf("routes = %+v", routes)
	}
}
