package kite

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"
)

// ErrUnknownRef means the ref is not in the latest snapshot (or is stale
// after a navigation). Take a new snapshot.
var ErrUnknownRef = errors.New("unknown ref: take a new snapshot")

// DefaultActionTimeout bounds how long input actions wait for their ref to
// become actionable (present, visible, enabled).
const DefaultActionTimeout = 5 * time.Second

// ClickOptions tunes ClickWith.
type ClickOptions struct {
	// Button is "left" (default), "right" or "middle".
	Button string
	// ClickCount is the number of clicks (2 = double click).
	ClickCount int
	// Modifiers holds Alt, Control, Meta and/or Shift keys held during the click.
	Modifiers []string
	// Force skips the occlusion hit-test (not other actionability checks).
	Force bool
	// OffsetX and OffsetY shift the click target from the element center.
	OffsetX float64
	OffsetY float64
	// Human overrides the browser-level human-input settings for this click.
	Human *HumanOptions
}

// Click dispatches a native left click at the center of ref.
func (p *Page) Click(ctx context.Context, ref string, timeout ...time.Duration) error {
	return p.ClickWith(ctx, ref, ClickOptions{}, timeout...)
}

// ClickWith dispatches a mouse click with options at the center of ref.
func (p *Page) ClickWith(ctx context.Context, ref string, opts ClickOptions, timeout ...time.Duration) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	return p.clickWithLocked(ctx, ref, opts, timeout...)
}

// clickWithLocked is ClickWith without acquiring opMu, for callers that already
// hold the page operation lock (SetFilesViaChooser).
func (p *Page) clickWithLocked(ctx context.Context, ref string, opts ClickOptions, timeout ...time.Duration) error {
	box, err := p.actionTargetForce(ctx, ref, firstTimeout(timeout), opts.Force)
	if err != nil {
		return err
	}
	human, err := p.b.resolveHuman(opts.Human)
	if err != nil {
		return err
	}
	x := box.X + opts.OffsetX
	y := box.Y + opts.OffsetY
	button := opts.Button
	if button == "" {
		button = "left"
	}
	count := opts.ClickCount
	if count <= 0 {
		count = 1
	}
	mods := modifiersMask(opts.Modifiers)
	call := func(typ string, extra map[string]any) error {
		params := map[string]any{"type": typ, "x": x, "y": y, "button": button}
		if mods != 0 {
			params["modifiers"] = mods
		}
		for k, v := range extra {
			params[k] = v
		}
		return p.b.conn.Call(ctx, p.SessionID, "Input.dispatchMouseEvent", params, nil)
	}
	if err := p.moveToResolved(ctx, x, y, human, box.W, box.H); err != nil {
		return err
	}
	if human.enabled && human.preClickDwellMs > 0 {
		if err := Sleep(ctx, time.Duration(human.preClickDwellMs*float64(time.Millisecond))); err != nil {
			return err
		}
	}
	for i := 1; i <= count; i++ {
		if err := call("mousePressed", map[string]any{"clickCount": i, "buttons": buttonsMask(button)}); err != nil {
			return err
		}
		if human.enabled && human.holdMs > 0 {
			if err := Sleep(ctx, time.Duration(human.holdMs*float64(time.Millisecond))); err != nil {
				return err
			}
		}
		if err := call("mouseReleased", map[string]any{"clickCount": i, "buttons": 0}); err != nil {
			return err
		}
	}
	p.invalidateCache()
	return nil
}

// moveTo moves the pointer to (x, y) using the browser-level human-input
// configuration merged with an optional per-call override.
func (p *Page) moveTo(ctx context.Context, x, y float64, human *HumanOptions, targetW, targetH float64) error {
	resolved, err := p.b.resolveHuman(human)
	if err != nil {
		return err
	}
	return p.moveToResolved(ctx, x, y, resolved, targetW, targetH)
}

// moveToResolved moves the pointer to (x, y). When human input is disabled it
// dispatches a single mouseMoved event (instant teleport). When enabled it
// follows a Fitts's-law-timed cubic Bezier arc with sub-pixel jitter and an
// optional overshoot+settle phase that lands exactly on (x, y).
func (p *Page) moveToResolved(ctx context.Context, x, y float64, human resolvedHuman, targetW, targetH float64) error {
	call := func(mx, my float64) error {
		return p.b.conn.Call(ctx, p.SessionID, "Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": mx, "y": my}, nil)
	}
	updateMouse := func() {
		p.mu.Lock()
		p.mouseX, p.mouseY, p.mouseInit = x, y, true
		p.mu.Unlock()
	}
	if !human.enabled {
		if err := call(x, y); err != nil {
			return err
		}
		updateMouse()
		return nil
	}
	p.mu.Lock()
	sx, sy, init := p.mouseX, p.mouseY, p.mouseInit
	p.mu.Unlock()
	vw, vh := p.viewportSize(ctx)
	if !init {
		// Pick an initial pointer origin above the target and inside viewport
		// margins so the curved glide stays on-screen and avoids dipping into
		// lower-page regions on the way in.
		const (
			minDist = 90.0
			margin  = 24.0
		)
		for try := 0; try < 32; try++ {
			sx = x + (rand.Float64()-0.5)*300
			sy = y - (60 + rand.Float64()*100)
			if vw > 2*margin {
				sx = math.Min(math.Max(sx, margin), vw-margin)
			}
			if vh > 2*margin {
				sy = math.Min(math.Max(sy, margin), vh-margin)
			}
			if math.Hypot(x-sx, y-sy) >= minDist {
				break
			}
		}
	}
	dist := math.Hypot(x-sx, y-sy)
	durationMs := human.durationMs(dist, targetW, targetH)
	// Short natural glides are floored so the browser still has enough frames
	// to deliver a multi-step curved mouseMoved trail.
	if human.moveMs <= 0 && durationMs < humanMinGlideMs {
		durationMs = humanMinGlideMs
	}
	plan := planHumanMove(sx, sy, x, y, targetW, targetH, durationMs, human.overshoot, human.preClickDwellMs, rand.Float64)
	clampPlanToViewport(&plan, vw, vh)
	if err := p.dispatchHumanPlan(ctx, plan, call); err != nil {
		return err
	}
	updateMouse()
	return nil
}

// viewportSize returns the page viewport size in CSS pixels (0,0 if unknown).
func (p *Page) viewportSize(ctx context.Context) (float64, float64) {
	v, err := p.Eval(ctx, `() => ({ w: window.innerWidth || 0, h: window.innerHeight || 0 })`)
	if err != nil {
		return 0, 0
	}
	var s struct {
		W float64 `json:"w"`
		H float64 `json:"h"`
	}
	if err := v.Unmarshal(&s); err != nil || s.W <= 0 || s.H <= 0 {
		return 0, 0
	}
	return s.W, s.H
}

// clampPlanToViewport keeps intermediate trajectory samples inside the
// viewport (Chrome drops mouse events outside it); the final exact target point
// is left untouched.
func clampPlanToViewport(plan *humanMovePlan, w, h float64) {
	if w <= 1 || h <= 1 {
		return
	}
	for i := range plan.Points {
		if i == len(plan.Points)-1 {
			continue
		}
		pt := &plan.Points[i]
		if pt.X < 0 {
			pt.X = 0
		} else if pt.X > w-1 {
			pt.X = w - 1
		}
		if pt.Y < 0 {
			pt.Y = 0
		} else if pt.Y > h-1 {
			pt.Y = h - 1
		}
	}
}

// dispatchHumanPlan sends each point of a human movement plan at its scheduled
// offset from the start. After each point it awaits one animation frame so
// Chrome flushes that mousemove instead of coalescing it with the next.
func (p *Page) dispatchHumanPlan(ctx context.Context, plan humanMovePlan, send func(x, y float64) error) error {
	start := time.Now()
	for _, pt := range plan.Points {
		wait := time.Duration(pt.AtMs*float64(time.Millisecond)) - time.Since(start)
		if wait > 0 {
			if err := Sleep(ctx, wait); err != nil {
				return err
			}
		}
		if err := send(pt.X, pt.Y); err != nil {
			return err
		}
		if _, err := p.Eval(ctx, `new Promise(r => requestAnimationFrame(() => r(true)))`); err != nil {
			return err
		}
	}
	return nil
}

// modifiersMask maps modifier names to the CDP bitmask (Alt=1, Ctrl=2, Meta=4, Shift=8).
func modifiersMask(mods []string) int {
	mask := 0
	for _, m := range mods {
		switch strings.ToLower(m) {
		case "alt":
			mask |= 1
		case "control", "ctrl":
			mask |= 2
		case "meta", "cmd", "command":
			mask |= 4
		case "shift":
			mask |= 8
		}
	}
	return mask
}

func buttonsMask(button string) int {
	switch button {
	case "right":
		return 2
	case "middle":
		return 4
	default:
		return 1
	}
}

// Hover moves the mouse to the center of ref using the browser-level
// human-input configuration.
func (p *Page) Hover(ctx context.Context, ref string, timeout ...time.Duration) error {
	return p.HoverWith(ctx, ref, nil, timeout...)
}

// HoverWith moves the mouse to the center of ref with optional per-call human
// overrides.
func (p *Page) HoverWith(ctx context.Context, ref string, human *HumanOptions, timeout ...time.Duration) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	box, err := p.actionTarget(ctx, ref, firstTimeout(timeout))
	if err != nil {
		return err
	}
	resolved, err := p.b.resolveHuman(human)
	if err != nil {
		return err
	}
	if err := p.moveToResolved(ctx, box.X, box.Y, resolved, box.W, box.H); err != nil {
		return err
	}
	p.invalidateCache()
	return nil
}

// ResolveTargetRef returns ref when non-empty, or locates an element by CSS
// selector or visible text, registers it in window.__kite_refs, and returns
// the assigned ref.
func (p *Page) ResolveTargetRef(ctx context.Context, ref, selector, text string) (string, error) {
	if ref != "" {
		return ref, nil
	}
	if selector == "" && text == "" {
		return "", errors.New("missing target: provide ref, selector, or text")
	}
	v, err := p.evalInternal(ctx, `(selector, text) => {
		let el = null;
		if (selector) {
			el = document.querySelector(selector);
		} else if (text) {
			const needle = text.trim().toLowerCase();
			const candidates = document.querySelectorAll('a,button,input,select,textarea,[role="button"],[role="link"],label');
			for (const c of candidates) {
				const t = (c.innerText || c.value || c.getAttribute('aria-label') || '').trim().toLowerCase();
				if (t === needle || t.includes(needle)) {
					el = c;
					break;
				}
			}
		}
		if (!el) return '';
		window.__kite_refs = window.__kite_refs || {};
		window.__kite_tref = (window.__kite_tref || 0) + 1;
		const ref = 't' + window.__kite_tref;
		window.__kite_refs[ref] = el;
		return ref;
	}`, selector, text)
	if err != nil {
		return "", err
	}
	got := v.String()
	if got == "" {
		return "", fmt.Errorf("target not found (selector=%q text=%q)", selector, text)
	}
	return got, nil
}

// SelectOptions configures SelectWith.
type SelectOptions struct {
	Values          []string
	CaseInsensitive bool
	Timeout         time.Duration
}

// Select selects options of a native <select> by option value or visible text.
func (p *Page) Select(ctx context.Context, ref string, values ...string) ([]string, error) {
	return p.SelectWith(ctx, ref, SelectOptions{Values: values})
}

// SelectWith selects options of a native <select> with multi-select clearing,
// optional case-insensitive matching, disabled option checks, and timeout.
func (p *Page) SelectWith(ctx context.Context, ref string, opts SelectOptions) ([]string, error) {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if err := p.waitRef(ctx, ref, opts.Timeout); err != nil {
		return nil, err
	}
	v, err := p.evalForRef(ctx, ref, `(ref, values, ci) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return { error: 'unknown ref' };
		if (el.tagName.toLowerCase() !== 'select') return { error: 'not a select element' };
		const norm = (s) => ci ? String(s).trim().toLowerCase() : String(s).trim();
		const wanted = new Set(values.map(norm));
		const available = [];
		const matchedOpts = [];
		for (const opt of el.options) {
			const text = (opt.textContent || '').trim();
			available.push(opt.value + ' (' + text + ')');
			if (wanted.has(norm(opt.value)) || wanted.has(norm(text))) {
				let optDisabled = opt.disabled;
				let parent = opt.parentElement;
				while (!optDisabled && parent) {
					if (parent.tagName === 'OPTGROUP' && parent.disabled) optDisabled = true;
					parent = parent.parentElement;
				}
				if (optDisabled) return { error: 'option ' + JSON.stringify(opt.value) + ' is disabled' };
				matchedOpts.push(opt);
				if (!el.multiple) break;
			}
		}
		if (matchedOpts.length === 0) return { error: 'no option matched; available: ' + available.slice(0, 20).join(', ') };
		if (el.multiple) {
			for (const opt of el.options) opt.selected = false;
		}
		for (const opt of matchedOpts) opt.selected = true;
		el.dispatchEvent(new Event('input', { bubbles: true }));
		el.dispatchEvent(new Event('change', { bubbles: true }));
		return { values: [...el.selectedOptions].map(o => o.value) };
	}`, ref, opts.Values, opts.CaseInsensitive)
	if err != nil {
		return nil, err
	}
	var res struct {
		Error  string   `json:"error"`
		Values []string `json:"values"`
	}
	if err := v.Unmarshal(&res); err != nil {
		return nil, err
	}
	if res.Error != "" {
		if strings.Contains(res.Error, "disabled") {
			return nil, &KiteError{Code: ErrCodeElementNotActionable, Message: res.Error, Err: ErrElementDisabled}
		}
		return nil, &KiteError{Code: ErrCodeInvalidArg, Message: res.Error}
	}
	p.invalidateCache()
	return res.Values, nil
}
