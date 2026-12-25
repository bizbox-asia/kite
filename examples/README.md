# Kite Examples

**English** | [Tiếng Việt](README.vi.md)

Runnable Go examples that use the [Kite](../README.md) Go SDK (`github.com/bizbox-asia/kite/pkg/kite`).

| Example | Command | What it extracts |
| :--- | :--- | :--- |
| Book info | `go run ./examples/book-info` | title, authors, ISBN, publisher, published date, pages, language, format, price, currency, rating, reviews, description, URL |
| Movie info | `go run ./examples/movie-info` | title, year, release date, directors, genres, actors, duration, runtime in minutes, rating, votes, description, URL |
| News | `go run ./examples/news` | list of articles: title, summary, published, author, category, URL |

By default each demo serves an embedded HTML fixture with `httptest`, so it runs offline with no network access. Pass `-url` to point at a real page:

```bash
go run ./examples/book-info
go run ./examples/book-info -url https://example.com/book
go run ./examples/movie-info -url https://example.com/movie
go run ./examples/news -url https://example.com/news
go run ./examples/news -limit 5
go run ./examples/book-info -read      # print Kite markdown instead of JSON
```

## Shared flags

| Flag | Default | Meaning |
| :--- | :--- | :--- |
| `-url` | `""` | Page URL to inspect; empty = built-in offline fixture |
| `-headless` | `true` | Run the browser without a window |
| `-no-sandbox` | `false` | Disable the browser sandbox |
| `-read` | `false` | Print `Page.Read` markdown instead of JSON |
| `-limit` | `10` | Maximum number of items returned (`news`) |

## How the demos work

1. `kite.Launch(ctx, kite.WithHeadless(...))` starts a Chromium-family browser.
2. `browser.Page(ctx, url)` opens a tab and navigates to the fixture or `-url`.
3. `page.Eval(ctx, script, args...)` reads schema.org JSON-LD (`<script type="application/ld+json">`) and falls back to DOM selectors / meta tags when JSON-LD is absent.
4. `page.Read(ctx, kite.ReadOptions{MaxChars: 4000})` returns compact markdown when `-read` is passed.
5. Results are printed as indented JSON on stdout; errors go to stderr and exit with code 1.

`examples/internal/demo` contains the shared helpers: common flags, the embedded fixtures, the JSON-LD extractor and value helpers (`Text`, `Names`, `Number`, `DOMText`, `ResolveHref`, `DurationMinutes`).

## Using the same tools through MCP

Start the server:

```bash
kite-mcp --headless
```

Then call `navigate` followed by `evaluate` or `read` over stdio, for example:

```json
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"demo","version":"1.0"}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"navigate","arguments":{"url":"https://example.com/book"}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"read","arguments":{"max_chars":4000}}}
```

`evaluate`, `snapshot` + `find`, and `read` use the same Go core as the examples. Run `kite-mcp doctor` first to check the browser/profile setup.

## Requirements

- Go 1.27.5+ (see [`go.mod`](../go.mod))
- Chrome, Brave, Edge, or Chromium (auto-detected, or set `KITE_BROWSER`)
- Optional: `lighthouse` and `ffmpeg` for the corresponding MCP tools
