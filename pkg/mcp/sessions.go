package mcp

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// browserSession holds one logical browser session. mu guards its browser/page
// handles; launchMu serializes browser launches and page creation for this
// session so concurrent tool calls cannot launch duplicate browsers or tabs.
type browserSession struct {
	mu         sync.Mutex
	launchMu   sync.Mutex
	id         string
	profileDir string
	opts       []kite.Option
	browser    *kite.Browser
	page       *kite.Page
	pages      map[string]*kite.Page
	budget     sessionBudget
}

// ensureSessionLocked returns the active session, creating it when missing.
// Caller holds s.mu.
func (s *Server) ensureSessionLocked() *browserSession {
	if s.sessions == nil {
		s.sessions = map[string]*browserSession{}
	}
	if s.activeSession == "" {
		s.activeSession = "default"
	}
	cur, ok := s.sessions[s.activeSession]
	if !ok {
		cur = &browserSession{
			id:    s.activeSession,
			opts:  append([]kite.Option(nil), s.opts.BrowserOptions...),
			pages: map[string]*kite.Page{},
		}
		s.sessions[s.activeSession] = cur
	}
	return cur
}

func (s *Server) sessionTool(ctx context.Context, args map[string]any) ToolResult {
	action, err := argString(args, "action")
	if err != nil {
		return toolError(err)
	}

	switch action {
	case "open":
		id, err := argString(args, "id")
		if err != nil {
			return toolError(err)
		}
		profileDir, _ := args["profile_dir"].(string)
		profileDirectory, _ := args["profile_directory"].(string)
		installedBrowser, _ := args["installed_browser"].(string)
		cloneProfile, hasClone := args["clone_profile"].(bool)
		proxy, _ := args["proxy"].(string)
		tz, _ := args["timezone"].(string)
		loc, _ := args["locale"].(string)
		ua, _ := args["user_agent"].(string)
		if s.opts.CDPEndpoint != "" && (profileDir != "" || profileDirectory != "" || installedBrowser != "" || proxy != "" || tz != "" || loc != "" || ua != "") {
			return toolError(&kite.KiteError{
				Code:    kite.ErrCodeInvalidArg,
				Message: "session open: profile_dir/profile_directory/installed_browser/proxy/timezone/locale/user_agent are not supported in attach mode",
			})
		}
		if profileDir != "" && installedBrowser != "" {
			return toolError(&kite.KiteError{
				Code:    kite.ErrCodeInvalidArg,
				Message: "session open: pass either profile_dir or installed_browser, not both",
			})
		}
		opts := append([]kite.Option(nil), s.opts.BrowserOptions...)
		if installedBrowser != "" {
			opts = append(opts, kite.WithInstalledProfile(installedBrowser, profileDirectory))
			if !hasClone || cloneProfile {
				opts = append(opts, kite.WithCloneProfile(true))
			}
		} else {
			if profileDir != "" {
				resolved, err := s.profilePathPolicy().EnsureDir(profileDir)
				if err != nil {
					return toolError(err)
				}
				profileDir = resolved
				opts = append(opts, kite.WithUserDataDir(profileDir))
				if idOv, _ := args["identity_override"].(bool); idOv {
					opts = append(opts, kite.WithIdentityOverride(true))
				}
			}
			if profileDirectory != "" {
				opts = append(opts, kite.WithProfileDirectory(profileDirectory))
			}
			if cloneProfile {
				opts = append(opts, kite.WithCloneProfile(true))
			}
		}
		if proxy != "" {
			opts = append(opts, kite.WithProxy(proxy))
		}
		if tz != "" {
			opts = append(opts, kite.WithTimezone(tz))
		}
		if loc != "" {
			opts = append(opts, kite.WithLocale(loc))
		}
		if ua != "" {
			opts = append(opts, kite.WithUserAgent(ua))
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		_ = s.ensureSessionLocked()
		sess, exists := s.sessions[id]
		if !exists {
			maxSess := s.effectiveMaxSessions()
			if len(s.sessions) >= maxSess {
				return toolError(fmt.Errorf("session: max sessions limit (%d) reached", maxSess))
			}
			sess = &browserSession{
				id:         id,
				profileDir: profileDir,
				opts:       opts,
				pages:      map[string]*kite.Page{},
			}
			s.sessions[id] = sess
		} else if profileDir != "" && profileDir != sess.profileDir {
			sess.mu.Lock()
			alive := sess.browser != nil && sess.browser.Alive()
			sess.mu.Unlock()
			if alive {
				return toolError(&kite.KiteError{
					Code:    kite.ErrCodeInvalidArg,
					Message: fmt.Sprintf("session %q is already running; close it before changing profile_dir", id),
				})
			}
			sess.profileDir = profileDir
			sess.opts = opts
		}
		s.activeSession = sess.id
		return toolText("Active session: " + id)

	case "list_installed_profiles":
		profs, err := kite.DiscoverInstalledProfiles()
		if err != nil {
			return toolError(err)
		}
		res := jsonText(map[string]any{
			"profiles": profs,
			"count":    len(profs),
		})
		res.StructuredContent = map[string]any{
			"profiles": profs,
			"count":    len(profs),
		}
		return res

	case "switch":
		id, err := argString(args, "id")
		if err != nil {
			return toolError(err)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		_ = s.ensureSessionLocked()
		sess, ok := s.sessions[id]
		if !ok {
			return toolError(fmt.Errorf("unknown session %q", id))
		}
		s.activeSession = sess.id
		return toolText("Active session: " + id)

	case "list":
		s.mu.Lock()
		defer s.mu.Unlock()
		_ = s.ensureSessionLocked()
		ids := make([]string, 0, len(s.sessions))
		for id := range s.sessions {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		type sessionInfo struct {
			ID         string `json:"id"`
			ProfileDir string `json:"profile_dir,omitempty"`
			Active     bool   `json:"active"`
			Alive      bool   `json:"alive"`
		}
		out := make([]sessionInfo, 0, len(ids))
		for _, id := range ids {
			sess := s.sessions[id]
			sess.mu.Lock()
			b := sess.browser
			sess.mu.Unlock()
			alive := b != nil && b.Alive()
			out = append(out, sessionInfo{
				ID:         sess.id,
				ProfileDir: sess.profileDir,
				Active:     sess.id == s.activeSession,
				Alive:      alive,
			})
		}
		return jsonText(out)

	case "close":
		id, err := argString(args, "id")
		if err != nil {
			return toolError(err)
		}
		s.mu.Lock()
		_ = s.ensureSessionLocked()
		sess, ok := s.sessions[id]
		if !ok {
			s.mu.Unlock()
			return toolError(fmt.Errorf("unknown session %q", id))
		}
		sess.mu.Lock()
		b := sess.browser
		sess.mu.Unlock()
		delete(s.sessions, id)
		if s.activeSession == id {
			s.activeSession = ""
			if len(s.sessions) > 0 {
				rem := make([]string, 0, len(s.sessions))
				for k := range s.sessions {
					rem = append(rem, k)
				}
				sort.Strings(rem)
				s.activeSession = rem[0]
			}
		}
		s.mu.Unlock()
		if b != nil {
			if closeErr := b.Close(); closeErr != nil {
				return toolError(closeErr)
			}
		}
		return toolText("Closed session " + id)

	default:
		return toolError(errors.New("session: action must be open, switch, list, or close"))
	}
}
