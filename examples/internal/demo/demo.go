// Package demo contains shared helpers for the Kite Go examples.
package demo

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

//go:embed fixtures/*.html
var fixtures embed.FS

// Options are the flags shared by the example programs.
type Options struct {
	URL       string
	Headless  bool
	NoSandbox bool
	Read      bool
	Limit     int
}

// ParseFlags parses the shared example flags.
func ParseFlags(name string, args []string) (Options, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	opts := Options{}
	fs.StringVar(&opts.URL, "url", "", "page URL to inspect (empty: serve the built-in offline fixture)")
	fs.BoolVar(&opts.Headless, "headless", true, "run the browser without a window")
	fs.BoolVar(&opts.NoSandbox, "no-sandbox", false, "disable the browser sandbox")
	fs.BoolVar(&opts.Read, "read", false, "print the page as Kite markdown instead of JSON")
	fs.IntVar(&opts.Limit, "limit", 10, "maximum number of items to return (news)")
	if err := fs.Parse(args); err != nil {
		return Options{}, err
	}
	if fs.NArg() > 0 {
		return Options{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if opts.Limit < 1 {
		return Options{}, errors.New("-limit must be >= 1")
	}
	return opts, nil
}

// Main parses flags, runs fn with a 90s timeout and exits on error.
func Main(name string, fn func(context.Context, Options) error) {
	opts, err := ParseFlags(name, os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, name+":", err)
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := fn(ctx, opts); err != nil {
		fmt.Fprintln(os.Stderr, name+":", err)
		os.Exit(1)
	}
}

func fixtureHTML(name string) ([]byte, error) {
	return fixtures.ReadFile("fixtures/" + name)
}

func resolveURL(fixture, flagURL string) (string, func(), error) {
	if flagURL != "" {
		return flagURL, func() {}, nil
	}
	html, err := fixtureHTML(fixture)
	if err != nil {
		return "", nil, err
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(html)
	}))
	return srv.URL + "/", srv.Close, nil
}

// Open launches a browser and opens either the built-in fixture or opts.URL.
// The returned cleanup closes the browser and the local fixture server.
func Open(ctx context.Context, fixture string, opts Options) (*kite.Page, func(), error) {
	target, closeServer, err := resolveURL(fixture, opts.URL)
	if err != nil {
		return nil, nil, err
	}
	launchOpts := []kite.Option{kite.WithHeadless(opts.Headless)}
	if opts.NoSandbox {
		launchOpts = append(launchOpts, kite.WithNoSandbox(true))
	}
	b, err := kite.Launch(ctx, launchOpts...)
	if err != nil {
		closeServer()
		return nil, nil, err
	}
	p, err := b.Page(ctx, target)
	if err != nil {
		_ = b.Close()
		closeServer()
		return nil, nil, err
	}
	return p, func() {
		_ = b.Close()
		closeServer()
	}, nil
}

// Emit prints value as indented JSON, or the page markdown when -read is set.
func Emit(ctx context.Context, p *kite.Page, value any, readMarkdown bool) error {
	if readMarkdown {
		md, err := p.Read(ctx, kite.ReadOptions{MaxChars: 4000})
		if err != nil {
			return err
		}
		fmt.Println(md)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(value)
}

const jsonLDScript = `() => {
  const out = [];
  for (const el of document.querySelectorAll('script[type="application/ld+json"]')) {
    try {
      const raw = JSON.parse(el.textContent || '');
      const items = Array.isArray(raw) ? raw : (raw && raw['@graph'] ? raw['@graph'] : [raw]);
      for (const item of items) if (item && typeof item === 'object') out.push(item);
    } catch (e) {}
  }
  return out;
}`

// JSONLD returns every JSON-LD object on the page, flattening arrays and @graph.
func JSONLD(ctx context.Context, p *kite.Page) ([]map[string]any, error) {
	v, err := p.Eval(ctx, jsonLDScript)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	if err := v.Unmarshal(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func typeList(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func matchesType(item map[string]any, types ...string) bool {
	for _, got := range typeList(item["@type"]) {
		for _, want := range types {
			if strings.EqualFold(got, want) {
				return true
			}
		}
	}
	return false
}

// FindType returns the first JSON-LD object whose @type matches one of types.
func FindType(items []map[string]any, types ...string) map[string]any {
	for _, item := range items {
		if matchesType(item, types...) {
			return item
		}
	}
	return nil
}

// FindAll returns every JSON-LD object whose @type matches one of types.
func FindAll(items []map[string]any, types ...string) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if matchesType(item, types...) {
			out = append(out, item)
		}
	}
	return out
}

// Text extracts a trimmed string from a JSON scalar.
func Text(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return ""
	}
}

// Names extracts names from a string, an object with "name", or an array of either.
func Names(v any) []string {
	out := make([]string, 0, 2)
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			out = append(out, namesOne(item)...)
		}
	case []string:
		out = append(out, x...)
	default:
		out = append(out, namesOne(v)...)
	}
	return out
}

func namesOne(v any) []string {
	switch x := v.(type) {
	case string:
		if s := strings.TrimSpace(x); s != "" {
			return []string{s}
		}
	case map[string]any:
		if name := Text(x["name"]); name != "" {
			return []string{name}
		}
	}
	return nil
}

// Number extracts a float64 from a JSON number or numeric string.
func Number(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		f, _ := x.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	default:
		return 0
	}
}

// DOMText returns the first non-empty text or content attribute matching one
// of selectors.
func DOMText(ctx context.Context, p *kite.Page, selectors ...string) (string, error) {
	v, err := p.Eval(ctx, `(selectors) => {
  for (const sel of selectors) {
    const el = document.querySelector(sel);
    if (!el) continue;
    const t = (el.content || el.innerText || el.textContent || '').trim();
    if (t) return t;
  }
  return '';
}`, selectors)
	if err != nil {
		return "", err
	}
	return v.String(), nil
}

// PageMeta is the generic metadata available on any page.
type PageMeta struct {
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Heading     string `json:"heading,omitempty"`
}

// ReadMeta reads the URL, title, description and first h1 of the page.
func ReadMeta(ctx context.Context, p *kite.Page) (PageMeta, error) {
	v, err := p.Eval(ctx, `() => {
  const content = (sel) => {
    const el = document.querySelector(sel);
    return el ? (el.content || '').trim() : '';
  };
  const h1 = document.querySelector('h1');
  return {
    url: location.href,
    title: (content('meta[property="og:title"]') || document.title || '').trim(),
    description: (content('meta[property="og:description"]') || content('meta[name="description"]') || '').trim(),
    heading: h1 ? (h1.innerText || h1.textContent || '').trim() : ''
  };
}`)
	if err != nil {
		return PageMeta{}, err
	}
	var out PageMeta
	if err := v.Unmarshal(&out); err != nil {
		return PageMeta{}, err
	}
	return out, nil
}

// ResolveHref resolves href against the base page URL.
func ResolveHref(base, href string) string {
	if href == "" {
		return ""
	}
	if base == "" {
		return href
	}
	u, err := url.Parse(base)
	if err != nil {
		return href
	}
	ref, err := url.Parse(href)
	if err != nil {
		return href
	}
	return u.ResolveReference(ref).String()
}

var isoDurationRE = regexp.MustCompile(`^PT(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?$`)

// DurationMinutes converts an ISO 8601 duration such as PT2H28M to minutes,
// rounded to the nearest minute.
func DurationMinutes(iso string) int {
	m := isoDurationRE.FindStringSubmatch(strings.TrimSpace(iso))
	if m == nil {
		return 0
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	sec, _ := strconv.Atoi(m[3])
	totalSeconds := h*3600 + min*60 + sec
	return (totalSeconds + 30) / 60
}
