<div align="center">

<img src="docs/assets/kite-hero.jpg" alt="Kite — Automação de navegador em Go e servidor MCP com 61 ferramentas" width="760" />

# Kite

**Núcleo de automação de navegador em Go de alta performance e servidor MCP com 61 ferramentas diretamente sobre Chrome DevTools Protocol (CDP).**

*Voa pelos próprios sinais da página — zero runtime Node.js, zero sleeps cegos.*

[![Go](https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat&logo=go&logoColor=white)](go.mod) [![License](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-orange?style=flat)](LICENSE) [![MCP](https://img.shields.io/badge/MCP-61_tools-8A2BE2?style=flat)](#visão-geral-das-61-ferramentas-mcp) [![OS](https://img.shields.io/badge/OS-Win%20%7C%20macOS%20%7C%20Linux-lightgrey?style=flat)](#requisitos) [![CDP](https://img.shields.io/badge/CDP-Chromium_Family-4285F4?style=flat)](#requisitos)

[Por que Kite](#-por-que-kite) · [Benchmarks](#-benchmarks) · [Recursos](#-recursos-principais) · [Início rápido](#-início-rápido) · [Doctor](#-doctor) · [Config MCP](#-configuração-de-clientes-mcp) · [Go SDK](#-go-sdk) · [61 Ferramentas MCP](#-visão-geral-das-61-ferramentas-mcp)

[English](README.md) · [Tiếng Việt](README.vi.md) · [简体中文](README.zh-CN.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Bahasa Indonesia](README.id.md) · [Español](README.es.md) · [Français](README.fr.md) · [Deutsch](README.de.md) · **Português** · [Русский](README.ru.md)

</div>

---

## Por que Kite?

Um único binário estático em Go falando **WebSocket ou Pipe CDP** diretamente com o Chromium — feito para agentes de IA e automação furtiva de baixa latência:

- **Anti-detect e `--human-input` nativos** — domínio `Runtime` desligado por padrão (evita vazamento `Runtime.enable`), UA-CH e `navigator.platform` coerentes, proteção WebRTC em proxy, perfis `kite-profile.json` fail-closed, e trajetórias de mouse *cubic-eased* + cadência humana opcionais.
- **Mais rápido que stacks Rust e Node.js** — **3,99×** mais rápido ponta a ponta (**37,30×** mais rápido na leitura de páginas) frente ao BrowserOS neo (Rust) em páginas reais do GitHub, graças ao cache de snapshots em Go e `EvalBatch`.
- **DOM settle adaptativo sem adivinhação** — monitora contadores de mutação na página em vez de `sleep` fixos, junto com `act` em uma chamada (ação → settle → verificação → diff).
- **Focado em agentes e orçamento de tokens** — `read`/`snapshot` paginados, poda de elementos ocultos e 61 ferramentas MCP anotadas compartilhando o mesmo núcleo Go.
- **Zero peso do Node.js** — apenas 1 dependência externa (`gorilla/websocket`), confinamento estrito com `os.Root` e modo attach não destrutivo.

---

## Benchmarks

<div align="center">

<img src="docs/assets/kite-architecture.jpg" alt="Arquitetura e Benchmarks do Kite" width="760" />

</div>

### Kite (Go) vs BrowserOS neo (Rust) — Benchmark MCP real

<div align="center">

<img src="docs/assets/kite-vs-browseros.jpg" alt="Benchmark Kite (Go) vs BrowserOS neo (Rust)" width="760" />

</div>

**Comparação justa na mesma aba**: em **15 repositórios reais do GitHub** (30 passos: `navigate`/`goto` + `read` completo, 1 passada, 0 erros), o Kite (Go) supera o BrowserOS neo (Rust) em todas as etapas — **navegação 2,88× mais rápida**, **extração 37,30× mais rápida** (mediana **45 ms** vs **1.642 ms**) e **3,99× mais rápido no total**:

| Métrica | Kite (Go) | BrowserOS neo (Rust) | Diferença |
| :--- | ---: | ---: | :--- |
| **Leitura completa (15 páginas)** | **797 ms** | 29.728 ms | **37,30× mais rápido** |
| **Média leitura / página** | **53,1 ms** (mediana 45 ms) | 1.981,9 ms (mediana 1.642 ms) | **37,30× mais rápido** |
| **Nav / Goto (15 páginas)** | **23.911 ms** | 68.897 ms | **2,88× mais rápido** |
| **Total End-to-End (30 passos)** | **24,72 s** | 98,63 s | **3,99× mais rápido** |
| **Média total / página** | **1,65 s** (mediana 1,48 s) | 6,58 s (mediana 6,51 s) | **3,99× mais rápido** |

*Nota metodológica: Ambos os motores reutilizaram 1 única aba (`navigate`/`goto` + `read`) nas mesmas 15 URLs; medição em 1 passada na internet real.*

<div align="center">

<img src="docs/assets/kite-vs-browseros-full.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) Full Benchmark" width="760" />

</div>

### Microbenchmarks e Obstacle Course

Medido no Windows 10 (2× Intel Xeon E5-2697 v2, 24 núcleos / 48 threads), Go 1.27.5, Chrome headless 159.0.8154.113, fixtures locais `httptest` (menor é melhor). Detalhes em [`docs/BENCHMARK.md`](docs/BENCHMARK.md) ([Tiếng Việt](docs/BENCHMARK.vi.md)).

| Operação | Kite | Referência | Ganho |
| :--- | ---: | ---: | :--- |
| `GetAttribute` (cache hit) | **64,58 ns** | Live CDP: 609,23 µs | **9.434×** |
| `EvalBatch` (n=1000, 1 ida e volta) | **7,41 ms** | 1.000 `Eval` sequenciais: 520,92 ms | **70,31×** |
| `Find` / `Grep` (cache snapshot) | **9,0 µs** / **9,5 µs** | Grep conteúdo: 0,95 ms | **100×** |
| `Snapshot` (500 links) | **14,09 ms** | `AXTree` (500 links): 199,70 ms | **14,17×** |
| `Read` (longread / 500 links) | **1,39 ms** / **8,08 ms** | — | — |
| MCP `ping` (JSON-RPC stdio) | **29,6 µs** | — | — |
| Obstacle course 33 etapas (mediana) | **136,1 ms** (32,3 ms sem settle) | Playwright settle: 153,9 ms | **1,13×** |

---

## Recursos principais

- **`read` e `snapshot` econômicos em tokens** — `offset`, `max_chars`, `max_inline`, `save_to` e poda de visibilidade (`<details>`, `display:none`, `visibility:hidden`, `content-visibility:hidden`).
- **Acionabilidade e `wait` componível** — hit-test de oclusão (`pointer-events`/`inert`) antes de clicar; `wait` com AND (`enabled`, `editable`, `checked`, `stable`, `url`, `networkIdle`, JS customizado).
- **Iframes, Shadow DOM e mock de rotas** — refs estáveis em Shadow DOM e frames (`snapshot {frame}`); `route` glob (`fulfill`/`abort`/`continue`, `delay_ms` não bloqueante).
- **Telemetria, auditorias e mídia** — ring buffer O(1) de rede/console, traces CDP, heap snapshots, Lighthouse, PDF e screencasts MP4 (`ffmpeg`).
- **Protegido por padrão** — confinamento `os.Root` (`0600`/`0700`), senhas `[redacted]`, guardrails de upload e modo attach seguro.

---

## Requisitos

- **Go 1.27.5+** (ver [`go.mod`](go.mod))
- Navegador Chromium: **Chrome**, **Brave**, **Edge** ou **Chromium** (autodetectado ou `KITE_BROWSER`)
- Opcional: `lighthouse` (`lighthouse_audit`), `ffmpeg` (`screencast_stop` com `video: true`; `KITE_FFMPEG`, `KITE_FFMPEG_ENCODER`)

---

## Início rápido

### Instalação em uma linha (Recomendado)

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
```

Instala o `kite-mcp` pelo GitHub Releases (ou compila via Go), configura o `PATH` e executa `kite-mcp doctor`.

### Configuração rápida para Agentes IA

Registre o `kite` diretamente pela CLI:

```bash
# Claude Code
claude mcp add kite -- npx -y @bizbox/kite-mcp --headless

# Codex CLI
codex mcp add kite -- npx -y @bizbox/kite-mcp --headless
```

Ou cole este prompt no **Claude Code, Cursor, OpenCode, Codex ou Antigravity**:

```text
Instale o kite-mcp pelo GitHub (`curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh` no Linux/macOS, ou `irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex` no Windows), execute `kite-mcp doctor --json` para verificar navegador/perfil e adicione `kite` (`kite-mcp --headless`) à minha configuração MCP.
```

### Instalar com Go / Compilar do código-fonte

```bash
go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest
```

Ou compile do código-fonte:

```bash
go build -o bin/kite-mcp ./cmd/kite-mcp
```

Diagnóstico e smoke test:

```bash
kite-mcp doctor
echo '{"jsonrpc":"2.0","id":1,"method":"initialize"}' | kite-mcp
```

---

## Doctor

`kite-mcp doctor` verifica e corrige com segurança: detecção de navegador / conectividade `--cdp`, integridade e conflitos de `kite-profile.json`, permissões `0700`/`0600` em `--output-dir` / `--upload-root`, limpeza de perfis temporários antigos e smoke test headless `1 + 1`.

---

## Configuração de clientes MCP

`kite-mcp` usa JSON-RPC 2.0 via `stdin`/`stdout` (diagnósticos em `stderr`).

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

## Visão geral das 61 ferramentas MCP

Referência completa em [`docs/TOOLS.md`](docs/TOOLS.md).

| Categoria | Ferramentas |
| :--- | :--- |
| **Navegação e abas** | `navigate`, `go_back`, `go_forward`, `reload`, `tabs`, `close_browser`, `resize` |
| **Observação e extração** | `snapshot`, `read`, `find`, `grep`, `evaluate`, `get_attribute`, `get_css_styles`, `list_frames`, `get_html`, `list_console_messages` |
| **Interação e formulários** | `click`, `fill`, `fill_form`, `act`, `press_key`, `key_down`, `key_up`, `mouse`, `hover`, `select_option`, `scroll`, `drag`, `handle_dialog`, `upload_file`, `drop` |
| **Espera e asserções** | `wait`, `expect` |
| **Armazenamento e estado** | `get_cookies`, `set_cookies`, `clear_cookies`, `local_storage`, `session_storage`, `save_state`, `load_state` |
| **Rede e performance** | `route`, `unroute`, `list_routes`, `list_network_requests`, `get_network_request`, `trace_start`, `trace_stop`, `trace_analyze`, `trace_export`, `lighthouse_audit`, `heap_snapshot` |
| **Mídia** | `screenshot`, `pdf`, `screencast_start`, `screencast_stop` |
| **Emulação e perfis** | `emulate`, `profile_create`, `profile_show`, `profile_export`, `profile_list` |

---

## Segurança e confinamento

<div align="center">

<img src="docs/assets/kite-stealth-security.jpg" alt="Feito para automação furtiva e Zero-Trust" width="760" />

</div>

- **Confinamento `os.Root`**: leituras/escritas MCP restritas a `--output-dir` (`0600`/`0700`).
- **Guardrails de upload**: `upload_file` e `drop` aceitam apenas arquivos regulares em `--upload-root` (máx. 20 arquivos, 10 MiB/arquivo) e bloqueiam `id_rsa`, `.env`, `Login Data`, `Cookies`, `*.pem`.
- **Mascaramento de segredos**: senhas mascaradas como `[redacted]` exceto com `--include-secrets`.

---

## Projetos relacionados

Parte do ecossistema open-source da [Bizbox.asia](https://github.com/bizbox-asia):

- **[a2a](https://a2a.bizbox.asia)** — Binário Rust (~4 MB) conectando OpenCode, Antigravity, Claude Code, Codex e Gemini entre máquinas via A2A + MCP sem VPN ou portas abertas.
- **[box-adb](https://github.com/bizbox-asia/box-adb)** — Cliente ADB reescrito em Rust, até **823× mais rápido**, com ~30 ferramentas MCP para Android.
- **[boxscan](https://github.com/bizbox-asia/boxscan)** — Analisador de disco e TUI interativa em Go (alternativa rápida ao `ncdu`).

---

## Licença

Licenciado sob [PolyForm Noncommercial License 1.0.0](LICENSE). Copyright © 2026 [Bizbox.asia](https://bizbox.asia).
