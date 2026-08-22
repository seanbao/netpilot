# NetPilot 当前实现

> 发布阶段：**Preview / 预览发布**。本文只描述当前代码。

## 1. 产品入口

Flutter 入口是 `ui/flutter/lib/main.dart`，组合根在 `app/netpilot_app.dart`，主页面控制器在
`home/home_controller.dart`。顶层导航只有“首页 / 高级”：

- 首页：导入提示、当前 Profile、策略、RoutePlan 摘要、健康结论、状态解释和一个连接主动作；
- 高级：配置、策略与路径、规则、诊断；
- 帮助：从 AppBar 常驻入口查看开始使用、状态证据、YAML/RoutePlan、策略规则、诊断恢复和术语表；
- 设置：语言、Quick Settings、数据与隐私、诊断数据、Preview 状态和版本信息；语言不在 AppBar
  保留第二入口。

AppBar 与“关于 NetPilot”均明确显示预览版，说明测试覆盖不全面且不应运行在关键生产网络。
`app/netpilot_theme.dart` 定义唯一 NetPilot 品牌主题、间距、圆角、触控和语义状态 token；组合根固定
使用 `ThemeMode.light`，不注册 dark/system/dynamic theme。主题以橄榄绿承担品牌和信息层级，青柠色
承担健康运行和选中状态，普通容器使用暖白与低对比中性色，不使用大面积黑色容器。示例 Profile 只能由测试显式
打开 `enableDevelopmentSampleProfile`，生产 `main.dart` 不启用该入口。

桌面名称保持简短的 `NetPilot`，Preview 阶段由 AppBar 和“关于 NetPilot”表达，避免 Launcher 标签换行。
Android 启动窗口显示同源品牌图标，在 Flutter 首帧前提供明确的启动反馈。

## 2. Go Core

### Profile 与导入

- `internal/importer/clash/`：有界 YAML 解析、规范化和 warning；
- `internal/appservice/`：Profile、content lease、mutation journal、runtime state 和持久化；
- `internal/model/`：跨 use case 的值模型；
- `internal/compiler/mihomo/`：唯一生产编译器。

`third_party/mihomo/` 必须保留：它是 `go.mod` replace 指向的嵌入式数据面 fork，并由 Go Mobile
AAR 直接编译。该目录只保留 Go module、协议实现、运行资源、测试、许可证和
`NETPILOT_PATCH.md` 定义的补丁合同。

系统文件先进入 Host 私有 staging，再通过有界 content lease 交给 Core。纯预览与保存是两个操作；
保存、切换、重命名和删除使用 mutation identity、CAS 和最低 StateVersion 处理不确定结果。

### 策略与选路

- `internal/policycatalog/`：版本化内置策略；
- `internal/routing/`：CanonicalPolicySpec、RuleConstraint、CandidateScope、Rank、PathHealth 和
  RoutePlanSnapshot；
- `internal/appservice/runtime_*`：runtime read model、telemetry、planning 和 change history。

内置与自定义策略最终进入同一 canonical compiler。DecisionCache 只保留兼容/诊断语义，不进入
可执行规则栈。固定和候选 overlay 由 Mihomo 编译器投影到规则匹配层，选路结果由轻量 Snapshot
单独发布。健康样本按当前 canonical policy 的 PlanTTLSeconds 限时；失败冷却以真实失败时间为基准，
从保留历史重建时不会重新续期。冷却结束后旧失败 episode 退出本轮健康统计，过期证据回到未知，
授权约束仍先于排名。RoutePlan 截止时间不晚于任一参与健康统计的样本到期点或候选冷却转换点。

## 3. control.v1 与移动边界

契约在 `contracts/netpilot/v1/`。`internal/controlv1/` 校验 envelope、schema fingerprint、operation、
deadline、mutation identity、大小和 typed oneof，再调用 appservice。

`mobile/netpilot/netpilot.go` 只暴露 `ExecuteCoreControlV1`。生成的 Dart/Kotlin/Java/Go bindings 由
`scripts/check_bridge_contract.py` 验证，调用方不得恢复 JSON 业务旁路。

`mobile/mihomo/` 是独立窄边界，负责外部 TUN、socket protect/bind、连接探测、RoutePlanSnapshot
安装和 observation。它不拥有 Profile 或策略。

## 4. Android Host

Android 代码在 `ui/flutter/android/app/src/main/kotlin/app/netpilot/android/`，主要职责包括：

- `MainActivity` 与 control.v1 binary bridge；
- `NetpilotVpnService`、VPN permission 和前台通知；
- TUN 构建、Mihomo runtime、底层网络与 system DNS；
- durable Host command/outbox/effect、SQLite Authority 和进程恢复；
- Quick Settings、通知 Stop、诊断导出和系统设置入口。

Flutter 启动读取使用 control.v1 OP219 `GET_HOST_SNAPSHOT` 一次取得一致 Host read model；不再用旧的
UI preferences、Tunnel status 或 Host-command 列表拼接启动状态。SQLite 平台状态迁移保持精确
cardinality：没有 preferences 时不会凭空生成 routing-policy handoff。

完整 durable Host 协商 `reserved_host_control_v1` 后，Flutter 和 Android 为 Stop 与精确权威读回
分别保留一个执行槽。Android 的普通 provider、Stop、Host snapshot/command query 使用分开的有界
队列和准入预算；快照读取阻塞不会消耗 Stop 槽。Flutter 的每条保留通道最多再排队一个调用，超量以
可重试错误返回。旧 Host 未声明该特征时保持原协商并发上限，不能向旧实现超发请求。该机制只保证
请求可进入 Host；完成仍以持久化回执和资源终态为准。

Start/Stop/Reload/Recover 都绑定精确 command、session、artifact 和 owner。迟到 callback、旧 worker、
旧页面请求或跨 lineage 状态不能覆盖新权威。发生不确定 native apply 时保持 fail-closed，并通过有界
读回或新进程恢复结算。

系统把 VPN 权限交给 Clash Meta 等其他 App 时，`onRevoke()` 会持久化 recovery Stop 并立即退出
数据面。清理若无法在期限内证明完成，Android Host 先建立独立 JobScheduler 恢复接力，再替换异常
进程；冷进程负责把旧 Stop 收敛到终态，避免界面长期停在“停止中”且无法再次连接。

## 5. 自适应数据面

Mihomo 先执行最终编译规则匹配（显式 NetPilot 固定/候选规则位于导入规则之前），再在 NetPilot 允许的
rule seam 读取 RoutePlanSnapshot：

- fixed constraint 只能得到一个路径；
- candidate constraint 只能在已授权集合中排序；
- 默认 adaptive scope 只覆盖最终兜底/未知流量；
- TCP 在业务数据发送前执行有限竞速或串行 fallback；
- 任何业务字节发送后都不换路重放；
- UDP 不复制 association。

路径健康变化只替换不可变 Snapshot，不重建 TUN、不完整 Reload Mihomo。

没有新连接时，Runtime Monitor 仍按快照中最早到期的计划安排一次可取消唤醒，并在已有 telemetry
执行通道中重新规划；停止和替换快照会使旧回调失效。重建失败保持明确降级并按退避间隔维护，
数据面拒绝过期计划，继续遵守导入 YAML。时间流逝不伪造 Core 状态写入：同代快照只有在旧计划已
到期、所有新计划仍有效且 Profile/graph/policy/network/source 身份完全一致时可以续期。仍有效的
同代不同内容保持冲突，旧快照回放失败关闭。

运行 artifact 的 `smart_routing` 是数据面总开关。关闭时 Runtime Monitor 会清除已安装的
RoutePlanSnapshot，并拒绝后续快照重建；运行观察仍可用于诊断，但后续连接只执行当前加载的 YAML。

连接统计明确显示“上行/下行”而不是无方向的两个数字。活跃连接只有上行属于等待响应的中间状态；
已关闭 TCP 仅上行是需要结合失败样本和路径探测判断的可疑尝试，明确 UDP 仅上行可能是合法单向报文
或并发竞速，不能自动升级为故障。Mihomo 对最近关闭连接输出明确关闭时间和传输协议，避免 5 秒保留
窗口造成假活跃；诊断以“尝试次数/涉及目标”说明重复记录，并额外输出本次有界返回窗口内流量形态
和 TCP/UDP 协议聚合，每条记录也明确显示传输协议。旧记录没有协议字段时显示“未记录”，不会推断为
TCP 或 UDP。即使当前 artifact owner 已丢失也能分析已返回记录的分布，但不会把它表述成完整历史。
Mihomo 的 `chains` 按“具体节点到外层代理组”返回；Flutter 展示前反转为用户理解的“规则到外层出口，
再到实际节点”，并去掉与 `outbound` 重复的外层组。固定路径锁定的是 YAML 出口；若出口是代理组，
组内节点仍由 YAML 策略选择，NetPilot 不会把它误写成另一次出口选择。

Runtime Monitor 写入连接观察后，以 OP117 回执 StateVersion 作为下一次 OP123 的最小栅栏。5 秒运行
配置缓存若不覆盖回执版本会立即刷新；若并发 telemetry 又在规划期间推进版本，只对 Core 返回的明确
StateVersion 冲突执行最多 3 次“读取更高版本后重做纯规划”。整批目标规划完成后才安装 Snapshot 或
发起探测；刷新仍不覆盖或版本没有前进时显式降级，不会重复提交已知过期的规划请求。

## 6. Flutter 交互实现

页面动作由 coordinator/state 模型承载，widget 只渲染和提交意图。关键边界包括：

- Profile import/preview/save 的 single-flight、catalog owner 和不同名称副本语义；
- hydration、rename、delete、restore 的 editor owner；
- policy/rule mutation 的 optimistic state、回执读回和 workspace owner；新建规则也通过
  RuntimeRuleActionCoordinator 在弹窗前捕获、提交前重验 Profile 与 StateVersion，避免草稿跨配置写入。
  同一只读校验传入编辑器：提交前失效就显示明确提示、保持输入和取消入口，关闭不等于保存草稿。
  最终返回后仍重验，拒绝写入时产生用户通知，避免诊断 telemetry 推进版本后静默丢稿；
- Start permission、status polling、timeout 和 Stop escape action；首页的断开/取消/恢复由
  TunnelActionState 决定，不依赖 Profile hydration 成功，配置恢复失败仍有安全退出入口；
- diagnostics refresh/export 的 exact operation owner 和有界数据窗口。
- 单一品牌主题、共享视觉 token、语义状态色、至少 48 dp 触控目标以及紧凑/放大字体布局；
- Android 启动窗口不再提供 night override，Launcher 与 Quick Settings 使用同一“分流路径 + 三个节点”
  品牌语义，避免启动阶段闪现另一主题或继续显示 Flutter 脚手架图标；
  系统导航栏的基础资源采用品牌深橄榄色承载白色图标；API 27 及以上通过版本化主题使用浅色底与
  深色图标，兼顾最低 API 的资源兼容性和图标对比度；
- 设置内容渐进展开；语言只在设置内修改，生产入口不暴露测试示例 Profile。
- 首页策略摘要只保留策略结论和实际介入范围；完整选路状态与依据进入详情，不在首屏重复展示。
- 策略弹层的状态来自 HomeController；父级 catalog/loading/error 更新会重绘已打开的弹层，失败
  可直接重试。弹层不读取 bridge、不持有第二份 catalog，刷新或失败期间不可选择残留旧结果。
- 策略确认由 HomeController 捕获并重验配置内容和当前策略 owner；确认期间切换配置或更改策略，
  不会把旧确认应用到新的配置或覆盖新的策略。
- 规则创建和编辑使用聚焦对话框，手机宽度下匹配类型和值上下排列；候选路径顺序只显示一个操作入口，
  已加入的路径不会再次出现在“添加其他路径”中。
- 首页“为什么是这个状态”基于同一 Profile、RuntimeConfig 和 Tunnel Authority 快照，展示结论、判断
  依据、当前选路范围、生效时机及可执行下一步；不把 VPN/TUN 资源就绪写成业务目标已验证。
- AppBar 常驻帮助入口提供可重复查看的应用内指南；高级 YAML 介入说明可直接打开对应选路章节，
  紧凑屏幕和 2 倍字体仍保持可滚动与可触达。
- 诊断中的“配置”显示用户保存的名称，不显示内部 Profile ID；只有绑定当前 Profile、Tunnel Session
  与 applied artifact 的双向连接记录才能把数据面从“未观察到”提升为“至少承载过一条连接”，该结论
  仍不能扩张为所有目标可达。
- 策略快捷项明确把建连前备用路径尝试限定为 TCP；UDP 只在允许范围内选择一条路径建立会话，不复制
  或重放报文。规则编辑器按 DOMAIN/KEYWORD/CIDR 显示输入示例，并对 MATCH 单独说明覆盖范围。
- 修改已绑定 Profile 时，保存动作先执行纯 OP126：Flutter 展示该次 Core 产物、RoutingPolicyImpact、
  当前 Tunnel Authority 和源文件边界；若 Core 要求内置策略重解析或自定义策略待检查确认，用户选择会
  作为 `RoutingPolicyReconcileDecision` 随同一 SaveProfile mutation 提交，过期 policy fence 失败关闭。
- 首页直接显示当前介入范围；高级策略页把“导入 YAML、显式规则、RoutePlan、生效时机”组织为一条
  可展开解释链，并明确区分配置预估与实际连接证据。
- 诊断导出的 `smart_routing` 在 Core routing-policy authority 已采用时取 Core 的
  `dynamic_rules_enabled`；只有 legacy/no-profile 场景才回退到 Host preference，并同时导出 authority
  标签，避免旧偏好冒充当前执行语义。

首页不重复高级信息；高级连接条只显示 Tunnel 结果和动作。普通用户看到任务语言，高级用户仍能
查看 Profile、规则来源、RoutePlan、artifact 和诊断证据。

## 7. 构建与私有输入

- `make verify-local`：严格无设备主机门禁；
- `make apk`：ARM64 Debug Preview；
- `make release-apk`：要求外部正式签名并 fail-closed；
- `scripts/check_repository_hygiene.py`：文档、私有输入、生成物和目录边界门禁。

真实 YAML 不属于 canonical source。真机测试通过
`NETPILOT_PRIVATE_YAML=/absolute/path/profile.yaml` 显式提供；Gradle 会把这一个文件复制到
generated androidTest assets。未设置变量时目录为空，生产 App APK 永远不能包含该 fixture。

## 8. 当前限制

- Android 生产数据面只有 Mihomo；无第二引擎 fallback。
- owner resolver 不可用，因此 PROCESS/UID 等规则在预览/启动前失败关闭。
- 学习和运行记录有界，不提供跨设备同步或长期趋势。
- 订阅自动更新、桌面产品、Always-on、kill switch 和按 App 路由未实现。
- API/OEM/网络/Doze/重启/升级/IPv6/Private DNS/QUIC/长期性能测试不全面。
- GPL-3.0-only 和 App 法律材料已建立；正式签名、可重复构建、完整 SBOM、正式隐私政策和商店材料未完成。

产品能力见[产品能力](product-capabilities.md)，证据边界见[验证契约](verification-contract.md)。
