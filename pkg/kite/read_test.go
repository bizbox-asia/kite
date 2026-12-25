package kite

import (
	"context"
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
