<div align="center">

<img src="docs/assets/kite-hero.jpg" alt="Kite — Go ブラウザ自動化 & 61 ツール MCP サーバー" width="760" />

# Kite

**Chrome DevTools Protocol (CDP) 上に直接構築された高速 Go ブラウザ自動化コア & 61 ツール MCP サーバー。**

*ページ自身のシグナルで飛ぶ —— Node.js ランタイム不要、盲目的なスリープ不要。*

[![Go](https://img.shields.io/badge/Go-1.27.5%2B-00ADD8?style=flat&logo=go&logoColor=white)](go.mod) [![License](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-orange?style=flat)](LICENSE) [![MCP](https://img.shields.io/badge/MCP-61_tools-8A2BE2?style=flat)](#mcp-ツール一覧) [![OS](https://img.shields.io/badge/OS-Win%20%7C%20macOS%20%7C%20Linux-lightgrey?style=flat)](#動作要件) [![CDP](https://img.shields.io/badge/CDP-Chromium_Family-4285F4?style=flat)](#動作要件)

[選ばれる理由](#-選ばれる理由) · [ベンチマーク](#-ベンチマーク) · [主な機能](#-主な機能) · [クイックスタート](#-クイックスタート) · [Doctor](#-doctor) · [MCP 設定](#-mcp-クライアント設定) · [Go SDK](#-go-sdk) · [61 MCP ツール](#-mcp-ツール一覧)

[English](README.md) · [Tiếng Việt](README.vi.md) · [简体中文](README.zh-CN.md) · **日本語** · [한국어](README.ko.md) · [Bahasa Indonesia](README.id.md) · [Español](README.es.md) · [Français](README.fr.md) · [Deutsch](README.de.md) · [Português](README.pt-BR.md) · [Русский](README.ru.md)

</div>

---

## 選ばれる理由

単一の静的 Go バイナリが **WebSocket または Pipe CDP** で Chromium と直接通信 —— AI エージェントやステルス性・低遅延が求められる自動化のために設計されています：

- **アンチディテクト & `--human-input` 標準搭載** — `Runtime` ドメインはデフォルト無効（`Runtime.enable` 検出を回避）、UA-CH と `navigator.platform` の整合性維持、プロキシ時の WebRTC リーク対策、Fail-Closed な `kite-profile.json`、さらにオプションで三次イージング（cubic-eased）の擬人マウス軌道・タイピングに対応。
- **Rust / Node.js スタックを上回る速度** — 実 GitHub ページにおいて BrowserOS neo (Rust) 比で E2E **3.99× 高速**（ページ読み取り **37.30× 高速**）。Go 側のスナップショットキャッシュと `EvalBatch` 一括実行により実現。
- **推測なしの DOM 安定待機** — 固定 `sleep` の代わりにページ内 Mutation カウンターで安定を検知し、単一コールの `act`（実行 → 安定待機 → アサーション → 差分取得）を提供。
- **エージェント最適化 & トークン節約** — ページネーション対応 `read`/`snapshot`、不可視要素のプルーニング、Go コアとロジックを共有する 61 個のアノテーション付き MCP ツール。
- **Node.js の肥大化ゼロ** — 外部 Go 依存は `gorilla/websocket` のみ。`os.Root` による厳格なパス閉じ込めと、既存タブを壊さない安全な Attach モードを搭載。

---

## ベンチマーク

<div align="center">

<img src="docs/assets/kite-architecture.jpg" alt="Kite アーキテクチャ & パフォーマンスベンチマーク" width="760" />

</div>

### Kite (Go) vs BrowserOS neo (Rust) — 実環境 MCP ベンチマーク

<div align="center">

<img src="docs/assets/kite-vs-browseros.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) ベンチマーク" width="760" />

</div>

**同一タブ再利用による公平な比較**：**15 件のライブ GitHub リポジトリ**（計 30 ステップ：`navigate`/`goto` + 全ページ `read`、両エンジンともエラー 0）で、Kite (Go) は全フェーズで BrowserOS neo (Rust) を上回りました —— **ナビゲーション 2.88× 高速**、**ページ抽出 37.30× 高速**（中央値 **45 ms** vs **1,642 ms**）、**E2E 全体 3.99× 高速**：

| 指標 | Kite (Go) | BrowserOS neo (Rust) | 比較 |
| :--- | ---: | ---: | :--- |
| **全ページ読み取り合計（15 ページ）** | **797 ms** | 29,728 ms | **37.30× 高速** |
| **平均読み取り / ページ** | **53.1 ms**（中央値 45 ms） | 1,981.9 ms（中央値 1,642 ms） | **37.30× 高速** |
| **ナビゲーション合計（15 ページ）** | **23,911 ms** | 68,897 ms | **2.88× 高速** |
| **E2E 合計（30 ステップ）** | **24.72 s** | 98.63 s | **3.99× 高速** |
| **平均合計 / ページ** | **1.65 s**（中央値 1.48 s） | 6.58 s（中央値 6.51 s） | **3.99× 高速** |

*測定条件：両エンジンとも単一タブを再利用（`navigate`/`goto` + `read`）して同一の 15 URL を巡回（実インターネット上の 1 パス測定）。*

<div align="center">

<img src="docs/assets/kite-vs-browseros-full.jpg" alt="Kite (Go) vs BrowserOS neo (Rust) Full Benchmark" width="760" />

</div>

### マイクロベンチマーク & Obstacle Course

測定環境：Windows 10（2× Intel Xeon E5-2697 v2, 24 コア / 48 スレッド）、Go 1.27.5、ヘッドレス Chrome 159.0.8154.113、ローカル `httptest` フィクスチャ（低いほど高速）。詳細は [`docs/BENCHMARK.md`](docs/BENCHMARK.md)（[Tiếng Việt](docs/BENCHMARK.vi.md)）を参照。

| 操作 | Kite | ベースライン / 比較 | 倍率 |
| :--- | ---: | ---: | :--- |
| `GetAttribute`（キャッシュヒット） | **64.58 ns** | Live CDP: 609.23 µs | **9,434×** |
| `EvalBatch`（n=1000, 1 往復） | **7.41 ms** | 1,000 回逐次 `Eval`: 520.92 ms | **70.31×** |
| `Find`（スナップショットキャッシュ） | **9.0 µs** | — | — |
| `Grep`（スナップショットキャッシュ） | **9.5 µs** | 本文 grep: 0.95 ms | **100×** |
| `Snapshot`（500 リンク） | **14.09 ms** | `AXTree`（500 リンク）: 199.70 ms | **14.17×** |
| `Read`（長文 / 500 リンク） | **1.39 ms** / **8.08 ms** | — | — |
| `Navigate`（通常 settle vs no-settle） | **190.89 ms** | No-settle: 102.43 ms | — |
| MCP `ping`（JSON-RPC stdio） | **29.6 µs** | — | — |
| 33 ステージ Obstacle Course（中央値） | **136.1 ms**（no-settle 32.3 ms） | Playwright settle: 153.9 ms | **1.13×** |

---

## 主な機能

- **トークン予算対応 `read` & `snapshot`** — `offset`、`max_chars`、`max_inline`、`save_to` および非表示要素プルーニング（閉じた `<details>`、`display:none`、`visibility:hidden`、`content-visibility:hidden`）。
- **操作可能性チェック & 複合 `wait`** — クリック前の遮蔽ヒットテスト（`pointer-events`/`inert`）と AND 条件の `wait`（`enabled`, `editable`, `checked`, `stable`, `url`, `networkIdle`, カスタム JS）。
- **Iframe・Shadow DOM & 非ブロッキング Route モック** — Shadow DOM とフレームツリーを貫通する安定した ref（`snapshot {frame}`）と、ワイルドカード `route`（`fulfill`/`abort`/`continue`、`delay_ms`）。
- **テレメトリ・監査 & メディア** — O(1) ネットワーク/コンソールリングバッファ（`postData`、タイミング、リダイレクト）、CDP トレース、ヒープスナップショット、Lighthouse、PDF、`ffmpeg` MP4 録画。
- **デフォルトで堅牢** — `os.Root` パス閉じ込め（`0600`/`0700`）、`[redacted]` パスワードマスク、アップロード制限、既存タブを保護する Attach モード。

---

## 動作要件

- **Go 1.27.5+**（[`go.mod`](go.mod) 参照）
- Chromium 系ブラウザ：**Chrome**、**Brave**、**Edge**、または **Chromium**（自動検出、または `KITE_BROWSER` で指定）
- オプション：`lighthouse`（`lighthouse_audit` 用）、`ffmpeg`（`screencast_stop` の `video: true` 用；`KITE_FFMPEG` と `KITE_FFMPEG_ENCODER` で設定可能）

---

## クイックスタート

### ワンラインインストール（推奨）

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex
```

GitHub Releases（または Go ソースビルド）から `kite-mcp` を自動インストールし、`PATH` を設定して `kite-mcp doctor` を実行します。

### AI エージェント向けクイックセットアップ

CLI から `kite` を直接登録：

```bash
# Claude Code
claude mcp add kite -- npx -y @bizbox/kite-mcp --headless

# Codex CLI
codex mcp add kite -- npx -y @bizbox/kite-mcp --headless
```

または以下のプロンプトを **Claude Code・Cursor・OpenCode・Codex・Antigravity** に貼り付けて自動セットアップ：

```text
GitHub から kite-mcp をインストールし（Linux/macOS は `curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh`、Windows は `irm https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.ps1 | iex`）、`kite-mcp doctor --json` でブラウザ環境を確認したうえで、`kite`（`kite-mcp --headless`）を MCP クライアント設定に追加してください。
```

### Go でインストール / ソースからビルド

```bash
go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest
```

またはソースからビルド：

```bash
go build -o bin/kite-mcp ./cmd/kite-mcp
```

診断・自動修復とヘッドレススモークテスト：

```bash
kite-mcp doctor
```

JSON-RPC stdio サーバーの動作確認：

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"initialize"}' | kite-mcp
```

---

## Doctor

`kite-mcp doctor` はブラウザ検出、`--cdp` 接続性、プロファイル（`kite-profile.json`）整合性、`--output-dir` / `--upload-root` のパーミッション（`0700`/`0600`）、古い一時プロファイルの清掃、およびヘッドレスでの `1 + 1` スモークテストを一括チェック・安全な自動修復します。

---

## MCP クライアント設定

`kite-mcp` は `stdin`/`stdout` 上で JSON-RPC 2.0 を話します（診断ログは `stderr` に出力）。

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

`github.com/bizbox-asia/kite/pkg/kite` を Go アプリケーションから直接利用できます：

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

起動済みブラウザへの安全なアタッチ：

```go
b, err := kite.Connect(ctx, "ws://127.0.0.1:9222/devtools/browser/<id>")
```

---

## MCP ツール一覧

Kite は **61 個の MCP ツール**を公開しています。全スキーマとアノテーションは [`docs/TOOLS.md`](docs/TOOLS.md) を参照してください。

| カテゴリ | ツール |
| :--- | :--- |
| **ナビゲーション & タブ** | `navigate`, `go_back`, `go_forward`, `reload`, `tabs`, `close_browser`, `resize` |
| **観測 & 抽出** | `snapshot`, `read`, `find`, `grep`, `evaluate`, `get_attribute`, `get_css_styles`, `list_frames`, `get_html`, `list_console_messages` |
| **操作 & フォーム** | `click`, `fill`, `fill_form`, `act`, `press_key`, `key_down`, `key_up`, `mouse`, `hover`, `select_option`, `scroll`, `drag`, `handle_dialog`, `upload_file`, `drop` |
| **待機 & アサーション** | `wait`, `expect` |
| **ストレージ & 状態** | `get_cookies`, `set_cookies`, `clear_cookies`, `local_storage`, `session_storage`, `save_state`, `load_state` |
| **ネットワーク & 性能** | `route`, `unroute`, `list_routes`, `list_network_requests`, `get_network_request`, `trace_start`, `trace_stop`, `trace_analyze`, `trace_export`, `lighthouse_audit`, `heap_snapshot` |
| **メディア & キャプチャ** | `screenshot`, `pdf`, `screencast_start`, `screencast_stop` |
| **エミュレーション & プロファイル** | `emulate`, `profile_create`, `profile_show`, `profile_export`, `profile_list` |

---

## セキュリティ & パス閉じ込め

<div align="center">

<img src="docs/assets/kite-stealth-security.jpg" alt="ステルス & ゼロトラスト自動化" width="760" />

</div>

- **ファイルシステム閉じ込め（`os.Root`）**：MCP の全ファイル読み書きは `--output-dir`（デフォルト `<cwd>/tmp/`）内に制限され、`..` トラバーサルやシンボリックリンク脱出を拒否します。
- **最小権限**：作成ファイルは `0600`、ディレクトリは `0700`。
- **アップロード保護**：`upload_file` / `drop` は `--upload-root` 内の通常ファイルのみ許可（最大 20 ファイル、10 MiB/ファイル）し、`id_rsa`・`.env`・`Login Data`・`Cookies`・`*.pem` 等を遮断します。
- **シークレット保護**：パスワード入力は `--include-secrets` 指定時を除き `[redacted]` にマスクされます。

---

## ドキュメント

- [`docs/BENCHMARK.md`](docs/BENCHMARK.md) ([Tiếng Việt](docs/BENCHMARK.vi.md)) — ベンチマーク詳細と再現手順
- [`docs/TOOLS.md`](docs/TOOLS.md) — 61 MCP ツールリファレンス（`go run ./cmd/gendocs`）
- [`docs/CHANGELOG.md`](docs/CHANGELOG.md) — リリース履歴
- [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md) ([Tiếng Việt](docs/CONTRIBUTING.vi.md)) — コントリビュートガイド
- [`examples/README.md`](examples/README.md) ([Tiếng Việt](examples/README.vi.md)) — Go SDK サンプル集

---

## 関連プロジェクト

[Bizbox.asia](https://github.com/bizbox-asia) オープンソースツールキット：

- **[a2a](https://a2a.bizbox.asia)** — *「Your agents, on every machine.」* 約 4 MB の単一 Rust バイナリで、複数マシン上の OpenCode、Antigravity、Claude Code、Codex、Gemini を連携させる A2A / MCP ブリッジ。ポート開放・VPN・ランタイム依存不要。
- **[box-adb](https://github.com/bizbox-asia/box-adb)** — Rust で再実装された最大 **823× 高速**な ADB クライアント & AI エージェント向け約 30 MCP ツール。
- **[boxscan](https://github.com/bizbox-asia/boxscan)** — Go 製の高速クロスプラットフォーム・ディスク使用量アナライザー & 対話型 TUI（`ncdu` 代替）。

---

## ライセンス

[PolyForm Noncommercial License 1.0.0](LICENSE) に基づき公開されています。Copyright © 2026 [Bizbox.asia](https://bizbox.asia).
