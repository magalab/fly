#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
OUT_DIR="${ROOT_DIR}/bin"
mkdir -p "${OUT_DIR}"

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "${ARCH}" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *)
    echo "Unsupported architecture: ${ARCH}" >&2
    exit 1
    ;;
esac

case "${OS}" in
  darwin|linux) ;;
  *)
    echo "Unsupported OS: ${OS}" >&2
    exit 1
    ;;
esac

TAG="${MIHOMO_VERSION:-}"
if [[ -z "${TAG}" ]]; then
  echo "Resolving latest Mihomo release tag..."
  FINAL_URL="$(curl -fsSL -o /dev/null -w '%{url_effective}' https://github.com/MetaCubeX/mihomo/releases/latest)"
  TAG="${FINAL_URL##*/}"
fi
if [[ -z "${TAG}" || "${TAG}" == "latest" ]]; then
  echo "Failed to determine latest Mihomo release tag (you can pass MIHOMO_VERSION=v1.x.y)" >&2
  exit 1
fi

ASSET="mihomo-${OS}-${ARCH}-${TAG}.gz"
URL="https://github.com/MetaCubeX/mihomo/releases/download/${TAG}/${ASSET}"
TMP_GZ="${OUT_DIR}/${ASSET}"

echo "Downloading ${URL}..."
curl -fL "${URL}" -o "${TMP_GZ}"
gzip -df "${TMP_GZ}"
mv "${OUT_DIR}/mihomo-${OS}-${ARCH}-${TAG}" "${OUT_DIR}/mihomo"
chmod +x "${OUT_DIR}/mihomo"

echo "Installed Mihomo ${TAG} to ${OUT_DIR}/mihomo"
"${OUT_DIR}/mihomo" -v
