package kite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReadAndGrep(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	md, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "# Form") || !strings.Contains(md, "Go") {
		t.Fatalf("read = %q", md)
	}
	short, err := p.Read(ctx, ReadOptions{MaxChars: 10})
	if err != nil {
		t.Fatalf("short read err=%v", err)
	}
	if !strings.Contains(short, ".[read 0..") || !strings.Contains(short, "call read with offset=") {
		t.Fatalf("short read = %q", short)
	}
	shortBody, _, ok := strings.Cut(short, "\n.[read ")
	if !ok {
		t.Fatalf("short read missing footer = %q", short)
	}
	if n := len([]rune(shortBody)); n == 0 || n > 10 {
		t.Fatalf("short read body = %q (%d runes)", shortBody, n)
	}
	if _, err := p.Read(ctx, ReadOptions{Selector: "#nope"}); err == nil {
		t.Fatal("missing selector should fail")
	}

	lines, err := p.Grep(ctx, "Form")
	if err != nil || len(lines) == 0 {
		t.Fatalf("grep content = %v err=%v", lines, err)
	}
	if _, err := p.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	sl, err := p.Grep(ctx, "Go", GrepOptions{Over: "snapshot"})
	if err != nil || len(sl) == 0 || !strings.Contains(sl[0], "[ref=") {
		t.Fatalf("grep snapshot = %v err=%v", sl, err)
	}
	if rl, err := p.Grep(ctx, "go", GrepOptions{Regex: true}); err != nil || len(rl) == 0 {
		t.Fatalf("grep regex = %v err=%v", rl, err)
	}
	if _, err := p.Grep(ctx, "x", GrepOptions{Over: "nope"}); err == nil {
		t.Fatal("unknown over should fail")
	}
}

const stealthProbe = `(async () => {
  const c1 = await new Promise(res => {
    new Function('setTimeout(() => { throw new Error("c1probe") }, 0)')();
    window.addEventListener('error', e => res({ file: e.filename, msg: e.message }), { once: true });
    setTimeout(() => res({ file: 'timeout' }), 800);
  });
  let c2 = false;
  const prev = Error.prepareStackTrace;
  Error.prepareStackTrace = () => { c2 = true; return ''; };
  console.debug(new Error('c2probe'));
  Error.prepareStackTrace = prev;
  await new Promise(r => setTimeout(r, 150));
  return JSON.stringify({ c1, c2, webdriver: navigator.webdriver });
})()`

func TestReadMarkdownTables(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
		  <h1>Users</h1>
		  <table>
		    <thead><tr><th>Name</th><th>Role | Scope</th></tr></thead>
		    <tbody>
		      <tr><td>Alice</td><td>Admin | Ops</td></tr>
		      <tr><td>Bob</td><td>Viewer</td></tr>
		    </tbody>
		  </table>
		</body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	md, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"| Name | Role \\| Scope |",
		"| --- | --- |",
		"| Alice | Admin \\| Ops |",
		"| Bob | Viewer |",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("Read missing GFM table line %q in:\n%s", want, md)
		}
	}
}

func TestReadCodeFenceFidelity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
		  <pre><code class="language-go">func main() {
    println("hi")
}</code></pre>
		  <pre><code class="lang-md">Here is nested:
` + "```" + `js
console.log(1)
` + "```" + `</code></pre>
		</body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	md, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(md, "~~~") {
		t.Fatalf("Read should use dynamic backtick fences, not ~~~:\n%s", md)
	}
	if !strings.Contains(md, "```go\nfunc main() {\n    println(\"hi\")\n}\n```") {
		t.Fatalf("Read did not preserve language-go or indentation:\n%s", md)
	}
	if !strings.Contains(md, "````md\nHere is nested:\n```js\nconsole.log(1)\n```\n````") {
		t.Fatalf("Read did not widen fence for nested backticks:\n%s", md)
	}
	// Pagination must not split a backtick fenced block in half.
	chunk, err := p.Read(ctx, ReadOptions{MaxChars: 15})
	if err != nil {
		t.Fatal(err)
	}
	body, _, _, _, _, _, _ := splitReadChunk(t, chunk)
	if !strings.Contains(body, "```go\nfunc main()") || !strings.HasSuffix(strings.TrimSpace(body), "```") {
		t.Fatalf("pagination split backtick fenced block: %q", body)
	}
}

func TestReadShadowDOM(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
		  <h1>Host Title</h1>
		  <div id="host"></div>
		  <script>
		    const sr = document.getElementById('host').attachShadow({ mode: 'open' });
		    sr.innerHTML = '<h2>Shadow Heading</h2><p>Inside shadow <a href="/ok">Shadow Link</a></p>';
		  </script>
		</body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	md, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Host Title", "## Shadow Heading", "[Shadow Link](/ok)"} {
		if !strings.Contains(md, want) {
			t.Fatalf("Read missing shadow DOM content %q in:\n%s", want, md)
		}
	}
}

func TestExtractStructured(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
		  <table id="pricing">
		    <thead><tr><th>Plan</th><th>Price</th></tr></thead>
		    <tbody>
		      <tr><td>Free</td><td>$0</td></tr>
		      <tr><td>Pro</td><td>$20</td></tr>
		    </tbody>
		  </table>
		  <ul class="cards">
		    <li class="card"><h3>Alpha</h3><a href="/a">Link A</a><span class="tag">go</span></li>
		    <li class="card"><h3>Beta</h3><a href="/b">Link B</a><span class="tag">mcp</span></li>
		  </ul>
		</body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Extract(ctx, ExtractOptions{Mode: "tables"})
	if err != nil {
		t.Fatalf("Extract tables err=%v", err)
	}
	if len(res.Tables) != 1 || len(res.Tables[0].Headers) != 2 || res.Tables[0].Headers[0] != "Plan" || len(res.Tables[0].Rows) != 2 || res.Tables[0].Rows[1][1] != "$20" {
		t.Fatalf("Extract tables = %+v", res.Tables)
	}

	schemaRes, err := p.Extract(ctx, ExtractOptions{
		Selector: ".card",
		Fields: map[string]ExtractField{
			"title": {Selector: "h3"},
			"href":  {Selector: "a", Attr: "href"},
			"tags":  {Selector: ".tag", All: true},
		},
	})
	if err != nil {
		t.Fatalf("Extract schema err=%v", err)
	}
	if len(schemaRes.Items) != 2 || schemaRes.Items[0]["title"] != "Alpha" || schemaRes.Items[1]["href"] != "/b" {
		t.Fatalf("Extract schema items = %+v", schemaRes.Items)
	}
}

func TestReadInlineSemanticsAndSpacing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body>
		  <p><span>Hello</span> <span>World</span></p>
		  <p>Use <strong>bold</strong>, <em>italic</em>, and <code>x := 1</code> inline.</p>
		</body></html>`))
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	md, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Hello World", "**bold**", "*italic*", "`x := 1`"} {
		if !strings.Contains(md, want) {
			t.Fatalf("Read missing inline/spacing %q in:\n%s", want, md)
		}
	}
}
