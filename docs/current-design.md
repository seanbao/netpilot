# NetPilot 当前实现

> 发布阶段：**Preview / 预览发布**。本文只描述当前代码。

## 1. 产品入口

Flutter 入口是 `ui/flutter/lib/main.dart`，组合根在 `app/netpilot_app.dart`，主页面控制器在
`home/home_controller.dart`。顶层导航只有“首页 / 高级”：

- 首页：导入提示、当前 Profile、策略、RoutePlan 摘要、健康结论和一个连接主动作；
- 高级：配置、策略与路径、规则、诊断；
- 设置：语言、Quick Settings、数据与隐私、诊断数据、Preview 状态和版本信息。

AppBar 与“关于 NetPilot”均明确显示预览版，说明测试覆盖不全面且不应运行在关键生产网络。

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
单独发布。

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

Start/Stop/Reload/Recover 都绑定精确 command、session、artifact 和 owner。迟到 callback、旧 worker、
旧页面请求或跨 lineage 状态不能覆盖新权威。发生不确定 native apply 时保持 fail-closed，并通过有界
读回或新进程恢复结算。

## 5. 自适应数据面

Mihomo 先执行导入规则匹配，再在 NetPilot 允许的 rule seam 读取 RoutePlanSnapshot：

- fixed constraint 只能得到一个路径；
- candidate constraint 只能在已授权集合中排序；
- 默认 adaptive scope 只覆盖最终兜底/未知流量；
- TCP 在业务数据发送前执行有限竞速或串行 fallback；
- 任何业务字节发送后都不换路重放；
- UDP 不复制 association。

路径健康变化只替换不可变 Snapshot，不重建 TUN、不完整 Reload Mihomo。

## 6. Flutter 交互实现

页面动作由 coordinator/state 模型承载，widget 只渲染和提交意图。关键边界包括：

- Profile import/preview/save 的 single-flight、catalog owner 和不同名称副本语义；
- hydration、rename、delete、restore 的 editor owner；
- policy/rule mutation 的 optimistic state、回执读回和 workspace owner；
- Start permission、status polling、timeout 和 Stop escape action；
- diagnostics refresh/export 的 exact operation owner 和有界数据窗口。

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
