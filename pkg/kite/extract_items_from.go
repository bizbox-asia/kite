package kite

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ExtractItemSource makes a JSON array (embedded state, captured network JSON
// or JSON-LD @graph) the source of records instead of DOM containers.
type ExtractItemSource struct {
	Kind       string `json:"kind,omitempty"`       // jsonld | embedded_json | network_json
	Path       string `json:"path,omitempty"`       // JSONPath to the array within the source
	JSONSource string `json:"jsonSource,omitempty"` // substring filter over source kind/id/url
	Filter     string `json:"filter,omitempty"`     // regex/substring filter over serialized elements
}

func validateItemsFrom(src *ExtractItemSource) error {
	if src == nil {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(src.Kind)) {
	case "", "jsonld", "embedded_json", "network_json":
		return nil
	default:
		return &KiteError{Code: ErrCodeInvalidArg, Message: fmt.Sprintf("extract: items_from unknown kind %q", src.Kind)}
	}
}

func itemsFromSourceMatches(kind, requested string) bool {
	requested = strings.ToLower(strings.TrimSpace(requested))
	if requested == "" {
		requested = "embedded_json"
	}
	switch requested {
	case "jsonld":
		return kind == "jsonld"
	case "network_json":
		return kind == "network_json"
	case "embedded_json":
		return kind != "jsonld" && kind != "network_json"
	default:
		return false
	}
}

func resolveItemsFrom(embedded []EmbeddedData, src *ExtractItemSource) ([]any, string, error) {
	requested := strings.ToLower(strings.TrimSpace(src.Kind))
	if requested == "" {
		requested = "embedded_json"
	}
	sourceFilter := strings.ToLower(strings.TrimSpace(src.JSONSource))
	var elements []any
	sourceMatched := false
	for _, ed := range embedded {
		if !itemsFromSourceMatches(ed.Kind, requested) {
			continue
		}
		if sourceFilter != "" {
			hay := strings.ToLower(ed.Kind + " " + ed.ID + " " + ed.Source)
			if !strings.Contains(hay, sourceFilter) {
				continue
			}
		}
		sourceMatched = true
		val, ok := extractJSONPath(ed.Data, src.Path)
		if !ok {
			continue
		}
		arr, isArr := asAnySlice(val)
		if !isArr {
			return nil, "", &KiteError{
				Code:    ErrCodeInvalidArg,
				Message: fmt.Sprintf("extract: items_from path %q is not an array", src.Path),
			}
		}
		elements = append(elements, arr...)
	}
	if len(elements) == 0 {
		if !sourceMatched {
			return nil, fmt.Sprintf("items_from: no %s source found", requested), nil
		}
		return nil, fmt.Sprintf("items_from: path %q not found in %s source", src.Path, requested), nil
	}
	if src.Filter != "" {
		re, reErr := compileExtractRegex(src.Filter)
		filtered := make([]any, 0, len(elements))
		for _, el := range elements {
			raw, _ := json.Marshal(el)
			s := string(raw)
			if reErr == nil {
				if re.MatchString(s) {
					filtered = append(filtered, el)
				}
			} else if strings.Contains(s, src.Filter) {
				filtered = append(filtered, el)
			}
		}
		elements = filtered
	}
	return elements, "", nil
}
