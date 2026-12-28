package kite

import (
	"context"
	"encoding/json"
	"math"
	"sort"
)

// BehaviorProbeOptions tunes Page.BehaviorProbe.
type BehaviorProbeOptions struct {
	// Reset clears the recorded event log after reading it.
	Reset bool
}

// BehaviorReport summarizes recent input-event trust, pointer kinematics, and
// event timing entropy, plus synthetic-automation warnings.
type BehaviorReport struct {
	TotalEvents       int      `json:"total_events"`
	TrustedEvents     int      `json:"trusted_events"`
	UntrustedEvents   int      `json:"untrusted_events"`
	AllTrusted        bool     `json:"all_trusted"`
	IsTrusted         bool     `json:"is_trusted"`
	MouseMoves        int      `json:"mouse_moves"`
	MousePresses      int      `json:"mouse_presses"`
	MouseReleases     int      `json:"mouse_releases"`
	Clicks            int      `json:"clicks"`
	KeyEvents         int      `json:"key_events"`
	MovementXVariance float64  `json:"movement_x_variance"`
	MovementYVariance float64  `json:"movement_y_variance"`
	MovementVariance  float64  `json:"movement_variance"`
	MeanSpeed         float64  `json:"mean_speed_px_per_ms"`
	SpeedVariance     float64  `json:"speed_variance"`
	VelocityVariance  float64  `json:"velocity_variance"`
	PathCurvature     float64  `json:"path_curvature"`
	CurvatureVariance float64  `json:"curvature_variance"`
	TimingEntropy     float64  `json:"timing_entropy_bits"`
	KeyTimingEntropy  float64  `json:"key_timing_entropy_bits"`
	Synthetic         bool     `json:"synthetic"`
	Warnings          []string `json:"warnings"`
}

type behaviorMouseEvent struct {
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	MX      float64 `json:"mx"`
	MY      float64 `json:"my"`
	T       float64 `json:"t"`
	Trusted bool    `json:"trusted"`
}

type behaviorKeyEvent struct {
	Key     string  `json:"key"`
	T       float64 `json:"t"`
	Trusted bool    `json:"trusted"`
}

type behaviorLog struct {
	Moves  []behaviorMouseEvent `json:"moves"`
	Downs  []behaviorMouseEvent `json:"downs"`
	Ups    []behaviorMouseEvent `json:"ups"`
	Clicks []behaviorMouseEvent `json:"clicks"`
	Keys   []behaviorKeyEvent   `json:"keys"`
}

const behaviorRecorderScript = `(function () {
  try {
    var installed = Symbol.for('kite.behavior.installed');
    if (window[installed]) return;
    try { Object.defineProperty(window, installed, { value: true, configurable: true, enumerable: false }); } catch (e) { window[installed] = true; }
    var logKey = Symbol.for('kite.behavior.log');
    var log = { moves: [], downs: [], ups: [], clicks: [], keys: [] };
    try { Object.defineProperty(window, logKey, { value: log, configurable: true, enumerable: false }); } catch (e) { window[logKey] = log; }
    function push(arr, item) {
      arr.push(item);
      if (arr.length > 500) arr.splice(0, arr.length - 500);
    }
    function recorder(kind) {
      return function (e) {
        var item = { t: performance.now(), trusted: !!(e && e.isTrusted) };
        if (kind === 'keys') {
          item.key = (e && e.key) || '';
        } else {
          item.x = (e && e.clientX) || 0;
          item.y = (e && e.clientY) || 0;
          item.mx = (e && e.movementX) || 0;
          item.my = (e && e.movementY) || 0;
        }
        push(log[kind], item);
      };
    }
    document.addEventListener('mousemove', recorder('moves'), true);
    document.addEventListener('mousedown', recorder('downs'), true);
    document.addEventListener('mouseup', recorder('ups'), true);
    document.addEventListener('click', recorder('clicks'), true);
    document.addEventListener('keydown', recorder('keys'), true);
  } catch (e) {}
})();`

const behaviorReadScript = `() => {
  const log = window[Symbol.for('kite.behavior.log')];
  return log ? JSON.stringify(log) : '';
}`

const behaviorResetScript = `() => {
  const log = window[Symbol.for('kite.behavior.log')];
  if (log) {
    for (const k of ['moves', 'downs', 'ups', 'clicks', 'keys']) {
      if (Array.isArray(log[k])) log[k].length = 0;
    }
  }
  return true;
}`

// BehaviorProbe inspects recent mouse/key event trust flags, pointer kinematic
// variance/curvature, and timing entropy, returning structured diagnostics and
// warnings when automation signals look synthetic.
func (p *Page) BehaviorProbe(ctx context.Context, opts ...BehaviorProbeOptions) (BehaviorReport, error) {
	var opt BehaviorProbeOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	log, err := p.readBehaviorLog(ctx)
	if err != nil {
		return BehaviorReport{}, err
	}
	if log == nil {
		if _, err := p.Eval(ctx, behaviorRecorderScript); err != nil {
			return BehaviorReport{}, err
		}
		if log, err = p.readBehaviorLog(ctx); err != nil {
			return BehaviorReport{}, err
		}
	}
	var report BehaviorReport
	if log != nil {
		report = analyzeBehaviorLog(*log)
	} else {
		report = analyzeBehaviorLog(behaviorLog{})
	}
	if opt.Reset {
		if _, err := p.Eval(ctx, behaviorResetScript); err != nil {
			return report, err
		}
	}
	return report, nil
}

func (p *Page) readBehaviorLog(ctx context.Context) (*behaviorLog, error) {
	v, err := p.Eval(ctx, behaviorReadScript)
	if err != nil {
		return nil, err
	}
	raw := v.String()
	if raw == "" {
		return nil, nil
	}
	var log behaviorLog
	if err := json.Unmarshal([]byte(raw), &log); err != nil {
		return nil, err
	}
	return &log, nil
}

func behaviorVariance(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	mean := sum / float64(len(vals))
	var sq float64
	for _, v := range vals {
		d := v - mean
		sq += d * d
	}
	return sq / float64(len(vals))
}

func behaviorEntropy(intervals []float64, binMs float64) float64 {
	if len(intervals) == 0 || binMs <= 0 {
		return 0
	}
	bins := map[int]int{}
	for _, dt := range intervals {
		if dt <= 0 {
			continue
		}
		bins[int(dt/binMs)]++
	}
	total := 0
	for _, n := range bins {
		total += n
	}
	if total == 0 {
		return 0
	}
	entropy := 0.0
	for _, n := range bins {
		p := float64(n) / float64(total)
		entropy -= p * math.Log2(p)
	}
	return entropy
}

func analyzeBehaviorLog(log behaviorLog) BehaviorReport {
	rep := BehaviorReport{
		MouseMoves:    len(log.Moves),
		MousePresses:  len(log.Downs),
		MouseReleases: len(log.Ups),
		Clicks:        len(log.Clicks),
		KeyEvents:     len(log.Keys),
		Warnings:      []string{},
	}

	type timedEvent struct {
		t       float64
		trusted bool
	}
	events := make([]timedEvent, 0, len(log.Moves)+len(log.Downs)+len(log.Ups)+len(log.Clicks)+len(log.Keys))
	addMouse := func(list []behaviorMouseEvent) {
		for _, e := range list {
			events = append(events, timedEvent{t: e.T, trusted: e.Trusted})
		}
	}
	addMouse(log.Moves)
	addMouse(log.Downs)
	addMouse(log.Ups)
	addMouse(log.Clicks)
	for _, k := range log.Keys {
		events = append(events, timedEvent{t: k.T, trusted: k.Trusted})
	}
	rep.TotalEvents = len(events)
	sort.Slice(events, func(i, j int) bool { return events[i].t < events[j].t })
	for _, e := range events {
		if e.trusted {
			rep.TrustedEvents++
		} else {
			rep.UntrustedEvents++
		}
	}
	rep.AllTrusted = rep.TotalEvents > 0 && rep.UntrustedEvents == 0
	rep.IsTrusted = rep.AllTrusted

	// Movement deltas: prefer DOM movementX/Y when populated, otherwise derive
	// deltas from recorded pointer positions.
	hasDOMDelta := false
	for _, m := range log.Moves {
		if m.MX != 0 || m.MY != 0 {
			hasDOMDelta = true
			break
		}
	}
	var xDeltas, yDeltas []float64
	if hasDOMDelta {
		for _, m := range log.Moves {
			xDeltas = append(xDeltas, m.MX)
			yDeltas = append(yDeltas, m.MY)
		}
	} else {
		for i := 1; i < len(log.Moves); i++ {
			xDeltas = append(xDeltas, log.Moves[i].X-log.Moves[i-1].X)
			yDeltas = append(yDeltas, log.Moves[i].Y-log.Moves[i-1].Y)
		}
	}
	rep.MovementXVariance = behaviorVariance(xDeltas)
	rep.MovementYVariance = behaviorVariance(yDeltas)
	rep.MovementVariance = math.Max(rep.MovementXVariance, rep.MovementYVariance)

	// Speed and curvature from the recorded mousemove path.
	var speeds []float64
	for i := 1; i < len(log.Moves); i++ {
		dt := log.Moves[i].T - log.Moves[i-1].T
		if dt <= 0 {
			continue
		}
		dx := log.Moves[i].X - log.Moves[i-1].X
		dy := log.Moves[i].Y - log.Moves[i-1].Y
		speeds = append(speeds, math.Hypot(dx, dy)/dt)
	}
	if len(speeds) > 0 {
		var sum float64
		for _, s := range speeds {
			sum += s
		}
		rep.MeanSpeed = sum / float64(len(speeds))
		rep.SpeedVariance = behaviorVariance(speeds)
	}
	rep.VelocityVariance = rep.SpeedVariance

	if len(log.Moves) >= 3 {
		x0, y0 := log.Moves[0].X, log.Moves[0].Y
		x1, y1 := log.Moves[len(log.Moves)-1].X, log.Moves[len(log.Moves)-1].Y
		dx, dy := x1-x0, y1-y0
		lineLen := math.Hypot(dx, dy)
		if lineLen > 0.001 {
			for _, m := range log.Moves {
				dev := math.Abs((m.X-x0)*dy-(m.Y-y0)*dx) / lineLen
				if dev > rep.PathCurvature {
					rep.PathCurvature = dev
				}
			}
		}
		var angles []float64
		for i := 2; i < len(log.Moves); i++ {
			ax := log.Moves[i-1].X - log.Moves[i-2].X
			ay := log.Moves[i-1].Y - log.Moves[i-2].Y
			bx := log.Moves[i].X - log.Moves[i-1].X
			by := log.Moves[i].Y - log.Moves[i-1].Y
			la, lb := math.Hypot(ax, ay), math.Hypot(bx, by)
			if la < 0.001 || lb < 0.001 {
				continue
			}
			dot := (ax*bx + ay*by) / (la * lb)
			cross := (ax*by - ay*bx) / (la * lb)
			angle := math.Atan2(math.Abs(cross), math.Max(-1, math.Min(1, dot))) * 180 / math.Pi
			angles = append(angles, angle)
		}
		rep.CurvatureVariance = behaviorVariance(angles)
	}

	// Timing distribution: entropy of inter-event intervals (binned at 10ms).
	var intervals []float64
	for i := 1; i < len(events); i++ {
		if dt := events[i].t - events[i-1].t; dt > 0 {
			intervals = append(intervals, dt)
		}
	}
	rep.TimingEntropy = behaviorEntropy(intervals, 10.0)

	var keyIntervals []float64
	for i := 1; i < len(log.Keys); i++ {
		if dt := log.Keys[i].T - log.Keys[i-1].T; dt > 0 {
			keyIntervals = append(keyIntervals, dt)
		}
	}
	rep.KeyTimingEntropy = behaviorEntropy(keyIntervals, 10.0)

	hasPointerAction := rep.MousePresses+rep.Clicks > 0
	if rep.UntrustedEvents > 0 {
		rep.Warnings = append(rep.Warnings, "untrusted_input_events")
	}
	if rep.MouseMoves < 3 && hasPointerAction {
		rep.Warnings = append(rep.Warnings, "insufficient_pointer_motion")
	}
	if rep.MouseMoves >= 3 {
		if rep.PathCurvature < 1.0 && rep.CurvatureVariance < 0.05 {
			rep.Warnings = append(rep.Warnings, "linear_pointer_path")
		}
		if rep.MovementVariance < 0.05 && rep.SpeedVariance < 0.001 {
			rep.Warnings = append(rep.Warnings, "low_movement_variance")
		}
	}
	if len(intervals) > 0 && rep.TimingEntropy < 0.35 {
		rep.Warnings = append(rep.Warnings, "low_timing_entropy")
	}
	if rep.KeyEvents >= 2 && rep.KeyTimingEntropy < 0.35 {
		rep.Warnings = append(rep.Warnings, "low_key_timing_entropy")
	}
	if rep.TotalEvents == 0 {
		rep.Warnings = append(rep.Warnings, "no_input_events")
	}
	rep.Synthetic = len(rep.Warnings) > 0
	return rep
}
