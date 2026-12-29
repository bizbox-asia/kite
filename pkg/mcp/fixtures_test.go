package mcp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const keysHTML = `<!doctype html><html><head><title>keys</title></head><body>
<input id=a aria-label="A"><input id=b aria-label="B"><input id=c aria-label="C">
<script>
  window.__ev = [];
  document.addEventListener('keydown', e => window.__ev.push(
    'down:' + e.key + ':' + e.code + ':ctrl=' + (e.ctrlKey ? 1 : 0) + ':shift=' + (e.shiftKey ? 1 : 0)));
  document.addEventListener('keyup', e => window.__ev.push(
    'up:' + e.key + ':' + e.code + ':ctrl=' + (e.ctrlKey ? 1 : 0) + ':shift=' + (e.shiftKey ? 1 : 0)));
</script>
</body></html>`

const visibilityHTML = `<!doctype html><html><head><title>vis</title></head><body>
<h1>Visibility</h1>
<details id="d1"><summary>Question</summary><p>HiddenAnswer</p><button>Answer button</button></details>
<details id="d2" open><summary>Open Q</summary><p>OpenAnswer</p></details>
<div style="display:contents"><a href="/signin">Sign in</a></div>
<div style="display:none"><p>Secret</p><button>Secret button</button></div>
<div style="visibility:hidden">HiddenByVisibility</div>
<div style="content-visibility:hidden">HiddenByContentVisibility</div>
<div style="opacity:0"><a href="/ghost">Ghost link</a></div>
</body></html>`

const passwordHTML = `<!doctype html><html><head><title>pw</title></head><body>
<form>
  <input id=user aria-label="User" value="alice">
  <input id=pw type=password aria-label="Password" value="hunter2">
  <input id=empty type=password aria-label="Empty password">
</form>
</body></html>`

const occlusionHTML = `<!doctype html><html><head><title>occlusion</title></head><body>
<button id="target" style="margin:40px;width:180px;height:48px">Target</button>
<div id="overlay" style="position:fixed;inset:0;z-index:99;background:rgba(0,0,0,.05)"></div>
<script>
  window.__targetClicks = 0; window.__overlayClicks = 0;
  document.getElementById('target').addEventListener('click', () => window.__targetClicks++);
  document.getElementById('overlay').addEventListener('click', () => window.__overlayClicks++);
</script></body></html>`

const actHTML = `<!doctype html><html><head><title>act</title></head><body>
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

const errorsHTML = `<!doctype html><html><head><title>errors</title></head><body>
<script>
  console.error('bad');
  setTimeout(() => { throw new Error('boom'); }, 0);
</script>
<img src="/missing-404.png">
</body></html>`

const throwsJS = "function boom() {\n  throw new Error(\"kaboom\");\n}\nboom();\n"

const cspHTML = `<!doctype html><html><head><title>csp</title>
<meta http-equiv="Content-Security-Policy" content="img-src 'none'">
</head><body><img src="/data.png"></body></html>`

const timersHTML = `<!doctype html><html><head><title>timers</title></head><body>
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

const waitsHTML = `<!doctype html><html><head><title>waits</title></head><body>
<div id=zero style="width:0;height:0"></div>
<div id=ah aria-hidden="true" style="width:10px;height:10px"></div>
<div id=inert inert style="width:10px;height:10px"></div>
<div id=ok style="width:10px;height:10px"></div>
<div id=none style="display:none;width:10px;height:10px"></div>
</body></html>`

const waits2HTML = `<!doctype html><html><head><title>waits2</title></head><body>
<button id=b disabled>B</button>
<input id=i readonly>
<input id=c type=checkbox>
<input id=t type=text>
</body></html>`

const stableHTML = `<!doctype html><html><head><title>stable</title></head><body>
<div id=static style="width:20px;height:20px"></div>
<div id=stable style="position:absolute;left:0;top:60px;width:20px;height:20px;background:red"></div>
<script>
document.getElementById('stable').animate([{left:'0px'},{left:'100px'}], {duration: 800, fill: 'forwards'});
</script>
</body></html>`

const lateTextHTML = `<!doctype html><html><head><title>late</title></head><body>
<div id=late>late</div>
<script>setTimeout(() => { document.body.insertAdjacentHTML('beforeend', '<span id=done>Done</span>'); }, 300);</script>
</body></html>`

const urlTextHTML = `<!doctype html><html><head><title>urltext</title></head><body>
<div id=loading>Loading</div>
</body></html>`

const goneHTML = `<!doctype html><html><head><title>gone</title></head><body>
<div id=gone>gone</div>
<script>setTimeout(() => document.getElementById('gone').remove(), 200);</script>
</body></html>`

const deepHTML = `<!doctype html><html><head><title>deep</title></head><body>
<div id=host></div>
<iframe id=fiFrame src="/frames" title="deep frame"></iframe>
<script>
const host = document.getElementById('host');
const sr = host.attachShadow({mode:'open'});
sr.innerHTML = '<div id=deep style="display:none;width:10px;height:10px">Deep</div>';
setTimeout(() => { sr.getElementById('deep').style.display = 'block'; }, 200);
</script>
</body></html>`

func longreadHTML() string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html><head><title>longread</title></head><body>`)
	for i := 0; i < 10; i++ {
		b.WriteString(`<h2>Section `)
		b.WriteString(string(rune('0' + i)))
		b.WriteString(`</h2>`)
	}
	for i := 0; i < 50; i++ {
		b.WriteString(`<p>Paragraph `)
		b.WriteString(strings.Repeat("word ", 8))
		b.WriteString(` 😀</p>`)
	}
	b.WriteString(`</body></html>`)
	return b.String()
}

const emojiHTML = `<!doctype html><html><head><title>emoji</title></head><body>
<p>Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀</p>
<p>Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀 Tiếng Việt 😀</p>
</body></html>`

const fenceHTML = `<!doctype html><html><head><title>fence</title></head><body>
<pre id=code>` + `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa` + `</pre>
<p><a href="https://example.com/long">long link text</a></p>
</body></html>`

const iframeOcclusionHTML = `<!doctype html><html><head><title>iframe-occlusion</title><style>#f{position:absolute;left:40px;top:40px;width:220px;height:120px}</style></head><body>
<iframe id="f" srcdoc='<button id="ib" style="width:100px;height:40px" onclick="window.__ibClicks=(window.__ibClicks||0)+1">IB</button>'></iframe>
<div id="overlay" style="display:none;position:fixed;inset:0;z-index:99"></div>
</body></html>`

const shadowOcclusionHTML = `<!doctype html><html><head><title>shadow-occlusion</title></head><body>
<div id="host" style="width:220px;height:80px"></div>
<div id="overlay" style="display:none;position:fixed;inset:0;z-index:99"></div>
<script>
const sr = document.getElementById('host').attachShadow({mode:'open'});
sr.innerHTML = '<button id="sb" style="width:120px;height:40px">Shadow</button>';
sr.getElementById('sb').addEventListener('click', () => window.__sbClicks = (window.__sbClicks || 0) + 1);
</script>
</body></html>`

const shapeHTML = `<!doctype html><html><head><title>shape</title>
<script type="application/json" id="product-state">{"sku":"BK-1001","stock":12,"authors":[{"name":"Alice Nguyen"},{"name":"Bob Tran"}]}</script>
</head><body>
<article class="product">
  <h2 class="title">Dynamic Widget</h2>
  <ul class="specs"><li><strong>Publisher:</strong> Acme Press</li><li><strong>Pages:</strong> 320</li></ul>
  <span class="price">199.000đ</span>
</article>
<article class="product">
  <h2 class="title">Second Widget</h2>
  <ul class="specs"><li><strong>Publisher:</strong> Beta Press</li></ul>
  <span class="price">99.000đ</span>
</article>
</body></html>`

func newFixtureMux() *http.ServeMux {
	mux := http.NewServeMux()
	html := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, body)
		}
	}
	mux.HandleFunc("/frames", html(framesHTML))
	mux.HandleFunc("/keys", html(keysHTML))
	mux.HandleFunc("/visibility", html(visibilityHTML))
	mux.HandleFunc("/password", html(passwordHTML))
	mux.HandleFunc("/occlusion", html(occlusionHTML))
	mux.HandleFunc("/act", html(actHTML))
	mux.HandleFunc("/errors", html(errorsHTML))
	mux.HandleFunc("/csp", html(cspHTML))
	mux.HandleFunc("/longread", html(longreadHTML()))
	mux.HandleFunc("/emoji", html(emojiHTML))
	mux.HandleFunc("/fence", html(fenceHTML))
	mux.HandleFunc("/timers", html(timersHTML))
	mux.HandleFunc("/waits", html(waitsHTML))
	mux.HandleFunc("/waits2", html(waits2HTML))
	mux.HandleFunc("/stable", html(stableHTML))
	mux.HandleFunc("/late-text", html(lateTextHTML))
	mux.HandleFunc("/url-text", html(urlTextHTML))
	mux.HandleFunc("/gone", html(goneHTML))
	mux.HandleFunc("/deep", html(deepHTML))
	mux.HandleFunc("/iframe-occlusion", html(iframeOcclusionHTML))
	mux.HandleFunc("/shadow-occlusion", html(shadowOcclusionHTML))
	mux.HandleFunc("/second", html(`<!doctype html><html><head><title>second</title></head><body><h1>Second Page</h1></body></html>`))
	mux.HandleFunc("/shape", html(shapeHTML))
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
	mux.HandleFunc("/data", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "payload")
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
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = io.WriteString(w, "slow")
	})
	mux.HandleFunc("/many", html(strings.Repeat("<button>btn</button>", 500)))
	mux.HandleFunc("/net", html(`<!doctype html><html><head><title>net</title></head><body><script>
fetch('/slow').then(r=>r.text());
fetch('/echo',{method:'POST',headers:{'Content-Type':'application/json'},body:'{"a":1}'});
fetch('/redir');
fetch('/missing');
</script></body></html>`))
	mux.HandleFunc("/", html(formHTML))
	return mux
}

func newFixtureServer(t testing.TB) string {
	t.Helper()
	srv := httptest.NewServer(newFixtureMux())
	t.Cleanup(srv.Close)
	return srv.URL
}

func callOKText(t *testing.T, h *harness, id int, name string, args map[string]any) string {
	t.Helper()
	resp := h.call(id, name, args)
	if h.isError(resp) {
		t.Fatalf("%s failed: %s", name, h.text(resp))
	}
	return h.text(resp)
}

func callErrorText(t *testing.T, h *harness, id int, name string, args map[string]any) string {
	t.Helper()
	resp := h.call(id, name, args)
	if !h.isError(resp) {
		t.Fatalf("%s succeeded, want error: %s", name, h.text(resp))
	}
	return h.text(resp)
}

func listTools(t *testing.T, h *harness, id int) []map[string]any {
	t.Helper()
	h.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/list"})
	resp := h.recv()
	result, _ := resp["result"].(map[string]any)
	raw, _ := json.Marshal(result["tools"])
	var tools []map[string]any
	if err := json.Unmarshal(raw, &tools); err != nil {
		t.Fatalf("decode tools: %v", err)
	}
	return tools
}

func toolByName(tools []map[string]any, name string) map[string]any {
	for _, tool := range tools {
		if tool["name"] == name {
			return tool
		}
	}
	return nil
}
