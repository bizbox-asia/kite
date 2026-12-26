package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var toolSectionRe = regexp.MustCompile("(?m)^### `([^`]+)`")

// renderToolsDoc renders docs/TOOLS.md deterministically from the tool
// definitions.
func renderToolsDoc(tools []Tool) []byte {
	var b bytes.Buffer
	b.WriteString("# Kite MCP Tools\n\n")
	fmt.Fprintf(&b, "Total: %d tools.\n\n", len(tools))
	for _, t := range tools {
		fmt.Fprintf(&b, "### `%s`\n\n", t.Name)
		fmt.Fprintf(&b, "- Title: %s\n", t.Title)
		fmt.Fprintf(&b, "- Description: %s\n", t.Description)
		ann, _ := json.Marshal(t.Annotations)
		fmt.Fprintf(&b, "- Annotations: `%s`\n\n", ann)
		b.WriteString("Input schema:\n\n```json\n")
		schema, err := json.MarshalIndent(t.InputSchema, "", "  ")
		if err != nil {
			schema = []byte("{}")
		}
		b.Write(schema)
		b.WriteString("\n```\n\n")
		if len(t.OutputSchema) > 0 {
			b.WriteString("Output schema:\n\n```json\n")
			outSchema, err := json.MarshalIndent(t.OutputSchema, "", "  ")
			if err != nil {
				outSchema = []byte("{}")
			}
			b.Write(outSchema)
			b.WriteString("\n```\n\n")
		}
	}
	return b.Bytes()
}

// RenderToolsDoc is the exported form of renderToolsDoc.
func RenderToolsDoc(tools []Tool) []byte { return renderToolsDoc(tools) }

func parseToolSections(doc []byte) map[string]string {
	locs := toolSectionRe.FindAllSubmatchIndex(doc, -1)
	out := make(map[string]string, len(locs))
	for i, loc := range locs {
		name := string(doc[loc[2]:loc[3]])
		end := len(doc)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		out[name] = strings.TrimSpace(string(doc[loc[0]:end]))
	}
	return out
}

// checkToolsDoc compares rendered docs for tools against docs and reports
// drift by tool name. It accepts either a tool slice (rendered internally) or
// already-rendered bytes as the first argument, so callers can compare
// generated output against a committed file directly.
func checkToolsDoc(first, second any) error {
	var want, got []byte
	switch v := first.(type) {
	case []Tool:
		want = renderToolsDoc(v)
	case []byte:
		want = v
	case string:
		want = []byte(v)
	default:
		return fmt.Errorf("checkToolsDoc: unsupported first argument %T", first)
	}
	switch v := second.(type) {
	case []byte:
		got = v
	case string:
		got = []byte(v)
	default:
		return fmt.Errorf("checkToolsDoc: unsupported second argument %T", second)
	}
	if bytes.Equal(want, got) {
		return nil
	}
	wantSections := parseToolSections(want)
	gotSections := parseToolSections(got)
	var problems []string
	var names []string
	for name := range wantSections {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		gotSection, ok := gotSections[name]
		if !ok {
			problems = append(problems, fmt.Sprintf("tool %q missing from docs", name))
			continue
		}
		if wantSections[name] != gotSection {
			problems = append(problems, fmt.Sprintf("tool %q differs from docs", name))
		}
	}
	var extras []string
	for name := range gotSections {
		if _, ok := wantSections[name]; !ok {
			extras = append(extras, name)
		}
	}
	sort.Strings(extras)
	for _, name := range extras {
		problems = append(problems, fmt.Sprintf("tool %q present in docs but missing from tool definitions", name))
	}
	if len(problems) == 0 {
		problems = append(problems, "tool docs header differs from generated output")
	}
	return fmt.Errorf("%s", strings.Join(problems, "; "))
}

// CheckToolsDoc is the exported form of checkToolsDoc.
func CheckToolsDoc(tools []Tool, docs []byte) error { return checkToolsDoc(tools, docs) }
