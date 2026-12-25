//go:build ignore

package main

import (
	"encoding/json"
	"fmt"

	"github.com/bizbox-asia/kite/pkg/mcp"
)

func main() {
	tools := mcp.ToolDefs()
	raw, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "result": map[string]any{"tools": tools}})
	if err != nil {
		panic(err)
	}
	fmt.Printf("tools=%d response_bytes=%d\n", len(tools), len(raw))
}
