import 'tunnel_models.dart';

final class HostApplicationDiagnosticsView {
  const HostApplicationDiagnosticsView({
    this.applicationId,
    this.versionName,
    this.versionCode,
  });

  final String? applicationId;
  final String? versionName;
  final int? versionCode;
}

enum UiLifecycleStateView {
  resumed,
  inactive,
  paused,
  detached,
  hidden,
}

enum UiPointerEventKindView {
  down,
  up,
  cancel,
}

final class UiSessionDiagnosticsView {
  const UiSessionDiagnosticsView({
    this.sessionId,
    this.sequence,
    this.startedAt,
    this.lastHeartbeatAt,
    this.lastForegroundAt,
    this.heartbeatCount,
    this.lastHeartbeatGapMs,
    this.maxHeartbeatGapMs,
    this.lastEventLoopLagMs,
    this.maxEventLoopLagMs,
    this.maxForegroundGapMs,
    this.tabIndex,
    this.busy,
    this.busyPhase,
    this.runtimeRefreshInProgress,
    this.startupSelfTestInProgress,
    this.exportDiagnosticsInProgress,
    this.lifecycle,
    this.tunnelState,
    this.cleanShutdown,
    this.endedAt,
    this.endReason,
    this.restartGapMs,
    this.sinceLastForegroundMs,
  });

  final String? sessionId;
  final int? sequence;
  final int? startedAt;
  final int? lastHeartbeatAt;
  final int? lastForegroundAt;
  final int? heartbeatCount;
  final int? lastHeartbeatGapMs;
  final int? maxHeartbeatGapMs;
  final int? lastEventLoopLagMs;
  final int? maxEventLoopLagMs;
  final int? maxForegroundGapMs;
  final int? tabIndex;
  final bool? busy;
  final String? busyPhase;
  final bool? runtimeRefreshInProgress;
  final bool? startupSelfTestInProgress;
  final bool? exportDiagnosticsInProgress;
  final UiLifecycleStateView? lifecycle;
  final TunnelLifecycleStateView? tunnelState;
  final bool? cleanShutdown;
  final int? endedAt;
  final String? endReason;
  final int? restartGapMs;
  final int? sinceLastForegroundMs;
}

final class UiFrameDiagnosticsView {
  const UiFrameDiagnosticsView({
    this.frameCount,
    this.slowFrameCount,
    this.frozenFrameCount,
    this.maxBuildMs,
    this.maxRasterMs,
    this.maxTotalMs,
    this.lastSlowFrameAt,
  });

  final int? frameCount;
  final int? slowFrameCount;
  final int? frozenFrameCount;
  final int? maxBuildMs;
  final int? maxRasterMs;
  final int? maxTotalMs;
  final int? lastSlowFrameAt;
}

final class PointerInputDiagnosticsView {
  const PointerInputDiagnosticsView({
    this.pointerDownCount,
    this.pointerUpCount,
    this.pointerCancelCount,
    this.lastPointerDownAt,
    this.lastPointerUpAt,
    this.lastPointerCancelAt,
    this.lastPointerAt,
    this.lastPointerKind,
    this.lastPointerAgeMs,
  });

  final int? pointerDownCount;
  final int? pointerUpCount;
  final int? pointerCancelCount;
  final int? lastPointerDownAt;
  final int? lastPointerUpAt;
  final int? lastPointerCancelAt;
  final int? lastPointerAt;
  final UiPointerEventKindView? lastPointerKind;
  final int? lastPointerAgeMs;
}

final class UiWatchdogDiagnosticsView {
  const UiWatchdogDiagnosticsView({
    this.stallCount,
    this.lastStallAt,
    this.lastStallAgeMs,
    this.maxStallAgeMs,
    this.lastStallSessionId,
    this.lastStallLifecycle,
    this.lastStallTunnelState,
    this.lastStallBusyPhase,
  });

  final int? stallCount;
  final int? lastStallAt;
  final int? lastStallAgeMs;
  final int? maxStallAgeMs;
  final String? lastStallSessionId;
  final UiLifecycleStateView? lastStallLifecycle;
  final TunnelLifecycleStateView? lastStallTunnelState;
  final String? lastStallBusyPhase;
}

enum UiTelemetryOwnerStateView {
  open,
  poisoned,
  closed,
}

enum UiTelemetryTerminalKindView {
  succeeded,
  actionFailed,
  startDeadlineExceeded,
  runningDeadlineExceededOutcomeUnknown,
  runningDeadlineUnavailableBeforeAction,
  rejectedCapacity,
  rejectedDeadlineLane,
  rejectedExecutionLane,
  rejectedSynchronousExecution,
  rejectedOwnerPoisoned,
  rejectedOwnerClosed,
  closedBeforeStart,
  closedOutcomeUnknown,
}

final class UiTelemetryOwnerDiagnosticsView {
  const UiTelemetryOwnerDiagnosticsView({
    required this.state,
    required this.ownerGeneration,
    this.activeClaimId,
    this.lastTerminal,
    this.acceptedCount = 0,
    this.rejectedCount = 0,
    this.startTimeoutCount = 0,
    this.runningTimeoutCount = 0,
    this.lateCompletionCount = 0,
    this.laneRotationCount = 0,
    this.laneExhaustionCount = 0,
    this.terminalCallbackErrorCount = 0,
  });

  final UiTelemetryOwnerStateView state;
  final int ownerGeneration;
  final int? activeClaimId;
  final UiTelemetryTerminalKindView? lastTerminal;
  final int acceptedCount;
  final int rejectedCount;
  final int startTimeoutCount;
  final int runningTimeoutCount;
  final int lateCompletionCount;
  final int laneRotationCount;
  final int laneExhaustionCount;
  final int terminalCallbackErrorCount;

  bool get isHealthy =>
      state == UiTelemetryOwnerStateView.open &&
      startTimeoutCount == 0 &&
      runningTimeoutCount == 0 &&
      laneExhaustionCount == 0 &&
      terminalCallbackErrorCount == 0;
}

final class UiHostDiagnosticsView {
  const UiHostDiagnosticsView({
    this.currentSession,
    this.currentFrames,
    this.currentInput,
    this.previousSession,
    this.previousFrames,
    this.previousInput,
    this.watchdog,
    this.telemetryOwner,
  });

  final UiSessionDiagnosticsView? currentSession;
  final UiFrameDiagnosticsView? currentFrames;
  final PointerInputDiagnosticsView? currentInput;
  final UiSessionDiagnosticsView? previousSession;
  final UiFrameDiagnosticsView? previousFrames;
  final PointerInputDiagnosticsView? previousInput;
  final UiWatchdogDiagnosticsView? watchdog;
  final UiTelemetryOwnerDiagnosticsView? telemetryOwner;
}

enum AndroidBatteryOptimizationStateView {
  notApplicable,
  exempt,
  notExempt,
}

final class AndroidOsDiagnosticsView {
  const AndroidOsDiagnosticsView({this.sdkInt, this.release});

  final int? sdkInt;
  final String? release;

  String get label {
    if (release == null && sdkInt == null) return '';
    final name = release == null ? 'Android' : 'Android $release';
    return sdkInt == null ? name : '$name / SDK $sdkInt';
  }
}

final class AndroidDeviceDiagnosticsView {
  AndroidDeviceDiagnosticsView({
    this.manufacturer,
    this.model,
    this.brand,
    Iterable<String> supportedAbis = const [],
  }) : supportedAbis = List<String>.unmodifiable(supportedAbis);

  final String? manufacturer;
  final String? model;
  final String? brand;
  final List<String> supportedAbis;

  String get label {
    final parts = [manufacturer, model]
        .whereType<String>()
        .where((value) => value.trim().isNotEmpty)
        .toList(growable: false);
    return parts.isEmpty ? brand ?? '' : parts.join(' ');
  }
}

final class AndroidMainLooperDiagnosticsView {
  const AndroidMainLooperDiagnosticsView({
    this.sessionStartedAt,
    this.lastPingAt,
    this.lastAckAt,
    this.pending,
    this.pendingLagMs,
    this.lastLagMs,
    this.maxLagMs,
    this.stallCount,
    this.lastStallAt,
    this.lastStallLagMs,
    this.lastStallStack,
  });

  final int? sessionStartedAt;
  final int? lastPingAt;
  final int? lastAckAt;
  final bool? pending;
  final int? pendingLagMs;
  final int? lastLagMs;
  final int? maxLagMs;
  final int? stallCount;
  final int? lastStallAt;
  final int? lastStallLagMs;
  final String? lastStallStack;
}

final class AndroidApplicationExitInfoView {
  const AndroidApplicationExitInfoView({
    required this.reason,
    required this.reasonCode,
    required this.timestamp,
    required this.importance,
    required this.status,
    required this.pssKb,
    required this.rssKb,
    required this.description,
  });

  final String reason;
  final int reasonCode;
  final int timestamp;
  final int importance;
  final int status;
  final int pssKb;
  final int rssKb;
  final String description;
}

sealed class HostPlatformDiagnosticsView {
  const HostPlatformDiagnosticsView();
}

/// Redacted evidence from one Android physical runtime and its exact route gate.
///
/// Opaque session-owner tokens deliberately do not cross the protobuf or Dart
/// model boundary.
final class AndroidVpnExactRouteDiagnosticsView {
  AndroidVpnExactRouteDiagnosticsView({
    this.serviceGeneration,
    this.tunGeneration,
    this.monitorGeneration,
    this.transactionStateRevision,
    this.networkRevision,
    this.commitRevision,
    this.routeGateGeneration,
    this.networkHandle,
    Iterable<String> dnsServers = const [],
    this.running,
    this.ready,
    this.cleanupPending,
    this.coordinatorPhase,
    this.failureStage,
    this.failureKind,
    this.failureDetail,
    this.sessionGeneration,
    this.sessionRevision,
    this.exactOwnerConsistent,
    this.exactTunGenerationConsistent,
    this.readyInvariantsSatisfied,
    this.routeAttemptCount,
    this.routeSuccessCount,
    this.protectRejectedCount,
    this.bindFailureCount,
    this.staleLeaseRejectedCount,
    this.invalidFdRejectedCount,
  }) : dnsServers = List<String>.unmodifiable(dnsServers);

  final int? serviceGeneration;
  final int? tunGeneration;
  final int? monitorGeneration;
  final int? transactionStateRevision;
  final int? networkRevision;
  final int? commitRevision;
  final int? routeGateGeneration;
  final int? networkHandle;
  final List<String> dnsServers;
  final bool? running;
  final bool? ready;
  final bool? cleanupPending;
  final String? coordinatorPhase;
  final String? failureStage;
  final String? failureKind;
  final String? failureDetail;
  final int? sessionGeneration;
  final int? sessionRevision;
  final bool? exactOwnerConsistent;
  final bool? exactTunGenerationConsistent;
  final bool? readyInvariantsSatisfied;
  final int? routeAttemptCount;
  final int? routeSuccessCount;
  final int? protectRejectedCount;
  final int? bindFailureCount;
  final int? staleLeaseRejectedCount;
  final int? invalidFdRejectedCount;
}

/// Exact process Service and tunnel cursor which own one OP218 capture.
///
/// The opaque cursor remains typed for equality with OP214. Diagnostic text
/// renderers must omit it.
final class AndroidVpnServiceDiagnosticsBindingView {
  const AndroidVpnServiceDiagnosticsBindingView({
    required this.servicePresent,
    this.serviceGeneration,
    this.tunnelSession,
    this.resourceRevision,
    required this.resourceRouteAtomic,
    this.capturedAt,
  });

  final bool servicePresent;
  final int? serviceGeneration;
  final TunnelSessionCursorView? tunnelSession;
  final int? resourceRevision;
  final bool resourceRouteAtomic;
  final int? capturedAt;
}

final class AndroidVpnDataPlaneDiagnosticsView {
  AndroidVpnDataPlaneDiagnosticsView({
    this.resourceRevision,
    this.tunOpen,
    this.networkMonitorRunning,
    this.networkReady,
    this.establishedVpnUnderlayApplied,
    this.systemDnsPublished,
    this.lastAcceptedNetworkRevision,
    Iterable<String> publishedSystemDnsServers = const [],
    this.socketProtectorAttached,
    this.socketProtectorGeneration,
    this.protectAttemptCount,
    this.protectSuccessCount,
    this.protectFailureCount,
    this.protectWithoutOwnerCount,
    this.owningAppRoutedInsideVpn,
    this.exactPhysicalRoute,
    this.serviceBinding,
  }) : publishedSystemDnsServers =
            List<String>.unmodifiable(publishedSystemDnsServers);

  final int? resourceRevision;
  final bool? tunOpen;
  final bool? networkMonitorRunning;
  final bool? networkReady;
  final bool? establishedVpnUnderlayApplied;
  final bool? systemDnsPublished;
  final int? lastAcceptedNetworkRevision;
  final List<String> publishedSystemDnsServers;
  final bool? socketProtectorAttached;
  final int? socketProtectorGeneration;
  final int? protectAttemptCount;
  final int? protectSuccessCount;
  final int? protectFailureCount;
  final int? protectWithoutOwnerCount;
  final bool? owningAppRoutedInsideVpn;
  final AndroidVpnExactRouteDiagnosticsView? exactPhysicalRoute;
  final AndroidVpnServiceDiagnosticsBindingView? serviceBinding;
}

/// Anonymous counters for a single Android TUN listener. The previous
/// sample is historical evidence only, never a substitute for current.
final class AndroidVpnContinuityDiagnosticsView {
  const AndroidVpnContinuityDiagnosticsView({this.current, this.previous});

  final AndroidVpnContinuitySampleView? current;
  final AndroidVpnContinuitySampleView? previous;
}

final class AndroidVpnContinuitySampleView {
  const AndroidVpnContinuitySampleView({
    required this.sampledUnixMs,
    required this.startedUnixMs,
    required this.readerSupported,
    required this.readerExited,
    required this.tcpAcceptExited,
    required this.readFailures,
    required this.tcpAcceptFailures,
    required this.readBatches,
    required this.awaitingUnderlay,
    required this.awaitingPlan,
    required this.underlayChanges,
    required this.handoffExpired,
    required this.handoffResumed,
    required this.wakeRefreshes,
    required this.dnsUdpReceived,
    required this.dnsUdpWritten,
    required this.dnsUdpDeadlines,
    required this.dnsUdpWriteErrors,
    required this.dnsUdpHandoffFailed,
    required this.dnsUdpServerFailure,
  });

  final int sampledUnixMs;
  final int startedUnixMs;
  final bool readerSupported;
  final bool readerExited;
  final bool tcpAcceptExited;
  final int readFailures;
  final int tcpAcceptFailures;
  final int readBatches;
  final bool awaitingUnderlay;
  final bool awaitingPlan;
  final int underlayChanges;
  final int handoffExpired;
  final int handoffResumed;
  final int wakeRefreshes;
  final int dnsUdpReceived;
  final int dnsUdpWritten;
  final int dnsUdpDeadlines;
  final int dnsUdpWriteErrors;
  final int dnsUdpHandoffFailed;
  final int dnsUdpServerFailure;
}

final class AndroidHostDiagnosticsView extends HostPlatformDiagnosticsView {
  AndroidHostDiagnosticsView({
    this.os,
    this.device,
    this.batteryOptimization,
    this.mainLooper,
    this.nativeInput,
    this.previousNativeInput,
    Iterable<AndroidApplicationExitInfoView> recentApplicationExits = const [],
    this.vpnDataPlane,
    this.vpnContinuity,
  }) : recentApplicationExits =
            List<AndroidApplicationExitInfoView>.unmodifiable(
          recentApplicationExits,
        );

  final AndroidOsDiagnosticsView? os;
  final AndroidDeviceDiagnosticsView? device;
  final AndroidBatteryOptimizationStateView? batteryOptimization;
  final AndroidMainLooperDiagnosticsView? mainLooper;
  final PointerInputDiagnosticsView? nativeInput;
  final PointerInputDiagnosticsView? previousNativeInput;
  final List<AndroidApplicationExitInfoView> recentApplicationExits;
  final AndroidVpnDataPlaneDiagnosticsView? vpnDataPlane;
  final AndroidVpnContinuityDiagnosticsView? vpnContinuity;
}

enum HostDiagnosticSectionView {
  application,
  ui,
  platform,
}

final class HostDiagnosticCollectionIssueView {
  const HostDiagnosticCollectionIssueView({
    required this.section,
    required this.code,
    required this.message,
    required this.retryable,
  });

  final HostDiagnosticSectionView section;
  final int code;
  final String message;
  final bool retryable;
}

final class HostDiagnosticsView {
  HostDiagnosticsView({
    this.app,
    this.ui,
    this.observedAt,
    Iterable<HostDiagnosticCollectionIssueView> collectionIssues = const [],
    this.platform,
  }) : collectionIssues = List<HostDiagnosticCollectionIssueView>.unmodifiable(
          collectionIssues,
        );

  final HostApplicationDiagnosticsView? app;
  final UiHostDiagnosticsView? ui;
  final int? observedAt;
  final List<HostDiagnosticCollectionIssueView> collectionIssues;
  final HostPlatformDiagnosticsView? platform;

  AndroidHostDiagnosticsView? get android => switch (platform) {
        final AndroidHostDiagnosticsView value => value,
        _ => null,
      };

  bool get hasDiagnostics =>
      app != null ||
      ui != null ||
      observedAt != null ||
      collectionIssues.isNotEmpty ||
      platform != null;
}
