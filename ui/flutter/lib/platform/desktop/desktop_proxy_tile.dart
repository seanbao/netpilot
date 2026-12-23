import 'dart:async';

import 'package:flutter/material.dart';
import '../../bridge/control_v1_transport.dart'
    show writePlatformClipboardText, DesktopProtectedInstallRequired;

import '../../app/netpilot_theme.dart';
import '../../app_strings.dart';
import '../../design/experience_components.dart';
import '../../bridge/desktop_control_v1_transport.dart';
import '../../bridge/desktop_daemon_supervisor.dart'
    show DesktopTunReadiness, packagedLinuxDaemon;
import '../../bridge/models/tunnel_models.dart' show RuntimeNodeTrafficView;
import 'desktop_window_channel.dart';

class DesktopProxyScope extends InheritedWidget {
  const DesktopProxyScope(
      {super.key, required this.transport, this.window, required super.child});
  final DesktopProxyController transport;
  final DesktopWindowChannel? window;

  @override
  bool updateShouldNotify(DesktopProxyScope oldWidget) =>
      transport != oldWidget.transport || window != oldWidget.window;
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

enum DesktopProxyShell { powerShell, cmd, bash }

String desktopProxyCommand(String address, TargetPlatform platform,
    {DesktopProxyShell? shell}) {
  final http = 'http://$address';
  final socks = 'socks5://$address';
  switch (shell ??
      (platform == TargetPlatform.windows
          ? DesktopProxyShell.powerShell
          : DesktopProxyShell.bash)) {
    case DesktopProxyShell.powerShell:
      return "\$env:HTTP_PROXY='$http'; \$env:HTTPS_PROXY='$http'; \$env:ALL_PROXY='$socks'";
    case DesktopProxyShell.cmd:
      return 'set "HTTP_PROXY=$http" && set "HTTPS_PROXY=$http" && set "ALL_PROXY=$socks"';
    case DesktopProxyShell.bash:
      return 'export http_proxy=$http https_proxy=$http all_proxy=$socks '
          'HTTP_PROXY=$http HTTPS_PROXY=$http ALL_PROXY=$socks';
  }
}

class DesktopProxyTile extends StatefulWidget {
  const DesktopProxyTile({super.key});

  @override
  State<DesktopProxyTile> createState() => _DesktopProxyTileState();
}

class DesktopLaunchAtLoginTile extends StatelessWidget {
  const DesktopLaunchAtLoginTile({super.key});

  @override
  Widget build(BuildContext context) =>
      const _DesktopRegistrationTile(protocols: false);
}

class DesktopProtocolHandlersTile extends StatelessWidget {
  const DesktopProtocolHandlersTile({super.key});

  @override
  Widget build(BuildContext context) =>
      const _DesktopRegistrationTile(protocols: true);
}

class _DesktopRegistrationTile extends StatefulWidget {
  const _DesktopRegistrationTile({required this.protocols});
  final bool protocols;

  @override
  State<_DesktopRegistrationTile> createState() =>
      _DesktopRegistrationTileState();
}

class _DesktopRegistrationTileState extends State<_DesktopRegistrationTile> {
  DesktopProxyController? _host;
  bool? _enabled;
  DesktopProtocolStatus? _protocols;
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
      _protocols = null;
      _pending = host != null;
      if (host != null) unawaited(_readback(host));
    }
  }

  Future<void> _readback(DesktopProxyController host, [bool? desired]) async {
    bool? observed;
    DesktopProtocolStatus? protocols;
    try {
      if (widget.protocols) {
        protocols = desired == null
            ? await host.readProtocolHandlers()
            : await host.setProtocolHandlers(desired);
        observed = protocols.allOwned;
      } else {
        observed = desired == null
            ? await host.readLaunchAtLogin()
            : await host.setLaunchAtLogin(desired);
      }
    } catch (_) {
      // An unknown OS value offers a fresh read before another toggle.
    }
    if (!mounted || host != _host) return;
    setState(() {
      _enabled = observed;
      _protocols = protocols;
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
    final title = Text(widget.protocols
        ? (zh
            ? '注册 clash:// 与 netpilot:// 协议链接'
            : 'Register clash:// & netpilot:// links')
        : (zh ? '登录时启动' : 'Launch at login'));
    final host = _host;
    if (host != null && !_pending && _enabled == null) {
      return ListTile(
        title: title,
        subtitle: Text(zh
            ? (widget.protocols ? '无法读取或更改协议设置' : '无法读取或更改自启设置')
            : 'Could not read or change this setting'),
        trailing: TextButton(
          onPressed: () => _request(host),
          child: Text(zh ? '重试' : 'Retry'),
        ),
      );
    }
    final protocols = _protocols;
    String? detail;
    if (protocols != null && !protocols.allOwned) {
      final registered = <String>[], foreign = <String>[], machine = <String>[];
      for (final (name, state) in [
        ('netpilot://', protocols.netpilot),
        ('clash://', protocols.clash)
      ]) {
        if (state.foreign) {
          foreign.add(name);
        } else if (state.active) {
          if (state.machineOwned && !state.owned) {
            machine.add(name);
          } else {
            registered.add(name);
          }
        }
      }
      final parts = <String>[
        if (registered.isNotEmpty)
          zh
              ? '已注册 ${registered.join('、')}'
              : '${registered.join(', ')} registered',
        if (machine.isNotEmpty)
          zh
              ? '系统已注册 ${machine.join('、')}'
              : '${machine.join(', ')} registered system-wide',
      ];
      if (foreign.isNotEmpty) {
        final names = foreign.join(zh ? '、' : ', ');
        final conflict = zh
            ? '$names 由其他应用占用'
            : '$names ${foreign.length == 1 ? "is" : "are"} handled by another app';
        final prior = parts.join(zh ? '，' : ', ');
        detail = prior.isEmpty
            ? conflict
            : (zh ? '$prior（$conflict）' : '$prior ($conflict)');
        detail += zh
            ? '。如需切换，请打开 Windows 默认应用设置。'
            : '. To switch, open Windows Default Apps.';
      } else if (parts.isNotEmpty) {
        detail = parts.join(zh ? '，' : ', ');
      }
    }
    if (protocols != null && protocols.anyOwned && !protocols.allOwned) {
      return ListTile(
        title: title,
        subtitle:
            Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          if (detail != null) Text(detail),
          TextButton(
              onPressed:
                  host == null || _pending ? null : () => _request(host, false),
              child:
                  Text(zh ? '移除 NetPilot 协议注册' : 'Remove NetPilot handlers')),
        ]),
      );
    }
    return SwitchListTile(
      dense: true,
      title: title,
      subtitle: detail == null ? null : Text(detail),
      secondary: ExperienceIconTile(
          widget.protocols ? Icons.link : Icons.power_settings_new,
          size: 32),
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

String _tunElevationHint(bool zh, TargetPlatform? platform) {
  if (platform == TargetPlatform.windows) {
    return zh
        ? '请将 NetPilot 安装在受保护的 Program Files 目录，再以管理员身份重启以启用 Wintun 透明代理。'
        : 'Install NetPilot in a protected Program Files directory. Run as Administrator to enable Wintun TUN mode.';
  }
  return zh
      ? '本地代理可继续使用。安装 Ubuntu .deb 软件包后，可为当前用户启用 TUN。'
      : 'You can keep using the local proxy. Install the Ubuntu .deb package to enable TUN for this user.';
}

abstract class _ProxyActions<T extends StatefulWidget> extends State<T> {
  bool _changing = false;

  void _feedback(String text) {
    if (!mounted) return;
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(text)));
  }

  Future<void> _copy(String address,
      {DesktopProxyShell? shell, bool addressOnly = false}) async {
    final t = context.t;
    final transport =
        context.getInheritedWidgetOfExactType<DesktopProxyScope>()?.transport;
    if (transport?.interruption != null ||
        transport?.latestSnapshot?.mixedProxy != address) {
      _feedback(t.isZh ? '代理地址已变更，请重试' : 'Proxy address changed. Try again.');
      return;
    }
    try {
      await writePlatformClipboardText(addressOnly
          ? address
          : desktopProxyCommand(address, t.desktopPlatform!, shell: shell));
      _feedback(addressOnly
          ? (t.isZh ? '代理地址已复制' : 'Proxy address copied')
          : (t.isZh ? '代理命令已复制' : 'Proxy command copied'));
    } catch (_) {
      _feedback(t.isZh ? '无法访问剪贴板' : 'Clipboard unavailable');
    }
  }

  Future<void> _setProxy(DesktopProxyController transport,
      DesktopProxySnapshot event, bool enabled) async {
    if (_changing) return;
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
}

/// Keep the actual random listener port within reach while the map is open.
/// Use the daemon's owner-bound snapshot for every toggle, never the YAML port.
class DesktopProxyQuickActions extends StatefulWidget {
  const DesktopProxyQuickActions({super.key});

  @override
  State<DesktopProxyQuickActions> createState() =>
      _DesktopProxyQuickActionsState();
}

class _DesktopProxyQuickActionsState
    extends _ProxyActions<DesktopProxyQuickActions> {
  @override
  Widget build(BuildContext context) {
    final host = context
        .dependOnInheritedWidgetOfExactType<DesktopProxyScope>()
        ?.transport;
    if (host == null) return const SizedBox.shrink();
    final zh = context.t.isZh;
    final scale = MediaQuery.textScalerOf(context).scale(13) / 13;
    return StreamBuilder<DesktopProxySnapshot>(
      stream: host.events,
      initialData: host.latestSnapshot,
      builder: (context, state) {
        final event = state.data;
        final address = event?.mixedProxy;
        if (state.hasError ||
            host.interruption != null ||
            event == null ||
            event.owner == null ||
            address == null ||
            event.restorePending) {
          return const SizedBox.shrink();
        }
        final proxy = zh ? '系统代理' : 'System proxy';
        final copy = zh ? '复制代理地址' : 'Copy proxy address';
        return LayoutBuilder(builder: (context, box) {
          final available = box.maxWidth;
          // Keep the port legible. Drop the switch label before shortening
          // the address, and keep the full copy value in its tooltip.
          final canToggle = event.systemProxyAvailable && available >= 126;
          final space = available - (canToggle ? 78.0 : 6.0);
          final port = address
              .substring(address.lastIndexOf(':').clamp(0, address.length));
          final addressWidth = 48.0 + 8.5 * address.length * scale;
          final wantLabel =
              canToggle && space >= addressWidth + (zh ? 64 : 99) * scale;
          final visible = space >= addressWidth
              ? address
              : space >= 48 + 8.5 * port.length * scale
                  ? port
                  : null;
          return Row(mainAxisSize: MainAxisSize.min, children: [
            Flexible(
              child: TextButton(
                key: const Key('desktop-copy-endpoint'),
                onPressed: () => _copy(address, addressOnly: true),
                style: TextButton.styleFrom(
                  minimumSize: const Size(40, 36),
                  padding: const EdgeInsets.symmetric(horizontal: 10),
                  backgroundColor: Colors.white.withValues(alpha: .84),
                  side: const BorderSide(color: NetPilotTheme.graphBorder),
                  foregroundColor: NetPilotTheme.brand,
                ),
                child: Tooltip(
                  message: '$copy · HTTP / SOCKS5 · $address',
                  child: Row(mainAxisSize: MainAxisSize.min, children: [
                    if (visible != null) ...[
                      Flexible(
                          child: FittedBox(
                              fit: BoxFit.scaleDown,
                              child: Text(visible,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(
                                      fontSize: 13,
                                      fontWeight: FontWeight.w600,
                                      color: NetPilotTheme.graphInk,
                                      fontFeatures: [
                                        FontFeature.tabularFigures()
                                      ])))),
                      const SizedBox(width: 8),
                    ],
                    const Icon(Icons.copy_rounded, size: 16),
                  ]),
                ),
              ),
            ),
            if (canToggle) ...[
              const SizedBox(width: 10),
              Tooltip(
                message: proxy,
                child: MergeSemantics(
                  child: Row(mainAxisSize: MainAxisSize.min, children: [
                    if (wantLabel)
                      Text(proxy,
                          maxLines: 1,
                          style: const TextStyle(
                              fontSize: 13,
                              color: NetPilotTheme.graphMuted,
                              fontWeight: FontWeight.w600)),
                    Switch(
                      key: const Key('desktop-quick-system-proxy'),
                      value: event.systemProxyActive,
                      onChanged: _changing
                          ? null
                          : (value) => _setProxy(host, event, value),
                    ),
                  ]),
                ),
              ),
            ],
            const SizedBox(width: 6),
          ]);
        });
      },
    );
  }
}

class _DesktopProxyTileState extends _ProxyActions<DesktopProxyTile> {
  Future<void> _relaunch(DesktopWindowChannel window) async {
    final zh = context.t.isZh;
    setState(() => _changing = true);
    try {
      await window.relaunchElevated();
    } on DesktopProtectedInstallRequired {
      _feedback(_tunElevationHint(zh, TargetPlatform.windows));
    } catch (_) {
      _feedback(zh ? '无法以管理员身份重启' : 'Could not restart as Administrator');
    } finally {
      if (mounted) setState(() => _changing = false);
    }
  }

  Future<void> _grantTun(
      DesktopWindowChannel window, DesktopProxyController host) async {
    final zh = context.t.isZh;
    if (host.verifiedDaemonPath != packagedLinuxDaemon || _changing) return;
    setState(() => _changing = true);
    try {
      final granted = await window.grantTunPermission();
      if (!mounted) return;
      if (!granted) {
        _feedback(zh ? 'TUN 授权已取消' : 'TUN permission request cancelled');
        return;
      }
      ScaffoldMessenger.of(context)
        ..hideCurrentSnackBar()
        ..showSnackBar(SnackBar(
          content: Text(zh
              ? 'TUN 权限已授予。请退出并重新打开 NetPilot 以应用权限。'
              : 'TUN permission granted. Quit and reopen NetPilot to apply it.'),
          action: SnackBarAction(
              label: zh ? '退出' : 'Quit',
              onPressed: () => unawaited(window.requestQuit())),
        ));
    } catch (_) {
      _feedback(zh
          ? '未能为当前用户启用 TUN。可继续使用本地代理。'
          : 'Could not enable TUN for this user. You can keep using the local proxy.');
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
    final scope =
        context.dependOnInheritedWidgetOfExactType<DesktopProxyScope>();
    final transport = scope?.transport;
    final windows = t.desktopPlatform == TargetPlatform.windows;
    return StreamBuilder<DesktopProxySnapshot>(
      stream: transport?.events,
      initialData: transport?.latestSnapshot,
      builder: (_, state) {
        final event = state.data;
        final issue = transport?.interruption;
        final needsLinuxGrant = t.desktopPlatform == TargetPlatform.linux &&
            event?.tunReadiness == DesktopTunReadiness.requiresElevation &&
            issue == null &&
            !state.hasError;
        final address =
            state.hasError || issue != null ? null : event?.mixedProxy;
        final colors = Theme.of(context).colorScheme;
        final styles = Theme.of(context).textTheme;
        final description = issue?.reason is DesktopProtectedInstallRequired
            ? _tunElevationHint(zh, TargetPlatform.windows)
            : issue?.exhausted == true
                ? (zh
                    ? '桌面服务已停止。请重试。'
                    : 'Desktop service stopped. Please retry.')
                : issue != null || state.hasError
                    ? (zh
                        ? '正在重新连接桌面服务…'
                        : 'Reconnecting to the desktop service…')
                    : (zh
                        ? '连接后在此查看代理地址。'
                        : 'Connect to see the proxy address.');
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
                  onPressed: () => _copy(address)),
              if (windows)
                PopupMenuButton<DesktopProxyShell>(
                  key: const Key('desktop-proxy-shell'),
                  tooltip: zh ? '选择命令行' : 'Choose shell',
                  icon: const Icon(Icons.arrow_drop_down),
                  onSelected: (shell) => _copy(address, shell: shell),
                  itemBuilder: (_) => const [
                    PopupMenuItem(
                        value: DesktopProxyShell.powerShell,
                        child: Text('PowerShell')),
                    PopupMenuItem(
                        value: DesktopProxyShell.cmd, child: Text('CMD')),
                    PopupMenuItem(
                        value: DesktopProxyShell.bash,
                        child: Text('Bash / WSL')),
                  ],
                ),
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
                SwitchListTile(
                  key: const Key('desktop-tun-toggle'),
                  contentPadding: EdgeInsets.zero,
                  dense: true,
                  title: Text(zh ? 'TUN 透明代理' : 'TUN mode'),
                  value: event.tunEnabled,
                  onChanged: !_changing &&
                          (event.tunEnabled ||
                              event.tunReadiness == DesktopTunReadiness.ready)
                      ? (value) => _setTun(transport!, value)
                      : null,
                ),
              if (t.desktopPlatform == TargetPlatform.linux &&
                  event?.tunActive == true &&
                  event?.tunDnsWarning?.trim().isNotEmpty == true &&
                  issue == null &&
                  !state.hasError)
                Container(
                  key: const Key('desktop-tun-dns-warning'),
                  padding: const EdgeInsets.all(NetPilotSpacing.sm),
                  color: colors.errorContainer,
                  child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Icon(Icons.warning_amber_rounded,
                            size: 18, color: colors.onErrorContainer),
                        const SizedBox(width: NetPilotSpacing.sm),
                        Expanded(
                            child: Text(
                                zh
                                    ? 'systemd-resolved 未确认 TUN DNS 路由。查询仍可能使用系统 DNS。请确认已授予 NetPilot TUN 权限，或由管理员检查 TUN 接口的 DNS 设置。'
                                    : 'systemd-resolved did not confirm TUN DNS routing. Queries may still use your system DNS. Ensure NetPilot has TUN permission or ask an administrator to configure TUN DNS.',
                                style: styles.bodySmall?.copyWith(
                                    color: colors.onErrorContainer))),
                      ]),
                ),
              if (needsLinuxGrant)
                if (scope?.window != null &&
                    transport?.verifiedDaemonPath == packagedLinuxDaemon)
                  FutureBuilder<bool>(
                    future: scope!.window!.tunGrantAvailable,
                    builder: (_, result) {
                      if (result.connectionState != ConnectionState.done) {
                        return const SizedBox.shrink();
                      }
                      if (result.data != true) {
                        return Text(
                            zh
                                ? '本地代理可继续使用。请检查 Ubuntu 软件包及 Polkit 是否已安装。'
                                : 'You can keep using the local proxy. Check that the Ubuntu package and Polkit are installed.',
                            style: styles.bodySmall);
                      }
                      return TextButton.icon(
                        key: const Key('desktop-grant-tun'),
                        icon: const Icon(Icons.admin_panel_settings_outlined,
                            size: 18),
                        label: Text(
                            zh ? '为当前用户启用 TUN' : 'Allow TUN for this user'),
                        onPressed: _changing
                            ? null
                            : () => _grantTun(scope.window!, transport!),
                      );
                    },
                  )
                else
                  Text(_tunElevationHint(zh, t.desktopPlatform),
                      style: styles.bodySmall),
              if (windows &&
                  event?.tunReadiness ==
                      DesktopTunReadiness.requiresElevation &&
                  issue == null &&
                  !state.hasError)
                Wrap(
                    crossAxisAlignment: WrapCrossAlignment.center,
                    spacing: NetPilotSpacing.sm,
                    children: [
                      Text(_tunElevationHint(zh, t.desktopPlatform),
                          style: styles.bodySmall),
                      TextButton.icon(
                        key: const Key('desktop-tun-relaunch-admin'),
                        icon: const Icon(Icons.admin_panel_settings_outlined,
                            size: 18),
                        label: Text(zh ? '以管理员重启' : 'Restart as Administrator'),
                        onPressed: _changing || scope?.window == null
                            ? null
                            : () => _relaunch(scope!.window!),
                      )
                    ]),
            ],
          ),
        );
      },
    );
  }
}
