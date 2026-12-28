package kite

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"time"
)

// Default bounds for a human reading pause when neither min_ms nor max_ms is
// supplied.
const (
	DefaultHumanPauseMinMs = 250.0
	DefaultHumanPauseMaxMs = 800.0
)

// HumanPauseOptions configures Page.HumanPause / Page.ReadDwell.
type HumanPauseOptions struct {
	// MinMs and MaxMs bound the jittered pause duration in milliseconds.
	MinMs float64 `json:"min_ms,omitempty"`
	MaxMs float64 `json:"max_ms,omitempty"`
	// Drift emits small bounded mousemove micro-drifts during the pause.
	Drift bool `json:"drift,omitempty"`
}

// HumanPauseResult reports the chosen pause duration and emitted drift events.
type HumanPauseResult struct {
	DurationMs  float64 `json:"duration_ms"`
	DriftEvents int     `json:"drift_events,omitempty"`
}

// NormalizeHumanPauseOptions validates bounds and applies defaults.
func NormalizeHumanPauseOptions(opts HumanPauseOptions) (HumanPauseOptions, error) {
	if opts.MinMs < 0 || opts.MaxMs < 0 {
		return opts, &KiteError{
			Code:    ErrCodeInvalidArg,
			Message: fmt.Sprintf("human_pause: min_ms (%v) and max_ms (%v) must be >= 0", opts.MinMs, opts.MaxMs),
		}
	}
	if opts.MinMs == 0 && opts.MaxMs == 0 {
		opts.MinMs = DefaultHumanPauseMinMs
		opts.MaxMs = DefaultHumanPauseMaxMs
	} else if opts.MaxMs == 0 {
		opts.MaxMs = opts.MinMs
	}
	if opts.MaxMs < opts.MinMs {
		return opts, &KiteError{
			Code:    ErrCodeInvalidArg,
			Message: fmt.Sprintf("human_pause: max_ms (%v) must be >= min_ms (%v)", opts.MaxMs, opts.MinMs),
		}
	}
	return opts, nil
}

// HumanPause pauses for a jittered duration in [MinMs, MaxMs], optionally
// dispatching small bounded pointer micro-drift movement events within the
// viewport. It respects ctx cancellation (including MCP session timeouts).
func (p *Page) HumanPause(ctx context.Context, opts HumanPauseOptions) (HumanPauseResult, error) {
	var res HumanPauseResult
	opts, err := NormalizeHumanPauseOptions(opts)
	if err != nil {
		return res, err
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	durationMs := opts.MinMs
	if opts.MaxMs > opts.MinMs {
		durationMs += rand.Float64() * (opts.MaxMs - opts.MinMs)
	}
	res.DurationMs = durationMs
	start := time.Now()
	if !opts.Drift {
		if err := sleepUntilMs(ctx, start, durationMs); err != nil {
			return res, err
		}
		return res, nil
	}

	vw, vh := p.viewportSize(ctx)
	p.mu.Lock()
	baseX, baseY, init := p.mouseX, p.mouseY, p.mouseInit
	p.mu.Unlock()
	if !init {
		if vw > 0 && vh > 0 {
			baseX, baseY = vw/2, vh/2
		} else {
			baseX, baseY = 640, 360
		}
	}
	const margin = 10.0
	if vw > 2*margin {
		baseX = math.Min(math.Max(baseX, margin), vw-margin)
	} else if vw > 2 {
		baseX = vw / 2
	}
	if vh > 2*margin {
		baseY = math.Min(math.Max(baseY, margin), vh-margin)
	} else if vh > 2 {
		baseY = vh / 2
	}

	events := int(math.Round(durationMs / 120))
	if events < 3 {
		events = 3
	}
	if events > 8 {
		events = 8
	}
	var lastX, lastY float64
	emitted := 0
	for i := 0; i < events; i++ {
		atMs := durationMs * float64(i+1) / float64(events+1)
		if err := sleepUntilMs(ctx, start, atMs); err != nil {
			return res, err
		}
		if err := ctx.Err(); err != nil {
			return res, err
		}
		dx := (rand.Float64() - 0.5) * 16.0
		dy := (rand.Float64() - 0.5) * 12.0
		if math.Hypot(dx, dy) < 0.5 {
			dx += 1
			dy += 0.5
		}
		x, y := baseX+dx, baseY+dy
		if vw > 2 {
			x = math.Min(math.Max(x, 1), vw-1)
		}
		if vh > 2 {
			y = math.Min(math.Max(y, 1), vh-1)
		}
		if err := p.b.conn.Call(ctx, p.SessionID, "Input.dispatchMouseEvent", map[string]any{
			"type": "mouseMoved",
			"x":    x,
			"y":    y,
		}, nil); err != nil {
			return res, err
		}
		emitted++
		lastX, lastY = x, y
	}
	if emitted > 0 {
		p.mu.Lock()
		p.mouseX, p.mouseY, p.mouseInit = lastX, lastY, true
		p.mu.Unlock()
	}
	res.DriftEvents = emitted
	if err := sleepUntilMs(ctx, start, durationMs); err != nil {
		return res, err
	}
	return res, nil
}

// ReadDwell is an alias for HumanPause (idle reading dwell with optional drift).
func (p *Page) ReadDwell(ctx context.Context, opts HumanPauseOptions) (HumanPauseResult, error) {
	return p.HumanPause(ctx, opts)
}

func sleepUntilMs(ctx context.Context, start time.Time, targetMs float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	wait := time.Duration(targetMs*float64(time.Millisecond)) - time.Since(start)
	if wait <= 0 {
		return nil
	}
	return Sleep(ctx, wait)
}
