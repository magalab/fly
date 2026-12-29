#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
APP_NAME="Fly"
BUNDLE_ID="tech.lury.fly"
VERSION="${FLY_VERSION:-0.1.0}"
APP_DIR="${ROOT_DIR}/build/${APP_NAME}.app"
CONTENTS="${APP_DIR}/Contents"
MACOS_DIR="${CONTENTS}/MacOS"
RES_DIR="${CONTENTS}/Resources"

cd "${ROOT_DIR}"

echo "Building ${APP_NAME} (darwin/arm64, zero-CGO, production)..."
mkdir -p "${ROOT_DIR}/build"
CGO_ENABLED=0 go build -trimpath -tags mygo_noinspector -ldflags="-s -w -X github.com/egoist/mygo.production=1 -X github.com/magalab/fly/internal/updater.CurrentVersion=${VERSION}" -o "${ROOT_DIR}/build/fly-darwin-arm64" ./cmd/desktop

echo "Assembling ${APP_DIR} (${BUNDLE_ID})..."
rm -rf "${APP_DIR}"
mkdir -p "${MACOS_DIR}" "${RES_DIR}/bin"

cp "${ROOT_DIR}/build/fly-darwin-arm64" "${MACOS_DIR}/${APP_NAME}"
chmod +x "${MACOS_DIR}/${APP_NAME}"

if [[ -f "${ROOT_DIR}/resources/icons/fly.icns" ]]; then
  cp "${ROOT_DIR}/resources/icons/fly.icns" "${RES_DIR}/fly.icns"
fi

if [[ -f "${ROOT_DIR}/resources/defaults/sample-clash.yaml" ]]; then
  cp "${ROOT_DIR}/resources/defaults/sample-clash.yaml" "${RES_DIR}/sample-clash.yaml"
fi

if [[ -f "${ROOT_DIR}/bin/mihomo" ]]; then
  cp "${ROOT_DIR}/bin/mihomo" "${RES_DIR}/bin/mihomo"
  chmod +x "${RES_DIR}/bin/mihomo"
fi

cat > "${CONTENTS}/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>zh_CN</string>
  <key>CFBundleExecutable</key>
  <string>${APP_NAME}</string>
  <key>CFBundleIdentifier</key>
  <string>${BUNDLE_ID}</string>
  <key>CFBundleName</key>
  <string>${APP_NAME}</string>
  <key>CFBundleDisplayName</key>
  <string>${APP_NAME}</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>${VERSION}</string>
  <key>CFBundleVersion</key>
  <string>${VERSION}</string>
  <key>CFBundleIconFile</key>
  <string>fly.icns</string>
  <key>LSMinimumSystemVersion</key>
  <string>13.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>CFBundleURLTypes</key>
  <array>
    <dict>
      <key>CFBundleURLName</key>
      <string>${BUNDLE_ID}</string>
      <key>CFBundleURLSchemes</key>
      <array>
        <string>fly</string>
        <string>clash</string>
      </array>
    </dict>
  </array>
</dict>
</plist>
EOF

# Default to ad-hoc ("-") signing for local / open-source distribution without App Store.
# Optionally override via CODESIGN_IDENTITY when a Developer ID cert is available.
SIGN_ID="${CODESIGN_IDENTITY:--}"
echo "Signing ${APP_DIR} (identity: ${SIGN_ID})..."
if [[ "${SIGN_ID}" == "-" ]]; then
  if [[ -f "${RES_DIR}/bin/mihomo" ]]; then
    codesign --force --sign - "${RES_DIR}/bin/mihomo"
  fi
  codesign --force --deep --sign - "${APP_DIR}"
else
  if [[ -f "${RES_DIR}/bin/mihomo" ]]; then
    codesign --force --options runtime --sign "${SIGN_ID}" "${RES_DIR}/bin/mihomo"
  fi
  codesign --force --deep --options runtime --sign "${SIGN_ID}" "${APP_DIR}"
fi
codesign --verify --deep --strict "${APP_DIR}"

echo "Packaged and verified: ${APP_DIR}"
du -sh "${APP_DIR}"
