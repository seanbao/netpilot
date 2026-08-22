# NetPilot 当前能力与发布审计

> 审计日期：2026-08-31  
> 发布阶段：**Preview / 预览发布**  
> 结论：核心产品链已经形成，但测试、签名、兼容性和合规仍不足以支持正式发布或生产承诺。

## 1. 当前结论

NetPilot 已经具备从配置导入、策略选择、Android VPN 执行、运行反馈到诊断恢复的完整产品主链，
并形成以下差异化能力：

- 在保留 Clash/mihomo 静态规则的前提下，对明确授权范围内的新连接进行自适应选路；
- 简单首页和高级工作区共用同一 Core policy、Profile 和 Tunnel Authority；
- RoutePlan 变化通过轻量快照发布，不因每次学习重建 TUN 或完整 Reload；
- TCP 失败回退只发生在业务数据发送前，避免发送后换路重放；
- 把 VPN 资源、候选探测和真实连接分层呈现，保留可解释诊断证据。

这说明产品方向和核心实现成立，不说明当前版本已经全面测试或适合关键生产网络。

## 2. 发布状态

| 维度 | 当前状态 | 结论 |
| --- | --- | --- |
| 产品主流程 | 已实现 | 导入、策略、连接、观察、诊断和恢复均有生产入口 |
| Android 数据面 | 已实现，证据有限 | Mihomo + `VpnService` 是唯一生产路径；每个新 APK 仍需同工件 L4a/L4b |
| 主机质量门 | 已建立 | Go、race、coverage、fuzz、Flutter、Android JVM、contract、lint 等可执行；不等于真机可用 |
| 真机覆盖 | 部分 | 当前候选尚未完成完整同工件矩阵，也不能代表其他设备 |
| 兼容性矩阵 | 不全面 | API/OEM/蜂窝/Doze/重启/升级/IPv6/Private DNS/QUIC 仍有大量空白 |
| 长期稳定性 | 不全面 | 缺少正式候选上的长期资源、电量、热状态和异常恢复矩阵 |
| Release | 阻塞 | 正式签名、升级、可重复构建和发布制品流程未闭合 |
| 合规 | 部分完成，发布仍阻塞 | GPL-3.0-only、已知 notices、SOURCE 和 Preview 隐私说明已建立；版权归属、完整 SBOM、正式隐私政策和商店声明未闭合 |
| Git provenance | 不可用 | 当前 `.git` metadata 不构成可用仓库；不能报告可信 branch/commit/diff |

## 3. 能力审计

### 已形成产品主链

- Profile：系统文件选择、纯预览、命名、重复内容复用、保存、切换、重命名和删除。
- 策略：版本化内置策略、自定义策略、固定/候选路径约束、统一 CanonicalPolicySpec。
- 路由：NetworkContext、PathHealth、RoutePlanSnapshot、Mihomo post-match 选择和有界 TCP fallback。
- Android：VPN 权限、前台服务、外部 TUN、底层网络绑定、Quick Settings 和持久恢复。
- 诊断：资源状态、路径探测、连接观察、问题筛选、规则建议、导出和数据清理。
- 安全边界：敏感输出保护、危险 owner 规则失败关闭、私有 YAML 外置、生产 APK 私有 fixture 禁入。

### 部分实现或证据不足

- 复杂真实 YAML、provider、DNS 与规则组合的覆盖仍有限。
- 大范围、定时、低打扰的路径健康检查尚未形成成熟产品能力。
- 学习和运行记录是本地有界数据，不是跨设备或长期分析系统。
- 订阅保存、定时更新、更新预览和失败回滚尚未实现。
- 桌面端尚未交付；当前只把 Go Core 保持为未来可复用边界。

## 4. 仓库内容边界

- `docs/` 只包含当前产品、架构、验证、路线图和发布文档；
- Android 生产编译器只有 Mihomo；
- `NETPILOT_PRIVATE_YAML` 显式提供忽略目录中的真机输入；
- `.gitignore` 覆盖本地证据、诊断、测试二进制、Flutter/Gradle 产物和签名材料；
- CI 执行仓库卫生门禁。

## 5. 发布前必须关闭

1. 为一个冻结 Release 候选建立 source/AAR/App/Test/fixture/设备完整身份。
2. 在至少一组正式支持矩阵上完成同工件 L4a 数据面与 L4b 用户旅程。
3. 完成升级、进程死亡、网络切换、Doze、重启、长期资源和性能验证。
4. 建立正式签名、密钥治理、可重复构建、制品保留和回滚流程。
5. 完成版权归属复核、完整第三方许可证/SBOM、正式隐私政策和商店声明。
6. 明确 Preview 升级到 Beta/Stable 的版本和兼容承诺。

证据层级见[验证契约](verification-contract.md)，功能明细见[产品能力](product-capabilities.md)。
