#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
MYGO_CLI="github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17"

if [[ -z "${ANDROID_HOME:-}" ]]; then
  echo "ANDROID_HOME is not set. Please install Android SDK and export ANDROID_HOME." >&2
  exit 1
fi

if [[ -z "${ANDROID_NDK_HOME:-}" ]] && [[ ! -d "${ANDROID_HOME}/ndk" ]]; then
  echo "Android NDK not found under ${ANDROID_HOME}/ndk. Install NDK via Android Studio SDK Manager (or sdkmanager 'ndk;27.2.12479018')." >&2
  exit 1
fi

cd "${ROOT_DIR}"

if [[ "${1:-}" == "--dev" ]]; then
  echo "Starting MyGo Mobile live-reload on connected Android device/emulator..."
  exec go run "${MYGO_CLI}" dev -platform android ./cmd/mobile
fi

echo "Building Fly Android APK/AAB (tech.lury.fly)..."
exec go run "${MYGO_CLI}" build -platform android ./cmd/mobile
