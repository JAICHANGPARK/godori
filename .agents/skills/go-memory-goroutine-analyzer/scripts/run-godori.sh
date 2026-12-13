#!/usr/bin/env sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/../../../.." && pwd)
BIN_PATH="$REPO_ROOT/bin/godori"

if [ -d "$REPO_ROOT/cmd/godori" ]; then
  needs_build=0
  if [ ! -x "$BIN_PATH" ]; then
    needs_build=1
  elif [ -n "$(find "$REPO_ROOT/cmd" "$REPO_ROOT/internal" "$REPO_ROOT/go.mod" -type f -newer "$BIN_PATH" 2>/dev/null | head -n 1)" ]; then
    needs_build=1
  fi
  if [ "$needs_build" -eq 1 ]; then
    mkdir -p "$REPO_ROOT/bin"
    (cd "$REPO_ROOT" && go build -o "$BIN_PATH" ./cmd/godori)
  fi
  exec "$BIN_PATH" "$@"
fi

if command -v godori >/dev/null 2>&1; then
  exec godori "$@"
fi

echo "error: godori binary not found and $REPO_ROOT/cmd/godori is unavailable" >&2
exit 1
