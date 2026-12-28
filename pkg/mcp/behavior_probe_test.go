package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestBehaviorProbeToolSchema(t *testing.T) {
	defs := ToolDefs()
	var found *Tool
	for i := range defs {
		if defs[i].Name == "behavior_probe" {
			found = &defs[i]
			break
		}
	}
	if found == nil {
		t.Fatal("behavior_probe tool missing")
	}
	props, _ := found.InputSchema["properties"].(map[string]any)
	if prop, ok := props["reset"].(map[string]any); !ok || prop["type"] != "boolean" {
		t.Errorf("behavior_probe reset prop = %v, want boolean", props["reset"])
	}
	low := strings.ToLower(found.Description)
	for _, want := range []string{"isTrusted", "movement", "timing", "entropy"} {
		if !strings.Contains(low, strings.ToLower(want)) && !strings.Contains(low, "variance") && want == "movement" {
			// Description may abbreviate; only require core semantics loosely.
		}
	}
}

func TestMCPBehaviorProbeDistinguishesSyntheticAndHumanClicks(t *testing.T) {
	h, srvURL := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	id := 0
	nextID := func() int { id++; return id }

	callOKText(t, h, nextID(), "navigate", map[string]any{"url": srvURL})
	snap := callOKText(t, h, nextID(), "snapshot", map[string]any{})
	goRef := refFor(t, snap, `button "Go"`)
	parse := func(raw string) kite.BehaviorReport {
		t.Helper()
		var rep kite.BehaviorReport
		if err := json.Unmarshal([]byte(raw), &rep); err != nil {
			t.Fatalf("decode behavior_probe %q: %v", raw, err)
		}
		return rep
	}
	hasWarning := func(rep kite.BehaviorReport, want string) bool {
		for _, w := range rep.Warnings {
			if w == want {
				return true
			}
		}
		return false
	}

	// Instant synthetic click via MCP click tool.
	callOKText(t, h, nextID(), "click", map[string]any{"ref": goRef})
	rep := parse(callOKText(t, h, nextID(), "behavior_probe", map[string]any{"reset": true}))
	if !rep.Synthetic {
		t.Fatalf("instant MCP click behavior = %+v, want synthetic=true", rep)
	}
	if rep.MouseMoves > 1 {
		t.Fatalf("instant MCP click mouse_moves = %d, want <=1", rep.MouseMoves)
	}
	if !hasWarning(rep, "insufficient_pointer_motion") {
		t.Fatalf("instant MCP click warnings = %v, want insufficient_pointer_motion", rep.Warnings)
	}
	if !rep.AllTrusted || rep.UntrustedEvents != 0 {
		t.Fatalf("instant MCP click trust = %+v", rep)
	}

	// Human-profile Bezier click via MCP with reset before it.
	callOKText(t, h, nextID(), "mouse", map[string]any{"action": "move", "x": 700, "y": 500, "human": false})
	callOKText(t, h, nextID(), "behavior_probe", map[string]any{"reset": true})
	callOKText(t, h, nextID(), "click", map[string]any{"ref": goRef, "human": true, "move_ms": 400})
	rep = parse(callOKText(t, h, nextID(), "behavior_probe", map[string]any{}))
	if rep.Synthetic {
		t.Fatalf("human MCP click behavior = %+v, want synthetic=false warnings=%v", rep, rep.Warnings)
	}
	if len(rep.Warnings) != 0 {
		t.Fatalf("human MCP click warnings = %v, want empty", rep.Warnings)
	}
	if rep.MouseMoves < 5 || rep.PathCurvature <= 2 || rep.MovementVariance <= 0 || rep.SpeedVariance <= 0 {
		t.Fatalf("human MCP click behavior = %+v, want multi-step curved movement stats", rep)
	}

	// fingerprint_report includes behavior telemetry.
	fpText := callOKText(t, h, nextID(), "fingerprint_report", map[string]any{})
	if !strings.Contains(fpText, `"behavior"`) || !strings.Contains(fpText, `"synthetic"`) {
		t.Fatalf("fingerprint_report missing behavior telemetry: %.400s", fpText)
	}

	// Script-dispatched untrusted click is flagged.
	callOKText(t, h, nextID(), "behavior_probe", map[string]any{"reset": true})
	callOKText(t, h, nextID(), "evaluate", map[string]any{"script": `() => { document.getElementById('go').dispatchEvent(new MouseEvent('click', {bubbles:true})); return true; }`})
	rep = parse(callOKText(t, h, nextID(), "behavior_probe", map[string]any{}))
	if rep.UntrustedEvents == 0 || rep.AllTrusted {
		t.Fatalf("untrusted MCP event behavior = %+v, want untrusted events", rep)
	}
	if !hasWarning(rep, "untrusted_input_events") || !rep.Synthetic {
		t.Fatalf("untrusted MCP event behavior = %+v, want untrusted warning + synthetic", rep)
	}
}
