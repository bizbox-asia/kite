#!/usr/bin/env sh
# Install kite-mcp on Linux and macOS dynamically from GitHub Releases (or Go source fallback).
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/bizbox-asia/kite/main/scripts/install.sh | sh
#   sh scripts/install.sh [--version v0.1.0] [--dir <path>] [--no-doctor] [--from-source]

set -eu

REPO="${KITE_REPO:-bizbox-asia/kite}"
VERSION="${KITE_VERSION:-latest}"
INSTALL_DIR="${KITE_INSTALL_DIR:-$HOME/.local/bin}"
RUN_DOCTOR=1
FROM_SOURCE=0

while [ "$#" -gt 0 ]; do
  case "$1" in
    --version)
      VERSION="$2"
      shift 2
      ;;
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
      echo "Usage: install.sh [--version <tag|latest>] [--dir <path>] [--no-doctor] [--from-source]"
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
TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/kite-install.XXXXXX")"

cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

mkdir -p "$INSTALL_DIR"

if [ "$VERSION" = "latest" ]; then
  API_URL="https://api.github.com/repos/$REPO/releases/latest"
else
  API_URL="https://api.github.com/repos/$REPO/releases/tags/$VERSION"
fi

RELEASE_JSON=""
TAG_NAME=""
ASSET_URL=""

if command -v curl >/dev/null 2>&1; then
  RELEASE_JSON="$(curl -fsSL -H "Accept: application/vnd.github+json" "$API_URL" 2>/dev/null || true)"
  if [ -n "$RELEASE_JSON" ]; then
    TAG_NAME="$(printf '%s' "$RELEASE_JSON" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
    ASSET_URL="$(printf '%s\n' "$RELEASE_JSON" | grep -oE '"browser_download_url"[[:space:]]*:[[:space:]]*"[^"]*"' | sed 's/.*"browser_download_url"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/' | grep -E "kite-mcp.*${OS}.*${ARCH}" | head -n 1 || true)"
  fi
  if [ -z "$TAG_NAME" ] && [ "$VERSION" = "latest" ]; then
    TAGS_JSON="$(curl -fsSL -H "Accept: application/vnd.github+json" "https://api.github.com/repos/$REPO/tags?per_page=1" 2>/dev/null || true)"
    TAG_NAME="$(printf '%s' "$TAGS_JSON" | sed -n 's/.*"name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
  fi
fi

installed=0
if [ "$FROM_SOURCE" -eq 0 ] && [ -n "$ASSET_URL" ]; then
  echo "Downloading $ASSET_URL (${TAG_NAME:-latest})..."
  ASSET_FILE="$TMP_DIR/$(basename "$ASSET_URL")"
  if curl -fsSL "$ASSET_URL" -o "$ASSET_FILE" && [ -s "$ASSET_FILE" ]; then
    case "$ASSET_FILE" in
      *.tar.gz|*.tgz)
        tar -xzf "$ASSET_FILE" -C "$TMP_DIR"
        EXTRACTED="$(find "$TMP_DIR" -type f -name 'kite-mcp' | head -n 1 || true)"
        if [ -n "$EXTRACTED" ]; then
          chmod 0755 "$EXTRACTED"
          mv "$EXTRACTED" "$TARGET"
          installed=1
        fi
        ;;
      *.zip)
        unzip -oq "$ASSET_FILE" -d "$TMP_DIR"
        EXTRACTED="$(find "$TMP_DIR" -type f -name 'kite-mcp' | head -n 1 || true)"
        if [ -n "$EXTRACTED" ]; then
          chmod 0755 "$EXTRACTED"
          mv "$EXTRACTED" "$TARGET"
          installed=1
        fi
        ;;
      *)
        chmod 0755 "$ASSET_FILE"
        mv "$ASSET_FILE" "$TARGET"
        installed=1
        ;;
    esac
  fi
fi

if [ "$installed" -eq 0 ]; then
  if ! command -v go >/dev/null 2>&1; then
    echo "Error: No matching release asset found on GitHub and Go is not installed." >&2
    exit 1
  fi
  REF="${TAG_NAME:-main}"
  [ "$VERSION" != "latest" ] && REF="$VERSION"
  SRC_DIR="$TMP_DIR/src"
  echo "No prebuilt asset for ${OS}/${ARCH}; cloning $REPO ($REF) from GitHub..."
  git clone --depth 1 --branch "$REF" "https://github.com/$REPO.git" "$SRC_DIR"
  (cd "$SRC_DIR" && CGO_ENABLED=0 go build -trimpath -o "$TARGET" ./cmd/kite-mcp)
  chmod 0755 "$TARGET"
fi

echo "Installed: $TARGET (${TAG_NAME:-$VERSION})"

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
