package kite

import (
	"context"
	"math"
	"testing"
	"time"
)

func TestNormalizeHumanPauseOptions(t *testing.T) {
	got, err := NormalizeHumanPauseOptions(HumanPauseOptions{})
	if err != nil || got.MinMs != DefaultHumanPauseMinMs || got.MaxMs != DefaultHumanPauseMaxMs {
		t.Fatalf("defaults = %+v err=%v, want %v/%v", got, err, DefaultHumanPauseMinMs, DefaultHumanPauseMaxMs)
	}
	got, err = NormalizeHumanPauseOptions(HumanPauseOptions{MinMs: 120})
	if err != nil || got.MinMs != 120 || got.MaxMs != 120 {
		t.Fatalf("min-only = %+v err=%v, want 120/120", got, err)
	}
	if _, err := NormalizeHumanPauseOptions(HumanPauseOptions{MinMs: -1, MaxMs: 10}); err == nil {
		t.Fatal("negative min_ms accepted")
	}
	if _, err := NormalizeHumanPauseOptions(HumanPauseOptions{MinMs: 10, MaxMs: -1}); err == nil {
		t.Fatal("negative max_ms accepted")
	}
	if _, err := NormalizeHumanPauseOptions(HumanPauseOptions{MinMs: 200, MaxMs: 100}); err == nil {
		t.Fatal("max_ms < min_ms accepted")
	}
}

func TestHumanPauseDurationDriftAndCancellation(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	installHumanRecorder(t, ctx, p)
	teleport := func(x, y float64) {
		t.Helper()
		if err := p.MouseMoveWith(ctx, x, y, &HumanOptions{Enabled: boolPtr(false)}); err != nil {
			t.Fatalf("teleport: %v", err)
		}
	}

	teleport(500, 150)
	resetHumanRecorder(t, ctx, p)
	start := time.Now()
	res, err := p.HumanPause(ctx, HumanPauseOptions{MinMs: 120, MaxMs: 220, Drift: true})
	elapsed := float64(time.Since(start)) / float64(time.Millisecond)
	if err != nil {
		t.Fatalf("HumanPause drift: %v", err)
	}
	if res.DurationMs < 120 || res.DurationMs > 220 {
		t.Fatalf("pause duration = %v, want within [120,220]", res.DurationMs)
	}
	if elapsed < 105 || elapsed > 370 {
		t.Fatalf("pause wall time = %.0fms, want within [120,220] envelope", elapsed)
	}
	rec := readHumanRecorder(t, ctx, p)
	if res.DriftEvents < 3 {
		t.Fatalf("drift events = %d, want >= 3", res.DriftEvents)
	}
	if len(rec.Moves) != res.DriftEvents {
		t.Fatalf("recorded mousemoves = %d, want drift_events=%d", len(rec.Moves), res.DriftEvents)
	}
	vw, vh := p.viewportSize(ctx)
	maxDist := 0.0
	for _, m := range rec.Moves {
		if m.X < 0 || m.Y < 0 || (vw > 0 && m.X > vw) || (vh > 0 && m.Y > vh) {
			t.Fatalf("drift point outside viewport (%v,%v) viewport=%vx%v", m.X, m.Y, vw, vh)
		}
		if d := math.Hypot(m.X-500, m.Y-150); d > maxDist {
			maxDist = d
		}
	}
	if maxDist > 25 {
		t.Fatalf("drift moved %.1fpx from start, want small bounded micro-drift (<= 25px)", maxDist)
	}

	// drift:false pauses without emitting mousemove events.
	teleport(500, 150)
	resetHumanRecorder(t, ctx, p)
	start = time.Now()
	res, err = p.HumanPause(ctx, HumanPauseOptions{MinMs: 80, MaxMs: 120})
	elapsed = float64(time.Since(start)) / float64(time.Millisecond)
	if err != nil {
		t.Fatalf("HumanPause quiet: %v", err)
	}
	if res.DurationMs < 80 || res.DurationMs > 120 {
		t.Fatalf("quiet pause duration = %v, want within [80,120]", res.DurationMs)
	}
	if elapsed < 65 || elapsed > 270 {
		t.Fatalf("quiet pause wall time = %.0fms, want within [80,120] envelope", elapsed)
	}
	if res.DriftEvents != 0 {
		t.Fatalf("quiet drift events = %d, want 0", res.DriftEvents)
	}
	rec = readHumanRecorder(t, ctx, p)
	if len(rec.Moves) != 0 {
		t.Fatalf("quiet pause emitted %d mousemove events, want 0", len(rec.Moves))
	}

	// Drift near a viewport edge stays inside the viewport and bounded.
	teleport(5, 5)
	resetHumanRecorder(t, ctx, p)
	res, err = p.HumanPause(ctx, HumanPauseOptions{MinMs: 60, MaxMs: 90, Drift: true})
	if err != nil {
		t.Fatalf("edge HumanPause: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if res.DriftEvents < 3 || len(rec.Moves) != res.DriftEvents {
		t.Fatalf("edge drift events = %d recorded=%d, want >=3 matching", res.DriftEvents, len(rec.Moves))
	}
	for _, m := range rec.Moves {
		if m.X < 0 || m.Y < 0 || (vw > 0 && m.X > vw) || (vh > 0 && m.Y > vh) {
			t.Fatalf("edge drift point outside viewport (%v,%v) viewport=%vx%v", m.X, m.Y, vw, vh)
		}
		if d := math.Hypot(m.X-5, m.Y-5); d > 30 {
			t.Fatalf("edge drift moved %.1fpx from (5,5), want bounded", d)
		}
	}

	// Context cancellation interrupts a long pause promptly.
	shortCtx, shortCancel := context.WithTimeout(ctx, 60*time.Millisecond)
	defer shortCancel()
	start = time.Now()
	_, err = p.HumanPause(shortCtx, HumanPauseOptions{MinMs: 600, MaxMs: 600, Drift: true})
	elapsed = float64(time.Since(start)) / float64(time.Millisecond)
	if err == nil {
		t.Fatal("cancelled HumanPause returned nil error")
	}
	if elapsed > 400 {
		t.Fatalf("cancelled pause took %.0fms, want prompt cancellation", elapsed)
	}

	// ReadDwell is an alias for the same pause action.
	resetHumanRecorder(t, ctx, p)
	res, err = p.ReadDwell(ctx, HumanPauseOptions{MinMs: 40, MaxMs: 60})
	if err != nil {
		t.Fatalf("ReadDwell: %v", err)
	}
	if res.DurationMs < 40 || res.DurationMs > 60 || res.DriftEvents != 0 {
		t.Fatalf("ReadDwell result = %+v, want quiet 40-60ms", res)
	}
}
