# NetPilot

[中文](README.md) | [English](README_EN.md)

> **NetPilot 的产品目标**：让所有网络请求走最合适的路径，获得最好的网络体验。

NetPilot 结合目标、当前网络、路径健康与实际访问结果，为后续新连接选择合适的路径，减少反复测速、
手动切换和遇到问题时的盲目重试。选择有依据，变化可理解，遇到问题可以恢复。

产品范围见[Product PRD](docs/product-v2-prd.md)，当前能力与限制见[能力审计](docs/current-capability-audit.md)。

## 要解决的典型痛点

| 痛点例子 | NetPilot 的处理方式 |
| --- | --- |
| 企业配置同时包含直连、总部网关和两个分支网关；换到另一条 Wi-Fi 后，用户仍要反复测速并手工切换策略组 | 根据当前网络、近期连接和路径健康，为需要自适应的新连接生成 RoutePlan，以原规则为首选，在获准路径中调整选择 |
| 主网关临时连接失败，应用需要等待超时，再由用户手动换节点或重启 VPN | 在业务数据发送前有界尝试备用路径；路径排序变化不重建 TUN，也不因每次变化完整 Reload Mihomo |
| Android 显示 VPN 正在运行，但企业域名仍打不开，用户无法判断是 TUN、DNS、Mihomo、路径还是远端服务的问题 | 分开展示 VPN/TUN/Mihomo、候选探测和真实连接证据，并给出下一步诊断建议 |
| YAML 或订阅规则已覆盖目标，但指定出口对这个目标不可用 | 未授权时保留原出口并提供诊断；具体规则或最终兜底明确授权后，才在真实组约束和独立越界许可内改善，拒绝、锁定与本地边界始终优先 |

> **Preview / 预览发布**：NetPilot 还不是正式稳定版，测试覆盖尚不全面。请勿用于关键生产网络；
> 升级前请备份配置，并以真实业务访问结果判断网络是否可用。

NetPilot 是一款 Android 优先、本地运行的网络路径管理与 VPN 应用。它导入用户已有的
Clash/mihomo YAML，保留节点、策略组和静态规则，并在明确的规则边界内，为后续新连接生成可解释、
可回退的本地选路方案。

NetPilot 不提供节点、订阅市场或代理服务，也不替代 Mihomo。Mihomo 负责数据面执行；NetPilot
负责产品交互、策略表达、路径健康、Android 生命周期、运行反馈和诊断。

## 首次连接

1. 在「配置 → 添加配置」选择 Clash/mihomo YAML 文件、HTTPS 订阅或 NetPilot 配置备份。核对预览，确认后保存。
2. 导入并保存新 YAML 后，首页会引导你连接这份配置。点「连接」，Android 弹出 VPN 授权请求时确认。
3. 连接后，可以直接从引导选择哪些连接允许自动换路。核对所选规则和允许使用的出口后确认，再返回线路图。也可以选择「稍后设置」，继续使用当前设置。刚导入时按 YAML 连接，自动换路只用于你确认过的范围。打开一个常用的网站或 App，线路图就会显示这次实际连接。从图中的单条线路可进入该目标的授权审阅。线路多时可点线路组或双指放大。
4. 如果访问失败，可在「访问」粘贴完整域名、IP 或网址，在当前配置的保留记录中按地址查找。打开记录后点「检查访问」。也可以用「检查这个地址」直接带入主机和端口。核对目标后点「开始检查」，再根据结果回原应用重试。

## 核心优势

### 保留原配置语义

未明确授权时，DIRECT、指定节点、手动 select 和原生自动组保持原行为；不能借失败、速度差或
全局候选池推定改路权限。已授权范围由 NetPilot 单一决策者选路、Mihomo 执行，候选仍须符合
实际 provider、过滤、嵌套与协议约束。源 YAML 不自动改写，用户明确锁定、拒绝和本地边界优先。
当前源码以原配置为默认基线；授权增强、显式迁移及新版本效果仍须通过同源真机验收。
旧版默认 `all_rules`、预设和候选列表不构成新授权；旧 APK 或实验不能作为新语义的通过证据。

### 简单与高级共用一套真相

连接、访问、配置分别承载连接控制、真实访问记录与配置维护。策略、规则和诊断从相关任务展开，
共用同一 Profile、Core policy 和 Tunnel Authority。选择策略只调整已授权范围内的偏好，不授予改路权限。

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

首次连接后，可以一次选择哪些流量允许自动选路。除了默认出口，也可以勾选提前命中的域名、域名后缀和规则集。未选的专用出口和固定站点继续使用原配置。只提供节点的规则模式配置默认直连，可选一个备用出口。无需逐站编辑 YAML。

首页显示已允许的范围。有真实连接采用比较后的线路时，首页会展示记录。从「刚才访问有问题」选择网站，可以查看它命中的规则与原出口，重新调整范围。在展开的宽屏上，网站列表与详情可同时查看。订阅更新时，能够核实等价的日常授权继续保留。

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
| 配置 | 保留 Mihomo 主语义；单配置备份/恢复、最近版本、订阅手动更新与确认预览 |
| 策略 | 版本化内置策略、高级自定义策略、Profile 兼容性检查和明确应用状态 |
| 规则 | 固定/候选路径、持久草稿、配置差异重审、来源解释和回退入口 |
| 增强授权 | 原规则、精确目标与组的统一审阅；跨组、代理转直连和直连转代理分别授权 |
| 选路 | CanonicalPolicySpec、RuleConstraint、PathHealth、RoutePlanSnapshot、有界 TCP fallback |
| 访问 | 目标记录、显式检查、结果依据、临时选路与保存修复；检查和写入分别确认 |
| Android | `VpnService`、外部 TUN、前台服务、通知 Stop、Quick Settings、持久恢复、按 App 纳入/绕过 VPN |
| 诊断 | 运行总览、候选探测、近实时连接、问题筛选、规则建议、摘要/完整导出 |
| 产品体验 | 单一品牌主题、语义状态反馈、设置内语言切换、紧凑屏与放大字体适配 |
| 隐私 | App 私有存储、敏感输出保护、私有真机 YAML 外置、生产 APK fixture 禁入 |
| 国际化 | 中文和英文界面 |

完整状态见[产品能力](docs/product-capabilities.md)和[当前能力审计](docs/current-capability-audit.md)。

## 产品体验

界面始终使用单一 NetPilot 品牌主题，不提供白天/黑夜、跟随系统明暗或手动主题切换。颜色、图标与
文字共同表达运行状态。浅色画布、白色内容面和蓝色操作贯穿线路图与其他页面。绿色、琥珀色和红色分别标记健康、警示和失败。品牌图标在深蓝底上用连续线路勾出字母 N，并以天蓝色节点标出终点。语言只在设置中切换，避免同一全局设置
出现多个入口。开发测试可显式注入示例 Profile，但生产入口不会向用户提供虚假的默认配置。

### 连接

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

- 配置源：Profile、原始 YAML、导入、订阅和版本维护；
- 策略参数与应用范围：内置/自定义策略、候选偏好和按 App 纳入/绕过 VPN；
- 规则与增强授权：原规则、目标和组授权、固定/候选规则、修复及草稿。

子页沿来源返回；切换主入口只改变导航。连接控制独立于编辑、加载和审阅，活动连接的取消、断开
或恢复保持可达。已保存、已应用和实际访问结果分别表达。

连接中可在「配置 → 已保存配置」选择另一份配置并确认切换。NetPilot 先校验目标配置，再停止当前连接并重连。切换遇到更新的连接操作或结果不明确时，可以从当前状态继续处理。

暂时不应用的规则编辑可以保存为草稿。在「配置 → 本机草稿」可查看、复制或丢弃。要继续编辑，回到原配置的「规则与增强授权」恢复草稿，核对配置变化和可用出口，确认提交后规则才生效。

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
- 正式签名、可重复构建、GitHub Releases 分发与隐私说明、SBOM 和第三方 notices。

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
- Go 1.25（主机）；Android AAR 固定使用专用 Go 1.26.8；
- Flutter 3.44；
- JDK 17；
- Android SDK、NDK 和 Gradle Wrapper；
- protobuf compiler 3.20。

仓库的 `scripts/env.sh` 用于加载本地固定工具链。不同环境应先检查工具版本和 Android SDK 路径。

首次构建 Android 前运行 `make android-go-toolchain`。该命令按
`scripts/toolchains/android-go.json` 中的官方 SHA256 安装到 NetPilot 专用工具链目录，
不会替换系统 Go。后续 AAR 构建只读取本地安装，并检查产物内嵌的 Go 版本；
专用版本包含 [Go cgo 回调帧对齐修复](https://github.com/golang/go/issues/46893)，
用于避免 ARM64 JNI 返回字符串时触发 `bulkBarrierPreWrite: unaligned arguments`。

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
NETPILOT_PRIVATE_YAML=/absolute/path/profile.yaml \
ANDROID_SERIAL=<serial> \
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
核对当前 Make 进程的实际命令参数；无法核对时拒绝运行。其他平台可直接调用脚本并显式传参。
`--skip-build` 与 `--already-reinstalled` 仍会清空两包数据，不能用于保留现有配置/历史的工作流。

统一真机套件同样先拒绝未确认的调用；直接脚本需要 `--allow-app-data-reset`，Make 入口需要命令行
`ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET=1`。它仅在本次显式确认后向
live YAML 子门禁传递该参数。仅允许 Stop 不代表允许重置；保留配置与历史的工作流必须另行执行。
运行前阅读目标脚本帮助并显式选择设备。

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

项目分发渠道确定为 GitHub Releases。项目许可证已经确定，但准确的隐私与支持说明、完整 SBOM、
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
