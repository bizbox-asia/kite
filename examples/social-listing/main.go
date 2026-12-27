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
	platform := flag.String("platform", "tiktok", "social platform: tiktok, youtube, threads, facebook")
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
	default: // tiktok
		return `<!doctype html><html><head>
<title>TikTok</title>
<meta property="og:title" content="Aero Kite Flight" />
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"VideoObject","name":"Aero Kite Flight","uploadDate":"2026-12-20T09:00:00Z","creator":{"@type":"Person","name":"@kitecreator"}}
</script></head><body><h1>Aero Kite Flight</h1></body></html>`
	}
}
