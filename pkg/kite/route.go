package kite

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// RouteResponse is a mocked response returned for matching requests.
type RouteResponse struct {
	Status      int
	Body        string
	ContentType string
	// Headers are extra response headers for fulfilled responses.
	Headers map[string]string
	// Action is "fulfill" (default), "abort" (fail the request) or
	// "continue" (let it reach the network).
	Action string
	// DelayMs delays the action without blocking other requests.
	DelayMs int
	// Method optionally restricts matching to a single HTTP method (e.g. POST).
	Method string
	// ResourceType optionally restricts matching to a CDP ResourceType (e.g. Image).
	ResourceType string
	// IsBase64 indicates Body is base64-encoded binary data.
	IsBase64 bool
	// ContinueHeaders overrides request headers when Action == "continue".
	ContinueHeaders map[string]string
	// ContinuePostData overrides request body when Action == "continue".
	ContinuePostData string
}

// RouteInfo describes one registered route.
type RouteInfo struct {
	ID           string `json:"id,omitempty"`
	Pattern      string `json:"pattern"`
	Action       string `json:"action,omitempty"`
	Status       int    `json:"status,omitempty"`
	ContentType  string `json:"contentType,omitempty"`
	DelayMs      int    `json:"delayMs,omitempty"`
	BodyLen      int    `json:"bodyLen,omitempty"`
	Method       string `json:"method,omitempty"`
	ResourceType string `json:"resourceType,omitempty"`
}

type routeRule struct {
	id      string
	pattern string
	resp    RouteResponse
}

const (
	maxRouteRules    = 128
	maxGlobLen       = 512
	maxGlobWildcards = 8
)

func normalizeGlobPattern(pattern string) (string, error) {
	if len(pattern) > maxGlobLen {
		return "", fmt.Errorf("route: glob pattern too long (%d > %d)", len(pattern), maxGlobLen)
	}
	for strings.Contains(pattern, "**") {
		pattern = strings.ReplaceAll(pattern, "**", "*")
	}
	if strings.Count(pattern, "*") > maxGlobWildcards {
		return "", fmt.Errorf("route: too many wildcards in pattern (%d > %d)", strings.Count(pattern, "*"), maxGlobWildcards)
	}
	return pattern, nil
}

// patternToRegexp turns a glob (* = any run of characters) into a regexp.
func patternToRegexp(pattern string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString("^")
	parts := strings.Split(pattern, "*")
	for i, part := range parts {
		if i > 0 {
			b.WriteString(".*")
		}
		b.WriteString(regexp.QuoteMeta(part))
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}

// Route mocks requests whose URL matches pattern (glob). Matching requests
// are answered with resp instead of being sent to the network.
func (b *Browser) Route(ctx context.Context, pattern string, resp RouteResponse) error {
	_, err := b.RouteWithID(ctx, pattern, resp)
	return err
}

// RouteWithID registers a route like Route and returns its stable id. Replacing
// an existing rule with the same pattern/method/resourceType preserves its id.
func (b *Browser) RouteWithID(ctx context.Context, pattern string, resp RouteResponse) (string, error) {
	switch resp.Action {
	case "", "fulfill", "abort", "continue":
	default:
		return "", fmt.Errorf("route: unknown action %q", resp.Action)
	}
	var err error
	pattern, err = normalizeGlobPattern(pattern)
	if err != nil {
		return "", err
	}
	b.routeMu.Lock()
	replaced := false
	id := ""
	for i := range b.routes {
		r := &b.routes[i]
		if r.pattern == pattern && strings.EqualFold(r.resp.Method, resp.Method) && strings.EqualFold(r.resp.ResourceType, resp.ResourceType) {
			id = r.id
			if id == "" {
				id = b.nextRouteIDLocked()
			}
			b.routes[i] = routeRule{id: id, pattern: pattern, resp: resp}
			replaced = true
			break
		}
	}
	if !replaced {
		if len(b.routes) >= maxRouteRules {
			b.routeMu.Unlock()
			return "", fmt.Errorf("route: max route limit (%d) reached", maxRouteRules)
		}
		id = b.nextRouteIDLocked()
		b.routes = append([]routeRule{{id: id, pattern: pattern, resp: resp}}, b.routes...)
	}
	sortRoutesBySpecificity(b.routes)
	snap := make([]routeRule, len(b.routes))
	copy(snap, b.routes)
	b.routesSnap.Store(&snap)
	hasPolicy := b.urlPolicy != nil
	b.fetchEnabled = true
	params := fetchEnableParamsForRoutesAndPolicy(snap, hasPolicy)
	b.routeMu.Unlock()

	var firstErr error
	for _, session := range b.allFetchSessions() {
		if err := b.conn.Call(ctx, session, "Fetch.enable", params, nil); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return id, firstErr
}

func (b *Browser) nextRouteIDLocked() string {
	b.routeSeq++
	return fmt.Sprintf("route-%d", b.routeSeq)
}

func fetchEnableParamsForRoutes(routes []routeRule) map[string]any {
	if len(routes) == 0 || len(routes) > 32 {
		return map[string]any{"patterns": []map[string]any{{"urlPattern": "*"}}}
	}
	patterns := make([]map[string]any, 0, len(routes))
	for _, r := range routes {
		if r.pattern == "" || r.pattern == "*" || strings.Contains(r.pattern, "?") {
			return map[string]any{"patterns": []map[string]any{{"urlPattern": "*"}}}
		}
		p := map[string]any{"urlPattern": r.pattern}
		if r.resp.ResourceType != "" {
			p["resourceType"] = r.resp.ResourceType
		}
		patterns = append(patterns, p)
	}
	return map[string]any{"patterns": patterns}
}

// fetchEnableParamsForRoutesAndPolicy adds a wildcard pattern when a URL
// policy is active so every intercepted request (documents, redirects, fetch,
// XHR, EventSource, WebSocket handshakes) is validated even when it does not
// match any mocked route.
func fetchEnableParamsForRoutesAndPolicy(routes []routeRule, enforcePolicy bool) map[string]any {
	var params map[string]any
	if len(routes) == 0 {
		params = map[string]any{"patterns": []map[string]any{}}
	} else {
		params = fetchEnableParamsForRoutes(routes)
	}
	if !enforcePolicy {
		return params
	}
	patterns, _ := params["patterns"].([]map[string]any)
	for _, p := range patterns {
		if p["urlPattern"] == "*" {
			if _, hasType := p["resourceType"]; !hasType {
				return params
			}
		}
	}
	patterns = append(patterns, map[string]any{"urlPattern": "*"})
	return map[string]any{"patterns": patterns}
}

// allFetchSessions returns the CDP session id of every attached page and child session.
func (b *Browser) allFetchSessions() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, 0, len(b.pages)+len(b.childSessions))
	for _, p := range b.pages {
		out = append(out, p.SessionID)
	}
	for cs := range b.childSessions {
		out = append(out, cs)
	}
	return out
}

// pageSessions returns the CDP session id of every attached page.
func (b *Browser) pageSessions() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, 0, len(b.pages))
	for _, p := range b.pages {
		out = append(out, p.SessionID)
	}
	return out
}

// enableFetchForPage turns on request interception for a page when routes
// are active. Fetch must be enabled per page session, not on the browser
// session.
func (b *Browser) enableFetchForPage(ctx context.Context, session string) error {
	b.routeMu.RLock()
	enabled := b.fetchEnabled || len(b.routes) > 0 || b.urlPolicy != nil
	var routes []routeRule
	if len(b.routes) > 0 {
		routes = make([]routeRule, len(b.routes))
		copy(routes, b.routes)
	}
	hasPolicy := b.urlPolicy != nil
	b.routeMu.RUnlock()
	if !enabled {
		return nil
	}
	return b.conn.Call(ctx, session, "Fetch.enable", fetchEnableParamsForRoutesAndPolicy(routes, hasPolicy), nil)
}

// Unroute removes one mocked pattern. Passing "" removes all routes.
func (b *Browser) Unroute(ctx context.Context, pattern string) error {
	return b.UnrouteRule(ctx, pattern, "", "")
}

// UnrouteRule removes routes matching pattern (and optional method / resourceType).
func (b *Browser) UnrouteRule(ctx context.Context, pattern, method, resourceType string) error {
	if pattern != "" {
		norm, err := normalizeGlobPattern(pattern)
		if err != nil {
			return err
		}
		pattern = norm
	}
	b.routeMu.Lock()
	if pattern == "" && method == "" && resourceType == "" {
		b.routes = nil
	} else {
		kept := b.routes[:0]
		for _, r := range b.routes {
			matchPat := pattern == "" || r.pattern == pattern
			matchMeth := method == "" || strings.EqualFold(r.resp.Method, method)
			matchRT := resourceType == "" || strings.EqualFold(r.resp.ResourceType, resourceType)
			if !(matchPat && matchMeth && matchRT) {
				kept = append(kept, r)
			}
		}
		b.routes = kept
	}
	hasPolicy := b.urlPolicy != nil
	disable := len(b.routes) == 0 && !hasPolicy && b.fetchEnabled
	if len(b.routes) == 0 {
		b.routesSnap.Store(nil)
	} else {
		snap := make([]routeRule, len(b.routes))
		copy(snap, b.routes)
		b.routesSnap.Store(&snap)
	}
	if disable {
		b.fetchEnabled = false
	}
	snap := make([]routeRule, len(b.routes))
	copy(snap, b.routes)
	params := fetchEnableParamsForRoutesAndPolicy(snap, hasPolicy)
	b.routeMu.Unlock()

	if disable {
		for _, session := range b.allFetchSessions() {
			_ = b.conn.Call(ctx, session, "Fetch.disable", nil, nil)
		}
		return nil
	}
	for _, session := range b.allFetchSessions() {
		_ = b.conn.Call(ctx, session, "Fetch.enable", params, nil)
	}
	return nil
}

// UnrouteAll removes every mocked route.
func (b *Browser) UnrouteAll(ctx context.Context) error {
	return b.Unroute(ctx, "")
}

// UnrouteID removes only the route with the given id (from RouteWithID or
// RouteList). An unknown id is a no-op.
func (b *Browser) UnrouteID(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("unroute: id must not be empty")
	}
	b.routeMu.RLock()
	var pattern, method, resourceType string
	found := false
	for _, r := range b.routes {
		if r.id == id {
			pattern = r.pattern
			method = r.resp.Method
			resourceType = r.resp.ResourceType
			found = true
			break
		}
	}
	b.routeMu.RUnlock()
	if !found {
		return nil
	}
	return b.UnrouteRule(ctx, pattern, method, resourceType)
}

// matchGlob matches pattern (where '*' matches any run of bytes) against s
// with zero allocations.
func matchGlob(pattern, s string) bool {
	if pattern == "*" {
		return true
	}
	// Fast paths for the common cases without multiple wildcards.
	first := strings.IndexByte(pattern, '*')
	if first < 0 {
		return s == pattern
	}
	last := strings.LastIndexByte(pattern, '*')
	if first == last {
		prefix := pattern[:first]
		suffix := pattern[first+1:]
		return len(s) >= len(prefix)+len(suffix) &&
			strings.HasPrefix(s, prefix) &&
			strings.HasSuffix(s, suffix)
	}
	if first == 0 && last == len(pattern)-1 {
		mid := pattern[1:last]
		if strings.IndexByte(mid, '*') < 0 {
			return strings.Contains(s, mid)
		}
	}

	// General two-pointer wildcard matcher (O(N+M) average, 0 allocs).
	pi, si := 0, 0
	starIdx := -1
	matchIdx := 0
	for si < len(s) {
		if pi < len(pattern) && pattern[pi] == s[si] {
			pi++
			si++
		} else if pi < len(pattern) && pattern[pi] == '*' {
			starIdx = pi
			matchIdx = si
			pi++
		} else if starIdx != -1 {
			pi = starIdx + 1
			matchIdx++
			si = matchIdx
		} else {
			return false
		}
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

func (b *Browser) matchRoute(url, method, resourceType string) (RouteResponse, bool) {
	matches := func(r *routeRule) bool {
		if !matchGlob(r.pattern, url) {
			return false
		}
		if r.resp.Method != "" && !strings.EqualFold(r.resp.Method, method) {
			return false
		}
		if r.resp.ResourceType != "" && !strings.EqualFold(r.resp.ResourceType, resourceType) {
			return false
		}
		return true
	}
	if snap := b.routesSnap.Load(); snap != nil {
		routes := *snap
		for i := range routes {
			if matches(&routes[i]) {
				return routes[i].resp, true
			}
		}
		return RouteResponse{}, false
	}
	b.routeMu.RLock()
	for i := range b.routes {
		if matches(&b.routes[i]) {
			resp := b.routes[i].resp
			b.routeMu.RUnlock()
			return resp, true
		}
	}
	b.routeMu.RUnlock()
	return RouteResponse{}, false
}

// ResourceBlockOptions configures BlockResources.
type ResourceBlockOptions struct {
	Types []string
	URLs  []string
}

// BlockResources aborts requests matching any resource type in Types or URL
// glob in URLs in a single batched update.
func (b *Browser) BlockResources(ctx context.Context, opts ResourceBlockOptions) error {
	rules := make([]routeRule, 0, len(opts.Types)+len(opts.URLs))
	for _, rt := range opts.Types {
		rules = append(rules, routeRule{pattern: "*", resp: RouteResponse{Action: "abort", ResourceType: rt}})
	}
	for _, u := range opts.URLs {
		norm, err := normalizeGlobPattern(u)
		if err != nil {
			return err
		}
		rules = append(rules, routeRule{pattern: norm, resp: RouteResponse{Action: "abort"}})
	}
	if len(rules) == 0 {
		return nil
	}
	b.routeMu.Lock()
	// Validate capacity before mutating so a rejected batch leaves b.routes
	// (and the published routesSnap) untouched.
	type ruleKey struct{ pattern, method, resourceType string }
	existing := make(map[ruleKey]bool, len(b.routes))
	for _, r := range b.routes {
		existing[ruleKey{r.pattern, strings.ToLower(r.resp.Method), strings.ToLower(r.resp.ResourceType)}] = true
	}
	added := 0
	for _, nr := range rules {
		k := ruleKey{nr.pattern, strings.ToLower(nr.resp.Method), strings.ToLower(nr.resp.ResourceType)}
		if !existing[k] {
			existing[k] = true
			added++
		}
	}
	if len(b.routes)+added > maxRouteRules {
		b.routeMu.Unlock()
		return fmt.Errorf("route: max route limit (%d) reached", maxRouteRules)
	}
	for _, nr := range rules {
		replaced := false
		for i := range b.routes {
			r := &b.routes[i]
			if r.pattern == nr.pattern && strings.EqualFold(r.resp.Method, nr.resp.Method) && strings.EqualFold(r.resp.ResourceType, nr.resp.ResourceType) {
				id := r.id
				if id == "" {
					id = b.nextRouteIDLocked()
				}
				nr.id = id
				b.routes[i] = nr
				replaced = true
				break
			}
		}
		if !replaced {
			nr.id = b.nextRouteIDLocked()
			b.routes = append(b.routes, nr)
		}
	}
	snap := make([]routeRule, len(b.routes))
	copy(snap, b.routes)
	b.routesSnap.Store(&snap)
	b.fetchEnabled = true
	params := fetchEnableParamsForRoutesAndPolicy(snap, b.urlPolicy != nil)
	b.routeMu.Unlock()

	var firstErr error
	for _, session := range b.allFetchSessions() {
		if err := b.conn.Call(ctx, session, "Fetch.enable", params, nil); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// RouteList returns the registered routes in match order.
func (b *Browser) RouteList() []RouteInfo {
	b.routeMu.RLock()
	defer b.routeMu.RUnlock()
	out := make([]RouteInfo, 0, len(b.routes))
	for _, r := range b.routes {
		out = append(out, RouteInfo{
			ID:           r.id,
			Pattern:      r.pattern,
			Action:       r.resp.Action,
			Status:       r.resp.Status,
			ContentType:  r.resp.ContentType,
			DelayMs:      r.resp.DelayMs,
			BodyLen:      len(r.resp.Body),
			Method:       r.resp.Method,
			ResourceType: r.resp.ResourceType,
		})
	}
	return out
}

type routeJob struct {
	sessionID    string
	requestID    string
	requestURL   string
	resourceType string
	resp         RouteResponse
	hasRoute     bool
}

func (b *Browser) validateURLPolicy(rawURL string) error {
	b.routeMu.RLock()
	fn := b.urlPolicy
	b.routeMu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn(rawURL)
}

func (b *Browser) setURLPolicyError(sessionID string, err error) {
	if sessionID == "" || err == nil {
		return
	}
	b.policyMu.Lock()
	if b.policyErrs == nil {
		b.policyErrs = map[string]error{}
	}
	b.policyErrs[sessionID] = err
	b.policyMu.Unlock()
}

func (b *Browser) takeURLPolicyError(sessionID string) error {
	b.policyMu.Lock()
	defer b.policyMu.Unlock()
	if b.policyErrs == nil {
		return nil
	}
	err := b.policyErrs[sessionID]
	delete(b.policyErrs, sessionID)
	return err
}

func (b *Browser) clearURLPolicyError(sessionID string) {
	b.policyMu.Lock()
	if b.policyErrs != nil {
		delete(b.policyErrs, sessionID)
	}
	b.policyMu.Unlock()
}

func (b *Browser) routeWorker() {
	for {
		select {
		case <-b.stopEvents:
			return
		case job := <-b.routeJobs:
			b.dispatchRouteJob(job)
		}
	}
}

func (b *Browser) dispatchRouteJob(job routeJob) {
	if err := b.validateURLPolicy(job.requestURL); err != nil {
		wrapped := fmt.Errorf("navigation to %s blocked: %w", job.requestURL, err)
		errSess := job.sessionID
		if job.resourceType == "Document" {
			if parentTarget := b.targetForSession(job.sessionID); parentTarget != "" {
				b.mu.Lock()
				if pg := b.pages[parentTarget]; pg != nil {
					errSess = pg.SessionID
				}
				b.mu.Unlock()
			}
			b.setURLPolicyError(errSess, wrapped)
		}
		ctx, cancel := context.WithTimeout(b.lifeContext(), 5*time.Second)
		_ = b.conn.Call(ctx, job.sessionID, "Fetch.failRequest", map[string]any{
			"requestId":   job.requestID,
			"errorReason": "BlockedByClient",
		}, nil)
		cancel()
		return
	}
	if !job.hasRoute {
		ctx, cancel := context.WithTimeout(b.lifeContext(), 5*time.Second)
		_ = b.conn.Call(ctx, job.sessionID, "Fetch.continueRequest", map[string]any{"requestId": job.requestID}, nil)
		cancel()
		return
	}
	b.applyRoute(job.sessionID, job.requestID, job.resp)
}

func (b *Browser) handleRequestPaused(sessionID string, raw json.RawMessage) {
	var e struct {
		RequestID    string `json:"requestId"`
		ResourceType string `json:"resourceType"`
		Request      struct {
			URL    string `json:"url"`
			Method string `json:"method"`
		} `json:"request"`
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		return
	}
	resp, ok := b.matchRoute(e.Request.URL, e.Request.Method, e.ResourceType)
	job := routeJob{sessionID: sessionID, requestID: e.RequestID, requestURL: e.Request.URL, resourceType: e.ResourceType, resp: resp, hasRoute: ok}
	if b.routeJobs != nil {
		select {
		case b.routeJobs <- job:
			return
		case <-b.stopEvents:
			return
		default:
			// Queue saturated: handle off eventLoop without skipping URL policy.
		}
	}
	go b.dispatchRouteJob(job)
}

// SetURLPolicy installs a URL validation callback and applies it to existing
// page sessions. It validates all intercepted HTTP(S) requests, including
// redirect targets.
func (b *Browser) SetURLPolicy(fn func(string) error) error {
	return b.SetURLPolicyWithContext(context.Background(), fn)
}

// SetURLPolicyWithContext is SetURLPolicy with a context for enabling Fetch on
// existing page sessions.
func (b *Browser) SetURLPolicyWithContext(ctx context.Context, fn func(string) error) error {
	b.routeMu.Lock()
	b.urlPolicy = fn
	b.wsGuardSource = buildWebSocketGuardScript(fn)
	hasPolicy := fn != nil
	hasRoutes := len(b.routes) > 0
	wasEnabled := b.fetchEnabled
	b.fetchEnabled = hasPolicy || hasRoutes
	snap := make([]routeRule, len(b.routes))
	copy(snap, b.routes)
	params := fetchEnableParamsForRoutesAndPolicy(snap, hasPolicy)
	enabled := b.fetchEnabled
	b.routeMu.Unlock()

	for _, session := range b.allFetchSessions() {
		if enabled {
			if err := b.conn.Call(ctx, session, "Fetch.enable", params, nil); err != nil {
				return err
			}
		} else if wasEnabled {
			if err := b.conn.Call(ctx, session, "Fetch.disable", nil, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// applyRoute runs the route action, honouring DelayMs off the event loop.
// Delayed scheduling is bounded by routeDelaySem; when saturated the caller
// waits for a slot (honouring the full delay) instead of spawning unbounded
// goroutines or dropping the delay.
func (b *Browser) applyRoute(sessionID, requestID string, resp RouteResponse) {
	if resp.DelayMs <= 0 {
		b.applyRouteNow(sessionID, requestID, resp)
		return
	}
	delayMs := resp.DelayMs
	if delayMs > 30000 {
		delayMs = 30000
	}
	sem := b.routeDelaySem
	if sem == nil {
		timer := time.NewTimer(time.Duration(delayMs) * time.Millisecond)
		select {
		case <-timer.C:
			b.applyRouteNow(sessionID, requestID, resp)
		case <-b.stopEvents:
			timer.Stop()
		}
		return
	}
	select {
	case sem <- struct{}{}:
	case <-b.stopEvents:
		return
	}
	b.workerWG.Add(1)
	go func() {
		defer b.workerWG.Done()
		defer func() { <-sem }()
		timer := time.NewTimer(time.Duration(delayMs) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-b.stopEvents:
			return
		}
		b.applyRouteNow(sessionID, requestID, resp)
	}()
}

const maxRouteBodyBytes = 16 * 1024 * 1024

// maxRouteBase64Len is the base64-encoded length of maxRouteBodyBytes.
var maxRouteBase64Len = base64.StdEncoding.EncodedLen(maxRouteBodyBytes)

// routeFulfillPayload builds the response headers and body for a fulfilled
// route. Text bodies over maxRouteBodyBytes are truncated at a UTF-8 boundary;
// base64 bodies are truncated to maxRouteBase64Len on a 4-char boundary. A
// stale Content-Length header is dropped when truncation occurred so CDP
// computes it from the body.
func routeFulfillPayload(resp RouteResponse) (headers []map[string]string, body string) {
	headers = []map[string]string{}
	hasCT := false
	keys := make([]string, 0, len(resp.Headers))
	for k := range resp.Headers {
		if strings.EqualFold(k, "Content-Type") {
			hasCT = true
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if resp.ContentType != "" && !hasCT {
		headers = append(headers, map[string]string{"name": "Content-Type", "value": resp.ContentType})
	}
	body = resp.Body
	truncated := false
	if resp.IsBase64 {
		if len(body) > maxRouteBase64Len {
			body = body[:maxRouteBase64Len&^3]
			truncated = true
		}
	} else if len(body) > maxRouteBodyBytes {
		body = truncateUTF8Bytes(body, maxRouteBodyBytes)
		truncated = true
	}
	for _, k := range keys {
		if truncated && strings.EqualFold(k, "Content-Length") {
			continue
		}
		headers = append(headers, map[string]string{"name": k, "value": resp.Headers[k]})
	}
	return headers, body
}

func (b *Browser) applyRouteNow(sessionID, requestID string, resp RouteResponse) {
	ctx, cancel := context.WithTimeout(b.lifeContext(), 5*time.Second)
	defer cancel()
	switch resp.Action {
	case "abort":
		_ = b.conn.Call(ctx, sessionID, "Fetch.failRequest", map[string]any{
			"requestId":   requestID,
			"errorReason": "Aborted",
		}, nil)
		return
	case "continue":
		params := map[string]any{"requestId": requestID}
		if len(resp.ContinueHeaders) > 0 {
			hdrs := make([]map[string]string, 0, len(resp.ContinueHeaders))
			keys := make([]string, 0, len(resp.ContinueHeaders))
			for k := range resp.ContinueHeaders {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				hdrs = append(hdrs, map[string]string{"name": k, "value": resp.ContinueHeaders[k]})
			}
			params["headers"] = hdrs
		}
		if resp.ContinuePostData != "" {
			params["postData"] = base64.StdEncoding.EncodeToString([]byte(resp.ContinuePostData))
		}
		_ = b.conn.Call(ctx, sessionID, "Fetch.continueRequest", params, nil)
		return
	}
	code := resp.Status
	if code == 0 {
		code = 200
	}
	headers, payload := routeFulfillPayload(resp)
	bodyB64 := ""
	if resp.IsBase64 {
		bodyB64 = payload
	} else {
		bodyB64 = base64.StdEncoding.EncodeToString([]byte(payload))
	}
	_ = b.conn.Call(ctx, sessionID, "Fetch.fulfillRequest", map[string]any{
		"requestId":       requestID,
		"responseCode":    code,
		"responseHeaders": headers,
		"body":            bodyB64,
	}, nil)
}

func sortRoutesBySpecificity(routes []routeRule) {
	score := func(r routeRule) int {
		s := 0
		if r.pattern != "*" {
			s += 100
			if !strings.Contains(r.pattern, "*") {
				s += 100
			}
			s += len(strings.ReplaceAll(r.pattern, "*", ""))
		}
		if r.resp.Method != "" {
			s += 20
		}
		if r.resp.ResourceType != "" {
			s += 10
		}
		return s
	}
	sort.SliceStable(routes, func(i, j int) bool {
		return score(routes[i]) > score(routes[j])
	})
}
