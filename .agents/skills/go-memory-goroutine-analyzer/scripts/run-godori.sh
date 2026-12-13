#!/usr/bin/env sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/../../../.." && pwd)
BIN_PATH="$REPO_ROOT/bin/godori"

if [ ! -x "$BIN_PATH" ]; then
  mkdir -p "$REPO_ROOT/bin"
  (cd "$REPO_ROOT" && go build -o "$BIN_PATH" ./cmd/godori)
fi

exec "$BIN_PATH" "$@"
