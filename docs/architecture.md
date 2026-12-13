# NetPilot 系统架构与选路机制

> 当前阶段：**Preview（预览版）**。本文说明 NetPilot 当前的代码架构、跨层通信协议与智能选路工作原理。

## 1. 设计目标

NetPilot 的核心价值来自一个**独立、纯本地且可解释的选路控制层**：在完全保留用户导入 Clash / Mihomo 配置静态语义的基础上，仅在用户明确授权的范围内，结合当前网络上下文与近期真实连接表现，为后续新连接动态生成 `RoutePlan`。

整体架构遵循以下原则：

- **单一行为模型**：日常简洁界面与高级参数面板共用同一套 Go Core 策略与状态机，UI 层不自行实现第二套选路算法；
- **原配置默认权威**：学习结果绝不反向篡改用户的源 YAML；`REJECT` 规则、内网访问边界和手动锁定出口始终作为最高优先级硬约束；
- **无感路径热更新**：路径健康度与候选排序变化通过轻量不可变快照下发，不触发重建 TUN 网卡或完整 Reload Mihomo；
- **失败安全收敛（Fail-Closed）**：权限归属不明、恢复状态歧义或固定路径缺失时安全拒绝，不偷偷退回全局候选池。

---

## 2. 四层职责划分

```text
Flutter UI
  用户意图 / 编辑草稿 / 实时线路图 / 状态呈现
        │
        │  强类型 control.v1 Protobuf 二进制协议
        ▼
Go Core
  Profile 导入校验 / 策略与授权 / RuleOverlay / PathHealth / RoutePlanSnapshot / SQLite 持久化
        │
        │  编译产物 + 状态版本 (StateVersion) + 选路快照
        ▼
Android Host / Desktop Daemon
  Android: VpnService · 外部 TUN 持有 · 底层网络与系统 DNS 同步 · 进程恢复与快捷磁贴
  Ubuntu / Windows: 本地安全 IPC · HTTP/SOCKS5 · 系统代理 · 托盘与可选 Polkit/Wintun TUN
        │
        │  平台流量入口 + RoutePlanSnapshot 安装
        ▼
Embedded Mihomo (third_party/mihomo)
  原规则匹配 · 受控路径拨号与握手竞速 · 流量转发 · 连接级观测上报
```

### Flutter UI（`ui/flutter/lib/`）

负责页面导航（**连接 / 访问 / 配置** 三大主入口）、交互式线路图渲染、规则编辑草稿及异步操作协调。Flutter 只读取并展示 Core 与 Host 的权威快照，不在前端复制策略参数或缓存第二份 VPN 会话状态。即使配置读取尚未完成，连接控制栏仍可直接根据 Host 状态执行取消、断开或恢复。

### Go Core（`internal/`）

负责配置解析与有界校验、版本化内置策略、自定义策略、规则覆盖（`RuleOverlay`）、增强授权审阅、路径健康（`PathHealth`）、`RoutePlanSnapshot` 生成以及确定性 Mihomo 配置编译。所有写入通过单一持久化 `mutation journal` 与 `StateVersion{lineage, generation}` 保证并发一致性。

### Android Host（`ui/flutter/android/`）与桌面守护进程（`cmd/netpilot-desktopd/`）

- **Android Host**：管理 `VpnService` 权限与外部 TUN 文件描述符（Mihomo 仅借用 fd 副本）、前台通知、Quick Settings 磁贴、底层物理网络与系统 DNS 同步，以及跨进程死亡或外部 VPN 抢占（`onRevoke()`）后的持久化恢复。并通过 `reserved_host_control_v1` 为 `STOP_TUNNEL` 与状态查询保留独立有界通道，避免普通请求阻塞断开操作。
- **Desktop Host（Desktop Preview）**：Ubuntu `amd64` 与 Windows `x64` 原生窗口启动 `netpilot-desktopd`，由 `internal/desktophost/` 统一协调本地认证 IPC（Linux Unix Domain Socket 对端校验 / Windows 认证回环 TCP）、HTTP/SOCKS5 代理、系统代理及可选 TUN（Ubuntu Polkit 按用户授权 `netpilot-tun-launch` + `systemd-resolved` DNS 状态；Windows `Program Files` 提权 Wintun）。

### 嵌入式 Mihomo 数据面（`third_party/mihomo/`）

作为唯一生产数据面引擎，负责规则匹配、代理协议连接与数据包转发。NetPilot 基于锁定版本 `v1.19.28` 维护最小化补丁（详见 `third_party/mihomo/NETPILOT_PATCH.md`），提供 `RoutePlanSnapshot` 热替换接口、发包前有界回退/竞速与连接级双向观测采集，不重复造代理协议轮子。

---

## 3. 核心控制流

### 配置导入、备份与订阅更新

```text
文件选择 / 订阅下载 / 备份恢复
  -> Host 私有暂存与有界读取
  -> Core 纯只读预览（不写库、不推进 StateVersion）
  -> 用户核对差异并确认
  -> Core mutation journal 原子提交（单配置最多保留 5 个历史版本，全库 32 MiB 上限）
  -> 编译生成目标 Mihomo 运行产物
```

- **配置修订隔离**：`configuration_revision` 绑定 YAML 正文、策略、覆盖规则、分应用范围与订阅元数据，排除高频运行遥测，因此后台流量统计刷新不会打断用户正在编辑的规则草稿。
- **物理网络订阅拉取**：Android 订阅下载绑定非 VPN 物理网络，校验原始域名 SNI 与系统信任的 HTTPS 证书（最多 3 次重定向、20 秒超时、1 MiB 上限）。公网 HTTPS 订阅可按来源开启周期检查，可信局域网 HTTPS 来源仅在直连 Wi-Fi / 以太网下手动检查；下载结果仅作为预览附件，必须经用户确认后才应用，并自动保留等价的日常选路授权与覆盖规则。

### 一条连接如何完成智能选路？

```text
规则匹配（显式覆盖规则优先 -> 原 YAML 规则）
  -> 核对硬约束与绑定当前配置的明确授权 (RuleConstraint / CandidateScope)
  -> 结合当前网络 PathHealth 进行规范化排序 (Rank)
  -> 生成带有效期的不可变 RoutePlanSnapshot
  -> 新连接拨号器按主备候选执行有界建连与观测回传
```

| 阶段 | 执行机制 |
| --- | --- |
| **1. 匹配与权限边界** | 先执行 YAML `REJECT`、内网边界与手动锁定出口；单目标临时（5/15/30 分钟）或长期修复优先；普通流量仅在命中已明确授权的规则、策略组或目标时才进入智能选路，跨组切换与 `代理 ↔ 直连` 分别校验独立许可。 |
| **2. 策略组默认节点** | 手选组内节点、「选最快」或「恢复默认」仅更新该策略组的默认出口（通过 `profile.store-selected: false` 由 Core 统一持久化），重连后保留，并在核验通过后保留原有智能选路授权。 |
| **3. 无偏见实测评分** | 不内置任何厂商、地区或域名评分表。针对同一目标在**当前网络**下分别评估获准线路的首包响应、TLS 握手后等待时间与持续下载吞吐；单一代理转直连备选在原线完成正常小流量采样后，允许后续新连接对备选做受控采样。 |
| **4. TCP / TLS 发包前竞速与回退** | 单次连接最多尝试 3 条合格路径，总换线预算上限 6 秒。符合条件的冷启动 TLS 连接可在两条路径上发起 `ClientHello` 握手竞速，最先返回有效握手响应的路径胜出并关闭其余候选；**一旦发送任何业务字节，绝不换路重放**。 |
| **5. UDP 与 QUIC 边界** | 普通 UDP 建立单一关联（创建 `PacketConn` 前最多尝试 3 个获准候选）。仅对符合条件且未收到响应的 QUIC `Initial` 支持顺序换线重试（最多暂存 4 个数据包 / 8 KiB，先关旧 socket 再试，遇 `0-RTT` 即停用）。 |
| **6. 样本学习与自动过期** | 将拨号失败、握手耗时与完整下载吞吐（剔除空闲保活时间）归档至 `目标 × 协议 × 网络 × 出口`。失败冷却按真实失败时刻计算，刷新页面不会延长冷却；换网、配置变更或证据到期后自动失效并重新观察。 |

---

## 4. 状态所有权与数据安全边界

| 状态领域 | 唯一写入者 | 主要读取方 |
| --- | --- | --- |
| Profile、策略参数、覆盖规则、增强授权 | Go Core（SQLite `mutation journal`） | Flutter UI、配置编译器 |
| `PathHealth`、`RoutePlanSnapshot`、临时/持久修复集合 | Go Core | Flutter UI、Host、Mihomo 选路器 |
| 页面路由、未提交表单与本地规则草稿 | Flutter UI / `HostRuleDraftStore` | Flutter 组件与协调器 |
| VPN 权限、TUN 句柄、通知、快捷磁贴与平台恢复状态 | Android Host / Desktop Daemon | Flutter UI、系统诊断、Mihomo 适配层 |
| 实时连接执行与套接字观测指标 | Mihomo / Host 桥接层 | Core 遥测聚合、线路图与诊断页 |

安全与资源约束：

- **输入与规则容量上限**：YAML 解析设有严格体积、嵌套深度与节点数上限；主规则与子规则合计支持最多 **8,192** 条用户规则，原生规则目录上限 **9,216** 项（含最多 1,024 条编译生成条目）。
- **连接归属核验**：Android 10+ 支持在 YAML 中使用 `UID` 与 `PROCESS-NAME` 规则分流，系统无法唯一确认连接归属包名时会安全拒绝依赖该归属的连接。
- **凭据与控制器保护**：编译后的配置可能包含节点密钥，CLI 默认强制输出到私有权限文件；内部控制器仅绑定本机回环地址，外部明文 HTTP 默认由网络安全配置拦截；私有真机测试 YAML 仅能从仓库外通过 `NETPILOT_PRIVATE_YAML` 传入测试包，绝不进入生产 APK。

---

## 5. 代码模块速览

```text
cmd/netpilot/                 开发与配置编译 CLI
cmd/netpilot-desktopd/        Linux / Windows 桌面守护进程入口
internal/desktophost/         桌面端本地 IPC、HTTP/SOCKS5 代理、TUN 与系统代理集成
internal/appservice/          Go Core 业务用例、事务编排与 SQLite 持久化
internal/importer/clash/      有界 Clash / Mihomo YAML 导入与静态校验
internal/compiler/mihomo/     确定性 Mihomo 运行配置编译器
internal/policycatalog/       版本化内置选路策略模板
internal/routing/             RuleConstraint、候选裁剪、Rank 评分与 RoutePlanSnapshot
internal/rulerepair/          单目标临时与持久访问修复规则模型
internal/targetverify/        独立目标连通性、SNI / TLS 证书与固定 IP 检查引擎
internal/controlv1/           control.v1 Protobuf 二进制协议分发与校验层
mobile/netpilot/              Go Mobile Core 控制面入口 (ExecuteCoreControlV1)
mobile/mihomo/                窄边界 Mihomo 运行时与外部 TUN 适配层
third_party/mihomo/           锁定版本的嵌入式 Mihomo 源码与 NetPilot 补丁
contracts/netpilot/v1/        Protobuf 协议定义、指纹与跨语言标准测试夹具
ui/flutter/lib/               跨平台 Flutter 界面（连接线路图、访问排障、配置工作区）
ui/flutter/android/           Android VpnService Host、持久恢复与通知/磁贴集成
ui/flutter/linux/             Ubuntu GTK 原生窗口与按用户授权 TUN 启动器
ui/flutter/windows/           Windows Win32 原生窗口、系统托盘与提权启动支持
scripts/                      构建打包、跨语言绑定检查、架构边界与仓库卫生脚本
```
