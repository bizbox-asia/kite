package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func scrubErrorText(s string) string {
	return kite.RedactSecrets(s)
}

func toolText(text string) ToolResult {
	return ToolResult{Content: []Content{{Type: "text", Text: text}}}
}

func toolError(err error) ToolResult {
	if err == nil {
		return ToolResult{IsError: true}
	}
	ke := kite.ClassifyError(err)
	msg := scrubErrorText(err.Error())
	sc := map[string]any{
		"code":      string(ke.Code),
		"message":   msg,
		"retryable": ke.Retryable,
	}
	if ke.Hint != "" {
		sc["hint"] = ke.Hint
	}
	if ke.RetryAfterMs > 0 {
		sc["retry_after_ms"] = ke.RetryAfterMs
	}
	if ke.Provider != "" {
		sc["provider"] = ke.Provider
	}
	if len(ke.Candidates) > 0 {
		if len(ke.Candidates) > 20 {
			sc["candidates"] = ke.Candidates[:20]
		} else {
			sc["candidates"] = ke.Candidates
		}
	}
	if ke.Kind != "" {
		sc["kind"] = ke.Kind
	}
	if actions := recoveryFor(ke); len(actions) > 0 {
		sc["next_actions"] = actions
	}
	sc["docs_url"] = errorsDocsURL(ke.Code)
	var valErr *kite.ExtractValidationError
	if errors.As(err, &valErr) && len(valErr.Issues) > 0 {
		issues := valErr.Issues
		if len(issues) > 50 {
			issues = issues[:50]
		}
		sc["issues"] = issues
	}
	return ToolResult{
		Content:           []Content{{Type: "text", Text: msg}},
		IsError:           true,
		StructuredContent: sc,
	}
}

// navigateResult is the structuredContent of the navigate tool. Challenge is
// present only when a CAPTCHA/anti-bot challenge was detected. Bypass fields
// mirror the challenge outcome: without --auto-bypass they report
// bypass_attempted=false + bypass_status="not_attempted".
type navigateResult struct {
	URL                  string                `json:"url"`
	FinalURL             string                `json:"final_url,omitempty"`
	Title                string                `json:"title,omitempty"`
	Redirected           bool                  `json:"redirected,omitempty"`
	OnLoad               any                   `json:"on_load,omitempty"`
	OnLoadError          string                `json:"on_load_error,omitempty"`
	HumanHandoffRequired bool                  `json:"human_handoff_required"`
	BypassAttempted      bool                  `json:"bypass_attempted"`
	BypassStatus         string                `json:"bypass_status,omitempty"`
	BypassProvider       string                `json:"bypass_provider,omitempty"`
	BypassAttempts       int                   `json:"bypass_attempts,omitempty"`
	BypassLatencyMs      int64                 `json:"bypass_latency_ms,omitempty"`
	SavedTo              string                `json:"saved_to,omitempty"`
	Bytes                int                   `json:"bytes,omitempty"`
	Truncated            bool                  `json:"truncated,omitempty"`
	NextOffset           int                   `json:"next_offset,omitempty"`
	BypassError          string                `json:"bypass_error,omitempty"`
	Challenge            *kite.ChallengeReport `json:"challenge,omitempty"`
}

// challengeTextSuffix renders the human-facing hint appended to navigate and
// act text when a challenge was detected.
func challengeTextSuffix(ch kite.ChallengeReport) string {
	if !ch.Detected {
		return ""
	}
	if ch.BypassStatus == kite.BypassStatusSucceeded {
		return fmt.Sprintf(" [challenge bypassed: %s via %s]", ch.Provider, ch.BypassProvider)
	}
	suffix := fmt.Sprintf(" [human_handoff_required: %s (%s)]", ch.Provider, ch.Reason)
	if ch.BypassStatus == kite.BypassStatusFailed || ch.BypassStatus == kite.BypassStatusUnsupported {
		if ch.BypassError != "" {
			suffix += fmt.Sprintf(" [bypass_%s: %s]", ch.BypassStatus, ch.BypassError)
		}
	}
	return suffix
}

// isSessionManagementTool reports whether name mutates shared browser,
// session or tab state and must be serialized against other management tools.
func isSessionManagementTool(name string) bool {
	switch name {
	case "session", "tabs", "close_browser":
		return true
	}
	return false
}

// acquireSessionToolLock acquires the serialization lock for session/tabs/
// browser management tools. It is context-cancellable and returns the release
// function on success.
func (s *Server) acquireSessionToolLock(ctx context.Context) (func(), error) {
	s.mu.Lock()
	if s.sessionToolLock == nil {
		s.sessionToolLock = make(chan struct{}, 1)
	}
	ch := s.sessionToolLock
	s.mu.Unlock()
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Server) callTool(ctx context.Context, name string, args map[string]any) (res ToolResult, rpcErr *rpcError) {
	name = canonicalToolName(name)
	defer func() {
		if rpcErr == nil && !res.IsError && res.StructuredContent == nil {
			res.StructuredContent = envelopeForResult(res)
		}
	}()
	if _, perr := s.reloadPolicy(); perr != nil {
		return toolError(policyDeniedError("operator policy could not be loaded: %s", scrubErrorText(perr.Error()))), nil
	}
	if perr := s.checkToolPolicy(name); perr != nil {
		return toolError(perr), nil
	}
	if berr := s.checkBudgetBefore(name); berr != nil {
		return toolError(berr), nil
	}
	defer func() {
		s.recordBudgetAfter(name, res)
	}()
	if isSessionManagementTool(name) {
		release, err := s.acquireSessionToolLock(ctx)
		if err != nil {
			return toolError(err), nil
		}
		defer release()
	}
	handlers := s.toolHandlers
	if handlers == nil {
		// Servers constructed without New have no prebuilt registry.
		handlers = s.buildToolHandlers()
	}
	if fn := handlers[name]; fn != nil {
		return fn(ctx, args)
	}
	return ToolResult{}, &rpcError{Code: codeInvalidParams, Message: "unknown tool: " + name}
}

// buildToolHandlers indexes all MCP tools by canonical name.
func (s *Server) buildToolHandlers() map[string]serverToolHandler {
	wrap := func(fn func(context.Context, string, map[string]any) (ToolResult, bool, *rpcError), toolName string) serverToolHandler {
		return func(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
			res, _, rpcErr := fn(ctx, toolName, args)
			return res, rpcErr
		}
	}
	m := make(map[string]serverToolHandler, len(s.tools))
	m["run_flow"] = func(ctx context.Context, args map[string]any) (ToolResult, *rpcError) {
		return s.runFlowTool(ctx, args), nil
	}
	m["kite_capabilities"] = func(context.Context, map[string]any) (ToolResult, *rpcError) {
		return s.capabilitiesResult(), nil
	}
	m["navigate"] = s.handleNavigate
	m["snapshot"] = s.handleSnapshot
	m["evaluate"] = s.handleEvaluate
	m["evaluate_batch"] = s.handleEvaluateBatch
	m["click"] = s.handleClick
	m["fill"] = s.handleFill
	m["get_attribute"] = s.handleGetAttribute
	m["get_css_styles"] = s.handleGetCSSStyles
	m["find"] = s.handleFind
	m["expect"] = s.handleExpect

	register := func(fn func(context.Context, string, map[string]any) (ToolResult, bool, *rpcError), names ...string) {
		for _, n := range names {
			m[n] = wrap(fn, n)
		}
	}
	register(s.callExtraObserve,
		"list_frames", "wait", "list_console_messages", "observe",
		"list_network_requests", "get_network_request", "fingerprint_report",
		"behavior_probe", "check_challenge", "handoff", "diagnose", "web_vitals",
	)
	register(s.callExtraReadExtract, "read", "extract", "grep", "get_html")
	register(s.callExtraInteract,
		"go_back", "go_forward", "reload", "type", "press_key", "key_down", "key_up",
		"mouse", "human_pause", "hover", "drop", "select_option", "scroll", "drag",
		"handle_dialog", "upload_file", "fill_form", "act", "batch",
	)
	register(s.callExtraState,
		"resize", "emulate", "permissions", "clipboard", "tabs", "session",
		"get_cookies", "set_cookies", "clear_cookies", "local_storage", "session_storage",
		"save_state", "load_state", "route", "list_routes", "unroute",
		"profile_create", "profile_show", "profile_export", "profile_list", "close_browser",
	)
	register(s.callExtraMedia,
		"screenshot", "pdf", "trace_start", "trace_stop", "trace_analyze", "trace_export",
		"screencast_start", "screencast_stop", "heap_snapshot", "export_har",
		"performance_metrics", "downloads", "lighthouse_audit",
	)
	register(s.callPipelineTool,
		"dismiss_consent", "wait_idle", "parallel_tabs", "scroll_collect",
		"watch_extract", "download_assets",
	)
	return m
}

func sameNormalizedURL(a, b string) bool {
	if a == b {
		return true
	}
	ua, errA := url.Parse(strings.TrimSpace(a))
	ub, errB := url.Parse(strings.TrimSpace(b))
	if errA != nil || errB != nil {
		return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
	}
	if !strings.EqualFold(ua.Scheme, ub.Scheme) || normalizedURLHost(ua) != normalizedURLHost(ub) {
		return false
	}
	pa := ua.EscapedPath()
	pb := ub.EscapedPath()
	if pa == "" {
		pa = "/"
	}
	if pb == "" {
		pb = "/"
	}
	return pa == pb && ua.RawQuery == ub.RawQuery
}

// normalizedURLHost lowercases the host and drops the default port for the
// scheme so http://host:80/ and http://host/ compare equal.
func normalizedURLHost(u *url.URL) string {
	host := strings.ToLower(u.Host)
	switch {
	case strings.EqualFold(u.Scheme, "http") && strings.HasSuffix(host, ":80"):
		host = strings.TrimSuffix(host, ":80")
	case strings.EqualFold(u.Scheme, "https") && strings.HasSuffix(host, ":443"):
		host = strings.TrimSuffix(host, ":443")
	}
	return host
}
