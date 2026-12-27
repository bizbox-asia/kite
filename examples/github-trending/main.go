// Command github-trending extracts GitHub Trending repositories and single-repo
// metadata/stats using Kite.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func main() {
	mode := flag.String("mode", "trending", "mode: trending or repo")
	lang := flag.String("lang", "", "optional language filter for trending, e.g. go, typescript, python")
	since := flag.String("since", "daily", "trending window: daily, weekly, monthly")
	limit := flag.Int("limit", 15, "max trending repos to return")
	targetURL := flag.String("url", "", "live URL (empty = built-in offline fixture)")
	headless := flag.Bool("headless", true, "run browser headless")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	u := *targetURL
	if u == "" {
		html := trendingFixtureHTML()
		if *mode == "repo" {
			html = repoFixtureHTML()
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(html))
		}))
		defer srv.Close()
		u = srv.URL
	} else if *mode == "trending" && (*lang != "" || *since != "") {
		if parsed, err := url.Parse(u); err == nil {
			q := parsed.Query()
			if *lang != "" && q.Get("spoken_language_code") == "" && parsed.Path == "/trending" {
				parsed.Path = "/trending/" + url.PathEscape(*lang)
			}
			if *since != "" && q.Get("since") == "" {
				q.Set("since", *since)
			}
			parsed.RawQuery = q.Encode()
			u = parsed.String()
		}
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
	if *mode == "repo" {
		out, err = ExtractRepo(ctx, p)
	} else {
		out, err = p.Extract(ctx, TrendingExtractOptions(*limit))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}

func trendingFixtureHTML() string {
	return `<!doctype html><html><head><title>Trending repositories on GitHub</title></head><body>
<article class="Box-row">
  <h2><a href="/bizbox-asia/kite">bizbox-asia / kite</a></h2>
  <p>Go browser automation core and 76-tool MCP server built on CDP.</p>
  <span itemprop="programmingLanguage">Go</span>
  <a href="/bizbox-asia/kite/stargazers">1,234</a>
  <a href="/bizbox-asia/kite/forks">89</a>
  <span class="d-inline-block float-sm-right">120 stars today</span>
</article>
<article class="Box-row">
  <h2><a href="/golang/go">golang / go</a></h2>
  <p>The Go programming language</p>
  <span itemprop="programmingLanguage">Go</span>
  <a href="/golang/go/stargazers">125,000</a>
  <a href="/golang/go/forks">17,800</a>
  <span class="d-inline-block float-sm-right">45 stars today</span>
</article>
</body></html>`
}

func repoFixtureHTML() string {
	return `<!doctype html><html><head>
<title>GitHub - bizbox-asia/kite</title>
<meta property="og:title" content="GitHub - bizbox-asia/kite" />
<meta property="og:description" content="Go browser automation core and 76-tool MCP server built on CDP." />
<meta property="og:url" content="https://github.com/bizbox-asia/kite" />
</head><body>
<div id="repository-container-header">
  <a href="/bizbox-asia/kite/stargazers"><strong id="repo-stars-counter-star" title="1,234">1.2k</strong></a>
  <a href="/bizbox-asia/kite/forks"><strong id="repo-network-counter" title="89">89</strong></a>
</div>
<span itemprop="programmingLanguage">Go</span>
</body></html>`
}
