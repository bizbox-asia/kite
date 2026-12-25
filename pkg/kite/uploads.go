package kite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var refPattern = regexp.MustCompile(`^e\d+$`)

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
	case "id_rsa", ".env", "login data", "cookies":
		return true
	}
	return strings.HasSuffix(lower, ".pem")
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
	params := map[string]any{
		"expression":    fmt.Sprintf(`window.__kite_refs && window.__kite_refs[%q]`, ref),
		"returnByValue": false,
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Runtime.evaluate", params, &res); err != nil {
		return err
	}
	if res.ExceptionDetails != nil || res.Result.ObjectID == "" {
		return ErrUnknownRef
	}
	return p.b.conn.Call(ctx, p.SessionID, "DOM.setFileInputFiles", map[string]any{
		"objectId": res.Result.ObjectID,
		"files":    paths,
	}, nil)
}
