import 'package:flutter/foundation.dart' show defaultTargetPlatform;

import '../app_strings.dart';
import '../bridge/models.dart';
import '../profile/profile_workspace_state.dart';
import 'diagnostic_export_policy.dart';
import 'diagnostic_report.dart';
import 'runtime_observation_snapshot.dart';
import 'runtime_session_scope.dart';
import 'startup_self_test_state.dart';

typedef RuntimeConfigSnapshotLoader = Future<RuntimeConfigView> Function(
  String profileId, {
  required int maxObservations,
  required int maxMetricSamples,
});
typedef RuntimeObservationSnapshotLoader
    = Future<RuntimeObservationSnapshotView> Function(
  RuntimeEvidenceOwner owner, {
  required CoreStateVersionView minimumStateVersion,
});
typedef RuntimeMetricSampleSnapshotLoader
    = Future<RuntimeMetricSampleSnapshotView> Function(
  RuntimeEvidenceOwner owner, {
  required CoreStateVersionView minimumStateVersion,
});
typedef RuntimeChangeSnapshotLoader = Future<RuntimeChangeSnapshotView>
    Function(
  String profileId, {
  required CoreStateVersionView minimumStateVersion,
});
typedef DiagnosticExportProfileDetailLoader = Future<ProfileDetailView>
    Function(
  String profileId, {
  required String expectedContentSha256,
  required CoreStateVersionView minimumStateVersion,
});

typedef DiagnosticExportTunnelStatusLoader = Future<TunnelStatusView>
    Function();
typedef DiagnosticExportHostDiagnosticsLoader = Future<HostDiagnosticsView>
    Function();
typedef DiagnosticExportUiPreferencesLoader = Future<UiPreferencesView>
    Function();
typedef DiagnosticExportNotificationPermissionLoader
    = Future<NotificationPermissionView> Function();

typedef DiagnosticExportReportBuilder = String Function(
  DiagnosticExportCapture capture,
);

typedef DiagnosticStopwatchFactory = Stopwatch Function();

enum DiagnosticCoreOperationStatusV1 {
  notRequested,
  unavailable,
  available,
}

enum DiagnosticCoreCoverageV1 {
  notRequested,
  unavailable,
  boundedProfileWindow,
  boundedProfileWindowFallback,
  exactProfileDetail,
  exactOwnerSnapshot,
  exactProfileSnapshot,
}

enum DiagnosticHostPreferencesBindingV1 {
  notRequested,
  stableWithinHostBracket,
  unavailable,
  changedDuringCapture,
}

enum DiagnosticReportLanguageBindingV1 {
  stableHostPreferences,
  deterministicFallback,
}

final class DiagnosticExportRequestContextV1 {
  DiagnosticExportRequestContextV1({
    required this.evidenceLevel,
    required this.maxObservations,
    required this.maxMetricSamples,
  }) {
    if (maxObservations < 0 || maxMetricSamples < 0) {
      throw const FormatException(
        'diagnostic export request limits must be non-negative',
      );
    }
  }

  final DiagnosticExportEvidenceLevel evidenceLevel;
  final int maxObservations;
  final int maxMetricSamples;
}

final class DiagnosticHostPreferencesSnapshotV1 {
  const DiagnosticHostPreferencesSnapshotV1({
    required this.language,
    required this.smartRouting,
    required this.generation,
  });

  factory DiagnosticHostPreferencesSnapshotV1.fromView(
    UiPreferencesView preferences,
  ) =>
      DiagnosticHostPreferencesSnapshotV1(
        language: preferences.language,
        smartRouting: preferences.smartRouting,
        generation: preferences.generation,
      );

  final String language;
  final bool smartRouting;
  final int generation;
}

/// The durable Host authority observed before and after the sequential capture.
final class DiagnosticHostAuthorityVectorV1 {
  const DiagnosticHostAuthorityVectorV1({
    required this.beforeStateVersion,
    required this.afterStateVersion,
    required this.durableStable,
    this.preferencesBinding = DiagnosticHostPreferencesBindingV1.notRequested,
    this.preferences,
  }) : assert(
          (preferencesBinding ==
                  DiagnosticHostPreferencesBindingV1.stableWithinHostBracket) ==
              (preferences != null),
          'only stable bracketed Host preferences may retain a snapshot',
        );

  final HostStateVersionView beforeStateVersion;
  final HostStateVersionView afterStateVersion;
  final bool durableStable;
  final DiagnosticHostPreferencesBindingV1 preferencesBinding;
  final DiagnosticHostPreferencesSnapshotV1? preferences;

  bool get preferencesComplete =>
      preferencesBinding == DiagnosticHostPreferencesBindingV1.notRequested ||
      preferencesBinding ==
          DiagnosticHostPreferencesBindingV1.stableWithinHostBracket;
}

/// OP218 is one sequential collection of typed sections, not a global cut.
final class DiagnosticOp218CaptureVectorV1 {
  const DiagnosticOp218CaptureVectorV1({
    required this.available,
    required this.partial,
    required this.collectionIssueCount,
    required this.collectionCompletedUnixMs,
    required this.dataPlaneAvailable,
    required this.dataPlaneLocalAtomic,
    required this.exactSessionBound,
  });

  String get collectionScope => 'sequential_typed_sections';

  final bool available;
  final bool partial;
  final int collectionIssueCount;

  /// Host-reported completion time for the sequential OP218 collection.
  ///
  /// It is not a common sampling timestamp and proves no cross-section
  /// atomicity.
  final int? collectionCompletedUnixMs;
  final bool dataPlaneAvailable;
  final bool dataPlaneLocalAtomic;
  final bool exactSessionBound;
}

/// Version and completeness facts for one Core diagnostic operation.
final class DiagnosticCoreOperationCaptureV1 {
  const DiagnosticCoreOperationCaptureV1._({
    required this.status,
    required this.stateVersion,
    required this.coverage,
    required this.complete,
    required this.drainComplete,
    required this.retentionSaturationKnown,
    required this.retentionSaturated,
  });

  const DiagnosticCoreOperationCaptureV1.notRequested()
      : this._(
          status: DiagnosticCoreOperationStatusV1.notRequested,
          stateVersion: null,
          coverage: DiagnosticCoreCoverageV1.notRequested,
          complete: false,
          drainComplete: false,
          retentionSaturationKnown: false,
          retentionSaturated: false,
        );

  const DiagnosticCoreOperationCaptureV1.unavailable({
    DiagnosticCoreCoverageV1 coverage = DiagnosticCoreCoverageV1.unavailable,
  }) : this._(
          status: DiagnosticCoreOperationStatusV1.unavailable,
          stateVersion: null,
          coverage: coverage,
          complete: false,
          drainComplete: false,
          retentionSaturationKnown: false,
          retentionSaturated: false,
        );

  const DiagnosticCoreOperationCaptureV1.available({
    required CoreStateVersionView stateVersion,
    required DiagnosticCoreCoverageV1 coverage,
    required bool complete,
    required bool drainComplete,
    required bool retentionSaturationKnown,
    required bool retentionSaturated,
  }) : this._(
          status: DiagnosticCoreOperationStatusV1.available,
          stateVersion: stateVersion,
          coverage: coverage,
          complete: complete,
          drainComplete: drainComplete,
          retentionSaturationKnown: retentionSaturationKnown,
          retentionSaturated: retentionSaturated,
        );

  final DiagnosticCoreOperationStatusV1 status;
  final CoreStateVersionView? stateVersion;
  final DiagnosticCoreCoverageV1 coverage;
  final bool complete;
  final bool drainComplete;
  final bool retentionSaturationKnown;
  final bool retentionSaturated;
}

final class DiagnosticCoreCaptureVectorV1 {
  const DiagnosticCoreCaptureVectorV1({
    required this.op110,
    required this.op130,
    required this.op127,
    required this.op128,
    required this.op129,
  });

  final DiagnosticCoreOperationCaptureV1 op110;
  final DiagnosticCoreOperationCaptureV1 op130;
  final DiagnosticCoreOperationCaptureV1 op127;
  final DiagnosticCoreOperationCaptureV1 op128;
  final DiagnosticCoreOperationCaptureV1 op129;

  /// Available streams retain their own original Core versions. Different
  /// versions cannot support one joint Core-snapshot conclusion.
  bool get hasIndependentSnapshotVersions {
    final baseline = op110.stateVersion;
    return baseline != null &&
        [op130, op127, op128, op129].any(
          (operation) =>
              operation.status == DiagnosticCoreOperationStatusV1.available &&
              operation.stateVersion != baseline,
        );
  }
}

enum DiagnosticFlutterProfileBindingV1 {
  noProfile,
  selectedProfileWithoutHost,
  exactHostProfile,
  hostProfileWithoutSelection,
}

enum DiagnosticFlutterProfileDetailBindingV1 {
  notRequested,
  exactCoreState,
  provenanceUnavailable,
  coreStateUnavailable,
  loaderUnavailable,
  unavailable,
  ownerMismatch,
  coreStateMismatch,
}

/// The minimum immutable owner copied from the controller before listeners.
///
/// The cached detail payload is deliberately excluded. OP130 must hydrate the
/// report payload again and bind it to the exact OP110 Core state.
final class DiagnosticFlutterProfileCandidateV1 {
  const DiagnosticFlutterProfileCandidateV1({
    required this.profileId,
    required this.contentSha256,
  });

  factory DiagnosticFlutterProfileCandidateV1.fromProfile(
    ProfileView profile,
  ) =>
      DiagnosticFlutterProfileCandidateV1(
        profileId: profile.id,
        contentSha256: profile.contentSha256,
      );

  final String profileId;
  final String contentSha256;
}

/// The only parsed profile detail that report generation may consume.
final class DiagnosticProfileDetailSnapshotV1 {
  DiagnosticProfileDetailSnapshotV1.fromDetail(ProfileDetailView detail)
      : profile = detail.profile,
        updatedAt = detail.updatedAt,
        stateVersion = detail.stateVersion;

  final ProfileView profile;
  final int updatedAt;
  final CoreStateVersionView stateVersion;
}

enum DiagnosticFlutterPathProbeBindingV1 {
  notPresent,
  exactRuntimeOwner,
  runtimeOwnerUnavailable,
  provenanceUnavailable,
  ownerMismatch,
}

/// One immutable path-probe candidate frozen before export listeners run.
///
/// The cached result remains untrusted until the first Host read establishes
/// its exact runtime owner.
final class DiagnosticFlutterPathProbeCandidateV1 {
  const DiagnosticFlutterPathProbeCandidateV1._(this.result);

  factory DiagnosticFlutterPathProbeCandidateV1.fromResult(
    PathProbeResultView result,
  ) =>
      DiagnosticFlutterPathProbeCandidateV1._(result);

  final PathProbeResultView result;
}

enum DiagnosticFlutterCompiledPreviewBindingV1 {
  notPresent,
  exactBoundDraft,
  provenanceUnavailable,
  detachedDraft,
  draftOwnerMismatch,
  profileOwnerMismatch,
  coreStateUnavailable,
  coreStateMismatch,
  preferenceOwnerUnavailable,
  preferenceOwnerMismatch,
  expired,
}

enum DiagnosticFlutterStartupSelfTestBindingV1 {
  notRequested,
  notRun,
  exactRuntimeOwner,
  provenanceUnavailable,
  runtimeOwnerUnavailable,
  ownerMismatch,
}

/// One controller-owned startup self-test candidate frozen before listeners.
final class DiagnosticFlutterStartupSelfTestCandidateV1 {
  const DiagnosticFlutterStartupSelfTestCandidateV1({
    required this.outcome,
    required this.error,
    required this.attemptCount,
    required this.owner,
  }) : assert(attemptCount >= 0);

  final StartupSelfTestOutcome outcome;
  final String error;
  final int attemptCount;
  final StartupSelfTestOwnerV1? owner;
}

/// The only startup self-test result that report generation may consume.
final class DiagnosticStartupSelfTestSnapshotV1 {
  const DiagnosticStartupSelfTestSnapshotV1({
    required this.outcome,
    required this.error,
    required this.attemptCount,
    required this.owner,
  }) : assert(attemptCount > 0);

  final StartupSelfTestOutcome outcome;
  final String error;
  final int attemptCount;
  final StartupSelfTestOwnerV1 owner;
}

/// One Flutter cache candidate frozen together with its current editor owner.
///
/// The compiled payload is copied on construction. Provenance stays separate
/// until the capture verifies the selected profile, exact Core snapshot, and
/// decision-cache deadline.
final class DiagnosticFlutterCompiledPreviewCandidateV1 {
  DiagnosticFlutterCompiledPreviewCandidateV1({
    required CompiledProfilePreview preview,
    required this.editorCanPreview,
    required this.editorContentSha256,
    required this.editorSourceName,
    required this.editorProfileId,
    required this.editorBaseContentSha256,
    required this.smartRouting,
  })  : configHash = preview.hash ?? '',
        warnings = List<String>.unmodifiable(preview.warnings),
        runtimeRules =
            List<CompiledRuntimeRuleView>.unmodifiable(preview.runtimeRules),
        contentSha256 = preview.contentSha256,
        sourceName = preview.sourceName,
        baseProfileId = preview.baseProfileId,
        baseProfileContentSha256 = preview.baseProfileContentSha256,
        sourceStateVersion = preview.sourceStateVersion,
        previewSmartRouting = preview.smartRouting,
        validUntilUnixSeconds = preview.validUntilUnixSeconds {
    if (!preview.hasPreview) {
      throw ArgumentError.value(preview, 'preview', 'must contain a preview');
    }
  }

  final String configHash;
  final List<String> warnings;
  final List<CompiledRuntimeRuleView> runtimeRules;
  final String? contentSha256;
  final String? sourceName;
  final String? baseProfileId;
  final String? baseProfileContentSha256;
  final CoreStateVersionView? sourceStateVersion;
  final bool? previewSmartRouting;
  final int? validUntilUnixSeconds;
  final bool editorCanPreview;
  final String editorContentSha256;
  final String editorSourceName;
  final String? editorProfileId;
  final String? editorBaseContentSha256;
  final bool smartRouting;
}

/// The only compiled-preview payload that report generation may consume.
final class DiagnosticCompiledPreviewSnapshotV1 {
  DiagnosticCompiledPreviewSnapshotV1({
    required this.configHash,
    required Iterable<String> warnings,
    required Iterable<CompiledRuntimeRuleView> runtimeRules,
  })  : warnings = List<String>.unmodifiable(warnings),
        runtimeRules = List<CompiledRuntimeRuleView>.unmodifiable(runtimeRules);

  final String configHash;
  final List<String> warnings;
  final List<CompiledRuntimeRuleView> runtimeRules;
}

enum DiagnosticNotificationPermissionBindingV1 {
  notRequested,
  freshPointRead,
  unavailable,
}

final class DiagnosticNotificationPermissionSnapshotV1 {
  const DiagnosticNotificationPermissionSnapshotV1({
    required this.granted,
    required this.required,
    required this.requested,
  });

  factory DiagnosticNotificationPermissionSnapshotV1.fromView(
    NotificationPermissionView permission,
  ) =>
      DiagnosticNotificationPermissionSnapshotV1(
        granted: permission.granted,
        required: permission.required,
        requested: permission.requested,
      );

  final bool granted;
  final bool required;
  final bool requested;

  NotificationPermissionView toView() => NotificationPermissionView(
        granted: granted,
        required: required,
        requested: requested,
      );
}

/// Platform state sampled once during the client-side observation interval.
final class DiagnosticPlatformContextCaptureV1 {
  const DiagnosticPlatformContextCaptureV1({
    this.notificationPermissionBinding =
        DiagnosticNotificationPermissionBindingV1.notRequested,
    this.notificationPermission,
  }) : assert(
          (notificationPermissionBinding ==
                  DiagnosticNotificationPermissionBindingV1.freshPointRead) ==
              (notificationPermission != null),
          'only a fresh permission point read may retain its snapshot',
        );

  final DiagnosticNotificationPermissionBindingV1 notificationPermissionBinding;
  final DiagnosticNotificationPermissionSnapshotV1? notificationPermission;

  bool get complete =>
      notificationPermissionBinding ==
          DiagnosticNotificationPermissionBindingV1.notRequested ||
      notificationPermissionBinding ==
          DiagnosticNotificationPermissionBindingV1.freshPointRead;
}

/// Flutter-owned report context is frozen from an unversioned UI cache.
final class DiagnosticFlutterContextCaptureV1 {
  const DiagnosticFlutterContextCaptureV1({
    this.profileBinding = DiagnosticFlutterProfileBindingV1.noProfile,
    this.profileDetailBinding =
        DiagnosticFlutterProfileDetailBindingV1.notRequested,
    this.profileDetail,
    this.pathProbeBinding = DiagnosticFlutterPathProbeBindingV1.notPresent,
    this.pathProbeResult,
    this.compiledPreviewBinding =
        DiagnosticFlutterCompiledPreviewBindingV1.notPresent,
    this.compiledPreview,
    this.startupSelfTestBinding =
        DiagnosticFlutterStartupSelfTestBindingV1.notRequested,
    this.startupSelfTest,
  })  : assert(
          (profileDetailBinding ==
                  DiagnosticFlutterProfileDetailBindingV1.exactCoreState) ==
              (profileDetail != null),
          'only exact Core-bound profile detail may retain its payload',
        ),
        assert(
          (compiledPreviewBinding ==
                  DiagnosticFlutterCompiledPreviewBindingV1.exactBoundDraft) ==
              (compiledPreview != null),
          'only an exact compiled-preview binding may retain its payload',
        ),
        assert(
          (startupSelfTestBinding ==
                  DiagnosticFlutterStartupSelfTestBindingV1
                      .exactRuntimeOwner) ==
              (startupSelfTest != null),
          'only an exact startup self-test owner may retain its payload',
        );

  String get scope => 'cached_unversioned';
  bool get memberOfAtomicCut => false;
  final DiagnosticFlutterProfileBindingV1 profileBinding;
  final DiagnosticFlutterProfileDetailBindingV1 profileDetailBinding;
  final DiagnosticFlutterPathProbeBindingV1 pathProbeBinding;
  final DiagnosticFlutterCompiledPreviewBindingV1 compiledPreviewBinding;
  final DiagnosticFlutterStartupSelfTestBindingV1 startupSelfTestBinding;
  final DiagnosticProfileDetailSnapshotV1? profileDetail;

  /// Present only when the cached result carries provenance for the exact
  /// profile, session cursor, and artifact observed by the first Host read.
  final PathProbeResultView? pathProbeResult;
  final DiagnosticCompiledPreviewSnapshotV1? compiledPreview;
  final DiagnosticStartupSelfTestSnapshotV1? startupSelfTest;

  /// A cached profile may be inspected while the durable Host has no active
  /// profile. The inverse is incomplete: Host evidence would otherwise be
  /// reported without the Flutter profile context that produced the report.
  bool get profileComplete =>
      profileBinding !=
      DiagnosticFlutterProfileBindingV1.hostProfileWithoutSelection;
  bool get profileDetailComplete =>
      profileDetailBinding ==
          DiagnosticFlutterProfileDetailBindingV1.notRequested ||
      profileDetailBinding ==
          DiagnosticFlutterProfileDetailBindingV1.exactCoreState;
  bool get pathProbeComplete =>
      (pathProbeBinding == DiagnosticFlutterPathProbeBindingV1.notPresent ||
          pathProbeBinding ==
              DiagnosticFlutterPathProbeBindingV1.exactRuntimeOwner);
  bool get compiledPreviewComplete =>
      compiledPreviewBinding ==
          DiagnosticFlutterCompiledPreviewBindingV1.notPresent ||
      compiledPreviewBinding ==
          DiagnosticFlutterCompiledPreviewBindingV1.exactBoundDraft;
  bool get startupSelfTestComplete =>
      startupSelfTestBinding ==
          DiagnosticFlutterStartupSelfTestBindingV1.notRequested ||
      startupSelfTestBinding ==
          DiagnosticFlutterStartupSelfTestBindingV1.notRun ||
      startupSelfTestBinding ==
          DiagnosticFlutterStartupSelfTestBindingV1.exactRuntimeOwner;
  bool get complete =>
      profileComplete &&
      profileDetailComplete &&
      pathProbeComplete &&
      compiledPreviewComplete &&
      startupSelfTestComplete;
}

/// Explicit multi-authority version vector for one diagnostic export.
///
/// No set of local flags can promote this sequential Host/Core/Flutter capture
/// into one globally atomic cut. Timestamps only describe the client-side
/// observation interval.
final class DiagnosticCaptureVectorV1 {
  DiagnosticCaptureVectorV1({
    required this.captureStartedUnixMs,
    required this.captureCompletedUnixMs,
    required this.host,
    required this.op218,
    required this.core,
    required this.flutterContext,
    this.platformContext = const DiagnosticPlatformContextCaptureV1(),
    required Iterable<String> degradedReasons,
  }) : degradedReasons = List.unmodifiable(
          (degradedReasons.toSet().toList()..sort()),
        ) {
    if (captureStartedUnixMs <= 0 ||
        captureCompletedUnixMs < captureStartedUnixMs) {
      throw const FormatException(
        'diagnostic capture observation interval is invalid',
      );
    }
  }

  final int captureStartedUnixMs;
  final int captureCompletedUnixMs;
  final DiagnosticHostAuthorityVectorV1 host;
  final DiagnosticOp218CaptureVectorV1 op218;
  final DiagnosticCoreCaptureVectorV1 core;
  final DiagnosticFlutterContextCaptureV1 flutterContext;
  final DiagnosticPlatformContextCaptureV1 platformContext;
  final List<String> degradedReasons;

  bool get globalAtomic => false;
  bool get captureComplete =>
      host.durableStable &&
      host.preferencesComplete &&
      op218.available &&
      !op218.partial &&
      !core.hasIndependentSnapshotVersions &&
      _diagnosticProfileDetailCoreBindingComplete(core, flutterContext) &&
      _coreOperationComplete(core.op110) &&
      _coreOperationComplete(core.op130) &&
      _coreOperationComplete(core.op127) &&
      _coreOperationComplete(core.op128) &&
      _coreOperationComplete(core.op129) &&
      flutterContext.complete &&
      platformContext.complete &&
      degradedReasons.isEmpty;
}

bool _coreOperationComplete(DiagnosticCoreOperationCaptureV1 operation) =>
    switch (operation.status) {
      DiagnosticCoreOperationStatusV1.notRequested => true,
      DiagnosticCoreOperationStatusV1.unavailable => false,
      DiagnosticCoreOperationStatusV1.available => operation.complete,
    };

bool _diagnosticProfileDetailCoreBindingComplete(
  DiagnosticCoreCaptureVectorV1 core,
  DiagnosticFlutterContextCaptureV1 flutterContext,
) {
  switch (flutterContext.profileDetailBinding) {
    case DiagnosticFlutterProfileDetailBindingV1.notRequested:
      return core.op130.status == DiagnosticCoreOperationStatusV1.notRequested;
    case DiagnosticFlutterProfileDetailBindingV1.exactCoreState:
      final detail = flutterContext.profileDetail;
      return detail != null &&
          core.op110.status == DiagnosticCoreOperationStatusV1.available &&
          core.op130.status == DiagnosticCoreOperationStatusV1.available &&
          core.op130.coverage == DiagnosticCoreCoverageV1.exactProfileDetail &&
          core.op110.stateVersion == detail.stateVersion &&
          core.op130.stateVersion == detail.stateVersion;
    case DiagnosticFlutterProfileDetailBindingV1.provenanceUnavailable:
    case DiagnosticFlutterProfileDetailBindingV1.coreStateUnavailable:
    case DiagnosticFlutterProfileDetailBindingV1.loaderUnavailable:
    case DiagnosticFlutterProfileDetailBindingV1.unavailable:
    case DiagnosticFlutterProfileDetailBindingV1.ownerMismatch:
    case DiagnosticFlutterProfileDetailBindingV1.coreStateMismatch:
      return false;
  }
}

/// One report input collected across explicitly independent authorities.
///
/// OP218 may additionally carry an exact VpnService/session binding. The
/// surrounding OP214 bracket and the internal OP218 binding are verified
/// independently; missing or legacy evidence remains explicitly unverified.
final class DiagnosticExportCapture {
  const DiagnosticExportCapture({
    required this.tunnelStatus,
    required this.hostDiagnostics,
    required this.hostDiagnosticsRefreshMs,
    required this.hostDiagnosticsRefreshError,
    required this.hostStateVersion,
    required this.runtimeConfigSnapshot,
    required this.hostInternalSnapshotAtomicity,
    required this.hostExactSessionRefBound,
    required this.requestContext,
    required this.captureVector,
  });

  final TunnelStatusView tunnelStatus;
  final HostDiagnosticsView? hostDiagnostics;
  final int hostDiagnosticsRefreshMs;
  final String hostDiagnosticsRefreshError;
  final HostStateVersionView hostStateVersion;
  final RuntimeConfigView? runtimeConfigSnapshot;
  final bool hostInternalSnapshotAtomicity;
  final bool hostExactSessionRefBound;
  final DiagnosticExportRequestContextV1 requestContext;
  final DiagnosticCaptureVectorV1 captureVector;

  PathProbeResultView? get pathProbeResultSnapshot =>
      captureVector.flutterContext.pathProbeResult;
  ProfileView? get profileSnapshot =>
      captureVector.flutterContext.profileDetail?.profile;
  DiagnosticCompiledPreviewSnapshotV1? get compiledPreviewSnapshot =>
      captureVector.flutterContext.compiledPreview;
  DiagnosticStartupSelfTestSnapshotV1? get startupSelfTestSnapshot =>
      captureVector.flutterContext.startupSelfTest;
  DiagnosticHostPreferencesSnapshotV1? get hostPreferencesSnapshot =>
      captureVector.host.preferences;
  DiagnosticNotificationPermissionSnapshotV1?
      get notificationPermissionSnapshot =>
          captureVector.platformContext.notificationPermission;

  /// Report localization is never read from the page cache after capture.
  ///
  /// A stable Host preference supplies the language tag. An unavailable or
  /// unrequested preference uses one explicit English fallback while the
  /// existing Host preference binding still records capture completeness.
  DiagnosticReportLanguageBindingV1 get reportLanguageBinding =>
      hostPreferencesSnapshot == null
          ? DiagnosticReportLanguageBindingV1.deterministicFallback
          : DiagnosticReportLanguageBindingV1.stableHostPreferences;
  String get reportLanguageTag =>
      appLanguageFromCode(hostPreferencesSnapshot?.language ?? 'en').code;

  /// Report generation and age calculations use one captured instant.
  int get reportGeneratedAtUnixMs => captureVector.captureCompletedUnixMs;
  DateTime get reportGeneratedAt =>
      DateTime.fromMillisecondsSinceEpoch(reportGeneratedAtUnixMs);
  String get reportGeneratedAtIso => reportGeneratedAt.toIso8601String();
  int get reportNowSeconds => reportGeneratedAtUnixMs ~/ 1000;

  DiagnosticReportRenderContextV1 get reportRenderContext =>
      DiagnosticReportRenderContextV1(
        strings: AppStrings(appLanguageFromCode(reportLanguageTag),
            desktopPlatform: defaultTargetPlatform),
        languageTag: reportLanguageTag,
        evidenceLevel: requestContext.evidenceLevel,
        runtimeObservationExportLimit: requestContext.maxObservations,
        runtimeMetricSampleExportLimit: requestContext.maxMetricSamples,
        generatedAtUnixMs: reportGeneratedAtUnixMs,
      );
}

final class DiagnosticExportSnapshotException implements Exception {
  const DiagnosticExportSnapshotException(this.message);

  final String message;

  @override
  String toString() => 'Diagnostic export snapshot is inconsistent: $message';
}

class DiagnosticExportBundle {
  const DiagnosticExportBundle({
    required this.text,
    required this.capture,
    required this.runtimeRefreshMs,
    required this.runtimeRefreshError,
    required this.textGenerationMs,
  });

  final String text;
  final DiagnosticExportCapture capture;
  final int runtimeRefreshMs;
  final String runtimeRefreshError;
  final int textGenerationMs;

  RuntimeConfigView? get runtimeConfigSnapshot => capture.runtimeConfigSnapshot;
}

Future<DiagnosticExportBundle> buildDiagnosticExportBundle({
  DiagnosticExportEvidenceLevel evidenceLevel =
      DiagnosticExportEvidenceLevel.summary,
  required DiagnosticFlutterProfileCandidateV1? profile,
  DiagnosticFlutterPathProbeCandidateV1? pathProbe,
  DiagnosticFlutterCompiledPreviewCandidateV1? compiledPreview,
  DiagnosticFlutterStartupSelfTestCandidateV1? startupSelfTest,
  required DiagnosticExportTunnelStatusLoader loadTunnelStatus,
  required DiagnosticExportHostDiagnosticsLoader loadHostDiagnostics,
  required RuntimeConfigSnapshotLoader loadRuntimeConfig,
  DiagnosticExportProfileDetailLoader? loadProfileDetail,
  DiagnosticExportUiPreferencesLoader? loadUiPreferences,
  DiagnosticExportNotificationPermissionLoader? loadNotificationPermission,
  RuntimeObservationSnapshotLoader? loadRuntimeObservationSnapshot,
  RuntimeMetricSampleSnapshotLoader? loadRuntimeMetricSampleSnapshot,
  RuntimeChangeSnapshotLoader? loadRuntimeChangeSnapshot,
  required DiagnosticExportReportBuilder buildReport,
  required int maxObservations,
  required int maxMetricSamples,
  DiagnosticStopwatchFactory? stopwatchFactory,
  DateTime Function()? captureClock,
}) async {
  final requestContext = DiagnosticExportRequestContextV1(
    evidenceLevel: evidenceLevel,
    maxObservations: maxObservations,
    maxMetricSamples: maxMetricSamples,
  );
  final makeStopwatch = stopwatchFactory ?? Stopwatch.new;
  final now = captureClock ?? DateTime.now;
  final captureStartedUnixMs = now().millisecondsSinceEpoch;
  final tunnelStatusBefore = await loadTunnelStatus();
  final runtimeOwner = profile == null
      ? null
      : currentRuntimeEvidenceOwner(
          profileId: profile.profileId,
          tunnelStatus: tunnelStatusBefore,
        );
  final startupSelfTestOwnerBefore = profile == null
      ? null
      : startupSelfTestOwnerForStatus(
          profileId: profile.profileId,
          status: tunnelStatusBefore,
        );
  final flutterContext = _diagnosticFlutterContextCapture(
    selectedProfileId: profile?.profileId,
    hostProfileId: tunnelStatusBefore.lifecycle.profileId,
    pathProbeResult: pathProbe?.result,
    runtimeOwner: runtimeOwner,
  );
  final _DiagnosticPartition<UiPreferencesView>? preferencesBefore =
      loadUiPreferences == null
          ? null
          : await _captureDiagnosticPartition(loadUiPreferences);

  HostDiagnosticsView? hostDiagnostics;
  var hostDiagnosticsRefreshMs = 0;
  var hostDiagnosticsRefreshError = '';
  final hostStopwatch = makeStopwatch()..start();
  try {
    hostDiagnostics = await loadHostDiagnostics();
  } catch (error) {
    // OP218 is deliberately fail-closed: a failed read is represented as
    // unavailable. No caller-provided or controller-cached snapshot is reused.
    hostDiagnosticsRefreshError = error.toString();
  } finally {
    hostStopwatch.stop();
    hostDiagnosticsRefreshMs = hostStopwatch.elapsedMilliseconds;
  }

  final _DiagnosticPartition<NotificationPermissionView>? notificationRead =
      loadNotificationPermission == null
          ? null
          : await _captureDiagnosticPartition(loadNotificationPermission);

  RuntimeConfigView? runtimeConfigSnapshot;
  var runtimeRefreshMs = 0;
  var runtimeRefreshError = '';

  if (profile != null) {
    final runtimeStopwatch = makeStopwatch()..start();
    try {
      final runtimeResult = await _loadDiagnosticRuntimeSnapshot(
        profileId: profile.profileId,
        owner: runtimeOwner,
        loadRuntimeConfig: () => loadRuntimeConfig(
          profile.profileId,
          maxObservations: maxObservations,
          maxMetricSamples: maxMetricSamples,
        ),
        loadRuntimeObservationSnapshot: loadRuntimeObservationSnapshot,
        loadRuntimeMetricSampleSnapshot: loadRuntimeMetricSampleSnapshot,
        loadRuntimeChangeSnapshot: loadRuntimeChangeSnapshot,
      );
      runtimeConfigSnapshot = runtimeResult.config;
      runtimeRefreshError = runtimeResult.error;
    } on DiagnosticExportSnapshotException {
      rethrow;
    } catch (error) {
      runtimeConfigSnapshot = null;
      runtimeRefreshError = error.toString();
    } finally {
      runtimeStopwatch.stop();
      runtimeRefreshMs = runtimeStopwatch.elapsedMilliseconds;
    }
  }

  _DiagnosticPartition<ProfileDetailView>? profileDetailRead;
  if (profile != null &&
      runtimeConfigSnapshot != null &&
      loadProfileDetail != null &&
      _diagnosticProfileCandidateHasProvenance(profile)) {
    profileDetailRead = await _captureDiagnosticPartition(
      () => loadProfileDetail(
        profile.profileId,
        expectedContentSha256: profile.contentSha256,
        minimumStateVersion: runtimeConfigSnapshot!.stateVersion,
      ),
    );
  }

  final _DiagnosticPartition<UiPreferencesView>? preferencesAfter =
      loadUiPreferences == null
          ? null
          : await _captureDiagnosticPartition(loadUiPreferences);
  final tunnelStatusAfter = await loadTunnelStatus();
  final hostStateVersion = _verifyTunnelAuthorityBracket(
    tunnelStatusBefore,
    tunnelStatusAfter,
  );
  final hostPreferencesCapture = _diagnosticHostPreferencesCapture(
    requested: loadUiPreferences != null,
    before: preferencesBefore,
    after: preferencesAfter,
  );
  final notificationPermissionCapture =
      _diagnosticNotificationPermissionCapture(
    requested: loadNotificationPermission != null,
    read: notificationRead,
  );
  final hostBinding = _verifyHostDiagnosticsBinding(
    tunnelStatusAfter,
    hostDiagnostics,
  );
  final captureCompletedUnixMs = now().millisecondsSinceEpoch;
  final profileDetailCapture = _diagnosticFlutterProfileDetailCapture(
    candidate: profile,
    runtimeConfigSnapshot: runtimeConfigSnapshot,
    loaderAvailable: loadProfileDetail != null,
    detailRead: profileDetailRead,
  );
  final startupSelfTestOwnerAfter = profile == null
      ? null
      : startupSelfTestOwnerForStatus(
          profileId: profile.profileId,
          status: tunnelStatusAfter,
        );
  final startupSelfTestCapture = _diagnosticFlutterStartupSelfTestCapture(
    candidate: startupSelfTest,
    ownerBefore: startupSelfTestOwnerBefore,
    ownerAfter: startupSelfTestOwnerAfter,
  );
  final compiledPreviewCapture = _diagnosticFlutterCompiledPreviewCapture(
    candidate: compiledPreview,
    selectedProfile: profile,
    runtimeConfigSnapshot: runtimeConfigSnapshot,
    hostPreferencesBinding: hostPreferencesCapture.binding,
    hostPreferencesSnapshot: hostPreferencesCapture.snapshot,
    captureCompletedUnixMs: captureCompletedUnixMs,
  );
  final capturedFlutterContext = DiagnosticFlutterContextCaptureV1(
    profileBinding: flutterContext.profileBinding,
    profileDetailBinding: profileDetailCapture.binding,
    profileDetail: profileDetailCapture.snapshot,
    pathProbeBinding: flutterContext.pathProbeBinding,
    pathProbeResult: flutterContext.pathProbeResult,
    compiledPreviewBinding: compiledPreviewCapture.binding,
    compiledPreview: compiledPreviewCapture.snapshot,
    startupSelfTestBinding: startupSelfTestCapture.binding,
    startupSelfTest: startupSelfTestCapture.snapshot,
  );
  final captureVector = _buildDiagnosticCaptureVector(
    captureStartedUnixMs: captureStartedUnixMs,
    captureCompletedUnixMs: captureCompletedUnixMs,
    tunnelStatusBefore: tunnelStatusBefore,
    tunnelStatusAfter: tunnelStatusAfter,
    hostDiagnostics: hostDiagnostics,
    hostDiagnosticsRefreshError: hostDiagnosticsRefreshError,
    hostBinding: hostBinding,
    profileRequested: profile != null,
    runtimeOwner: runtimeOwner,
    runtimeConfigSnapshot: runtimeConfigSnapshot,
    runtimeRefreshError: runtimeRefreshError,
    runtimeChangeLoaderAvailable: loadRuntimeChangeSnapshot != null,
    flutterContext: capturedFlutterContext,
    hostPreferencesBinding: hostPreferencesCapture.binding,
    hostPreferencesSnapshot: hostPreferencesCapture.snapshot,
    platformContext: DiagnosticPlatformContextCaptureV1(
      notificationPermissionBinding: notificationPermissionCapture.binding,
      notificationPermission: notificationPermissionCapture.snapshot,
    ),
  );
  final capture = DiagnosticExportCapture(
    tunnelStatus: tunnelStatusAfter,
    hostDiagnostics: hostDiagnostics,
    hostDiagnosticsRefreshMs: hostDiagnosticsRefreshMs,
    hostDiagnosticsRefreshError: hostDiagnosticsRefreshError,
    hostStateVersion: hostStateVersion,
    runtimeConfigSnapshot: runtimeConfigSnapshot,
    hostInternalSnapshotAtomicity: hostBinding.internalSnapshotAtomicity,
    hostExactSessionRefBound: hostBinding.exactSessionRefBound,
    requestContext: requestContext,
    captureVector: captureVector,
  );

  final textStopwatch = makeStopwatch()..start();
  final report = buildReport(capture);
  textStopwatch.stop();

  return DiagnosticExportBundle(
    text: buildDiagnosticExportText(
      report: report,
      capture: capture,
      runtimeRefreshMs: runtimeRefreshMs,
      runtimeRefreshError: runtimeRefreshError,
      textGenerationMs: textStopwatch.elapsedMilliseconds,
    ),
    capture: capture,
    runtimeRefreshMs: runtimeRefreshMs,
    runtimeRefreshError: runtimeRefreshError,
    textGenerationMs: textStopwatch.elapsedMilliseconds,
  );
}

Future<_DiagnosticRuntimeSnapshotResult> _loadDiagnosticRuntimeSnapshot({
  required String profileId,
  required RuntimeEvidenceOwner? owner,
  required Future<RuntimeConfigView> Function() loadRuntimeConfig,
  required RuntimeObservationSnapshotLoader? loadRuntimeObservationSnapshot,
  required RuntimeMetricSampleSnapshotLoader? loadRuntimeMetricSampleSnapshot,
  required RuntimeChangeSnapshotLoader? loadRuntimeChangeSnapshot,
}) async {
  for (var attempt = 0; attempt < 2; attempt += 1) {
    final baseline = await loadRuntimeConfig();
    if (baseline.profileId != profileId) {
      throw DiagnosticExportSnapshotException(
        'runtime profile '
        '${baseline.profileId.isEmpty ? '<missing>' : baseline.profileId} '
        'does not match selected profile $profileId',
      );
    }
    final minimumStateVersion = baseline.stateVersion;

    _DiagnosticPartition<RuntimeObservationSnapshotView>? observations;
    _DiagnosticPartition<RuntimeMetricSampleSnapshotView>? metrics;
    _DiagnosticPartition<RuntimeChangeSnapshotView>? changes;
    final reads = <Future<_DiagnosticPartition<Object>>>[];

    if (owner != null &&
        loadRuntimeObservationSnapshot != null &&
        loadRuntimeMetricSampleSnapshot != null) {
      reads
        ..add(
          _captureDiagnosticPartition<Object>(
            () => loadRuntimeObservationSnapshot(
              owner,
              minimumStateVersion: minimumStateVersion,
            ),
          ),
        )
        ..add(
          _captureDiagnosticPartition<Object>(
            () => loadRuntimeMetricSampleSnapshot(
              owner,
              minimumStateVersion: minimumStateVersion,
            ),
          ),
        );
    }
    if (loadRuntimeChangeSnapshot != null) {
      reads.add(
        _captureDiagnosticPartition<Object>(
          () => loadRuntimeChangeSnapshot(
            profileId,
            minimumStateVersion: minimumStateVersion,
          ),
        ),
      );
    }
    final results = await Future.wait(reads);
    var resultIndex = 0;
    if (owner != null &&
        loadRuntimeObservationSnapshot != null &&
        loadRuntimeMetricSampleSnapshot != null) {
      observations =
          results[resultIndex++].cast<RuntimeObservationSnapshotView>();
      metrics = results[resultIndex++].cast<RuntimeMetricSampleSnapshotView>();
    }
    if (loadRuntimeChangeSnapshot != null) {
      changes = results[resultIndex].cast<RuntimeChangeSnapshotView>();
    }

    var config = baseline;
    Object? evidenceError;
    RuntimeSnapshotStateVersionMismatch? evidenceMismatch;
    if (owner != null) {
      if (loadRuntimeObservationSnapshot == null ||
          loadRuntimeMetricSampleSnapshot == null) {
        evidenceError = StateError(
          'exact runtime evidence snapshot loaders are unavailable',
        );
      } else if (observations!.error != null) {
        evidenceError = observations.error;
      } else if (metrics!.error != null) {
        evidenceError = metrics.error;
      } else {
        try {
          config = mergeExactRuntimeEvidenceSnapshots(
            config: baseline,
            owner: owner,
            observationSnapshot: observations.value!,
            metricSampleSnapshot: metrics.value!,
          );
        } on RuntimeSnapshotStateVersionMismatch catch (error) {
          evidenceMismatch = error;
          if (attempt == 0) {
            evidenceError = error;
          } else {
            try {
              config = assembleIndependentRuntimeEvidenceSnapshots(
                config: baseline,
                owner: owner,
                observationSnapshot: observations.value!,
                metricSampleSnapshot: metrics.value!,
              );
            } catch (error) {
              // Invalid owners, old versions and different lineages retain the
              // original bounded fallback; they are never independent evidence.
              evidenceError = error;
            }
          }
        } catch (error) {
          evidenceError = error;
        }
      }
    }

    Object? changeError;
    RuntimeSnapshotStateVersionMismatch? changeMismatch;
    if (changes != null) {
      if (changes.error != null) {
        changeError = changes.error;
      } else {
        try {
          config = mergeExactRuntimeChangeSnapshot(
            config: config,
            snapshot: changes.value!,
          );
        } on RuntimeSnapshotStateVersionMismatch catch (error) {
          changeMismatch = error;
          if (attempt == 0) {
            changeError = error;
          } else {
            try {
              config = assembleIndependentRuntimeChangeSnapshot(
                config: config,
                snapshot: changes.value!,
              );
            } catch (error) {
              changeError = error;
            }
          }
        } catch (error) {
          changeError = error;
        }
      }
    }

    // Keep the original one group retry. On its second attempt, individually
    // valid streams may be retained with their own versions, never as one
    // coherent Core snapshot. Real failures keep the bounded fallback.
    if (attempt == 0 && (evidenceMismatch != null || changeMismatch != null)) {
      continue;
    }

    var error = '';
    if (evidenceError != null) {
      error = _appendRuntimeRefreshError(
        error,
        'exact runtime evidence snapshots unavailable: $evidenceError',
      );
    }
    if (changeError != null) {
      error = _appendRuntimeRefreshError(
        error,
        'exact runtime-change snapshot unavailable: $changeError',
      );
    }
    return _DiagnosticRuntimeSnapshotResult(config: config, error: error);
  }
  throw StateError('diagnostic runtime snapshot coherence retry was exhausted');
}

final class _DiagnosticRuntimeSnapshotResult {
  const _DiagnosticRuntimeSnapshotResult({
    required this.config,
    required this.error,
  });

  final RuntimeConfigView config;
  final String error;
}

final class _DiagnosticPartition<T extends Object> {
  const _DiagnosticPartition.success(this.value) : error = null;
  const _DiagnosticPartition.failure(this.error) : value = null;

  final T? value;
  final Object? error;

  _DiagnosticPartition<R> cast<R extends Object>() {
    final failure = error;
    if (failure != null) {
      return _DiagnosticPartition<R>.failure(failure);
    }
    return _DiagnosticPartition<R>.success(value! as R);
  }
}

Future<_DiagnosticPartition<T>> _captureDiagnosticPartition<T extends Object>(
  Future<T> Function() load,
) async {
  try {
    return _DiagnosticPartition.success(await load());
  } catch (error) {
    return _DiagnosticPartition.failure(error);
  }
}

String _appendRuntimeRefreshError(String current, String next) =>
    current.isEmpty ? next : '$current; $next';

({
  DiagnosticHostPreferencesBindingV1 binding,
  DiagnosticHostPreferencesSnapshotV1? snapshot,
}) _diagnosticHostPreferencesCapture({
  required bool requested,
  required _DiagnosticPartition<UiPreferencesView>? before,
  required _DiagnosticPartition<UiPreferencesView>? after,
}) {
  if (!requested) {
    return (
      binding: DiagnosticHostPreferencesBindingV1.notRequested,
      snapshot: null,
    );
  }
  final beforeValue = before?.value;
  final afterValue = after?.value;
  if (beforeValue == null ||
      afterValue == null ||
      beforeValue.generation < 0 ||
      afterValue.generation < 0) {
    return (
      binding: DiagnosticHostPreferencesBindingV1.unavailable,
      snapshot: null,
    );
  }
  if (beforeValue.generation != afterValue.generation ||
      beforeValue.language != afterValue.language ||
      beforeValue.smartRouting != afterValue.smartRouting) {
    return (
      binding: DiagnosticHostPreferencesBindingV1.changedDuringCapture,
      snapshot: null,
    );
  }
  return (
    binding: DiagnosticHostPreferencesBindingV1.stableWithinHostBracket,
    snapshot: DiagnosticHostPreferencesSnapshotV1.fromView(afterValue),
  );
}

({
  DiagnosticNotificationPermissionBindingV1 binding,
  DiagnosticNotificationPermissionSnapshotV1? snapshot,
}) _diagnosticNotificationPermissionCapture({
  required bool requested,
  required _DiagnosticPartition<NotificationPermissionView>? read,
}) {
  if (!requested) {
    return (
      binding: DiagnosticNotificationPermissionBindingV1.notRequested,
      snapshot: null,
    );
  }
  final value = read?.value;
  if (value == null) {
    return (
      binding: DiagnosticNotificationPermissionBindingV1.unavailable,
      snapshot: null,
    );
  }
  return (
    binding: DiagnosticNotificationPermissionBindingV1.freshPointRead,
    snapshot: DiagnosticNotificationPermissionSnapshotV1.fromView(value),
  );
}

DiagnosticCaptureVectorV1 _buildDiagnosticCaptureVector({
  required int captureStartedUnixMs,
  required int captureCompletedUnixMs,
  required TunnelStatusView tunnelStatusBefore,
  required TunnelStatusView tunnelStatusAfter,
  required HostDiagnosticsView? hostDiagnostics,
  required String hostDiagnosticsRefreshError,
  required _HostDiagnosticsBindingVerification hostBinding,
  required bool profileRequested,
  required RuntimeEvidenceOwner? runtimeOwner,
  required RuntimeConfigView? runtimeConfigSnapshot,
  required String runtimeRefreshError,
  required bool runtimeChangeLoaderAvailable,
  required DiagnosticFlutterContextCaptureV1 flutterContext,
  required DiagnosticHostPreferencesBindingV1 hostPreferencesBinding,
  required DiagnosticHostPreferencesSnapshotV1? hostPreferencesSnapshot,
  required DiagnosticPlatformContextCaptureV1 platformContext,
}) {
  final degradedReasons = <String>{};
  final op218 = _diagnosticOp218CaptureVector(
    hostDiagnostics: hostDiagnostics,
    hostBinding: hostBinding,
    degradedReasons: degradedReasons,
  );
  if (hostDiagnosticsRefreshError.isNotEmpty) {
    degradedReasons.add('op218_unavailable');
  }

  final core = _diagnosticCoreCaptureVector(
    profileRequested: profileRequested,
    runtimeOwner: runtimeOwner,
    runtimeConfigSnapshot: runtimeConfigSnapshot,
    profileDetailSnapshot: flutterContext.profileDetail,
    runtimeChangeLoaderAvailable: runtimeChangeLoaderAvailable,
    degradedReasons: degradedReasons,
  );
  if (core.hasIndependentSnapshotVersions) {
    degradedReasons.add('core_independent_snapshot_versions');
  }
  if (runtimeRefreshError.isNotEmpty) {
    degradedReasons.add('core_runtime_refresh_error');
  }
  if (!flutterContext.profileComplete) {
    degradedReasons.add('flutter_profile_context_unavailable');
  }
  if (flutterContext.profileDetailBinding !=
          DiagnosticFlutterProfileDetailBindingV1.notRequested &&
      flutterContext.profileDetailBinding !=
          DiagnosticFlutterProfileDetailBindingV1.exactCoreState) {
    degradedReasons.add('flutter_profile_detail_context_unavailable');
  }
  if (flutterContext.pathProbeBinding !=
          DiagnosticFlutterPathProbeBindingV1.notPresent &&
      flutterContext.pathProbeBinding !=
          DiagnosticFlutterPathProbeBindingV1.exactRuntimeOwner) {
    degradedReasons.add('flutter_path_probe_context_unavailable');
  }
  if (flutterContext.compiledPreviewBinding !=
          DiagnosticFlutterCompiledPreviewBindingV1.notPresent &&
      flutterContext.compiledPreviewBinding !=
          DiagnosticFlutterCompiledPreviewBindingV1.exactBoundDraft) {
    degradedReasons.add('flutter_compiled_preview_context_unavailable');
  }
  if (flutterContext.startupSelfTestBinding !=
          DiagnosticFlutterStartupSelfTestBindingV1.notRequested &&
      flutterContext.startupSelfTestBinding !=
          DiagnosticFlutterStartupSelfTestBindingV1.notRun &&
      flutterContext.startupSelfTestBinding !=
          DiagnosticFlutterStartupSelfTestBindingV1.exactRuntimeOwner) {
    degradedReasons.add('flutter_startup_self_test_context_unavailable');
  }
  if (hostPreferencesBinding !=
          DiagnosticHostPreferencesBindingV1.notRequested &&
      hostPreferencesBinding !=
          DiagnosticHostPreferencesBindingV1.stableWithinHostBracket) {
    degradedReasons.add('host_preferences_context_unavailable');
  }
  if (!platformContext.complete) {
    degradedReasons.add('notification_permission_context_unavailable');
  }

  return DiagnosticCaptureVectorV1(
    captureStartedUnixMs: captureStartedUnixMs,
    captureCompletedUnixMs: captureCompletedUnixMs,
    host: DiagnosticHostAuthorityVectorV1(
      beforeStateVersion: tunnelStatusBefore.lifecycle.hostStateVersion!,
      afterStateVersion: tunnelStatusAfter.lifecycle.hostStateVersion!,
      durableStable: true,
      preferencesBinding: hostPreferencesBinding,
      preferences: hostPreferencesSnapshot,
    ),
    op218: op218,
    core: core,
    flutterContext: flutterContext,
    platformContext: platformContext,
    degradedReasons: degradedReasons,
  );
}

DiagnosticFlutterContextCaptureV1 _diagnosticFlutterContextCapture({
  required String? selectedProfileId,
  required String? hostProfileId,
  required PathProbeResultView? pathProbeResult,
  required RuntimeEvidenceOwner? runtimeOwner,
}) {
  final selected = selectedProfileId == null || selectedProfileId.isEmpty
      ? null
      : selectedProfileId;
  final host =
      hostProfileId == null || hostProfileId.isEmpty ? null : hostProfileId;
  if (selected != null && host != null && selected != host) {
    throw const DiagnosticExportSnapshotException(
      'cached Flutter profile does not match durable Host profile',
    );
  }
  final profileBinding = switch ((selected, host)) {
    (null, null) => DiagnosticFlutterProfileBindingV1.noProfile,
    (final String _, null) =>
      DiagnosticFlutterProfileBindingV1.selectedProfileWithoutHost,
    (null, final String _) =>
      DiagnosticFlutterProfileBindingV1.hostProfileWithoutSelection,
    _ => DiagnosticFlutterProfileBindingV1.exactHostProfile,
  };
  final pathProbeCapture = _diagnosticFlutterPathProbeCapture(
    pathProbeResult: pathProbeResult,
    runtimeOwner: runtimeOwner,
  );
  return DiagnosticFlutterContextCaptureV1(
    profileBinding: profileBinding,
    pathProbeBinding: pathProbeCapture.binding,
    pathProbeResult: pathProbeCapture.result,
  );
}

final RegExp _diagnosticProfileContentSha256Pattern = RegExp(
  r'^sha256:[0-9a-f]{64}$',
);

bool _diagnosticProfileCandidateHasProvenance(
  DiagnosticFlutterProfileCandidateV1 candidate,
) =>
    candidate.profileId.isNotEmpty &&
    candidate.profileId == candidate.profileId.trim() &&
    _diagnosticProfileContentSha256Pattern.hasMatch(candidate.contentSha256);

({
  DiagnosticFlutterProfileDetailBindingV1 binding,
  DiagnosticProfileDetailSnapshotV1? snapshot,
}) _diagnosticFlutterProfileDetailCapture({
  required DiagnosticFlutterProfileCandidateV1? candidate,
  required RuntimeConfigView? runtimeConfigSnapshot,
  required bool loaderAvailable,
  required _DiagnosticPartition<ProfileDetailView>? detailRead,
}) {
  if (candidate == null) {
    return (
      binding: DiagnosticFlutterProfileDetailBindingV1.notRequested,
      snapshot: null,
    );
  }
  if (!_diagnosticProfileCandidateHasProvenance(candidate)) {
    return (
      binding: DiagnosticFlutterProfileDetailBindingV1.provenanceUnavailable,
      snapshot: null,
    );
  }
  if (runtimeConfigSnapshot == null) {
    return (
      binding: DiagnosticFlutterProfileDetailBindingV1.coreStateUnavailable,
      snapshot: null,
    );
  }
  if (!loaderAvailable) {
    return (
      binding: DiagnosticFlutterProfileDetailBindingV1.loaderUnavailable,
      snapshot: null,
    );
  }
  final detail = detailRead?.value;
  if (detail == null) {
    return (
      binding: DiagnosticFlutterProfileDetailBindingV1.unavailable,
      snapshot: null,
    );
  }
  if (detail.profile.id != candidate.profileId ||
      detail.profile.contentSha256 != candidate.contentSha256) {
    return (
      binding: DiagnosticFlutterProfileDetailBindingV1.ownerMismatch,
      snapshot: null,
    );
  }
  if (detail.stateVersion != runtimeConfigSnapshot.stateVersion) {
    return (
      binding: DiagnosticFlutterProfileDetailBindingV1.coreStateMismatch,
      snapshot: null,
    );
  }
  return (
    binding: DiagnosticFlutterProfileDetailBindingV1.exactCoreState,
    snapshot: DiagnosticProfileDetailSnapshotV1.fromDetail(detail),
  );
}

({
  DiagnosticFlutterPathProbeBindingV1 binding,
  PathProbeResultView? result,
}) _diagnosticFlutterPathProbeCapture({
  required PathProbeResultView? pathProbeResult,
  required RuntimeEvidenceOwner? runtimeOwner,
}) {
  if (pathProbeResult == null) {
    return (
      binding: DiagnosticFlutterPathProbeBindingV1.notPresent,
      result: null,
    );
  }
  if (pathProbeResult.provenance == null) {
    return (
      binding: DiagnosticFlutterPathProbeBindingV1.provenanceUnavailable,
      result: null,
    );
  }
  if (runtimeOwner == null) {
    return (
      binding: DiagnosticFlutterPathProbeBindingV1.runtimeOwnerUnavailable,
      result: null,
    );
  }
  if (pathProbeResult.profileId != runtimeOwner.profileId ||
      !runtimeEvidenceProvenanceMatchesOwner(
        pathProbeResult.provenance,
        runtimeOwner,
      )) {
    return (
      binding: DiagnosticFlutterPathProbeBindingV1.ownerMismatch,
      result: null,
    );
  }
  return (
    binding: DiagnosticFlutterPathProbeBindingV1.exactRuntimeOwner,
    result: pathProbeResult,
  );
}

({
  DiagnosticFlutterStartupSelfTestBindingV1 binding,
  DiagnosticStartupSelfTestSnapshotV1? snapshot,
}) _diagnosticFlutterStartupSelfTestCapture({
  required DiagnosticFlutterStartupSelfTestCandidateV1? candidate,
  required StartupSelfTestOwnerV1? ownerBefore,
  required StartupSelfTestOwnerV1? ownerAfter,
}) {
  if (candidate == null) {
    return (
      binding: DiagnosticFlutterStartupSelfTestBindingV1.notRequested,
      snapshot: null,
    );
  }
  if (candidate.outcome == StartupSelfTestOutcome.notRun) {
    return (
      binding: DiagnosticFlutterStartupSelfTestBindingV1.notRun,
      snapshot: null,
    );
  }
  final candidateOwner = candidate.owner;
  if (candidateOwner == null || candidate.attemptCount <= 0) {
    return (
      binding: DiagnosticFlutterStartupSelfTestBindingV1.provenanceUnavailable,
      snapshot: null,
    );
  }
  if (ownerBefore == null || ownerAfter == null) {
    return (
      binding:
          DiagnosticFlutterStartupSelfTestBindingV1.runtimeOwnerUnavailable,
      snapshot: null,
    );
  }
  if (candidateOwner != ownerBefore || candidateOwner != ownerAfter) {
    return (
      binding: DiagnosticFlutterStartupSelfTestBindingV1.ownerMismatch,
      snapshot: null,
    );
  }
  return (
    binding: DiagnosticFlutterStartupSelfTestBindingV1.exactRuntimeOwner,
    snapshot: DiagnosticStartupSelfTestSnapshotV1(
      outcome: candidate.outcome,
      error: candidate.error,
      attemptCount: candidate.attemptCount,
      owner: candidateOwner,
    ),
  );
}

({
  DiagnosticFlutterCompiledPreviewBindingV1 binding,
  DiagnosticCompiledPreviewSnapshotV1? snapshot,
}) _diagnosticFlutterCompiledPreviewCapture({
  required DiagnosticFlutterCompiledPreviewCandidateV1? candidate,
  required DiagnosticFlutterProfileCandidateV1? selectedProfile,
  required RuntimeConfigView? runtimeConfigSnapshot,
  required DiagnosticHostPreferencesBindingV1 hostPreferencesBinding,
  required DiagnosticHostPreferencesSnapshotV1? hostPreferencesSnapshot,
  required int captureCompletedUnixMs,
}) {
  if (candidate == null) {
    return (
      binding: DiagnosticFlutterCompiledPreviewBindingV1.notPresent,
      snapshot: null,
    );
  }

  final contentSha256 = candidate.contentSha256;
  final sourceName = candidate.sourceName;
  final sourceStateVersion = candidate.sourceStateVersion;
  final previewSmartRouting = candidate.previewSmartRouting;
  final validUntilUnixSeconds = candidate.validUntilUnixSeconds;
  final baseProfileId = candidate.baseProfileId;
  final baseProfileContentSha256 = candidate.baseProfileContentSha256;
  final basePairComplete =
      (baseProfileId == null) == (baseProfileContentSha256 == null);
  if (contentSha256 == null ||
      contentSha256.isEmpty ||
      sourceName == null ||
      sourceName.isEmpty ||
      sourceName != sourceName.trim() ||
      sourceStateVersion == null ||
      previewSmartRouting == null ||
      validUntilUnixSeconds == null ||
      validUntilUnixSeconds < 0 ||
      (baseProfileId != null && baseProfileId.isEmpty) ||
      (baseProfileContentSha256 != null && baseProfileContentSha256.isEmpty) ||
      !basePairComplete) {
    return (
      binding: DiagnosticFlutterCompiledPreviewBindingV1.provenanceUnavailable,
      snapshot: null,
    );
  }

  if (!candidate.editorCanPreview ||
      candidate.editorContentSha256 != contentSha256 ||
      candidate.editorSourceName != sourceName ||
      candidate.editorProfileId != baseProfileId ||
      candidate.editorBaseContentSha256 != baseProfileContentSha256 ||
      candidate.smartRouting != previewSmartRouting) {
    return (
      binding: DiagnosticFlutterCompiledPreviewBindingV1.draftOwnerMismatch,
      snapshot: null,
    );
  }

  if (baseProfileId == null) {
    return (
      binding: DiagnosticFlutterCompiledPreviewBindingV1.detachedDraft,
      snapshot: null,
    );
  }
  if (selectedProfile == null ||
      selectedProfile.profileId != baseProfileId ||
      selectedProfile.contentSha256 != baseProfileContentSha256) {
    return (
      binding: DiagnosticFlutterCompiledPreviewBindingV1.profileOwnerMismatch,
      snapshot: null,
    );
  }
  if (runtimeConfigSnapshot == null) {
    return (
      binding: DiagnosticFlutterCompiledPreviewBindingV1.coreStateUnavailable,
      snapshot: null,
    );
  }
  if (runtimeConfigSnapshot.profileId != baseProfileId ||
      runtimeConfigSnapshot.stateVersion != sourceStateVersion) {
    return (
      binding: DiagnosticFlutterCompiledPreviewBindingV1.coreStateMismatch,
      snapshot: null,
    );
  }
  if (hostPreferencesBinding !=
      DiagnosticHostPreferencesBindingV1.notRequested) {
    if (hostPreferencesSnapshot == null) {
      return (
        binding: DiagnosticFlutterCompiledPreviewBindingV1
            .preferenceOwnerUnavailable,
        snapshot: null,
      );
    }
    if (hostPreferencesSnapshot.smartRouting != previewSmartRouting) {
      return (
        binding:
            DiagnosticFlutterCompiledPreviewBindingV1.preferenceOwnerMismatch,
        snapshot: null,
      );
    }
  }
  if (validUntilUnixSeconds > 0 &&
      validUntilUnixSeconds * 1000 <= captureCompletedUnixMs) {
    return (
      binding: DiagnosticFlutterCompiledPreviewBindingV1.expired,
      snapshot: null,
    );
  }

  return (
    binding: DiagnosticFlutterCompiledPreviewBindingV1.exactBoundDraft,
    snapshot: DiagnosticCompiledPreviewSnapshotV1(
      configHash: candidate.configHash,
      warnings: candidate.warnings,
      runtimeRules: candidate.runtimeRules,
    ),
  );
}

DiagnosticOp218CaptureVectorV1 _diagnosticOp218CaptureVector({
  required HostDiagnosticsView? hostDiagnostics,
  required _HostDiagnosticsBindingVerification hostBinding,
  required Set<String> degradedReasons,
}) {
  if (hostDiagnostics == null) {
    degradedReasons.add('op218_unavailable');
    return const DiagnosticOp218CaptureVectorV1(
      available: false,
      partial: false,
      collectionIssueCount: 0,
      collectionCompletedUnixMs: null,
      dataPlaneAvailable: false,
      dataPlaneLocalAtomic: false,
      exactSessionBound: false,
    );
  }

  final partialReasons = <String>{};
  if (!hostDiagnostics.hasDiagnostics) {
    partialReasons.add('op218_empty');
  } else {
    if (hostDiagnostics.app == null) {
      partialReasons.add('op218_application_missing');
    }
    if (hostDiagnostics.ui == null) {
      partialReasons.add('op218_ui_missing');
    }
    if (hostDiagnostics.platform == null) {
      partialReasons.add('op218_platform_missing');
    }
    final completedAt = hostDiagnostics.observedAt;
    if (completedAt == null || completedAt <= 0) {
      partialReasons.add('op218_collection_completed_time_missing');
    }
  }
  for (final issue in hostDiagnostics.collectionIssues) {
    partialReasons.add(
      switch (issue.section) {
        HostDiagnosticSectionView.application =>
          'op218_application_collection_issue',
        HostDiagnosticSectionView.ui => 'op218_ui_collection_issue',
        HostDiagnosticSectionView.platform => 'op218_platform_collection_issue',
      },
    );
  }
  if (partialReasons.isNotEmpty) {
    degradedReasons
      ..add('op218_partial')
      ..addAll(partialReasons);
  }

  final dataPlane = hostDiagnostics.android?.vpnDataPlane;
  return DiagnosticOp218CaptureVectorV1(
    available: true,
    partial: partialReasons.isNotEmpty,
    collectionIssueCount: hostDiagnostics.collectionIssues.length,
    collectionCompletedUnixMs: hostDiagnostics.observedAt,
    dataPlaneAvailable: dataPlane != null,
    dataPlaneLocalAtomic: hostBinding.internalSnapshotAtomicity,
    exactSessionBound: hostBinding.exactSessionRefBound,
  );
}

DiagnosticCoreCaptureVectorV1 _diagnosticCoreCaptureVector({
  required bool profileRequested,
  required RuntimeEvidenceOwner? runtimeOwner,
  required RuntimeConfigView? runtimeConfigSnapshot,
  required DiagnosticProfileDetailSnapshotV1? profileDetailSnapshot,
  required bool runtimeChangeLoaderAvailable,
  required Set<String> degradedReasons,
}) {
  if (!profileRequested) {
    return const DiagnosticCoreCaptureVectorV1(
      op110: DiagnosticCoreOperationCaptureV1.notRequested(),
      op130: DiagnosticCoreOperationCaptureV1.notRequested(),
      op127: DiagnosticCoreOperationCaptureV1.notRequested(),
      op128: DiagnosticCoreOperationCaptureV1.notRequested(),
      op129: DiagnosticCoreOperationCaptureV1.notRequested(),
    );
  }

  final DiagnosticCoreOperationCaptureV1 op130;
  if (profileDetailSnapshot == null) {
    degradedReasons.add('core_op130_unavailable');
    op130 = const DiagnosticCoreOperationCaptureV1.unavailable();
  } else {
    op130 = DiagnosticCoreOperationCaptureV1.available(
      stateVersion: profileDetailSnapshot.stateVersion,
      coverage: DiagnosticCoreCoverageV1.exactProfileDetail,
      complete: true,
      // OP130 is one exact point read, not a retained-window drain.
      drainComplete: false,
      retentionSaturationKnown: false,
      retentionSaturated: false,
    );
  }

  final config = runtimeConfigSnapshot;
  final DiagnosticCoreOperationCaptureV1 op110;
  if (config == null) {
    degradedReasons.add('core_op110_unavailable');
    op110 = const DiagnosticCoreOperationCaptureV1.unavailable();
  } else {
    op110 = DiagnosticCoreOperationCaptureV1.available(
      stateVersion: config.stateVersion,
      coverage: DiagnosticCoreCoverageV1.boundedProfileWindow,
      complete: true,
      drainComplete: false,
      retentionSaturationKnown: false,
      retentionSaturated: false,
    );
  }

  final DiagnosticCoreOperationCaptureV1 op127;
  final DiagnosticCoreOperationCaptureV1 op128;
  if (runtimeOwner == null) {
    op127 = const DiagnosticCoreOperationCaptureV1.notRequested();
    op128 = const DiagnosticCoreOperationCaptureV1.notRequested();
  } else if (config != null &&
      config.observationCoverage.isExactOwnerSnapshot &&
      config.metricSampleCoverage.isExactOwnerSnapshot) {
    final observationCoverage = config.observationCoverage;
    final metricCoverage = config.metricSampleCoverage;
    op127 = DiagnosticCoreOperationCaptureV1.available(
      stateVersion: observationCoverage.snapshotStateVersion!,
      coverage: DiagnosticCoreCoverageV1.exactOwnerSnapshot,
      complete: observationCoverage.exactOwnerRetainedWindowComplete,
      drainComplete: observationCoverage.drainComplete,
      retentionSaturationKnown: observationCoverage.retentionSaturationKnown,
      retentionSaturated: observationCoverage.retentionSaturated,
    );
    op128 = DiagnosticCoreOperationCaptureV1.available(
      stateVersion: metricCoverage.snapshotStateVersion!,
      coverage: DiagnosticCoreCoverageV1.exactOwnerSnapshot,
      complete: metricCoverage.exactOwnerRetainedWindowComplete,
      drainComplete: metricCoverage.drainComplete,
      retentionSaturationKnown: metricCoverage.retentionSaturationKnown,
      retentionSaturated: metricCoverage.retentionSaturated,
    );
  } else {
    degradedReasons
      ..add('core_op127_fallback')
      ..add('core_op128_fallback');
    op127 = const DiagnosticCoreOperationCaptureV1.unavailable(
      coverage: DiagnosticCoreCoverageV1.boundedProfileWindowFallback,
    );
    op128 = const DiagnosticCoreOperationCaptureV1.unavailable(
      coverage: DiagnosticCoreCoverageV1.boundedProfileWindowFallback,
    );
  }

  final DiagnosticCoreOperationCaptureV1 op129;
  if (!runtimeChangeLoaderAvailable) {
    op129 = const DiagnosticCoreOperationCaptureV1.notRequested();
  } else if (config != null &&
      config.changeHistoryCoverage.isExactProfileSnapshot) {
    final coverage = config.changeHistoryCoverage;
    op129 = DiagnosticCoreOperationCaptureV1.available(
      stateVersion: coverage.snapshotStateVersion!,
      coverage: DiagnosticCoreCoverageV1.exactProfileSnapshot,
      complete: coverage.exactRetainedWindowComplete,
      drainComplete: coverage.drainComplete,
      retentionSaturationKnown: coverage.retentionSaturationKnown,
      retentionSaturated: coverage.retentionSaturated,
    );
  } else {
    degradedReasons.add('core_op129_fallback');
    op129 = const DiagnosticCoreOperationCaptureV1.unavailable(
      coverage: DiagnosticCoreCoverageV1.boundedProfileWindowFallback,
    );
  }

  return DiagnosticCoreCaptureVectorV1(
    op110: op110,
    op130: op130,
    op127: op127,
    op128: op128,
    op129: op129,
  );
}

String buildDiagnosticExportText({
  required String report,
  required DiagnosticExportCapture capture,
  required int runtimeRefreshMs,
  String runtimeRefreshError = '',
  required int textGenerationMs,
}) {
  final vector = capture.captureVector;
  final evidenceLevel = capture.requestContext.evidenceLevel;
  final lines = [
    report,
    'diagnostics_capture_model=multi_authority_version_vector_v1',
    'diagnostics_global_atomic=${vector.globalAtomic}',
    'diagnostics_core_independent_snapshot_versions=${vector.core.hasIndependentSnapshotVersions}',
    'diagnostics_core_combined_conclusion=${vector.core.hasIndependentSnapshotVersions ? 'unknown_independent_snapshots' : 'subject_to_other_capture_checks'}',
    'diagnostics_capture_started_unix_ms=${vector.captureStartedUnixMs}',
    'diagnostics_capture_completed_unix_ms=${vector.captureCompletedUnixMs}',
    'diagnostics_capture_time_semantics=observational_interval_only',
    'diagnostics_capture_complete=${vector.captureComplete}',
    'diagnostics_degraded_reasons=${vector.degradedReasons.isEmpty ? 'none' : vector.degradedReasons.join(',')}',
    'diagnostics_export_request_context=capture_owned_v1',
    'diagnostics_export_request_evidence_level=${capture.requestContext.evidenceLevel.wireName}',
    'diagnostics_export_request_observation_limit=${capture.requestContext.maxObservations}',
    'diagnostics_export_request_metric_sample_limit=${capture.requestContext.maxMetricSamples}',
    'diagnostics_host_capture_scope=durable_host_state_authority_bracket',
    'diagnostics_host_authority_bracketed=true',
    'diagnostics_host_before_state_version=${vector.host.beforeStateVersion}',
    'diagnostics_host_after_state_version=${vector.host.afterStateVersion}',
    'diagnostics_host_durable_stable=${vector.host.durableStable}',
    'diagnostics_host_preferences_binding=${_diagnosticHostPreferencesBinding(vector.host.preferencesBinding)}',
    'diagnostics_host_preferences_included=${vector.host.preferences != null}',
    'diagnostics_report_language_binding=${_diagnosticReportLanguageBinding(capture.reportLanguageBinding)}',
    'diagnostics_report_language_tag=${diagnosticValue(capture.reportLanguageTag)}',
    'diagnostics_report_clock_source=capture_completed_unix_ms',
    'diagnostics_report_generated_at_unix_ms=${capture.reportGeneratedAtUnixMs}',
    'diagnostics_host_state_version=${capture.hostStateVersion}',
    'diagnostics_host_capture_available=${capture.hostDiagnostics != null}',
    'diagnostics_host_refresh_ms=${capture.hostDiagnosticsRefreshMs}',
    if (evidenceLevel.includesConnectionEvidence &&
        capture.hostDiagnosticsRefreshError.isNotEmpty)
      'diagnostics_host_refresh_error=${diagnosticFreeTextValue(capture.hostDiagnosticsRefreshError)}',
    if (!evidenceLevel.includesConnectionEvidence &&
        capture.hostDiagnosticsRefreshError.isNotEmpty)
      'diagnostics_host_refresh_error_present=true',
    'diagnostics_host_internal_snapshot_atomicity=${capture.hostInternalSnapshotAtomicity}',
    'diagnostics_host_exact_session_ref_bound=${capture.hostExactSessionRefBound}',
    'diagnostics_op218_collection_scope=${vector.op218.collectionScope}',
    'diagnostics_op218_available=${vector.op218.available}',
    'diagnostics_op218_partial=${vector.op218.partial}',
    'diagnostics_op218_collection_issue_count=${vector.op218.collectionIssueCount}',
    if (vector.op218.collectionCompletedUnixMs case final value?)
      'diagnostics_op218_collection_completed_unix_ms=$value',
    'diagnostics_op218_data_plane_available=${vector.op218.dataPlaneAvailable}',
    'diagnostics_op218_data_plane_local_atomic=${vector.op218.dataPlaneLocalAtomic}',
    'diagnostics_op218_exact_session_bound=${vector.op218.exactSessionBound}',
    ..._diagnosticCoreOperationLines('op110', vector.core.op110),
    ..._diagnosticCoreOperationLines('op130', vector.core.op130),
    ..._diagnosticCoreOperationLines('op127', vector.core.op127),
    ..._diagnosticCoreOperationLines('op128', vector.core.op128),
    ..._diagnosticCoreOperationLines('op129', vector.core.op129),
    'diagnostics_flutter_context_scope=${vector.flutterContext.scope}',
    'diagnostics_flutter_context_member_of_atomic_cut=${vector.flutterContext.memberOfAtomicCut}',
    'diagnostics_flutter_profile_binding=${_diagnosticFlutterProfileBinding(vector.flutterContext.profileBinding)}',
    'diagnostics_flutter_profile_detail_binding=${_diagnosticFlutterProfileDetailBinding(vector.flutterContext.profileDetailBinding)}',
    'diagnostics_flutter_profile_detail_included=${vector.flutterContext.profileDetail != null}',
    'diagnostics_flutter_path_probe_binding=${_diagnosticFlutterPathProbeBinding(vector.flutterContext.pathProbeBinding)}',
    'diagnostics_flutter_path_probe_included=${vector.flutterContext.pathProbeResult != null}',
    'diagnostics_flutter_compiled_preview_binding=${_diagnosticFlutterCompiledPreviewBinding(vector.flutterContext.compiledPreviewBinding)}',
    'diagnostics_flutter_compiled_preview_included=${vector.flutterContext.compiledPreview != null}',
    'diagnostics_flutter_startup_self_test_binding=${_diagnosticFlutterStartupSelfTestBinding(vector.flutterContext.startupSelfTestBinding)}',
    'diagnostics_flutter_startup_self_test_included=${vector.flutterContext.startupSelfTest != null}',
    'diagnostics_flutter_context_complete=${vector.flutterContext.complete}',
    'diagnostics_notification_permission_binding=${_diagnosticNotificationPermissionBinding(vector.platformContext.notificationPermissionBinding)}',
    'diagnostics_notification_permission_included=${vector.platformContext.notificationPermission != null}',
    'diagnostics_runtime_refresh_ms=$runtimeRefreshMs',
    if (evidenceLevel.includesConnectionEvidence &&
        runtimeRefreshError.isNotEmpty)
      'diagnostics_runtime_refresh_error=${diagnosticFreeTextValue(runtimeRefreshError)}',
    if (!evidenceLevel.includesConnectionEvidence &&
        runtimeRefreshError.isNotEmpty)
      'diagnostics_runtime_refresh_error_present=true',
    'diagnostics_text_generation_ms=$textGenerationMs',
  ];
  return lines.join('\n');
}

List<String> _diagnosticCoreOperationLines(
  String operation,
  DiagnosticCoreOperationCaptureV1 capture,
) {
  final prefix = 'diagnostics_core_$operation';
  return [
    '${prefix}_status=${_diagnosticCoreOperationStatus(capture.status)}',
    if (capture.stateVersion case final value?)
      '${prefix}_state_version=$value',
    '${prefix}_coverage=${_diagnosticCoreCoverage(capture.coverage)}',
    '${prefix}_complete=${capture.complete}',
    '${prefix}_drain_complete=${capture.drainComplete}',
    '${prefix}_retention_saturation_known=${capture.retentionSaturationKnown}',
    '${prefix}_retention_saturated=${capture.retentionSaturated}',
  ];
}

String _diagnosticCoreOperationStatus(
  DiagnosticCoreOperationStatusV1 status,
) =>
    switch (status) {
      DiagnosticCoreOperationStatusV1.notRequested => 'not_requested',
      DiagnosticCoreOperationStatusV1.unavailable => 'unavailable',
      DiagnosticCoreOperationStatusV1.available => 'available',
    };

String _diagnosticCoreCoverage(DiagnosticCoreCoverageV1 coverage) =>
    switch (coverage) {
      DiagnosticCoreCoverageV1.notRequested => 'not_requested',
      DiagnosticCoreCoverageV1.unavailable => 'unavailable',
      DiagnosticCoreCoverageV1.boundedProfileWindow => 'bounded_profile_window',
      DiagnosticCoreCoverageV1.boundedProfileWindowFallback =>
        'bounded_profile_window_fallback',
      DiagnosticCoreCoverageV1.exactProfileDetail => 'exact_profile_detail',
      DiagnosticCoreCoverageV1.exactOwnerSnapshot => 'exact_owner_snapshot',
      DiagnosticCoreCoverageV1.exactProfileSnapshot => 'exact_profile_snapshot',
    };

String _diagnosticHostPreferencesBinding(
  DiagnosticHostPreferencesBindingV1 binding,
) =>
    switch (binding) {
      DiagnosticHostPreferencesBindingV1.notRequested => 'not_requested',
      DiagnosticHostPreferencesBindingV1.stableWithinHostBracket =>
        'stable_within_host_bracket',
      DiagnosticHostPreferencesBindingV1.unavailable => 'unavailable',
      DiagnosticHostPreferencesBindingV1.changedDuringCapture =>
        'changed_during_capture',
    };

String _diagnosticReportLanguageBinding(
  DiagnosticReportLanguageBindingV1 binding,
) =>
    switch (binding) {
      DiagnosticReportLanguageBindingV1.stableHostPreferences =>
        'stable_host_preferences',
      DiagnosticReportLanguageBindingV1.deterministicFallback =>
        'deterministic_fallback',
    };

String _diagnosticNotificationPermissionBinding(
  DiagnosticNotificationPermissionBindingV1 binding,
) =>
    switch (binding) {
      DiagnosticNotificationPermissionBindingV1.notRequested => 'not_requested',
      DiagnosticNotificationPermissionBindingV1.freshPointRead =>
        'fresh_point_read',
      DiagnosticNotificationPermissionBindingV1.unavailable => 'unavailable',
    };

String _diagnosticFlutterProfileBinding(
  DiagnosticFlutterProfileBindingV1 binding,
) =>
    switch (binding) {
      DiagnosticFlutterProfileBindingV1.noProfile => 'no_profile',
      DiagnosticFlutterProfileBindingV1.selectedProfileWithoutHost =>
        'selected_profile_without_host',
      DiagnosticFlutterProfileBindingV1.exactHostProfile =>
        'exact_host_profile',
      DiagnosticFlutterProfileBindingV1.hostProfileWithoutSelection =>
        'host_profile_without_selection',
    };

String _diagnosticFlutterProfileDetailBinding(
  DiagnosticFlutterProfileDetailBindingV1 binding,
) =>
    switch (binding) {
      DiagnosticFlutterProfileDetailBindingV1.notRequested => 'not_requested',
      DiagnosticFlutterProfileDetailBindingV1.exactCoreState =>
        'exact_core_state',
      DiagnosticFlutterProfileDetailBindingV1.provenanceUnavailable =>
        'provenance_unavailable',
      DiagnosticFlutterProfileDetailBindingV1.coreStateUnavailable =>
        'core_state_unavailable',
      DiagnosticFlutterProfileDetailBindingV1.loaderUnavailable =>
        'loader_unavailable',
      DiagnosticFlutterProfileDetailBindingV1.unavailable => 'unavailable',
      DiagnosticFlutterProfileDetailBindingV1.ownerMismatch => 'owner_mismatch',
      DiagnosticFlutterProfileDetailBindingV1.coreStateMismatch =>
        'core_state_mismatch',
    };

String _diagnosticFlutterPathProbeBinding(
  DiagnosticFlutterPathProbeBindingV1 binding,
) =>
    switch (binding) {
      DiagnosticFlutterPathProbeBindingV1.notPresent => 'not_present',
      DiagnosticFlutterPathProbeBindingV1.exactRuntimeOwner =>
        'exact_runtime_owner',
      DiagnosticFlutterPathProbeBindingV1.runtimeOwnerUnavailable =>
        'runtime_owner_unavailable',
      DiagnosticFlutterPathProbeBindingV1.provenanceUnavailable =>
        'provenance_unavailable',
      DiagnosticFlutterPathProbeBindingV1.ownerMismatch => 'owner_mismatch',
    };

String _diagnosticFlutterCompiledPreviewBinding(
  DiagnosticFlutterCompiledPreviewBindingV1 binding,
) =>
    switch (binding) {
      DiagnosticFlutterCompiledPreviewBindingV1.notPresent => 'not_present',
      DiagnosticFlutterCompiledPreviewBindingV1.exactBoundDraft =>
        'exact_bound_draft',
      DiagnosticFlutterCompiledPreviewBindingV1.provenanceUnavailable =>
        'provenance_unavailable',
      DiagnosticFlutterCompiledPreviewBindingV1.detachedDraft =>
        'detached_draft',
      DiagnosticFlutterCompiledPreviewBindingV1.draftOwnerMismatch =>
        'draft_owner_mismatch',
      DiagnosticFlutterCompiledPreviewBindingV1.profileOwnerMismatch =>
        'profile_owner_mismatch',
      DiagnosticFlutterCompiledPreviewBindingV1.coreStateUnavailable =>
        'core_state_unavailable',
      DiagnosticFlutterCompiledPreviewBindingV1.coreStateMismatch =>
        'core_state_mismatch',
      DiagnosticFlutterCompiledPreviewBindingV1.preferenceOwnerUnavailable =>
        'preference_owner_unavailable',
      DiagnosticFlutterCompiledPreviewBindingV1.preferenceOwnerMismatch =>
        'preference_owner_mismatch',
      DiagnosticFlutterCompiledPreviewBindingV1.expired => 'expired',
    };

String _diagnosticFlutterStartupSelfTestBinding(
  DiagnosticFlutterStartupSelfTestBindingV1 binding,
) =>
    switch (binding) {
      DiagnosticFlutterStartupSelfTestBindingV1.notRequested => 'not_requested',
      DiagnosticFlutterStartupSelfTestBindingV1.notRun => 'not_run',
      DiagnosticFlutterStartupSelfTestBindingV1.exactRuntimeOwner =>
        'exact_runtime_owner',
      DiagnosticFlutterStartupSelfTestBindingV1.provenanceUnavailable =>
        'provenance_unavailable',
      DiagnosticFlutterStartupSelfTestBindingV1.runtimeOwnerUnavailable =>
        'runtime_owner_unavailable',
      DiagnosticFlutterStartupSelfTestBindingV1.ownerMismatch =>
        'owner_mismatch',
    };

HostStateVersionView _verifyTunnelAuthorityBracket(
  TunnelStatusView before,
  TunnelStatusView after,
) {
  final beforeLifecycle = before.lifecycle;
  final afterLifecycle = after.lifecycle;
  final beforeVersion = beforeLifecycle.hostStateVersion;
  final afterVersion = afterLifecycle.hostStateVersion;
  if (beforeVersion == null || afterVersion == null) {
    throw const DiagnosticExportSnapshotException(
      'OP214 did not provide a durable Host state version',
    );
  }
  if (beforeVersion != afterVersion ||
      beforeLifecycle.state != afterLifecycle.state ||
      beforeLifecycle.session != afterLifecycle.session ||
      beforeLifecycle.profileId != afterLifecycle.profileId ||
      beforeLifecycle.artifactApply != afterLifecycle.artifactApply ||
      beforeLifecycle.failure != afterLifecycle.failure) {
    throw const DiagnosticExportSnapshotException(
      'OP214 durable tunnel authority changed during capture',
    );
  }
  return afterVersion;
}

final class _HostDiagnosticsBindingVerification {
  const _HostDiagnosticsBindingVerification({
    required this.internalSnapshotAtomicity,
    required this.exactSessionRefBound,
  });

  final bool internalSnapshotAtomicity;
  final bool exactSessionRefBound;
}

_HostDiagnosticsBindingVerification _verifyHostDiagnosticsBinding(
  TunnelStatusView tunnelStatus,
  HostDiagnosticsView? hostDiagnostics,
) {
  final dataPlane = hostDiagnostics?.android?.vpnDataPlane;
  final binding = dataPlane?.serviceBinding;
  if (binding == null) {
    return const _HostDiagnosticsBindingVerification(
      internalSnapshotAtomicity: false,
      exactSessionRefBound: false,
    );
  }

  final dataPlaneResourceRevision = dataPlane?.resourceRevision;
  final exactRoute = dataPlane?.exactPhysicalRoute;
  final capturedAt = binding.capturedAt;
  if (binding.servicePresent && binding.serviceGeneration == null) {
    throw const DiagnosticExportSnapshotException(
      'OP218 present Service omitted its generation',
    );
  }
  if (!binding.servicePresent &&
      (binding.serviceGeneration != null ||
          binding.tunnelSession != null ||
          binding.resourceRevision != null ||
          dataPlaneResourceRevision != null ||
          exactRoute != null)) {
    throw const DiagnosticExportSnapshotException(
      'OP218 absent Service retained owner evidence',
    );
  }
  if (capturedAt != null && capturedAt <= 0) {
    throw const DiagnosticExportSnapshotException(
      'OP218 Service binding capture timestamp is invalid',
    );
  }
  if (binding.resourceRevision != null &&
      dataPlaneResourceRevision != null &&
      binding.resourceRevision != dataPlaneResourceRevision) {
    throw const DiagnosticExportSnapshotException(
      'OP218 service binding and data-plane resource revisions differ',
    );
  }

  if (exactRoute != null &&
      (exactRoute.serviceGeneration == null ||
          exactRoute.serviceGeneration != binding.serviceGeneration)) {
    throw const DiagnosticExportSnapshotException(
      'OP218 service binding and physical route generations differ',
    );
  }

  var internalSnapshotAtomicity = false;
  if (binding.resourceRouteAtomic) {
    if (capturedAt == null) {
      throw const DiagnosticExportSnapshotException(
        'OP218 atomic Service binding omitted its capture timestamp',
      );
    }
    if (binding.servicePresent &&
        (binding.resourceRevision == null ||
            dataPlaneResourceRevision == null ||
            exactRoute == null)) {
      throw const DiagnosticExportSnapshotException(
        'OP218 atomic Service binding omitted resource or route evidence',
      );
    }
    internalSnapshotAtomicity = true;
  }

  final boundSession = binding.tunnelSession;
  if (boundSession != null) {
    if (tunnelStatus.lifecycle.session
        case ActiveTunnelSessionIdentityView(:final cursor)) {
      if (cursor != boundSession) {
        throw const DiagnosticExportSnapshotException(
          'OP218 service session does not match OP214 tunnel session',
        );
      }
    } else {
      throw const DiagnosticExportSnapshotException(
        'OP218 retained a Service session while OP214 had no active session',
      );
    }
    if (exactRoute != null &&
        exactRoute.sessionGeneration != boundSession.generation) {
      throw const DiagnosticExportSnapshotException(
        'OP218 route session generation differs from its Service binding',
      );
    }
    if (exactRoute != null &&
        exactRoute.sessionRevision != boundSession.revision) {
      throw const DiagnosticExportSnapshotException(
        'OP218 route session revision differs from its Service binding',
      );
    }
  } else if (binding.servicePresent &&
      exactRoute != null &&
      (exactRoute.sessionGeneration != null ||
          exactRoute.sessionRevision != null)) {
    throw const DiagnosticExportSnapshotException(
      'OP218 route retained session evidence without a Service binding',
    );
  }

  final exactSessionRefBound = switch (tunnelStatus.lifecycle.session) {
    ActiveTunnelSessionIdentityView() => boundSession != null,
    AbsentTunnelSessionIdentityView() => boundSession == null &&
        (!binding.servicePresent || internalSnapshotAtomicity),
    CorruptTunnelSessionIdentityView() => false,
  };
  return _HostDiagnosticsBindingVerification(
    internalSnapshotAtomicity: internalSnapshotAtomicity,
    exactSessionRefBound: exactSessionRefBound,
  );
}

String diagnosticExportFileName(DateTime now) {
  String two(int value) => value.toString().padLeft(2, '0');
  return 'netpilot-diagnostics-${now.year}${two(now.month)}${two(now.day)}-'
      '${two(now.hour)}${two(now.minute)}${two(now.second)}.txt';
}
