package mcp

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PathPolicy confines every file read and write performed by the MCP server to
// one workspace root. Relative paths are interpreted under Root; absolute
// paths are rejected unless AllowAbsolute is set, and even then they must stay
// inside Root. Writes use os.Root and create files with mode 0600 and
// directories with mode 0700.
type PathPolicy struct {
	Root           string
	AllowAbsolute  bool
	AllowOverwrite bool
	Disabled       bool
}

func (p PathPolicy) rootDir() (string, error) {
	if p.Disabled {
		return "", fmt.Errorf("path policy: output path is disabled by operator policy")
	}
	root := p.Root
	if root == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("path policy: %w", err)
		}
		root = filepath.Join(cwd, "tmp")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("path policy: %w", err)
	}
	return abs, nil
}

// ResolveDir resolves rel inside Root without creating directories. Passing
// "" or "." returns Root itself.
func (p PathPolicy) ResolveDir(rel string) (string, error) {
	rootDir, err := p.rootDir()
	if err != nil {
		return "", err
	}
	if rel == "" || rel == "." {
		return rootDir, nil
	}
	if p.AllowAbsolute && filepath.IsAbs(rel) && filepath.Clean(rel) == filepath.Clean(rootDir) {
		return rootDir, nil
	}
	abs, _, err := p.resolve(rel)
	if err != nil {
		return "", err
	}
	if realRoot, err := filepath.EvalSymlinks(rootDir); err == nil {
		if realTarget, err := filepath.EvalSymlinks(abs); err == nil {
			r, err := filepath.Rel(realRoot, realTarget)
			if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
				return "", fmt.Errorf("path %q resolves outside root via symlink", rel)
			}
		}
	}
	return abs, nil
}

func isWindowsReserved(segment string) bool {
	base := segment
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	base = strings.ToUpper(strings.TrimRight(base, " ."))
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 {
		switch base[:3] {
		case "COM", "LPT":
			return base[3] >= '1' && base[3] <= '9'
		}
	}
	return false
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func isAbsoluteLike(rel string) bool {
	if rel == "" {
		return false
	}
	if rel[0] == '/' || rel[0] == '\\' {
		return true
	}
	return len(rel) >= 2 && ((rel[0] >= 'a' && rel[0] <= 'z') || (rel[0] >= 'A' && rel[0] <= 'Z')) && rel[1] == ':'
}

// normalize validates rel and returns the slash-separated relative path under
// the policy root. It never touches the filesystem.
func (p PathPolicy) normalize(rel string) (string, error) {
	if rel == "" {
		return "", errors.New("invalid path: empty")
	}
	if hasControl(rel) {
		return "", fmt.Errorf("invalid path: control character in %q", rel)
	}
	if len(rel) > 1024 {
		return "", fmt.Errorf("invalid path: too long (%d chars > 1024)", len(rel))
	}

	absInput := isAbsoluteLike(rel)
	if absInput && !p.AllowAbsolute {
		return "", fmt.Errorf("invalid path: absolute path %q is not allowed", rel)
	}

	// Split on both separators so behavior is identical on Windows and Unix.
	normalized := strings.ReplaceAll(rel, "\\", "/")
	parts := strings.Split(normalized, "/")
	segs := make([]string, 0, len(parts))
	for i, seg := range parts {
		if seg == "" {
			if i == 0 && absInput {
				continue
			}
			continue
		}
		if seg == "." {
			continue
		}
		if seg == ".." {
			return "", fmt.Errorf("invalid path: escape segment \"..\" in %q", rel)
		}
		if i == 0 && len(seg) >= 2 && seg[1] == ':' {
			// Drive prefix on an absolute path accepted below.
			if len(seg) > 2 {
				seg = seg[2:]
			} else {
				continue
			}
		}
		if hasControl(seg) {
			return "", fmt.Errorf("invalid path: control character in %q", rel)
		}
		if strings.Contains(seg, ":") {
			return "", fmt.Errorf("invalid path: ':' is not allowed in %q", seg)
		}
		if isWindowsReserved(seg) {
			return "", fmt.Errorf("invalid path: reserved Windows name %q", seg)
		}
		if strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
			return "", fmt.Errorf("invalid path: segment %q ends with dot or space", seg)
		}
		if len([]rune(seg)) > 255 {
			return "", fmt.Errorf("invalid path: too long segment %q", seg)
		}
		if seg == "" {
			continue
		}
		segs = append(segs, seg)
	}
	if len(segs) == 0 {
		return "", fmt.Errorf("invalid path: empty after normalization %q", rel)
	}
	return strings.Join(segs, "/"), nil
}

// resolve returns the absolute filesystem path and the validated
// slash-separated relative path.
func (p PathPolicy) resolve(rel string) (abs string, relSlash string, err error) {
	root, err := p.rootDir()
	if err != nil {
		return "", "", err
	}
	if p.AllowAbsolute && isAbsoluteLike(rel) {
		if _, err := p.normalize(rel); err != nil {
			return "", "", err
		}
		inputAbs, err := filepath.Abs(filepath.FromSlash(strings.ReplaceAll(rel, "\\", "/")))
		if err != nil {
			return "", "", fmt.Errorf("invalid path: %w", err)
		}
		relToRoot, err := filepath.Rel(root, inputAbs)
		if err != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) || filepath.IsAbs(relToRoot) {
			return "", "", fmt.Errorf("invalid path: escape from root %q", rel)
		}
		if relToRoot == "." {
			return "", "", fmt.Errorf("invalid path: %q points at root", rel)
		}
		relSlash, err = p.normalize(filepath.ToSlash(relToRoot))
		if err != nil {
			return "", "", err
		}
		return filepath.Join(root, filepath.FromSlash(relSlash)), relSlash, nil
	}
	relSlash, err = p.normalize(rel)
	if err != nil {
		return "", "", err
	}
	return filepath.Join(root, filepath.FromSlash(relSlash)), relSlash, nil
}

// checkSymlinkEscape walks existing prefixes through os.Root and rejects any
// symlink that resolves outside the root.
func checkSymlinkEscape(rootDir, relSlash string) error {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer func() { _ = root.Close() }()
	parts := strings.Split(relSlash, "/")
	cur := ""
	for _, seg := range parts {
		if cur == "" {
			cur = seg
		} else {
			cur += "/" + seg
		}
		fi, err := root.Lstat(cur)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			if _, err := root.Stat(cur); err != nil {
				return fmt.Errorf("invalid path: symlink %q escapes root: %w", cur, err)
			}
		}
	}
	return nil
}

// OutputPath validates rel and returns its absolute path under Root. It does
// not create the file or any directory.
func (p PathPolicy) OutputPath(rel string) (string, error) {
	abs, relSlash, err := p.resolve(rel)
	if err != nil {
		return "", err
	}
	root, err := p.rootDir()
	if err != nil {
		return "", err
	}
	if err := checkSymlinkEscape(root, relSlash); err != nil {
		return "", err
	}
	return abs, nil
}

// ReadPath validates rel for reading and returns its absolute path. The path
// must exist and be a regular file. Errors preserve os.ErrNotExist.
func (p PathPolicy) ReadPath(rel string) (string, error) {
	abs, relSlash, err := p.resolve(rel)
	if err != nil {
		return "", err
	}
	rootDir, err := p.rootDir()
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("read path: %w", err)
		}
		return "", err
	}
	defer func() { _ = root.Close() }()
	fi, err := root.Stat(filepath.FromSlash(relSlash))
	if err != nil {
		return "", fmt.Errorf("read path %q: %w", rel, err)
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("read path %q: not a regular file", rel)
	}
	return abs, nil
}

// WriteFile validates rel, creates parent directories inside Root with mode
// 0700, and writes data to a regular file with mode 0600. When AllowOverwrite
// is false the file is opened with O_CREATE|O_EXCL.
func (p PathPolicy) WriteFile(rel string, data []byte) (string, error) {
	abs, relSlash, err := p.resolve(rel)
	if err != nil {
		return "", err
	}
	rootDir, err := p.rootDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(rootDir, 0o700); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	nativeRel := filepath.FromSlash(relSlash)
	dir := filepath.Dir(nativeRel)
	if dir != "." && dir != "" {
		if err := root.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("create output directory for %q: %w", rel, err)
		}
	}
	if !p.AllowOverwrite {
		f, err := root.OpenFile(nativeRel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return "", fmt.Errorf("open output %q: %w", rel, err)
		}
		if err := writeOpenRootFile(f, rel, data, func() { _ = root.Remove(nativeRel) }); err != nil {
			return "", err
		}
		return abs, nil
	}
	base := filepath.Base(nativeRel)
	tmpName := fmt.Sprintf(".kite-tmp-%d-%s", time.Now().UnixNano(), base)
	if len(tmpName) > 120 {
		tmpName = tmpName[:120]
	}
	tmpRel := tmpName
	if dir != "." && dir != "" {
		tmpRel = filepath.Join(dir, tmpName)
	}
	f, err := root.OpenFile(tmpRel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("open output %q: %w", rel, err)
	}
	cleanup := func() { _ = root.Remove(tmpRel) }
	if err := writeOpenRootFile(f, rel, data, cleanup); err != nil {
		return "", err
	}
	if err := root.Rename(tmpRel, nativeRel); err != nil {
		cleanup()
		return "", fmt.Errorf("commit output %q: %w", rel, err)
	}
	return abs, nil
}

func writeOpenRootFile(f *os.File, rel string, data []byte, cleanup func()) error {
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if !fi.Mode().IsRegular() {
		_ = f.Close()
		cleanup()
		return fmt.Errorf("output %q: not a regular file", rel)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Chmod(0o600); err != nil && !errors.Is(err, fs.ErrInvalid) {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return err
	}
	return nil
}

// ReadFile reads a validated file through os.Root.
func (p PathPolicy) ReadFile(rel string) ([]byte, string, error) {
	abs, relSlash, err := p.resolve(rel)
	if err != nil {
		return nil, "", err
	}
	rootDir, err := p.rootDir()
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = root.Close() }()
	const maxReadFileBytes = 32 * 1024 * 1024
	f, err := root.Open(filepath.FromSlash(relSlash))
	if err != nil {
		return nil, "", fmt.Errorf("read path %q: %w", rel, err)
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, "", fmt.Errorf("read path %q: %w", rel, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, "", fmt.Errorf("read path %q: not a regular file", rel)
	}
	if fi.Size() > maxReadFileBytes {
		return nil, "", fmt.Errorf("read file %q: exceeds %d bytes", rel, maxReadFileBytes)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxReadFileBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxReadFileBytes {
		return nil, "", fmt.Errorf("read file %q: exceeds %d bytes", rel, maxReadFileBytes)
	}
	return data, abs, nil
}

// EnsureDir validates rel as a directory under Root and creates it with mode
// 0700.
func (p PathPolicy) EnsureDir(rel string) (string, error) {
	abs, relSlash, err := p.resolve(rel)
	if err != nil {
		return "", err
	}
	rootDir, err := p.rootDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(rootDir, 0o700); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	if err := root.MkdirAll(filepath.FromSlash(relSlash), 0o700); err != nil {
		return "", fmt.Errorf("create output directory %q: %w", rel, err)
	}
	return abs, nil
}

// validatePDFFileName validates and normalizes the file_name argument of the
// pdf tool. The result is always a bare filename ending in ".pdf".
func validatePDFFileName(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("file_name must not be empty")
	}
	if name == "." || name == ".." {
		return "", fmt.Errorf("file_name %q is invalid", name)
	}
	if hasControl(name) {
		return "", fmt.Errorf("file_name %q contains control characters", name)
	}
	if strings.ContainsAny(name, `/\:`) {
		return "", fmt.Errorf("file_name %q must not contain path separators or ':'", name)
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return "", fmt.Errorf("file_name %q must not end with a dot or space", name)
	}
	if isWindowsReserved(name) {
		return "", fmt.Errorf("file_name %q is a reserved Windows name", name)
	}
	ext := filepath.Ext(name)
	switch {
	case ext == "":
		name += ".pdf"
	case strings.EqualFold(ext, ".pdf"):
		name = strings.TrimSuffix(name, ext) + ".pdf"
	default:
		return "", fmt.Errorf("file_name must end with .pdf (got %q)", ext)
	}
	base := strings.TrimSuffix(name, ".pdf")
	if base == "" {
		return "", fmt.Errorf("file_name must not be empty")
	}
	if strings.HasSuffix(base, ".") || strings.HasSuffix(base, " ") {
		return "", fmt.Errorf("file_name %q must not end with a dot or space", name)
	}
	if n := len([]rune(base)); n > 100 {
		return "", fmt.Errorf("file_name base is too long (%d > 100 chars)", n)
	}
	if isWindowsReserved(base) {
		return "", fmt.Errorf("file_name %q is a reserved Windows name", name)
	}
	return name, nil
}
