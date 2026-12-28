package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"testing"
	"time"
)

func TestHumanProfileSpecsAndFittsDuration(t *testing.T) {
	cases := []struct {
		name            string
		minMs           float64
		maxMs           float64
		overshoot       bool
		preClickDwellMs float64
		holdMs          float64
		grabDwellMs     float64
		releaseDwellMs  float64
		wheelDurationMs float64
		typeMinMs       float64
		typeMaxMs       float64
		typePauseMs     float64
	}{
		{HumanProfileNatural, 250, 650, false, 70, 70, 70, 70, 420, 25, 85, 70},
		{HumanProfileSlow, 600, 1400, false, 110, 90, 110, 100, 720, 50, 130, 110},
		{HumanProfileCareful, 1000, 2200, true, 150, 120, 150, 140, 1100, 80, 190, 160},
	}
	for _, tc := range cases {
		spec, err := HumanProfileSpecFor(tc.name)
		if err != nil {
			t.Fatalf("HumanProfileSpecFor(%q): %v", tc.name, err)
		}
		if spec.Name != tc.name || spec.MinMs != tc.minMs || spec.MaxMs != tc.maxMs {
			t.Fatalf("spec(%q) = %+v, want min=%v max=%v", tc.name, spec, tc.minMs, tc.maxMs)
		}
		if spec.Overshoot != tc.overshoot {
			t.Fatalf("spec(%q) overshoot = %v, want %v", tc.name, spec.Overshoot, tc.overshoot)
		}
		if spec.PreClickDwellMs != tc.preClickDwellMs || spec.HoldMs != tc.holdMs {
			t.Fatalf("spec(%q) cadence = dwell=%v hold=%v, want %v/%v", tc.name, spec.PreClickDwellMs, spec.HoldMs, tc.preClickDwellMs, tc.holdMs)
		}
		if spec.GrabDwellMs != tc.grabDwellMs || spec.ReleaseDwellMs != tc.releaseDwellMs {
			t.Fatalf("spec(%q) drag cadence = grab=%v release=%v, want %v/%v", tc.name, spec.GrabDwellMs, spec.ReleaseDwellMs, tc.grabDwellMs, tc.releaseDwellMs)
		}
		if spec.WheelDurationMs != tc.wheelDurationMs {
			t.Fatalf("spec(%q) wheel duration = %v, want %v", tc.name, spec.WheelDurationMs, tc.wheelDurationMs)
		}
		if spec.TypeMinMs != tc.typeMinMs || spec.TypeMaxMs != tc.typeMaxMs || spec.TypePauseMs != tc.typePauseMs {
			t.Fatalf("spec(%q) typing = min=%v max=%v pause=%v, want %v/%v/%v", tc.name, spec.TypeMinMs, spec.TypeMaxMs, spec.TypePauseMs, tc.typeMinMs, tc.typeMaxMs, tc.typePauseMs)
		}
	}
	empty, err := HumanProfileSpecFor("")
	if err != nil || empty.Name != HumanProfileNatural {
		t.Fatalf("empty profile = %+v err=%v, want natural", empty, err)
	}
	if _, err := HumanProfileSpecFor("warp"); err == nil {
		t.Fatal("invalid profile accepted")
	}

	spec, _ := HumanProfileSpecFor(HumanProfileNatural)
	near := humanDurationMs(spec, 20, 40, 40)
	far := humanDurationMs(spec, 400, 40, 40)
	if far <= near {
		t.Fatalf("fitts duration not monotonic in distance: near=%v far=%v", near, far)
	}
	smallTarget := humanDurationMs(spec, 400, 16, 16)
	largeTarget := humanDurationMs(spec, 400, 120, 120)
	if smallTarget <= largeTarget {
		t.Fatalf("fitts duration not monotonic in target size: small=%v large=%v", smallTarget, largeTarget)
	}
	for _, dist := range []float64{0, 4, 40, 400, 4000} {
		got := humanDurationMs(spec, dist, 30, 30)
		if got < spec.MinMs || got > spec.MaxMs {
			t.Fatalf("duration(dist=%v) = %v outside [%v, %v]", dist, got, spec.MinMs, spec.MaxMs)
		}
	}
}

func TestResolveHumanOverrides(t *testing.T) {
	var off Browser
	r, err := off.resolveHuman(nil)
	if err != nil || r.enabled {
		t.Fatalf("default resolved = %+v err=%v, want disabled", r, err)
	}
	r, err = off.resolveHuman(&HumanOptions{MoveMs: 300})
	if err != nil || !r.enabled || r.moveMs != 300 {
		t.Fatalf("move_ms override = %+v err=%v, want enabled moveMs=300", r, err)
	}
	r, err = off.resolveHuman(&HumanOptions{Profile: HumanProfileSlow})
	if err != nil || !r.enabled || r.spec.Name != HumanProfileSlow {
		t.Fatalf("profile override = %+v err=%v, want slow", r, err)
	}
	r, err = off.resolveHuman(&HumanOptions{Enabled: boolPtr(false), MoveMs: 300})
	if err != nil || r.enabled {
		t.Fatalf("human:false override = %+v err=%v, want disabled", r, err)
	}
	if _, err := off.resolveHuman(&HumanOptions{Profile: "warp"}); err == nil {
		t.Fatal("invalid per-call profile accepted")
	}
	hold, dwell := 125.0, 85.0
	r, err = off.resolveHuman(&HumanOptions{HoldMs: &hold})
	if err != nil || !r.enabled || r.holdMs != hold || r.preClickDwellMs != 70 {
		t.Fatalf("hold_ms override = %+v err=%v, want enabled hold=125 dwell natural=70", r, err)
	}
	r, err = off.resolveHuman(&HumanOptions{PreClickDwellMs: &dwell})
	if err != nil || !r.enabled || r.preClickDwellMs != dwell {
		t.Fatalf("pre_click_dwell_ms override = %+v err=%v, want enabled dwell=85", r, err)
	}
	r, err = off.resolveHuman(&HumanOptions{Profile: HumanProfileCareful})
	if err != nil || !r.enabled || !r.overshoot || r.preClickDwellMs != 150 || r.holdMs != 120 {
		t.Fatalf("careful profile = %+v err=%v, want overshoot dwell=150 hold=120", r, err)
	}
	if r.grabDwellMs != 150 || r.releaseDwellMs != 140 {
		t.Fatalf("careful drag dwells = grab=%v release=%v, want 150/140", r.grabDwellMs, r.releaseDwellMs)
	}
	grab, release := 125.0, 95.0
	r, err = off.resolveHuman(&HumanOptions{GrabDwellMs: &grab, ReleaseDwellMs: &release})
	if err != nil || !r.enabled || r.grabDwellMs != grab || r.releaseDwellMs != release {
		t.Fatalf("drag dwell overrides = %+v err=%v, want grab=125 release=95 enabled", r, err)
	}
	wheelDur := 333.0
	r, err = off.resolveHuman(&HumanOptions{WheelDurationMs: &wheelDur})
	if err != nil || !r.enabled || r.wheelDurationMs != wheelDur {
		t.Fatalf("wheel duration override = %+v err=%v, want enabled duration=333", r, err)
	}
	if r.grabDwellMs != 70 || r.releaseDwellMs != 70 {
		t.Fatalf("wheel duration override kept drag defaults = %v/%v, want 70/70", r.grabDwellMs, r.releaseDwellMs)
	}
	typo := 0.25
	r, err = off.resolveHuman(&HumanOptions{TypoRate: &typo})
	if err != nil || !r.enabled || r.typoRate != typo || r.spec.TypeMinMs != 25 || r.spec.TypeMaxMs != 85 || r.spec.TypePauseMs != 70 {
		t.Fatalf("typo_rate override = %+v err=%v, want enabled typo=0.25 natural typing defaults", r, err)
	}
	if _, err := off.resolveHuman(&HumanOptions{TypoRate: humanFloatPtr(1.5)}); err == nil {
		t.Fatal("typo_rate > 1 accepted")
	}
	if _, err := off.resolveHuman(&HumanOptions{TypoRate: humanFloatPtr(-0.1)}); err == nil {
		t.Fatal("negative typo_rate accepted")
	}

	on := Browser{humanInput: true, humanProfile: HumanProfileSlow}
	r, err = on.resolveHuman(nil)
	if err != nil || !r.enabled || r.spec.Name != HumanProfileSlow || r.preClickDwellMs != 110 || r.holdMs != 90 {
		t.Fatalf("global slow = %+v err=%v, want slow enabled dwell=110 hold=90", r, err)
	}
	if r.grabDwellMs != 110 || r.releaseDwellMs != 100 {
		t.Fatalf("global slow drag dwells = grab=%v release=%v, want 110/100", r.grabDwellMs, r.releaseDwellMs)
	}
	if r.wheelDurationMs != 720 {
		t.Fatalf("global slow wheel duration = %v, want 720", r.wheelDurationMs)
	}
	if r.spec.TypeMinMs != 50 || r.spec.TypeMaxMs != 130 || r.spec.TypePauseMs != 110 {
		t.Fatalf("global slow typing spec = %+v, want 50/130/110", r.spec)
	}
	r, err = on.resolveHuman(&HumanOptions{TypoRate: &typo})
	if err != nil || !r.enabled || r.typoRate != typo || r.spec.Name != HumanProfileSlow {
		t.Fatalf("global slow + typo_rate = %+v err=%v", r, err)
	}
	r, err = on.resolveHuman(&HumanOptions{PreClickDwellMs: &dwell, HoldMs: &hold})
	if err != nil || !r.enabled || r.spec.Name != HumanProfileSlow || r.preClickDwellMs != dwell || r.holdMs != hold {
		t.Fatalf("global slow with cadence overrides = %+v err=%v", r, err)
	}
	r, err = on.resolveHuman(&HumanOptions{Enabled: boolPtr(false), HoldMs: &hold})
	if err != nil || r.enabled {
		t.Fatalf("global slow + human:false = %+v err=%v, want disabled", r, err)
	}
}

func TestPlanHumanMoveBezierOvershootAndJitter(t *testing.T) {
	const (
		sx, sy = 700.0, 500.0
		ex, ey = 100.0, 90.0
	)
	rnd := func() float64 { return 0.15 }
	plan := planHumanMove(sx, sy, ex, ey, 80, 24, 400, false, 0, rnd)
	if plan.DurationMs != 400 {
		t.Fatalf("plan duration = %v, want 400", plan.DurationMs)
	}
	if len(plan.Points) < 7 {
		t.Fatalf("plan points = %d, want multi-step (>= 7)", len(plan.Points))
	}
	if plan.Points[0].AtMs != 0 {
		t.Fatalf("first point AtMs = %v, want 0", plan.Points[0].AtMs)
	}
	last := plan.Points[len(plan.Points)-1]
	if last.X != ex || last.Y != ey || last.AtMs != plan.DurationMs {
		t.Fatalf("last point = %+v, want exact target (%v,%v) at %v", last, ex, ey, plan.DurationMs)
	}
	for i := 1; i < len(plan.Points); i++ {
		if plan.Points[i].AtMs < plan.Points[i-1].AtMs {
			t.Fatalf("non-monotonic timing at %d: %v < %v", i, plan.Points[i].AtMs, plan.Points[i-1].AtMs)
		}
	}
	// Curved path: an intermediate point deviates from the straight chord.
	dx, dy := ex-sx, ey-sy
	lineLen := math.Hypot(dx, dy)
	maxDev := 0.0
	fractional := false
	for _, pt := range plan.Points[1 : len(plan.Points)-1] {
		dev := math.Abs((pt.X-sx)*dy-(pt.Y-sy)*dx) / lineLen
		if dev > maxDev {
			maxDev = dev
		}
		if math.Abs(pt.X-math.Round(pt.X)) > 0.01 || math.Abs(pt.Y-math.Round(pt.Y)) > 0.01 {
			fractional = true
		}
	}
	if maxDev < 3 {
		t.Fatalf("bezier path too straight: max perpendicular deviation %.2f px", maxDev)
	}
	if !fractional {
		t.Fatal("glide path has no sub-pixel jitter")
	}

	over := planHumanMove(sx, sy, ex, ey, 80, 24, 800, true, 90, rnd)
	if over.DwellMs != 90 || over.DurationMs != 800 {
		t.Fatalf("overshoot plan timing = %+v, want duration 800 dwell 90", over)
	}
	lastOver := over.Points[len(over.Points)-1]
	if lastOver.X != ex || lastOver.Y != ey || lastOver.AtMs != 800 {
		t.Fatalf("overshoot final point = %+v, want exact target at 800ms", lastOver)
	}
	ux, uy := dx/lineLen, dy/lineLen
	maxPast := 0.0
	for _, pt := range over.Points {
		past := (pt.X-ex)*ux + (pt.Y-ey)*uy
		if past > maxPast {
			maxPast = past
		}
	}
	if maxPast < 4 {
		t.Fatalf("overshoot plan never passed the target: max %.2f px", maxPast)
	}
}

func TestHumanTypingDelayCadenceProfiles(t *testing.T) {
	natural, _ := HumanProfileSpecFor(HumanProfileNatural)
	half := func() float64 { return 0.5 }
	letter := humanTypingDelayMs(natural, 'q', 'x', half)
	if letter < natural.TypeMinMs || letter > natural.TypeMaxMs {
		t.Fatalf("letter delay = %v, want within [%v,%v]", letter, natural.TypeMinMs, natural.TypeMaxMs)
	}
	digraph := humanTypingDelayMs(natural, 't', 'h', half)
	if digraph >= letter {
		t.Fatalf("common digraph delay = %v, want less than normal letter delay %v", digraph, letter)
	}
	space := humanTypingDelayMs(natural, 'o', ' ', half)
	punct := humanTypingDelayMs(natural, 'o', '.', half)
	newline := humanTypingDelayMs(natural, 'o', '\n', half)
	for name, d := range map[string]float64{"space": space, "punct": punct, "newline": newline} {
		if d <= letter {
			t.Fatalf("%s delay = %v, want slightly longer than letter delay %v", name, d, letter)
		}
	}
	slow := humanTypingDelayMs(natural, 'q', 'x', func() float64 { return 0.1 })
	fast := humanTypingDelayMs(natural, 'q', 'x', func() float64 { return 0.9 })
	if slow == fast {
		t.Fatalf("letter delay not variable: both %v", slow)
	}
	slowSpec, _ := HumanProfileSpecFor(HumanProfileSlow)
	carefulSpec, _ := HumanProfileSpecFor(HumanProfileCareful)
	if humanTypingDelayMs(slowSpec, 'q', 'x', half) <= letter {
		t.Fatal("slow typing delay not slower than natural")
	}
	if humanTypingDelayMs(carefulSpec, 'q', 'x', half) <= humanTypingDelayMs(slowSpec, 'q', 'x', half) {
		t.Fatal("careful typing delay not slower than slow")
	}
}

func TestPlanHumanWheelInertialBurst(t *testing.T) {
	vals := []float64{0.1, 0.9, 0.3, 0.7, 0.2, 0.8}
	i := 0
	rnd := func() float64 {
		v := vals[i%len(vals)]
		i++
		return v
	}
	pulses := planHumanWheel(120, -600, 400, rnd)
	if len(pulses) < 4 {
		t.Fatalf("wheel pulses = %d, want >= 4", len(pulses))
	}
	if pulses[0].AtMs != 0 || pulses[len(pulses)-1].AtMs != 400 {
		t.Fatalf("wheel timing = first %v last %v, want 0 and 400", pulses[0].AtMs, pulses[len(pulses)-1].AtMs)
	}
	var sumX, sumY float64
	jittered := false
	for i, p := range pulses {
		sumX += p.DeltaX
		sumY += p.DeltaY
		if i > 0 {
			if p.AtMs < pulses[i-1].AtMs {
				t.Fatalf("wheel non-monotonic time at %d: %v < %v", i, p.AtMs, pulses[i-1].AtMs)
			}
			if math.Abs((p.AtMs-pulses[i-1].AtMs)-(pulses[1].AtMs-pulses[0].AtMs)) > 0.5 {
				jittered = true
			}
			if math.Abs(p.DeltaY) > math.Abs(pulses[i-1].DeltaY)+1e-9 {
				t.Fatalf("wheel pulse %d deltaY=%.3f not decelerating (prev %.3f)", i, p.DeltaY, pulses[i-1].DeltaY)
			}
		}
		if p.DeltaX == 0 && p.DeltaY == 0 {
			t.Fatalf("wheel pulse %d has zero delta", i)
		}
	}
	if math.Abs(sumX-120) > 1e-6 || math.Abs(sumY+600) > 1e-6 {
		t.Fatalf("wheel pulse sums = (%v,%v), want (120,-600)", sumX, sumY)
	}
	if math.Abs(pulses[0].DeltaY) <= math.Abs(pulses[len(pulses)-1].DeltaY) {
		t.Fatalf("wheel burst does not decelerate: first=%.3f last=%.3f", pulses[0].DeltaY, pulses[len(pulses)-1].DeltaY)
	}
	if !jittered {
		t.Fatalf("wheel inter-pulse delays are not jittered: %+v", pulses)
	}
}

func TestPlanHumanDragCurveEasingAndJitter(t *testing.T) {
	const (
		sx, sy = 100.0, 100.0
		ex, ey = 650.0, 430.0
	)
	rnd := func() float64 { return 0.2 }
	plan := planHumanDrag(sx, sy, ex, ey, 400, rnd)
	if plan.DurationMs != 400 {
		t.Fatalf("drag plan duration = %v, want 400", plan.DurationMs)
	}
	if len(plan.Points) < 7 {
		t.Fatalf("drag plan points = %d, want multi-step (>= 7)", len(plan.Points))
	}
	first := plan.Points[0]
	last := plan.Points[len(plan.Points)-1]
	if first.X != sx || first.Y != sy || first.AtMs != 0 {
		t.Fatalf("drag first point = %+v, want exact source at 0ms", first)
	}
	if last.X != ex || last.Y != ey || last.AtMs != plan.DurationMs {
		t.Fatalf("drag last point = %+v, want exact target (%v,%v) at %v", last, ex, ey, plan.DurationMs)
	}
	for i := 1; i < len(plan.Points); i++ {
		if plan.Points[i].AtMs < plan.Points[i-1].AtMs {
			t.Fatalf("drag non-monotonic timing at %d: %v < %v", i, plan.Points[i].AtMs, plan.Points[i-1].AtMs)
		}
	}
	dx, dy := ex-sx, ey-sy
	lineLen := math.Hypot(dx, dy)
	maxDev := 0.0
	fractional := false
	for _, pt := range plan.Points[1 : len(plan.Points)-1] {
		dev := math.Abs((pt.X-sx)*dy-(pt.Y-sy)*dx) / lineLen
		if dev > maxDev {
			maxDev = dev
		}
		if math.Abs(pt.X-math.Round(pt.X)) > 0.01 || math.Abs(pt.Y-math.Round(pt.Y)) > 0.01 {
			fractional = true
		}
	}
	if maxDev < 3 {
		t.Fatalf("drag path too straight: max perpendicular deviation %.2f px", maxDev)
	}
	if !fractional {
		t.Fatal("drag path has no sub-pixel jitter")
	}
	// Deceleration near target: the final step covers less ground than the
	// fastest mid-path step.
	maxSeg, lastSeg := 0.0, 0.0
	for i := 1; i < len(plan.Points); i++ {
		seg := math.Hypot(plan.Points[i].X-plan.Points[i-1].X, plan.Points[i].Y-plan.Points[i-1].Y)
		if seg > maxSeg {
			maxSeg = seg
		}
		if i == len(plan.Points)-1 {
			lastSeg = seg
		}
	}
	if lastSeg >= maxSeg*0.8 {
		t.Fatalf("drag path does not decelerate near target: last step %.2f px, max step %.2f px", lastSeg, maxSeg)
	}
}

type humanRecPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	T float64 `json:"t"`
}

type humanKeyPoint struct {
	Key string  `json:"key"`
	T   float64 `json:"t"`
}

type humanRec struct {
	Moves  []humanRecPoint `json:"moves"`
	Downs  []humanRecPoint `json:"downs"`
	Ups    []humanRecPoint `json:"ups"`
	KeyLog []humanKeyPoint `json:"keylog"`
	Keys   int             `json:"keys"`
}

func humanFloatPtr(v float64) *float64 { return &v }

type humanWheelPoint struct {
	DX float64 `json:"dx"`
	DY float64 `json:"dy"`
	T  float64 `json:"t"`
}

type humanWheelState struct {
	ScrollY float64           `json:"y"`
	BoxTop  float64           `json:"box"`
	Events  []humanWheelPoint `json:"events"`
}

func installHumanWheelRecorder(t *testing.T, ctx context.Context, p *Page) {
	t.Helper()
	if _, err := p.Eval(ctx, `() => {
		document.documentElement.style.height = '6000px';
		document.body.style.height = '6000px';
		window.scrollTo(0, 0);
		window.__wheel = [];
		window.addEventListener('wheel', e => window.__wheel.push({ dx: e.deltaX, dy: e.deltaY, t: performance.now() }), true);
		return true;
	}`); err != nil {
		t.Fatalf("install wheel recorder: %v", err)
	}
}

func resetHumanWheelRecorder(t *testing.T, ctx context.Context, p *Page) {
	t.Helper()
	if _, err := p.Eval(ctx, `() => { window.scrollTo(0, 0); window.__wheel = []; return true; }`); err != nil {
		t.Fatalf("reset wheel recorder: %v", err)
	}
}

func readHumanWheelState(t *testing.T, ctx context.Context, p *Page) humanWheelState {
	t.Helper()
	v, err := p.Eval(ctx, `JSON.stringify({ y: window.scrollY, box: (() => { const b = document.getElementById('kite-scroll-box'); return b ? b.scrollTop : 0; })(), events: window.__wheel || [] })`)
	if err != nil {
		t.Fatalf("read wheel state: %v", err)
	}
	var st humanWheelState
	if err := json.Unmarshal([]byte(v.String()), &st); err != nil {
		t.Fatalf("decode wheel state %q: %v", v.String(), err)
	}
	return st
}

func humanSettleScroll(t *testing.T, ctx context.Context, p *Page) {
	t.Helper()
	if _, err := p.Eval(ctx, `new Promise(r => requestAnimationFrame(() => setTimeout(() => r(true), 150)))`); err != nil {
		t.Fatalf("settle scroll: %v", err)
	}
}

func assertHumanWheelBurst(t *testing.T, st humanWheelState, wantDX, wantDY, wantDurationMs float64) {
	t.Helper()
	if len(st.Events) < 4 {
		t.Fatalf("wheel burst emitted %d events, want >= 4", len(st.Events))
	}
	var sumX, sumY float64
	for i, e := range st.Events {
		sumX += e.DX
		sumY += e.DY
		if i > 0 {
			if e.T < st.Events[i-1].T {
				t.Fatalf("wheel event timing non-monotonic at %d", i)
			}
			if wantDY != 0 && math.Abs(e.DY) > math.Abs(st.Events[i-1].DY)+1e-6 {
				t.Fatalf("wheel pulse %d deltaY=%.2f not decelerating (prev %.2f)", i, e.DY, st.Events[i-1].DY)
			}
		}
	}
	if math.Abs(sumX-wantDX) > 0.5 || math.Abs(sumY-wantDY) > 0.5 {
		t.Fatalf("wheel delta sum = (%v,%v), want (%v,%v)", sumX, sumY, wantDX, wantDY)
	}
	if wantDY != 0 && math.Abs(st.Events[0].DY) <= math.Abs(st.Events[len(st.Events)-1].DY) {
		t.Fatalf("wheel burst not decelerating: first=%.2f last=%.2f", st.Events[0].DY, st.Events[len(st.Events)-1].DY)
	}
	elapsed := st.Events[len(st.Events)-1].T - st.Events[0].T
	lo := wantDurationMs * 0.65
	hi := wantDurationMs*1.6 + 120
	if elapsed < lo || elapsed > hi {
		t.Fatalf("wheel burst elapsed %.0fms, want ~%.0fms", elapsed, wantDurationMs)
	}
}

type humanBox struct {
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	W  float64 `json:"w"`
	H  float64 `json:"h"`
	CX float64 `json:"cx"`
	CY float64 `json:"cy"`
}

func installHumanRecorder(t *testing.T, ctx context.Context, p *Page) {
	t.Helper()
	if _, err := p.Eval(ctx, `() => {
		window.__hrec = { moves: [], downs: [], ups: [], keylog: [], keys: 0 };
		document.addEventListener('mousemove', e => window.__hrec.moves.push({x: e.clientX, y: e.clientY, t: performance.now()}), true);
		document.addEventListener('mousedown', e => window.__hrec.downs.push({x: e.clientX, y: e.clientY, t: performance.now()}), true);
		document.addEventListener('mouseup', e => window.__hrec.ups.push({x: e.clientX, y: e.clientY, t: performance.now()}), true);
		document.addEventListener('keydown', e => { window.__hrec.keys++; window.__hrec.keylog.push({key: e.key, t: performance.now()}); }, true);
		return true;
	}`); err != nil {
		t.Fatalf("install recorder: %v", err)
	}
}

func resetHumanRecorder(t *testing.T, ctx context.Context, p *Page) {
	t.Helper()
	if _, err := p.Eval(ctx, `() => { window.__hrec.moves = []; window.__hrec.downs = []; window.__hrec.ups = []; window.__hrec.keylog = []; window.__hrec.keys = 0; return true; }`); err != nil {
		t.Fatalf("reset recorder: %v", err)
	}
}

func humanBoxForID(t *testing.T, ctx context.Context, p *Page, id string) humanBox {
	t.Helper()
	v, err := p.Eval(ctx, fmt.Sprintf(`() => { const r = document.getElementById(%q).getBoundingClientRect(); return { x: r.left, y: r.top, w: r.width, h: r.height, cx: r.left + r.width/2, cy: r.top + r.height/2 }; }`, id))
	if err != nil {
		t.Fatalf("box %s: %v", id, err)
	}
	var box humanBox
	if err := v.Unmarshal(&box); err != nil {
		t.Fatalf("decode box %s: %v", id, err)
	}
	if box.W <= 0 || box.H <= 0 {
		t.Fatalf("box %s = %+v", id, box)
	}
	return box
}

func humanAddDragStage(t *testing.T, ctx context.Context, p *Page) (srcRef, dstRef string, srcBox, dstBox humanBox) {
	t.Helper()
	if _, err := p.Eval(ctx, `() => {
		const mk = (id, label, css, text) => {
			const el = document.createElement('div');
			el.id = id;
			el.setAttribute('role', 'button');
			el.setAttribute('aria-label', label);
			el.style.cssText = css;
			el.textContent = text;
			document.body.appendChild(el);
			return el;
		};
		mk('kite-drag-src', 'Drag source', 'position:fixed;left:80px;top:70px;width:130px;height:60px;background:#ddd;z-index:10', 'Drag source');
		mk('kite-drag-dst', 'Drag target', 'position:fixed;left:560px;top:390px;width:150px;height:70px;background:#bdf;z-index:10', 'Drag target');
		window.__dragLog = [];
		for (const type of ['mousedown', 'mouseup', 'click']) {
			document.addEventListener(type, e => window.__dragLog.push({type, x: e.clientX, y: e.clientY}), true);
		}
		return true;
	}`); err != nil {
		t.Fatalf("add drag stage: %v", err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	srcRef = refAfter(t, snap.Tree, `"Drag source"`)
	dstRef = refAfter(t, snap.Tree, `"Drag target"`)
	srcBox = humanBoxForID(t, ctx, p, "kite-drag-src")
	dstBox = humanBoxForID(t, ctx, p, "kite-drag-dst")
	return srcRef, dstRef, srcBox, dstBox
}

func humanDragMoves(rec humanRec) []humanRecPoint {
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		return nil
	}
	down, up := rec.Downs[0].T, rec.Ups[0].T
	var out []humanRecPoint
	for _, m := range rec.Moves {
		if m.T >= down && m.T <= up {
			out = append(out, m)
		}
	}
	return out
}

func humanLineDeviation(pts []humanRecPoint, x0, y0, x1, y1 float64) float64 {
	dx, dy := x1-x0, y1-y0
	lineLen := math.Hypot(dx, dy)
	if lineLen < 1 {
		return 0
	}
	maxDev := 0.0
	for _, pt := range pts {
		dev := math.Abs((pt.X-x0)*dy-(pt.Y-y0)*dx) / lineLen
		if dev > maxDev {
			maxDev = dev
		}
	}
	return maxDev
}

func readHumanRecorder(t *testing.T, ctx context.Context, p *Page) humanRec {
	t.Helper()
	v, err := p.Eval(ctx, "JSON.stringify(window.__hrec)")
	if err != nil {
		t.Fatalf("read recorder: %v", err)
	}
	var rec humanRec
	if err := json.Unmarshal([]byte(v.String()), &rec); err != nil {
		t.Fatalf("decode recorder %q: %v", v.String(), err)
	}
	return rec
}

func humanButtonBox(t *testing.T, ctx context.Context, p *Page) humanBox {
	t.Helper()
	v, err := p.Eval(ctx, `() => { const r = document.getElementById('go').getBoundingClientRect(); return { x: r.left, y: r.top, w: r.width, h: r.height, cx: r.left + r.width/2, cy: r.top + r.height/2 }; }`)
	if err != nil {
		t.Fatalf("button box: %v", err)
	}
	var box humanBox
	if err := v.Unmarshal(&box); err != nil {
		t.Fatalf("decode button box: %v", err)
	}
	if box.W <= 0 || box.H <= 0 {
		t.Fatalf("button box = %+v", box)
	}
	return box
}

func humanInBox(pt humanRecPoint, box humanBox, eps float64) bool {
	return pt.X >= box.X-eps && pt.X <= box.X+box.W+eps && pt.Y >= box.Y-eps && pt.Y <= box.Y+box.H+eps
}

func assertHumanCurve(t *testing.T, pts []humanRecPoint) {
	t.Helper()
	if len(pts) < 5 {
		t.Fatalf("human glide emitted %d mouseMoved events, want multi-step (>= 5)", len(pts))
	}
	x0, y0 := pts[0].X, pts[0].Y
	x1, y1 := pts[len(pts)-1].X, pts[len(pts)-1].Y
	dx, dy := x1-x0, y1-y0
	lineLen := math.Hypot(dx, dy)
	if lineLen < 1 {
		t.Fatalf("human glide start and end nearly identical: (%v,%v)->(%v,%v)", x0, y0, x1, y1)
	}
	maxDev := 0.0
	for _, pt := range pts[1 : len(pts)-1] {
		dev := math.Abs((pt.X-x0)*dy-(pt.Y-y0)*dx) / lineLen
		if dev > maxDev {
			maxDev = dev
		}
	}
	if maxDev < 2 {
		t.Fatalf("human glide path is nearly straight: max perpendicular deviation %.2f px (events=%d)", maxDev, len(pts))
	}
}

func TestHumanClickGlideTimingCurveAndProfiles(t *testing.T) {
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
	ref := refAfter(t, snap.Tree, `button "Go"`)
	box := humanButtonBox(t, ctx, p)
	installHumanRecorder(t, ctx, p)

	// Default mode stays instant: one mouseMoved event, no artificial timing.
	resetHumanRecorder(t, ctx, p)
	if err := p.Click(ctx, ref); err != nil {
		t.Fatal(err)
	}
	rec := readHumanRecorder(t, ctx, p)
	if len(rec.Moves) != 1 {
		t.Fatalf("default click moved %d times, want 1 teleport", len(rec.Moves))
	}
	if len(rec.Downs) == 0 || rec.Downs[0].T-rec.Moves[0].T > 150 {
		t.Fatalf("default click cadence = downs=%+v moves=%+v, want immediate press", rec.Downs, rec.Moves)
	}

	// Per-call move_ms override on a global-off browser: curved multi-step
	// glide whose first->last event duration matches move_ms.
	teleport := func(x, y float64) {
		if err := p.MouseMoveWith(ctx, x, y, &HumanOptions{Enabled: boolPtr(false)}); err != nil {
			t.Fatalf("teleport: %v", err)
		}
	}
	teleport(700, 500)
	resetHumanRecorder(t, ctx, p)
	if err := p.ClickWith(ctx, ref, ClickOptions{Human: &HumanOptions{MoveMs: 400}}); err != nil {
		t.Fatalf("human click: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	assertHumanCurve(t, rec.Moves)
	elapsed := rec.Moves[len(rec.Moves)-1].T - rec.Moves[0].T
	if elapsed < 280 || elapsed > 620 {
		t.Fatalf("move_ms=400 glide elapsed %.0fms, want ~400ms", elapsed)
	}
	lastMove := rec.Moves[len(rec.Moves)-1]
	if math.Abs(lastMove.X-box.CX) > 1.5 || math.Abs(lastMove.Y-box.CY) > 1.5 {
		t.Fatalf("glide ended at (%v,%v), want target center (%v,%v)", lastMove.X, lastMove.Y, box.CX, box.CY)
	}
	if !humanInBox(lastMove, box, 1) {
		t.Fatalf("glide endpoint (%v,%v) outside target box %+v", lastMove.X, lastMove.Y, box)
	}
	if len(rec.Downs) == 0 || !humanInBox(rec.Downs[0], box, 1) {
		t.Fatalf("mousedown not inside target box: downs=%+v box=%+v", rec.Downs, box)
	}

	// Per-call slow profile: duration falls in the slow preset envelope.
	teleport(720, 520)
	resetHumanRecorder(t, ctx, p)
	if err := p.HoverWith(ctx, ref, &HumanOptions{Profile: HumanProfileSlow}); err != nil {
		t.Fatalf("slow hover: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	assertHumanCurve(t, rec.Moves)
	elapsed = rec.Moves[len(rec.Moves)-1].T - rec.Moves[0].T
	if elapsed < 550 || elapsed > 1650 {
		t.Fatalf("slow profile glide elapsed %.0fms, want within [600,1400]ms", elapsed)
	}
	lastHover := rec.Moves[len(rec.Moves)-1]
	if !humanInBox(lastHover, box, 1) {
		t.Fatalf("slow hover ended outside target box: (%v,%v) box=%+v", lastHover.X, lastHover.Y, box)
	}

	// MouseMoveWith per-call override glides too.
	teleport(100, 100)
	resetHumanRecorder(t, ctx, p)
	if err := p.MouseMoveWith(ctx, 650, 420, &HumanOptions{MoveMs: 400}); err != nil {
		t.Fatalf("human mouse move: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	assertHumanCurve(t, rec.Moves)
	elapsed = rec.Moves[len(rec.Moves)-1].T - rec.Moves[0].T
	if elapsed < 280 || elapsed > 620 {
		t.Fatalf("mouse move_ms=400 elapsed %.0fms, want ~400ms", elapsed)
	}
	lastMove = rec.Moves[len(rec.Moves)-1]
	if math.Abs(lastMove.X-650) > 1.5 || math.Abs(lastMove.Y-420) > 1.5 {
		t.Fatalf("MouseMoveWith landed at (%v,%v), want (650,420)", lastMove.X, lastMove.Y)
	}
}

func TestHumanCarefulProfileOvershootAndDwell(t *testing.T) {
	b, base := newTestBrowser(t, WithHumanInput(true), WithHumanProfile(HumanProfileCareful))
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
	ref := refAfter(t, snap.Tree, `button "Go"`)
	box := humanButtonBox(t, ctx, p)
	installHumanRecorder(t, ctx, p)

	// Teleport far away with a per-call human:false override.
	if err := p.MouseMoveWith(ctx, 700, 500, &HumanOptions{Enabled: boolPtr(false)}); err != nil {
		t.Fatalf("teleport: %v", err)
	}
	resetHumanRecorder(t, ctx, p)

	if err := p.Click(ctx, ref); err != nil {
		t.Fatalf("careful click: %v", err)
	}
	rec := readHumanRecorder(t, ctx, p)
	assertHumanCurve(t, rec.Moves)
	elapsed := rec.Moves[len(rec.Moves)-1].T - rec.Moves[0].T
	if elapsed < 900 || elapsed > 2600 {
		t.Fatalf("careful profile glide elapsed %.0fms, want within [1000,2200]ms", elapsed)
	}

	// Overshoot: at least one intermediate point sails past the target center
	// along the approach vector, then settles back inside the bounding box.
	dirX, dirY := box.CX-700, box.CY-500
	dirLen := math.Hypot(dirX, dirY)
	dirX, dirY = dirX/dirLen, dirY/dirLen
	maxPast := 0.0
	for _, pt := range rec.Moves {
		past := (pt.X-box.CX)*dirX + (pt.Y-box.CY)*dirY
		if past > maxPast {
			maxPast = past
		}
	}
	if maxPast < 4 {
		t.Fatalf("careful profile did not overshoot target: max past center %.2f px", maxPast)
	}
	lastMove := rec.Moves[len(rec.Moves)-1]
	if math.Abs(lastMove.X-box.CX) > 1.5 || math.Abs(lastMove.Y-box.CY) > 1.5 {
		t.Fatalf("overshoot settle ended at (%v,%v), want target center (%v,%v)", lastMove.X, lastMove.Y, box.CX, box.CY)
	}
	if !humanInBox(lastMove, box, 1) {
		t.Fatalf("overshoot settle endpoint outside target box: (%v,%v) box=%+v", lastMove.X, lastMove.Y, box)
	}
	if len(rec.Downs) == 0 || !humanInBox(rec.Downs[0], box, 1) {
		t.Fatalf("mousedown not inside target box: downs=%+v", rec.Downs)
	}

	// Pre-click hover dwell: mousedown happens well after the last mousemove.
	dwell := rec.Downs[0].T - lastMove.T
	if dwell < 100 || dwell > 500 {
		t.Fatalf("pre-click dwell = %.0fms, want ~150ms (careful profile)", dwell)
	}
	if len(rec.Ups) == 0 {
		t.Fatal("careful click did not dispatch mouseup")
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold < 90 || hold > 450 {
		t.Fatalf("careful press-hold = %.0fms, want ~120ms", hold)
	}

	// Per-call human:false disables the global careful profile: instant click.
	if err := p.MouseMoveWith(ctx, 700, 500, &HumanOptions{Enabled: boolPtr(false)}); err != nil {
		t.Fatalf("teleport: %v", err)
	}
	resetHumanRecorder(t, ctx, p)
	if err := p.ClickWith(ctx, ref, ClickOptions{Human: &HumanOptions{Enabled: boolPtr(false)}}); err != nil {
		t.Fatalf("human:false click: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if len(rec.Moves) != 1 {
		t.Fatalf("human:false click moved %d times, want 1 teleport", len(rec.Moves))
	}
	if len(rec.Downs) == 0 {
		t.Fatal("human:false click did not dispatch mousedown")
	}
	if gap := rec.Downs[0].T - rec.Moves[0].T; gap > 80 {
		t.Fatalf("human:false pre-click gap = %.0fms, want instant", gap)
	}
	if len(rec.Ups) == 0 {
		t.Fatal("human:false click did not dispatch mouseup")
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold > 75 {
		t.Fatalf("human:false press-hold = %.0fms, want instant", hold)
	}
}

func TestHumanPressHoldAndClickCadence(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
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
	box := humanButtonBox(t, ctx, p)
	installHumanRecorder(t, ctx, p)

	// Default click cadence stays instant: no dwell, no hold delay.
	resetHumanRecorder(t, ctx, p)
	if err := p.Click(ctx, ref); err != nil {
		t.Fatal(err)
	}
	rec := readHumanRecorder(t, ctx, p)
	if len(rec.Downs) != 1 || len(rec.Ups) != 1 {
		t.Fatalf("default click events: downs=%d ups=%d, want 1/1", len(rec.Downs), len(rec.Ups))
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold > 75 {
		t.Fatalf("default press-hold = %.0fms, want instant cadence", hold)
	}

	// Explicit per-call pre-click dwell + hold overrides on ClickWith.
	if err := p.MouseMoveWith(ctx, 650, 480, &HumanOptions{Enabled: boolPtr(false)}); err != nil {
		t.Fatal(err)
	}
	resetHumanRecorder(t, ctx, p)
	if err := p.ClickWith(ctx, ref, ClickOptions{Human: &HumanOptions{
		MoveMs:          400,
		PreClickDwellMs: humanFloatPtr(90),
		HoldMs:          humanFloatPtr(130),
	}}); err != nil {
		t.Fatalf("human click: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if len(rec.Moves) < 5 {
		t.Fatalf("human click moved %d times, want multi-step", len(rec.Moves))
	}
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		t.Fatalf("human click events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold < 80 || hold > 300 {
		t.Fatalf("human press-hold = %.0fms, want ~130ms", hold)
	}
	lastMove := rec.Moves[len(rec.Moves)-1]
	if gap := rec.Downs[0].T - lastMove.T; gap < 55 || gap > 300 {
		t.Fatalf("pre-click dwell = %.0fms, want ~90ms", gap)
	}

	// Default MouseClick: instant cadence, no glide.
	resetHumanRecorder(t, ctx, p)
	if err := p.MouseClick(ctx, box.CX, box.CY); err != nil {
		t.Fatal(err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if len(rec.Downs) != 1 || len(rec.Ups) != 1 {
		t.Fatalf("default MouseClick events: downs=%d ups=%d, want 1/1", len(rec.Downs), len(rec.Ups))
	}
	if len(rec.Moves) != 0 {
		t.Fatalf("default MouseClick dispatched %d mousemove events, want 0", len(rec.Moves))
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold > 75 {
		t.Fatalf("default MouseClick press-hold = %.0fms, want instant cadence", hold)
	}

	// Per-call human MouseClick via MouseAction: glide + dwell + hold.
	if err := p.MouseMoveWith(ctx, 650, 480, &HumanOptions{Enabled: boolPtr(false)}); err != nil {
		t.Fatal(err)
	}
	resetHumanRecorder(t, ctx, p)
	if err := p.Mouse(ctx, MouseAction{Action: "click", X: box.CX, Y: box.CY, Human: &HumanOptions{
		MoveMs:          400,
		PreClickDwellMs: humanFloatPtr(85),
		HoldMs:          humanFloatPtr(120),
	}}); err != nil {
		t.Fatalf("human MouseClick: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if len(rec.Moves) < 5 {
		t.Fatalf("human MouseClick moved %d times, want multi-step", len(rec.Moves))
	}
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		t.Fatalf("human MouseClick events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold < 75 || hold > 300 {
		t.Fatalf("human MouseClick press-hold = %.0fms, want ~120ms", hold)
	}
	lastMove = rec.Moves[len(rec.Moves)-1]
	if gap := rec.Downs[0].T - lastMove.T; gap < 50 || gap > 300 {
		t.Fatalf("human MouseClick pre-click dwell = %.0fms, want ~85ms", gap)
	}
	if !humanInBox(rec.Downs[0], box, 1.5) || !humanInBox(rec.Ups[0], box, 1.5) {
		t.Fatalf("human MouseClick press/release outside target box: downs=%+v ups=%+v box=%+v", rec.Downs, rec.Ups, box)
	}

	// Act click honors per-call dwell + hold overrides.
	if err := p.MouseMoveWith(ctx, 650, 480, &HumanOptions{Enabled: boolPtr(false)}); err != nil {
		t.Fatal(err)
	}
	resetHumanRecorder(t, ctx, p)
	if _, err := p.Act(ctx, "click", ActOptions{Ref: ref, Timeout: 5 * time.Second, Human: &HumanOptions{
		MoveMs:          400,
		PreClickDwellMs: humanFloatPtr(75),
		HoldMs:          humanFloatPtr(115),
	}}); err != nil {
		t.Fatalf("human act click: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if len(rec.Moves) < 5 {
		t.Fatalf("human act click moved %d times, want multi-step", len(rec.Moves))
	}
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		t.Fatalf("human act click events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold < 70 || hold > 300 {
		t.Fatalf("human act click press-hold = %.0fms, want ~115ms", hold)
	}
	lastMove = rec.Moves[len(rec.Moves)-1]
	if gap := rec.Downs[0].T - lastMove.T; gap < 45 || gap > 250 {
		t.Fatalf("human act click pre-click dwell = %.0fms, want ~75ms", gap)
	}
}

func TestHumanProfilePressHoldAndDwell(t *testing.T) {
	b, base := newTestBrowser(t, WithHumanInput(true))
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	box := humanButtonBox(t, ctx, p)
	installHumanRecorder(t, ctx, p)

	// Natural profile gives MouseClick a glide plus non-zero dwell and hold.
	if err := p.MouseMoveWith(ctx, 700, 500, &HumanOptions{Enabled: boolPtr(false)}); err != nil {
		t.Fatal(err)
	}
	resetHumanRecorder(t, ctx, p)
	if err := p.MouseClick(ctx, box.CX, box.CY); err != nil {
		t.Fatalf("human MouseClick: %v", err)
	}
	rec := readHumanRecorder(t, ctx, p)
	if len(rec.Moves) < 5 {
		t.Fatalf("natural MouseClick moved %d times, want multi-step", len(rec.Moves))
	}
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		t.Fatalf("natural MouseClick events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold < 45 || hold > 250 {
		t.Fatalf("natural press-hold = %.0fms, want ~70ms+dispatch", hold)
	}
	lastMove := rec.Moves[len(rec.Moves)-1]
	if gap := rec.Downs[0].T - lastMove.T; gap < 45 || gap > 250 {
		t.Fatalf("natural pre-click dwell = %.0fms, want ~70ms+dispatch", gap)
	}
	if !humanInBox(rec.Downs[0], box, 1.5) || !humanInBox(rec.Ups[0], box, 1.5) {
		t.Fatalf("natural MouseClick press/release outside target box: downs=%+v ups=%+v box=%+v", rec.Downs, rec.Ups, box)
	}

	// Per-call human:false disables the global natural profile cadence.
	if err := p.MouseMoveWith(ctx, 700, 500, &HumanOptions{Enabled: boolPtr(false)}); err != nil {
		t.Fatal(err)
	}
	resetHumanRecorder(t, ctx, p)
	if err := p.Mouse(ctx, MouseAction{Action: "click", X: box.CX, Y: box.CY, Human: &HumanOptions{Enabled: boolPtr(false)}}); err != nil {
		t.Fatal(err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if len(rec.Moves) != 0 {
		t.Fatalf("human:false MouseClick dispatched %d mousemove events, want 0", len(rec.Moves))
	}
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		t.Fatal("human:false MouseClick did not dispatch press+release")
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold > 75 {
		t.Fatalf("human:false press-hold = %.0fms, want instant cadence", hold)
	}
}

func TestHumanDragCurvedPathAndDwells(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	srcRef, dstRef, srcBox, dstBox := humanAddDragStage(t, ctx, p)
	installHumanRecorder(t, ctx, p)
	teleport := func(x, y float64) {
		if err := p.MouseMoveWith(ctx, x, y, &HumanOptions{Enabled: boolPtr(false)}); err != nil {
			t.Fatalf("teleport: %v", err)
		}
	}

	// Default drag remains linear and instant.
	teleport(700, 100)
	resetHumanRecorder(t, ctx, p)
	if err := p.Drag(ctx, srcRef, dstRef); err != nil {
		t.Fatalf("default drag: %v", err)
	}
	rec := readHumanRecorder(t, ctx, p)
	if len(rec.Downs) != 1 || len(rec.Ups) != 1 {
		t.Fatalf("default drag events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	dm := humanDragMoves(rec)
	if len(dm) == 0 {
		t.Fatal("default drag emitted no drag mouseMoved events")
	}
	if dev := humanLineDeviation(dm, srcBox.CX, srcBox.CY, dstBox.CX, dstBox.CY); dev > 1.5 {
		t.Fatalf("default drag path is not linear: max deviation %.2f px", dev)
	}
	if grab := dm[0].T - rec.Downs[0].T; grab > 250 {
		t.Fatalf("default drag grab pause = %.0fms, want instant cadence", grab)
	}
	if release := rec.Ups[0].T - dm[len(dm)-1].T; release > 250 {
		t.Fatalf("default drag release pause = %.0fms, want instant cadence", release)
	}
	last := dm[len(dm)-1]
	if math.Abs(last.X-dstBox.CX) > 2 || math.Abs(last.Y-dstBox.CY) > 2 {
		t.Fatalf("default drag ended at (%v,%v), want target center (%v,%v)", last.X, last.Y, dstBox.CX, dstBox.CY)
	}
	if !humanInBox(rec.Ups[0], dstBox, 1.5) {
		t.Fatalf("default drag release (%v,%v) outside target box %+v", rec.Ups[0].X, rec.Ups[0].Y, dstBox)
	}

	// Human drag: approach glide + grab dwell + curved eased path + release dwell.
	teleport(700, 100)
	resetHumanRecorder(t, ctx, p)
	if err := p.DragWith(ctx, srcRef, dstRef, &HumanOptions{
		MoveMs:         400,
		GrabDwellMs:    humanFloatPtr(90),
		ReleaseDwellMs: humanFloatPtr(80),
	}); err != nil {
		t.Fatalf("human drag: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if len(rec.Downs) != 1 || len(rec.Ups) != 1 {
		t.Fatalf("human drag events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	dm = humanDragMoves(rec)
	assertHumanCurve(t, dm)
	if dev := humanLineDeviation(dm, srcBox.CX, srcBox.CY, dstBox.CX, dstBox.CY); dev < 5 {
		t.Fatalf("human drag path is not visibly curved: max deviation %.2f px", dev)
	}
	if len(rec.Moves) <= len(dm) {
		t.Fatalf("human drag did not glide to source first: moves=%d dragMoves=%d", len(rec.Moves), len(dm))
	}
	if grab := dm[0].T - rec.Downs[0].T; grab < 75 || grab > 300 {
		t.Fatalf("human drag grab dwell = %.0fms, want ~90ms", grab)
	}
	if release := rec.Ups[0].T - dm[len(dm)-1].T; release < 65 || release > 300 {
		t.Fatalf("human drag release dwell = %.0fms, want ~80ms", release)
	}
	dragElapsed := dm[len(dm)-1].T - dm[0].T
	if dragElapsed < 280 || dragElapsed > 620 {
		t.Fatalf("human drag move_ms=400 elapsed %.0fms, want ~400ms", dragElapsed)
	}
	last = dm[len(dm)-1]
	if math.Abs(last.X-dstBox.CX) > 2 || math.Abs(last.Y-dstBox.CY) > 2 {
		t.Fatalf("human drag ended at (%v,%v), want target center (%v,%v)", last.X, last.Y, dstBox.CX, dstBox.CY)
	}
	if !humanInBox(last, dstBox, 1.5) || !humanInBox(rec.Ups[0], dstBox, 1.5) {
		t.Fatalf("human drag endpoint outside target box: last=(%v,%v) up=(%v,%v) box=%+v", last.X, last.Y, rec.Ups[0].X, rec.Ups[0].Y, dstBox)
	}

	// Profile-driven human drag (slow): dwells + duration come from the profile.
	teleport(700, 100)
	resetHumanRecorder(t, ctx, p)
	if err := p.DragWith(ctx, srcRef, dstRef, &HumanOptions{Profile: HumanProfileSlow}); err != nil {
		t.Fatalf("slow profile drag: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	dm = humanDragMoves(rec)
	assertHumanCurve(t, dm)
	if grab := dm[0].T - rec.Downs[0].T; grab < 70 || grab > 350 {
		t.Fatalf("slow drag grab dwell = %.0fms, want ~110ms", grab)
	}
	if release := rec.Ups[0].T - dm[len(dm)-1].T; release < 60 || release > 350 {
		t.Fatalf("slow drag release dwell = %.0fms, want ~100ms", release)
	}
	dragElapsed = dm[len(dm)-1].T - dm[0].T
	if dragElapsed < 550 || dragElapsed > 1700 {
		t.Fatalf("slow profile drag elapsed %.0fms, want within [600,1400]ms", dragElapsed)
	}
	last = dm[len(dm)-1]
	if !humanInBox(last, dstBox, 1.5) || !humanInBox(rec.Ups[0], dstBox, 1.5) {
		t.Fatalf("slow drag endpoint outside target box: last=(%v,%v) up=(%v,%v) box=%+v", last.X, last.Y, rec.Ups[0].X, rec.Ups[0].Y, dstBox)
	}
}

func TestHumanWheelInertialBurst(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	installHumanWheelRecorder(t, ctx, p)

	// Default Wheel dispatches one event and scrolls immediately.
	resetHumanWheelRecorder(t, ctx, p)
	if err := p.Wheel(ctx, 400, 300, 0, 500); err != nil {
		t.Fatalf("default wheel: %v", err)
	}
	humanSettleScroll(t, ctx, p)
	st := readHumanWheelState(t, ctx, p)
	if len(st.Events) != 1 {
		t.Fatalf("default wheel emitted %d events, want 1", len(st.Events))
	}
	if math.Abs(st.Events[0].DY-500) > 0.01 {
		t.Fatalf("default wheel deltaY = %v, want 500", st.Events[0].DY)
	}
	if st.ScrollY < 420 || st.ScrollY > 580 {
		t.Fatalf("default wheel scrollY = %v, want ~500", st.ScrollY)
	}

	// Default ScrollBy stays instant and emits no wheel events.
	resetHumanWheelRecorder(t, ctx, p)
	if err := p.ScrollBy(ctx, 0, 480); err != nil {
		t.Fatalf("default scrollBy: %v", err)
	}
	st = readHumanWheelState(t, ctx, p)
	if len(st.Events) != 0 {
		t.Fatalf("default scrollBy emitted %d wheel events, want 0", len(st.Events))
	}
	if math.Abs(st.ScrollY-480) > 5 {
		t.Fatalf("default scrollBy scrollY = %v, want 480", st.ScrollY)
	}

	// Human WheelWith with duration_ms override: decelerating pulse burst.
	resetHumanWheelRecorder(t, ctx, p)
	if err := p.WheelWith(ctx, 400, 300, 0, 600, &HumanOptions{WheelDurationMs: humanFloatPtr(400)}); err != nil {
		t.Fatalf("human wheel: %v", err)
	}
	humanSettleScroll(t, ctx, p)
	st = readHumanWheelState(t, ctx, p)
	assertHumanWheelBurst(t, st, 0, 600, 400)
	if st.ScrollY < 480 || st.ScrollY > 720 {
		t.Fatalf("human wheel scrollY = %v, want ~600", st.ScrollY)
	}

	// Human profile-driven wheel duration (slow).
	resetHumanWheelRecorder(t, ctx, p)
	if err := p.WheelWith(ctx, 400, 300, 0, 600, &HumanOptions{Profile: HumanProfileSlow}); err != nil {
		t.Fatalf("slow profile wheel: %v", err)
	}
	humanSettleScroll(t, ctx, p)
	st = readHumanWheelState(t, ctx, p)
	assertHumanWheelBurst(t, st, 0, 600, 720)

	// Human ScrollBy routes through the inertial wheel burst.
	resetHumanWheelRecorder(t, ctx, p)
	if err := p.ScrollByWith(ctx, 0, 480, &HumanOptions{WheelDurationMs: humanFloatPtr(360)}); err != nil {
		t.Fatalf("human scrollBy: %v", err)
	}
	humanSettleScroll(t, ctx, p)
	st = readHumanWheelState(t, ctx, p)
	assertHumanWheelBurst(t, st, 0, 480, 360)
	if st.ScrollY < 350 || st.ScrollY > 610 {
		t.Fatalf("human scrollBy scrollY = %v, want ~480", st.ScrollY)
	}

	// Human ScrollContainer dispatches the burst over the container center.
	if _, err := p.Eval(ctx, `() => {
		const box = document.createElement('div');
		box.id = 'kite-scroll-box';
		box.setAttribute('role', 'region');
		box.setAttribute('aria-label', 'Scroll box');
		box.style.cssText = 'position:fixed;left:50px;top:50px;width:300px;height:180px;overflow:auto;background:#eee;z-index:20';
		const inner = document.createElement('div');
		inner.style.height = '3000px';
		inner.textContent = 'scroll content';
		box.appendChild(inner);
		document.body.appendChild(box);
		return true;
	}`); err != nil {
		t.Fatalf("add scroll box: %v", err)
	}
	boxRef, err := p.ResolveTargetRef(ctx, "", "#kite-scroll-box", "")
	if err != nil {
		t.Fatalf("resolve scroll box: %v", err)
	}
	resetHumanWheelRecorder(t, ctx, p)
	if err := p.ScrollContainerWith(ctx, boxRef, 0, 400, &HumanOptions{WheelDurationMs: humanFloatPtr(320)}); err != nil {
		t.Fatalf("human scroll container: %v", err)
	}
	humanSettleScroll(t, ctx, p)
	st = readHumanWheelState(t, ctx, p)
	assertHumanWheelBurst(t, st, 0, 400, 320)
	if st.BoxTop < 280 || st.BoxTop > 520 {
		t.Fatalf("human scroll container box scrollTop = %v, want ~400", st.BoxTop)
	}
}

func humanTypingGaps(t *testing.T, rec humanRec) (spaceGap, maxLetterGap float64) {
	t.Helper()
	var prev *humanKeyPoint
	for i := range rec.KeyLog {
		cur := &rec.KeyLog[i]
		if prev != nil {
			gap := cur.T - prev.T
			switch {
			case prev.Key == " ":
				if gap > spaceGap {
					spaceGap = gap
				}
			case cur.Key == " ":
				// gap leading into the space is a normal pre-key delay
				if gap > maxLetterGap {
					maxLetterGap = gap
				}
			default:
				if gap > maxLetterGap {
					maxLetterGap = gap
				}
			}
		}
		prev = cur
	}
	if spaceGap == 0 {
		t.Fatalf("no pause gap after space in keylog: %+v", rec.KeyLog)
	}
	return spaceGap, maxLetterGap
}

func TestHumanTypingCadenceProfilesAndTypo(t *testing.T) {
	b, base := newTestBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	p, err := b.Page(ctx, base+"/form")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := p.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ref := refAfter(t, snap.Tree, `textbox "Search products"`)
	installHumanRecorder(t, ctx, p)
	value := func() string {
		v, err := p.Eval(ctx, "document.getElementById('q').value")
		if err != nil {
			t.Fatal(err)
		}
		return v.String()
	}

	// Default fill stays instant and emits no key events.
	resetHumanRecorder(t, ctx, p)
	if err := p.Fill(ctx, ref, "ab"); err != nil {
		t.Fatalf("default fill: %v", err)
	}
	rec := readHumanRecorder(t, ctx, p)
	if len(rec.KeyLog) != 0 {
		t.Fatalf("default fill emitted %d keydown events, want 0", len(rec.KeyLog))
	}
	if value() != "ab" {
		t.Fatalf("default fill value = %q, want ab", value())
	}

	// Natural human cadence: per-key timing with a longer pause after space.
	resetHumanRecorder(t, ctx, p)
	if err := p.FillWith(ctx, ref, "hello world", &HumanOptions{Enabled: boolPtr(true)}); err != nil {
		t.Fatalf("human fill: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if value() != "hello world" {
		t.Fatalf("human fill value = %q, want hello world", value())
	}
	if len(rec.KeyLog) != len("hello world") {
		t.Fatalf("human fill keydowns = %d, want %d", len(rec.KeyLog), len("hello world"))
	}
	spaceGap, maxLetterGap := humanTypingGaps(t, rec)
	if spaceGap <= maxLetterGap {
		t.Fatalf("space pause = %.1fms, want longer than max letter gap %.1fms", spaceGap, maxLetterGap)
	}
	for _, k := range rec.KeyLog {
		if k.Key == "Backspace" {
			t.Fatal("default human typing (typo_rate unset) emitted Backspace")
		}
	}

	// Slow profile applies slower typing cadence.
	resetHumanRecorder(t, ctx, p)
	if err := p.FillWith(ctx, ref, "hello world", &HumanOptions{Profile: HumanProfileSlow}); err != nil {
		t.Fatalf("slow human fill: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if value() != "hello world" {
		t.Fatalf("slow fill value = %q, want hello world", value())
	}
	if len(rec.KeyLog) != len("hello world") {
		t.Fatalf("slow fill keydowns = %d, want %d", len(rec.KeyLog), len("hello world"))
	}
	spaceGap, maxLetterGap = humanTypingGaps(t, rec)
	if spaceGap <= maxLetterGap {
		t.Fatalf("slow space pause = %.1fms, want longer than max letter gap %.1fms", spaceGap, maxLetterGap)
	}

	// Opt-in typo_rate=1: every letter gets a wrong char, Backspace correction
	// and then the correct char; final value matches the requested text.
	if _, err := p.Eval(ctx, `() => {
		window.__ivals = [];
		document.getElementById('q').addEventListener('input', e => window.__ivals.push(e.target.value));
		return true;
	}`); err != nil {
		t.Fatalf("install input value recorder: %v", err)
	}
	resetHumanRecorder(t, ctx, p)
	if err := p.FillWith(ctx, ref, "abc", &HumanOptions{Enabled: boolPtr(true), TypoRate: humanFloatPtr(1)}); err != nil {
		t.Fatalf("typo fill: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if value() != "abc" {
		t.Fatalf("typo fill final value = %q, want abc", value())
	}
	ivalsV, err := p.Eval(ctx, "JSON.stringify(window.__ivals)")
	if err != nil {
		t.Fatal(err)
	}
	var ivals []string
	if err := json.Unmarshal([]byte(ivalsV.String()), &ivals); err != nil {
		t.Fatalf("decode input values %q: %v", ivalsV.String(), err)
	}
	sawWrong, sawEmpty := false, false
	for _, v := range ivals {
		if v == rec.KeyLog[0].Key {
			sawWrong = true
		}
		if v == "" {
			sawEmpty = true
		}
	}
	if !sawWrong || !sawEmpty || len(ivals) == 0 || ivals[len(ivals)-1] != "abc" {
		t.Fatalf("input value history = %v, want wrong char, Backspace deletion and final abc", ivals)
	}
	if len(rec.KeyLog) != 9 {
		t.Fatalf("typo fill keydowns = %d, want 9 (3 per char)", len(rec.KeyLog))
	}
	backspaces := 0
	for _, k := range rec.KeyLog {
		if k.Key == "Backspace" {
			backspaces++
		}
	}
	if backspaces != 3 {
		t.Fatalf("typo fill Backspace count = %d, want 3", backspaces)
	}
	for i, want := range []string{"a", "b", "c"} {
		baseIdx := i * 3
		if rec.KeyLog[baseIdx].Key == want {
			t.Fatalf("char %d typo key equals correct %q; expected a wrong char first", i, want)
		}
		if rec.KeyLog[baseIdx+1].Key != "Backspace" || rec.KeyLog[baseIdx+2].Key != want {
			t.Fatalf("char %d correction keys = %+v, want wrong,Backspace,%q", i, rec.KeyLog[baseIdx:baseIdx+3], want)
		}
	}

	// TypeWith shares the same typos/cadence path.
	resetHumanRecorder(t, ctx, p)
	if err := p.Fill(ctx, ref, ""); err != nil {
		t.Fatalf("clear input: %v", err)
	}
	resetHumanRecorder(t, ctx, p)
	if err := p.TypeWith(ctx, ref, "xy", &HumanOptions{Enabled: boolPtr(true), TypoRate: humanFloatPtr(1)}); err != nil {
		t.Fatalf("typo type: %v", err)
	}
	rec = readHumanRecorder(t, ctx, p)
	if value() != "xy" {
		t.Fatalf("typo type final value = %q, want xy", value())
	}
	if len(rec.KeyLog) != 6 {
		t.Fatalf("typo type keydowns = %d, want 6", len(rec.KeyLog))
	}
	backspaces = 0
	for _, k := range rec.KeyLog {
		if k.Key == "Backspace" {
			backspaces++
		}
	}
	if backspaces != 2 {
		t.Fatalf("typo type Backspace count = %d, want 2", backspaces)
	}
}
