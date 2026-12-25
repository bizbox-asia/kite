package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestToolDocsUpToDate(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "TOOLS.md"))
	if err != nil {
		t.Fatal(err)
	}
	defs := toolDefs()
	want := renderToolsDoc(defs)
	if !bytes.Equal(doc, want) {
		t.Fatalf("docs/TOOLS.md is out of date; run go run ./cmd/gendocs")
	}
	if got := strings.Count(string(doc), "### `"); got != len(defs) {
		t.Fatalf("heading count = %d, want %d", got, len(defs))
	}
	for _, def := range defs {
		heading := "### `" + def.Name + "`"
		if got := strings.Count(string(doc), heading); got != 1 {
			t.Errorf("tool %q heading count = %d, want 1", def.Name, got)
		}
	}
}

func TestToolDocsDriftDetection(t *testing.T) {
	defs := toolDefs()
	base := renderToolsDoc(defs)

	removed := defs[1:]
	if err := checkToolsDoc(removed, base); err == nil || !strings.Contains(err.Error(), "navigate") {
		t.Fatalf("removed tool drift error = %v", err)
	}
	changed := make([]Tool, len(defs))
	copy(changed, defs)
	for i := range changed {
		if changed[i].Name == "snapshot" {
			changed[i].Description += " changed"
		}
	}
	if err := checkToolsDoc(changed, base); err == nil || !strings.Contains(err.Error(), "snapshot") {
		t.Fatalf("changed description drift error = %v", err)
	}
	added := append(append([]Tool{}, defs...), Tool{
		Name: "fake_tool", Title: "Fake", Description: "x",
		InputSchema: map[string]any{"type": "object"},
		Annotations: &ToolAnnotations{},
	})
	if err := checkToolsDoc(added, base); err == nil || !strings.Contains(err.Error(), `tool "fake_tool" missing from docs`) {
		t.Fatalf("added tool drift error = %v", err)
	}
}

func TestReadmeClientConfigs(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(data)
	for _, want := range []string{
		"go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest",
		"Requirements", "Install", "Claude", "Cursor", "Codex", "OpenCode",
	} {
		if !strings.Contains(readme, want) {
			t.Errorf("README missing %q", want)
		}
	}
	jsonRe := regexp.MustCompile("(?s)```json\\n(.*?)```")
	jsonBlocks := jsonRe.FindAllStringSubmatch(readme, -1)
	if len(jsonBlocks) < 3 {
		t.Fatalf("json blocks = %d, want >= 3", len(jsonBlocks))
	}
	mcpServersBlocks := 0
	hasOpenCodeMCP := false
	for _, block := range jsonBlocks {
		var v map[string]any
		if err := json.Unmarshal([]byte(block[1]), &v); err != nil {
			t.Fatalf("README json block invalid: %v\n%s", err, block[1])
		}
		if _, ok := v["mcpServers"]; ok {
			mcpServersBlocks++
		}
		if _, ok := v["mcp"]; ok {
			hasOpenCodeMCP = true
		}
	}
	if mcpServersBlocks < 2 || !hasOpenCodeMCP {
		t.Fatalf("README config blocks: mcpServers=%d opencode.mcp=%v", mcpServersBlocks, hasOpenCodeMCP)
	}
	tomlRe := regexp.MustCompile("(?s)```toml\\n(.*?)```")
	tomlBlocks := tomlRe.FindAllStringSubmatch(readme, -1)
	foundToml := false
	for _, block := range tomlBlocks {
		if strings.Contains(block[1], "[mcp_servers.kite]") && strings.Contains(block[1], "command =") {
			foundToml = true
		}
	}
	if !foundToml {
		t.Fatal("README missing Codex TOML [mcp_servers.kite] with command =")
	}
}

func TestReadmeFlagsMatchMain(t *testing.T) {
	mainSrc, err := os.ReadFile(filepath.Join("..", "..", "cmd", "kite-mcp", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	readmeData, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(readmeData)
	re := regexp.MustCompile(`flag\.(Bool|String|Int)\(\s*"([^"]+)"`)
	matches := re.FindAllStringSubmatch(string(mainSrc), -1)
	if len(matches) < 14 {
		t.Fatalf("parsed flags = %d, want >= 14", len(matches))
	}
	for _, m := range matches {
		if !strings.Contains(readme, "--"+m[2]) {
			t.Errorf("README missing flag --%s from main.go", m[2])
		}
	}
	if !strings.Contains(string(mainSrc), `"upload-root"`) || !strings.Contains(readme, "--upload-root") {
		t.Error("upload-root flag missing")
	}
	for _, want := range []string{
		"--human-input", "KITE_BROWSER", "KITE_LIGHTHOUSE", "--runtime-events", "--cdp", "tmp/",
		"--output-dir", "--allow-absolute-paths", "--overwrite", "--include-secrets",
	} {
		if !strings.Contains(readme, want) {
			t.Errorf("README missing %q", want)
		}
	}
	bareHuman := regexp.MustCompile(`--human($|[^\-])`)
	if bareHuman.MatchString(readme) {
		t.Error("README lists bare --human as a valid flag")
	}
	for _, stale := range []string{"kite_navigate", "kite_snapshot"} {
		if strings.Contains(readme, stale) {
			t.Errorf("README still mentions stale tool name %q", stale)
		}
	}
	defs := toolDefs()
	if !strings.Contains(readme, fmt.Sprintf("%d tool", len(defs))) {
		t.Errorf("README does not state current tool count %d", len(defs))
	}
}

func TestGendocsCLI(t *testing.T) {
	out := filepath.Join(t.TempDir(), "TOOLS.md")
	run := func(args ...string) error {
		cmd := exec.Command("go", append([]string{"run", "./cmd/gendocs"}, args...)...)
		cmd.Dir = filepath.Join("..", "..")
		outBytes, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%v: %s", err, outBytes)
		}
		return nil
	}
	if err := run("-out", out); err != nil {
		t.Fatal(err)
	}
	if err := run("-check", "-out", out); err != nil {
		t.Fatalf("fresh docs should pass -check: %v", err)
	}
	f, err := os.OpenFile(out, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\nx")
	_ = f.Close()
	if err := run("-check", "-out", out); err == nil {
		t.Fatal("-check should fail when docs changed")
	}
}
