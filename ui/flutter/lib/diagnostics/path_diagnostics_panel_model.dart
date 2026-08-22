import '../bridge/models.dart';
import 'connection_readiness.dart';
import 'diagnostic_findings.dart';
import 'path_probe_coverage.dart';
import 'status_classifier.dart';

enum PathDiagnosticsPrimaryActionKind { probePaths, startTunnel }

enum PathDiagnosticsAttentionKind { none, tunnel, runtime }

class PathDiagnosticsPanelModel {
  const PathDiagnosticsPanelModel({
    required this.action,
    required this.diagnosticState,
    required this.primaryAction,
    required this.primaryActionEnabled,
    required this.primaryActionShowsProgress,
    required this.exportDiagnosticsEnabled,
    required this.exportDiagnosticsInProgress,
    required this.showSecondaryAction,
    required this.secondaryActionEnabled,
    required this.probeInputEnabled,
    required this.probePresetEnabled,
    required this.showTunnelDetails,
    required this.showTunnelDiagnostics,
    required this.attention,
    required this.resultItems,
    required this.resultCoverage,
  });

  final TunnelActionState action;
  final String diagnosticState;
  final PathDiagnosticsPrimaryActionKind primaryAction;
  final bool primaryActionEnabled;
  final bool primaryActionShowsProgress;
  final bool exportDiagnosticsEnabled;
  final bool exportDiagnosticsInProgress;
  final bool showSecondaryAction;
  final bool secondaryActionEnabled;
  final bool probeInputEnabled;
  final bool probePresetEnabled;
  final bool showTunnelDetails;
  final bool showTunnelDiagnostics;
  final PathDiagnosticsAttentionKind attention;
  final List<PathProbeItemView> resultItems;
  final PathProbeCoverage? resultCoverage;
}

PathDiagnosticsPanelModel pathDiagnosticsPanelModel({
  required ProfileView? profile,
  RuntimeConfigView? runtimeConfig,
  required bool busy,
  bool stopInProgress = false,
  bool failureResolutionInProgress = false,
  required TunnelStatusView tunnelStatus,
  required PathProbeResultView? result,
  required bool exportingDiagnostics,
}) {
  final action = TunnelActionState(
    state: tunnelStatus.lifecycle.state,
    session: tunnelStatus.lifecycle.session,
    hasProfile: profile != null,
    busy: busy,
    stopInProgress: stopInProgress,
    failureResolutionInProgress: failureResolutionInProgress,
  );
  final diagnosticStateKey = diagnosticState(
    tunnelStatus,
    result,
    runtimeConfig: runtimeConfig,
  );
  final showRuntimeAttention = runtimeStatusNeedsAttention(diagnosticStateKey);
  final showTunnelDetails =
      action.isPending || action.isError || showRuntimeAttention;
  final attention = !showTunnelDetails
      ? PathDiagnosticsAttentionKind.none
      : action.isPending || action.isError
          ? PathDiagnosticsAttentionKind.tunnel
          : PathDiagnosticsAttentionKind.runtime;
  final primaryAction = action.isRunning
      ? PathDiagnosticsPrimaryActionKind.probePaths
      : PathDiagnosticsPrimaryActionKind.startTunnel;
  return PathDiagnosticsPanelModel(
    action: action,
    diagnosticState: diagnosticStateKey,
    primaryAction: primaryAction,
    primaryActionEnabled: action.isRunning ? !busy : action.canStart,
    primaryActionShowsProgress:
        primaryAction == PathDiagnosticsPrimaryActionKind.startTunnel &&
            action.isPending,
    exportDiagnosticsEnabled: !busy && !exportingDiagnostics,
    exportDiagnosticsInProgress: exportingDiagnostics,
    showSecondaryAction: action.isPending || action.isError,
    secondaryActionEnabled: action.canRunSecondaryAction,
    probeInputEnabled: !busy,
    probePresetEnabled: !busy,
    showTunnelDetails: showTunnelDetails,
    showTunnelDiagnostics:
        showTunnelDetails && tunnelStatus.runtime.hasEvidence,
    attention: attention,
    resultItems: result?.results ?? const <PathProbeItemView>[],
    resultCoverage:
        result == null ? null : PathProbeCoverage.fromResult(result),
  );
}
