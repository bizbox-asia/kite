package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// auditEntry is one JSONL record in the structured audit log.
type auditEntry struct {
	TS         string `json:"ts"`
	Seq        uint64 `json:"seq"`
	Event      string `json:"event"`
	Tool       string `json:"tool,omitempty"`
	Session    string `json:"session,omitempty"`
	DurationMs int64  `json:"duration_ms"`
	Result     string `json:"result"`
	ErrorCode  string `json:"error_code"`
	Bytes      int    `json:"bytes"`
	Rule       string `json:"rule,omitempty"`
	Target     string `json:"target,omitempty"`
}

// auditLogger appends redacted JSONL audit entries with size-based rotation.
type auditLogger struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	keep     int
	f        *os.File
	seq      uint64
	closed   bool
}

func newAuditLogger(path string, maxBytes int64, keep int) *auditLogger {
	if path == "" {
		return nil
	}
	if keep < 1 {
		keep = 3
	}
	return &auditLogger{path: path, maxBytes: maxBytes, keep: keep}
}

func (a *auditLogger) ensureOpen() error {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ensureOpenLocked()
}

func (a *auditLogger) ensureOpenLocked() error {
	if a.f != nil {
		return nil
	}
	dir := filepath.Dir(a.path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("audit log dir: %w", err)
		}
	}
	f, err := os.OpenFile(a.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("audit log open: %w", err)
	}
	_ = f.Chmod(0o600)
	a.f = f
	return nil
}

func (a *auditLogger) rotateLocked() error {
	if a.f != nil {
		_ = a.f.Close()
		a.f = nil
	}
	last := fmt.Sprintf("%s.%d", a.path, a.keep)
	_ = os.Remove(last)
	for i := a.keep; i >= 2; i-- {
		src := fmt.Sprintf("%s.%d", a.path, i-1)
		dst := fmt.Sprintf("%s.%d", a.path, i)
		if _, err := os.Stat(src); err == nil {
			_ = os.Remove(dst)
			_ = os.Rename(src, dst)
		}
	}
	if _, err := os.Stat(a.path); err == nil {
		_ = os.Remove(a.path + ".1")
		_ = os.Rename(a.path, a.path+".1")
	}
	return a.ensureOpenLocked()
}

func sanitizeAuditString(s string) string {
	s = kite.RedactSecrets(s)
	const max = 2048
	if len(s) > max {
		s = s[:max]
	}
	return s
}

func (a *auditLogger) log(entry auditEntry) {
	if a == nil {
		return
	}
	entry.Tool = sanitizeAuditString(entry.Tool)
	entry.Session = sanitizeAuditString(entry.Session)
	entry.Result = sanitizeAuditString(entry.Result)
	entry.ErrorCode = sanitizeAuditString(entry.ErrorCode)
	entry.Rule = sanitizeAuditString(entry.Rule)
	entry.Target = sanitizeAuditString(entry.Target)

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return
	}
	if err := a.ensureOpenLocked(); err != nil {
		return
	}
	a.seq++
	entry.Seq = a.seq
	if entry.TS == "" {
		entry.TS = time.Now().UTC().Format(time.RFC3339Nano)
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return
	}
	b = append(b, '\n')
	if a.maxBytes > 0 {
		if fi, err := a.f.Stat(); err == nil && fi.Size() > 0 && fi.Size()+int64(len(b)) > a.maxBytes {
			if err := a.rotateLocked(); err != nil {
				return
			}
		}
	}
	_, _ = a.f.Write(b)
}

func (a *auditLogger) close() {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	if a.f != nil {
		_ = a.f.Close()
		a.f = nil
	}
}

// auditToolCall writes exactly one tools/call line per call and, for denied
// security events, the matching policy/path/SSRF event line.
func (s *Server) auditToolCall(tool, session string, started time.Time, resp *response, args map[string]any) {
	if s.audit == nil {
		return
	}
	result := "ok"
	errCode := ""
	msg := ""
	bytes := 0
	if resp == nil || (resp.Result == nil && resp.Error == nil) {
		result = "error"
		errCode = string(kite.ErrCodeInternal)
	} else if resp.Error != nil {
		result = "error"
		errCode = "rpc_error"
		msg = resp.Error.Message
	} else if tr, ok := resp.Result.(ToolResult); ok {
		if b, mErr := json.Marshal(tr); mErr == nil {
			bytes = len(b)
		}
		if tr.IsError {
			result = "error"
			if sc, ok := tr.StructuredContent.(map[string]any); ok {
				errCode, _ = sc["code"].(string)
				msg, _ = sc["message"].(string)
			}
			if len(tr.Content) > 0 {
				if msg == "" {
					msg = tr.Content[0].Text
				}
			}
			if errCode == "" {
				ke := kite.ClassifyError(errors.New(msg))
				if ke != nil {
					errCode = string(ke.Code)
				}
			}
		}
	}
	dur := time.Since(started).Milliseconds()
	s.audit.log(auditEntry{
		Event:      "tools/call",
		Tool:       tool,
		Session:    session,
		DurationMs: dur,
		Result:     result,
		ErrorCode:  errCode,
		Bytes:      bytes,
	})
	if errCode == string(kite.ErrCodePathRejected) || errCode == string(kite.ErrCodePolicyDenied) {
		event, rule := auditDenialEvent(errCode, msg)
		s.audit.log(auditEntry{
			Event:      event,
			Tool:       tool,
			Session:    session,
			DurationMs: dur,
			Result:     "denied",
			ErrorCode:  errCode,
			Rule:       rule,
			Target:     auditDenialTarget(errCode, args, msg),
		})
	}
}

func auditDenialEvent(code, msg string) (event, rule string) {
	if code == string(kite.ErrCodePathRejected) {
		return "path_rejected", "path_confinement"
	}
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "navigation") || strings.Contains(lower, "ssrf") ||
		strings.Contains(lower, "private") || strings.Contains(lower, "blocked ip") ||
		strings.Contains(lower, "local host") || strings.Contains(lower, "loopback") {
		return "ssrf_blocked", "ssrf_private_net"
	}
	return "policy_denied", "operator_policy"
}

func auditArgFirstString(args map[string]any, keys []string) string {
	for _, key := range keys {
		v, ok := args[key]
		if !ok || v == nil {
			continue
		}
		switch tv := v.(type) {
		case string:
			if tv != "" {
				return tv
			}
		case []string:
			if len(tv) > 0 && tv[0] != "" {
				return tv[0]
			}
		case []any:
			if len(tv) > 0 {
				if s, ok := tv[0].(string); ok && s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func auditDenialTarget(code string, args map[string]any, msg string) string {
	pathKeys := []string{"path", "save_to", "file_path", "out", "schema_ref", "save_schema_as", "file_name", "files", "paths"}
	urlKeys := []string{"url", "urls", "path", "save_to", "file_path", "out", "schema_ref", "files", "paths"}
	if code == string(kite.ErrCodePathRejected) {
		if s := auditArgFirstString(args, pathKeys); s != "" {
			return s
		}
	} else {
		if s := auditArgFirstString(args, urlKeys); s != "" {
			return s
		}
	}
	return msg
}

func (s *Server) activeSessionName() string {
	s.mu.Lock()
	id := s.activeSession
	s.mu.Unlock()
	if id == "" {
		return "default"
	}
	return id
}
