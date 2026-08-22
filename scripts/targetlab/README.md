# 目标访问与下载实验环境

`go run ./scripts/targetlab -out <新目录> -calibrate-only` 启动独立实验环境，校准后关闭。
连接真机时显式提供实验主机的 `-listen-ip` 和 `-advertise-ip`，去掉 `-calibrate-only`。
每次运行使用新的随机域名、端口和证书；默认运行上限为 15 分钟，最长一小时。

下载场景默认启用，可以用 `-downloads=false` 关闭。它包含两个同 IP、同端口、不同域名的目标：

| 目标 | 直连 | 受控代理 |
| --- | --- | --- |
| `download` | 完整 1 MiB | TLS 和 HTTP 200 成功，发送 64 KiB 后停止写入，最多等待 3 秒后关闭 |
| `download-control` | 完整 1 MiB | 完整 1 MiB |

原有 `health` 目标持续正常。代理出口由服务器实际连接的源套接字关联确认，客户端请求头不能
声明出口。两个目标用于检查“同 IP”是否被错误地当成“同一个业务目标”；不能扩大成全 IP 修复。

校准请求使用独立的 `calibration` 域名和 TCP 端点，只接受 `cal-` 请求标识。
业务请求使用 `business` 端点和 `req-` 标识。校准不能触及业务端点或预热产品学习。
证书验证仍校验当前实验 CA 和目标域名；该 CA 不安装到系统，也不提供给生产验证接口。

输出证据：

- `manifest.json`：目标、内容长度与 SHA-256、故障边界。
- `calibration.json`：普通目标与健康入口的独立校准。
- `download-calibration.json`：完整下载、部分内容超时及同地址健康对照。
- `download-receipts.json`：服务端真实源套接字、写入字节与哈希、停顿及结束时间。
- `proxy-receipts.json`：CONNECT 与实际出口套接字的对应关系。
- `cleanup.json`：监听器和处理任务关闭结果。

`complete_body_written` 仅表示服务器写入成功。完整下载还必须有独立客户端的完整长度、哈希及
响应结束证据。HTTP 200、首字节、TLS 成功或累计字节数均不能单独证明下载完成。

这些校准使用显式选择的主机路径，不属于 NetPilot 自动择路或 Android 验收。

先显式选择 fixture 生成用途，没有默认的隐式自动学习步骤：

```sh
python3 scripts/targetlab/android_fixture.py --manifest <run>/manifest.json \
  --out <run>/fixture.json --case fixture-only
```

`fixture-only` 只输出逐字节绑定的 fixture，不选择测试类或权限参数。当前学习验收使用
`AndroidScopedPublicLearningInstrumentedTest` 等显式范围授权入口；其完整身份、租约、
受控源站与 opt-in 参数由对应审阅流程提供，不能只替换测试类名或沿用旧 plain 配方。

原规则下载对照必须显式选择：

```sh
python3 scripts/targetlab/android_fixture.py --manifest <run>/manifest.json \
  --out <run>/fixture.json --case download-controls
```

此模式先核对完整/部分下载目标，再输出测试类与两个必要 opt-in 参数；它只生成运行材料，
不启动手机或证明验收通过。Android `AndroidTargetLearningInstrumentedTest` 必须同时传入
`netpilotTargetDownloadControls=true`、`netpilotTargetLearning=true` 和逐字节绑定的
fixture 参数。该模式保留原子导入时选择的 `smart-balanced-v1` v2 默认策略，不调用
自定义策略接口；通过系统 VPN 的实际套接字执行完整 1 MiB 下载与部分内容对照。
它要求 API 29 以上，DNS 明确使用当前应用可见且标记为 VPN 的网络，拒绝已绑定进程或网络变化；
业务套接字保持未绑定，并由实际 TUN 流另行核对。DNS、TLS、正文及 EOF 共用单次期限，逐项记录实际字节、哈希、原生流和
会话/工件身份；HTTP 200 或部分正文不能算下载完成。超时关闭套接字，不重试或重放请求。
主机仍须将 Android 请求标识、字节/哈希与独立 `download-receipts.json`、代理套接字回执关联。
此模式只验证受控下载和同地址不同目标的原规则边界，不是默认提速、二十样本对照或公网验收。

```sh
python3 scripts/targetlab/verify_download_report.py \
  --fixture <run>/fixture.json --android-report <run>/android-report.json \
  --download-receipts <run>/download-receipts.json \
  --proxy-receipts <run>/proxy-receipts.json --out <run>/download-proof.json
```

复核器使用仓库 schema descriptor 和 `protoc` 解码实际策略回执，拒绝仅把自定义策略标为默认、
部分正文冒充完成、缺失/重复/多余请求、不同源地址、出口套接字错配与过期 owner/session。

旧 plain `netpilotTargetLearning=true` 自动学习模式在 Runtime/Core 初始化与任何 Save/Start
之前拒绝。旧 `all_rules` 只保留规划身份，不产生授权；`verify_android_report.py` 和
`verify_public_report.py` 仍用于严格读取旧自动学习报告，不能据此证明当前显式授权模型。
当前报告按实际分支区分原规则下载与显式 RULE setup/独立目标审阅，不将观察或候选当权限。

显式 temporary API、layered comparison、temporary UI 与 persistent UI 仍保留独立 opt-in，
并须提供当前绑定的 public target fixture。它们跳过退休的未授权 cold/hot 前缀，由修复 helper
先通过真实 Choices/Preview/Confirm 建立显式 RULE 测试 setup，再执行原普通源请求与独立
目标操作。此 setup 不代表用户在 Flutter 中同意；UI 操作仍须独立完成。
非 layered API 的 Apply、Revoke、专属失败与真实 300 秒到期矩阵全部保留。

局域网部署不能冒充公网故障修复；生产中的局域网目标边界保持有效。
F13 仍须完成同源真机的实际操作、原规则与 Mihomo 原生回退对照、修复/撤销/过期，以及拒绝规则、
未允许路径和同 IP 目标等负面对照。公网 TLS 透传故障可以另行验证，但没有公网源站回执时必须明确标注。

## 默认传输策略的独立负对照

先用当前的冻结运行器检查两路相近的实验流程。

```sh
run_id=$(python3 -c 'import secrets; print(secrets.token_hex(8))')
receipt="$PWD/tmp/e4e-equal-paths-$run_id"
python3 scripts/targetlab/run_scoped_e4e_independent.py --receipt "$receipt" \
  --run-id "$run_id" --direction proxy_to_direct --negative-scenario equal_paths --mode smoke
```

分别使用 `equal_paths`、`origin_limited` 或 `application_limited` 测试两路相近、源站同速限流或客户端读取受限。
将 `--mode smoke` 改为 `--mode full` 才执行每种引擎冷/暖各 20 组的完整批次。
源站发送和客户端读取都发生在真实 TLS/HTTP 正文传输中，不给完成时间人为补差值。

合同在 `scripts/e4e_independent_native_negative_contract.json`；比较关闭引擎的原始直连、原 YAML、
原生 fallback、实际原子导入的默认 v2 策略和引擎内直连。所有完整资源都核对长度、哈希和服务端
回执；保留学习字节、最多三次候选试用、其他代理目标以及试用前已建立的连接。
两路没有明显差异时，默认策略不得生成速度偏好或重复发放试用额度；不能把应用读取慢解释成路径慢。
这些实验使用独立 Linux 网络空间，不代表 Android TUN、自然网络或完整 E4e/J6b 验收。

运行器保存源码、二进制和执行凭据。使用同一个源码树独立复核报告。

```sh
python3 scripts/targetlab/verify_scoped_e4e_independent_report.py "$receipt/run" --audit-smoke
```

Smoke 审计只核对证据，退出码保持非零。以 `validated_arms` 和 `errors` 检查本轮记录。
复核完整批次时省略 `--audit-smoke`。

计时实验必须串行，并避开构建、全量测试和其他负载。失败批次保留全部回执；修改后重跑必须使用
新目录，不能删除失败样本或把 smoke 改标为二十组验收。

## UDP 与 QUIC 的逐包转发核对

普通 UDP 的请求成功不等于没有重复转发；服务端应用层可能只保留一份请求回执。
`verify_datagram_forwarding.py` 将外部客户端的实际写入、Android 原生流、代理转发和源站
接收记录按完整会话关联，并比较每个报文哈希的出现次数。QUIC 自身发送的重传也计入
客户端写入，检查的是路径是否额外复制、遗漏或向其他会话转发报文。

```sh
python3 scripts/targetlab/verify_datagram_forwarding.py <run> \
  --require-quic-source-trace
```

目录应包含 `android-report.json`、一一对应的 `client-*.json`，以及
`server/manifest.json` 和 `server/protocol-evidence.json`。复核输出各阶段的报文数量、
额外/缺失哈希、问题及输入文件哈希；失败返回非零状态，不修改原始记录。
若复核公网 IPv6 目标经 IPv4 控制端点的混合场景，请使用 `--approved-ipv6` 和
`--approved-ipv4` 传入原始真机运行批准的两个地址。

源站的 v2 报文记录覆盖普通 UDP 和 QUIC，包含独立接收时间及连续序号。记录只保存
报文哈希和长度；在 QUIC 解析前记录，因此协议栈丢弃重复报文不会隐藏到达次数。
QUIC 测试包装层使用普通 `PacketConn` 以防优化读写绕过记录，不用于吞吐量测试。
客户端先关闭实际套接字，再等待正在完成的写入记录，最后发布报文清单；QUIC 连接关闭后
仍可能发送关闭重传。严格复核同时要求 `write_trace_finalized=true`，不能把提前截断的
客户端记录与完整源站记录比较后，直接认定转发链路复制了报文。

旧记录可省略 `--require-quic-source-trace` 进行有限复核；缺少 v2 源站记录时，直连
QUIC 的逐包一致性保持未证明。记录丢失、达到客户端记录上限或不完整匹配均不得通过。
本复核不能关闭历史异常、替代新真机运行，也不能单独证明 IPv6、学习或完整 F14/E11 验收。

Android 的受控测试 `AndroidDatagramVpnInstrumentedTest` 接受
`netpilotDatagramFamily=ipv4|ipv6`（默认 `ipv4`）；外部客户端同时传入 `-family`。
IPv6 测试需要清单中真实可达的 IPv6 DNS、SOCKS5 和 ULA 源站，并使用独立运行目录。
测试导入临时双栈解析配置，核对 Android 实际发布的两族地址和默认路由，再分别完成
直连、代理的 UDP 与 HTTP/3 请求。ULA 仍遵守本地网络保护，不计作自动学习收益。
复核 IPv6 记录还要求客户端目的地址、原生 TUN 两端、源站观察到的套接字均为 IPv6，
且原生目标与清单地址相同；仅修改 `address_family` 标签不能通过。
`ready.json` 提供本轮地址族和虚拟 DNS；冷请求结束后提交 `cold-results.json`，
收到 `warm-ready.json` 再创建新会话，最后提交八份 `client-results.json` 触发数据恢复。
该测试覆盖受控 LAN 请求；原始 IPv6 地址、网络切换和单族故障仍需要各自的实证。
