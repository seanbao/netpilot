import 'dart:async';
import 'dart:io';
import 'dart:ui' show AppExitResponse;

import 'package:flutter/material.dart';

import '../../app/netpilot_app.dart';
import '../../app_strings.dart';
import '../../bridge/control_v1_client.dart';
import '../../bridge/desktop_control_v1_transport.dart';
import '../../bridge/desktop_daemon_supervisor.dart';
import '../../bridge/factory.dart';
import '../../bridge/models.dart';
import 'desktop_file_dialog.dart';
import 'desktop_proxy_tile.dart';
import 'desktop_window_channel.dart';

class DesktopNetPilotApp extends StatefulWidget {
  const DesktopNetPilotApp(
      {super.key,
      this.systemProxy = false,
      this.enableTun = false,
      this.resumeSession = false});
  final bool systemProxy;
  final bool enableTun;
  final bool resumeSession;

  @override
  State<DesktopNetPilotApp> createState() => _DesktopNetPilotAppState();
}

class _DesktopNetPilotAppState extends State<DesktopNetPilotApp> {
  final _navigator = GlobalKey<NavigatorState>();
  late final _transport = DesktopControlV1Transport(DesktopDaemonSupervisor(
      systemProxy: widget.systemProxy,
      privilegedTun: widget.enableTun,
      resumeSession: widget.resumeSession));
  late final _window = DesktopWindowChannel(
      beforeQuit: _transport.dispose,
      beforeEndSession: _transport.endSession,
      onPowerResume: _transport.notifyPowerResume,
      elevationOwner: () {
        final snapshot = _transport.latestSnapshot;
        if (snapshot == null ||
            (snapshot.mixedProxy == null) != (snapshot.owner == null)) {
          throw StateError('Cannot verify the current desktop session');
        }
        return snapshot.owner;
      },
      prepareElevation: _transport.prepareElevation);
  StreamSubscription<DesktopProxySnapshot>? _startupTun;
  late final _binding = _transport.hostBinding;
  late final _bridge = createNetPilotBridge(
    hostBinding: _binding,
    controlV1Client: _DesktopClient(
        hostBinding: _binding, files: DesktopFileDialogs(_navigator)),
    tunnelAuthorityChanges: _transport.tunnelAuthorityChanges,
  );
  late final AppLifecycleListener _lifecycle;

  @override
  void initState() {
    super.initState();
    if (widget.enableTun) {
      _startupTun = enableDesktopTunWhenReady(_transport, () {
        final context = _navigator.currentContext;
        if (context == null) return;
        ScaffoldMessenger.maybeOf(context)?.showSnackBar(SnackBar(
            content: Text(
                context.t.isZh ? '无法启用 TUN 模式' : 'Could not enable TUN mode')));
      });
    }
    _lifecycle = AppLifecycleListener(
        onExitRequested: () async {
          unawaited(_window.requestQuit());
          return AppExitResponse.cancel;
        },
        onDetach: () => unawaited(_transport.dispose()));
  }

  @override
  void dispose() {
    unawaited(_startupTun?.cancel());
    _lifecycle.dispose();
    _window.dispose();
    unawaited(_transport.dispose());
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => DesktopProxyScope(
        transport: _transport,
        window: _window,
        child: NetPilotApp(
            bridge: _bridge,
            desktopWindow: _window,
            navigatorKey: _navigator,
            desktopPlatform: Platform.isWindows
                ? TargetPlatform.windows
                : TargetPlatform.linux),
      );
}

StreamSubscription<DesktopProxySnapshot> enableDesktopTunWhenReady(
    DesktopProxyController host, VoidCallback onFailure) {
  return host.events
      .where((s) => s.tunReadiness == DesktopTunReadiness.ready)
      .take(1)
      .listen((snapshot) async {
    if (!snapshot.tunEnabled) {
      try {
        await host.setTunEnabled(true);
      } catch (_) {
        onFailure();
      }
    }
  }, onError: (Object _) {
    // The supervisor may reconnect before the first authoritative snapshot.
  });
}

class _DesktopClient extends NetPilotControlV1Client {
  _DesktopClient({required super.hostBinding, required this.files});
  final DesktopFileDialogs files;

  @override
  Future<PickedProfileView?> pickProfileFile() async {
    final doc = await files.pick();
    if (doc == null) return null;
    return PickedProfileView(
        sourceName: doc.name,
        contentLease: await putProfileContent(doc.content));
  }

  @override
  Future<ExportDiagnosticsResultView> exportDiagnostics(String text,
      {required String fileName}) async {
    final file = await files.save(fileName, text);
    return ExportDiagnosticsResultView(
        exported: file != null,
        fileName: file?.uri.pathSegments.last ?? fileName,
        uri: file?.absolute.uri.toString() ?? '');
  }
}
