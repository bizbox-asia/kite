package kite

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"time"
)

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
