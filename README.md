# NetPilot

[中文](README.md) | [English](README_EN.md)

> **NetPilot 最主要的作用**：在保留原有 Clash/mihomo 规则边界的前提下，为需要自适应的每个新连接
> 从获准路径中选择当前最佳已知路径；主路径建立失败时，只在业务数据发送前进行有界备用路径切换。

简单地说，NetPilot 不负责提供节点，而是解决“已有多条可用路径时，这次新连接现在应该走哪一条”，
并让用户能够看到选择原因、备用路径和实际结果。

## 它解决的典型痛点

| 痛点例子 | NetPilot 的处理方式 |
| --- | --- |
| 企业配置同时包含直连、总部网关和两个分支网关；换到另一条 Wi-Fi 后，用户仍要反复测速并手工切换策略组 | 根据当前网络、近期连接和路径健康，为需要自适应的新连接生成 RoutePlan，自动选择当前最佳已知路径 |
| 主网关临时连接失败，应用需要等待超时，再由用户手动换节点或重启 VPN | 在业务数据发送前有界尝试备用路径；路径排序变化不重建 TUN，也不因每次变化完整 Reload Mihomo |
| Android 显示 VPN 正在运行，但企业域名仍打不开，用户无法判断是 TUN、DNS、Mihomo、路径还是远端服务的问题 | 分开展示 VPN/TUN/Mihomo、候选探测和真实连接证据，并给出下一步诊断建议 |
| 原 YAML 已有大量精确规则，用户只想优化最终兜底或少数指定业务，不希望“智能模式”改变全部流量 | 保留原规则顺序和边界；默认只优化 `MATCH`/`FINAL`/未匹配流量，只有显式候选规则才扩大自适应范围 |

> **Preview / 预览发布**：NetPilot 还不是正式稳定版，测试覆盖尚不全面。请勿用于关键生产网络；
> 升级前请备份配置，并以真实业务访问结果判断网络是否可用。

NetPilot 是一款 Android 优先、本地运行的网络路径管理与 VPN 应用。它导入用户已有的
Clash/mihomo YAML，保留节点、策略组和静态规则，并在明确的规则边界内，为后续新连接生成可解释、
可回退的本地选路方案。

NetPilot 不提供节点、订阅市场或代理服务，也不替代 Mihomo。Mihomo 负责数据面执行；NetPilot
负责产品交互、策略表达、路径健康、Android 生命周期、运行反馈和诊断。

## 核心优势

### 保留原配置语义

具体静态规则默认继续按原 YAML 执行。只有最终兜底、未知流量或用户明确授权的规则才进入自适应
选路，不会把所有流量静默改成“智能选择”。

### 简单与高级共用一套真相

普通用户在首页完成导入、选策略、连接和健康确认；高级用户可以查看配置、路径、规则、RoutePlan、
artifact 和诊断。两个入口共用同一 Profile、Core policy 和 Tunnel Authority，不维护两套配置。

### 选路可解释

RoutePlan 包含主路径、备用路径、选择原因、证据、网络上下文和有效期。界面会区分“期望策略”、
“已经应用”和“实际连接结果”。

### 路径更新不打断 VPN

路径健康和排序变化通过轻量 RoutePlanSnapshot 发布，不因每次样本重建 TUN，也不完整 Reload
Mihomo。健康样本只在当前策略的有效期内参与选路；失败冷却按实际失败时间结束，重复查看不会延长。
过期证据需要重新观察，候选范围仍受原有规则约束。

关闭“允许 NetPilot 参与选路”后，App 会清除已安装的 RoutePlanSnapshot；后续连接只按导入 YAML
执行。高级策略页会展示 YAML、显式规则、RoutePlan 和生效时机之间的关系。

### 失败切换有边界

TCP 只允许在业务数据发送前尝试有限候选；发送后不换路重放。UDP 保持单 association，不复制
流量。

### 诊断以证据为中心

NetPilot 分开呈现 VPN、TUN、Mihomo、候选探测和真实连接。服务处于 Running 不等于业务系统已经
可访问，候选探测成功也不等于浏览器、Android 路由、TUN 或 DNS 已经可用。

## 典型场景

### 已有企业或自有配置，但不想先学习复杂规则

导入 YAML 后先查看预览，在首页选择“智能均衡”“低延迟”“稳定优先”等策略并连接。复杂配置和
诊断能力仍可在高级工作区查看。

### 多个获准网关之间的质量变化

当 Profile 本身提供多个可用路径时，NetPilot 可以结合候选探测和真实连接结果更新后续新连接的
路径顺序，并说明选择依据。候选范围不会超出配置和规则授权。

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
| Profile | 系统文件选择、纯预览、命名、重复内容复用、保存、切换、重命名、删除 |
| 配置 | 保留 Mihomo DNS、节点、策略组、规则、proxy-provider 和 rule-provider 主语义 |
| 策略 | 版本化内置策略、高级自定义策略、Profile 兼容性检查和明确应用状态 |
| 规则 | 固定路径、候选路径、来源解释、最近变更和回退入口 |
| 选路 | CanonicalPolicySpec、RuleConstraint、PathHealth、RoutePlanSnapshot、有界 TCP fallback |
| Android | `VpnService`、外部 TUN、前台服务、通知 Stop、Quick Settings、持久恢复 |
| 诊断 | 运行总览、候选探测、近实时连接、问题筛选、规则建议、摘要/完整导出 |
| 产品体验 | 单一品牌主题、语义状态反馈、设置内语言切换、紧凑屏与放大字体适配 |
| 隐私 | App 私有存储、敏感输出保护、私有真机 YAML 外置、生产 APK fixture 禁入 |
| 国际化 | 中文和英文界面 |

完整状态见[产品能力](docs/product-capabilities.md)和[当前能力审计](docs/current-capability-audit.md)。

## 产品体验

界面始终使用单一 NetPilot 品牌主题，不提供白天/黑夜、跟随系统明暗或手动主题切换。颜色、图标与
文字共同表达运行状态。品牌视觉以橄榄绿建立层级，青柠色用于健康运行和选中状态，
其余表面使用暖白与低对比中性色，不使用大面积黑色容器。语言只在设置中切换，避免同一全局设置
出现多个入口。开发测试可显式注入示例 Profile，但生产入口不会向用户提供虚假的默认配置。

### 首页

- 当前 Profile；
- 当前策略；
- RoutePlan 普通语言摘要；
- 一句健康结论；
- 一个主动作：连接、取消连接、断开或恢复；配置暂未读出时仍可断开、取消或恢复已有连接。

策略弹层会跟随加载结果更新，失败可直接重试；策略确认只作用于用户当时审阅的配置与策略。

### 高级工作区

- **配置**：Profile、原始 YAML、导入和编译预览；
- **策略与路径**：内置/自定义策略、候选路径、路径健康和 RoutePlan；
- **规则**：导入规则、固定/候选 overlay、来源和变更；
- **诊断**：运行资源、连接、探测、问题筛选、导出和清理。

规则创建和编辑绑定当时审阅的配置与状态。提交前若状态改变，弹窗会说明未保存原因并保留当前输入；
关闭弹窗会放弃未保存输入，不会创建持久化草稿。

### 设置

- 界面语言；
- Android Quick Settings 添加说明；
- 数据与隐私边界；
- 诊断数据说明；
- Preview 状态和版本信息。

## 当前不提供

- 节点、订阅市场、代理服务或云账号；
- 订阅 URL 保存、定时更新、更新预览和失败回滚；
- 跨设备同步和长期云端记录；
- Always-on、kill switch 和可靠的按 App/UID 路由；
- macOS、Linux 或 Windows 产品；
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
| 单设备测试 | 该 source、artifact、设备和运行窗口 | 其他 API、OEM、网络和正式 Release |

仍需扩大验证的范围包括：

- 当前候选的同工件 L4a 数据面与 L4b 用户旅程；
- Android API、不同 OEM、蜂窝网络、网络切换、Doze、重启和升级；
- IPv6、Private DNS、QUIC、复杂 provider 和大型真实 Profile；
- 长时间稳定性、内存、FD、线程、CPU、电量和热状态；
- 正式签名、可重复构建、隐私政策、商店声明、SBOM 和第三方 notices。

因此，源码实现、主机测试通过、Debug APK 可构建和单设备证据是不同层级，任何一项都不能单独
表示“已经正式发布”或“适合生产环境”。详细规则见[验证契约](docs/verification-contract.md)。

## 架构

```text
Flutter UI
  用户意图、草稿与渐进式呈现
        |
        | typed control.v1
        v
Go Core
  Profile、Policy、RuleConstraint、PathHealth、RoutePlan、编译与持久化
        |
        v
Android Host
  权限、VpnService、TUN、底层网络、通知与恢复
        |
        v
Mihomo
  规则匹配、连接建立、流量执行与运行观察
```

职责详情见[架构](docs/architecture.md)和[当前实现](docs/current-design.md)。

## 仓库结构

| 路径 | 内容 |
| --- | --- |
| `cmd/netpilot/` | 开发与回归用 CLI |
| `internal/` | Go Core、导入、编译、策略、路由和持久化 |
| `mobile/` | Go Mobile control.v1 与 Mihomo 窄适配层 |
| `ui/flutter/` | Flutter UI、Android Host 和 APK 工程 |
| `contracts/` | protobuf 契约与跨语言 fixture |
| `fixtures/` | 可公开的脱敏测试输入 |
| `scripts/` | 构建、验证、设备 Gate 和仓库卫生检查 |
| `docs/` | 当前产品、架构、验证和发布文档 |
| `third_party/mihomo/` | 固定版本并带 NetPilot 必需补丁的嵌入式 Mihomo fork；直接进入 AAR/APK |

## 开发环境

主要工具链：

- Linux；
- Go 1.25；
- Flutter 3.44；
- JDK 17；
- Android SDK、NDK 和 Gradle Wrapper；
- protobuf compiler 3.20。

仓库的 `scripts/env.sh` 用于加载本地固定工具链。不同环境应先检查工具版本和 Android SDK 路径。

## 常用命令

### 主机验证

```bash
make verify-local
```

该命令运行严格无设备 L0–L2 门禁，不会验证真机数据面。

### ARM64 Debug Preview APK

```bash
make apk
```

输出：

```text
ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk
```

这是 Debug Preview，不是正式 Release。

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
NETPILOT_PRIVATE_YAML=/absolute/path/profile.yaml \
ANDROID_SERIAL=<serial> \
make android-live-yaml-smoke-arm64
```

- 文件必须位于 `.gitignore` 覆盖的位置或仓库外；
- 未设置变量时 androidTest APK 不包含私有 fixture；
- 生产 App APK 不得包含私有 fixture；
- 日志只记录 byte count 和 hash，不打印配置内容；
- 设备文件、host fixture、Test APK 和 App APK 必须绑定同一证据链。

设备测试可能安装 APK、清理 App/Test 数据、修改 VPN 权限或触发系统确认。运行前必须阅读目标脚本
帮助并显式选择设备。

## 数据与隐私

- Profile、策略、规则和运行记录默认写入 App 私有存储；
- 普通界面不展示节点密钥或订阅凭据；
- 实际流量、DNS、provider 下载和路径探测会访问配置或用户选择的远程端点；
- 用户主动导出的诊断文件可能离开设备；
- 摘要诊断降低敏感度，完整诊断可能包含连接上下文；
- 脱敏不等于匿名化。

反馈和日志提交方式见[用户反馈与日志排障](docs/product-feedback-debugging.md)。

## 正式发布与法律状态

正式 Release 需要外部签名材料：

```bash
make release-signing-env
make release-apk
```

NetPilot 自有代码和文档采用 `GPL-3.0-only`，第三方内容继续遵守各自许可证。完整条款和交付说明见：

- [GPL-3.0-only 正文](LICENSE)
- [第三方声明](THIRD_PARTY_NOTICES.md)
- [对应源码说明](SOURCE.md)
- [Preview 隐私说明](PRIVACY.md)
- [贡献规则](CONTRIBUTING.md)

项目许可证已经确定，但正式隐私政策、完整 SBOM、版权归属复核、商店声明和正式发布矩阵仍需独立
完成。见 [LEGAL.md](LEGAL.md) 和[第三方发布门禁](docs/third-party-release-gate.md)。

## 文档

从[文档索引](docs/README.md)开始：

- [Product PRD](docs/product-v2-prd.md)
- [产品能力](docs/product-capabilities.md)
- [当前能力与发布审计](docs/current-capability-audit.md)
- [架构](docs/architecture.md)
- [当前实现](docs/current-design.md)
- [验证契约](docs/verification-contract.md)
- [Roadmap](docs/roadmap.md)
