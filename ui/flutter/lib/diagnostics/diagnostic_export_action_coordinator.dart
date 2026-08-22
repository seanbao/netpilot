import '../app_operation_state.dart';
import '../bridge/models.dart';
import 'diagnostic_export.dart';
import 'diagnostic_export_coordinator.dart';
import 'diagnostic_export_policy.dart';
import 'diagnostic_export_state.dart';

typedef DiagnosticExportRunner = Future<DiagnosticExportCoordinatorResult>
    Function({
  required UiOperationState current,
  required DiagnosticExportContinuationGuard canContinue,
  required DiagnosticFlutterProfileCandidateV1? profile,
  required DiagnosticFlutterPathProbeCandidateV1? pathProbe,
  required DiagnosticFlutterCompiledPreviewCandidateV1? compiledPreview,
  required DiagnosticFlutterStartupSelfTestCandidateV1? startupSelfTest,
  required DiagnosticExportEvidenceLevel evidenceLevel,
  required DiagnosticExportReportBuilder buildReport,
  required int maxObservations,
  required int maxMetricSamples,
});

typedef DiagnosticExportProgressProvider = bool Function();
typedef DiagnosticExportOperationProvider = UiOperationState Function();
typedef DiagnosticExportProfileProvider = ProfileView? Function();
typedef DiagnosticExportPathProbeProvider = PathProbeResultView? Function();
typedef DiagnosticExportCompiledPreviewProvider
    = DiagnosticFlutterCompiledPreviewCandidateV1? Function();
typedef DiagnosticExportStartupSelfTestProvider
    = DiagnosticFlutterStartupSelfTestCandidateV1? Function();
typedef DiagnosticExportActiveChecker = bool Function();
typedef DiagnosticExportNoticeDismissCanceller = void Function();
typedef DiagnosticExportStartApplier = void Function(
  DiagnosticExportUiUpdate update,
);
typedef DiagnosticExportResultApplier = void Function(
  DiagnosticExportCoordinatorResult result,
);
typedef DiagnosticExportFinishedApplier = void Function(
  DiagnosticExportUiUpdate update,
);
typedef DiagnosticExportNoticeDismissScheduler = void Function();
typedef DiagnosticExportEndNotifier = void Function();

class DiagnosticExportActionCoordinator {
  DiagnosticExportActionCoordinator({
    required DiagnosticExportRunner exportDiagnostics,
  }) : _exportDiagnostics = exportDiagnostics;

  final DiagnosticExportRunner _exportDiagnostics;
  Object? _activeExport;

  Future<void> export({
    required DiagnosticExportProgressProvider isExportInProgress,
    required DiagnosticExportNoticeDismissCanceller cancelNoticeDismiss,
    required DiagnosticExportOperationProvider currentOperation,
    required DiagnosticExportProfileProvider currentProfile,
    required DiagnosticExportPathProbeProvider currentPathProbeResult,
    required DiagnosticExportCompiledPreviewProvider currentCompiledPreview,
    required DiagnosticExportStartupSelfTestProvider currentStartupSelfTest,
    required DiagnosticExportEvidenceLevel evidenceLevel,
    required DiagnosticExportReportBuilder buildReport,
    required int maxObservations,
    required int maxMetricSamples,
    required DiagnosticExportActiveChecker isActive,
    required DiagnosticExportStartApplier applyStart,
    required DiagnosticExportResultApplier applyResult,
    required DiagnosticExportFinishedApplier applyFinished,
    required DiagnosticExportNoticeDismissScheduler scheduleNoticeDismiss,
    required DiagnosticExportEndNotifier notifyExportEnd,
  }) async {
    if (isExportInProgress()) {
      return;
    }

    // Freeze UI inputs before starting asynchronous work or notifying
    // listeners. Runtime is loaded directly for this profile. The cached path
    // probe is forwarded only so the capture can require its exact Host owner;
    // an unbound result is removed before report generation.
    final currentProfileSnapshot = currentProfile();
    final profileSnapshot = currentProfileSnapshot == null
        ? null
        : DiagnosticFlutterProfileCandidateV1.fromProfile(
            currentProfileSnapshot,
          );
    final currentPathProbeResultSnapshot = currentPathProbeResult();
    final pathProbeSnapshot = currentPathProbeResultSnapshot == null
        ? null
        : DiagnosticFlutterPathProbeCandidateV1.fromResult(
            currentPathProbeResultSnapshot,
          );
    final compiledPreviewSnapshot = currentCompiledPreview();
    final startupSelfTestSnapshot = currentStartupSelfTest();
    cancelNoticeDismiss();
    final startUpdate = diagnosticExportStartUpdate(currentOperation());
    final operationOwner = startUpdate.operation;
    final exportOwner = Object();
    _activeExport = exportOwner;
    var startAttempted = false;
    bool canContinue() =>
        identical(_activeExport, exportOwner) &&
        isActive() &&
        identical(currentOperation(), operationOwner);

    try {
      // Claim cleanup before invoking the callback: it may publish the busy
      // state and then throw, and that partial publication still needs an
      // exact finished update.
      startAttempted = true;
      applyStart(startUpdate);
      final result = await _exportDiagnostics(
        current: operationOwner,
        canContinue: canContinue,
        profile: profileSnapshot,
        pathProbe: pathProbeSnapshot,
        compiledPreview: compiledPreviewSnapshot,
        startupSelfTest: startupSelfTestSnapshot,
        evidenceLevel: evidenceLevel,
        buildReport: buildReport,
        maxObservations: maxObservations,
        maxMetricSamples: maxMetricSamples,
      );
      if (!canContinue() || result.isCancelled) {
        return;
      }
      applyResult(result);
      if (result.shouldDismissNotice &&
          identical(_activeExport, exportOwner) &&
          isActive() &&
          identical(currentOperation(), result.uiUpdate.operation)) {
        scheduleNoticeDismiss();
      }
    } finally {
      if (startAttempted && identical(_activeExport, exportOwner)) {
        try {
          if (isActive()) {
            try {
              // An unrelated UI operation may replace the export message
              // while this export still owns the busy lease. Preserve that
              // operation, but never settle a newer export's lease.
              applyFinished(
                diagnosticExportFinishedUpdate(currentOperation()),
              );
            } finally {
              if (identical(_activeExport, exportOwner)) {
                notifyExportEnd();
              }
            }
          }
        } finally {
          if (identical(_activeExport, exportOwner)) {
            _activeExport = null;
          }
        }
      }
    }
  }
}
