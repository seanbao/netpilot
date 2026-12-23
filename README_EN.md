<div align="center">
  <img src="docs/assets/logo.png" width="72" height="72" alt="NetPilot" />
  <h1>NetPilot</h1>
  <p>A Clash / Mihomo client with a live route map and optional smart routing</p>

[中文](README.md) · [Quick start](#quick-start) · [Routing](#try-it-with-match) · [Docs](docs/README.md)

[![Download the Android ARM64 APK](https://img.shields.io/badge/Android_7.0%2B-ARM64_APK-1762F5?style=for-the-badge&logo=android&logoColor=white)](https://github.com/seanbao/netpilot/releases/latest)

</div>

[![NetPilot on a foldable and a phone, with the original and actual routes to GitHub side by side](docs/assets/hero-en.webp)](docs/assets/hero-en.webp)

Tap a purple line in the app to see what changed. In the example on the right, a connection to GitHub went through Hong Kong 01 instead of the usual Tokyo 02.

## Why NetPilot?

Why did my phone take a detour through the US to reach a local service?

My rules explained the detour. The connection fell through to `MATCH,Daily`, and the default node in Daily was in the US. But **would a direct connection have been faster?**

I could switch nodes and try again, but I'd have to keep doing it. The route that opens a page fastest can be slow for a big download. Switch from home Wi-Fi to mobile data and the answer can change again.

That's why I built NetPilot. You decide which routes it can try and which traffic to leave alone. It remembers response times and download speeds on each network and uses them to choose a route for the next connection.

## Quick Start

NetPilot is in **Preview**. Download the signed APK from [GitHub Releases](https://github.com/seanbao/netpilot/releases/latest) for Android 7.0 or later on ARM64. For Ubuntu and Windows, [build from source](#building-from-source).

1. Open **Setup → Add profile** and import your own Clash / Mihomo file or HTTPS subscription. NetPilot doesn't supply nodes or subscriptions.
2. Go to **Connect**, start the VPN and approve the Android prompt.
3. Use an app as you normally would. Back on the map, tap a destination to see the matching rule, the exit and how much data went each way.

If you just want to see where your traffic goes, you're done. Choose **Use original rules for now** when prompted about smart routing.

<details>
<summary>Upgrading or checking the APK signature</summary>

An update may interrupt the VPN. Check that it reconnects. If your old test build has a different signature, save your profiles outside the app and check the backups before uninstalling. Uninstalling erases app data. Keep the plaintext backups private.

The package name is `app.netpilot.android`. Run `apksigner verify --print-certs NetPilot.apk` with the actual filename. Public builds since `v0.1.2` use the certificate below. The SHA-256 hash of each APK file is listed in the release notes.

```text
a0416229fe7ebc62964bc74c516f8c34ba8c705997be535e595f0af1e5a8e101
```

</details>

## Try it with MATCH

Suppose you already have a proxy group called Daily and these two rules.

```yaml
rules:
  - DOMAIN,work.example,Daily
  - MATCH,Daily
```

Open **Choose rules** and select only **Remaining traffic**. That's `MATCH`. Leave the Daily group itself unchecked. Connections to `work.example` still use the group's default node, while NetPilot can try other paths for connections that reach the second rule.

- **To try a direct connection**, look for proxy → direct in the permission preview. A direct attempt can reveal your public IP to the destination.
- **To stick to proxy nodes**, choose **Original group only** in **Setup → Smart routing → Rerouting permissions**.
- **If direct connections sometimes fail** and the last rule is `MATCH,DIRECT`, allow direct → proxy and choose a backup group. If the direct dial fails, a backup can take over on that same connection. To reduce the wait, enable **Parallel fallback**. Eligible HTTPS connections can then start a second handshake before the first one times out.

Save your choices and revisit the destination. An open connection stays on its current path, so your app may need a new connection before you see a change.

> [!IMPORTANT]
> In [v0.1.2](https://github.com/seanbao/netpilot/releases/tag/v0.1.2), granting permission to both a rule and its group can cause NetPilot to skip the comparison. If you only want to optimize `MATCH`, grant permission to Remaining traffic alone.
>
> The current source fixes this. One permission applies per connection. An exact destination takes precedence over a rule, and a rule takes precedence over a group.

## Reading the map

### Why does Smart routes say 0?

It counts recent connections that actually changed exits. The original exit can win a comparison. The profile can also choose `DIRECT` on its own. Neither adds to the count.

Tap **Smart routes 0 → Review route choices**. With **All** selected on the map, you can also open **Traffic → Route choices** when recent connections have routing evidence.

- **Kept after testing** means NetPilot compared routes and kept the original exit.
- **Kept original** can reflect earlier measurements. If the details say **incl. direct**, direct was eligible. Look for a race result to see if it actually competed.
- **Deferred** means other connections are trying a route first or the evidence does not justify risking a responsive path. Open the record to see why.
- **No evidence** means the exit alone cannot tell you which path was faster.

The overview separates actual reroutes to direct or proxy from one-off trials and fallback. The TLS breakdown counts handshakes where both paths competed. Trials and fallbacks have separate reply counts. A gap measured on earlier visits tells you how those paths performed at the time. It cannot tell you how much time this request saved.

### If I pick a node, will NetPilot still switch?

It can, within the permissions you granted. Picking a node changes the group's default. Use a fixed exit rule when a site must always use a particular node.

### Will local sites always go direct?

No. NetPilot doesn't use built-in domain lists, app vendors or regions to rank routes. Direct has to be allowed, and the measurements matter. Look up the connection under **Access** to see whether direct took part in the comparison.

### Can a first visit benefit from recent comparisons?

Yes. If recent comparisons across at least four distinct registrable domains consistently favor the same path on this network, a new destination can try it first. This requires an authorized `MATCH` rule, a current Fake-IP mapping and TCP port 80. NetPilot normally limits these trials to one per 30 seconds. A second is possible only after the first delivers a prompt, complete response and a new independent comparison supports the same path. Network changes, permission changes or conflicting results invalidate the evidence.

Even without prior measurements, some connections can [try two TCP paths in parallel](docs/plain-tcp-opening.md) if you allow it and the alternate path can confirm connection setup. Only the selected path carries the application request.

### Did switching routes help?

Open a connection to see which paths competed and which exit carried recent traffic to that destination. The target history compares timings only when both paths have enough samples for the same stage. A quick handshake can still lead to a slow page. Two-way traffic alone cannot tell you whether an app completed a login or started playing a video.

### Why did a proxy carry a request after a direct trial?

A page can open several connections at once. Some may already be using the proxy when a later one tries direct. In **Access**, compare the port, protocol, route decision and actual exit for each connection. Existing connections keep their path.

A slow trial can hold up a whole page if every connection tries the same route at once. NetPilot starts with a few connections. Each destination needs its own measurements before it can keep the faster route. One missing reply alone doesn't establish a failure.

### Why doesn't a video always use the fastest handshake?

A quick handshake tells you how fast the connection opened. NetPilot also measures the wait for the first block and how quickly the next blocks arrive. For longer downloads, sustained delivery matters more. See [how NetPilot compares transfers](docs/smart-routing.md#握手快正文慢时怎么判断).

### I see bytes sent and 0 B received. Did something break?

Some apps send a report and close the connection. A zero byte count alone is inconclusive. Once the original path has received a reply, a faster TCP connection on another path needs two-way traffic before its dial time can give it a scoring advantage.

If the page won’t load, find the destination under **Access**, run **Check access**, then try again in the original app. The check doesn’t use your login session.

<details>
<summary>More screenshots</summary>

| [Route map](docs/assets/feature-atlas-en.webp) | [Rerouting permissions](docs/assets/feature-grants-en.webp) |
| --- | --- |
| ![Wide route map](docs/assets/feature-atlas-en.webp) | ![Review permissions](docs/assets/feature-grants-en.webp) |
| [Check access](docs/assets/feature-check-en.webp) | [System diagnostics](docs/assets/feature-diag-en.webp) |
| ![Independent destination check](docs/assets/feature-check-en.webp) | ![Diagnostics and comparison results](docs/assets/feature-diag-en.webp) |

</details>

Background comparison on Android is off by default. From build 8364 you can also turn off **Settings → Check network on connect** to stop automatic requests to the test URL. See the English section of [PRIVACY.md](PRIVACY.md) for network activity and the [routing guide](docs/smart-routing.md) for the full decision process in Chinese.

## Building from Source

With Go and Make installed, you can try the CLI from the repository root.

```bash
make build
bin/netpilot import fixtures/mihomo/basic.yaml
```

For Android builds on Linux, [set up Flutter, the Android SDK and NDK, and Go Mobile](SOURCE.md#english), then run these commands.

```bash
source scripts/env.sh
make android-go-toolchain
make apk
```

The ARM64 Debug APK is written to `ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk`. [SOURCE.md](SOURCE.md#english) also covers signed builds, Ubuntu `amd64` and Windows `x64`.

[Platform support](docs/product-capabilities.md) · [Architecture](docs/architecture.md) · [Flutter development](ui/flutter/README.md) · [Bridge protocol](contracts/netpilot/v1/README.md) · [Mihomo patches](third_party/mihomo/NETPILOT_PATCH.md)

## Reporting an issue

If a route surprised you, [open an issue](https://github.com/seanbao/netpilot/issues). Include your version, the network you were on, the route you expected and the one you saw. Keep subscription links, credentials and full connection records private.

[GPL-3.0-only](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
