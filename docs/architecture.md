# NetPilot 架构

> 发布阶段：**Preview / 预览发布**。本文描述当前生产架构，不表示兼容性、长期稳定性或发布矩阵
> 已经完成。

## 1. 架构目标

NetPilot 的优势来自一个独立、本地且可解释的控制层：它保留用户导入配置的静态语义，同时在规则
允许的范围内，根据当前网络和近期结果为后续新连接生成 RoutePlan。

架构必须同时满足：

- 普通与高级体验共享一个行为模型；
- UI 不拥有路由算法，Android Host 不复制 Core policy；
- 学习不改写源配置；普通规则的首选出口可在获准范围内调整，明确拒绝、用户锁定和本地访问边界仍是硬约束；
- 路径变化不要求重建 TUN 或完整 Reload；
- 恢复歧义、owner 缺失和危险配置失败关闭；
- 每个结论能够追溯到 source、state、artifact 和 runtime evidence。

## 2. 四层职责

```text
Flutter UI
  intent / draft / presentation owner
        |
        | typed control.v1
        v
Go Core
  Profile / policy / rule / validation / persistence / RoutePlan
        |
        | artifact + policy/state identity
        v
Android Host or desktop daemon
  Android: VpnService, external TUN, network and recovery
  Ubuntu / Windows: local proxy, OS proxy, tray integration and optional TUN
        |
        | platform ingress + RoutePlanSnapshot
        v
Mihomo
  imported rule match / path connect / traffic execution / observation
```

### Flutter UI

负责用户意图、编辑草稿、页面导航、渐进式呈现和操作级 owner。它可以显示 Core/Host 真相，但不能
定义策略参数、重新排名路径或保存第二份 Tunnel 状态。

弹窗属于异步交互边界。新建、编辑和观察建议的规则草稿由同一个 coordinator 捕获并重验 Profile
与 Core configurationRevision；该不透明摘要绑定配置内容、策略和有序规则，遥测更新不会使编辑
失效。缺少修订的旧 Host 保留精确 StateVersion 栅栏。配置变化后必须显式重审差异，提交携带已审阅
修订，由 Core 锁内 CAS 拒绝并发修改；重审本身不会提交规则。

HostRuleDraftStore 只持久化按 Profile/规则槽位绑定的编辑输入，不是配置权威。恢复草稿需要可验证
修订；列表刷新不取得写入权，读取具体草稿后按 write ID 条件保存，确认提交后才条件删除。保存失败
明确提示恢复不可保证，保留重试和放弃未保存输入的出口。配置读取未完成时，首页仍根据 Host 权威
显示断开、取消或恢复；安全退出不依赖 Profile 可用。

规则归属、提交回调和诊断证据接线的源码检查使用代码 token、平衡调用与直接参数约束，减少对缩进
和换行的耦合。格式变化可通过，丢弃回调、绕过归属或借用其它节点语义仍须被变异测试拒绝；这些
结构检查不取代 widget/controller 行为测试或真机执行证据。

### Go Core

负责 Profile、版本化内置策略、自定义策略、RuleOverlay、PathHealth、CanonicalPolicySpec、
RuleConstraint、RoutePlan、持久化、校验和确定性编译。它不请求 Android 权限，也不直接持有 TUN。

### Android Host

负责 VPN 权限、前台服务、`VpnService`、TUN、底层网络、通知、Quick Settings、SQLite 平台状态、
durable command/effect 和进程恢复。它通过 control.v1 OP219 `GET_HOST_SNAPSHOT` 提供一致的平台只读
快照；它消费 Core 结果，不复制 Core 的选路逻辑。

### 桌面 Host

Ubuntu Linux amd64 和 Windows x64 的 Flutter runner 负责窗口、托盘及启动。`cmd/netpilot-desktopd/` 通过本机 IPC 接收控制请求，由 `internal/desktophost/` 管理 Mihomo、本地 HTTP/SOCKS5 代理、系统代理和可选 TUN。Ubuntu `.deb` 安装受保护的按用户授权启动器，并读取 systemd-resolved 的链路 DNS 状态。Windows 便携包支持本地代理，Program Files 安装支持提权运行 Wintun。桌面安装与实际网络行为需在目标系统验收。macOS 暂无 runner。

### Mihomo

负责解析和执行最终 Mihomo 配置、命中导入规则、建立连接和转发流量。NetPilot 只维护必要的窄
Go Mobile 适配层和补丁，不重新实现代理协议。

Android 生产数据面只使用 Mihomo，不提供第二执行引擎。

原生控制通道选择续期唤醒时间时，只读取已安装句柄的原始期限、原子退役状态和注册表身份。
该调度提示不证明授权或来源仍有效，也不进入 Core、原生来源或 provider 校验，避免只读维护占用
真实请求终态上报所需的锁。真正执行续期仍重新验证原句柄、Core 授权、来源、期限和精确 CAS；
读取提示不会延长旧期限、确认请求结果或给新连接授予权限。

## 3. 主控制流

### 导入与准备

```text
系统文件选择器
  -> Host 私有 staging / 有界上传
  -> Core 纯预览
  -> 用户确认
  -> mutation journal 保存并激活 Profile
  -> Core 读取 Profile + policy + rule
  -> 编译 Mihomo artifact
```

预览不写入 Profile、遥测或 live state。重复内容优先复用现有 Profile；确认前复验目录 owner，避免
迟到确认基于旧目录写入。

### 配置备份、历史与订阅更新（D1 / D2）

`ProfileUpdateCommand` 统一描述 YAML 更新、便携备份恢复和保留版本恢复；OP136 只做预览，OP137
通过既有 mutation journal 与业务事务提交。`configuration_revision` 覆盖完整可编辑配置和 Core
lineage，排除 telemetry 与缓存，因此预览后修改策略、规则、应用范围或订阅地址都会拒绝旧确认，
普通诊断刷新不会使编辑失效。YAML 更新继承用户覆盖；恢复操作应用备份中的策略、规则和显式应用范围。
单 Profile 的 body、配置引用和回执具有一个提交边界；多个 Profile 的恢复不具有全局原子性。

历史最多五版/Profile、全库 32 MiB，历史文档与 YAML 使用同一不可变 blob 存储。SQLite 只保存
内容引用及摘要，加载时校验，GC 同时保留当前状态、恢复 checkpoint 和未完成 mutation 所引用的 body。
便携备份通过 OP135 按 48 KiB 读取，OP125 最多暂存 4 MiB 传输；YAML 解析仍限制 1 MiB。备份包含
原始 YAML，因而可能包含节点凭据，但排除订阅 URL、运行历史和 Host 权威。新的配置身份不会继承旧
Host 会话；恢复到现有 Profile 保留其本地订阅元数据。

订阅地址由 Core OP138 持久化。Android OP224 使用物理非 VPN `Network` 解析和下载，不改变进程
网络绑定或应用自身 UID 的 TUN 捕获约束。默认按公网 HTTPS 校验各跳。显式受信的局域网地址仅可经直连 Wi-Fi 或以太网手动检查。连接固定到已校验
IP，同时使用原域名的 HTTP Host、SNI 和默认 TLS hostname verifier。下载最多三次重定向、20 秒总等待
和 1 MiB，不自动应用。成功结果仅为暂存 lease；失败、过期 owner 或用户取消保留当前配置。
下载和清理采用固定 worker 与有界槽；无法中断的 OS/Core 调用会占用已有资源，不能通过无界新线程
绕过它，也不宣称此预算能中断系统调用。公网 HTTPS 来源可逐个开启 Android 周期检查，发现变更后由用户预览并确认应用。

**English:** Configuration lifecycle mutations share Core's existing journal and atomic per-profile
transaction. A configuration digest fences YAML, policy, rules, application scope and subscription
metadata without depending on telemetry generation. Backups and five-version history use bounded
content-addressed blobs. Android binds subscription fetches to a physical network and verifies the original TLS hostname. Public HTTPS sources support periodic checks by opt-in. Trusted LAN sources use manual checks on a directly connected network. Fetching produces an
attachment; preview and explicit application remain separate. A timeout bounds the caller's wait,
not the completion of an uninterruptible system call. Batch restoration is not a global transaction.

### 连接与执行

```text
Flutter Start intent
  -> Android 系统 VPN 确认（仅需要时）
  -> durable Host command
  -> Core OP109 artifact
  -> VpnService 创建并持有 TUN
  -> Mihomo 借用 TUN fd 副本
  -> committed underlay + DNS + route
  -> Running / observation
```

Host 只接受与当前 Profile、policy hash、StateVersion 和 capability 一致的 artifact。未知或迟到结果
不得覆盖新 owner。

Android 通过 `VpnService.onRevoke()` 处理系统或另一 VPN App 抢占：先关闭新 ingress、持久化 recovery
Stop，再清理当前 Service/TUN/Core owner。若清理结果在有界期限内仍不确定，Host 必须先确认独立的
JobScheduler A/B 恢复接力，再替换已 poisoned 的 Linux 进程；新进程用新的 native proof epoch 从
Detached 检查点结算原 Stop。没有已确认的后继接力时禁止直接结束进程。

### 自适应选路

```text
compiled rule match (explicit NetPilot overlays, then imported YAML)
  -> RuleConstraint
  -> CandidateScope
  -> canonical Rank
  -> RoutePlan(primary, fallbacks, reason, expiry)
  -> immutable RoutePlanSnapshot
  -> new connection selector
```

- 原配置默认权威：未授权时保留导入规则、原出口和原生组算法。为兼容既有 policy hash 而保留的
  `all_rules` / `enforce` 只描述规划参数；`migration_required` 不授予自动选路、探测或试用权限。
- 增强执行须绑定本版明确审阅确认的规则、目标或组范围；跨组、DIRECT→代理与代理→DIRECT
  分别检查许可。REJECT、用户锁定和本地访问边界优先，未知解析或目标身份不能据此获得权限；
  真实覆盖与效果仍须同源验证。
- fixed rule 缺少可解析路径时失败关闭，不退回全局智能选择。
- PathHealth 和学习结果只更新 RoutePlanSnapshot，不编译成 DecisionCache YAML 规则。
- TCP 仅在发送业务字节前尝试有限候选，合格的 TLS ClientHello 可在此阶段竞速。
- 普通 UDP 保持单一关联。合格的 QUIC Initial 最多暂存 4 个初始数据报、合计 8 KiB，旧套接字关闭后才依次重试。遇到 0-RTT 即禁用重试。
- Host 另以当前 artifact 的 `smart_routing` 控制执行总开关；开启本身不构成范围授权。关闭时清除
  RoutePlanSnapshot，禁止旧快照或后续 telemetry 重新介入数据面。

## 4. 状态所有权

| 状态 | 唯一写入者 | 主要读者 |
| --- | --- | --- |
| Profile、policy、RuleOverlay | Go Core mutation journal | Flutter、artifact compiler |
| PathHealth、RoutePlan | Go Core | Flutter、Android Host、Mihomo selector |
| UI draft、route、operation owner | Flutter | Flutter widgets/coordinators |
| VPN permission、command/effect、TUN | Android Host | Flutter、diagnostics、Mihomo adapter |
| 连接执行和数据面 observation | Mihomo/Host bridge | Core telemetry、diagnostics |

诊断中的选路总开关按 `Core routing policy -> legacy Host preference -> frozen UI snapshot` 解析，并显式
记录 authority；active artifact 的开关另以 desired/applied artifact 字段报告，两者不能互相冒充。

跨 Authority 的操作不是全局原子事务。每层使用版本、fingerprint、lease 和有界重读明确表达已提交、
待应用、未知或失败。

## 5. 接口边界

- Flutter/Android/Go 业务操作使用 protobuf `control.v1` binary envelope。
- `mobile/netpilot.ExecuteCoreControlV1` 是 Go Core 的生产 Go Mobile 入口。
- `mobile/mihomo` 只暴露数据面需要的配置、TUN、socket route、RoutePlan 和 observation API。
- 高频 telemetry 与用户 mutation 分开，不伪装成同一事务。
- artifact preparation 是无副作用读取；实际 apply 属于 Android Host。

短连接快照携带 Core 记录的明确 `closedAt` 和 Mihomo `network`，Android 不再把保留窗口中的已关闭
连接临时解释为活跃。活跃连接“有上行、无下行”只表示尚未观察到响应；已关闭的 TCP 仅上行可作为
可疑线索，明确的 UDP 仅上行仍可能是合法单向报文或竞速尝试，不能仅凭字节方向判为路径失败。
`RuntimeObservation.network` 将这项采集证据从 Android 经 Core 原样带到 Flutter；诊断同时保留本次
有界返回窗口中 scoped 与未归属历史的 TCP/UDP/未记录协议及流量形态聚合计数，不能把它扩张为完整
历史，也不能用历史记录冒充当前会话结论。

连接观察写入或并发 telemetry 可能推进 Core StateVersion。OP117 回执因此是后续 OP123 规划的最小
版本栅栏；Android 只有在缓存覆盖该版本时才允许规划。规划遇到 Core 明确返回的 StateVersion 冲突时，
必须在任何 Snapshot 安装或探测副作用前有界刷新整个目标集合；不能用同一过期请求制造无效重试和
错误风暴。

## 6. 数据与安全边界

- YAML 输入有大小、深度、节点数、alias、集合和 scalar 预算。主规则和子规则合计最多 8,192 条用户规则。原生目录最多 9,216 项，含最多 1,024 条编译生成的规则。
- 编译结果可能包含凭据；CLI 默认拒绝写到 stdout，文件使用私有权限。
- Android 可按应用名单纳入或绕过 VPN。Android 10+ 可用 `UID` / `PROCESS-NAME` 按已核实的连接归属选择出口，无法确认归属时拒绝依赖它的连接。系统 Always-on VPN 可启动已保存配置，断网保护由 Android 管理，重启和断网行为须真机验收。
- controller 只允许 loopback；外部明文 HTTP 由 Android 网络安全配置拒绝。
- 诊断分摘要和完整证据；脱敏降低暴露，不等于匿名化。
- 私有真机 YAML 是外部输入，只能显式进入 androidTest，生产 APK 必须保持 absent。

## 7. 仓库结构

```text
cmd/netpilot/                 development CLI
cmd/netpilot-desktopd/        desktop daemon entry point
internal/desktophost/         desktop IPC, proxy, TUN and OS integration
internal/appservice/          Core use cases and persistence
internal/compiler/mihomo/     the only production config compiler
internal/importer/clash/      bounded Clash/mihomo import
internal/policycatalog/       versioned built-in policies
internal/routing/             canonical constraints, rank and RoutePlan
internal/controlv1/           typed binary application boundary
mobile/netpilot/              Go Mobile Core bridge
mobile/mihomo/                narrow Mihomo runtime bridge
third_party/mihomo/           pinned embedded data-plane fork and patch contract
ui/flutter/lib/               Flutter product UI
ui/flutter/android/app/src/   Android Host and tests
ui/flutter/linux/             Linux runner and per-user TUN launcher
ui/flutter/windows/           Windows runner, tray and elevation
contracts/                    protobuf schemas and fixtures
scripts/                      build, evidence and hygiene gates
```

## 8. 预览版开放问题

- 兼容性和长期稳定性证据不足；
- IPv6、Private DNS、QUIC 和复杂 provider 行为仍需扩大验证；
- Android 后台检查的系统调度、桌面权限提示及安装升级仍需扩大原生验证；
- 正式签名、可重复构建、升级和合规未闭合；
- 当前工作树可能包含未提交改动；最终候选必须用 canonical source manifest 绑定 source 与工件。

具体代码入口见[当前实现](current-design.md)，发布缺口见[当前能力审计](current-capability-audit.md)。
