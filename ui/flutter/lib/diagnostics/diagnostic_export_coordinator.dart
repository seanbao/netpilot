import '../app_operation_state.dart';
import '../bridge/models.dart';
import 'diagnostic_export.dart';
import 'diagnostic_export_policy.dart';
import 'diagnostic_export_state.dart';

typedef DiagnosticExportHeartbeatSender = Future<void> Function(String reason);
typedef DiagnosticExportWriter = Future<ExportDiagnosticsResultView> Function(
  String text, {
  required String fileName,
});
typedef DiagnosticExportClock = DateTime Function();
typedef DiagnosticExportContinuationGuard = bool Function();

class DiagnosticExportCoordinatorResult {
  const DiagnosticExportCoordinatorResult({
    required this.uiUpdate,
    this.runtimeConfigSnapshot,
    this.bundle,
    this.exportResult,
    this.isCancelled = false,
  });

  DiagnosticExportCoordinatorResult.cancelled({
    required UiOperationState current,
    RuntimeConfigView? runtimeConfigSnapshot,
  }) : this(
          uiUpdate: DiagnosticExportUiUpdate(
            exportInProgress: true,
            operation: current,
          ),
          runtimeConfigSnapshot: runtimeConfigSnapshot,
          isCancelled: true,
        );

  final DiagnosticExportUiUpdate uiUpdate;
  final RuntimeConfigView? runtimeConfigSnapshot;
  final DiagnosticExportBundle? bundle;
  final ExportDiagnosticsResultView? exportResult;
  final bool isCancelled;

  bool get shouldDismissNotice => uiUpdate.dismissNotice;
}

class DiagnosticExportCoordinator {
  const DiagnosticExportCoordinator({
    required DiagnosticExportHeartbeatSender sendHeartbeat,
    required DiagnosticExportTunnelStatusLoader loadTunnelStatus,
    required DiagnosticExportHostDiagnosticsLoader loadHostDiagnostics,
    required DiagnosticExportUiPreferencesLoader loadUiPreferences,
    required DiagnosticExportNotificationPermissionLoader
        loadNotificationPermission,
    required RuntimeConfigSnapshotLoader loadRuntimeConfig,
    required DiagnosticExportProfileDetailLoader loadProfileDetail,
    required RuntimeObservationSnapshotLoader loadRuntimeObservationSnapshot,
    required RuntimeMetricSampleSnapshotLoader loadRuntimeMetricSampleSnapshot,
    required RuntimeChangeSnapshotLoader loadRuntimeChangeSnapshot,
    required DiagnosticExportWriter exportDiagnostics,
    DiagnosticExportClock? now,
  })  : _sendHeartbeat = sendHeartbeat,
        _loadTunnelStatus = loadTunnelStatus,
        _loadHostDiagnostics = loadHostDiagnostics,
        _loadUiPreferences = loadUiPreferences,
        _loadNotificationPermission = loadNotificationPermission,
        _loadRuntimeConfig = loadRuntimeConfig,
        _loadProfileDetail = loadProfileDetail,
        _loadRuntimeObservationSnapshot = loadRuntimeObservationSnapshot,
        _loadRuntimeMetricSampleSnapshot = loadRuntimeMetricSampleSnapshot,
        _loadRuntimeChangeSnapshot = loadRuntimeChangeSnapshot,
        _exportDiagnostics = exportDiagnostics,
        _now = now ?? DateTime.now;

  final DiagnosticExportHeartbeatSender _sendHeartbeat;
  final DiagnosticExportTunnelStatusLoader _loadTunnelStatus;
  final DiagnosticExportHostDiagnosticsLoader _loadHostDiagnostics;
  final DiagnosticExportUiPreferencesLoader _loadUiPreferences;
  final DiagnosticExportNotificationPermissionLoader
      _loadNotificationPermission;
  final RuntimeConfigSnapshotLoader _loadRuntimeConfig;
  final DiagnosticExportProfileDetailLoader _loadProfileDetail;
  final RuntimeObservationSnapshotLoader _loadRuntimeObservationSnapshot;
  final RuntimeMetricSampleSnapshotLoader _loadRuntimeMetricSampleSnapshot;
  final RuntimeChangeSnapshotLoader _loadRuntimeChangeSnapshot;
  final DiagnosticExportWriter _exportDiagnostics;
  final DiagnosticExportClock _now;

  Future<DiagnosticExportCoordinatorResult> export({
    required UiOperationState current,
    required DiagnosticExportContinuationGuard canContinue,
    required DiagnosticFlutterProfileCandidateV1? profile,
    DiagnosticFlutterPathProbeCandidateV1? pathProbe,
    DiagnosticFlutterCompiledPreviewCandidateV1? compiledPreview,
    DiagnosticFlutterStartupSelfTestCandidateV1? startupSelfTest,
    required DiagnosticExportEvidenceLevel evidenceLevel,
    required DiagnosticExportReportBuilder buildReport,
    required int maxObservations,
    required int maxMetricSamples,
  }) async {
    RuntimeConfigView? runtimeConfigSnapshot;
    try {
      if (!canContinue()) {
        return DiagnosticExportCoordinatorResult.cancelled(current: current);
      }
      await _sendHeartbeat('export_start');
      if (!canContinue()) {
        return DiagnosticExportCoordinatorResult.cancelled(current: current);
      }
      final bundle = await buildDiagnosticExportBundle(
        evidenceLevel: evidenceLevel,
        profile: profile,
        pathProbe: pathProbe,
        compiledPreview: compiledPreview,
        startupSelfTest: startupSelfTest,
        loadTunnelStatus: _loadTunnelStatus,
        loadHostDiagnostics: _loadHostDiagnostics,
        loadUiPreferences: _loadUiPreferences,
        loadNotificationPermission: _loadNotificationPermission,
        loadRuntimeConfig: _loadRuntimeConfig,
        loadProfileDetail: _loadProfileDetail,
        loadRuntimeObservationSnapshot: _loadRuntimeObservationSnapshot,
        loadRuntimeMetricSampleSnapshot: _loadRuntimeMetricSampleSnapshot,
        loadRuntimeChangeSnapshot: _loadRuntimeChangeSnapshot,
        buildReport: buildReport,
        maxObservations: maxObservations,
        maxMetricSamples: maxMetricSamples,
        captureClock: _now,
      );
      runtimeConfigSnapshot = bundle.runtimeConfigSnapshot;
      // Collection contains multiple asynchronous Host/Core reads. Recheck
      // the action owner before opening the external writer/SAF, not only
      // after it returns: a disposed or replaced action must have no write
      // side effects even when its frozen capture remains valid.
      if (!canContinue()) {
        return DiagnosticExportCoordinatorResult.cancelled(
          current: current,
          runtimeConfigSnapshot: runtimeConfigSnapshot,
        );
      }
      final exportResult = await _exportDiagnostics(
        bundle.text,
        fileName: diagnosticExportFileName(
          bundle.capture.reportGeneratedAt,
        ),
      );
      if (!canContinue()) {
        return DiagnosticExportCoordinatorResult.cancelled(
          current: current,
          runtimeConfigSnapshot: runtimeConfigSnapshot,
        );
      }
      return DiagnosticExportCoordinatorResult(
        uiUpdate: diagnosticExportResultUpdate(
          current: current,
          exported: exportResult.exported,
        ),
        runtimeConfigSnapshot: runtimeConfigSnapshot,
        bundle: bundle,
        exportResult: exportResult,
      );
    } catch (error) {
      if (!canContinue()) {
        return DiagnosticExportCoordinatorResult.cancelled(
          current: current,
          runtimeConfigSnapshot: runtimeConfigSnapshot,
        );
      }
      return DiagnosticExportCoordinatorResult(
        uiUpdate: diagnosticExportFailureUpdate(
          current: current,
          error: error,
        ),
        runtimeConfigSnapshot: runtimeConfigSnapshot,
      );
    }
  }
}
