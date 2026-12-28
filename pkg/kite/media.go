package kite

import (
	"context"
	"encoding/base64"
	"fmt"
)

const defaultMaxScreenshotDim = 16384

// ScreenshotOptions controls CaptureScreenshot.
type ScreenshotOptions struct {
	// FullPage captures the whole scrollable page instead of the viewport.
	FullPage bool
	// Ref captures only that element (from the latest snapshot).
	Ref string
	// Selector captures only the element matching this CSS selector.
	Selector string
	// Format is "png" (default), "jpeg" or "webp".
	Format string
	// Quality (0-100) applies to jpeg/webp only.
	Quality int
	// MaxDimension caps FullPage width/height in CSS pixels (default 16384).
	MaxDimension int
}

// Screenshot captures the viewport (or the whole page) as PNG bytes.
func (p *Page) Screenshot(ctx context.Context, fullPage bool) ([]byte, error) {
	return p.CaptureScreenshot(ctx, ScreenshotOptions{FullPage: fullPage})
}

// CaptureScreenshot captures the page with options. Full-page and element
// captures use a page-coordinate clip, so they are not limited to the viewport.
func (p *Page) CaptureScreenshot(ctx context.Context, opts ScreenshotOptions) ([]byte, error) {
	format := opts.Format
	if format == "" {
		format = "png"
	}
	switch format {
	case "png", "jpeg", "webp":
	default:
		return nil, fmt.Errorf("screenshot: unsupported format %q (want png, jpeg, or webp)", format)
	}
	params := map[string]any{"format": format, "fromSurface": true}
	if opts.Quality > 0 && format != "png" {
		q := opts.Quality
		if q > 100 {
			q = 100
		}
		params["quality"] = q
	}
	switch {
	case opts.Ref != "" || opts.Selector != "":
		ref := opts.Ref
		if ref == "" {
			var err error
			ref, err = p.ResolveTargetRef(ctx, "", opts.Selector, "")
			if err != nil {
				return nil, fmt.Errorf("screenshot selector %q: %w", opts.Selector, err)
			}
		}
		if err := p.checkRefGen(ref); err != nil {
			return nil, err
		}
		box, err := p.elementBox(ctx, ref)
		if err != nil {
			return nil, err
		}
		params["clip"] = map[string]any{"x": box.X, "y": box.Y, "width": box.W, "height": box.H, "scale": 1}
		params["captureBeyondViewport"] = true
	case opts.FullPage:
		var metrics struct {
			CSSContentSize struct {
				Width  float64 `json:"width"`
				Height float64 `json:"height"`
			} `json:"cssContentSize"`
		}
		if err := p.b.conn.Call(ctx, p.SessionID, "Page.getLayoutMetrics", nil, &metrics); err != nil {
			return nil, err
		}
		maxDim := opts.MaxDimension
		if maxDim <= 0 {
			maxDim = defaultMaxScreenshotDim
		}
		w, h := metrics.CSSContentSize.Width, metrics.CSSContentSize.Height
		if w > float64(maxDim) {
			w = float64(maxDim)
		}
		if h > float64(maxDim) {
			h = float64(maxDim)
		}
		params["clip"] = map[string]any{
			"x": 0, "y": 0,
			"width":  w,
			"height": h,
			"scale":  1,
		}
		params["captureBeyondViewport"] = true
	}
	var res struct {
		Data string `json:"data"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Page.captureScreenshot", params, &res); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(res.Data)
}

type elementBox struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// elementBox resolves ref's box in main-frame page coordinates, walking up
// parent same-origin iframes when the element lives inside a frame.
func (p *Page) elementBox(ctx context.Context, ref string) (elementBox, error) {
	v, err := p.evalForRef(ctx, ref, `ref => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return null;
		el.scrollIntoView({ block: 'center', inline: 'center' });
		const r = el.getBoundingClientRect();
		if (r.width === 0 && r.height === 0) return null;
		let ox = 0, oy = 0;
		let win = el.ownerDocument && el.ownerDocument.defaultView;
		while (win && win !== window && win.frameElement) {
			const fe = win.frameElement;
			const fr = fe.getBoundingClientRect();
			ox += fr.left + (fe.clientLeft || 0);
			oy += fr.top + (fe.clientTop || 0);
			win = fe.ownerDocument && fe.ownerDocument.defaultView;
		}
		return { x: r.left + ox + window.scrollX, y: r.top + oy + window.scrollY, w: r.width, h: r.height };
	}`, ref)
	if err != nil {
		return elementBox{}, err
	}
	var box *elementBox
	if err := v.Unmarshal(&box); err != nil {
		return elementBox{}, err
	}
	if box == nil {
		return elementBox{}, ErrUnknownRef
	}
	if frame := p.refFrame(ref); frame != "" {
		off, oerr := p.frameOffset(ctx, frame, true)
		if oerr != nil {
			return elementBox{}, oerr
		}
		box.X += off.X
		box.Y += off.Y
	}
	return *box, nil
}

// PDF prints the page to PDF bytes.
func (p *Page) PDF(ctx context.Context) ([]byte, error) {
	var res struct {
		Data string `json:"data"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Page.printToPDF", map[string]any{"printBackground": true}, &res); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(res.Data)
}
