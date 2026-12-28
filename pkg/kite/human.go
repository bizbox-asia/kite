package kite

import (
	"fmt"
	"math"
	"math/rand/v2"
	"unicode"
)

// Human-input speed preset names accepted by --human-profile, WithHumanProfile
// and the per-call human_profile override.
const (
	HumanProfileNatural = "natural"
	HumanProfileSlow    = "slow"
	HumanProfileCareful = "careful"
)

// HumanProfileSpec describes the duration envelope and realism features of a
// human-input profile.
type HumanProfileSpec struct {
	Name            string  `json:"name"`
	MinMs           float64 `json:"min_ms"`
	MaxMs           float64 `json:"max_ms"`
	Overshoot       bool    `json:"overshoot"`
	PreClickDwellMs float64 `json:"pre_click_dwell_ms"`
	HoldMs          float64 `json:"hold_ms"`
	GrabDwellMs     float64 `json:"grab_dwell_ms"`
	ReleaseDwellMs  float64 `json:"release_dwell_ms"`
	WheelDurationMs float64 `json:"wheel_duration_ms"`
	TypeMinMs       float64 `json:"type_min_ms"`
	TypeMaxMs       float64 `json:"type_max_ms"`
	TypePauseMs     float64 `json:"type_pause_ms"`
}

// humanMinGlideMs is the shortest computed (non-explicit move_ms) human glide
// duration. It guarantees the browser gets a few painted frames to emit a
// genuinely multi-step mouseMoved trail even for nearby targets.
const humanMinGlideMs = 420

var humanProfileSpecs = map[string]HumanProfileSpec{
	// natural: ~250-650 ms, the default when human input is enabled.
	HumanProfileNatural: {Name: HumanProfileNatural, MinMs: 250, MaxMs: 650, PreClickDwellMs: 70, HoldMs: 70, GrabDwellMs: 70, ReleaseDwellMs: 70, WheelDurationMs: 420, TypeMinMs: 25, TypeMaxMs: 85, TypePauseMs: 70},
	// slow: ~600-1400 ms.
	HumanProfileSlow: {Name: HumanProfileSlow, MinMs: 600, MaxMs: 1400, PreClickDwellMs: 110, HoldMs: 90, GrabDwellMs: 110, ReleaseDwellMs: 100, WheelDurationMs: 720, TypeMinMs: 50, TypeMaxMs: 130, TypePauseMs: 110},
	// careful: ~1000-2200 ms with overshoot+settle and a longer pre-click hover dwell.
	HumanProfileCareful: {Name: HumanProfileCareful, MinMs: 1000, MaxMs: 2200, Overshoot: true, PreClickDwellMs: 150, HoldMs: 120, GrabDwellMs: 150, ReleaseDwellMs: 140, WheelDurationMs: 1100, TypeMinMs: 80, TypeMaxMs: 190, TypePauseMs: 160},
}

// HumanProfileSpecFor returns the speed preset for profile. An empty name
// selects natural (the default when human input is enabled).
func HumanProfileSpecFor(profile string) (HumanProfileSpec, error) {
	if profile == "" {
		return humanProfileSpecs[HumanProfileNatural], nil
	}
	spec, ok := humanProfileSpecs[profile]
	if !ok {
		return HumanProfileSpec{}, &KiteError{
			Code:    ErrCodeInvalidArg,
			Message: fmt.Sprintf("unknown human profile %q (want natural, slow, or careful)", profile),
		}
	}
	return spec, nil
}

// HumanOptions overrides the browser-level human-input configuration for one
// call. The zero value inherits the browser configuration (instant unless
// --human-input is set). Supplying Profile or MoveMs enables human motion for
// that call unless Enabled is explicitly false.
type HumanOptions struct {
	// Enabled forces human-like input on or off for the call. Nil inherits.
	Enabled *bool `json:"-"`
	// Profile selects natural, slow, or careful. Empty inherits the browser profile.
	Profile string `json:"profile,omitempty"`
	// MoveMs overrides the total glide duration in milliseconds. Zero derives
	// the duration from Fitts's law over the distance and target size.
	MoveMs float64 `json:"move_ms,omitempty"`
	// Overshoot forces (true) or forbids (false) the overshoot+settle phase.
	// Nil uses the profile default (on for careful).
	Overshoot *bool `json:"-"`
	// PreClickDwellMs overrides the pre-click hover pause in milliseconds.
	// Nil uses the profile default; 0 disables the pause.
	PreClickDwellMs *float64 `json:"-"`
	// HoldMs overrides the mouse press-to-release hold duration in
	// milliseconds. Nil uses the profile default; 0 disables the hold.
	HoldMs *float64 `json:"-"`
	// GrabDwellMs overrides the pause after mousePressed before a drag path
	// starts. Nil uses the profile default; 0 disables the pause.
	GrabDwellMs *float64 `json:"-"`
	// ReleaseDwellMs overrides the pause after the drag path before
	// mouseReleased. Nil uses the profile default; 0 disables the pause.
	ReleaseDwellMs *float64 `json:"-"`
	// WheelDurationMs overrides the total inertial wheel burst duration in
	// milliseconds. Nil uses the profile default.
	WheelDurationMs *float64 `json:"-"`
	// TypoRate is the probability (0..1) per character of typing a nearby wrong
	// key, pausing, pressing Backspace and retyping the correct character.
	// Nil or 0 disables typos.
	TypoRate *float64 `json:"-"`
}

// resolvedHuman is the effective human-input configuration for one call.
type resolvedHuman struct {
	enabled         bool
	spec            HumanProfileSpec
	moveMs          float64
	overshoot       bool
	preClickDwellMs float64
	holdMs          float64
	grabDwellMs     float64
	releaseDwellMs  float64
	wheelDurationMs float64
	typoRate        float64
}

// durationMs returns the glide duration: an explicit move_ms override, or the
// Fitts's-law estimate clamped to the selected profile envelope.
func (r resolvedHuman) durationMs(dist, targetW, targetH float64) float64 {
	if r.moveMs > 0 {
		return r.moveMs
	}
	return humanDurationMs(r.spec, dist, targetW, targetH)
}

// resolveHuman merges the browser-level human-input setting with per-call
// overrides.
func (b *Browser) resolveHuman(opts *HumanOptions) (resolvedHuman, error) {
	spec, err := HumanProfileSpecFor(b.humanProfile)
	if err != nil {
		return resolvedHuman{}, err
	}
	enabled := b.humanInput
	if opts != nil {
		switch {
		case opts.Enabled != nil:
			enabled = *opts.Enabled
		case opts.Profile != "" || opts.MoveMs > 0 || opts.Overshoot != nil ||
			opts.PreClickDwellMs != nil || opts.HoldMs != nil ||
			opts.GrabDwellMs != nil || opts.ReleaseDwellMs != nil || opts.WheelDurationMs != nil || opts.TypoRate != nil:
			enabled = true
		}
	}
	if !enabled {
		return resolvedHuman{enabled: false}, nil
	}
	res := resolvedHuman{
		enabled:         true,
		spec:            spec,
		overshoot:       spec.Overshoot,
		preClickDwellMs: spec.PreClickDwellMs,
		holdMs:          spec.HoldMs,
		grabDwellMs:     spec.GrabDwellMs,
		releaseDwellMs:  spec.ReleaseDwellMs,
		wheelDurationMs: spec.WheelDurationMs,
	}
	if opts == nil {
		return res, nil
	}
	if opts.Profile != "" {
		spec, err = HumanProfileSpecFor(opts.Profile)
		if err != nil {
			return resolvedHuman{}, err
		}
		res.spec = spec
		res.overshoot = spec.Overshoot
		res.preClickDwellMs = spec.PreClickDwellMs
		res.holdMs = spec.HoldMs
		res.grabDwellMs = spec.GrabDwellMs
		res.releaseDwellMs = spec.ReleaseDwellMs
		res.wheelDurationMs = spec.WheelDurationMs
	}
	if opts.MoveMs > 0 {
		res.moveMs = opts.MoveMs
	}
	if opts.Overshoot != nil {
		res.overshoot = *opts.Overshoot
	}
	if opts.PreClickDwellMs != nil {
		res.preClickDwellMs = *opts.PreClickDwellMs
	}
	if opts.HoldMs != nil {
		res.holdMs = *opts.HoldMs
	}
	if opts.GrabDwellMs != nil {
		res.grabDwellMs = *opts.GrabDwellMs
	}
	if opts.ReleaseDwellMs != nil {
		res.releaseDwellMs = *opts.ReleaseDwellMs
	}
	if opts.WheelDurationMs != nil && *opts.WheelDurationMs > 0 {
		res.wheelDurationMs = *opts.WheelDurationMs
	}
	if opts.TypoRate != nil {
		if *opts.TypoRate < 0 || *opts.TypoRate > 1 {
			return resolvedHuman{}, &KiteError{
				Code:    ErrCodeInvalidArg,
				Message: fmt.Sprintf("typo_rate must be between 0 and 1, got %v", *opts.TypoRate),
			}
		}
		res.typoRate = *opts.TypoRate
	}
	return res, nil
}

// humanDurationMs estimates a pointer glide duration using Fitts's law. The
// Shannon difficulty index ID = log2(dist / W + 1) is mapped onto the profile
// envelope [MinMs, MaxMs], so longer distances and smaller targets take longer
// while staying inside the advertised preset range.
func humanDurationMs(spec HumanProfileSpec, dist, targetW, targetH float64) float64 {
	if spec.MaxMs <= spec.MinMs {
		return spec.MinMs
	}
	if dist <= 0 {
		return spec.MinMs
	}
	w := math.Min(targetW, targetH)
	if w <= 0 {
		w = 24 // unknown target: assume a small default control
	}
	if w < 8 {
		w = 8
	}
	id := math.Log2(dist/w + 1)
	frac := id / 8
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	return spec.MinMs + frac*(spec.MaxMs-spec.MinMs)
}

// humanPoint is one mouseMoved sample on a human glide. AtMs is the offset
// from the start of the movement.
type humanPoint struct {
	X    float64
	Y    float64
	AtMs float64
}

// humanMovePlan is the trajectory of one human pointer glide.
type humanMovePlan struct {
	Points     []humanPoint
	DurationMs float64
	DwellMs    float64
}

// planHumanMove builds a cubic Bezier glide from (sx,sy) to (ex,ey) with an
// optional overshoot+settle phase, sub-pixel jitter, and an exact final landing
// point at (ex,ey). The generated event timings span [0, durationMs].
func planHumanMove(sx, sy, ex, ey, targetW, targetH, durationMs float64, overshoot bool, dwellMs float64, rnd func() float64) humanMovePlan {
	if durationMs < 1 {
		durationMs = 1
	}
	if rnd == nil {
		rnd = rand.Float64
	}
	plan := humanMovePlan{DurationMs: durationMs, DwellMs: dwellMs}
	dist := math.Hypot(ex-sx, ey-sy)
	steps := humanStepCount(durationMs)
	if dist < 0.5 {
		// Pointer is already on target: emit a short jittered cluster and
		// finish exactly on target.
		plan.Points = append(plan.Points, humanPoint{X: sx, Y: sy, AtMs: 0})
		for i := 1; i < 4; i++ {
			t := float64(i) / 4
			plan.Points = append(plan.Points, humanPoint{
				X:    ex + (rnd()-0.5)*0.6,
				Y:    ey + (rnd()-0.5)*0.6,
				AtMs: durationMs * t,
			})
		}
		plan.Points = append(plan.Points, humanPoint{X: ex, Y: ey, AtMs: durationMs})
		return plan
	}

	ux, uy := (ex-sx)/dist, (ey-sy)/dist
	px, py := -uy, ux

	overshootPx := 0.0
	if overshoot && dist > 20 {
		overshootPx = math.Min(math.Max(dist*0.08, 8), 28) * (0.7 + 0.6*rnd())
	}

	mainFrac := 1.0
	if overshootPx > 0 {
		mainFrac = 0.76
	}
	mainDur := durationMs * mainFrac
	mainSteps := int(math.Round(float64(steps) * mainFrac))
	if mainSteps < 4 {
		mainSteps = 4
	}
	targetX, targetY := ex, ey
	if overshootPx > 0 {
		targetX, targetY = ex+ux*overshootPx, ey+uy*overshootPx
	}
	mdx, mdy := targetX-sx, targetY-sy
	mlen := math.Hypot(mdx, mdy)
	bow := math.Min(math.Max(mlen*0.08, 2.5), 60) * (0.6 + 0.8*rnd())
	if rnd() < 0.5 {
		bow = -bow
	}
	c1x, c1y := sx+mdx*0.33+px*bow, sy+mdy*0.33+py*bow
	c2x, c2y := sx+mdx*0.66+px*bow*0.8, sy+mdy*0.66+py*bow*0.8

	for i := 0; i <= mainSteps; i++ {
		t := float64(i) / float64(mainSteps)
		e := humanSmoothStep(t)
		x := humanBezier(sx, c1x, c2x, targetX, e)
		y := humanBezier(sy, c1y, c2y, targetY, e)
		switch {
		case i == mainSteps && overshootPx <= 0:
			x, y = ex, ey
		case i > 0 && i < mainSteps:
			x += (rnd() - 0.5) * 1.0
			y += (rnd() - 0.5) * 1.0
		case i > 0:
			// End of the overshoot phase: still jittered sub-pixel.
			x += (rnd() - 0.5) * 0.8
			y += (rnd() - 0.5) * 0.8
		}
		plan.Points = append(plan.Points, humanPoint{X: x, Y: y, AtMs: mainDur * t})
	}
	if overshootPx > 0 {
		settleDur := durationMs - mainDur
		settleSteps := steps - mainSteps
		if settleSteps < 2 {
			settleSteps = 2
		}
		sdx, sdy := ex-targetX, ey-targetY
		bowBack := math.Min(math.Max(math.Hypot(sdx, sdy)*0.25, 0.5), 4) * (0.5 + rnd())
		if rnd() < 0.5 {
			bowBack = -bowBack
		}
		s1x, s1y := targetX+sdx*0.33+px*bowBack, targetY+sdy*0.33+py*bowBack
		s2x, s2y := targetX+sdx*0.66+px*bowBack*0.5, targetY+sdy*0.66+py*bowBack*0.5
		for i := 1; i <= settleSteps; i++ {
			t := float64(i) / float64(settleSteps)
			e := humanSmoothStep(t)
			x := humanBezier(targetX, s1x, s2x, ex, e)
			y := humanBezier(targetY, s1y, s2y, ey, e)
			if i == settleSteps {
				x, y = ex, ey
			} else {
				j := (1 - t) * 0.5
				x += (rnd() - 0.5) * j
				y += (rnd() - 0.5) * j
			}
			plan.Points = append(plan.Points, humanPoint{X: x, Y: y, AtMs: mainDur + settleDur*t})
		}
	}
	return plan
}

// humanStepCount picks the number of samples for a human glide/drag. ~70 ms
// per sample keeps Chrome from coalescing consecutive mouseMoved events into
// the same frame while preserving the requested wall-clock duration.
func humanStepCount(durationMs float64) int {
	steps := int(math.Round(durationMs / 70))
	if steps < 6 {
		steps = 6
	}
	if steps > 34 {
		steps = 34
	}
	return steps
}

// planHumanDrag builds a gently curved eased drag path from (sx,sy) to
// (ex,ey) with deceleration near the target, sub-pixel jitter and an exact
// final point at (ex,ey).
func planHumanDrag(sx, sy, ex, ey, durationMs float64, rnd func() float64) humanMovePlan {
	if durationMs < 1 {
		durationMs = 1
	}
	if rnd == nil {
		rnd = rand.Float64
	}
	plan := humanMovePlan{DurationMs: durationMs}
	steps := humanStepCount(durationMs)
	dist := math.Hypot(ex-sx, ey-sy)
	if dist < 0.5 {
		plan.Points = append(plan.Points, humanPoint{X: sx, Y: sy, AtMs: 0})
		for i := 1; i <= steps; i++ {
			t := float64(i) / float64(steps)
			x, y := ex, ey
			if i < steps {
				x += (rnd() - 0.5) * 0.5
				y += (rnd() - 0.5) * 0.5
			}
			plan.Points = append(plan.Points, humanPoint{X: x, Y: y, AtMs: durationMs * t})
		}
		return plan
	}

	ux, uy := (ex-sx)/dist, (ey-sy)/dist
	px, py := -uy, ux
	bow := math.Min(math.Max(dist*0.12, 6), 90) * (0.7 + 0.6*rnd())
	if rnd() < 0.5 {
		bow = -bow
	}
	dx, dy := ex-sx, ey-sy
	c1x, c1y := sx+dx*0.33+px*bow, sy+dy*0.33+py*bow
	c2x, c2y := sx+dx*0.66+px*bow*0.9, sy+dy*0.66+py*bow*0.9

	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		e := humanSmoothStep(t)
		x := humanBezier(sx, c1x, c2x, ex, e)
		y := humanBezier(sy, c1y, c2y, ey, e)
		switch {
		case i == steps:
			x, y = ex, ey
		case i > 0:
			x += (rnd() - 0.5) * 0.8
			y += (rnd() - 0.5) * 0.8
		}
		plan.Points = append(plan.Points, humanPoint{X: x, Y: y, AtMs: durationMs * t})
	}
	return plan
}

// humanWheelPulse is one inertial mouseWheel event in a human scroll burst.
type humanWheelPulse struct {
	DeltaX float64
	DeltaY float64
	AtMs   float64
}

// planHumanWheel splits a total scroll delta into decelerating mouseWheel
// pulses with jittered inter-pulse delays spanning [0, durationMs]. The pulse
// deltas sum exactly to (deltaX, deltaY).
func planHumanWheel(deltaX, deltaY, durationMs float64, rnd func() float64) []humanWheelPulse {
	if durationMs < 1 {
		durationMs = 1
	}
	if rnd == nil {
		rnd = rand.Float64
	}
	if deltaX == 0 && deltaY == 0 {
		return []humanWheelPulse{{AtMs: 0}}
	}
	n := int(math.Round(durationMs / 70))
	if n < 4 {
		n = 4
	}
	if n > 16 {
		n = 16
	}
	weights := make([]float64, n)
	weightSum := 0.0
	for i := range weights {
		t := float64(i) / float64(n-1)
		w := 1.0 - 0.72*t
		weights[i] = w
		weightSum += w
	}
	interval := durationMs / float64(n-1)
	pulses := make([]humanWheelPulse, 0, n)
	var accX, accY float64
	prev := 0.0
	for i := 0; i < n; i++ {
		at := durationMs * float64(i) / float64(n-1)
		if i > 0 && i < n-1 {
			at += (rnd() - 0.5) * interval * 0.4
			if minAt := prev + interval*0.2; at < minAt {
				at = minAt
			}
			if maxAt := durationMs - interval*0.2; at > maxAt {
				at = maxAt
			}
		}
		if i == n-1 {
			at = durationMs
		}
		var dx, dy float64
		if i == n-1 {
			dx = deltaX - accX
			dy = deltaY - accY
		} else {
			dx = deltaX * weights[i] / weightSum
			dy = deltaY * weights[i] / weightSum
			accX += dx
			accY += dy
		}
		pulses = append(pulses, humanWheelPulse{DeltaX: dx, DeltaY: dy, AtMs: at})
		prev = at
	}
	return pulses
}

// commonDigraphs are frequent lowercase letter pairs typed in a faster burst.
var commonDigraphs = map[[2]rune]bool{
	{'t', 'h'}: true, {'h', 'e'}: true, {'i', 'n'}: true, {'e', 'r'}: true,
	{'a', 'n'}: true, {'r', 'e'}: true, {'n', 'd'}: true, {'o', 'n'}: true,
	{'e', 'n'}: true, {'a', 't'}: true, {'o', 'u'}: true, {'e', 'd'}: true,
	{'s', 't'}: true, {'t', 'o'}: true, {'i', 't'}: true, {'i', 's'}: true,
	{'n', 'g'}: true, {'o', 'r'}: true, {'e', 's'}: true, {'t', 'e'}: true,
	{'o', 'f'}: true, {'a', 'l'}: true, {'a', 'r'}: true, {'h', 'a'}: true,
	{'n', 't'}: true, {'e', 'a'}: true, {'t', 'i'}: true, {'s', 'e'}: true,
	{'m', 'e'}: true, {'h', 'i'}: true, {'a', 's'}: true, {'n', 'o'}: true,
	{'n', 'e'}: true, {'l', 'e'}: true, {'r', 'i'}: true, {'r', 'o'}: true,
	{'c', 'o'}: true, {'d', 'e'}: true, {'r', 'a'}: true, {'v', 'e'}: true,
	{'s', 'i'}: true, {'t', 'a'}: true, {'l', 'i'}: true, {'c', 'h'}: true,
	{'l', 'l'}: true, {'m', 'a'}: true, {'w', 'a'}: true, {'w', 'i'}: true,
}

// qwertyNeighbors maps lowercase letters to adjacent QWERTY keys used for
// simulated typos.
var qwertyNeighbors = map[rune]string{
	'q': "wa", 'w': "qeas", 'e': "wrds", 'r': "etdf", 't': "ryfg",
	'y': "tuhg", 'u': "yijh", 'i': "uokj", 'o': "iplk", 'p': "ol",
	'a': "qsz", 's': "awedxz", 'd': "serfcx", 'f': "drtgvc", 'g': "ftyhbv",
	'h': "gyujnb", 'j': "hukinb", 'k': "jiolm", 'l': "kop",
	'z': "asx", 'x': "zsdc", 'c': "xdfv", 'v': "cfgb", 'b': "vghn",
	'n': "bhjm", 'm': "njk",
}

// humanTypingDelayMs returns the inter-key delay after typing cur following
// prev: variable within the profile range, shorter for common digraphs and
// slightly longer for spaces/punctuation.
func humanTypingDelayMs(spec HumanProfileSpec, prev, cur rune, rnd func() float64) float64 {
	if rnd == nil {
		rnd = rand.Float64
	}
	base := spec.TypeMinMs
	if spec.TypeMaxMs > spec.TypeMinMs {
		base += rnd() * (spec.TypeMaxMs - spec.TypeMinMs)
	}
	if prev != 0 && humanIsCommonDigraph(prev, cur) {
		base *= 0.6
	}
	if humanIsTypingPause(cur) {
		base = base*1.3 + spec.TypePauseMs*(1.0+0.5*rnd())
	}
	if base < 1 {
		base = 1
	}
	return base
}

func humanIsCommonDigraph(prev, cur rune) bool {
	return commonDigraphs[[2]rune{unicode.ToLower(prev), unicode.ToLower(cur)}]
}

func humanIsTypingPause(cur rune) bool {
	return unicode.IsSpace(cur) || unicode.IsPunct(cur)
}

// humanTypoRune returns a plausible wrong nearby key for r (preserving case).
func humanTypoRune(r rune) (rune, bool) {
	lower := unicode.ToLower(r)
	if neighbors, ok := qwertyNeighbors[lower]; ok && neighbors != "" {
		pick := rune(neighbors[rand.IntN(len(neighbors))])
		if unicode.IsUpper(r) {
			pick = unicode.ToUpper(pick)
		}
		return pick, true
	}
	if r >= '0' && r <= '9' {
		return '0' + (r-'0'+1)%10, true
	}
	return 0, false
}

func humanSmoothStep(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

func humanBezier(p0, p1, p2, p3, t float64) float64 {
	u := 1 - t
	return u*u*u*p0 + 3*u*u*t*p1 + 3*u*t*t*p2 + t*t*t*p3
}
