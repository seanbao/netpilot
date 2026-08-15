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
  bool _disposed = false;

  bool get heartbeatActive => _heartbeatTimer != null;

  void startHeartbeat({bool sendImmediately = true}) {
    if (_disposed || _heartbeatTimer != null) {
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
    return _reporter.reportHeartbeat(context: _context(), reason: reason);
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
    _heartbeatTimer?.cancel();
    _heartbeatTimer = null;
  }

  void _sendInputHeartbeatIfNeeded(bool shouldSend) {
    if (shouldSend) {
      unawaited(sendHeartbeat(reason: 'input'));
    }
  }
}
