# NetPilot 验证契约

> 发布阶段：**Preview / 预览发布**。当前测试覆盖不全面。本文规定如何描述证据，不能把低层结果
> 包装成正式发布或生产可用。

## 1. 基本原则

1. 源码存在、测试通过、APK 可构建、真机运行和正式发布是不同层级。
2. 证据只属于其绑定的 source、artifact、fixture、设备和运行窗口。
3. 任何 failure、skip、超时、环境中断或身份漂移必须保留原结论。
4. 候选出口探测不能替代浏览器/App、VPN route、TUN、DNS 或真实业务证明。
5. “测试很多”不等于“测试全面”；矩阵缺口必须显式列出。
6. Golden 只能证明冻结的布局与视觉 token；它不能替代语义、交互、放大字体或物理设备证据。

## 2. 证据等级

| 等级 | 证明内容 | 不能证明 |
| --- | --- | --- |
| L0 静态 | 格式、schema、lint、架构规则、编译 | 运行行为 |
| L1 单元/组件 | 模块行为、错误边界、确定性 | 跨层和真机行为 |
| L2 主机集成 | Go/Flutter/Android JVM/contract 在主机闭环 | Android 系统、TUN 和真实网络 |
| L3 制品 | APK/AAR 签名、ABI、manifest、内容和 hash | 安装后功能 |
| L4a 真机数据面 | 同工件 VPN/TUN/DNS/真实流量/Stop 恢复 | 完整用户交互与发布矩阵 |
| L4b 真机用户旅程 | 系统 picker、确认、页面、操作、导出等真实旅程 | 其他设备和正式 Release |
| L5 发布 | 正式签名、升级、矩阵、长期质量、合规 | 未列入支持范围的环境 |

## 3. 主机门禁

`make verify-local` 是严格无设备门禁，应至少覆盖：

- Go tests、vet、race、coverage、fuzz 和 portability；
- Mihomo 补丁的定向普通/race tests；
- Python/script tests、架构与仓库卫生门禁；
- protobuf contract、fixtures 和生成 bindings；
- Dart format、Flutter analyze 和 Flutter tests；
- 单一品牌主题、稳定页面 golden、widget semantics、紧凑屏和放大字体合同；
- Android JVM、AndroidTest 编译和 lint；
- shell syntax。

它最高产生 L2 证据。即使退出码为 0，也不能写成“Android 已验证”。

## 4. 制品身份

每个 Android 候选至少记录：

- canonical source SHA-256 和输入集合；
- AAR ABI、variant、bytes 和 SHA-256；
- App APK/Test APK bytes 和 SHA-256；
- package、version、minSdk、targetSdk、签名和 native ABI；
- fixture SHA-256（如果设备门禁使用）；
- 构建命令、退出码和时间。

APK hash 不同就是不同候选。相同源码产生不同 APK 时，真机证据也不能自动互转。

## 5. 真机证据

真机 Gate 还必须绑定：

- 显式 `ANDROID_SERIAL`；
- physical/emulator 类型、API、ABI、manufacturer/model、build fingerprint；
- kernel boot ID；
- 安装前后 APK 字节；
- 测试开始/结束时间、阶段结果和最终清理状态。
- 对用户旅程有影响时，记录语言、窗口/方向、字体缩放和系统辅助设置。

### L4a 最低内容

- 系统 VPN/TUN owner；
- Mihomo runtime 和 committed physical route；
- DNS 与至少一条真实业务流量；
- Stop→Start、网络丢失/恢复或明确不在验证范围；
- 另一 VPN App 抢占权限后，NetPilot 在有界时间内退出 `stopping`，无残留 TUN/Service/native owner，
  再次启动进入正常系统授权流程；
- 活跃 upload-only 显示为“等待响应”；已关闭 TCP upload-only 只能作为可疑尝试，明确 UDP
  upload-only 不得仅凭字节方向判为故障；重复尝试应按次数和涉及目标解释，最近关闭连接不得在保留
  窗口内伪装为活跃；
- OP117 连接观察若推进 Core StateVersion，随后 OP123 必须使用覆盖该回执的运行快照，不得循环重试
  已知过期的规划上下文；规划期间的并发版本推进必须在安装 Snapshot/启动探测前有界刷新并重做纯
  规划，且只允许明确的 typed StateVersion conflict 进入该重试；
- 最终 Stopped、无遗留 Service/VPN transport。

### L4b 最低内容

- 系统文件选择器；
- 导入预览取消与确认；
- 重复配置和命名语义；
- VPN 确认取消/重试/同意；
- 首页/高级、连接/断开、真实访问和诊断导出；
- 设置内语言切换、单一品牌主题、语义状态、紧凑布局和放大字体；
- 清理只作用于该次运行拥有的 App/Test/文档对象。

## 6. 私有测试输入

真实 YAML 不属于仓库。设备 Gate 必须显式设置：

```bash
NETPILOT_PRIVATE_YAML=/absolute/path/profile.yaml
```

要求：

- 文件位于 `.gitignore` 覆盖的私有位置或仓库外；
- 只把单个文件复制到 generated androidTest assets；
- 未设置变量时 androidTest APK 不包含它；
- 生产 App APK 永远不包含它；
- 日志只记录 byte count/hash，不打印内容；
- 设备文件与 host fixture 逐字节绑定。

## 7. Preview 当前缺口

- 并非每个最新候选都完成同工件 L4a/L4b；
- API/OEM/蜂窝/Doze/重启/升级矩阵不全面；
- IPv6、Private DNS、QUIC、复杂 provider 和长期资源测试不全面；
- GPL 与已知 notices 已进入 APK contract；正式签名、可重复构建、完整 SBOM、正式隐私和商店发布仍未闭合。

因此任何对外说明都必须使用“Preview”“测试覆盖仍不全面”，并避免“稳定”“全面兼容”“生产可用”。

## 8. 结果记录

单次证据写入 CI artifact 或本地忽略目录，不追加到当前设计文档。至少记录：

```text
status=passed|failed|blocked|not_run
source_sha256=...
artifact_sha256=...
device_identity=...
started_at=...
finished_at=...
exit_code=...
remaining_gaps=...
```

发布状态统一在[当前能力审计](current-capability-audit.md)维护。
