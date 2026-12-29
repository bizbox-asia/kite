# Using Existing Installed Browser Profiles

> [English](EXISTING_PROFILES.md) | [Tiếng Việt](EXISTING_PROFILES.vi.md)

Kite can discover and reuse existing Chromium-family browser profiles (Google Chrome, Microsoft Edge, Brave, Chromium) so automated workflows can start from your existing cookies, storage, and preferences—either by cloning a profile safely or launching it directly.

---

## 1. Go SDK (`pkg/kite`)

### Discover installed profiles

```go
profiles, err := kite.DiscoverInstalledProfiles()
if err != nil {
    log.Fatal(err)
}
for _, p := range profiles {
    fmt.Printf("%s | %s (%s) | active=%v | %s\n",
        p.Browser, p.ProfileDir, p.DisplayName, p.Active, p.UserDataDir)
}
```

### Launch using an installed profile (recommended: cloned)

```go
b, err := kite.Launch(ctx,
    kite.WithInstalledProfile("chrome", "Profile 1"), // matches ProfileDir or DisplayName
    kite.WithCloneProfile(true),                      // avoids SingletonLock & keeps original untouched
    kite.WithHeadless(true),
)
```

### Launch using an explicit `UserDataDir` + `ProfileDirectory`

```go
b, err := kite.Launch(ctx,
    kite.WithUserDataDir(`C:\Users\you\AppData\Local\Google\Chrome\User Data`),
    kite.WithProfileDirectory("Profile 1"),
    kite.WithCloneProfile(true),
)
```

- `WithCloneProfile(true)` copies `Local State` and the selected profile subdirectory into a temporary Kite directory (skipping lock files and browser caches) and removes the temporary clone when `b.Close()` runs (unless `WithKeepProfile(true)` is set).
- `WithCloneProfile(false)` (default) opens the directory directly; make sure the target browser is closed first so Chromium's `SingletonLock` does not conflict.

---

## 2. CLI (`kite-mcp`)

```bash
# Auto-discover Chrome "Profile 1" and clone it safely
kite-mcp --installed-browser chrome --profile-dir "Profile 1" --clone-profile

# Or specify an explicit user-data-dir + profile subdirectory
kite-mcp --user-data-dir "C:\Users\you\AppData\Local\Google\Chrome\User Data" --profile-dir "Default" --clone-profile
```

---

## 3. MCP `session` Tool

### List installed profiles on the host

```json
{
  "name": "session",
  "arguments": {
    "action": "list_installed_profiles"
  }
}
```

Returns `{ "profiles": [...], "count": N }` with `browser`, `user_data_dir`, `profile_dir`, `display_name`, `account`, and `active` (whether a lock file is present).

### Open a session with an installed profile

```json
{
  "name": "session",
  "arguments": {
    "action": "open",
    "id": "work-chrome",
    "installed_browser": "chrome",
    "profile_directory": "Work",
    "clone_profile": true
  }
}
```

- When `installed_browser` is set in MCP `session open`, `clone_profile` defaults to `true` unless explicitly passed as `false`.
- Pass either `profile_dir` (confined to `--profile-root`) or `installed_browser`, not both.
