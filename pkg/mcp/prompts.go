package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
)

type promptArg struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

type promptDef struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Arguments   []promptArg `json:"arguments,omitempty"`
}

var builtinPrompts = []promptDef{
	{
		Name:        "scrape_product",
		Description: "Navigate to a product URL and extract normalized Schema.org Product data in a single call.",
		Arguments: []promptArg{
			{Name: "url", Description: "Product page URL", Required: true},
		},
	},
	{
		Name:        "extract_table",
		Description: "Open a page and extract structured HTML tables or repeating cards as JSON/CSV.",
		Arguments: []promptArg{
			{Name: "url", Description: "Target page URL", Required: true},
			{Name: "selector", Description: "Optional CSS selector for the table or card container", Required: false},
		},
	},
	{
		Name:        "login_and_save_state",
		Description: "Open a login page, guide interactive form fill/submit, and persist portable auth state.",
		Arguments: []promptArg{
			{Name: "url", Description: "Login page URL", Required: true},
			{Name: "state_name", Description: "Saved auth state name (e.g. account-main)", Required: false},
		},
	},
}

func (s *Server) listPrompts() []promptDef {
	return builtinPrompts
}

func (s *Server) getPrompt(params json.RawMessage) (map[string]any, *rpcError) {
	var p struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		return nil, &rpcError{Code: codeInvalidParams, Message: "prompts/get requires name"}
	}
	urlArg := strings.TrimSpace(p.Arguments["url"])
	switch p.Name {
	case "scrape_product":
		if urlArg == "" {
			urlArg = "<product_url>"
		}
		return map[string]any{
			"description": "Extract normalized Schema.org Product data in one roundtrip",
			"messages": []map[string]any{{
				"role": "user",
				"content": map[string]any{
					"type": "text",
					"text": fmt.Sprintf("Call `navigate` with {\"url\": %q, \"extract\": {\"mode\": \"schema_org\", \"schema_type\": \"Product\"}} and return the structured product fields.", urlArg),
				},
			}},
		}, nil
	case "extract_table":
		if urlArg == "" {
			urlArg = "<page_url>"
		}
		sel := strings.TrimSpace(p.Arguments["selector"])
		if sel == "" {
			sel = "table"
		}
		return map[string]any{
			"description": "Extract structured HTML tables",
			"messages": []map[string]any{{
				"role": "user",
				"content": map[string]any{
					"type": "text",
					"text": fmt.Sprintf("Call `navigate` with {\"url\": %q, \"extract\": {\"mode\": \"tables\", \"selector\": %q, \"table_format\": \"records\"}}.", urlArg, sel),
				},
			}},
		}, nil
	case "login_and_save_state":
		if urlArg == "" {
			urlArg = "<login_url>"
		}
		st := strings.TrimSpace(p.Arguments["state_name"])
		if st == "" {
			st = "auth-state"
		}
		return map[string]any{
			"description": "Interactive login and portable state export",
			"messages": []map[string]any{{
				"role": "user",
				"content": map[string]any{
					"type": "text",
					"text": fmt.Sprintf("1) Call `navigate` to %q and `snapshot` (`mode: \"interactive\"`).\n2) Fill credentials and submit.\n3) Save state via `save_state` (`path: %q`).", urlArg, st+".json"),
				},
			}},
		}, nil
	default:
		return nil, &rpcError{Code: codeInvalidParams, Message: fmt.Sprintf("unknown prompt %q", p.Name)}
	}
}
