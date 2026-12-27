package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	defaultMaxInlineBytes = 64 * 1024
	minMaxInlineBytes     = 1024
	maxMaxInlineBytes     = 4 * 1024 * 1024
	maxMemArtifactEntries = 32
	maxMemArtifactBytes   = 16 * 1024 * 1024
)

func (s *Server) cacheArtifact(rel string, data []byte) {
	if rel == "" {
		return
	}
	s.memMu.Lock()
	defer s.memMu.Unlock()
	if len(data) > maxMemArtifactBytes {
		if prev, ok := s.memArtifacts[rel]; ok {
			s.memBytes -= len(prev.data)
			delete(s.memArtifacts, rel)
		}
		return
	}
	if s.memArtifacts == nil {
		s.memArtifacts = make(map[string]memArtifact)
	}
	if prev, ok := s.memArtifacts[rel]; ok {
		s.memBytes -= len(prev.data)
	} else {
		s.memOrder = append(s.memOrder, rel)
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	s.memArtifacts[rel] = memArtifact{data: cp}
	s.memBytes += len(cp)
	for (len(s.memOrder) > maxMemArtifactEntries || s.memBytes > maxMemArtifactBytes) && len(s.memOrder) > 0 {
		oldest := s.memOrder[0]
		s.memOrder = s.memOrder[1:]
		if ent, ok := s.memArtifacts[oldest]; ok {
			s.memBytes -= len(ent.data)
			delete(s.memArtifacts, oldest)
		}
	}
}

func (s *Server) getCachedArtifact(rel string) ([]byte, bool) {
	s.memMu.Lock()
	defer s.memMu.Unlock()
	ent, ok := s.memArtifacts[rel]
	if !ok {
		return nil, false
	}
	cp := make([]byte, len(ent.data))
	copy(cp, ent.data)
	return cp, true
}

func parseMaxInlineArg(args map[string]any) (int, error) {
	if args == nil {
		return defaultMaxInlineBytes, nil
	}
	raw, ok := args["max_inline"]
	if !ok || raw == nil {
		return defaultMaxInlineBytes, nil
	}
	n, isNum := numberArg(args, "max_inline")
	if !isNum {
		return 0, fmt.Errorf("max_inline must be a number")
	}
	v := int(n)
	if v < minMaxInlineBytes || v > maxMaxInlineBytes {
		return 0, fmt.Errorf("max_inline must be between %d and %d bytes", minMaxInlineBytes, maxMaxInlineBytes)
	}
	return v, nil
}

func sliceRunes(s string, offset, maxChars int) (chunk string, totalRunes int, nextOffset int) {
	runes := []rune(s)
	totalRunes = len(runes)
	if offset < 0 {
		offset = 0
	}
	if offset >= totalRunes {
		return "", totalRunes, totalRunes
	}
	end := totalRunes
	if maxChars > 0 && offset+maxChars < end {
		end = offset + maxChars
	}
	return string(runes[offset:end]), totalRunes, end
}

// resultText joins all text content blocks of a tool result.
func resultText(res ToolResult) string {
	parts := make([]string, 0, len(res.Content))
	for _, c := range res.Content {
		if c.Text != "" {
			parts = append(parts, c.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// envelopeData returns parsed JSON when text is an object/array, else the raw text.
func envelopeData(text string) any {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var v any
		if json.Unmarshal([]byte(trimmed), &v) == nil {
			return v
		}
	}
	return text
}

// envelopeForResult builds the shared success envelope for text-only tools.
func envelopeForResult(res ToolResult) map[string]any {
	return map[string]any{
		"ok":   true,
		"data": envelopeData(resultText(res)),
	}
}

func (s *Server) deliverTextOutput(args map[string]any, defaultAutoRel, data string) ToolResult {
	maxInline, err := parseMaxInlineArg(args)
	if err != nil {
		return toolError(err)
	}
	saveTo := stringArg(args, "save_to")
	if saveTo != "" {
		path, err := s.pathPolicy().WriteFile(saveTo, []byte(data))
		if err != nil {
			return toolError(err)
		}
		s.cacheArtifact(saveTo, []byte(data))
		res := toolText(fmt.Sprintf("Saved to %s (%d bytes)", path, len(data)))
		res.StructuredContent = map[string]any{
			"ok":       true,
			"data":     "",
			"saved_to": path,
			"bytes":    len(data),
		}
		return res
	}

	offset := 0
	if n, ok := numberArg(args, "offset"); ok && n > 0 {
		offset = int(n)
	}
	maxChars := 0
	if n, ok := numberArg(args, "max_chars"); ok && n > 0 {
		maxChars = int(n)
	}

	out := data
	footer := ""
	truncatedPaged := false
	nextOffset := 0
	if offset > 0 || maxChars > 0 {
		chunk, total, next := sliceRunes(data, offset, maxChars)
		out = chunk
		nextOffset = next
		truncatedPaged = next < total
		if next < total {
			footer = fmt.Sprintf("\n…[%d..%d of %d chars; pass offset=%d]", offset, next, total, next)
		}
	}

	if len(out) > maxInline {
		path, err := s.pathPolicy().WriteFile(defaultAutoRel, []byte(data))
		if err != nil {
			return toolError(err)
		}
		s.cacheArtifact(defaultAutoRel, []byte(data))
		previewMax := maxChars
		if previewMax == 0 || previewMax > 4000 {
			previewMax = 4000
		}
		preview := out
		if utf8.RuneCountInString(preview) > previewMax {
			preview, _, _ = sliceRunes(preview, 0, previewMax)
		}
		if len(preview) > 4000 {
			for i := 4000; i > 0; i-- {
				if utf8.ValidString(preview[:i]) {
					preview = preview[:i]
					break
				}
			}
		}
		res := toolText(fmt.Sprintf("Saved to %s (%d bytes)\n\n%s", path, len(data), preview))
		res.StructuredContent = map[string]any{
			"ok":          true,
			"data":        preview,
			"saved_to":    path,
			"bytes":       len(data),
			"total_chars": utf8.RuneCountInString(data),
			"truncated":   true,
			"preview":     preview,
		}
		return res
	}
	res := toolText(out + footer)
	if offset > 0 || maxChars > 0 || truncatedPaged {
		sc := map[string]any{
			"ok":   true,
			"data": out,
		}
		if truncatedPaged {
			sc["truncated"] = true
		}
		if nextOffset > 0 {
			sc["next_offset"] = nextOffset
		}
		res.StructuredContent = sc
	}
	return res
}
