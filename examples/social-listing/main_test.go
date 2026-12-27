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

func TestSocialSchemasMetadataAndBind(t *testing.T) {
	cases := []struct {
		platform   string
		wantTitle  string
		wantAuthor string
		wantURL    string
		meta       kite.PageMetadata
	}{
		{
			platform:   "tiktok",
			wantTitle:  "Aero Kite Flight",
			wantAuthor: "@kitecreator",
			wantURL:    "https://www.tiktok.com/@kitecreator/video/123",
			meta: kite.PageMetadata{
				URL:     "https://www.tiktok.com/@kitecreator/video/123",
				BaseURI: "https://www.tiktok.com/@kitecreator/video/123",
				OpenGraph: map[string]any{
					"og:title":       "Aero Kite Flight | TikTok",
					"og:description": "Flying carbon kite #kite",
					"og:image":       "https://p16.tiktokcdn.com/thumb.jpg",
				},
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"https://schema.org/VideoObject"},
					Data: map[string]any{
						"@type":       "https://schema.org/VideoObject",
						"name":        "Aero Kite Flight",
						"description": "Carbon kite test flight",
						"uploadDate":  "2026-12-20T09:00:00Z",
						"creator":     map[string]any{"@type": "Person", "name": "@kitecreator"},
						"embedUrl":    "https://www.tiktok.com/embed/v2/123",
					},
				}},
			},
		},
		{
			platform:   "youtube",
			wantTitle:  "Go CDP Benchmark 2026",
			wantAuthor: "KiteDev",
			wantURL:    "https://www.youtube.com/watch?v=abc123",
			meta: kite.PageMetadata{
				URL:     "https://www.youtube.com/watch?v=abc123",
				BaseURI: "https://www.youtube.com/watch?v=abc123",
				OpenGraph: map[string]any{
					"og:title": "Go CDP Benchmark 2026",
					"og:image": "https://i.ytimg.com/vi/abc123/maxresdefault.jpg",
				},
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"VideoObject"},
					Data: map[string]any{
						"@type":      "VideoObject",
						"name":       "Go CDP Benchmark 2026",
						"uploadDate": "2026-12-21T12:00:00Z",
						"duration":   "PT5M30S",
						"author":     map[string]any{"name": "KiteDev"},
					},
				}},
			},
		},
		{
			platform:   "threads",
			wantTitle:  "Kite v0.1.3 released",
			wantAuthor: "bizbox.asia",
			wantURL:    "https://www.threads.net/@bizbox.asia/post/xyz",
			meta: kite.PageMetadata{
				URL:     "https://www.threads.net/@bizbox.asia/post/xyz",
				BaseURI: "https://www.threads.net/@bizbox.asia/post/xyz",
				OpenGraph: map[string]any{
					"og:title":       "bizbox.asia on Threads",
					"og:description": "Kite v0.1.3 released",
				},
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"SocialMediaPosting"},
					Data: map[string]any{
						"@type":         "SocialMediaPosting",
						"headline":      "Kite v0.1.3 released",
						"articleBody":   "Kite v0.1.3 released with Schema.org mapping",
						"datePublished": "2026-12-27T01:00:00Z",
						"author":        map[string]any{"name": "bizbox.asia"},
					},
				}},
			},
		},
		{
			platform:   "facebook",
			wantTitle:  "Kite Browser Automation",
			wantAuthor: "Kite Page",
			wantURL:    "https://www.facebook.com/kite/posts/999",
			meta: kite.PageMetadata{
				URL:     "https://www.facebook.com/kite/posts/999",
				BaseURI: "https://www.facebook.com/kite/posts/999",
				OpenGraph: map[string]any{
					"og:title":       "Kite Browser Automation",
					"og:description": "Fast Go CDP automation",
					"og:url":         "https://www.facebook.com/kite/posts/999",
				},
				Author: "Kite Page",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.platform, func(t *testing.T) {
			post, err := ExtractSocialFromMetadata(tc.platform, tc.meta)
			if err != nil {
				t.Fatalf("ExtractSocialFromMetadata(%s): %v", tc.platform, err)
			}
			if post.Platform != tc.platform {
				t.Fatalf("Platform = %q, want %q", post.Platform, tc.platform)
			}
			if post.Title != tc.wantTitle {
				t.Fatalf("Title = %q, want %q", post.Title, tc.wantTitle)
			}
			if post.Author != tc.wantAuthor {
				t.Fatalf("Author = %q, want %q", post.Author, tc.wantAuthor)
			}
			if post.URL != tc.wantURL {
				t.Fatalf("URL = %q, want %q", post.URL, tc.wantURL)
			}
		})
	}
}

func TestPlatformSchemaTemplatesJSONValid(t *testing.T) {
	for _, p := range []string{"tiktok", "youtube", "threads", "facebook"} {
		b, err := SchemaTemplateJSON(p)
		if err != nil {
			t.Fatalf("SchemaTemplateJSON(%s): %v", p, err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("invalid JSON for %s: %v", p, err)
		}
		if m["mode"] != "schema_org" || m["schema_map"] == nil {
			t.Fatalf("template %s missing mode=schema_org or schema_map: %+v", p, m)
		}
	}
}

func TestSocialListingLiveFixtures(t *testing.T) {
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

	for _, platform := range []string{"tiktok", "youtube", "threads", "facebook"} {
		html := fixtureHTML(platform)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(html))
		}))
		p, err := b.Page(ctx, srv.URL)
		if err != nil {
			srv.Close()
			t.Fatal(err)
		}
		post, err := ExtractSocialPost(ctx, p, platform)
		srv.Close()
		if err != nil {
			t.Fatalf("ExtractSocialPost(%s): %v", platform, err)
		}
		if post.Title == "" || post.Platform != platform {
			t.Fatalf("unexpected %s post: %+v", platform, post)
		}
	}
}
