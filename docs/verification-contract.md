# NetPilot 验证契约

> 发布阶段：**Preview / 预览发布**。当前测试覆盖不全面。本文规定如何描述证据，不能把低层结果
> 包装成正式发布或生产可用。

## 1. 基本原则

1. 源码存在、测试通过、APK 可构建、真机运行和正式发布是不同层级。
2. 证据只属于其绑定的 source、artifact、fixture、设备和运行窗口。
3. 任何 failure、skip、超时、环境中断或身份漂移必须保留原结论。
4. 候选出口探测不能替代浏览器/App、VPN route、TUN、DNS 或真实业务证明。
5. “测试很多”不等于“测试全面”；矩阵缺口必须显式列出。
6. Golden 只能证明冻结的布局与视觉 token；它不能替代语义、交互、放大字体或物理设备证据。
7. 新规则授权语义须独立验收：原 YAML 的 DIRECT/指定节点/select/原生组未授权时保持真实行为，
   已授权范围须自动改善且不越组/直连许可；观察、候选资源和旧 all_rules 设置不等于授权。
   配置/订阅/provider/手动选择变化及旧数据迁移要与实际执行器闭合，不能只测文案或手填 grant。
   旧语义证据保留其原结论，不升级为新版本的效果、成本或同源真机通过。

## 2. 证据等级

| 等级 | 证明内容 | 不能证明 |
| --- | --- | --- |
| L0 静态 | 格式、schema、lint、架构规则、编译 | 运行行为 |
| L1 单元/组件 | 模块行为、错误边界、确定性 | 跨层和真机行为 |
| L2 主机集成 | Go/Flutter/Android JVM/contract 在主机闭环 | Android 系统、TUN 和真实网络 |
| L3 制品 | APK/AAR 签名、ABI、manifest、内容和 hash | 安装后功能 |
| L4a 真机数据面 | 同工件 VPN/TUN/DNS/真实流量/Stop 恢复 | 完整用户交互与发布矩阵 |
| L4b 真机用户旅程 | 系统 picker、确认、页面、操作、导出等真实旅程 | 其他设备和正式 Release |
| L5 发布 | 正式签名、升级、矩阵、长期质量、合规 | 未列入支持范围的环境 |

## 3. 主机门禁

`make verify-local` 是严格无设备门禁，应至少覆盖：

- Go tests、vet、race、coverage、fuzz 和 portability；
- Mihomo 补丁的定向普通/race tests；
- Python/script tests、架构与仓库卫生门禁；
- protobuf contract、fixtures 和生成 bindings；
- Dart format、Flutter analyze 和 Flutter tests；
- 当前冻结设计的页面 golden、widget semantics、紧凑屏和默认字号合同；
  基础放大字体兼容性按实际支持范围验证；
- Android JVM、AndroidTest 编译和 lint；
- shell syntax。

它最高产生 L2 证据。即使退出码为 0，也不能写成“Android 已验证”。

CI 将普通 Go、竞态和覆盖率分别运行，最后由原有必需检查名称聚合三个结果；失败、取消或跳过均
不能通过。真实 socket 包保留全部测试与产品超时，仅将包级 watchdog 显式设为 30 分钟。
本地主机门禁仍由 `make verify-local` 完整执行，不能拿 CI 分组配置代替一次实际运行。

保留数据的真机门禁可以复用同一冻结树的完整主机回执，先独立运行：

```bash
python3 scripts/android_host_gate_evidence.py run \
  --repo-root "$PWD" --out "$PWD/tmp/host-gate-new-candidate"
```

工具实际执行完整 `make verify-local`，保存原日志、真实退出码、隔离与完成 nonce、前后源码摘要，
并额外绑定测试、golden、工作流和文档等验证输入。复核重新检查全部身份；失败、跳过、探针结果、
日志或输入变化均不能复用。它不能接收外部的“已通过”布尔值来代替运行。

`android-preserved-ui-authorization.sh` 的 `--host-gate-evidence` 可指定该目录的 `receipt.json`；
不指定时会完整执行主机门禁。`android_preserved_datagram.py run` 必须指定同一回执，并在
启动局域网测试服务器之前完成主机检查，避免服务器在长时间检查期间过期。回执只证明其主机
运行窗口和输入，不能代替安装、保留数据、VPN、逐包收据或用户旅程验收。

### 增量验证、候选验证与证据复用

开发中运行受影响普通/竞态/组合门禁，冻结整合候选时
运行完整 `make verify-local`，最终候选仍须全部原有阶段和同工件真机验收。不能删掉慢测试或降低门槛，
也不要求每次纯文档、格式或夹具修改重复所有设备/性能实验。

复用须记录未变输入、依赖影响及证据层级。文档/台账修订不改变已冻结 APK 的字节或既有运行事实；
保持旧 source/artifact 身份，不刷新它们的哈希。执行、授权、网络、数据、资源或行为合同变化时，
相应条目必须在新输入上重新验证。最终交付需要一组有效的最终候选证据，不拼接不同 APK 的结果。

### 暖路径争用：普通性能与 race 原预算耗尽（前瞻候选）

本节是新的验证设计候选，需经评审并在新冻结输入上完整验证后采用。它保留实际产品同一次
Native selector/apply 共用的 50ms 上限、原 30ms 持锁和全部原用例。普通构建的全部正例仍须
无条件成功增强；race 构建中的 2ms、短组合和 qualified 正例也仍须无条件成功增强，并逐项执行
原准入时限、正文、终态、归属和学习入账断言。不能把所有正例变成允许普通回退的空覆盖。

仅 race 构建的 `initial|apply × operations|state × 30ms` 四个原正例可另外接受
“已证同一次原 Native 预算耗尽”的安全回退。分类必须来自本次 `selection_return` 中实际拒绝的
同一同步 guard/context 或最终 publication clock 谓词，且原路径确实保留。原 selector 中捕获的
原截止时间与拒绝观察携带的截止时间必须保留进程内 `time.Time` 单调时钟分量并以完整值身份相同，
同步观察不得早于该原截止时间；Unix 纳秒、outer elapsed、请求 hold 值或返回后再读 `ctx.Err()`
均不能提供此证明。拒绝阶段、原因和因果字段必须一致且排他；较早 Core 25ms 子预算、取消、
unknown false、nil/panic、错误 occurrence、墙钟别名、陈旧或矛盾字段仍失败。该分类只证明此 race
运行中的原预算耗尽与安全性，不单独证明插桩是所有耗时的唯一原因。

被接受的新回退须保留完整原正文 hash、恰好两次原 HTTP 请求与两次 TCP 连接（一次 cold 加一次
原 warm 业务），零 scoped metadata、零成功准入时间和零新增 scoped outcomes。锁按原调度释放后，
须独立核对相同原 Core cohort、lease、Native installation/session 的身份、有效性及原期限均保留，
并检查原授权 binding、来源和手动选择不变；不能通过重新准备、替换、续期或修复取得恢复。
恢复检查只证明保留性，不能回溯制造拒绝原因。不得跳过、重试、重放业务、复活已消费 selection、
增加第二次 warm 业务或延长任何产品预算。原撤权、来源改变、取消、65ms、组合剩余 5ms 后再持锁
20ms 等负例保持全部原判定，不能进入新分类。

普通性能通过、race 成功增强和 race 原预算耗尽安全回退须分别报告，不能合称“所有 30ms 均成功
增强”。分类器纯反例和局部重复运行最高只增加相应 L1/L2 证据；采用后的新候选仍须完整原主机
门禁（含普通、race、Native 和其余全部阶段）、完整原 33 项范围以及同工件真机验收。原完整主机
8196 的失败与其它历史失败保留，不因新合同或后续通过改判。本变化不能表述为语义等价重构或
产品已经成熟稳定；用户完整目标及仅 GitHub Releases 的发布范围保持不变。

### 默认下载策略的隔离主机实验

在具备 `go`、`unshare`、`ip` 及用户和网络命名空间的 Linux 主机上，可从仓库根目录单独运行 `bash scripts/verify_e4e_independent_native.sh`。默认在 `tmp/` 下创建本次实验的证据目录。需要指定输出位置时，设置 `NETPILOT_E4E_OUTPUT` 指向本次运行专用的目录。

`make test-transfer-native` 是显式执行的 Linux 主机实验，需要 `unshare`、`ip` 及用户/网络 namespace。
它在隔离网络内使用文档地址、真实 Mihomo DIRECT/HTTP 代理、TCP 入口、TLS 验证和完整内容校验。
限速由受控源站按实际连接来源设置，网络条件固定；不会修改主机路由或访问公网。无法建立隔离环境时
实验失败，不把跳过当成通过。实验另有 race 检查和整体超时，不隐含在跨平台常规单元测试中。

实际默认导入配置经过原始下载、原生传输窗口、Core 比较和 canonical snapshot 安装，验证代理慢时
转直连、直连慢时转代理；分别以非计费 Wi-Fi 和计费蜂窝网络上下文运行。上下文由实验输入提供，
不代表实际蜂窝链路或账单验证。每种情形保留三个学习前下载、三个有额度的候选试用和二十个学习后完整
下载，并穿插二十次必须走代理的另一目标访问；学习前已建立的连接在计划多次更新后仍由原客户端
完成。客户端与服务端按请求身份、完整字节、内容哈希和出口对应，重复请求不能算成额外成功样本。

代理转直连的两种上下文还会在比较生效后改变隔离 DNS 的实际 A 记录，由同一原生解析器处理下一次
下载。该请求必须完整到达第二个源站地址，且原生观察与服务端回执一致；在规则与网络身份不变时，
旧吞吐比较必须失效，不再发布同轮试用，另一目标仍走代理。DNS 使用零 TTL，未验证缓存过期时序，
也未覆盖自动 URLTest 节点切换；不能用这一结果代替相关验收。

这属于 L2 中的真实主机 socket 集成证据，包含受控文件完成时间；不是 Android TUN、公共 CDN、
关闭 VPN 参照、原生 fallback 对照、完整冷暖/计费/IPv6/QUIC 矩阵，亦不单独冻结 G1 默认阈值。
E4e 的每种引擎和冷暖条件至少二十个样本要求仍独立保留。运行输出与源码身份只写入 evidence。

Core 的传输样本新鲜度验证需经过正式的 native admission、原始窗口报告、计划构建与 SQLite 重开
接口，覆盖原路径/候选路径发生节点或请求地址变化，以及两种报告到达顺序。样本上限不能阻止旧
比较失效，普通后续下载不能擦掉试用凭据，迟到的旧连接和重复报告不能复活比较或补发额度。
保存失效记录失败时，后续计划请求必须先重试保存；不得直接返回仍依赖旧比较的缓存方案。
这些合成 Core 事实证明持久化和决策边界，不证明真实 URLTest 切换、DNS 变化或设备下载收益。

有限试用期间，健康且可用性没有明显落后的基线路径保持稳定，微小拨号耗时差异不能中途替代尚未
完成的比较。硬过滤、原路不可用、可用性下降和第三路径的独立优势仍优先；稳定期不超过原试用截止。

对同一目标有三个及以上授权候选时，每个挑战者最多试用一轮，每轮最多三个新业务连接，同时只允许一个。
一轮取得三份合格样本且连接额度已全部结算后，下一个候选从获发试用时起最多有 60 秒。整组探索从
最初决策起最多 300 秒，并受当时的授权和 DNS 到期时间约束。换网或撤权会更早终止。续租原生目录、
重放回执和进程重启均不能刷新已发凭据或延长整组时间。旧版本已发出的试用保留原有共同截止时间。

若挑战者的同一下载在后续独立时段推翻了早先的速度样本，该轮保留失效回执。原生账户确认没有在途连接、
已用尽额度或已到原有截止后，可以在同一授权和整组期限内试用另一条尚未测量的线路。失效样本不能
作为后续比较或速度缓存的依据。基线路径出现相反进度仍会停止整组比较。

持续三秒的传输段沿用既有门槛。提前结束的大下载还可按整个连接测量。原生必须观察到对端 EOF、
没有读写错误或未结写入，且实际读取跨过首个 1 MiB 后至少一秒又收到 4 MiB。完整连接需在 2 至
5 秒内下行至少 8 MiB，从序号 1 至终结至少三个连续窗口，其中两个各有至少 1 MiB。持续半秒且不足
1 MiB 的窗口会排除这条短样本。速度按全部真实字节和包含等待的全连接实测时长计算。每个连接只计一次，
参加比较的每条线路仍须各有三笔独立业务连接，试用线路上的连接仍须绑定原有凭据和额度。
Android 和 Flutter 读取同一份摘要时，对不足三秒的 TCP 样本核对最短时长和速率上界能否容纳
8 MiB。毫秒时长向下取整，校验需考虑被截去的不足一毫秒。UDP 样本仍要求至少三个完整的秒级窗口。

同一组已完成的三对三下载比较可用于后续选线。若拨号评分领先的旧线路已有三份合格样本，而当前
候选的最低下载速度仍显著高于它的最高速度，可优先选择当前候选。每条排在前面的线路都要逐一
满足这个条件。缺少样本、优势不显著、样本过期或可用性较低时，继续遵循原有排序。连接计划同时
受本次采用的历史样本有效期约束。

如果两路速率区间严格分离，无论原路还是试用线路胜出，都要复核后续普通连接。原先更快的一路连续
三笔不超过对方的原速率上界，或原先更慢的一路连续三笔达到对方的原速率下界，才撤回原有结论。
中途恢复会重置对应计数。仅将完成三笔的复评记录作为撤回依据，另一条线路未完成的记录不参与撤回。
重新排序仍须满足实际切换门槛。复评不重发试用额度，不延长授权、样本或决策的有效期。

同一个 TCP 目标有三个及以上已授权候选时，还需验证只有一次峰值的场景。每路各有三条独立、
合格的持续下载样本时，若试用线路中位速率的优势达到原目的地址相关门槛，且最慢一笔仍比
原路中位数高出切换成本和滞后门槛，可以优先选择它。新理由为 `transfer_consistency_preferred`。
该结论最多使用 60 秒，同时受本轮采样、授权和探索的原截止时间限制。它不写成严格的全样本胜出。
后续轮次只有在沿用同一组原始获胜连接、路径和试用标识时，才可用这次结论保留现有线路。
若历史路径在早先多轮胜出，按最后的直接比较核实，不可把中位速率当作其他候选的峰值上界。
应覆盖受限目标、弱可用性、未测的第三条线路、试用到期、撤权、候选身份变化和会话重启。
仅有两个候选时只有一轮；在该轮原有期限内，每个新连接可以使用同一 DNS 上下文独立验证的新解析。

对同一 TCP 目标，实际命中的具体规则或 MATCH 必须与已审阅的组或规则吻合。原代理组的直连备选只需要
代理转直连授权，换同组代理需要单独授权。触发取样的普通连接须有真实首个下行字节计时、正常关闭、
双向有数据且每方向最多 256 KiB。失败、大流量传输和只见发送都不能触发取样。

常规取样要求当前线路至少有三个独立首包计时，触发连接首包后最多三秒关闭、总时长最多 30 秒。
实际命中 MATCH 代理组、只授权代理转直连且直连为唯一备选时，原代理一次有效计时即可开放一次提前取样。
在这个范围内，小流量保活连接正常结束后也能参与，空闲时间不计入短响应。组内换节点仍要求三次计时。
直连已有计时、已花掉机会或在领取前
被并发连接测过时跳过。响应等待时间参与评分仍要求每条参评线路有至少三个有效的独立计时。
隔离测试让相同域名和 IP 的快慢关系互换，核对实际来源、未获准组员零流量及每次请求只交付一次。

一次只留一个待领机会，直连须有相应权限，随后按组内候选顺序取样。五分钟内每个候选最多占三笔请求，
前一次没有有效样本时跳过该候选。阅读页面的间隔不会重发机会。领取时重新检查授权、原组、网络和
DNS。重启只恢复已占额度，新请求没有恢复旧分配的能力。探索请求串行使用一个首选，拨号失败沿用既有
的业务发送前回退。探索以外的普通请求继续按既有可用性、响应等待和切换滞后排序。已开始收集下载、
对比下载或已证实的速度偏好优先。`short_connection_exploration` 在界面上标为「新连接取样」。

TLS 竞速交付真实业务连接后，后续进度、关闭和首个下行字节计时归属同一个获胜尝试及实际出口。
主线路在备用启动前获胜时按单线路记账。只有两条线路实际重叠并取得正常 ServerHello 时，才可产生竞速性能记录。
原策略组首选若一直在握手竞速中落败，也可用下一笔有限自然业务单独取样。

对于及时关闭、未声明多路复用的短 TLS 连接，原生在同一条业务套接字上观察加密上行、
后续下行和对端 EOF。TLS 1.3 要求重发 ClientHello 时，额外等待计入握手阶段。只有观察到
后续加密收发，合格连接才提供 `short_exchange_waiting` 样本。至少两条健康线路各有三份
独立样本时，排序可以比较该阶段的累计等待。首次下行和后续收发均只提供时序信息。
同一运行期间，其他连接的记录写入失败时应保留仍有效的已结算样本。撤权、换网、过期或
进程重启后需要重新取得当前样本。

短请求的回归要同时检查首包与后续收发。各线路都有后续计时时，直接比较这一阶段。部分线路
只有首包计时时，先用共同的首包计时排序，再用后续计时调整样本充足的线路。没有后续计时的
线路保留原来的延迟得分。首包相同、后续耗时相差很大的两条线路应能分出优劣。加入一条
极慢线路不能让其余候选的明显优势消失，毫秒级的轻微波动也不应触发反复切换。上述检查
沿用当前策略的权重、切换成本和滞后门槛。

真机验收时，将多个目标放在同一条 `MATCH` 规则下，分别记录授权前、有限取样和后续普通
连接的实际出口。按目标和权限组合分开统计，逐一核对业务套接字、命中规则和原生回执。
地区名称只用于展示。比较延迟时排除采集工具引入的停顿，无法分离时注明计时范围。
比较吞吐时核对相同对象、请求范围、接收字节和完整文件摘要。限时截断只提供该时段的速率，
各线路请求长度不同的训练结果应单列。至少区分请求已完成、普通连接已采用该线路、相对
某一出口更快及相对全部候选更快。缺少比较样本时，不能用最终出口的名称推断速度。

同一路径的速度复核保留最初三份原路样本、三份带真实试用标识的候选样本。完整比较之后，后续原生
新连接的合格持续传输片段按 admission 顺序复核；单个旧长连接不能反复贡献样本。每条路径最多保留
三份连续不利记录，健康片段重置计数；重放、迟到报告和重启不能改写水位或补发试用。三份新候选
片段均不再快于原路上界，或三份新原路片段均达到旧候选下界时，撤销旧偏好。反向比较仍须通过相同
候选权限、可用性、冷却和 Rank 迟滞门槛；撤销本身不等于自动切换。新比较不延长原有 300 秒上限，
试用标识、额度及既有连接保持不变。轻微变化和混合速率不据此声称某条路径故障。
反向比较之后再有新连接确认节点或地址变化时，保留真实失效样本并撤销整个比较；旧报告和重启不能
复活它。该窗口不反复补发试用，全部默认阈值和实际下载收益仍须完整 E4e/G1 对照验收。

首次撤销之后，同一有效期内继续保留两路各三份最近封存记录。每轮只用这些最新记录形成比较，不从
最初试用或先前已替换的快样本恢复偏好。新连接仍按真实 admission 复核；第三份连续不利记录封存时
推进证据代次、清空两路未完成组、保留水位。早于封存时间的长连接即使之后产生新窗口也不能补齐新代。
区间重叠时不导出速度比较，后续普通流可继续积累，不能因此发起额外探测、增加试用或刷新有效期。
证据代次与比较标识不改变原 native guard/cohort 身份；原节点身份失效仍为本 cohort 的终态。

Core SQLite 25 增加可选的持续复核状态；24 升级只推进元数据，不改写原业务 payload、lineage 或
试用凭据，失败必须事务回滚。UI 的 `review_continuation`、历史 `review_paths` 与最初的 `paths` 分离，
不把普通连接改称试用，不把有新比较记录描述为实际已提速。每路最多三份最新记录、两份待复核记录，
另保留最近一次撤销摘要，不累积无界历史。读取不生成新代次、不补发额度，也不能修改冻结的分页结果。

传输速率使用原生单调时钟测得的 `ElapsedNS`；墙上时钟时间戳只约束 admission、观测顺序和有效期。
不能要求两者逐纳秒相等，不能用系统时间差覆盖真实耗时。保留合格时长下限、最大决策窗口、字节和
连续窗口门槛；异常时钟、过期记录和旧连接仍不能参与新的比较。

隔离主机实验增加同节点、同地址真实变慢的两个方向，验证三个完整文件后的新下载实际改路；同时保留
原连接、其他目标、双方内容哈希和服务端收据。它仍不覆盖真机 TUN、公网 CDN、完整 E4e 或 G1 标定。

### UDP 关联观察与学习

普通 UDP 的 `returned_packet_connection` 仅表示适配器创建了关联。Core 不以创建、关闭、无响应或
超时生成可用性/失败证据，也不为这些事件分配目标学习记录。只有原生收发链记录的
`settled / bidirectional_datagram` 才能形成 `bidirectional` 层的成功事实：发送完整成功，真实回包
IP/端口匹配，且发包来源目标未混用。每个关联至多一条，受最初计划和 DNS 期限限制；不保存报文内容。

Mihomo 的源地址关联可能承载多个目标。首个匹配回复之前出现不同目标或不同实际目的地址时，停止归属
这条关联的回复；非 UDP 地址返回值不能借用后续 DNAT/兼容地址来证明目标响应。发送完成与回包并发时，
必须等发送成功才允许发布。既有会话不改出口、不复制/重放报文，新会话才使用更新的计划。

Native/mobile 的有界观察状态使用 `adapter_transport_facts_only`，Android 原样传递目标、实际出口和
IP/端口。Core 仍校验 owner、原规则、已签发计划、网络和目标代际；UDP 与 TCP 的同域名/端口证据隔离。
UDP 可用性只使用 `bidirectional` 记录，不能把关联响应时间当作 TCP 建连延迟。页面显示数据已观察到、
访问结果待确认，不能以 UDP/443 推断 QUIC、TLS、HTTP 成功或文件下载完成。

主机回归覆盖真实 IPv4/IPv6 UDP 收发、共享地址的另一目标、实际 Direct 适配器上的既有会话保持/新会话
换路、身份失效、重复回执及 Android 上报边界。

`make test-datagram-native` 显式运行隔离 Linux 实验，需要 `unshare`、`ip` 及用户/网络 namespace。
该入口分别运行普通 UDP 和明确授权 UDP 的真实 IPv4/IPv6、HTTP/3 完整交换。普通观察只保留原始报文
事实。明确授权的匹配回包通过实际 native 凭据进入 Core，重复报告不会延长学习。实验只在自己的
namespace 内为 loopback 分配文档地址，不改主机网络或访问外部站点。

实验独立核对 HTTP/3 证书、完整正文哈希和源站请求数。撤销明确授权并等待真实执行租约到期后，既有
QUIC 连接仍能完成正文，过期授权无法读取选路健康。已保存的 UDP 诊断保持原有效期，达到诊断有效期
后由只读查询过滤。普通和授权测试分别写入 `ordinary/` 和 `scoped/`。可用
`NETPILOT_DATAGRAM_LAB_DIR` 指定输出目录。

`target_datagram_native_core` 保留旧版未授权学习模型的原始历史制品及来源哈希。它仍用于历史协议解码
回归，当前实验以普通和明确授权两个出口为准。

这证明 Linux 上 Core→native→Core 的实际收发与发布，以及桥接结果边界。入口 socket 和 TUN 生命周期
仍是实验夹具，不能代替 Android TUN UDP 工作负载、代理 UDP 出口或 F14/E11 的完整验收。

Android 的独立工作负载由 `scripts/targetlab/datagram-client` 发起普通系统 UDP socket，
`AndroidDatagramVpnInstrumentedTest` 仅通过生产控制接口启动临时配置和读取证据，不替客户端指定
原生适配器或绕过 VPN。实际 TUN 连接须与客户端源端口、目标域名、规则、计划身份和服务端请求回执
关联；HTTP/3 还须验证证书及完整内容。实验客户端仅暴露 `PacketConn`，避免 QUIC 优化写入绕过
数据包哈希记录；它不是吞吐基准。

局域网目的地址受到现有保护，不得为了让实验通过而允许其参与普通自动改路学习。
`targetlab -protocol-proxy-alias-ipv4 198.51.100.2` 为 business/beta 的 IPv4 UDP/QUIC 目标提供
仅由受控 SOCKS 代理识别的文档地址映射，后端仍为本机受控服务。校准和直连对照保持原地址，
代理只能访问已声明的本轮目标。这是非本地目标身份的受控实验，不能称作公网出口或公网性能实证。

学习验收须记录真实生产上报的接收/拒绝原因，独立解码 Core 原始 protobuf，并将冷连接的事实、
新签发目标代际以及下一条实际 TUN 连接的计划对应起来。局域网对照应保持不学习；QUIC 请求即使
在客户端完成了 TLS/HTTP，Core 被动证据也只能保留 `bidirectional`。客户端、原生流量计数、代理
和源站应分别保留计数。服务端去重后的成功回执不证明没有重复转发；发现重复数据包时保留原始证据，
将学习结果与无重放验收分别判定，不能用之后一次正常复测覆盖异常。

## 4. 制品身份

每个 Android 候选至少记录：

- canonical source SHA-256 和输入集合；
- AAR ABI、variant、bytes 和 SHA-256；
- App APK/Test APK bytes 和 SHA-256；
- package、version、minSdk、targetSdk、签名和 native ABI；
- fixture SHA-256（如果设备门禁使用）；
- 构建命令、退出码和时间。

APK hash 不同就是不同候选。相同源码产生不同 APK 时，真机证据也不能自动互转。

## 5. 真机证据

真机 Gate 还必须绑定：

- 显式 `ANDROID_SERIAL`；
- physical/emulator 类型、API、ABI、manufacturer/model、build fingerprint；
- kernel boot ID；
- 安装前后 APK 字节；
- 测试开始/结束时间、阶段结果和最终清理状态。
- 对用户旅程有影响时，记录语言、窗口/方向、字体缩放和系统辅助设置。

### L4a 最低内容

- 系统 VPN/TUN owner；
- Mihomo runtime 和 committed physical route；
- DNS 与至少一条真实业务流量；
- Stop→Start、网络丢失/恢复或明确不在验证范围；
- 另一 VPN App 抢占权限后，NetPilot 在有界时间内退出 `stopping`，无残留 TUN/Service/native owner，
  再次启动进入正常系统授权流程；
- 活跃 upload-only 显示为“等待响应”；已关闭 TCP upload-only 只能作为可疑尝试，明确 UDP
  upload-only 不得仅凭字节方向判为故障；重复尝试应按次数和涉及目标解释，最近关闭连接不得在保留
  窗口内伪装为活跃；
- OP117 连接观察若推进 Core StateVersion，随后 OP123 必须使用覆盖该回执的运行快照，不得循环重试
  已知过期的规划上下文；规划期间的并发版本推进必须在安装 Snapshot/启动探测前有界刷新并重做纯
  规划，且只允许明确的 typed StateVersion conflict 进入该重试；
- 最终 Stopped、无遗留 Service/VPN transport。

### L4b 最低内容

- 系统文件选择器；
- 导入预览取消与确认；
- 重复配置和命名语义；
- VPN 确认取消/重试/同意；
- 当前任务导航、连接/断开、真实访问和诊断导出；
- 设置内语言切换、已交付主题、语义状态、紧凑布局和默认字号适配；
- 清理只作用于该次运行拥有的 App/Test/文档对象。

### 真机资源与耗电证据

连接资源验收必须把首次安装/升级后的冷启动与已完成一次性准备后的稳定运行分开，不能把两者混成
一个可互换的 RSS 或 CPU 结论。Flutter Debug 首次启动可能根据私有 `res_timestamp-*` 标记提取
`kernel_blob.bin`、`vm_snapshot_data` 和 `isolate_snapshot_data`；该行为属于真实的首次启动成本，
但不能直接代表稳定连接空闲，更不能外推到签名 Release。

- 冷启动样本在启动前后记录同一安装工件的资源标记、进程身份、总 RSS、`RssAnon`、`RssFile`、
  `RssShmem`、swap、线程和 FD；资源标记变化或实际提取发生时标为
  `cold_after_install_or_upgrade_resource_extraction`。
- 稳定样本须在启动前已经存在与当前工件一致的资源标记，启动后标记不变，标为
  `steady_existing_flutter_resources`。它仍须使用正常 UI 启停、同一进程/UI 会话/TUN/网络，窗口内
  不做 ADB 轮询、探测或 instrumentation。
- 每个冻结预算明确要求其中一种模式；机器验证发现模式不同必须失败，不能在看到结果后把冷样本
  改称稳定样本，或用后续暖运行覆盖首次失败。若交付范围包含升级，两种模式都是 V7 的独立证据，
  必须分别记录预算、波动、清理和适用范围。
- 端点总 RSS 超限时保留原失败，并优先保存内核分项、启动阶段端点和一次性资源事实。后续诊断可用于
  归因，但不计入冻结样本，也不能在缺少原失败分项时声称独占因果。
- TUN 启动后的主动内存归还只能发生在 listener 成功发布后、Host 发布 Running 前；失败或重复启动
  不得触发。候选须同时记录从正常 UI 点击到 TUN 出现、到连接态 UI 确认的耗时，按安装前冻结的
  上限验收；RSS 下降不能掩盖启动变慢、连接能力退化或清理失败。读取完整 `smaps` 会触碰冷页，
  只能用于独立诊断，不能作为冻结资源样本或精确总量归因。
- 充电条件的 CPU/RSS/线程/FD 只证明对应资源窗口；正常供电耗电、内核唤醒、普通浏览、持续下载、
  故障发现与恢复成本仍分别验收。减少必要观测或关闭恢复能力取得的数字不通过。

## 6. 私有测试输入

真实 YAML 不属于仓库。设备 Gate 必须显式设置：

```bash
NETPILOT_PRIVATE_YAML=/absolute/path/profile.yaml
```

要求：

- 文件位于 `.gitignore` 覆盖的私有位置或仓库外；
- 只把单个文件复制到 generated androidTest assets；
- 未设置变量时 androidTest APK 不包含它；
- 生产 App APK 永远不包含它；
- 日志只记录 byte count/hash，不打印内容；
- 设备文件与 host fixture 逐字节绑定。

## 7. Preview 当前缺口

- 并非每个最新候选都完成同工件 L4a/L4b；
- API/OEM/蜂窝/Doze/重启/升级矩阵不全面；
- IPv6、Private DNS、QUIC、复杂 provider 和长期资源测试不全面；
- GPL 与已知 notices 已进入 APK contract；正式签名、可重复构建、完整 SBOM，以及 GitHub Releases 的正式隐私与支持资料仍未闭合。

因此任何对外说明都必须使用“Preview”“测试覆盖仍不全面”，并避免“稳定”“全面兼容”“生产可用”。

## 8. 结果记录

单次证据写入 CI artifact 或本地忽略目录，不追加到当前设计文档。至少记录：

```text
status=passed|failed|blocked|not_run
source_sha256=...
artifact_sha256=...
device_identity=...
started_at=...
finished_at=...
exit_code=...
remaining_gaps=...
```

发布状态统一在[当前能力审计](current-capability-audit.md)维护。

## 9. 日常配置功能的独立 Android 验证

以下命令需要已选定且记录 hash 的同源码 Debug App APK、androidTest APK，以及已授权的实体设备。
先设置 `ANDROID_SERIAL`、`NETPILOT_DEBUG_APK`、`NETPILOT_TEST_APK` 和本次独占的 `NETPILOT_EVIDENCE_DIR`。
预先创建权限 700 的证据目录；每个 `quiet-*` 子目录须是本轮新路径，不能复用旧检查结果。
调用者先 `source scripts/env.sh`，设备阶段在同一 Android SDK resource lock 内串行执行。
不要把带有清空/卸载准备步骤的其它设备门禁夹在升级前后快照之间。仪器结果只证明该次运行实际覆盖
的设备与工件；没有相应参数时，升级、按应用范围及选路对照测试在 broad suite 中跳过。

Android 10 的 [AOSP instrumentation 路径](https://raw.githubusercontent.com/aosp-mirror/platform_frameworks_base/android10-release/services/core/java/com/android/server/am/ActivityManagerService.java)
会在启动和结束时 force-stop 目标包；测试方法本身只读不表示这条启动链只读。首次 typed preflight
不能追溯证明原连接早已停止。每次 `am instrument` 前先做纯系统缺席检查：无活动 instrumentation、
无目标进程/Service，当前网络没有 VPN；未知格式或状态拒绝继续，不通过强停制造前提。
下列检查只是当时的系统快照，操作者仍须维持持续独占、无人工并发操作的已停止窗口。

工作负载失败、清理失败或 instrumentation 终态不明时，保留首个失败、原输出与本轮私有 manifest，
不得另起第二轮 instrumentation 或调用会 force-stop 的 `capture()` 补做清理。
`android_instrumentation_quiet.py diagnostic` 仅以 `run-as tar` 留存现场；活进程下的 TAR 可能不一致，
只能用于诊断，不能作为 coherent retention、严格保留通过或新的基线。

### 增强控制面暂时忙 / Transient enhancement control contention

仅真实控制面mutex竞争使用typed busy，二进制控制协议报告UNAVAILABLE/retryable；nil、取消、
无效来源、到期或原生prepare失败不靠同名错误文字猜成busy。竞争期间不进入prepare/drain/
install/clear，不更改原collection、授权或期限。Host沿用现有有界控制面退避，每次重新读取
当前Core/network来源；这不是重新发送HTTP/TLS/其它业务，也不延长业务或授权预算。
回归分别证明真实mutex围栏、公开二进制hook无成功payload、JVM实际Host调度与fresh-read/
Stop取消，及对应Native真实组合。不同层级不得互代，历史单次组合失败不因后续通过被改判。

### 保留数据升级 / Retained-data upgrade

Release 覆盖升级前，可在指定设备只读核对 APK 配对。两份 APK 都须通过固定签名校验，使用同一应用 ID，
候选的 `versionCode` 必须更高，设备上的 APK 字节必须与基线匹配。

```bash
python3 scripts/assert_android_release_upgrade.py --serial "$ANDROID_SERIAL" \
  --base-apk "$NETPILOT_BASE_RELEASE_APK" --candidate-apk "$NETPILOT_CANDIDATE_RELEASE_APK" \
  --expected-cert-sha256 "$NETPILOT_ANDROID_CERT_SHA256"
```

安装、冷启动、配置和生效授权回读需要独立验收。下面的原始私有数据快照流程使用 Debug APK。

```bash
set -euo pipefail
python3 scripts/android_instrumentation_quiet.py assert --adb "$(command -v adb)" \
  --serial "${ANDROID_SERIAL:?}" --out "${NETPILOT_EVIDENCE_DIR:?}/quiet-before-upgrade"
python3 scripts/android_upgrade_retention.py capture --serial "${ANDROID_SERIAL:?}" \
  --out "${NETPILOT_EVIDENCE_DIR:?}/upgrade-before.json"
adb -s "$ANDROID_SERIAL" install -r "${NETPILOT_DEBUG_APK:?}"
adb -s "$ANDROID_SERIAL" install -r -t "${NETPILOT_TEST_APK:?}"
python3 scripts/android_instrumentation_quiet.py assert --adb "$(command -v adb)" \
  --serial "$ANDROID_SERIAL" --out "$NETPILOT_EVIDENCE_DIR/quiet-before-upgrade-initialize"
adb -s "$ANDROID_SERIAL" shell am instrument -w -r \
  -e class app.netpilot.android.AndroidUpgradeRetentionInstrumentedTest \
  -e netpilotRetainedUpgrade true \
  app.netpilot.android.test/androidx.test.runner.AndroidJUnitRunner
python3 scripts/android_upgrade_retention.py verify --serial "$ANDROID_SERIAL" \
  --before "$NETPILOT_EVIDENCE_DIR/upgrade-before.json" --apk "$NETPILOT_DEBUG_APK" \
  --out "$NETPILOT_EVIDENCE_DIR/upgrade-after.json"
```

`capture`、`verify` 和 `verify-runtime` 都会先捕获设备数据；快照工具在 force-stop App 前独立
确认目标进程、Service 和本包 instrumentation 已缺席，再读取一致的 SQLite/WAL/内容 blob。
这不是只读运行状态查询；它不清空、安装或恢复数据，也不关闭无关 VPN。它核对新旧
APK 确实不同、安装工件恰好匹配、Core 与 Host lineage、配置/规则/订阅/历史/App 范围、UI 偏好
和已完成的路由策略迁移凭据保留，且内容引用对应实际 blob。仪器测试必须完成 Activity/Service
使用的整个 Host 启动流程；仅完成 Core 初始化或安装后读取数据库不能证明升级可用。
运行能力版本标记变化不得删除 Host 数据库或 SQLite 日志；旧运行配置在原生执行前必须重新通过
当前 Core/Host 编译校验，不兼容时保留状态并拒绝执行。输出仅为 hash、数量和版本。`run-as` 仅适用于 Debug；该链不是正式签名
Release 升级证明。先完成升级快照比较，再运行会产生新配置/运行证据的其它仪器测试。

升级保留与长期运行的有界历史压缩分开验收。升级前基线、成功初始化后立即运行的严格保留门禁
仍保护所有原身份/内容；不能用运行后的新基线覆盖一次失败。后续业务旅程会产生 Host 命令，可能
触发已有容量压缩，这不等于用户配置、草稿、订阅或业务历史可以删除，也不要求操作回执永久无界保存。
若旅程后有旧回执消失，保留严格门禁原失败，并独立核对原始已终结/无 pin 的完整最老前缀、父子
闭合、未重绑的身份及精确两个淘汰边界；只有数量或 floor 前移不能证明合法压缩。未取得相应证据
前不声称该旅程的数据保留通过，不为测试关闭 GC、提高容量或放宽原执行/恢复约束。

2026-10-09 用户明确授权新的 v3 精确边界：仅当真实删除 CAS 的同一 SQLite 事务持久化逐项
hash-only witness，并经独立核验完整原终态 command/effect/manifest bundle、原完整行摘要、
实际无 pin、最老前缀/父子闭合、Host版本和两条floor链、真实物理数据库版本及验证窗口时，
新v3证据可以接受内部终态回执的合法有界压缩。配置、授权、草稿、业务历史与Core保护不放宽。
v2证据保持原严格判定，不从v3获得回溯例外；原a088/a074等FAIL不改判。缺失、部分、错误或
过期证据仍失败。逻辑platform_meta格式版本1不等于物理PRAGMA user_version12，不能互代。
当前witness原期限为7天，最多4096事件/8MiB/单事件1MiB，另有有限关键工作预算；期间保护
证据不得为腾位置消失，插入、删除或容量/时钟失败与原CAS同事务回滚，不新增后台维护任务。
原生Android SQLite测试及其导出的独立前后文件只能证明对应事务/协议，不能代替真实业务或
物理手机上的完整保留升级。新候选仍须同源工件、严格数据保护和原用户状态恢复。

### 按应用 VPN 范围 / Per-app VPN scope

```bash
set -euo pipefail
python3 scripts/android_instrumentation_quiet.py assert --adb "$(command -v adb)" \
  --serial "$ANDROID_SERIAL" --out "$NETPILOT_EVIDENCE_DIR/quiet-before-app-scope"
adb -s "$ANDROID_SERIAL" shell am instrument -w -r \
  -e class 'app.netpilot.android.AndroidAppVpnScopeInstrumentedTest#changingConnectedScopeRebuildsTunAndChangesActualUidCoverage' \
  -e netpilotAppScope true \
  app.netpilot.android.test/androidx.test.runner.AndroidJUnitRunner
```

前置条件：持续独占的已停止窗口、已知空 pending 槽、现有 active profile、已授予的系统 VPN 权限，
以及至少两个其它已安装应用 UID。原 active 必须是按更新时间降序、同秒 ID 升序的首项，以便删除
临时配置自然恢复选择。测试不停止原有用户 VPN，也不在结束时重新启动用户原配置。
测试复制当前 YAML 到自己拥有的临时配置，通过生产 typed Host 依次提交 ALL、INCLUDE、EXCLUDE；
读取确切已应用 artifact、真实 TUN generation 和当前 VPN netId 的 Android UID ranges，检查目标
App、对照 App 及引擎自身 UID 的覆盖。名单变更必须重建 TUN。只对本轮已确认 Start 游标的临时
会话 Stop，使用精确 catalog owner 删除自有配置，不通过 Activate 改写原配置更新时间。
无确认游标、后来 owner 或清理失败均保留失败，不猜测 Stop/Delete。完整协调链仍须有 fresh typed
STOPPED/空 pending 证明、同工件前后原始 TAR 和原严格保留核验；上述单次测试入口不能替代它们。
UID ranges 文本解析严格绑定 netId，未识别的 OEM/Android 格式不得当作通过。

### 同条件选路对照 / Routing comparison

androidTest APK 需按第 6 节编入确切私有 YAML，active profile 的内容 hash 必须与它相同。
`NETPILOT_COMPARISON_URLS` 是逗号分隔的 1–4 个 HTTPS 只读测试端点，内容不能包含凭据。

```bash
set -euo pipefail
fixture_sha256=$(sha256sum "${NETPILOT_PRIVATE_YAML:?}" | cut -d ' ' -f 1)
fixture_bytes=$(wc -c < "$NETPILOT_PRIVATE_YAML" | tr -d '[:space:]')
python3 scripts/android_instrumentation_quiet.py assert --adb "$(command -v adb)" \
  --serial "$ANDROID_SERIAL" --out "$NETPILOT_EVIDENCE_DIR/quiet-before-routing-comparison"
adb -s "$ANDROID_SERIAL" shell am instrument -w -r \
  -e class app.netpilot.android.AndroidAdaptiveRoutingComparisonInstrumentedTest \
  -e netpilotAdaptiveComparison true \
  -e netpilotLiveYamlSha256 "$fixture_sha256" -e netpilotLiveYamlBytes "$fixture_bytes" \
  -e netpilotComparisonUrls "${NETPILOT_COMPARISON_URLS:?}" \
  app.netpilot.android.test/androidx.test.runner.AndroidJUnitRunner
```

测试先用完全相同的 YAML 创建自己拥有的临时 Profile，固定 `smart-balanced-v1` version 2 的候选
路径、策略及其它运行参数；不复制用户 overlay、显式 App 范围或订阅。各轮通过生产 Host 提交
Core custom policy 的 `runtime_policy.enabled` 与 `dynamic_rules_enabled`，以当前 policy hash
及 Profile 内容 hash 作 CAS fence。Host 旧 `Start.smartRouting` 偏好全程保持原值，不能作为
当前已采用 Core 策略的实际开关。每轮必须同时验证 canonical optimization enabled、完整策略
参数、policy hash 与真实已应用 artifact 的开关及 hash；轮内 configuration revision 不得变化。

固定 ABBA 顺序为关闭、开启、开启、关闭；每轮每端点 3 次单次请求，无重试和重定向。记录成功/
失败、HTTP 状态、从请求到响应头及首字节的耗时、启动耗时、探测计数、实际 socket route 尝试数、
配置/工件/会话身份。跨轮 underlay networkHandle 与 DNS 必须一致，轮内网络 revision 与 physical
epoch 不得变化。运行统计仅引用确切会话/工件，最近 200 条观察/指标只作有界样本，不能宣称总尝试
数。临时 Profile 内保留自然学习/缓存状态，并记录其工件变化；这是标准策略副本的短时顺序
对照，不能外推为用户全部覆盖配置的效果，不能声称因果提升或长期省电。
访问全部失败或开启后更慢也是合法测量结果；设备/配置身份不成立则验收失败。真实能耗仍为未测。
最终恢复原 active Profile、Host 偏好及连接状态，只删除本次创建的临时 Profile，并断言原配置
revision、完整 routing policy（模式、template、hash）、原有 Profile 内容及 Host 偏好仍一致。
清理或保留断言失败即验收失败；完整结果报告只在全部清理成功后输出。

The ABBA arms use one temporary exact-YAML copy with fixed balanced-v2 policy settings and real
Core-owned optimization switches. Original user configuration is preserved, the original active
Profile and running/stopped state are restored, and the temporary Profile is deleted before the
complete comparison report is emitted.

### 支持与证据矩阵 / Support and evidence matrix

| 范围 | 工具能证明的内容 | 未由本门禁证明 |
| --- | --- | --- |
| 主机 JVM、Go、Flutter | typed 协议、CAS、迁移、artifact、名单和 UI 行为 | Android 系统实际接管流量 |
| 指定实体设备 Debug | 该候选上的保留升级、UID 范围和有界 ABBA 结果 | 其它 OEM/API、长时间网络切换、Doze/重启 |
| 正式签名 | `make release-signing-env` 验证现有 keystore 私钥、证书有效期、固定 SHA-256 和非 Debug 身份 | 未提供正式 key 时的正式签名发布或 Release 升级 |
| 按 App 范围 | 安装应用的整 App 纳入/绕过；最多 512 个 package | 按 App 分配不同出口、未安装 App 的实时流量 |

正式签名预检不输出密码、证书正文或 keystore 内容，不创建正式身份。缺少配置时记录 unavailable；
继续 Debug 验证不能把正式发布一栏改为 passed。

### 破坏性隔离设备门禁 / reset-only device gates

`android-notification-stop-process-death-gate.sh`、`android-native-runtime-process-death-gate.sh`、
`android-vpn-takeover-e2e-gate.sh` 和 `android-vpn-permission-e2e-gate.sh` 保留其完整清空数据、
权限场景和故障清理语义，仅能用于没有用户数据的专用测试设备。每次调用必须同时传入
`--serial SERIAL --destructive-test-device SERIAL`，两个 SERIAL 必须完全相同且各出现一次；
环境变量、自动选设备、`--skip-build`、`--already-installed` 或 `--already-reinstalled` 不构成
清空授权。缺少或错误的范围在 SDK 环境、EXIT trap、安装和设备操作之前拒绝；`--help` 不触设备。

专用设备上的 Make 封装也需要相同的设备选择与清空授权，并在安装和清空前校验两个值。

```bash
make android-connected-test-x64 ANDROID_SERIAL=emulator-5554 ANDROID_DESTRUCTIVE_TEST_DEVICE=emulator-5554
```

`android-verify.sh` 的连接测试或 `--live-yaml` 同样需要显式的 `--destructive-test-device SERIAL`。
可用 `--serial SERIAL` 选择现有专用设备。定时和手动 CI 使用 `--start-disposable-emulator emulator-5554`
启动本次创建的 AVD 并显式传入相同授权，发现其他已连接设备时停止。

需要保留配置和历史的参考手机应使用保留型验收。保留型生命周期验收必须另有原 Start/ref、完整 owner/cursor/artifact
及受控恢复链、当前设备身份和原前后数据证据。screen-off 不等于 Doze，进程 PID 更换不等于
证明 START_STICKY/JobScheduler 唤醒，源码或 JVM 检查也不等于同源真机生命周期通过。
