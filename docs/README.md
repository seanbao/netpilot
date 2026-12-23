# NetPilot 文档导航

[中文首页](../README.md) · [English](../README_EN.md) · [公开发布版本](https://github.com/seanbao/netpilot/releases/latest)

NetPilot 处于 **Preview** 阶段。文档跟随当前源码更新。核对某个公开安装包时，从对应发布页进入同一标签的文档和源码。

## 使用与排查

| 你想做什么 | 从这里开始 |
| --- | --- |
| 第一次导入订阅、连接 VPN | [快速上手](../README.md#快速上手) |
| 让 `MATCH` 流量在直连和代理之间择优 | [授权示例](../README.md#只给-match-开启智能选路) · [同时命中多项授权](smart-routing.md#授权如何生效) |
| 弄清为什么选线为 0、为什么有代理流量 | [看懂选线计数](../README.md#为什么选线是-0) · [排查具体连接](smart-routing.md#常见问题) |
| 区分握手竞速、后台比较和手动检查 | [后台比较的行为与限制](smart-routing.md#后台比较线路会多发什么) · [网络活动与隐私](../PRIVACY.md) |
| 比较 Android、Ubuntu 和 Windows 的能力 | [功能清单与平台差异](product-capabilities.md) |
| 分享诊断信息 | [反馈前检查](product-capabilities.md#反馈前检查) |

## 原理与开发

| 主题 | 阅读路径 |
| --- | --- |
| 从规则到实际出口 | [选路决策指南](smart-routing.md) → [运行时架构、时间预算和诊断计数](architecture.md) |
| 构建、验证、分发 | [构建与对应源码](../SOURCE.md) · [许可证](../LICENSE) · [第三方声明](../THIRD_PARTY_NOTICES.md) |
| 客户端与通信协议 | [Flutter 开发](../ui/flutter/README.md) · [桥接协议](../contracts/netpilot/v1/README.md) · [配置数据结构](schemas/profile.schema.json) |
| 内嵌网络引擎 | [Mihomo 补丁与测试说明](../third_party/mihomo/NETPILOT_PATCH.md) |
