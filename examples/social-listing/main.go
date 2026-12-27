// Command social-listing extracts normalized social post/feed metadata for
// TikTok, YouTube, Threads, and Facebook using Kite's Schema.org & dynamic mapping.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func main() {
	platform := flag.String("platform", "tiktok", "social platform: tiktok, youtube, threads, facebook, red, douyin, x, instagram, douyu, baidu")
	targetURL := flag.String("url", "", "live URL (empty = built-in offline fixture)")
	mode := flag.String("mode", "post", "extraction mode: post (metadata/schema_org) or feed (multi-item shape)")
	headless := flag.Bool("headless", true, "run browser headless")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	u := *targetURL
	if u == "" {
		html := fixtureHTML(*platform)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(html))
		}))
		defer srv.Close()
		u = srv.URL
	}

	b, err := kite.Launch(ctx, kite.WithHeadless(*headless), kite.WithNoSandbox(true))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer func() { _ = b.Close() }()

	p, err := b.Page(ctx, u)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var out any
	if *mode == "feed" {
		opts := PlatformFeedOptions(*platform, 20)
		if *targetURL != "" {
			opts.WaitMs = 2500
		}
		out, err = p.Extract(ctx, opts)
	} else {
		out, err = ExtractSocialPost(ctx, p, *platform)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}

func fixtureHTML(platform string) string {
	switch platform {
	case "youtube":
		return `<!doctype html><html><head>
<title>Go CDP Benchmark 2026 - YouTube</title>
<meta property="og:title" content="Go CDP Benchmark 2026" />
<meta property="og:image" content="https://i.ytimg.com/vi/abc123/maxresdefault.jpg" />
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"VideoObject","name":"Go CDP Benchmark 2026","uploadDate":"2026-12-21T12:00:00Z","duration":"PT5M30S","author":{"@type":"Person","name":"KiteDev"}}
</script></head><body><h1>Go CDP Benchmark 2026</h1></body></html>`
	case "threads":
		return `<!doctype html><html><head>
<title>Threads</title>
<meta property="og:description" content="Kite v0.1.3 released" />
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"SocialMediaPosting","headline":"Kite v0.1.3 released","datePublished":"2026-12-27T01:00:00Z","author":{"@type":"Person","name":"bizbox.asia"}}
</script></head><body><article><p>Kite v0.1.3 released</p></article></body></html>`
	case "facebook":
		return `<!doctype html><html><head>
<title>Facebook</title>
<meta property="og:title" content="Kite Browser Automation" />
<meta property="og:description" content="Fast Go CDP automation" />
<meta name="author" content="Kite Page" />
</head><body><div role="article">Kite Browser Automation</div></body></html>`
	case "red", "xiaohongshu", "xhs":
		return `<!doctype html><html><head>
<title>小红书</title>
<meta property="og:title" content="春日露营风筝打卡 - 小红书" />
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"SocialMediaPosting","headline":"春日露营风筝打卡","articleBody":"周末草坪放风筝指南","datePublished":"2026-12-26T08:00:00Z","author":{"@type":"Person","name":"小红书玩家"}}
</script></head><body><section class="note-item"><a class="cover" href="/explore/67890"></a><a class="title"><span>春日露营风筝打卡</span></a></section></body></html>`
	case "douyin":
		return `<!doctype html><html><head>
<title>抖音</title>
<meta property="og:title" content="碳纤维风筝实测 - 抖音" />
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"VideoObject","name":"碳纤维风筝实测","uploadDate":"2026-12-26T14:00:00Z","duration":"PT45S","creator":{"@type":"Person","name":"抖音达人"}}
</script></head><body><article><a href="/video/77112233">碳纤维风筝实测</a></article></body></html>`
	case "x", "twitter":
		return `<!doctype html><html><head>
<title>X</title>
<meta property="og:description" content="Kite v0.1.4 ships Schema.org mapping" />
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"SocialMediaPosting","headline":"Kite v0.1.4 ships Schema.org mapping","articleBody":"Kite v0.1.4 ships Schema.org mapping + 76 MCP tools","datePublished":"2026-12-27T09:00:00Z","author":{"@type":"Person","name":"@bizbox_asia"}}
</script></head><body><article data-testid="tweet"><div data-testid="tweetText">Kite v0.1.4 ships Schema.org mapping</div><a href="/bizbox_asia/status/123456">Link</a></article></body></html>`
	case "instagram", "ig":
		return `<!doctype html><html><head>
<title>Instagram</title>
<meta property="og:title" content="Sunset Kite Reel | Instagram" />
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"VideoObject","name":"Sunset Kite Reel","description":"Golden hour flight","uploadDate":"2026-12-27T05:00:00Z","author":{"@type":"Person","name":"@kite.studio"}}
</script></head><body><article><a href="/reel/Cxyz123/">Sunset Kite Reel</a></article></body></html>`
	case "douyu", "doudu":
		return `<!doctype html><html><head>
<title>斗鱼</title>
<meta property="og:title" content="斗鱼户外风筝直播 - 斗鱼" />
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"VideoObject","name":"斗鱼户外风筝直播","description":"海边特技风筝实况","uploadDate":"2026-12-27T06:30:00Z","author":{"@type":"Person","name":"斗鱼风筝主播"}}
</script></head><body><main><li class="layout-Cover-item"><a class="DyListCover-wrap" href="/123456"><span class="DyListCover-intro">斗鱼户外风筝直播</span></a></li></main></body></html>`
	case "baidu", "tieba":
		return `<!doctype html><html><head>
<title>百度贴吧</title>
<meta property="og:title" content="百度贴吧风筝技术讨论 - 百度贴吧" />
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"DiscussionForumPosting","headline":"百度贴吧风筝技术讨论","articleBody":"碳纤维骨架选型交流","datePublished":"2026-12-27T07:00:00Z","author":{"@type":"Person","name":"贴吧吧友"}}
</script></head><body><article><li class="j_thread_list"><a class="j_th_tit" href="/p/987654">百度贴吧风筝技术讨论</a></li></article></body></html>`
	default: // tiktok
		return `<!doctype html><html><head>
<title>TikTok</title>
<meta property="og:title" content="Aero Kite Flight" />
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"VideoObject","name":"Aero Kite Flight","uploadDate":"2026-12-20T09:00:00Z","creator":{"@type":"Person","name":"@kitecreator"}}
</script></head><body><h1>Aero Kite Flight</h1></body></html>`
	}
}
