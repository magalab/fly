# AGENTS.md — Fly Engineering Guidelines

## 1. MyGo Native-First Rule (Strict)

Fly is built on [MyGo](https://github.com/egoist/mygo). Before writing any custom OS integration, packaging script, or system UI flow, **always inspect MyGo's built-in APIs and official plugins first**:

```sh
go doc github.com/egoist/mygo
ls "$(go list -m -f '{{.Dir}}' github.com/egoist/mygo)/plugins"
```

Do **not** hand-roll what MyGo already provides natively:

- **Desktop Auto-Updates**: Use the official Sparkle-style plugin `github.com/egoist/mygo/plugins/updater` (`mygo.Use(updater.New(...))`, `updater.CheckForUpdates()`, `updater.SetAutomaticChecks()`, `updater.OnInstalled()`). Never build custom check/download/install UI state machines on desktop.
- **Packaging & Releases**: Use `mygo build` across all desktop platforms (`darwin/arm64`, `windows/amd64`, `linux/amd64`) and mobile (`android`). Stage platform-specific binaries (`mihomo`, `fly-helper`, `sample-clash.yaml`) into `cmd/desktop/resources/<os>-<arch>/` so `mygo build` bundles them automatically alongside signed `update-*.json`, `.tar.gz`, and `.delta` incremental patches.
- **App Metadata & Paths**: Read app version via `mygo.App.Version()` and bundled assets via `mygo.App.Path(mygo.PathResources)` rather than hardcoding versions or relative paths.
- **OS Integrations**: Prefer `mygo.App.SetOpenAtLogin()`, `mygo.App.OnOpenURL()` + `urlSchemes` in `mygo.json`, `mygo.Clipboard`, `mygo.Theme`, `mygo.App.Relaunch()`, and `mygo/plugins/*` (`glass`, `sfsymbols`, `camera`, `preferences`, `biometrics`, etc.).
- **Native Modules (`mygo:native`)**: Only add custom Kotlin/Swift code under `modules/` for OS APIs MyGo does not ship (e.g., Android `VpnService`, `TileService`, `AndroidKeyStore`, `FileProvider`), and always regenerate bindings via `mygo generate ./modules/<name>`.

## 2. Platform & Architecture Guardrails

- **UI Privacy**: Never display the bundle identifier (`tech.lury.fly`) in visible user-facing UI text.
- **Windows Subprocesses**: Every `exec.Command` invoked on Windows (`mihomo.exe`, `reg.exe`, etc.) **must** set `SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}` (`CREATE_NO_WINDOW`) so GUI builds never flash a console window.
- **Android Mihomo Core**: Build with `-tags with_gvisor` (never `cmfa`, which disables `PATCH /configs` with HTTP 405), patch `listener/sing_tun/server_android.go` to skip `packages.xml` when `tunOptions.FileDescriptor > 0`, and link with `-Wl,-z,max-page-size=16384` for Android 15 16 KB page alignment.
- **Build Tags**: Always exclude mobile targets on Unix desktop files (`//go:build linux && !android`, `//go:build darwin && !ios`).
- **WebDAV Sync**: Enforce HTTPS only, store credentials exclusively in OS keyring / AndroidKeyStore, fetch synced subscriptions concurrently with independent timeouts, and never silently drop unreachable subscriptions.
- **Homebrew Cask (`magalab/homebrew-tap`)**: Always use modern symbol syntax (`depends_on macos: :ventura`, never `">= :ventura"`).
- **Clean Repo**: Never commit private signing keys (`mygo-update*.key`), `tmp/`, `cmd/desktop/resources/`, `dist/`, `.apk`/`.aab`, or compiled `mihomo` binaries. Do not mention `tmp/` in README docs.

## 3. Pre-Commit / Pre-Release Verification

```sh
go vet ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null ./cmd/desktop
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null ./cmd/desktop
```

When changing `modules/flyvpn` or `ui/mobile`, also verify with `./scripts/build/build-android.sh`.
