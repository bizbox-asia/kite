package kite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// evalCallCount counts Runtime.evaluate calls issued through evalInSessionContext.
// Tests use it to verify roundtrip optimizations.
var evalCallCount atomic.Int64

// mutTimeProbeScript returns the mutation counter, document URL, document time
// origin (unique per document, so same-URL reloads are not mistaken for the
// same document), and whether refs exist.
const mutTimeProbeScript = `({n: window.__kite_mut ? window.__kite_mut.n : -1, u: location.href, t: (typeof performance !== 'undefined' && performance.timeOrigin) || 0, r: Boolean(window.__kite_refs)})`

type mutProbe struct {
	N int64   `json:"n"`
	U string  `json:"u"`
	T float64 `json:"t"`
	R bool    `json:"r"`
}

func (p *Page) probeMutState(ctx context.Context, frameWorld string) (mutProbe, bool) {
	var v Value
	var err error
	if frameWorld != "" {
		v, err = p.evalReadOnlyInFrame(ctx, frameWorld, mutTimeProbeScript)
	} else {
		v, err = p.evalInternal(ctx, mutTimeProbeScript)
	}
	if err != nil {
		return mutProbe{}, false
	}
	var st mutProbe
	if err := v.Unmarshal(&st); err != nil {
		return mutProbe{}, false
	}
	return st, true
}

func (m mutProbe) matches(mut int64, lastTime float64) bool {
	return m.N >= 0 && m.N == mut && sameTimeOrigin(m.T, lastTime)
}

func (m mutProbe) matchesURL(mut int64, lastTime float64, url string) bool {
	return m.matches(mut, lastTime) && m.U == url
}

// sameTimeOrigin reports whether two document time origins refer to the same
// document. A zero value (unsupported) only matches another zero.
func sameTimeOrigin(a, b float64) bool {
	if a == 0 || b == 0 {
		return a == b
	}
	return math.Abs(a-b) < 1e-6
}

type evalParams struct {
	Expression    string `json:"expression"`
	ContextID     int    `json:"contextId,omitempty"`
	ReturnByValue bool   `json:"returnByValue"`
	AwaitPromise  bool   `json:"awaitPromise"`
}

func (p *Page) releaseObject(objectID string) {
	p.releaseObjectInSession(p.SessionID, objectID)
}

func (p *Page) releaseObjectInSession(sessionID, objectID string) {
	if objectID == "" || p.closed.Load() {
		return
	}
	if sessionID == "" {
		sessionID = p.SessionID
	}
	rCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = p.b.conn.Call(rCtx, sessionID, "Runtime.releaseObject", map[string]any{"objectId": objectID}, nil)
}

func (p *Page) resetIsolatedWorld() {
	p.worldMu.Lock()
	p.isolatedWorldID = 0
	p.mainFrameID = ""
	p.frameWorlds = nil
	p.rtHelpers = nil
	p.worldMu.Unlock()
}

func (p *Page) hasRuntimeHelper(name string) bool {
	p.worldMu.Lock()
	defer p.worldMu.Unlock()
	return p.rtHelpers[name]
}

func (p *Page) setRuntimeHelper(name string, ok bool) {
	p.worldMu.Lock()
	if ok {
		if p.rtHelpers == nil {
			p.rtHelpers = make(map[string]bool, 4)
		}
		p.rtHelpers[name] = true
	} else {
		delete(p.rtHelpers, name)
	}
	p.worldMu.Unlock()
}

// evalRuntimeHelper caches fnExpr on window.__kite_rt[name] inside the page's
// isolated world so repeated calls (Read, Extract) only send a tiny invocation
// instead of re-sending and re-parsing multi-KB JS scripts over CDP.
func (p *Page) evalRuntimeHelper(ctx context.Context, frame, name, fnExpr string, arg any) (Value, error) {
	if frame != "" && frame != "main" {
		return p.evalReadOnlyInFrame(ctx, frame, fnExpr, arg)
	}
	qName := strconv.Quote(name)
	if p.hasRuntimeHelper(name) {
		invoke := "(arg) => { const fn = window.__kite_rt && window.__kite_rt[" + qName + "]; if (!fn) throw new Error('kite_rt_miss'); return fn(arg); }"
		v, err := p.evalInternal(ctx, invoke, arg)
		if err == nil {
			return v, nil
		}
		if !strings.Contains(err.Error(), "kite_rt_miss") && !isStaleContextError(err) {
			return Value{}, err
		}
		p.setRuntimeHelper(name, false)
	}
	install := "(arg) => { window.__kite_rt = window.__kite_rt || {}; const fn = " + fnExpr + "; window.__kite_rt[" + qName + "] = fn; return fn(arg); }"
	v, err := p.evalInternal(ctx, install, arg)
	if err == nil {
		p.setRuntimeHelper(name, true)
	}
	return v, err
}

func (p *Page) ensureIsolatedWorld(ctx context.Context) (int, error) {
	p.worldMu.Lock()
	defer p.worldMu.Unlock()
	if p.isolatedWorldID != 0 {
		return p.isolatedWorldID, nil
	}
	if p.mainFrameID == "" {
		var tree struct {
			FrameTree struct {
				Frame struct {
					ID string `json:"id"`
				} `json:"frame"`
			} `json:"frameTree"`
		}
		if err := p.b.conn.Call(ctx, p.SessionID, "Page.getFrameTree", nil, &tree); err != nil {
			return 0, err
		}
		p.mainFrameID = tree.FrameTree.Frame.ID
	}
	var world struct {
		ExecutionContextID int `json:"executionContextId"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Page.createIsolatedWorld", map[string]any{
		"frameId":             p.mainFrameID,
		"worldName":           "",
		"grantUniveralAccess": true,
	}, &world); err != nil {
		return 0, err
	}
	p.isolatedWorldID = world.ExecutionContextID
	mutExpr, err := buildExpr(mutationScript, nil)
	if err == nil {
		_ = p.b.conn.Call(ctx, p.SessionID, "Runtime.evaluate", evalParams{
			Expression:    mutExpr,
			ContextID:     p.isolatedWorldID,
			ReturnByValue: true,
			AwaitPromise:  true,
		}, nil)
	}
	return p.isolatedWorldID, nil
}

// Eval runs a JavaScript expression in the page's main world. A function
// expression is invoked with args, e.g. Eval(ctx, "k => k + 1", 1).
func (p *Page) Eval(ctx context.Context, script string, args ...any) (Value, error) {
	v, err := p.evalInContext(ctx, 0, script, args...)
	if err == nil {
		p.invalidateCache()
	}
	return v, err
}

func (p *Page) evalMainReadOnly(ctx context.Context, script string, args ...any) (Value, error) {
	return p.evalInContext(ctx, 0, script, args...)
}

// resolveFrameTarget finds the CDP session and frame id backing a "f1"-style
// frame ref without creating an execution context.
func (p *Page) resolveFrameTarget(ctx context.Context, frame string) (string, string, bool, error) {
	if p.closed.Load() {
		return "", "", false, ErrPageClosed
	}
	frames, err := p.Frames(ctx)
	if err != nil {
		return "", "", false, err
	}
	var info *FrameInfo
	for i := range frames {
		if frames[i].Ref == frame {
			info = &frames[i]
			break
		}
	}
	if info == nil {
		return "", "", false, fmt.Errorf("evaluate: frame %q not found (run list_frames)", frame)
	}
	worldID, err := p.ensureIsolatedWorld(ctx)
	if err != nil {
		return "", "", false, err
	}
	var objRes struct {
		Result struct {
			ObjectID string `json:"objectId"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Runtime.evaluate", map[string]any{
		"expression":    fmt.Sprintf(`window.__kite_frames && window.__kite_frames[%q]`, frame),
		"contextId":     worldID,
		"returnByValue": false,
	}, &objRes); err != nil {
		return "", "", false, err
	}
	if objRes.ExceptionDetails != nil || objRes.Result.ObjectID == "" {
		return "", "", false, fmt.Errorf("evaluate: frame %q not found", frame)
	}
	defer p.releaseObject(objRes.Result.ObjectID)
	var desc struct {
		Node struct {
			FrameID string `json:"frameId"`
		} `json:"node"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "DOM.describeNode", map[string]any{
		"objectId": objRes.Result.ObjectID,
	}, &desc); err != nil {
		return "", "", false, err
	}
	if desc.Node.FrameID == "" {
		return "", "", false, fmt.Errorf("evaluate: frame %q has no frame id", frame)
	}
	targetSession := p.SessionID
	if childSess := p.b.sessionForTarget(desc.Node.FrameID); childSess != "" {
		targetSession = childSess
	}
	return targetSession, desc.Node.FrameID, info.SameOrigin, nil
}

func (p *Page) resolveFrameSessionAndWorld(ctx context.Context, frame string) (string, int, error) {
	targetSession, frameID, _, err := p.resolveFrameTarget(ctx, frame)
	if err != nil {
		return "", 0, err
	}
	cacheKey := targetSession + ":" + frameID
	p.worldMu.Lock()
	if p.frameWorlds != nil {
		if cid := p.frameWorlds[cacheKey]; cid != 0 {
			p.worldMu.Unlock()
			return targetSession, cid, nil
		}
	}
	p.worldMu.Unlock()

	var childWorld struct {
		ExecutionContextID int `json:"executionContextId"`
	}
	if err := p.b.conn.Call(ctx, targetSession, "Page.createIsolatedWorld", map[string]any{
		"frameId":             frameID,
		"worldName":           "",
		"grantUniveralAccess": true,
	}, &childWorld); err != nil {
		return "", 0, err
	}
	p.worldMu.Lock()
	if p.frameWorlds == nil {
		p.frameWorlds = map[string]int{}
	}
	p.frameWorlds[cacheKey] = childWorld.ExecutionContextID
	p.worldMu.Unlock()
	// Install the mutation observer in the frame world so Snapshot/Read cache
	// validation can use the frame's own mutation counter and timeOrigin.
	if mutExpr, mErr := buildExpr(mutationScript, nil); mErr == nil {
		_ = p.b.conn.Call(ctx, targetSession, "Runtime.evaluate", evalParams{
			Expression:    mutExpr,
			ContextID:     childWorld.ExecutionContextID,
			ReturnByValue: true,
			AwaitPromise:  true,
		}, nil)
	}
	return targetSession, childWorld.ExecutionContextID, nil
}

func (p *Page) invalidateFrameWorlds(frameID string) {
	p.worldMu.Lock()
	defer p.worldMu.Unlock()
	if p.frameWorlds == nil {
		return
	}
	if frameID == "" {
		p.frameWorlds = nil
		return
	}
	suffix := ":" + frameID
	for k := range p.frameWorlds {
		if strings.HasSuffix(k, suffix) {
			delete(p.frameWorlds, k)
		}
	}
}

func isStaleContextError(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "cannot find context") ||
		strings.Contains(lower, "execution context was destroyed") ||
		strings.Contains(lower, "context was destroyed")
}

func (p *Page) evalReadOnlyInFrame(ctx context.Context, frame, script string, args ...any) (Value, error) {
	if frame == "" || frame == "main" {
		return p.evalInternal(ctx, script, args...)
	}
	targetSession, contextID, err := p.resolveFrameSessionAndWorld(ctx, frame)
	if err != nil {
		return Value{}, err
	}
	v, err := p.evalInSessionContext(ctx, targetSession, contextID, script, args...)
	if err != nil && isStaleContextError(err) {
		p.invalidateFrameWorlds("")
		targetSession, contextID, rErr := p.resolveFrameSessionAndWorld(ctx, frame)
		if rErr != nil {
			return Value{}, rErr
		}
		return p.evalInSessionContext(ctx, targetSession, contextID, script, args...)
	}
	return v, err
}

// ref from Frames ("main", "f1", ...). Use "main" or an empty frame to
// evaluate in the page's main world.
func (p *Page) EvalInFrame(ctx context.Context, frame, script string, args ...any) (Value, error) {
	if frame == "" || frame == "main" {
		return p.Eval(ctx, script, args...)
	}
	if p.closed.Load() {
		return Value{}, ErrPageClosed
	}
	targetSession, contextID, err := p.resolveFrameSessionAndWorld(ctx, frame)
	if err != nil {
		return Value{}, err
	}
	v, err := p.evalInSessionContext(ctx, targetSession, contextID, script, args...)
	if err != nil && isStaleContextError(err) {
		p.invalidateFrameWorlds("")
		targetSession, contextID, err = p.resolveFrameSessionAndWorld(ctx, frame)
		if err != nil {
			return Value{}, err
		}
		v, err = p.evalInSessionContext(ctx, targetSession, contextID, script, args...)
	}
	if err != nil {
		return Value{}, err
	}
	p.invalidateCache()
	return v, nil
}

// EvalWithFrame is an alias for EvalInFrame.
func (p *Page) EvalWithFrame(ctx context.Context, frame, script string, args ...any) (Value, error) {
	return p.EvalInFrame(ctx, frame, script, args...)
}

func (p *Page) evalInternal(ctx context.Context, script string, args ...any) (Value, error) {
	worldID, err := p.ensureIsolatedWorld(ctx)
	if err != nil {
		return Value{}, err
	}
	v, err := p.evalInContext(ctx, worldID, script, args...)
	if err != nil && isStaleContextError(err) {
		p.resetIsolatedWorld()
		worldID, wErr := p.ensureIsolatedWorld(ctx)
		if wErr != nil {
			return Value{}, err
		}
		return p.evalInContext(ctx, worldID, script, args...)
	}
	return v, err
}

func (p *Page) evalInContext(ctx context.Context, contextID int, script string, args ...any) (Value, error) {
	return p.evalInSessionContext(ctx, p.SessionID, contextID, script, args...)
}

func (p *Page) evalInSessionContext(ctx context.Context, sessionID string, contextID int, script string, args ...any) (Value, error) {
	if p.closed.Load() {
		return Value{}, ErrPageClosed
	}
	expr, err := buildExpr(script, args)
	if err != nil {
		return Value{}, err
	}
	var res struct {
		Result           rawObject `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	params := evalParams{
		Expression:    expr,
		ContextID:     contextID,
		ReturnByValue: true,
		AwaitPromise:  true,
	}
	evalCallCount.Add(1)
	if err := p.b.conn.Call(ctx, sessionID, "Runtime.evaluate", params, &res); err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			termCtx, termCancel := context.WithTimeout(context.Background(), time.Second)
			_ = p.b.conn.Call(termCtx, p.SessionID, "Runtime.terminateExecution", nil, nil)
			termCancel()
		}
		return Value{}, err
	}
	if res.ExceptionDetails != nil {
		msg := res.ExceptionDetails.Text
		if res.ExceptionDetails.Exception != nil && res.ExceptionDetails.Exception.Description != "" {
			msg = res.ExceptionDetails.Exception.Description
		}
		return Value{}, fmt.Errorf("eval exception: %s", msg)
	}
	return Value{raw: res.Result.Value}, nil
}

// EvalTask is one script in an EvalBatch.
type EvalTask struct {
	Script string
	Args   []any
}

// BatchResult is one EvalBatch outcome.
type BatchResult struct {
	OK    bool            `json:"ok"`
	Value json.RawMessage `json:"value"`
	Error string          `json:"error"`
}

// Result returns the value as a Value.
func (r BatchResult) Result() Value { return Value{raw: r.Value} }

// EvalBatch runs many scripts in one protocol roundtrip. Each task is isolated
// with try/catch, so one failure does not abort the rest.
func (p *Page) EvalBatch(ctx context.Context, tasks ...EvalTask) ([]BatchResult, error) {
	if p.closed.Load() {
		return nil, ErrPageClosed
	}
	if len(tasks) == 0 {
		return nil, nil
	}
	var expr strings.Builder
	expr.WriteString("(() => { const r = [];")
	for _, task := range tasks {
		inner, err := buildExpr(task.Script, task.Args)
		if err != nil {
			return nil, err
		}
		expr.WriteString(" try { r.push({ ok: true, value: (")
		expr.WriteString(inner)
		expr.WriteString(") }); } catch (e) { r.push({ ok: false, error: String(e) }); }")
	}
	expr.WriteString(" return r; })()")

	var res struct {
		Result           rawObject `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	params := evalParams{Expression: expr.String(), ReturnByValue: true, AwaitPromise: true}
	if err := p.b.conn.Call(ctx, p.SessionID, "Runtime.evaluate", params, &res); err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			termCtx, termCancel := context.WithTimeout(context.Background(), time.Second)
			_ = p.b.conn.Call(termCtx, p.SessionID, "Runtime.terminateExecution", nil, nil)
			termCancel()
		}
		return nil, err
	}
	if res.ExceptionDetails != nil {
		msg := res.ExceptionDetails.Text
		if res.ExceptionDetails.Exception != nil && res.ExceptionDetails.Exception.Description != "" {
			msg = res.ExceptionDetails.Exception.Description
		}
		return nil, fmt.Errorf("eval batch exception: %s", msg)
	}
	var out []BatchResult
	if err := json.Unmarshal(res.Result.Value, &out); err != nil {
		return nil, err
	}
	p.invalidateCache()
	return out, nil
}

// EvalWithRef resolves ref to its live DOM element and invokes script (a
// function taking the element as its first argument, followed by args).
func (p *Page) EvalWithRef(ctx context.Context, ref, script string, args ...any) (Value, error) {
	if p.closed.Load() {
		return Value{}, ErrPageClosed
	}
	if err := p.checkRefGen(ref); err != nil {
		return Value{}, err
	}
	targetSession, worldID, err := p.refEvalTarget(ctx, ref)
	if err != nil {
		return Value{}, err
	}
	var objRes struct {
		Result struct {
			ObjectID string `json:"objectId"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := p.b.conn.Call(ctx, targetSession, "Runtime.evaluate", map[string]any{
		"expression":    fmt.Sprintf(`window.__kite_refs && window.__kite_refs[%q]`, ref),
		"contextId":     worldID,
		"returnByValue": false,
	}, &objRes); err != nil {
		return Value{}, err
	}
	if objRes.ExceptionDetails != nil || objRes.Result.ObjectID == "" {
		return Value{}, ErrUnknownRef
	}
	defer p.releaseObjectInSession(targetSession, objRes.Result.ObjectID)
	var desc struct {
		Node struct {
			BackendNodeID int `json:"backendNodeId"`
		} `json:"node"`
	}
	if err := p.b.conn.Call(ctx, targetSession, "DOM.describeNode", map[string]any{
		"objectId": objRes.Result.ObjectID,
	}, &desc); err != nil {
		return Value{}, err
	}
	var resolved struct {
		Object struct {
			ObjectID string `json:"objectId"`
		} `json:"object"`
	}
	if err := p.b.conn.Call(ctx, targetSession, "DOM.resolveNode", map[string]any{
		"backendNodeId": desc.Node.BackendNodeID,
	}, &resolved); err != nil {
		return Value{}, err
	}
	targetObjID := resolved.Object.ObjectID
	if targetObjID == "" {
		return Value{}, ErrUnknownRef
	}
	defer p.releaseObjectInSession(targetSession, targetObjID)
	callArgs := make([]map[string]any, 0, len(args))
	for _, a := range args {
		callArgs = append(callArgs, map[string]any{"value": a})
	}
	var callRes struct {
		Result           rawObject `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	fn := strings.TrimSpace(script)
	if !isFuncExpr(fn) {
		fn = "function() { return (" + fn + "); }"
	} else {
		fn = "function(...args) { return (" + fn + ")(this, ...args); }"
	}
	if err := p.b.conn.Call(ctx, targetSession, "Runtime.callFunctionOn", map[string]any{
		"objectId":            targetObjID,
		"functionDeclaration": fn,
		"arguments":           callArgs,
		"returnByValue":       true,
		"awaitPromise":        true,
	}, &callRes); err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			termCtx, termCancel := context.WithTimeout(context.Background(), time.Second)
			_ = p.b.conn.Call(termCtx, targetSession, "Runtime.terminateExecution", nil, nil)
			termCancel()
		}
		return Value{}, err
	}
	if callRes.ExceptionDetails != nil {
		msg := callRes.ExceptionDetails.Text
		if callRes.ExceptionDetails.Exception != nil && callRes.ExceptionDetails.Exception.Description != "" {
			msg = callRes.ExceptionDetails.Exception.Description
		}
		return Value{}, fmt.Errorf("eval exception: %s", msg)
	}
	p.invalidateCache()
	return Value{raw: callRes.Result.Value}, nil
}

// AXNode is one node of the accessibility tree.
type AXNode struct {
	NodeID   string   `json:"nodeId"`
	Ignored  bool     `json:"ignored"`
	Role     *AXValue `json:"role"`
	Name     *AXValue `json:"name"`
	ChildIDs []string `json:"childIds"`
}

// AXValue is a typed accessibility property.
type AXValue struct {
	Type  string `json:"type"`
	Value any    `json:"value,omitempty"`
}

// AXTree returns the full accessibility tree of the page.
func (p *Page) AXTree(ctx context.Context) ([]AXNode, error) {
	var res struct {
		Nodes []AXNode `json:"nodes"`
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Accessibility.getFullAXTree", map[string]any{}, &res); err != nil {
		return nil, err
	}
	return res.Nodes, nil
}

// Value is a JSON result from Eval.
type Value struct {
	raw json.RawMessage
}

// Raw returns the underlying JSON.
func (v Value) Raw() json.RawMessage { return v.raw }

// Unmarshal decodes the value into out.
func (v Value) Unmarshal(out any) error {
	if len(v.raw) == 0 {
		return nil
	}
	return json.Unmarshal(v.raw, out)
}

// String returns the string form of the value.
func (v Value) String() string {
	var s string
	if err := v.Unmarshal(&s); err == nil {
		return s
	}
	return strings.TrimSpace(string(v.raw))
}

// Int returns the value as an int64.
func (v Value) Int() (int64, error) {
	var n int64
	err := v.Unmarshal(&n)
	return n, err
}

type rawObject struct {
	Value json.RawMessage `json:"value"`
}

func isFuncExpr(s string) bool {
	// Skip leading ASCII whitespace.
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	s = s[i:]
	if len(s) == 0 {
		return false
	}
	if strings.HasPrefix(s, "async") && len(s) > 5 && (s[5] == ' ' || s[5] == '\t' || s[5] == '\n' || s[5] == '\r') {
		j := 5
		for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
			j++
		}
		s = s[j:]
	}
	if strings.HasPrefix(s, "function") {
		if len(s) == 8 {
			return true
		}
		c := s[8]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '$') {
			return true
		}
	}
	// Check arrow function: optional '(' params ')' '=>' or ident '=>'.
	j := 0
	if s[0] == '(' {
		depth := 1
		j = 1
		for j < len(s) && depth > 0 {
			switch s[j] {
			case '(':
				depth++
			case ')':
				depth--
			}
			j++
		}
		if depth != 0 {
			return false
		}
	} else {
		for j < len(s) {
			c := s[j]
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '$') {
				break
			}
			j++
		}
	}
	for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
		j++
	}
	return j+1 < len(s) && s[j] == '=' && s[j+1] == '>'
}

func buildExpr(script string, args []any) (string, error) {
	if len(args) == 0 && !isFuncExpr(script) {
		return script, nil
	}
	var b strings.Builder
	b.Grow(len(script) + len(args)*16 + 4)
	b.WriteByte('(')
	b.WriteString(script)
	if strings.Contains(script, "//") {
		b.WriteString("\n)(")
	} else {
		b.WriteString(")(")
	}
	for i, a := range args {
		if i > 0 {
			b.WriteByte(',')
		}
		raw, err := json.Marshal(a)
		if err != nil {
			return "", fmt.Errorf("marshal arg %d: %w", i, err)
		}
		b.Write(raw)
	}
	b.WriteByte(')')
	return b.String(), nil
}

const mutationScript = `(() => {
  if (window.__kite_mut) return;
  const st = { n: 0, last: Date.now() };
  window.__kite_mut = st;
  const bump = () => { st.n++; st.last = Date.now(); };
  try {
    new MutationObserver(bump).observe(document, { subtree: true, childList: true, attributes: true, characterData: true });
  } catch (e) {}
  document.addEventListener('DOMContentLoaded', bump, true);
  window.addEventListener('load', bump, true);
})();`
