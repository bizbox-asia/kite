package kite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCIWorkflowStructure(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"push:", "pull_request:",
		"gofmt -l .", "go vet ./...", "go mod tidy -diff",
		"windows-latest", "ubuntu-latest", "macos-latest",
		"npm install -g lighthouse", "ffmpeg",
		"go test ./... -count=1 -timeout 10m",
		"go test ./pkg/mcp/ -v -count=1",
		"go test -race ./... -count=1 -timeout 20m",
		"GOOS", "linux", "darwin", "windows",
		"go-version: '1.27.x'",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("ci.yml missing %q", want)
		}
	}
	if !strings.Contains(text, `test -z "$(gofmt -l .)"`) && !strings.Contains(text, "test ! -s") {
		t.Error("gofmt step must fail when gofmt -l . prints files")
	}
	if strings.Contains(text, "cmd.exe") {
		t.Error("ci.yml should not mention cmd.exe")
	}
}
