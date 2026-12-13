# NetPilot

[中文](README.md) | [English](README_EN.md)

**看清每条连接的去向，让 NetPilot 在你允许的线路中，为新连接选择更合适的路径。**

NetPilot 是一款以 Android 为主的本地 VPN 客户端。导入自己的 Clash/mihomo 配置，打开线路图，
就能看到应用访问了哪些目标、实际走了哪个出口。默认按原规则连接。开启智能选路后，NetPilot 会参考
当前网络下访问同一目标的近期表现，在授权范围内选择出口。节点和订阅由你提供。

**Android 预览版** · 本仓库的 GitHub Releases 只附带一个签名的 **ARM64（`arm64-v8a`）APK**，
最低安装版本为 Android 7.0（API 24）。下载后请核对发布说明里的 SHA-256。当前为 Preview，
测试覆盖尚不全面，升级前请备份配置，关键网络请继续使用已验证的方案。

<p align="center">
  <img src="ui/flutter/test/goldens/atlas_passport_landscape_home.png" width="72%" alt="阔折叠横屏展示线路图、实时流量和近期连接">
  <img src="ui/flutter/test/goldens/atlas_slab_changed.png" width="23.4%" alt="直板手机对比原配置与实际出口">
</p>

*图中为 Flutter 界面测试的示例连接。紫色表示 NetPilot 改选了出口，点标记可对比两条路径。*

[首次连接](#首次连接) · [隐私说明](PRIVACY.md) · [对应源码](SOURCE.md) · [能力与限制](docs/current-capability-audit.md)

## 首次连接

1. 打开「配置 → 添加配置」，导入 YAML 文件、HTTPS 订阅或 NetPilot 备份，预览后保存。
2. 点「连接」并确认 Android 的 VPN 授权。打开常用网站或应用，回到线路图，点一条连接查看匹配规则和实际出口。
3. 在引导中点「选择规则」，确认允许自动选路的范围和出口。也可以点「暂按原配置」。手动更改策略组默认成员时，仍有效的智能选路授权会保留。如需固定出口，可设置固定规则。
4. 访问失败时，在「访问」搜索域名、IP 或网址。打开记录点「检查访问」，没有匹配记录时点「检查这个地址」。核对主机和端口，点「开始检查」，再回原应用重试。

## 支持平台

| 平台 | 可用功能 |
| --- | --- |
| Android | 主要 VPN 客户端，使用 `VpnService` 和外部 TUN。可指定哪些应用进入 VPN。Android 10 及以上还可用 YAML 的 `UID` 和 `PROCESS-NAME` 规则为归属可核实的连接选择出口。已接入系统「始终开启 VPN」和由 Android 管理的断网保护，重启恢复和断网保护仍需真机验收。 |
| Ubuntu Linux amd64 · 从源码构建 | 本地 HTTP/SOCKS5 代理、GNOME/KDE 系统代理、托盘和关闭到托盘。安装 `.deb` 后可通过 Polkit 为当前用户授权使用 `netpilot-tun-launch`。TUN 模式显示 `systemd-resolved` 的实时 DNS 状态。 |
| Windows x64 · 从源码构建 | 便携 ZIP 提供本地 HTTP/SOCKS5 代理、系统代理和 Win32 托盘。Inno Setup 安装程序将应用装到 Program Files，供需要 Wintun TUN 模式的用户提权运行。应用支持注册 `clash://` 和 `netpilot://` 协议链接。 |
| macOS | 暂未提供客户端。 |

主机测试验证代码行为，打包检查核对实际文件。安装、系统代理、权限提示和真实流量需要用同一安装包在目标系统上验收。

## 要解决的典型痛点

| 痛点例子 | NetPilot 的处理方式 |
| --- | --- |
| 企业配置包含直连、总部网关和两个分支网关。换到另一条 Wi-Fi 后，还要反复测速、手动切换策略组 | 新连接优先使用原配置指定的路径。允许自动换线后，NetPilot 会参考当前网络上近期的连接结果，从获准的备选路径中选择 |
| 主网关临时连接失败，应用需要等待超时，再由用户手动换节点或重启 VPN | 对已授权的 TCP 连接，NetPilot 可在发送业务数据前尝试有限的备用路径。调整顺序时，TUN 会继续运行 |
| Android 显示 VPN 正在运行，但企业域名仍打不开，用户无法判断是 TUN、DNS、Mihomo、路径还是远端服务的问题 | 分开展示 VPN/TUN/Mihomo、候选探测和真实连接证据，并给出下一步诊断建议 |
| YAML 或订阅规则已覆盖目标，但指定出口对这个目标不可用 | 未授权时保留原出口并提供诊断；具体规则或最终兜底明确授权后，才在真实组约束和独立越界许可内改善，拒绝、锁定与本地边界始终优先 |

## 核心优势

### 保留原配置语义

新配置沿用原有规则。固定出口、手选节点和自动策略组按配置工作。希望 NetPilot 尝试其他出口时，可审阅具体规则、目标或策略组，再确认允许使用的路径。拒绝规则、内网边界和手动锁定优先。切换预设或导入旧配置都不会增加授权。

手选节点或点「选最快」只设置策略组的默认节点，重连后保留。已授权的连接仍可走组内其他节点或获准的直连路径。点「恢复默认」回到配置中的选择，原授权不变。

### 连接、访问和配置使用同一份设置

在「连接」控制当前会话，在「访问」查看某次访问的结果，在「配置」维护配置文件。在任一页面确认的设置都会反映到其他页面。

### 选路可解释

RoutePlan 包含主路径、备用路径、选择原因、证据、网络上下文和有效期。界面会区分“期望策略”、
“已经应用”和“实际连接结果”。

### 路径更新不打断 VPN

路径健康和排序变化通过新的选路方案生效，不因每次样本重建 TUN，也不完整 Reload
Mihomo。健康样本只在当前策略的有效期内参与选路；失败冷却按实际失败时间结束，重复查看不会延长。
过期证据需要重新观察，候选范围仍受原有规则约束。

关闭“允许 NetPilot 参与选路”后，App 会清除当前选路方案；后续连接只按导入 YAML
执行。高级策略页会展示 YAML、显式规则、RoutePlan 和生效时机之间的关系。

### 失败切换有边界

TCP 只在发送业务数据前尝试有限的备用路径。符合条件的 TLS ClientHello 可以并行握手，随后仅由胜出的路径承载业务数据。普通 UDP 会话始终沿用同一条路径。只有符合条件的 QUIC 初始握手可以依次重试，最多暂存 4 个 Initial 数据报、合计 8 KiB，先关闭原套接字再重试。遇到 0-RTT 即停用该重试。

### 诊断以证据为中心

NetPilot 分开呈现 VPN、TUN、Mihomo、候选探测和真实连接。服务处于 Running 不等于业务系统已经
可访问，候选探测成功也不等于浏览器、Android 路由、TUN 或 DNS 已经可用。

## 典型场景

### 已有企业或自有配置，但不想先学习复杂规则

首次连接后，可以一次选择哪些流量允许自动选路。除了默认出口，也可以勾选提前命中的域名、域名后缀和规则集。未选的专用出口和固定站点继续使用原配置。只提供节点的规则模式配置默认直连，可选一个备用出口。无需逐站编辑 YAML。

首页显示已允许的范围。有真实连接采用比较后的线路时，首页会展示记录。从「排查访问问题」选择网站，可以查看它命中的规则与原出口，重新调整范围。在展开的宽屏上，网站列表与详情可同时查看。订阅更新时，能够核实等价的日常授权继续保留。

### 多个获准网关之间的质量变化

当 Profile 本身提供多个可用路径时，NetPilot 可以结合候选探测和真实连接结果更新后续新连接的
路径顺序，并说明选择依据。候选范围不会超出配置和规则授权。

例如，同一条 `MATCH` 规则可以把多个站点交给「日常代理」。可以只允许尝试直连，保留当前代理节点，
也可以另外允许组内切换。NetPilot 按当前网络、目标和实际收发情况分别比较获准线路，厂商和地区不参与评分。
原代理更快时可以继续走代理。只授权代理转直连且直连是唯一备选时，原代理正常完成一次有首包计时的小流量双向连接后，下一条新连接就有机会为直连取样。
短连接先看等到首批数据的时间，单次取样不足以确定速度偏好。
如果两条线路都有足够的单请求 TLS 连接样本，还会比较握手后等待服务响应的时间。
持续下载有足够的独立样本后，后续连接可以优先选择实测吞吐更高的出口。已经开始的下载继续使用原连接。

### 总部直连，分支服务使用企业网关

高级规则可以把总部域名或网段固定到 `DIRECT`，并为分支服务指定企业网关候选。新增规则作为独立
overlay 存在，不需要反复改写整份 YAML。

### VPN 已运行，但内部系统仍打不开

诊断页依次检查运行资源、RoutePlan、路径探测和真实连接，并给出下一步建议。用户可以导出摘要或
完整诊断，也可以清除本地诊断数据后重新复现。

场景限定在企业内网、获准远程办公、实验室、自有设备、自有服务、分支网络和多网关排障。使用者
必须拥有配置和目标网络的合法授权。

## 功能概览

| 领域 | 当前能力 |
| --- | --- |
| 配置文件 | 导入 YAML 或备份，保存前核对内容，切换配置、查看修改并导出原始 YAML。YAML 和备份都可能包含凭据。 |
| 订阅 | 通过 `clash://` 或 `netpilot://` 导入，在空表单中选用复制的链接，也可分享订阅二维码。二维码含完整地址，可能带访问令牌。Android 还可用相机或相册扫码，或从其他应用分享文件和文本。 |
| 局域网共享 | 在可信局域网开启 HTTP/SOCKS5 共享。其他设备可从连接二维码读取本地代理地址和端口。 |
| 智能选路 | 「配置 → 智能选路」管理自动换线授权、安全边界和排序偏好。可逐项确认允许使用备选路径的规则、策略组和精确目标。 |
| 覆盖规则 | 创建固定或候选出口规则，管理已保存的修复并继续编辑草稿。显式覆盖规则可先于原 YAML 匹配。 |
| 出口与访问 | 搜索策略组成员，批量探测或只看可达节点。可查看近期访问、手动检查地址，也可查看当前会话中实际采用的换线记录。 |
| Android VPN | 前台服务、通知栏断开、快捷设置磁贴、恢复和按应用选择 VPN 范围。公网 HTTPS 订阅可按需开启周期检查，可信局域网订阅手动检查，更新均需预览并确认。 |
| 诊断与偏好 | 查看连接和探测记录、导出诊断摘要，在设置中切换中文或英文。 |

完整状态见[产品能力](docs/product-capabilities.md)和[当前能力审计](docs/current-capability-audit.md)。

## 产品体验

界面始终使用单一 NetPilot 品牌主题，不提供白天/黑夜、跟随系统明暗或手动主题切换。颜色、图标与
文字共同表达运行状态。浅色画布、白色内容面和蓝色操作贯穿线路图与其他页面。首页线路图用蓝色表示代理，绿色表示直连，紫色表示 NetPilot 改选了出口。异常和降速另有图标标记。品牌图标在深蓝底上用连续线路勾出字母 N，并以天蓝色节点标出终点。语言只在设置中切换，避免同一全局设置
出现多个入口。开发测试可显式注入示例 Profile，但生产入口不会向用户提供虚假的默认配置。

### 连接

点线路查看实际出口、收发量和选线依据。点选紫色分支的标记，对比原配置与实际出口。用「NetPilot 选线」（窄屏为「智能选线」）和「需关注」筛选连接，点图例查看标记说明。单指滚动页面，双指放大进入完整图。窄屏从下往上读图，横向空间充足时从左往右读图，详情显示在右侧。切换屏幕形态时保留当前选择。

- 当前 Profile；
- 当前策略；
- RoutePlan 普通语言摘要；
- 一句健康结论；
- 一个主动作：连接、取消连接、断开或恢复；配置暂未读出时仍可断开、取消或恢复已有连接。

从当前策略摘要进入参数页后，预设选择弹层会跟随加载结果更新，失败可直接重试；策略确认只作用于用户当时审阅的配置与策略。

### 访问

- 最近目标、路径、失败阶段和可追溯依据；
- 用户主动开始的目标检查，阅读页面不触发探测；
- 临时选路、保存修复和精确目标授权，均先审阅再提交；
- 诊断资源、候选探测、导出和清理按需进入。

### 配置

- 管理已保存配置、原始 YAML、订阅、备份和历史版本。
- 「智能选路」管理换线授权、排序偏好与安全边界。Android 的应用 VPN 范围决定哪些应用进入隧道。
- 「覆盖规则」管理静态规则、保存的访问修复和规则草稿。

子页沿来源返回；切换主入口只改变导航。连接控制独立于编辑、加载和审阅，活动连接的取消、断开
或恢复保持可达。已保存、已应用和实际访问结果分别表达。

连接中可在「配置 → 已保存配置」选择另一份配置并确认切换。NetPilot 先校验目标配置，再停止当前连接并重连。切换遇到更新的连接操作或结果不明确时，可以从当前状态继续处理。

暂时不应用的规则编辑可以保存为草稿。在「配置 → 本机草稿」可查看、复制或丢弃。要继续编辑，回到原配置的「覆盖规则」恢复草稿，核对配置变化和可用出口，确认提交后规则才生效。

新订阅确认后，配置和来源一起保存。在「更新、备份与历史版本」可为公网 HTTPS 订阅开启后台检查。局域网来源需要对该地址勾选「此地址位于可信局域网」，连接可信 Wi-Fi 或以太网后手动检查。服务器需直接返回配置，并提供 Android 信任的证书。发现变化后，可下载、预览并确认应用。这里也可导出或恢复备份、查看最近最多五个版本。更新保留用户策略与规则。按 App 纳入或绕过 VPN 位于选路设置中，应用范围变化会重新建立 VPN。备份是未加密文件，包含 YAML 凭据、策略、规则和应用范围；不包含订阅 URL、界面偏好、运行记录或其他配置。

### 设置

- 界面语言；
- Android Quick Settings 添加说明；
- 数据与隐私边界；
- 诊断数据说明；
- Preview 状态和版本信息。

Android 10 及以上可在原始 YAML 中为具体应用选择出口，例如 `PROCESS-NAME,com.example.browser,BROWSER-EXIT`，也可用 `UID` 规则。应用包名需要通过系统连接归属唯一确认，归属不明时会阻止依赖该归属的连接。`PROCESS-PATH` 属于桌面进程路径规则，预览会标出对应位置。

Android 10 及以上的源码已接入系统「始终开启 VPN」。Android 发起连接时会校验并连接已保存的当前配置，系统断网保护由 Android VPN 设置中的「屏蔽不使用 VPN 的连接」管理。断开或切换配置前，请在同一设置页关闭「始终开启 VPN」。系统重启恢复和断网保护仍需真机验收。

## 当前不提供

- 节点、订阅市场、代理服务或云账号；
- 订阅变化的自动应用；
- 跨设备同步和长期云端记录；
- 第二 Android 数据面引擎。

Android 生产数据面只使用 Mihomo。

## Preview 状态与测试边界

NetPilot 已建立主机质量门、静态契约、Go/Flutter/Android 单元与集成测试，以及 Android 制品检查。
这些验证仍不能证明每台设备、每种网络和每份配置都可靠。

| 证据 | 能证明 | 不能证明 |
| --- | --- | --- |
| 源码与静态检查 | 结构、schema、格式和编译边界 | 运行行为 |
| 单元/组件测试 | 模块语义和错误边界 | Android 系统和真实网络 |
| 主机集成测试 | Go、Flutter、Android JVM 与契约闭环 | 真机 TUN、DNS 和业务流量 |
| APK/AAR 检查 | 签名类型、ABI、manifest、资源和 hash | 安装后的实际功能 |
| 桌面打包检查 | Ubuntu 软件包或 Windows 归档与安装程序的内容 | 安装、系统代理、提权、DNS 和真实流量 |
| 单设备测试 | 该 source、artifact、设备和运行窗口 | 其他 API、OEM、网络和正式 Release |

仍需扩大验证的范围包括：

- 用同一候选 APK 验证真实流量（L4a）和完整用户操作流程（L4b）；
- Android API、不同 OEM、蜂窝网络、网络切换、Doze、重启和升级；
- IPv6、Private DNS、QUIC、复杂 provider 和大型真实 Profile；
- 长时间稳定性、内存、FD、线程、CPU、电量和热状态；
- 正式签名、可重复构建、GitHub Releases 分发与隐私说明、SBOM 和第三方 notices。

因此，源码实现、主机测试通过、Debug APK 可构建和单设备证据是不同层级，任何一项都不能单独
表示“已经正式发布”或“适合生产环境”。详细规则见[验证契约](docs/verification-contract.md)。

## 架构

Flutter 通过 `control.v1` 发送有类型的请求。Android Host 管理 `VpnService`、TUN、通知和恢复，通过移动桥接层调用 Go。Linux 和 Windows 的原生窗口启动 `cmd/netpilot-desktopd/`，由 `internal/desktophost/` 协调本地代理、系统集成、共享 Go Core 和 Mihomo 数据面。

Core 编译 `CanonicalPolicySpec` 和 `RuleConstraint`，结合 `PathHealth` 与获准出口生成 `RoutePlanSnapshot`。Mihomo 匹配导入规则、建立连接并上报观察结果。

职责详情见[架构](docs/architecture.md)和[当前实现](docs/current-design.md)。

## 仓库结构

| 路径 | 内容 |
| --- | --- |
| `cmd/netpilot/` | 开发与回归用 CLI |
| `internal/` | Go Core、导入、编译、策略、路由和持久化 |
| `mobile/` | Go Mobile control.v1 与 Mihomo 窄适配层 |
| `cmd/netpilot-desktopd/`、`internal/desktophost/` | 桌面守护进程、本机通信、代理、TUN 与系统集成 |
| `ui/flutter/` | 共享 Flutter 界面、Android Host 和 APK 工程 |
| `ui/flutter/linux/`、`ui/flutter/windows/` | 桌面原生窗口、托盘和启动集成 |
| `contracts/` | protobuf 契约与跨语言 fixture |
| `fixtures/` | 可公开的脱敏测试输入 |
| `scripts/` | 构建、验证、设备 Gate 和仓库卫生检查 |
| `docs/` | 当前产品、架构、验证和发布文档 |
| `third_party/mihomo/` | 固定版本并带 NetPilot 必需补丁的嵌入式 Mihomo fork；编译进 Android AAR/APK 和桌面守护进程 |

## 开发环境

| 组件 | 固定版本 |
| --- | --- |
| 主机 Go | 1.25.5 |
| Android AAR 专用 Go | 1.26.8，通过 `make android-go-toolchain` 单独安装 |
| Flutter / Dart | 3.44.4 / 3.12.2 |
| JDK | 17 |
| Android SDK 平台 / build-tools / NDK | API 36 / 36.0.0 / 29.0.14206865 |
| protoc | 3.20.1 |

在 Linux 上用 `source scripts/env.sh` 加载工具链。Flutter 默认使用官方服务，可通过 `FLUTTER_STORAGE_BASE_URL` 指定镜像，或用 `NETPILOT_USE_CN_MIRROR=1` 选用国内镜像。

运行 `make verify-local` 需要支持 bubblewrap 命名空间的 Linux 主机、GNU Make、Clang 和 D-Bus（`dbus-daemon`）。将 Flutter、JDK 17、Android SDK（含 platform-tools、emulator、命令行工具和 NDK）分别安装在 `~/.local/share/netpilot-toolchains/{flutter,jdk-17,android-sdk}`，并先安装 Android 专用 Go。主机 Go 和 protoc 位于 `/usr/local` 或 `/usr`，固定版本的 `gomobile` 和 `gobind` 放在 `~/go/bin`。在 `ui/flutter/android/local.properties` 将 `sdk.dir`、`flutter.sdk` 写为对应的规范绝对路径。先准备 Go、pub、Flutter、Gradle 和固定版本的 geodata 缓存，再运行离线验证。

## 常用命令

### 主机验证

```bash
make verify-local
```

该命令运行严格无设备 L0–L2 门禁，不会验证真机数据面。

### 桌面 Preview 构建

在 Ubuntu amd64 上，`make desktop-linux` 构建桌面应用，`make desktop-deb-linux` 构建并检查 `.deb`。在装有 Flutter 和 Visual Studio 的原生 Windows x64 环境运行 `.\scripts\package_desktop_windows.ps1 -BuildInstaller`，生成便携 ZIP 和 Program Files 安装程序。`make desktop-check-windows` 在 Linux 上交叉编译 Go 守护进程和主机测试。Windows 原生构建与安装需单独验证。

### ARM64 Debug Preview APK

```bash
make apk
```

输出：

```text
ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk
```

这是 Debug Preview，不是正式 Release。

要在构建机上生成带源码快照、制品清单和 SBOM 的 ARM64 Preview 包，可运行以下命令。

```bash
make build-preview-bundle-arm64 ANDROID_PREVIEW_OUT=/tmp/netpilot-preview-new-candidate
```

已有同批 App、AAR、测试 APK 和构建证据时，可用 `make preview-bundle-arm64` 打包。[对应源码说明](SOURCE.md#content-addressed-preview-bundle)

### CLI

```bash
make build
bin/netpilot import fixtures/mihomo/basic.yaml
bin/netpilot compile fixtures/mihomo/basic.yaml --out /tmp/netpilot-basic.mihomo.yaml
```

编译结果可能包含节点凭据；CLI 默认要求写入私有文件，不允许无意输出到终端。

### 仓库卫生

```bash
python3 scripts/check_repository_hygiene.py
```

该门禁检查文档集合、Preview 文案、私有输入、生成物和目录边界。

## 真机测试与私有 YAML

真实 YAML 不属于源码。真机 Gate 必须显式提供一个绝对路径：

```bash
: "${ANDROID_SERIAL:?Set the disposable test device serial}"
NETPILOT_PRIVATE_YAML=/absolute/path/profile.yaml \
ANDROID_SERIAL="$ANDROID_SERIAL" \
make android-live-yaml-smoke-arm64 ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET=1
```

- 文件必须位于 `.gitignore` 覆盖的位置或仓库外；
- 未设置变量时 androidTest APK 不包含私有 fixture；
- 生产 App APK 不得包含私有 fixture；
- 日志只记录 byte count 和 hash，不打印配置内容；
- 设备文件、host fixture、Test APK 和 App APK 必须绑定同一证据链。

上述 live YAML Gate 只用于可清空的测试设备，会删除 `app.netpilot.android` 和
`app.netpilot.android.test` 的全部数据，包括配置、设置与历史记录；并安装 APK、force-stop 和修改
通知/VPN 权限。每次调用必须显式传 `--allow-app-data-reset`；Make 入口必须在命令行传
`ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET=1`，环境变量或递归 Make 继承的确认均不算本次确认。Make 入口通过 Linux `/proc`
核对当前 Make 进程的实际命令参数；无法核对时拒绝运行。Make 与直接脚本均需 Linux 主机、GNU `timeout` 及 util-linux 的 `setsid --fork --wait`。
`--skip-build` 与 `--already-reinstalled` 仍会清空两包数据，不能用于保留现有配置/历史的工作流。

统一真机套件同样先拒绝未确认的调用；直接脚本需要 `--allow-app-data-reset`，Make 入口需要命令行
`ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET=1`。它仅在本次显式确认后向
live YAML 子门禁传递该参数。仅允许 Stop 不代表允许重置；保留配置与历史的工作流必须另行执行。
运行前阅读目标脚本帮助并显式选择设备。

## 数据与隐私

- Profile、策略、规则和运行记录默认写入 Android 应用私有存储或桌面用户目录；
- 普通界面不展示节点密钥或订阅凭据；
- 实际流量、DNS、provider 下载和路径探测会访问配置或用户选择的远程端点；
- 用户主动导出的诊断文件可能离开设备；
- 摘要诊断降低敏感度，完整诊断可能包含连接上下文；
- 脱敏不等于匿名化。

反馈和日志提交方式见[用户反馈与日志排障](docs/product-feedback-debugging.md)。

## 正式发布与法律状态

Android 预览包使用标准 ARM64 Release 构建。请从仓库外提供签名材料，私钥和密码不得入库。

```bash
make release-signing-env
make release-apk-arm64
```

发布时只附加 `ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-release.apk`，可重命名。
校验值和对应源码的固定链接放在发布说明中。Debug 包、测试 APK、AAR、桌面包和构建记录不作为附件。
详见[Android 发布清单](docs/third-party-release-gate.md)。

NetPilot 自有代码和文档采用 `GPL-3.0-only`，第三方内容继续遵守各自许可证。完整条款和交付说明见：

- [GPL-3.0-only 正文](LICENSE)
- [第三方声明](THIRD_PARTY_NOTICES.md)
- [对应源码说明](SOURCE.md)
- [Preview 隐私说明](PRIVACY.md)
- [贡献规则](CONTRIBUTING.md)

项目许可证已经确定。正式发布前，准确的隐私与支持说明、完整 SBOM、
版权归属复核和正式发布矩阵仍需独立完成。见 [LEGAL.md](LEGAL.md) 和[第三方发布门禁](docs/third-party-release-gate.md)。

## 文档

从[文档索引](docs/README.md)开始：

- [Product PRD](docs/product-v2-prd.md)
- [产品能力](docs/product-capabilities.md)
- [当前能力与发布审计](docs/current-capability-audit.md)
- [架构](docs/architecture.md)
- [当前实现](docs/current-design.md)
- [验证契约](docs/verification-contract.md)
- [Roadmap](docs/roadmap.md)
