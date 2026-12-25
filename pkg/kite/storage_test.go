package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStorageStateRoundtrip(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, "document.cookie = 'a=b; path=/'"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetCookies(ctx, Cookie{Name: "c", Value: "d", URL: base + "/"}); err != nil {
		t.Fatal(err)
	}
	if err := p.SetLocalStorage(ctx, "k1", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetSessionStorage(ctx, "s1", "sv1"); err != nil {
		t.Fatal(err)
	}
	cks, err := p.Cookies(ctx)
	if err != nil {
		t.Fatal(err)
	}
	has := func(list []Cookie, name, value string) bool {
		for _, c := range list {
			if c.Name == name && c.Value == value {
				return true
			}
		}
		return false
	}
	if !has(cks, "a", "b") || !has(cks, "c", "d") {
		t.Fatalf("cookies = %+v", cks)
	}

	path := filepath.Join(t.TempDir(), "state.json")
	if err := p.SaveState(ctx, path); err != nil {
		t.Fatal(err)
	}
	if err := p.ClearCookies(ctx); err != nil {
		t.Fatal(err)
	}
	if err := p.ClearLocalStorage(ctx); err != nil {
		t.Fatal(err)
	}
	if err := p.ClearSessionStorage(ctx); err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Eval(ctx, "document.cookie"); strings.Contains(v.String(), "a=b") {
		t.Fatalf("cookies not cleared: %q", v.String())
	}

	if err := p.LoadState(ctx, path); err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Eval(ctx, "document.cookie"); !strings.Contains(v.String(), "a=b") {
		t.Fatalf("cookie not restored: %q", v.String())
	}
	if v, _ := p.Eval(ctx, "localStorage.getItem('k1')"); v.String() != "v1" {
		t.Fatalf("localStorage = %q", v.String())
	}
	if v, _ := p.Eval(ctx, "sessionStorage.getItem('s1')"); v.String() != "sv1" {
		t.Fatalf("sessionStorage = %q", v.String())
	}

	// Old single-origin state files must still load.
	legacy := filepath.Join(t.TempDir(), "legacy.json")
	if err := os.WriteFile(legacy, []byte(`{"cookies":[],"localStorage":{"old":"1"},"sessionStorage":{"olds":"2"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.LoadState(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Eval(ctx, "localStorage.getItem('old')"); v.String() != "1" {
		t.Fatalf("legacy localStorage = %q", v.String())
	}
	if v, _ := p.Eval(ctx, "sessionStorage.getItem('olds')"); v.String() != "2" {
		t.Fatalf("legacy sessionStorage = %q", v.String())
	}
}

func TestStorageMultiOrigin(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><title>second</title><p>second origin</p>"))
	}))
	defer srv2.Close()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := b.Page(ctx, srv2.URL)
	if err != nil {
		t.Fatal(err)
	}
	originA, err := p.Origin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	originB, err := p2.Origin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if originA == originB {
		t.Fatalf("origins equal: %s", originA)
	}

	if err := p.SetLocalStorage(ctx, "a1", "av1"); err != nil {
		t.Fatal(err)
	}
	if err := p2.SetLocalStorage(ctx, "b1", "bv1"); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "multi.json")
	if err := p.SaveStateFor(ctx, path, originA, originB); err != nil {
		t.Fatal(err)
	}
	if err := p.ClearLocalStorage(ctx); err != nil {
		t.Fatal(err)
	}
	if err := p2.ClearLocalStorage(ctx); err != nil {
		t.Fatal(err)
	}

	if err := p.LoadState(ctx, path); err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Eval(ctx, "localStorage.getItem('a1')"); v.String() != "av1" {
		t.Fatalf("origin A localStorage = %q", v.String())
	}
	if v, _ := p2.Eval(ctx, "localStorage.getItem('b1')"); v.String() != "bv1" {
		t.Fatalf("origin B localStorage = %q", v.String())
	}

	// Without a page at an origin, the state is seeded on the next visit.
	if err := p2.ClearLocalStorage(ctx); err != nil {
		t.Fatal(err)
	}
	if err := p2.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if err := p.LoadState(ctx, path); err != nil {
		t.Fatal(err)
	}
	if err := p.Navigate(ctx, srv2.URL); err != nil {
		t.Fatal(err)
	}
	if v, _ := p.Eval(ctx, "localStorage.getItem('b1')"); v.String() != "bv1" {
		t.Fatalf("seeded origin B localStorage = %q", v.String())
	}
}

func TestCookieFilterUnit(t *testing.T) {
	c1 := Cookie{Name: "sid", Value: "1", Domain: ".example.com", Path: "/"}
	c2 := Cookie{Name: "pref", Value: "dark", Domain: "app.example.com", Path: "/"}
	c3 := Cookie{Name: "other", Value: "x", Domain: "other.org", Path: "/"}

	if !matchCookieFilter(c1, CookieFilter{Domain: "example.com"}) {
		t.Fatal("expected .example.com to match example.com")
	}
	if !matchCookieFilter(c2, CookieFilter{Domain: "example.com"}) {
		t.Fatal("expected app.example.com to match example.com")
	}
	if matchCookieFilter(c3, CookieFilter{Domain: "example.com"}) {
		t.Fatal("other.org should not match example.com")
	}
	if !matchCookieFilter(c1, CookieFilter{Name: "sid"}) || matchCookieFilter(c2, CookieFilter{Name: "sid"}) {
		t.Fatal("name filter mismatch")
	}
	if !matchCookieFilter(c2, CookieFilter{URL: "https://app.example.com/home"}) {
		t.Fatal("URL filter should match app.example.com")
	}
	if matchCookieFilter(c3, CookieFilter{URL: "https://app.example.com/home"}) {
		t.Fatal("URL filter should not match other.org")
	}

	if err := validateSetCookies([]Cookie{{Name: "", Value: "1", Domain: "example.com"}}); err == nil {
		t.Fatal("expected empty cookie name to fail validation")
	}
	if err := validateSetCookies([]Cookie{{Name: "a", Value: "1"}}); err == nil {
		t.Fatal("expected cookie without url or domain to fail validation")
	}
	if err := validateSetCookies([]Cookie{{Name: "a", Value: "1", URL: "https://example.com/"}}); err != nil {
		t.Fatalf("valid cookie failed: %v", err)
	}
}
