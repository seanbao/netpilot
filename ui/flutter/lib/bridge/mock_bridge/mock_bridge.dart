import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

import '../../fixtures/sample_config.dart';
import '../json_helpers.dart';
import '../models.dart';
import '../runtime_helpers.dart';
part 'mock_fixtures.dart';
part 'mock_state.dart';
part 'mock_dispatch.dart';

class MockBridge {
  static void reset() {
    _startTunnelState = TunnelLifecycleStateView.running;
    _startTunnelTransition = const TunnelTransitionView(
      phase: TunnelTransitionPhaseView.idle,
    );
    _startTunnelFailure = null;
    _startTunnelEvents = null;
    _startServiceActive = null;
    _startTunActive = null;
    _startCommandServerActive = null;
    _startRuntimeMonitorActive = null;
    _notificationPermissionGranted = true;
    _lastOpenedPlatformSettings = '';
    _probeCacheUpdated = true;
    _probeReloadRequested = false;
    _probeAllFailed = false;
    _probeSecondError = 'mock failure';
    _runtimeDiagnosticsCleared = false;
    _lastExportedDiagnosticsText = '';
    _lastExportedDiagnosticsFileName = '';
    _lastRuntimeConfigMaxObservations = 0;
    _lastRuntimeConfigMaxMetricSamples = 0;
    _maxRuntimeConfigMaxObservationsSeen = 0;
    _maxRuntimeConfigMaxMetricSamplesSeen = 0;
    _runtimeConfigCallCount = 0;
    _tunnelStatusCallCount = 0;
    _lastStopReason = null;
    _runtimeApplyState = 'not_required';
    _runtimeApplyTargetGeneration = null;
    _runtimeApplyPendingReads = 0;
    _lastProbeMaxPaths = 0;
    _operationErrors.clear();
    _savedProfiles.clear();
    _runtimePolicies.clear();
    _mockUpdatedAt = 1000;
    _mockProfileSequence = 0;
    _mockTunnelSessionGeneration = 0;
    _mockHostGeneration = 1;
    _tunnelStatus = _emptyMockTunnelStatus();
    _hostDiagnostics = _emptyMockHostDiagnostics();
    _activeProfileID = '';
    _uiPreferences = _emptyUiPreferences();
  }

  static TunnelStatusView get tunnelStatusSnapshot => _tunnelStatus;

  static TunnelStopReasonView? get lastStopReason => _lastStopReason;

  static void recordStopReason(TunnelStopReasonView reason) {
    _lastStopReason = reason;
  }

  static HostStateVersionView get hostStateVersion =>
      _tunnelStatus.lifecycle.hostStateVersion!;

  static void advanceHostState() {
    _mockHostGeneration += 1;
    _setTunnelStatusSnapshot(_tunnelStatus, advanceHost: false);
  }

  static void _setTunnelStatusSnapshot(
    TunnelStatusView value, {
    bool advanceHost = true,
  }) {
    if (advanceHost) {
      _mockHostGeneration += 1;
    }
    final lifecycle = value.lifecycle;
    _tunnelStatus = TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: lifecycle.state,
        session: lifecycle.session,
        hostStateVersion: HostStateVersionView(
          lineage: _mockHostStateLineage,
          generation: _mockHostGeneration,
        ),
        artifactApply: lifecycle.artifactApply,
        profileId: lifecycle.profileId,
        failure: lifecycle.failure,
      ),
      runtime: value.runtime,
    );
  }

  static HostDiagnosticsView get hostDiagnosticsSnapshot => HostDiagnosticsView(
        app: _hostDiagnostics.app,
        ui: _hostDiagnostics.ui,
        observedAt: DateTime.now().millisecondsSinceEpoch,
        collectionIssues: _hostDiagnostics.collectionIssues,
        platform: _hostDiagnostics.platform,
      );

  static void _replaceHostDiagnostics({
    UiHostDiagnosticsView? ui,
    AndroidHostDiagnosticsView? android,
  }) {
    _hostDiagnostics = HostDiagnosticsView(
      app: _hostDiagnostics.app,
      ui: ui ?? _hostDiagnostics.ui,
      observedAt: _hostDiagnostics.observedAt,
      collectionIssues: _hostDiagnostics.collectionIssues,
      platform: android ?? _hostDiagnostics.platform,
    );
  }

  static AndroidHostDiagnosticsView get _androidDiagnostics =>
      _hostDiagnostics.android!;

  static UiHostDiagnosticsView get _uiDiagnostics => _hostDiagnostics.ui!;

  static void _replaceTunnelArtifactApply(TunnelArtifactApplyView value) {
    final lifecycle = _tunnelStatus.lifecycle;
    _setTunnelStatusSnapshot(TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: lifecycle.state,
        session: lifecycle.session,
        hostStateVersion: lifecycle.hostStateVersion,
        artifactApply: value,
        profileId: lifecycle.profileId,
        failure: lifecycle.failure,
      ),
      runtime: _tunnelStatus.runtime,
    ));
  }

  static CoreStateVersionView _mockCoreVersion(int generation) =>
      CoreStateVersionView(
        lineage: _mockCoreStateLineage,
        generation: generation,
      );

  static TunnelArtifactIdentityView _mockArtifact(
    CoreStateVersionView version, {
    bool? smartRouting,
  }) =>
      TunnelArtifactIdentityView(
        configSha256:
            'dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd',
        sourceStateVersion: version,
        smartRouting:
            smartRouting ?? (_uiPreferences['smart_routing'] as bool? ?? true),
      );

  static void _replaceAppliedTunnelArtifact({
    required bool smartRouting,
  }) {
    final lifecycle = _tunnelStatus.lifecycle;
    final version = lifecycle.artifactApply.appliedCoreStateVersion ??
        lifecycle.artifactApply.targetCoreStateVersion ??
        _mockCoreVersion(_runtimeApplyTargetGeneration ?? 1);
    final artifact = _mockArtifact(
      version,
      smartRouting: smartRouting,
    );
    final updated = TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.applied,
      targetCoreStateVersion: version,
      appliedCoreStateVersion: version,
      desiredArtifact: artifact,
      appliedArtifact: artifact,
    );
    final current = _tunnelStatus.lifecycle;
    _setTunnelStatusSnapshot(
      TunnelStatusView(
        lifecycle: TunnelLifecycleView(
          state: current.state,
          session: current.session,
          hostStateVersion: current.hostStateVersion,
          artifactApply: updated,
          profileId: current.profileId,
          failure: current.failure,
        ),
        runtime: _tunnelStatus.runtime,
      ),
      advanceHost: false,
    );
  }

  static void commitRuntimeApply(int generation) {
    if (generation <= 0) {
      throw ArgumentError.value(generation, 'generation', 'must be positive');
    }
    _runtimeApplyTargetGeneration = generation;
    if (_tunnelRunning) {
      _runtimeApplyState = 'pending';
      _runtimeApplyPendingReads = 1;
      _replaceTunnelArtifactApply(
        TunnelArtifactApplyView.checked(
          state: TunnelArtifactApplyStateView.pending,
          targetCoreStateVersion: _mockCoreVersion(generation),
        ),
      );
    } else {
      _runtimeApplyState = 'not_required';
      _runtimeApplyPendingReads = 0;
      _replaceTunnelArtifactApply(
        const TunnelArtifactApplyView.notRequired(),
      );
    }
  }

  static void setRuntimeApplyOutcome({
    required String state,
    int? targetGeneration,
    int? appliedGeneration,
    String error = '',
  }) {
    _runtimeApplyState = state;
    _runtimeApplyTargetGeneration = targetGeneration;
    _runtimeApplyPendingReads = 0;
    final target =
        targetGeneration == null ? null : _mockCoreVersion(targetGeneration);
    final applied =
        appliedGeneration == null ? null : _mockCoreVersion(appliedGeneration);
    final typedState = switch (state) {
      'pending' => TunnelArtifactApplyStateView.pending,
      'applied' => TunnelArtifactApplyStateView.applied,
      'failed' => TunnelArtifactApplyStateView.failed,
      _ => TunnelArtifactApplyStateView.notRequired,
    };
    _replaceTunnelArtifactApply(
      typedState == TunnelArtifactApplyStateView.notRequired
          ? const TunnelArtifactApplyView.notRequired()
          : TunnelArtifactApplyView.checked(
              state: typedState,
              targetCoreStateVersion: target,
              appliedCoreStateVersion: applied,
              desiredArtifact:
                  typedState == TunnelArtifactApplyStateView.applied &&
                          target != null
                      ? _mockArtifact(target)
                      : null,
              appliedArtifact:
                  typedState == TunnelArtifactApplyStateView.applied &&
                          applied != null
                      ? _mockArtifact(applied)
                      : null,
              failure: typedState == TunnelArtifactApplyStateView.failed
                  ? TunnelFailureView.remote(
                      code:
                          common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION.value,
                      origin:
                          common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST.value,
                      message:
                          error.isEmpty ? 'mock runtime apply failed' : error,
                      retryable: false,
                    )
                  : null,
            ),
    );
  }

  static void _advanceRuntimeApplyAfterRead() {
    if (_runtimeApplyState != 'pending' || _runtimeApplyPendingReads <= 0) {
      return;
    }
    _runtimeApplyPendingReads -= 1;
    if (_runtimeApplyPendingReads == 0) {
      _runtimeApplyState = 'applied';
      final target = _runtimeApplyTargetGeneration;
      if (target != null) {
        final version = _mockCoreVersion(target);
        final artifact = _mockArtifact(version);
        _replaceTunnelArtifactApply(
          TunnelArtifactApplyView.checked(
            state: TunnelArtifactApplyStateView.applied,
            targetCoreStateVersion: version,
            appliedCoreStateVersion: version,
            desiredArtifact: artifact,
            appliedArtifact: artifact,
          ),
        );
      }
    }
  }

  static TunnelArtifactApplyView _runtimeApplyNotRequired() {
    _runtimeApplyState = 'not_required';
    _runtimeApplyPendingReads = 0;
    return const TunnelArtifactApplyView.notRequired();
  }

  static TunnelArtifactApplyView _runtimeApplyAppliedAfterStart() {
    final target = _runtimeApplyTargetGeneration ?? 1;
    _runtimeApplyState = 'applied';
    _runtimeApplyPendingReads = 0;
    final version = _mockCoreVersion(target);
    final artifact = _mockArtifact(version);
    return TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.applied,
      targetCoreStateVersion: version,
      appliedCoreStateVersion: version,
      desiredArtifact: artifact,
      appliedArtifact: artifact,
    );
  }

  static TunnelSessionIdentityView _sessionForState(
    TunnelLifecycleStateView state, {
    bool forceNew = false,
  }) {
    final current = _tunnelStatus.lifecycle.sessionCursor;
    final active = state == TunnelLifecycleStateView.awaitingAuthorization ||
        state == TunnelLifecycleStateView.starting ||
        state == TunnelLifecycleStateView.running ||
        state == TunnelLifecycleStateView.stopping;
    if (!active) {
      return const TunnelSessionIdentityView.absent();
    }
    if (!forceNew && current != null) {
      return TunnelSessionIdentityView.session(current);
    }
    _mockTunnelSessionGeneration += 1;
    return TunnelSessionIdentityView.session(
      TunnelSessionCursorView(
        opaqueId:
            _mockTunnelSessionGeneration.toRadixString(16).padLeft(64, '0'),
        generation: _mockTunnelSessionGeneration,
        revision: 1,
        updatedAt: DateTime.now().millisecondsSinceEpoch,
      ),
    );
  }

  static RuntimeMonitorStatusView _mockRuntimeMonitor({
    required bool active,
  }) =>
      RuntimeMonitorStatusView(
        connectionState: active
            ? RuntimeMonitorConnectionStateView.connected
            : RuntimeMonitorConnectionStateView.stopped,
      );

  static TunnelTransitionView _mockTransition(
    TunnelLifecycleStateView state, {
    required bool requestingHostRuntime,
  }) =>
      TunnelTransitionView(
        phase: switch (state) {
          TunnelLifecycleStateView.awaitingAuthorization =>
            TunnelTransitionPhaseView.awaitingAuthorization,
          TunnelLifecycleStateView.starting when requestingHostRuntime =>
            TunnelTransitionPhaseView.requestingHostRuntime,
          TunnelLifecycleStateView.starting =>
            TunnelTransitionPhaseView.startingRuntime,
          TunnelLifecycleStateView.stopping =>
            TunnelTransitionPhaseView.stoppingRuntime,
          _ => TunnelTransitionPhaseView.idle,
        },
        startedAt: state == TunnelLifecycleStateView.stopped ? null : 1000,
        elapsedMs: requestingHostRuntime ? 500 : null,
        timeoutMs: state == TunnelLifecycleStateView.starting ||
                state == TunnelLifecycleStateView.awaitingAuthorization ||
                state == TunnelLifecycleStateView.failed
            ? 15000
            : null,
      );

  static void seedAndroidMainWatchdogStall({
    int count = 1,
    int lagMs = 6500,
    String stack =
        'app.netpilot.android.MainActivity.runDiagnosticsCallAsync(MainActivity.kt:276) | android.os.Handler.dispatchMessage(Handler.java:106)',
  }) {
    final android = _androidDiagnostics;
    final looper = android.mainLooper;
    _replaceHostDiagnostics(
      android: AndroidHostDiagnosticsView(
        os: android.os,
        device: android.device,
        batteryOptimization: android.batteryOptimization,
        mainLooper: AndroidMainLooperDiagnosticsView(
          sessionStartedAt: looper?.sessionStartedAt,
          lastPingAt: looper?.lastPingAt,
          lastAckAt: looper?.lastAckAt,
          pending: false,
          pendingLagMs: 0,
          lastLagMs: looper?.lastLagMs,
          maxLagMs: lagMs,
          stallCount: count,
          lastStallAt: 3000,
          lastStallLagMs: lagMs,
          lastStallStack: stack,
        ),
        nativeInput: android.nativeInput,
        previousNativeInput: android.previousNativeInput,
        recentApplicationExits: android.recentApplicationExits,
      ),
    );
  }

  static void seedAndroidProcessExit({
    String reason = 'anr',
    int reasonCode = 6,
    String description = 'mock exit',
  }) {
    final android = _androidDiagnostics;
    _replaceHostDiagnostics(
      android: AndroidHostDiagnosticsView(
        os: android.os,
        device: android.device,
        batteryOptimization: android.batteryOptimization,
        mainLooper: android.mainLooper,
        nativeInput: android.nativeInput,
        previousNativeInput: android.previousNativeInput,
        recentApplicationExits: [
          AndroidApplicationExitInfoView(
            reason: reason,
            reasonCode: reasonCode,
            timestamp: 3000,
            importance: 100,
            status: 0,
            pssKb: 2048,
            rssKb: 4096,
            description: description,
          ),
        ],
      ),
    );
  }

  static void seedFlutterHeartbeatWatchdogStall({
    int count = 1,
    int ageMs = 12000,
    TunnelLifecycleStateView tunnelState = TunnelLifecycleStateView.running,
    String busyPhase = 'runtime_refresh',
  }) {
    final ui = _uiDiagnostics;
    _replaceHostDiagnostics(
      ui: UiHostDiagnosticsView(
        currentSession: ui.currentSession,
        currentFrames: ui.currentFrames,
        currentInput: ui.currentInput,
        previousSession: ui.previousSession,
        previousFrames: ui.previousFrames,
        previousInput: ui.previousInput,
        watchdog: UiWatchdogDiagnosticsView(
          stallCount: count,
          lastStallAt: 4000,
          lastStallAgeMs: ageMs,
          maxStallAgeMs: ageMs,
          lastStallSessionId: ui.currentSession?.sessionId ?? 'mock-session',
          lastStallLifecycle: UiLifecycleStateView.resumed,
          lastStallTunnelState: tunnelState,
          lastStallBusyPhase: busyPhase,
        ),
        telemetryOwner: ui.telemetryOwner,
      ),
    );
  }

  static void setStartTunnelStatus(
    TunnelLifecycleStateView state, {
    TunnelTransitionView? transition,
    TunnelFailureView? failure,
    List<TunnelRuntimeEventView>? events,
    bool? serviceActive,
    bool? tunActive,
    bool? commandServerActive,
    bool? runtimeMonitorActive,
  }) {
    if ((state == TunnelLifecycleStateView.failed) != (failure != null)) {
      throw ArgumentError(
        'failed start fixtures require exactly one structured failure',
      );
    }
    _startTunnelState = state;
    _startTunnelTransition =
        transition ?? _mockTransition(state, requestingHostRuntime: false);
    _startTunnelFailure = failure;
    _startTunnelEvents = events;
    _startServiceActive = serviceActive;
    _startTunActive = tunActive;
    _startCommandServerActive = commandServerActive;
    _startRuntimeMonitorActive = runtimeMonitorActive;
  }

  static void setTunnelStatus({
    required TunnelLifecycleStateView state,
    TunnelTransitionView? transition,
    TunnelFailureView? failure,
    bool serviceActive = false,
    bool? tunActive,
    bool? commandServerActive,
    bool? runtimeMonitorActive,
    int clashPort = 39100,
    List<TunnelRuntimeEventView> events = const <TunnelRuntimeEventView>[],
  }) {
    if ((state == TunnelLifecycleStateView.failed) != (failure != null)) {
      throw ArgumentError(
        'failed tunnel fixtures require exactly one structured failure',
      );
    }
    final monitorActive =
        runtimeMonitorActive ?? (serviceActive && state.isRunning);
    _setTunnelStatusSnapshot(
      TunnelStatusView(
        lifecycle: TunnelLifecycleView(
          state: state,
          session: _sessionForState(state),
          artifactApply: _tunnelStatus.lifecycle.artifactApply,
          profileId: state.isStopped ? null : 'mock_profile',
          failure: failure,
        ),
        runtime: TunnelRuntimeView.withEvents(
          transition: transition ??
              _mockTransition(state, requestingHostRuntime: false),
          hostRuntimeActive: serviceActive,
          ingressActive: tunActive ?? (serviceActive && state.isRunning),
          controlEndpointActive:
              commandServerActive ?? (serviceActive && state.isRunning),
          controlEndpoint: state.isStopped
              ? null
              : TunnelControlEndpointView(port: clashPort),
          monitor: _mockRuntimeMonitor(active: monitorActive),
          events: events,
          observedAt: ++_mockUpdatedAt,
          activeSince: state.isStopped ? null : 1000,
          activeElapsedMs: state.isRunning ? 1200 : null,
        ),
      ),
    );
  }

  static void setTunnelSessionCorrupt() {
    const message = 'tunnel session is corrupt; explicit recovery required';
    _setTunnelStatusSnapshot(
      TunnelStatusView(
        lifecycle: TunnelLifecycleView(
          state: TunnelLifecycleStateView.failed,
          session: TunnelSessionIdentityView.corrupt(
            CorruptTunnelSnapshotView(
              sha256:
                  'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
              sizeBytes: 128,
            ),
          ),
          artifactApply: const TunnelArtifactApplyView.notRequired(),
          failure: const TunnelFailureView.remote(
            code: 9,
            origin: 3,
            message: message,
            retryable: true,
          ),
        ),
        runtime: TunnelRuntimeView.withEvents(
          transition: const TunnelTransitionView(
            phase: TunnelTransitionPhaseView.recovering,
          ),
          hostRuntimeActive: false,
          ingressActive: false,
          controlEndpointActive: false,
          monitor: _mockRuntimeMonitor(active: false),
          events: _tunnelStatus.runtime.events,
          observedAt: ++_mockUpdatedAt,
        ),
      ),
    );
  }

  static TunnelStatusView startTunnelSnapshot(String profileId) {
    final state = _startTunnelState;
    final defaultActive = state.isRunning;
    final serviceActive = _startServiceActive ?? defaultActive;
    final ingressActive = _startTunActive ?? defaultActive;
    final controlActive = _startCommandServerActive ?? defaultActive;
    final monitorActive = _startRuntimeMonitorActive ?? defaultActive;
    final artifactApply = state.isRunning
        ? _runtimeApplyAppliedAfterStart()
        : _runtimeApplyNotRequired();
    final events = _startTunnelEvents ??
        [
          const TunnelRuntimeEventView(
            kind: TunnelRuntimeEventKindView.startRequested,
            observedAt: 100,
            detail: 'request received',
            lifecycleState: TunnelLifecycleStateView.starting,
          ),
          TunnelRuntimeEventView(
            kind: state == TunnelLifecycleStateView.failed
                ? TunnelRuntimeEventKindView.runtimeFailed
                : TunnelRuntimeEventKindView.lifecycleChanged,
            observedAt: 200,
            detail: _startTunnelFailure?.message ?? 'mock',
            lifecycleState: state,
          ),
        ];
    _setTunnelStatusSnapshot(
      TunnelStatusView(
        lifecycle: TunnelLifecycleView(
          state: state,
          session: _sessionForState(state, forceNew: true),
          artifactApply: artifactApply,
          profileId: profileId,
          failure: _startTunnelFailure,
        ),
        runtime: TunnelRuntimeView.withEvents(
          transition: _startTunnelTransition,
          hostRuntimeActive: serviceActive,
          ingressActive: ingressActive,
          controlEndpointActive: controlActive,
          controlEndpoint: const TunnelControlEndpointView(port: 39100),
          monitor: _mockRuntimeMonitor(active: monitorActive),
          events: events,
          observedAt: ++_mockUpdatedAt,
          activeSince: 1000,
          activeElapsedMs: state.isRunning ? 1200 : null,
        ),
      ),
    );
    return _tunnelStatus;
  }

  static TunnelStatusView stopTunnelSnapshot() {
    final artifactApply = _runtimeApplyNotRequired();
    final lifecycle = _tunnelStatus.lifecycle;
    final runtime = _tunnelStatus.runtime;
    if (_tunnelRunning) {
      final events = <TunnelRuntimeEventView>[
        ...runtime.events,
        const TunnelRuntimeEventView(
          kind: TunnelRuntimeEventKindView.stopRequested,
          observedAt: 300,
          detail: 'stopping VPN',
          lifecycleState: TunnelLifecycleStateView.stopping,
        ),
      ];
      _setTunnelStatusSnapshot(
        TunnelStatusView(
          lifecycle: TunnelLifecycleView(
            state: TunnelLifecycleStateView.stopping,
            session: lifecycle.session,
            artifactApply: artifactApply,
            profileId: lifecycle.profileId,
          ),
          runtime: TunnelRuntimeView.withEvents(
            transition: _mockTransition(
              TunnelLifecycleStateView.stopping,
              requestingHostRuntime: false,
            ),
            hostRuntimeActive: true,
            ingressActive: true,
            controlEndpointActive: true,
            controlEndpoint: runtime.controlEndpoint,
            monitor: _mockRuntimeMonitor(active: true),
            events: events,
            observedAt: 3000,
            activeSince: runtime.activeSince,
            activeElapsedMs: runtime.activeElapsedMs,
          ),
        ),
      );
      return _tunnelStatus;
    }
    return _settleStoppedTunnel(
      detail: lifecycle.state.isStarting ? 'start cancelled' : 'mock',
      observedAt: 3000,
    );
  }

  static TunnelStatusView recoverTunnelSnapshot() => _settleStoppedTunnel(
        detail: 'tunnel session recovered',
        observedAt: ++_mockUpdatedAt,
        publishSuccessorTombstone: false,
      );

  static TunnelStatusView readTunnelStatusSnapshot() {
    _tunnelStatusCallCount += 1;
    if (_tunnelStopping) {
      _settleStoppedTunnel(detail: 'mock', observedAt: 3500);
    } else if (_tunnelRunning) {
      final lifecycle = _tunnelStatus.lifecycle;
      final runtime = _tunnelStatus.runtime;
      _setTunnelStatusSnapshot(
        TunnelStatusView(
          lifecycle: lifecycle,
          runtime: TunnelRuntimeView.withEvents(
            transition: const TunnelTransitionView(
              phase: TunnelTransitionPhaseView.idle,
              startedAt: 1000,
            ),
            hostRuntimeActive: runtime.hostRuntimeActive ?? true,
            ingressActive: runtime.ingressActive ?? true,
            controlEndpointActive: runtime.controlEndpointActive ?? true,
            controlEndpoint: runtime.controlEndpoint ??
                const TunnelControlEndpointView(port: 39100),
            monitor: runtime.monitor ?? _mockRuntimeMonitor(active: true),
            events: runtime.events,
            observedAt: 2500,
            activeSince: runtime.activeSince ?? 1000,
            activeElapsedMs: 1500,
          ),
        ),
        advanceHost: false,
      );
    }
    final value = _tunnelStatus;
    _advanceRuntimeApplyAfterRead();
    return value;
  }

  static TunnelStatusView _settleStoppedTunnel({
    required String detail,
    required int observedAt,
    bool publishSuccessorTombstone = true,
  }) {
    final previousCursor = _tunnelStatus.lifecycle.sessionCursor;
    final stoppedSession = publishSuccessorTombstone && previousCursor != null
        ? _stoppedSuccessorSession(previousCursor)
        : const TunnelSessionIdentityView.absent();
    final events = <TunnelRuntimeEventView>[
      ..._tunnelStatus.runtime.events,
      TunnelRuntimeEventView(
        kind: TunnelRuntimeEventKindView.stopped,
        observedAt: observedAt,
        detail: detail,
        lifecycleState: TunnelLifecycleStateView.stopped,
      ),
    ];
    _setTunnelStatusSnapshot(
      TunnelStatusView(
        lifecycle: TunnelLifecycleView(
          state: TunnelLifecycleStateView.stopped,
          session: stoppedSession,
          artifactApply: const TunnelArtifactApplyView.notRequired(),
        ),
        runtime: TunnelRuntimeView.withEvents(
          transition: const TunnelTransitionView(
            phase: TunnelTransitionPhaseView.idle,
          ),
          hostRuntimeActive: false,
          ingressActive: false,
          controlEndpointActive: false,
          monitor: _mockRuntimeMonitor(active: false),
          events: events,
          observedAt: observedAt,
        ),
      ),
    );
    return _tunnelStatus;
  }

  static TunnelSessionIdentityView _stoppedSuccessorSession(
    TunnelSessionCursorView previous,
  ) {
    final generation = previous.generation + 1;
    _mockTunnelSessionGeneration = generation > _mockTunnelSessionGeneration
        ? generation
        : _mockTunnelSessionGeneration;
    final now = DateTime.now().millisecondsSinceEpoch;
    return TunnelSessionIdentityView.session(
      TunnelSessionCursorView(
        opaqueId: generation.toRadixString(16).padLeft(64, '0'),
        generation: generation,
        revision: 1,
        updatedAt: now > previous.updatedAt ? now : previous.updatedAt + 1,
      ),
    );
  }

  static void setNotificationPermissionGranted(bool granted) {
    _notificationPermissionGranted = granted;
  }

  static bool get notificationPermissionGranted =>
      _notificationPermissionGranted;

  static String get lastOpenedPlatformSettings => _lastOpenedPlatformSettings;

  static void recordOpenedPlatformSettings(String destination) {
    _lastOpenedPlatformSettings = destination;
  }

  static void recordExportedDiagnostics(String text, String fileName) {
    _lastExportedDiagnosticsText = text;
    _lastExportedDiagnosticsFileName = fileName;
  }

  static void setProbeResult({
    bool cacheUpdated = true,
    bool reloadRequested = false,
    bool allFailed = false,
    String secondError = 'mock failure',
  }) {
    _probeCacheUpdated = cacheUpdated;
    _probeReloadRequested = cacheUpdated && reloadRequested;
    _probeAllFailed = allFailed;
    _probeSecondError = secondError;
  }

  static void seedInterruptedFlutterSession({
    String sessionId = 'previous-session',
    int lastAt = 1000,
    int lastForegroundAt = 1000,
    UiLifecycleStateView lifecycle = UiLifecycleStateView.inactive,
    TunnelLifecycleStateView tunnelState = TunnelLifecycleStateView.running,
    bool cleanShutdown = false,
    int frameSlowCount = 0,
    int frameFrozenCount = 0,
    int frameMaxTotalMs = 0,
    int inputPointerDownCount = 0,
    int inputPointerUpCount = 0,
    int inputLastPointerAt = 0,
    UiPointerEventKindView? inputLastPointerKind,
  }) {
    final ui = _uiDiagnostics;
    _replaceHostDiagnostics(
      ui: UiHostDiagnosticsView(
        currentSession: UiSessionDiagnosticsView(
          sessionId: sessionId,
          startedAt: 500,
          lastHeartbeatAt: lastAt,
          lastForegroundAt: lastForegroundAt,
          heartbeatCount: 12,
          lastHeartbeatGapMs: 2000,
          maxHeartbeatGapMs: 2000,
          lastEventLoopLagMs: 0,
          maxEventLoopLagMs: 0,
          maxForegroundGapMs: 2000,
          tabIndex: 2,
          busy: false,
          busyPhase: '',
          runtimeRefreshInProgress: false,
          startupSelfTestInProgress: false,
          exportDiagnosticsInProgress: false,
          lifecycle: lifecycle,
          tunnelState: tunnelState,
          cleanShutdown: cleanShutdown,
          endedAt: 0,
          sinceLastForegroundMs: 0,
        ),
        currentFrames: UiFrameDiagnosticsView(
          frameCount: 120,
          slowFrameCount: frameSlowCount,
          frozenFrameCount: frameFrozenCount,
          maxBuildMs: 0,
          maxRasterMs: 0,
          maxTotalMs: frameMaxTotalMs,
          lastSlowFrameAt: frameSlowCount > 0 ? lastAt : 0,
        ),
        currentInput: PointerInputDiagnosticsView(
          pointerDownCount: inputPointerDownCount,
          pointerUpCount: inputPointerUpCount,
          pointerCancelCount: 0,
          lastPointerDownAt: 0,
          lastPointerUpAt: 0,
          lastPointerCancelAt: 0,
          lastPointerAt: inputLastPointerAt,
          lastPointerKind: inputLastPointerKind,
          lastPointerAgeMs: 0,
        ),
        watchdog: ui.watchdog,
        telemetryOwner: ui.telemetryOwner,
      ),
    );
  }

  /// Mirrors the Android typed UI telemetry sink for development diagnostics.
  static void recordUiHeartbeat({
    required int clientTimeMs,
    required String sessionId,
    required int sequence,
    required int tabIndex,
    required bool busy,
    required String busyPhase,
    required bool runtimeRefreshInProgress,
    required bool startupSelfTestInProgress,
    required bool exportDiagnosticsInProgress,
    required UiLifecycleStateView lifecycle,
    required TunnelLifecycleStateView tunnelState,
    required int eventLoopLagMs,
    required int maxEventLoopLagMs,
    required int frameCount,
    required int frameSlowCount,
    required int frameFrozenCount,
    required int frameMaxBuildMs,
    required int frameMaxRasterMs,
    required int frameMaxTotalMs,
    required int frameLastSlowAt,
    required int inputPointerDownCount,
    required int inputPointerUpCount,
    required int inputPointerCancelCount,
    required int inputLastPointerDownAt,
    required int inputLastPointerUpAt,
    required int inputLastPointerCancelAt,
    required int inputLastPointerAt,
    required UiPointerEventKindView? inputLastPointerKind,
  }) {
    final ui = _uiDiagnostics;
    final previous = ui.currentSession ?? const UiSessionDiagnosticsView();
    final previousFrames = ui.currentFrames ?? const UiFrameDiagnosticsView();
    final previousInput =
        ui.currentInput ?? const PointerInputDiagnosticsView();
    final previousSessionId = previous.sessionId ?? '';
    final sessionChanged =
        previousSessionId.isNotEmpty && previousSessionId != sessionId;
    final previousAt = previous.lastHeartbeatAt ?? 0;
    final previousForegroundAt = previous.lastForegroundAt ?? 0;
    final previousInputAt = previousInput.lastPointerAt ?? 0;
    final gap = !sessionChanged && previousAt > 0 && clientTimeMs >= previousAt
        ? clientTimeMs - previousAt
        : 0;
    final lastForegroundAt = lifecycle == UiLifecycleStateView.resumed
        ? clientTimeMs
        : sessionChanged
            ? 0
            : previousForegroundAt;
    final previousMaxGap = sessionChanged ? 0 : previous.maxHeartbeatGapMs ?? 0;
    final previousMaxForegroundGap =
        sessionChanged ? 0 : previous.maxForegroundGapMs ?? 0;
    final maxForegroundGap =
        previous.lifecycle == UiLifecycleStateView.resumed && gap > 0
            ? [previousMaxForegroundGap, gap]
                .reduce((left, right) => left > right ? left : right)
            : previousMaxForegroundGap;
    final previousMaxLag = sessionChanged ? 0 : previous.maxEventLoopLagMs ?? 0;
    final current = UiSessionDiagnosticsView(
      sessionId: sessionId,
      sequence: sequence,
      startedAt: sessionChanged || (previous.startedAt ?? 0) == 0
          ? clientTimeMs
          : previous.startedAt,
      lastHeartbeatAt: clientTimeMs,
      lastForegroundAt: lastForegroundAt,
      heartbeatCount: (sessionChanged ? 0 : previous.heartbeatCount ?? 0) + 1,
      lastHeartbeatGapMs: gap,
      maxHeartbeatGapMs: previousMaxGap > gap ? previousMaxGap : gap,
      lastEventLoopLagMs: eventLoopLagMs,
      maxEventLoopLagMs: [
        previousMaxLag,
        maxEventLoopLagMs,
        eventLoopLagMs,
      ].reduce((left, right) => left > right ? left : right),
      maxForegroundGapMs: maxForegroundGap,
      tabIndex: tabIndex,
      busy: busy,
      busyPhase: busyPhase,
      runtimeRefreshInProgress: runtimeRefreshInProgress,
      startupSelfTestInProgress: startupSelfTestInProgress,
      exportDiagnosticsInProgress: exportDiagnosticsInProgress,
      lifecycle: lifecycle,
      tunnelState: tunnelState,
      cleanShutdown: false,
      endedAt: 0,
      endReason: '',
      sinceLastForegroundMs:
          lastForegroundAt > 0 && clientTimeMs >= lastForegroundAt
              ? clientTimeMs - lastForegroundAt
              : 0,
    );
    _replaceHostDiagnostics(
      ui: UiHostDiagnosticsView(
        currentSession: current,
        currentFrames: UiFrameDiagnosticsView(
          frameCount: frameCount,
          slowFrameCount: frameSlowCount,
          frozenFrameCount: frameFrozenCount,
          maxBuildMs: frameMaxBuildMs,
          maxRasterMs: frameMaxRasterMs,
          maxTotalMs: frameMaxTotalMs,
          lastSlowFrameAt: frameLastSlowAt,
        ),
        currentInput: PointerInputDiagnosticsView(
          pointerDownCount: inputPointerDownCount,
          pointerUpCount: inputPointerUpCount,
          pointerCancelCount: inputPointerCancelCount,
          lastPointerDownAt: inputLastPointerDownAt,
          lastPointerUpAt: inputLastPointerUpAt,
          lastPointerCancelAt: inputLastPointerCancelAt,
          lastPointerAt: inputLastPointerAt,
          lastPointerKind: inputLastPointerKind,
          lastPointerAgeMs:
              inputLastPointerAt > 0 && clientTimeMs >= inputLastPointerAt
                  ? clientTimeMs - inputLastPointerAt
                  : 0,
        ),
        previousSession: sessionChanged
            ? UiSessionDiagnosticsView(
                sessionId: previousSessionId,
                sequence: previous.sequence,
                startedAt: previous.startedAt,
                lastHeartbeatAt: previousAt,
                lastForegroundAt: previousForegroundAt,
                heartbeatCount: previous.heartbeatCount,
                lastHeartbeatGapMs: previous.lastHeartbeatGapMs,
                maxHeartbeatGapMs: previous.maxHeartbeatGapMs,
                lastEventLoopLagMs: previous.lastEventLoopLagMs,
                maxEventLoopLagMs: previous.maxEventLoopLagMs,
                maxForegroundGapMs: previous.maxForegroundGapMs,
                tabIndex: previous.tabIndex,
                busy: previous.busy,
                busyPhase: previous.busyPhase,
                runtimeRefreshInProgress: previous.runtimeRefreshInProgress,
                startupSelfTestInProgress: previous.startupSelfTestInProgress,
                exportDiagnosticsInProgress:
                    previous.exportDiagnosticsInProgress,
                lifecycle: previous.lifecycle,
                tunnelState: previous.tunnelState,
                cleanShutdown: previous.cleanShutdown,
                endedAt: previous.endedAt,
                endReason: previous.endReason,
                restartGapMs: previousAt > 0 && clientTimeMs >= previousAt
                    ? clientTimeMs - previousAt
                    : 0,
                sinceLastForegroundMs: previousForegroundAt > 0 &&
                        clientTimeMs >= previousForegroundAt
                    ? clientTimeMs - previousForegroundAt
                    : 0,
              )
            : ui.previousSession,
        previousFrames: sessionChanged ? previousFrames : ui.previousFrames,
        previousInput: sessionChanged
            ? PointerInputDiagnosticsView(
                pointerDownCount: previousInput.pointerDownCount,
                pointerUpCount: previousInput.pointerUpCount,
                pointerCancelCount: previousInput.pointerCancelCount,
                lastPointerDownAt: previousInput.lastPointerDownAt,
                lastPointerUpAt: previousInput.lastPointerUpAt,
                lastPointerCancelAt: previousInput.lastPointerCancelAt,
                lastPointerAt: previousInputAt,
                lastPointerKind: previousInput.lastPointerKind,
                lastPointerAgeMs:
                    previousInputAt > 0 && clientTimeMs >= previousInputAt
                        ? clientTimeMs - previousInputAt
                        : 0,
              )
            : ui.previousInput,
        watchdog: ui.watchdog,
        telemetryOwner: ui.telemetryOwner,
      ),
    );
  }

  static void recordUiSessionEnd({
    required int clientTimeMs,
    required String sessionId,
    required int sequence,
    required UiLifecycleStateView lifecycle,
    required TunnelLifecycleStateView tunnelState,
    required String reason,
  }) {
    final ui = _uiDiagnostics;
    final current = ui.currentSession;
    if (current?.sessionId != sessionId) {
      return;
    }
    _replaceHostDiagnostics(
      ui: UiHostDiagnosticsView(
        currentSession: UiSessionDiagnosticsView(
          sessionId: current!.sessionId,
          sequence: sequence,
          startedAt: current.startedAt,
          lastHeartbeatAt: current.lastHeartbeatAt,
          lastForegroundAt: current.lastForegroundAt,
          heartbeatCount: current.heartbeatCount,
          lastHeartbeatGapMs: current.lastHeartbeatGapMs,
          maxHeartbeatGapMs: current.maxHeartbeatGapMs,
          lastEventLoopLagMs: current.lastEventLoopLagMs,
          maxEventLoopLagMs: current.maxEventLoopLagMs,
          maxForegroundGapMs: current.maxForegroundGapMs,
          tabIndex: current.tabIndex,
          busy: current.busy,
          busyPhase: current.busyPhase,
          runtimeRefreshInProgress: current.runtimeRefreshInProgress,
          startupSelfTestInProgress: current.startupSelfTestInProgress,
          exportDiagnosticsInProgress: current.exportDiagnosticsInProgress,
          lifecycle: lifecycle,
          tunnelState: tunnelState,
          cleanShutdown: true,
          endedAt: clientTimeMs,
          endReason: reason,
          restartGapMs: current.restartGapMs,
          sinceLastForegroundMs: current.sinceLastForegroundMs,
        ),
        currentFrames: ui.currentFrames,
        currentInput: ui.currentInput,
        previousSession: ui.previousSession,
        previousFrames: ui.previousFrames,
        previousInput: ui.previousInput,
        watchdog: ui.watchdog,
        telemetryOwner: ui.telemetryOwner,
      ),
    );
  }

  static void setOperationError(
    common.Operation operation,
    String message,
  ) {
    _operationErrors[operation] = message;
  }

  static String? operationError(common.Operation operation) =>
      _operationErrors[operation];

  static String get lastExportedDiagnosticsText => _lastExportedDiagnosticsText;

  static String get lastExportedDiagnosticsFileName =>
      _lastExportedDiagnosticsFileName;
  static int get lastRuntimeConfigMaxObservations =>
      _lastRuntimeConfigMaxObservations;
  static int get lastRuntimeConfigMaxMetricSamples =>
      _lastRuntimeConfigMaxMetricSamples;
  static int get maxRuntimeConfigMaxObservationsSeen =>
      _maxRuntimeConfigMaxObservationsSeen;
  static int get maxRuntimeConfigMaxMetricSamplesSeen =>
      _maxRuntimeConfigMaxMetricSamplesSeen;
  static int get runtimeConfigCallCount => _runtimeConfigCallCount;
  static int get tunnelStatusCallCount => _tunnelStatusCallCount;
  static int get lastProbeMaxPaths => _lastProbeMaxPaths;
  static bool get probeCacheUpdated => _probeCacheUpdated;
  static bool get probeReloadRequested => _probeReloadRequested;
  static bool get probeAllFailed => _probeAllFailed;
  static String get probeSecondError => _probeSecondError;
  static void recordProbeMaxPaths(int maxPaths) {
    _lastProbeMaxPaths = maxPaths;
  }

  static Map<String, dynamic> executeOperation(
    common.Operation operation, [
    Map<String, dynamic> request = const {},
  ]) =>
      _executeOperation(operation, request);

  static String configurationRevision(
      String profileId, Object? policy, Object? overlays) {
    final profile = _savedProfiles[profileId]?['profile'] as Map?;
    if (profile == null) return '';
    final identity = [
      profileId,
      profile['content_sha256'],
      profile['source_name'],
      policy,
      overlays
    ];
    return 'sha256:${sha256.convert(utf8.encode(jsonEncode(identity)))}';
  }

  static Map<String, List<String>>? savedSelectorMembers(String profileId) {
    final profile = _savedProfiles[profileId]?['profile'] as Map?;
    if (profile == null) return null;
    return {
      for (final group in jsonMapList(profile['proxy_groups']))
        if ((group['type'] as String).toLowerCase() == 'select')
          group['name'] as String: group['dynamic_members'] == true
              ? const <String>[]
              : jsonStringList(group['proxies']),
    };
  }

  static Iterable<ProxyGroupView> savedSelectorGroups(String profileId) =>
      jsonMapList(
              (_savedProfiles[profileId]?['profile'] as Map?)?['proxy_groups'])
          .map(ProxyGroupView.fromJson)
          .where((group) => group.type.toLowerCase() == 'select');

  static Map<String, dynamic> prepareTunnelArtifact(
    String profileId, {
    required bool smartRouting,
  }) {
    final record = _savedProfiles[profileId];
    if (record == null) {
      throw StateError('mock profile snapshot is unavailable');
    }
    final content = record['content'] as String? ?? sampleConfig;
    final config = _mockCompiledConfig(content);
    return {
      'config_yaml': config,
      'config_hash': sha256.convert(utf8.encode(config)).toString(),
      'warnings': _mockWarnings(content),
      'execution_summary': {
        'mihomo': _mockMihomoExecutionSummary(content),
      },
      'runtime_rules_applied': smartRouting
          ? const [
              {
                'source': 'fixed_overlay',
                'source_id': 'mock-fixed-overlay',
                'match_kind': 'DOMAIN-SUFFIX',
                'match_value': 'fixed.example',
                'path': {'type': 'proxy_group', 'name': 'AUTO'},
                'reason': 'manually fixed path',
              },
              {
                'source': 'decision_cache',
                'source_id': '',
                'match_kind': 'DOMAIN',
                'match_value': 'cached.example.invalid',
                'path': {'type': 'direct'},
                'reason': 'mock cache',
              },
            ]
          : const <Map<String, dynamic>>[],
    };
  }

  static Map<String, dynamic> previewProfileArtifact(
    String content, {
    required bool smartRouting,
    String? baseProfileId,
    String? expectedBaseProfileContentSha256,
  }) {
    if ((baseProfileId == null) != (expectedBaseProfileContentSha256 == null)) {
      throw StateError('mock preview base fence is incomplete');
    }
    if (baseProfileId != null) {
      final record = _savedProfiles[baseProfileId];
      final profile = (record?['profile'] as Map?)?.cast<String, dynamic>();
      if (profile == null ||
          profile['content_sha256'] != expectedBaseProfileContentSha256) {
        throw StateError('mock preview base snapshot is unavailable');
      }
    }
    final config = _mockCompiledConfig(content);
    return {
      'config_yaml': config,
      'config_hash': sha256.convert(utf8.encode(config)).toString(),
      'warnings': _mockWarnings(content),
      'execution_summary': {
        'mihomo': _mockMihomoExecutionSummary(content),
      },
      'runtime_rules_applied': smartRouting
          ? const [
              {
                'source': 'fixed_overlay',
                'source_id': 'mock-fixed-overlay',
                'match_kind': 'DOMAIN-SUFFIX',
                'match_value': 'fixed.example',
                'path': {'type': 'proxy_group', 'name': 'AUTO'},
                'reason': 'manually fixed path',
              },
            ]
          : const <Map<String, dynamic>>[],
    };
  }

  static Map<String, dynamic> _mockProfileList() {
    final activeID = _activeProfileID;
    final summaries = _savedProfiles.entries.map((entry) {
      final record = entry.value;
      final profile = (record['profile'] as Map).cast<String, dynamic>();
      return {
        'id': profile['id'],
        'source_name': profile['source_name'],
        'engine': profile['engine'],
        'config_hash': profile['config_hash'],
        'imported_at': jsonInt(record['imported_at']),
        'updated_at': jsonInt(record['updated_at']),
        'content_size_bytes': jsonInt(profile['content_size_bytes']),
        'content_sha256': profile['content_sha256'],
        'node_count': jsonMapList(profile['nodes']).length,
        'proxy_group_count': jsonMapList(profile['proxy_groups']).length,
        'rule_count': jsonMapList(profile['rules']).length,
        'warning_count': jsonStringList(profile['warnings']).length,
        'active': entry.key == activeID,
      };
    }).toList()
      ..sort((a, b) {
        final aActive = (a['id'] as String? ?? '') == activeID;
        final bActive = (b['id'] as String? ?? '') == activeID;
        if (aActive != bActive) {
          return aActive ? -1 : 1;
        }
        final left = jsonInt(b['updated_at']);
        final right = jsonInt(a['updated_at']);
        final updated = left.compareTo(right);
        if (updated != 0) {
          return updated;
        }
        return (a['id'] as String? ?? '').compareTo(
          b['id'] as String? ?? '',
        );
      });
    return {
      'active_profile_id': activeID,
      'profiles': summaries,
      'state_version': {
        'lineage': _mockCoreStateLineage,
        'generation': 1,
      },
    };
  }

  static Map<String, dynamic>? _latestMockProfileRecord() {
    if (_savedProfiles.isEmpty) {
      return null;
    }
    final records = _savedProfiles.values.toList()
      ..sort((a, b) {
        final left = jsonInt(b['updated_at']);
        final right = jsonInt(a['updated_at']);
        return left.compareTo(right);
      });
    return records.first;
  }

  static void _appendTunnelEvent(TunnelRuntimeEventView event) {
    final runtime = _tunnelStatus.runtime;
    final allEvents = [...runtime.events, event];
    final events = allEvents.length > 12
        ? allEvents.sublist(allEvents.length - 12)
        : allEvents;
    _setTunnelStatusSnapshot(
      TunnelStatusView(
        lifecycle: _tunnelStatus.lifecycle,
        runtime: TunnelRuntimeView.withEvents(
          transition: runtime.transition,
          hostRuntimeActive: runtime.hostRuntimeActive,
          ingressActive: runtime.ingressActive,
          controlEndpointActive: runtime.controlEndpointActive,
          nativeOwnerConfirmed: runtime.nativeOwnerConfirmed,
          controlEndpoint: runtime.controlEndpoint,
          monitor: runtime.monitor,
          events: events,
          observedAt: runtime.observedAt,
          activeSince: runtime.activeSince,
          activeElapsedMs: runtime.activeElapsedMs,
        ),
      ),
      advanceHost: false,
    );
  }

  static Map<String, dynamic> _mockRuntimeConfig(
    common.Operation operation,
    Map<String, dynamic> request,
  ) {
    _runtimeConfigCallCount++;
    _lastRuntimeConfigMaxObservations = jsonInt(request['max_observations']);
    _lastRuntimeConfigMaxMetricSamples = jsonInt(request['max_metric_samples']);
    if (_lastRuntimeConfigMaxObservations >
        _maxRuntimeConfigMaxObservationsSeen) {
      _maxRuntimeConfigMaxObservationsSeen = _lastRuntimeConfigMaxObservations;
    }
    if (_lastRuntimeConfigMaxMetricSamples >
        _maxRuntimeConfigMaxMetricSamplesSeen) {
      _maxRuntimeConfigMaxMetricSamplesSeen =
          _lastRuntimeConfigMaxMetricSamples;
    }
    final profileID = request['profile_id'] as String? ?? _activeProfileID;
    if (operation == common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS) {
      _runtimeDiagnosticsCleared = true;
    }
    final paths = [
      {'type': 'direct'},
      {'type': 'proxy_group', 'name': 'AUTO'},
      {'type': 'proxy_group', 'name': 'SELECT'},
      {'type': 'node', 'name': 'demo-ss-1'},
      {'type': 'node', 'name': 'demo-vmess-1'},
    ];
    final defaultPolicy = {
      'enabled': true,
      'candidate_paths': paths,
      'strategy': 'balanced',
      'log_level': 'error',
      'cache_ttl_seconds': 604800,
      'suspect_threshold': 2,
      'probe_timeout_ms': 5000,
      'probe_expected': 'auto',
      'bandwidth_bytes': 512 * 1024,
    };
    final requestPolicy =
        (request['runtime_policy'] as Map?)?.cast<String, dynamic>();
    if (requestPolicy != null) {
      _runtimePolicies[profileID] = {...defaultPolicy, ...requestPolicy};
    }
    final policy = _runtimePolicies[profileID] ?? defaultPolicy;
    final rule = (request['rule'] as Map?)?.cast<String, dynamic>();
    final observedProfileId =
        _currentRuntimeEvidenceProvenance()?['profile_id'] ?? _activeProfileID;
    final filteredObservations = _filterMockObservationsForLogLevel(
      profileID == observedProfileId ? methodObservations() : const [],
      policy['log_level'] as String? ?? 'error',
    );
    final filteredMetricSamples = _filterMockMetricSamplesForLogLevel(
      profileID == observedProfileId ? methodMetricSamples() : const [],
      policy['log_level'] as String? ?? 'error',
    );
    final observations = _limitedMockList(
      filteredObservations,
      jsonInt(request['max_observations']),
    );
    final metricSamples = _limitedMockList(
      filteredMetricSamples,
      jsonInt(request['max_metric_samples']),
    );
    final runtimeChanges = methodRuntimeChanges(profileID);
    final changeHistory = _limitedMockList(
      runtimeChanges,
      jsonInt(request['max_change_history']),
    );
    return {
      'profile_id': profileID,
      'state_version': {
        'lineage': _mockCoreStateLineage,
        'generation': 1,
      },
      'runtime_policy': policy,
      'available_paths': paths,
      'rule_overlays':
          operation == common.Operation.OPERATION_DELETE_RULE_OVERLAY
              ? const []
              : rule == null
                  ? const []
                  : [
                      {...rule, 'id': rule['id'] as String? ?? 'mock-rule'},
                    ],
      'decision_cache': _runtimeDiagnosticsCleared ||
              operation == common.Operation.OPERATION_CLEAR_DECISION_CACHE
          ? const []
          : operation == common.Operation.OPERATION_RESTORE_DECISION_CACHE
              ? [
                  {
                    ...((request['decision_cache'] as Map?)
                            ?.cast<String, dynamic>() ??
                        methodCache(request).first),
                    'source': 'restored',
                  },
                ]
              : methodCache(request),
      'observations': _runtimeDiagnosticsCleared ? const [] : observations,
      'observation_total':
          _runtimeDiagnosticsCleared ? 0 : filteredObservations.length,
      'metric_samples': _runtimeDiagnosticsCleared ? const [] : metricSamples,
      'metric_sample_total':
          _runtimeDiagnosticsCleared ? 0 : filteredMetricSamples.length,
      'change_history': changeHistory,
      'change_history_total': runtimeChanges.length,
    };
  }

  static List<Map<String, dynamic>> methodCache(Map<String, dynamic> request) {
    if (request.containsKey('runtime_policy') || request.containsKey('rule')) {
      return const [];
    }
    return [
      {
        'match_kind': 'DOMAIN',
        'match_value': 'cached.example.invalid',
        'selected_path': {'type': 'direct'},
        'strategy': 'balanced',
        'reason': 'mock cache',
        'source': 'runtime',
        'sample_count': 3,
        'last_sample_at': DateTime.now().millisecondsSinceEpoch ~/ 1000,
        'confidence': 0.75,
        'latency_ms': 48,
        'throughput_bps': 12000000,
        'success_rate': 0.75,
        'expires_at': DateTime.now().millisecondsSinceEpoch ~/ 1000 + 604800,
      },
    ];
  }

  static List<Map<String, dynamic>> methodObservations() {
    final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
    final provenance = _currentRuntimeEvidenceProvenance();
    return [
      {
        'id': 'obs_mock_suspect',
        'state': 'closed',
        'host': 'blocked.example.invalid',
        'destination': 'blocked.example.invalid:443',
        'rule': 'MATCH',
        'outbound': 'DIRECT',
        'outbound_type': 'direct',
        'chain': const ['DIRECT'],
        'upload_bytes': 2048,
        'download_bytes': 0,
        'created_at': now - 8,
        'observed_at': now,
        'closed_at': now,
        'suspect': true,
        'reason': 'closed without downstream traffic',
        if (provenance != null) 'provenance': provenance,
      },
      {
        'id': 'obs_mock_ok',
        'state': 'active',
        'host': 'ok.example.invalid',
        'destination': 'ok.example.invalid:443',
        'rule': 'MATCH',
        'outbound': 'AUTO',
        'outbound_type': 'selector',
        'chain': const ['AUTO', 'demo-ss-1'],
        'upload_bytes': 2048,
        'download_bytes': 8192,
        'created_at': now - 20,
        'observed_at': now - 12,
        'suspect': false,
        if (provenance != null) 'provenance': provenance,
      },
    ];
  }

  static List<Map<String, dynamic>> methodMetricSamples() {
    final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
    final provenance = _currentRuntimeEvidenceProvenance();
    return [
      {
        'match_kind': 'DOMAIN',
        'match_value': 'blocked.example.invalid',
        'path': {'type': 'direct'},
        'success': false,
        'throughput_bps': 4096,
        'transfer_bytes': 2048,
        'failure_reason': 'closed without downstream traffic',
        'recorded_at': now,
        if (provenance != null) 'provenance': provenance,
      },
      {
        'match_kind': 'DOMAIN',
        'match_value': 'ok.example.invalid',
        'path': {'type': 'proxy_group', 'name': 'AUTO'},
        'success': true,
        'latency_ms': 86,
        'throughput_bps': 12000000,
        'transfer_bytes': 10240,
        'recorded_at': now - 12,
        if (provenance != null) 'provenance': provenance,
      },
    ];
  }

  static List<Map<String, dynamic>> methodRuntimeChanges(String profileID) {
    final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
    return [
      {
        'id': 'change_mock_policy',
        'profile_id': profileID,
        'kind': 'runtime_policy',
        'action': 'upsert',
        'target_id': 'runtime-policy',
        'summary': 'mock runtime policy update',
        'rollback_action': 'restore',
        'created_at': now,
      },
      {
        'id': 'change_mock_cache',
        'profile_id': profileID,
        'kind': 'decision_cache',
        'action': 'clear',
        'target_id': 'decision-cache',
        'summary': 'mock decision cache clear',
        'rollback_action': 'restore',
        'created_at': now - 1,
      },
    ];
  }

  static Map<String, Object>? _currentRuntimeEvidenceProvenance() {
    final lifecycle = _tunnelStatus.lifecycle;
    final session = lifecycle.sessionCursor;
    final artifact = lifecycle.artifactApply.appliedArtifact;
    final profileId = lifecycle.profileId;
    if ((lifecycle.state != TunnelLifecycleStateView.running &&
            lifecycle.state != TunnelLifecycleStateView.stopping) ||
        lifecycle.artifactApply.state != TunnelArtifactApplyStateView.applied ||
        session == null ||
        artifact == null ||
        profileId == null ||
        profileId.isEmpty) {
      return null;
    }
    return RuntimeEvidenceProvenanceView(
      profileId: profileId,
      tunnelSession: session,
      tunnelArtifact: artifact,
      producerOpaqueId: 'rm1:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
      producerGeneration: 1,
      producerKind: 'connection_monitor',
    ).toJson();
  }
}
