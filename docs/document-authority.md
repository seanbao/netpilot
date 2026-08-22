# NetPilot 文档权威规则

> 发布阶段：**Preview / 预览发布**。本文只管理当前文档。

## 权威顺序

发生冲突时按以下顺序判断：

1. 当前生产代码、schema 和对应可执行结果；
2. [当前能力与发布审计](current-capability-audit.md)；
3. [Product PRD](product-v2-prd.md)、[架构](architecture.md)和[当前实现](current-design.md)；
4. [产品能力](product-capabilities.md)、[验证契约](verification-contract.md)和[Roadmap](roadmap.md)；
5. 对应 source 与 artifact 的 CI/evidence 制品。

低优先级材料不能覆盖高优先级事实。

[产品体验与工程质量提升 Goal](product-experience-quality-goal.md)是下一轮执行合同，不属于当前能力
证明。它规定阶段、Gate 和 Definition of Done，但任何计划、复选框或目标设计都不能覆盖上述权威事实。

## 不允许写入当前文档的内容

- 没有绑定 source、artifact、设备和退出码的“最新测试结果”；
- 会快速漂移的测试数量、APK/AAR hash、设备 boot ID 和临时证据路径；
- 开发过程、逐日执行日志和失败重试流水账；
- 私有配置、真实端点、凭据、未脱敏诊断或用户数据；
- 把 Debug、主机测试或单机证据写成正式 Release、全面兼容或生产可用。

## 证据身份

- 主机门禁最高只能证明其定义的 L0–L2 范围。
- APK SHA-256 不同就是不同 artifact，即使源码相同也不能转移设备结论。
- 真机结果必须绑定 source、AAR、App APK、Test APK、fixture、serial 和 boot ID。
- 一台 Xiaomi/API 29 的结果不能代表其他 API、OEM、蜂窝、Doze、IPv6 或正式签名矩阵。
- Git metadata 不可用时使用内容寻址 snapshot，并明确报告 provenance 缺失。

## 文档生命周期

当前文档直接修改，不追加过程章节。运行结果进入 CI/evidence 制品；失效内容直接删除并同步修复
引用。

完整入口见[文档索引](README.md)。
