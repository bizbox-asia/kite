package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// Policy is the operator policy document loaded from --policy. Every field can
// only narrow the CLI/Options configuration; a policy can never broaden access.
type Policy struct {
	Version int            `json:"version"`
	Tools   PolicyTools    `json:"tools"`
	Hosts   PolicyHosts    `json:"hosts"`
	Paths   PolicyPaths    `json:"paths"`
	Limits  PolicyLimits   `json:"limits"`
	Secrets *PolicySecrets `json:"secrets,omitempty"`
}

type PolicyTools struct {
	Allow []string `json:"allow"`
	Deny  []string `json:"deny"`
}

type PolicyHosts struct {
	Allow           []string `json:"allow"`
	Deny            []string `json:"deny"`
	AllowPrivateNet *bool    `json:"allow_private_net,omitempty"`
}

type PolicyPaths struct {
	OutputDir   string   `json:"output_dir"`
	UploadRoots []string `json:"upload_roots"`
}

type PolicyLimits struct {
	MaxSessions  int `json:"max_sessions"`
	MaxPages     int `json:"max_pages"`
	MaxBodyBytes int `json:"max_body_bytes"`
	MaxCalls     int `json:"max_calls"`
	MaxBytesOut  int `json:"max_bytes_out"`
	MaxWallMs    int `json:"max_wall_ms"`
}

type PolicySecrets struct {
	Include *bool `json:"include,omitempty"`
}

// ParsePolicy decodes and validates a policy document. Unknown keys fail
// closed instead of being silently ignored.
func ParsePolicy(data []byte) (*Policy, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p Policy
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("policy: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("policy: multiple JSON documents are not allowed")
		}
		return nil, fmt.Errorf("policy: trailing data: %w", err)
	}
	if p.Version != 1 {
		return nil, fmt.Errorf("policy: version must be 1, got %d", p.Version)
	}
	if p.Limits.MaxSessions < 0 {
		return nil, fmt.Errorf("policy: limits.max_sessions must be >= 0")
	}
	if p.Limits.MaxPages < 0 {
		return nil, fmt.Errorf("policy: limits.max_pages must be >= 0")
	}
	if p.Limits.MaxBodyBytes < 0 {
		return nil, fmt.Errorf("policy: limits.max_body_bytes must be >= 0")
	}
	if p.Limits.MaxCalls < 0 {
		return nil, fmt.Errorf("policy: limits.max_calls must be >= 0")
	}
	if p.Limits.MaxBytesOut < 0 {
		return nil, fmt.Errorf("policy: limits.max_bytes_out must be >= 0")
	}
	if p.Limits.MaxWallMs < 0 {
		return nil, fmt.Errorf("policy: limits.max_wall_ms must be >= 0")
	}
	return &p, nil
}

// LoadPolicyFile reads, parses and validates a policy file.
func LoadPolicyFile(path string) (*Policy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("policy: read %s: %w", path, err)
	}
	p, err := ParsePolicy(data)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// ValidatePolicyFile validates a policy file without starting a server. Empty
// path means no policy and always succeeds.
func ValidatePolicyFile(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	_, err := LoadPolicyFile(path)
	return err
}

func policyDeniedError(format string, args ...any) error {
	return &kite.KiteError{
		Code:    kite.ErrCodePolicyDenied,
		Message: fmt.Sprintf(format, args...),
	}
}

// reloadPolicy reloads the policy file when its mtime/size changed. It returns
// the active policy and any load error; a load error fails closed.
func (s *Server) reloadPolicy() (*Policy, error) {
	if strings.TrimSpace(s.opts.PolicyPath) == "" {
		return nil, nil
	}
	s.policyMu.Lock()
	defer s.policyMu.Unlock()
	fi, err := os.Stat(s.opts.PolicyPath)
	if err != nil {
		s.policyDoc = nil
		s.policyErr = fmt.Errorf("policy: stat %s: %w", s.opts.PolicyPath, err)
		s.policyLoaded = true
		return nil, s.policyErr
	}
	if s.policyLoaded && fi.ModTime().Equal(s.policyMod) && fi.Size() == s.policySize {
		return s.policyDoc, s.policyErr
	}
	doc, loadErr := LoadPolicyFile(s.opts.PolicyPath)
	s.policyLoaded = true
	s.policyMod = fi.ModTime()
	s.policySize = fi.Size()
	s.policyDoc = doc
	s.policyErr = loadErr
	return doc, loadErr
}

// cachedPolicy returns the policy loaded at the call boundary (or startup).
func (s *Server) cachedPolicy() *Policy {
	if strings.TrimSpace(s.opts.PolicyPath) == "" {
		return nil
	}
	s.policyMu.Lock()
	defer s.policyMu.Unlock()
	return s.policyDoc
}

func (s *Server) policyActive() bool {
	return strings.TrimSpace(s.opts.PolicyPath) != ""
}

func (s *Server) policyLoadError() error {
	if !s.policyActive() {
		return nil
	}
	s.policyMu.Lock()
	defer s.policyMu.Unlock()
	return s.policyErr
}

func (s *Server) checkToolPolicy(name string) error {
	p := s.cachedPolicy()
	if p == nil {
		return nil
	}
	for _, denied := range p.Tools.Deny {
		if strings.EqualFold(strings.TrimSpace(denied), name) {
			return policyDeniedError("tool %q is denied by operator policy", name)
		}
	}
	if len(p.Tools.Allow) > 0 {
		for _, allowed := range p.Tools.Allow {
			if strings.EqualFold(strings.TrimSpace(allowed), name) {
				return nil
			}
		}
		return policyDeniedError("tool %q is not allowed by operator policy", name)
	}
	return nil
}

func hostMatchesPattern(pattern, host string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.TrimSuffix(host, ".")
	if pattern == "" || host == "" {
		return false
	}
	if pattern == "*" {
		return true
	}
	if strings.HasPrefix(pattern, "*.") {
		base := strings.TrimPrefix(pattern, "*.")
		return strings.HasSuffix(host, "."+base) && len(host) > len(base)+1
	}
	return pattern == host
}

func (p *Policy) hostAllowed(host string) bool {
	for _, denied := range p.Hosts.Deny {
		if hostMatchesPattern(denied, host) {
			return false
		}
	}
	if len(p.Hosts.Allow) == 0 {
		return true
	}
	for _, allowed := range p.Hosts.Allow {
		if hostMatchesPattern(allowed, host) {
			return true
		}
	}
	return false
}

// checkHostPolicy enforces hosts.allow/deny against an HTTP(S) URL hostname.
func (s *Server) checkHostPolicy(raw string) error {
	p := s.cachedPolicy()
	if p == nil || (len(p.Hosts.Allow) == 0 && len(p.Hosts.Deny) == 0) {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil
	}
	host := u.Hostname()
	if host == "" {
		return nil
	}
	if !p.hostAllowed(host) {
		return policyDeniedError("host %q is not allowed by operator policy", host)
	}
	return nil
}

func (s *Server) effectiveAllowPrivateNet() bool {
	if !s.opts.AllowPrivateNet {
		return false
	}
	if p := s.cachedPolicy(); p != nil && p.Hosts.AllowPrivateNet != nil {
		return *p.Hosts.AllowPrivateNet
	}
	return s.opts.AllowPrivateNet
}

// validateURLPolicy applies operator host rules and the effective SSRF/private
// network setting to an HTTP(S) URL.
func (s *Server) validateURLPolicy(raw string) error {
	if err := s.checkHostPolicy(raw); err != nil {
		return err
	}
	return validateNavigationURL(raw, s.effectiveAllowPrivateNet())
}

func (s *Server) includeSecrets() bool {
	if !s.opts.IncludeSecrets {
		return false
	}
	if p := s.cachedPolicy(); p != nil && p.Secrets != nil && p.Secrets.Include != nil {
		return *p.Secrets.Include
	}
	return s.opts.IncludeSecrets
}

func (s *Server) effectiveMaxSessions() int {
	n := normalizedMaxSessions(s.opts.MaxSessions)
	if p := s.cachedPolicy(); p != nil && p.Limits.MaxSessions > 0 && p.Limits.MaxSessions < n {
		n = p.Limits.MaxSessions
	}
	if n > 32 {
		n = 32
	}
	return n
}

func (s *Server) effectiveMaxPages() int {
	n := 20
	if p := s.cachedPolicy(); p != nil && p.Limits.MaxPages > 0 && p.Limits.MaxPages < n {
		n = p.Limits.MaxPages
	}
	return n
}

func (s *Server) effectiveMaxBodyBytes() int {
	n := s.opts.MaxBodyBytes
	if n <= 0 {
		n = 64 * 1024
	}
	if p := s.cachedPolicy(); p != nil && p.Limits.MaxBodyBytes > 0 && p.Limits.MaxBodyBytes < n {
		n = p.Limits.MaxBodyBytes
	}
	return n
}

func absClean(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	return filepath.Clean(abs)
}

func pathWithin(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// effectiveOutputRoot intersects the CLI output root with paths.output_dir.
// Relative policy paths resolve under the CLI root. A disabled result is
// reported via ok=false so callers fail closed.
func (s *Server) effectiveOutputRoot() (root string, ok bool) {
	basePolicy := PathPolicy{Root: s.opts.OutputDir}
	base, err := basePolicy.rootDir()
	if err != nil {
		base = ""
	}
	p := s.cachedPolicy()
	if p == nil || strings.TrimSpace(p.Paths.OutputDir) == "" {
		return base, base != ""
	}
	polDir := strings.TrimSpace(p.Paths.OutputDir)
	if !filepath.IsAbs(polDir) {
		if base == "" {
			return "", false
		}
		// Relative policy paths follow the CLI's cwd-relative convention when
		// that lands inside the CLI root (e.g. "tmp" with the default root),
		// otherwise they narrow beneath the CLI root. A path escaping the CLI
		// root fails closed.
		cwdResolved := absClean(polDir)
		if pathWithin(cwdResolved, base) {
			return cwdResolved, true
		}
		underBase := absClean(filepath.Join(base, polDir))
		if pathWithin(underBase, base) {
			return underBase, true
		}
		return "", false
	}
	polDir = absClean(polDir)
	if base == "" {
		return polDir, true
	}
	if pathWithin(polDir, base) {
		return polDir, true
	}
	if pathWithin(base, polDir) {
		return base, true
	}
	return "", false
}

// effectiveUploadRoots returns the intersection of CLI/default upload roots and
// policy paths.upload_roots. It never returns an empty slice (empty would fall
// back to the default root in kite.ResolveUploadFiles).
func (s *Server) effectiveUploadRoots() []string {
	var base []string
	if len(s.opts.UploadRoots) > 0 {
		for _, r := range s.opts.UploadRoots {
			if strings.TrimSpace(r) != "" {
				base = append(base, absClean(r))
			}
		}
	}
	if len(base) == 0 {
		if cwd, err := os.Getwd(); err == nil {
			base = []string{absClean(filepath.Join(cwd, "uploads"))}
		}
	}
	p := s.cachedPolicy()
	if p == nil || len(p.Paths.UploadRoots) == 0 {
		return base
	}
	var polRoots []string
	for _, r := range p.Paths.UploadRoots {
		if strings.TrimSpace(r) != "" {
			polRoots = append(polRoots, absClean(r))
		}
	}
	if len(polRoots) == 0 {
		return base
	}
	var out []string
	for _, b := range base {
		for _, pr := range polRoots {
			if pathWithin(pr, b) {
				out = append(out, pr)
			} else if pathWithin(b, pr) {
				out = append(out, b)
			}
		}
	}
	if len(out) == 0 {
		// Disjoint policies allow no uploads. Return a non-existent sentinel
		// root so ResolveUploadFiles fails closed instead of defaulting.
		return []string{filepath.Join(os.TempDir(), "kite-policy-denied-upload-root-nonexistent")}
	}
	return out
}
