# @bizbox/kite-mcp

Prebuilt binary distribution of **Kite** — high-speed Go browser automation & 61-tool MCP server over direct Chrome DevTools Protocol (CDP).

## Quick Start

Run directly with `npx` (no Go toolchain required):

```bash
npx -y @bizbox/kite-mcp doctor
```

Or install globally:

```bash
npm install -g @bizbox/kite-mcp
kite-mcp doctor
```

## MCP Client Configuration

```json
{
  "mcpServers": {
    "kite": {
      "command": "npx",
      "args": ["-y", "@bizbox/kite-mcp", "--headless"]
    }
  }
}
```

Full documentation, benchmarks, and Go SDK: https://github.com/bizbox-asia/kite
