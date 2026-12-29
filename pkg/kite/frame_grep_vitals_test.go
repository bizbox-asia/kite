package kite

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIssue62EvalInFrame(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	frames, err := p.Frames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) < 2 {
		t.Fatalf("frames = %+v, want main + f1", frames)
	}
	got, err := p.EvalInFrame(ctx, "f1", "document.querySelector('#inner').placeholder")
	if err != nil {
		t.Fatalf("EvalInFrame placeholder: %v", err)
	}
	if got.String() != "Inner field" {
		t.Fatalf("EvalInFrame placeholder = %q, want %q", got.String(), "Inner field")
	}
	got, err = p.EvalInFrame(ctx, "f1", `(v) => { const el = document.querySelector('#inner'); el.value = v; return el.value; }`, "from-frame")
	if err != nil {
		t.Fatalf("EvalInFrame with arg: %v", err)
	}
	if got.String() != "from-frame" {
		t.Fatalf("EvalInFrame arg result = %q, want from-frame", got.String())
	}
	if _, err := p.EvalInFrame(ctx, "f99", "1+1"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("EvalInFrame unknown frame err = %v, want not found", err)
	}
}

func TestIssue63GrepMetadataAndShadowContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body>
<div>first line</div>
<div>second needle</div>
<div>third line</div>
<div id="host"></div>
<script>
const sr = document.getElementById('host').attachShadow({mode: 'open'});
sr.innerHTML = '<div>shadow needle</div>';
</script></body></html>`)
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	matches, err := p.GrepMatches(ctx, "needle", GrepOptions{Over: "content"})
	if err != nil {
		t.Fatalf("GrepMatches: %v", err)
	}
	if len(matches) < 2 {
		t.Fatalf("GrepMatches = %+v, want both light DOM and Shadow DOM matches", matches)
	}
	var sawLight, sawShadow bool
	for _, m := range matches {
		if m.Text == "second needle" {
			sawLight = true
			if m.Line != 2 {
				t.Errorf("light DOM match line = %d, want 2", m.Line)
			}
			if m.Offset != len("first line\n") {
				t.Errorf("light DOM match offset = %d, want %d", m.Offset, len("first line\n"))
			}
		}
		if m.Text == "shadow needle" {
			sawShadow = true
			if m.Line < 3 {
				t.Errorf("shadow DOM match line = %d, want >= 3", m.Line)
			}
			if m.Offset <= 0 {
				t.Errorf("shadow DOM match offset = %d, want > 0", m.Offset)
			}
		}
	}
	if !sawLight || !sawShadow {
		t.Fatalf("matches = %+v, want light=%v shadow=%v", matches, sawLight, sawShadow)
	}
	plain, err := p.Grep(ctx, "shadow needle", GrepOptions{Over: "content"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) != 1 || plain[0] != "shadow needle" {
		t.Fatalf("Grep(over=content) = %v, want [shadow needle]", plain)
	}
}

func TestIssue59WebVitalsMeasuresLCPAndCLS(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>Vitals</title><body>
<h1 id="hero" style="font-size:80px">Large hero heading</h1>
<div style="height:1500px">spacer</div></body>`)
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.body.insertAdjacentHTML('afterbegin', '<div style="height:120px">shift</div>');
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	var want struct {
		LCP *float64 `json:"lcp"`
		CLS *float64 `json:"cls"`
	}
	var obsStr string
	deadline := time.Now().Add(5 * time.Second)
	for {
		obs, err := p.Eval(ctx, `async () => new Promise(resolve => {
			const out = { lcp: null, cls: null };
			new PerformanceObserver(list => { const es = list.getEntries(); if (es.length) out.lcp = es[es.length - 1].startTime; })
				.observe({ type: 'largest-contentful-paint', buffered: true });
			new PerformanceObserver(list => { let sum = 0; for (const e of list.getEntries()) sum += e.value; out.cls = sum; })
				.observe({ type: 'layout-shift', buffered: true });
			setTimeout(() => resolve(out), 100);
		})`)
		if err != nil {
			t.Fatal(err)
		}
		obsStr = obs.String()
		if err := obs.Unmarshal(&want); err != nil {
			t.Fatal(err)
		}
		if want.LCP != nil && want.CLS != nil {
			break
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Logf("PerformanceObserver measured: %s", obsStr)
	rep, err := p.WebVitals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rep.LCP == nil || rep.CLS == nil {
		t.Fatalf("WebVitals returned LCP=%v CLS=%v (unmeasured=%v), want measured values", rep.LCP, rep.CLS, rep.Unmeasured)
	}
	if want.LCP != nil && math.Abs(*rep.LCP-*want.LCP) > 1 {
		t.Errorf("LCP = %v, PerformanceObserver = %v", *rep.LCP, *want.LCP)
	}
	if want.CLS != nil && math.Abs(*rep.CLS-*want.CLS) > 0.001 {
		t.Errorf("CLS = %v, PerformanceObserver = %v", *rep.CLS, *want.CLS)
	}
}

func TestIssue59WebVitalsINPAfterInteraction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<!doctype html><title>INP</title><body>
<button id="slow" style="width:200px;height:60px">Slow</button>
<script>
document.getElementById('slow').addEventListener('click', () => {
  const start = performance.now();
  while (performance.now() - start < 80) {}
});
</script></body>`)
	}))
	defer srv.Close()

	b, _ := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := b.Page(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `button "Slow"`)
	if err := p.Click(ctx, ref); err != nil {
		t.Fatal(err)
	}
	time.Sleep(350 * time.Millisecond)
	rep, err := p.WebVitals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rep.INP == nil || *rep.INP <= 0 {
		t.Fatalf("WebVitals after slow click INP=%v unmeasured=%v, want measured INP > 0", rep.INP, rep.Unmeasured)
	}
}
