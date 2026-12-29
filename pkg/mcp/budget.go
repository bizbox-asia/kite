package mcp

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/bizbox-asia/kite/pkg/kite"
)

// sessionBudget tracks per-session call count, output bytes, and wall time.
type sessionBudget struct {
	mu        sync.Mutex
	calls     int
	bytesOut  int
	startedAt time.Time
}

func (s *Server) effectiveMaxCalls() int {
	v := s.opts.MaxCalls
	if p := s.cachedPolicy(); p != nil && p.Limits.MaxCalls > 0 {
		if v == 0 || p.Limits.MaxCalls < v {
			v = p.Limits.MaxCalls
		}
	}
	return v
}

func (s *Server) effectiveMaxBytesOut() int {
	v := s.opts.MaxBytesOut
	if p := s.cachedPolicy(); p != nil && p.Limits.MaxBytesOut > 0 {
		if v == 0 || p.Limits.MaxBytesOut < v {
			v = p.Limits.MaxBytesOut
		}
	}
	return v
}

func (s *Server) effectiveMaxWallMs() int {
	v := s.opts.MaxWallMs
	if p := s.cachedPolicy(); p != nil && p.Limits.MaxWallMs > 0 {
		if v == 0 || p.Limits.MaxWallMs < v {
			v = p.Limits.MaxWallMs
		}
	}
	return v
}

func budgetExceededError(msg string) error {
	return &kite.KiteError{
		Code:    kite.ErrCodeBudgetExceeded,
		Message: msg,
		Hint:    "Open a new session, raise the budget limit, or stop making further tool calls.",
	}
}

func (s *Server) checkBudgetBefore(name string) error {
	// Read-only introspection and closing/resetting sessions remain allowed.
	switch name {
	case "kite_capabilities", "close_browser":
		return nil
	}
	maxCalls := s.effectiveMaxCalls()
	maxBytes := s.effectiveMaxBytesOut()
	maxWallMs := s.effectiveMaxWallMs()
	if maxCalls <= 0 && maxBytes <= 0 && maxWallMs <= 0 {
		return nil
	}

	s.mu.Lock()
	sess := s.ensureSessionLocked()
	s.mu.Unlock()

	sess.budget.mu.Lock()
	defer sess.budget.mu.Unlock()
	if sess.budget.startedAt.IsZero() {
		sess.budget.startedAt = time.Now()
	}
	if maxCalls > 0 && sess.budget.calls >= maxCalls {
		return budgetExceededError(fmt.Sprintf("budget exceeded: max_calls (%d) reached for session %q", maxCalls, sess.id))
	}
	if maxBytes > 0 && sess.budget.bytesOut >= maxBytes {
		return budgetExceededError(fmt.Sprintf("budget exceeded: max_bytes_out (%d) reached for session %q", maxBytes, sess.id))
	}
	if maxWallMs > 0 && time.Since(sess.budget.startedAt) >= time.Duration(maxWallMs)*time.Millisecond {
		return budgetExceededError(fmt.Sprintf("budget exceeded: max_wall_ms (%d) reached for session %q", maxWallMs, sess.id))
	}
	sess.budget.calls++
	return nil
}

func (s *Server) recordBudgetAfter(name string, res ToolResult) {
	switch name {
	case "kite_capabilities", "close_browser":
		return
	}
	if s.effectiveMaxCalls() <= 0 && s.effectiveMaxBytesOut() <= 0 && s.effectiveMaxWallMs() <= 0 {
		return
	}
	size := 0
	for _, c := range res.Content {
		size += len(c.Text) + len(c.Data)
	}
	if res.StructuredContent != nil {
		if b, err := json.Marshal(res.StructuredContent); err == nil {
			size += len(b)
		}
	}

	s.mu.Lock()
	sess := s.ensureSessionLocked()
	s.mu.Unlock()

	sess.budget.mu.Lock()
	sess.budget.bytesOut += size
	sess.budget.mu.Unlock()
}
