import 'dart:async';

import 'package:flutter/material.dart';
import '../../bridge/control_v1_transport.dart' show writePlatformClipboardText;

import '../../app/netpilot_theme.dart';
import '../../app_strings.dart';
import '../../design/experience_components.dart';
import '../../bridge/desktop_control_v1_transport.dart';
import '../../bridge/desktop_daemon_supervisor.dart' show DesktopTunReadiness;
import '../../bridge/models/tunnel_models.dart' show RuntimeNodeTrafficView;

class DesktopProxyScope extends InheritedWidget {
  const DesktopProxyScope(
      {super.key, required this.transport, required super.child});
  final DesktopProxyController transport;

  @override
  bool updateShouldNotify(DesktopProxyScope oldWidget) =>
      transport != oldWidget.transport;
}

class DesktopSessionTraffic extends StatelessWidget {
  const DesktopSessionTraffic(
      {super.key, required this.owner, required this.builder});
  final String? owner;
  final Widget Function(RuntimeNodeTrafficView?) builder;

  @override
  Widget build(BuildContext context) {
    final transport = context
        .dependOnInheritedWidgetOfExactType<DesktopProxyScope>()
        ?.transport;
    return StreamBuilder<DesktopProxySnapshot>(
        stream: transport?.events,
        initialData: transport?.latestSnapshot,
        builder: (_, snapshot) {
          final event = snapshot.data;
          return builder(
              !snapshot.hasError && owner != null && event?.owner == owner
                  ? event?.traffic
                  : null);
        });
  }
}

String desktopProxyCommand(String address, TargetPlatform platform) {
  final http = 'http://$address';
  final socks = 'socks5://$address';
  if (platform == TargetPlatform.windows) {
    return "\$env:HTTP_PROXY='$http'; \$env:HTTPS_PROXY='$http'; \$env:ALL_PROXY='$socks'";
  }
  return 'export http_proxy=$http https_proxy=$http all_proxy=$socks '
      'HTTP_PROXY=$http HTTPS_PROXY=$http ALL_PROXY=$socks';
}

class DesktopProxyTile extends StatefulWidget {
  const DesktopProxyTile({super.key});

  @override
  State<DesktopProxyTile> createState() => _DesktopProxyTileState();
}

class DesktopLaunchAtLoginTile extends StatefulWidget {
  const DesktopLaunchAtLoginTile({super.key});

  @override
  State<DesktopLaunchAtLoginTile> createState() =>
      _DesktopLaunchAtLoginTileState();
}

class _DesktopLaunchAtLoginTileState extends State<DesktopLaunchAtLoginTile> {
  DesktopProxyController? _host;
  bool? _enabled;
  bool _pending = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final host = context
        .dependOnInheritedWidgetOfExactType<DesktopProxyScope>()
        ?.transport;
    if (_host != host) {
      _host = host;
      _enabled = null;
      _pending = host != null;
      if (host != null) unawaited(_readback(host));
    }
  }

  Future<void> _readback(DesktopProxyController host, [bool? desired]) async {
    bool? observed;
    try {
      observed = desired == null
          ? await host.readLaunchAtLogin()
          : await host.setLaunchAtLogin(desired);
    } catch (_) {
      // An unknown OS value offers a fresh read before another toggle.
    }
    if (!mounted || host != _host) return;
    setState(() {
      _enabled = observed;
      _pending = false;
    });
  }

  void _request(DesktopProxyController host, [bool? desired]) {
    setState(() => _pending = true);
    unawaited(_readback(host, desired));
  }

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    final title = Text(zh ? '开机自启' : 'Launch at login');
    final host = _host;
    if (host != null && !_pending && _enabled == null) {
      return ListTile(
        title: title,
        subtitle:
            Text(zh ? '无法读取或更改自启设置' : 'Could not read or change this setting'),
        trailing: TextButton(
          onPressed: () => _request(host),
          child: Text(zh ? '重试' : 'Retry'),
        ),
      );
    }
    return SwitchListTile(
      dense: true,
      title: title,
      secondary: const ExperienceIconTile(Icons.power_settings_new, size: 32),
      value: _enabled ?? false,
      onChanged: host == null || _pending
          ? null
          : (enabled) => _request(host, enabled),
    );
  }
}

String _tunStatus(DesktopProxySnapshot event, bool zh) {
  if (event.tunActive) return zh ? '当前模式：TUN' : 'Mode: TUN';
  final readiness = switch (event.tunReadiness) {
    DesktopTunReadiness.ready => zh ? 'TUN 就绪' : 'TUN ready',
    DesktopTunReadiness.requiresElevation =>
      zh ? 'TUN 需管理员权限' : 'TUN requires elevation',
    DesktopTunReadiness.deviceUnavailable =>
      zh ? 'TUN 设备不可用' : 'TUN device unavailable',
    DesktopTunReadiness.driverUnavailable =>
      zh ? 'Wintun 驱动不可用' : 'Wintun driver unavailable',
    DesktopTunReadiness.unsupportedPlatform =>
      zh ? '系统不支持 TUN' : 'TUN unsupported on this OS',
    DesktopTunReadiness.unknown => zh ? 'TUN 状态未知' : 'TUN readiness unknown',
  };
  if (event.mixedProxy == null) return readiness;
  return zh ? '当前模式：本地代理 · $readiness' : 'Mode: Local proxy · $readiness';
}

const _linuxTunCommand =
    'sudo setcap cap_net_admin+ep /opt/netpilot/netpilot-desktopd';

String _tunElevationHint(bool zh, TargetPlatform? platform) =>
    platform == TargetPlatform.windows
        ? (zh
            ? '需要管理员权限以启用 Wintun 透明代理'
            : 'Run as Administrator to enable Wintun TUN mode')
        : _linuxTunCommand;

class _DesktopProxyTileState extends State<DesktopProxyTile> {
  bool _changing = false;

  void _feedback(String text) {
    if (!mounted) return;
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(text)));
  }

  Future<void> _setProxy(DesktopProxyController transport,
      DesktopProxySnapshot event, bool enabled) async {
    final zh = context.t.isZh;
    setState(() => _changing = true);
    try {
      await transport.setSystemProxy(event, enabled);
    } catch (_) {
      _feedback(zh ? '系统代理设置失败' : 'Could not update system proxy');
    } finally {
      if (mounted) setState(() => _changing = false);
    }
  }

  Future<void> _setTun(DesktopProxyController transport, bool enabled) async {
    final t = context.t;
    final zh = t.isZh;
    setState(() => _changing = true);
    try {
      await transport.setTunEnabled(enabled);
    } catch (error) {
      _feedback(switch (error) {
        DesktopTunException(reason: 'requires_elevation') =>
          _tunElevationHint(zh, t.desktopPlatform),
        DesktopTunException(reason: 'device_unavailable') =>
          zh ? 'TUN 设备不可用' : 'TUN device unavailable',
        DesktopTunException(reason: 'driver_unavailable') =>
          zh ? 'Wintun 驱动不可用' : 'Wintun driver unavailable',
        DesktopTunException(reason: 'unsupported_platform') =>
          zh ? '系统不支持 TUN' : 'TUN unsupported on this OS',
        DesktopTunException(reason: 'open_failed') => zh
            ? '无法打开 TUN 设备，本地代理仍在运行。'
            : 'Could not open the TUN device. The local proxy is still running.',
        DesktopTunException(reason: 'close_failed') => zh
            ? 'TUN 已停止，但清理出错。请检查系统网络设置。'
            : 'TUN stopped with a cleanup error. Check your network settings.',
        _ => zh ? '无法更改 TUN 模式' : 'Could not change TUN mode',
      });
    } finally {
      if (mounted) setState(() => _changing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final zh = t.isZh;
    final transport = context
        .dependOnInheritedWidgetOfExactType<DesktopProxyScope>()
        ?.transport;
    return StreamBuilder<DesktopProxySnapshot>(
      stream: transport?.events,
      initialData: transport?.latestSnapshot,
      builder: (_, state) {
        final event = state.data;
        final issue = transport?.interruption;
        final address =
            state.hasError || issue != null ? null : event?.mixedProxy;
        final colors = Theme.of(context).colorScheme;
        final styles = Theme.of(context).textTheme;
        final description = issue?.exhausted == true
            ? (zh ? '桌面服务已停止。请重试。' : 'Desktop service stopped. Please retry.')
            : issue != null || state.hasError
                ? (zh ? '正在重新连接桌面服务…' : 'Reconnecting to the desktop service…')
                : (zh ? '连接后在此查看代理地址。' : 'Connect to see the proxy address.');
        final info = Row(mainAxisSize: MainAxisSize.min, children: [
          const ExperienceIconTile(Icons.lan_outlined,
              tone: ExperienceTone.action),
          const SizedBox(width: NetPilotSpacing.sm),
          Flexible(
              child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(zh ? '本地 HTTP / SOCKS5 代理' : 'Local HTTP / SOCKS5 proxy',
                  style: styles.titleSmall),
              if (address == null)
                Text(description, style: styles.bodySmall)
              else
                SelectableText(address,
                    style: styles.bodySmall
                        ?.copyWith(color: colors.onSurfaceVariant)),
              if (event != null && issue == null && !state.hasError)
                Text(_tunStatus(event, zh), style: styles.bodySmall),
            ],
          )),
        ]);
        Widget? actions;
        if (issue?.exhausted == true) {
          actions = TextButton.icon(
              icon: const Icon(Icons.refresh),
              label: Text(zh ? '重试服务' : 'Retry service'),
              onPressed: () async {
                try {
                  await transport!.retryService();
                } catch (_) {
                  _feedback(
                      zh ? '桌面服务启动失败' : 'Could not start desktop service');
                }
              });
        } else if (event != null &&
            event.restorePending &&
            issue == null &&
            !state.hasError) {
          actions = TextButton.icon(
              icon: const Icon(Icons.restore),
              label: Text(zh ? '重试恢复系统代理' : 'Retry system proxy restore'),
              onPressed:
                  _changing ? null : () => _setProxy(transport!, event, false));
        } else if (address != null && event != null) {
          actions = Wrap(
            crossAxisAlignment: WrapCrossAlignment.center,
            spacing: NetPilotSpacing.sm,
            children: [
              MergeSemantics(
                  child: Row(mainAxisSize: MainAxisSize.min, children: [
                Flexible(
                    child: Text(
                        event.systemProxyAvailable
                            ? (zh ? '系统代理' : 'System proxy')
                            : (zh ? '系统代理不可用' : 'System proxy unavailable'),
                        style: styles.bodySmall)),
                const SizedBox(width: NetPilotSpacing.xxs),
                Switch(
                    key: const Key('desktop-system-proxy-toggle'),
                    value: event.systemProxyActive,
                    onChanged: !event.systemProxyAvailable || _changing
                        ? null
                        : (value) => _setProxy(transport!, event, value)),
              ])),
              TextButton.icon(
                  icon: const Icon(Icons.copy, size: 18),
                  label: Text(zh ? '复制代理命令' : 'Copy proxy command'),
                  onPressed: () async {
                    try {
                      await writePlatformClipboardText(
                          desktopProxyCommand(address, t.desktopPlatform!));
                      _feedback(zh ? '代理命令已复制' : 'Proxy command copied');
                    } catch (_) {
                      _feedback(zh ? '无法访问剪贴板' : 'Clipboard unavailable');
                    }
                  }),
            ],
          );
        }
        final controls = actions;
        return Padding(
          padding: const EdgeInsets.symmetric(
              horizontal: NetPilotSpacing.md, vertical: NetPilotSpacing.xs),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              LayoutBuilder(builder: (context, constraints) {
                if (controls == null) return info;
                final textScale =
                    MediaQuery.textScalerOf(context).scale(14) / 14;
                if (constraints.maxWidth >= 620 * textScale) {
                  return Row(children: [
                    Expanded(flex: 2, child: info),
                    const SizedBox(width: NetPilotSpacing.md),
                    Flexible(
                        flex: 3,
                        child: Align(
                            alignment: Alignment.centerRight, child: controls))
                  ]);
                }
                return Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      info,
                      const SizedBox(height: NetPilotSpacing.xxs),
                      controls
                    ]);
              }),
              if (event != null && issue == null && !state.hasError)
                Row(children: [
                  Expanded(
                      child: SwitchListTile(
                    key: const Key('desktop-tun-toggle'),
                    contentPadding: EdgeInsets.zero,
                    dense: true,
                    title: Text(zh ? 'TUN 透明代理' : 'TUN mode'),
                    subtitle: event.tunReadiness ==
                            DesktopTunReadiness.requiresElevation
                        ? Text(_tunElevationHint(zh, t.desktopPlatform))
                        : null,
                    value: event.tunEnabled,
                    onChanged: !_changing &&
                            (event.tunEnabled ||
                                event.tunReadiness == DesktopTunReadiness.ready)
                        ? (value) => _setTun(transport!, value)
                        : null,
                  )),
                  if (t.desktopPlatform == TargetPlatform.linux &&
                      event.tunReadiness ==
                          DesktopTunReadiness.requiresElevation)
                    IconButton(
                      key: const Key('desktop-tun-copy-command'),
                      tooltip:
                          zh ? '复制 TUN 授权命令' : 'Copy TUN permission command',
                      icon: const Icon(Icons.copy, size: 18),
                      onPressed: () async {
                        try {
                          await writePlatformClipboardText(_linuxTunCommand);
                          _feedback(zh
                              ? 'TUN 授权命令已复制'
                              : 'TUN permission command copied');
                        } catch (_) {
                          _feedback(zh ? '无法访问剪贴板' : 'Clipboard unavailable');
                        }
                      },
                    ),
                ]),
            ],
          ),
        );
      },
    );
  }
}
