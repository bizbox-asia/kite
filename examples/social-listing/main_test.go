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
		{
			platform:   "red",
			wantTitle:  "春日露营风筝打卡",
			wantAuthor: "小红书玩家",
			wantURL:    "https://www.xiaohongshu.com/explore/67890",
			meta: kite.PageMetadata{
				URL:     "https://www.xiaohongshu.com/explore/67890",
				BaseURI: "https://www.xiaohongshu.com/explore/67890",
				OpenGraph: map[string]any{
					"og:title":       "春日露营风筝打卡 - 小红书",
					"og:description": "周末草坪放风筝指南",
					"og:image":       "https://sns-webpic-qc.xhscdn.com/note.jpg",
				},
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"SocialMediaPosting"},
					Data: map[string]any{
						"@type":         "SocialMediaPosting",
						"headline":      "春日露营风筝打卡",
						"articleBody":   "周末草坪放风筝指南 #露营",
						"datePublished": "2026-12-26T08:00:00Z",
						"author":        map[string]any{"name": "小红书玩家"},
					},
				}},
			},
		},
		{
			platform:   "douyin",
			wantTitle:  "碳纤维风筝实测",
			wantAuthor: "抖音达人",
			wantURL:    "https://www.douyin.com/video/77112233",
			meta: kite.PageMetadata{
				URL:     "https://www.douyin.com/video/77112233",
				BaseURI: "https://www.douyin.com/video/77112233",
				OpenGraph: map[string]any{
					"og:title": "碳纤维风筝实测 - 抖音",
					"og:image": "https://p3-pc-sign.douyinpic.com/cover.jpg",
				},
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"VideoObject"},
					Data: map[string]any{
						"@type":      "VideoObject",
						"name":       "碳纤维风筝实测",
						"uploadDate": "2026-12-26T14:00:00Z",
						"duration":   "PT45S",
						"creator":    map[string]any{"name": "抖音达人"},
					},
				}},
			},
		},
		{
			platform:   "x",
			wantTitle:  "Kite v0.1.4 ships Schema.org mapping",
			wantAuthor: "@bizbox_asia",
			wantURL:    "https://x.com/bizbox_asia/status/123456",
			meta: kite.PageMetadata{
				URL:     "https://x.com/bizbox_asia/status/123456",
				BaseURI: "https://x.com/bizbox_asia/status/123456",
				OpenGraph: map[string]any{
					"og:title":       "bizbox_asia on X",
					"og:description": "Kite v0.1.4 ships Schema.org mapping",
				},
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"SocialMediaPosting"},
					Data: map[string]any{
						"@type":         "SocialMediaPosting",
						"headline":      "Kite v0.1.4 ships Schema.org mapping",
						"articleBody":   "Kite v0.1.4 ships Schema.org mapping + 76 MCP tools",
						"datePublished": "2026-12-27T09:00:00Z",
						"author":        map[string]any{"name": "@bizbox_asia"},
					},
				}},
			},
		},
		{
			platform:   "instagram",
			wantTitle:  "Sunset Kite Reel",
			wantAuthor: "@kite.studio",
			wantURL:    "https://www.instagram.com/reel/Cxyz123/",
			meta: kite.PageMetadata{
				URL:     "https://www.instagram.com/reel/Cxyz123/",
				BaseURI: "https://www.instagram.com/reel/Cxyz123/",
				OpenGraph: map[string]any{
					"og:title":       "Sunset Kite Reel | Instagram",
					"og:description": "Golden hour flight",
					"og:image":       "https://scontent.cdninstagram.com/reel.jpg",
				},
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"VideoObject"},
					Data: map[string]any{
						"@type":       "VideoObject",
						"name":        "Sunset Kite Reel",
						"description": "Golden hour flight",
						"uploadDate":  "2026-12-27T05:00:00Z",
						"author":      map[string]any{"name": "@kite.studio"},
					},
				}},
			},
		},
		{
			platform:   "douyu",
			wantTitle:  "斗鱼户外风筝直播",
			wantAuthor: "斗鱼主播Kite",
			wantURL:    "https://www.douyu.com/123456",
			meta: kite.PageMetadata{
				URL:     "https://www.douyu.com/123456",
				BaseURI: "https://www.douyu.com/123456",
				OpenGraph: map[string]any{
					"og:title":       "斗鱼户外风筝直播 - 斗鱼",
					"og:description": "户外高清直播间",
					"og:image":       "https://rpic.douyucdn.cn/live.jpg",
				},
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"VideoObject"},
					Data: map[string]any{
						"@type":       "VideoObject",
						"name":        "斗鱼户外风筝直播",
						"description": "户外高清直播间",
						"uploadDate":  "2026-12-27T06:00:00Z",
						"creator":     map[string]any{"name": "斗鱼主播Kite"},
					},
				}},
			},
		},
		{
			platform:   "baidu",
			wantTitle:  "百度贴吧风筝技术讨论",
			wantAuthor: "贴吧吧友",
			wantURL:    "https://tieba.baidu.com/p/987654",
			meta: kite.PageMetadata{
				URL:     "https://tieba.baidu.com/p/987654",
				BaseURI: "https://tieba.baidu.com/p/987654",
				OpenGraph: map[string]any{
					"og:title":       "百度贴吧风筝技术讨论",
					"og:description": "碳纤维骨架选型交流",
				},
				JSONLD: []kite.JSONLDBlock{{
					Type: []string{"DiscussionForumPosting"},
					Data: map[string]any{
						"@type":         "DiscussionForumPosting",
						"headline":      "百度贴吧风筝技术讨论",
						"articleBody":   "碳纤维骨架选型交流",
						"datePublished": "2026-12-27T07:00:00Z",
						"author":        map[string]any{"name": "贴吧吧友"},
					},
				}},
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
	for _, p := range []string{"tiktok", "youtube", "threads", "facebook", "red", "douyin", "x", "instagram", "douyu", "baidu"} {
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

	for _, platform := range []string{"tiktok", "youtube", "threads", "facebook", "red", "douyin", "x", "instagram", "douyu", "baidu"} {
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
