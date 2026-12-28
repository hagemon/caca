#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

VERSION="$(python3 -c 'import json; print(json.load(open("mygo.json"))["version"])')"

go tool mygo build -platform darwin/arm64,windows/amd64 -skip-installer

WIN_DIR="build/windows-amd64"
WIN_ZIP="caca-${VERSION}-windows-amd64.zip"
rm -f "${WIN_DIR}/${WIN_ZIP}"
(cd "${WIN_DIR}" && zip -q -9 "${WIN_ZIP}" Caca.exe)

echo ""
echo "Packaged Windows zip: ${WIN_DIR}/${WIN_ZIP}"
ls -lh build/darwin-arm64 "${WIN_DIR}"
