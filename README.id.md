<div align="center">

<img src="docs/assets/kite-hero.jpg" alt="Kite — Otomasi Browser Go & Server MCP 61 Alat" width="760" />

# Kite

**Core otomasi browser Go berkecepatan tinggi dan server MCP 61-tool yang dibangun langsung di atas Chrome DevTools Protocol (CDP).**

*Terbang mengikuti sinyal halaman — tanpa runtime Node.js, tanpa sleep buta.*

[![Go](https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat&logo=go&logoColor=white)](go.mod) [![License](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-orange?style=flat)](LICENSE) [![MCP](https://img.shields.io/badge/MCP-61_tools-8A2BE2?style=flat)](#ringkasan-61-tool-mcp) [![OS](https://img.shields.io/badge/OS-Win%20%7C%20macOS%20%7C%20Linux-lightgrey?style=flat)](#persyaratan) [![CDP](https://img.shields.io/badge/CDP-Chromium_Family-4285F4?style=flat)](#persyaratan)

[Mengapa Kite](#-mengapa-kite) · [Benchmark](#-benchmark) · [Kemampuan Inti](#-kemampuan-inti) · [Mulai Cepat](#-mulai-cepat) · [Doctor](#-doctor) · [Setup MCP](#-konfigurasi-klien-mcp) · [Go SDK](#-go-sdk) · [61 Tool MCP](#-ringkasan-61-tool-mcp)

[English](README.md) · [Tiếng Việt](README.vi.md) · [简体中文](README.zh-CN.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · **Bahasa Indonesia** · [Español](README.es.md) · [Français](README.fr.md) · [Deutsch](README.de.md) · [Português](README.pt-BR.md) · [Русский](README.ru.md)

</div>

---

## Mengapa Kite?

Satu binary Go statis yang berbicara **WebSocket atau Pipe CDP** langsung ke Chromium — dirancang untuk AI agent dan otomasi siluman berlatensi rendah:

- **Anti-detect & `--human-input` bawaan** — domain `Runtime` nonaktif secara default (menghindari kebocoran `Runtime.enable`), UA-CH & `navigator.platform` yang koheren, perlindungan kebocoran WebRTC pada proxy, profil `kite-profile.json` fail-closed, serta opsi lintasan mouse *cubic-eased* & ritme ketikan manusiawi.
- **Lebih cepat dari stack Rust & Node.js** — **3,99×** lebih cepat end-to-end (**37,30×** lebih cepat membaca halaman) dibanding BrowserOS neo (Rust) pada halaman GitHub nyata, berkat cache snapshot sisi Go dan eksekusi batch CDP (`EvalBatch`).
- **DOM settle tanpa tebak-tebakan** — memantau penghitung mutasi di dalam halaman alih-alih `sleep` tetap, dipadukan dengan `act` satu panggilan (aksi → settle → verifikasi → diff).
- **Agent-first & hemat token** — `read`/`snapshot` dengan paginasi, pemangkasan elemen tersembunyi, dan 61 tool MCP beranotasi yang berbagi satu core Go.
- **Tanpa beban Node.js** — hanya 1 dependensi eksternal Go (`gorilla/websocket`), isolasi path `os.Root` yang ketat, dan mode attach non-destruktif.

---

## Benchmark

<div align="center">

<img src="docs/assets/kite-architecture.jpg" alt="Arsitektur & Benchmark Performa Kite" width="760" />

</div>

### Kite (Go) vs BrowserOS neo (Rust) — Benchmark MCP Nyata

<div align="center">

<img src="docs/assets/kite-vs-browseros.jpg" alt="Benchmark Kite (Go) vs BrowserOS neo (Rust)" width="760" />

</div>

**Perbandingan adil pada satu tab yang sama**: pada **15 repositori GitHub live** (30 langkah: `navigate`/`goto` + `read` halaman penuh, 1 pass, 0 error di kedua engine), Kite (Go) mengungguli BrowserOS neo (Rust) di setiap tahap — **navigasi 2,88× lebih cepat**, **ekstraksi 37,30× lebih cepat** (median **45 ms** vs **1.642 ms**), dan **total 3,99× lebih cepat**:

| Metrik | Kite (Go) | BrowserOS neo (Rust) | Selisih |
| :--- | ---: | ---: | :--- |
| **Baca Halaman Penuh (total 15 halaman)** | **797 ms** | 29.728 ms | **37,30× lebih cepat** |
| **Rata-rata Baca / halaman** | **53,1 ms** (median 45 ms) | 1.981,9 ms (median 1.642 ms) | **37,30× lebih cepat** |
| **Nav / Goto (total 15 halaman)** | **23.911 ms** | 68.897 ms | **2,88× lebih cepat** |
| **Total End-to-End (30 langkah)** | **24,72 s** | 98,63 s | **3,99× lebih cepat** |
| **Rata-rata Total / halaman** | **1,65 s** (median 1,48 s) | 6,58 s (median 6,51 s) | **3,99× lebih cepat** |

*Catatan metodologi: Kedua engine menggunakan ulang 1 tab tunggal (`navigate`/`goto` + `read`) pada 15 URL yang persis sama; pengukuran satu kali di internet nyata.*

<div align="center">

<img src="docs/assets/kite-vs-browseros-full.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) Full Benchmark" width="760" />

</div>

### Mikrobenchmark & Obstacle Course

Diukur di Windows 10 (2× Intel Xeon E5-2697 v2, 24 core / 48 logical), Go 1.27.5, Chrome headless 159.0.8154.113, fixture lokal `httptest` (lebih rendah lebih baik). Detail lengkap dan perintah reproduksi ada di [`docs/BENCHMARK.md`](docs/BENCHMARK.md) ([Tiếng Việt](docs/BENCHMARK.vi.md)).

| Operasi | Kite | Pembanding | Percepatan |
| :--- | ---: | ---: | :--- |
| `GetAttribute` (cache hit) | **64,58 ns** | Live CDP: 609,23 µs | **9.434×** |
| `EvalBatch` (n=1000, 1 roundtrip) | **7,41 ms** | 1.000 `Eval` berurutan: 520,92 ms | **70,31×** |
| `Find` (snapshot cache) | **9,0 µs** | — | — |
| `Grep` (snapshot cache) | **9,5 µs** | Content grep: 0,95 ms | **100×** |
| `Snapshot` (500 tautan) | **14,09 ms** | `AXTree` (500 tautan): 199,70 ms | **14,17×** |
| `Read` (longread / 500 tautan) | **1,39 ms** / **8,08 ms** | — | — |
| `Navigate` (settle default vs no-settle) | **190,89 ms** | No-settle: 102,43 ms | — |
| MCP `ping` (JSON-RPC stdio) | **29,6 µs** | — | — |
| 33-stage obstacle course (median) | **136,1 ms** (32,3 ms no-settle) | Playwright settle: 153,9 ms | **1,13×** |

---

## Kemampuan Inti

- **`read` & `snapshot` hemat token** — `offset`, `max_chars`, `max_inline`, `save_to`, serta pemangkasan visibilitas (`<details>` tertutup, `display:none`, `visibility:hidden`, `content-visibility:hidden`).
- **Actionability & `wait` komposabel** — hit-test oklusi (`pointer-events`/`inert`) sebelum klik; `wait` gabungan AND (`enabled`, `editable`, `checked`, `stable`, `url`, `networkIdle`, JS kustom).
- **Iframe, Shadow DOM & mock route non-blocking** — ref stabil menembus Shadow DOM dan pohon frame (`snapshot {frame}`); `route` glob (`fulfill`/`abort`/`continue`, `delay_ms`).
- **Telemetri, audit & media** — ring buffer O(1) jaringan/konsol (`postData`, timing, redirect), tracing CDP, heap snapshot, Lighthouse, PDF, dan screencast MP4 (`ffmpeg`).
- **Aman secara default** — isolasi path `os.Root` (`0600`/`0700`), penyamaran password `[redacted]`, guardrail upload, dan mode attach yang tidak merusak tab pengguna.

---

## Persyaratan

- **Go 1.27.5+** (lihat [`go.mod`](go.mod))
- Browser berbasis Chromium: **Chrome**, **Brave**, **Edge**, atau **Chromium** (terdeteksi otomatis, atau atur `KITE_BROWSER`)
- Opsional: `lighthouse` (untuk `lighthouse_audit`), `ffmpeg` (untuk `screencast_stop` dengan `video: true`; atur via `KITE_FFMPEG` & `KITE_FFMPEG_ENCODER`)

---

## Mulai Cepat

### Instalasi Satu Baris (Direkomendasikan)

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
```

Skrip menginstal `kite-mcp` dari GitHub Releases (atau fallback build Go), mengatur `PATH`, dan menjalankan `kite-mcp doctor`.

### Pengaturan Cepat untuk AI Agent

Daftarkan `kite` langsung via CLI:

```bash
# Claude Code
claude mcp add kite -- npx -y @bizbox/kite-mcp --headless

# Codex CLI
codex mcp add kite -- npx -y @bizbox/kite-mcp --headless
```

Atau tempel prompt ini ke **Claude Code, Cursor, OpenCode, Codex, atau Antigravity**:

```text
Instal kite-mcp dari GitHub (`curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh` di Linux/macOS, atau `irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex` di Windows), jalankan `kite-mcp doctor --json` untuk memeriksa browser/profil, lalu tambahkan `kite` (`kite-mcp --headless`) ke konfigurasi klien MCP saya.
```

### Instal dengan Go / Build dari Source

```bash
go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest
```

Atau build dari source:

```bash
go build -o bin/kite-mcp ./cmd/kite-mcp
```

Jalankan diagnosa & smoke test headless:

```bash
kite-mcp doctor
```

Uji cepat server stdio JSON-RPC:

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"initialize"}' | kite-mcp
```

---

## Doctor

`kite-mcp doctor` memeriksa dan memperbaiki secara aman: penemuan browser / keterjangkauan `--cdp`, validasi konflik profil `kite-profile.json`, izin direktori `--output-dir` / `--upload-root` (`0700`/`0600`), pembersihan profil sementara lama, serta smoke test `1 + 1` di browser headless.

---

## Konfigurasi Klien MCP

`kite-mcp` berkomunikasi via JSON-RPC 2.0 melalui `stdin`/`stdout` (semua log diagnostik dikirim ke `stderr`).

<details open>
<summary><strong>Claude Desktop</strong></summary>

```json
{
  "mcpServers": {
    "kite": {
      "command": "npx",
      "args": ["-y", "@bizbox/kite-mcp", "--headless"]
    }
  }
}
```

</details>

<details>
<summary><strong>Cursor</strong></summary>

```json
{
  "mcpServers": {
    "kite": {
      "command": "npx",
      "args": ["-y", "@bizbox/kite-mcp", "--headless", "--runtime-events"]
    }
  }
}
```

</details>

<details>
<summary><strong>Codex CLI</strong></summary>

```toml
[mcp_servers.kite]
command = "npx"
args = ["-y", "@bizbox/kite-mcp", "--headless"]
```

</details>

<details>
<summary><strong>OpenCode</strong></summary>

```json
{
  "mcp": {
    "kite": {
      "type": "local",
      "command": ["npx", "-y", "@bizbox/kite-mcp", "--headless"]
    }
  }
}
```

</details>

---

## Go SDK

Gunakan `github.com/bizbox-asia/kite/pkg/kite` langsung di aplikasi Go:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/bizbox-asia/kite/pkg/kite"
)

func main() {
	ctx := context.Background()
	b, err := kite.Launch(ctx, kite.WithHeadless(true), kite.WithNoSandbox(true))
	if err != nil {
		log.Fatal(err)
	}
	defer b.Close()

	p, err := b.Page(ctx, "https://example.com")
	if err != nil {
		log.Fatal(err)
	}

	title, err := p.Eval(ctx, "document.title")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Title:", title.String())

	snap, err := p.Snapshot(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(snap.String())
}
```

Attach ke browser yang sedang berjalan tanpa mengganggu tab pengguna:

```go
b, err := kite.Connect(ctx, "ws://127.0.0.1:9222/devtools/browser/<id>")
```

---

## Ringkasan 61 Tool MCP

Kite menyediakan **61 tool MCP** dengan skema JSON dan anotasi lengkap. Lihat referensi lengkap di [`docs/TOOLS.md`](docs/TOOLS.md).

| Kategori | Tool |
| :--- | :--- |
| **Navigasi & Tab** | `navigate`, `go_back`, `go_forward`, `reload`, `tabs`, `close_browser`, `resize` |
| **Observasi & Ekstraksi** | `snapshot`, `read`, `find`, `grep`, `evaluate`, `get_attribute`, `get_css_styles`, `list_frames`, `get_html`, `list_console_messages` |
| **Interaksi & Form** | `click`, `fill`, `fill_form`, `act`, `press_key`, `key_down`, `key_up`, `mouse`, `hover`, `select_option`, `scroll`, `drag`, `handle_dialog`, `upload_file`, `drop` |
| **Tunggu & Asersi** | `wait`, `expect` |
| **Storage & State** | `get_cookies`, `set_cookies`, `clear_cookies`, `local_storage`, `session_storage`, `save_state`, `load_state` |
| **Jaringan & Performa** | `route`, `unroute`, `list_routes`, `list_network_requests`, `get_network_request`, `trace_start`, `trace_stop`, `trace_analyze`, `trace_export`, `lighthouse_audit`, `heap_snapshot` |
| **Media & Tangkapan** | `screenshot`, `pdf`, `screencast_start`, `screencast_stop` |
| **Emulasi & Profil** | `emulate`, `profile_create`, `profile_show`, `profile_export`, `profile_list` |

---

## Keamanan & Isolasi Path

<div align="center">

<img src="docs/assets/kite-stealth-security.jpg" alt="Dibangun untuk Otomasi Siluman & Zero-Trust" width="760" />

</div>

- **Isolasi filesystem (`os.Root`)**: Semua baca/tulis file MCP dibatasi di `--output-dir` (default `<cwd>/tmp/`), menolak traversal `..` dan symlink escape.
- **Izin minimal**: File baru bermode `0600`; direktori baru bermode `0700`.
- **Guardrail upload**: `upload_file` dan `drop` hanya menerima file reguler di dalam `--upload-root` (maks 20 file, 10 MiB/file) serta memblokir nama sensitif (`id_rsa`, `.env`, `Login Data`, `Cookies`, `*.pem`).
- **Penyamaran rahasia**: Input password disamarkan menjadi `[redacted]` kecuali `--include-secrets` diaktifkan.

---

## Dokumentasi

- [`docs/BENCHMARK.md`](docs/BENCHMARK.md) ([Tiếng Việt](docs/BENCHMARK.vi.md)) — hasil benchmark lengkap dan perintah reproduksi
- [`docs/TOOLS.md`](docs/TOOLS.md) — referensi 61 tool MCP (`go run ./cmd/gendocs`)
- [`docs/CHANGELOG.md`](docs/CHANGELOG.md) — riwayat rilis
- [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md) ([Tiếng Việt](docs/CONTRIBUTING.vi.md)) — panduan kontribusi
- [`examples/README.md`](examples/README.md) ([Tiếng Việt](examples/README.vi.md)) — contoh Go SDK siap pakai

---

## Proyek Terkait

Bagian dari ekosistem open-source [Bizbox.asia](https://github.com/bizbox-asia):

- **[a2a](https://a2a.bizbox.asia)** — *"Your agents, on every machine."* Binary Rust tunggal ~4 MB yang menghubungkan OpenCode, Antigravity, Claude Code, Codex, dan Gemini lintas mesin melalui standar A2A + jembatan MCP tanpa buka port atau VPN.
- **[box-adb](https://github.com/bizbox-asia/box-adb)** — Klien ADB yang ditulis ulang dalam Rust, hingga **823× lebih cepat**, dengan ~30 tool MCP untuk otomasi perangkat Android.
- **[boxscan](https://github.com/bizbox-asia/boxscan)** — Penganalisis penggunaan disk lintas platform & TUI interaktif berbasis Go (alternatif `ncdu`).

---

## Lisensi

Dirilis di bawah [PolyForm Noncommercial License 1.0.0](LICENSE). Copyright © 2026 [Bizbox.asia](https://bizbox.asia).
