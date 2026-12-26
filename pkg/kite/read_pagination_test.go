package kite

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"
)

var readFooterRE = regexp.MustCompile(`^\.\[read (\d+)\.\.(\d+) of (\d+) chars; (?:call read with offset=(\d+)|end)\]$`)

// splitReadChunk splits a core Read chunk into body and footer.
func splitReadChunk(t *testing.T, chunk string) (body, footer string, start, end, total, next int, hasMore bool) {
	t.Helper()
	if strings.HasPrefix(chunk, ".[read ") {
		footer = chunk
	} else {
		idx := strings.LastIndex(chunk, "\n.[read ")
		if idx < 0 {
			t.Fatalf("chunk has no footer: %q", chunk)
		}
		body = chunk[:idx]
		footer = chunk[idx+1:]
	}
	m := readFooterRE.FindStringSubmatch(footer)
	if m == nil {
		t.Fatalf("bad footer %q", footer)
	}
	mustAtoi := func(s string) int {
		var n int
		for _, r := range s {
			n = n*10 + int(r-'0')
		}
		return n
	}
	start = mustAtoi(m[1])
	end = mustAtoi(m[2])
	total = mustAtoi(m[3])
	if m[4] != "" {
		next = mustAtoi(m[4])
		hasMore = true
	}
	return
}

func TestReadPaginationReassembles(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/longread")
	if err != nil {
		t.Fatal(err)
	}
	full, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var rebuilt strings.Builder
	offset := 0
	for {
		chunk, err := p.Read(ctx, ReadOptions{Offset: offset, MaxChars: 500})
		if err != nil {
			t.Fatal(err)
		}
		body, _, start, end, total, next, hasMore := splitReadChunk(t, chunk)
		if start != offset {
			t.Fatalf("start = %d, want offset %d", start, offset)
		}
		if end-start != len([]rune(body)) {
			t.Fatalf("body runes = %d, end-start = %d", len([]rune(body)), end-start)
		}
		if total != len([]rune(full)) {
			t.Fatalf("total = %d, want %d", total, len([]rune(full)))
		}
		if strings.Contains(chunk, "…[truncated]") || strings.ContainsRune(chunk, '\uFFFD') {
			t.Fatalf("bad chunk content: %q", chunk)
		}
		rebuilt.WriteString(body)
		if !hasMore {
			if next != 0 {
				t.Fatalf("end footer next = %d", next)
			}
			break
		}
		if next != end {
			t.Fatalf("next = %d, want end %d", next, end)
		}
		offset = next
	}
	if rebuilt.String() != full {
		t.Fatalf("reassembled length %d != full %d", len(rebuilt.String()), len(full))
	}
}

func TestReadRuneSafePagination(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/emoji")
	if err != nil {
		t.Fatal(err)
	}
	full, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var rebuilt strings.Builder
	offset := 0
	for {
		chunk, err := p.Read(ctx, ReadOptions{Offset: offset, MaxChars: 7})
		if err != nil {
			t.Fatal(err)
		}
		if strings.ContainsRune(chunk, '\uFFFD') {
			t.Fatalf("replacement rune in chunk: %q", chunk)
		}
		body, _, start, end, total, next, hasMore := splitReadChunk(t, chunk)
		if start != offset || end-start != len([]rune(body)) || total != len([]rune(full)) {
			t.Fatalf("chunk indexes start=%d end=%d body=%d total=%d full=%d", start, end, len([]rune(body)), total, len([]rune(full)))
		}
		rebuilt.WriteString(body)
		if !hasMore {
			break
		}
		offset = next
	}
	if rebuilt.String() != full {
		t.Fatalf("reassembled != full\n%q\n%q", rebuilt.String(), full)
	}
}

func TestReadDoesNotSplitFenceOrLink(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/fence")
	if err != nil {
		t.Fatal(err)
	}
	full, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first, err := p.Read(ctx, ReadOptions{MaxChars: 100})
	if err != nil {
		t.Fatal(err)
	}
	body, _, _, _, _, _, _ := splitReadChunk(t, first)
	if strings.Count(body, "```")%2 != 0 {
		t.Fatalf("first chunk split a fence:\n%s", body)
	}
	if !strings.Contains(body, "```") {
		t.Fatalf("first chunk did not include the fence:\n%s", body)
	}
	offset := 0
	var rebuilt strings.Builder
	for {
		chunk, err := p.Read(ctx, ReadOptions{Offset: offset, MaxChars: 100})
		if err != nil {
			t.Fatal(err)
		}
		bdy, _, _, _, _, next, hasMore := splitReadChunk(t, chunk)
		if strings.Contains(bdy, "[long link text]") && !strings.Contains(bdy, "](https://example.com/long)") {
			t.Fatalf("chunk split a link:\n%s", bdy)
		}
		if strings.Count(bdy, "```")%2 != 0 {
			t.Fatalf("chunk split a fence:\n%s", bdy)
		}
		rebuilt.WriteString(bdy)
		if !hasMore {
			break
		}
		offset = next
	}
	if rebuilt.String() != full {
		t.Fatalf("reassembled != full\n%q\n%q", rebuilt.String(), full)
	}
}

func TestReadCoreValidation(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Read(ctx, ReadOptions{Offset: -1}); err == nil || !strings.Contains(err.Error(), "offset") {
		t.Fatalf("offset error = %v", err)
	}
	if _, err := p.Read(ctx, ReadOptions{MaxChars: -1}); err == nil || !strings.Contains(err.Error(), "max_chars") {
		t.Fatalf("max_chars error = %v", err)
	}
}

func TestReadFrameAndArticleModeAndMetadata(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Test main/article mode + metadata header + boilerplate removal.
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval(ctx, `() => {
		document.title = 'Article Title';
		document.body.innerHTML = '<nav>NavBoilerplate</nav><main><article><h1>Story</h1><p>MainBodyText</p></article></main><footer>FooterBoilerplate</footer>';
		return true;
	}`); err != nil {
		t.Fatal(err)
	}
	md, err := p.Read(ctx, ReadOptions{Mode: "article", Metadata: true})
	if err != nil {
		t.Fatalf("Read article+metadata failed: %v", err)
	}
	if !strings.Contains(md, `title: "Article Title"`) || !strings.Contains(md, "MainBodyText") {
		t.Fatalf("article read missing title/body:\n%s", md)
	}
	if strings.Contains(md, "NavBoilerplate") || strings.Contains(md, "FooterBoilerplate") {
		t.Fatalf("article read leaked boilerplate:\n%s", md)
	}

	// Test frame scoping on /frames.
	pf, err := b.Page(ctx, base+"/frames")
	if err != nil {
		t.Fatal(err)
	}
	frameMD, err := pf.Read(ctx, ReadOptions{Frame: "f1"})
	if err != nil {
		t.Fatalf("Read(Frame: f1) failed: %v", err)
	}
	if !strings.Contains(frameMD, "One B") {
		t.Fatalf("frame read unexpected: %q", frameMD)
	}
}
