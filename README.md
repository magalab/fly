# Fly

**English** | [简体中文](./README_ZH.md)

A lightweight, native, cross-platform open-source proxy client (GPL-3.0) powered by Go, [MyGo](https://github.com/egoist/mygo), and [Mihomo](https://github.com/MetaCubeX/mihomo).

## Highlights

- **Shared Go Core**: Unified runtime state machine, multi-subscription manager, 3-layer YAML override engine (`RawConfig + UserOverride + Metadata`), concurrent latency testing, and background schedulers.
- **Native GPU Desktop UI (macOS / Windows / Linux)**:
  - Hybrid UX combining a **Menu Bar Quick Flyout** (left-click: Nodes, Profiles, Connections) with an on-demand **Main Management Console** and a native right-click tray menu.
  - Light / Dark / System themes, bilingual UI (English / Chinese), and optional live menu-bar speed readout.
  - Crash-safe system proxy management with automatic backup & dirty-exit recovery.
  - Least-privilege TUN mode via an isolated privileged helper daemon (`cmd/helper`).
- **Minimalist Single-Screen Mobile UI (Android, iOS ready)**:
  - Tab-free Material Design 3 layout dedicating ~80% of the screen to 2-column proxy node cards once connected (with auto-select pinned to the top and automatic background latency testing).
  - Native Android `VpnService` TUN integration (`modules/flyvpn`) with unrooted Mihomo `tun.file-descriptor` handoff and 16 KB page-size alignment.
  - Built-in offline QR code scanner supporting direct URLs and `clash://install-config?url=...` links, plus auto-connect on launch.
- **Cross-Device WebDAV Sync**:
  - Enforces HTTPS, stores credentials exclusively in the OS keyring (`internal/keyring`), uses atomic `MOVE` with versioned 3-way conflict protection, and syncs lightweight portable metadata snapshots.

## Project Layout

```text
cmd/
  desktop/       Desktop entry point (macOS / Windows / Linux)
  helper/        Privileged TUN helper daemon
  mobile/        Mobile entry point (Android / iOS) + mygo.json
  tools/         Supersampled icon generator
internal/
  app/           Orchestration service & background scheduler
  autostart/     Zero-elevation login autostart (macOS / Windows / Linux)
  config/        3-layer profile model, YAML merge & mihomo -t validation
  engine/        Unified Engine interface & Mihomo adapter
  helper/        Helper IPC protocol
  i18n/          Bilingual English / Chinese dictionary
  keyring/       OS-native secret storage
  network/       System proxy & anti-disconnect recovery
  profile/       Multi-profile store & settings persistence
  runtime/       Engine lifecycle state machine
  subscription/  Clash subscription fetcher & userinfo parser
  sync/webdav/   HTTPS-only WebDAV sync with conflict protection
modules/flyvpn/  MyGo Kotlin native module (Android VpnService + QR scanner)
native/          Platform native reference integrations (Android / iOS)
platform/        Platform-specific tunnel controllers (Android / iOS)
resources/       App icons, tray templates & sample config
scripts/         Build & packaging scripts
ui/
  desktop/       Desktop native UI (Main Window + Quick Flyout)
  mobile/        Mobile native UI (Single-screen Material Design 3)
```

## Installation

### macOS (Homebrew)

```sh
brew install --cask magalab/tap/fly
```

> Since Fly is ad-hoc signed (not notarized by Apple), if macOS Gatekeeper blocks the first launch, allow it in **System Settings > Privacy & Security** or run:
> ```sh
> xattr -dr com.apple.quarantine /Applications/Fly.app
> ```

Prebuilt binaries for macOS, Windows, Linux, and Android are also available on [GitHub Releases](https://github.com/magalab/fly/releases).

## Quick Start

### Desktop (macOS / Windows / Linux)

1. Download the Mihomo binary for your platform into `./bin/mihomo`:

```sh
./scripts/build/download-mihomo.sh
```

2. Run all unit and integration tests:

```sh
go vet ./...
go test ./...
```

3. Run the desktop app:

```sh
go run ./cmd/desktop
```

4. Package a macOS `.app` bundle (ad-hoc signed):

```sh
./scripts/package/package-darwin.sh
open build/Fly.app
```

5. *(Optional)* Install the macOS privileged helper for TUN mode:

```sh
./scripts/build/install-helper-darwin.sh
# Uninstall:
./scripts/build/install-helper-darwin.sh --uninstall
```

### Android

Requires Android SDK (`ANDROID_HOME`) and NDK (`ANDROID_NDK_HOME`, e.g. `ndk/27.3.13750724`).

1. Build the unrooted Android `arm64` Mihomo core (`libmihomo.so`, 16 KB page-aligned):

```sh
./scripts/build/build-mihomo-android.sh
```

2. Build the Android APK & AAB (or launch live-reload on a connected device):

```sh
./scripts/build/build-android.sh        # Builds cmd/mobile/dist/android/fly-*.apk & .aab
./scripts/build/build-android.sh --dev  # Live-reload on connected Android device
```

### iOS

Requires full Xcode on macOS (`sudo xcode-select -s /Applications/Xcode.app`) and an iOS Simulator runtime (real-device `NEPacketTunnelProvider` VPN requires a paid Apple Developer account with Network Extensions + App Groups enabled).

```sh
./scripts/build/build-ios.sh            # Build iOS Simulator .app
./scripts/build/build-ios.sh --dev      # Live-reload on iOS Simulator
```

### Regenerate Icons

```sh
./scripts/build/build-icons.sh
```

## License

GPL-3.0
