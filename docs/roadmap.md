# NetPilot Roadmap

> 当前阶段：**Preview / 预览发布**。路线图只表达后续优先级。

## 1. 当前产品目标

把已经形成的 Android 产品主链收敛成可重复验证、可升级、可分发的成熟软件。短期不扩张到第二
数据面引擎、节点服务、云账号或桌面产品。

## 2. 当前技术基线

- Android 生产路径统一为 Mihomo；
- 普通/高级 UI 共享 Core policy、Profile 和 Tunnel Authority；
- CanonicalPolicySpec、RuleConstraint、PathHealth 和 RoutePlanSnapshot 形成统一选路模型；
- 路径学习退出 YAML/DecisionCache 可执行规则栈；
- TCP 有界 fallback 进入连接建立阶段；
- 私有 YAML 只能作为忽略目录中的显式真机输入；
- Preview 标识、文档索引和仓库卫生门禁属于交付要求。

该技术基线不等于正式发布完成。

## 3. Preview 收口（当前优先级）

### P0：当前候选证据

- 冻结一个同一 source/AAR/App/Test 的 ARM64 Debug 候选；
- 在参考设备重新完成 L4a 数据面与 L4b 用户旅程；
- 覆盖导入、重复配置、VPN 确认取消/同意、连接、真实流量、诊断导出和最终清理；
- 记录失败样本，不在不同 artifact 之间转移结论。

### P0：升级与数据安全

- 定义 Preview 版本之间的 schema/配置升级承诺；
- 验证保留 Profile 的安装升级、失败回滚和恢复；
- 完成敏感诊断、私有 fixture 和本地备份的清理审计。

### P1：受控设备矩阵

- API 24、参考 API 29、当前主流 API；
- 至少两类 OEM；
- Wi-Fi、蜂窝、切换、断网恢复；
- Doze、后台限制、重启和首次解锁；
- IPv4 基线以及 IPv6/Private DNS/QUIC 明确结论。

### P1：长期质量

- 多轮 Start/Stop/Recover；
- 进程死亡、通知 Stop、Quick Settings、外部 VPN 接管；
- 内存、FD、线程、CPU、电量、热状态和应用无响应；
- 大型/复杂 Profile、provider 和异常网络环境。

## 4. Beta 门槛

- 正式的兼容性支持表；
- 每个发布候选自动生成 source/artifact/SBOM/evidence manifest；
- 可重复构建差异得到解释或关闭；
- 升级、回滚和数据迁移形成稳定合同；
- 隐私政策、诊断说明、第三方 notices 和对应源码流程可交付；
- 反馈、崩溃和严重问题响应流程可执行。

## 5. Stable 门槛

- 版权归属、完整 SBOM 和第三方分发义务全部确认；
- 正式签名、密钥轮换、制品保留和撤回流程；
- 支持矩阵上的 L4/L5、长期稳定性和性能预算通过；
- 版本兼容、升级和数据恢复承诺稳定；
- 没有未披露的高风险发布阻塞项。

## 6. 后续能力候选

只有 Preview/Beta 发布基础稳定后再评估：

- 订阅保存、更新预览和失败回滚；
- 更广的低打扰健康检查；
- 长期趋势与可选跨设备能力；
- macOS、Linux 和 Windows 产品；
- 其他数据面需求。

功能优先级不能绕过[验证契约](verification-contract.md)和[第三方发布门禁](third-party-release-gate.md)。
