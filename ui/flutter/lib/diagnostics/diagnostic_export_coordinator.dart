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

class DiagnosticExportCoordinatorResult {
  const DiagnosticExportCoordinatorResult({
    required this.uiUpdate,
    this.runtimeConfigSnapshot,
    this.bundle,
    this.exportResult,
  });

  final DiagnosticExportUiUpdate uiUpdate;
  final RuntimeConfigView? runtimeConfigSnapshot;
  final DiagnosticExportBundle? bundle;
  final ExportDiagnosticsResultView? exportResult;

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
      await _sendHeartbeat('export_start');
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
      final exportResult = await _exportDiagnostics(
        bundle.text,
        fileName: diagnosticExportFileName(
          bundle.capture.reportGeneratedAt,
        ),
      );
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
