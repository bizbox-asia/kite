package kite

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/internal/launcher"
)

func TestCIWorkflowStructure(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"push:", "pull_request:",
		"permissions:", "contents: read",
		"gofmt -l .", "go vet ./...", "go mod tidy -diff", "gendocs -check",
		"govulncheck ./...",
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

func TestReleaseWorkflowStructure(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"govulncheck ./...",
		"go vet ./...",
		"go test -short ./... -count=1",
		"needs: verify",
		`VERSION="${TAG#v}" make cross`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("release.yml missing %q", want)
		}
	}
}

func TestCIRequiredBinaries(t *testing.T) {
	if os.Getenv("KITE_REQUIRE_CHROME") == "1" {
		if _, ok := launcher.LookPath(); !ok {
			t.Fatal("KITE_REQUIRE_CHROME=1 but no Chromium binary found")
		}
	}
	if os.Getenv("KITE_REQUIRE_LIGHTHOUSE") == "1" {
		if _, err := exec.LookPath("lighthouse"); err != nil {
			t.Fatalf("KITE_REQUIRE_LIGHTHOUSE=1 but lighthouse not in PATH: %v", err)
		}
	}
	if os.Getenv("KITE_REQUIRE_FFMPEG") == "1" {
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			t.Fatalf("KITE_REQUIRE_FFMPEG=1 but ffmpeg not in PATH: %v", err)
		}
	}
}
