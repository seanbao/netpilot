const uiHeartbeatInterval = Duration(seconds: 2);
const uiInputHeartbeatMinIntervalMs = 1000;
const uiSlowFrameThresholdMs = 120;
const uiFrozenFrameThresholdMs = 700;

class UiHeartbeatSnapshot {
  const UiHeartbeatSnapshot({
    required this.clientTimeMs,
    required this.sessionId,
    required this.tabIndex,
    required this.busy,
    required this.busyPhase,
    required this.runtimeRefreshInProgress,
    required this.startupSelfTestInProgress,
    required this.exportDiagnosticsInProgress,
    required this.lifecycle,
    required this.tunnelStatus,
    required this.eventLoopLagMs,
    required this.maxEventLoopLagMs,
    required this.count,
    required this.skippedCount,
    required this.frameCount,
    required this.frameSlowCount,
    required this.frameFrozenCount,
    required this.frameMaxBuildMs,
    required this.frameMaxRasterMs,
    required this.frameMaxTotalMs,
    required this.frameLastSlowAt,
    required this.inputPointerDownCount,
    required this.inputPointerUpCount,
    required this.inputPointerCancelCount,
    required this.inputLastPointerDownAt,
    required this.inputLastPointerUpAt,
    required this.inputLastPointerCancelAt,
    required this.inputLastPointerAt,
    required this.inputLastPointerKind,
    required this.reason,
  });

  final int clientTimeMs;
  final String sessionId;
  final int tabIndex;
  final bool busy;
  final String busyPhase;
  final bool runtimeRefreshInProgress;
  final bool startupSelfTestInProgress;
  final bool exportDiagnosticsInProgress;
  final String lifecycle;
  final String tunnelStatus;
  final int eventLoopLagMs;
  final int maxEventLoopLagMs;
  final int count;
  final int skippedCount;
  final int frameCount;
  final int frameSlowCount;
  final int frameFrozenCount;
  final int frameMaxBuildMs;
  final int frameMaxRasterMs;
  final int frameMaxTotalMs;
  final int frameLastSlowAt;
  final int inputPointerDownCount;
  final int inputPointerUpCount;
  final int inputPointerCancelCount;
  final int inputLastPointerDownAt;
  final int inputLastPointerUpAt;
  final int inputLastPointerCancelAt;
  final int inputLastPointerAt;
  final String inputLastPointerKind;
  final String reason;
}

class UiSessionEndSnapshot {
  const UiSessionEndSnapshot({
    required this.clientTimeMs,
    required this.sessionId,
    required this.sequence,
    required this.lifecycle,
    required this.tunnelStatus,
    required this.reason,
  });

  final int clientTimeMs;
  final String sessionId;
  final int sequence;
  final String lifecycle;
  final String tunnelStatus;
  final String reason;
}

class UiSessionDiagnostics {
  UiSessionDiagnostics({
    required this.sessionId,
    required DateTime startedAt,
    this.heartbeatInterval = uiHeartbeatInterval,
  }) : _nextHeartbeatAt = startedAt.add(heartbeatInterval);

  final String sessionId;
  final Duration heartbeatInterval;
  DateTime? _nextHeartbeatAt;
  bool _heartbeatInProgress = false;
  int _lastHeartbeatLagMs = 0;
  int _maxHeartbeatLagMs = 0;
  int _heartbeatCount = 0;
  int? _sessionEndSequence;
  int _heartbeatSkippedCount = 0;
  int _frameCount = 0;
  int _frameSlowCount = 0;
  int _frameFrozenCount = 0;
  int _frameMaxBuildMs = 0;
  int _frameMaxRasterMs = 0;
  int _frameMaxTotalMs = 0;
  int _frameLastSlowAt = 0;
  int _inputPointerDownCount = 0;
  int _inputPointerUpCount = 0;
  int _inputPointerCancelCount = 0;
  int _inputLastPointerDownAt = 0;
  int _inputLastPointerUpAt = 0;
  int _inputLastPointerCancelAt = 0;
  int _inputLastPointerAt = 0;
  String _inputLastPointerKind = '';
  int _lastInputHeartbeatSentAt = 0;

  UiHeartbeatSnapshot? beginHeartbeat({
    required DateTime now,
    required int tabIndex,
    required bool busy,
    required String busyPhase,
    required bool runtimeRefreshInProgress,
    required bool startupSelfTestInProgress,
    required bool exportDiagnosticsInProgress,
    required String lifecycle,
    required String tunnelStatus,
    required String reason,
  }) {
    if (_sessionEndSequence != null) {
      return null;
    }
    if (_heartbeatInProgress) {
      _heartbeatSkippedCount++;
      return null;
    }
    _heartbeatInProgress = true;
    final expected = _nextHeartbeatAt;
    final rawLagMs =
        expected == null ? 0 : now.difference(expected).inMilliseconds;
    // Lifecycle heartbeats are also sent while Flutter is hidden/paused. A long background gap is
    // not event-loop evidence and must not poison the session-wide foreground lag maximum.
    final foreground = lifecycle == 'resumed';
    final lagMs = !foreground || rawLagMs <= 0 ? 0 : rawLagMs;
    _lastHeartbeatLagMs = lagMs;
    if (lagMs > _maxHeartbeatLagMs) {
      _maxHeartbeatLagMs = lagMs;
    }
    _heartbeatCount++;
    final skippedCount = _heartbeatSkippedCount;
    _heartbeatSkippedCount = 0;
    _nextHeartbeatAt = now.add(heartbeatInterval);
    return UiHeartbeatSnapshot(
      clientTimeMs: now.millisecondsSinceEpoch,
      sessionId: sessionId,
      tabIndex: tabIndex,
      busy: busy,
      busyPhase: busyPhase,
      runtimeRefreshInProgress: runtimeRefreshInProgress,
      startupSelfTestInProgress: startupSelfTestInProgress,
      exportDiagnosticsInProgress: exportDiagnosticsInProgress,
      lifecycle: lifecycle,
      tunnelStatus: tunnelStatus,
      eventLoopLagMs: _lastHeartbeatLagMs,
      maxEventLoopLagMs: _maxHeartbeatLagMs,
      count: _heartbeatCount,
      skippedCount: skippedCount,
      frameCount: _frameCount,
      frameSlowCount: _frameSlowCount,
      frameFrozenCount: _frameFrozenCount,
      frameMaxBuildMs: _frameMaxBuildMs,
      frameMaxRasterMs: _frameMaxRasterMs,
      frameMaxTotalMs: _frameMaxTotalMs,
      frameLastSlowAt: _frameLastSlowAt,
      inputPointerDownCount: _inputPointerDownCount,
      inputPointerUpCount: _inputPointerUpCount,
      inputPointerCancelCount: _inputPointerCancelCount,
      inputLastPointerDownAt: _inputLastPointerDownAt,
      inputLastPointerUpAt: _inputLastPointerUpAt,
      inputLastPointerCancelAt: _inputLastPointerCancelAt,
      inputLastPointerAt: _inputLastPointerAt,
      inputLastPointerKind: _inputLastPointerKind,
      reason: reason,
    );
  }

  void completeHeartbeat() {
    _heartbeatInProgress = false;
  }

  void resetHeartbeatSchedule() {
    // A suspended UI timer has no expected sample. Preserve real foreground
    // lag and frame/input totals, but do not measure background time as lag.
    _nextHeartbeatAt = null;
  }

  UiSessionEndSnapshot sessionEnd({
    required int clientTimeMs,
    required String lifecycle,
    required String tunnelStatus,
    required String reason,
  }) {
    final sequence = _sessionEndSequence ??= _heartbeatCount + 1;
    return UiSessionEndSnapshot(
      clientTimeMs: clientTimeMs,
      sessionId: sessionId,
      sequence: sequence,
      lifecycle: lifecycle,
      tunnelStatus: tunnelStatus,
      reason: reason,
    );
  }

  void recordFrameDurations({
    required Duration buildDuration,
    required Duration rasterDuration,
    required Duration totalSpan,
    required int nowMs,
  }) {
    final buildMs = durationToCeilMs(buildDuration);
    final rasterMs = durationToCeilMs(rasterDuration);
    final totalMs = durationToCeilMs(totalSpan);
    _frameCount++;
    if (buildMs > _frameMaxBuildMs) {
      _frameMaxBuildMs = buildMs;
    }
    if (rasterMs > _frameMaxRasterMs) {
      _frameMaxRasterMs = rasterMs;
    }
    if (totalMs > _frameMaxTotalMs) {
      _frameMaxTotalMs = totalMs;
    }
    final slow = buildMs >= uiSlowFrameThresholdMs ||
        rasterMs >= uiSlowFrameThresholdMs ||
        totalMs >= uiSlowFrameThresholdMs;
    if (slow) {
      _frameSlowCount++;
      _frameLastSlowAt = nowMs;
    }
    final frozen = buildMs >= uiFrozenFrameThresholdMs ||
        rasterMs >= uiFrozenFrameThresholdMs ||
        totalMs >= uiFrozenFrameThresholdMs;
    if (frozen) {
      _frameFrozenCount++;
    }
  }

  bool recordPointerDown(int nowMs) {
    _inputPointerDownCount++;
    _inputLastPointerDownAt = nowMs;
    return _recordPointer(nowMs, 'down');
  }

  bool recordPointerUp(int nowMs) {
    _inputPointerUpCount++;
    _inputLastPointerUpAt = nowMs;
    return _recordPointer(nowMs, 'up');
  }

  bool recordPointerCancel(int nowMs) {
    _inputPointerCancelCount++;
    _inputLastPointerCancelAt = nowMs;
    return _recordPointer(nowMs, 'cancel');
  }

  bool _recordPointer(int nowMs, String kind) {
    _inputLastPointerAt = nowMs;
    _inputLastPointerKind = kind;
    if (nowMs - _lastInputHeartbeatSentAt < uiInputHeartbeatMinIntervalMs) {
      return false;
    }
    _lastInputHeartbeatSentAt = nowMs;
    return true;
  }
}

int durationToCeilMs(Duration value) {
  return (value.inMicroseconds + 999) ~/ 1000;
}
