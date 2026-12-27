package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// callExtraState handles page state, storage, routing, profile and browser
// lifecycle tools.
func (s *Server) callExtraState(ctx context.Context, name string, args map[string]any) (ToolResult, bool, *rpcError) {
	switch name {
	case "resize":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		w, okW := numberArg(args, "width")
		h, okH := numberArg(args, "height")
		if !okW || !okH {
			return toolError(errors.New("resize requires width and height")), true, nil
		}
		if err := p.Resize(ctx, int(w), int(h)); err != nil {
			return toolError(err), true, nil
		}
		return toolText(fmt.Sprintf("Resized to %dx%d", int(w), int(h))), true, nil

	case "emulate":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var applied []string
		device, _ := args["device"].(string)
		w, hasW := numberArg(args, "width")
		h, hasH := numberArg(args, "height")
		dpr, hasDPR := numberArg(args, "device_scale_factor")
		mobile, hasMobile := args["mobile"].(bool)
		hasTouch, hasTouchArg := args["has_touch"].(bool)
		if device != "" || hasW || hasH || hasDPR || hasMobile || hasTouchArg {
			devOpts := kite.DeviceOptions{
				Device:            device,
				Width:             int(w),
				Height:            int(h),
				DeviceScaleFactor: dpr,
			}
			if hasMobile {
				devOpts.Mobile = &mobile
			}
			if hasTouchArg {
				devOpts.HasTouch = &hasTouch
			}
			if err := p.EmulateDevice(ctx, devOpts); err != nil {
				return toolError(err), true, nil
			}
			applied = append(applied, "device")
		}
		media, _ := args["media"].(string)
		scheme, _ := args["color_scheme"].(string)
		if media != "" || scheme != "" {
			if err := p.EmulateMedia(ctx, media, scheme); err != nil {
				return toolError(err), true, nil
			}
			applied = append(applied, "media")
		}
		if ua, _ := args["user_agent"].(string); ua != "" {
			if err := p.SetUserAgent(ctx, ua); err != nil {
				return toolError(err), true, nil
			}
			applied = append(applied, "user_agent")
		}
		latency, hasLatency := numberArg(args, "latency_ms")
		down, hasDown := numberArg(args, "download_kbps")
		up, hasUp := numberArg(args, "upload_kbps")
		offlineRaw, hasOffline := args["offline"]
		if hasOffline || hasLatency || hasDown || hasUp {
			offline, _ := offlineRaw.(bool)
			l := 0
			if hasLatency {
				l = int(latency)
			}
			d, u := -1, -1
			if hasDown {
				d = int(down) * 1000 / 8
			}
			if hasUp {
				u = int(up) * 1000 / 8
			}
			if err := p.EmulateNetworkConditions(ctx, offline, l, d, u); err != nil {
				return toolError(err), true, nil
			}
			applied = append(applied, "network")
		}
		lat, hasLat := numberArg(args, "latitude")
		lon, hasLon := numberArg(args, "longitude")
		if hasLat || hasLon {
			if !hasLat || !hasLon {
				return toolError(errors.New("emulate: latitude and longitude must be provided together")), true, nil
			}
			acc := 1.0
			if a, ok := numberArg(args, "accuracy"); ok {
				acc = a
			}
			if err := p.SetGeolocation(ctx, lat, lon, acc); err != nil {
				return toolError(err), true, nil
			}
			applied = append(applied, "geolocation")
		}
		if len(applied) == 0 {
			return toolError(errors.New("emulate requires at least one group: device, media/color_scheme, user_agent, network or geolocation")), true, nil
		}
		return toolText("Emulated: " + strings.Join(applied, ", ")), true, nil

	case "permissions":
		action, err := argString(args, "action")
		if err != nil {
			return toolError(err), true, nil
		}
		origin, _ := args["origin"].(string)
		var perms []string
		if raw, ok := args["permissions"]; ok && raw != nil {
			decoded, err := decodeArg[[]string](args, "permissions")
			if err != nil {
				return toolError(err), true, nil
			}
			for _, item := range decoded {
				if item != "" {
					perms = append(perms, item)
				}
			}
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		if err := p.SetPermissions(ctx, origin, perms, action); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Permissions " + action + " applied"), true, nil

	case "clipboard":
		action, err := argString(args, "action")
		if err != nil {
			return toolError(err), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		switch action {
		case "read":
			txt, err := p.ReadClipboard(ctx)
			if err != nil {
				return toolError(err), true, nil
			}
			return s.deliverTextOutput(args, fmt.Sprintf("clipboard/clipboard-%d.txt", time.Now().UnixNano()), txt), true, nil
		case "write":
			txt, err := argString(args, "text")
			if err != nil {
				return toolError(err), true, nil
			}
			if err := p.WriteClipboard(ctx, txt); err != nil {
				return toolError(err), true, nil
			}
			return toolText("Clipboard updated"), true, nil
		default:
			return toolError(fmt.Errorf("clipboard: unknown action %q", action)), true, nil
		}

	case "tabs":
		return s.tabsTool(ctx, args), true, nil

	case "session":
		return s.sessionTool(ctx, args), true, nil

	case "get_cookies":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		filter := kite.CookieFilter{
			Domain: stringArg(args, "domain"),
			URL:    stringArg(args, "url"),
			Name:   stringArg(args, "name"),
		}
		cks, err := p.CookiesFiltered(ctx, filter)
		if err != nil {
			return toolError(err), true, nil
		}
		cb, err := json.Marshal(cks)
		if err != nil {
			return toolError(err), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("cookies/cookies-%d.json", time.Now().UnixNano()), string(cb)), true, nil

	case "set_cookies":
		dtos, err := decodeArg[[]kite.Cookie](args, "cookies")
		if err != nil {
			return toolError(err), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		if err := p.SetCookies(ctx, dtos...); err != nil {
			return toolError(err), true, nil
		}
		return toolText(fmt.Sprintf("Set %d cookies", len(dtos))), true, nil

	case "clear_cookies":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		filter := kite.CookieFilter{
			Domain: stringArg(args, "domain"),
			URL:    stringArg(args, "url"),
			Name:   stringArg(args, "name"),
		}
		if err := p.ClearCookiesFiltered(ctx, filter); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Cookies cleared"), true, nil

	case "local_storage":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		key, _ := args["key"].(string)
		raw, hasValue := args["value"]
		if key != "" && hasValue && raw != nil {
			value, _ := raw.(string)
			if err := p.SetLocalStorage(ctx, key, value); err != nil {
				return toolError(err), true, nil
			}
			return toolText("localStorage set"), true, nil
		}
		all, err := p.LocalStorage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		ts := time.Now().UnixNano()
		if key != "" {
			return s.deliverTextOutput(args, fmt.Sprintf("storage/local-storage-%d.txt", ts), all[key]), true, nil
		}
		lsb, err := json.Marshal(all)
		if err != nil {
			return toolError(err), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("storage/local-storage-%d.json", ts), string(lsb)), true, nil

	case "session_storage":
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		key, _ := args["key"].(string)
		raw, hasValue := args["value"]
		if key != "" && hasValue && raw != nil {
			value, _ := raw.(string)
			if err := p.SetSessionStorage(ctx, key, value); err != nil {
				return toolError(err), true, nil
			}
			return toolText("sessionStorage set"), true, nil
		}
		all, err := p.SessionStorage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		ts := time.Now().UnixNano()
		if key != "" {
			return s.deliverTextOutput(args, fmt.Sprintf("storage/session-storage-%d.txt", ts), all[key]), true, nil
		}
		ssb, err := json.Marshal(all)
		if err != nil {
			return toolError(err), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("storage/session-storage-%d.json", ts), string(ssb)), true, nil

	case "save_state":
		path, err := argString(args, "path")
		if err != nil {
			return toolError(err), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		var origins []string
		if raw, ok := args["origins"]; ok && raw != nil {
			origins, err = decodeArg[[]string](args, "origins")
			if err != nil {
				return toolError(err), true, nil
			}
		}
		data, err := p.StateFor(ctx, origins...)
		if err != nil {
			return toolError(err), true, nil
		}
		saved, err := s.pathPolicy().WriteFile(path, data)
		if err != nil {
			return toolError(err), true, nil
		}
		return toolText("Saved " + saved), true, nil

	case "load_state":
		path, err := argString(args, "path")
		if err != nil {
			return toolError(err), true, nil
		}
		p, err := s.currentPage(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		data, abs, err := s.pathPolicy().ReadFile(path)
		if err != nil {
			return toolError(err), true, nil
		}
		if err := p.LoadStateBytes(ctx, data); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Loaded " + abs), true, nil

	case "route":
		pattern, err := argString(args, "pattern")
		if err != nil {
			return toolError(err), true, nil
		}
		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		resp := kite.RouteResponse{
			Body:         stringOr(args, "body", ""),
			ContentType:  stringOr(args, "content_type", ""),
			Method:       stringOr(args, "method", ""),
			ResourceType: stringOr(args, "resource_type", ""),
		}
		if status, ok := numberArg(args, "status"); ok {
			resp.Status = int(status)
		}
		if action, _ := args["action"].(string); action != "" {
			resp.Action = action
		}
		if dm, ok := numberArg(args, "delay_ms"); ok {
			resp.DelayMs = int(dm)
		}
		if raw, ok := args["headers"]; ok && raw != nil {
			resp.Headers, err = decodeArg[map[string]string](args, "headers")
			if err != nil {
				return toolError(err), true, nil
			}
		}
		if raw, ok := args["continue_headers"]; ok && raw != nil {
			resp.ContinueHeaders, err = decodeArg[map[string]string](args, "continue_headers")
			if err != nil {
				return toolError(err), true, nil
			}
		}
		resp.ContinuePostData = stringOr(args, "continue_post_data", "")
		if raw, ok := args["body_base64"]; ok && raw != nil {
			switch v := raw.(type) {
			case bool:
				resp.IsBase64 = v
			case string:
				resp.Body = v
				resp.IsBase64 = true
			default:
				return toolError(&kite.KiteError{Code: kite.ErrCodeInvalidArg, Message: "route: body_base64 must be a base64 string or boolean"}), true, nil
			}
		}
		id, err := b.RouteWithID(ctx, pattern, resp)
		if err != nil {
			return toolError(err), true, nil
		}
		payload := map[string]any{"id": id, "pattern": pattern, "message": "Routed " + pattern}
		res := jsonText(payload)
		res.StructuredContent = payload
		return res, true, nil

	case "list_routes":
		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		list := b.RouteList()
		lb, mErr := json.Marshal(list)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("routes/routes-%d.json", time.Now().UnixNano()), string(lb)), true, nil

	case "unroute":
		b, err := s.ensureBrowser(ctx)
		if err != nil {
			return toolError(err), true, nil
		}
		id, _ := args["id"].(string)
		pattern, _ := args["pattern"].(string)
		if id != "" {
			if err := b.UnrouteID(ctx, id); err != nil {
				return toolError(err), true, nil
			}
			return toolText("Unrouted " + id), true, nil
		}
		if err := b.Unroute(ctx, pattern); err != nil {
			return toolError(err), true, nil
		}
		return toolText("Unrouted"), true, nil

	case "profile_create":
		rawDir, err := argString(args, "dir")
		if err != nil {
			return toolError(err), true, nil
		}
		dir, err := s.profilePathPolicy().EnsureDir(rawDir)
		if err != nil {
			return toolError(err), true, nil
		}
		id, err := kite.ReadProfileIdentity(dir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return toolError(err), true, nil
			}
			now := time.Now().UTC()
			id = kite.ProfileIdentity{
				Version:   1,
				ProfileID: fmt.Sprintf("profile-%d", now.UnixNano()),
				CreatedAt: now.Format(time.RFC3339Nano),
			}
		}
		if v, ok := args["profile_id"].(string); ok && v != "" {
			id.ProfileID = v
		}
		if v, ok := args["timezone"].(string); ok {
			id.Timezone = v
		}
		if v, ok := args["locale"].(string); ok {
			id.Locale = v
		}
		if v, ok := args["accept_language"].(string); ok {
			id.AcceptLanguage = v
		}
		if v, ok := args["proxy"].(string); ok {
			id.Proxy = v
		}
		if v, ok := args["user_agent"].(string); ok {
			id.UserAgent = v
		}
		if err := kite.WriteProfileIdentity(dir, id); err != nil {
			return toolError(err), true, nil
		}
		return toolText(fmt.Sprintf("Created profile at %s", filepath.Join(dir, "kite-profile.json"))), true, nil

	case "profile_show":
		rawDir, err := argString(args, "dir")
		if err != nil {
			return toolError(err), true, nil
		}
		dir, err := s.profilePathPolicy().ResolveDir(rawDir)
		if err != nil {
			return toolError(err), true, nil
		}
		id, err := kite.ReadProfileIdentity(dir)
		if err != nil {
			return toolError(err), true, nil
		}
		if !s.includeSecrets() {
			id = redactProfileIdentity(id)
		}
		return jsonText(id), true, nil

	case "profile_export":
		rawDir, err := argString(args, "dir")
		if err != nil {
			return toolError(err), true, nil
		}
		dir, err := s.profilePathPolicy().ResolveDir(rawDir)
		if err != nil {
			return toolError(err), true, nil
		}
		id, err := kite.ReadProfileIdentity(dir)
		if err != nil {
			return toolError(err), true, nil
		}
		if !s.includeSecrets() {
			id = redactProfileIdentity(id)
		}
		out, _ := args["out"].(string)
		if out == "" {
			return jsonText(id), true, nil
		}
		data, err := json.MarshalIndent(id, "", "  ")
		if err != nil {
			return toolError(err), true, nil
		}
		data = append(data, '\n')
		path, err := s.pathPolicy().WriteFile(out, data)
		if err != nil {
			return toolError(err), true, nil
		}
		return toolText("Exported profile to " + path), true, nil

	case "profile_list":
		rawRoot, err := argString(args, "root")
		if err != nil {
			return toolError(err), true, nil
		}
		root, err := s.profilePathPolicy().ResolveDir(rawRoot)
		if err != nil {
			return toolError(err), true, nil
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			return toolError(err), true, nil
		}
		type profileListEntry struct {
			ProfileID string `json:"profileId"`
			Dir       string `json:"dir"`
			Timezone  string `json:"timezone,omitempty"`
			Locale    string `json:"locale,omitempty"`
			Proxy     string `json:"proxy,omitempty"`
		}
		out := make([]profileListEntry, 0)
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dir := filepath.Join(root, entry.Name())
			id, err := kite.ReadProfileIdentity(dir)
			if err != nil {
				continue
			}
			if !s.includeSecrets() {
				id = redactProfileIdentity(id)
			}
			out = append(out, profileListEntry{ProfileID: id.ProfileID, Dir: dir, Timezone: id.Timezone, Locale: id.Locale, Proxy: id.Proxy})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
		ob, mErr := json.Marshal(out)
		if mErr != nil {
			return toolError(mErr), true, nil
		}
		return s.deliverTextOutput(args, fmt.Sprintf("profiles/profiles-%d.json", time.Now().UnixNano()), string(ob)), true, nil

	case "close_browser":
		b := s.activeBrowser()
		attachMode := s.opts.CDPEndpoint != "" || (b != nil && !b.Managed())
		if err := s.Close(); err != nil {
			return toolError(err), true, nil
		}
		if attachMode {
			return toolText("Detached from browser; browser left running (not launched by Kite)"), true, nil
		}
		return toolText("Browser closed"), true, nil
	}
	return ToolResult{}, false, nil
}

type pageRow struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	Current bool   `json:"current"`
	Window  int    `json:"window"`
	Owned   bool   `json:"owned"`
}

func redactProfileIdentity(id kite.ProfileIdentity) kite.ProfileIdentity {
	if id.Proxy != "" {
		id.Proxy = kite.RedactCredentials(id.Proxy)
	}
	if len(id.Headers) > 0 {
		id.Headers = redactHeaders(id.Headers)
	}
	return id
}

func (s *Server) tabsTool(ctx context.Context, args map[string]any) ToolResult {
	action := stringOr(args, "action", "list")
	browser, sess, err := s.ensureBrowserSession(ctx)
	if err != nil {
		return toolError(err)
	}
	switch action {
	case "list":
		targets, err := browser.ListTargets(ctx)
		if err != nil {
			return toolError(err)
		}
		sess.mu.Lock()
		currentID := ""
		if sess.page != nil {
			currentID = sess.page.TargetID
		}
		pages := sess.pages
		sess.mu.Unlock()
		rows := make([]pageRow, 0, len(targets))
		for _, tgt := range targets {
			window := 0
			sess.mu.Lock()
			pg := pages[tgt.TargetID]
			sess.mu.Unlock()
			if pg != nil {
				window, _ = pg.WindowID(ctx)
			}
			tabURL := tgt.URL
			tabTitle := tgt.Title
			if !s.includeSecrets() {
				tabURL = kite.RedactSecrets(tabURL)
				tabTitle = kite.RedactSecrets(tabTitle)
			}
			rows = append(rows, pageRow{
				ID:      tgt.TargetID,
				URL:     tabURL,
				Title:   tabTitle,
				Current: tgt.TargetID == currentID,
				Window:  window,
				Owned:   tgt.Owned,
			})
		}
		rb, mErr := json.Marshal(rows)
		if mErr != nil {
			return toolError(mErr)
		}
		return s.deliverTextOutput(args, fmt.Sprintf("tabs/tabs-%d.json", time.Now().UnixNano()), string(rb))

	case "new":
		url, _ := args["url"].(string)
		if url != "" {
			if err := s.validateURLPolicy(url); err != nil {
				return toolError(err)
			}
		}
		newWindow, _ := args["new_window"].(bool)
		p, err := browser.NewPage(ctx, url, newWindow)
		if err != nil {
			return toolError(err)
		}
		sess.mu.Lock()
		if sess.pages == nil {
			sess.pages = map[string]*kite.Page{}
		}
		sess.pages[p.TargetID] = p
		sess.page = p
		sess.mu.Unlock()
		return toolText("Opened page " + p.TargetID)

	case "switch":
		id, _ := args["id"].(string)
		sess.mu.Lock()
		p := sess.pages[id]
		if p != nil {
			sess.page = p
		}
		sess.mu.Unlock()
		if p == nil {
			if refusal := s.refuseUnownedTab(ctx, browser, "switch", id); refusal != nil {
				return toolError(refusal)
			}
			return toolError(fmt.Errorf("unknown page id %s (run tabs list)", id))
		}
		return toolText("Switched to page " + id)

	case "close":
		id, _ := args["id"].(string)
		sess.mu.Lock()
		var target *kite.Page
		if id == "" {
			target = sess.page
		} else {
			target = sess.pages[id]
		}
		pageCount := len(sess.pages)
		sess.mu.Unlock()
		if target == nil {
			if id != "" {
				if refusal := s.refuseUnownedTab(ctx, browser, "close", id); refusal != nil {
					return toolError(refusal)
				}
			}
			return toolError(fmt.Errorf("unknown page id %s (run tabs list)", id))
		}
		if pageCount <= 1 && browser.Managed() {
			return toolError(errors.New("cannot close the last page"))
		}
		if err := target.Close(ctx); err != nil {
			return toolError(err)
		}
		sess.mu.Lock()
		delete(sess.pages, target.TargetID)
		needPick := sess.page == target
		var candidates []*kite.Page
		if needPick {
			sess.page = nil
			for _, p := range sess.pages {
				candidates = append(candidates, p)
			}
		}
		sess.mu.Unlock()

		if needPick {
			// Prefer a real http(s) tab over about:blank (opaque origin).
			var chosen *kite.Page
			for _, p := range candidates {
				if url, _, err := pageInfo(ctx, p); err == nil && url != "about:blank" {
					chosen = p
					break
				}
			}
			if chosen == nil && len(candidates) > 0 {
				chosen = candidates[0]
			}
			sess.mu.Lock()
			sess.page = chosen
			sess.mu.Unlock()
		}
		return toolText("Closed page " + target.TargetID)
	}
	return toolError(fmt.Errorf("unknown tabs action %q", action))
}

// refuseUnownedTab returns a clear refusal when id names an existing target
// that was not created by this session. It never attaches to the target.
func (s *Server) refuseUnownedTab(ctx context.Context, browser *kite.Browser, action, id string) error {
	targets, err := browser.ListTargets(ctx)
	if err != nil {
		return nil
	}
	for _, tgt := range targets {
		if tgt.TargetID == id && !tgt.Owned {
			return fmt.Errorf("refusing to %s page %s: tab was not created by this session (owned=false)", action, id)
		}
	}
	return nil
}
