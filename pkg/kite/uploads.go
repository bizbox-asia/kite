package kite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var refPattern = regexp.MustCompile(`^[et]\d+$`)

const (
	maxUploadFiles = 20
	maxUploadBytes = 10 * 1024 * 1024
)

func defaultUploadRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(cwd, "uploads"), nil
}

func resolveRoots(roots []string) ([]string, error) {
	if len(roots) == 0 {
		root, err := defaultUploadRoot()
		if err != nil {
			return nil, err
		}
		roots = []string{root}
	}
	out := make([]string, 0, len(roots))
	for _, root := range roots {
		if root == "" {
			continue
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, fmt.Errorf("upload: root %q: %w", root, err)
		}
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			abs = real
		}
		out = append(out, filepath.Clean(abs))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("upload: no upload root configured")
	}
	return out, nil
}

func withinRoot(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func deniedUploadBase(base string) bool {
	lower := strings.ToLower(base)
	switch lower {
	case "id_rsa", "id_ed25519", "id_ecdsa", "id_dsa",
		".env", ".npmrc", ".pypirc", ".netrc",
		"credentials", "login data", "cookies", "web data", "history":
		return true
	}
	if strings.HasPrefix(lower, ".env.") {
		return true
	}
	for _, suf := range []string{".pem", ".key", ".pfx", ".p12"} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	return false
}

// ResolveUploadFiles validates the paths selected for SetFiles/Drop against
// the allowed roots and returns canonical absolute paths in input order.
func ResolveUploadFiles(roots []string, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("upload: no files")
	}
	if len(paths) > maxUploadFiles {
		return nil, fmt.Errorf("upload: too many files (%d > %d)", len(paths), maxUploadFiles)
	}
	resolvedRoots, err := resolveRoots(roots)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(paths))
	for _, raw := range paths {
		if raw == "" {
			return nil, fmt.Errorf("upload: empty path")
		}
		if strings.ContainsRune(raw, 0) {
			return nil, fmt.Errorf("upload: invalid path contains NUL")
		}
		candidate := raw
		if !filepath.IsAbs(candidate) {
			candidate = filepath.Join(resolvedRoots[0], candidate)
		}
		abs, err := filepath.Abs(candidate)
		if err != nil {
			return nil, fmt.Errorf("upload: %q: %w", raw, err)
		}
		real, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, fmt.Errorf("upload: %q: %w", raw, err)
		}
		real, err = filepath.Abs(real)
		if err != nil {
			return nil, fmt.Errorf("upload: %q: %w", raw, err)
		}
		allowed := false
		for _, root := range resolvedRoots {
			if withinRoot(real, root) {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, fmt.Errorf("upload: %q is outside upload root", raw)
		}
		fi, err := os.Stat(real)
		if err != nil {
			return nil, fmt.Errorf("upload: %q: %w", raw, err)
		}
		if !fi.Mode().IsRegular() {
			return nil, fmt.Errorf("upload: %q is not a regular file", raw)
		}
		if fi.Size() > maxUploadBytes {
			return nil, fmt.Errorf("upload: %q is too large (%d > %d bytes)", raw, fi.Size(), maxUploadBytes)
		}
		if deniedUploadBase(filepath.Base(real)) {
			return nil, fmt.Errorf("upload: %q is denied", raw)
		}
		out = append(out, filepath.Clean(real))
	}
	return out, nil
}

// SetFiles sets the files of an <input type=file> identified by ref.
func (p *Page) SetFiles(ctx context.Context, ref string, paths []string) error {
	if p.closed.Load() {
		return ErrPageClosed
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if err := p.checkRefGen(ref); err != nil {
		return err
	}
	if !refPattern.MatchString(ref) {
		return ErrUnknownRef
	}
	resolved, err := ResolveUploadFiles(p.b.uploadRoots, paths)
	if err != nil {
		return err
	}
	paths = resolved
	var res struct {
		Result struct {
			ObjectID string `json:"objectId"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	targetSession, worldID, err := p.refEvalTarget(ctx, ref)
	if err != nil {
		return err
	}
	params := map[string]any{
		"expression":    fmt.Sprintf(`window.__kite_refs && window.__kite_refs[%q]`, ref),
		"contextId":     worldID,
		"returnByValue": false,
	}
	if err := p.b.conn.Call(ctx, targetSession, "Runtime.evaluate", params, &res); err != nil {
		return err
	}
	if res.ExceptionDetails != nil || res.Result.ObjectID == "" {
		return ErrUnknownRef
	}
	defer p.releaseObjectInSession(targetSession, res.Result.ObjectID)
	return p.b.conn.Call(ctx, targetSession, "DOM.setFileInputFiles", map[string]any{
		"objectId": res.Result.ObjectID,
		"files":    paths,
	}, nil)
}

// SetFilesBySelector sets the files on an <input type=file> matched by CSS
// selector, even when the element is hidden (display:none).
func (p *Page) SetFilesBySelector(ctx context.Context, selector string, paths []string) error {
	if strings.TrimSpace(selector) == "" {
		return fmt.Errorf("upload: selector is required")
	}
	resolved, err := ResolveUploadFiles(p.b.uploadRoots, paths)
	if err != nil {
		return err
	}
	var res struct {
		Result struct {
			ObjectID string `json:"objectId"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	worldID, err := p.ensureIsolatedWorld(ctx)
	if err != nil {
		return err
	}
	params := map[string]any{
		"expression":    fmt.Sprintf(`document.querySelector(%q)`, selector),
		"contextId":     worldID,
		"returnByValue": false,
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Runtime.evaluate", params, &res); err != nil {
		return err
	}
	if res.ExceptionDetails != nil || res.Result.ObjectID == "" {
		return fmt.Errorf("upload: selector %q not found", selector)
	}
	defer p.releaseObject(res.Result.ObjectID)
	return p.b.conn.Call(ctx, p.SessionID, "DOM.setFileInputFiles", map[string]any{
		"objectId": res.Result.ObjectID,
		"files":    resolved,
	}, nil)
}

// SetFilesViaChooser intercepts the native file chooser dialog, clicks
// triggerRef, and supplies paths to the opened chooser.
func (p *Page) SetFilesViaChooser(ctx context.Context, triggerRef string, paths []string) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if !refPattern.MatchString(triggerRef) {
		return ErrUnknownRef
	}
	if err := p.checkRefGen(triggerRef); err != nil {
		return err
	}
	resolved, err := ResolveUploadFiles(p.b.uploadRoots, paths)
	if err != nil {
		return err
	}
	// Drain any stale file chooser events before enabling interception.
	fcCh := p.b.fileChooserChan(p.SessionID)
	for {
		select {
		case <-fcCh:
		default:
			goto drained
		}
	}
drained:
	if err := p.b.conn.Call(ctx, p.SessionID, "Page.setInterceptFileChooserDialog", map[string]any{
		"enabled": true,
	}, nil); err != nil {
		return err
	}
	defer func() {
		offCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = p.b.conn.Call(offCtx, p.SessionID, "Page.setInterceptFileChooserDialog", map[string]any{
			"enabled": false,
		}, nil)
	}()

	if err := p.clickWithLocked(ctx, triggerRef, ClickOptions{}); err != nil {
		return err
	}
	select {
	case fc := <-fcCh:
		return p.b.conn.Call(ctx, p.SessionID, "DOM.setFileInputFiles", map[string]any{
			"backendNodeId": fc.BackendNodeID,
			"files":         resolved,
		}, nil)
	case <-ctx.Done():
		return ctx.Err()
	}
}
