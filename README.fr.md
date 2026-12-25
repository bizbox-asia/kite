<div align="center">

<img src="docs/assets/kite-hero.jpg" alt="Kite — Automatisation navigateur en Go et serveur MCP 61 outils" width="760" />

# Kite

**Moteur d'automatisation navigateur en Go haute performance et serveur MCP 61 outils directement sur Chrome DevTools Protocol (CDP).**

*Vole sur les propres signaux de la page — zéro runtime Node.js, zéro attente aveugle.*

[![Go](https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat&logo=go&logoColor=white)](go.mod) [![License](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-orange?style=flat)](LICENSE) [![MCP](https://img.shields.io/badge/MCP-61_tools-8A2BE2?style=flat)](#aperçu-des-61-outils-mcp) [![OS](https://img.shields.io/badge/OS-Win%20%7C%20macOS%20%7C%20Linux-lightgrey?style=flat)](#prérequis) [![CDP](https://img.shields.io/badge/CDP-Chromium_Family-4285F4?style=flat)](#prérequis)

[Pourquoi Kite](#-pourquoi-kite) · [Benchmarks](#-benchmarks) · [Capacités](#-capacités-clés) · [Démarrage](#-démarrage-rapide) · [Doctor](#-doctor) · [Config MCP](#-configuration-des-clients-mcp) · [Go SDK](#-go-sdk) · [61 Outils MCP](#-aperçu-des-61-outils-mcp)

[English](README.md) · [Tiếng Việt](README.vi.md) · [简体中文](README.zh-CN.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Bahasa Indonesia](README.id.md) · [Español](README.es.md) · **Français** · [Deutsch](README.de.md) · [Português](README.pt-BR.md) · [Русский](README.ru.md)

</div>

---

## Pourquoi Kite ?

Un unique binaire Go statique dialoguant en **WebSocket ou Pipe CDP** directement avec Chromium — conçu pour les agents IA et l'automatisation furtive à faible latence :

- **Anti-détection et `--human-input` intégrés** — domaine `Runtime` désactivé par défaut (évite la fuite `Runtime.enable`), UA-CH et `navigator.platform` cohérents, protection WebRTC sur proxy, profils `kite-profile.json` fail-closed, et trajectoires souris *cubic-eased* + frappe humaine en option.
- **Plus rapide que les stacks Rust et Node.js** — **3,99×** plus rapide de bout en bout (**37,30×** plus rapide en lecture de page) face à BrowserOS neo (Rust) sur des pages GitHub réelles, grâce au cache snapshot Go et à `EvalBatch`.
- **Attente DOM adaptative sans devinette** — surveille les compteurs de mutation dans la page au lieu de `sleep` fixes, combiné à `act` en un appel (action → settle → vérification → diff).
- **Optimisé pour agents et budget de tokens** — `read`/`snapshot` paginés, élagage des éléments invisibles et 61 outils MCP annotés partageant un seul cœur Go.
- **Zéro lourdeur Node.js** — une seule dépendance externe (`gorilla/websocket`), confinement strict `os.Root` et mode attach non destructif.

---

## Benchmarks

<div align="center">

<img src="docs/assets/kite-architecture.jpg" alt="Architecture et Benchmarks Kite" width="760" />

</div>

### Kite (Go) vs BrowserOS neo (Rust) — Benchmark MCP réel

<div align="center">

<img src="docs/assets/kite-vs-browseros.jpg" alt="Benchmark Kite (Go) vs BrowserOS neo (Rust)" width="760" />

</div>

**Comparaison équitable sur un même onglet** : sur **15 dépôts GitHub réels** (30 étapes : `navigate`/`goto` + `read` complet, 1 passe, 0 erreur), Kite (Go) surpasse BrowserOS neo (Rust) à chaque étape — **navigation 2,88× plus rapide**, **extraction 37,30× plus rapide** (médiane **45 ms** vs **1 642 ms**) et **3,99× plus rapide au total** :

| Métrique | Kite (Go) | BrowserOS neo (Rust) | Écart |
| :--- | ---: | ---: | :--- |
| **Lecture complète (15 pages)** | **797 ms** | 29 728 ms | **37,30× plus rapide** |
| **Moyenne lecture / page** | **53,1 ms** (médiane 45 ms) | 1 981,9 ms (médiane 1 642 ms) | **37,30× plus rapide** |
| **Nav / Goto (15 pages)** | **23 911 ms** | 68 897 ms | **2,88× plus rapide** |
| **Total End-to-End (30 étapes)** | **24,72 s** | 98,63 s | **3,99× plus rapide** |
| **Moyenne total / page** | **1,65 s** (médiane 1,48 s) | 6,58 s (médiane 6,51 s) | **3,99× plus rapide** |

*Note méthodologique : Les deux moteurs ont réutilisé un seul onglet (`navigate`/`goto` + `read`) sur les 15 mêmes URLs ; mesure en une passe sur internet réel.*

### Microbenchmarks & Obstacle Course

Mesuré sous Windows 10 (2× Intel Xeon E5-2697 v2, 24 cœurs / 48 threads), Go 1.27.5, Chrome headless 159.0.8154.113, fixtures locales `httptest` (plus bas = mieux). Détails dans [`docs/BENCHMARK.md`](docs/BENCHMARK.md) ([Tiếng Việt](docs/BENCHMARK.vi.md)).

| Opération | Kite | Référence | Gain |
| :--- | ---: | ---: | :--- |
| `GetAttribute` (cache hit) | **64,58 ns** | Live CDP : 609,23 µs | **9 434×** |
| `EvalBatch` (n=1000, 1 aller-retour) | **7,41 ms** | 1 000 `Eval` séquentiels : 520,92 ms | **70,31×** |
| `Find` / `Grep` (cache snapshot) | **9,0 µs** / **9,5 µs** | Grep contenu : 0,95 ms | **100×** |
| `Snapshot` (500 liens) | **14,09 ms** | `AXTree` (500 liens) : 199,70 ms | **14,17×** |
| `Read` (longread / 500 liens) | **1,39 ms** / **8,08 ms** | — | — |
| MCP `ping` (JSON-RPC stdio) | **29,6 µs** | — | — |
| Obstacle course 33 étapes (médiane) | **136,1 ms** (32,3 ms sans settle) | Playwright settle : 153,9 ms | **1,13×** |

---

## Capacités clés

- **`read` et `snapshot` économes en tokens** — `offset`, `max_chars`, `max_inline`, `save_to` et élagage de visibilité (`<details>`, `display:none`, `visibility:hidden`, `content-visibility:hidden`).
- **Actionnabilité et `wait` composable** — test d'occlusion (`pointer-events`/`inert`) avant clic ; `wait` combinant AND (`enabled`, `editable`, `checked`, `stable`, `url`, `networkIdle`, JS personnalisé).
- **Iframes, Shadow DOM et mock de routes** — refs stables à travers Shadow DOM et frames (`snapshot {frame}`) ; `route` glob (`fulfill`/`abort`/`continue`, `delay_ms` non bloquant).
- **Télémétrie, audits et médias** — ring buffer O(1) réseau/console, traces CDP, heap snapshots, Lighthouse, PDF et screencasts MP4 (`ffmpeg`).
- **Sécurité par défaut** — confinement `os.Root` (`0600`/`0700`), masquage `[redacted]` des mots de passe, garde-fous d'upload et mode attach sûr.

---

## Prérequis

- **Go 1.27.5+** (voir [`go.mod`](go.mod))
- Navigateur Chromium : **Chrome**, **Brave**, **Edge** ou **Chromium** (autodétecté ou via `KITE_BROWSER`)
- Optionnel : `lighthouse` (`lighthouse_audit`), `ffmpeg` (`screencast_stop` avec `video: true` ; `KITE_FFMPEG`, `KITE_FFMPEG_ENCODER`)

---

## Démarrage rapide

### Installation en une ligne (Recommandé)

**Linux / macOS :**

```bash
curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
```

**Windows (PowerShell) :**

```powershell
irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
```

Installe `kite-mcp` depuis GitHub Releases (ou via compilation Go), configure `PATH` et exécute `kite-mcp doctor`.

### Configuration rapide pour Agents IA

Enregistrez `kite` directement via CLI :

```bash
# Claude Code
claude mcp add kite -- npx -y @bizbox/kite-mcp --headless

# Codex CLI
codex mcp add kite -- npx -y @bizbox/kite-mcp --headless
```

Ou collez ce prompt dans **Claude Code, Cursor, OpenCode, Codex ou Antigravity** :

```text
Installe kite-mcp depuis GitHub (`curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh` sous Linux/macOS, ou `irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex` sous Windows), exécute `kite-mcp doctor --json` pour vérifier le navigateur/profil et ajoute `kite` (`kite-mcp --headless`) à ma configuration client MCP.
```

### Installer avec Go / Compiler depuis les sources

```bash
go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest
```

Ou compiler depuis les sources :

```bash
go build -o bin/kite-mcp ./cmd/kite-mcp
```

Diagnostic et test rapide :

```bash
kite-mcp doctor
echo '{"jsonrpc":"2.0","id":1,"method":"initialize"}' | kite-mcp
```

---

## Doctor

`kite-mcp doctor` vérifie et répare automatiquement en toute sécurité : détection du navigateur / joignabilité `--cdp`, intégrité et conflits de `kite-profile.json`, permissions `0700`/`0600` sur `--output-dir` / `--upload-root`, nettoyage des anciens profils temporaires et test headless `1 + 1`.

---

## Configuration des clients MCP

`kite-mcp` communique en JSON-RPC 2.0 via `stdin`/`stdout` (diagnostics sur `stderr`).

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

## Aperçu des 61 outils MCP

Référence complète dans [`docs/TOOLS.md`](docs/TOOLS.md).

| Catégorie | Outils |
| :--- | :--- |
| **Navigation et onglets** | `navigate`, `go_back`, `go_forward`, `reload`, `tabs`, `close_browser`, `resize` |
| **Observation et extraction** | `snapshot`, `read`, `find`, `grep`, `evaluate`, `get_attribute`, `get_css_styles`, `list_frames`, `get_html`, `list_console_messages` |
| **Interaction et formulaires** | `click`, `fill`, `fill_form`, `act`, `press_key`, `key_down`, `key_up`, `mouse`, `hover`, `select_option`, `scroll`, `drag`, `handle_dialog`, `upload_file`, `drop` |
| **Attente et assertions** | `wait`, `expect` |
| **Stockage et état** | `get_cookies`, `set_cookies`, `clear_cookies`, `local_storage`, `session_storage`, `save_state`, `load_state` |
| **Réseau et performance** | `route`, `unroute`, `list_routes`, `list_network_requests`, `get_network_request`, `trace_start`, `trace_stop`, `trace_analyze`, `trace_export`, `lighthouse_audit`, `heap_snapshot` |
| **Médias** | `screenshot`, `pdf`, `screencast_start`, `screencast_stop` |
| **Émulation et profils** | `emulate`, `profile_create`, `profile_show`, `profile_export`, `profile_list` |

---

## Sécurité et confinement

<div align="center">

<img src="docs/assets/kite-stealth-security.jpg" alt="Conçu pour l'automatisation furtive et Zero-Trust" width="760" />

</div>

- **Confinement `os.Root`** : lectures/écritures MCP limitées à `--output-dir` (`0600`/`0700`).
- **Garde-fous d'upload** : `upload_file` et `drop` n'acceptent que des fichiers réguliers dans `--upload-root` (max 20 fichiers, 10 MiB/fichier) et bloquent `id_rsa`, `.env`, `Login Data`, `Cookies`, `*.pem`.
- **Masquage des secrets** : mots de passe masqués en `[redacted]` sauf `--include-secrets`.

---

## Projets associés

Écosystème open-source [Bizbox.asia](https://github.com/bizbox-asia) :

- **[a2a](https://a2a.bizbox.asia)** — Binaire Rust (~4 Mo) reliant OpenCode, Antigravity, Claude Code, Codex et Gemini entre machines via A2A + MCP sans VPN ni ports ouverts.
- **[box-adb](https://github.com/bizbox-asia/box-adb)** — Client ADB réécrit en Rust, jusqu'à **823× plus rapide**, avec ~30 outils MCP pour Android.
- **[boxscan](https://github.com/bizbox-asia/boxscan)** — Analyseur d'espace disque et TUI interactive en Go (alternative rapide à `ncdu`).

---

## Licence

Sous licence [PolyForm Noncommercial License 1.0.0](LICENSE). Copyright © 2026 [Bizbox.asia](https://bizbox.asia).
