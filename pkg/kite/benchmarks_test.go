package kite

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/bizbox-asia/kite/internal/launcher"
)

// Benchmarks cover local primitives (Eval, Snapshot, AXTree, Click, Fill, GetAttribute,
// Find, EvalBatch, pipe Eval, EventLog, route match) and browser/page layers (launch,
// new page, no-settle navigation, Read/Grep/Wait/Act, EvalBatch scaling and multi-page
// concurrency).

func BenchmarkEval(b *testing.B) {
	browser, url := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, url)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.Eval(ctx, "1 + 1"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSnapshot(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/links")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.Snapshot(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAXTree(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/links")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.AXTree(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkClick(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/form")
	if err != nil {
		b.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		b.Fatal(err)
	}
	ref := refAfter(b, snap.Tree, `button "Go"`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := p.Click(ctx, ref); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFill(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/form")
	if err != nil {
		b.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		b.Fatal(err)
	}
	ref := refAfter(b, snap.Tree, `textbox "Search products"`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := p.Fill(ctx, ref, "hello"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGetAttributeCache(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/links")
	if err != nil {
		b.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		b.Fatal(err)
	}
	ref := firstLinkRef(b, snap)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.GetAttribute(ctx, ref, "href"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGetAttributeLive(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/links")
	if err != nil {
		b.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		b.Fatal(err)
	}
	ref := firstLinkRef(b, snap)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.liveGetAttribute(ctx, ref, "href"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFind(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/links")
	if err != nil {
		b.Fatal(err)
	}
	if _, err := p.Snapshot(ctx); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.Find("link 42"); err != nil {
			b.Fatal(err)
		}
	}
}

func firstLinkRef(tb testing.TB, snap Snapshot) string {
	tb.Helper()
	for _, n := range snap.Nodes {
		if n.Role == "link" {
			return n.Ref
		}
	}
	tb.Fatal("no link in snapshot")
	return ""
}

func BenchmarkEval20(b *testing.B) {
	browser, url := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, url)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := 0; j < 20; j++ {
			if _, err := p.Eval(ctx, "1 + 1"); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkEvalBatch20(b *testing.B) {
	browser, url := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, url)
	if err != nil {
		b.Fatal(err)
	}
	tasks := make([]EvalTask, 20)
	for i := range tasks {
		tasks[i] = EvalTask{Script: "1 + 1"}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.EvalBatch(ctx, tasks...); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEvalPipe(b *testing.B) {
	if _, ok := launcher.LookPath(); !ok {
		b.Skip("no chromium browser")
	}
	ctx := context.Background()
	browser, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true), WithPipe(true))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = browser.Close() })
	p, err := browser.Page(ctx, "")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.Eval(ctx, "1 + 1"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkNavigate(b *testing.B) {
	browser, url := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, url)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := p.Navigate(ctx, url); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEventLogUpsertNew(b *testing.B) {
	l := NewEventLog()
	for i := 0; i < eventCap; i++ {
		l.UpsertRequest(NetworkEntry{ID: fmt.Sprintf("init-%d", i)})
	}
	ids := make([]string, b.N)
	for i := range ids {
		ids[i] = fmt.Sprint(i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l.UpsertRequest(NetworkEntry{ID: ids[i], URL: "https://example.com"})
	}
}

func BenchmarkRouteMatch(b *testing.B) {
	engine := &Browser{}
	engine.routes = []routeRule{{pattern: "*/api/*", resp: RouteResponse{Body: "x"}}}
	url := "https://example.com/api/v1/products?page=42"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := engine.matchRoute(url, "", ""); !ok {
			b.Fatal("no match")
		}
	}
}

func BenchmarkLayerLaunch(b *testing.B) {
	if _, ok := launcher.LookPath(); !ok {
		b.Skip("no chromium browser")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		br, err := Launch(ctx, WithHeadless(true), WithNoSandbox(true))
		if err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		if err := br.Close(); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}

func BenchmarkLayerNewPage(b *testing.B) {
	browser, _ := newTestBrowser(b)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p, err := browser.NewPage(ctx, "", false)
		if err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		if err := p.Close(ctx); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}

func BenchmarkLayerNavigateNoSettle(b *testing.B) {
	browser, base := newTestBrowser(b, WithNavigateSettle(false))
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/form")
	if err != nil {
		b.Fatal(err)
	}
	// Warm up to a settled "/" before measuring: the initial page was opened
	// in no-settle mode and may still be doing work when the loop starts.
	if err := p.Navigate(ctx, base); err != nil {
		b.Fatal(err)
	}
	if err := p.WaitSettle(ctx); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := p.Navigate(ctx, base); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLayerRead(b *testing.B) {
	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "longread", path: "/longread"},
		{name: "links500", path: "/links"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			browser, base := newTestBrowser(b)
			ctx := context.Background()
			p, err := browser.Page(ctx, base+tc.path)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := p.Read(ctx); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkLayerGrepContent(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/longread")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.Grep(ctx, "word"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLayerGrepSnapshot(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/links")
	if err != nil {
		b.Fatal(err)
	}
	if _, err := p.Snapshot(ctx); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.Grep(ctx, "link 42", GrepOptions{Over: "snapshot"}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLayerWaitSelector(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/form")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := p.Wait(ctx, WaitOptions{Selector: "h1", State: StateVisible, Timeout: 10 * time.Second}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLayerActFillSnapshot(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/form")
	if err != nil {
		b.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		b.Fatal(err)
	}
	ref := refAfter(b, snap.Tree, `textbox "Search products"`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.Act(ctx, "fill", ActOptions{Ref: ref, Value: "hello", Snapshot: true}); err != nil {
			b.Fatal(err)
		}
	}
}

var benchBatchSizes = []int{1, 20, 100, 1000}

func BenchmarkLayerEvalBatchSizes(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/form")
	if err != nil {
		b.Fatal(err)
	}
	for _, n := range benchBatchSizes {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			tasks := make([]EvalTask, n)
			for i := range tasks {
				tasks[i] = EvalTask{Script: "1 + 1"}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				res, err := p.EvalBatch(ctx, tasks...)
				if err != nil {
					b.Fatal(err)
				}
				if len(res) != n || !res[n-1].OK {
					b.Fatalf("len=%d last=%+v", len(res), res[n-1])
				}
			}
		})
	}
}

func BenchmarkLayerEvalSequentialSizes(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx := context.Background()
	p, err := browser.Page(ctx, base+"/form")
	if err != nil {
		b.Fatal(err)
	}
	for _, n := range benchBatchSizes {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				for j := 0; j < n; j++ {
					if _, err := p.Eval(ctx, "1 + 1"); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func BenchmarkLayerParallelPages(b *testing.B) {
	browser, base := newTestBrowser(b)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for _, n := range []int{2, 4, 8} {
		b.Run(fmt.Sprintf("pages=%d", n), func(b *testing.B) {
			pages := make([]*Page, n)
			for i := range pages {
				p, err := browser.NewPage(ctx, base+"/form", false)
				if err != nil {
					b.Fatal(err)
				}
				pages[i] = p
			}
			b.Cleanup(func() {
				for _, p := range pages {
					_ = p.Close(ctx)
				}
			})
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				var wg sync.WaitGroup
				errCh := make(chan error, n)
				for _, p := range pages {
					wg.Add(1)
					go func(p *Page) {
						defer wg.Done()
						if _, err := p.Eval(ctx, "1 + 1"); err != nil {
							errCh <- err
						}
					}(p)
				}
				wg.Wait()
				close(errCh)
				for err := range errCh {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkRedactSecrets(b *testing.B) {
	b.Run("clean", func(b *testing.B) {
		s := "element #submit not found after 5000ms on page checkout"
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = RedactSecrets(s)
		}
	})
	b.Run("secret", func(b *testing.B) {
		s := "https://alice:hunter2@example.com/api?token=abc12345"
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = RedactSecrets(s)
		}
	})
}

func BenchmarkCleanExtractText(b *testing.B) {
	b.Run("clean_ascii", func(b *testing.B) {
		s := "Widget Pro Edition 2026"
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = cleanExtractText(s, false)
		}
	})
	b.Run("dirty_ws", func(b *testing.B) {
		s := "  Widget\u00a0Pro   Edition\u200b  "
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = cleanExtractText(s, false)
		}
	})
}
