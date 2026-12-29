package kite

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Geolocation is stored in a profile identity.
type Geolocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Accuracy  float64 `json:"accuracy,omitempty"`
}

// ProfileIdentity is the persistent identity bundle stored at
// <user-data-dir>/kite-profile.json.
type ProfileIdentity struct {
	Version             int               `json:"version"`
	ProfileID           string            `json:"profileId"`
	CreatedAt           string            `json:"createdAt"`
	Proxy               string            `json:"proxy,omitempty"`
	Timezone            string            `json:"timezone,omitempty"`
	Locale              string            `json:"locale,omitempty"`
	AcceptLanguage      string            `json:"acceptLanguage,omitempty"`
	UserAgent           string            `json:"userAgent,omitempty"`
	Geolocation         *Geolocation      `json:"geolocation,omitempty"`
	Permissions         []string          `json:"permissions,omitempty"`
	FingerprintSeed     string            `json:"fingerprintSeed,omitempty"`
	WindowSize          string            `json:"windowSize,omitempty"`
	Viewport            string            `json:"viewport,omitempty"`
	DPR                 float64           `json:"dpr,omitempty"`
	HardwareConcurrency int               `json:"hardwareConcurrency,omitempty"`
	Headers             map[string]string `json:"headers,omitempty"`
	ExpectedExitIP      string            `json:"expectedExitIP,omitempty"`
	Warmup              []string          `json:"warmup,omitempty"`
	LastUsed            string            `json:"lastUsed,omitempty"`
}

const profileFileName = "kite-profile.json"

// ReadProfileIdentity reads <dir>/kite-profile.json.
func ReadProfileIdentity(dir string) (ProfileIdentity, error) {
	path := filepath.Join(dir, profileFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return ProfileIdentity{}, err
	}
	var id ProfileIdentity
	if err := json.Unmarshal(data, &id); err != nil {
		return ProfileIdentity{}, fmt.Errorf("read profile %s: %w", path, err)
	}
	if id.Version != 1 {
		return ProfileIdentity{}, fmt.Errorf("unsupported profile version %d in %s", id.Version, path)
	}
	return id, nil
}

// WriteProfileIdentity atomically writes <dir>/kite-profile.json with mode
// 0600 (creating dir with mode 0700 if needed).
func WriteProfileIdentity(dir string, id ProfileIdentity) error {
	if dir == "" {
		return errors.New("profile: empty directory")
	}
	if id.Version == 0 {
		id.Version = 1
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(id, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic0600(filepath.Join(dir, profileFileName), data)
}

// RandomizeProfileIdentity populates unset fingerprint fields (seed, window
// size, hardware concurrency, DPR, User-Agent) with diverse, coherent values.
// When seed is empty, a cryptographically random seed is generated.
func RandomizeProfileIdentity(seed string, base ProfileIdentity) ProfileIdentity {
	if seed == "" {
		var buf [8]byte
		_, _ = rand.Read(buf[:])
		seed = fmt.Sprintf("%x", buf[:])
	}
	sum := sha256.Sum256([]byte(seed))
	pick := func(n int) int {
		v := binary.BigEndian.Uint64(sum[:8])
		// Mix index by rotating sum bytes for subsequent picks.
		sum = sha256.Sum256(sum[:])
		return int(v % uint64(n))
	}

	out := base
	if out.Version == 0 {
		out.Version = 1
	}
	if out.FingerprintSeed == "" {
		out.FingerprintSeed = fmt.Sprintf("%x", sum[:4])
	}
	if out.WindowSize == "" {
		sizes := []string{"1366,768", "1440,900", "1536,864", "1920,1080", "1280,800"}
		out.WindowSize = sizes[pick(len(sizes))]
	}
	if out.HardwareConcurrency == 0 {
		cores := []int{4, 8, 12, 16}
		out.HardwareConcurrency = cores[pick(len(cores))]
	}
	if out.DPR == 0 {
		dprs := []float64{1, 1, 2}
		out.DPR = dprs[pick(len(dprs))]
	}
	if out.UserAgent == "" {
		uas := []string{
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/133.0.0.0 Safari/537.36",
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/133.0.0.0 Safari/537.36",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36",
		}
		out.UserAgent = uas[pick(len(uas))]
	}
	return out
}

func checkProfileConflict(saved ProfileIdentity, cfg config) error {
	if cfg.identityOverride {
		return nil
	}
	check := func(name, savedVal, requested string) error {
		if requested != "" && requested != savedVal {
			return fmt.Errorf("profile conflict: %s %q in profile does not match requested %q", name, savedVal, requested)
		}
		return nil
	}
	if err := check("proxy", saved.Proxy, cfg.proxy); err != nil {
		return err
	}
	if err := check("timezone", saved.Timezone, cfg.timezone); err != nil {
		return err
	}
	if err := check("locale", saved.Locale, cfg.locale); err != nil {
		return err
	}
	if err := check("acceptLanguage", saved.AcceptLanguage, cfg.acceptLanguage); err != nil {
		return err
	}
	if err := check("userAgent", saved.UserAgent, cfg.userAgent); err != nil {
		return err
	}
	if cfg.viewportW > 0 || cfg.viewportH > 0 {
		if saved.Viewport != "" {
			want := fmt.Sprintf("%dx%d", cfg.viewportW, cfg.viewportH)
			if want != saved.Viewport {
				return fmt.Errorf("profile conflict: viewport %q in profile does not match requested %q", saved.Viewport, want)
			}
		}
	}
	return nil
}

// parseWindowSize parses a "W,H" (or "WxH") window size with sane bounds.
func parseWindowSize(s string) (int, int, bool) {
	raw := strings.ToLower(strings.TrimSpace(s))
	parts := strings.SplitN(raw, ",", 2)
	if len(parts) != 2 {
		parts = strings.SplitN(raw, "x", 2)
	}
	if len(parts) != 2 {
		return 0, 0, false
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || w < 100 || h < 100 || w > 10000 || h > 10000 {
		return 0, 0, false
	}
	return w, h, true
}

func hasString(ss []string, target string) bool {
	for _, s := range ss {
		if s == target {
			return true
		}
	}
	return false
}

func parseViewport(s string) (int, int, bool) {
	parts := strings.SplitN(strings.ToLower(strings.TrimSpace(s)), "x", 2)
	if len(parts) != 2 {
		return 0, 0, false
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}

// resolveProfileForLaunch applies an existing profile or creates one from
// explicit identity options. It returns the identity to update after a
// successful launch, or nil when no profile should be touched.
func resolveProfileForLaunch(cfg *config) (*ProfileIdentity, error) {
	if cfg.userDataDir == "" {
		return nil, nil
	}
	path := filepath.Join(cfg.userDataDir, profileFileName)
	id, err := ReadProfileIdentity(cfg.userDataDir)
	if err == nil {
		if err := checkProfileConflict(id, *cfg); err != nil {
			return nil, err
		}
		if cfg.proxy == "" {
			cfg.proxy = id.Proxy
		}
		if cfg.timezone == "" {
			cfg.timezone = id.Timezone
		}
		if cfg.locale == "" {
			cfg.locale = id.Locale
		}
		if cfg.acceptLanguage == "" {
			cfg.acceptLanguage = id.AcceptLanguage
		}
		if cfg.userAgent == "" {
			cfg.userAgent = id.UserAgent
		}
		if (cfg.viewportW == 0 || cfg.viewportH == 0) && id.Viewport != "" {
			if w, h, ok := parseViewport(id.Viewport); ok {
				cfg.viewportW, cfg.viewportH = w, h
			}
		}
		return &id, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	hasExplicit := cfg.proxy != "" || cfg.timezone != "" || cfg.locale != "" ||
		cfg.acceptLanguage != "" || cfg.userAgent != "" || cfg.viewportW > 0 || cfg.viewportH > 0
	if !hasExplicit {
		if cfg.identityOverride || cfg.useInstalledProfile || cfg.profileDir != "" {
			return nil, nil
		}
		return nil, fmt.Errorf("profile: %s is missing (kite-profile.json); pass explicit identity options or WithIdentityOverride(true)", path)
	}
	if cfg.useInstalledProfile {
		return nil, nil
	}
	now := time.Now().UTC()
	created := ProfileIdentity{
		Version:         1,
		ProfileID:       fmt.Sprintf("profile-%d", now.UnixNano()),
		CreatedAt:       now.Format(time.RFC3339Nano),
		Proxy:           cfg.proxy,
		Timezone:        cfg.timezone,
		Locale:          cfg.locale,
		AcceptLanguage:  cfg.acceptLanguage,
		UserAgent:       cfg.userAgent,
		FingerprintSeed: randomFingerprintSeed(),
	}
	if cfg.viewportW > 0 && cfg.viewportH > 0 {
		created.Viewport = fmt.Sprintf("%dx%d", cfg.viewportW, cfg.viewportH)
	}
	if err := WriteProfileIdentity(cfg.userDataDir, created); err != nil {
		return nil, err
	}
	return &created, nil
}

// LoadOrCreateProfile applies or creates the profile identity for dir using
// the same fail-closed rules as Launch. It is primarily useful for tests and
// tooling that wants to inspect the resolved identity before launching.
func LoadOrCreateProfile(dir string, cfg config) (ProfileIdentity, error) {
	cfg.userDataDir = dir
	id, err := resolveProfileForLaunch(&cfg)
	if err != nil {
		return ProfileIdentity{}, err
	}
	if id == nil {
		return ProfileIdentity{}, nil
	}
	return *id, nil
}
