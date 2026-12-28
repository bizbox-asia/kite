package kite

import (
	"context"
	"testing"
	"time"
)

func behaviorWarningsContain(warnings []string, want string) bool {
	for _, w := range warnings {
		if w == want {
			return true
		}
	}
	return false
}

func TestBehaviorProbeDistinguishesSyntheticAndHumanClicks(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	goRef := refAfter(t, snap.Tree, `button "Go"`)
	searchRef := refAfter(t, snap.Tree, `textbox "Search products"`)

	// Instant synthetic click: one teleport mousemove, near-zero timing spread.
	if err := p.Click(ctx, goRef); err != nil {
		t.Fatalf("default click: %v", err)
	}
	rep, err := p.BehaviorProbe(ctx, BehaviorProbeOptions{Reset: true})
	if err != nil {
		t.Fatalf("BehaviorProbe after default click: %v", err)
	}
	if !rep.Synthetic {
		t.Fatalf("instant click report = %+v, want synthetic=true", rep)
	}
	if rep.MouseMoves > 1 {
		t.Fatalf("instant click mouse_moves = %d, want <= 1", rep.MouseMoves)
	}
	if !behaviorWarningsContain(rep.Warnings, "insufficient_pointer_motion") {
		t.Fatalf("instant click warnings = %v, want insufficient_pointer_motion", rep.Warnings)
	}
	if !rep.AllTrusted || rep.UntrustedEvents != 0 {
		t.Fatalf("instant click trust = all_trusted:%v untrusted:%d, want trusted CDP input", rep.AllTrusted, rep.UntrustedEvents)
	}
	if rep.PathCurvature > 0.5 {
		t.Fatalf("instant click path_curvature = %v, want ~0", rep.PathCurvature)
	}
	if rep.Clicks < 1 {
		t.Fatalf("instant click clicks = %d, want >=1", rep.Clicks)
	}

	// Teleport far away so the human Bezier click has room to curve; reset log.
	if err := p.MouseMove(ctx, 700, 500); err != nil {
		t.Fatal(err)
	}
	if _, err := p.BehaviorProbe(ctx, BehaviorProbeOptions{Reset: true}); err != nil {
		t.Fatalf("behavior reset: %v", err)
	}
	if err := p.ClickWith(ctx, goRef, ClickOptions{Human: &HumanOptions{MoveMs: 400}}); err != nil {
		t.Fatalf("human click: %v", err)
	}
	rep, err = p.BehaviorProbe(ctx, BehaviorProbeOptions{Reset: true})
	if err != nil {
		t.Fatalf("BehaviorProbe after human click: %v", err)
	}
	if rep.Synthetic {
		t.Fatalf("human Bezier click report = %+v, want synthetic=false warnings=%v", rep, rep.Warnings)
	}
	if len(rep.Warnings) != 0 {
		t.Fatalf("human Bezier click warnings = %v, want none", rep.Warnings)
	}
	if rep.MouseMoves < 5 {
		t.Fatalf("human click mouse_moves = %d, want multi-step >=5", rep.MouseMoves)
	}
	if rep.PathCurvature <= 2 {
		t.Fatalf("human click path_curvature = %v, want curved path >2px", rep.PathCurvature)
	}
	if rep.MovementVariance <= 0 || rep.MovementXVariance <= 0 || rep.SpeedVariance <= 0 {
		t.Fatalf("human click movement stats = %+v, want non-zero movement/speed variance", rep)
	}
	if rep.TimingEntropy <= 0.25 {
		t.Fatalf("human click timing_entropy = %v, want positive timing entropy", rep.TimingEntropy)
	}
	if !rep.AllTrusted || rep.UntrustedEvents != 0 {
		t.Fatalf("human click trust = all_trusted:%v untrusted:%d", rep.AllTrusted, rep.UntrustedEvents)
	}

	// Human typing produces key events with variable cadence and high entropy.
	if err := p.FillWith(ctx, searchRef, "hello world", &HumanOptions{Enabled: boolPtr(true)}); err != nil {
		t.Fatalf("human typing: %v", err)
	}
	rep, err = p.BehaviorProbe(ctx, BehaviorProbeOptions{Reset: true})
	if err != nil {
		t.Fatalf("BehaviorProbe after human typing: %v", err)
	}
	if rep.KeyEvents < len("hello world") {
		t.Fatalf("human typing key_events = %d, want >= %d", rep.KeyEvents, len("hello world"))
	}
	if rep.KeyTimingEntropy <= 0.5 {
		t.Fatalf("human typing key_timing_entropy = %v, want variable cadence entropy > 0.5", rep.KeyTimingEntropy)
	}
	if rep.Synthetic {
		t.Fatalf("human typing report = %+v, want synthetic=false", rep)
	}

	// Untrusted script-dispatched events lower trust and raise a warning.
	if _, err := p.Eval(ctx, `() => { document.getElementById('go').dispatchEvent(new MouseEvent('click', {bubbles:true})); return true; }`); err != nil {
		t.Fatal(err)
	}
	rep, err = p.BehaviorProbe(ctx, BehaviorProbeOptions{Reset: true})
	if err != nil {
		t.Fatalf("BehaviorProbe after untrusted event: %v", err)
	}
	if rep.UntrustedEvents == 0 || rep.AllTrusted {
		t.Fatalf("untrusted event report = %+v, want untrusted_events>0 all_trusted=false", rep)
	}
	if !behaviorWarningsContain(rep.Warnings, "untrusted_input_events") {
		t.Fatalf("untrusted event warnings = %v, want untrusted_input_events", rep.Warnings)
	}
	if !rep.Synthetic {
		t.Fatalf("untrusted event report = %+v, want synthetic=true", rep)
	}

	// Reset yields an empty log report.
	rep, err = p.BehaviorProbe(ctx, BehaviorProbeOptions{Reset: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.TotalEvents != 0 || rep.MouseMoves != 0 || rep.KeyEvents != 0 {
		t.Fatalf("reset BehaviorProbe = %+v, want empty event counts", rep)
	}
	if !behaviorWarningsContain(rep.Warnings, "no_input_events") {
		t.Fatalf("empty BehaviorProbe warnings = %v, want no_input_events", rep.Warnings)
	}
}

func TestBehaviorProbeFingerprintReportIncludesTelemetry(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `button "Go"`)
	if err := p.Click(ctx, ref); err != nil {
		t.Fatal(err)
	}
	rep, err := p.FingerprintReport(ctx)
	if err != nil {
		t.Fatalf("FingerprintReport: %v", err)
	}
	if rep.Behavior.TotalEvents == 0 || rep.Behavior.MouseMoves == 0 {
		t.Fatalf("FingerprintReport behavior = %+v, want recorded click telemetry", rep.Behavior)
	}
	if rep.Audit.FingerprintSeed == "" {
		t.Fatalf("FingerprintReport audit seed = %+v, want non-empty", rep.Audit)
	}
}
