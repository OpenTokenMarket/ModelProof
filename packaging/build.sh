#!/usr/bin/env bash
# Build ModelProof for Windows (installer + portable zip) and macOS/Linux.
#   packaging/build.sh [version]
set -euo pipefail
cd "$(dirname "$0")/.."
VERSION="${1:-0.0.1}"
export PATH="$PATH:${GOROOT:+$GOROOT/bin}"
rm -rf dist && mkdir -p dist/win
LD="-s -w -X main.version=$VERSION"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$LD -H=windowsgui" -o dist/win/ModelProof.exe ./cmd/modelproof
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$LD" -o dist/win/modelproof-cli.exe ./cmd/modelproof
cp README.md dist/win/
(cd packaging && makensis -V2 -DVERSION="$VERSION" installer.nsi)
(cd dist/win && zip -qr "../ModelProof-$VERSION-windows-portable.zip" .)
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "$LD" -o "dist/modelproof-$VERSION-macos-arm64" ./cmd/modelproof
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$LD" -o "dist/modelproof-$VERSION-linux-amd64" ./cmd/modelproof
(cd dist && sha256sum ModelProof-Setup-*.exe *.zip modelproof-* > SHA256SUMS)
ls -la dist
