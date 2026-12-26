<div align="center">

<img src="docs/assets/kite-hero.jpg" alt="Kite — Go Browser-Automatisierung & 61-Tool MCP-Server" width="760" />

# Kite

**Hochperformanter Go Browser-Automatisierungs-Core und 61-Tool MCP-Server direkt auf dem Chrome DevTools Protocol (CDP).**

*Fliegt auf den eigenen Signalen der Seite — kein Node.js-Runtime, keine blinden Sleeps.*

[![Go](https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat&logo=go&logoColor=white)](go.mod) [![License](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-orange?style=flat)](LICENSE) [![MCP](https://img.shields.io/badge/MCP-61_tools-8A2BE2?style=flat)](#übersicht-der-61-mcp-tools) [![OS](https://img.shields.io/badge/OS-Win%20%7C%20macOS%20%7C%20Linux-lightgrey?style=flat)](#voraussetzungen) [![CDP](https://img.shields.io/badge/CDP-Chromium_Family-4285F4?style=flat)](#voraussetzungen)

[Warum Kite](#-warum-kite) · [Benchmarks](#-benchmarks) · [Funktionen](#-kernfunktionen) · [Schnellstart](#-schnellstart) · [Doctor](#-doctor) · [MCP Setup](#-mcp-client-konfiguration) · [Go SDK](#-go-sdk) · [61 MCP Tools](#-übersicht-der-61-mcp-tools)

[English](README.md) · [Tiếng Việt](README.vi.md) · [简体中文](README.zh-CN.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Bahasa Indonesia](README.id.md) · [Español](README.es.md) · [Français](README.fr.md) · **Deutsch** · [Português](README.pt-BR.md) · [Русский](README.ru.md)

</div>

---

## Warum Kite?

Ein einziges statisches Go-Binary, das über **WebSocket oder Pipe CDP** direkt mit Chromium spricht — entwickelt für KI-Agenten und latenzkritische Stealth-Automatisierung:

- **Integriertes Anti-Detect & `--human-input`** — `Runtime`-Domain standardmäßig aus (kein `Runtime.enable`-Leak), kohärente UA-CH & `navigator.platform`, WebRTC-Proxy-Leakschutz, Fail-Closed `kite-profile.json`-Profile sowie optionale *cubic-eased* Mausbahnen & menschliche Tippkadenz.
- **Schneller als Rust- & Node.js-Stacks** — **3,99×** schneller End-to-End (**37,30×** schneller beim Seitenlesen) als BrowserOS neo (Rust) auf echten GitHub-Seiten, dank Go-Snapshot-Cache & `EvalBatch`.
- **Adaptives DOM-Settle ohne Rätselraten** — überwacht In-Page-Mutationszähler statt fester `sleep`-Pausen, kombiniert mit `act` in einem Aufruf (Aktion → Settle → Verifikation → Diff).
- **Agent-First & Token-effizient** — paginiertes `read`/`snapshot`, Sichtbarkeits-Pruning und 61 annotierte MCP-Tools auf demselben Go-Core.
- **Kein Node.js-Ballast** — nur 1 externe Go-Abhängigkeit (`gorilla/websocket`), striktes `os.Root`-Confinement und nicht-destruktiver Attach-Modus.

---

## Benchmarks

<div align="center">

<img src="docs/assets/kite-architecture.jpg" alt="Kite Architektur & Performance-Benchmarks" width="760" />

</div>

### Kite (Go) vs BrowserOS neo (Rust) — Real-World MCP-Benchmark

<div align="center">

<img src="docs/assets/kite-vs-browseros.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) Benchmark" width="760" />

</div>

**Fairer Vergleich im selben Tab**: Über **15 Live-GitHub-Repositories** (30 Schritte: `navigate`/`goto` + vollständiges `read`, 1 Durchlauf, 0 Fehler) schlägt Kite (Go) BrowserOS neo (Rust) in jeder Phase — **2,88× schnellere Navigation**, **37,30× schnellere Extraktion** (Median **45 ms** vs **1.642 ms**) und **3,99× schneller End-to-End**:

| Metrik | Kite (Go) | BrowserOS neo (Rust) | Unterschied |
| :--- | ---: | ---: | :--- |
| **Full-Page Read (15 Seiten)** | **797 ms** | 29.728 ms | **37,30× schneller** |
| **Ø Read / Seite** | **53,1 ms** (Median 45 ms) | 1.981,9 ms (Median 1.642 ms) | **37,30× schneller** |
| **Nav / Goto (15 Seiten)** | **23.911 ms** | 68.897 ms | **2,88× schneller** |
| **End-to-End Gesamt (30 Schritte)** | **24,72 s** | 98,63 s | **3,99× schneller** |
| **Ø Gesamt / Seite** | **1,65 s** (Median 1,48 s) | 6,58 s (Median 6,51 s) | **3,99× schneller** |

*Methodik: Beide Engines nutzten 1 einzigen Tab wieder (`navigate`/`goto` + `read`) über dieselben 15 URLs; Einzelmessung im Live-Internet.*

<div align="center">

<img src="docs/assets/kite-vs-browseros-full.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) Full Benchmark" width="760" />

</div>

### Mikrobenchmarks & Obstacle Course

Gemessen unter Windows 10 (2× Intel Xeon E5-2697 v2, 24 Kerne / 48 Threads), Go 1.27.5, Headless Chrome 159.0.8154.113, lokale `httptest`-Fixtures (kleiner = besser). Details in [`docs/BENCHMARK.md`](docs/BENCHMARK.md) ([Tiếng Việt](docs/BENCHMARK.vi.md)).

| Operation | Kite | Vergleich | Faktor |
| :--- | ---: | ---: | :--- |
| `GetAttribute` (Cache-Hit) | **64,58 ns** | Live CDP: 609,23 µs | **9.434×** |
| `EvalBatch` (n=1000, 1 Roundtrip) | **7,41 ms** | 1.000 sequentielle `Eval`: 520,92 ms | **70,31×** |
| `Find` / `Grep` (Snapshot-Cache) | **9,0 µs** / **9,5 µs** | Content-Grep: 0,95 ms | **100×** |
| `Snapshot` (500 Links) | **14,09 ms** | `AXTree` (500 Links): 199,70 ms | **14,17×** |
| `Read` (Longread / 500 Links) | **1,39 ms** / **8,08 ms** | — | — |
| MCP `ping` (JSON-RPC stdio) | **29,6 µs** | — | — |
| 33-Stage Obstacle Course (Median) | **136,1 ms** (32,3 ms ohne Settle) | Playwright Settle: 153,9 ms | **1,13×** |

---

## Kernfunktionen

- **Token-effizientes `read` & `snapshot`** — `offset`, `max_chars`, `max_inline`, `save_to` und Sichtbarkeits-Pruning (`<details>`, `display:none`, `visibility:hidden`, `content-visibility:hidden`).
- **Actionability & komponierbare `wait`-Prädikate** — Okklusions-Hit-Test (`pointer-events`/`inert`) vor Klicks; AND-verknüpftes `wait` (`enabled`, `editable`, `checked`, `stable`, `url`, `networkIdle`, Custom-JS).
- **Iframes, Shadow DOM & Route-Mocking** — stabile Refs über Shadow DOM & Frame-Bäume (`snapshot {frame}`); Glob-`route` (`fulfill`/`abort`/`continue`, nicht-blockierendes `delay_ms`).
- **Telemetrie, Audits & Medien** — O(1) Netzwerk/Konsole-Ringpuffer, CDP-Tracing, Heap-Snapshots, Lighthouse, PDF & `ffmpeg` MP4-Screencasts.
- **Standardmäßig gehärtet** — `os.Root`-Pfad-Confinement (`0600`/`0700`), `[redacted]`-Passwortmaskierung, Upload-Guardrails & sicherer Attach-Modus.

---

## Voraussetzungen

- **Go 1.27.5+** (siehe [`go.mod`](go.mod))
- Chromium-Browser: **Chrome**, **Brave**, **Edge** oder **Chromium** (automatisch erkannt oder via `KITE_BROWSER`)
- Optional: `lighthouse` (`lighthouse_audit`), `ffmpeg` (`screencast_stop` mit `video: true`; `KITE_FFMPEG`, `KITE_FFMPEG_ENCODER`)

---

## Schnellstart

### Ein-Zeilen-Installation (Empfohlen)

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
```

Installiert `kite-mcp` aus GitHub Releases (oder Go-Source-Fallback), richtet `PATH` ein und startet `kite-mcp doctor`.

### Schnelleinrichtung für KI-Agenten

`kite` direkt per CLI registrieren:

```bash
# Claude Code
claude mcp add kite -- npx -y @bizbox/kite-mcp --headless

# Codex CLI
codex mcp add kite -- npx -y @bizbox/kite-mcp --headless
```

Oder diesen Prompt in **Claude Code, Cursor, OpenCode, Codex oder Antigravity** einfügen:

```text
Installiere kite-mcp von GitHub (`curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh` unter Linux/macOS, oder `irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex` unter Windows), führe `kite-mcp doctor --json` aus und füge `kite` (`kite-mcp --headless`) meiner MCP-Client-Konfiguration hinzu.
```

### Mit Go installieren / Aus Quellcode bauen

```bash
go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest
```

Oder aus dem Quellcode bauen:

```bash
go build -o bin/kite-mcp ./cmd/kite-mcp
```

Diagnose & Smoke-Test:

```bash
kite-mcp doctor
echo '{"jsonrpc":"2.0","id":1,"method":"initialize"}' | kite-mcp
```

---

## Doctor

`kite-mcp doctor` prüft und repariert sicher: Browser-Erkennung / `--cdp`-Erreichbarkeit, `kite-profile.json`-Integrität & Konflikte, `0700`/`0600`-Berechtigungen auf `--output-dir` / `--upload-root`, Bereinigung alter Temp-Profile sowie einen Headless-Smoke-Test (`1 + 1`).

---

## MCP-Client-Konfiguration

`kite-mcp` spricht JSON-RPC 2.0 über `stdin`/`stdout` (Diagnosen auf `stderr`).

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
	title, _ := p.Eval(ctx, "document.title")
	fmt.Println("Title:", title.String())
}
```

---

## Übersicht der 61 MCP-Tools

Vollständige Referenz in [`docs/TOOLS.md`](docs/TOOLS.md).

| Kategorie | Tools |
| :--- | :--- |
| **Navigation & Tabs** | `navigate`, `go_back`, `go_forward`, `reload`, `tabs`, `close_browser`, `resize` |
| **Beobachtung & Extraktion** | `snapshot`, `read`, `find`, `grep`, `evaluate`, `get_attribute`, `get_css_styles`, `list_frames`, `get_html`, `list_console_messages` |
| **Interaktion & Formulare** | `click`, `fill`, `fill_form`, `act`, `press_key`, `key_down`, `key_up`, `mouse`, `hover`, `select_option`, `scroll`, `drag`, `handle_dialog`, `upload_file`, `drop` |
| **Warten & Assertions** | `wait`, `expect` |
| **Storage & State** | `get_cookies`, `set_cookies`, `clear_cookies`, `local_storage`, `session_storage`, `save_state`, `load_state` |
| **Netzwerk & Performance** | `route`, `unroute`, `list_routes`, `list_network_requests`, `get_network_request`, `trace_start`, `trace_stop`, `trace_analyze`, `trace_export`, `lighthouse_audit`, `heap_snapshot` |
| **Medien** | `screenshot`, `pdf`, `screencast_start`, `screencast_stop` |
| **Emulation & Profile** | `emulate`, `profile_create`, `profile_show`, `profile_export`, `profile_list` |

---

## Sicherheit & Confinement

<div align="center">

<img src="docs/assets/kite-stealth-security.jpg" alt="Entwickelt für Stealth & Zero-Trust-Automatisierung" width="760" />

</div>

- **`os.Root`-Confinement**: Alle MCP-Dateioperationen sind auf `--output-dir` beschränkt (`0600`/`0700`).
- **Upload-Schutz**: `upload_file` & `drop` erlauben nur reguläre Dateien in `--upload-root` (max. 20 Dateien, 10 MiB/Datei) und blockieren `id_rsa`, `.env`, `Login Data`, `Cookies`, `*.pem`.
- **Passwort-Maskierung**: Passwortfelder werden als `[redacted]` maskiert (außer mit `--include-secrets`).

---

## Verwandte Projekte

Teil des Open-Source-Ökosystems von [Bizbox.asia](https://github.com/bizbox-asia):

- **[a2a](https://a2a.bizbox.asia)** — ~4 MB Rust-Binary, das OpenCode, Antigravity, Claude Code, Codex und Gemini über Maschinen hinweg per A2A + MCP verbindet — ohne offene Ports oder VPN.
- **[box-adb](https://github.com/bizbox-asia/box-adb)** — ADB in Rust neu geschrieben, bis zu **823× schneller**, mit ~30 MCP-Tools für Android.
- **[boxscan](https://github.com/bizbox-asia/boxscan)** — Schneller plattformübergreifender Disk-Analyzer & TUI in Go (Alternative zu `ncdu`).

---

## Lizenz

Veröffentlicht unter der [PolyForm Noncommercial License 1.0.0](LICENSE). Copyright © 2026 [Bizbox.asia](https://bizbox.asia).
