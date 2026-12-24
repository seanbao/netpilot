# NetPilot Embedded Mihomo Fork (`third_party/mihomo`)

`third_party/mihomo` 是 NetPilot Android 与桌面端生产数据面的直接源码依赖（由根 `go.mod` 通过 `replace github.com/metacubex/mihomo => ./third_party/mihomo` 本地链接，并非示例或可选开发工具）。本文汇总在锁定上游基线之上维护的所有 NetPilot 最小化数据面扩展边界。

---

## Upstream identity

- **Module**: `github.com/metacubex/mihomo`
- **Version**: `v1.19.28`
- **Commit**: `cbd11db1e13a75d8e680e0fe7742c95be4cba2be`
- **Module sum**: `h1:hRiy/RKZsfXJtj0JnULnMJ1sAvqW9SkUREzjU2JFamU=`
- **License**: `GPL-3.0`（上游许可证全文完整保留于 `third_party/mihomo/LICENSE`）

---

## NetPilot extension boundaries

### 真实出站传输观测

`common/transportstats` 在 Linux 和 Android 读取真实 TCP 出站套接字的 `TCP_INFO`。Hysteria2、TUIC v4/v5 与 AnyTLS 的客户端在实际分配流时绑定共享会话。只有选中的作用域内连接可将分离的数值交给原有回执链。连接级计数按区间结算，同一会话的 TCP 流和 UDP 关联共用一秒采样上限。未知套接字不产生 RTT 分数。更新 quic-go 后需要复核默认 RTT、丢包计数回退和远端停止发送的语义。

`route_scoped_transport.go` 识别相同 QUIC 流的远端零码停止、非零重置以及 AnyTLS 客户端收到的独立空 FIN。完整会话关闭不能代替该帧。原始读写和关闭结果继续返回调用者。只有完整下行结束、没有并发写和 I/O 异常的流可以交给 Core 重新核对短交付。已授权 TLS 比较沿用原有的计时器和并发预算。独立复核通过后，Core 可让稳定代理多保留 10 毫秒的起跑时间。

### RoutePlan data-plane seam

在 Mihomo 完成原生规则匹配之后、正式发出应用层业务字节之前，`constant/metadata.go`、`tunnel/tunnel.go`、`tunnel/route_resolution.go` 与 `tunnel/route_dial.go` 消费由 Go Core 下发的不可变 `RoutePlanSnapshot`：

- **有界建连交接与无损快照续期**：获准选路的 TCP 建连由 `BeginRouteScopedTCPHandoff` 统一标记（覆盖并行握手竞速与顺序回退，进入转发前或失败时立即释放）。后台快照续期可在原有效期内短暂等待在途交接，而撤权、换网及每次拨号前后的权限核验始终即时生效。
- **备用组直接成员展开**：当 `MATCH,DIRECT` 显式授权单个备用策略组时，`route_scoped_execution.go` 核对备用组身份、成员集合与权限后按直接成员生成可执行代理候选（嵌套组沿用自身当前选择，不改动原组默认选中项，也不放大单连接并发或回退次数上限）。
- **冷启动 TLS 握手竞速**：`route_scoped_tls_hello.go` 与 `route_scoped_tls_race.go` 在严格校验完整首个 TLS `ClientHello`（支持经长度与版本核验的 ALPS、`record_size_limit`、`delegated_credential`；遇到 `early_data`、ECH 或不支持扩展时退回单路串行，并优先统计 `early_data`、其次隐私扩展）后允许主备双路竞速，仅胜出连接交付业务流。支持 `DIRECT`、HTTP CONNECT、SOCKS5、Shadowsocks（原生 / `simple-obfs`）、SSR、独立 TCP 流上的 Trojan / VMess / VLESS（含 Vision / REALITY）及独立 QUIC 流上的标准 Hysteria2（TFO、smux、AnyTLS、TUIC 与 Hysteria2 Realm 保持串行）。若双路套接字真实重叠且晚拨号的第二路先收到有效 `ServerHello`、首路尚未回包，回执附带实际启动间隔供 Core 识别失真旧耗时（取消另一路保持中性不记失败）。
- **首批请求协同**。仅在 Core 已签发本次作用域内的双路握手资格时，`route_scoped_tcp_sequence.go` 接受 10 毫秒首轮间隔，常规比较仍保留 50 毫秒下限。备选先完成有效握手并交给客户端后，`route_scoped_tls_race.go` 可提前触发同一批中至多两个已有的等待计时器。此信号不增加并发名额，不携带新授权或路径分数。
- **新子域等待时间对照**。在上述已授权的 10 毫秒首轮中，`route_scoped_tls_comparison.go` 仅接受原 Core 票据的建议。试用组的首次计时器可缩短至 4 毫秒，每个进程每 60 秒最多 8 次。保持原分支、并发上限、截止时间和业务单次交付。工作协程退出后按组累计握手开销与交接结果，未拨号、请求取消和无法比较的情况均不能提供落败线路的时延。
- **选路观测**。受授权约束的 TCP 直连在检查最终目的地址时，分别统计回环和其他受限地址。只记校验次数，不保存地址，不改变拒绝结果和普通原配置路径。`route_selection_counts.go` 对主路和备选的未启动、取消、有效、失败和其他结果分别计数，同时记录额外握手写入次数和字节数。`route_observation_source.go` 与 `route_selection_diagnostic.go` 保留 `interaction_history_preferred` 决策依据。实际出口仍以本次承载连接为准。
- **VLESS 错误链保留**：`adapter/outbound/vless.go` 通过 Go 错误包装完整保留底层拨号与流建立的取消、超时及网络错误类型，确保已取消的竞速副本不会被误计为节点失败。
- **QUIC 进展信号**。已收到首包且没有回退的授权会话，在一次短首部数据报完成发送后，若同一对端又发来完整的短首部数据报，则设置单向布尔标记。只向学习层提供这一标记的只读视图，不持有会话或报文。该判断不改变已有数据报的转发、回退和记账。
- **受限 QUIC `Initial` 顺序回退**：`route_scoped_packet_fallback.go` 仅针对确认以 `ClientHello` 起始且不含 `0-RTT` 的 QUIC v1/v2 `Initial` 握手提供顺序回退（最多暂存 **4 个** `Initial` 数据报、合计 **8 KiB**，先关闭旧套接字再通过替补路径重发；选路阶段仅传递已验证类型而不缓存报文）。
- **同一 Fake-IP 下的不同解析结果**。仅在原入口尚无固定 IP、原生映射持续有效、尚未收到答复时，允许备用线路按原域名和端口分别解析。发包和收包都按真实对端核验，应用保留同一个映射。覆盖两个回退方向、映射撤回、非公网目标、错误来源和真实 HTTP/3 请求。

### 单独授权的后台比较

`tunnel/route_scoped_background.go` 只接受原始已关闭流、同一规则匹配的原生候选和移动端的一次性授权。原流的完整 ClientHello 只提供明文 SNI 与 DNS 名称一致的标志。对于 Fake-IP，`dns/background_verification.go` 在原映射有效期间允许一次直连 DoH 查询，不写入常规 DNS 缓存。两路固定到同一已核验公网 IP，分别通过受限适配器和系统证书校验完成 TLS 握手。不导出套接字，不传入应用内容，不复用竞速报文，不产生普通流量回执。架构测试单独约束这个握手客户端、收发上限、调用位置和唯一写入口。

### AnyTLS 会话回收

`transport/anytls/session` 以原子操作发布流的首次关闭原因。对端关闭与本机读写并发时，只回收一次。发送新流请求前先登记回调，发送关闭帧后才把会话放回空闲池。客户端停止后丢弃迟到的连接。以上变动不改变协议格式或握手竞速权限。

### Provider lifecycle and atomic apply

`adapter/provider/`、`component/resource/`、`hub/executor/`、`hub/hub.go` 与 `hub/route/configs.go` 确保运行状态原子切换与资源安全生命周期：

- 在发布新引擎/控制器状态前完成全部 Provider 初始化，并在旧实例退役时等待后台拉取与健康检查协程干净退出；策略组与 `URLTest` 缓存命中支持并发读取。
- GeoData、MMDB 与规则集更新统一先写入候选临时文件并完成完整性校验后再原子替换，失败时完整保留线上已生效资源。
- 原生规则与策略组检查器向上层暴露精确匹配序号、成员集合与语义摘要，支撑单目标固定、临时换线与持久修复；用户主/子规则合计上限 **8,192 条**，原生目录上限 **9,216 项**（含最多 **1,024 项**编译生成条目）。
- **Selector 默认项与选路授权解耦**：手动切换 `select` 组默认成员仅更新新连接的基线出口并使旧执行句柄失效；当应用内切换前后的原生代次可连续核验时，Core 可在同一会话内平滑复核既有选路授权。受限局域网混合监听器（LAN mixed listener）仅在用户显式开启共享并通过网卡接口与来源校验时放行连接。

### DNS 与启动资源的 HTTPS 握手

`component/proxydialer/https_recovery.go` 只对明确配置自动 `fallback` 组的 HTTPS 解析和候选配置的远程资源下载生效。允许选择组当前指向该备用组。HTTP 请求交给连接前，首路建连或 TLS 握手超时，可在原有截止时间内重试一次。备用组重新核验成员、顺序和手动固定状态。优先使用健康检查通过的成员。如果整组都没通过检查，沿用原顺序的首个节点，实际握手超时后允许试用第二个节点。只有一个成员通过时沿用该成员。两次都限定为普通代理节点。保持原有信任配置和服务器名称，下层网络变化、证书错误或父请求取消时停止重试。普通应用请求、明文 DNS、HTTP/3 解析和手动指定的单节点不走这条逻辑。

多个连接可以等待同一次 DNS 解析。只有缓存未命中的首个等待者会提供一个时间提示，供明确指定自动备用组的 DoH 使用。全组健康检查失败且等待时间在 1.5 到 4.5 秒之间时，首个节点最多使用剩余等待时间的三分之一，给备用握手和后续建连留出时间。共享解析本身保留独立时限，一个等待者退出不会取消其他人的查询。后台刷新和启动资源不使用这个提示。

### Android DNS publication

`config/config.go`、`dns/patch_android.go`、`dns/system_resolver_store.go`、`dns/transport_cache.go` 与 Fake-IP 地址池针对移动与多网络切换做了确定性加固：

- **中性 DNS 过滤默认值**：`config/config.go` 默认不预置地区过滤或 Fake-IP 例外名单；配置 `dns.fallback` 时仅在显式开启 GeoIP 或指定非空 `geoip-code` 时启用地区过滤。
- **不可变系统 DNS 快照与物理换网隔离**：使用带锁不可变快照同步 Android 系统 DNS。Android 物理网络撤销时先阻断新套接字绑定旧网络，再按代次隔离旧回调、NAT 映射与连接清理（单纯设备唤醒不推进网络代次）。`dns/transport_cache.go` 让同上游 DoH / DoQ 共享建连，旧代次迟到失败不会误删新连接；`adapter/outbound/hysteria2.go` 与 `TrustTunnel` 连接池在换网时按代次独立重建与回收；内嵌 `sing-tun` TCP 映射严格绑定套接字真实生命周期（详见 [`third_party/sing-tun/NETPILOT_PATCH.md`](third_party/sing-tun/NETPILOT_PATCH.md)）。
- **并发安全的持久化 Fake-IP 池**：根域名与非 `IN` 类查询直接交回常规 DNS；持久化 Fake-IP 在单次 `bbolt` 事务内原子写入双向映射与游标（分开命名空间防止单标签主机名碰撞）；新 UDP 关联在匹配规则前临时持有同代映射引用，在用地址支持并发共享引用（跨代上限 **1,024**），未采纳或发包前终止立即释放；Fake-IP 映射按原始目标固定，不被后续流量嗅探域名篡改。
- **固定 IP 目标验证支持**：`constant/metadata.go` 的 `WithFixedDialAddress` 允许手动「检查访问」将实际拨号地址替换为经校验的公网 IP，同时在私有字段保留原域名以维持负载均衡哈希一致性与 TLS SNI 身份校验，不产生额外选路权限或学习样本。

### Runtime observation

数据面在不拷贝载荷内容、不在转发热路径加锁或起定时器的前提下，向 Core 提供有界、可核验的双向观测事实：

- **50 ms 同步预算与 256 原子槽位回收**：Scoped 同步选路与应用共享 **50 ms** 硬上限（每次来源锁等待上限 **25 ms**），内部调用仅继承剩余期限绝不续期。未采纳凭据按对象身份原子释放；槽位满额时，已完成交接仅待补登记的 TCP 连接可安全让出选路名额，而仍在拨号、竞速或 QUIC 回退中的连接始终保留名额；在启动出口前明确放弃的票据可归还当次 QUIC 比较额度。
- **无锁分阶段字节窗口与短时快下载标记**：`tunnel/statistic/manager.go` 为移动端观察者短暂保留已关闭连接终态（容量满时每 **4 ms** 合并高频小读写，关闭回执同时受单调时钟与墙钟截止时间约束）；`tunnel/statistic/transfer.go` 基于原子计数器在快照读取时采样每连接最多 **8 个**收发时间窗口；`tunnel/route_scoped_tcp_outcome.go` 在两次读取间新增下行 `≥ 4 MiB`（间隔 `≥ 250 ms`）且对端正常结束时发出短时内存偏好提示，与正式 `ClosedBulkProgress`（要求间隔 `≥ 1 s`）严格分离。
- **单向等待、握手后阻塞、空闲识别与 Hysteria2 拒绝核验**：
  - *Quiet TCP*：记录启动 `500 ms` 内完成非重叠写入（`≤ 4,096 B`）后首读阻塞至本地关闭前的等待时长；QUIC 承载流若已收到对端干净 `EOF` 及同流 `STOP_SENDING(0)`，可保留等待观察。
  - *握手被拒绝*。普通转发与竞速共用首条明文致命告警的识别逻辑。普通转发只对完整校验过的单条 `ClientHello` 检查首个响应。跨读取只记匹配进度，未完成或已确认的告警不能用作响应速度或可用性样本。继续原样转发，并保留关闭记录。
  - *握手后的等待*。单流 TLS 写端半关闭时，若继续发送后的读取已阻塞 4 至 15 秒，可提交一次带撤销信号的进度记录。即使此前一秒内刚写入 TLS 关闭通知，也只允许这次半关闭事件独立通过采样限频。它与普通进度共用窗口序号，完整关闭优先。该记录不会新增健康或速度样本。方向授权和并发许可由核心复核。后续字节或 I/O 错误使观察失效，无需轮询，也不会提前断开连接。
  - *早期交付完成*。按直连票据记录前 `250 ms` 真实读取完成时的收发总量，用于区分早已传完的空闲连接和正文滞后。小于 `8 KiB` 的下行还要核对同一连接首次读取后新增的收发字节。写端半关闭后的收尾最多占先前接收量的 1%，并须在 `500 ms` 内完成。只用于取消不必要的试用。
  - *Hysteria2 远端拒绝识别*：在获准流首次读取时校验协议上限内的完整 CONNECT 拒绝帧与底层错误（不解析或留存远端文本），区分正常读完与经核验的代理拒绝。
- **普通 UDP 双向核验与异步有界诊断**：`tunnel/route_packet_observation.go` 在 DNAT 前核对完整发送与同源实际 IP/端口回包，每个关联至多产出一份双向数据层证据。`tunnel/route_attempt_observation.go`、`route_selection_diagnostic.go` 与 `route_scoped_packet.go` 仅绑定实际胜出尝试 ID 或在有界队列（60 秒 / 128 行 / 64 KiB 或容量 16 懒启动日志协程）内记录固定阶段码，队列满即丢弃，绝不阻塞转发。
- **传输路径新鲜度与拨号链核验**：`constant/transfer_trial.go`、`constant/transfer_path.go` 与 `tunnel/route_transfer_trial.go` 在拨号前核对真实的策略组到节点链路；若自动组底层已切换成员，原生层可撤销过期比较并在发包前刷新一次选择（既有连接不迁移、不计为网络失败）。

### Sensitive URL handling

`component/http/http.go`、`log/log.go` 与 `log/redact.go` 在任何网络或 Provider 错误进入 GoLog、Android 回执或导出诊断前，自动剥离 URL 中的 `userinfo`、`query` 与 `fragment`（防止订阅 Token 与凭据泄露），同时完整保留 `url.Error` 的结构化错误类型分类。

---

## Repository boundary & upgrade checklist

- **仓库裁剪边界**：仅保留 Go module 源码、协议实现、运行时资源、回归测试（相邻 `*_test.go` 是各补丁的强制回归合同，严禁当作上游附带测试删除）、上游 `README.md`（已移除未随仓分发的 `Meta.png` 引用）及许可证文件。上游自身的 `.github`、Docker/Nix 构建文件、独立 CLI Makefile 与配置示例不纳入本仓库。
- **升级核验清单**：升级上游 Mihomo 基线时，必须同步更新 `Version / Commit / Module sum`，逐项回归验证上述全部扩展接缝，通过完整离线主机门禁（`make verify-local`）与真机验收套件，并同步核对 `THIRD_PARTY_NOTICES.md` 与对应源码打包清单。
