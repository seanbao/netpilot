import 'dart:async';

import 'package:flutter/material.dart';

import '../../app_strings.dart';
import '../../bridge/desktop_control_v1_transport.dart';
import '../../diagnostics/connection_readiness.dart';
import '../../home/home_controller.dart';
import '../../home/home_dialogs.dart';
import '../../home/home_page_presenter.dart';
import '../../profile/profile_name_presentation.dart';
import '../../widgets/tunnel_presentation.dart' show connectionStatusLabel;
import 'desktop_proxy_tile.dart' show DesktopProxyScope;
import 'desktop_window_channel.dart';

enum _DraftDecision { save, discard }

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
  bool _reviewingQuit = false;

  @override
  void initState() {
    super.initState();
    widget.window.listen(_action,
        onHandoffLimit: _handoffLimit, confirmExit: _confirmExit);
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
    final profile =
        profilePresentationName(state.workspace.profile?.sourceName ?? '');
    final usingTun = event != null &&
        (event.tunActive || (event.mixedProxy == null && event.tunEnabled));
    final detail = [
      status,
      if (profile.isNotEmpty) profile,
      if (event != null) usingTun ? 'TUN' : (t.isZh ? '代理' : 'Proxy'),
    ].join(' · ');
    final available =
        !_busy && !_quitting && !action.busy && !state.tunnelStatusUnconfirmed;
    return (
      statusLabel: 'NetPilot · $detail',
      tooltip: detail,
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
    if (action == 'tray_host_unknown') {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(
          content: Text(_strings.isZh
              ? '托盘未响应。再次关闭窗口以重试，或按 Ctrl+Q 退出。'
              : 'The system tray did not respond. Close the window to retry, or press Ctrl+Q to quit.')));
      return;
    }
    if (action == 'quit' || action == 'end_session') {
      if (action == 'quit' &&
          (widget.window.elevationPending || !await _confirmExit())) {
        return;
      }
      if (!mounted || _quitting) return;
      _quitting = true;
      _publish();
      await widget.window.quitApplication(endSession: action == 'end_session');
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

  void _handoffLimit(bool rejectedDrop) {
    if (!mounted) return;
    final zh = _strings.isZh;
    final message = rejectedDrop
        ? (zh
            ? '请每次最多拖入 16 个文件，路径总计不超过 64 KiB。'
            : 'Drop up to 16 files at a time, with paths totaling at most 64 KiB.')
        : (zh
            ? '最多可排队 16 个文件，已跳过多余文件。'
            : 'Up to 16 files can be queued. Extra files were skipped.');
    ScaffoldMessenger.of(context)
      ..clearSnackBars()
      ..showSnackBar(SnackBar(content: Text(message)));
  }

  Future<bool> _confirmExit() async {
    if (!mounted || _quitting || _reviewingQuit) return false;
    if (!widget.home.state.profileEditor.hasUnsavedChanges) return true;
    _reviewingQuit = true;
    try {
      return await _confirmDraftQuit();
    } finally {
      _reviewingQuit = false;
    }
  }

  Future<bool> _confirmDraftQuit() async {
    await widget.window.transport.showWindow();
    if (!mounted || _quitting) return false;
    final home = widget.home;
    final draft = home.contentController.text;
    final zh = _strings.isZh;
    final choice = await showDialog<_DraftDecision>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(zh ? '退出前保存配置草稿？' : 'Save profile draft before quitting?'),
        actions: [
          TextButton(
              onPressed: () => Navigator.pop(context),
              child: Text(_strings.cancel)),
          TextButton(
              onPressed: () => Navigator.pop(context, _DraftDecision.discard),
              child: Text(zh ? '丢弃' : 'Discard')),
          FilledButton(
              onPressed: () => Navigator.pop(context, _DraftDecision.save),
              child: Text(zh ? '保存' : 'Save')),
        ],
      ),
    );
    if (choice == null ||
        !mounted ||
        _quitting ||
        home.contentController.text != draft) {
      return false;
    }
    if (choice == _DraftDecision.discard) return true;
    await HomePagePresenter(controller: home, dialogs: HomeDialogs(context))
        .saveProfileDraft();
    return mounted && !home.state.profileEditor.hasUnsavedChanges;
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
