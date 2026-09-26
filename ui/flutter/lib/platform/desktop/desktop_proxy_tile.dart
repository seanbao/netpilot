import 'package:flutter/material.dart';

import '../../app_strings.dart';
import '../../bridge/desktop_control_v1_transport.dart';

class DesktopProxyScope extends InheritedWidget {
  const DesktopProxyScope(
      {super.key, required this.transport, required super.child});
  final DesktopControlV1Transport transport;

  @override
  bool updateShouldNotify(DesktopProxyScope oldWidget) =>
      transport != oldWidget.transport;
}

class DesktopProxyTile extends StatelessWidget {
  const DesktopProxyTile({super.key});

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
        final os =
            t.desktopPlatform == TargetPlatform.windows ? 'Windows' : 'GNOME';
        final address = event?.mixedProxy;
        return ListTile(
          leading: const Icon(Icons.lan_outlined),
          title: Text(zh ? '本地 HTTP / SOCKS5 代理' : 'Local HTTP / SOCKS5 proxy'),
          subtitle: SelectableText(state.hasError
              ? (zh
                  ? '桌面服务连接失败\n${state.error}'
                  : 'Desktop service unavailable\n${state.error}')
              : address == null
                  ? (zh ? '连接后在此查看代理地址。' : 'Connect to see the proxy address.')
                  : event!.systemProxyActive
                      ? (zh
                          ? '$address\n$os 系统代理已启用'
                          : '$address\n$os system proxy is active')
                      : (zh
                          ? '$address\n将应用的代理设为此地址。'
                          : '$address\nUse this address in your application’s proxy settings.')),
        );
      },
    );
  }
}
