# NetPilot embedded Mihomo fork

`third_party/mihomo` 是 Android 生产数据面的源码依赖，不是示例、构建产物或可选开发工具。
根模块通过 `replace github.com/metacubex/mihomo => ./third_party/mihomo` 使用它，Go Mobile AAR
直接编译 `mobile/mihomo` 与该模块。桌面守护进程也链接此 fork。

## Upstream identity

- Module: `github.com/metacubex/mihomo`
- Version: `v1.19.28`
- Commit: `cbd11db1e13a75d8e680e0fe7742c95be4cba2be`
- Module sum: `h1:hRiy/RKZsfXJtj0JnULnMJ1sAvqW9SkUREzjU2JFamU=`
- License: GPL-3.0; full upstream text is retained in `LICENSE`

## NetPilot extension boundaries

### RoutePlan data-plane seam

`constant/metadata.go`、`tunnel/tunnel.go`、`tunnel/route_resolution.go` 和
`tunnel/route_dial.go` 在 Mihomo 完成真实规则匹配后、发送业务数据前消费 NetPilot
RoutePlanSnapshot。TCP 只在发送业务数据前尝试有限的获准候选。普通 UDP 沿用一个关联。

截至 2026-12-07，`route_scoped_tls_hello.go` 和 `route_scoped_tls_race.go` 可在严格校验首个 TLS ClientHello 后，在业务数据前进行有界竞速，只向胜出路径交付后续数据。`route_scoped_packet_fallback.go` 针对获准的 QUIC Initial 顺序重试，最多暂存 4 个 Initial 数据报、合计 8 KiB。遇到 0-RTT（包括与 Initial 合并发送的报文）立即停用重试。重试前先关闭旧套接字，再通过替代路径发送暂存的 Initial。

TCP 竞速支持 DIRECT、HTTP CONNECT、SOCKS5、Shadowsocks（原生或 simple-obfs）、ShadowsocksR，以及独立 TCP 流上的 Trojan、VMess 和 VLESS（含 Vision/REALITY）。标准 Hysteria2 使用独立 QUIC 流。竞速取消只中断该流的 I/O，等读写退出并关闭流后才交付胜出的 ServerHello。真实的建连或握手等待超时按目标和候选记账，取消尚在等待的副本保持中性。

TFO、自定义拨号链、WebSocket early data、未验证的封装及 smux 使用串行路径。当前 AnyTLS 的控制帧写入使用共享会话期限，TUIC 的错误清理可能关闭共享 QUIC 会话，Hysteria2 Realm 另有会合拨号流程。ClientHello 可携带经过长度与版本校验的 ALPS、record_size_limit 和 delegated_credential。ECH 隐藏内部 ClientHello，携带 ECH 或 early_data 的连接保持串行。

### Provider lifecycle and atomic apply

`adapter/provider/`、`component/resource/`、`hub/executor/`、`hub/hub.go` 和
`hub/route/configs.go` 在发布新 engine/controller 状态前完成 provider 初始化，并在退休时等待
fetch 与 health-check producer 结束。

截至 2026-12-07，provider 和资源更新先写入候选文件，在发布前校验地理数据、MMDB 和编译规则提供者，失败时保留已发布资源。原生规则与组检查提供实际匹配位置、成员及作用范围，供固定路径、临时选路和持久修复使用。主规则与子规则合计最多 **8,192 条用户规则**。原生目录最多 **9,216 项**，含最多 **1,024 项编译生成条目**。

### DNS filter defaults

`config/config.go` 默认不按地区筛选备用 DNS 答案，也不预置 Fake-IP 例外域名。配置了 `dns.fallback` 时，只有明确启用 GeoIP 或填写非空 `geoip-code` 才按地区过滤。单独启用 GeoIP 时沿用上游的 `CN`，显式关闭 GeoIP 时忽略地区代码。配置中的域名、CIDR、GeoSite 和 Fake-IP 过滤规则仍按原逻辑生效。

### Android DNS publication

`dns/patch_android.go` 与 `dns/system_resolver_store.go` 使用带锁不可变快照同步 Android system DNS，
避免网络回调与解析线程并发访问可变切片。

截至 2026-12-07，Android 在 UDP 入口保存连接归属，并以网络或会话代次隔离旧回调和 NAT 关联。网络变化时分离旧 DNS 传输，发布新 resolver 状态并记录 DNS 观察与恢复。fake-IP 映射按实际目标固定，嗅探得到的域名不能替换原始 NAT 身份。`WithAllowIPv6Literal` 允许调用方显式启用 IPv6 字面地址拨号。桌面 DNS 报告记录系统提供的解析信息。

### Runtime observation

`tunnel/statistic/manager.go` 为 Go Mobile 观察者短暂保留已关闭连接，并在 runtime 结束时清空；普通
Mihomo controller 仍只展示活动连接。

`tunnel/statistic/transfer.go` 从已有原子计数器生成每连接最多8个收发字节时间窗口，
普通快照读取不消费记录，关闭时冻结终态，时钟或计数器异常时停用该连接的传输采样。
采样仅发生在快照读取，数据复制路径不增加计时器、锁或额外读写。窗口描述加密流/报文字节进展，
不代表下载有效内容、应用完成、路径优劣或QUIC成功；这些判断由后续Core证据与对照承担。

`tunnel/route_attempt_observation.go` 仅在 TCP 胜出或已观测的 UDP 关联创建后，把该次尝试 ID
和开始拨号时的 owner 绑定到选中连接元数据。重试、竞速失败者、取消、缺失观测身份及普通
未观测 UDP 不产生此绑定；连接快照携带绑定与字节窗口供上层关联。该关联不是选路权限，
Core 仍须独立接纳对应的终态事件并校验目标、实际出口、网络范围与配置来源。

`tunnel/route_selection_diagnostic.go` 使用默认关闭的有界观察者记录已执行的试探准备、拨号门禁和
握手前后检查结果。事件只保留固定阶段码及原检查的结果，不重新调用权限检查、预留额度或时钟，
不改变检查顺序、连接预算、出口和释放行为。未采样的时钟保留为未知；mobile 的采集器只为精确
事件、原生来源、owner、规则及 TCP 端口匹配的记录保留这类事实，仍受 60 秒、128 行和 64 KiB 上限约束。
缺失、丢弃或未知记录不能证明某个阶段没有发生，准备成功也不表示连接、完整下载或学习已经成功。

截至 2026-12-07 的运行控制和观察修改：

- `TrustTunnel` 的 `PoolClient.ResetConnections` 重置池内连接。网络或会话切换时退役旧活动跟踪器。关闭一条或全部连接须匹配会话，WebSocket 观察结束时释放相关资源。
- 连接监控提供增量和每节点累计流量。传输窗口与速度证据绑定实际节点、目标和产生样本的网络，供下一次合格连接比较。嗅探结果和 UDP 的 NAT 身份参与归属核对。
- 活动 selector 暴露当前组和成员选择，独立延迟探测与用户选择分开。受限的 LAN mixed listener 只在显式开启共享并通过接口与客户端检查时接受 HTTP/SOCKS5 连接。

### Selector defaults and routing consent

手选 `select` 成员只改变新连接的默认出口。授权校验仍绑定 YAML 默认值、组类型、成员及顺序、
依赖与权限方向。手选或重置后，旧执行句柄立即失效。仅在应用内切换前后的原生版本可以连续验证时，
Core 才可在同一会话重新核对原授权。历史路径证据另行绑定实际选择及嵌套选择。
`url-test` 和 `fallback` 的手动覆盖会改变自动策略，仍参与授权校验。

### Scoped validation occurrence budget

Scoped 同步选路校验的单次硬上限统一为 50 毫秒，selector 与 apply 共用 Native 原始发生期；
内部检查只能继承剩余期限，不能在返回或重试时续期。此调整为真实设备上 20.832/26.182 毫秒的
已观察选路过程保留有限余量，代价是失效检查最坏等待上限增加 25 毫秒；不把耗时归因于未证实的
CPU 或锁，也不改变来源、权限、取消、租约、连接额度及业务请求期限。已建立传输与终端归属不受
这个同步校验子期的取消影响；新的来源或权限失效仍必须拒绝。

### Ordinary UDP association observations

`tunnel/route_packet_observation.go` 在普通 UDP 关联的真实收发位置观察一次有界的双向交换。
`route_temporary_packet.go` 将关联创建与收到响应分开；临时/持久指令仍使用各自的关联使用回执。
发送必须完整成功、回包实际 IP/端口必须匹配，且原始目标未混用。使用源地址关联的另一个目标、不同
实际目的地址、兼容回包地址或无响应不会成为第一个域名成功/失败的证据。匹配在 DNAT 前完成，不保留
报文，不探测、不复制、不重放，也不改变已有会话出口。观察不持锁跨越 socket I/O；每个关联至多一次
成功，受最初计划和 DNS 期限约束。关闭时若匹配回包已经收到、原发送尚未返回，只等待该次发送的
原始结果再确定观察终态；真实 socket 仍立即关闭，后来的目标或回包不能替换已冻结的事实。
完整发送成功才保留双向证据，发送失败、不完整、来源混用或过期仍只保留关闭的诊断事实。

Core 将匹配回复消费为 UDP 的双向数据层证据，而不是 TCP 建连、QUIC 握手或应用请求成功。
相邻测试包含真实 IPv4/IPv6 socket、共享 peer 负对照和通过实际 native 入口/Direct 适配器的关联保持；
它们不代表 Android TUN 或完整 QUIC 业务已验收。

### Scoped UDP setup diagnostics

`tunnel/route_scoped_packet.go` 在 DEBUG 模式下以固定阶段、候选序号和 typed 错误类别记录
原关联建连失败，不输出原始错误文本、目标或节点。容量16的队列和至多一个懒启动日志 worker
将慢订阅者与数据面清理隔离；队列满时丢弃诊断，不等待日志发送，也不改变尝试预算或授权。
这些日志可能缺失，只用于排障，不代表 adapter 已执行、业务成功、学习证据或失败根因已确定。

### Transfer path freshness

`constant/transfer_trial.go` 与 `tunnel/route_transfer_trial.go` 为发送业务数据前的有限试用提供
失败退休回调。候选建连报错、返回空连接或耗尽自己的建连预算时，原生 owner 登记表停止该轮后续
额度；同一运行实例内的计划重发和 owner 重绑不恢复额度。已有连接及关闭所有权保持不变，原始
调用方取消不触发退休。该限制不新增后台探测，不将拨号结果解释为完整下载结果，也不证明跨运行
实例冷却或业务数据发送后的恢复。

`constant/transfer_path.go` 与 `adapter.Proxy.DialContext` 核对真实的组到节点拨号链。
Core 在目标计划中下发已观测链的限制；native 可以撤销旧比较，不能自行扩大候选权限或计算排名。
普通 Unwrap 检查覆盖比较双方，实际拨号检查避免自动组在检查之后换成员而沿用旧证据。
控制撤销不计为网络失败、不触发组健康惩罚；tunnel 在业务数据写入前最多刷新一次已匹配规则的选择，
取消原有建连竞速。既有连接不迁移，请求不重放。失效记录由 mobile 的有界原生登记表保存，
跨快照发布保持失效，并经同进程可信 reader 进入 Core；结构化规则/提供者版本不因自动换组成员改变。

### Sensitive URL handling

`component/http/http.go`、`log/log.go` 与 `log/redact.go` 在错误进入 GoLog、Android receipt 或诊断
前移除 URL userinfo、query 和 fragment，同时保留 `url.Error` 的分类语义。

相邻 `*_test.go` 文件是这些扩展的回归合同，不得作为“上游附带测试”删除。

### Fixed-address target verification

`constant/metadata.go` 的 `WithFixedDialAddress` 为手动验证复制元数据，将最终出口编码改为
已经校验的 IP，同时私有保留原域名。`adapter/outboundgroup/loadbalance.go` 用这个原域名
保持配置中的节点哈希选择方式；普通流量继续使用原来的 Host。调用方仍须先匹配真实规则并
校验候选许可，TLS/HTTP 的域名身份由验证器单独保留。该方法不添加路由权限或学习记录。

## Repository boundary

保留 Go module、协议实现、运行时资源、测试、上游 README 和许可证。上游项目自身的 GitHub
workflow、issue template、Docker/Nix 打包、独立 CLI 构建脚本、图片和配置示例不进入 NetPilot
仓库，因为它们不参与 AAR/APK、测试或对应源码构建。

2026-12-07 移除了上游 README 中指向未随本仓库分发的 `Meta.png` 的图片标签，并更正了 Configuration example 标题拼写。上游署名和链接保留。

升级 Mihomo 时必须重新核对上游 version/commit/sum、逐项验证以上扩展、运行完整主机与真机门禁，
并同步更新第三方许可证和对应源码制品。

### VLESS TCP error identity

`adapter/outbound/vless.go` preserves the original dial and stream-setup error
with Go error wrapping while retaining its existing message. Existing probe and
scoped-attempt callers can therefore recognize cancellation, deadlines, network
errors and transfer-path changes. This prevents canceled work from contributing
a scoped failure and stops a transfer-path change before another attempt.

The adapter and tunnel regression tests exercise constructor/dialer/socket and
TLS failure paths, scoped outcome exclusion, original-message preservation and
resource closure. Both ordinary and race patch gates include the outbound package.
UDP and gRPC wrappers are unchanged. This correction does not establish why a
particular remote VLESS endpoint closed a connection.
