import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';

import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'control_v1_errors.dart';
import 'models.dart' show CoreStateVersionView;
import 'control_v1_enhancement_target_cache.dart';
import 'control_v1_target_transfer_control.dart';
import 'control_v1_enhancement_grants.dart';
import 'target_evidence_models.dart';
import 'target_verification_models.dart';
import 'control_v1_temporary_target_mutations.dart';
import 'control_v1_persistent_repair_mutations.dart';
import 'persistent_repair_models.dart';
import 'scoped_persistent_repair_validation.dart';
import 'profile_repair_input_models.dart';
import 'temporary_target_route_models.dart';
import 'gen/netpilot/v1/read_models.pb.dart' as reads;

abstract interface class TargetOperationIntentClientProvider {
  TargetOperationIntentClientPort? get targetOperationIntentClient;
}

abstract interface class TargetOperationIntentClientPort {
  Future<TargetOperationIntentSnapshotView> read();
  Future<TargetOperationIntentSnapshotView> create(
      String expectedRevision, PendingTargetOperationView intent);
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView expected);
}

/// The transport's existing protobuf command is the durable source of truth.
/// No current profile, network or owner is consulted while restoring it.
class PendingTargetOperationView {
  factory PendingTargetOperationView.transferControl({
    required PreparedTargetTransferControlMutation command,
    String profileDisplayName = '',
    String? intentId,
  }) =>
      PendingTargetOperationView(pb.TargetOperationIntent(
          intentId: intentId ?? newTargetOperationIntentId(),
          createdUnixMs: Int64(command.handle.createdUnixMs),
          profileDisplayName: profileDisplayName,
          targetTransferControl: pb.PendingTargetTransferControlIntent(
              command: command.request,
              mutationRef: command.handle.toProto())));
  factory PendingTargetOperationView.enhancementGrant({
    required PreparedEnhancementGrantMutation command,
    pb.EnhancementGrantReview? reviewed,
    pb.EnhancementGrantRecord? reviewedRecord,
    String profileDisplayName = '',
    String? intentId,
  }) =>
      PendingTargetOperationView(pb.TargetOperationIntent(
          intentId: intentId ?? newTargetOperationIntentId(),
          createdUnixMs: Int64(command.handle.createdUnixMs),
          profileDisplayName: profileDisplayName,
          enhancementGrantConfirm: command.command.hasConfirmEnhancementGrant()
              ? pb.PendingEnhancementGrantConfirmIntent(
                  command: command.command.confirmEnhancementGrant,
                  mutationRef: command.handle.toProto(),
                  reviewed: reviewed)
              : null,
          enhancementGrantRevoke: command.command.hasRevokeEnhancementGrant()
              ? pb.PendingEnhancementGrantRevokeIntent(
                  command: command.command.revokeEnhancementGrant,
                  mutationRef: command.handle.toProto(),
                  reviewedRecord: reviewedRecord)
              : null));
  factory PendingTargetOperationView.enhancementCache({
    required PreparedEnhancementTargetCacheMutation command,
    String profileDisplayName = '',
    String? intentId,
  }) =>
      PendingTargetOperationView(pb.TargetOperationIntent(
          intentId: intentId ?? newTargetOperationIntentId(),
          createdUnixMs: Int64(command.handle.createdUnixMs),
          profileDisplayName: profileDisplayName,
          enhancementCacheClear: command.isClear
              ? pb.PendingEnhancementTargetCacheClearIntent(
                  command: command.command.clearRuntimeEnhancementTargetCache,
                  mutationRef: command.handle.toProto())
              : null,
          enhancementCacheRestore: command.isClear
              ? null
              : pb.PendingEnhancementTargetCacheRestoreIntent(
                  command: command.command.restoreRuntimeEnhancementTargetCache,
                  mutationRef: command.handle.toProto())));
  factory PendingTargetOperationView.repairInputDelete(
          {required PreparedProfileRepairInputDeletion command,
          required pb.ProfileRepairInput input,
          String profileDisplayName = '',
          String? intentId}) =>
      PendingTargetOperationView(pb.TargetOperationIntent(
          intentId: intentId ?? newTargetOperationIntentId(),
          createdUnixMs: Int64(command.handle.createdUnixMs),
          profileDisplayName: profileDisplayName,
          profileRepairInputDelete: pb.PendingProfileRepairInputDeleteIntent(
              command: command.command,
              mutationRef: command.handle.toProto(),
              input: input)));
  PendingTargetOperationView(pb.TargetOperationIntent value)
      : facts = value.deepCopy()..freeze() {
    validatePendingTargetIntent(facts);
  }

  factory PendingTargetOperationView.clear({
    required TargetClearCommandView command,
    required NetPilotMutationHandle handle,
    String profileDisplayName = '',
    String? intentId,
  }) =>
      PendingTargetOperationView(pb.TargetOperationIntent(
          intentId: intentId ?? newTargetOperationIntentId(),
          createdUnixMs: Int64(handle.createdUnixMs),
          profileDisplayName: profileDisplayName,
          clear_10: pb.PendingTargetClearIntent(
              command: pb.ClearRuntimeTargetEvidenceRequest(
                  profileId: command.profileId,
                  expectedConfigurationRevision: command.configurationRevision,
                  expectedScopeIdentitySha256: command.observationOnly
                      ? null
                      : command.scopeIdentitySha256,
                  expectedScopeEpoch: command.observationOnly
                      ? null
                      : Int64(command.scopeEpoch),
                  expectedTargetEpoch: command.observationOnly
                      ? null
                      : Int64(command.targetEpoch),
                  observationOnly: command.observationOnly ? true : null,
                  expectedObservationSourceSha256: command.observationOnly
                      ? command.observationSourceSha256
                      : null,
                  expectedStateVersion: command.expectedStateVersion == null
                      ? null
                      : common.StateVersion(
                          lineage: command.expectedStateVersion!.lineage,
                          generation:
                              Int64(command.expectedStateVersion!.generation)),
                  target: pb.RuntimeTargetIdentity(
                      kind: command.target.kind,
                      value: command.target.value,
                      port: command.target.port,
                      protocol: command.target.protocol,
                      family: command.target.family)),
              mutationRef: handle.toProto())));

  factory PendingTargetOperationView.verification({
    required TargetVerificationCommandView command,
    required int createdUnixMs,
    String profileDisplayName = '',
    String? intentId,
  }) =>
      PendingTargetOperationView(pb.TargetOperationIntent(
          intentId: intentId ?? newTargetOperationIntentId(),
          createdUnixMs: Int64(createdUnixMs),
          profileDisplayName: profileDisplayName,
          verification: command.facts));

  factory PendingTargetOperationView.temporaryRoute({
    required PreparedTemporaryTargetMutation command,
    pb.RuntimeTemporaryTargetMatchScope? reviewedScope,
    reads.PathRef? reviewedPath,
    pb.RuntimeTemporaryTargetScopedContext? reviewedScopedContext,
    int reviewedDurationSeconds = 0,
    String profileDisplayName = '',
    String? intentId,
  }) {
    final displayContext = reviewedScopedContext?.deepCopy();
    if (displayContext != null) {
      validateScopedTemporaryTargetContext(displayContext, command.profileId,
          narrowed: displayContext.candidates.length == 1);
      // Display provenance retains the exact selected prepared branch. Other
      // offered branches grant no recovery authority and need not occupy the
      // durable task slot. No path/name lookup or native handle is reconstructed.
      final selected = displayContext.selectedCandidate.deepCopy();
      displayContext.candidates
        ..clear()
        ..add(selected);
    }
    return PendingTargetOperationView(pb.TargetOperationIntent(
        intentId: intentId ?? newTargetOperationIntentId(),
        createdUnixMs: Int64(command.handle.createdUnixMs),
        profileDisplayName: profileDisplayName,
        temporaryRouteApply: command.isApply
            ? pb.PendingTemporaryTargetRouteApplyIntent(
                command: command.command.applyRuntimeTemporaryTargetRoute,
                mutationRef: command.handle.toProto(),
                reviewedScope: reviewedScope,
                reviewedPath: reviewedPath,
                reviewedScopedContext: displayContext,
                reviewedDurationSeconds: reviewedDurationSeconds)
            : null,
        temporaryRouteRevoke: command.isApply
            ? null
            : pb.PendingTemporaryTargetRouteRevokeIntent(
                command: command.command.revokeRuntimeTemporaryTargetRoute,
                mutationRef: command.handle.toProto(),
                reviewedScope: reviewedScope,
                reviewedPath: reviewedPath,
                reviewedScopedContext: displayContext)));
  }

  factory PendingTargetOperationView.persistentRepair({
    required PreparedPersistentRepairMutation command,
    pb.RuntimePersistentRepairReview? reviewed,
    pb.RuntimeScopedPersistentRepairReview? scoped,
    Iterable<pb.RuntimePersistentRepairPriorityChange> priorityChanges =
        const [],
    String profileDisplayName = '',
    String? intentId,
  }) {
    validatePersistentRepairPriority(priorityChanges);
    // The full scopes are displayed before submission. Recovery retains only
    // bounded references; it may query this command, never recreate a preview.
    final compact = priorityChanges.map((v) =>
        pb.RuntimePersistentRepairPriorityChange(
            recordId: v.recordId,
            recordRevision: v.recordRevision,
            recordSha256: v.recordSha256));
    return PendingTargetOperationView(pb.TargetOperationIntent(
        intentId: intentId ?? newTargetOperationIntentId(),
        createdUnixMs: Int64(command.handle.createdUnixMs),
        profileDisplayName: profileDisplayName,
        persistentRepairApply: command.isApply
            ? pb.PendingPersistentRepairApplyIntent(
                command: command.command.applyRuntimePersistentRepair,
                mutationRef: command.handle.toProto(),
                reviewed: reviewed,
                scoped: scoped,
                potentialPriorityChanges: compact)
            : null,
        persistentRepairRevoke: command.isApply || command.isToggle
            ? null
            : pb.PendingPersistentRepairRevokeIntent(
                command: command.command.revokeRuntimePersistentRepair,
                mutationRef: command.handle.toProto(),
                reviewed: reviewed,
                scoped: scoped),
        persistentRepairEnabled: command.isToggle
            ? pb.PendingPersistentRepairEnabledIntent(
                command: command.command.setRuntimePersistentRepairEnabled,
                mutationRef: command.handle.toProto(),
                reviewed: reviewed,
                scoped: scoped)
            : null));
  }

  final pb.TargetOperationIntent facts;
  String get intentId => facts.intentId;
  int get createdUnixMs => facts.createdUnixMs.toInt();
  bool get isClear => facts.hasClear_10();
  bool get isTransferControl => facts.hasTargetTransferControl();
  PreparedTargetTransferControlMutation get transferControlCommand {
    if (!isTransferControl) throw StateError('not a target transfer control');
    return PreparedTargetTransferControlMutation(
        pb.ExecuteRequest(
            setRuntimeTargetTransferPaused:
                facts.targetTransferControl.command),
        NetPilotMutationHandle(facts.targetTransferControl.mutationRef));
  }

  bool get isEnhancementGrantConfirm => facts.hasEnhancementGrantConfirm();
  bool get isEnhancementGrantRevoke => facts.hasEnhancementGrantRevoke();
  bool get isEnhancementGrant =>
      isEnhancementGrantConfirm || isEnhancementGrantRevoke;
  PreparedEnhancementGrantMutation get enhancementGrantCommand =>
      isEnhancementGrantConfirm
          ? PreparedEnhancementGrantMutation(
              pb.ExecuteRequest(
                  confirmEnhancementGrant:
                      facts.enhancementGrantConfirm.command),
              NetPilotMutationHandle(facts.enhancementGrantConfirm.mutationRef))
          : isEnhancementGrantRevoke
              ? PreparedEnhancementGrantMutation(
                  pb.ExecuteRequest(
                      revokeEnhancementGrant:
                          facts.enhancementGrantRevoke.command),
                  NetPilotMutationHandle(
                      facts.enhancementGrantRevoke.mutationRef))
              : throw StateError('not an enhancement permission operation');
  pb.EnhancementGrantScope get enhancementGrantScope =>
      isEnhancementGrantConfirm
          ? facts.enhancementGrantConfirm.reviewed.scope
          : facts.enhancementGrantRevoke.reviewedRecord.scope;
  pb.EnhancementGrantPermissions get enhancementGrantPermissions =>
      isEnhancementGrantConfirm
          ? facts.enhancementGrantConfirm.reviewed.permissions
          : facts.enhancementGrantRevoke.reviewedRecord.permissions;
  bool get isEnhancementCacheClear => facts.hasEnhancementCacheClear();
  bool get isEnhancementCacheRestore => facts.hasEnhancementCacheRestore();
  bool get isEnhancementCache =>
      isEnhancementCacheClear || isEnhancementCacheRestore;
  PreparedEnhancementTargetCacheMutation get enhancementCacheCommand {
    if (!isEnhancementCache) throw StateError('not a scoped cache operation');
    return isEnhancementCacheClear
        ? PreparedEnhancementTargetCacheMutation(
            pb.ExecuteRequest(
                clearRuntimeEnhancementTargetCache:
                    facts.enhancementCacheClear.command),
            NetPilotMutationHandle(facts.enhancementCacheClear.mutationRef))
        : PreparedEnhancementTargetCacheMutation(
            pb.ExecuteRequest(
                restoreRuntimeEnhancementTargetCache:
                    facts.enhancementCacheRestore.command),
            NetPilotMutationHandle(facts.enhancementCacheRestore.mutationRef));
  }

  /// A whole-profile clear or saved snapshot restoration is not an endpoint.
  TargetIdentityView? get endpoint => isEnhancementGrant
      ? enhancementGrantScope.hasTarget()
          ? TargetIdentityView(
              kind: enhancementGrantScope.target.kind,
              value: enhancementGrantScope.target.value,
              port: enhancementGrantScope.target.port,
              protocol: enhancementGrantScope.target.protocol,
              family: enhancementGrantScope.target.family)
          : null
      : isEnhancementCache
          ? enhancementCacheCommand.target
          : target;
  bool get isRepairInputDelete => facts.hasProfileRepairInputDelete();
  PreparedProfileRepairInputDeletion get repairInputDeletion =>
      PreparedProfileRepairInputDeletion(facts.profileRepairInputDelete.command,
          NetPilotMutationHandle(facts.profileRepairInputDelete.mutationRef));
  bool get isVerification => facts.hasVerification();
  bool get isTemporaryApply => facts.hasTemporaryRouteApply();
  bool get isTemporaryRevoke => facts.hasTemporaryRouteRevoke();
  bool get isTemporaryRoute => isTemporaryApply || isTemporaryRevoke;
  bool get isPersistentApply => facts.hasPersistentRepairApply();
  bool get isPersistentRevoke => facts.hasPersistentRepairRevoke();
  bool get isPersistentToggle => facts.hasPersistentRepairEnabled();
  bool get isPersistentRepair =>
      isPersistentApply || isPersistentRevoke || isPersistentToggle;
  pb.RuntimePersistentRepairReview get persistentReview => isPersistentToggle
      ? facts.persistentRepairEnabled.reviewed
      : isPersistentApply
          ? facts.persistentRepairApply.reviewed
          : facts.persistentRepairRevoke.reviewed;
  pb.RuntimeScopedPersistentRepairReview? get persistentScopedReview {
    if (!isPersistentRepair) return null;
    final value = isPersistentToggle
        ? facts.persistentRepairEnabled.scoped
        : isPersistentApply
            ? facts.persistentRepairApply.scoped
            : facts.persistentRepairRevoke.scoped;
    return value.schemaVersion == 0 ? null : value;
  }

  pb.RuntimePersistentRepairScope get persistentScope =>
      persistentScopedReview?.scope ?? persistentReview.scope;
  String get persistentPathLabel => persistentScopedReview == null
      ? persistentReview.selectedPath
      : scopedPersistentRecipeLabel(persistentScopedReview!.recipe);
  PreparedPersistentRepairMutation get persistentCommand {
    if (!isPersistentRepair) {
      throw StateError('pending operation is not a persistent repair');
    }
    if (isPersistentToggle) {
      return PreparedPersistentRepairMutation(
          pb.ExecuteRequest(
              setRuntimePersistentRepairEnabled:
                  facts.persistentRepairEnabled.command),
          NetPilotMutationHandle(facts.persistentRepairEnabled.mutationRef));
    }
    return isPersistentApply
        ? PreparedPersistentRepairMutation(
            pb.ExecuteRequest(
                applyRuntimePersistentRepair:
                    facts.persistentRepairApply.command),
            NetPilotMutationHandle(facts.persistentRepairApply.mutationRef))
        : PreparedPersistentRepairMutation(
            pb.ExecuteRequest(
                revokeRuntimePersistentRepair:
                    facts.persistentRepairRevoke.command),
            NetPilotMutationHandle(facts.persistentRepairRevoke.mutationRef));
  }

  PreparedTemporaryTargetMutation get temporaryCommand {
    if (!isTemporaryRoute) {
      throw StateError('pending operation is not a temporary route');
    }
    return isTemporaryApply
        ? PreparedTemporaryTargetMutation(
            pb.ExecuteRequest(
                applyRuntimeTemporaryTargetRoute:
                    facts.temporaryRouteApply.command),
            NetPilotMutationHandle(facts.temporaryRouteApply.mutationRef))
        : PreparedTemporaryTargetMutation(
            pb.ExecuteRequest(
                revokeRuntimeTemporaryTargetRoute:
                    facts.temporaryRouteRevoke.command),
            NetPilotMutationHandle(facts.temporaryRouteRevoke.mutationRef));
  }

  pb.RuntimeTemporaryTargetScopedContext? get reviewedScopedContext =>
      isTemporaryApply
          ? facts.temporaryRouteApply.hasReviewedScopedContext()
              ? facts.temporaryRouteApply.reviewedScopedContext
              : null
          : facts.temporaryRouteRevoke.hasReviewedScopedContext()
              ? facts.temporaryRouteRevoke.reviewedScopedContext
              : null;
  pb.RuntimeTemporaryTargetMatchScope get reviewedScope =>
      reviewedScopedContext != null
          ? temporaryScopedMatchScope(reviewedScopedContext!)
          : isTemporaryApply
              ? facts.temporaryRouteApply.reviewedScope
              : facts.temporaryRouteRevoke.reviewedScope;
  reads.PathRef get reviewedPath => isTemporaryApply
      ? facts.temporaryRouteApply.reviewedPath
      : facts.temporaryRouteRevoke.reviewedPath;
  int get reviewedDurationSeconds =>
      isTemporaryApply ? facts.temporaryRouteApply.reviewedDurationSeconds : 0;
  String get contentSha256 => 'sha256:${sha256.convert(facts.writeToBuffer())}';
  String get profileId => isTransferControl
      ? transferControlCommand.profileId
      : isEnhancementGrant
          ? isEnhancementGrantConfirm
              ? facts.enhancementGrantConfirm.command.profileId
              : facts.enhancementGrantRevoke.command.profileId
          : isEnhancementCache
              ? enhancementCacheCommand.profileId
              : isRepairInputDelete
                  ? repairInputDeletion.command.profileId
                  : isClear
                      ? facts.clear_10.command.profileId
                      : isVerification
                          ? facts.verification.profileId
                          : isPersistentRepair
                              ? persistentCommand.profileId
                              : temporaryCommand.profileId;
  String get profileDisplayName => facts.profileDisplayName;
  TargetIdentityView get target {
    if (isTransferControl) return transferControlCommand.target;
    if (isEnhancementGrant) {
      final value = endpoint;
      if (value == null) {
        throw StateError('group/rule permission is not a single endpoint');
      }
      return value;
    }
    if (isEnhancementCache) {
      final value = enhancementCacheCommand.target;
      if (value == null) {
        throw StateError('saved cache scope has no single endpoint');
      }
      return value;
    }
    final value = isRepairInputDelete
        ? facts.profileRepairInputDelete.input.target
        : isClear
            ? facts.clear_10.command.target
            : isVerification
                ? facts.verification.target
                : isPersistentRepair
                    ? persistentScopedReview?.evidence.target ??
                        persistentReview.verifiedTarget
                    : validateTemporaryTargetScope(reviewedScope);
    return TargetIdentityView(
        kind: value.kind,
        value: value.value,
        port: value.port,
        protocol: value.protocol,
        family: value.family);
  }

  TargetClearCommandView get clearCommand {
    if (!isClear) throw StateError('pending operation is not a target clear');
    final c = facts.clear_10.command;
    return TargetClearCommandView(
        profileId: c.profileId,
        configurationRevision: c.expectedConfigurationRevision,
        scopeIdentitySha256: c.expectedScopeIdentitySha256,
        scopeEpoch: c.expectedScopeEpoch.toInt(),
        targetEpoch: c.expectedTargetEpoch.toInt(),
        observationOnly: c.observationOnly,
        observationSourceSha256: c.expectedObservationSourceSha256,
        expectedStateVersion: c.hasExpectedStateVersion()
            ? CoreStateVersionView(
                lineage: c.expectedStateVersion.lineage,
                generation: c.expectedStateVersion.generation.toInt())
            : null,
        target: target);
  }

  NetPilotMutationHandle get clearHandle {
    if (!isClear) throw StateError('pending operation is not a target clear');
    return NetPilotMutationHandle(facts.clear_10.mutationRef);
  }

  TargetVerificationCommandView get verificationCommand {
    if (!isVerification) {
      throw StateError('pending operation is not a verification');
    }
    return TargetVerificationCommandView(facts.verification);
  }
}

class TargetOperationIntentSnapshotView {
  TargetOperationIntentSnapshotView(pb.TargetOperationIntentSnapshot value)
      : facts = value.deepCopy()..freeze() {
    if (!validTargetIntentRevision(facts.revision) ||
        facts.hasIntent() && facts.revision == 'pti1_empty') {
      throw const FormatException(
          'pending target operation revision is invalid');
    }
    if (facts.hasIntent()) validatePendingTargetIntent(facts.intent);
  }
  final pb.TargetOperationIntentSnapshot facts;
  String get revision => facts.revision;
  PendingTargetOperationView? get intent =>
      facts.hasIntent() ? PendingTargetOperationView(facts.intent) : null;
}

String newTargetOperationIntentId() {
  final random = Random.secure();
  return 'toi1_${List.generate(16, (_) => random.nextInt(256).toRadixString(16).padLeft(2, '0')).join()}';
}

bool validTargetIntentRevision(String value) =>
    value == 'pti1_empty' || RegExp(r'^pti1_[0-9a-f]{32}$').hasMatch(value);

void validatePendingTargetIntent(pb.TargetOperationIntent intent) {
  bool hash(String v) => RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(v);
  bool text(String v, int limit) =>
      v.isNotEmpty &&
      v == v.trim() &&
      utf8.encode(v).length <= limit &&
      !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(v);
  void require(bool valid) {
    if (!valid) {
      throw const FormatException('pending target operation is invalid');
    }
  }

  void target(pb.RuntimeTargetIdentity value, {bool tcpOnly = false}) =>
      require({'domain', 'ipv4', 'ipv6'}.contains(value.kind) &&
          text(value.value, 253) &&
          !RegExp(r'[/@?#]').hasMatch(value.value) &&
          value.port > 0 &&
          value.port <= 65535 &&
          (tcpOnly
              ? value.protocol == 'tcp'
              : {'tcp', 'udp'}.contains(value.protocol)) &&
          {'any', 'ipv4', 'ipv6'}.contains(value.family));
  require(RegExp(r'^toi1_[0-9a-f]{32}$').hasMatch(intent.intentId) &&
      intent.createdUnixMs > Int64.ZERO &&
      intent.writeToBuffer().length <=
          (intent.hasPersistentRepairApply() ||
                      intent.hasPersistentRepairRevoke() ||
                      intent.hasPersistentRepairEnabled() ||
                      intent.hasProfileRepairInputDelete() ||
                      intent.hasEnhancementGrantConfirm() ||
                      intent.hasEnhancementGrantRevoke() ||
                      intent.hasTemporaryRouteApply() &&
                          intent.temporaryRouteApply
                              .hasReviewedScopedContext() ||
                      intent.hasTemporaryRouteRevoke() &&
                          intent.temporaryRouteRevoke.hasReviewedScopedContext()
                  ? 32
                  : 12) *
              1024 &&
      (intent.profileDisplayName.isEmpty ||
          text(intent.profileDisplayName, 160)));
  switch (intent.whichCommand()) {
    case pb.TargetOperationIntent_Command.targetTransferControl:
      final control = intent.targetTransferControl;
      require(control.hasCommand() &&
          control.hasMutationRef() &&
          control.mutationRef.createdUnixMs == intent.createdUnixMs);
      PreparedTargetTransferControlMutation(
          pb.ExecuteRequest(setRuntimeTargetTransferPaused: control.command),
          NetPilotMutationHandle(control.mutationRef));
    case pb.TargetOperationIntent_Command.enhancementGrantConfirm:
      final v = intent.enhancementGrantConfirm;
      require(v.hasCommand() &&
          v.hasMutationRef() &&
          v.hasReviewed() &&
          v.mutationRef.createdUnixMs == intent.createdUnixMs);
      PreparedEnhancementGrantMutation(
          pb.ExecuteRequest(confirmEnhancementGrant: v.command),
          NetPilotMutationHandle(v.mutationRef));
      validateEnhancementGrantReview(v.reviewed);
      require(v.command.profileId == v.reviewed.profileId &&
          v.command.reviewId == v.reviewed.reviewId &&
          v.command.reviewSha256 == v.reviewed.reviewSha256 &&
          v.command.expectedCollectionRevision ==
              v.reviewed.collectionRevision &&
          v.command.expectedSlotRevision == v.reviewed.slotRevision);
    case pb.TargetOperationIntent_Command.enhancementGrantRevoke:
      final v = intent.enhancementGrantRevoke;
      require(v.hasCommand() &&
          v.hasMutationRef() &&
          v.hasReviewedRecord() &&
          v.mutationRef.createdUnixMs == intent.createdUnixMs);
      PreparedEnhancementGrantMutation(
          pb.ExecuteRequest(revokeEnhancementGrant: v.command),
          NetPilotMutationHandle(v.mutationRef));
      // Revoke addresses the exact local slot by CAS; portable provenance is immutable.
      validateEnhancementGrantRecord(v.reviewedRecord, v.command.profileId,
          allowHistoricalSource: true);
      require(v.command.recordId == v.reviewedRecord.recordId &&
          v.command.expectedRecordRevision == v.reviewedRecord.revision &&
          v.command.expectedRecordSha256 == v.reviewedRecord.identitySha256);
    case pb.TargetOperationIntent_Command.enhancementCacheClear:
      final v = intent.enhancementCacheClear;
      require(v.hasCommand() &&
          v.hasMutationRef() &&
          v.mutationRef.createdUnixMs == intent.createdUnixMs);
      PreparedEnhancementTargetCacheMutation(
          pb.ExecuteRequest(clearRuntimeEnhancementTargetCache: v.command),
          NetPilotMutationHandle(v.mutationRef));
    case pb.TargetOperationIntent_Command.enhancementCacheRestore:
      final v = intent.enhancementCacheRestore;
      require(v.hasCommand() &&
          v.hasMutationRef() &&
          v.mutationRef.createdUnixMs == intent.createdUnixMs);
      PreparedEnhancementTargetCacheMutation(
          pb.ExecuteRequest(restoreRuntimeEnhancementTargetCache: v.command),
          NetPilotMutationHandle(v.mutationRef));
    case pb.TargetOperationIntent_Command.profileRepairInputDelete:
      final v = intent.profileRepairInputDelete;
      require(v.hasCommand() &&
          v.hasMutationRef() &&
          v.hasInput() &&
          v.mutationRef.createdUnixMs == intent.createdUnixMs);
      PreparedProfileRepairInputDeletion(
          v.command, NetPilotMutationHandle(v.mutationRef));
      validateProfileRepairInput(v.input);
      require(v.input.identitySha256 == v.command.inputSha256);
    case pb.TargetOperationIntent_Command.clear_10:
      final clear = intent.clear_10;
      require(clear.hasCommand() && clear.hasMutationRef());
      final c = clear.command, r = clear.mutationRef;
      require(text(c.profileId, 256) &&
          hash(c.expectedConfigurationRevision) &&
          (c.observationOnly
              ? hash(c.expectedObservationSourceSha256) &&
                  c.hasExpectedStateVersion() &&
                  c.expectedStateVersion.lineage.isNotEmpty &&
                  c.expectedStateVersion.generation > Int64.ZERO &&
                  c.expectedScopeIdentitySha256.isEmpty &&
                  c.expectedScopeEpoch == Int64.ZERO &&
                  c.expectedTargetEpoch == Int64.ZERO
              : hash(c.expectedScopeIdentitySha256) &&
                  c.expectedScopeEpoch > Int64.ZERO &&
                  c.expectedTargetEpoch > Int64.ZERO &&
                  c.expectedObservationSourceSha256.isEmpty &&
                  !c.hasExpectedStateVersion()) &&
          c.hasTarget());
      target(c.target);
      final match = RegExp(r'^m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$')
          .firstMatch(r.logicalId);
      require(match != null &&
          match.group(3) != '0' * 32 &&
          int.tryParse(match.group(1)!) == r.createdUnixMs.toInt() &&
          int.tryParse(match.group(2)!) == r.expiresUnixMs.toInt() &&
          r.createdUnixMs > Int64.ZERO &&
          r.expiresUnixMs > r.createdUnixMs &&
          (r.expiresUnixMs - r.createdUnixMs).toInt() <=
              30 * 24 * 60 * 60 * 1000 &&
          r.createdUnixMs == intent.createdUnixMs &&
          r.operation ==
              common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE);
      final fingerprint = 'sha256:${sha256.convert(utf8.encode(jsonEncode({
            'expected_configuration_revision': c.expectedConfigurationRevision,
            if (c.observationOnly) ...{
              'expected_observation_source_sha256':
                  c.expectedObservationSourceSha256,
              'expected_state_version': {
                'generation': c.expectedStateVersion.generation.toInt(),
                'lineage': c.expectedStateVersion.lineage
              },
              'observation_only': true,
            } else ...{
              'expected_scope_epoch': c.expectedScopeEpoch.toInt(),
              'expected_scope_identity_sha256': c.expectedScopeIdentitySha256,
              'expected_target_epoch': c.expectedTargetEpoch.toInt(),
            },
            'profile_id': c.profileId,
            'target': {
              'family': c.target.family,
              'kind': c.target.kind,
              'port': c.target.port,
              'protocol': c.target.protocol,
              'value': c.target.value
            }
          })))}';
      require(r.payloadFingerprint == fingerprint);
    case pb.TargetOperationIntent_Command.temporaryRouteApply:
      final apply = intent.temporaryRouteApply;
      require(apply.hasCommand() &&
          apply.hasMutationRef() &&
          (apply.hasReviewedScopedContext()
              ? !apply.hasReviewedScope() && !apply.hasReviewedPath()
              : apply.hasReviewedScope() && apply.hasReviewedPath()) &&
          {300, 900, 1800}.contains(apply.reviewedDurationSeconds) &&
          apply.mutationRef.createdUnixMs == intent.createdUnixMs);
      PreparedTemporaryTargetMutation(
          pb.ExecuteRequest(applyRuntimeTemporaryTargetRoute: apply.command),
          NetPilotMutationHandle(apply.mutationRef));
      if (apply.hasReviewedScopedContext()) {
        validateScopedTemporaryTargetContext(
            apply.reviewedScopedContext, apply.command.profileId,
            narrowed: apply.reviewedScopedContext.candidates.length == 1);
        require(apply.reviewedScopedContext.hasSelectedCandidate());
      } else {
        validateTemporaryTargetScope(apply.reviewedScope);
        validateTemporaryTargetPath(apply.reviewedPath);
      }
    case pb.TargetOperationIntent_Command.temporaryRouteRevoke:
      final revoke = intent.temporaryRouteRevoke;
      require(revoke.hasCommand() &&
          revoke.hasMutationRef() &&
          (revoke.hasReviewedScopedContext()
              ? !revoke.hasReviewedScope() && !revoke.hasReviewedPath()
              : revoke.hasReviewedScope() && revoke.hasReviewedPath()) &&
          revoke.mutationRef.createdUnixMs == intent.createdUnixMs);
      PreparedTemporaryTargetMutation(
          pb.ExecuteRequest(revokeRuntimeTemporaryTargetRoute: revoke.command),
          NetPilotMutationHandle(revoke.mutationRef));
      if (revoke.hasReviewedScopedContext()) {
        validateScopedTemporaryTargetContext(
            revoke.reviewedScopedContext, revoke.command.profileId,
            narrowed: true);
        require(revoke.reviewedScopedContext.hasSelectedCandidate());
      } else {
        validateTemporaryTargetScope(revoke.reviewedScope);
        validateTemporaryTargetPath(revoke.reviewedPath);
      }
    case pb.TargetOperationIntent_Command.persistentRepairApply:
      final v = intent.persistentRepairApply;
      require(v.hasCommand() &&
          v.hasMutationRef() &&
          (v.hasReviewed() != v.hasScoped()) &&
          v.mutationRef.createdUnixMs == intent.createdUnixMs);
      PreparedPersistentRepairMutation(
          pb.ExecuteRequest(applyRuntimePersistentRepair: v.command),
          NetPilotMutationHandle(v.mutationRef));
      if (v.hasScoped()) {
        validateScopedPersistentReview(v.scoped, v.command.profileId);
        require(v.command.hasAcknowledgePersistent() &&
            v.command.acknowledgePersistent);
      } else {
        validatePersistentRepairReview(v.reviewed, v.command.profileId);
        require(!v.command.hasAcknowledgePersistent());
      }
      validatePersistentRepairPriority(v.potentialPriorityChanges,
          compact: true);
      require((!(v.hasScoped()
                  ? v.scoped.scopeExpanded
                  : v.reviewed.scopeExpanded) ||
              v.command.acknowledgeExpandedScope) &&
          (v.potentialPriorityChanges.isEmpty ||
              v.command.acknowledgePriority));
    case pb.TargetOperationIntent_Command.persistentRepairEnabled:
      final v = intent.persistentRepairEnabled;
      require(v.hasCommand() &&
          v.hasMutationRef() &&
          (v.hasReviewed() != v.hasScoped()) &&
          v.mutationRef.createdUnixMs == intent.createdUnixMs &&
          v.command.expectedConfigurationRevision ==
              (v.hasScoped()
                  ? v.scoped.configurationRevision
                  : v.reviewed.configurationRevision));
      PreparedPersistentRepairMutation(
          pb.ExecuteRequest(setRuntimePersistentRepairEnabled: v.command),
          NetPilotMutationHandle(v.mutationRef));
      if (v.hasScoped()) {
        validateScopedPersistentReview(v.scoped, v.command.profileId);
      } else {
        validatePersistentRepairReview(v.reviewed, v.command.profileId);
      }
    case pb.TargetOperationIntent_Command.persistentRepairRevoke:
      final v = intent.persistentRepairRevoke;
      require(v.hasCommand() &&
          v.hasMutationRef() &&
          (v.hasReviewed() != v.hasScoped()) &&
          v.mutationRef.createdUnixMs == intent.createdUnixMs);
      PreparedPersistentRepairMutation(
          pb.ExecuteRequest(revokeRuntimePersistentRepair: v.command),
          NetPilotMutationHandle(v.mutationRef));
      if (v.hasScoped()) {
        validateScopedPersistentReview(v.scoped, v.command.profileId);
      } else {
        validatePersistentRepairReview(v.reviewed, v.command.profileId);
      }
    case pb.TargetOperationIntent_Command.verification:
      final begin = intent.verification;
      final scoped = begin.scopedCaptureReference.isNotEmpty ||
          begin.scopedSelectedCandidateReference.isNotEmpty;
      require(begin.hasTicket() &&
          begin.hasTarget() &&
          text(begin.profileId, 64) &&
          RegExp(r'^[A-Za-z0-9._:-]{1,64}$')
              .hasMatch(begin.ticket.verificationId) &&
          begin.ticket.hasSource() &&
          (scoped
              ? begin.ticket.routeSnapshotSha256.isEmpty &&
                  begin.ticket.routeSnapshotGeneration == Int64.ZERO
              : hash(begin.ticket.routeSnapshotSha256) &&
                  begin.ticket.routeSnapshotGeneration > Int64.ZERO) &&
          begin.deadlineUnixMs > Int64.ZERO &&
          begin.timeoutMs >= 100 &&
          begin.timeoutMs <= 15000 &&
          (scoped
              ? text(begin.scopedCaptureReference, 256) &&
                  text(begin.scopedSelectedCandidateReference, 256) &&
                  begin.target.kind == 'domain' &&
                  !begin.useRulePaths &&
                  begin.candidateTags.isEmpty &&
                  begin.fixedDestinationIp.isEmpty
              : begin.useRulePaths
                  ? begin.candidateTags.isEmpty
                  : begin.candidateTags.isNotEmpty) &&
          begin.candidateTags.length <= 8 &&
          begin.candidateTags.toSet().length == begin.candidateTags.length &&
          begin.candidateTags.every((p) => text(p, 512)) &&
          begin.writeToBuffer().length <= 8192);
      target(begin.target, tcpOnly: true);
      final source = begin.ticket.source;
      require(text(source.captureId, 64) &&
          text(source.ownerEpoch, 128) &&
          hash(source.artifactSha256) &&
          source.androidNetworkGeneration > Int64.ZERO &&
          source.networkGeneration > Int64.ZERO &&
          source.dnsEpoch > Int64.ZERO &&
          text(source.networkContextId, 256) &&
          text(source.dnsContextId, 256));
      if (begin.hasHttpContract()) {
        final c = begin.httpContract,
            uri = Uri.tryParse(begin.httpContract.path);
        require(uri != null &&
            c.path.startsWith('/') &&
            !c.path.startsWith('//') &&
            c.path.length <= 1024 &&
            !uri.hasQuery &&
            !uri.hasFragment &&
            !uri.hasAuthority &&
            c.statusCode >= 200 &&
            c.statusCode <= 299 &&
            c.bodyLimit <= 65536 &&
            RegExp(r'^[0-9a-f]{64}$').hasMatch(c.bodySha256));
      }
    default:
      require(false);
  }
}
