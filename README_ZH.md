# Fly

[English](./README.md) | **简体中文**

一个轻量、原生、跨平台的开源代理客户端（GPL-3.0），基于 Go、[MyGo](https://github.com/egoist/mygo) 与 [Mihomo](https://github.com/MetaCubeX/mihomo) 构建。

## 核心特性

- **共享 Go 核心**：统一生命周期状态机、多订阅管理、三层配置覆写模型（`RawConfig + UserOverride + Metadata`）、并发节点测速与定时任务调度。
- **原生 GPU 桌面端（macOS / Windows / Linux）**：
  - 混合交互体验：**菜单栏快捷弹窗**（左键：节点、订阅、连接）+ 按需打开的**主管理控制台** + 原生右键托盘菜单。
  - 支持浅色 / 深色 / 跟随系统、中英文切换与菜单栏实时网速显示。
  - 系统代理具备修改前自动备份与异常退出防断网自愈机制。
  - 最小权限原则：UI 始终以普通权限运行，TUN 模式由独立特权 Helper 服务（`cmd/helper`）托管。
- **极简单屏移动端（Android 已真机实测，iOS 已就绪）**：
  - 0 Tab 单屏 Material Design 3 布局：连接后将 80% 以上的屏幕空间留给双列节点卡片（`自动选择` 始终置顶，连接后自动静默并发测速）。
  - 原生 Android `VpnService` TUN 集成（`modules/flyvpn`），非 Root 直接将 TUN `fd` 交给 Mihomo 内核，支持 Android 15 16 KB 页对齐。
  - 内置离线二维码扫描（兼容直链与 `clash://install-config?url=...`）、启动自动连接、实时点击测连通延迟。
- **WebDAV 跨设备同步**：
  - 强制 HTTPS，密码仅存操作系统钥匙串（`internal/keyring`），采用原子 `MOVE` 与版本号三向冲突保护，仅同步轻量级配置元数据快照。

## 目录结构

```text
cmd/
  desktop/       桌面端入口（macOS / Windows / Linux）
  helper/        特权 TUN Helper 守护进程
  mobile/        移动端入口（Android / iOS）与 mygo.json
  tools/         超采样应用图标生成器
internal/
  app/           业务编排服务与后台调度器
  autostart/     无提权开机静默自启（macOS / Windows / Linux）
  config/        三层配置模型、YAML 合并与 mihomo -t 校验
  engine/        统一引擎接口与 Mihomo 适配器
  helper/        Helper IPC 通信协议
  i18n/          中英文双语词典
  keyring/       操作系统原生密钥存储
  network/       系统代理控制与防断网恢复
  profile/       多订阅存储与偏好设置持久化
  runtime/       内核生命周期状态机
  subscription/  Clash 订阅拉取与流量/到期头解析
  sync/webdav/   强制 HTTPS 的 WebDAV 同步与冲突保护
modules/flyvpn/  MyGo Kotlin 原生模块（Android VpnService + 扫码）
native/          原生平台参考集成代码（Android / iOS）
platform/        移动端隧道控制器（Android / iOS）
resources/       应用图标、托盘模板与示例配置
scripts/         构建与打包脚本
ui/
  desktop/       桌面端原生 UI（主窗口 + 快捷面板）
  mobile/        移动端原生 UI（单屏 Material Design 3）
```

## 安装

### macOS（Homebrew）

```sh
brew install --cask magalab/tap/fly
```

> 由于 Fly 使用 ad-hoc 签名（未经 Apple 公证），首次打开如被 Gatekeeper 拦截，可在「系统设置 > 隐私与安全性」中允许运行，或执行：
> ```sh
> xattr -dr com.apple.quarantine /Applications/Fly.app
> ```

其他平台（Windows / Linux / Android）安装包可在 [GitHub Releases](https://github.com/magalab/fly/releases) 直接下载。

## 快速开始

### 桌面端（macOS / Windows / Linux）

1. 下载当前平台的 Mihomo 内核至 `./bin/mihomo`：

```sh
./scripts/build/download-mihomo.sh
```

2. 运行静态检查与全量测试：

```sh
go vet ./...
go test ./...
```

3. 启动桌面客户端：

```sh
go run ./cmd/desktop
```

4. 打包 macOS `.app`（ad-hoc 签名）：

```sh
./scripts/package/package-darwin.sh
open build/Fly.app
```

5. （可选）安装 macOS 特权 Helper 以启用 TUN 模式：

```sh
./scripts/build/install-helper-darwin.sh
# 卸载：
./scripts/build/install-helper-darwin.sh --uninstall
```

### Android 端

需要配置 Android SDK（`ANDROID_HOME`）与 NDK（`ANDROID_NDK_HOME`，如 `ndk/27.3.13750724`）。

1. 编译非 Root Android `arm64` 版 Mihomo 内核（`libmihomo.so`，16 KB 页对齐）：

```sh
./scripts/build/build-mihomo-android.sh
```

2. 构建 Android APK / AAB（或连接真机实时调试）：

```sh
./scripts/build/build-android.sh        # 生成 cmd/mobile/dist/android/fly-*.apk 与 .aab
./scripts/build/build-android.sh --dev  # 真机/模拟器实时热重载调试
```

### iOS 端

需要在 macOS 上安装完整版 Xcode（`sudo xcode-select -s /Applications/Xcode.app`）及 iOS Simulator 运行时（真机运行 `NEPacketTunnelProvider` VPN 需付费 Apple Developer 账号并开通 Network Extensions 与 App Groups 能力）。

```sh
./scripts/build/build-ios.sh            # 构建 iOS 模拟器 .app
./scripts/build/build-ios.sh --dev      # iOS 模拟器实时调试
```

### 重新生成全套图标

```sh
./scripts/build/build-icons.sh
```

## 开源协议

GPL-3.0
