#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
MYGO_CLI="github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17"

if ! command -v xcrun >/dev/null 2>&1; then
  echo "Xcode command line tools (xcrun) not found. Please install Xcode." >&2
  exit 1
fi

cd "${ROOT_DIR}"

if [[ "${1:-}" == "--dev" ]]; then
  echo "Starting MyGo Mobile live-reload on booted iOS Simulator (tech.lury.fly)..."
  exec go run "${MYGO_CLI}" dev -platform ios ./cmd/mobile
fi

echo "Building Fly iOS Simulator .app (tech.lury.fly)..."
exec go run "${MYGO_CLI}" build -platform ios/simulator ./cmd/mobile
