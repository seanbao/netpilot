import 'dart:async';

import 'package:flutter/material.dart';

import '../../app_strings.dart';
import '../../bridge/desktop_control_v1_transport.dart';
import '../../diagnostics/connection_readiness.dart';
import '../../home/home_controller.dart';
import '../../home/home_dialogs.dart';
import '../../widgets/tunnel_presentation.dart' show connectionStatusLabel;
import 'desktop_proxy_tile.dart' show DesktopProxyScope;
import 'desktop_window_channel.dart';

/// Keeps the tray live even when GTK hides the window and stops drawing frames.
class DesktopTray extends StatefulWidget {
  const DesktopTray(
      {super.key,
      required this.window,
      required this.home,
      required this.buildHome});
  final DesktopWindowChannel window;
  final HomeController home;
  final Widget Function(VoidCallback quit) buildHome;

  @override
  State<DesktopTray> createState() => _DesktopTrayState();
}

class _DesktopTrayState extends State<DesktopTray> {
  DesktopProxyController? _host;
  StreamSubscription<DesktopProxySnapshot>? _events;
  DesktopTrayState? _published;
  late AppStrings _strings;
  bool _busy = false;
  bool _quitting = false;

  @override
  void initState() {
    super.initState();
    widget.window.listen(_action);
    widget.home.presentationChanges.addListener(_publish);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _strings = context.t;
    final host = context
        .dependOnInheritedWidgetOfExactType<DesktopProxyScope>()
        ?.transport;
    if (_host != host) {
      unawaited(_events?.cancel());
      _host = host;
      _events = host?.events.listen((_) => _snapshotChanged(),
          onError: (Object _) => _snapshotChanged());
    }
    _publish();
  }

  void _snapshotChanged() {
    if (!mounted) return;
    // The foreground already observes authority events in HomeController.
    if (widget.home.state.lifecycleState != 'resumed') {
      unawaited(widget.home.syncTunnelStatus(ensureFreshAfterActive: true));
    }
    _publish();
  }

  DesktopProxySnapshot? get _snapshot =>
      _host?.interruption == null ? _host?.latestSnapshot : null;

  TunnelActionState get _connection {
    final state = widget.home.state;
    return TunnelActionState(
      status: state.tunnelStatus,
      hasProfile: state.workspace.profile != null &&
          state.workspace.runtimeConfig != null,
      busy: state.operation.busy ||
          state.profileEditor.hasUnsavedChanges ||
          state.tunnelMutationBlocked,
      startInProgress: state.tunnelStartInProgress,
      stopInProgress: state.tunnelStopInProgress,
      failureResolutionInProgress: state.tunnelFailureResolutionInProgress,
    );
  }

  DesktopTrayState get _state {
    final t = _strings;
    final state = widget.home.state;
    final action = _connection;
    final status = connectionStatusLabel(t, state.tunnelStatus,
        preparing: action.isPreparingStart,
        stopInProgress: state.tunnelStopInProgress,
        statusReadUnconfirmed: state.tunnelStatusUnconfirmed);
    final event = _snapshot;
    final available =
        !_busy && !_quitting && !action.busy && !state.tunnelStatusUnconfirmed;
    return (
      statusLabel: 'NetPilot · $status',
      tooltip: status,
      showLabel: t.isZh ? '显示主窗口' : 'Show NetPilot',
      toggleConnectionLabel: action.isRunning ? t.disconnect : t.connect,
      toggleConnectionEnabled: available &&
          (action.isRunning
              ? action.canRunSecondaryAction
              : action.canStart && !action.hasCorruptSession),
      systemProxyLabel: t.isZh ? '系统代理' : 'System proxy',
      systemProxyChecked: event?.systemProxyActive == true,
      systemProxyEnabled: available &&
          event != null &&
          (event.restorePending ||
              (event.mixedProxy != null && event.systemProxyAvailable)),
      quitLabel: t.isZh ? '退出' : 'Quit',
      closeToTrayEnabled: !_quitting,
    );
  }

  void _publish() {
    if (!mounted) return;
    final next = _state;
    if (_published == next) return;
    _published = next;
    unawaited(widget.window.updateTrayState(next));
  }

  Future<void> _action(String action) async {
    if (!mounted || _quitting) return;
    if (action == 'quit') {
      _quitting = true;
      _publish();
      await widget.window.quitApplication();
      return;
    }
    final state = _state;
    final connection = action == 'toggle_connection';
    if (!(connection
        ? state.toggleConnectionEnabled
        : state.systemProxyEnabled)) {
      return;
    }
    _busy = true;
    _publish();
    try {
      if (connection) {
        if (_connection.isRunning) {
          await widget.home.stopTunnel();
        } else {
          await widget.home.startTunnel(
              tabIndexAfterStart: widget.home.state.route.index,
              confirmRecovery: HomeDialogs(context).confirmTunnelRecovery);
        }
      } else {
        final event = _snapshot!;
        try {
          await _host!.setSystemProxy(
              event, !event.restorePending && !event.systemProxyActive);
        } catch (_) {
          if (mounted) {
            ScaffoldMessenger.of(context).showSnackBar(SnackBar(
                content: Text(_strings.isZh
                    ? '系统代理设置失败'
                    : 'Could not update system proxy')));
          }
        }
      }
    } finally {
      _busy = false;
      _publish();
    }
  }

  @override
  void dispose() {
    widget.home.presentationChanges.removeListener(_publish);
    unawaited(_events?.cancel());
    super.dispose();
  }

  @override
  Widget build(BuildContext context) =>
      widget.buildHome(() => unawaited(_action('quit')));
}
