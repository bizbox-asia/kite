package launcher

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDiscoverProfilesInDir_LocalStateAndFallback(t *testing.T) {
	root := t.TempDir()
	// 1. Local State with Default and Profile 1
	localState := `{
		"profile": {
			"info_cache": {
				"Default": {"name": "Personal", "user_name": "alice@example.com"},
				"Profile 1": {"name": "Work", "gaia_name": "Alice Work"}
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(root, "Local State"), []byte(localState), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"Default", "Profile 1", "Profile 2"} {
		dir := filepath.Join(root, p)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "Preferences"), []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Mark active lock
	if err := os.WriteFile(filepath.Join(root, "lockfile"), []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}

	profiles, err := DiscoverProfilesInDir("chrome", "/usr/bin/chrome", root)
	if err != nil {
		t.Fatalf("DiscoverProfilesInDir failed: %v", err)
	}
	if len(profiles) != 3 {
		t.Fatalf("expected 3 profiles (Default, Profile 1, Profile 2), got %d: %#v", len(profiles), profiles)
	}
	if profiles[0].ProfileDir != "Default" || profiles[0].DisplayName != "Personal" || profiles[0].Account != "alice@example.com" || !profiles[0].Active {
		t.Fatalf("unexpected Default profile: %#v", profiles[0])
	}
	if profiles[1].ProfileDir != "Profile 1" || profiles[1].DisplayName != "Work" || profiles[1].Account != "Alice Work" {
		t.Fatalf("unexpected Profile 1: %#v", profiles[1])
	}
	if profiles[2].ProfileDir != "Profile 2" {
		t.Fatalf("unexpected Profile 2 fallback: %#v", profiles[2])
	}
}

func TestCloneProfile_CopiesStateSkipsLocksAndCaches(t *testing.T) {
	srcRoot := t.TempDir()
	dstRoot := t.TempDir()

	if err := os.WriteFile(filepath.Join(srcRoot, "Local State"), []byte(`{"os_crypt":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	srcProf := filepath.Join(srcRoot, "Profile 1")
	if err := os.MkdirAll(filepath.Join(srcProf, "Network"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srcProf, "Cache"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcProf, "Preferences"), []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcProf, "Network", "Cookies"), []byte(`cookie-bytes`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcProf, "SingletonLock"), []byte(`locked`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcProf, "Cache", "blob.bin"), []byte(`cached`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := CloneProfile(srcRoot, "Profile 1", dstRoot); err != nil {
		t.Fatalf("CloneProfile failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstRoot, "Local State")); err != nil {
		t.Fatalf("expected Local State copied: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dstRoot, "Profile 1", "Network", "Cookies")); err != nil || string(b) != "cookie-bytes" {
		t.Fatalf("expected Cookies copied, err=%v got=%q", err, string(b))
	}
	if _, err := os.Stat(filepath.Join(dstRoot, "Profile 1", "SingletonLock")); !os.IsNotExist(err) {
		t.Fatalf("expected SingletonLock skipped, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dstRoot, "Profile 1", "Cache", "blob.bin")); !os.IsNotExist(err) {
		t.Fatalf("expected Cache skipped, err=%v", err)
	}
	// Traversal rejection
	if err := CloneProfile(srcRoot, "../evil", dstRoot); err == nil {
		t.Fatal("expected traversal profileDir to fail")
	}
}

func TestLaunchArgs_ProfileDirectory(t *testing.T) {
	args := launchArgs(Options{ProfileDir: "Profile 1"}, "/tmp/ud", 0)
	if !slices.Contains(args, "--profile-directory=Profile 1") {
		t.Fatalf("expected --profile-directory=Profile 1 in args, got %v", args)
	}
	if err := ValidateExtraArgs([]string{"--profile-directory=Default"}, false); err == nil || !strings.Contains(err.Error(), "unsafe browser flag") {
		t.Fatalf("expected --profile-directory rejected in ExtraArgs when allowUnsafe=false, got %v", err)
	}
}
