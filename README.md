<div align="center">
  <img src="docs/assets/logo.png" width="72" height="72" alt="NetPilot" />
  <h1>NetPilot</h1>
  <p>带智能选路的 Clash / Mihomo 客户端</p>

[English](README_EN.md) · [快速上手](#快速上手) · [选路怎么用](#只给-match-开启智能选路) · [文档](docs/README.md)

[![下载 Android ARM64 APK](https://img.shields.io/badge/Android_7.0%2B-ARM64_APK-1762F5?style=for-the-badge&logo=android&logoColor=white)](https://github.com/seanbao/netpilot/releases/latest)

</div>

[![折叠屏上查看所有线路，手机上对比 GitHub 这条连接原本和实际使用的节点](docs/assets/hero-zh.webp)](docs/assets/hero-zh.webp)

在应用里点开紫色线路，就能看到出口怎么变了。比如右图这次访问 GitHub，原本会走「东京 02」，实际走了「香港 01」。（示例数据）

## 为什么做 NetPilot？

打开一个国内应用，怎么有几条连接跑到美国去了？

翻回配置一看，这几条连接没匹配上前面的规则，最后都走了 `MATCH,日常代理`。而「日常代理」选的正好是美国节点。

可我更想知道，**这几条连接换成直连，真的会快一点吗？**

每次都要手动切节点、回到原应用再试一遍，挺麻烦的。况且打开页面快的线路，下载大文件未必快。家里用 Wi-Fi 试出来的结果，出了门也未必管用。

这就是我做 NetPilot 的原因。你告诉它哪些线路可以试，它记下每个网络上的响应时间和下载速度，给下次连接选路。没授权的连接照旧按你的规则走。

## 快速上手

NetPilot 还在 **Preview** 阶段。[GitHub Releases](https://github.com/seanbao/netpilot/releases/latest) 提供 Android 7.0 及以上的 ARM64 安装包。Ubuntu 和 Windows 目前需要[从源码构建](#从源码构建)。

1. 打开「配置 → 添加配置」，导入自己的 Clash / Mihomo 文件或 HTTPS 订阅。NetPilot 不提供节点和订阅。
2. 回到「连接」，启动 VPN，按 Android 提示确认。
3. 打开平时常用的应用，再回来看线路图。点开域名，就能看到匹配了哪条规则、走了哪个出口、收发了多少数据。

只想看看流量去了哪里，到这一步就够了。连接后遇到选路提示，可以选「暂按原配置」。

<details>
<summary>从旧版升级，或核对 APK 签名</summary>

更新时 VPN 可能短暂断开，请确认已重新连接。旧测试包如果签名不同，先将配置备份到应用外并检查文件，再卸载旧包。卸载会清除应用数据，明文备份请妥善保管。

包名为 `app.netpilot.android`。用 Android SDK 的 `apksigner verify --print-certs NetPilot.apk` 检查下载的文件，记得替换文件名。自 `v0.1.2` 起，公开包的签名证书 SHA-256 指纹如下。每个 APK 的文件摘要见对应发布说明。

```text
a0416229fe7ebc62964bc74c516f8c34ba8c705997be535e595f0af1e5a8e101
```

</details>

## 只给 MATCH 开启智能选路

假设配置里有一个「日常代理」组，两条规则都指向它。

```yaml
rules:
  - DOMAIN,work.example,日常代理
  - MATCH,日常代理
```

如果只想优化第二条，点「选择规则」，只勾选「其余流量」，也就是 `MATCH`。不用再给整个「日常代理」组授权。这样，`work.example` 照旧走组里的默认节点，其他没匹配上的连接才交给 NetPilot。

- **想让直连也参与比较**，保存前确认预览里有「代理 → 直连」。直连时，网站可能看到你的公网 IP。
- **只想在代理节点之间选**，到「配置 → 智能选路 → 换线授权」选择「仅组内优选」。
- **直连有时打不开**，如果最后一条是 `MATCH,DIRECT`，允许「直连 → 代理」，再选一个备用组。直连拨号失败时，备用节点可以接手这次连接。想少等一点，可以打开「并发回退」。符合条件的 HTTPS 连接能提前比较两条线路的握手。

保存后，回原应用重新访问。选路从下一条新连接开始生效。如果应用还在复用旧连接，看到的出口就不会变。

> [!IMPORTANT]
> [v0.1.2](https://github.com/seanbao/netpilot/releases/tag/v0.1.2) 有个已知问题。给规则和它使用的策略组同时授权，可能会跳过比较，直接沿用原出口。如果只想管 `MATCH`，这个版本只授权「其余流量」即可。
>
> 当前源码已修复。多项授权同时匹配时，优先使用精确目标的授权，其次是规则，最后是策略组。每次只用一份，权限不叠加。

## 线路图怎么看？

### 为什么选线是 0？

这个数字只算最近有多少条连接**实际换了出口**。比如 NetPilot 试过两条路，原来的更快，计数就不会增加。原规则本来就走直连，同样不算改选。

点「NetPilot 选线 0 → 查看选路依据」。线路图选中「全部」时，也可以从「实时流量 → 选路依据」打开最近的记录。

- **比较后保留**，这次比过线路，最后沿用了原出口。
- **沿用原路**，可能参考了历史评分。详情里的「含直连」只说明可选直连，是否实际竞速要看这条连接的记录。
- **暂缓试路**，同批已有其他连接先试，或当前线路响应快、换路收益还不明确。点开记录能看到原因。
- **依据未记录**，仅凭出口还判断不了哪条路更快。

先看概览中的「智能改选」。改走直连、改走代理分别统计，试路和备用接手另列。直连与代理的握手对照只计入两边实际参与的连接。展开后可查看上次交付的耗时差和各类试路的回包情况。本次究竟节省了多少时间，还需要同条件对照。

### 怎么判断换路有没有用？

在连接详情里，先看同一目标最近几次用了哪个出口、哪些路径真正参加了比较。再看目标记录里的历史耗时。两边都有足够的同阶段样本时，才会显示对照。握手先完成，页面仍可能加载慢。看到「双向收发」也只说明有数据回来，登录、支付或视频播放的结果还要在应用里确认。

### 我手动选了节点，还会自动换吗？

会，前提是这条连接在授权范围内。手动选的是组的默认节点。希望某个站点始终走指定节点，可以给它加一条固定出口规则。

### 国内网站一定会直连吗？

不一定。NetPilot 不靠内置域名名单、厂商或地区判断哪条路快。直连得先在允许范围内，还要有实际表现支持。点「访问」里的连接记录，可以看直连有没有参与这次比较。

### 第一次访问也能选路吗？

可以。同一网络上，至少四个不同注册域分别试过两条线路，且近期结果一致时，新目标有机会先用较快的线路。这项跨服务试用仅限已授权的 `MATCH`、有效的 Fake-IP 映射和 TCP 80 端口。30 秒内通常只试一次。首次试用及时收到完整回复，之后又有独立实测支持，才可能再试一次。切网、授权变化或出现反例时，旧判断会失效。

没有可用记录时，部分连接也能[并行建连](docs/plain-tcp-opening.md)。需要并发授权，备用线路还得证明建连成功。原路先准备好就继续用原路，应用请求只发一次。

### 试过直连，怎么下一条又走了代理？

一个页面常会同时打开好几条连接。先发出的请求可能还在走代理，后来的请求才试到直连。点开同一目标的两条记录，先对比端口、协议和选路依据，再看实际出口。已有的长连接会留在原路上。

一批请求都交给没测过的节点，选错一次就可能拖慢整个页面。NetPilot 会先让少数连接去试。每个目标要有自己的收发记录，才会沿用试出的快路。一次没收到数据，也不能断定网站出了问题。

### 视频加载慢，为什么没换到握手最快的节点？

握手快，只能说明连接建立得快。NetPilot 还会看第一块数据等了多久、后面的数据来得快不快。连续下载时，能持续传回数据的线路往往更合适。点开[选路说明](docs/smart-routing.md#握手快正文慢时怎么判断)查看比较条件。

### 只发了数据，收到 0 B，是出错了吗？

有些应用只发一条上报就结束了，单看 0 B 判断不了成败。原线路已有回包时，备选即使建连很快，也要有双向收发的记录才能靠这项优势排到前面。

如果页面确实打不开，在「访问」里找到目标，点「检查访问」，再回到原应用试一次。独立检查不会带上你的登录状态。

<details>
<summary>再看几张界面截图</summary>

| [线路图](docs/assets/feature-atlas-zh.webp) | [换线授权](docs/assets/feature-grants-zh.webp) |
| --- | --- |
| ![宽屏线路图](docs/assets/feature-atlas-zh.webp) | ![查看授权范围](docs/assets/feature-grants-zh.webp) |
| [检查访问](docs/assets/feature-check-zh.webp) | [系统诊断](docs/assets/feature-diag-zh.webp) |
| ![独立检查目标](docs/assets/feature-check-zh.webp) | ![查看诊断与比较结果](docs/assets/feature-diag-zh.webp) |

</details>

想知道什么时候会试另一条路、后台比较会多发哪些请求，可以看[智能选路指南](docs/smart-routing.md)和[隐私说明](PRIVACY.md)。Android 上的后台比较默认关闭。如果不想连接后自动访问测速地址，也可以在「设置」里关掉「连接后自动检查网络」（8364 起）。

## 从源码构建

只想跑一下命令行工具，装好 Go 和 Make，在仓库根目录执行这两条命令就行。

```bash
make build
bin/netpilot import fixtures/mihomo/basic.yaml
```

构建 Android 还需要 Flutter、Android SDK、NDK 和 Go Mobile。按[构建说明](SOURCE.md#简体中文)准备好环境后，在 Linux 上运行以下命令。

```bash
source scripts/env.sh
make android-go-toolchain
make apk
```

生成的是 ARM64 Debug 包，位于 `ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk`。签名发布、Ubuntu `amd64` 和 Windows `x64` 的打包步骤也在 [SOURCE.md](SOURCE.md)。

[平台与功能](docs/product-capabilities.md) · [系统架构](docs/architecture.md) · [Flutter 开发](ui/flutter/README.md) · [桥接协议](contracts/netpilot/v1/README.md) · [Mihomo 补丁](third_party/mihomo/NETPILOT_PATCH.md)

## 遇到问题

欢迎[开一个 Issue](https://github.com/seanbao/netpilot/issues)。如果是选路问题，写清楚你用的版本、当时的网络、预期走哪条路、最后走了哪条路，就很有帮助。请别贴订阅链接、节点密钥或完整连接记录。[如何整理诊断信息](docs/product-capabilities.md#反馈前检查)

[GPL-3.0-only](LICENSE) · [第三方开源声明](THIRD_PARTY_NOTICES.md)
