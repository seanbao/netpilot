# NetPilot 文档导航

[中文 README](../README.md) | [English README](../README_EN.md)

> 当前阶段：**Preview（预览版）**。本目录保留项目的核心架构设计、功能清单与配置数据结构参考。

## 核心文档

| 文档 | 说明 |
| --- | --- |
| [中文主文档](../README.md) / [English README](../README_EN.md) | 项目定位、核心优势、快速上手、架构概览与构建命令 |
| [系统架构与选路机制](architecture.md) | 四层职责划分、`control.v1` 二进制协议、单条连接的完整选路生命周期与数据安全边界 |
| [功能与特性清单](product-capabilities.md) | 配置管理、订阅、智能选路、覆盖规则、Android VPN、桌面端与诊断能力一览 |
| [Flutter 客户端说明](../ui/flutter/README.md) | 跨平台界面、Android Host / 桌面 Runner 职责边界与前端开发命令 |
| [桥接契约说明](../contracts/netpilot/v1/README.md) | `netpilot/v1` Protobuf 二进制契约、状态版本与跨语言绑定生成规范 |

## 数据结构与协议声明

- [Profile JSON Schema](schemas/profile.schema.json)
- [隐私与本地数据说明](../PRIVACY.md)
- [对应源码与构建说明](../SOURCE.md)
- [GPL-3.0-only 开源许可](../LICENSE) · [第三方开源声明](../THIRD_PARTY_NOTICES.md)
