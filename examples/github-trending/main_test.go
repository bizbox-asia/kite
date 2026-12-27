package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestGitHubRepoMetadataAndBind(t *testing.T) {
	meta := kite.PageMetadata{
		URL:     "https://github.com/bizbox-asia/kite",
		BaseURI: "https://github.com/bizbox-asia/kite",
		OpenGraph: map[string]any{
			"og:title":       "GitHub - bizbox-asia/kite: Go browser automation core and MCP server",
			"og:description": "Go browser automation core and 76-tool MCP server built on CDP.",
			"og:url":         "https://github.com/bizbox-asia/kite",
			"og:image":       "https://opengraph.githubassets.com/1/bizbox-asia/kite",
		},
	}
	repo, err := ExtractRepoFromMetadata(meta)
	if err != nil {
		t.Fatalf("ExtractRepoFromMetadata error: %v", err)
	}
	if repo.FullName != "bizbox-asia/kite" {
		t.Fatalf("FullName = %q, want bizbox-asia/kite", repo.FullName)
	}
	if repo.URL != "https://github.com/bizbox-asia/kite" {
		t.Fatalf("URL = %q", repo.URL)
	}
	if repo.Description == "" {
		t.Fatal("expected non-empty Description")
	}
}

func TestGitHubTemplateJSONValid(t *testing.T) {
	b, err := TrendingTemplateJSON()
	if err != nil {
		t.Fatalf("TrendingTemplateJSON: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if m["mode"] != "schema" || m["selector"] != "article.Box-row" {
		t.Fatalf("unexpected template: %+v", m)
	}
}

func TestGitHubTrendingLiveFixtures(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser integration test in -short mode")
	}
	if _, ok := launcher.LookPath(); !ok {
		t.Skip("no chromium browser")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	b, err := kite.Launch(ctx, kite.WithHeadless(true), kite.WithNoSandbox(true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/repo" {
			_, _ = w.Write([]byte(repoFixtureHTML()))
			return
		}
		_, _ = w.Write([]byte(trendingFixtureHTML()))
	}))
	defer srv.Close()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Extract(ctx, TrendingExtractOptions(10))
	if err != nil {
		t.Fatalf("Trending extract error: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("items = %d, want 2: %+v", len(res.Items), res.Items)
	}
	if res.Items[0]["language"] != "Go" {
		t.Fatalf("first item language = %v, want Go", res.Items[0]["language"])
	}

	if err := p.Navigate(ctx, srv.URL+"/repo"); err != nil {
		t.Fatal(err)
	}
	repo, err := ExtractRepo(ctx, p)
	if err != nil {
		t.Fatalf("ExtractRepo error: %v", err)
	}
	if repo.Stars != 1234 || repo.Language != "Go" {
		t.Fatalf("unexpected repo: %+v", repo)
	}
}
