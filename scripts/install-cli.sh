#!/bin/sh
set -eu

cd "$(dirname "$0")/.."

GO_BIN="$(go env GOBIN)"
if [ -z "$GO_BIN" ]; then
    GO_BIN="$(go env GOPATH)/bin"
fi
TARGET="$GO_BIN/nimonstrate"

LDFLAGS="-X github.com/nimling/nimonstrate/nimonstrate.build=${NIMONSTRATE_VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"

mkdir -p "$GO_BIN"
go build -ldflags "$LDFLAGS" -o "$TARGET" .
printf 'installed %s %s\n' "$TARGET" "$("$TARGET" version)"
