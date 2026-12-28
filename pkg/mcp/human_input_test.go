package mcp

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestMCPHumanOverrideSchema(t *testing.T) {
	defs := ToolDefs()
	wantTools := []string{"click", "fill", "hover", "drag", "scroll", "type", "act", "mouse"}
	for _, name := range wantTools {
		var def *Tool
		for i := range defs {
			if defs[i].Name == name {
				def = &defs[i]
				break
			}
		}
		if def == nil {
			t.Fatalf("tool %q not found", name)
		}
		props, _ := def.InputSchema["properties"].(map[string]any)
		for _, key := range []string{"human", "human_profile", "move_ms"} {
			prop, ok := props[key].(map[string]any)
			if !ok {
				t.Errorf("tool %q schema missing %q", name, key)
				continue
			}
			if prop["type"] == nil {
				t.Errorf("tool %q schema prop %q has no type", name, key)
			}
		}
		hp, _ := props["human_profile"].(map[string]any)
		raw, _ := json.Marshal(hp["enum"])
		for _, want := range []string{`"natural"`, `"slow"`, `"careful"`} {
			if !strings.Contains(string(raw), want) {
				t.Errorf("tool %q human_profile enum %s missing %s", name, raw, want)
			}
		}
	}
	for _, name := range []string{"click", "act", "mouse"} {
		var def *Tool
		for i := range defs {
			if defs[i].Name == name {
				def = &defs[i]
				break
			}
		}
		props, _ := def.InputSchema["properties"].(map[string]any)
		for _, key := range []string{"pre_click_dwell_ms", "hold_ms"} {
			prop, ok := props[key].(map[string]any)
			if !ok {
				t.Errorf("tool %q schema missing click cadence prop %q", name, key)
				continue
			}
			if prop["type"] != "number" {
				t.Errorf("tool %q prop %q type = %v, want number", name, key, prop["type"])
			}
		}
	}
	var dragDef *Tool
	for i := range defs {
		if defs[i].Name == "drag" {
			dragDef = &defs[i]
			break
		}
	}
	if dragDef == nil {
		t.Fatal("tool drag not found")
	}
	dragProps, _ := dragDef.InputSchema["properties"].(map[string]any)
	for _, key := range []string{"grab_dwell_ms", "release_dwell_ms"} {
		prop, ok := dragProps[key].(map[string]any)
		if !ok {
			t.Errorf("tool drag schema missing drag cadence prop %q", key)
			continue
		}
		if prop["type"] != "number" {
			t.Errorf("tool drag prop %q type = %v, want number", key, prop["type"])
		}
	}
	var scrollDef *Tool
	for i := range defs {
		if defs[i].Name == "scroll" {
			scrollDef = &defs[i]
			break
		}
	}
	if scrollDef == nil {
		t.Fatal("tool scroll not found")
	}
	scrollProps, _ := scrollDef.InputSchema["properties"].(map[string]any)
	if prop, ok := scrollProps["duration_ms"].(map[string]any); !ok || prop["type"] != "number" {
		t.Errorf("tool scroll missing numeric duration_ms prop: %v", scrollProps["duration_ms"])
	}
	for _, name := range []string{"type", "fill", "act"} {
		var def *Tool
		for i := range defs {
			if defs[i].Name == name {
				def = &defs[i]
				break
			}
		}
		if def == nil {
			t.Fatalf("tool %q not found", name)
		}
		props, _ := def.InputSchema["properties"].(map[string]any)
		prop, ok := props["typo_rate"].(map[string]any)
		if !ok {
			t.Errorf("tool %q schema missing typo_rate prop", name)
			continue
		}
		if prop["type"] != "number" {
			t.Errorf("tool %q typo_rate type = %v, want number", name, prop["type"])
		}
	}
}

type mcpHumanPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	T float64 `json:"t"`
}

type mcpKeyPoint struct {
	Key string  `json:"key"`
	T   float64 `json:"t"`
}

type mcpHumanRec struct {
	Moves  []mcpHumanPoint `json:"moves"`
	Downs  []mcpHumanPoint `json:"downs"`
	Ups    []mcpHumanPoint `json:"ups"`
	KeyLog []mcpKeyPoint   `json:"keylog"`
	Keys   int             `json:"keys"`
}

type mcpHumanBox struct {
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	W  float64 `json:"w"`
	H  float64 `json:"h"`
	CX float64 `json:"cx"`
	CY float64 `json:"cy"`
}

func mcpInstallHumanRecorder(t *testing.T, h *harness, id int) {
	t.Helper()
	callOKText(t, h, id, "evaluate", map[string]any{"script": `() => {
		window.__hrec = { moves: [], downs: [], ups: [], keylog: [], keys: 0 };
		document.addEventListener('mousemove', e => window.__hrec.moves.push({x: e.clientX, y: e.clientY, t: performance.now()}), true);
		document.addEventListener('mousedown', e => window.__hrec.downs.push({x: e.clientX, y: e.clientY, t: performance.now()}), true);
		document.addEventListener('mouseup', e => window.__hrec.ups.push({x: e.clientX, y: e.clientY, t: performance.now()}), true);
		document.addEventListener('keydown', e => { window.__hrec.keys++; window.__hrec.keylog.push({key: e.key, t: performance.now()}); }, true);
		return true;
	}`})
}

func mcpResetHumanRecorder(t *testing.T, h *harness, id int) {
	t.Helper()
	callOKText(t, h, id, "evaluate", map[string]any{"script": `() => { window.__hrec.moves = []; window.__hrec.downs = []; window.__hrec.ups = []; window.__hrec.keylog = []; window.__hrec.keys = 0; return true; }`})
}

func mcpReadHumanRecorder(t *testing.T, h *harness, id int) mcpHumanRec {
	t.Helper()
	raw := callOKText(t, h, id, "evaluate", map[string]any{"script": `() => JSON.stringify(window.__hrec)`})
	var rec mcpHumanRec
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		t.Fatalf("decode recorder %q: %v", raw, err)
	}
	return rec
}

func mcpButtonBox(t *testing.T, h *harness, id int) mcpHumanBox {
	t.Helper()
	raw := callOKText(t, h, id, "evaluate", map[string]any{"script": `() => JSON.stringify((() => { const r = document.getElementById('go').getBoundingClientRect(); return { x: r.left, y: r.top, w: r.width, h: r.height, cx: r.left + r.width/2, cy: r.top + r.height/2 }; })())`})
	var box mcpHumanBox
	if err := json.Unmarshal([]byte(raw), &box); err != nil {
		t.Fatalf("decode button box %q: %v", raw, err)
	}
	if box.W <= 0 || box.H <= 0 {
		t.Fatalf("button box = %+v", box)
	}
	return box
}

func mcpHumanInBox(pt mcpHumanPoint, box mcpHumanBox, eps float64) bool {
	return pt.X >= box.X-eps && pt.X <= box.X+box.W+eps && pt.Y >= box.Y-eps && pt.Y <= box.Y+box.H+eps
}

func assertMCPHumanCurve(t *testing.T, label string, pts []mcpHumanPoint) {
	t.Helper()
	if len(pts) < 5 {
		t.Fatalf("%s emitted %d mouseMoved events, want multi-step (>= 5)", label, len(pts))
	}
	x0, y0 := pts[0].X, pts[0].Y
	x1, y1 := pts[len(pts)-1].X, pts[len(pts)-1].Y
	dx, dy := x1-x0, y1-y0
	lineLen := math.Hypot(dx, dy)
	if lineLen < 1 {
		t.Fatalf("%s start and end nearly identical: (%v,%v)->(%v,%v)", label, x0, y0, x1, y1)
	}
	maxDev := 0.0
	for _, pt := range pts[1 : len(pts)-1] {
		dev := math.Abs((pt.X-x0)*dy-(pt.Y-y0)*dx) / lineLen
		if dev > maxDev {
			maxDev = dev
		}
	}
	if maxDev < 2 {
		t.Fatalf("%s path is nearly straight: max perpendicular deviation %.2f px", label, maxDev)
	}
}

func TestMCPHumanPerCallOverrides(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	id := 0
	nextID := func() int { id++; return id }

	callOKText(t, h, nextID(), "navigate", map[string]any{"url": srvURL})
	snap := callOKText(t, h, nextID(), "snapshot", map[string]any{})
	goRef := refFor(t, snap, `button "Go"`)
	qRef := refFor(t, snap, `textbox "Search"`)
	box := mcpButtonBox(t, h, nextID())
	mcpInstallHumanRecorder(t, h, nextID())

	// Default mode stays instant: one teleport mouseMoved, no hold delay.
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "click", map[string]any{"ref": goRef})
	rec := mcpReadHumanRecorder(t, h, nextID())
	if len(rec.Moves) != 1 {
		t.Fatalf("default click moved %d times, want 1 teleport", len(rec.Moves))
	}
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		t.Fatalf("default click events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold > 75 {
		t.Fatalf("default click press-hold = %.0fms, want instant cadence", hold)
	}

	// Teleport far away using the mouse tool with human:false.
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 700, "y": 500, "human": false})
	mcpResetHumanRecorder(t, h, nextID())

	// Per-call human + move_ms + dwell/hold via click.
	callOKText(t, h, nextID(), "click", map[string]any{
		"ref": goRef, "human": true, "move_ms": 400,
		"pre_click_dwell_ms": 90, "hold_ms": 130,
	})
	rec = mcpReadHumanRecorder(t, h, nextID())
	assertMCPHumanCurve(t, "mcp click", rec.Moves)
	elapsed := rec.Moves[len(rec.Moves)-1].T - rec.Moves[0].T
	if elapsed < 280 || elapsed > 620 {
		t.Fatalf("mcp click move_ms=400 elapsed %.0fms, want ~400ms", elapsed)
	}
	last := rec.Moves[len(rec.Moves)-1]
	if !mcpHumanInBox(last, box, 1.5) || math.Abs(last.X-box.CX) > 2 || math.Abs(last.Y-box.CY) > 2 {
		t.Fatalf("mcp click endpoint (%v,%v) not at target center (%v,%v) box=%+v", last.X, last.Y, box.CX, box.CY, box)
	}
	if len(rec.Downs) == 0 || !mcpHumanInBox(rec.Downs[0], box, 1.5) {
		t.Fatalf("mcp click mousedown not inside target box: %+v", rec.Downs)
	}
	if len(rec.Ups) == 0 || !mcpHumanInBox(rec.Ups[0], box, 1.5) {
		t.Fatalf("mcp click mouseup not inside target box: %+v", rec.Ups)
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold < 80 || hold > 300 {
		t.Fatalf("mcp click press-hold = %.0fms, want ~130ms", hold)
	}
	if gap := rec.Downs[0].T - last.T; gap < 55 || gap > 300 {
		t.Fatalf("mcp click pre-click dwell = %.0fms, want ~90ms", gap)
	}

	// Invalid human_profile is rejected with invalid_arg.
	resp := h.call(nextID(), "click", map[string]any{"ref": goRef, "human": true, "human_profile": "warp"})
	if !h.isError(resp) {
		t.Fatalf("invalid human_profile succeeded: %s", h.text(resp))
	}
	if msg := h.text(resp); !strings.Contains(msg, "human_profile") || !strings.Contains(msg, "natural") {
		t.Fatalf("invalid human_profile error = %q, want human_profile enum hint", msg)
	}

	// Per-call human_profile via click (no move_ms) uses the slow preset range.
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 700, "y": 500, "human": false})
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "click", map[string]any{"ref": goRef, "human": true, "human_profile": "slow"})
	rec = mcpReadHumanRecorder(t, h, nextID())
	assertMCPHumanCurve(t, "mcp slow click", rec.Moves)
	elapsed = rec.Moves[len(rec.Moves)-1].T - rec.Moves[0].T
	if elapsed < 550 || elapsed > 1650 {
		t.Fatalf("mcp slow click elapsed %.0fms, want within [600,1400]ms", elapsed)
	}

	// Hover override glides over the target.
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 650, "y": 480, "human": false})
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "hover", map[string]any{"ref": goRef, "human": true, "move_ms": 400})
	rec = mcpReadHumanRecorder(t, h, nextID())
	assertMCPHumanCurve(t, "mcp hover", rec.Moves)
	elapsed = rec.Moves[len(rec.Moves)-1].T - rec.Moves[0].T
	if elapsed < 280 || elapsed > 620 {
		t.Fatalf("mcp hover move_ms=400 elapsed %.0fms, want ~400ms", elapsed)
	}
	last = rec.Moves[len(rec.Moves)-1]
	if !mcpHumanInBox(last, box, 1.5) {
		t.Fatalf("mcp hover endpoint (%v,%v) outside target box %+v", last.X, last.Y, box)
	}

	// Act click override glides and honors dwell/hold instructions.
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 650, "y": 480, "human": false})
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "act", map[string]any{
		"action": "click", "ref": goRef, "snapshot": false, "human": true,
		"move_ms": 400, "pre_click_dwell_ms": 75, "hold_ms": 115,
	})
	rec = mcpReadHumanRecorder(t, h, nextID())
	assertMCPHumanCurve(t, "mcp act click", rec.Moves)
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		t.Fatalf("mcp act click events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold < 70 || hold > 300 {
		t.Fatalf("mcp act click press-hold = %.0fms, want ~115ms", hold)
	}
	last = rec.Moves[len(rec.Moves)-1]
	if gap := rec.Downs[0].T - last.T; gap < 45 || gap > 300 {
		t.Fatalf("mcp act click pre-click dwell = %.0fms, want ~75ms", gap)
	}

	// Mouse move override glides to raw coordinates.
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 100, "y": 100, "human": false})
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 500, "y": 350, "human": true, "move_ms": 400})
	rec = mcpReadHumanRecorder(t, h, nextID())
	assertMCPHumanCurve(t, "mcp mouse move", rec.Moves)
	last = rec.Moves[len(rec.Moves)-1]
	if math.Abs(last.X-500) > 1.5 || math.Abs(last.Y-350) > 1.5 {
		t.Fatalf("mcp mouse move landed at (%v,%v), want (500,350)", last.X, last.Y)
	}

	// Default MouseClick via mouse tool stays instant: no glide, no hold.
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "click", "x": box.CX, "y": box.CY})
	rec = mcpReadHumanRecorder(t, h, nextID())
	if len(rec.Moves) != 0 {
		t.Fatalf("default mouse click dispatched %d mousemove events, want 0", len(rec.Moves))
	}
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		t.Fatalf("default mouse click events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold > 75 {
		t.Fatalf("default mouse click press-hold = %.0fms, want instant cadence", hold)
	}

	// Human MouseClick via mouse tool: glide + dwell + hold.
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 700, "y": 500, "human": false})
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "mouse", map[string]any{
		"action": "click", "x": box.CX, "y": box.CY, "human": true,
		"move_ms": 400, "pre_click_dwell_ms": 85, "hold_ms": 120,
	})
	rec = mcpReadHumanRecorder(t, h, nextID())
	assertMCPHumanCurve(t, "mcp mouse click", rec.Moves)
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		t.Fatalf("human mouse click events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold < 75 || hold > 300 {
		t.Fatalf("human mouse click press-hold = %.0fms, want ~120ms", hold)
	}
	last = rec.Moves[len(rec.Moves)-1]
	if gap := rec.Downs[0].T - last.T; gap < 55 || gap > 300 {
		t.Fatalf("human mouse click pre-click dwell = %.0fms, want ~85ms", gap)
	}
	if !mcpHumanInBox(rec.Downs[0], box, 1.5) || !mcpHumanInBox(rec.Ups[0], box, 1.5) {
		t.Fatalf("human mouse click press/release outside target box: downs=%+v ups=%+v box=%+v", rec.Downs, rec.Ups, box)
	}
	if out := callOKText(t, h, nextID(), "evaluate", map[string]any{"script": `document.getElementById('out').textContent`}); !strings.HasPrefix(out, "clicked:") {
		t.Fatalf("human mouse click did not trigger click handler on target: out=%q", out)
	}

	// Type and fill accept per-call human controls; default stays non-keystroke.
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "fill", map[string]any{"ref": qRef, "value": "xy"})
	rec = mcpReadHumanRecorder(t, h, nextID())
	if rec.Keys != 0 {
		t.Fatalf("default fill dispatched %d keydown events, want 0", rec.Keys)
	}
	callOKText(t, h, nextID(), "fill", map[string]any{"ref": qRef, "value": "abc", "human": true})
	callOKText(t, h, nextID(), "type", map[string]any{"ref": qRef, "text": "de", "human": true})
	rec = mcpReadHumanRecorder(t, h, nextID())
	if rec.Keys != 5 {
		t.Fatalf("human fill+type dispatched %d keydown events, want 5", rec.Keys)
	}
	got := callOKText(t, h, nextID(), "evaluate", map[string]any{"script": `document.getElementById('q').value`})
	if got != "abcde" {
		t.Fatalf("fill+type value = %q, want abcde", got)
	}

	// Drag and scroll accept the human override args without breaking.
	callOKText(t, h, nextID(), "drag", map[string]any{"start_ref": qRef, "end_ref": goRef, "human": true, "move_ms": 400})
	callOKText(t, h, nextID(), "scroll", map[string]any{"wheel": true, "x": 0, "y": 120, "human": true, "human_profile": "natural", "move_ms": 400})
}

func mcpBoxForID(t *testing.T, h *harness, id int, elemID string) mcpHumanBox {
	t.Helper()
	raw := callOKText(t, h, id, "evaluate", map[string]any{"script": `() => JSON.stringify((() => { const r = document.getElementById('` + elemID + `').getBoundingClientRect(); return { x: r.left, y: r.top, w: r.width, h: r.height, cx: r.left + r.width/2, cy: r.top + r.height/2 }; })())`})
	var box mcpHumanBox
	if err := json.Unmarshal([]byte(raw), &box); err != nil {
		t.Fatalf("decode box %s %q: %v", elemID, raw, err)
	}
	if box.W <= 0 || box.H <= 0 {
		t.Fatalf("box %s = %+v", elemID, box)
	}
	return box
}

func mcpDragMoves(rec mcpHumanRec) []mcpHumanPoint {
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		return nil
	}
	down, up := rec.Downs[0].T, rec.Ups[0].T
	var out []mcpHumanPoint
	for _, m := range rec.Moves {
		if m.T >= down && m.T <= up {
			out = append(out, m)
		}
	}
	return out
}

func mcpLineDeviation(pts []mcpHumanPoint, x0, y0, x1, y1 float64) float64 {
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

func TestMCPHumanDragCurveAndDwells(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	id := 0
	nextID := func() int { id++; return id }

	callOKText(t, h, nextID(), "navigate", map[string]any{"url": srvURL})
	callOKText(t, h, nextID(), "evaluate", map[string]any{"script": `() => {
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
		return true;
	}`})
	snap := callOKText(t, h, nextID(), "snapshot", map[string]any{})
	srcRef := refFor(t, snap, `"Drag source"`)
	dstRef := refFor(t, snap, `"Drag target"`)
	srcBox := mcpBoxForID(t, h, nextID(), "kite-drag-src")
	dstBox := mcpBoxForID(t, h, nextID(), "kite-drag-dst")
	mcpInstallHumanRecorder(t, h, nextID())

	// Default drag stays linear and instant.
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 700, "y": 100, "human": false})
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "drag", map[string]any{"start_ref": srcRef, "end_ref": dstRef})
	rec := mcpReadHumanRecorder(t, h, nextID())
	if len(rec.Downs) != 1 || len(rec.Ups) != 1 {
		t.Fatalf("default drag events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	dm := mcpDragMoves(rec)
	if len(dm) == 0 {
		t.Fatal("default drag emitted no drag mouseMoved events")
	}
	if dev := mcpLineDeviation(dm, srcBox.CX, srcBox.CY, dstBox.CX, dstBox.CY); dev > 1.5 {
		t.Fatalf("default drag path not linear: max deviation %.2f px", dev)
	}
	if grab := dm[0].T - rec.Downs[0].T; grab > 250 {
		t.Fatalf("default drag grab pause = %.0fms, want instant cadence", grab)
	}
	if release := rec.Ups[0].T - dm[len(dm)-1].T; release > 250 {
		t.Fatalf("default drag release pause = %.0fms, want instant cadence", release)
	}
	last := dm[len(dm)-1]
	if math.Abs(last.X-dstBox.CX) > 2 || math.Abs(last.Y-dstBox.CY) > 2 || !mcpHumanInBox(rec.Ups[0], dstBox, 1.5) {
		t.Fatalf("default drag endpoint last=(%v,%v) up=(%v,%v) box=%+v", last.X, last.Y, rec.Ups[0].X, rec.Ups[0].Y, dstBox)
	}

	// Human drag with move_ms + grab/release dwell overrides: curved path,
	// dwells, and exact landing inside destination.
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 700, "y": 100, "human": false})
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "drag", map[string]any{
		"start_ref": srcRef, "end_ref": dstRef, "human": true,
		"move_ms": 400, "grab_dwell_ms": 90, "release_dwell_ms": 80,
	})
	rec = mcpReadHumanRecorder(t, h, nextID())
	if len(rec.Downs) != 1 || len(rec.Ups) != 1 {
		t.Fatalf("human drag events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	dm = mcpDragMoves(rec)
	assertMCPHumanCurve(t, "mcp drag", dm)
	if dev := mcpLineDeviation(dm, srcBox.CX, srcBox.CY, dstBox.CX, dstBox.CY); dev < 5 {
		t.Fatalf("mcp drag path not visibly curved: max deviation %.2f px", dev)
	}
	if len(rec.Moves) <= len(dm) {
		t.Fatalf("mcp drag did not glide to source first: moves=%d dragMoves=%d", len(rec.Moves), len(dm))
	}
	if grab := dm[0].T - rec.Downs[0].T; grab < 75 || grab > 300 {
		t.Fatalf("mcp drag grab dwell = %.0fms, want ~90ms", grab)
	}
	if release := rec.Ups[0].T - dm[len(dm)-1].T; release < 65 || release > 300 {
		t.Fatalf("mcp drag release dwell = %.0fms, want ~80ms", release)
	}
	dragElapsed := dm[len(dm)-1].T - dm[0].T
	if dragElapsed < 280 || dragElapsed > 620 {
		t.Fatalf("mcp drag move_ms=400 elapsed %.0fms, want ~400ms", dragElapsed)
	}
	last = dm[len(dm)-1]
	if math.Abs(last.X-dstBox.CX) > 2 || math.Abs(last.Y-dstBox.CY) > 2 || !mcpHumanInBox(rec.Ups[0], dstBox, 1.5) {
		t.Fatalf("mcp human drag endpoint last=(%v,%v) up=(%v,%v) box=%+v", last.X, last.Y, rec.Ups[0].X, rec.Ups[0].Y, dstBox)
	}
}

type mcpWheelPoint struct {
	DX float64 `json:"dx"`
	DY float64 `json:"dy"`
	T  float64 `json:"t"`
}

type mcpWheelState struct {
	ScrollY float64         `json:"y"`
	Events  []mcpWheelPoint `json:"events"`
}

func mcpResetWheel(t *testing.T, h *harness, id int) {
	t.Helper()
	callOKText(t, h, id, "evaluate", map[string]any{"script": `() => { window.scrollTo(0, 0); window.__wheel = []; return true; }`})
}

func mcpReadWheelState(t *testing.T, h *harness, id int) mcpWheelState {
	t.Helper()
	raw := callOKText(t, h, id, "evaluate", map[string]any{"script": `() => JSON.stringify({ y: window.scrollY, events: window.__wheel || [] })`})
	var st mcpWheelState
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatalf("decode wheel state %q: %v", raw, err)
	}
	return st
}

func mcpSettleScroll(t *testing.T, h *harness, id int) {
	t.Helper()
	callOKText(t, h, id, "evaluate", map[string]any{"script": `new Promise(r => requestAnimationFrame(() => setTimeout(() => r(true), 150)))`})
}

func assertMCPWheelBurst(t *testing.T, label string, st mcpWheelState, wantDY, wantDurationMs float64) {
	t.Helper()
	if len(st.Events) < 4 {
		t.Fatalf("%s emitted %d wheel events, want >= 4", label, len(st.Events))
	}
	sumY := 0.0
	for i, e := range st.Events {
		sumY += e.DY
		if i > 0 {
			if e.T < st.Events[i-1].T {
				t.Fatalf("%s wheel timings non-monotonic at %d", label, i)
			}
			if math.Abs(e.DY) > math.Abs(st.Events[i-1].DY)+1e-6 {
				t.Fatalf("%s pulse %d deltaY=%.2f larger than prev %.2f, want decelerating", label, i, e.DY, st.Events[i-1].DY)
			}
		}
	}
	if math.Abs(sumY-wantDY) > 0.5 {
		t.Fatalf("%s wheel delta sum = %v, want %v", label, sumY, wantDY)
	}
	if math.Abs(st.Events[0].DY) <= math.Abs(st.Events[len(st.Events)-1].DY) {
		t.Fatalf("%s wheel burst not decelerating: first=%.2f last=%.2f", label, st.Events[0].DY, st.Events[len(st.Events)-1].DY)
	}
	elapsed := st.Events[len(st.Events)-1].T - st.Events[0].T
	if elapsed < wantDurationMs*0.65 || elapsed > wantDurationMs*1.6+120 {
		t.Fatalf("%s wheel burst elapsed %.0fms, want ~%.0fms", label, elapsed, wantDurationMs)
	}
}

func TestMCPHumanWheelInertialBurst(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	id := 0
	nextID := func() int { id++; return id }

	callOKText(t, h, nextID(), "navigate", map[string]any{"url": srvURL + "/longread"})
	callOKText(t, h, nextID(), "evaluate", map[string]any{"script": `() => {
		window.scrollTo(0, 0);
		window.__wheel = [];
		window.addEventListener('wheel', e => window.__wheel.push({ dx: e.deltaX, dy: e.deltaY, t: performance.now() }), true);
		return true;
	}`})

	// Default scroll stays instant with zero wheel events.
	mcpResetWheel(t, h, nextID())
	callOKText(t, h, nextID(), "scroll", map[string]any{"x": 0, "y": 300})
	st := mcpReadWheelState(t, h, nextID())
	if len(st.Events) != 0 {
		t.Fatalf("default scroll emitted %d wheel events, want 0", len(st.Events))
	}
	if st.ScrollY < 240 || st.ScrollY > 360 {
		t.Fatalf("default scroll scrollY = %v, want ~300", st.ScrollY)
	}

	// Human wheel mode with duration_ms override: decelerating burst.
	mcpResetWheel(t, h, nextID())
	callOKText(t, h, nextID(), "scroll", map[string]any{
		"wheel": true, "x": 0, "y": 500, "human": true, "duration_ms": 400,
	})
	mcpSettleScroll(t, h, nextID())
	st = mcpReadWheelState(t, h, nextID())
	assertMCPWheelBurst(t, "mcp wheel", st, 500, 400)
	if st.ScrollY < 380 || st.ScrollY > 620 {
		t.Fatalf("mcp human wheel scrollY = %v, want ~500", st.ScrollY)
	}

	// Human default scroll mode routes through the same wheel burst.
	mcpResetWheel(t, h, nextID())
	callOKText(t, h, nextID(), "scroll", map[string]any{
		"x": 0, "y": 480, "human": true, "duration_ms": 360,
	})
	mcpSettleScroll(t, h, nextID())
	st = mcpReadWheelState(t, h, nextID())
	assertMCPWheelBurst(t, "mcp scroll", st, 480, 360)
	if st.ScrollY < 360 || st.ScrollY > 600 {
		t.Fatalf("mcp human scroll scrollY = %v, want ~480", st.ScrollY)
	}
}

func mcpTypingGaps(t *testing.T, label string, rec mcpHumanRec) (spaceGap, maxLetterGap float64) {
	t.Helper()
	var prev *mcpKeyPoint
	for i := range rec.KeyLog {
		cur := &rec.KeyLog[i]
		if prev != nil {
			gap := cur.T - prev.T
			switch {
			case prev.Key == " ":
				if gap > spaceGap {
					spaceGap = gap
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
		t.Fatalf("%s: no pause gap after space in keylog: %+v", label, rec.KeyLog)
	}
	return spaceGap, maxLetterGap
}

func TestMCPHumanTypingCadenceAndTypo(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	id := 0
	nextID := func() int { id++; return id }

	callOKText(t, h, nextID(), "navigate", map[string]any{"url": srvURL})
	snap := callOKText(t, h, nextID(), "snapshot", map[string]any{})
	qRef := refFor(t, snap, `textbox "Search"`)
	mcpInstallHumanRecorder(t, h, nextID())
	value := func() string {
		return callOKText(t, h, nextID(), "evaluate", map[string]any{"script": `document.getElementById('q').value`})
	}

	// Default fill stays instant with no key events.
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "fill", map[string]any{"ref": qRef, "value": "ab"})
	rec := mcpReadHumanRecorder(t, h, nextID())
	if len(rec.KeyLog) != 0 {
		t.Fatalf("default fill emitted %d keydown events, want 0", len(rec.KeyLog))
	}
	if value() != "ab" {
		t.Fatalf("default fill value = %q, want ab", value())
	}

	// Human natural cadence: per-key timing with a longer pause after space.
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "fill", map[string]any{"ref": qRef, "value": "hello world", "human": true})
	rec = mcpReadHumanRecorder(t, h, nextID())
	if value() != "hello world" {
		t.Fatalf("human fill value = %q, want hello world", value())
	}
	if len(rec.KeyLog) != len("hello world") {
		t.Fatalf("human fill keydowns = %d, want %d", len(rec.KeyLog), len("hello world"))
	}
	spaceGap, maxLetterGap := mcpTypingGaps(t, "natural", rec)
	if spaceGap <= maxLetterGap {
		t.Fatalf("natural space pause = %.1fms, want longer than max letter gap %.1fms", spaceGap, maxLetterGap)
	}

	// Slow profile applies slower cadence and still types the exact value.
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "fill", map[string]any{"ref": qRef, "value": "hello world", "human": true, "human_profile": "slow"})
	rec = mcpReadHumanRecorder(t, h, nextID())
	if value() != "hello world" {
		t.Fatalf("slow fill value = %q, want hello world", value())
	}
	if len(rec.KeyLog) != len("hello world") {
		t.Fatalf("slow fill keydowns = %d, want %d", len(rec.KeyLog), len("hello world"))
	}
	spaceGap, maxLetterGap = mcpTypingGaps(t, "slow", rec)
	if spaceGap <= maxLetterGap {
		t.Fatalf("slow space pause = %.1fms, want longer than max letter gap %.1fms", spaceGap, maxLetterGap)
	}

	// fill with typo_rate=1 self-corrects each letter via Backspace.
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "fill", map[string]any{"ref": qRef, "value": "abc", "human": true, "typo_rate": 1})
	rec = mcpReadHumanRecorder(t, h, nextID())
	if value() != "abc" {
		t.Fatalf("typo fill final value = %q, want abc", value())
	}
	if len(rec.KeyLog) != 9 {
		t.Fatalf("typo fill keydowns = %d, want 9", len(rec.KeyLog))
	}
	backspaces := 0
	for i, k := range rec.KeyLog {
		if k.Key == "Backspace" {
			backspaces++
			if i%3 != 1 {
				t.Fatalf("typo fill Backspace at index %d, want every 2nd correction slot: %+v", i, rec.KeyLog)
			}
		}
	}
	if backspaces != 3 {
		t.Fatalf("typo fill Backspace count = %d, want 3", backspaces)
	}
	for i, want := range []string{"a", "b", "c"} {
		baseIdx := i * 3
		if rec.KeyLog[baseIdx].Key == want || rec.KeyLog[baseIdx+2].Key != want {
			t.Fatalf("typo fill char %d keys = %+v, want wrong,Backspace,%q", i, rec.KeyLog[baseIdx:baseIdx+3], want)
		}
	}

	// type tool with typo_rate self-corrects too.
	callOKText(t, h, nextID(), "fill", map[string]any{"ref": qRef, "value": ""})
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "type", map[string]any{"ref": qRef, "text": "xy", "human": true, "typo_rate": 1})
	rec = mcpReadHumanRecorder(t, h, nextID())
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

	// act fill forwards typo_rate/human overrides.
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "act", map[string]any{
		"action": "fill", "ref": qRef, "value": "z", "human": true, "typo_rate": 1, "snapshot": false,
	})
	rec = mcpReadHumanRecorder(t, h, nextID())
	if value() != "z" {
		t.Fatalf("act typo fill final value = %q, want z", value())
	}
	backspaces = 0
	for _, k := range rec.KeyLog {
		if k.Key == "Backspace" {
			backspaces++
		}
	}
	if backspaces != 1 {
		t.Fatalf("act typo fill Backspace count = %d, want 1", backspaces)
	}

	// Out-of-range typo_rate is rejected.
	resp := h.call(nextID(), "type", map[string]any{"ref": qRef, "text": "a", "human": true, "typo_rate": 1.5})
	if !h.isError(resp) {
		t.Fatalf("typo_rate=1.5 succeeded: %s", h.text(resp))
	}
	if msg := h.text(resp); !strings.Contains(msg, "typo_rate") {
		t.Fatalf("typo_rate=1.5 error = %q, want typo_rate validation message", msg)
	}
}

func TestMCPGlobalHumanProfileAndDisable(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{
		OutputDir: t.TempDir(),
		BrowserOptions: []kite.Option{
			kite.WithHeadless(true),
			kite.WithNoSandbox(true),
			kite.WithRuntimeEvents(true),
			kite.WithHumanInput(true),
			kite.WithHumanProfile(kite.HumanProfileSlow),
		},
	})
	defer h.stop()
	h.initialize()

	id := 0
	nextID := func() int { id++; return id }

	callOKText(t, h, nextID(), "navigate", map[string]any{"url": srvURL})
	snap := callOKText(t, h, nextID(), "snapshot", map[string]any{})
	goRef := refFor(t, snap, `button "Go"`)
	box := mcpButtonBox(t, h, nextID())
	mcpInstallHumanRecorder(t, h, nextID())

	// Global --human-input + --human-profile slow applies to a plain click.
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 700, "y": 500, "human": false})
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "click", map[string]any{"ref": goRef})
	rec := mcpReadHumanRecorder(t, h, nextID())
	assertMCPHumanCurve(t, "global slow click", rec.Moves)
	elapsed := rec.Moves[len(rec.Moves)-1].T - rec.Moves[0].T
	if elapsed < 550 || elapsed > 1650 {
		t.Fatalf("global slow click elapsed %.0fms, want within [600,1400]ms", elapsed)
	}
	last := rec.Moves[len(rec.Moves)-1]
	if !mcpHumanInBox(last, box, 1.5) {
		t.Fatalf("global slow click endpoint (%v,%v) outside target box %+v", last.X, last.Y, box)
	}
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		t.Fatalf("global slow click events: downs=%d ups=%d, want press+release", len(rec.Downs), len(rec.Ups))
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold < 60 || hold > 300 {
		t.Fatalf("global slow press-hold = %.0fms, want ~90ms+dispatch", hold)
	}
	if gap := rec.Downs[0].T - last.T; gap < 65 || gap > 300 {
		t.Fatalf("global slow pre-click dwell = %.0fms, want ~110ms+dispatch", gap)
	}

	// Per-call human:false overrides the global profile back to instant.
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 700, "y": 500, "human": false})
	mcpResetHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "click", map[string]any{"ref": goRef, "human": false})
	rec = mcpReadHumanRecorder(t, h, nextID())
	if len(rec.Moves) != 1 {
		t.Fatalf("human:false click moved %d times, want 1 teleport", len(rec.Moves))
	}
	if len(rec.Downs) == 0 || len(rec.Ups) == 0 {
		t.Fatal("human:false click did not dispatch press+release")
	}
	if gap := rec.Downs[0].T - rec.Moves[0].T; gap > 80 {
		t.Fatalf("human:false click gap = %.0fms, want instant", gap)
	}
	if hold := rec.Ups[0].T - rec.Downs[0].T; hold > 75 {
		t.Fatalf("human:false click press-hold = %.0fms, want instant cadence", hold)
	}
}
