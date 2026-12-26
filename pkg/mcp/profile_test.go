package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func TestMCPProfileTools(t *testing.T) {
	outputRoot := t.TempDir()
	parent := t.TempDir()
	h, _ := newHarnessWith(t, Options{OutputDir: outputRoot, ProfileRoot: parent, AllowAbsolutePaths: true})
	defer h.stop()
	h.initialize()

	dir := filepath.Join(parent, "ny-shop")
	const ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36"
	callOKText(t, h, 1, "profile_create", map[string]any{
		"dir":             dir,
		"timezone":        "America/New_York",
		"locale":          "en-US",
		"accept_language": "en-US,en;q=0.9",
		"proxy":           "http://127.0.0.1:8888",
		"user_agent":      ua,
	})
	profilePath := filepath.Join(dir, "kite-profile.json")
	st, err := os.Stat(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("profile mode = %o, want 600", st.Mode().Perm())
	}
	data, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	var created kite.ProfileIdentity
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}
	if created.Version != 1 || created.ProfileID == "" || created.CreatedAt == "" ||
		created.Timezone != "America/New_York" || created.Locale != "en-US" ||
		created.AcceptLanguage != "en-US,en;q=0.9" || created.Proxy != "http://127.0.0.1:8888" ||
		created.UserAgent != ua {
		t.Fatalf("created profile = %+v", created)
	}

	showText := callOKText(t, h, 2, "profile_show", map[string]any{"dir": dir})
	var shown kite.ProfileIdentity
	if err := json.Unmarshal([]byte(showText), &shown); err != nil {
		t.Fatalf("profile_show json: %v (%s)", err, showText)
	}
	if shown.Timezone != "America/New_York" || shown.Locale != "en-US" || shown.UserAgent != ua {
		t.Fatalf("shown profile = %+v", shown)
	}

	listText := callOKText(t, h, 3, "profile_list", map[string]any{"root": parent})
	var listed []struct {
		ProfileID string `json:"profileId"`
		Dir       string `json:"dir"`
		Timezone  string `json:"timezone"`
		Locale    string `json:"locale"`
		Proxy     string `json:"proxy"`
	}
	if err := json.Unmarshal([]byte(listText), &listed); err != nil {
		t.Fatalf("profile_list json: %v (%s)", err, listText)
	}
	found := false
	for _, entry := range listed {
		if entry.ProfileID == created.ProfileID && entry.Dir == dir {
			found = true
		}
	}
	if !found {
		t.Fatalf("profile_list = %s, want profileId=%s dir=%s", listText, created.ProfileID, dir)
	}

	exportText := callOKText(t, h, 4, "profile_export", map[string]any{"dir": dir, "out": "profile.json"})
	if !strings.Contains(exportText, "Exported profile to") {
		t.Fatalf("profile_export text = %q", exportText)
	}
	exported, err := os.ReadFile(filepath.Join(outputRoot, "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var exportedID kite.ProfileIdentity
	if err := json.Unmarshal(exported, &exportedID); err != nil {
		t.Fatal(err)
	}
	if exportedID.ProfileID != created.ProfileID || exportedID.Timezone != "America/New_York" || exportedID.UserAgent != ua {
		t.Fatalf("exported profile = %+v", exportedID)
	}
	callErrorText(t, h, 5, "profile_export", map[string]any{"dir": dir, "out": "../escape.json"})
	if _, err := os.Stat(filepath.Join(filepath.Dir(outputRoot), "escape.json")); !os.IsNotExist(err) {
		t.Fatalf("escape export created file: %v", err)
	}
}
