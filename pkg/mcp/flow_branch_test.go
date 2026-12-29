package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func flowBranchFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><title>Sign in</title></head><body>
<form action="/login"><input type="email" name="email"><input type="password" name="password"><button>Sign in</button></form>
</body></html>`)
	})
	mux.HandleFunc("/clean", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><head><title>Home</title></head><body>
<h1>Welcome</h1><p>`+strings.Repeat("Real content. ", 20)+`</p><a href="/next">Next</a></body></html>`)
	})
	mux.HandleFunc("/expr", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><html><body>
<div class="prod"><span class="name">Widget</span></div></body></html>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestRunFlowConditionalBranchOnDiagnoseState(t *testing.T) {
	srv := flowBranchFixture(t)
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()

	runBranchFlow := func(baseURL string, id int, marker string) {
		t.Helper()
		callOKText(t, h, id, "navigate", map[string]any{"url": baseURL})
		callOKText(t, h, id+1, "evaluate", map[string]any{"script": "window.__branch = ''; true"})
		resp := h.call(id+2, "run_flow", map[string]any{
			"steps": []any{
				map[string]any{"tool": "diagnose", "args": map[string]any{}},
				map[string]any{
					"if": map[string]any{
						"source": "steps.0.state",
						"op":     "equals",
						"value":  "login_required",
					},
					"then": []any{map[string]any{
						"tool": "evaluate",
						"args": map[string]any{"script": fmt.Sprintf("window.__branch = '%s-then'; 'then-result'", marker)},
					}},
					"else": []any{map[string]any{
						"tool": "evaluate",
						"args": map[string]any{"script": fmt.Sprintf("window.__branch = '%s-else'; 'else-result'", marker)},
					}},
				},
				map[string]any{"tool": "evaluate", "args": map[string]any{"script": "window.__after_branch = true; 'after'"}},
			},
		})
		out := decodeFlowOutput(t, h, resp)
		steps, _ := out["steps"].([]any)
		foundThen := false
		foundElse := false
		for _, raw := range steps {
			sr, _ := raw.(map[string]any)
			txt, _ := sr["text"].(string)
			if strings.Contains(txt, "then-result") {
				foundThen = true
			}
			if strings.Contains(txt, "else-result") {
				foundElse = true
			}
		}
		if marker == "login" {
			if !foundThen || foundElse {
				t.Fatalf("login flow steps = %+v, want then executed only", steps)
			}
		} else {
			if !foundElse || foundThen {
				t.Fatalf("clean flow steps = %+v, want else executed only", steps)
			}
		}
		if got := callOKText(t, h, id+3, "evaluate", map[string]any{"script": "String(window.__after_branch)"}); got != "true" {
			t.Fatalf("flow did not continue after branch: %q", got)
		}
	}

	runBranchFlow(srv.URL+"/login", 1, "login")
	if got := callOKText(t, h, 5, "evaluate", map[string]any{"script": "String(window.__branch)"}); got != "login-then" {
		t.Fatalf("login branch marker = %q, want login-then", got)
	}

	runBranchFlow(srv.URL+"/clean", 10, "clean")
	if got := callOKText(t, h, 15, "evaluate", map[string]any{"script": "String(window.__branch)"}); got != "clean-else" {
		t.Fatalf("clean branch marker = %q, want clean-else", got)
	}
}

func TestRunFlowConditionalBranchOperatorsOnExtractOutput(t *testing.T) {
	srv := flowBranchFixture(t)
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/expr"})

	record := func(op string) map[string]any {
		return map[string]any{
			"tool": "evaluate",
			"args": map[string]any{"script": fmt.Sprintf("window.__hits = (window.__hits || []).concat('%s'); 'hit-%s'", op, op)},
		}
	}
	check := func(cond map[string]any, marker string) map[string]any {
		return map[string]any{
			"if":   cond,
			"then": []any{record(marker)},
		}
	}
	resp := h.call(2, "run_flow", map[string]any{
		"steps": []any{
			map[string]any{"tool": "evaluate", "args": map[string]any{"script": "window.__hits = []; true"}},
			map[string]any{"tool": "extract", "args": map[string]any{
				"mode":     "schema",
				"selector": ".prod",
				"fields":   map[string]any{"name": map[string]any{"selector": ".name"}},
			}},
			check(map[string]any{"field": "steps.1.items[0].name", "equals": "Widget"}, "equals"),
			check(map[string]any{"source": "steps.1.items[0].name", "contains": "Wid"}, "contains"),
			check(map[string]any{"source": "steps.1.items[0].name", "exists": true}, "exists"),
			check(map[string]any{"source": "steps.1.items[0].missing", "exists": false}, "missing_exists_false"),
			check(map[string]any{"ref": "steps.1.items[0].name", "state_in": []any{"Sprocket", "Widget"}}, "state_in"),
		},
	})
	decodeFlowOutput(t, h, resp)
	got := callOKText(t, h, 3, "evaluate", map[string]any{"script": "JSON.stringify(window.__hits)"})
	want := `["equals","contains","exists","missing_exists_false","state_in"]`
	if got != want {
		t.Fatalf("predicate hits = %s, want %s", got, want)
	}
}

func TestRunFlowConditionalBranchOnURLAndDiagnoseSources(t *testing.T) {
	srv := flowBranchFixture(t)
	h, _ := newHarnessWith(t, Options{OutputDir: t.TempDir()})
	defer h.stop()
	h.initialize()
	callOKText(t, h, 1, "navigate", map[string]any{"url": srv.URL + "/login"})
	callOKText(t, h, 2, "evaluate", map[string]any{"script": "window.__flags = []; true"})

	flag := func(name string) map[string]any {
		return map[string]any{
			"tool": "evaluate",
			"args": map[string]any{"script": fmt.Sprintf("window.__flags.push('%s'); 'ok'", name)},
		}
	}
	wrap := func(steps ...map[string]any) []any {
		out := make([]any, len(steps))
		for i, st := range steps {
			out[i] = st
		}
		return out
	}
	resp := h.call(3, "run_flow", map[string]any{
		"steps": []any{
			map[string]any{
				"if": map[string]any{
					"source": "url",
					"op":     "contains",
					"value":  "/login",
				},
				"then": wrap(flag("url_then")),
				"else": wrap(flag("url_else")),
			},
			map[string]any{
				"if": map[string]any{
					"source":   "diagnose",
					"state_in": []any{"login_required", "challenge"},
				},
				"then": wrap(flag("diag_then")),
				"else": wrap(flag("diag_else")),
			},
			map[string]any{
				"if": map[string]any{
					"source": "diagnose.state",
					"equals": "ok",
				},
				"then": wrap(flag("state_ok")),
				"else": wrap(flag("state_not_ok")),
			},
		},
	})
	decodeFlowOutput(t, h, resp)
	got := callOKText(t, h, 4, "evaluate", map[string]any{"script": "JSON.stringify(window.__flags)"})
	want := `["url_then","diag_then","state_not_ok"]`
	if got != want {
		t.Fatalf("dynamic source flags = %s, want %s", got, want)
	}
}

func TestRunFlowConditionalBranchDryRunValidation(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir(), Stderr: io.Discard})
	defer func() { _ = s.Close() }()

	validRes, rpcErr := s.callTool(context.Background(), "run_flow", map[string]any{
		"dry_run": true,
		"steps": []any{
			map[string]any{"tool": "evaluate", "args": map[string]any{"script": "1+1"}},
			map[string]any{
				"if": map[string]any{
					"source": "steps.0.text",
					"op":     "equals",
					"value":  "2",
				},
				"then": []any{
					map[string]any{"tool": "evaluate", "args": map[string]any{"script": "window.__a = 1; true"}},
				},
				"else": []any{
					map[string]any{"tool": "evaluate", "args": map[string]any{"script": "window.__a = 2; true"}},
				},
			},
		},
	})
	if rpcErr != nil {
		t.Fatalf("rpcErr = %v", rpcErr)
	}
	preview := dryRunPreviewMap(t, validRes)
	if preview["valid"] != true {
		t.Fatalf("valid branch plan reported invalid: %+v", preview)
	}

	invalidRes, rpcErr := s.callTool(context.Background(), "run_flow", map[string]any{
		"dry_run": true,
		"steps": []any{
			map[string]any{
				"if": map[string]any{
					"source": "steps.5.state",
					"op":     "eval",
					"value":  "true",
				},
				"then": []any{
					map[string]any{"tool": "no_such_tool", "args": map[string]any{}},
				},
				"else": []any{},
			},
		},
	})
	if rpcErr != nil {
		t.Fatalf("rpcErr = %v", rpcErr)
	}
	preview = dryRunPreviewMap(t, invalidRes)
	if preview["valid"] != false {
		t.Fatalf("invalid branch plan reported valid: %+v", preview)
	}
	errs, _ := preview["errors"].([]any)
	var messages []string
	for _, raw := range errs {
		e, _ := raw.(map[string]any)
		msg, _ := e["message"].(string)
		messages = append(messages, msg)
	}
	joined := strings.Join(messages, " | ")
	for _, want := range []string{"condition", "eval", "no_such_tool"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("dry-run errors missing %q: %v", want, messages)
		}
	}
	if s.activeBrowser() != nil {
		t.Fatal("dry_run launched a browser")
	}
}

func TestRunFlowConditionalBranchSchema(t *testing.T) {
	defs := ToolDefs()
	var found *Tool
	for i := range defs {
		if defs[i].Name == "run_flow" {
			found = &defs[i]
			break
		}
	}
	if found == nil {
		t.Fatal("run_flow tool missing")
	}
	props, _ := found.InputSchema["properties"].(map[string]any)
	steps, _ := props["steps"].(map[string]any)
	items, _ := steps["items"].(map[string]any)
	stepProps, _ := items["properties"].(map[string]any)
	for _, key := range []string{"if", "then", "else"} {
		if stepProps[key] == nil {
			t.Fatalf("run_flow step schema missing %q", key)
		}
	}
	condSchema, _ := stepProps["if"].(map[string]any)
	condProps, _ := condSchema["properties"].(map[string]any)
	for _, key := range []string{"source", "op", "value", "equals", "contains", "exists", "state_in"} {
		if condProps[key] == nil {
			t.Errorf("run_flow branch condition schema missing %q", key)
		}
	}
	// Ensure the full run_flow tool schema accepts a branch step through validation.
	if err := validateToolArgs(*found, map[string]any{
		"steps": []any{
			map[string]any{
				"if": map[string]any{"source": "url", "op": "contains", "value": "/x"},
				"then": []any{map[string]any{
					"tool": "evaluate",
					"args": map[string]any{"script": "1+1"},
				}},
				"else": []any{},
			},
		},
	}); err != nil {
		t.Fatalf("run_flow schema rejected branch step: %v", err)
	}
	_ = json.Valid
}
