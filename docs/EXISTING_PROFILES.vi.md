# Sử dụng Profile Trình duyệt Có sẵn

> [English](EXISTING_PROFILES.md) | [Tiếng Việt](EXISTING_PROFILES.vi.md)

Kite hỗ trợ quét và sử dụng lại các profile trình duyệt nhân Chromium đã cài sẵn trên máy (Google Chrome, Microsoft Edge, Brave, Chromium) để tận dụng cookie, phiên đăng nhập và thiết lập có sẵn — thông qua cơ chế nhân bản an toàn (clone) hoặc mở trực tiếp.

---

## 1. Go SDK (`pkg/kite`)

### Quét danh sách profile đã cài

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

### Khởi chạy với profile có sẵn (khuyên dùng: clone)

```go
b, err := kite.Launch(ctx,
    kite.WithInstalledProfile("chrome", "Profile 1"), // khớp theo ProfileDir hoặc DisplayName
    kite.WithCloneProfile(true),                      // tránh xung đột SingletonLock & giữ nguyên profile gốc
    kite.WithHeadless(true),
)
```

### Khởi chạy với `UserDataDir` + `ProfileDirectory` chỉ định

```go
b, err := kite.Launch(ctx,
    kite.WithUserDataDir(`C:\Users\you\AppData\Local\Google\Chrome\User Data`),
    kite.WithProfileDirectory("Profile 1"),
    kite.WithCloneProfile(true),
)
```

- `WithCloneProfile(true)` sao chép `Local State` và thư mục profile con sang một thư mục tạm của Kite (bỏ qua các file khóa `Singleton*`/`lockfile` và cache nặng) và tự động xóa khi gọi `b.Close()` (trừ khi bật `WithKeepProfile(true)`).
- `WithCloneProfile(false)` (mặc định) mở trực tiếp thư mục gốc; cần đóng trình duyệt chính trước để tránh xung đột `SingletonLock` của Chromium.

---

## 2. CLI (`kite-mcp`)

```bash
# Tự tìm profile "Profile 1" của Chrome và clone an toàn
kite-mcp --installed-browser chrome --profile-dir "Profile 1" --clone-profile

# Hoặc chỉ định rõ user-data-dir + thư mục profile con
kite-mcp --user-data-dir "C:\Users\you\AppData\Local\Google\Chrome\User Data" --profile-dir "Default" --clone-profile
```

---

## 3. MCP Tool `session`

### Liệt kê các profile đã cài trên máy

```json
{
  "name": "session",
  "arguments": {
    "action": "list_installed_profiles"
  }
}
```

Trả về `{ "profiles": [...], "count": N }` gồm `browser`, `user_data_dir`, `profile_dir`, `display_name`, `account`, và `active` (trạng thái đang mở/khóa).

### Mở session bằng profile có sẵn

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

- Khi truyền `installed_browser` trong MCP `session open`, `clone_profile` mặc định là `true` (trừ khi truyền rõ `false`).
- Chỉ truyền một trong hai: `profile_dir` (giới hạn trong `--profile-root`) hoặc `installed_browser`.
