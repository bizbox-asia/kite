package kite

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

var (
	ErrElementDisabled        = errors.New("element disabled")
	ErrElementHidden          = errors.New("element hidden")
	ErrElementObscured        = errors.New("element obscured")
	ErrElementOutsideViewport = errors.New("element outside viewport")
	ErrElementInert           = errors.New("element inert")
	ErrElementReadOnly        = errors.New("element readonly")
	ErrElementPointerEvents   = errors.New("element pointer-events none")
)

func actionabilityError(ref, reason string, timeout time.Duration) error {
	switch {
	case reason == "missing":
		return fmt.Errorf("%w: %s is missing after %s", ErrUnknownRef, ref, timeout)
	case reason == "disabled" || reason == "aria-disabled":
		return fmt.Errorf("%w: %s is %s after %s", ErrElementDisabled, ref, reason, timeout)
	case reason == "readonly":
		return fmt.Errorf("%w: %s is readonly after %s", ErrElementReadOnly, ref, timeout)
	case reason == "hidden" || reason == "zero-size":
		return fmt.Errorf("%w: %s is %s after %s", ErrElementHidden, ref, reason, timeout)
	case reason == "inert":
		return fmt.Errorf("%w: %s is inert after %s", ErrElementInert, ref, timeout)
	case strings.HasPrefix(reason, "pointer-events"):
		return fmt.Errorf("%w: %s has pointer-events:none after %s", ErrElementPointerEvents, ref, timeout)
	case reason == "outside-viewport":
		return fmt.Errorf("%w: %s is outside-viewport after %s", ErrElementOutsideViewport, ref, timeout)
	case strings.HasPrefix(reason, "obscured"):
		return fmt.Errorf("%w: %s is %s after %s", ErrElementObscured, ref, reason, timeout)
	default:
		return fmt.Errorf("%w: %s is %s after %s", ErrElementHidden, ref, reason, timeout)
	}
}

func isTransientCDPError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "Execution context was destroyed") || strings.Contains(s, "Cannot find context with specified id")
}

// actionCenter returns the viewport center of ref, waiting until the element
// is actionable: present, visible, enabled and non-empty.
func (p *Page) actionCenter(ctx context.Context, ref string, timeout time.Duration) (float64, float64, error) {
	return p.actionCenterForce(ctx, ref, timeout, false)
}

func (p *Page) actionCenterForce(ctx context.Context, ref string, timeout time.Duration, force bool) (float64, float64, error) {
	box, err := p.actionTargetForce(ctx, ref, timeout, force)
	if err != nil {
		return 0, 0, err
	}
	return box.X, box.Y, nil
}

// actionBox is the resolved pointer target: the actionable center plus the
// element's bounding-box size, used for Fitts's law glide timing.
type actionBox struct {
	X, Y, W, H float64
}

func (p *Page) actionTarget(ctx context.Context, ref string, timeout time.Duration) (actionBox, error) {
	return p.actionTargetForce(ctx, ref, timeout, false)
}

func (p *Page) actionTargetForce(ctx context.Context, ref string, timeout time.Duration, force bool) (actionBox, error) {
	if err := p.checkRefGen(ref); err != nil {
		return actionBox{}, err
	}
	if timeout <= 0 {
		timeout = DefaultActionTimeout
	}
	deadline := time.Now().Add(timeout)
	havePrev := false
	var prevX, prevY float64
	for {
		box, reason, err := p.elementActionBox(ctx, ref, force)
		if err != nil {
			if isTransientCDPError(err) && !time.Now().After(deadline) {
				select {
				case <-ctx.Done():
					return actionBox{}, ctx.Err()
				case <-time.After(50 * time.Millisecond):
				}
				continue
			}
			return actionBox{}, err
		}
		if reason == "" {
			if havePrev && math.Abs(box.X-prevX) <= 2 && math.Abs(box.Y-prevY) <= 2 {
				return box, nil
			}
			prevX, prevY, havePrev = box.X, box.Y, true
			if time.Now().After(deadline) {
				return box, nil
			}
			select {
			case <-ctx.Done():
				return actionBox{}, ctx.Err()
			case <-time.After(25 * time.Millisecond):
			}
			continue
		}
		havePrev = false
		if reason == "missing" {
			return actionBox{}, actionabilityError(ref, reason, timeout)
		}
		if time.Now().After(deadline) {
			return actionBox{}, actionabilityError(ref, reason, timeout)
		}
		select {
		case <-ctx.Done():
			return actionBox{}, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// actionFocus focuses ref (and selects its content), waiting until it is
// actionable.
func (p *Page) actionFocus(ctx context.Context, ref string, selectAll bool, timeout time.Duration) error {
	if err := p.checkRefGen(ref); err != nil {
		return err
	}
	if timeout <= 0 {
		timeout = DefaultActionTimeout
	}
	deadline := time.Now().Add(timeout)
	for {
		reason, err := p.focusRef(ctx, ref, selectAll)
		if err != nil {
			if isTransientCDPError(err) && !time.Now().After(deadline) {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(50 * time.Millisecond):
				}
				continue
			}
			return err
		}
		if reason == "" {
			return nil
		}
		if reason == "missing" {
			return actionabilityError(ref, reason, timeout)
		}
		if time.Now().After(deadline) {
			return actionabilityError(ref, reason, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// waitRef polls until ref exists and is actionable without performing an
// action (used by Select, whose checks live in its own script).
func (p *Page) waitRef(ctx context.Context, ref string, timeout time.Duration) error {
	if err := p.checkRefGen(ref); err != nil {
		return err
	}
	if timeout <= 0 {
		timeout = DefaultActionTimeout
	}
	deadline := time.Now().Add(timeout)
	script := `ref => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el || !el.isConnected) return 'missing';
		if (el.disabled) return 'disabled';
		if (el.getAttribute && el.getAttribute('aria-disabled') === 'true') return 'aria-disabled';
		if (el.closest && el.closest('[inert]') !== null) return 'inert';
		if (el.checkVisibility && !el.checkVisibility({ checkOpacity: false, checkVisibilityCSS: true })) return 'hidden';
		return '';
	}`
	for {
		v, err := p.evalForRef(ctx, ref, script, ref)
		if err != nil {
			return err
		}
		reason := v.String()
		if reason == "" {
			return nil
		}
		if reason == "missing" {
			return actionabilityError(ref, reason, timeout)
		}
		if time.Now().After(deadline) {
			return actionabilityError(ref, reason, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func firstTimeout(timeouts []time.Duration) time.Duration {
	if len(timeouts) > 0 {
		return timeouts[0]
	}
	return 0
}

// elementCenter resolves ref's center in top-level viewport coordinates,
// accumulating iframe offsets, and reports why it is not actionable instead.
func (p *Page) elementCenter(ctx context.Context, ref string, force bool) (float64, float64, string, error) {
	box, reason, err := p.elementActionBox(ctx, ref, force)
	return box.X, box.Y, reason, err
}

// elementActionBox is elementCenter plus the element's bounding-box size.
func (p *Page) elementActionBox(ctx context.Context, ref string, force bool) (actionBox, string, error) {
	v, err := p.evalForRef(ctx, ref, `(ref, force) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el || !el.isConnected) return { reason: 'missing' };
		if (el.disabled) return { reason: 'disabled' };
		if (el.getAttribute && el.getAttribute('aria-disabled') === 'true') return { reason: 'aria-disabled' };
		if (el.checkVisibility && !el.checkVisibility({ checkOpacity: false, checkVisibilityCSS: true })) return { reason: 'hidden' };
		const cs = getComputedStyle(el);
		if (cs.pointerEvents === 'none') return { reason: 'pointer-events:none' };
		if (el.closest && el.closest('[inert]')) return { reason: 'inert' };
		if (el.closest && el.closest('[aria-hidden="true"]')) return { reason: 'aria-hidden' };
		let r = el.getBoundingClientRect();
		if (r.width === 0 && r.height === 0) return { reason: 'zero-size' };
		const vw = window.innerWidth || document.documentElement.clientWidth || 0;
		const vh = window.innerHeight || document.documentElement.clientHeight || 0;
		if (r.top < 0 || r.left < 0 || r.bottom > vh || r.right > vw) {
			el.scrollIntoView({ behavior: 'instant', block: 'center', inline: 'center' });
			r = el.getBoundingClientRect();
		}
		let x = r.left + r.width / 2;
		let y = r.top + r.height / 2;
		let win = el.ownerDocument && el.ownerDocument.defaultView;
		while (win && win !== window) {
			const fe = win.frameElement;
			if (!fe) break;
			const fr = fe.getBoundingClientRect();
			x += fr.left + fe.clientLeft;
			y += fr.top + fe.clientTop;
			win = win.parent;
		}
		if (x < 0 || y < 0 || x >= window.innerWidth || y >= window.innerHeight) {
			return { reason: 'outside-viewport' };
		}
		if (!force) {
			const describe = (node) => {
				if (!node) return 'unknown';
				const tag = (node.tagName || 'element').toLowerCase();
				const id = node.id ? '#' + node.id : '';
				let cls = '';
				if (typeof node.className === 'string' && node.className.trim()) {
					cls = '.' + node.className.trim().split(/\s+/).join('.');
				}
				return tag + id + cls;
			};
			const deepElementFromPoint = (rootDoc, x0, y0) => {
				let cur = rootDoc.elementFromPoint
					? rootDoc.elementFromPoint(x0, y0)
					: (rootDoc.elementsFromPoint ? rootDoc.elementsFromPoint(x0, y0)[0] : null);
				while (cur && cur.shadowRoot && cur.shadowRoot.elementFromPoint) {
					const inner = cur.shadowRoot.elementFromPoint(x0, y0);
					if (!inner || inner === cur) break;
					cur = inner;
				}
				return cur;
			};
			let doc = el.ownerDocument || document;
			let view = doc.defaultView || window;
			let px = r.left + r.width / 2;
			let py = r.top + r.height / 2;
			let expected = el;
			while (true) {
				const top = deepElementFromPoint(doc, px, py);
				if (!top) return { reason: 'obscured by unknown' };
				const ok = top === expected ||
					(expected.contains && expected.contains(top)) ||
					(top.contains && top.contains(expected)) ||
					(top.control && top.control === expected) ||
					(top.getRootNode && top.getRootNode().host === expected);
				if (!ok) return { reason: 'obscured by ' + describe(top) };
				if (view === window) break;
				const fe = view.frameElement;
				if (!fe) break;
				const fr = fe.getBoundingClientRect();
				px += fr.left + fe.clientLeft;
				py += fr.top + fe.clientTop;
				view = view.parent;
				doc = view.document;
				expected = fe;
			}
		}
		return { x, y, w: r.width, h: r.height };
	}`, ref, force)
	if err != nil {
		return actionBox{}, "", err
	}
	var box struct {
		X      float64 `json:"x"`
		Y      float64 `json:"y"`
		W      float64 `json:"w"`
		H      float64 `json:"h"`
		Reason string  `json:"reason"`
	}
	if err := v.Unmarshal(&box); err != nil {
		return actionBox{}, "", err
	}
	res := actionBox{X: box.X, Y: box.Y, W: box.W, H: box.H}
	if frame := p.refFrame(ref); frame != "" {
		if box.Reason != "" {
			return actionBox{}, box.Reason, nil
		}
		off, oerr := p.frameOffset(ctx, frame, false)
		if oerr != nil {
			return actionBox{}, "", oerr
		}
		res.X += off.X
		res.Y += off.Y
		if !force {
			reason, cerr := p.checkFramePoint(ctx, frame, res.X, res.Y)
			if cerr != nil {
				return actionBox{}, "", cerr
			}
			if reason != "" {
				return actionBox{}, reason, nil
			}
		}
	}
	return res, box.Reason, nil
}
