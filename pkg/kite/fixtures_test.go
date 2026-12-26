package kite

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
)

const keysFixture = `<!doctype html><html><head><title>keys</title></head><body>
<input id=a aria-label="A"><input id=b aria-label="B"><input id=c aria-label="C">
<script>
  window.__ev = [];
  document.addEventListener('keydown', e => window.__ev.push(
    'down:' + e.key + ':' + e.code + ':ctrl=' + (e.ctrlKey ? 1 : 0) + ':shift=' + (e.shiftKey ? 1 : 0)));
  document.addEventListener('keyup', e => window.__ev.push(
    'up:' + e.key + ':' + e.code + ':ctrl=' + (e.ctrlKey ? 1 : 0) + ':shift=' + (e.shiftKey ? 1 : 0)));
</script>
</body></html>`

const visibilityFixture = `<!doctype html><html><head><title>vis</title></head><body>
<h1>Visibility</h1>
<details id="d1"><summary>Question</summary><p>HiddenAnswer</p><button>Answer button</button></details>
<details id="d2" open><summary>Open Q</summary><p>OpenAnswer</p></details>
<div style="display:contents"><a href="/signin">Sign in</a></div>
<div style="display:none"><p>Secret</p><button>Secret button</button></div>
<div style="visibility:hidden">HiddenByVisibility</div>
<div style="content-visibility:hidden">HiddenByContentVisibility</div>
<div style="opacity:0"><a href="/ghost">Ghost link</a></div>
</body></html>`

const passwordFixture = `<!doctype html><html><head><title>pw</title></head><body>
<form>
  <input id=user aria-label="User" value="alice">
  <input id=pw type=password aria-label="Password" value="hunter2">
  <input id=empty type=password aria-label="Empty password">
</form>
</body></html>`

const occlusionFixture = `<!doctype html><html><head><title>occlusion</title></head><body>
<button id="target" style="margin:40px;width:180px;height:48px">Target</button>
<div id="overlay" style="position:fixed;inset:0;z-index:99;background:rgba(0,0,0,.05)"></div>
<script>
  window.__targetClicks = 0; window.__overlayClicks = 0;
  document.getElementById('target').addEventListener('click', () => window.__targetClicks++);
  document.getElementById('overlay').addEventListener('click', () => window.__overlayClicks++);
</script></body></html>`

const actFixture = `<!doctype html><html><head><title>act</title></head><body>
<input id=name placeholder="Name">
<button id=go>Go</button>
<div id=out></div>
<script>
document.getElementById('go').addEventListener('click', () => {
  setTimeout(() => {
    const t = document.createElement('div');
    t.className = 'toast';
    t.innerHTML = '<button>Saved</button>';
    document.getElementById('out').appendChild(t);
  }, 150);
});
document.getElementById('name').addEventListener('input', e => {
  document.getElementById('out').textContent = 'typed:' + e.target.value;
});
</script></body></html>`

const errorsFixture = `<!doctype html><html><head><title>errors</title></head><body>
<script>
  console.error('bad');
  setTimeout(() => { throw new Error('boom'); }, 0);
</script>
<img src="/missing-404.png">
</body></html>`

const throwsJS = "function boom() {\n  throw new Error(\"kaboom\");\n}\nboom();\n"

const cspFixture = `<!doctype html><html><head><title>csp</title>
<meta http-equiv="Content-Security-Policy" content="img-src 'none'">
</head><body><img src="/data.png"></body></html>`

const timersFixture = `<!doctype html><html><head><title>timers</title></head><body>
<div id=out>pending</div>
<script>
setTimeout(() => {
  setTimeout(() => {
    document.getElementById('out').textContent = 'done';
    window.__obstacle = 'timers:done';
  }, 30);
}, 30);
</script>
</body></html>`

const waitsFixture = `<!doctype html><html><head><title>waits</title></head><body>
<div id=zero style="width:0;height:0"></div>
<div id=ah aria-hidden="true" style="width:10px;height:10px"></div>
<div id=inert inert style="width:10px;height:10px"></div>
<div id=ok style="width:10px;height:10px"></div>
<div id=none style="display:none;width:10px;height:10px"></div>
</body></html>`

const waits2Fixture = `<!doctype html><html><head><title>waits2</title></head><body>
<button id=b disabled>B</button>
<input id=i readonly>
<input id=c type=checkbox>
<input id=t type=text>
</body></html>`

const stableFixture = `<!doctype html><html><head><title>stable</title></head><body>
<div id=static style="width:20px;height:20px"></div>
<div id=stable style="position:absolute;left:0;top:60px;width:20px;height:20px;background:red"></div>
<script>
document.getElementById('stable').animate([{left:'0px'},{left:'100px'}], {duration: 800, fill: 'forwards'});
</script>
</body></html>`

const lateTextFixture = `<!doctype html><html><head><title>late</title></head><body>
<div id=late>late</div>
<script>setTimeout(() => { document.body.insertAdjacentHTML('beforeend', '<span id=done>Done</span>'); }, 300);</script>
</body></html>`

const urlTextFixture = `<!doctype html><html><head><title>urltext</title></head><body>
<div id=loading>Loading</div>
</body></html>`

const goneFixture = `<!doctype html><html><head><title>gone</title></head><body>
<div id=gone>gone</div>
<script>setTimeout(() => document.getElementById('gone').remove(), 200);</script>
</body></html>`

const deepFixture = `<!doctype html><html><head><title>deep</title></head><body>
<div id=host></div>
<iframe id=fiFrame src="/frames" title="deep frame"></iframe>
<script>
const host = document.getElementById('host');
const sr = host.attachShadow({mode:'open'});
sr.innerHTML = '<div id=deep style="display:none;width:10px;height:10px">Deep</div>';
setTimeout(() => { sr.getElementById('deep').style.display = 'block'; }, 200);
</script>
</body></html>`

func longreadFixture() string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html><head><title>longread</title></head><body>`)
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&b, `<h2>Section %d</h2>`, i)
	}
	for i := 0; i < 50; i++ {
		b.WriteString(`<p>Paragraph `)
		b.WriteString(strings.Repeat("word ", 8))
		b.WriteString(` 😀</p>`)
	}
	b.WriteString(`</body></html>`)
	return b.String()
}

const emojiFixture = `<!doctype html><html><head><title>emoji</title></head><body>
<p>Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀</p>
<p>Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀</p>
</body></html>`

const fenceFixture = `<!doctype html><html><head><title>fence</title></head><body>
<pre id=code>` + `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa` + `</pre>
<p><a href="https://example.com/long">long link text</a></p>
</body></html>`

const iframeOcclusionFixture = `<!doctype html><html><head><title>iframe-occlusion</title><style>#f{position:absolute;left:40px;top:40px;width:220px;height:120px}</style></head><body>
<iframe id="f" srcdoc='<button id="ib" style="width:100px;height:40px" onclick="window.__ibClicks=(window.__ibClicks||0)+1">IB</button>'></iframe>
<div id="overlay" style="display:none;position:fixed;inset:0;z-index:99"></div>
</body></html>`

const shadowOcclusionFixture = `<!doctype html><html><head><title>shadow-occlusion</title></head><body>
<div id="host" style="width:220px;height:80px"></div>
<div id="overlay" style="display:none;position:fixed;inset:0;z-index:99"></div>
<script>
const sr = document.getElementById('host').attachShadow({mode:'open'});
sr.innerHTML = '<button id="sb" style="width:120px;height:40px">Shadow</button>';
sr.getElementById('sb').addEventListener('click', () => window.__sbClicks = (window.__sbClicks || 0) + 1);
</script>
</body></html>`

func registerFixtureRoutes(mux *http.ServeMux) {
	html := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, body)
		}
	}
	mux.HandleFunc("/keys", html(keysFixture))
	mux.HandleFunc("/visibility", html(visibilityFixture))
	mux.HandleFunc("/password", html(passwordFixture))
	mux.HandleFunc("/occlusion", html(occlusionFixture))
	mux.HandleFunc("/act", html(actFixture))
	mux.HandleFunc("/errors", html(errorsFixture))
	mux.HandleFunc("/csp", html(cspFixture))
	mux.HandleFunc("/timers", html(timersFixture))
	mux.HandleFunc("/waits", html(waitsFixture))
	mux.HandleFunc("/waits2", html(waits2Fixture))
	mux.HandleFunc("/stable", html(stableFixture))
	mux.HandleFunc("/late-text", html(lateTextFixture))
	mux.HandleFunc("/url-text", html(urlTextFixture))
	mux.HandleFunc("/gone", html(goneFixture))
	mux.HandleFunc("/deep", html(deepFixture))
	mux.HandleFunc("/longread", html(longreadFixture()))
	mux.HandleFunc("/emoji", html(emojiFixture))
	mux.HandleFunc("/fence", html(fenceFixture))
	mux.HandleFunc("/iframe-occlusion", html(iframeOcclusionFixture))
	mux.HandleFunc("/shadow-occlusion", html(shadowOcclusionFixture))
	mux.HandleFunc("/second", html(`<!doctype html><html><head><title>second</title></head><body><h1>Second Page</h1></body></html>`))
	mux.HandleFunc("/act-errors", html(`<!doctype html><html><head><title>act-errors</title></head><body>
<button id=err onclick="console.error('act-boom'); fetch('/missing-404.png').catch(()=>{})">Err</button></body></html>`))
	mux.HandleFunc("/throws.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = io.WriteString(w, throwsJS)
	})
	mux.HandleFunc("/data.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("not-a-real-png"))
	})
	mux.HandleFunc("/missing-404.png", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})
	mux.HandleFunc("/redir", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/data", http.StatusFound)
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
	mux.HandleFunc("/missing", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})
	mux.HandleFunc("/many", html(strings.Repeat("<button>btn</button>", 500)))
	mux.HandleFunc("/net", html(`<!doctype html><html><head><title>net</title></head><body><script>
fetch('/slow').then(r=>r.text());
fetch('/echo',{method:'POST',headers:{'Content-Type':'application/json'},body:'{"a":1}'});
fetch('/redir');
fetch('/missing');
</script></body></html>`))
}

func testPage() string {
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><title>kite-bench</title></head><body><h1>Kite</h1><ul>")
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&b, "<li class=row>row %d</li>", i)
	}
	b.WriteString("</ul></body></html>")
	return b.String()
}

func linksPage() string {
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><title>kite-links</title></head><body><h1>Links</h1><ul>")
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&b, "<li><a href=#%d>link %d</a></li>", i, i)
	}
	b.WriteString("</ul></body></html>")
	return b.String()
}

func formPage() string {
	return `<!doctype html><html><head><title>kite-form</title></head><body>
<h1>Form</h1>
<form id=f onsubmit="event.preventDefault()">
  <input id=q placeholder="Search products">
  <button id=go type="button">Go</button>
  <button id=drag type="button">Drag me</button>
  <select id=sel><option value=a>Alpha</option><option value=b>Beta</option></select>
</form>
<iframe srcdoc='<input id=inner placeholder="Inner field">'></iframe>
<div id=out></div>
<script>
  document.getElementById('go').addEventListener('click', () => {
    document.getElementById('out').textContent = 'clicked:' + document.getElementById('q').value;
  });
  document.getElementById('q').addEventListener('input', (e) => {
    document.getElementById('out').textContent = 'typing:' + e.target.value;
  });
  document.getElementById('drag').addEventListener('mousedown', () => {
    document.getElementById('out').textContent = 'down';
  });
  document.addEventListener('mouseup', () => {
    if (document.getElementById('out').textContent === 'down') {
      document.getElementById('out').textContent = 'up';
    }
  });
</script></body></html>`
}

func inputsPage() string {
	return `<!doctype html><html><head><title>kite-inputs</title></head><body>
<input id=t type=time min="11:00" max="21:00" step="900" aria-label="Delivery time">
<input id=n type=number aria-label="Quantity">
<div id=ce contenteditable aria-label="Note">old</div>
</body></html>`
}

func shadowPage() string {
	return `<!doctype html><html><head><title>kite-shadow</title></head><body>
<div id=host></div>
<script>
  const sr = document.getElementById('host').attachShadow({ mode: 'open' });
  sr.innerHTML = '<input id=sh placeholder="Shadow field"><button id=sb>Shadow btn</button>';
</script></body></html>`
}

func iframePage() string {
	return `<!doctype html><html><head><title>kite-iframe</title></head><body>
<div style="padding:120px">
<iframe id=f width=320 height=200 srcdoc='<button id=ib style="width:24px;height:24px" onclick="document.title=&#39;inner-clicked&#39;">IB</button><input id=ii placeholder="Inner input">'></iframe>
</div></body></html>`
}

func framesPage() string {
	return `<!doctype html><html><head><title>kite-frames</title></head><body>
<h1>Frames Root</h1>
<input id=top placeholder="Top field">
<iframe id=f1 name=one title="First frame" src="/frames/inner1"></iframe>
<iframe id=f3 name=two title="Second frame" src="/frames/inner3"></iframe>
</body></html>`
}

func framesInner1() string {
	return `<!doctype html><html><head><title>inner1</title></head><body>
<button id=b1 onclick="document.title='one-clicked'">One B</button>
<input id=i1 placeholder="One In">
<iframe id=f2 name=deep title="Deep frame" src="/frames/inner2"></iframe>
</body></html>`
}

func framesInner2() string {
	return `<!doctype html><html><head><title>inner2</title></head><body>
<button id=b2 onclick="document.title='deep-clicked'">Deep B</button>
</body></html>`
}

func framesInner3() string {
	return `<!doctype html><html><head><title>inner3</title></head><body>
<button id=b3 onclick="document.title='two-clicked'">Two B</button>
</body></html>`
}

func waitRefPage() string {
	return `<!doctype html><html><head><title>kite-waitref</title></head><body>
<button id=late disabled>Late</button>
<script>setTimeout(() => { document.getElementById('late').disabled = false; }, 400);</script>
</body></html>`
}

func eventsPage() string {
	return `<!doctype html><html><head><title>kite-events</title></head><body>
<script>
  console.log('hello', 42);
  fetch('/data').then(r => r.text()).then(t => console.log('data', t));
</script></body></html>`
}

func newTestBrowser(tb testing.TB, extra ...Option) (*Browser, string) {
	tb.Helper()
	if testing.Short() {
		tb.Skip("skipping browser integration test in -short mode")
	}
	if _, ok := launcher.LookPath(); !ok {
		tb.Skip("no chromium browser")
	}
	mux := http.NewServeMux()
	serve := func(body func() string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(body()))
		}
	}
	mux.HandleFunc("/form", serve(formPage))
	mux.HandleFunc("/inputs", serve(inputsPage))
	mux.HandleFunc("/links", serve(linksPage))
	mux.HandleFunc("/shadow", serve(shadowPage))
	mux.HandleFunc("/iframe", serve(iframePage))
	mux.HandleFunc("/waitref", serve(waitRefPage))
	mux.HandleFunc("/events", serve(eventsPage))
	mux.HandleFunc("/frames", serve(framesPage))
	mux.HandleFunc("/frames/inner1", serve(framesInner1))
	mux.HandleFunc("/frames/inner2", serve(framesInner2))
	mux.HandleFunc("/frames/inner3", serve(framesInner3))
	mux.HandleFunc("/data", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte("slow"))
	})
	registerFixtureRoutes(mux)
	mux.HandleFunc("/", serve(testPage))
	srv := httptest.NewServer(mux)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	opts := append([]Option{WithHeadless(true), WithNoSandbox(true), WithRuntimeEvents(true)}, extra...)
	b, err := Launch(ctx, opts...)
	if err != nil {
		srv.Close()
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		_ = b.Close()
		srv.Close()
	})
	return b, srv.URL
}

var refRe = regexp.MustCompile(`\[ref=(e\d+)\]`)

func refAfter(tb testing.TB, tree, label string) string {
	tb.Helper()
	for _, line := range strings.Split(tree, "\n") {
		if strings.Contains(line, label) {
			if m := refRe.FindStringSubmatch(line); len(m) == 2 {
				return m[1]
			}
		}
	}
	tb.Fatalf("no ref for %q in:\n%s", label, tree)
	return ""
}
