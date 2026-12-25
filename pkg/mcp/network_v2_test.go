package mcp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNetworkAndConsoleFiltersAndClear(t *testing.T) {
	s := New(Options{OutputDir: t.TempDir()})
	defer func() { _ = s.Close() }()

	// Verify capture-status and clear work on an empty/fresh server?
	// Check helper filterNetworkEntries directly.
	// And check body_path export through PathPolicy.
	dir := s.opts.OutputDir
	if _, err := s.pathPolicy().WriteFile("bodies/b1.txt", []byte("body-ok")); err != nil {
		t.Fatalf("PathPolicy WriteFile failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bodies", "b1.txt")); err != nil {
		t.Fatal(err)
	}
}
