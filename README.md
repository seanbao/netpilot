# NetPilot

[中文](README.md) | [English](README_EN.md)

**看得见的实时线路图，守得住边界的智能选路。**

NetPilot 是一个基于 **Flutter + Go Core + 嵌入式 Mihomo** 构建的本地网络代理与 VPN 客户端（Android 为主，同时提供 Ubuntu Linux 与 Windows 桌面端源码构建）。导入你自己的 Clash / Mihomo 配置后，无需盲猜流量去向，也不用每次遇到节点卡顿就切回应用手动测速换线——NetPilot 用直观的实时拓扑图呈现每一条连接的真实出口，并在**严格尊重原配置规则与明确授权范围**的前提下，根据当前网络下的真实连接表现，为后续新连接自动挑选更顺畅的路径。

> **项目说明（Preview 预览版）**：这是一个纯粹出于个人需求与技术分享的开源客户端项目，**不提供任何节点、订阅或云端账号服务**。目前处于 Preview 阶段，GitHub Releases 仅提供签名的 Android **ARM64（`arm64-v8a`，Android 7.0 / API 24+）APK**；升级前建议先备份本地配置，关键生产环境请优先使用已充分验证的方案。

<p align="center">
  <img src="ui/flutter/test/goldens/atlas_passport_landscape_home.png" width="72%" alt="宽屏/折叠屏展示实时线路图、上下行流量与近期连接">
  <img src="ui/flutter/test/goldens/atlas_slab_changed.png" width="23.4%" alt="手机端同屏对比原配置出口与 NetPilot 实际采用的出口">
</p>

<p align="center">
  <em>蓝色代表代理，绿色代表直连，紫色标识 NetPilot 智能换线，红色虚线提示连接异常；点击紫色标记可同屏对比「原配置」与「实际出口」。</em>
</p>

[核心特点](#为什么做-netpilot) · [快速上手](#快速上手) · [功能一览](#功能一览) · [系统架构](#系统架构) · [构建与开发](#从源码构建) · [隐私说明](PRIVACY.md)

---

## 为什么做 NetPilot？

日常使用传统规则代理客户端时，往往会遇到几个高频痛点：

| 常见痛点 | NetPilot 的解决思路 |
| --- | --- |
| **黑盒连接日志难读**：几百条滚动域名列表，看不出当前应用到底走了哪个出口、哪条连接卡住了 | **实时拓扑线路图**：从「本机 → 出口节点 / 直连 → 目标站点」直观连线，支持按「智能选线」「需关注」一键筛选，手机、折叠屏与桌面宽屏自适应排布 |
| **换网后反复手动切节点**：在公司 Wi-Fi、家里宽带和蜂窝网络之间切换后，原策略组首选节点变慢，只能手动测速切组 | **基于真实流量的受控智能选路**：按「当前网络 × 具体目标」分别积累首包耗时、TLS 响应延迟和持续下载吞吐，在获准出口中为后续新连接动态优选 |
| **全自动选路容易越界**：无差别全局测速切换，可能把需要固定地区、内网专线或指定身份的流量切坏 | **原配置默认权威 + 显式范围授权**：未授权流量 100% 按原 YAML 执行；`REJECT`、内网边界与手动锁定始终优先，跨组切换与「代理 ↔ 直连」分别独立授权 |
| **主节点临时抽风导致应用干等超时** | **发包前有界快速回退**：对已授权的新 TCP 连接，在发送业务数据前最多尝试 3 条路径（冷启动 TLS `ClientHello` 支持双路握手竞速）；已有业务数据绝不重放 |
| **手改订阅 YAML 维护痛苦**：临时修一个打不开的域名就要改几千行配置，一更新订阅全丢 | **无损覆盖规则与草稿**：固定出口、候选规则与单站点修复作为独立 Overlay 叠加在原配置之上，订阅更新后依然保留，并提供最多 5 个历史版本回滚 |
| **“VPN 亮着但网页打不开”无从下手**：分不清是 TUN、DNS、节点还是目标服务端挂了 | **以证据为中心的分层排障**：把系统 TUN/Mihomo 资源、RoutePlan 决策、候选探测与真实双向收发分开展示，内置独立「检查访问」精准定位故障阶段 |

---

## 核心优势与技术亮点

### 1. 默认忠于原配置，授权范围清晰可控

- **零篡改导入**：新导入的 YAML 或订阅默认完全遵循原有规则、手动选择和原生策略组逻辑，切换策略预设或导入旧备份绝不会暗中扩大选路权限。
- **细粒度授权**：你可以在「配置 → 智能选路」中按**具体规则**（如 `MATCH` 兜底、特定域名后缀或规则集）、**策略组**或**单个目标**确认允许自动换线的范围；是否允许组内换节点、是否允许 `代理 → 直连` 或 `直连 → 代理` 均独立开关。
- **无内置偏见**：不硬编码任何节点厂商、地区名称或域名白名单参与打分，完全依据当前网络下的实测建连与传输质量决策；调整策略组默认节点或点「选最快」在重连后依然保留，同时不影响有效授权范围内的动态优选。

### 2. 路径热更新，不重建 TUN、不断现有连接

- 传统方案修改路由往往触发内核重载或重建虚拟网卡，导致正在进行的下载与通话断流。
- NetPilot 由 Go Core 将路径健康度与候选排序编译为轻量、不可变的 `RoutePlanSnapshot` 直接下发至数据面，**无需重建 Android TUN，也无需完整 Reload Mihomo**。
- 已建立的连接与正在进行的下载继续走原通道；关闭「允许 NetPilot 参与选路」开关后，立即清空快照，后续新连接瞬间回到纯原始 YAML 行为。

### 3. 安全有边界的建连竞速与故障切换

- **TCP / TLS 发包前切换**：仅在发送任何业务负载前尝试有限备选路径（单次换线总预算上限 6 秒）。符合条件的冷启动 TLS `ClientHello` 可在主备路径上握手竞速，仅由率先完成有效握手的连接承载业务数据，其余连接立即关闭——**绝不在发送业务请求后换路重放**，确保登录、支付与表单请求安全。
- **UDP / QUIC 审慎处理**：普通 UDP 会话始终保持单一关联；仅对符合条件且尚未收到响应的 QUIC `Initial` 握手支持顺序重试（最多暂存 4 个 Initial 数据报、合计 8 KiB，先关闭旧套接字再重试，识别到 `0-RTT` 即停用重试）。

### 4. 分层诊断与单目标「检查访问」

- 明确区分 **服务运行状态 ≠ 探测可达 ≠ 真实业务可用**。
- 在「访问」页选中慢站点或直接输入任意 `域名 / IP / URL` 即可发起**检查访问**：不携带应用 Cookie 或业务凭据，支持可选填入**固定公网 IP**（仍用原域名发送 SNI 与校验系统信任的 TLS 证书），快速区分 DNS 污染、TCP 超时、TLS 证书异常还是出口不通。
- 验证出可用备选路径后，可一键应用 **5 / 15 / 30 分钟临时换线**，或审阅保存为**持久访问修复**。

### 5. 纯本地隐私设计，无云端依赖

- 无云端账号、无广告 SDK、无遥测上报服务。
- 配置文件、选路策略、覆盖规则和有界运行记录全部保存在 Android 应用私有目录或桌面当前用户目录下；普通界面自动隐藏节点密钥与订阅令牌。
- 诊断导出区分「脱敏摘要」与「完整上下文」，由你主动选择保存位置。详见 [隐私说明](PRIVACY.md)。

---

## 快速上手

[下载 Android ARM64 安装包](https://github.com/seanbao/netpilot/releases/latest) · Android 7.0 及以上

从 v0.1.2 起，GitHub 发布包使用固定的 NetPilot 签名。若已安装旧签名测试包，请先将每份配置备份到应用外，确认可读取后再卸载旧版。卸载会清除应用内数据。

<details>
<summary>核对 APK 签名</summary>

运行 `apksigner verify --print-certs NetPilot.apk`，将文件名换为下载的 APK。确认验证成功，且签名证书的 SHA-256 指纹与下方一致。

```text
a0416229fe7ebc62964bc74c516f8c34ba8c705997be535e595f0af1e5a8e101
```

</details>

1. **导入配置**：打开「配置 → 添加配置」，导入本地 Clash/Mihomo YAML、粘贴/扫码 HTTPS 订阅链接（支持 `clash://` 与 `netpilot://`），或恢复本地备份，预览无误后保存。
2. **连接并查看线路图**：点击「连接」并确认系统 VPN 授权。随便打开几个常用网站或应用，回到首页线路图，点击任意连线查看它命中的规则、实际出口与上下行流量。
3. **按需开启智能选路**：根据首页引导点击「选择规则」（或前往「配置 → 智能选路」），勾选允许自动优选的规则与出口；如果暂时只想当普通客户端用，选「暂按原配置」即可。
4. **排查个别访问异常**：遇到打不开或加载慢的网站，切到「访问」搜索该域名并点击「检查访问」，查看逐跳诊断结论，按提示一键试用临时出口或保存修复规则。

---

## 功能一览

| 模块 | 主要能力 |
| --- | --- |
| **配置与版本** | 本地 YAML 导入/编辑/导出、保存前编译预览与影响提示、单配置本地备份与恢复、每份配置最多保留 5 个历史版本可随时回退 |
| **订阅与二维码** | 支持 `clash://` / `netpilot://` 唤起、相机/相册扫码、系统文本/文件分享导入及订阅二维码生成；公网 HTTPS 订阅支持按需开启周期检查，可信局域网 HTTPS 订阅支持手动检查，所有更新均先预览再确认 |
| **智能选路** | 版本化内置策略（智能均衡、低延迟、稳定优先等）与高级自定义参数；按规则 / 策略组 / 精确目标三级授权；当前网络隔离记忆与自动过期冷却 |
| **覆盖规则与草稿** | 独立于订阅 YAML 的固定出口与候选出口 Overlay（最多支持 8,192 条用户规则）、单站点临时/长期修复、绑定配置修订的本地规则草稿暂存 |
| **观测与排障** | 交互式实时线路图（支持双指缩放全屏与横竖屏自适应）、原出口 vs 实际出口对比、会话换线记录、主动目标检查、策略组批量测速与诊断导出 |
| **局域网共享** | 在可信局域网一键开启 HTTP / SOCKS5 代理共享，并生成连接二维码供同网段其他设备扫码配置 |
| **Android 平台特性** | `VpnService` 外部 TUN、前台常驻通知栏快捷断开、系统快捷设置磁贴（Quick Settings）、分应用 VPN 名单、Android 10+ 基于连接归属核实的 `UID` / `PROCESS-NAME` 规则分流、系统「始终开启 VPN」接入 |
| **中英双语与单主题视觉** | 统一的浅色地形画布与高辨识度语义色彩系统，设置内一键切换简体中文 / English，适配大字号与折叠屏多窗口形态 |

更完整的能力状态与边界说明可参阅 [功能与特性清单](docs/product-capabilities.md)。

---

## 支持平台

| 平台 | 当前形态与支持说明 |
| --- | --- |
| **Android**（主力平台） | Android 7.0（API 24）及以上。GitHub Releases 提供签名的 `arm64-v8a` APK，完整支持 VPN 隧道、实时线路图、智能选路、分应用路由与快捷磁贴。 |
| **Ubuntu Linux `amd64`** | Desktop Preview（从源码构建）。支持本地 HTTP/SOCKS5 代理、GNOME/KDE 系统代理与系统托盘；打包 `.deb` 后支持通过 Polkit 按用户授权 `netpilot-tun-launch` 开启 TUN 模式，并实时展示 `systemd-resolved` DNS 状态。 |
| **Windows `x64`** | Desktop Preview（从源码构建）。便携 ZIP 支持本地 HTTP/SOCKS5 代理、系统代理与 Win32 托盘；通过 Inno Setup 安装到 `Program Files` 后支持提权运行 Wintun TUN 模式，并可注册 `clash://` 与 `netpilot://` 协议链接。 |
| **macOS** | 暂未提供客户端。 |

---

## 系统架构

NetPilot 采用清晰的四层架构：Flutter 只负责交互意图与视图呈现，所有配置解析、策略编译与选路决策统一收口在 Go Core，通过强类型的 `control.v1` Protobuf 二进制契约跨端通信，底层数据面复用嵌入式 Mihomo 内核。

```text
Flutter UI (Android / Linux / Windows 共用界面、线路图与草稿交互)
    │
    │  control.v1 (强类型 Protobuf 二进制请求 / 持久回执)
    ▼
Go Core (配置校验与持久化 · 策略与授权 · PathHealth · RoutePlanSnapshot 生成)
    │
    ▼
Platform Host
  ├─ Android Host: VpnService · 外部 TUN 生命周期 · 网络与 DNS 同步 · 持久状态恢复
  └─ Desktop Daemon (netpilot-desktopd): 本地 IPC · HTTP/SOCKS5 · 系统代理 · Polkit/Wintun TUN
    │
    ▼
Embedded Mihomo (固定版本 v1.19.28 + NetPilot 选路快照与连接观测补丁)
```

详细控制流、状态所有权与单次连接的选路生命周期请参阅 [架构与选路机制](docs/architecture.md)。

### 仓库目录结构

| 目录 / 路径 | 说明 |
| --- | --- |
| `cmd/netpilot/` | 开发与回归验证用命令行工具（支持配置导入校验与编译） |
| `cmd/netpilot-desktopd/`、`internal/desktophost/` | Linux / Windows 桌面守护进程、本地安全 IPC、代理、TUN 与系统集成 |
| `internal/` | Go Core 核心实现：Clash/Mihomo 导入器、编译器、策略目录、自适应选路与 SQLite 持久化 |
| `mobile/` | Go Mobile 桥接层（`control.v1` 入口与 Mihomo 窄数据面适配） |
| `ui/flutter/` | 跨平台 Flutter 界面工程、Android 原生 Host（`ui/flutter/android/`）及 Linux/Windows 原生 Runner |
| `contracts/` | `netpilot/v1` Protobuf 协议定义、Schema 指纹与跨语言标准测试夹具 |
| `third_party/mihomo/` | 版本锁定并附带 NetPilot 数据面补丁（见 `NETPILOT_PATCH.md`）的嵌入式 Mihomo 源码树 |
| `fixtures/` | 公开脱敏的 YAML 与协议测试输入 |
| `scripts/` | 工具链环境、AAR/APK 与桌面安装包构建、架构边界及仓库卫生检查脚本 |
| `docs/` | [文档索引](docs/README.md)、[系统架构](docs/architecture.md)、[功能清单](docs/product-capabilities.md) 与 Profile Schema |

---

## 从源码构建

### 工具链版本

| 组件 | 项目锁定版本 |
| --- | --- |
| 主机 Go | `1.25.5` |
| Android AAR 专用 Go | `1.26.8`（通过 `make android-go-toolchain` 自动安装） |
| Flutter / Dart | `3.44.4` / `3.12.2` |
| JDK | `17` |
| Android SDK / Build-Tools / NDK | `API 36` / `36.0.0` / `29.0.14206865` |
| `protoc` | `3.20.1` |

在 Linux 开发机上可通过 `source scripts/env.sh` 加载工具链环境变量（如需国内 Flutter 镜像可设置 `NETPILOT_USE_CN_MIRROR=1` 或自定义 `FLUTTER_STORAGE_BASE_URL`）。

### 常用构建与验证命令

```bash
# 1. 构建并试用命令行工具（编译输出含凭据保护，需指定私有输出文件）
make build
bin/netpilot import fixtures/mihomo/basic.yaml
bin/netpilot compile fixtures/mihomo/basic.yaml --out /tmp/netpilot-basic.mihomo.yaml

# 2. 构建 Android ARM64 Debug Preview APK
# 输出: ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk
make apk

# 3. 使用仓库外签名环境变量构建 Android ARM64 Release APK
make release-signing-env
make release-apk-arm64

# 4. 构建 Ubuntu Linux amd64 桌面版与 .deb 安装包
make desktop-linux
make desktop-deb-linux

# 5. 运行 Go 核心测试、脚本检查或完整无设备本地质量门禁
make test-go
make test-scripts
make verify-local
```

在安装有 Flutter 与 Visual Studio C++ 工具链的原生 Windows `x64` 环境中，可运行 PowerShell 脚本生成便携 ZIP 与安装程序：

```powershell
.\scripts\package_desktop_windows.ps1 -BuildInstaller
```

> **关于真机测试配置**：真实的私人代理 YAML 绝不入库；运行真机冒烟脚本时请通过仓库外的 `NETPILOT_PRIVATE_YAML=/abs/path/profile.yaml` 显式传入，且仅在专用的可清空测试设备上执行破坏性测试目标。

---

## 文档与开源许可

- **延伸阅读**：[文档索引](docs/README.md) · [系统架构与选路机制](docs/architecture.md) · [功能与特性清单](docs/product-capabilities.md) · [Flutter 客户端说明](ui/flutter/README.md)
- **隐私与源码**：[本地数据与隐私说明](PRIVACY.md) · [对应源码构建说明](SOURCE.md)
- **开源许可证**：NetPilot 自有代码与文档采用 **[GPL-3.0-only](LICENSE)** 开源协议分发；嵌入式 Mihomo 及其他第三方组件继续遵循各自原有许可证，详见 **[第三方开源声明](THIRD_PARTY_NOTICES.md)**。请在合法授权的网络与配置环境下使用本项目。
