#!/usr/bin/env bash
set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PREFIX="${PREFIX:-$HOME/.local/bin}"
DO_PULL=0

for arg in "$@"; do
  case "$arg" in
    --pull) DO_PULL=1 ;;
    -h|--help)
      echo "usage: $0 [--pull]   (env: PREFIX=\$HOME/.local/bin)"
      exit 0
      ;;
    *)
      echo "unknown flag: $arg" >&2
      exit 2
      ;;
  esac
done

# Ensure Homebrew Go is discoverable in non-login shells.
if ! command -v go >/dev/null 2>&1 && [ -x /opt/homebrew/bin/go ]; then
  export PATH="/opt/homebrew/bin:$PATH"
fi

if ! command -v go >/dev/null 2>&1; then
  echo "error: go not found in PATH" >&2
  exit 1
fi
if ! command -v clang >/dev/null 2>&1; then
  echo "error: clang not found in PATH" >&2
  exit 1
fi

cd "$REPO_DIR"

if [ "$DO_PULL" -eq 1 ]; then
  git pull --ff-only
fi

go build -o "$REPO_DIR/vrote" .

mkdir -p "$PREFIX"
ln -sf "$REPO_DIR/vrote" "$PREFIX/vrote"
ln -sf "$REPO_DIR/vrote" "$PREFIX/vr"

echo "Installed symlinks:"
echo "  $PREFIX/vrote -> $REPO_DIR/vrote"
echo "  $PREFIX/vr    -> $REPO_DIR/vrote"

case ":$PATH:" in
  *":$PREFIX:"*) ;;
  *)
    echo ""
    echo "NOTE: $PREFIX is not in your current PATH."
    echo "Add this line to ~/.zshenv or ~/.zshrc:"
    echo "  export PATH=\"$PREFIX:\$PATH\""
    ;;
esac

"$PREFIX/vrote" version
