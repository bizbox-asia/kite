package kite

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ActOptions tunes Page.Act.
type ActOptions struct {
	Ref             string
	Value           string
	Expect          *ExpectOptions
	Timeout         time.Duration
	Snapshot        bool
	SnapshotOptions *SnapshotOptions
	DiffOnly        bool
	MaxChars        int
	Force           bool
	Exact           bool
	Human           *HumanOptions
}

// ActResult is the structured outcome of Page.Act.
type ActResult struct {
	Action               string           `json:"action"`
	Result               string           `json:"result"`
	ExpectOK             bool             `json:"expectOk"`
	HumanHandoffRequired bool             `json:"human_handoff_required"`
	BypassAttempted      bool             `json:"bypass_attempted"`
	BypassStatus         string           `json:"bypass_status,omitempty"`
	BypassProvider       string           `json:"bypass_provider,omitempty"`
	BypassAttempts       int              `json:"bypass_attempts,omitempty"`
	BypassLatencyMs      int64            `json:"bypass_latency_ms,omitempty"`
	BypassError          string           `json:"bypass_error,omitempty"`
	Challenge            *ChallengeReport `json:"challenge,omitempty"`
	Snapshot             string           `json:"snapshot,omitempty"`
	Diff                 string           `json:"diff,omitempty"`
	ConsoleErrors        []ConsoleEntry   `json:"consoleErrors,omitempty"`
	NetworkErrors        []NetworkEntry   `json:"networkErrors,omitempty"`
	Recovered            bool             `json:"recovered,omitempty"`
	OldRef               string           `json:"old_ref,omitempty"`
	NewRef               string           `json:"new_ref,omitempty"`
	SnapshotGeneration   uint64           `json:"snapshot_generation,omitempty"`
}

// Act performs one action, waits for the page to settle, optionally checks an
// expectation, captures a fresh snapshot, a diff against the previous snapshot
// cache and any newly observed console/network errors.
func (p *Page) Act(ctx context.Context, action string, opts ActOptions) (ActResult, error) {
	res := ActResult{Action: action}
	if p.closed.Load() {
		return res, ErrPageClosed
	}
	switch action {
	case "click", "fill", "press", "select", "check", "uncheck", "toggle", "choose":
	default:
		return res, fmt.Errorf("act %q: unknown action (want click, fill, press, select, check, uncheck, toggle or choose)", action)
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	before, hasBefore := p.cachedNodesCopy()
	seqBefore := p.b.LatestSeq()

	switch action {
	case "click":
		if opts.Ref == "" {
			return res, fmt.Errorf("act click: ref is required")
		}
		if err := p.ClickWith(ctx, opts.Ref, ClickOptions{Force: opts.Force, Human: opts.Human}, timeout); err != nil {
			return res, fmt.Errorf("act click: %w", err)
		}
		res.Result = "Clicked " + opts.Ref
	case "fill":
		if opts.Ref == "" {
			return res, fmt.Errorf("act fill: ref is required")
		}
		if err := p.FillWith(ctx, opts.Ref, opts.Value, opts.Human, timeout); err != nil {
			return res, fmt.Errorf("act fill: %w", err)
		}
		res.Result = "Filled " + opts.Ref
	case "press":
		if opts.Value == "" {
			return res, fmt.Errorf("act press: value (key) is required")
		}
		if opts.Ref != "" {
			if err := p.actionFocus(ctx, opts.Ref, false, timeout); err != nil {
				return res, fmt.Errorf("act press: %w", err)
			}
		}
		if err := p.Press(ctx, opts.Value); err != nil {
			return res, fmt.Errorf("act press: %w", err)
		}
		res.Result = "Pressed " + opts.Value
	case "select":
		if opts.Ref == "" {
			return res, fmt.Errorf("act select: ref is required")
		}
		selected, err := p.Select(ctx, opts.Ref, opts.Value)
		if err != nil {
			return res, fmt.Errorf("act select: %w", err)
		}
		raw, _ := json.Marshal(selected)
		res.Result = "Selected " + string(raw)
	case "choose":
		if opts.Ref == "" {
			return res, fmt.Errorf("act choose: ref is required")
		}
		if strings.TrimSpace(opts.Value) == "" {
			return res, fmt.Errorf("act choose: value is required")
		}
		chosen, err := p.chooseOption(ctx, opts, timeout)
		if err != nil {
			return res, fmt.Errorf("act choose: %w", err)
		}
		res.Result = "Chose " + chosen
	case "check", "uncheck", "toggle":
		if opts.Ref == "" {
			return res, fmt.Errorf("act %s: ref is required", action)
		}
		if err := p.checkRefGen(opts.Ref); err != nil {
			return res, fmt.Errorf("act %s: %w", action, err)
		}
		v, err := p.evalForRef(ctx, opts.Ref, `(ref) => {
			const el = window.__kite_refs && window.__kite_refs[ref];
			if (!el || !el.isConnected) return { found: false };
			const checked = Boolean(el.checked || el.getAttribute('aria-checked') === 'true');
			return { found: true, checked };
		}`, opts.Ref)
		if err != nil {
			return res, fmt.Errorf("act %s: %w", action, err)
		}
		var state struct {
			Found   bool `json:"found"`
			Checked bool `json:"checked"`
		}
		if err := v.Unmarshal(&state); err != nil {
			return res, fmt.Errorf("act %s: %w", action, err)
		}
		if !state.Found {
			return res, fmt.Errorf("act %s: %w", action, ErrUnknownRef)
		}
		needClick := action == "toggle" || (action == "check" && !state.Checked) || (action == "uncheck" && state.Checked)
		if needClick {
			if err := p.ClickWith(ctx, opts.Ref, ClickOptions{Force: opts.Force, Human: opts.Human}, timeout); err != nil {
				return res, fmt.Errorf("act %s: %w", action, err)
			}
			if action == "check" || action == "uncheck" {
				wantChecked := action == "check"
				v2, err2 := p.EvalWithRef(ctx, opts.Ref, `el => {
					const aria = el.getAttribute && el.getAttribute('aria-checked');
					if (aria === 'true') return true;
					if (aria === 'false') return false;
					return !!el.checked;
				}`)
				if err2 != nil {
					return res, fmt.Errorf("act %s: verify checked: %w", action, err2)
				}
				var gotChecked bool
				if err2 := v2.Unmarshal(&gotChecked); err2 != nil || gotChecked != wantChecked {
					return res, fmt.Errorf("act %s: element %s checked=%v, want %v", action, opts.Ref, gotChecked, wantChecked)
				}
			}
		}
		res.Result = strings.ToUpper(action[:1]) + action[1:] + "ed " + opts.Ref
		if action == "toggle" {
			res.Result = "Toggled " + opts.Ref
		}
	}

	p.waitActReady(ctx, timeout)

	if ch, err := p.HandleChallenge(ctx); err == nil {
		res.HumanHandoffRequired = ch.HumanHandoffRequired
		res.BypassAttempted = ch.BypassAttempted
		res.BypassStatus = ch.BypassStatus
		res.BypassProvider = ch.BypassProvider
		res.BypassAttempts = ch.BypassAttempts
		res.BypassLatencyMs = ch.BypassLatencyMs
		res.BypassError = ch.BypassError
		if ch.Detected {
			res.Challenge = &ch
		}
	}

	var expectErr error
	if opts.Expect != nil {
		exp := *opts.Expect
		expectTimeout := timeout
		if exp.Timeout > 0 {
			expectTimeout = exp.Timeout
		}
		// waitExpect polls on its own; clear Timeout so each Expect attempt is
		// a single non-blocking check instead of nested polling.
		exp.Timeout = 0
		expectErr = p.waitExpect(ctx, exp, expectTimeout)
	}
	res.ExpectOK = expectErr == nil

	if opts.Snapshot {
		var snapOpts []SnapshotOptions
		if opts.SnapshotOptions != nil {
			snapOpts = append(snapOpts, *opts.SnapshotOptions)
		}
		snap, err := p.Snapshot(ctx, snapOpts...)
		if err != nil {
			if expectErr != nil {
				return res, fmt.Errorf("act %s: expect failed: %w", action, expectErr)
			}
			return res, fmt.Errorf("act %s: snapshot: %w", action, err)
		}
		res.Diff = diffSnapshots(before, hasBefore, snap.Nodes)
		if !opts.DiffOnly || !hasBefore {
			res.Snapshot = snap.String()
			if opts.MaxChars > 0 {
				runes := []rune(res.Snapshot)
				if len(runes) > opts.MaxChars {
					res.Snapshot = string(runes[:opts.MaxChars]) + "…[truncated]"
				}
			}
		}
	}

	if !p.b.RuntimeEventsEnabled() {
		_ = p.CollectConsoleAndErrors(ctx)
	}
	res.ConsoleErrors = filterConsoleForPage(newConsoleErrors(p.b.ConsoleSince(seqBefore), 0), p)
	res.NetworkErrors = filterNetworkForPage(newNetworkErrors(p.b.NetworkSince(seqBefore), 0), p)

	if expectErr != nil {
		msg := fmt.Sprintf("act %s: expect failed: %v", action, expectErr)
		if res.Diff != "" {
			msg += "\n--- diff ---\n" + res.Diff
		}
		if res.Snapshot != "" {
			msg += "\n--- snapshot ---\n" + res.Snapshot
		}
		return res, fmt.Errorf("%s", msg)
	}
	return res, nil
}

func (p *Page) cachedNodesCopy() ([]Node, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.cache == nil {
		return nil, false
	}
	out := make([]Node, len(p.cacheNodes))
	for i := range p.cacheNodes {
		out[i] = p.cacheNodes[i].node
	}
	return out, true
}

func (p *Page) waitExpect(ctx context.Context, exp ExpectOptions, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		err := p.Expect(ctx, exp)
		if err == nil {
			return nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			return lastErr
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (p *Page) waitActReady(ctx context.Context, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return
		}
		callCtx, cancel := context.WithTimeout(ctx, remaining)
		err := p.waitNavigationReady(callCtx)
		cancel()
		if err == nil {
			return
		}
		if ctx.Err() != nil || time.Now().After(deadline) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func diffSnapshots(before []Node, hasBefore bool, after []Node) string {
	if !hasBefore {
		return ""
	}
	keyFor := func(nodes []Node) map[string]Node {
		occ := make(map[string]int, len(nodes))
		out := make(map[string]Node, len(nodes))
		for _, n := range nodes {
			if n.Ref == "" && n.Selector == "" && n.Name == "" {
				continue
			}
			base := n.Selector
			if base == "" {
				base = n.Role + "\x00" + n.Name
			}
			idx := occ[base]
			occ[base] = idx + 1
			k := fmt.Sprintf("%s\x00%d", base, idx)
			out[k] = n
		}
		return out
	}
	beforeMap := keyFor(before)
	afterMap := keyFor(after)
	occ := make(map[string]int, len(after))
	var lines []string
	for _, n := range after {
		if n.Ref == "" && n.Selector == "" && n.Name == "" {
			continue
		}
		base := n.Selector
		if base == "" {
			base = n.Role + "\x00" + n.Name
		}
		idx := occ[base]
		occ[base] = idx + 1
		k := fmt.Sprintf("%s\x00%d", base, idx)
		old, ok := beforeMap[k]
		if !ok {
			lines = append(lines, "+ "+n.render())
			continue
		}
		if nodeState(old) != nodeState(n) {
			lines = append(lines, fmt.Sprintf("~ %s: %s -> %s", n.Ref, nodeState(old), nodeState(n)))
		}
	}
	occB := make(map[string]int, len(before))
	for _, n := range before {
		if n.Ref == "" && n.Selector == "" && n.Name == "" {
			continue
		}
		base := n.Selector
		if base == "" {
			base = n.Role + "\x00" + n.Name
		}
		idx := occB[base]
		occB[base] = idx + 1
		k := fmt.Sprintf("%s\x00%d", base, idx)
		if _, ok := afterMap[k]; !ok {
			lines = append(lines, "- "+n.render())
		}
	}
	return strings.Join(lines, "\n")
}

func nodeState(n Node) string {
	return fmt.Sprintf("value=%q checked=%v disabled=%v expanded=%v selected=%v pressed=%v required=%v invalid=%v",
		n.Value, n.Checked, n.Disabled, n.Expanded, n.Selected, n.Pressed, n.Required, n.Invalid)
}

func filterConsoleForPage(in []ConsoleEntry, p *Page) []ConsoleEntry {
	if p == nil {
		return in
	}
	var out []ConsoleEntry
	for _, e := range in {
		if e.TargetID != "" && p.TargetID != "" && e.TargetID != p.TargetID {
			continue
		}
		if e.TargetID == "" && e.SessionID != "" && p.SessionID != "" && e.SessionID != p.SessionID {
			continue
		}
		out = append(out, e)
	}
	return out
}

func filterNetworkForPage(in []NetworkEntry, p *Page) []NetworkEntry {
	if p == nil {
		return in
	}
	var out []NetworkEntry
	for _, e := range in {
		if e.TargetID != "" && p.TargetID != "" && e.TargetID != p.TargetID {
			continue
		}
		if e.TargetID == "" && e.SessionID != "" && p.SessionID != "" && e.SessionID != p.SessionID {
			continue
		}
		out = append(out, e)
	}
	return out
}

func newConsoleErrors(all []ConsoleEntry, before int) []ConsoleEntry {
	if before > len(all) {
		before = 0
	}
	var out []ConsoleEntry
	for _, e := range all[before:] {
		if strings.EqualFold(e.Type, "error") || strings.EqualFold(e.Type, "assert") {
			out = append(out, e)
		}
	}
	return out
}

func newNetworkErrors(all []NetworkEntry, before int) []NetworkEntry {
	if before > len(all) {
		before = 0
	}
	var out []NetworkEntry
	for _, e := range all[before:] {
		if e.Failed != "" || e.Status >= 400 {
			out = append(out, e)
		}
	}
	return out
}
