<div align="center">

<img src="../assets/kite-hero.jpg" alt="Kite: Automatización de navegadores en Go y servidor MCP de 71 herramientas" width="760" />

# Kite

**Núcleo de automatización de navegadores en Go y servidor MCP con 71 herramientas sobre Chrome DevTools Protocol (CDP).**

[![Go](https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat&logo=go&logoColor=white)](../../go.mod) [![License](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-orange?style=flat)](../../LICENSE) [![MCP](https://img.shields.io/badge/MCP-71_tools-8A2BE2?style=flat)](#resumen-de-71-herramientas-mcp) [![OS](https://img.shields.io/badge/OS-Win%20%7C%20macOS%20%7C%20Linux-lightgrey?style=flat)](#requisitos) [![CDP](https://img.shields.io/badge/CDP-Chromium_Family-4285F4?style=flat)](#requisitos)

[Por qué Kite](#-por-qué-kite) · [Benchmarks](#-benchmarks) · [Capacidades](#-capacidades-principales) · [Inicio rápido](#-inicio-rápido) · [Doctor](#-doctor) · [Configuración MCP](#-configuración-de-clientes-mcp) · [Go SDK](#-go-sdk) · [71 Herramientas MCP](#-resumen-de-71-herramientas-mcp)

[English](../../README.md) · [Tiếng Việt](../vi/README.md) · [简体中文](../zh-CN/README.md) · [日本語](../ja/README.md) · [한국어](../ko/README.md) · [Bahasa Indonesia](../id/README.md) · **Español** · [Français](../fr/README.md) · [Deutsch](../de/README.md) · [Português](../pt-BR/README.md) · [Русский](../ru/README.md)

</div>

---

## Por qué Kite

Kite es un único binario estático en Go que habla **WebSocket o Pipe CDP** directamente con Chromium:

- **Sigilo por defecto**: dominio CDP `Runtime` desactivado por defecto (evita fugas de `Runtime.enable`), con metadatos UA-CH/`navigator.platform` coherentes, política de fuga WebRTC en proxy, vinculación de identidad con `kite-profile.json` y trayectorias de ratón/escritura opcionales con `--human-input`.
- **Rendimiento**: **3,99×** más rápido de extremo a extremo (**37,30×** más rápido leyendo páginas) que BrowserOS neo (Rust) en páginas reales, gracias al caché de snapshots en Go y la evaluación CDP por lotes (`EvalBatch`).
- **Estabilidad del DOM por señales de la página**: rastrea contadores de mutación dentro de la página en lugar de `sleep` fijos, junto con `act` en una sola llamada (acción, espera, verificación, diff).
- **Salida optimizada para tokens**: `read` y `snapshot` paginados, poda de elementos no visibles y 71 herramientas MCP anotadas compartiendo un mismo núcleo en Go.
- **Dependencias mínimas**: una sola dependencia externa (`gorilla/websocket`), confinamiento de rutas `os.Root` y modo attach no destructivo.

---

## Benchmarks

<div align="center">

<img src="../assets/kite-architecture.jpg" alt="Arquitectura y Benchmarks de Kite" width="760" />

</div>

### Kite (Go) vs BrowserOS neo (Rust): Benchmark MCP real

<div align="center">

<img src="../assets/kite-vs-browseros.jpg" alt="Benchmark Kite (Go) vs BrowserOS neo (Rust)" width="760" />

</div>

Reutilizando **una sola pestaña** en **15 repositorios reales de GitHub** (30 pasos: `navigate`/`goto` + `read` de página completa, 1 pasada, 0 errores en ambos motores), Kite (Go) es más rápido que BrowserOS neo (Rust): **navegación 2,88× más rápida**, **extracción 37,30× más rápida** (mediana **45 ms** vs **1.642 ms**) y **3,99× más rápido de extremo a extremo**:

| Métrica | Kite (Go) | BrowserOS neo (Rust) | Diferencia |
| :--- | ---: | ---: | :--- |
| **Lectura completa (15 páginas)** | **797 ms** | 29.728 ms | **37,30× más rápido** |
| **Promedio lectura / página** | **53,1 ms** (mediana 45 ms) | 1.981,9 ms (mediana 1.642 ms) | **37,30× más rápido** |
| **Nav / Goto (15 páginas)** | **23.911 ms** | 68.897 ms | **2,88× más rápido** |
| **Total End-to-End (30 pasos)** | **24,72 s** | 98,63 s | **3,99× más rápido** |
| **Promedio total / página** | **1,65 s** (mediana 1,48 s) | 6,58 s (mediana 6,51 s) | **3,99× más rápido** |

*Nota metodológica: Ambos motores reutilizaron 1 sola pestaña (`navigate`/`goto` + `read`) en las mismas 15 URLs; medición de una pasada en internet real.*

<div align="center">

<img src="../assets/kite-vs-browseros-full.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) Full Benchmark" width="760" />

</div>

### Microbenchmarks y Obstacle Course

Medido en Windows 10 (2× Intel Xeon E5-2697 v2, 24 núcleos / 48 hilos), Go 1.27.5, Chrome headless 159.0.8154.113, fixtures locales `httptest` (menor es mejor). Detalles completos en [`docs/BENCHMARK.md`](../BENCHMARK.md) ([Tiếng Việt](../BENCHMARK.vi.md)).

| Operación | Kite | Referencia / Comparativa | Aceleración |
| :--- | ---: | ---: | :--- |
| `GetAttribute` (acierto de caché) | **64,58 ns** | Live CDP: 609,23 µs | **9.434×** |
| `EvalBatch` (n=1000, 1 ida y vuelta) | **7,41 ms** | 1.000 `Eval` secuenciales: 520,92 ms | **70,31×** |
| `Find` / `Grep` (caché snapshot) | **9,0 µs** / **9,5 µs** | Grep de contenido: 0,95 ms | - |
| `Snapshot` (500 enlaces) | **14,09 ms** | `AXTree` (500 enlaces): 199,70 ms | **14,17×** |
| `Read` (longread / 500 enlaces) | **1,39 ms** / **8,08 ms** | - | - |
| MCP `ping` (JSON-RPC stdio) | **29,6 µs** | - | - |
| Obstacle course 33 etapas (mediana) | **136,1 ms** (32,3 ms sin settle) | Playwright settle: 153,9 ms | **1,13×** |

---

## Capacidades principales

> Full feature overview & roadmap: **[Features](../../FEATURES.md)**

- **`read` y `snapshot` conscientes de tokens**: `offset`, `max_chars`, `max_inline`, `save_to` y poda de visibilidad (`<details>`, `display:none`, `visibility:hidden`, `content-visibility:hidden`).
- **Accionabilidad y `wait` componible**: hit-test de oclusión (`pointer-events`/`inert`) antes de hacer clic; `wait` con condiciones AND (`enabled`, `editable`, `checked`, `stable`, `url`, `networkIdle`, JS personalizado).
- **Iframes, Shadow DOM y mocking de rutas**: refs estables a través de Shadow DOM y frames (`snapshot {frame}`); `route` con comodines (`fulfill`/`abort`/`continue`, `delay_ms` no bloqueante).
- **Telemetría, auditorías y multimedia**: buffer circular O(1) de red/consola, trazas CDP, heap snapshots, Lighthouse, PDF y screencasts MP4 (`ffmpeg`).
- **Seguridad por defecto**: confinamiento `os.Root` (`0600`/`0700`), contraseñas `[redacted]`, validación de subidas y modo attach seguro.

---

## Requisitos

- **Go 1.27.5+** (ver [`go.mod`](../../go.mod))
- Navegador basado en Chromium: **Chrome**, **Brave**, **Edge** o **Chromium** (autodetección o `KITE_BROWSER`)
- Opcional: `lighthouse` (`lighthouse_audit`), `ffmpeg` (`screencast_stop` con `video: true`; `KITE_FFMPEG`, `KITE_FFMPEG_ENCODER`)

---

## Inicio rápido

### Instalación en una línea (Recomendado)

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
```

Instala `kite-mcp` desde GitHub Releases (o compilando con Go como respaldo), configura `PATH` y ejecuta `kite-mcp doctor`.

### Configuración rápida para Agentes IA

Registra `kite` directamente por CLI:

```bash
# Claude Code
claude mcp add kite -- npx -y @bizbox/kite-mcp --headless

# Codex CLI
codex mcp add kite -- npx -y @bizbox/kite-mcp --headless
```

O pega este prompt en **Claude Code, Cursor, OpenCode, Codex o Antigravity**:

```text
Instala kite-mcp desde GitHub (`curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh` en Linux/macOS, o `irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex` en Windows), ejecuta `kite-mcp doctor --json` para verificar el navegador/perfil y añade `kite` (`kite-mcp --headless`) a mi configuración de cliente MCP.
```

### Instalar con Go / Compilar desde fuente

```bash
go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest
```

O compilar desde el código fuente:

```bash
go build -o bin/kite-mcp ./cmd/kite-mcp
```

Diagnóstico y prueba rápida:

```bash
kite-mcp doctor
echo '{"jsonrpc":"2.0","id":1,"method":"initialize"}' | kite-mcp
```

---

## Doctor

`kite-mcp doctor` verifica y repara de forma segura: detección de navegador / conectividad `--cdp`, validación y conflictos de `kite-profile.json`, permisos `0700`/`0600` en `--output-dir` / `--upload-root`, limpieza de perfiles temporales antiguos y prueba headless `1 + 1`.

---

## Configuración de clientes MCP

`kite-mcp` usa JSON-RPC 2.0 por `stdin`/`stdout` (diagnósticos por `stderr`).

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

## Resumen de 71 herramientas MCP

Referencia completa en [`docs/TOOLS.md`](../TOOLS.md).

| Categoría | Herramientas |
| :--- | :--- |
| **Navegación y pestañas** | `navigate`, `go_back`, `go_forward`, `reload`, `tabs`, `close_browser`, `resize` |
| **Observación y extracción** | `snapshot`, `read`, `find`, `grep`, `evaluate`, `get_attribute`, `get_css_styles`, `list_frames`, `get_html`, `list_console_messages` |
| **Interacción y formularios** | `click`, `fill`, `fill_form`, `act`, `press_key`, `key_down`, `key_up`, `mouse`, `hover`, `select_option`, `scroll`, `drag`, `handle_dialog`, `upload_file`, `drop` |
| **Espera y aserciones** | `wait`, `expect` |
| **Almacenamiento y estado** | `get_cookies`, `set_cookies`, `clear_cookies`, `local_storage`, `session_storage`, `save_state`, `load_state` |
| **Red y rendimiento** | `route`, `unroute`, `list_routes`, `list_network_requests`, `get_network_request`, `trace_start`, `trace_stop`, `trace_analyze`, `trace_export`, `lighthouse_audit`, `heap_snapshot` |
| **Multimedia** | `screenshot`, `pdf`, `screencast_start`, `screencast_stop` |
| **Emulación y perfiles** | `emulate`, `profile_create`, `profile_show`, `profile_export`, `profile_list` |

---

## Seguridad y confinamiento

<div align="center">

<img src="../assets/kite-stealth-security.jpg" alt="Diseñado para automatización sigilosa y Zero-Trust" width="760" />

</div>

- **Confinamiento `os.Root`**: lecturas/escrituras MCP restringidas a `--output-dir` (`0600`/`0700`).
- **Control de subidas**: `upload_file` y `drop` solo permiten archivos regulares en `--upload-root` (máx. 20 archivos, 10 MiB/archivo) y bloquean nombres sensibles (`id_rsa`, `.env`, `Login Data`, `Cookies`, `*.pem`).
- **Redacción de secretos**: contraseñas enmascaradas como `[redacted]` salvo `--include-secrets`.

---

## Proyectos relacionados

Parte del ecosistema open-source de [Bizbox.asia](https://github.com/bizbox-asia):

- **[a2a](https://a2a.bizbox.asia)**: Binario Rust (~4 MB) que interconecta OpenCode, Antigravity, Claude Code, Codex y Gemini entre máquinas vía A2A + MCP sin VPN ni puertos abiertos.
- **[box-adb](https://github.com/bizbox-asia/box-adb)**: Cliente ADB reescrito en Rust, hasta **823× más rápido**, con ~30 herramientas MCP para Android.
- **[boxscan](https://github.com/bizbox-asia/boxscan)**: Analizador de disco y TUI interactiva en Go (alternativa rápida a `ncdu`).

---

## Licencia

Bajo [PolyForm Noncommercial License 1.0.0](../../LICENSE). Copyright © 2026 [Bizbox.asia](https://bizbox.asia).
