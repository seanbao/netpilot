# NetPilot 文档索引

[中文 README](../README.md) | [English README](../README_EN.md)

> 发布阶段：**Preview / 预览发布**。当前测试覆盖仍不全面，任何文档中的“已实现”都不等于已经完成
> 正式发布或生产验证。

本文是 `docs/` 的唯一入口，覆盖当前产品合同、工程边界和发布门禁。

本次 GitHub Release 计划只附一个 Android `arm64-v8a` 标准版 APK。Ubuntu 和 Windows
桌面端保留源码与构建说明。发布范围和验证缺口见[当前能力与发布审计](current-capability-audit.md)，
安装包对应的源码获取方式见[对应源码说明](../SOURCE.md)。

## 产品

| 文档 | 回答的问题 |
| --- | --- |
| [中文 README](../README.md) | NetPilot 是什么、优势、场景和预览版边界 |
| [English README](../README_EN.md) | Complete English product and development guide |
| [Product PRD](product-v2-prd.md) | 用户、任务、信息架构、交互原则和产品验收 |
| [产品能力](product-capabilities.md) | 当前可用、部分可用、未实现的能力矩阵 |
| [当前能力与发布审计](current-capability-audit.md) | 当前发布阶段、证据边界和开放门槛 |
| [日常使用能力验收合同](product-daily-use-implementation.md) | 备份、订阅、草稿、应用范围和升级验证 |

## 体验设计

| 文档 | 回答的问题 |
| --- | --- |
| [日常导航与规则工作区](daily-navigation-design.md) | 主入口、来源返回、规则管理与草稿的任务层级 |
| [默认体验与页面布局](experience-layout.md) | 配置默认权威、信息层级、共用视觉和操作边界 |

## 工程

| 文档 | 回答的问题 |
| --- | --- |
| [架构](architecture.md) | Flutter、Core、Android Host、Mihomo 的职责和控制流 |
| [当前实现](current-design.md) | 当前代码目录、主要调用链、状态所有权和限制 |
| [验证契约](verification-contract.md) | L0–L5、完成口径、设备证据和禁止跨级规则 |
| [Roadmap](roadmap.md) | 预览版到可发布版本的优先顺序 |
| [反馈与日志](product-feedback-debugging.md) | 如何提交问题、收集日志和保护敏感信息 |
| [文档权威规则](document-authority.md) | 冲突处理、当前文档维护和证据身份 |

## 数据格式

- [Profile schema](schemas/profile.schema.json)

## 发布与合规

- [GPL-3.0-only 正文](../LICENSE)
- [法律和分发状态](../LEGAL.md)
- [第三方声明](../THIRD_PARTY_NOTICES.md)
- [对应源码说明](../SOURCE.md)
- [Preview 隐私说明](../PRIVACY.md)
- [贡献规则](../CONTRIBUTING.md)
- [第三方发布门禁](third-party-release-gate.md)

## 更新规则

1. 产品定位或优势变化：更新根 README 和 PRD。
2. 用户能力变化：更新产品能力与当前能力审计。
3. owner、调用链或代码目录变化：更新当前实现和架构。
4. 验证层级变化：更新验证契约；单次 hash、测试数量和设备信息只写入对应 evidence。
5. 发布状态变化：同步更新 README、当前能力审计、LEGAL 和第三方门禁。
6. 运行日志和单次验证结果只进入 CI 或 evidence 制品，不进入产品文档。
