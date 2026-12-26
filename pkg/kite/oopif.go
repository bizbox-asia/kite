package kite

import (
	"context"
	"fmt"
)

// oopifFrame returns frame when it is backed by its own child CDP session
// (a true out-of-process iframe), or "" for the main frame, same-origin
// frames, and same-process cross-origin frames.
func (p *Page) oopifFrame(ctx context.Context, frame string) (string, error) {
	if frame == "" || frame == "main" {
		return "", nil
	}
	targetSession, _, _, err := p.resolveFrameTarget(ctx, frame)
	if err != nil {
		return "", err
	}
	if targetSession != p.SessionID {
		return frame, nil
	}
	return "", nil
}

// refFrame returns the frame ref ("f1", ...) that owns ref, or "" when ref
// lives in the page's main world.
func (p *Page) refFrame(ref string) string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.refFrames == nil {
		return ""
	}
	return p.refFrames[ref]
}

// registerRefFrames records the frame that owns each node ref. An empty or
// "main" frame means the page's main world.
func (p *Page) registerRefFrames(nodes []Node, frame string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if frame == "" || frame == "main" {
		if p.refFrames == nil {
			return
		}
		for _, n := range nodes {
			if n.Ref != "" {
				delete(p.refFrames, n.Ref)
			}
		}
		return
	}
	if p.refFrames == nil {
		p.refFrames = map[string]string{}
	}
	for _, n := range nodes {
		if n.Ref != "" {
			p.refFrames[n.Ref] = frame
		}
	}
}

// maxRefNumber returns the largest numeric "eN" ref known across the page cache
// and frame maps so refs allocated in a frame world never collide with refs
// allocated in the main world.
func (p *Page) maxRefNumber() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	max := 0
	consider := func(k string) {
		if len(k) > 1 && k[0] == 'e' {
			if n := refNum(k); n > max {
				max = n
			}
		}
	}
	for k := range p.refGen {
		consider(k)
	}
	for k := range p.refFrames {
		consider(k)
	}
	for k := range p.cache {
		consider(k)
	}
	return max
}

// refEvalTarget returns the CDP session and execution context that holds ref:
// the frame's own world for refs created by a frame-scoped Snapshot/Read, or
// the page's main isolated world otherwise.
func (p *Page) refEvalTarget(ctx context.Context, ref string) (string, int, error) {
	if frame := p.refFrame(ref); frame != "" {
		return p.resolveFrameSessionAndWorld(ctx, frame)
	}
	worldID, err := p.ensureIsolatedWorld(ctx)
	if err != nil {
		return "", 0, err
	}
	return p.SessionID, worldID, nil
}

// evalInFrameWorld runs script in frameWorld's execution world when set, or
// the page's main isolated world otherwise.
func (p *Page) evalInFrameWorld(ctx context.Context, frameWorld, script string, args ...any) (Value, error) {
	if frameWorld != "" {
		return p.evalReadOnlyInFrame(ctx, frameWorld, script, args...)
	}
	return p.evalInternal(ctx, script, args...)
}

// evalForRef runs script in the world that holds ref.
func (p *Page) evalForRef(ctx context.Context, ref, script string, args ...any) (Value, error) {
	if frame := p.refFrame(ref); frame != "" {
		return p.evalReadOnlyInFrame(ctx, frame, script, args...)
	}
	return p.evalInternal(ctx, script, args...)
}

type frameOffset struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

const frameOffsetScript = `(frame, includeScroll) => {
  const fe = window.__kite_frames && window.__kite_frames[frame];
  if (!fe) return null;
  let x = 0, y = 0;
  let cur = fe;
  while (cur) {
    const r = cur.getBoundingClientRect();
    x += r.left + (cur.clientLeft || 0);
    y += r.top + (cur.clientTop || 0);
    const win = cur.ownerDocument && cur.ownerDocument.defaultView;
    if (!win || win === window) break;
    const pfe = win.frameElement;
    if (!pfe) break;
    cur = pfe;
  }
  if (includeScroll) {
    x += window.scrollX || 0;
    y += window.scrollY || 0;
  }
  return { x, y };
}`

const framePointCheckScript = `(frame, x, y) => {
  const fe = window.__kite_frames && window.__kite_frames[frame];
  if (!fe) return 'missing frame';
  let top = document.elementFromPoint ? document.elementFromPoint(x, y) : null;
  while (top && top.shadowRoot && top.shadowRoot.elementFromPoint) {
    const inner = top.shadowRoot.elementFromPoint(x, y);
    if (!inner || inner === top) break;
    top = inner;
  }
  if (!top) return 'obscured by unknown';
  let anchor = fe;
  while (anchor && anchor.ownerDocument && anchor.ownerDocument.defaultView && anchor.ownerDocument.defaultView !== window) {
    const pfe = anchor.ownerDocument.defaultView.frameElement;
    if (!pfe) break;
    anchor = pfe;
  }
  const ok = top === anchor ||
    (anchor.contains && anchor.contains(top)) ||
    (top.contains && top.contains(anchor));
  if (!ok) {
    const tag = (top.tagName || 'element').toLowerCase();
    const id = top.id ? '#' + top.id : '';
    return 'obscured by ' + tag + id;
  }
  return '';
}`

// frameOffset returns the position of frame's content area in the top-level
// page. When includeScroll is true the main page scroll offset is included so
// the result is in page coordinates (for screenshot clips); otherwise it is in
// viewport coordinates (for input dispatch).
func (p *Page) frameOffset(ctx context.Context, frame string, includeScroll bool) (frameOffset, error) {
	if frame == "" || frame == "main" {
		return frameOffset{}, nil
	}
	for attempt := 0; attempt < 2; attempt++ {
		v, err := p.evalInternal(ctx, frameOffsetScript, frame, includeScroll)
		if err != nil {
			return frameOffset{}, err
		}
		var off *frameOffset
		if err := v.Unmarshal(&off); err != nil {
			return frameOffset{}, err
		}
		if off != nil {
			return *off, nil
		}
		if attempt == 0 {
			if _, ferr := p.Frames(ctx); ferr != nil {
				return frameOffset{}, ferr
			}
		}
	}
	return frameOffset{}, fmt.Errorf("frame %q not found", frame)
}

// checkFramePoint verifies that the top-level point (x, y) actually hits the
// frame element (and not an overlay above it). It returns "" when the point is
// over the frame, or an actionability reason otherwise.
func (p *Page) checkFramePoint(ctx context.Context, frame string, x, y float64) (string, error) {
	for attempt := 0; attempt < 2; attempt++ {
		v, err := p.evalInternal(ctx, framePointCheckScript, frame, x, y)
		if err != nil {
			return "", err
		}
		reason := v.String()
		if reason != "missing frame" {
			return reason, nil
		}
		if attempt == 0 {
			if _, ferr := p.Frames(ctx); ferr != nil {
				return "", ferr
			}
		}
	}
	return "missing frame", nil
}
