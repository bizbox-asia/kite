package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func (s *Server) handleClick(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
	ref, _ := args["ref"].(string)
	selector, _ := args["selector"].(string)
	textArg, _ := args["text"].(string)
	if ref == "" && selector == "" && textArg == "" {
		return toolError(fmt.Errorf("missing ref, selector, or text")), nil
	}
	p, err := s.currentPage(ctx)
	if err != nil {
		return toolError(err), nil
	}
	if ref == "" {
		ref, err = p.ResolveTargetRef(ctx, "", selector, textArg)
		if err != nil {
			return toolError(err), nil
		}
	}
	var timeout []time.Duration
	if ms, ok := numberArg(args, "timeout_ms"); ok && ms > 0 {
		timeout = append(timeout, time.Duration(ms)*time.Millisecond)
	}
	opts := kite.ClickOptions{}
	if btn, _ := args["button"].(string); btn != "" {
		opts.Button = btn
	}
	if c, ok := numberArg(args, "click_count"); ok {
		opts.ClickCount = int(c)
	}
	if raw, ok := args["modifiers"]; ok && raw != nil {
		opts.Modifiers, err = decodeArg[[]string](args, "modifiers")
		if err != nil {
			return toolError(err), nil
		}
	}
	if raw, ok := args["force"]; ok && raw != nil {
		force, isBool := raw.(bool)
		if !isBool {
			return toolError(fmt.Errorf("force must be a boolean")), nil
		}
		opts.Force = force
	}
	if ox, ok := numberArg(args, "offset_x"); ok {
		opts.OffsetX = ox
	}
	if oy, ok := numberArg(args, "offset_y"); ok {
		opts.OffsetY = oy
	}
	human, hErr := parseHumanArgs(args)
	if hErr != nil {
		return toolError(hErr), nil
	}
	opts.Human = human
	usedRef, rec, err := runWithRefRecovery(ctx, p, ref, autoRecoverArg(args), func(r string) error {
		return p.ClickWith(ctx, r, opts, timeout...)
	})
	if err != nil {
		return toolError(err), nil
	}
	res := toolText("Clicked " + usedRef)
	if rec != nil {
		res.Content[0].Text += fmt.Sprintf(" (recovered from %s)", ref)
		res = applyRefRecovery(res, rec)
	}
	return res, nil
}

func (s *Server) handleFill(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
	ref, _ := args["ref"].(string)
	selector, _ := args["selector"].(string)
	textArg, _ := args["text"].(string)
	if ref == "" && selector == "" && textArg == "" {
		return toolError(fmt.Errorf("missing ref, selector, or text")), nil
	}
	raw, ok := args["value"]
	value, isString := raw.(string)
	if !ok || !isString {
		return toolError(fmt.Errorf("missing value")), nil
	}
	p, err := s.currentPage(ctx)
	if err != nil {
		return toolError(err), nil
	}
	if ref == "" {
		ref, err = p.ResolveTargetRef(ctx, "", selector, textArg)
		if err != nil {
			return toolError(err), nil
		}
	}
	var timeout []time.Duration
	if ms, ok := numberArg(args, "timeout_ms"); ok && ms > 0 {
		timeout = append(timeout, time.Duration(ms)*time.Millisecond)
	}
	human, hErr := parseHumanArgs(args)
	if hErr != nil {
		return toolError(hErr), nil
	}
	usedRef, rec, err := runWithRefRecovery(ctx, p, ref, autoRecoverArg(args), func(r string) error {
		return p.FillWith(ctx, r, value, human, timeout...)
	})
	if err != nil {
		return toolError(err), nil
	}
	res := toolText("Filled " + usedRef)
	if rec != nil {
		res.Content[0].Text += fmt.Sprintf(" (recovered from %s)", ref)
		res = applyRefRecovery(res, rec)
	}
	return res, nil
}

func (s *Server) handleGetAttribute(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
	ref, err := argString(args, "ref")
	if err != nil {
		return toolError(err), nil
	}
	attr, err := argString(args, "name")
	if err != nil {
		return toolError(err), nil
	}
	p, err := s.currentPage(ctx)
	if err != nil {
		return toolError(err), nil
	}
	p.SetIncludeSensitiveValues(s.includeSecrets())
	v, err := p.GetAttribute(ctx, ref, attr)
	if err != nil {
		return toolError(err), nil
	}
	return toolText(v), nil
}

func (s *Server) handleGetCSSStyles(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
	ref, err := argString(args, "ref")
	if err != nil {
		return toolError(err), nil
	}
	var props []string
	if raw, ok := args["properties"]; ok && raw != nil {
		props, err = decodeArg[[]string](args, "properties")
		if err != nil {
			return toolError(err), nil
		}
	}
	p, err := s.currentPage(ctx)
	if err != nil {
		return toolError(err), nil
	}
	styles, err := p.ComputedStyle(ctx, ref, props...)
	if err != nil {
		return toolError(err), nil
	}
	sb, mErr := json.Marshal(styles)
	if mErr != nil {
		return toolError(mErr), nil
	}
	return s.deliverTextOutput(args, fmt.Sprintf("styles/styles-%d.json", time.Now().UnixNano()), string(sb)), nil
}

func (s *Server) handleFind(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
	pattern, err := argString(args, "pattern")
	if err != nil {
		return toolError(err), nil
	}
	p, err := s.currentPage(ctx)
	if err != nil {
		return toolError(err), nil
	}
	nodes, err := p.Find(pattern)
	if err != nil {
		return toolError(err), nil
	}
	b, err := json.Marshal(nodes)
	if err != nil {
		return toolError(err), nil
	}
	return s.deliverTextOutput(args, fmt.Sprintf("find/find-%d.json", time.Now().UnixNano()), string(b)), nil
}

func (s *Server) handleExpect(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
	p, err := s.currentPage(ctx)
	if err != nil {
		return toolError(err), nil
	}
	opts := kite.ExpectOptions{Timeout: 2 * time.Second}
	opts.Selector, _ = args["selector"].(string)
	opts.Text, _ = args["text"].(string)
	opts.Ref, _ = args["ref"].(string)
	if v, ok := args["value"].(string); ok {
		opts.Value = v
		opts.HasValue = true
	}
	opts.Frame, _ = args["frame"].(string)
	if c, ok := numberArg(args, "count"); ok {
		opts.Count = int(c)
		opts.HasCount = true
	}
	if v, ok := args["visible"].(bool); ok {
		opts.Visible = &v
	}
	if v, ok := args["enabled"].(bool); ok {
		opts.Enabled = &v
	}
	if v, ok := args["checked"].(bool); ok {
		opts.Checked = &v
	}
	if ms, ok := numberArg(args, "timeout_ms"); ok && ms >= 0 {
		opts.Timeout = time.Duration(ms) * time.Millisecond
	}
	autoRecover := autoRecoverArg(args)
	oldRef := opts.Ref
	var rec *kite.RefRecovery
	if oldRef != "" {
		_, rec, err = runWithRefRecovery(ctx, p, oldRef, autoRecover, func(r string) error {
			o := opts
			o.Ref = r
			return p.Expect(ctx, o)
		})
	} else {
		err = p.Expect(ctx, opts)
	}
	if err != nil {
		return toolError(err), nil
	}
	res := toolText("Expectation satisfied")
	if rec != nil {
		res.Content[0].Text += fmt.Sprintf(" (recovered from %s)", oldRef)
		res = applyRefRecovery(res, rec)
	}
	return res, nil
}
