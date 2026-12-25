package mcp

import (
	"fmt"
	"unicode/utf8"
)

const (
	defaultMaxInlineBytes = 64 * 1024
	minMaxInlineBytes     = 1024
	maxMaxInlineBytes     = 4 * 1024 * 1024
)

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
		return toolText(fmt.Sprintf("Saved to %s (%d bytes)", path, len(data)))
	}

	offset := 0
	if n, ok := numberArg(args, "offset"); ok && n > 0 {
		offset = int(n)
	}
	maxChars := 0
	if n, ok := numberArg(args, "max_chars"); ok && n > 0 {
		maxChars = int(n)
	} else if n, ok := numberArg(args, "limit"); ok && n > 0 {
		maxChars = int(n)
	}

	out := data
	footer := ""
	if offset > 0 || maxChars > 0 {
		chunk, total, next := sliceRunes(data, offset, maxChars)
		out = chunk
		if next < total {
			footer = fmt.Sprintf("\n…[%d..%d of %d chars; pass offset=%d]", offset, next, total, next)
		}
	}

	if len(out) > maxInline {
		path, err := s.pathPolicy().WriteFile(defaultAutoRel, []byte(data))
		if err != nil {
			return toolError(err)
		}
		preview := out
		if len(preview) > 4000 {
			for i := 4000; i > 0; i-- {
				if utf8.ValidString(preview[:i]) {
					preview = preview[:i]
					break
				}
			}
		}
		return toolText(fmt.Sprintf("Saved to %s (%d bytes)\n\n%s", path, len(data), preview))
	}
	return toolText(out + footer)
}
