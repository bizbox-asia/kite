package kite

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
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

// Fill focuses ref, selects its content and inserts value as text input.
// After inserting it verifies the field actually holds value; browsers ignore
// text insertion for some input types (time, date, number, ...), in which case
// the value is set through the native setter and input/change are dispatched.
func (p *Page) Fill(ctx context.Context, ref, value string, timeout ...time.Duration) error {
	return p.FillWith(ctx, ref, value, nil, timeout...)
}

// FillWith is Fill with optional per-call human overrides (human:true types the
// value keystroke by keystroke even when --human-input is off).
func (p *Page) FillWith(ctx context.Context, ref, value string, human *HumanOptions, timeout ...time.Duration) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if err := p.actionFocus(ctx, ref, true, firstTimeout(timeout)); err != nil {
		return err
	}
	resolved, err := p.b.resolveHuman(human)
	if err != nil {
		return err
	}
	if resolved.enabled {
		if err := p.humanType(ctx, value, resolved); err != nil {
			return err
		}
	} else if err := p.b.conn.Call(ctx, p.SessionID, "Input.insertText", map[string]any{"text": value}, nil); err != nil {
		return err
	}
	if err := p.verifyFill(ctx, ref, value); err != nil {
		return err
	}
	p.setCachedValue(ref, value)
	return nil
}

// verifyFill checks that value landed in the field. When the browser ignored
// the insertion (e.g. <input type=time>), it falls back to the native value
// setter plus input/change events so frameworks see a normal edit. Fields
// without a value property (contenteditable) are left alone.
func (p *Page) verifyFill(ctx context.Context, ref, want string) error {
	v, err := p.evalForRef(ctx, ref, `(ref, want) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return { ok: false, reason: 'missing' };
		if (!('value' in el) || el.value === undefined) {
			if (el.isContentEditable) {
				if ((el.innerText || '').trim() !== want.trim()) {
					el.innerText = want;
					el.dispatchEvent(new Event('input', { bubbles: true }));
				}
			}
			return { ok: true };
		}
		if (el.value === want) return { ok: true };
		try {
			const desc = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), 'value');
			if (desc && desc.set) desc.set.call(el, want); else el.value = want;
		} catch (e) {
			return { ok: false, reason: String(e) };
		}
		if (el.value !== want) return { ok: false, reason: 'value stayed ' + JSON.stringify(el.value) };
		el.dispatchEvent(new Event('input', { bubbles: true }));
		el.dispatchEvent(new Event('change', { bubbles: true }));
		return { ok: true };
	}`, ref, want)
	if err != nil {
		return err
	}
	var res struct {
		OK     bool   `json:"ok"`
		Reason string `json:"reason"`
	}
	if err := v.Unmarshal(&res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("fill %s: %s", ref, res.Reason)
	}
	return nil
}

// Type focuses ref (when non-empty) and inserts text at the caret without replacing.
// It invalidates the snapshot/read cache because typing does not bump the
// page's mutation counter.
func (p *Page) Type(ctx context.Context, ref, text string, timeout ...time.Duration) error {
	return p.TypeWith(ctx, ref, text, nil, timeout...)
}

// TypeWith is Type with optional per-call human overrides (human:true types
// keystroke by keystroke even when --human-input is off).
func (p *Page) TypeWith(ctx context.Context, ref, text string, human *HumanOptions, timeout ...time.Duration) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if ref != "" {
		if err := p.actionFocus(ctx, ref, false, firstTimeout(timeout)); err != nil {
			return err
		}
	}
	resolved, err := p.b.resolveHuman(human)
	if err != nil {
		return err
	}
	if resolved.enabled {
		if err := p.humanType(ctx, text, resolved); err != nil {
			return err
		}
	} else if err := p.b.conn.Call(ctx, p.SessionID, "Input.insertText", map[string]any{"text": text}, nil); err != nil {
		return err
	}
	if ref != "" {
		p.mu.Lock()
		if idx, ok := p.cache[ref]; ok {
			cn := &p.cacheNodes[idx]
			if !cn.node.Sensitive || p.includeSensitive {
				cn.node.Value += text
				cn.valueLower = strings.ToLower(cn.node.Value)
			}
		}
		p.mu.Unlock()
	}
	p.invalidateCache()
	return nil
}

// humanType dispatches key events one character at a time using the human
// profile's cadence (variable delays, faster digraphs, longer pauses on
// spaces/punctuation) and, when typo_rate is set, occasionally types a nearby
// wrong key then corrects it with Backspace before typing the right character.
func (p *Page) humanType(ctx context.Context, text string, human resolvedHuman) error {
	var prev rune
	for _, r := range text {
		if human.typoRate > 0 && rand.Float64() < human.typoRate {
			if wrong, ok := humanTypoRune(r); ok {
				if err := p.humanTypeRune(ctx, wrong); err != nil {
					return err
				}
				pauseMs := human.spec.TypePauseMs * (0.5 + 0.5*rand.Float64())
				if pauseMs < 20 {
					pauseMs = 20
				}
				if err := Sleep(ctx, time.Duration(pauseMs*float64(time.Millisecond))); err != nil {
					return err
				}
				if err := p.humanBackspace(ctx); err != nil {
					return err
				}
				settleMs := human.spec.TypeMinMs * rand.Float64()
				if settleMs > 0 {
					if err := Sleep(ctx, time.Duration(settleMs*float64(time.Millisecond))); err != nil {
						return err
					}
				}
			}
		}
		if err := p.humanTypeRune(ctx, r); err != nil {
			return err
		}
		delayMs := humanTypingDelayMs(human.spec, prev, r, rand.Float64)
		if err := Sleep(ctx, time.Duration(delayMs*float64(time.Millisecond))); err != nil {
			return err
		}
		prev = r
	}
	return nil
}

func (p *Page) humanTypeRune(ctx context.Context, r rune) error {
	key, txt := string(r), string(r)
	if r == '\n' {
		key, txt = "Enter", "\r"
	}
	down := map[string]any{"type": "keyDown", "key": key, "text": txt, "unmodifiedText": txt}
	if def, err := keyDefForE(key); err == nil {
		down["code"] = def.code
		down["windowsVirtualKeyCode"] = def.vk
		down["nativeVirtualKeyCode"] = def.vk
	} else if r == '\n' {
		down["windowsVirtualKeyCode"] = 13
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Input.dispatchKeyEvent", down, nil); err != nil {
		return err
	}
	return p.b.conn.Call(ctx, p.SessionID, "Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": key}, nil)
}

func (p *Page) humanBackspace(ctx context.Context) error {
	down := map[string]any{
		"type":                  "keyDown",
		"key":                   "Backspace",
		"code":                  "Backspace",
		"windowsVirtualKeyCode": 8,
		"nativeVirtualKeyCode":  8,
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Input.dispatchKeyEvent", down, nil); err != nil {
		return err
	}
	return p.b.conn.Call(ctx, p.SessionID, "Input.dispatchKeyEvent", map[string]any{
		"type":                  "keyUp",
		"key":                   "Backspace",
		"code":                  "Backspace",
		"windowsVirtualKeyCode": 8,
		"nativeVirtualKeyCode":  8,
	}, nil)
}

func (p *Page) focusRef(ctx context.Context, ref string, selectAll bool) (string, error) {
	v, err := p.evalForRef(ctx, ref, `(ref, selectAll) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el || !el.isConnected) return 'missing';
		if (el.disabled) return 'disabled';
		if (el.readOnly || el.getAttribute('readonly') !== null) return 'readonly';
		if (el.getAttribute('aria-disabled') === 'true') return 'aria-disabled';
		if (el.closest && el.closest('[inert]') !== null) return 'inert';
		if (el.checkVisibility && !el.checkVisibility({ checkOpacity: false, checkVisibilityCSS: true })) return 'hidden';
		el.focus();
		if (selectAll) {
			if (el.select) {
				el.select();
			} else if (el.isContentEditable) {
				const range = document.createRange();
				range.selectNodeContents(el);
				const sel = window.getSelection();
				if (sel) { sel.removeAllRanges(); sel.addRange(range); }
			}
		}
		return '';
	}`, ref, selectAll)
	if err != nil {
		return "", err
	}
	return v.String(), nil
}

// Clear focuses ref and clears its value, dispatching input/change events.
func (p *Page) Clear(ctx context.Context, ref string, timeout ...time.Duration) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if err := p.actionFocus(ctx, ref, true, firstTimeout(timeout)); err != nil {
		return err
	}
	if err := p.verifyFill(ctx, ref, ""); err != nil {
		return err
	}
	p.setCachedValue(ref, "")
	return nil
}

// Focus focuses ref without clicking or modifying its value.
func (p *Page) Focus(ctx context.Context, ref string) error {
	if err := p.checkRefGen(ref); err != nil {
		return err
	}
	v, err := p.evalForRef(ctx, ref, `(ref) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return false;
		el.focus();
		return true;
	}`, ref)
	if err != nil {
		return err
	}
	var ok bool
	if err := v.Unmarshal(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrUnknownRef
	}
	return nil
}

// Blur removes focus from ref.
func (p *Page) Blur(ctx context.Context, ref string) error {
	if err := p.checkRefGen(ref); err != nil {
		return err
	}
	v, err := p.evalForRef(ctx, ref, `(ref) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return false;
		el.blur();
		return true;
	}`, ref)
	if err != nil {
		return err
	}
	var ok bool
	if err := v.Unmarshal(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrUnknownRef
	}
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

// FillField describes one field for FillForm. Key and Label/Placeholder/AriaLabel/Name
// fields are matched against form controls by name, label, placeholder, or aria-label.
type FillField struct {
	Ref         string `json:"ref,omitempty"`
	Label       string `json:"label,omitempty"`
	Name        string `json:"name,omitempty"`
	Selector    string `json:"selector,omitempty"`
	Key         string `json:"key,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	AriaLabel   string `json:"aria_label,omitempty"`
	Value       string `json:"value"`
}

// FillFieldResult is the per-field outcome of FillForm.
type FillFieldResult struct {
	Target string `json:"target"`
	OK     bool   `json:"ok"`
	Valid  bool   `json:"valid"`
	Error  string `json:"error,omitempty"`
}

// FillFormOptions configures FillForm.
type FillFormOptions struct {
	Fields []FillField `json:"fields"`
	// Values is an optional key-value object mapping control labels,
	// placeholders, aria-labels, or names to values.
	Values map[string]any `json:"values,omitempty"`
	Submit bool           `json:"submit,omitempty"`
	Human  *HumanOptions  `json:"human,omitempty"`
}

// FillFormResult summarizes FillForm.
type FillFormResult struct {
	Filled           int               `json:"filled"`
	Unmatched        []string          `json:"unmatched"`
	ValidationErrors []string          `json:"validation_errors"`
	Results          []FillFieldResult `json:"results"`
	Submitted        bool              `json:"submitted,omitempty"`
}

func fillFormValueString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			parts = append(parts, fillFormValueString(item))
		}
		return strings.Join(parts, ",")
	default:
		return fmt.Sprint(v)
	}
}

func fillFormCheckboxChecked(value string) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	return v == "true" || v == "1" || v == "on" || v == "yes" || v == "checked"
}

func fillFormNorm(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(s, "\u00a0", " ")), " "))
}

// FillForm fills multiple fields (by ref, label, name, placeholder,
// aria-label, or CSS selector) and optionally submits the enclosing form.
// Fields may also be supplied as a key-value map in FillFormOptions.Values.
func (p *Page) FillForm(ctx context.Context, opts FillFormOptions) (FillFormResult, error) {
	res := FillFormResult{
		Results:          make([]FillFieldResult, 0, len(opts.Fields)+len(opts.Values)),
		Unmatched:        []string{},
		ValidationErrors: []string{},
	}
	fields := append([]FillField{}, opts.Fields...)
	if len(opts.Values) > 0 {
		keys := make([]string, 0, len(opts.Values))
		for k := range opts.Values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fields = append(fields, FillField{Key: k, Value: fillFormValueString(opts.Values[k])})
		}
	}
	var lastRef string
	for _, f := range fields {
		target := f.Ref
		label := f.Key
		if label == "" {
			label = f.Label
		}
		if label == "" {
			label = f.Name
		}
		if label == "" {
			label = f.Placeholder
		}
		if label == "" {
			label = f.AriaLabel
		}
		if label == "" {
			label = f.Selector
		}
		if label == "" {
			label = f.Ref
		}
		kind := ""
		var radios []fillFormRadioOption
		if target != "" {
			kind = p.fillFormControlKind(ctx, target)
		} else if f.Selector != "" {
			resolved, err := p.ResolveTargetRef(ctx, "", f.Selector, "")
			if err != nil || resolved == "" {
				res.Unmatched = append(res.Unmatched, label)
				errText := ""
				if err != nil {
					errText = err.Error()
				} else {
					errText = "field not found"
				}
				res.Results = append(res.Results, FillFieldResult{Target: label, OK: false, Error: errText})
				continue
			}
			target = resolved
			kind = p.fillFormControlKind(ctx, target)
		} else {
			key := f.Key
			if key == "" {
				key = f.Label
			}
			if key == "" {
				key = f.Name
			}
			if key == "" {
				key = f.Placeholder
			}
			if key == "" {
				key = f.AriaLabel
			}
			if key == "" {
				res.Unmatched = append(res.Unmatched, label)
				res.Results = append(res.Results, FillFieldResult{Target: label, OK: false, Error: "empty field key"})
				continue
			}
			info, err := p.resolveFillFormControl(ctx, key)
			if err != nil {
				return res, err
			}
			if info.Kind == "missing" || (info.Ref == "" && len(info.Radios) == 0) {
				res.Unmatched = append(res.Unmatched, key)
				res.Results = append(res.Results, FillFieldResult{Target: key, OK: false, Error: "field not matched"})
				continue
			}
			kind = info.Kind
			target = info.Ref
			radios = info.Radios
		}
		if kind == "missing" {
			res.Unmatched = append(res.Unmatched, label)
			res.Results = append(res.Results, FillFieldResult{Target: label, OK: false, Error: "field not found"})
			continue
		}
		if kind == "radio_group" {
			want := fillFormNorm(f.Value)
			chosen := ""
			for _, opt := range radios {
				if fillFormNorm(opt.Value) == want || fillFormNorm(opt.Label) == want {
					chosen = opt.Ref
					break
				}
			}
			if chosen == "" && want != "" {
				for _, opt := range radios {
					if strings.Contains(fillFormNorm(opt.Label), want) || strings.Contains(fillFormNorm(opt.Value), want) {
						chosen = opt.Ref
						break
					}
				}
			}
			if chosen == "" {
				res.Unmatched = append(res.Unmatched, label)
				res.Results = append(res.Results, FillFieldResult{Target: label, OK: false, Error: "radio option not matched"})
				continue
			}
			target = chosen
			kind = "radio"
		}
		var fillErr error
		switch kind {
		case "select":
			_, fillErr = p.SelectWith(ctx, target, SelectOptions{Values: []string{f.Value}, CaseInsensitive: true})
		case "checkbox", "radio":
			checked := fillFormCheckboxChecked(f.Value)
			if kind == "radio" {
				val := strings.ToLower(strings.TrimSpace(f.Value))
				checked = checked || (val != "" && val != "false" && val != "0" && val != "no" && val != "off")
			}
			if err := p.waitRef(ctx, target, 0); err != nil {
				fillErr = err
			} else if kind == "radio" && checked {
				fillErr = p.setFillFormRadio(ctx, target)
			} else {
				_, fillErr = p.evalInternal(ctx, `(ref, checked) => {
					const el = window.__kite_refs && window.__kite_refs[ref];
					if (!el) return false;
					if (el.checked !== checked) {
						el.checked = checked;
						el.dispatchEvent(new Event('input', { bubbles: true }));
						el.dispatchEvent(new Event('change', { bubbles: true }));
					}
					return true;
				}`, target, checked)
				if fillErr == nil {
					p.invalidateCache()
				}
			}
		case "combobox":
			_, fillErr = p.chooseOption(ctx, ActOptions{Ref: target, Value: f.Value, Human: opts.Human}, DefaultActionTimeout)
		default:
			fillErr = p.FillWith(ctx, target, f.Value, opts.Human)
		}
		if fillErr != nil {
			res.Results = append(res.Results, FillFieldResult{Target: label, OK: false, Error: fillErr.Error()})
			return res, fillErr
		}
		lastRef = target
		valid := p.fillFormFieldValid(ctx, target)
		res.Filled++
		res.Results = append(res.Results, FillFieldResult{Target: label, OK: true, Valid: valid})
	}
	res.ValidationErrors = p.fillFormValidationErrors(ctx)
	if opts.Submit && lastRef != "" && len(res.ValidationErrors) == 0 {
		v, err := p.evalInternal(ctx, `(ref) => {
			const el = window.__kite_refs && window.__kite_refs[ref];
			const form = el && (el.form || el.closest('form'));
			if (!form) return false;
			if (form.requestSubmit) form.requestSubmit(); else form.submit();
			return true;
		}`, lastRef)
		if err != nil {
			return res, err
		}
		_ = v.Unmarshal(&res.Submitted)
	}
	return res, nil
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

// Drag presses the mouse on fromRef, moves to toRef and releases.
func (p *Page) Drag(ctx context.Context, fromRef, toRef string, timeout ...time.Duration) error {
	return p.DragWith(ctx, fromRef, toRef, nil, timeout...)
}

// DragWith is Drag with optional per-call human overrides. In human mode the
// pointer glides to the source, pauses after mousePressed, follows a curved
// eased path with deceleration near the target, pauses before mouseReleased and
// lands exactly on the destination center. Default mode keeps the linear,
// instant 5-step drag.
func (p *Page) DragWith(ctx context.Context, fromRef, toRef string, human *HumanOptions, timeout ...time.Duration) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	resolved, err := p.b.resolveHuman(human)
	if err != nil {
		return err
	}
	fromBox, err := p.actionTarget(ctx, fromRef, firstTimeout(timeout))
	if err != nil {
		return err
	}
	toBox, err := p.actionTarget(ctx, toRef, firstTimeout(timeout))
	if err != nil {
		return err
	}
	fromX, fromY := fromBox.X, fromBox.Y
	toX, toY := toBox.X, toBox.Y
	call := func(params map[string]any) error {
		return p.b.conn.Call(ctx, p.SessionID, "Input.dispatchMouseEvent", params, nil)
	}
	move := func(x, y float64) error {
		return call(map[string]any{"type": "mouseMoved", "x": x, "y": y, "buttons": 1})
	}
	// The approach glide uses the profile timing; an explicit move_ms belongs
	// to the drag path itself.
	approach := resolved
	approach.moveMs = 0
	if err := p.moveToResolved(ctx, fromX, fromY, approach, fromBox.W, fromBox.H); err != nil {
		return err
	}
	if err := call(map[string]any{"type": "mousePressed", "x": fromX, "y": fromY, "button": "left", "clickCount": 1, "buttons": 1}); err != nil {
		return err
	}
	if resolved.enabled {
		if resolved.grabDwellMs > 0 {
			if err := Sleep(ctx, time.Duration(resolved.grabDwellMs*float64(time.Millisecond))); err != nil {
				return err
			}
		}
		dist := math.Hypot(toX-fromX, toY-fromY)
		durationMs := resolved.moveMs
		if durationMs <= 0 {
			durationMs = humanDurationMs(resolved.spec, dist, toBox.W, toBox.H)
			if durationMs < humanMinGlideMs {
				durationMs = humanMinGlideMs
			}
		}
		plan := planHumanDrag(fromX, fromY, toX, toY, durationMs, rand.Float64)
		vw, vh := p.viewportSize(ctx)
		clampPlanToViewport(&plan, vw, vh)
		if err := p.dispatchHumanPlan(ctx, plan, move); err != nil {
			return err
		}
		if resolved.releaseDwellMs > 0 {
			if err := Sleep(ctx, time.Duration(resolved.releaseDwellMs*float64(time.Millisecond))); err != nil {
				return err
			}
		}
	} else {
		const steps = 5
		for i := 1; i <= steps; i++ {
			x := fromX + (toX-fromX)*float64(i)/steps
			y := fromY + (toY-fromY)*float64(i)/steps
			if err := move(x, y); err != nil {
				return err
			}
		}
	}
	p.mu.Lock()
	p.mouseX, p.mouseY, p.mouseInit = toX, toY, true
	p.mu.Unlock()
	if err := call(map[string]any{"type": "mouseReleased", "x": toX, "y": toY, "button": "left", "clickCount": 1, "buttons": 0}); err != nil {
		return err
	}
	p.invalidateCache()
	return nil
}

// ScrollIntoView scrolls ref into the viewport.
func (p *Page) ScrollIntoView(ctx context.Context, ref string) error {
	return p.ScrollIntoViewWith(ctx, ref, nil)
}

// ScrollIntoViewWith is ScrollIntoView with optional per-call human overrides.
func (p *Page) ScrollIntoViewWith(ctx context.Context, ref string, human *HumanOptions) error {
	if _, err := p.b.resolveHuman(human); err != nil {
		return err
	}
	if err := p.checkRefGen(ref); err != nil {
		return err
	}
	v, err := p.evalForRef(ctx, ref, `ref => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return false;
		el.scrollIntoView({ block: 'center', inline: 'center' });
		return true;
	}`, ref)
	if err != nil {
		return err
	}
	var ok bool
	if err := v.Unmarshal(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrUnknownRef
	}
	p.invalidateCache()
	return nil
}

// ScrollBy scrolls the page by dx/dy pixels.
func (p *Page) ScrollBy(ctx context.Context, dx, dy float64) error {
	return p.ScrollByWith(ctx, dx, dy, nil)
}

// ScrollByWith is ScrollBy with optional per-call human overrides. In human
// mode the offset is produced by a decelerating inertial mouseWheel burst at
// the viewport center instead of an instant window.scrollBy jump.
func (p *Page) ScrollByWith(ctx context.Context, dx, dy float64, human *HumanOptions) error {
	resolved, err := p.b.resolveHuman(human)
	if err != nil {
		return err
	}
	if resolved.enabled {
		cx, cy, err := p.viewportCenter(ctx)
		if err != nil {
			return err
		}
		return p.WheelWith(ctx, cx, cy, dx, dy, human)
	}
	_, err = p.Eval(ctx, `(x, y) => window.scrollBy(x, y)`, dx, dy)
	if err == nil {
		p.invalidateCache()
	}
	return err
}

// Wheel dispatches a mouseWheel event at (x, y) with (deltaX, deltaY).
func (p *Page) Wheel(ctx context.Context, x, y, deltaX, deltaY float64) error {
	return p.WheelWith(ctx, x, y, deltaX, deltaY, nil)
}

// WheelWith is Wheel with optional per-call human overrides. In human mode the
// total delta is split into multiple decelerating mouseWheel pulses with
// jittered delays; default mode dispatches a single mouseWheel event.
func (p *Page) WheelWith(ctx context.Context, x, y, deltaX, deltaY float64, human *HumanOptions) error {
	resolved, err := p.b.resolveHuman(human)
	if err != nil {
		return err
	}
	if !resolved.enabled {
		if err := p.dispatchWheelEvent(ctx, x, y, deltaX, deltaY); err != nil {
			return err
		}
		p.invalidateCache()
		return nil
	}
	pulses := planHumanWheel(deltaX, deltaY, resolved.wheelDurationMs, rand.Float64)
	start := time.Now()
	for _, pulse := range pulses {
		wait := time.Duration(pulse.AtMs*float64(time.Millisecond)) - time.Since(start)
		if wait > 0 {
			if err := Sleep(ctx, wait); err != nil {
				return err
			}
		}
		if err := p.dispatchWheelEvent(ctx, x, y, pulse.DeltaX, pulse.DeltaY); err != nil {
			return err
		}
		if _, err := p.Eval(ctx, `new Promise(r => requestAnimationFrame(() => r(true)))`); err != nil {
			return err
		}
	}
	p.invalidateCache()
	return nil
}

func (p *Page) dispatchWheelEvent(ctx context.Context, x, y, deltaX, deltaY float64) error {
	return p.b.conn.Call(ctx, p.SessionID, "Input.dispatchMouseEvent", map[string]any{
		"type":   "mouseWheel",
		"x":      x,
		"y":      y,
		"deltaX": deltaX,
		"deltaY": deltaY,
	}, nil)
}

func (p *Page) viewportCenter(ctx context.Context) (float64, float64, error) {
	v, err := p.Eval(ctx, `() => ({ x: (window.innerWidth || 0) / 2, y: (window.innerHeight || 0) / 2 })`)
	if err != nil {
		return 0, 0, err
	}
	var c struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}
	if err := v.Unmarshal(&c); err != nil {
		return 0, 0, err
	}
	return c.X, c.Y, nil
}

func (p *Page) refCenterForWheel(ctx context.Context, ref string) (float64, float64, error) {
	v, err := p.evalForRef(ctx, ref, `(ref) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return { found: false };
		const r = el.getBoundingClientRect();
		return { found: true, x: r.left + r.width / 2, y: r.top + r.height / 2 };
	}`, ref)
	if err != nil {
		return 0, 0, err
	}
	var res struct {
		Found bool    `json:"found"`
		X     float64 `json:"x"`
		Y     float64 `json:"y"`
	}
	if err := v.Unmarshal(&res); err != nil {
		return 0, 0, err
	}
	if !res.Found {
		return 0, 0, ErrUnknownRef
	}
	return res.X, res.Y, nil
}

// ScrollContainer scrolls a specific scrollable container ref (or window if
// ref is empty) by (deltaX, deltaY).
func (p *Page) ScrollContainer(ctx context.Context, ref string, deltaX, deltaY float64) error {
	return p.ScrollContainerWith(ctx, ref, deltaX, deltaY, nil)
}

// ScrollContainerWith is ScrollContainer with optional per-call human
// overrides. In human mode it dispatches an inertial wheel burst over the
// container center instead of an instant scrollBy call.
func (p *Page) ScrollContainerWith(ctx context.Context, ref string, deltaX, deltaY float64, human *HumanOptions) error {
	resolved, err := p.b.resolveHuman(human)
	if err != nil {
		return err
	}
	if resolved.enabled {
		cx, cy := 0.0, 0.0
		if ref != "" {
			cx, cy, err = p.refCenterForWheel(ctx, ref)
			if err != nil {
				return err
			}
		} else {
			cx, cy, err = p.viewportCenter(ctx)
			if err != nil {
				return err
			}
		}
		return p.WheelWith(ctx, cx, cy, deltaX, deltaY, human)
	}
	v, err := p.evalInternal(ctx, `(ref, dx, dy) => {
		if (!ref) { window.scrollBy(dx, dy); return true; }
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return false;
		el.scrollBy(dx, dy);
		return true;
	}`, ref, deltaX, deltaY)
	if err != nil {
		return err
	}
	var ok bool
	if err := v.Unmarshal(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrUnknownRef
	}
	p.invalidateCache()
	return nil
}

// MouseAction is one raw mouse event at viewport coordinates.
type MouseAction struct {
	// Action is "move", "click", "down" or "up".
	Action     string
	X, Y       float64
	Button     string
	ClickCount int
	Modifiers  []string
	// Human overrides human-input settings for action="move" (and the glide
	// used by human-aware tools).
	Human *HumanOptions
}

// Mouse dispatches a raw mouse event.
func (p *Page) Mouse(ctx context.Context, m MouseAction) error {
	button := m.Button
	if button == "" {
		button = "left"
	}
	mods := modifiersMask(m.Modifiers)
	count := m.ClickCount
	if count <= 0 {
		count = 1
	}
	base := func(typ string) map[string]any {
		params := map[string]any{"type": typ, "x": m.X, "y": m.Y}
		if mods != 0 {
			params["modifiers"] = mods
		}
		return params
	}
	call := func(params map[string]any) error {
		return p.b.conn.Call(ctx, p.SessionID, "Input.dispatchMouseEvent", params, nil)
	}
	if m.Action == "click" {
		human, err := p.b.resolveHuman(m.Human)
		if err != nil {
			return err
		}
		if human.enabled {
			if err := p.moveToResolved(ctx, m.X, m.Y, human, 0, 0); err != nil {
				return err
			}
			if human.preClickDwellMs > 0 {
				if err := Sleep(ctx, time.Duration(human.preClickDwellMs*float64(time.Millisecond))); err != nil {
					return err
				}
			}
			down := base("mousePressed")
			down["button"] = button
			down["clickCount"] = count
			down["buttons"] = buttonsMask(button)
			if err := call(down); err != nil {
				return err
			}
			if human.holdMs > 0 {
				if err := Sleep(ctx, time.Duration(human.holdMs*float64(time.Millisecond))); err != nil {
					return err
				}
			}
			up := base("mouseReleased")
			up["button"] = button
			up["clickCount"] = count
			up["buttons"] = 0
			if err := call(up); err != nil {
				return err
			}
			p.invalidateCache()
			return nil
		}
	}
	switch m.Action {
	case "move":
		return p.MouseMoveWith(ctx, m.X, m.Y, m.Human)
	case "down", "up", "click":
	case "":
		return fmt.Errorf("mouse: action is required")
	default:
		return fmt.Errorf("unknown mouse action %q", m.Action)
	}
	if m.Action == "click" || m.Action == "down" {
		down := base("mousePressed")
		down["button"] = button
		down["clickCount"] = count
		down["buttons"] = buttonsMask(button)
		if err := call(down); err != nil {
			return err
		}
	}
	if m.Action == "click" || m.Action == "up" {
		up := base("mouseReleased")
		up["button"] = button
		up["clickCount"] = count
		up["buttons"] = 0
		if err := call(up); err != nil {
			return err
		}
	}
	p.invalidateCache()
	return nil
}

// MouseMove moves the mouse to viewport coordinates using the browser-level
// human-input configuration.
func (p *Page) MouseMove(ctx context.Context, x, y float64) error {
	return p.MouseMoveWith(ctx, x, y, nil)
}

// MouseMoveWith moves the mouse to viewport coordinates with optional
// per-call human overrides. Default mode dispatches a single mouseMoved event;
// human mode glides along a curved Bezier path.
func (p *Page) MouseMoveWith(ctx context.Context, x, y float64, human *HumanOptions) error {
	resolved, err := p.b.resolveHuman(human)
	if err != nil {
		return err
	}
	if err := p.moveToResolved(ctx, x, y, resolved, 0, 0); err != nil {
		return err
	}
	p.invalidateCache()
	return nil
}

// MouseClick clicks at viewport coordinates.
func (p *Page) MouseClick(ctx context.Context, x, y float64) error {
	return p.Mouse(ctx, MouseAction{Action: "click", X: x, Y: y})
}

// DragItem is one MIME-typed entry carried by Drop.
type DragItem struct {
	MimeType string
	Data     string
}

// DropData is what Drop carries: files and/or MIME-typed items.
type DropData struct {
	Files []string
	Items []DragItem
}

// Drop dispatches an HTML5 file/MIME drop on ref.
func (p *Page) Drop(ctx context.Context, ref string, data DropData) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if len(data.Files) > 0 {
		resolved, err := ResolveUploadFiles(p.b.uploadRoots, data.Files)
		if err != nil {
			return err
		}
		data.Files = resolved
	}
	x, y, err := p.actionCenter(ctx, ref, 0)
	if err != nil {
		return err
	}
	items := make([]map[string]string, 0, len(data.Items))
	for _, it := range data.Items {
		items = append(items, map[string]string{"mimeType": it.MimeType, "data": it.Data})
	}
	files := data.Files
	if files == nil {
		files = []string{}
	}
	payload := map[string]any{
		"items":              items,
		"files":              files,
		"dragOperationsMask": 1,
	}
	for _, typ := range []string{"dragEnter", "dragOver", "drop"} {
		if err := p.b.conn.Call(ctx, p.SessionID, "Input.dispatchDragEvent", map[string]any{
			"type": typ, "x": x, "y": y, "data": payload,
		}, nil); err != nil {
			return err
		}
	}
	p.invalidateCache()
	return nil
}
