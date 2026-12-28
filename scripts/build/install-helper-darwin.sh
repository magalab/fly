#!/usr/bin/env bash
set -euo pipefail

PLIST="/Library/LaunchDaemons/tech.lury.fly.helper.plist"
BIN_DST="/usr/local/bin/fly-helper"
ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"

if [[ "${1:-}" == "--uninstall" ]]; then
  echo "Uninstalling Fly Privileged Helper (LaunchDaemon)..."
  sudo launchctl bootout system "${PLIST}" 2>/dev/null || true
  sudo rm -f "${PLIST}" "${BIN_DST}" /tmp/fly-helper.sock
  echo "Fly helper uninstalled."
  exit 0
fi

echo "Building fly-helper..."
cd "${ROOT_DIR}"
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o build/fly-helper ./cmd/helper

echo "Installing ${BIN_DST} and ${PLIST} (requires sudo)..."
sudo mkdir -p /usr/local/bin
sudo cp build/fly-helper "${BIN_DST}"
sudo chmod 755 "${BIN_DST}"

sudo tee "${PLIST}" >/dev/null <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>tech.lury.fly.helper</string>
  <key>ProgramArguments</key>
  <array>
    <string>/usr/local/bin/fly-helper</string>
    <string>-socket</string>
    <string>/tmp/fly-helper.sock</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>/var/log/fly-helper.log</string>
  <key>StandardErrorPath</key>
  <string>/var/log/fly-helper.log</string>
</dict>
</plist>
EOF

sudo launchctl bootout system "${PLIST}" 2>/dev/null || true
sudo launchctl bootstrap system "${PLIST}"
echo "Fly Privileged Helper installed and running."
