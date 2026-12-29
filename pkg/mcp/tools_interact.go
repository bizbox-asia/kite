package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

type fillField struct {
	Ref   string `json:"ref"`
	Value string `json:"value"`
}

// actExpectArg decodes the act tool's nested expect object, preserving
// presence for count/value/timeout_ms and defaulting ref to act's ref.
type actExpectArg struct {
	Selector  string   `json:"selector"`
	Count     *int     `json:"count"`
	Text      string   `json:"text"`
	Ref       string   `json:"ref"`
	Value     *string  `json:"value"`
	Visible   *bool    `json:"visible"`
	Enabled   *bool    `json:"enabled"`
	Checked   *bool    `json:"checked"`
	Frame     string   `json:"frame"`
	TimeoutMs *float64 `json:"timeout_ms"`
}

func (a actExpectArg) toExpectOptions(defaultRef string) kite.ExpectOptions {
	opts := kite.ExpectOptions{
		Selector: a.Selector,
		Text:     a.Text,
		Ref:      a.Ref,
		Visible:  a.Visible,
		Enabled:  a.Enabled,
		Checked:  a.Checked,
		Frame:    a.Frame,
	}
	if a.Count != nil {
		opts.Count = *a.Count
		opts.HasCount = true
	}
	if a.Value != nil {
		opts.Value = *a.Value
		opts.HasValue = true
	}
	if a.TimeoutMs != nil && *a.TimeoutMs > 0 {
		opts.Timeout = time.Duration(*a.TimeoutMs * float64(time.Millisecond))
	}
	if opts.Ref == "" && opts.Selector == "" && opts.Text == "" {
		opts.Ref = defaultRef
	}
	return opts
}

// callExtraInteract handles navigation, input and form tools: go_back,
// go_forward, reload, press_key/key_down/key_up, mouse, hover, drop,
// select_option, scroll, drag, handle_dialog, upload_file, fill_form, act.
func (s *Server) callExtraInteract(ctx context.Context, name string, args map[string]any) (ToolResult, bool, *rpcError) {
	switch name {
	case "go_back":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		if err := p.GoBack(ctx); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Went back"), true, nil

	case "go_forward":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		if err := p.GoForward(ctx); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Went forward"), true, nil

	case "reload":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		if err := p.Reload(ctx); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Reloaded"), true, nil

	case "type":
		text, err := argString(args, "text")
		if err != nil {
			return toolError(err), true, nil
		}
		ref, _ := args["ref"].(string)
		var timeout time.Duration
		if ms, ok := numberArg(args, "timeout_ms"); ok && ms > 0 {
			timeout = time.Duration(ms) * time.Millisecond
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		human, err := parseHumanArgs(args)
		if err != nil {
			return toolError(err), true, nil
		}
		if ref != "" {
			autoRecover := autoRecoverArg(args)
			_, rec, err := runWithRefRecovery(ctx, p, ref, autoRecover, func(r string) error {
				if timeout > 0 {
					return p.TypeWith(ctx, r, text, human, timeout)
				}
				return p.TypeWith(ctx, r, text, human)
			})
			if err != nil {
				return toolError(err), true, nil
			}
			res := toolText("Typed text")
			if rec != nil {
				res.Content[0].Text += fmt.Sprintf(" (recovered from %s)", ref)
				res = applyRefRecovery(res, rec)
			}
			return res, true, nil
		}
		if timeout > 0 {
			err = p.TypeWith(ctx, ref, text, human, timeout)
		} else {
			err = p.TypeWith(ctx, ref, text, human)
		}
		if err != nil {
			return toolError(err), true, nil
		}
		return toolText("Typed text"), true, nil

	case "press_key", "key_down", "key_up":
		key, err := argString(args, "key")
		if err != nil {
			return toolError(err), true, nil
		}
		var mods []string
		if raw, ok := args["modifiers"]; ok && raw != nil {
			mods, err = decodeArg[[]string](args, "modifiers")
			if err != nil {
				return toolError(err), true, nil
			}
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		keyOpts := kite.KeyOptions{Modifiers: mods}
		switch name {
		case "press_key":
			err = p.PressWith(ctx, key, keyOpts)
		case "key_down":
			err = p.KeyDownWith(ctx, key, keyOpts)
		case "key_up":
			err = p.KeyUpWith(ctx, key, keyOpts)
		}
		if err != nil {
			return toolError(err), true, nil
		}
		if name == "press_key" {
			return toolText("Pressed " + key), true, nil
		}
		return toolText("Key event sent: " + key), true, nil

	case "mouse":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		x, okX := numberArg(args, "x")
		y, okY := numberArg(args, "y")
		if !okX || !okY {
			return toolError(errors.New("mouse requires x and y")), true, nil
		}
		m := kite.MouseAction{Action: stringOr(args, "action", "click"), X: x, Y: y}
		if btn, _ := args["button"].(string); btn != "" {
			m.Button = btn
		}
		if c, ok := numberArg(args, "click_count"); ok {
			m.ClickCount = int(c)
		}
		if raw, ok := args["modifiers"]; ok && raw != nil {
			m.Modifiers, err = decodeArg[[]string](args, "modifiers")
			if err != nil {
				return toolError(err), true, nil
			}
		}
		human, err := parseHumanArgs(args)
		if err != nil {
			return toolError(err), true, nil
		}
		m.Human = human
		if err := p.Mouse(ctx, m); err != nil {
			return toolError(err), true, nil
		}
		return toolText(fmt.Sprintf("Mouse %s at %.0f,%.0f", m.Action, x, y)), true, nil

	case "human_pause":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		opts, err := parseHumanPauseArgs(args)
		if err != nil {
			return toolError(err), true, nil
		}
		res, err := p.HumanPause(ctx, opts)
		if err != nil {
			return toolError(err), true, nil
		}
		out := jsonText(res)
		out.StructuredContent = res
		return out, true, nil

	case "hover":
		ref, err := argString(args, "ref")
		if err != nil {
			return toolError(err), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var timeout []time.Duration
		if ms, ok := numberArg(args, "timeout_ms"); ok && ms > 0 {
			timeout = append(timeout, time.Duration(ms)*time.Millisecond)
		}
		human, err := parseHumanArgs(args)
		if err != nil {
			return toolError(err), true, nil
		}
		usedRef, rec, err := runWithRefRecovery(ctx, p, ref, autoRecoverArg(args), func(r string) error {
			return p.HoverWith(ctx, r, human, timeout...)
		})
		if err != nil {
			return toolError(err), true, nil
		}
		res := toolText("Hovered " + usedRef)
		if rec != nil {
			res.Content[0].Text += fmt.Sprintf(" (recovered from %s)", ref)
			res = applyRefRecovery(res, rec)
		}
		return res, true, nil

	case "drop":
		ref, err := argString(args, "ref")
		if err != nil {
			return toolError(err), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var dd kite.DropData
		if raw, ok := args["files"]; ok && raw != nil {
			dd.Files, err = decodeArg[[]string](args, "files")
			if err != nil {
				return toolError(err), true, nil
			}
		}
		if len(dd.Files) > 0 {
			resolved, resolveErr := kite.ResolveUploadFiles(s.effectiveUploadRoots(), dd.Files)
			if resolveErr != nil {
				for _, raw := range dd.Files {
					s.logStderr("drop: rejected %s: %v", raw, resolveErr)
				}
				return toolError(resolveErr), true, nil
			}
			dd.Files = resolved
		}
		if text, _ := args["text"].(string); text != "" {
			mime, _ := args["mime_type"].(string)
			if mime == "" {
				mime = "text/plain"
			}
			dd.Items = append(dd.Items, kite.DragItem{MimeType: mime, Data: text})
		}
		if len(dd.Files) == 0 && len(dd.Items) == 0 {
			return toolError(errors.New("drop requires files or text")), true, nil
		}
		if err := p.Drop(ctx, ref, dd); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Dropped on " + ref), true, nil

	case "select_option":
		ref, err := argString(args, "ref")
		if err != nil {
			return toolError(err), true, nil
		}
		values, err := decodeArg[[]string](args, "values")
		if err != nil {
			return toolError(err), true, nil
		}
		ci, _ := args["case_insensitive"].(bool)
		var timeout time.Duration
		if ms, ok := numberArg(args, "timeout_ms"); ok && ms > 0 {
			timeout = time.Duration(ms) * time.Millisecond
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var selected []string
		usedRef, rec, err := runWithRefRecovery(ctx, p, ref, autoRecoverArg(args), func(r string) error {
			var selErr error
			selected, selErr = p.SelectWith(ctx, r, kite.SelectOptions{Values: values, CaseInsensitive: ci, Timeout: timeout})
			return selErr
		})
		if err != nil {
			return toolError(err), true, nil
		}
		res := jsonText(selected)
		if rec != nil {
			sc := refRecoveryMap(rec)
			sc["selected"] = selected
			sc["ref"] = usedRef
			res.StructuredContent = sc
		}
		return res, true, nil

	case "scroll":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		human, err := parseHumanArgs(args)
		if err != nil {
			return toolError(err), true, nil
		}
		ref, _ := args["ref"].(string)
		x, hasX := numberArg(args, "x")
		y, hasY := numberArg(args, "y")
		wheel, _ := args["wheel"].(bool)
		switch {
		case wheel:
			if err := p.WheelWith(ctx, 0, 0, x, y, human); err != nil {
				return toolError(err), true, nil
			}
		case ref != "" && (hasX || hasY):
			if err := p.ScrollContainerWith(ctx, ref, x, y, human); err != nil {
				return toolError(err), true, nil
			}
		case ref != "":
			if err := p.ScrollIntoViewWith(ctx, ref, human); err != nil {
				return toolError(err), true, nil
			}
		default:
			if err := p.ScrollByWith(ctx, x, y, human); err != nil {
				return toolError(err), true, nil
			}
		}
		return toolText("Scrolled"), true, nil

	case "drag":
		start, err := argString(args, "start_ref")
		if err != nil {
			return toolError(err), true, nil
		}
		end, err := argString(args, "end_ref")
		if err != nil {
			return toolError(err), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var timeout []time.Duration
		if ms, ok := numberArg(args, "timeout_ms"); ok && ms > 0 {
			timeout = append(timeout, time.Duration(ms)*time.Millisecond)
		}
		human, err := parseHumanArgs(args)
		if err != nil {
			return toolError(err), true, nil
		}
		if err := p.DragWith(ctx, start, end, human, timeout...); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Dragged"), true, nil

	case "handle_dialog":
		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		if listFlag, _ := args["list"].(bool); listFlag {
			dialogs := b.Dialogs()
			if !s.includeSecrets() {
				for i := range dialogs {
					dialogs[i].Message = kite.RedactSecrets(dialogs[i].Message)
					dialogs[i].DefaultPrompt = kite.RedactSecrets(dialogs[i].DefaultPrompt)
					dialogs[i].URL = kite.RedactSecrets(dialogs[i].URL)
				}
			}
			return jsonText(dialogs), true, nil
		}
		accept := false
		if v, ok := args["accept"].(bool); ok {
			accept = v
		}
		prompt, _ := args["prompt_text"].(string)
		dialogType, _ := args["dialog_type"].(string)
		oneShot, _ := args["one_shot"].(bool)
		b.SetDialogPolicy(kite.DialogPolicy{
			Accept:     accept,
			PromptText: prompt,
			DialogType: dialogType,
			OneShot:    oneShot,
		})
		return toolText(fmt.Sprintf("Dialog policy accept=%v", accept)), true, nil

	case "upload_file":
		ref, _ := args["ref"].(string)
		selector, _ := args["selector"].(string)
		triggerRef, _ := args["trigger_ref"].(string)
		if ref == "" && selector == "" && triggerRef == "" {
			return toolError(errors.New("upload_file requires ref, selector, or trigger_ref")), true, nil
		}
		paths, err := decodeArg[[]string](args, "paths")
		if err != nil {
			return toolError(err), true, nil
		}
		resolved, resolveErr := kite.ResolveUploadFiles(s.effectiveUploadRoots(), paths)
		if resolveErr != nil {
			for _, raw := range paths {
				s.logStderr("upload_file: rejected %s: %v", raw, resolveErr)
			}
			return toolError(resolveErr), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		switch {
		case triggerRef != "":
			err = p.SetFilesViaChooser(ctx, triggerRef, resolved)
		case selector != "":
			err = p.SetFilesBySelector(ctx, selector, resolved)
		default:
			err = p.SetFiles(ctx, ref, resolved)
		}
		if err != nil {
			return toolError(err), true, nil
		}
		return toolText("Files set"), true, nil

	case "fill_form":
		fields, err := decodeFillFormFields(args["fields"])
		if err != nil {
			return toolError(err), true, nil
		}
		var values map[string]any
		if rawValues, ok := args["values"]; ok && rawValues != nil {
			var vErr error
			values, vErr = decodeArg[map[string]any](args, "values")
			if vErr != nil {
				return toolError(fmt.Errorf("fill_form: values: %w", vErr)), true, nil
			}
		}
		if len(fields) == 0 && len(values) == 0 {
			return toolError(fmt.Errorf("fill_form: fields or values is required")), true, nil
		}
		submit, _ := args["submit"].(bool)
		humanOpts, err := parseHumanArgs(args)
		if err != nil {
			return toolError(err), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		res, err := p.FillForm(ctx, kite.FillFormOptions{
			Fields: fields,
			Values: values,
			Submit: submit,
			Human:  humanOpts,
		})
		if err != nil {
			return toolError(err), true, nil
		}
		out := jsonText(res)
		out.StructuredContent = res
		return out, true, nil

	case "act":
		action, err := argString(args, "action")
		if err != nil {
			return toolError(err), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var opts kite.ActOptions
		opts.Ref, _ = args["ref"].(string)
		opts.Value, _ = args["value"].(string)
		human, hErr := parseHumanArgs(args)
		if hErr != nil {
			return toolError(hErr), true, nil
		}
		opts.Human = human
		selArg, _ := args["selector"].(string)
		textArg, _ := args["text"].(string)
		if opts.Ref == "" && (selArg != "" || textArg != "") {
			resolved, rErr := p.ResolveTargetRef(ctx, "", selArg, textArg)
			if rErr != nil {
				return toolError(rErr), true, nil
			}
			opts.Ref = resolved
		}
		if raw, ok := args["force"]; ok && raw != nil {
			force, isBool := raw.(bool)
			if !isBool {
				return toolError(errors.New("act: force must be a boolean")), true, nil
			}
			opts.Force = force
		}
		if raw, ok := args["exact"]; ok && raw != nil {
			exact, isBool := raw.(bool)
			if !isBool {
				return toolError(errors.New("act: exact must be a boolean")), true, nil
			}
			opts.Exact = exact
		}
		if raw, ok := args["expect"]; ok && raw != nil {
			exp, err := decodeArg[actExpectArg](args, "expect")
			if err != nil {
				return toolError(err), true, nil
			}
			if exp.TimeoutMs != nil && *exp.TimeoutMs < 0 {
				return toolError(errors.New("act: expect.timeout_ms must be > 0")), true, nil
			}
			eo := exp.toExpectOptions(opts.Ref)
			opts.Expect = &eo
		}
		if raw, ok := args["timeout_ms"]; ok && raw != nil {
			ms, isNum := numberArg(args, "timeout_ms")
			if !isNum || ms <= 0 {
				return toolError(errors.New("act: timeout_ms must be > 0")), true, nil
			}
			opts.Timeout = time.Duration(ms) * time.Millisecond
		}
		opts.Snapshot = true
		if raw, ok := args["snapshot"]; ok && raw != nil {
			v, isBool := raw.(bool)
			if !isBool {
				return toolError(errors.New("act: snapshot must be a boolean")), true, nil
			}
			opts.Snapshot = v
		}
		if sm, _ := args["snapshot_mode"].(string); sm != "" {
			switch sm {
			case "none":
				opts.Snapshot = false
			case "diff":
				opts.DiffOnly = true
			case "compact":
				opts.SnapshotOptions = &kite.SnapshotOptions{Compact: true, IncludeSensitiveValues: s.includeSecrets()}
			case "interactive":
				opts.SnapshotOptions = &kite.SnapshotOptions{Mode: "interactive", IncludeSensitiveValues: s.includeSecrets()}
			case "full":
				opts.SnapshotOptions = &kite.SnapshotOptions{Mode: "full", IncludeSensitiveValues: s.includeSecrets()}
			}
		} else {
			opts.SnapshotOptions = &kite.SnapshotOptions{IncludeSensitiveValues: s.includeSecrets()}
		}
		if raw, ok := args["max_chars"]; ok && raw != nil {
			n, isNum := numberArg(args, "max_chars")
			if !isNum || n < 0 {
				return toolError(errors.New("act: max_chars must be >= 0")), true, nil
			}
			opts.MaxChars = int(n)
		}
		maxInline, miErr := parseMaxInlineArg(args)
		if miErr != nil {
			return toolError(miErr), true, nil
		}
		oldRef := opts.Ref
		autoRecover := autoRecoverArg(args)
		runAct := func(r string) (kite.ActResult, error) {
			o := opts
			o.Ref = r
			if o.Expect != nil && oldRef != "" && o.Expect.Ref == oldRef {
				e := *o.Expect
				e.Ref = r
				o.Expect = &e
			}
			return p.Act(ctx, action, o)
		}
		if dc, _ := args["dismiss_consent"].(bool); dc {
			_, _ = p.DismissConsent(ctx)
		}
		res, err := runAct(oldRef)
		var rec *kite.RefRecovery
		if err != nil && oldRef != "" && autoRecover && isStaleRefErr(err) {
			recVal, recErr := p.RecoverRef(ctx, oldRef)
			if recErr != nil {
				err = recErr
			} else {
				rec = &recVal
				if res, err = runAct(rec.NewRef); err == nil {
					res.Recovered = true
					res.OldRef = oldRef
					res.NewRef = rec.NewRef
					res.SnapshotGeneration = rec.SnapshotGeneration
				}
			}
		}
		if err != nil {
			msg := err.Error()
			if !strings.HasPrefix(msg, "act ") {
				msg = "act " + action + ": " + msg
			}
			if res.Challenge != nil {
				msg += challengeTextSuffix(*res.Challenge)
			}
			if isStaleRefErr(err) {
				ke := kite.ClassifyError(err)
				return toolError(&kite.KiteError{
					Code:         ke.Code,
					Message:      msg,
					Retryable:    ke.Retryable,
					Hint:         ke.Hint,
					RetryAfterMs: ke.RetryAfterMs,
				}), true, nil
			}
			if ke := kite.ClassifyError(err); ke != nil && ke.Code != "" && ke.Code != kite.ErrCodeInternal {
				return toolError(&kite.KiteError{
					Code:         ke.Code,
					Message:      msg,
					Retryable:    ke.Retryable,
					Hint:         ke.Hint,
					RetryAfterMs: ke.RetryAfterMs,
					Provider:     ke.Provider,
					Kind:         ke.Kind,
					Candidates:   ke.Candidates,
				}), true, nil
			}
			return toolError(errors.New(msg)), true, nil
		}
		if !s.includeSecrets() {
			for i := range res.ConsoleErrors {
				res.ConsoleErrors[i] = redactConsoleEntry(res.ConsoleErrors[i])
			}
			for i := range res.NetworkErrors {
				res.NetworkErrors[i] = redactNetworkEntry(res.NetworkErrors[i])
			}
		}
		if len(res.Snapshot) > maxInline {
			if savedPath, wErr := s.pathPolicy().WriteFile(fmt.Sprintf("snapshots/act-%d.txt", time.Now().UnixNano()), []byte(res.Snapshot)); wErr == nil {
				res.Snapshot = fmt.Sprintf("Saved to %s (%d bytes)", savedPath, len(res.Snapshot))
			}
		}
		result := jsonText(res)
		result.StructuredContent = res
		return result, true, nil

	case "batch":
		if dry, _ := args["dry_run"].(bool); dry {
			return s.batchDryRun(args), true, nil
		}
		type batchStep struct {
			Tool  string         `json:"tool"`
			Args  map[string]any `json:"args"`
			Retry *stepRetry     `json:"retry"`
		}
		steps, err := decodeArg[[]batchStep](args, "steps")
		if err != nil {
			return toolError(fmt.Errorf("batch: steps: %w", err)), true, nil
		}
		if len(steps) == 0 || len(steps) > 25 {
			return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "batch: steps must contain 1..25 items"}), true, nil
		}
		stopOnErr := true
		if v, ok := args["stop_on_error"].(bool); ok {
			stopOnErr = v
		}
		wantSnap := true
		if v, ok := args["snapshot"].(bool); ok {
			wantSnap = v
		}
		snapMode := stringOr(args, "snapshot_mode", "compact")
		if snapMode == "none" {
			wantSnap = false
		}
		maxInline, miErr := parseMaxInlineArg(args)
		if miErr != nil {
			return toolError(miErr), true, nil
		}
		allowed := map[string]bool{
			"navigate": true, "click": true, "fill": true, "type": true,
			"press_key": true, "select_option": true, "hover": true, "scroll": true,
			"wait": true, "expect": true, "fill_form": true, "act": true,
		}
		for i, st := range steps {
			if !allowed[st.Tool] {
				return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: fmt.Sprintf("batch: step %d tool %q is not allowed", i, st.Tool)}), true, nil
			}
			if rErr := validateStepRetry(st.Retry); rErr != nil {
				return toolError(fmt.Errorf("batch: step %d retry: %w", i, rErr)), true, nil
			}
			tl, ok := s.toolByName(st.Tool)
			if !ok {
				return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: fmt.Sprintf("batch: unknown tool %q", st.Tool)}), true, nil
			}
			if st.Args == nil {
				st.Args = map[string]any{}
			}
			if vErr := validateToolArgs(tl, st.Args); vErr != nil {
				return toolError(vErr), true, nil
			}
		}

		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		seqBefore := b.LatestSeq()
		stepResults := make([]map[string]any, 0, len(steps))
		allOK := true
		for i, st := range steps {
			t0 := time.Now()
			stArgs := st.Args
			if stArgs == nil {
				stArgs = map[string]any{}
			}
			stepRetryCfg := parseStepRetry(st.Retry)
			r, rpcErr, attempts := s.callToolWithStepRetry(ctx, st.Tool, stArgs, stepRetryCfg)
			dur := time.Since(t0).Milliseconds()
			okStep := rpcErr == nil && !r.IsError
			entry := map[string]any{
				"index":       i,
				"tool":        st.Tool,
				"ok":          okStep,
				"duration_ms": dur,
			}
			if stepRetryCfg != nil || attempts > 1 {
				entry["attempts"] = attempts
			}
			if rpcErr != nil {
				entry["error"] = scrubErrorText(rpcErr.Message)
				allOK = false
			} else if r.IsError {
				msg := ""
				if len(r.Content) > 0 {
					msg = r.Content[0].Text
				}
				entry["error"] = scrubErrorText(msg)
				allOK = false
			} else if len(r.Content) > 0 {
				entry["result"] = r.Content[0].Text
			}
			stepResults = append(stepResults, entry)
			if !okStep && stopOnErr {
				break
			}
		}

		var snapText string
		if wantSnap {
			if p, pErr := s.currentPage(ctx); pErr == nil {
				sOpts := kite.SnapshotOptions{IncludeSensitiveValues: s.includeSecrets()}
				switch snapMode {
				case "compact":
					sOpts.Compact = true
				case "interactive":
					sOpts.Mode = "interactive"
				case "diff":
					sOpts.Diff = true
				}
				if snap, sErr := p.Snapshot(ctx, sOpts); sErr == nil {
					snapText = snap.String()
					if len(snapText) > maxInline {
						if savedPath, wErr := s.pathPolicy().WriteFile(fmt.Sprintf("snapshots/batch-%d.txt", time.Now().UnixNano()), []byte(snapText)); wErr == nil {
							snapText = fmt.Sprintf("Saved to %s (%d bytes)", savedPath, len(snapText))
						}
					}
				}
			}
		}

		obs := b.ObserveWithContext(ctx, seqBefore, false)
		if !s.includeSecrets() {
			redactObserveResult(&obs)
		}
		payload := map[string]any{
			"ok":       allOK,
			"steps":    stepResults,
			"snapshot": snapText,
			"observe":  obs,
		}
		if saveTo := stringArg(args, "save_to"); saveTo != "" {
			b, mErr := json.Marshal(payload)
			if mErr != nil {
				return toolError(mErr), true, nil
			}
			path, wErr := s.pathPolicy().WriteFile(saveTo, b)
			if wErr != nil {
				return toolError(wErr), true, nil
			}
			s.cacheArtifact(saveTo, b)
			res := toolText(fmt.Sprintf("Saved to %s (%d bytes)", path, len(b)))
			res.StructuredContent = map[string]any{
				"ok":       allOK,
				"data":     "",
				"saved_to": path,
				"bytes":    len(b),
			}
			if !allOK {
				res.IsError = true
			}
			return res, true, nil
		}
		out := jsonText(payload)
		out.StructuredContent = payload
		if !allOK {
			out.IsError = true
		}
		return out, true, nil

	}
	return ToolResult{}, false, nil
}
