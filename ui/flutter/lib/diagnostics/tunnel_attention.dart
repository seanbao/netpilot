import '../bridge/models.dart';

const tunnelAttentionEventLimit = 4;

enum TunnelAttentionTone { normal, error }

enum TunnelAttentionIconKind { status, error }

enum TunnelAttentionTitleKind { status, help }

enum TunnelAttentionBodyKind { pending, waitingPermission, error }

enum TunnelAttentionNextStepKind {
  none,
  waitingPermission,
  startRequestNotDelivered,
  startupNotFinished,
  permissionDenied,
  genericError,
}

enum TunnelAttentionLineKind {
  nextStep,
  serviceState,
  startProgress,
  watchdog,
  event,
}

class TunnelAttentionModel {
  const TunnelAttentionModel({
    required this.tone,
    required this.icon,
    required this.title,
    required this.body,
    required this.showExportAction,
    required this.showAppSettingsAction,
    required this.showBatterySettingsAction,
    required this.lines,
  });

  final TunnelAttentionTone tone;
  final TunnelAttentionIconKind icon;
  final TunnelAttentionTitleKind title;
  final TunnelAttentionBodyKind body;
  final bool showExportAction;
  final bool showAppSettingsAction;
  final bool showBatterySettingsAction;
  final List<TunnelAttentionLine> lines;
}

class TunnelAttentionLine {
  const TunnelAttentionLine.nextStep(this.nextStep)
      : kind = TunnelAttentionLineKind.nextStep,
        serviceActive = null,
        startRequestElapsedMs = 0,
        startRequestTimeoutMs = 0,
        event = null;

  const TunnelAttentionLine.serviceState(this.serviceActive)
      : kind = TunnelAttentionLineKind.serviceState,
        nextStep = TunnelAttentionNextStepKind.none,
        startRequestElapsedMs = 0,
        startRequestTimeoutMs = 0,
        event = null;

  const TunnelAttentionLine.startProgress({
    required this.startRequestElapsedMs,
    required this.startRequestTimeoutMs,
  })  : kind = TunnelAttentionLineKind.startProgress,
        nextStep = TunnelAttentionNextStepKind.none,
        serviceActive = null,
        event = null;

  const TunnelAttentionLine.watchdog()
      : kind = TunnelAttentionLineKind.watchdog,
        nextStep = TunnelAttentionNextStepKind.none,
        serviceActive = null,
        startRequestElapsedMs = 0,
        startRequestTimeoutMs = 0,
        event = null;

  const TunnelAttentionLine.event(this.event)
      : kind = TunnelAttentionLineKind.event,
        nextStep = TunnelAttentionNextStepKind.none,
        serviceActive = null,
        startRequestElapsedMs = 0,
        startRequestTimeoutMs = 0;

  final TunnelAttentionLineKind kind;
  final TunnelAttentionNextStepKind nextStep;
  final bool? serviceActive;
  final int startRequestElapsedMs;
  final int startRequestTimeoutMs;
  final TunnelStartupEvent? event;
}

/// Presentation wrapper over one typed runtime event.
///
/// The event is never reconstructed from a free-form log line. [status] is a
/// localization key derived from the optional typed lifecycle state.
class TunnelStartupEvent {
  const TunnelStartupEvent(this.event);

  final TunnelRuntimeEventView event;

  String get raw => event.detail;
  String get message => event.detail;
  String get status => switch (event.lifecycleState) {
        TunnelLifecycleStateView.awaitingAuthorization => 'waiting_permission',
        TunnelLifecycleStateView.failed => 'error',
        final state? => state.wireName,
        null => '',
      };

  bool get hasStatus => event.lifecycleState != null;
}

TunnelAttentionModel tunnelAttentionModel({
  required TunnelStatusView status,
  required HostDiagnosticsView? hostDiagnostics,
  bool exportDiagnosticsAvailable = false,
  bool appSettingsAvailable = false,
  bool batterySettingsAvailable = false,
}) {
  final lifecycle = status.lifecycle;
  final runtime = status.runtime;
  final transition = runtime.transition;
  final state = lifecycle.state;
  final isWaitingPermission =
      state == TunnelLifecycleStateView.awaitingAuthorization;
  final isError = state == TunnelLifecycleStateView.failed;
  final lines = <TunnelAttentionLine>[];
  final nextStep = tunnelAttentionNextStep(state, lifecycle.message);
  if (nextStep != TunnelAttentionNextStepKind.none) {
    lines.add(TunnelAttentionLine.nextStep(nextStep));
  }
  if (runtime.hostRuntimeActive case final active?) {
    lines.add(TunnelAttentionLine.serviceState(active));
  }
  final elapsedMs = transition.elapsedMs;
  final timeoutMs = transition.timeoutMs;
  if (elapsedMs != null &&
      elapsedMs > 0 &&
      timeoutMs != null &&
      timeoutMs > 0) {
    lines.add(TunnelAttentionLine.startProgress(
      startRequestElapsedMs: elapsedMs,
      startRequestTimeoutMs: timeoutMs,
    ));
  }
  if (!isError &&
      state == TunnelLifecycleStateView.starting &&
      transition.phase == TunnelTransitionPhaseView.requestingHostRuntime) {
    lines.add(const TunnelAttentionLine.watchdog());
  }
  lines.addAll(
    recentTunnelStartupEvents(runtime.events)
        .map((event) => TunnelAttentionLine.event(event)),
  );
  final batteryOptimization = hostDiagnostics?.android?.batteryOptimization;
  return TunnelAttentionModel(
    tone: isError ? TunnelAttentionTone.error : TunnelAttentionTone.normal,
    icon: isError
        ? TunnelAttentionIconKind.error
        : TunnelAttentionIconKind.status,
    title: isError
        ? TunnelAttentionTitleKind.help
        : TunnelAttentionTitleKind.status,
    body: isWaitingPermission
        ? TunnelAttentionBodyKind.waitingPermission
        : isError
            ? TunnelAttentionBodyKind.error
            : TunnelAttentionBodyKind.pending,
    showExportAction: exportDiagnosticsAvailable,
    showAppSettingsAction: isError && appSettingsAvailable,
    showBatterySettingsAction: isError &&
        batterySettingsAvailable &&
        batteryOptimization == AndroidBatteryOptimizationStateView.notExempt,
    lines: lines,
  );
}

TunnelAttentionNextStepKind tunnelAttentionNextStep(
  TunnelLifecycleStateView state,
  String message,
) {
  if (state == TunnelLifecycleStateView.awaitingAuthorization) {
    return TunnelAttentionNextStepKind.waitingPermission;
  }
  if (state != TunnelLifecycleStateView.failed) {
    return TunnelAttentionNextStepKind.none;
  }
  if (message.startsWith('Android did not deliver VpnService start within')) {
    return TunnelAttentionNextStepKind.startRequestNotDelivered;
  }
  if (message.startsWith('VPN startup did not finish within')) {
    return TunnelAttentionNextStepKind.startupNotFinished;
  }
  if (message == 'vpn permission denied') {
    return TunnelAttentionNextStepKind.permissionDenied;
  }
  return TunnelAttentionNextStepKind.genericError;
}

List<TunnelStartupEvent> recentTunnelStartupEvents(
  List<TunnelRuntimeEventView> events, {
  int limit = tunnelAttentionEventLimit,
}) {
  final recent =
      events.length > limit ? events.sublist(events.length - limit) : events;
  return recent.map(TunnelStartupEvent.new).toList(growable: false);
}
