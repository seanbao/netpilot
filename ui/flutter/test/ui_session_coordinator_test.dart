import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/diagnostics/ui_session_coordinator.dart';
import 'package:netpilot/diagnostics/ui_session_diagnostics.dart';
import 'package:netpilot/diagnostics/ui_session_reporter.dart';

void main() {
  test('starts one heartbeat timer and sends the initial heartbeat', () async {
    final timers = <_FakeTimer>[];
    final heartbeats = <UiHeartbeatSnapshot>[];
    final coordinator = _coordinator(
      heartbeats: heartbeats,
      periodicTimerFactory: (interval, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );

    coordinator.startHeartbeat();
    coordinator.startHeartbeat();
    await _flush();

    expect(coordinator.heartbeatActive, isTrue);
    expect(timers, hasLength(1));
    expect(heartbeats, hasLength(1));
    expect(heartbeats.single.reason, 'timer');

    timers.single.fire();
    await _flush();
    expect(heartbeats, hasLength(2));
  });

  test('input events send throttled input heartbeats', () async {
    final heartbeats = <UiHeartbeatSnapshot>[];
    final times = _NowMs([5000, 5200, 6100]);
    final coordinator = _coordinator(
      heartbeats: heartbeats,
      nowMs: times.next,
    );

    coordinator.recordPointerDown();
    await _flush();
    coordinator.recordPointerUp();
    await _flush();
    coordinator.recordPointerCancel();
    await _flush();

    expect(heartbeats, hasLength(2));
    expect(heartbeats.map((heartbeat) => heartbeat.reason), [
      'input',
      'input',
    ]);
    expect(heartbeats.last.inputPointerDownCount, 1);
    expect(heartbeats.last.inputPointerUpCount, 1);
    expect(heartbeats.last.inputPointerCancelCount, 1);
    expect(heartbeats.last.inputLastPointerKind, 'cancel');
  });

  test('frame durations are included in the next heartbeat snapshot', () async {
    final heartbeats = <UiHeartbeatSnapshot>[];
    final coordinator = _coordinator(heartbeats: heartbeats);

    coordinator.recordFrameDurations(
      buildDuration: const Duration(milliseconds: 120),
      rasterDuration: const Duration(milliseconds: 20),
      totalSpan: const Duration(milliseconds: 130),
      nowMs: 4000,
    );
    coordinator.recordFrameDurations(
      buildDuration: const Duration(milliseconds: 10),
      rasterDuration: const Duration(milliseconds: 701),
      totalSpan: const Duration(milliseconds: 710),
      nowMs: 5000,
    );
    await coordinator.sendHeartbeat(reason: 'frame_check');

    expect(heartbeats, hasLength(1));
    expect(heartbeats.single.frameCount, 2);
    expect(heartbeats.single.frameSlowCount, 2);
    expect(heartbeats.single.frameFrozenCount, 1);
    expect(heartbeats.single.frameLastSlowAt, 5000);
  });

  test('session end uses the latest runtime context', () async {
    final ended = <UiSessionEndSnapshot>[];
    var context = const UiSessionReportContext(
      tabIndex: 0,
      busy: false,
      busyPhase: '',
      runtimeRefreshInProgress: false,
      startupSelfTestInProgress: false,
      exportDiagnosticsInProgress: false,
      lifecycle: 'resumed',
      tunnelStatus: 'running',
    );
    final coordinator = _coordinator(
      sessionEnds: ended,
      context: () => context,
    );

    context = const UiSessionReportContext(
      tabIndex: 2,
      busy: true,
      busyPhase: 'export_diagnostics',
      runtimeRefreshInProgress: true,
      startupSelfTestInProgress: false,
      exportDiagnosticsInProgress: true,
      lifecycle: 'detached',
      tunnelStatus: 'stopped',
    );
    await coordinator.sendSessionEnd(reason: 'detached');

    expect(ended, hasLength(1));
    expect(ended.single.lifecycle, 'detached');
    expect(ended.single.tunnelStatus, 'stopped');
    expect(ended.single.reason, 'detached');
  });

  test('dispose cancels heartbeat timer and suppresses later heartbeats',
      () async {
    final timers = <_FakeTimer>[];
    final heartbeats = <UiHeartbeatSnapshot>[];
    final coordinator = _coordinator(
      heartbeats: heartbeats,
      periodicTimerFactory: (interval, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );

    coordinator.startHeartbeat(sendImmediately: false);
    coordinator.dispose();
    timers.single.fire();
    await coordinator.sendHeartbeat(reason: 'manual_after_dispose');

    expect(coordinator.heartbeatActive, isFalse);
    expect(timers.single.isActive, isFalse);
    expect(heartbeats, isEmpty);
  });
}

UiSessionCoordinator _coordinator({
  List<UiHeartbeatSnapshot>? heartbeats,
  List<UiSessionEndSnapshot>? sessionEnds,
  UiSessionReportContext Function()? context,
  UiSessionPeriodicTimerFactory? periodicTimerFactory,
  int Function()? nowMs,
}) {
  final diagnostics = UiSessionDiagnostics(
    sessionId: 'session-1',
    startedAt: _atMs(1000),
  );
  final reporter = UiSessionReporter(
    diagnostics: diagnostics,
    now: () => _atMs(3000),
    sendHeartbeat: (snapshot) async {
      heartbeats?.add(snapshot);
    },
    sendSessionEnd: (snapshot) async {
      sessionEnds?.add(snapshot);
    },
  );
  return UiSessionCoordinator(
    diagnostics: diagnostics,
    reporter: reporter,
    context: context ?? () => _baseContext,
    periodicTimerFactory: periodicTimerFactory,
    nowMs: nowMs,
  );
}

Future<void> _flush() => Future<void>.delayed(Duration.zero);

DateTime _atMs(int milliseconds) {
  return DateTime.fromMillisecondsSinceEpoch(milliseconds);
}

const _baseContext = UiSessionReportContext(
  tabIndex: 1,
  busy: false,
  busyPhase: '',
  runtimeRefreshInProgress: false,
  startupSelfTestInProgress: false,
  exportDiagnosticsInProgress: false,
  lifecycle: 'resumed',
  tunnelStatus: 'running',
);

class _NowMs {
  _NowMs(this.values);

  final List<int> values;
  int _index = 0;

  int next() {
    final value = values[_index];
    if (_index < values.length - 1) {
      _index++;
    }
    return value;
  }
}

class _FakeTimer implements Timer {
  _FakeTimer(this._callback);

  final void Function() _callback;
  bool _active = true;

  void fire() {
    if (!_active) {
      return;
    }
    _callback();
  }

  @override
  void cancel() {
    _active = false;
  }

  @override
  bool get isActive => _active;

  @override
  int get tick => 0;
}
