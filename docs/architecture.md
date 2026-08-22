# NetPilot 架构

> 发布阶段：**Preview / 预览发布**。本文描述当前生产架构，不表示兼容性、长期稳定性或发布矩阵
> 已经完成。

## 1. 架构目标

NetPilot 的优势来自一个独立、本地且可解释的控制层：它保留用户导入配置的静态语义，同时在规则
允许的范围内，根据当前网络和近期结果为后续新连接生成 RoutePlan。

架构必须同时满足：

- 普通与高级体验共享一个行为模型；
- UI 不拥有路由算法，Android Host 不复制 Core policy；
- 静态规则不能被学习结果静默覆盖；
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
Android Host
  permission / VpnService / TUN / network / durable recovery
        |
        | borrowed external TUN + RoutePlanSnapshot
        v
Mihomo
  imported rule match / path connect / traffic execution / observation
```

### Flutter UI

负责用户意图、编辑草稿、页面导航、渐进式呈现和操作级 owner。它可以显示 Core/Host 真相，但不能
定义策略参数、重新排名路径或保存第二份 Tunnel 状态。

弹窗属于异步交互边界。新建、编辑和观察建议的规则草稿均在打开前捕获 Profile/Core 版本，提交前由
同一个 coordinator 重验。配置读取未完成时，首页仍根据 Host 权威显示断开、取消或恢复；安全退出
不依赖 Profile 可用。

### Go Core

负责 Profile、版本化内置策略、自定义策略、RuleOverlay、PathHealth、CanonicalPolicySpec、
RuleConstraint、RoutePlan、持久化、校验和确定性编译。它不请求 Android 权限，也不直接持有 TUN。

### Android Host

负责 VPN 权限、前台服务、`VpnService`、TUN、底层网络、通知、Quick Settings、SQLite 平台状态、
durable command/effect 和进程恢复。它通过 control.v1 OP219 `GET_HOST_SNAPSHOT` 提供一致的平台只读
快照；它消费 Core 结果，不复制 Core 的选路逻辑。

### Mihomo

负责解析和执行最终 Mihomo 配置、命中导入规则、建立连接和转发流量。NetPilot 只维护必要的窄
Go Mobile 适配层和补丁，不重新实现代理协议。

Android 生产数据面只使用 Mihomo，不提供第二执行引擎。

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

- 具体静态规则默认 fixed，不进入全局自适应。
- 最终兜底、未知流量或显式候选规则才允许在获准集合内排名。
- fixed rule 缺少可解析路径时失败关闭，不退回全局智能选择。
- PathHealth 和学习结果只更新 RoutePlanSnapshot，不编译成 DecisionCache YAML 规则。
- TCP fallback 仅在发送业务字节前发生；UDP 保持单 association。
- Host 以当前 artifact 的 `smart_routing` 为最终执行门；关闭时清除 RoutePlanSnapshot，禁止旧快照或
  后续 telemetry 重新介入数据面。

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

- YAML 输入有大小、深度、节点数、alias、集合和 scalar 预算。
- 编译结果可能包含凭据；CLI 默认拒绝写到 stdout，文件使用私有权限。
- Android owner resolver 当前不可用时，PROCESS/UID 等危险规则在连接前失败关闭。
- controller 只允许 loopback；外部明文 HTTP 由 Android 网络安全配置拒绝。
- 诊断分摘要和完整证据；脱敏降低暴露，不等于匿名化。
- 私有真机 YAML 是外部输入，只能显式进入 androidTest，生产 APK 必须保持 absent。

## 7. 仓库结构

```text
cmd/netpilot/                 development CLI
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
contracts/                    protobuf schemas and fixtures
scripts/                      build, evidence and hygiene gates
```

## 8. 预览版开放问题

- 兼容性和长期稳定性证据不足；
- IPv6、Private DNS、QUIC 和复杂 provider 行为仍需扩大验证；
- 订阅更新与桌面产品未实现；
- 正式签名、可重复构建、升级和合规未闭合；
- 当前工作树可能包含未提交改动；最终候选必须用 canonical source manifest 绑定 source 与工件。

具体代码入口见[当前实现](current-design.md)，发布缺口见[当前能力审计](current-capability-audit.md)。
