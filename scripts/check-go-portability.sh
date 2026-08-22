#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_BINARY="${GO_BINARY:-go}"
TEMP_ROOT="${TMPDIR:-/tmp}"
BUILD_DIR="$(mktemp -d "$TEMP_ROOT/netpilot-go-portability.XXXXXX")"

cleanup() {
    rm -rf "$BUILD_DIR"
}
trap cleanup EXIT

cd "$REPO_ROOT"

targets=(
    "linux 386 ./internal/routing routing-linux-386.test"
    "linux 386 ./internal/appservice appservice-linux-386.test"
    "linux 386 ./internal/controlv1 controlv1-linux-386.test"
    "linux 386 ./mobile/netpilot mobile-netpilot-linux-386.test"
    "linux 386 ./cmd/netpilot cmd-netpilot-linux-386.test"
    "darwin arm64 ./internal/routing routing-darwin-arm64.test"
    "darwin arm64 ./internal/appservice appservice-darwin-arm64.test"
    "darwin arm64 ./internal/controlv1 controlv1-darwin-arm64.test"
    "darwin arm64 ./mobile/netpilot mobile-netpilot-darwin-arm64.test"
    "darwin arm64 ./cmd/netpilot cmd-netpilot-darwin-arm64.test"
    "windows amd64 ./internal/routing routing-windows-amd64.test.exe"
    "windows amd64 ./internal/appservice appservice-windows-amd64.test.exe"
    "windows amd64 ./internal/controlv1 controlv1-windows-amd64.test.exe"
    "windows amd64 ./mobile/netpilot mobile-netpilot-windows-amd64.test.exe"
    "windows amd64 ./cmd/netpilot cmd-netpilot-windows-amd64.test.exe"
)

for target in "${targets[@]}"; do
    read -r goos goarch package output_name <<< "$target"
    output="$BUILD_DIR/$output_name"
    printf 'go_portability package=%s goos=%s goarch=%s\n' \
        "$package" "$goos" "$goarch"
    env \
        CGO_ENABLED=0 \
        GOOS="$goos" \
        GOARCH="$goarch" \
        "$GO_BINARY" test -c -o "$output" "$package"
    test -s "$output"
done
