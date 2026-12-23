# NetPilot 对应源码与构建说明 / Corresponding Source Guide (Preview)

> 状态：**Preview** 预览版开源构建与 GPL 对应源码合规指南（`GPL-3.0-only`）。
>
> Status: **Preview** open-source build and GPL corresponding-source packaging guide (`GPL-3.0-only`).

---

## 简体中文

NetPilot 自有源码采用 `GPL-3.0-only` 协议授权（见根目录 `LICENSE`），编译产物内嵌附带 NetPilot 补丁的 Mihomo 源码树（`third_party/mihomo/`，GPL-3.0）及 `THIRD_PARTY_NOTICES.md` 所列第三方开源组件。任何分发 NetPilot Android APK/AAB 或桌面端二进制程序的主体，均须按 GPL 条款提供与所分发二进制**精确匹配的完整对应源码（Corresponding Source）**。

### 1. 完整对应源码组成

与某一二进制构建精确对应的源码包须完整包含：

- `cmd/`、`internal/`、`mobile/` 与 `ui/flutter/` 应用核心、跨端界面及各平台宿主源码；
- `contracts/` Protobuf 契约定义、已提交的跨语言生成绑定与 `fixtures/` 公开脱敏测试夹具；
- `third_party/mihomo/` 内嵌内核源码、全部 NetPilot 数据面补丁说明（`NETPILOT_PATCH.md`）及配套回归测试；
- `Makefile`、Gradle Wrapper、构建与校验脚本（`scripts/`）以及所有依赖锁定文件（`go.mod`、`go.sum`、`ui/flutter/pubspec.lock`、`geodata-lock.properties`）；
- `LICENSE`、`THIRD_PARTY_NOTICES.md`、`PRIVACY.md` 与本 `SOURCE.md` 说明文件。

> **安全红线**：源码归档包内严禁混入任何私人代理 YAML 文件、签名密钥库（Keystore）与口令、本机临时构建缓存或用户导出的诊断日志。

### 2. 构建与验证

在仓库根目录运行命令。只编译 CLI 需要 Go 和 Make。Android 构建还需要下表中的工具。环境变量脚本设置路径，初次安装工具、下载依赖与准备缓存需要联网。

| 组件 | 构建依据 |
| --- | --- |
| 主机 Go | `go.mod` 指定 1.25.5。`gomobile` 和 `gobind` 用同一模块版本 |
| Android AAR 专用 Go | `scripts/toolchains/android-go.json` 锁定 1.26.8，通过 `make android-go-toolchain` 准备 |
| Flutter 与 Dart | Flutter 3.44.4 及其自带的 Dart。具体修订见 `.github/workflows/quality.yml` |
| Android | JDK 17、SDK 命令行工具、API 36、Build-Tools 36.0.0、NDK 29.0.14206865 |
| 跨语言绑定 | 重新生成或校验时使用 `protoc` 3.20.1 |

```bash
# 只使用仓库提供的示例。编译后的 YAML 可能包含密钥。
make build
bin/netpilot import fixtures/mihomo/basic.yaml
private_dir="$(mktemp -d)"
bin/netpilot compile fixtures/mihomo/basic.yaml --out "$private_dir/compiled.yaml"
```

**Android 开发包**。在 Linux 上，默认工具目录为 `$HOME/.local/share/netpilot-toolchains`。如使用其他安装位置，在载入脚本前设置 `ANDROID_HOME`、`FLUTTER_HOME` 和 `JAVA_HOME`。确保 Go 安装的可执行文件在 `PATH` 内。

```bash
source scripts/env.sh
mobile_version="$(go list -m -f '{{.Version}}' golang.org/x/mobile)"
go install "golang.org/x/mobile/cmd/gomobile@$mobile_version"
go install "golang.org/x/mobile/cmd/gobind@$mobile_version"
gomobile init
make android-go-toolchain
(cd ui/flutter && flutter pub get --enforce-lockfile)
make apk
```

**Android 签名包**。仅在本机的安全环境中设置 `NETPILOT_ANDROID_KEYSTORE`、`NETPILOT_ANDROID_STORE_PASSWORD`、`NETPILOT_ANDROID_KEY_ALIAS`、`NETPILOT_ANDROID_KEY_PASSWORD` 和 `NETPILOT_ANDROID_CERT_SHA256`。使用仓库外的绝对密钥库路径，限制为本人可读写。预检会核对实际签名证书。

```bash
make release-signing-env
make release-apk-arm64
```

标准包和 Full 包都从 `ui/flutter/pubspec.yaml` 读取版本名与基础构建号。ARM64 分包会在基础构建号上加 2000。准备下一版时，把 `Makefile` 中的 `ANDROID_PREVIOUS_ARM64_VERSION_CODE` 更新为已分发的最高安装版本号，包括需要覆盖升级的试用包。先运行 `make check-release-version`。新版本号不够高时，两个签名构建入口都会停止。以最终 APK 清单中的 `versionCode` 为准。要原位升级，需使用兼容的签名和更高的安装版本号。发布说明应列出 APK 文件的 SHA-256、签名证书指纹与对应源码标签。如有未提交改动，一并提供构建时的源码快照，分别校验源码和安装包。

**桌面**。Ubuntu `amd64` 运行 `make desktop-linux` 生成桌面运行包，`make desktop-deb-linux` 会先构建再生成安装包。原生 Windows `x64` 需安装 Go、Flutter 和 Visual Studio C++ 桌面工具。运行 `.\scripts\package_desktop_windows.ps1` 生成便携包，另加 `-BuildInstaller` 需 Inno Setup 6.3 或更新版本。

**验证**。`make test-scripts` 检查脚本、文档和架构约束。`make test-go` 包含本地网络实验。Linux 上的 `make verify-local` 需要可用的用户和网络命名空间、Bubblewrap、完整的离线依赖以及预先准备的 Gradle 只读缓存。该流程隔离了手机和模拟器，不能取代设备实测。

### 3. 内容寻址确定性 Preview 归档包

在已配置好锁定工具链（Go、Flutter、JDK 17、Android SDK/NDK、`protoc`）的 Linux 主机上，可将隔离构建出的 ARM64 Debug Preview 安装包与确定性源码快照（`source.tar.gz`）、制品清单（`manifest.json`）及 CycloneDX 1.6 软件物料清单（`sbom.cdx.json`）一次性打包到仓库外的全新绝对路径：

```bash
make build-preview-bundle-arm64 ANDROID_PREVIEW_OUT=/tmp/netpilot-preview-candidate
```

若你已拥有一组相互匹配的 ARM64 Debug App APK、AAR、AndroidTest APK 及 v2 构建证据文件，也可直接校验并封装该候选产物：

```bash
make preview-bundle-arm64 \
  ANDROID_PREVIEW_BUILD_EVIDENCE=/absolute/path/candidate-build-evidence.txt \
  ANDROID_PREVIEW_OUT=/tmp/netpilot-preview-candidate
```

该流程面向 Debug 候选包，不附带 AndroidTest APK。归档前请检查所有输入，尤其是未提交的改动，并核对最终文件清单。

---

## English

NetPilot-owned source code is licensed under `GPL-3.0-only` (see `LICENSE`), and compiled binaries embed a patched Mihomo tree (`third_party/mihomo/`, GPL-3.0) together with the third-party dependencies documented in `THIRD_PARTY_NOTICES.md`. Anyone distributing an Android APK/AAB or desktop binary of NetPilot must provide the complete Corresponding Source matching the exact distributed binary under the terms of the GPL.

### 1. Corresponding Source Contents

A complete source distribution matching a binary release includes:

- `cmd/`, `internal/`, `mobile/`, and `ui/flutter/` core, UI, and native host sources;
- `contracts/` Protobuf schemas, committed generated language bindings, and sanitized public fixtures (`fixtures/`);
- `third_party/mihomo/`, including all NetPilot data-plane patches (`NETPILOT_PATCH.md`) and regression tests;
- `Makefile`, Gradle wrapper files, packaging/verification scripts (`scripts/`), and dependency lockfiles (`go.mod`, `go.sum`, `ui/flutter/pubspec.lock`, `geodata-lock.properties`);
- `LICENSE`, `THIRD_PARTY_NOTICES.md`, `PRIVACY.md`, and this `SOURCE.md` guide.

Never include private proxy YAML profiles, signing keystores/passwords, local build caches, or user diagnostic exports inside a source archive.

### 2. Build and verification

Run commands from the repository root. The CLI needs Go and Make. For Android, use Go 1.25.5 on the host, Flutter 3.44.4 with its bundled Dart, JDK 17, SDK command-line tools, API 36, Build-Tools 36.0.0 and NDK 29.0.14206865. Binding verification uses `protoc` 3.20.1. See `.github/workflows/quality.yml` for tool revisions. Initial installation and dependency downloads require network access.

**Android Debug.** On Linux, `scripts/env.sh` sets paths under `$HOME/.local/share/netpilot-toolchains` by default. For other locations, set `ANDROID_HOME`, `FLUTTER_HOME` and `JAVA_HOME` before sourcing the script. Include Go's binary installation directory in `PATH`.

```bash
source scripts/env.sh
mobile_version="$(go list -m -f '{{.Version}}' golang.org/x/mobile)"
go install "golang.org/x/mobile/cmd/gomobile@$mobile_version"
go install "golang.org/x/mobile/cmd/gobind@$mobile_version"
gomobile init
make android-go-toolchain
(cd ui/flutter && flutter pub get --enforce-lockfile)
make apk
```

The AAR build uses Go 1.26.8 as pinned in `scripts/toolchains/android-go.json`.

**Signed Android Release.** Supply `NETPILOT_ANDROID_KEYSTORE`, `NETPILOT_ANDROID_STORE_PASSWORD`, `NETPILOT_ANDROID_KEY_ALIAS`, `NETPILOT_ANDROID_KEY_PASSWORD` and `NETPILOT_ANDROID_CERT_SHA256` through a private environment. Use an absolute path to an owner-only keystore outside the checkout.

```bash
make release-signing-env
make release-apk-arm64
```

Standard and Full builds read the version name and build number from `ui/flutter/pubspec.yaml`. The ARM64 split adds 2000 to the base number. Before the next release, set `ANDROID_PREVIOUS_ARM64_VERSION_CODE` in `Makefile` to the highest version code already distributed, including signed trials that need in-place upgrades. Run `make check-release-version`. Both ARM64 builds reject a version code that does not advance. Verify the final `versionCode` in the APK. An upgrade needs a compatible signing key and a higher version code. Record the APK SHA-256, certificate fingerprint and matching source tag in the release notes. If the working tree has uncommitted changes, supply its exact source snapshot and checksums for both artifacts.

**Desktop.** Build on Ubuntu `amd64` with `make desktop-linux` or `make desktop-deb-linux`. On native Windows `x64` with Go, Flutter and the Visual Studio C++ desktop tools, run `.\scripts\package_desktop_windows.ps1` for the portable ZIP. Add `-BuildInstaller` with Inno Setup 6.3 or later.

**Checks.** Use `make test-scripts` for scripts, documentation and architecture checks. `make test-go` includes local network tests. The Linux `make verify-local` gate requires user and network namespaces, Bubblewrap, populated offline dependencies and a prepared read-only Gradle dependency cache. It isolates devices and emulators. Test the actual device separately.

### 3. Content-Addressed Preview Bundle

On a configured Linux build host (with pinned Go, Flutter, JDK 17, Android SDK/NDK, and `protoc`), assemble an isolated ARM64 Debug Preview candidate together with its deterministic repository source snapshot (`source.tar.gz`), `manifest.json`, and CycloneDX 1.6 SBOM (`sbom.cdx.json`) into a fresh directory outside the repository:

```bash
make build-preview-bundle-arm64 ANDROID_PREVIEW_OUT=/tmp/netpilot-preview-candidate
```

To package an already verified ARM64 Debug App APK, AAR, AndroidTest APK, and v2 build-evidence record directly:

```bash
make preview-bundle-arm64 \
  ANDROID_PREVIEW_BUILD_EVIDENCE=/absolute/path/candidate-build-evidence.txt \
  ANDROID_PREVIEW_OUT=/tmp/netpilot-preview-candidate
```

Use a fresh absolute output directory outside the repository. This workflow targets Debug candidates and excludes the AndroidTest APK. Inspect all inputs, including uncommitted changes, and check the final inventory.
