# NetPilot Flutter 客户端

[中文首页](../../README.md) · [English](../../README_EN.md) · [文档导航](../../docs/README.md) · [工具链和打包](../../SOURCE.md)

本目录包含 **Preview** 客户端、Android 宿主，以及 Linux 和 Windows 的原生窗口。日常用法见[功能与平台差异](../../docs/product-capabilities.md)。

## 从界面找到实现

| 入口 | 代码位置 | 验证时关注 |
| --- | --- | --- |
| 连接 | [近期连接](lib/home/home_live_connections.dart) 和 [线路图](lib/home/home_route_atlas.dart) | 近期改选数与筛选列表一致。连接次数和目标数可能不同，原出口被保留时不计入改选 |
| 访问 | [目标证据页](lib/activity/target_evidence_page.dart) 和 [路径检查](lib/diagnostics/path_probe_state.dart) | 独立检查不携带原应用会话。区分手动检查、启动自检和真实应用流量 |
| 配置 | [授权详情](lib/rules/enhancement_grants_page.dart) 和 [规则选择](lib/rules/daily_rule_selection.dart) | 保存、运行时加载、实际采用是不同状态。撤销规则时，留意同一个组的独立授权 |
| 帮助 | [主题与导航](lib/help/netpilot_help_center.dart) 和 [中英文字符串](lib/app_strings.dart) | 帮助里的入口名称应能在相应设备上找到。用词覆盖原配置、权限边界和实际选路结果 |

Flutter 显示宿主与 Core 提供的状态，管理导航、表单和未提交的草稿。授权是否有效、候选资格和评分由 Core 与原生数据面核验。修改桥接读写模型前请阅读 [control.v1 契约](../../contracts/netpilot/v1/README.md)。Android VPN 或桌面代理的运行状态以相应宿主的回执为准。

## 开发与验证

以下命令从仓库根目录开始。安装工具链和准备依赖见 [SOURCE.md](../../SOURCE.md)。

```bash
source scripts/env.sh
cd ui/flutter
flutter pub get --enforce-lockfile
flutter analyze --no-pub lib test tool
flutter test --no-pub
```

修改帮助、选路或展示层时，在 `ui/flutter` 内也可单独运行这些测试。

```bash
flutter test --no-pub test/netpilot_help_center_test.dart test/app_strings_diagnostic_navigation_test.dart
flutter test --no-pub test/enhancement_grants_page_test.dart test/ordinary_traffic_setup_test.dart test/daily_rule_selection_test.dart
flutter test --no-pub test/home_traffic_overview_test.dart test/runtime_policy_panel_test.dart
flutter test --no-pub test/product_visual_golden_test.dart test/aerogrid_subpages_golden_test.dart
```

### 联调原生连接记录

`ordinary_target_observation_test.dart` 需要由本次源码生成的记录。只运行 Flutter 时，缺少记录会显式跳过该项。下面的 Linux 命令在独立网络中用回环端点产生 IPv4 和 IPv6 UDP 记录，随后检查 Flutter 是否能读取、验证并清除对应记录。

从仓库根目录运行。需要 Go 的 CGO 支持、C 编译器、`unshare` 和 `ip`，系统须允许非特权用户创建网络命名空间。

```bash
source scripts/env.sh
evidence_dir="$(mktemp -d)"
export NETPILOT_ORDINARY_NATIVE_HISTORY_DIR="$evidence_dir"
export NETPILOT_ORDINARY_TARGET_FIXTURE_DIR="$evidence_dir"
CGO_ENABLED=1 unshare -Urn bash -ec '
  ip link set lo up
  go test -race -count=1 -run "^TestOrdinaryNativeDirectUDPToCoreWholeHistory$" ./mobile/mihomo
'
(cd ui/flutter && flutter test --no-pub test/ordinary_target_observation_test.dart)
```

两个环境变量指向同一份临时记录，前者供 Go 写入，后者供 Flutter 读取。每次重跑请创建新目录。测试结束后可取消这两个环境变量并清理该临时目录。组件截图、回环测试和真机 VPN 验证分别记录，不能相互替代。

## 交付前检查

- 在仓库根目录运行 `make apk` 测试 Android ARM64 Debug 构建。发布签名由仓库外环境提供，详见 [Android 签名构建](../../SOURCE.md)。
- `assets/legal/` 内的 `LICENSE.txt`、`THIRD_PARTY_NOTICES.md`、`PRIVACY.md` 和 `SOURCE.md` 分别与根目录的 `LICENSE` 和另外三份同名文件逐字节对应。变更后同步两个位置，在仓库根目录运行 `python3 scripts/check_repository_hygiene.py`，再核验实际 APK。
- 只有专用测试设备才适合需要清空数据的测试。使用 `NETPILOT_PRIVATE_YAML` 时传入仓库外的绝对路径。个人配置、诊断导出与签名凭据均不得提交。
