#!/usr/bin/env bash
set -euo pipefail

# Builds Mihomo for unrooted Android (GOOS=android GOARCH=arm64) with -tags with_gvisor.
# Patches sing_tun's buildAndroidRules to be a no-op when FileDescriptor > 0 (VpnService TUN),
# keeping full REST API support (PATCH /configs, PUT /configs) while avoiding /data/system/packages.xml.

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
VERSION="${MIHOMO_VERSION:-v1.19.36}"
ANDROID_HOME="${ANDROID_HOME:-/Users/panda/Library/Android/sdk}"
NDK_DIR="${ANDROID_NDK_HOME:-$(ls -d "${ANDROID_HOME}/ndk/"* 2>/dev/null | sort -V | tail -n 1)}"

if [[ -z "${NDK_DIR}" || ! -d "${NDK_DIR}" ]]; then
  echo "Android NDK not found under ${ANDROID_HOME}/ndk" >&2
  exit 1
fi

HOST_TAG="$(ls "${NDK_DIR}/toolchains/llvm/prebuilt" | head -n 1)"
CC="${NDK_DIR}/toolchains/llvm/prebuilt/${HOST_TAG}/bin/aarch64-linux-android24-clang"
OUT="${ROOT_DIR}/modules/flyvpn/kotlin/src/main/jniLibs/arm64-v8a/libmihomo.so"
SRC_DIR="${TMPDIR:-/tmp}/mihomo-src-${VERSION}"

if [[ ! -d "${SRC_DIR}" ]]; then
  echo "Cloning MetaCubeX/mihomo ${VERSION}..."
  git clone --depth 1 --branch "${VERSION}" https://github.com/MetaCubeX/mihomo.git "${SRC_DIR}"
fi

# Patch server_android.go so unrooted VpnService (FileDescriptor > 0) skips reading /data/system/packages.xml.
python3 - "${SRC_DIR}/listener/sing_tun/server_android.go" <<'PY'
import sys, pathlib
p = pathlib.Path(sys.argv[1])
txt = p.read_text()
needle = "func (l *Listener) buildAndroidRules(tunOptions *tun.Options) error {\n"
guard = needle + "\tif tunOptions.FileDescriptor > 0 {\n\t\treturn nil\n\t}\n"
if "\tif tunOptions.FileDescriptor > 0 {" not in txt:
    assert needle in txt, "buildAndroidRules signature not found"
    p.write_text(txt.replace(needle, guard, 1))
    print("Patched server_android.go for unrooted VpnService FileDescriptor.")
else:
    print("server_android.go already patched.")
PY

mkdir -p "$(dirname "${OUT}")"
echo "Building Mihomo ${VERSION} for android/arm64 (-tags with_gvisor, 16KB page aligned)..."
(
  cd "${SRC_DIR}"
  CGO_ENABLED=1 GOOS=android GOARCH=arm64 CC="${CC}" \
    go build -trimpath -tags "with_gvisor" \
    -ldflags "-s -w -X github.com/metacubex/mihomo/constant.Version=${VERSION} -extldflags '-Wl,-z,max-page-size=16384'" \
    -o "${OUT}" .
)
chmod +x "${OUT}"
file "${OUT}"
ls -lh "${OUT}"
