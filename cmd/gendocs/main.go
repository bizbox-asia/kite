// Command gendocs writes docs/TOOLS.md from the MCP tool definitions.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/bizbox-asia/kite/pkg/mcp"
)

func main() {
	check := flag.Bool("check", false, "verify docs/TOOLS.md is up to date without writing")
	out := flag.String("out", filepath.Join("docs", "TOOLS.md"), "output documentation path")
	flag.Parse()

	tools := mcp.ToolDefs()
	rendered := mcp.RenderToolsDoc(tools)
	if *check {
		existing, err := os.ReadFile(*out)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gendocs: %v\n", err)
			os.Exit(1)
		}
		if err := mcp.CheckToolsDoc(tools, existing); err != nil {
			fmt.Fprintf(os.Stderr, "gendocs: %s is out of date: %v\n", *out, err)
			os.Exit(1)
		}
		return
	}
	if dir := filepath.Dir(*out); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "gendocs: %v\n", err)
			os.Exit(1)
		}
	}
	if err := os.WriteFile(*out, rendered, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "gendocs: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d tools)\n", *out, len(tools))
}
