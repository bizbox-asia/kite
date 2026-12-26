package mcp

import (
	"context"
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

// actExpectArg decodes the act tool's nested expect object, where timeout_ms is
// expressed in milliseconds and converted to ExpectOptions.Timeout.
type actExpectArg struct {
	kite.ExpectOptions
	TimeoutMs float64 `json:"timeout_ms"`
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
		if timeout > 0 {
			err = p.Type(ctx, ref, text, timeout)
		} else {
			err = p.Type(ctx, ref, text)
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
		if err := p.Mouse(ctx, m); err != nil {
			return toolError(err), true, nil
		}
		return toolText(fmt.Sprintf("Mouse %s at %.0f,%.0f", m.Action, x, y)), true, nil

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
		if err := p.Hover(ctx, ref, timeout...); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Hovered " + ref), true, nil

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
			resolved, resolveErr := kite.ResolveUploadFiles(s.opts.UploadRoots, dd.Files)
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
		selected, err := p.SelectWith(ctx, ref, kite.SelectOptions{Values: values, CaseInsensitive: ci, Timeout: timeout})
		if err != nil {
			return toolError(err), true, nil
		}
		return jsonText(selected), true, nil

	case "scroll":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		ref, _ := args["ref"].(string)
		x, hasX := numberArg(args, "x")
		y, hasY := numberArg(args, "y")
		wheel, _ := args["wheel"].(bool)
		switch {
		case wheel:
			if err := p.Wheel(ctx, 0, 0, x, y); err != nil {
				return toolError(err), true, nil
			}
		case ref != "" && (hasX || hasY):
			if err := p.ScrollContainer(ctx, ref, x, y); err != nil {
				return toolError(err), true, nil
			}
		case ref != "":
			if err := p.ScrollIntoView(ctx, ref); err != nil {
				return toolError(err), true, nil
			}
		default:
			if err := p.ScrollBy(ctx, x, y); err != nil {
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
		if err := p.Drag(ctx, start, end, timeout...); err != nil {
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
			if !s.opts.IncludeSecrets {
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
		resolved, resolveErr := kite.ResolveUploadFiles(s.opts.UploadRoots, paths)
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
		fields, err := decodeArg[[]kite.FillField](args, "fields")
		if err != nil {
			return toolError(err), true, nil
		}
		submit, _ := args["submit"].(bool)
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		res, err := p.FillForm(ctx, kite.FillFormOptions{Fields: fields, Submit: submit})
		if err != nil {
			return toolError(err), true, nil
		}
		return jsonText(res), true, nil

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
		if raw, ok := args["force"]; ok && raw != nil {
			force, isBool := raw.(bool)
			if !isBool {
				return toolError(errors.New("act: force must be a boolean")), true, nil
			}
			opts.Force = force
		}
		if raw, ok := args["expect"]; ok && raw != nil {
			exp, err := decodeArg[actExpectArg](args, "expect")
			if err != nil {
				return toolError(err), true, nil
			}
			if exp.TimeoutMs < 0 {
				return toolError(errors.New("act: expect.timeout_ms must be > 0")), true, nil
			}
			if exp.TimeoutMs > 0 {
				exp.ExpectOptions.Timeout = time.Duration(exp.TimeoutMs * float64(time.Millisecond))
			}
			opts.Expect = &exp.ExpectOptions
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
		if raw, ok := args["max_chars"]; ok && raw != nil {
			n, isNum := numberArg(args, "max_chars")
			if !isNum || n < 0 {
				return toolError(errors.New("act: max_chars must be >= 0")), true, nil
			}
			opts.MaxChars = int(n)
		}
		res, err := p.Act(ctx, action, opts)
		if err != nil {
			msg := err.Error()
			if !strings.HasPrefix(msg, "act ") {
				msg = "act " + action + ": " + msg
			}
			if res.Challenge != nil {
				msg += challengeTextSuffix(*res.Challenge)
			}
			return toolError(errors.New(msg)), true, nil
		}
		result := jsonText(res)
		result.StructuredContent = res
		return result, true, nil

	}
	return ToolResult{}, false, nil
}
