package launcher

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// InstalledBrowserProfile describes one Chromium-family profile found on the host.
type InstalledBrowserProfile struct {
	Browser     string `json:"browser"`
	BinPath     string `json:"bin_path,omitempty"`
	UserDataDir string `json:"user_data_dir"`
	ProfileDir  string `json:"profile_dir"`
	DisplayName string `json:"display_name,omitempty"`
	Account     string `json:"account,omitempty"`
	Active      bool   `json:"active"`
}

// BrowserCandidate pairs a browser family name with its default user-data directory.
type BrowserCandidate struct {
	Browser     string
	UserDataDir string
	BinPaths    []string
}

// ValidateProfileDir checks that name is a safe single Chromium profile directory segment.
func ValidateProfileDir(name string) error {
	if name == "" {
		return nil
	}
	if strings.ContainsAny(name, `/\=:`+"\x00") || name == "." || name == ".." || strings.Contains(name, "..") {
		return fmt.Errorf("invalid profile_directory %q", name)
	}
	return nil
}

// BrowserUserDataCandidates returns standard Chromium-family user-data directories for the OS.
func BrowserUserDataCandidates(goos string, getenv func(string) string) []BrowserCandidate {
	if getenv == nil {
		getenv = os.Getenv
	}
	switch goos {
	case "windows":
		local := getenv("LOCALAPPDATA")
		if local == "" {
			return nil
		}
		pf := getenv("ProgramFiles")
		pf86 := getenv("ProgramFiles(x86)")
		var out []BrowserCandidate
		addWin := func(name, relData string, bins ...string) {
			out = append(out, BrowserCandidate{
				Browser:     name,
				UserDataDir: filepath.Join(local, relData),
				BinPaths:    bins,
			})
		}
		addWin("chrome", `Google\Chrome\User Data`,
			filepath.Join(pf, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(pf86, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(local, `Google\Chrome\Application\chrome.exe`),
		)
		addWin("edge", `Microsoft\Edge\User Data`,
			filepath.Join(pf, `Microsoft\Edge\Application\msedge.exe`),
			filepath.Join(pf86, `Microsoft\Edge\Application\msedge.exe`),
		)
		addWin("brave", `BraveSoftware\Brave-Browser\User Data`,
			filepath.Join(pf, `BraveSoftware\Brave-Browser\Application\brave.exe`),
			filepath.Join(local, `BraveSoftware\Brave-Browser\Application\brave.exe`),
		)
		addWin("chromium", `Chromium\User Data`,
			filepath.Join(local, `Chromium\Application\chrome.exe`),
		)
		return out
	case "darwin":
		home := getenv("HOME")
		if home == "" {
			return nil
		}
		appSup := filepath.Join(home, "Library", "Application Support")
		return []BrowserCandidate{
			{
				Browser:     "chrome",
				UserDataDir: filepath.Join(appSup, "Google", "Chrome"),
				BinPaths:    []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"},
			},
			{
				Browser:     "edge",
				UserDataDir: filepath.Join(appSup, "Microsoft Edge"),
				BinPaths:    []string{"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"},
			},
			{
				Browser:     "brave",
				UserDataDir: filepath.Join(appSup, "BraveSoftware", "Brave-Browser"),
				BinPaths:    []string{"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"},
			},
			{
				Browser:     "chromium",
				UserDataDir: filepath.Join(appSup, "Chromium"),
				BinPaths:    []string{"/Applications/Chromium.app/Contents/MacOS/Chromium"},
			},
		}
	default:
		cfg := getenv("XDG_CONFIG_HOME")
		if cfg == "" {
			if home := getenv("HOME"); home != "" {
				cfg = filepath.Join(home, ".config")
			}
		}
		if cfg == "" {
			return nil
		}
		return []BrowserCandidate{
			{Browser: "chrome", UserDataDir: filepath.Join(cfg, "google-chrome"), BinPaths: []string{"/usr/bin/google-chrome", "/usr/bin/google-chrome-stable"}},
			{Browser: "edge", UserDataDir: filepath.Join(cfg, "microsoft-edge"), BinPaths: []string{"/usr/bin/microsoft-edge", "/usr/bin/microsoft-edge-stable"}},
			{Browser: "brave", UserDataDir: filepath.Join(cfg, "BraveSoftware", "Brave-Browser"), BinPaths: []string{"/usr/bin/brave-browser"}},
			{Browser: "chromium", UserDataDir: filepath.Join(cfg, "chromium"), BinPaths: []string{"/usr/bin/chromium", "/usr/bin/chromium-browser"}},
		}
	}
}

// DiscoverInstalledProfiles scans standard browser user-data directories on this machine.
func DiscoverInstalledProfiles() ([]InstalledBrowserProfile, error) {
	var all []InstalledBrowserProfile
	for _, cand := range BrowserUserDataCandidates(runtime.GOOS, os.Getenv) {
		st, err := os.Stat(cand.UserDataDir)
		if err != nil || !st.IsDir() {
			continue
		}
		binPath := ""
		for _, bp := range cand.BinPaths {
			if bp != "" && isFile(bp) {
				binPath = bp
				break
			}
		}
		profs, err := DiscoverProfilesInDir(cand.Browser, binPath, cand.UserDataDir)
		if err != nil {
			continue
		}
		all = append(all, profs...)
	}
	return all, nil
}

// DiscoverProfilesInDir reads Local State and profile subdirectories under userDataDir.
func DiscoverProfilesInDir(browser, binPath, userDataDir string) ([]InstalledBrowserProfile, error) {
	st, err := os.Stat(userDataDir)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("user data dir %q is not a directory", userDataDir)
	}

	active := hasProfileLock(userDataDir)
	type metaInfo struct {
		Name     string `json:"name"`
		UserName string `json:"user_name"`
		GaiaName string `json:"gaia_name"`
	}
	infoMap := map[string]metaInfo{}
	if raw, err := os.ReadFile(filepath.Join(userDataDir, "Local State")); err == nil {
		var ls struct {
			Profile struct {
				InfoCache map[string]metaInfo `json:"info_cache"`
			} `json:"profile"`
		}
		if json.Unmarshal(raw, &ls) == nil && ls.Profile.InfoCache != nil {
			infoMap = ls.Profile.InfoCache
		}
	}

	seen := map[string]InstalledBrowserProfile{}
	for profDir, m := range infoMap {
		if ValidateProfileDir(profDir) != nil {
			continue
		}
		if st, err := os.Stat(filepath.Join(userDataDir, profDir)); err != nil || !st.IsDir() {
			continue
		}
		acct := m.UserName
		if acct == "" {
			acct = m.GaiaName
		}
		seen[profDir] = InstalledBrowserProfile{
			Browser:     browser,
			BinPath:     binPath,
			UserDataDir: userDataDir,
			ProfileDir:  profDir,
			DisplayName: m.Name,
			Account:     acct,
			Active:      active || hasProfileLock(filepath.Join(userDataDir, profDir)),
		}
	}

	entries, err := os.ReadDir(userDataDir)
	if err == nil {
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			name := ent.Name()
			if name != "Default" && !strings.HasPrefix(name, "Profile ") {
				continue
			}
			if _, ok := seen[name]; ok {
				continue
			}
			sub := filepath.Join(userDataDir, name)
			if !isFile(filepath.Join(sub, "Preferences")) && !isFile(filepath.Join(sub, "Cookies")) && !isFile(filepath.Join(sub, "Network", "Cookies")) {
				continue
			}
			seen[name] = InstalledBrowserProfile{
				Browser:     browser,
				BinPath:     binPath,
				UserDataDir: userDataDir,
				ProfileDir:  name,
				DisplayName: name,
				Active:      active || hasProfileLock(sub),
			}
		}
	}

	out := make([]InstalledBrowserProfile, 0, len(seen))
	for _, p := range seen {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ProfileDir == "Default" && out[j].ProfileDir != "Default" {
			return true
		}
		if out[j].ProfileDir == "Default" && out[i].ProfileDir != "Default" {
			return false
		}
		return out[i].ProfileDir < out[j].ProfileDir
	})
	return out, nil
}

// ResolveInstalledProfile finds an installed browser profile matching browser and profileDir (or display name).
func ResolveInstalledProfile(browser, profileDir string) (InstalledBrowserProfile, error) {
	all, err := DiscoverInstalledProfiles()
	if err != nil {
		return InstalledBrowserProfile{}, err
	}
	if len(all) == 0 {
		return InstalledBrowserProfile{}, fmt.Errorf("no installed Chromium browser profiles found")
	}
	wantBrowser := strings.ToLower(strings.TrimSpace(browser))
	wantProfile := strings.TrimSpace(profileDir)
	if wantProfile == "" {
		wantProfile = "Default"
	}
	for _, p := range all {
		if wantBrowser != "" && strings.ToLower(p.Browser) != wantBrowser {
			continue
		}
		if strings.EqualFold(p.ProfileDir, wantProfile) || (p.DisplayName != "" && strings.EqualFold(p.DisplayName, wantProfile)) {
			return p, nil
		}
	}
	if profileDir == "" {
		for _, p := range all {
			if wantBrowser == "" || strings.ToLower(p.Browser) == wantBrowser {
				return p, nil
			}
		}
	}
	return InstalledBrowserProfile{}, fmt.Errorf("installed profile not found (browser=%q, profile=%q)", browser, profileDir)
}

func hasProfileLock(dir string) bool {
	for _, name := range []string{"SingletonLock", "SingletonCookie", "SingletonSocket", "lockfile"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// CloneProfile copies Local State and the target profile subdirectory into dstUserDataDir,
// skipping lock files and large browser caches so it can run safely alongside an open browser.
func CloneProfile(srcUserDataDir, profileDir, dstUserDataDir string) error {
	if profileDir == "" {
		profileDir = "Default"
	}
	if err := ValidateProfileDir(profileDir); err != nil {
		return err
	}
	srcProf := filepath.Join(srcUserDataDir, profileDir)
	st, err := os.Stat(srcProf)
	if err != nil {
		return fmt.Errorf("clone profile %q: %w", srcProf, err)
	}
	if !st.IsDir() {
		return fmt.Errorf("clone profile %q: not a directory", srcProf)
	}
	if err := os.MkdirAll(dstUserDataDir, 0o700); err != nil {
		return err
	}
	if lsBytes, err := os.ReadFile(filepath.Join(srcUserDataDir, "Local State")); err == nil {
		if wErr := os.WriteFile(filepath.Join(dstUserDataDir, "Local State"), lsBytes, 0o600); wErr != nil {
			return wErr
		}
	}

	skipDirs := map[string]bool{
		"Cache":             true,
		"Code Cache":        true,
		"GPUCache":          true,
		"DawnCache":         true,
		"DawnGraphiteCache": true,
		"DawnWebGPUCache":   true,
		"GrShaderCache":     true,
		"ShaderCache":       true,
		"CacheStorage":      true,
		"Crashpad":          true,
	}

	dstProf := filepath.Join(dstUserDataDir, profileDir)
	return filepath.WalkDir(srcProf, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, err := filepath.Rel(srcProf, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dstProf, 0o700)
		}
		base := d.Name()
		if d.IsDir() {
			if skipDirs[base] {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dstProf, rel), 0o700)
		}
		if strings.HasPrefix(base, "Singleton") || base == "lockfile" || strings.HasSuffix(base, ".lock") || base == "LOCK" || base == "DevToolsActivePort" {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyFileBestEffort(path, filepath.Join(dstProf, rel))
	})
}

func copyFileBestEffort(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		// Locked SQLite/journal files in an open browser shouldn't abort non-essential files,
		// unless it's unreadable; skip gracefully.
		return nil
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
