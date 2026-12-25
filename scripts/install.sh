#!/usr/bin/env sh
# Install kite-mcp on Linux and macOS.
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
#   sh scripts/install.sh [--dir <path>] [--no-doctor] [--from-source]

set -eu

REPO="${KITE_REPO:-bizbox-asia/kite}"
INSTALL_DIR="${KITE_INSTALL_DIR:-$HOME/.local/bin}"
RUN_DOCTOR=1
FROM_SOURCE=0

while [ "$#" -gt 0 ]; do
  case "$1" in
    --dir)
      INSTALL_DIR="$2"
      shift 2
      ;;
    --no-doctor)
      RUN_DOCTOR=0
      shift
      ;;
    --from-source)
      FROM_SOURCE=1
      shift
      ;;
    -h|--help)
      echo "Usage: install.sh [--dir <path>] [--no-doctor] [--from-source]"
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      exit 2
      ;;
  esac
done

detect_os() {
  case "$(uname -s)" in
    Linux*)  echo "linux" ;;
    Darwin*) echo "darwin" ;;
    *)
      echo "Unsupported OS: $(uname -s)" >&2
      exit 1
      ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)  echo "amd64" ;;
    arm64|aarch64) echo "arm64" ;;
    *)
      echo "Unsupported architecture: $(uname -m)" >&2
      exit 1
      ;;
  esac
}

OS="$(detect_os)"
ARCH="$(detect_arch)"
TARGET="$INSTALL_DIR/kite-mcp"
TMP_BIN=""

cleanup() {
  if [ -n "$TMP_BIN" ] && [ -f "$TMP_BIN" ]; then
    rm -f "$TMP_BIN"
  fi
}
trap cleanup EXIT

mkdir -p "$INSTALL_DIR"

installed=0
if [ "$FROM_SOURCE" -eq 0 ] && command -v curl >/dev/null 2>&1; then
  ASSET_URL="https://github.com/$REPO/releases/latest/download/kite-mcp-${OS}-${ARCH}"
  TMP_BIN="$(mktemp "${TMPDIR:-/tmp}/kite-mcp.XXXXXX")"
  echo "Downloading kite-mcp (${OS}/${ARCH}) from GitHub Releases..."
  if curl -fsSL "$ASSET_URL" -o "$TMP_BIN" 2>/dev/null && [ -s "$TMP_BIN" ]; then
    chmod 0755 "$TMP_BIN"
    mv "$TMP_BIN" "$TARGET"
    TMP_BIN=""
    installed=1
  else
    rm -f "$TMP_BIN"
    TMP_BIN=""
    echo "Release binary not found; falling back to Go build..."
  fi
fi

if [ "$installed" -eq 0 ]; then
  if ! command -v go >/dev/null 2>&1; then
    echo "Error: Go 1.27.5+ is required when no prebuilt release binary is available." >&2
    exit 1
  fi
  if [ -f "go.mod" ] && [ -d "cmd/kite-mcp" ]; then
    echo "Building kite-mcp from local source..."
    CGO_ENABLED=0 go build -trimpath -o "$TARGET" ./cmd/kite-mcp
  else
    TMP_SRC="$(mktemp -d "${TMPDIR:-/tmp}/kite-src.XXXXXX")"
    echo "Cloning https://github.com/$REPO.git and building kite-mcp..."
    git clone --depth 1 "https://github.com/$REPO.git" "$TMP_SRC"
    (cd "$TMP_SRC" && CGO_ENABLED=0 go build -trimpath -o "$TARGET" ./cmd/kite-mcp)
    rm -rf "$TMP_SRC"
  fi
  chmod 0755 "$TARGET"
fi

echo "Installed: $TARGET"

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    echo ""
    echo "Add $INSTALL_DIR to your PATH:"
    echo "  export PATH=\"$INSTALL_DIR:\$PATH\""
    ;;
esac

if [ "$RUN_DOCTOR" -eq 1 ]; then
  echo ""
  echo "Running kite-mcp doctor..."
  "$TARGET" doctor || true
fi
