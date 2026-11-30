#!/usr/bin/env bash
# Builds the Unloq Claude Desktop extension: dist/unloq.mcpb
set -euo pipefail
cd "$(dirname "$0")/.."
MCPB="npx -y @anthropic-ai/mcpb@2.1.2"

rm -rf extension/server && mkdir -p extension/server dist
# Universal macOS binary (Apple Silicon + Intel).
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o extension/server/unloq-arm64 ./cmd/unloq
GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o extension/server/unloq-amd64 ./cmd/unloq
lipo -create -output extension/server/unloq extension/server/unloq-arm64 extension/server/unloq-amd64
rm extension/server/unloq-arm64 extension/server/unloq-amd64

$MCPB validate extension/manifest.json
$MCPB pack extension dist/unloq.mcpb
echo "Built dist/unloq.mcpb (double-click to install in Claude Desktop)"
