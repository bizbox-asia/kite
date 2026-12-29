package mcp

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func TestHumanPauseToolAndFlowSchema(t *testing.T) {
	defs := ToolDefs()
	byName := map[string]*Tool{}
	for i := range defs {
		byName[defs[i].Name] = &defs[i]
	}
	hp := byName["human_pause"]
	if hp == nil {
		t.Fatal("human_pause tool missing")
	}
	if !strings.Contains(strings.ToLower(hp.Description), "read_dwell") {
		t.Errorf("human_pause description = %q, want read_dwell alias mention", hp.Description)
	}
	props, _ := hp.InputSchema["properties"].(map[string]any)
	for _, key := range []string{"min_ms", "max_ms", "drift"} {
		if prop, ok := props[key].(map[string]any); !ok || prop["type"] == nil {
			t.Errorf("human_pause schema missing prop %q", key)
		}
	}
	rf := byName["run_flow"]
	if rf == nil {
		t.Fatal("run_flow tool missing")
	}
	rfProps, _ := rf.InputSchema["properties"].(map[string]any)
	stepsSchema, _ := rfProps["steps"].(map[string]any)
	itemsSchema, _ := stepsSchema["items"].(map[string]any)
	itemProps, _ := itemsSchema["properties"].(map[string]any)
	dwell, _ := itemProps["read_dwell"].(map[string]any)
	if dwell == nil {
		t.Fatal("run_flow step schema missing read_dwell option")
	}
	dwellProps, _ := dwell["properties"].(map[string]any)
	for _, key := range []string{"min_ms", "max_ms", "drift"} {
		if prop, ok := dwellProps[key].(map[string]any); !ok || prop["type"] == nil {
			t.Errorf("run_flow read_dwell schema missing prop %q", key)
		}
	}
}

func TestMCPHumanPauseTool(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	id := 0
	nextID := func() int { id++; return id }

	callOKText(t, h, nextID(), "navigate", map[string]any{"url": srvURL})
	mcpInstallHumanRecorder(t, h, nextID())
	teleport := func(x, y float64) {
		t.Helper()
		callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": x, "y": y, "human": false})
	}
	type pauseResult struct {
		DurationMs  float64 `json:"duration_ms"`
		DriftEvents int     `json:"drift_events"`
	}
	parsePause := func(raw string) pauseResult {
		t.Helper()
		var res pauseResult
		if err := json.Unmarshal([]byte(raw), &res); err != nil {
			t.Fatalf("decode human_pause result %q: %v", raw, err)
		}
		return res
	}

	// Drift pause: jittered duration within [min_ms,max_ms] plus bounded moves.
	teleport(520, 180)
	mcpResetHumanRecorder(t, h, nextID())
	start := time.Now()
	raw := callOKText(t, h, nextID(), "human_pause", map[string]any{"min_ms": 120, "max_ms": 220, "drift": true})
	elapsed := float64(time.Since(start)) / float64(time.Millisecond)
	res := parsePause(raw)
	if res.DurationMs < 120 || res.DurationMs > 220 {
		t.Fatalf("human_pause duration = %v, want within [120,220]", res.DurationMs)
	}
	if elapsed < 105 || elapsed > 1500 {
		t.Fatalf("human_pause wall time = %.0fms, want within [120,220] pause + CDP overhead", elapsed)
	}
	if res.DriftEvents < 3 {
		t.Fatalf("human_pause drift_events = %d, want >= 3", res.DriftEvents)
	}
	rec := mcpReadHumanRecorder(t, h, nextID())
	if len(rec.Moves) != res.DriftEvents {
		t.Fatalf("recorded moves = %d, want drift_events=%d", len(rec.Moves), res.DriftEvents)
	}
	for _, m := range rec.Moves {
		if m.X < 0 || m.Y < 0 || m.X > 2000 || m.Y > 2000 {
			t.Fatalf("drift point outside viewport: (%v,%v)", m.X, m.Y)
		}
		if d := math.Hypot(m.X-520, m.Y-180); d > 25 {
			t.Fatalf("drift point (%.1f,%.1f) moved %.1fpx, want micro-drift <=25px", m.X, m.Y, d)
		}
	}

	// Quiet pause: no mouse events.
	teleport(520, 180)
	mcpResetHumanRecorder(t, h, nextID())
	raw = callOKText(t, h, nextID(), "human_pause", map[string]any{"min_ms": 80, "max_ms": 120, "drift": false})
	res = parsePause(raw)
	if res.DurationMs < 80 || res.DurationMs > 120 || res.DriftEvents != 0 {
		t.Fatalf("quiet human_pause = %+v, want 80-120ms and no drift", res)
	}
	rec = mcpReadHumanRecorder(t, h, nextID())
	if len(rec.Moves) != 0 {
		t.Fatalf("quiet human_pause emitted %d mousemove events, want 0", len(rec.Moves))
	}

	// read_dwell is accepted as an alias action name.
	teleport(480, 180)
	mcpResetHumanRecorder(t, h, nextID())
	raw = callOKText(t, h, nextID(), "read_dwell", map[string]any{"min_ms": 70, "max_ms": 100, "drift": true})
	res = parsePause(raw)
	if res.DurationMs < 70 || res.DurationMs > 100 || res.DriftEvents < 3 {
		t.Fatalf("read_dwell alias result = %+v, want 70-100ms with drift", res)
	}
	rec = mcpReadHumanRecorder(t, h, nextID())
	if len(rec.Moves) != res.DriftEvents {
		t.Fatalf("read_dwell recorded moves = %d, want %d", len(rec.Moves), res.DriftEvents)
	}

	// Default bounds are applied when min_ms/max_ms are omitted.
	mcpResetHumanRecorder(t, h, nextID())
	raw = callOKText(t, h, nextID(), "human_pause", map[string]any{})
	res = parsePause(raw)
	if res.DurationMs < 250 || res.DurationMs > 800 || res.DriftEvents != 0 {
		t.Fatalf("default human_pause = %+v, want within [250,800] and quiet", res)
	}

	// Invalid range is rejected with invalid_arg.
	resp := h.call(nextID(), "human_pause", map[string]any{"min_ms": 200, "max_ms": 100})
	if !h.isError(resp) {
		t.Fatalf("invalid human_pause range succeeded: %s", h.text(resp))
	}
	if msg := h.text(resp); !strings.Contains(msg, "max_ms") && !strings.Contains(msg, "invalid_arg") {
		t.Fatalf("invalid range error = %q, want max_ms/invalid_arg", msg)
	}
}

func TestMCPRunFlowReadDwellStepOption(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	id := 0
	nextID := func() int { id++; return id }

	callOKText(t, h, nextID(), "navigate", map[string]any{"url": srvURL})
	mcpInstallHumanRecorder(t, h, nextID())
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 250, "y": 160, "human": false})
	mcpResetHumanRecorder(t, h, nextID())

	start := time.Now()
	raw := callOKText(t, h, nextID(), "run_flow", map[string]any{
		"steps": []any{
			map[string]any{
				"tool": "evaluate",
				"args": map[string]any{"script": "1+1"},
				"read_dwell": map[string]any{
					"min_ms": 90, "max_ms": 150, "drift": true,
				},
			},
			map[string]any{
				"tool": "read_dwell",
				"args": map[string]any{
					"min_ms": 50, "max_ms": 80, "drift": true,
				},
			},
		},
	})
	elapsed := float64(time.Since(start)) / float64(time.Millisecond)
	var flow struct {
		Completed int `json:"completed"`
		Failed    int `json:"failed"`
		Steps     []struct {
			Tool        string         `json:"tool"`
			Text        string         `json:"text"`
			PauseMs     float64        `json:"pause_ms"`
			DriftEvents int            `json:"drift_events"`
			Data        map[string]any `json:"data"`
		} `json:"steps"`
	}
	if err := json.Unmarshal([]byte(raw), &flow); err != nil {
		t.Fatalf("decode run_flow result %q: %v", raw, err)
	}
	if flow.Completed != 2 || flow.Failed != 0 || len(flow.Steps) != 2 {
		t.Fatalf("run_flow = %+v, want completed=2 failed=0 steps=2", flow)
	}
	if flow.Steps[0].Text != "2" {
		t.Fatalf("step0 text = %q, want 2", flow.Steps[0].Text)
	}
	if flow.Steps[0].PauseMs < 90 || flow.Steps[0].PauseMs > 150 {
		t.Fatalf("step0 pause_ms = %v, want within [90,150]", flow.Steps[0].PauseMs)
	}
	if flow.Steps[0].DriftEvents < 3 {
		t.Fatalf("step0 drift_events = %d, want >=3", flow.Steps[0].DriftEvents)
	}
	if flow.Steps[1].Tool != "human_pause" {
		t.Fatalf("step1 tool = %q, want canonical human_pause", flow.Steps[1].Tool)
	}
	step1Drift := 0
	if v, ok := flow.Steps[1].Data["drift_events"].(float64); ok {
		step1Drift = int(v)
	}
	if step1Drift < 3 {
		t.Fatalf("step1 drift_events in data = %v, want >=3", flow.Steps[1].Data["drift_events"])
	}
	rec := mcpReadHumanRecorder(t, h, nextID())
	if len(rec.Moves) != flow.Steps[0].DriftEvents+step1Drift {
		t.Fatalf("flow recorded moves = %d, want %d (step0 %d + step1 %d)", len(rec.Moves), flow.Steps[0].DriftEvents+step1Drift, flow.Steps[0].DriftEvents, step1Drift)
	}
	if elapsed < 120 {
		t.Fatalf("run_flow wall time = %.0fms, want pauses applied (>=120ms)", elapsed)
	}

	// Invalid read_dwell is rejected statically before any step side effect.
	resp := h.call(nextID(), "run_flow", map[string]any{
		"steps": []any{
			map[string]any{
				"tool": "evaluate",
				"args": map[string]any{"script": "window.__ran = 1"},
				"read_dwell": map[string]any{
					"min_ms": 200, "max_ms": 100,
				},
			},
		},
	})
	if !h.isError(resp) {
		t.Fatalf("invalid read_dwell succeeded: %s", h.text(resp))
	}
	if msg := h.text(resp); !strings.Contains(msg, "read_dwell") || !strings.Contains(msg, "max_ms") {
		t.Fatalf("invalid read_dwell error = %q, want read_dwell max_ms detail", msg)
	}
	if got := callOKText(t, h, nextID(), "evaluate", map[string]any{"script": "typeof window.__ran"}); got != "undefined" {
		t.Fatalf("invalid read_dwell still executed step side effect: window.__ran typeof = %q", got)
	}
}
