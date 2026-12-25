<div align="center">

<img src="docs/assets/kite-hero.jpg" alt="Kite — Go 浏览器自动化与 61 工具 MCP 服务器" width="760" />

# Kite

**基于 Chrome DevTools Protocol (CDP) 构建的高性能 Go 浏览器自动化核心与 61 工具 MCP 服务器。**

*顺应页面自身信号而行 —— 零 Node.js 运行时开销，零盲目等待。*

[![Go](https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat&logo=go&logoColor=white)](go.mod) [![License](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-orange?style=flat)](LICENSE) [![MCP](https://img.shields.io/badge/MCP-61_tools-8A2BE2?style=flat)](#mcp-工具总览) [![OS](https://img.shields.io/badge/OS-Win%20%7C%20macOS%20%7C%20Linux-lightgrey?style=flat)](#环境要求) [![CDP](https://img.shields.io/badge/CDP-Chromium_Family-4285F4?style=flat)](#环境要求)

[为什么选择 Kite](#-为什么选择-kite) · [性能基准](#-性能基准) · [核心能力](#-核心能力) · [快速开始](#-快速开始) · [Doctor](#-doctor) · [MCP 配置](#-mcp-客户端配置) · [Go SDK](#-go-sdk) · [61 个 MCP 工具](#-mcp-工具总览)

[English](README.md) · [Tiếng Việt](README.vi.md) · **简体中文** · [日本語](README.ja.md) · [한국어](README.ko.md) · [Bahasa Indonesia](README.id.md) · [Español](README.es.md) · [Français](README.fr.md) · [Deutsch](README.de.md) · [Português](README.pt-BR.md) · [Русский](README.ru.md)

</div>

---

## 为什么选择 Kite？

单一静态 Go 二进制文件，通过 **WebSocket 或 Pipe CDP** 直接与 Chromium 通信 —— 专为 AI Agent 与高隐匿性、低延迟自动化而打造：

- **内置反检测与 `--human-input`** — 默认关闭 `Runtime` 域（避免 `Runtime.enable` 指纹泄露），自动对齐 UA-CH 与 `navigator.platform`，代理自动启用 WebRTC 防泄露策略，Fail-Closed 的 `kite-profile.json` 配置档案，以及可选的三次缓动（cubic-eased）拟人鼠标轨迹与打字节奏。
- **快于 Rust 与 Node.js 技术栈** — 在真实 GitHub 页面上端到端比 BrowserOS neo (Rust) 快 **3.99×**（页面读取快 **37.30×**），由 Go 端快照缓存与批量 CDP 执行（`EvalBatch`）驱动。
- **零猜测 DOM 稳定等待** — 通过页面内 Mutation 计数器感知 DOM 静止（替代固定 `sleep`），配合单次调用的 `act`（执行 → 等待稳定 → 断言验证 → 快照对比）。
- **Agent 优先与 Token 预算友好** — 支持分页 `read`/`snapshot`、可见性裁剪与 61 个带注释的 MCP 工具，与 Go SDK 共用同一核心。
- **告别 Node.js 臃肿** — 仅 1 个外部 Go 依赖（`gorilla/websocket`），严格 `os.Root` 路径沙箱隔离，以及不破坏用户已有标签页的 Attach 模式。

---

## 性能基准

<div align="center">

<img src="docs/assets/kite-architecture.jpg" alt="Kite 架构与性能基准" width="760" />

</div>

### Kite (Go) vs BrowserOS neo (Rust) — 真实 MCP 基准测试

<div align="center">

<img src="docs/assets/kite-vs-browseros.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) 性能对比" width="760" />

</div>

**同标签页公平对比**：在 **15 个真实 GitHub 仓库**（共 30 步：`navigate`/`goto` + 全页 `read`，单轮 0 错误）上，Kite (Go) 在每个阶段均领先 BrowserOS neo (Rust) —— **导航快 2.88×**，**页面提取快 37.30×**（中位数 **45 ms** vs **1,642 ms**），**端到端快 3.99×**：

| 指标 | Kite (Go) | BrowserOS neo (Rust) | 差距 |
| :--- | ---: | ---: | :--- |
| **全页读取总耗时（15 页）** | **797 ms** | 29,728 ms | **快 37.30×** |
| **平均单页读取** | **53.1 ms**（中位数 45 ms） | 1,981.9 ms（中位数 1,642 ms） | **快 37.30×** |
| **导航 / Goto 总耗时（15 页）** | **23,911 ms** | 68,897 ms | **快 2.88×** |
| **端到端总耗时（30 步）** | **24.72 s** | 98.63 s | **快 3.99×** |
| **平均单页总耗时** | **1.65 s**（中位数 1.48 s） | 6.58 s（中位数 6.51 s） | **快 3.99×** |

*测试说明：双方均复用单个标签页（`navigate`/`goto` + `read`）访问完全相同的 15 个 URL；真实公网单轮快照。*

### 微基准测试与 Obstacle Course

测试环境：Windows 10（2× Intel Xeon E5-2697 v2，24 核 / 48 线程）、Go 1.27.5、无头 Chrome 159.0.8154.113、本地 `httptest` 夹具（越低越好）。完整方法论、硬件信息与复现命令见 [`docs/BENCHMARK.md`](docs/BENCHMARK.md)（[Tiếng Việt](docs/BENCHMARK.vi.md)）。

| 操作 | Kite | 基准 / 对比 | 加速比 |
| :--- | ---: | ---: | ---: |
| `GetAttribute`（缓存命中） | **64.58 ns** | 实时 CDP: 609.23 µs | **9,434×** |
| `EvalBatch`（n=1000，1 次往返） | **7.41 ms** | 1,000 次串行 `Eval`: 520.92 ms | **70.31×** |
| `Find`（快照缓存） | **9.0 µs** | — | — |
| `Grep`（快照缓存） | **9.5 µs** | 正文 grep: 0.95 ms | **100×** |
| `Snapshot`（500 个链接） | **14.09 ms** | `AXTree`（500 个链接）: 199.70 ms | **14.17×** |
| `Read`（长文 / 500 个链接） | **1.39 ms** / **8.08 ms** | — | — |
| `Navigate`（默认等待 vs 无等待） | **190.89 ms** | 无等待: 102.43 ms | — |
| MCP `ping`（JSON-RPC stdio） | **29.6 µs** | — | — |
| 33 关 Obstacle Course（中位数） | **136.1 ms**（无等待 32.3 ms） | Playwright settle: 153.9 ms | **1.13×** |

---

## 核心能力

- **Token 预算友好的 `read` 与 `snapshot`** — 支持 `offset`、`max_chars`、`max_inline`、`save_to`，并自动裁剪折叠 `<details>`、`display:none`、`visibility:hidden`、`content-visibility:hidden` 元素。
- **可操作性检查与组合 `wait`** — 点击前进行遮挡命中测试（`pointer-events`/`inert`）；支持 AND 组合等待条件（`enabled`、`editable`、`checked`、`stable`、`url`、`networkIdle`、自定义 JS）。
- **Iframe、Shadow DOM 与非阻塞路由 Mock** — 跨 Shadow DOM 与 Frame 树保持稳定 ref（`snapshot {frame}`）；支持通配符 `route`（`fulfill`/`abort`/`continue` 及非阻塞 `delay_ms`）。
- **遥测、性能剖析与媒体捕获** — O(1) 网络/控制台环形缓冲区（`postData`、耗时、重定向）、CDP Trace、堆快照、Lighthouse、PDF 与 `ffmpeg` MP4 录屏。
- **默认安全加固** — `os.Root` 路径沙箱（`0600`/`0700`）、`[redacted]` 密码掩码、上传目录与敏感文件名校验、非破坏性 Attach 模式。

---

## 环境要求

- **Go 1.27.5+**（见 [`go.mod`](go.mod)）
- Chromium 内核浏览器：**Chrome**、**Brave**、**Edge** 或 **Chromium**（自动探测，或通过 `KITE_BROWSER` 指定）
- 可选：`lighthouse`（用于 `lighthouse_audit`），`ffmpeg`（用于 `screencast_stop` 的 `video: true`；可通过 `KITE_FFMPEG` 与 `KITE_FFMPEG_ENCODER` 配置）

---

## 快速开始

### 一行命令安装（推荐）

**Linux / macOS：**

```bash
curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
```

**Windows (PowerShell)：**

```powershell
irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
```

脚本会自动从 GitHub Releases（或回退到 Go 源码）安装 `kite-mcp`，配置 `PATH`，并运行 `kite-mcp doctor`。

### AI Agent 快速配置

通过 CLI 直接注册 `kite`：

```bash
# Claude Code
claude mcp add kite -- npx -y @bizbox/kite-mcp --headless

# Codex CLI
codex mcp add kite -- npx -y @bizbox/kite-mcp --headless
```

或将以下 Prompt 直接粘贴给 **Claude Code、Cursor、OpenCode、Codex 或 Antigravity**，让 Agent 自动完成安装与检测：

```text
从 GitHub 安装 kite-mcp（Linux/macOS 运行 `curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh`，Windows 运行 `irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex`），运行 `kite-mcp doctor --json` 验证浏览器与配置状态，并将 `kite`（`kite-mcp --headless`）添加到我的 MCP 客户端配置中。
```

### 使用 Go 安装 / 从源码构建

```bash
go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest
```

或从源码构建：

```bash
go build -o bin/kite-mcp ./cmd/kite-mcp
```

运行内置健康检查与无头冒烟测试：

```bash
kite-mcp doctor
```

冒烟测试 JSON-RPC stdio 服务器：

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"initialize"}' | kite-mcp
```

---

## Doctor

`kite-mcp doctor` 是一键自检与安全自动修复子命令，用于验证浏览器环境、权限与配置档案：

```bash
kite-mcp doctor
kite-mcp doctor --json
kite-mcp doctor --fix=false
kite-mcp doctor --strict
kite-mcp doctor --user-data-dir ./profiles/shop --timezone Asia/Ho_Chi_Minh --locale vi-VN
```

主要检查项：浏览器自动发现 / `--cdp` 可达性、`--proxy`/`--timezone`/`--locale`/`--user-agent` 配置、输出与上传根目录权限（`0700`/`0600`）、`kite-profile.json` 完整性与冲突校验、过期临时 Profile 清理、以及无头浏览器 `1 + 1` 冒烟测试。

---

## MCP 客户端配置

`kite-mcp` 通过 `stdin`/`stdout` 使用 JSON-RPC 2.0 通信（所有诊断日志输出到 `stderr`）。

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

在 Go 应用中直接引入 `github.com/bizbox-asia/kite/pkg/kite`：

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

Attach 到正在运行的浏览器（不接管也不关闭用户已有标签页）：

```go
b, err := kite.Connect(ctx, "ws://127.0.0.1:9222/devtools/browser/<id>")
```

---

## MCP 工具总览

Kite 提供 **61 个 MCP 工具**，包含完整 JSON Schema 与 MCP 注解（`readOnlyHint`、`destructiveHint`、`idempotentHint`、`openWorldHint`）。完整文档见 [`docs/TOOLS.md`](docs/TOOLS.md)。

| 类别 | 工具 |
| :--- | :--- |
| **导航与标签页** | `navigate`, `go_back`, `go_forward`, `reload`, `tabs`, `close_browser`, `resize` |
| **观察与提取** | `snapshot`, `read`, `find`, `grep`, `evaluate`, `get_attribute`, `get_css_styles`, `list_frames`, `get_html`, `list_console_messages` |
| **交互与表单** | `click`, `fill`, `fill_form`, `act`, `press_key`, `key_down`, `key_up`, `mouse`, `hover`, `select_option`, `scroll`, `drag`, `handle_dialog`, `upload_file`, `drop` |
| **等待与断言** | `wait`, `expect` |
| **存储与状态** | `get_cookies`, `set_cookies`, `clear_cookies`, `local_storage`, `session_storage`, `save_state`, `load_state` |
| **网络与性能** | `route`, `unroute`, `list_routes`, `list_network_requests`, `get_network_request`, `trace_start`, `trace_stop`, `trace_analyze`, `trace_export`, `lighthouse_audit`, `heap_snapshot` |
| **媒体与捕获** | `screenshot`, `pdf`, `screencast_start`, `screencast_stop` |
| **模拟与配置档案** | `emulate`, `profile_create`, `profile_show`, `profile_export`, `profile_list` |

---

## 安全与路径沙箱

<div align="center">

<img src="docs/assets/kite-stealth-security.jpg" alt="专为隐匿与零信任自动化打造" width="760" />

</div>

- **文件系统沙箱（`os.Root`）**：所有 MCP 文件读写均限制在 `--output-dir`（默认 `<cwd>/tmp/`）内，拦截绝对路径（除非开启 `--allow-absolute-paths`）、`..` 穿越、UNC/设备路径、Windows 保留名、控制字符及符号链接逃逸。
- **最小权限**：新建文件权限 `0600`，新建目录权限 `0700`。
- **上传防护**：`upload_file` 与 `drop` 仅允许 `--upload-root` 内的常规文件（最多 20 个、单文件最大 10 MiB），拦截 `id_rsa`、`.env`、`Login Data`、`Cookies`、`*.pem` 等敏感文件名。
- **敏感信息掩码**：`snapshot` 与 `get_attribute` 默认将密码框值替换为 `[redacted]`（除非显式传入 `--include-secrets`）。
- **反检测与运行时隔离**：默认关闭 `Runtime` 与 `Log` CDP 域（`--runtime-events` 按需开启），`--proxy` 自动附加 WebRTC 防泄露策略。

---

## 文档

- [`docs/BENCHMARK.md`](docs/BENCHMARK.md) ([Tiếng Việt](docs/BENCHMARK.vi.md)) — 完整基准测试、方法论与复现命令
- [`docs/TOOLS.md`](docs/TOOLS.md) — 61 个 MCP 工具自动生成参考（`go run ./cmd/gendocs`）
- [`docs/CHANGELOG.md`](docs/CHANGELOG.md) — 版本历史
- [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md) ([Tiếng Việt](docs/CONTRIBUTING.vi.md)) — 贡献指南与 PR 检查清单
- [`examples/README.md`](examples/README.md) ([Tiếng Việt](examples/README.vi.md)) — 可运行的 Go SDK 示例

---

## 相关项目

[Bizbox.asia](https://github.com/bizbox-asia) 开源工具生态：

- **[a2a](https://a2a.bizbox.asia)** — *“Your agents, on every machine.”* 约 4 MB 的单文件 Rust 二进制程序，将多台机器上的 OpenCode、Antigravity、Claude Code、Codex 与 Gemini 组成协作网络；支持 A2A 标准与 MCP 桥接，无需开放端口、无需 VPN、零运行时依赖。可与 Kite 配合跨机委派浏览器任务。
- **[box-adb](https://github.com/bizbox-asia/box-adb)** — 使用 Rust 重写的 ADB 客户端，最高提速 **823×**：支持热会话、结构化 UI 树、原生 UTF-8 输入、高速截图、双向文件传输、Logcat、Wi-Fi 配对及约 30 个 AI Agent MCP 工具。
- **[boxscan](https://github.com/bizbox-asia/boxscan)** — Go 编写的跨平台磁盘空间分析器与交互式 TUI（`ncdu` 替代品），数秒内扫描数百万文件并原地清理。

---

## 开源协议

基于 [PolyForm Noncommercial License 1.0.0](LICENSE) 发布。Copyright © 2026 [Bizbox.asia](https://bizbox.asia).
