import 'package:flutter/material.dart';
import '../../bridge/control_v1_transport.dart' show writePlatformClipboardText;

import '../../app_strings.dart';
import '../../bridge/desktop_control_v1_transport.dart';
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
  return 'export http_proxy=$http https_proxy=$http all_proxy=$socks';
}

class DesktopProxyTile extends StatefulWidget {
  const DesktopProxyTile({super.key});

  @override
  State<DesktopProxyTile> createState() => _DesktopProxyTileState();
}

class _DesktopProxyTileState extends State<DesktopProxyTile> {
  bool _changing = false;

  void _feedback(String text) {
    if (!mounted) return;
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(text)));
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
        final address = event?.mixedProxy;
        final os =
            t.desktopPlatform == TargetPlatform.windows ? 'Windows' : 'GNOME';
        return ListTile(
          leading: const Icon(Icons.lan_outlined),
          title: Text(zh ? '本地 HTTP / SOCKS5 代理' : 'Local HTTP / SOCKS5 proxy'),
          subtitle: address == null || state.hasError
              ? Text(state.hasError
                  ? (zh ? '桌面服务连接失败' : 'Desktop service unavailable')
                  : (zh ? '连接后在此查看代理地址。' : 'Connect to see the proxy address.'))
              : Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  SelectableText(address),
                  Wrap(
                      crossAxisAlignment: WrapCrossAlignment.center,
                      spacing: 8,
                      children: [
                        Text(event!.systemProxyAvailable
                            ? (zh ? '$os 系统代理' : '$os system proxy')
                            : (zh
                                ? '$os 系统代理不可用'
                                : '$os system proxy unavailable')),
                        Switch(
                            value: event.systemProxyActive,
                            onChanged: !event.systemProxyAvailable || _changing
                                ? null
                                : (value) async {
                                    setState(() => _changing = true);
                                    try {
                                      await transport!
                                          .setSystemProxy(event, value);
                                    } catch (_) {
                                      _feedback(zh
                                          ? '系统代理设置失败'
                                          : 'Could not update system proxy');
                                    } finally {
                                      if (mounted) {
                                        setState(() => _changing = false);
                                      }
                                    }
                                  }),
                        TextButton.icon(
                            icon: const Icon(Icons.copy),
                            label: Text(zh ? '复制代理命令' : 'Copy proxy command'),
                            onPressed: () async {
                              try {
                                await writePlatformClipboardText(
                                    desktopProxyCommand(
                                        address, t.desktopPlatform!));
                                _feedback(
                                    zh ? '代理命令已复制' : 'Proxy command copied');
                              } catch (_) {
                                _feedback(
                                    zh ? '无法访问剪贴板' : 'Clipboard unavailable');
                              }
                            }),
                      ]),
                ]),
        );
      },
    );
  }
}
