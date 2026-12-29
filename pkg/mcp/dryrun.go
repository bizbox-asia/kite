package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

type previewError struct {
	Index   int    `json:"index"`
	Path    string `json:"path"`
	Message string `json:"message"`
}

type previewStep struct {
	Index         int            `json:"index"`
	Tool          string         `json:"tool"`
	ArgsValidated bool           `json:"args_validated"`
	Warnings      []string       `json:"warnings"`
	ResolvedArgs  map[string]any `json:"resolved_args,omitempty"`
}

type previewDenial struct {
	Index   int    `json:"index"`
	Tool    string `json:"tool"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type previewPolicy struct {
	Allowed bool            `json:"allowed"`
	Denials []previewDenial `json:"denials"`
}

type dryRunPreview struct {
	Valid  bool           `json:"valid"`
	Steps  []previewStep  `json:"steps"`
	Errors []previewError `json:"errors"`
	Policy previewPolicy  `json:"policy"`
}

func newDryRunPreview() *dryRunPreview {
	return &dryRunPreview{
		Steps:  []previewStep{},
		Errors: []previewError{},
		Policy: previewPolicy{Allowed: true, Denials: []previewDenial{}},
	}
}

func (p *dryRunPreview) addError(index int, path, message string) {
	p.Errors = append(p.Errors, previewError{Index: index, Path: path, Message: message})
}

func (p *dryRunPreview) addDenial(index int, tool string, err error) {
	code := ""
	var ke *kite.KiteError
	if errors.As(err, &ke) {
		code = string(ke.Code)
	}
	p.Policy.Allowed = false
	p.Policy.Denials = append(p.Policy.Denials, previewDenial{
		Index:   index,
		Tool:    tool,
		Code:    code,
		Message: err.Error(),
	})
}

func (p *dryRunPreview) finish() ToolResult {
	p.Valid = len(p.Errors) == 0 && p.Policy.Allowed
	b, err := json.Marshal(p)
	if err != nil {
		return toolError(err)
	}
	res := toolText(string(b))
	res.StructuredContent = p
	return res
}

func previewErrorPath(err error) string {
	msg := err.Error()
	i := strings.IndexByte(msg, '"')
	if i < 0 {
		return ""
	}
	rest := msg[i+1:]
	j := strings.IndexByte(rest, '"')
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func collectTemplateErrors(v any, current, total int, output bool, prefix string, index int, p *dryRunPreview) {
	switch t := v.(type) {
	case string:
		parts, err := parseTemplate(t)
		if err != nil {
			p.addError(index, prefix, err.Error())
			return
		}
		for _, part := range parts {
			if part.Expr == "" {
				continue
			}
			if _, refErr := parseFlowRef(part.Expr, current, total, output); refErr != nil {
				p.addError(index, prefix, refErr.Error())
			}
		}
	case map[string]any:
		for k, child := range t {
			path := k
			if prefix != "" {
				path = prefix + "." + k
			}
			collectTemplateErrors(child, current, total, output, path, index, p)
		}
	case []any:
		for i, child := range t {
			path := fmt.Sprintf("%s[%d]", prefix, i)
			if prefix == "" {
				path = fmt.Sprintf("[%d]", i)
			}
			collectTemplateErrors(child, current, total, output, path, index, p)
		}
	}
}

func (s *Server) previewStepPolicy(index int, tool string, args map[string]any, p *dryRunPreview) {
	if err := s.checkToolPolicy(tool); err != nil {
		p.addDenial(index, tool, err)
		return
	}
	if rawURL, _ := args["url"].(string); rawURL != "" {
		if err := s.checkHostPolicy(rawURL); err != nil {
			p.addDenial(index, tool, err)
			return
		}
		if err := staticPrivateURLPolicy(rawURL, s.effectiveAllowPrivateNet()); err != nil {
			p.addDenial(index, tool, err)
		}
	}
}

// staticPrivateURLPolicy mirrors validateNavigationURL's checks that require no
// DNS lookup so dry-run previews can flag obvious loopback/private targets.
func staticPrivateURLPolicy(raw string, allowPrivate bool) error {
	if allowPrivate {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return nil
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return ssrfPolicyError("navigation to private/local host %q is blocked (pass --allow-private-net to allow)", host)
	}
	if isNonCanonicalIPv4(host) {
		return ssrfPolicyError("navigation to non-canonical IPv4 host %q is blocked (pass --allow-private-net to allow)", host)
	}
	if ip := net.ParseIP(host); ip != nil && isBlockedSSRFIP(ip) {
		return ssrfPolicyError("navigation to private/loopback IP %q is blocked (pass --allow-private-net to allow)", host)
	}
	return nil
}

func (s *Server) batchDryRun(args map[string]any) ToolResult {
	type batchStep struct {
		Tool string         `json:"tool"`
		Args map[string]any `json:"args"`
	}
	steps, err := decodeArg[[]batchStep](args, "steps")
	if err != nil {
		return toolError(fmt.Errorf("batch: steps: %w", err))
	}
	if len(steps) == 0 || len(steps) > 25 {
		return toolError(flowInvalidArg("batch: steps must contain 1..25 items"))
	}
	allowed := map[string]bool{
		"navigate": true, "click": true, "fill": true, "type": true,
		"press_key": true, "select_option": true, "hover": true, "scroll": true,
		"wait": true, "expect": true, "fill_form": true, "act": true,
	}
	p := newDryRunPreview()
	for i, st := range steps {
		args := st.Args
		if args == nil {
			args = map[string]any{}
		}
		ps := previewStep{Index: i, Tool: st.Tool, Warnings: []string{}}
		validated := true
		if !allowed[st.Tool] {
			p.addError(i, "tool", fmt.Sprintf("batch: step %d tool %q is not allowed", i, st.Tool))
			validated = false
		} else if tl, ok := s.toolByName(st.Tool); !ok {
			p.addError(i, "tool", fmt.Sprintf("batch: unknown tool %q", st.Tool))
			validated = false
		} else if vErr := validateToolArgs(tl, args); vErr != nil {
			p.addError(i, previewErrorPath(vErr), vErr.Error())
			validated = false
		}
		s.previewStepPolicy(i, st.Tool, args, p)
		ps.ArgsValidated = validated
		p.Steps = append(p.Steps, ps)
	}
	return p.finish()
}

func (s *Server) runFlowDryRun(args map[string]any) ToolResult {
	rawSteps, err := decodeArg[[]map[string]any](args, "steps")
	if err != nil {
		return toolError(fmt.Errorf("run_flow: %w", err))
	}
	if len(rawSteps) == 0 {
		return toolError(flowInvalidArg("run_flow: steps must not be empty"))
	}
	if len(rawSteps) > maxFlowSteps {
		return toolError(flowInvalidArg("run_flow: max %d steps allowed, got %d", maxFlowSteps, len(rawSteps)))
	}
	var outputs map[string]any
	if rawOutputs, ok := args["outputs"]; ok && rawOutputs != nil {
		var oErr error
		outputs, oErr = decodeArg[map[string]any](args, "outputs")
		if oErr != nil {
			return toolError(flowInvalidArg("run_flow: outputs: %v", oErr))
		}
	}
	p := newDryRunPreview()
	total := len(rawSteps)
	for i, step := range rawSteps {
		toolName, _ := step["tool"].(string)
		toolName = canonicalToolName(toolName)
		stepArgs, _ := step["args"].(map[string]any)
		if stepArgs == nil {
			stepArgs = map[string]any{}
		}
		ps := previewStep{Index: i, Tool: toolName, Warnings: []string{}}
		validated := true
		if rawIf, hasIf := step["if"]; hasIf && rawIf != nil {
			ps.Tool = "if"
			validated = s.dryRunFlowBranch(step, i, total, p)
			ps.ArgsValidated = validated
			p.Steps = append(p.Steps, ps)
			continue
		}
		switch {
		case toolName == "":
			p.addError(i, "tool", fmt.Sprintf("run_flow: step %d missing tool", i))
			validated = false
		case toolName == "run_flow":
			p.addError(i, "tool", fmt.Sprintf("run_flow: nested run_flow at step %d is not allowed", i))
			validated = false
		default:
			tl, ok := s.toolByName(toolName)
			if !ok {
				p.addError(i, "tool", fmt.Sprintf("run_flow: step %d unknown tool %q", i, toolName))
				validated = false
			} else {
				if vErr := validateToolArgs(tl, stepArgs); vErr != nil {
					p.addError(i, previewErrorPath(vErr), vErr.Error())
					validated = false
				}
				before := len(p.Errors)
				collectTemplateErrors(stepArgs, i, total, false, "", i, p)
				if len(p.Errors) > before {
					validated = false
				}
				s.previewStepPolicy(i, toolName, stepArgs, p)
			}
		}
		if _, dErr := parseStepReadDwell(step); dErr != nil {
			p.addError(i, "read_dwell", fmt.Sprintf("run_flow: step %d read_dwell: %v", i, dErr))
			validated = false
		}
		if rErr := validateStepRetry(step["retry"]); rErr != nil {
			p.addError(i, "retry", fmt.Sprintf("run_flow: step %d retry: %v", i, rErr))
			validated = false
		}
		if rawFB, ok := step["on_error"]; ok && rawFB != nil {
			fbs, fbErr := parseOnErrorSteps(rawFB)
			if fbErr != nil {
				p.addError(i, "on_error", fmt.Sprintf("run_flow: step %d on_error: %v", i, fbErr))
				validated = false
			} else {
				for j, fb := range fbs {
					if err := validateOnErrorStep(s, fb, i, total); err != nil {
						p.addError(i, "on_error", fmt.Sprintf("run_flow: step %d on_error[%d]: %v", i, j, err))
						validated = false
					}
				}
			}
		}
		ps.ArgsValidated = validated
		p.Steps = append(p.Steps, ps)
	}
	if outputs != nil {
		collectTemplateErrors(outputs, total, total, true, "outputs.", total, p)
	}
	return p.finish()
}
