package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"
)

type navPhaseRun struct {
	Iteration  int     `json:"iteration"`
	CallMs     float64 `json:"page_navigate_call_ms"`
	LoaderMs   float64 `json:"loader_commit_ms"`
	CompleteMs float64 `json:"ready_complete_ms"`
	SettleMs   float64 `json:"settle_ms"`
	TotalMs    float64 `json:"total_ms"`
}

type navPhaseSummary struct {
	MinMs    float64 `json:"min_ms"`
	MedianMs float64 `json:"median_ms"`
	MeanMs   float64 `json:"mean_ms"`
	MaxMs    float64 `json:"max_ms"`
}

type navPhaseReport struct {
	URL                string          `json:"url"`
	Warmup             int             `json:"warmup"`
	Runs               []navPhaseRun   `json:"runs"`
	PageNavigate       navPhaseSummary `json:"page_navigate_call"`
	Loader             navPhaseSummary `json:"loader_commit"`
	Complete           navPhaseSummary `json:"ready_complete"`
	Settle             navPhaseSummary `json:"settle"`
	Total              navPhaseSummary `json:"total"`
	ProductionNoSettle navPhaseSummary `json:"production_navigate_no_settle"`
	ProductionDefault  navPhaseSummary `json:"production_navigate_default"`
}

func navPhaseStats(values []float64) navPhaseSummary {
	if len(values) == 0 {
		return navPhaseSummary{}
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	sum := 0.0
	for _, v := range sorted {
		sum += v
	}
	mid := len(sorted) / 2
	median := sorted[mid]
	if len(sorted)%2 == 0 {
		median = (sorted[mid-1] + sorted[mid]) / 2
	}
	return navPhaseSummary{
		MinMs:    sorted[0],
		MedianMs: median,
		MeanMs:   sum / float64(len(sorted)),
		MaxMs:    sorted[len(sorted)-1],
	}
}

func roundMs(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}

// TestNavigatePhaseBreakdown splits Navigate into its CDP call, loader commit,
// readyState=complete polling and adaptive settle phases. It is opt-in because
// it is a diagnostic, not a correctness test.
func TestNavigatePhaseBreakdown(t *testing.T) {
	if os.Getenv("KITE_PHASE_BREAKDOWN") != "1" {
		t.Skip("set KITE_PHASE_BREAKDOWN=1 to run the navigation phase breakdown")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	browser, base := newTestBrowser(t)
	p, err := browser.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}

	const warmup = 1
	const runs = 5
	var report navPhaseReport
	report.URL = base + "/"
	report.Warmup = warmup
	var calls, loaders, completes, settles, totals []float64

	for i := 0; i < warmup+runs; i++ {
		t0 := time.Now()
		var res struct {
			ErrorText string `json:"errorText"`
			LoaderID  string `json:"loaderId"`
		}
		if err := browser.conn.Call(ctx, p.SessionID, "Page.navigate", map[string]any{"url": base + "/"}, &res); err != nil {
			t.Fatal(err)
		}
		if res.ErrorText != "" {
			t.Fatal(res.ErrorText)
		}
		p.invalidateCache()
		t1 := time.Now()
		if err := p.waitLoader(ctx, res.LoaderID); err != nil {
			t.Fatal(err)
		}
		t2 := time.Now()
		initMut, err := p.waitDocumentComplete(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t3 := time.Now()
		if err := p.waitSettleFrom(ctx, initMut); err != nil {
			t.Fatal(err)
		}
		t4 := time.Now()

		run := navPhaseRun{
			Iteration:  i,
			CallMs:     roundMs(t1.Sub(t0)),
			LoaderMs:   roundMs(t2.Sub(t1)),
			CompleteMs: roundMs(t3.Sub(t2)),
			SettleMs:   roundMs(t4.Sub(t3)),
			TotalMs:    roundMs(t4.Sub(t0)),
		}
		t.Logf("run %d: call=%.1fms loader=%.1fms complete=%.1fms settle=%.1fms total=%.1fms",
			run.Iteration, run.CallMs, run.LoaderMs, run.CompleteMs, run.SettleMs, run.TotalMs)
		if i < warmup {
			continue
		}
		report.Runs = append(report.Runs, run)
		calls = append(calls, run.CallMs)
		loaders = append(loaders, run.LoaderMs)
		completes = append(completes, run.CompleteMs)
		settles = append(settles, run.SettleMs)
		totals = append(totals, run.TotalMs)
	}

	report.PageNavigate = navPhaseStats(calls)
	report.Loader = navPhaseStats(loaders)
	report.Complete = navPhaseStats(completes)
	report.Settle = navPhaseStats(settles)
	report.Total = navPhaseStats(totals)

	// Cross-check the production Navigate in both modes on the same page.
	measureNavigate := func(settle bool) navPhaseSummary {
		browser.SetNavigateSettle(settle)
		var samples []float64
		for i := 0; i < warmup+runs; i++ {
			start := time.Now()
			if err := p.Navigate(ctx, base+"/"); err != nil {
				t.Fatal(err)
			}
			elapsed := roundMs(time.Since(start))
			if i < warmup {
				continue
			}
			samples = append(samples, elapsed)
		}
		return navPhaseStats(samples)
	}
	report.ProductionNoSettle = measureNavigate(false)
	report.ProductionDefault = measureNavigate(true)
	t.Logf("production Navigate no-settle: min=%.1fms median=%.1fms mean=%.1fms max=%.1fms",
		report.ProductionNoSettle.MinMs, report.ProductionNoSettle.MedianMs, report.ProductionNoSettle.MeanMs, report.ProductionNoSettle.MaxMs)
	t.Logf("production Navigate default:  min=%.1fms median=%.1fms mean=%.1fms max=%.1fms",
		report.ProductionDefault.MinMs, report.ProductionDefault.MedianMs, report.ProductionDefault.MeanMs, report.ProductionDefault.MaxMs)
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("PHASE_BREAKDOWN_JSON %s\n", raw)
	if path := os.Getenv("KITE_PHASE_JSON"); path != "" {
		if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
