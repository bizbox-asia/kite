// Package mcp exposes Kite over the Model Context Protocol (stdio).
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// Options configures the MCP server.
type Options struct {
	ServerName    string
	ServerVersion string
	// CDPEndpoint attaches to a running browser instead of launching one.
	CDPEndpoint    string
	BrowserOptions []kite.Option
	// OutputDir confines all file outputs (default <cwd>/tmp).
	OutputDir string
	// ProfileRoot confines profile_* and session.profile_dir paths (default
	// <OutputDir>/profiles).
	ProfileRoot string
	// MaxSessions caps concurrent browser sessions (default 8, max 32).
	MaxSessions int
	// DownloadDir opts in to browser downloads inside OutputDir. Empty disables
	// downloads by default.
	DownloadDir string
	// AllowAbsolutePaths allows absolute paths inside OutputDir.
	AllowAbsolutePaths bool
	// Overwrite allows overwriting existing output files.
	Overwrite bool
	// UploadRoots restricts files accepted by upload_file/drop (default
	// <cwd>/uploads).
	UploadRoots []string
	// IncludeSecrets returns plaintext password values from snapshot and
	// get_attribute, and preserves raw values in telemetry/HAR outputs. Off by
	// default.
	IncludeSecrets bool
	// CaptureBodies enables opt-in eager response-body capture. When
	// MaxBodyBytes is 0, the Kite default of 64 KiB per text-like response is
	// used. Off by default.
	CaptureBodies bool
	// MaxBodyBytes caps eager response-body capture per entry. A positive value
	// also enables eager capture. Off by default.
	MaxBodyBytes int
	// AllowPrivateNet permits navigation to loopback, private, and link-local
	// addresses (blocked by default to prevent SSRF).
	AllowPrivateNet bool
	// Stderr is where audit messages are written (default os.Stderr).
	Stderr io.Writer
	// NavigateSettle controls whether navigations wait for the adaptive DOM
	// settle period after readyState complete. Nil uses the Kite default (true).
	NavigateSettle *bool
	// CallTimeout is the default per-call timeout for tools/call (default 30s;
	// negative disables the default timeout). Long-running tools such as
	// navigate, wait, lighthouse_audit, screencast_stop, and trace_stop use at
	// least 3m.
	CallTimeout time.Duration
	// AutoBypass enables opt-in automatic handling of detected CAPTCHA and
	// anti-bot challenges for navigate, act, and check_challenge. Off by
	// default: challenges require human handoff and are never interacted with.
	AutoBypass bool
	// BypassStrategies are the handlers used when AutoBypass is enabled. When
	// empty and AutoBypass is true, the built-in ClickCheckboxBypass strategy
	// is used.
	BypassStrategies []kite.BypassStrategy
	// BypassTimeout bounds each bypass attempt (0 uses the Kite default 5s).
	BypassTimeout time.Duration
	// BypassMaxAttempts bounds attempts per challenge (0 uses the Kite default
	// 1, capped at 3).
	BypassMaxAttempts int
	// Toolset selects which MCP tools are exposed: "full" (default), "core",
	// "scrape", "interact", or "audit".
	Toolset string
	// Warm pre-launches the default browser session when true.
	Warm bool
	// Headless reports whether the browser runs without a UI (capabilities).
	Headless bool
	// AuditLog enables a structured JSONL audit log at this path (0600).
	// Empty disables the audit log.
	AuditLog string
	// AuditMaxMB rotates the audit log after this many MiB, keeping 3 rotated
	// files (<= 0 uses the default 10).
	AuditMaxMB int
	// PolicyPath loads a fail-closed operator policy JSON document that can
	// only narrow the effective flags, tools, hosts, paths, secrets and limits.
	// Empty disables policy enforcement.
	PolicyPath string
	// MaxCalls, MaxBytesOut, and MaxWallMs set optional per-session guardrails
	// (0 = unlimited). Exceeding a budget fails closed with budget_exceeded.
	MaxCalls    int
	MaxBytesOut int
	MaxWallMs   int
}

type memArtifact struct {
	data     []byte
	mimeType string
}

type serverToolHandler func(ctx context.Context, args map[string]any) (ToolResult, *rpcError)

// Server is a minimal MCP stdio server backed by Kite.
type Server struct {
	opts         Options
	tools        []Tool
	toolIndex    map[string]int
	toolHandlers map[string]serverToolHandler
	toolsListRaw json.RawMessage

	memMu        sync.Mutex
	memArtifacts map[string]memArtifact
	memOrder     []string
	memBytes     int

	// launchBrowser is the browser constructor used by ensureBrowserSession.
	// It is kite.Launch in production and replaceable in tests.
	launchBrowser func(ctx context.Context, opts ...kite.Option) (*kite.Browser, error)

	// sessionToolLock (capacity 1) serializes tools that mutate shared
	// browser/session/tab state: session, tabs and close_browser.
	sessionToolLock chan struct{}

	logMu         sync.Mutex
	sessions      map[string]*browserSession
	mu            sync.Mutex
	activeSession string
	audit         *auditLogger

	policyMu     sync.Mutex
	policyLoaded bool
	policyMod    time.Time
	policySize   int64
	policyDoc    *Policy
	policyErr    error
}

// New creates a server. Nothing is launched until the first tool that needs a
// page.
func New(opts Options) *Server {
	if opts.ServerName == "" {
		opts.ServerName = "Kite MCP"
	}
	if opts.ServerVersion == "" {
		opts.ServerVersion = kite.Version
	}
	s := &Server{
		opts:            opts,
		tools:           filterToolsByToolset(toolDefs(), opts.Toolset),
		sessionToolLock: make(chan struct{}, 1),
		sessions:        map[string]*browserSession{},
		activeSession:   "default",
	}
	if opts.AuditLog != "" {
		mb := opts.AuditMaxMB
		if mb <= 0 {
			mb = 10
		}
		s.audit = newAuditLogger(opts.AuditLog, int64(mb)<<20, 3)
		if err := s.audit.ensureOpen(); err != nil {
			s.logStderr("audit-log: %v", err)
		}
	}
	if _, err := s.reloadPolicy(); err != nil {
		s.logStderr("%v", err)
	}
	// With auto-bypass enabled, check_challenge may click/run a strategy, so it
	// is no longer a read-only tool for this server instance.
	if opts.AutoBypass {
		for i := range s.tools {
			if s.tools[i].Name == "check_challenge" && s.tools[i].Annotations != nil {
				ann := *s.tools[i].Annotations
				ann.ReadOnlyHint = false
				s.tools[i].Annotations = &ann
			}
		}
	}
	s.toolIndex = make(map[string]int, len(s.tools))
	for i := range s.tools {
		s.toolIndex[s.tools[i].Name] = i
	}
	s.toolHandlers = s.buildToolHandlers()
	if raw, err := json.Marshal(map[string]any{"tools": s.tools}); err == nil {
		s.toolsListRaw = json.RawMessage(raw)
	}
	return s
}

// WarmUp pre-launches the default browser session and opens an initial tab so
// the first tool call incurs zero cold-start latency.
func (s *Server) WarmUp(ctx context.Context) error {
	_, err := s.currentPage(ctx)
	return err
}

var toolsetAllowlists = map[string]map[string]bool{
	"core": {
		"navigate": true, "snapshot": true, "act": true, "read": true,
		"extract": true, "find": true, "grep": true, "wait": true,
		"human_pause": true, "tabs": true, "screenshot": true, "click": true, "fill": true,
		"evaluate": true, "run_flow": true, "close_browser": true,
		"diagnose": true, "behavior_probe": true, "kite_capabilities": true, "handoff": true,
	},
	"scrape": {
		"navigate": true, "read": true, "extract": true, "grep": true,
		"snapshot": true, "wait": true, "tabs": true, "list_frames": true,
		"get_cookies": true, "run_flow": true, "close_browser": true,
		"diagnose": true, "kite_capabilities": true, "handoff": true,
	},
	"interact": {
		"navigate": true, "snapshot": true, "act": true, "click": true,
		"fill": true, "type": true, "press_key": true, "select_option": true,
		"fill_form": true, "wait": true, "human_pause": true, "tabs": true, "run_flow": true,
		"close_browser": true, "diagnose": true, "behavior_probe": true, "kite_capabilities": true, "handoff": true,
	},
	"audit": {
		"navigate": true, "observe": true, "list_console_messages": true,
		"list_network_requests": true, "get_network_request": true,
		"web_vitals": true, "lighthouse_audit": true, "trace_start": true,
		"trace_stop": true, "heap_snapshot": true, "close_browser": true,
		"kite_capabilities": true,
	},
}

func filterToolsByToolset(all []Tool, toolset string) []Tool {
	keep := toolsetAllowlists[strings.ToLower(strings.TrimSpace(toolset))]
	if keep == nil {
		return all
	}
	return filterToolMap(all, keep)
}

func filterToolMap(all []Tool, keep map[string]bool) []Tool {
	out := make([]Tool, 0, len(keep))
	for _, t := range all {
		if keep[t.Name] {
			out = append(out, t)
		}
	}
	return out
}

func (s *Server) pathPolicy() PathPolicy {
	root, ok := s.effectiveOutputRoot()
	return PathPolicy{
		Root:           root,
		AllowAbsolute:  s.opts.AllowAbsolutePaths,
		AllowOverwrite: s.opts.Overwrite,
		Disabled:       !ok,
	}
}

func (s *Server) profilePathPolicy() PathPolicy {
	root := s.opts.ProfileRoot
	if root == "" {
		base, ok := s.effectiveOutputRoot()
		if !ok {
			return PathPolicy{Disabled: true}
		}
		if base != "" {
			root = filepath.Join(base, "profiles")
		}
	}
	return PathPolicy{
		Root:           root,
		AllowAbsolute:  s.opts.AllowAbsolutePaths,
		AllowOverwrite: s.opts.Overwrite,
	}
}

func (s *Server) logStderr(format string, args ...any) {
	w := s.opts.Stderr
	if w == nil {
		w = os.Stderr
	}
	s.logMu.Lock()
	defer s.logMu.Unlock()
	_, _ = fmt.Fprintf(w, format+"\n", args...)
}

// Tool is one MCP tool definition.
type Tool struct {
	Name         string           `json:"name"`
	Title        string           `json:"title"`
	Description  string           `json:"description"`
	InputSchema  map[string]any   `json:"inputSchema"`
	OutputSchema map[string]any   `json:"outputSchema,omitempty"`
	Annotations  *ToolAnnotations `json:"annotations,omitempty"`
}

// ToolAnnotations carries the MCP behavior hints for one tool. The boolean
// fields deliberately have no omitempty: clients distinguish an explicit
// false from an omitted hint.
type ToolAnnotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
	IdempotentHint  bool `json:"idempotentHint"`
	OpenWorldHint   bool `json:"openWorldHint"`
}

// Content is one block of a tool result.
type Content struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
}

// ToolResult is the result of tools/call.
type ToolResult struct {
	Content []Content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
	// StructuredContent carries machine-readable fields for clients that speak
	// MCP structured tool output (2025-06-18+); older clients ignore it.
	StructuredContent any `json:"structuredContent,omitempty"`
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("%d: %s", e.Code, e.Message) }

const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

// Serve reads JSON-RPC messages from r and writes responses to w until r is
// closed. stdout must carry nothing but protocol messages.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	serveCtx, cancelServe := context.WithCancel(ctx)
	var (
		inflightMu sync.Mutex
		inflight   = map[string]context.CancelFunc{}
		wg         sync.WaitGroup
		sem        = make(chan struct{}, 16)
	)
	defer func() {
		cancelServe()
		wg.Wait()
		_ = s.Close()
	}()

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var writeMu sync.Mutex
	write := func(v any) {
		b, err := json.Marshal(v)
		if err != nil {
			return
		}
		b = append(b, '\n')
		writeMu.Lock()
		defer writeMu.Unlock()
		_, _ = w.Write(b)
	}

	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			write(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: codeParseError, Message: "parse error"}})
			continue
		}
		if req.ID == nil {
			if req.Method == "notifications/cancelled" {
				var p struct {
					RequestID json.RawMessage `json:"requestId"`
				}
				if json.Unmarshal(req.Params, &p) == nil && len(p.RequestID) > 0 {
					key := string(bytes.TrimSpace(p.RequestID))
					inflightMu.Lock()
					cancel := inflight[key]
					inflightMu.Unlock()
					if cancel != nil {
						cancel()
					}
				}
			}
			continue
		}
		if req.Method == "tools/list" && len(s.toolsListRaw) > 0 {
			idRaw := bytes.TrimSpace(req.ID)
			buf := make([]byte, 0, len(s.toolsListRaw)+len(idRaw)+48)
			buf = append(buf, `{"jsonrpc":"2.0","id":`...)
			buf = append(buf, idRaw...)
			buf = append(buf, `,"result":`...)
			buf = append(buf, s.toolsListRaw...)
			buf = append(buf, '}', '\n')
			writeMu.Lock()
			_, _ = w.Write(buf)
			writeMu.Unlock()
			continue
		}
		if req.Method == "tools/call" {
			idKey := string(bytes.TrimSpace(req.ID))
			reqCtx, cancel := context.WithCancel(serveCtx)
			inflightMu.Lock()
			inflight[idKey] = cancel
			inflightMu.Unlock()
			wg.Add(1)
			go func(r request, cctx context.Context, cfn context.CancelFunc, key string) {
				defer wg.Done()
				defer func() {
					inflightMu.Lock()
					delete(inflight, key)
					inflightMu.Unlock()
					cfn()
				}()
				select {
				case sem <- struct{}{}:
				case <-cctx.Done():
					return
				}
				defer func() { <-sem }()
				defer func() {
					if rec := recover(); rec != nil {
						s.logStderr("mcp tools/call panic: %v", rec)
						write(&response{
							JSONRPC: "2.0",
							ID:      r.ID,
							Result:  toolError(fmt.Errorf("internal panic: %v", rec)),
						})
					}
				}()
				if resp := s.handle(cctx, r); resp != nil {
					write(resp)
				}
			}(req, reqCtx, cancel, idKey)
			continue
		}
		if resp := s.handle(ctx, req); resp != nil {
			write(resp)
		}
	}
	return scanner.Err()
}

func (s *Server) handle(ctx context.Context, req request) (resp *response) {
	resp = &response{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		proto := "2024-11-05"
		var initParams struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 && json.Unmarshal(req.Params, &initParams) == nil {
			switch initParams.ProtocolVersion {
			case "2024-11-05", "2025-03-26", "2025-06-18":
				proto = initParams.ProtocolVersion
			}
		}
		resp.Result = map[string]any{
			"protocolVersion": proto,
			"capabilities": map[string]any{
				"tools":     map[string]any{},
				"resources": map[string]any{},
				"prompts":   map[string]any{},
			},
			"serverInfo":   map[string]any{"name": s.opts.ServerName, "version": s.opts.ServerVersion},
			"instructions": s.capabilitiesJSON(),
		}
	case "server/discover":
		resp.Result = map[string]any{
			"protocolVersion":           "2025-06-18",
			"supportedProtocolVersions": []string{"2024-11-05", "2025-03-26", "2025-06-18"},
			"capabilities": map[string]any{
				"tools":     map[string]any{},
				"resources": map[string]any{},
				"prompts":   map[string]any{},
			},
			"serverInfo":   map[string]any{"name": s.opts.ServerName, "version": s.opts.ServerVersion},
			"instructions": s.capabilitiesJSON(),
		}
	case "ping":
		resp.Result = map[string]any{}
	case "resources/list":
		resp.Result = map[string]any{"resources": s.listResources()}
	case "resources/templates/list":
		resp.Result = map[string]any{"resourceTemplates": s.listResourceTemplates()}
	case "resources/read":
		res, rpcErr := s.readResource(ctx, req.Params)
		if rpcErr != nil {
			resp.Error = rpcErr
		} else {
			resp.Result = res
		}
	case "prompts/list":
		resp.Result = map[string]any{"prompts": s.listPrompts()}
	case "prompts/get":
		res, rpcErr := s.getPrompt(req.Params)
		if rpcErr != nil {
			resp.Error = rpcErr
		} else {
			resp.Result = res
		}
	case "tools/list":
		resp.Result = map[string]any{"tools": s.tools}
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			resp.Error = &rpcError{Code: codeInvalidParams, Message: "invalid tools/call params: " + err.Error()}
			break
		}
		params.Name = canonicalToolName(params.Name)
		if s.audit != nil {
			started := time.Now()
			auditSession := s.activeSessionName()
			defer func() {
				s.auditToolCall(params.Name, auditSession, started, resp, params.Arguments)
			}()
		}
		if s.policyActive() {
			if _, perr := s.reloadPolicy(); perr != nil {
				resp.Result = toolError(policyDeniedError("operator policy could not be loaded: %s", scrubErrorText(perr.Error())))
				break
			}
			if perr := s.checkToolPolicy(params.Name); perr != nil {
				resp.Result = toolError(perr)
				break
			}
		}
		if tool, ok := s.toolByName(params.Name); ok {
			if err := validateToolArgs(tool, params.Arguments); err != nil {
				resp.Result = toolError(err)
				break
			}
		} else if tset := strings.ToLower(strings.TrimSpace(s.opts.Toolset)); tset != "" && tset != "full" {
			resp.Result = toolError(fmt.Errorf("tool %q is not enabled in toolset %q", params.Name, s.opts.Toolset))
			break
		}
		callCtx := ctx
		var cancel context.CancelFunc
		if d := s.toolTimeout(params.Name, params.Arguments); d > 0 {
			callCtx, cancel = context.WithTimeout(ctx, d)
		}
		result, rpcErr := s.callTool(callCtx, params.Name, params.Arguments)
		if cancel != nil {
			cancel()
		}
		if rpcErr != nil {
			resp.Error = rpcErr
			break
		}
		resp.Result = result
	default:
		resp.Error = &rpcError{Code: codeMethodNotFound, Message: "method not found: " + req.Method}
	}
	return resp
}

func (s *Server) activeBrowser() *kite.Browser {
	s.mu.Lock()
	sess := s.sessions[s.activeSession]
	s.mu.Unlock()
	if sess == nil {
		return nil
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.browser
}

func (s *Server) activePage() *kite.Page {
	s.mu.Lock()
	sess := s.sessions[s.activeSession]
	s.mu.Unlock()
	if sess == nil {
		return nil
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.page
}

func (s *Server) currentPage(ctx context.Context) (*kite.Page, error) {
	b, sess, err := s.ensureBrowserSession(ctx)
	if err != nil {
		return nil, err
	}
	// Serialize page creation per session without holding Server.mu across CDP.
	sess.launchMu.Lock()
	defer sess.launchMu.Unlock()

	sess.mu.Lock()
	existing := sess.page
	sess.mu.Unlock()
	if existing != nil && !existing.Closed() {
		return existing, nil
	}

	p, err := b.Page(ctx, "")
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.sessions[sess.id] != sess {
		s.mu.Unlock()
		_ = p.Close(ctx)
		return nil, fmt.Errorf("session %q closed during page creation", sess.id)
	}
	sess.mu.Lock()
	if sess.pages == nil {
		sess.pages = map[string]*kite.Page{}
	}
	sess.browser = b
	sess.page = p
	sess.pages[p.TargetID] = p
	sess.mu.Unlock()
	s.mu.Unlock()
	return p, nil
}

// Close shuts all managed browser sessions down (attach mode leaves them running).
func (s *Server) Close() error {
	s.mu.Lock()
	var browsers []*kite.Browser
	seen := map[*kite.Browser]bool{}
	for _, sess := range s.sessions {
		if sess == nil {
			continue
		}
		sess.mu.Lock()
		if sess.browser != nil && !seen[sess.browser] {
			seen[sess.browser] = true
			browsers = append(browsers, sess.browser)
		}
		sess.mu.Unlock()
	}
	s.sessions = map[string]*browserSession{}
	s.activeSession = ""
	s.mu.Unlock()

	var firstErr error
	for _, b := range browsers {
		if err := b.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if s.audit != nil {
		s.audit.close()
	}
	return firstErr
}

func (s *Server) toolTimeout(name string, args map[string]any) time.Duration {
	if s.opts.CallTimeout < 0 {
		return 0
	}
	base := s.opts.CallTimeout
	if base == 0 {
		base = 30 * time.Second
	}
	switch name {
	case "navigate", "go_back", "go_forward", "reload", "wait", "human_pause", "lighthouse_audit", "screencast_stop", "trace_stop", "act", "batch",
		"pdf", "heap_snapshot", "export_har", "screenshot":
		if base < 3*time.Minute {
			base = 3 * time.Minute
		}
	case "read":
		if args != nil {
			ss, _ := numberArg(args, "scroll_steps")
			wm, _ := numberArg(args, "wait_ms")
			if (ss > 0 || wm > 0) && base < 3*time.Minute {
				base = 3 * time.Minute
			}
		}
	case "extract":
		if args != nil && args["pagination"] != nil && base < 3*time.Minute {
			base = 3 * time.Minute
		}
	}
	if args != nil {
		if raw, ok := args["timeout_ms"].(float64); ok && raw > 0 {
			requested := time.Duration(raw)*time.Millisecond + 5*time.Second
			if requested > base {
				base = requested
			}
		}
	}
	return base
}

func validateCDPEndpoint(raw string) error {
	if raw == "" {
		return nil
	}
	if strings.ContainsAny(raw, "\r\n\x00") {
		return fmt.Errorf("invalid cdp endpoint: contains control characters")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid cdp endpoint: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "ws", "wss", "http", "https":
	default:
		return fmt.Errorf("invalid cdp endpoint scheme %q (want ws, wss, http, or https)", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("invalid cdp endpoint %q: missing host", raw)
	}
	return nil
}

func stringArg(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	v, _ := args[key].(string)
	return v
}

func argString(args map[string]any, key string) (string, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return "", fmt.Errorf("missing %s", key)
	}
	v, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string, got %T", key, raw)
	}
	return v, nil
}
