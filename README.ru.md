<div align="center">

<img src="docs/assets/kite-hero.jpg" alt="Kite — Автоматизация браузера на Go и MCP-сервер с 61 инструментом" width="760" />

# Kite

**Высокопроизводительное ядро автоматизации браузера на Go и MCP-сервер с 61 инструментом поверх Chrome DevTools Protocol (CDP).**

*Летит по сигналам самой страницы — без Node.js runtime, без слепых пауз.*

[![Go](https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat&logo=go&logoColor=white)](go.mod) [![License](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-orange?style=flat)](LICENSE) [![MCP](https://img.shields.io/badge/MCP-61_tools-8A2BE2?style=flat)](#обзор-61-инструмента-mcp) [![OS](https://img.shields.io/badge/OS-Win%20%7C%20macOS%20%7C%20Linux-lightgrey?style=flat)](#требования) [![CDP](https://img.shields.io/badge/CDP-Chromium_Family-4285F4?style=flat)](#требования)

[Почему Kite](#-почему-kite) · [Бенчмарки](#-бенчмарки) · [Возможности](#-ключевые-возможности) · [Быстрый старт](#-быстрый-старт) · [Doctor](#-doctor) · [Настройка MCP](#-настройка-mcp-клиентов) · [Go SDK](#-go-sdk) · [61 Инструмент MCP](#-обзор-61-инструмента-mcp)

[English](README.md) · [Tiếng Việt](README.vi.md) · [简体中文](README.zh-CN.md) · [日本語](README.ja.md) · [한국어](README.ko.md) · [Bahasa Indonesia](README.id.md) · [Español](README.es.md) · [Français](README.fr.md) · [Deutsch](README.de.md) · [Português](README.pt-BR.md) · **Русский**

</div>

---

## Почему Kite?

Единый статический бинарник на Go, общающийся с Chromium напрямую по **WebSocket или Pipe CDP** — создан для ИИ-агентов и скрытной автоматизации с минимальной задержкой:

- **Встроенный антидетект и `--human-input`** — домен `Runtime` отключён по умолчанию (без утечки `Runtime.enable`), согласованные UA-CH и `navigator.platform`, защита WebRTC при работе через прокси, fail-closed профили `kite-profile.json`, а также опциональные траектории мыши (*cubic-eased*) и человеческий ритм ввода.
- **Быстрее стеков на Rust и Node.js** — в **3,99×** быстрее end-to-end (в **37,30×** быстрее при чтении страниц), чем BrowserOS neo (Rust) на реальных страницах GitHub благодаря кэшу снапшотов в Go и `EvalBatch`.
- **Адаптивное ожидание DOM без угадываний** — отслеживание счётчиков мутаций внутри страницы вместо фиксированных `sleep`, в связке с `act` в один вызов (действие → settle → проверка → diff).
- **Создан для агентов и экономии токенов** — постраничные `read`/`snapshot`, отсечение скрытых элементов и 61 аннотированный MCP-инструмент на общем ядре Go.
- **Без тяжести Node.js** — всего 1 внешняя зависимость (`gorilla/websocket`), строгая изоляция путей через `os.Root` и безопасный режим attach.

---

## Бенчмарки

<div align="center">

<img src="docs/assets/kite-architecture.jpg" alt="Архитектура и бенчмарки Kite" width="760" />

</div>

### Kite (Go) vs BrowserOS neo (Rust) — Реальный MCP-бенчмарк

<div align="center">

<img src="docs/assets/kite-vs-browseros.jpg" alt="Сравнение Kite (Go) и BrowserOS neo (Rust)" width="760" />

</div>

**Честное сравнение в одной вкладке**: на **15 реальных репозиториях GitHub** (30 шагов: `navigate`/`goto` + полное `read`, 1 проход, 0 ошибок) Kite (Go) опережает BrowserOS neo (Rust) на каждом этапе — **навигация в 2,88× быстрее**, **извлечение в 37,30× быстрее** (медиана **45 мс** против **1 642 мс**) и **в 3,99× быстрее суммарно**:

| Метрика | Kite (Go) | BrowserOS neo (Rust) | Разница |
| :--- | ---: | ---: | :--- |
| **Полное чтение (15 страниц)** | **797 мс** | 29 728 мс | **в 37,30× быстрее** |
| **Среднее чтение / стр.** | **53,1 мс** (медиана 45 мс) | 1 981,9 мс (медиана 1 642 мс) | **в 37,30× быстрее** |
| **Nav / Goto (15 страниц)** | **23 911 мс** | 68 897 мс | **в 2,88× быстрее** |
| **Итого End-to-End (30 шагов)** | **24,72 с** | 98,63 с | **в 3,99× быстрее** |
| **Среднее итого / стр.** | **1,65 с** (медиана 1,48 с) | 6,58 с (медиана 6,51 с) | **в 3,99× быстрее** |

*Примечание: оба движка переиспользовали 1 вкладку (`navigate`/`goto` + `read`) на одних и тех же 15 URL; однократный прогон в реальной сети.*

<div align="center">

<img src="docs/assets/kite-vs-browseros-full.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) Full Benchmark" width="760" />

</div>

### Микробенчмарки и Obstacle Course

Замеры на Windows 10 (2× Intel Xeon E5-2697 v2, 24 ядра / 48 потоков), Go 1.27.5, headless Chrome 159.0.8154.113, локальные фикстуры `httptest` (меньше — лучше). Подробности в [`docs/BENCHMARK.md`](docs/BENCHMARK.md) ([Tiếng Việt](docs/BENCHMARK.vi.md)).

| Операция | Kite | База / сравнение | Ускорение |
| :--- | ---: | ---: | :--- |
| `GetAttribute` (попадание в кэш) | **64,58 нс** | Live CDP: 609,23 мкс | **9 434×** |
| `EvalBatch` (n=1000, 1 запрос) | **7,41 мс** | 1 000 последовательных `Eval`: 520,92 мс | **70,31×** |
| `Find` / `Grep` (кэш снапшота) | **9,0 мкс** / **9,5 мкс** | Grep по тексту: 0,95 мс | **100×** |
| `Snapshot` (500 ссылок) | **14,09 мс** | `AXTree` (500 ссылок): 199,70 мс | **14,17×** |
| `Read` (longread / 500 ссылок) | **1,39 мс** / **8,08 мс** | — | — |
| MCP `ping` (JSON-RPC stdio) | **29,6 мкс** | — | — |
| Obstacle course 33 этапа (медиана) | **136,1 мс** (32,3 мс без settle) | Playwright settle: 153,9 мс | **1,13×** |

---

## Ключевые возможности

- **Экономичные `read` и `snapshot`** — `offset`, `max_chars`, `max_inline`, `save_to` и отсечение невидимых узлов (`<details>`, `display:none`, `visibility:hidden`, `content-visibility:hidden`).
- **Actionability и составной `wait`** — проверка перекрытия (`pointer-events`/`inert`) перед кликом; объединение условий AND в `wait` (`enabled`, `editable`, `checked`, `stable`, `url`, `networkIdle`, свой JS).
- **Iframe, Shadow DOM и моки маршрутов** — стабильные ref сквозь Shadow DOM и фреймы (`snapshot {frame}`); `route` по шаблону (`fulfill`/`abort`/`continue`, неблокирующий `delay_ms`).
- **Телеметрия, аудит и медиа** — кольцевой буфер O(1) сети/консоли, трассировка CDP, heap snapshots, Lighthouse, PDF и MP4-скринкасты (`ffmpeg`).
- **Защита по умолчанию** — изоляция путей `os.Root` (`0600`/`0700`), маскировка паролей `[redacted]`, фильтрация загрузок и безопасный режим attach.

---

## Требования

- **Go 1.27.5+** (см. [`go.mod`](go.mod))
- Браузер на базе Chromium: **Chrome**, **Brave**, **Edge** или **Chromium** (автоопределение или `KITE_BROWSER`)
- Опционально: `lighthouse` (`lighthouse_audit`), `ffmpeg` (`screencast_stop` с `video: true`; `KITE_FFMPEG`, `KITE_FFMPEG_ENCODER`)

---

## Быстрый старт

### Установка одной командой (Рекомендуется)

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
```

Скрипт устанавливает `kite-mcp` из GitHub Releases (или собирает из исходников на Go), настраивает `PATH` и запускает `kite-mcp doctor`.

### Быстрая настройка для ИИ-агентов

Зарегистрируйте `kite` через CLI:

```bash
# Claude Code
claude mcp add kite -- npx -y @bizbox/kite-mcp --headless

# Codex CLI
codex mcp add kite -- npx -y @bizbox/kite-mcp --headless
```

Или вставьте этот промпт в **Claude Code, Cursor, OpenCode, Codex или Antigravity**:

```text
Установи kite-mcp с GitHub (`curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh` на Linux/macOS, или `irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex` на Windows), выполни `kite-mcp doctor --json` для проверки браузера/профиля и добавь `kite` (`kite-mcp --headless`) в конфигурацию моего MCP-клиента.
```

### Установка через Go / Сборка из исходников

```bash
go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest
```

Или сборка из исходников:

```bash
go build -o bin/kite-mcp ./cmd/kite-mcp
```

Диагностика и дымовой тест:

```bash
kite-mcp doctor
echo '{"jsonrpc":"2.0","id":1,"method":"initialize"}' | kite-mcp
```

---

## Doctor

`kite-mcp doctor` проверяет и безопасно исправляет: поиск браузера / доступность `--cdp`, целостность и конфликты `kite-profile.json`, права `0700`/`0600` на `--output-dir` / `--upload-root`, очистку устаревших временных профилей и headless smoke-тест `1 + 1`.

---

## Настройка MCP-клиентов

`kite-mcp` общается по JSON-RPC 2.0 через `stdin`/`stdout` (диагностика выводится в `stderr`).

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

## Обзор 61 инструмента MCP

Полный справочник в [`docs/TOOLS.md`](docs/TOOLS.md).

| Категория | Инструменты |
| :--- | :--- |
| **Навигация и вкладки** | `navigate`, `go_back`, `go_forward`, `reload`, `tabs`, `close_browser`, `resize` |
| **Наблюдение и извлечение** | `snapshot`, `read`, `find`, `grep`, `evaluate`, `get_attribute`, `get_css_styles`, `list_frames`, `get_html`, `list_console_messages` |
| **Взаимодействие и формы** | `click`, `fill`, `fill_form`, `act`, `press_key`, `key_down`, `key_up`, `mouse`, `hover`, `select_option`, `scroll`, `drag`, `handle_dialog`, `upload_file`, `drop` |
| **Ожидание и проверки** | `wait`, `expect` |
| **Хранилище и состояние** | `get_cookies`, `set_cookies`, `clear_cookies`, `local_storage`, `session_storage`, `save_state`, `load_state` |
| **Сеть и производительность** | `route`, `unroute`, `list_routes`, `list_network_requests`, `get_network_request`, `trace_start`, `trace_stop`, `trace_analyze`, `trace_export`, `lighthouse_audit`, `heap_snapshot` |
| **Медиа** | `screenshot`, `pdf`, `screencast_start`, `screencast_stop` |
| **Эмуляция и профили** | `emulate`, `profile_create`, `profile_show`, `profile_export`, `profile_list` |

---

## Безопасность и изоляция

<div align="center">

<img src="docs/assets/kite-stealth-security.jpg" alt="Создано для скрытной и Zero-Trust автоматизации" width="760" />

</div>

- **Изоляция `os.Root`**: все операции чтения/записи MCP ограничены `--output-dir` (`0600`/`0700`).
- **Контроль загрузок**: `upload_file` и `drop` принимают только обычные файлы в `--upload-root` (до 20 файлов, до 10 МиБ каждый) и блокируют `id_rsa`, `.env`, `Login Data`, `Cookies`, `*.pem`.
- **Скрытие секретов**: пароли маскируются как `[redacted]`, если не указан `--include-secrets`.

---

## Связанные проекты

Часть open-source экосистемы [Bizbox.asia](https://github.com/bizbox-asia):

- **[a2a](https://a2a.bizbox.asia)** — единый Rust-бинарник (~4 МБ), связывающий OpenCode, Antigravity, Claude Code, Codex и Gemini между машинами по стандарту A2A + MCP без VPN и открытых портов.
- **[box-adb](https://github.com/bizbox-asia/box-adb)** — ADB-клиент на Rust, до **823× быстрее**, с ~30 MCP-инструментами для автоматизации Android.
- **[boxscan](https://github.com/bizbox-asia/boxscan)** — быстрый кроссплатформенный анализатор диска и интерактивный TUI на Go (альтернатива `ncdu`).

---

## Лицензия

Распространяется по лицензии [PolyForm Noncommercial License 1.0.0](LICENSE). Copyright © 2026 [Bizbox.asia](https://bizbox.asia).
