# NetPilot 本地数据与隐私说明 / Privacy Notice (Preview)

> NetPilot 是一个纯本地优先的开源网络代理与 VPN 客户端（当前处于 **Preview** 预览阶段，通过 GitHub Releases 分发）。
>
> NetPilot is a local-first open-source VPN and proxy client currently distributed in **Preview** via GitHub Releases.

---

## 简体中文

### 1. 纯本地架构承诺

NetPilot 在 Android、Ubuntu Linux 与 Windows 本地管理由你自行导入的 Clash / Mihomo 配置文件：

- **无云端账号与远程同步**：不设任何 NetPilot 账号体系或云端配置同步服务器；
- **零广告与零遥测上报**：不集成任何广告 SDK、统计分析 SDK 或后台遥测服务；
- **自备节点与订阅**。代理出口来自你提供的配置。系统解析器、应用访问的目标和测速地址也可能收到请求。

### 2. 保存在你设备本地的数据

运行所需的数据仅保存在 Android 应用私有存储目录（已显式关闭 Android 系统云端自动备份）或桌面端当前用户的本地目录中：

- 导入的 YAML 配置正文、订阅来源元数据以及每份配置最多 **5 个**本地历史版本；
- 选路策略偏好、细粒度智能选路授权记录、无损覆盖规则（Rule Overlays）与本地未提交草稿；
- 隧道会话恢复状态，以及有容量与时效上限的近期连接观测、路径健康样本与本地诊断记录；
- 在已授权的智能选路范围内，应用可从真实出站连接读取往返时延、波动、重传或丢包、拥塞窗口、复用情况及连接结束原因。内存中最多保留 128 条区间记录，沿用已有的网络、目标与线路标识，每条最多参与判断 90 秒。应用只在本机比较预测和后续交付，可能据此调整获准的备用线路顺序和握手竞速间隔。此功能不发送额外探测，不读取 HTTPS 明文，诊断计数不包含目标、节点名称或请求内容。
- 短时复访只在当前运行的内存中使用，最多 64 条目标、授权上下文和线路的摘要及计时信息。每条从首次连接起最多参与选路 10 分钟，不另存明文地址或请求内容。
- 为评估跨重连的预测结果，Android 在本机把网络类型、网络前缀、默认网关、DNS 顺序和 Private DNS 设置处理为带本地密钥保护的环境摘要，无需定位或读取 Wi-Fi 名称。独立的竞速记录表保存配置标识、目标和授权范围等摘要、竞速及交付次数、等待下界和平均耗时。该表不保存原始网络地址或请求内容，最多 2,048 行，记录最多有效 24 小时，后续写入时清除过期项。清除对应学习记录或撤销授权会删除相关记录。相似环境只供本地预测对照，不控制实际出口或发起额外连接。
- 为核对预测与首选线路的分歧，每个学习器在内存中最多保留 64 条待核对记录，仅含目标上下文和两条线路的摘要及连接关闭时间，最多参与核对 24 小时。网络类型、TLS 客户端是否提议 HTTP/2 或预共享密钥（PSK）、长连接等待等诊断只汇总次数和耗时，不保存密钥内容。
- 短交互比较保留配置标识、目标与线路摘要、响应耗时和有效期。该表不保存明文域名、IP 或请求正文。最多 4,096 条记录，最长参与选路 24 小时。清除对应学习记录时同步删除。
- 界面语言等本地应用偏好。

桌面端本地路径：
- **Linux**：`$XDG_DATA_HOME/netpilot`（默认 `~/.local/share/netpilot`）与 `$XDG_CONFIG_HOME/netpilot`（默认 `~/.config/netpilot`）；若经管理员通过 Polkit 授予按用户 TUN 权限，授权 UID 记录于 `/var/lib/netpilot/tun-authorized-uids`。
- **Windows**：`%LOCALAPPDATA%\NetPilot`。

你可以随时在应用内删除配置、撤销选路授权或一键清空运行观测记录；卸载 Android 应用或清除应用存储将彻底移除应用私有目录内的全部数据。

### 3. 网络活动边界

以下活动可能访问设备外的服务。部分操作可以独立于 VPN 运行，例如开启周期检查后的订阅更新。

- 经由 `DIRECT` 直连或你配置的代理节点转发的应用网络流量；
- 配置文件声明或操作系统提供的 DNS 解析器；
- YAML 配置中引用的 Proxy Providers 与 Rule Providers；
- 配置中的节点健康检查、手动测速或「检查访问」使用的测试地址或目标。
- 手动更新订阅，或对已主动开启周期检查的公网 HTTPS 订阅执行更新拉取（可信局域网 HTTPS 订阅仅支持手动检查）。

**启动自检与手动测速**。默认开启「设置 → 连接后自动检查网络」。关闭后会停止后续自动检查，已经发出的请求可能完成。此设置保存在本机，不影响手动测速、选路授权或后台比较。开启时，客户端确认连接就绪且有可测试线路后，可能自动访问 `https://cp.cloudflare.com/generate_204`，每轮最多检查 4 条路径。自检结果用于诊断，不作为手动测速样本写入。快捷测速也使用这个地址。单独在路径测速页面填写其他地址，只改变该次手动测试，不会修改自检地址。

**解析与规则下载**　如果配置指定了自动备用组，使用 HTTPS 的 DNS 查询或启动资源下载可能先后通过同组两个节点尝试连接同一服务器。备用尝试只发生在首条连接超时、HTTP 请求尚未发出时。另一个节点也会看到连接目标。

**QUIC 选路**在设备上进行。收到首包后，NetPilot 根据后续数据报的长度、方向、时间和可见首部，判断传输是否继续、是否反复等待。选路比较只在内存中保留这些计时、计数和进展标记，不保存报文，也不解密应用内容。

**明文 HTTP 的等待判断**。为识别连续等不到回包的短请求，NetPilot 在设备内检查明文 HTTP/1.x 的首次写入是否像一条完整的 GET 或 HEAD 请求头。只保留本次判断所需的标记、时间和字节数。该判断不记录网址路径、请求头内容或正文，不解密 HTTPS，也不重发应用请求。

**连接时的握手竞速**。授权并行握手后，同一服务的已有访问经验可能让另一条已授权线路更早发送 TLS 握手。两个出口都可能接触目标，直连尝试会向目标显示当前网络的出口 IP。后续业务请求只交给胜出线路。试用对照仅在本地累计次数、耗时和握手字节，不上传对照数据。

**后台比较线路默认关闭**。仅在 Android 的「自定义边界」中明确开启后，NetPilot 才可能在一次访问结束后，向近期反复响应慢、命中默认规则 `MATCH` 的目标发起额外 TLS 握手。使用 Fake-IP 时，NetPilot 可能向配置中的直连加密 DNS 服务查询该域名，以取得可校验的公网地址。直连和授权代理各尝试一次，目标可见你的直连 IP，代理可见访问目标。这会消耗额外流量和电量。比较不发送页面请求、登录信息或 Cookie。旧版保存的主动探测许可不会自动开启此功能。

后台比较仅在 VPN 运行、亮屏、非省电且使用非计费 Wi-Fi 或有线网络时进行。每个 VPN 服务进程同时最多比较一组，每小时最多 12 组。结果只在内存中短时生效，匿名计数留在本机。可随时撤销对应授权，或在同一范围重新确认时关闭「后台比较线路」。

当你主动开启「**局域网共享**」时，同一局域网内的设备可连接二维码中展示的本地 HTTP / SOCKS5 端口。请仅在受信任的局域网下开启共享。

### 4. 订阅、本地备份与诊断导出提示

- **剪贴板与二维码**：仅在你点击“粘贴”按钮时读取一次剪贴板；扫码导入在拉取前会先展示解析出的链接供核对。生成订阅分享二维码会包含完整订阅 URL（含可能附带的 Token），请仅向受信任设备展示。
- **配置导出与本地备份**：导出的 YAML 和单配置备份均为未加密明文，可能包含节点密钥和带凭据的链接。备份不单独保存订阅来源 URL 或实时连接历史。YAML 正文中已有的地址和凭据仍会保留。
- **诊断文件导出**：「诊断摘要（推荐）」省略逐条连接的目标信息，仍可能包含设备、系统和时间信息。「完整连接证据」还可能包含域名、目标 IP、规则、线路、收发记录，以及当时的选路依据和历史耗时差。请在分享前检查内容，避免将完整记录贴到公开问题中。

### 5. Android 系统权限用途

Android 客户端申请的系统权限均仅用于本地 VPN 生命周期与你主动触发的功能：`VpnService`（建立本地 VPN 隧道）、网络访问与网络状态监听（切换物理网络与同步 DNS）、前台服务与可选通知（保持隧道稳定运行并提供通知栏快捷断开）、开机/进程恢复、快捷设置磁贴（Quick Settings），以及仅在扫码导入时按需请求的可选相机权限。

---

## English

### 1. Local-Only Design

NetPilot manages user-supplied Clash / Mihomo profiles strictly on your local Android, Ubuntu Linux, or Windows device:

- **No NetPilot cloud account** or remote synchronization service;
- **No advertising SDK, analytics SDK, or background telemetry** reporting back to NetPilot;
- **Bring your own nodes and subscriptions.** Your profile supplies proxy exits. System resolvers, app destinations and test endpoints can also receive requests.

### 2. Data Stored on Your Device

Operational data lives exclusively inside Android app-private storage (with Android cloud auto-backup disabled) or your local desktop user directory:

- Imported YAML profile content, subscription metadata, and up to **5** retained versions per profile;
- Routing policy settings, scoped smart-routing permissions, rule overlays, and local editing drafts;
- Tunnel recovery state alongside bounded recent connection observations, path-health samples, and diagnostic records;
- Within approved smart-routing rules, the app can read round-trip time, variation, retransmissions or losses, congestion window, reuse and closing status from real outbound connections. It keeps up to 128 intervals in memory under existing network, target and route identifiers. Each interval can influence decisions for up to 90 seconds. The app compares predictions with later deliveries locally and can adjust the order of eligible backups or the timing of an authorized handshake race. This adds no probes and reads no HTTPS plaintext. These diagnostic counters exclude destinations, node names and request contents.
- Short-term return visits use up to 64 in-memory summaries of destination, authorization context, route hashes and timings. Each is eligible for at most 10 minutes from the first connection. No separate plaintext address or request content is retained for this purpose.
- To evaluate predictions across reconnections, Android derives a locally keyed environment digest from transport, network prefixes, gateways, ordered DNS servers and private DNS settings. This requires no location or Wi-Fi name. A separate local table stores a profile identifier, scoped destination and permission digests, race and delivery counts, lower bounds on waiting time and timing averages. It stores no raw network addresses or request content. Up to 2,048 records remain eligible for at most 24 hours. Later writes prune expired records. Clearing the corresponding history or revoking permission removes related records. Similarity predictions have no control over route choice or extra connections.
- When a prediction differs from the preferred route, each learner can hold up to 64 pending comparisons in memory. Each contains only digests of the destination context and the two routes plus the time the connection closed. Comparisons remain eligible for up to 24 hours. Diagnostics for network type, TLS client offers of HTTP/2 or pre-shared keys (PSK), and waits on long-lived connections use aggregate counts and timings. They retain no key material.
- Short-interaction comparisons store a profile identifier, target and route hashes, timing bounds and expiry times. This table contains no plaintext hostnames, IP addresses or request bodies. Up to 4,096 records can inform routing for at most 24 hours. Clearing the corresponding learning history removes these records.
- UI language and local display preferences.

Desktop storage locations:
- **Linux**: `$XDG_DATA_HOME/netpilot` (`~/.local/share/netpilot`) and `$XDG_CONFIG_HOME/netpilot` (`~/.config/netpilot`); optional administrator-approved per-user TUN grants are recorded in `/var/lib/netpilot/tun-authorized-uids`.
- **Windows**: `%LOCALAPPDATA%\NetPilot`.

You can delete profiles, revoke routing grants, or clear retained observations inside the app at any time. Uninstalling the Android app or clearing app storage deletes all app-private data.

### 3. Network Activity

The following features can contact other services. Some, such as scheduled subscription checks, can run independently of the VPN.

- Application traffic routed via `DIRECT` or your configured proxy nodes;
- DNS resolvers declared in your YAML profile or provided by the OS;
- Proxy providers and rule providers referenced by your profile;
- Test URLs or destinations used by configured health checks, manual tests and **Check access**.
- Subscription HTTPS URLs during manual refreshes or opt-in periodic checks for public HTTPS sources (trusted LAN HTTPS sources are checked manually only).

**Startup checks and manual tests.** **Settings → Check network on connect** is on by default. Turning it off prevents further automatic checks. A request already sent may finish. The setting stays on this device and leaves manual tests, routing permissions and background comparisons unchanged. Once connected, if enabled, the client may automatically test up to four available paths per run against `https://cp.cloudflare.com/generate_204`. Startup results are used for diagnostics and are excluded from manual test samples. Quick tests use the same URL. Changing the URL in the manual test form only affects that test.

**DNS and configuration downloads.** If the profile names an automatic fallback group, NetPilot may try a second group member to reach the same DNS or configuration server over HTTPS. This can happen if the first connection times out before the HTTP request is sent. The second member can also see the destination.

**QUIC route selection** runs on the device. After the first reply, NetPilot uses datagram sizes, directions, timing and visible header bits to detect progress and repeated waits. It keeps only the resulting timings, counters and progress indicators in memory for this comparison. It does not store packets or decrypt application data.

**Short HTTP requests.** NetPilot checks the first write of an unencrypted HTTP/1.x connection on your device to identify a single GET or HEAD header block. This helps detect repeated waits without a reply. The check retains only a flag, timing and byte counts. It does not store URL paths, headers or bodies, decrypt HTTPS or resend requests.

**Handshake racing.** With parallel handshakes authorized, prior visits to the same service may let the other approved path start its TLS handshake earlier. Both paths can contact the destination. A direct attempt exposes the current network's public IP address to that destination. Only the winner carries the subsequent application request. Comparison counts, timings and handshake byte totals stay local.

**Background comparison is off by default.** Only a separate opt-in under Custom boundaries on Android allows extra TLS handshakes after a visit. This applies to recent, repeatedly slow destinations matched by the default `MATCH` rule. With Fake-IP, NetPilot may send the domain name to your configured direct DNS over HTTPS service to obtain a public address. The direct path and one approved proxy each try the same verified public IP and the port requested by the app. The destination can see your direct IP and the proxy can see the destination. This uses extra data and battery. The checks send no page requests, credentials or cookies. Existing saved probe permissions do not enable this feature.

Comparisons require an active VPN, an interactive device, power saver off and unmetered Wi-Fi or Ethernet. Each VPN service process allows one pair at a time and up to 12 pairs per hour. Results are short-lived and kept in memory. Anonymous counters stay on the device. Revoke the grant or turn off background comparison when reviewing the same scope to stop these checks.

When you explicitly enable **LAN sharing**, devices on your local network can connect to NetPilot's local HTTP / SOCKS5 proxy port shown on the QR card. Enable LAN sharing only on networks you trust.

### 4. Subscriptions, Backups, and Diagnostic Exports

- **Clipboard & QR codes**: Clipboard contents are read only when you tap paste. QR scanning previews the decoded link before fetching. Sharing a subscription QR code exposes the full subscription URL (including any embedded token)—share only with trusted devices.
- **Backups & raw YAML exports**: YAML exports and local profile backups are unencrypted. Backups omit the subscription source field and live connection history. Credentials and URLs embedded in the YAML itself remain in the file.
- **Diagnostic exports**: **Diagnostic summary (recommended)** omits individual destinations but can include device, OS and time information. **Full connection evidence** may also include domains, destination IPs, rules, routes, transfer records, routing decisions and timing gaps from past transfers. Review exports before sharing and keep full records out of public issues.

### 5. Android Permissions

The Android client requests standard OS permissions solely to run the local VPN tunnel and user-triggered workflows: `VpnService`, internet and network-state access, foreground service execution, optional notifications, boot/process recovery, Quick Settings tile integration, and optional camera access when scanning QR codes.
