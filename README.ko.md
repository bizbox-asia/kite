<div align="center">

<img src="docs/assets/kite-hero.jpg" alt="Kite — Go 브라우저 자동화 및 61개 도구 MCP 서버" width="760" />

# Kite

**Chrome DevTools Protocol (CDP) 위에 직접 구축된 고성능 Go 브라우저 자동화 코어 및 61개 도구 MCP 서버.**

*페이지 자체 신호로 날아오릅니다 — Node.js 런타임 제로, 맹목적인 sleep 제로.*

[![Go](https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat&logo=go&logoColor=white)](go.mod) [![License](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-orange?style=flat)](LICENSE) [![MCP](https://img.shields.io/badge/MCP-61_tools-8A2BE2?style=flat)](#mcp-도구-개요) [![OS](https://img.shields.io/badge/OS-Win%20%7C%20macOS%20%7C%20Linux-lightgrey?style=flat)](#요구-사항) [![CDP](https://img.shields.io/badge/CDP-Chromium_Family-4285F4?style=flat)](#요구-사항)

[왜 Kite인가](#-왜-kite인가) · [벤치마크](#-벤치마크) · [핵심 기능](#-핵심-기능) · [빠른 시작](#-빠른-시작) · [Doctor](#-doctor) · [MCP 설정](#-mcp-클라이언트-설정) · [Go SDK](#-go-sdk) · [61 MCP 도구](#-mcp-도구-개요)

[English](README.md) · [Tiếng Việt](README.vi.md) · [简体中文](README.zh-CN.md) · [日本語](README.ja.md) · **한국어** · [Bahasa Indonesia](README.id.md) · [Español](README.es.md) · [Français](README.fr.md) · [Deutsch](README.de.md) · [Português](README.pt-BR.md) · [Русский](README.ru.md)

</div>

---

## 왜 Kite인가?

단일 정적 Go 바이너리가 **WebSocket 또는 Pipe CDP**로 Chromium과 직접 통신합니다 — AI 에이전트와 스텔스·저지연 자동화를 위해 설계되었습니다:

- **내장 안티 디텍트 & `--human-input`** — `Runtime` 도메인 기본 비활성화(`Runtime.enable` 탐지 회피), UA-CH 및 `navigator.platform` 일관성 유지, 프록시 사용 시 WebRTC 유출 방지, Fail-Closed `kite-profile.json` 프로필, 선택형 3차 이징(cubic-eased) 마우스 궤적 및 타이핑 리듬 지원.
- **Rust 및 Node.js 스택보다 빠른 속도** — 실제 GitHub 페이지에서 BrowserOS neo (Rust) 대비 E2E **3.99× 빠름**(페이지 읽기 **37.30× 빠름**). Go 측 스냅샷 캐싱과 배치 CDP 실행(`EvalBatch`) 기반.
- **추측 없는 DOM 안정 대기** — 고정 `sleep` 대신 페이지 내 Mutation 카운터로 DOM 정지를 감지하며, 단일 호출 `act`(실행 → 안정 대기 → 검증 → diff) 제공.
- **에이전트 최적화 & 토큰 절약** — 페이지네이션 `read`/`snapshot`, 비가시 요소 가지치기, 단일 Go 코어를 공유하는 61개 어노테이션 MCP 도구.
- **Node.js 비대화 제로** — 외부 Go 의존성은 `gorilla/websocket` 단 1개, `os.Root` 경로 격리 및 기존 사용자 탭을 건드리지 않는 안전한 Attach 모드 제공.

---

## 벤치마크

<div align="center">

<img src="docs/assets/kite-architecture.jpg" alt="Kite 아키텍처 및 성능 벤치마크" width="760" />

</div>

### Kite (Go) vs BrowserOS neo (Rust) — 실환경 MCP 벤치마크

<div align="center">

<img src="docs/assets/kite-vs-browseros.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) 벤치마크" width="760" />

</div>

**동일 탭 재사용 공정 비교**: **15개 라이브 GitHub 저장소**(총 30단계: `navigate`/`goto` + 전체 페이지 `read`, 양쪽 모두 오류 0)에서 Kite (Go)는 모든 단계에서 BrowserOS neo (Rust)를 앞섰습니다 — **내비게이션 2.88× 빠름**, **추출 37.30× 빠름**(중앙값 **45 ms** vs **1,642 ms**), **전체 3.99× 빠름**:

| 지표 | Kite (Go) | BrowserOS neo (Rust) | 차이 |
| :--- | ---: | ---: | :--- |
| **전체 페이지 읽기 (15페이지 합계)** | **797 ms** | 29,728 ms | **37.30× 빠름** |
| **평균 읽기 / 페이지** | **53.1 ms** (중앙값 45 ms) | 1,981.9 ms (중앙값 1,642 ms) | **37.30× 빠름** |
| **내비게이션 / Goto (15페이지 합계)** | **23,911 ms** | 68,897 ms | **2.88× 빠름** |
| **전체 E2E 합계 (30단계)** | **24.72 s** | 98.63 s | **3.99× 빠름** |
| **평균 합계 / 페이지** | **1.65 s** (중앙값 1.48 s) | 6.58 s (중앙값 6.51 s) | **3.99× 빠름** |

*측정 참고: 양쪽 모두 단일 탭을 재사용(`navigate`/`goto` + `read`)하여 동일한 15개 URL을 순회한 라이브 인터넷 1회 측정 결과입니다.*

### 마이크로벤치마크 & Obstacle Course

측정 환경: Windows 10 (2× Intel Xeon E5-2697 v2, 24코어 / 48스레드), Go 1.27.5, 헤드리스 Chrome 159.0.8154.113, 로컬 `httptest` 픽스처(낮을수록 우수). 상세 내용은 [`docs/BENCHMARK.md`](docs/BENCHMARK.md) ([Tiếng Việt](docs/BENCHMARK.vi.md)) 참조.

| 작업 | Kite | 기준 / 비교 | 배율 |
| :--- | ---: | ---: | :--- |
| `GetAttribute` (캐시 히트) | **64.58 ns** | Live CDP: 609.23 µs | **9,434×** |
| `EvalBatch` (n=1000, 1왕복) | **7.41 ms** | 순차 `Eval` 1,000회: 520.92 ms | **70.31×** |
| `Find` (스냅샷 캐시) | **9.0 µs** | — | — |
| `Grep` (스냅샷 캐시) | **9.5 µs** | 본문 grep: 0.95 ms | **100×** |
| `Snapshot` (500링크) | **14.09 ms** | `AXTree` (500링크): 199.70 ms | **14.17×** |
| `Read` (장문 / 500링크) | **1.39 ms** / **8.08 ms** | — | — |
| `Navigate` (기본 settle vs no-settle) | **190.89 ms** | No-settle: 102.43 ms | — |
| MCP `ping` (JSON-RPC stdio) | **29.6 µs** | — | — |
| 33단계 Obstacle Course (중앙값) | **136.1 ms** (no-settle 32.3 ms) | Playwright settle: 153.9 ms | **1.13×** |

---

## 핵심 기능

- **토큰 예산 친화적 `read` & `snapshot`** — `offset`, `max_chars`, `max_inline`, `save_to` 및 비가시 요소 가지치기(닫힌 `<details>`, `display:none`, `visibility:hidden`, `content-visibility:hidden`).
- **액션 가능성 검사 & 조합형 `wait`** — 클릭 전 가림 히트 테스트(`pointer-events`/`inert`) 및 AND 조합 대기(`enabled`, `editable`, `checked`, `stable`, `url`, `networkIdle`, 커스텀 JS).
- **Iframe·Shadow DOM & 논블로킹 라우트 모킹** — Shadow DOM과 프레임 트리를 관통하는 안정적인 ref(`snapshot {frame}`)와 와일드카드 `route`(`fulfill`/`abort`/`continue`, `delay_ms`).
- **텔레메트리, 감사 & 미디어** — O(1) 네트워크/콘솔 링 버퍼(`postData`, 타이밍, 리다이렉트), CDP 트레이스, 힙 스냅샷, Lighthouse, PDF, `ffmpeg` MP4 녹화.
- **기본 보안 강화** — `os.Root` 경로 격리(`0600`/`0700`), `[redacted]` 비밀번호 마스킹, 업로드 가드레일, 비파괴 Attach 모드.

---

## 요구 사항

- **Go 1.27.5+** ([`go.mod`](go.mod) 참조)
- Chromium 계열 브라우저: **Chrome**, **Brave**, **Edge**, 또는 **Chromium** (자동 탐지 또는 `KITE_BROWSER` 설정)
- 선택 사항: `lighthouse` (`lighthouse_audit`용), `ffmpeg` (`screencast_stop` `video: true`용; `KITE_FFMPEG`, `KITE_FFMPEG_ENCODER` 지원)

---

## 빠른 시작

### 원라인 설치 (권장)

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
```

GitHub Releases(또는 Go 소스 빌드)에서 `kite-mcp`를 자동 설치하고 `PATH`를 구성한 뒤 `kite-mcp doctor`를 실행합니다.

### AI 에이전트용 빠른 설정

CLI로 `kite` 직접 등록:

```bash
# Claude Code
claude mcp add kite -- npx -y @bizbox/kite-mcp --headless

# Codex CLI
codex mcp add kite -- npx -y @bizbox/kite-mcp --headless
```

또는 아래 프롬프트를 **Claude Code, Cursor, OpenCode, Codex, Antigravity**에 붙여넣어 자동 설치하세요:

```text
GitHub에서 kite-mcp를 설치하고(Linux/macOS: `curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh`, Windows: `irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex`), `kite-mcp doctor --json`으로 브라우저 상태를 확인한 뒤 `kite`(`kite-mcp --headless`)를 내 MCP 클라이언트 설정에 추가해 주세요.
```

### Go로 설치 / 소스 빌드

```bash
go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest
```

또는 소스에서 빌드:

```bash
go build -o bin/kite-mcp ./cmd/kite-mcp
```

진단 및 헤드리스 스모크 테스트 실행:

```bash
kite-mcp doctor
```

JSON-RPC stdio 서버 확인:

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"initialize"}' | kite-mcp
```

---

## Doctor

`kite-mcp doctor`는 브라우저 탐지, `--cdp` 연결성, `kite-profile.json` 무결성 및 충돌 검증, `--output-dir` / `--upload-root` 권한(`0700`/`0600`), 오래된 임시 프로필 정리, 헤드리스 `1 + 1` 스모크 테스트를 한 번에 점검하고 안전하게 자동 복구합니다.

---

## MCP 클라이언트 설정

`kite-mcp`는 `stdin`/`stdout`으로 JSON-RPC 2.0을 통신합니다(진단 로그는 `stderr`로 출력).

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

Go 애플리케이션에서 `github.com/bizbox-asia/kite/pkg/kite`를 직접 사용할 수 있습니다:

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

실행 중인 브라우저에 안전하게 Attach:

```go
b, err := kite.Connect(ctx, "ws://127.0.0.1:9222/devtools/browser/<id>")
```

---

## MCP 도구 개요

Kite는 **61개의 MCP 도구**를 제공합니다. 전체 스키마 및 어노테이션은 [`docs/TOOLS.md`](docs/TOOLS.md)를 확인하세요.

| 분류 | 도구 |
| :--- | :--- |
| **내비게이션 & 탭** | `navigate`, `go_back`, `go_forward`, `reload`, `tabs`, `close_browser`, `resize` |
| **관찰 & 추출** | `snapshot`, `read`, `find`, `grep`, `evaluate`, `get_attribute`, `get_css_styles`, `list_frames`, `get_html`, `list_console_messages` |
| **상호작용 & 폼** | `click`, `fill`, `fill_form`, `act`, `press_key`, `key_down`, `key_up`, `mouse`, `hover`, `select_option`, `scroll`, `drag`, `handle_dialog`, `upload_file`, `drop` |
| **대기 & 검증** | `wait`, `expect` |
| **스토리지 & 상태** | `get_cookies`, `set_cookies`, `clear_cookies`, `local_storage`, `session_storage`, `save_state`, `load_state` |
| **네트워크 & 성능** | `route`, `unroute`, `list_routes`, `list_network_requests`, `get_network_request`, `trace_start`, `trace_stop`, `trace_analyze`, `trace_export`, `lighthouse_audit`, `heap_snapshot` |
| **미디어 & 캡처** | `screenshot`, `pdf`, `screencast_start`, `screencast_stop` |
| **에뮬레이션 & 프로필** | `emulate`, `profile_create`, `profile_show`, `profile_export`, `profile_list` |

---

## 보안 및 경로 격리

<div align="center">

<img src="docs/assets/kite-stealth-security.jpg" alt="스텔스 및 제로 트러스트 자동화" width="760" />

</div>

- **파일시스템 격리 (`os.Root`)**: 모든 MCP 파일 읽고 쓰기는 `--output-dir`(기본 `<cwd>/tmp/`) 내로 제한되며 `..` 순회 및 심볼릭 링크 탈출을 차단합니다.
- **최소 권한**: 생성 파일 `0600`, 디렉터리 `0700`.
- **업로드 가드레일**: `upload_file` / `drop`은 `--upload-root` 내 일반 파일만 허용(최대 20개, 파일당 10 MiB)하며 `id_rsa`, `.env`, `Login Data`, `Cookies`, `*.pem` 등을 차단합니다.
- **비밀번호 마스킹**: `--include-secrets`가 없으면 비밀번호 입력값을 `[redacted]`로 마스킹합니다.

---

## 문서

- [`docs/BENCHMARK.md`](docs/BENCHMARK.md) ([Tiếng Việt](docs/BENCHMARK.vi.md)) — 전체 벤치마크 및 재현 명령
- [`docs/TOOLS.md`](docs/TOOLS.md) — 61개 MCP 도구 자동 생성 레퍼런스 (`go run ./cmd/gendocs`)
- [`docs/CHANGELOG.md`](docs/CHANGELOG.md) — 릴리스 기록
- [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md) ([Tiếng Việt](docs/CONTRIBUTING.vi.md)) — 기여 가이드
- [`examples/README.md`](examples/README.md) ([Tiếng Việt](examples/README.vi.md)) — Go SDK 실행 예제

---

## 관련 프로젝트

[Bizbox.asia](https://github.com/bizbox-asia) 오픈소스 툴킷:

- **[a2a](https://a2a.bizbox.asia)** — *"Your agents, on every machine."* 약 4 MB 단일 Rust 바이너리로 여러 머신의 OpenCode, Antigravity, Claude Code, Codex, Gemini를 연결하는 A2A / MCP 브리지. 포트 개방·VPN·런타임 의존성 불필요.
- **[box-adb](https://github.com/bizbox-asia/box-adb)** — Rust로 재작성된 최대 **823× 빠른** ADB 클라이언트 및 AI 에이전트용 ~30개 MCP 도구.
- **[boxscan](https://github.com/bizbox-asia/boxscan)** — Go로 작성된 고속 크로스 플랫폼 디스크 사용량 분석기 및 대화형 TUI(`ncdu` 대안).

---

## 라이선스

[PolyForm Noncommercial License 1.0.0](LICENSE)에 따라 배포됩니다. Copyright © 2026 [Bizbox.asia](https://bizbox.asia).
