import 'dart:async';
import 'dart:ui' show FrameTiming;

import 'ui_session_diagnostics.dart';
import 'ui_session_reporter.dart';

typedef UiSessionPeriodicTimerFactory = Timer Function(
  Duration interval,
  void Function() callback,
);

class UiSessionCoordinator {
  UiSessionCoordinator({
    required this.diagnostics,
    required UiSessionReporter reporter,
    required UiSessionReportContext Function() context,
    Duration heartbeatInterval = uiHeartbeatInterval,
    UiSessionPeriodicTimerFactory? periodicTimerFactory,
    int Function()? nowMs,
  })  : _reporter = reporter,
        _context = context,
        _heartbeatInterval = heartbeatInterval,
        _periodicTimerFactory = periodicTimerFactory ??
            ((interval, callback) =>
                Timer.periodic(interval, (_) => callback())),
        _nowMs = nowMs ?? (() => DateTime.now().millisecondsSinceEpoch);

  final UiSessionDiagnostics diagnostics;
  final UiSessionReporter _reporter;
  final UiSessionReportContext Function() _context;
  final Duration _heartbeatInterval;
  final UiSessionPeriodicTimerFactory _periodicTimerFactory;
  final int Function() _nowMs;

  Timer? _heartbeatTimer;
  Future<void>? _activeHeartbeat;
  bool _heartbeatRequested = false;
  bool _lifecycleHeartbeatPending = false;
  int _lifecycleGeneration = 0;
  bool _disposed = false;

  bool get heartbeatActive => _heartbeatTimer != null;

  void startHeartbeat({bool sendImmediately = true}) {
    if (_disposed) {
      return;
    }
    _heartbeatRequested = true;
    if (_heartbeatTimer != null ||
        _lifecycleHeartbeatPending ||
        _context().lifecycle != 'resumed') {
      return;
    }
    _heartbeatTimer = _periodicTimerFactory(
      _heartbeatInterval,
      () => unawaited(sendHeartbeat()),
    );
    if (sendImmediately) {
      unawaited(sendHeartbeat());
    }
  }

  Future<void> sendHeartbeat({String reason = 'timer'}) {
    if (_disposed) {
      return Future<void>.value();
    }
    if (reason == 'lifecycle') {
      _heartbeatTimer?.cancel();
      _heartbeatTimer = null;
      _lifecycleHeartbeatPending = true;
      return _sendLifecycleHeartbeat(++_lifecycleGeneration);
    }
    if (_lifecycleHeartbeatPending || _context().lifecycle != 'resumed') {
      return Future<void>.value();
    }
    return _reportHeartbeat(reason);
  }

  Future<void> _sendLifecycleHeartbeat(int generation) async {
    // A final background notification must reach the native watchdog even if
    // the previous heartbeat is still in flight. Keep only the latest state.
    final active = _activeHeartbeat;
    if (active != null) {
      await active;
    }
    if (_disposed || generation != _lifecycleGeneration) {
      return;
    }
    diagnostics.resetHeartbeatSchedule();
    await _reportHeartbeat('lifecycle');
    if (_disposed || generation != _lifecycleGeneration) {
      return;
    }
    _lifecycleHeartbeatPending = false;
    if (_heartbeatRequested) {
      startHeartbeat(sendImmediately: false);
    }
  }

  Future<void> _reportHeartbeat(String reason) {
    final report =
        _reporter.reportHeartbeat(context: _context(), reason: reason);
    if (_activeHeartbeat != null) {
      // The reporter accounts for skipped diagnostic samples. Do not replace
      // the actual in-flight request with the immediately completed skip.
      return report;
    }
    final tracked = report.whenComplete(() => _activeHeartbeat = null);
    _activeHeartbeat = tracked;
    return tracked;
  }

  Future<void> sendSessionEnd({required String reason}) {
    final context = _context();
    return _reporter.reportSessionEnd(
      lifecycle: context.lifecycle,
      tunnelStatus: context.tunnelStatus,
      reason: reason,
    );
  }

  void recordFrameTimings(List<FrameTiming> timings) {
    final nowMs = _nowMs();
    for (final timing in timings) {
      recordFrameDurations(
        buildDuration: timing.buildDuration,
        rasterDuration: timing.rasterDuration,
        totalSpan: timing.totalSpan,
        nowMs: nowMs,
      );
    }
  }

  void recordFrameDurations({
    required Duration buildDuration,
    required Duration rasterDuration,
    required Duration totalSpan,
    required int nowMs,
  }) {
    diagnostics.recordFrameDurations(
      buildDuration: buildDuration,
      rasterDuration: rasterDuration,
      totalSpan: totalSpan,
      nowMs: nowMs,
    );
  }

  void recordPointerDown() {
    _sendInputHeartbeatIfNeeded(diagnostics.recordPointerDown(_nowMs()));
  }

  void recordPointerUp() {
    _sendInputHeartbeatIfNeeded(diagnostics.recordPointerUp(_nowMs()));
  }

  void recordPointerCancel() {
    _sendInputHeartbeatIfNeeded(diagnostics.recordPointerCancel(_nowMs()));
  }

  void dispose() {
    _disposed = true;
    _lifecycleGeneration++;
    _heartbeatRequested = false;
    _heartbeatTimer?.cancel();
    _heartbeatTimer = null;
  }

  void _sendInputHeartbeatIfNeeded(bool shouldSend) {
    if (shouldSend) {
      unawaited(sendHeartbeat(reason: 'input'));
    }
  }
}
