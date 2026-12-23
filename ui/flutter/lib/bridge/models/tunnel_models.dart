import 'state_version_models.dart';
import 'host_command_models.dart';

enum TunnelLifecycleStateView {
  stopped,
  awaitingAuthorization,
  starting,
  running,
  stopping,
  failed,
}

extension TunnelLifecycleStateViewName on TunnelLifecycleStateView {
  String get wireName => switch (this) {
        TunnelLifecycleStateView.stopped => 'stopped',
        TunnelLifecycleStateView.awaitingAuthorization =>
          'awaiting_authorization',
        TunnelLifecycleStateView.starting => 'starting',
        TunnelLifecycleStateView.running => 'running',
        TunnelLifecycleStateView.stopping => 'stopping',
        TunnelLifecycleStateView.failed => 'failed',
      };

  bool get isRunning => this == TunnelLifecycleStateView.running;
  bool get isStopped => this == TunnelLifecycleStateView.stopped;
  bool get isStarting =>
      this == TunnelLifecycleStateView.starting ||
      this == TunnelLifecycleStateView.awaitingAuthorization;
}

enum TunnelArtifactApplyStateView {
  notRequired,
  pending,
  applied,
  failed,
}

final class TunnelFailureView {
  const TunnelFailureView.remote({
    required this.code,
    required this.origin,
    required this.message,
    required this.retryable,
  })  : fieldViolations = const {},
        metadata = const {};

  const TunnelFailureView.local({
    required this.message,
    required this.retryable,
  })  : code = null,
        origin = null,
        fieldViolations = const {},
        metadata = const {};

  TunnelFailureView.remoteWithDetails({
    required this.code,
    required this.origin,
    required this.message,
    required this.retryable,
    Map<String, String> fieldViolations = const {},
    Map<String, String> metadata = const {},
  })  : fieldViolations = Map<String, String>.unmodifiable(fieldViolations),
        metadata = Map<String, String>.unmodifiable(metadata);

  TunnelFailureView.localWithDetails({
    required this.message,
    required this.retryable,
    Map<String, String> fieldViolations = const {},
    Map<String, String> metadata = const {},
  })  : code = null,
        origin = null,
        fieldViolations = Map<String, String>.unmodifiable(fieldViolations),
        metadata = Map<String, String>.unmodifiable(metadata);

  /// Wire error code, absent for a UI-local failure.
  final int? code;

  /// Wire error origin, absent for a UI-local failure.
  final int? origin;
  final String message;
  final bool retryable;
  final Map<String, String> fieldViolations;
  final Map<String, String> metadata;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is TunnelFailureView &&
          code == other.code &&
          origin == other.origin &&
          message == other.message &&
          retryable == other.retryable &&
          _sameStringMap(fieldViolations, other.fieldViolations) &&
          _sameStringMap(metadata, other.metadata);

  @override
  int get hashCode => Object.hash(code, origin, message, retryable);
}

bool _sameStringMap(Map<String, String> left, Map<String, String> right) =>
    left.length == right.length &&
    left.entries.every((entry) => right[entry.key] == entry.value);

class TunnelArtifactApplyView {
  const TunnelArtifactApplyView._({
    required this.state,
    this.targetCoreStateVersion,
    this.appliedCoreStateVersion,
    this.desiredArtifact,
    this.appliedArtifact,
    this.failure,
    this.recoveryRequired = false,
  });

  const TunnelArtifactApplyView.notRequired()
      : state = TunnelArtifactApplyStateView.notRequired,
        targetCoreStateVersion = null,
        appliedCoreStateVersion = null,
        desiredArtifact = null,
        appliedArtifact = null,
        failure = null,
        recoveryRequired = false;

  final TunnelArtifactApplyStateView state;
  final CoreStateVersionView? targetCoreStateVersion;
  final CoreStateVersionView? appliedCoreStateVersion;
  final TunnelArtifactIdentityView? desiredArtifact;
  final TunnelArtifactIdentityView? appliedArtifact;
  final TunnelFailureView? failure;
  final bool recoveryRequired;

  bool get hasTarget => targetCoreStateVersion != null;
  bool get isVisible =>
      hasTarget || state != TunnelArtifactApplyStateView.notRequired;

  factory TunnelArtifactApplyView.checked({
    required TunnelArtifactApplyStateView state,
    CoreStateVersionView? targetCoreStateVersion,
    CoreStateVersionView? appliedCoreStateVersion,
    TunnelArtifactIdentityView? desiredArtifact,
    TunnelArtifactIdentityView? appliedArtifact,
    TunnelFailureView? failure,
    bool recoveryRequired = false,
  }) {
    final target = targetCoreStateVersion;
    final applied = appliedCoreStateVersion;
    if (target != null &&
        applied != null &&
        (!target.sameLineage(applied) ||
            applied.generation > target.generation)) {
      throw const FormatException(
        'runtime apply outcome has invalid state-version metadata',
      );
    }
    switch (state) {
      case TunnelArtifactApplyStateView.notRequired:
        if (applied != null ||
            desiredArtifact != null ||
            appliedArtifact != null ||
            failure != null ||
            recoveryRequired) {
          throw const FormatException(
            'not-required artifact apply snapshot is inconsistent',
          );
        }
        break;
      case TunnelArtifactApplyStateView.pending:
        final sameVersionReloadHasDistinctArtifacts = applied == target &&
            desiredArtifact != null &&
            appliedArtifact != null &&
            desiredArtifact != appliedArtifact;
        if (target == null ||
            (applied == target && !sameVersionReloadHasDistinctArtifacts) ||
            (failure != null && !failure.retryable) ||
            recoveryRequired) {
          throw const FormatException(
            'pending artifact apply snapshot is inconsistent',
          );
        }
        break;
      case TunnelArtifactApplyStateView.applied:
        if (target == null ||
            applied == null ||
            target != applied ||
            desiredArtifact == null ||
            appliedArtifact == null ||
            desiredArtifact != appliedArtifact ||
            desiredArtifact.sourceStateVersion != target ||
            failure != null ||
            recoveryRequired) {
          throw const FormatException(
            'applied artifact snapshot is inconsistent',
          );
        }
        break;
      case TunnelArtifactApplyStateView.failed:
        if (target == null ||
            failure == null ||
            (applied == target && !recoveryRequired)) {
          throw const FormatException(
            'failed artifact apply snapshot is inconsistent',
          );
        }
        break;
    }
    if (desiredArtifact != null &&
        desiredArtifact.sourceStateVersion != target) {
      throw const FormatException(
        'desired artifact does not identify the target state version',
      );
    }
    if (appliedArtifact != null &&
        appliedArtifact.sourceStateVersion != applied) {
      throw const FormatException(
        'applied artifact does not identify the applied state version',
      );
    }
    return TunnelArtifactApplyView._(
      state: state,
      targetCoreStateVersion: target,
      appliedCoreStateVersion: applied,
      desiredArtifact: desiredArtifact,
      appliedArtifact: appliedArtifact,
      failure: failure,
      recoveryRequired: recoveryRequired,
    );
  }

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is TunnelArtifactApplyView &&
          state == other.state &&
          targetCoreStateVersion == other.targetCoreStateVersion &&
          appliedCoreStateVersion == other.appliedCoreStateVersion &&
          desiredArtifact == other.desiredArtifact &&
          appliedArtifact == other.appliedArtifact &&
          failure == other.failure &&
          recoveryRequired == other.recoveryRequired;

  @override
  int get hashCode => Object.hash(
        state,
        targetCoreStateVersion,
        appliedCoreStateVersion,
        desiredArtifact,
        appliedArtifact,
        failure,
        recoveryRequired,
      );
}

final RegExp _sha256Pattern = RegExp(r'^[0-9a-f]{64}$');
final RegExp _routingPolicyPattern = RegExp(r'^sha256:[0-9a-f]{64}$');

/// Exact durable cursor for one platform-owned tunnel session.
///
/// [opaqueId] is deliberately not interpreted by Flutter. Generations order
/// distinct refs, while revisions order snapshots of the same ref.
final class TunnelSessionCursorView {
  factory TunnelSessionCursorView({
    required String opaqueId,
    required int generation,
    required int revision,
    required int updatedAt,
  }) {
    if (opaqueId.isEmpty ||
        opaqueId.length > 256 ||
        opaqueId != opaqueId.trim() ||
        RegExp(r'[\u0000-\u001F\u007F]').hasMatch(opaqueId) ||
        generation <= 0 ||
        revision <= 0 ||
        updatedAt <= 0) {
      throw const FormatException('tunnel session cursor is invalid');
    }
    return TunnelSessionCursorView._(
      opaqueId,
      generation,
      revision,
      updatedAt,
    );
  }

  const TunnelSessionCursorView._(
    this.opaqueId,
    this.generation,
    this.revision,
    this.updatedAt,
  );

  final String opaqueId;
  final int generation;
  final int revision;
  final int updatedAt;

  factory TunnelSessionCursorView.fromJson(Object? value) {
    if (value is! Map) {
      throw const FormatException('tunnel session cursor must be an object');
    }
    final json = value.cast<Object?, Object?>();
    if (json.length != 3 ||
        !json.containsKey('ref') ||
        !json.containsKey('revision') ||
        !json.containsKey('updated_unix_ms')) {
      throw const FormatException(
        'tunnel session cursor must contain exactly ref, revision, and updated_unix_ms',
      );
    }
    final rawRef = json['ref'];
    if (rawRef is! Map) {
      throw const FormatException('tunnel session ref must be an object');
    }
    final ref = rawRef.cast<Object?, Object?>();
    if (ref.length != 2 ||
        !ref.containsKey('opaque_id') ||
        !ref.containsKey('generation')) {
      throw const FormatException(
        'tunnel session ref must contain exactly opaque_id and generation',
      );
    }
    final opaqueId = ref['opaque_id'];
    if (opaqueId is! String) {
      throw const FormatException('tunnel session opaque id is invalid');
    }
    return TunnelSessionCursorView(
      opaqueId: opaqueId,
      generation: _strictPositiveJsonInt(ref['generation'], 'generation'),
      revision: _strictPositiveJsonInt(json['revision'], 'revision'),
      updatedAt: _strictPositiveJsonInt(
        json['updated_unix_ms'],
        'updated_unix_ms',
      ),
    );
  }

  bool sameRef(TunnelSessionCursorView other) =>
      opaqueId == other.opaqueId && generation == other.generation;

  Map<String, Object> toJson() => {
        'ref': {
          'opaque_id': opaqueId,
          'generation': generation,
        },
        'revision': revision,
        'updated_unix_ms': updatedAt,
      };

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is TunnelSessionCursorView &&
          opaqueId == other.opaqueId &&
          generation == other.generation &&
          revision == other.revision &&
          updatedAt == other.updatedAt;

  @override
  int get hashCode => Object.hash(opaqueId, generation, revision, updatedAt);

  @override
  String toString() => '$opaqueId@$generation/$revision+$updatedAt';
}

final class TunnelArtifactIdentityView {
  factory TunnelArtifactIdentityView({
    required String configSha256,
    required CoreStateVersionView sourceStateVersion,
    required bool? smartRouting,
    String routingPolicySha256 = '',
  }) {
    if (!_sha256Pattern.hasMatch(configSha256)) {
      throw const FormatException('tunnel artifact hash is invalid');
    }
    if (routingPolicySha256.isNotEmpty &&
        !_routingPolicyPattern.hasMatch(routingPolicySha256)) {
      throw const FormatException('tunnel routing policy hash is invalid');
    }
    return TunnelArtifactIdentityView._(
      configSha256,
      sourceStateVersion,
      smartRouting,
      routingPolicySha256,
    );
  }

  const TunnelArtifactIdentityView._(
    this.configSha256,
    this.sourceStateVersion,
    this.smartRouting,
    this.routingPolicySha256,
  );

  final String configSha256;
  final CoreStateVersionView sourceStateVersion;
  final bool? smartRouting;
  final String routingPolicySha256;

  factory TunnelArtifactIdentityView.fromJson(Object? value) {
    if (value is! Map) {
      throw const FormatException('tunnel artifact identity must be an object');
    }
    final json = value.cast<Object?, Object?>();
    const requiredKeys = {'config_sha256', 'source_state_version'};
    if (!json.keys.toSet().containsAll(requiredKeys) ||
        json.keys.any(
          (key) =>
              key != 'config_sha256' &&
              key != 'source_state_version' &&
              key != 'routing_policy_sha256' &&
              key != 'smart_routing',
        )) {
      throw const FormatException('tunnel artifact identity is malformed');
    }
    final configSha256 = json['config_sha256'];
    final smartRouting = json['smart_routing'];
    final policy = json['routing_policy_sha256'];
    if (configSha256 is! String ||
        (json.containsKey('routing_policy_sha256') && policy is! String) ||
        (smartRouting != null && smartRouting is! bool)) {
      throw const FormatException('tunnel artifact identity is malformed');
    }
    return TunnelArtifactIdentityView(
      configSha256: configSha256,
      sourceStateVersion: CoreStateVersionView.fromJson(
        json['source_state_version'],
      ),
      smartRouting: smartRouting as bool?,
      routingPolicySha256: policy as String? ?? '',
    );
  }

  Map<String, Object> toJson() => {
        'config_sha256': configSha256,
        'source_state_version': sourceStateVersion.toJson(),
        if (smartRouting case final value?) 'smart_routing': value,
        if (routingPolicySha256.isNotEmpty)
          'routing_policy_sha256': routingPolicySha256,
      };

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is TunnelArtifactIdentityView &&
          configSha256 == other.configSha256 &&
          sourceStateVersion == other.sourceStateVersion &&
          routingPolicySha256 == other.routingPolicySha256 &&
          smartRouting == other.smartRouting;

  @override
  int get hashCode => Object.hash(
      configSha256, sourceStateVersion, smartRouting, routingPolicySha256);
}

final class CorruptTunnelSnapshotView {
  factory CorruptTunnelSnapshotView({
    required String sha256,
    required int sizeBytes,
  }) {
    if (!_sha256Pattern.hasMatch(sha256) || sizeBytes < 0) {
      throw const FormatException('corrupt tunnel snapshot is invalid');
    }
    return CorruptTunnelSnapshotView._(sha256, sizeBytes);
  }

  const CorruptTunnelSnapshotView._(this.sha256, this.sizeBytes);

  final String sha256;
  final int sizeBytes;

  factory CorruptTunnelSnapshotView.fromJson(Object? value) {
    if (value is! Map) {
      throw const FormatException('corrupt tunnel snapshot must be an object');
    }
    final json = value.cast<Object?, Object?>();
    if (json.length != 2 ||
        !json.containsKey('sha256') ||
        !json.containsKey('size_bytes')) {
      throw const FormatException('corrupt tunnel snapshot is malformed');
    }
    final sha256 = json['sha256'];
    final sizeBytes = json['size_bytes'];
    if (sha256 is! String || sizeBytes is! int) {
      throw const FormatException('corrupt tunnel snapshot is malformed');
    }
    return CorruptTunnelSnapshotView(
      sha256: sha256,
      sizeBytes: sizeBytes,
    );
  }

  Map<String, Object> toJson() => {
        'sha256': sha256,
        'size_bytes': sizeBytes,
      };

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is CorruptTunnelSnapshotView &&
          sha256 == other.sha256 &&
          sizeBytes == other.sizeBytes;

  @override
  int get hashCode => Object.hash(sha256, sizeBytes);
}

int _strictPositiveJsonInt(Object? value, String name) {
  final parsed = switch (value) {
    int candidate => candidate,
    String candidate when RegExp(r'^[1-9][0-9]*$').hasMatch(candidate) =>
      int.tryParse(candidate),
    _ => null,
  };
  if (parsed == null || parsed <= 0) {
    throw FormatException('tunnel session $name is invalid');
  }
  return parsed;
}

sealed class TunnelSessionIdentityView {
  const TunnelSessionIdentityView();

  const factory TunnelSessionIdentityView.absent() =
      AbsentTunnelSessionIdentityView;

  const factory TunnelSessionIdentityView.session(
    TunnelSessionCursorView cursor,
  ) = ActiveTunnelSessionIdentityView;

  const factory TunnelSessionIdentityView.corrupt(
    CorruptTunnelSnapshotView snapshot,
  ) = CorruptTunnelSessionIdentityView;
}

final class AbsentTunnelSessionIdentityView extends TunnelSessionIdentityView {
  const AbsentTunnelSessionIdentityView();

  @override
  bool operator ==(Object other) =>
      identical(this, other) || other is AbsentTunnelSessionIdentityView;

  @override
  int get hashCode => 0;
}

final class ActiveTunnelSessionIdentityView extends TunnelSessionIdentityView {
  const ActiveTunnelSessionIdentityView(this.cursor);

  final TunnelSessionCursorView cursor;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is ActiveTunnelSessionIdentityView && cursor == other.cursor;

  @override
  int get hashCode => cursor.hashCode;
}

final class CorruptTunnelSessionIdentityView extends TunnelSessionIdentityView {
  const CorruptTunnelSessionIdentityView(this.snapshot);

  final CorruptTunnelSnapshotView snapshot;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is CorruptTunnelSessionIdentityView && snapshot == other.snapshot;

  @override
  int get hashCode => snapshot.hashCode;
}

final class TunnelLifecycleView {
  const TunnelLifecycleView({
    required this.state,
    required this.session,
    this.hostStateVersion,
    required this.artifactApply,
    this.profileId,
    this.failure,
  });

  final TunnelLifecycleStateView state;
  final TunnelSessionIdentityView session;
  final HostStateVersionView? hostStateVersion;
  final String? profileId;
  final TunnelArtifactApplyView artifactApply;
  final TunnelFailureView? failure;

  String get message => failure?.message ?? '';

  String get shortProfileId {
    final value = profileId ?? '';
    return value.length <= 14 ? value : '${value.substring(0, 10)}...';
  }

  TunnelSessionCursorView? get sessionCursor => switch (session) {
        ActiveTunnelSessionIdentityView(:final cursor) => cursor,
        _ => null,
      };

  CorruptTunnelSnapshotView? get corruptSnapshot => switch (session) {
        CorruptTunnelSessionIdentityView(:final snapshot) => snapshot,
        _ => null,
      };
}

enum TunnelTransitionPhaseView {
  idle,
  requestingHostRuntime,
  awaitingAuthorization,
  startingRuntime,
  stoppingRuntime,
  recovering,
}

final class TunnelTransitionView {
  const TunnelTransitionView({
    required this.phase,
    this.startedAt,
    this.elapsedMs,
    this.timeoutMs,
  });

  final TunnelTransitionPhaseView phase;
  final int? startedAt;
  final int? elapsedMs;
  final int? timeoutMs;
}

final class TunnelControlEndpointView {
  const TunnelControlEndpointView({this.host, this.port});

  final String? host;
  final int? port;
}

enum RuntimeMonitorConnectionStateView {
  fresh,
  starting,
  connected,
  failed,
  stopped,
}

enum AdaptiveRouteConstraintClassView { fixed, adaptive, fallback }

enum AdaptiveRouteEnforcementModeView { observe, enforce }

enum AdaptiveRouteConstraintSourceView {
  fixedOverlay,
  selectedRule,
  importedRule,
  profileFallback,
  engineMode,
  resolutionMissing,
}

enum AdaptiveRoutePlanReasonView {
  fixedPath,
  onlyEligiblePath,
  highestWeightedScore,
  preferenceTieBreak,
  previousPlanHysteresis,
  targetTransferPreferred,
}

enum AdaptiveRoutePlanRefreshStateView {
  idle,
  ready,
  noEligiblePath,
  failed,
}

final class AdaptiveRoutePlanStatusView {
  AdaptiveRoutePlanStatusView({
    required this.installed,
    this.profileId,
    this.profileContentSha256,
    this.canonicalPolicySha256,
    this.networkContextId,
    this.generation,
    this.planCount,
    this.droppedPlanCount,
    this.primary,
    this.secondary,
    this.confidenceBps,
    this.validUntilUnixMs,
    this.hedgeDelayMs,
    this.eligibleCandidateCount,
    this.constraintClass,
    this.constraintSource,
    this.enforcementMode,
    this.reason,
    this.defaultEntryAbsent = false,
    this.catalogIdentitySha256,
    this.templateCount,
    this.targetPlanCount,
    this.overlayPlanCount,
    this.temporaryPlanCount,
    this.persistentPlanCount,
    this.fixedOperationCount,
  }) {
    final hash = RegExp(r'^sha256:[0-9a-f]{64}$');
    final commonShape = profileId != null &&
        profileId!.isNotEmpty &&
        hash.hasMatch(profileContentSha256 ?? '') &&
        hash.hasMatch(canonicalPolicySha256 ?? '') &&
        networkContextId != null &&
        networkContextId!.isNotEmpty &&
        (generation ?? 0) > 0 &&
        (planCount ?? -1) >= 0 &&
        (planCount ?? 4097) <= 4096 &&
        (droppedPlanCount ?? -1) >= 0 &&
        (validUntilUnixMs ?? 0) > 0;
    final catalogShape = defaultEntryAbsent &&
        hash.hasMatch(catalogIdentitySha256 ?? '') &&
        (templateCount ?? -1) >= 0 &&
        (templateCount ?? 257) <= 256 &&
        (targetPlanCount ?? -1) >= 0 &&
        (targetPlanCount ?? 1025) <= 1024 &&
        (overlayPlanCount ?? -1) >= 0 &&
        (overlayPlanCount ?? 4097) <= 4096 &&
        (temporaryPlanCount ?? 0) >= 0 &&
        (temporaryPlanCount ?? 0) <= 16 &&
        (persistentPlanCount ?? 0) >= 0 &&
        (persistentPlanCount ?? 0) <= 64 &&
        (fixedOperationCount ?? 0) >= 0 &&
        (fixedOperationCount ?? 0) <= 1024 &&
        planCount ==
            templateCount! +
                targetPlanCount! +
                overlayPlanCount! +
                (temporaryPlanCount ?? 0) +
                (persistentPlanCount ?? 0) +
                (fixedOperationCount ?? 0) &&
        droppedPlanCount == 0 &&
        primary == null &&
        secondary == null &&
        confidenceBps == null &&
        hedgeDelayMs == null &&
        eligibleCandidateCount == null &&
        constraintClass == null &&
        constraintSource == null &&
        enforcementMode != null &&
        reason == null;
    final defaultShape = !defaultEntryAbsent &&
        catalogIdentitySha256 == null &&
        templateCount == null &&
        targetPlanCount == null &&
        overlayPlanCount == null &&
        temporaryPlanCount == null &&
        persistentPlanCount == null &&
        fixedOperationCount == null &&
        (planCount ?? 0) > 0 &&
        primary != null &&
        (confidenceBps ?? -1) >= 0 &&
        (confidenceBps ?? 10001) <= 10000 &&
        (validUntilUnixMs ?? 0) > 0 &&
        (hedgeDelayMs ?? -1) >= 0 &&
        (eligibleCandidateCount ?? 0) > 0 &&
        constraintClass != null &&
        constraintSource != null &&
        enforcementMode != null &&
        reason != null &&
        (secondary != null) == ((hedgeDelayMs ?? 0) > 0);
    final installedShape = commonShape && (catalogShape || defaultShape);
    final carriesInstalledFields = profileId != null ||
        profileContentSha256 != null ||
        canonicalPolicySha256 != null ||
        networkContextId != null ||
        generation != null ||
        planCount != null ||
        droppedPlanCount != null ||
        primary != null ||
        secondary != null ||
        confidenceBps != null ||
        validUntilUnixMs != null ||
        hedgeDelayMs != null ||
        eligibleCandidateCount != null ||
        constraintClass != null ||
        constraintSource != null ||
        enforcementMode != null ||
        reason != null ||
        defaultEntryAbsent ||
        catalogIdentitySha256 != null ||
        templateCount != null ||
        targetPlanCount != null ||
        overlayPlanCount != null ||
        temporaryPlanCount != null ||
        persistentPlanCount != null ||
        fixedOperationCount != null;
    if ((installed && !installedShape) ||
        (!installed && carriesInstalledFields)) {
      throw const FormatException('adaptive RoutePlan status is invalid');
    }
  }

  final bool installed;
  final bool defaultEntryAbsent;
  final String? catalogIdentitySha256;
  final int? templateCount;
  final int? targetPlanCount;
  final int? overlayPlanCount;
  final int? temporaryPlanCount;
  final int? persistentPlanCount;
  final int? fixedOperationCount;
  final String? profileId;
  final String? profileContentSha256;
  final String? canonicalPolicySha256;
  final String? networkContextId;
  final int? generation;
  final int? planCount;
  final int? droppedPlanCount;
  final AdaptiveRoutePathView? primary;
  final AdaptiveRoutePathView? secondary;
  final int? confidenceBps;
  final int? validUntilUnixMs;
  final int? hedgeDelayMs;
  final int? eligibleCandidateCount;
  final AdaptiveRouteConstraintClassView? constraintClass;
  final AdaptiveRouteConstraintSourceView? constraintSource;
  final AdaptiveRouteEnforcementModeView? enforcementMode;
  final AdaptiveRoutePlanReasonView? reason;
}

final class AdaptiveRoutePathView {
  const AdaptiveRoutePathView({required this.type, required this.name});

  final String type;
  final String name;

  String get label => type == 'direct' ? 'DIRECT' : name;
}

final class AdaptiveRoutePlanOutcomeView {
  AdaptiveRoutePlanOutcomeView({
    required this.generation,
    required this.recommendedAdapter,
    required this.winnerAdapter,
    required this.failedCandidateCount,
    required this.hedged,
    required this.observedUnixMs,
  }) {
    if (generation <= 0 ||
        recommendedAdapter.trim().isEmpty ||
        recommendedAdapter != recommendedAdapter.trim() ||
        winnerAdapter.trim().isEmpty ||
        winnerAdapter != winnerAdapter.trim() ||
        failedCandidateCount < 0 ||
        observedUnixMs <= 0) {
      throw const FormatException('adaptive RoutePlan outcome is invalid');
    }
  }

  final int generation;
  final String recommendedAdapter;
  final String winnerAdapter;
  final int failedCandidateCount;
  final bool hedged;
  final int observedUnixMs;
}

typedef RuntimeNodeTrafficView = ({int upload, int download});

final class RuntimeMonitorStatusView {
  const RuntimeMonitorStatusView({
    required this.connectionState,
    this.eventCount = 0,
    this.observationReports = 0,
    this.observationsReported = 0,
    this.metricReports = 0,
    this.metricSamplesReported = 0,
    this.successfulMetricSamplesSkipped = 0,
    this.skippedEventCount = 0,
    this.probeQueued = 0,
    this.probeRun = 0,
    this.reportFailures = 0,
    this.lastError = '',
    this.pendingEventBatches = 0,
    this.droppedEventBatches = 0,
    this.adaptiveRoutePlan,
    this.adaptiveRoutePlanOutcome,
    this.adaptiveRoutePlanRefreshState = AdaptiveRoutePlanRefreshStateView.idle,
    this.scopedEnhancement,
    this.routeAuthoritySource,
    this.sessionNodeTraffic,
  });

  final RuntimeMonitorConnectionStateView connectionState;
  final int eventCount;
  final int observationReports;
  final int observationsReported;
  final int metricReports;
  final int metricSamplesReported;
  final int successfulMetricSamplesSkipped;
  final int skippedEventCount;
  final int probeQueued;
  final int probeRun;
  final int reportFailures;
  final String lastError;
  final int pendingEventBatches;
  final int droppedEventBatches;
  final AdaptiveRoutePlanStatusView? adaptiveRoutePlan;
  final AdaptiveRoutePlanOutcomeView? adaptiveRoutePlanOutcome;
  final AdaptiveRoutePlanRefreshStateView adaptiveRoutePlanRefreshState;
  final ScopedEnhancementExecutionStatusView? scopedEnhancement;
  final RouteAuthoritySourceView? routeAuthoritySource;
  final Map<String, RuntimeNodeTrafficView>? sessionNodeTraffic;
}

final class RouteAuthoritySourceView {
  const RouteAuthoritySourceView(
      {required this.ownerEpoch,
      required this.artifactSha256,
      required this.profileId});
  final String ownerEpoch;
  final String artifactSha256;
  final String profileId;
}

/// Collection context availability is not confirmation that one saved grant,
/// request, or website has been executed successfully.
final class ScopedEnhancementExecutionStatusView {
  const ScopedEnhancementExecutionStatusView(
      {required this.installed,
      required this.current,
      required this.scopeCount,
      required this.ownerEpoch,
      required this.artifactSha256,
      required this.validUntilUnixMs,
      required this.tcpOnly,
      this.udpEnabled = false,
      this.udpSniffBlocked = false});
  final bool installed;
  final bool current;
  final int scopeCount;
  final String ownerEpoch;
  final String artifactSha256;
  final int validUntilUnixMs;
  final bool tcpOnly;
  final bool udpEnabled;
  final bool udpSniffBlocked;
}

enum TunnelRuntimeEventKindView {
  lifecycleChanged,
  startRequested,
  startDelivered,
  authorizationRequested,
  authorizationDenied,
  startTimedOut,
  stopRequested,
  stopped,
  runtimeFailed,
  monitorFailed,
  recoveryRequired,
}

final class TunnelRuntimeEventView {
  const TunnelRuntimeEventView({
    required this.kind,
    required this.observedAt,
    required this.detail,
    this.lifecycleState,
  });

  final TunnelRuntimeEventKindView kind;
  final int observedAt;
  final String detail;
  final TunnelLifecycleStateView? lifecycleState;
}

final class TunnelRuntimeView {
  const TunnelRuntimeView({
    required this.transition,
    this.hostRuntimeActive,
    this.ingressActive,
    this.controlEndpointActive,
    this.nativeOwnerConfirmed,
    this.controlEndpoint,
    this.monitor,
    this.observedAt,
    this.activeSince,
    this.activeElapsedMs,
  }) : events = const [];

  TunnelRuntimeView.withEvents({
    required this.transition,
    this.hostRuntimeActive,
    this.ingressActive,
    this.controlEndpointActive,
    this.nativeOwnerConfirmed,
    this.controlEndpoint,
    this.monitor,
    required Iterable<TunnelRuntimeEventView> events,
    this.observedAt,
    this.activeSince,
    this.activeElapsedMs,
  }) : events = List<TunnelRuntimeEventView>.unmodifiable(events);

  final bool? hostRuntimeActive;
  final bool? ingressActive;
  final bool? controlEndpointActive;
  final bool? nativeOwnerConfirmed;
  final TunnelControlEndpointView? controlEndpoint;
  final RuntimeMonitorStatusView? monitor;
  final List<TunnelRuntimeEventView> events;
  final int? observedAt;
  final int? activeSince;
  final int? activeElapsedMs;
  final TunnelTransitionView transition;

  // The desktop daemon owns Mihomo in-process and does not expose its control API.
  bool? proxyEngineActive({required bool desktopHost}) =>
      desktopHost ? nativeOwnerConfirmed : controlEndpointActive;

  bool get hasEvidence =>
      hostRuntimeActive != null ||
      ingressActive != null ||
      controlEndpointActive != null ||
      nativeOwnerConfirmed != null ||
      controlEndpoint != null ||
      monitor != null ||
      events.isNotEmpty ||
      observedAt != null ||
      activeSince != null ||
      activeElapsedMs != null ||
      transition.phase != TunnelTransitionPhaseView.idle;
}

final class TunnelStatusView {
  const TunnelStatusView({
    required this.lifecycle,
    required this.runtime,
    this.preparingStart,
  }) : applyPredatesCatalog = false;

  TunnelStatusView._forCatalog(
      TunnelStatusView source, this.applyPredatesCatalog)
      : lifecycle = source.lifecycle,
        runtime = source.runtime,
        preparingStart = source.preparingStart;

  // A stopped Android session deliberately carries no active profile ID.
  // Retain the entire original observation for diagnostics and commands.
  // Only its applicability to the visible catalog changes.
  final bool applyPredatesCatalog;

  TunnelStatusView forCatalog(CoreStateVersionView? catalog) {
    final apply = lifecycle.artifactApply;
    final attempted = apply.targetCoreStateVersion;
    final superseded = catalog != null &&
        attempted != null &&
        lifecycle.state == TunnelLifecycleStateView.stopped &&
        apply.state == TunnelArtifactApplyStateView.failed &&
        !apply.recoveryRequired &&
        !attempted.covers(catalog);
    return superseded == applyPredatesCatalog
        ? this
        : TunnelStatusView._forCatalog(this, superseded);
  }

  factory TunnelStatusView.stopped() => const TunnelStatusView(
        lifecycle: TunnelLifecycleView(
          state: TunnelLifecycleStateView.stopped,
          session: TunnelSessionIdentityView.absent(),
          artifactApply: TunnelArtifactApplyView.notRequired(),
        ),
        runtime: TunnelRuntimeView(
          transition: TunnelTransitionView(
            phase: TunnelTransitionPhaseView.idle,
          ),
        ),
      );

  factory TunnelStatusView.failed(
    String message,
  ) =>
      TunnelStatusView(
        lifecycle: TunnelLifecycleView(
          state: TunnelLifecycleStateView.failed,
          session: const TunnelSessionIdentityView.absent(),
          artifactApply: const TunnelArtifactApplyView.notRequired(),
          failure: TunnelFailureView.local(
            message: message,
            retryable: false,
          ),
        ),
        runtime: const TunnelRuntimeView(
          transition: TunnelTransitionView(
            phase: TunnelTransitionPhaseView.idle,
          ),
        ),
      );

  final TunnelLifecycleView lifecycle;
  final TunnelRuntimeView runtime;
  final TunnelPreparingStartView? preparingStart;

  bool get hasRuntimeEvidence => runtime.hasEvidence;
}
