import 'dart:convert';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'control_v1_errors.dart';
import 'control_v1_go_json.dart';
import 'control_v1_temporary_target_contract.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'persistent_repair_models.dart';
import 'scoped_temporary_target_validation.dart';

const persistentRepairMutationOperations = {
  common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED
};
bool isPersistentRepairMutation(pb.ExecuteRequest c) =>
    c.hasApplyRuntimePersistentRepair() ||
    c.hasRevokeRuntimePersistentRepair() ||
    c.hasSetRuntimePersistentRepairEnabled();
common.Operation persistentRepairOperation(pb.ExecuteRequest c) {
  _require(isPersistentRepairMutation(c));
  return c.hasApplyRuntimePersistentRepair()
      ? common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR
      : c.hasSetRuntimePersistentRepairEnabled()
          ? common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED
          : common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR;
}

String persistentRepairMutationProfile(pb.ExecuteRequest c) {
  persistentRepairOperation(c);
  return c.hasApplyRuntimePersistentRepair()
      ? c.applyRuntimePersistentRepair.profileId
      : c.hasSetRuntimePersistentRepairEnabled()
          ? c.setRuntimePersistentRepairEnabled.profileId
          : c.revokeRuntimePersistentRepair.profileId;
}

final _hash = RegExp(r'^sha256:[0-9a-f]{64}$');
bool _id(String v, String prefix) =>
    RegExp('^$prefix[0-9a-f]{32}\$').hasMatch(v) && !v.endsWith('0' * 32);
bool _text(String v) =>
    v.trim() == v &&
    v.isNotEmpty &&
    utf8.encode(v).length <= 128 &&
    !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(v);
void _require(bool ok) {
  if (!ok) {
    throw const NetPilotControlV1Exception(
        'persistent repair command or result is invalid');
  }
}

bool persistentRepairRevisionCovers(Int64 newer, Int64 older) =>
    temporaryTargetRevisionCovers(newer, older);
String canonicalPersistentRepairMutation(pb.ExecuteRequest c) {
  validateScopedTemporaryTargetKnownFields(c);
  const q = goControlV1JsonString;
  if (c.hasSetRuntimePersistentRepairEnabled()) {
    final v = c.setRuntimePersistentRepairEnabled;
    _require(v.hasEnabled() &&
        _text(v.profileId) &&
        _id(v.recordId, 'prr1:') &&
        v.expectedRecordRevision != Int64.ZERO &&
        _hash.hasMatch(v.expectedRecordSha256) &&
        _hash.hasMatch(v.expectedCollectionRevision) &&
        _hash.hasMatch(v.expectedConfigurationRevision));
    return '{"enabled":${v.enabled},"expected_collection_revision":${q(v.expectedCollectionRevision)},"expected_configuration_revision":${q(v.expectedConfigurationRevision)},"expected_record_revision":${v.expectedRecordRevision.toStringUnsigned()},"expected_record_sha256":${q(v.expectedRecordSha256)},"profile_id":${q(v.profileId)},"record_id":${q(v.recordId)}}';
  }
  if (c.hasApplyRuntimePersistentRepair()) {
    final v = c.applyRuntimePersistentRepair;
    _require(_text(v.profileId) &&
        _id(v.previewId, 'prp1:') &&
        _hash.hasMatch(v.previewSha256) &&
        _hash.hasMatch(v.expectedCollectionRevision) &&
        v.hasAcknowledgeExpandedScope() &&
        v.hasAcknowledgePriority());
    final persistent = v.hasAcknowledgePersistent()
        ? ',"acknowledge_persistent":${v.acknowledgePersistent}'
        : '';
    return '{"acknowledge_expanded_scope":${v.acknowledgeExpandedScope}$persistent,"acknowledge_priority":${v.acknowledgePriority},"expected_collection_revision":${q(v.expectedCollectionRevision)},"preview_id":${q(v.previewId)},"preview_sha256":${q(v.previewSha256)},"profile_id":${q(v.profileId)}}';
  }
  _require(c.hasRevokeRuntimePersistentRepair());
  final v = c.revokeRuntimePersistentRepair;
  _require(_text(v.profileId) &&
      _id(v.recordId, 'prr1:') &&
      v.expectedRecordRevision != Int64.ZERO &&
      _hash.hasMatch(v.expectedRecordSha256) &&
      _hash.hasMatch(v.expectedCollectionRevision));
  return '{"expected_collection_revision":${q(v.expectedCollectionRevision)},"expected_record_revision":${v.expectedRecordRevision.toStringUnsigned()},"expected_record_sha256":${q(v.expectedRecordSha256)},"profile_id":${q(v.profileId)},"record_id":${q(v.recordId)}}';
}

String persistentRepairMutationFingerprint(pb.ExecuteRequest c) =>
    'sha256:${sha256.convert(utf8.encode(canonicalPersistentRepairMutation(c)))}';
void validatePersistentRepairMutationResult(
    pb.RuntimePersistentRepairMutationResult r,
    String profile,
    common.Operation op) {
  _require(persistentRepairMutationOperations.contains(op) &&
      _text(profile) &&
      r.profileId == profile &&
      _id(r.recordId, 'prr1:') &&
      r.recordRevision != Int64.ZERO &&
      _hash.hasMatch(r.recordSha256) &&
      _hash.hasMatch(r.collectionRevision) &&
      r.collectionEpoch != Int64.ZERO &&
      persistentRepairRevisionCovers(r.collectionEpoch, r.recordRevision) &&
      (op == common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED
          ? [
              persistentEnabled,
              pb.RuntimePersistentRepairState
                  .RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED
            ].contains(r.state)
          : r.state ==
              (op == common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR
                  ? persistentEnabled
                  : persistentRevoked)));
}

void validatePersistentRepairCommandResult(
    pb.ExecuteRequest c, pb.RuntimePersistentRepairMutationResult r) {
  canonicalPersistentRepairMutation(c);
  validatePersistentRepairMutationResult(
      r, persistentRepairMutationProfile(c), persistentRepairOperation(c));
  if (c.hasSetRuntimePersistentRepairEnabled()) {
    final v = c.setRuntimePersistentRepairEnabled;
    _require(r.recordId == v.recordId &&
        r.recordSha256 == v.expectedRecordSha256 &&
        persistentRepairRevisionCovers(
            r.recordRevision, v.expectedRecordRevision) &&
        r.recordRevision != v.expectedRecordRevision &&
        r.state ==
            (v.enabled
                ? persistentEnabled
                : pb.RuntimePersistentRepairState
                    .RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED));
  } else if (c.hasRevokeRuntimePersistentRepair()) {
    final v = c.revokeRuntimePersistentRepair;
    _require(r.recordId == v.recordId &&
        r.recordSha256 == v.expectedRecordSha256 &&
        persistentRepairRevisionCovers(
            r.recordRevision, v.expectedRecordRevision) &&
        r.recordRevision != v.expectedRecordRevision);
  }
}

void validatePersistentRepairMutationResponse(
    pb.ExecuteRequest c, pb.ExecuteResponse response) {
  canonicalPersistentRepairMutation(c);
  final apply = c.hasApplyRuntimePersistentRepair();
  if (c.hasSetRuntimePersistentRepairEnabled()) {
    _require(response.hasSetRuntimePersistentRepairEnabled());
    final v = response.setRuntimePersistentRepairEnabled;
    _require(v.profileId == c.setRuntimePersistentRepairEnabled.profileId &&
        v.hasMutation() &&
        v.hasResult());
    validatePersistentRepairCommandResult(c, v.result);
    return;
  }
  _require(apply
      ? response.hasApplyRuntimePersistentRepair()
      : response.hasRevokeRuntimePersistentRepair());
  final v = apply
      ? response.applyRuntimePersistentRepair
      : response.revokeRuntimePersistentRepair;
  final profile = apply
      ? c.applyRuntimePersistentRepair.profileId
      : c.revokeRuntimePersistentRepair.profileId;
  _require(v.profileId == profile && v.hasMutation() && v.hasResult());
  validatePersistentRepairMutationResult(
      v.result,
      profile,
      apply
          ? common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR
          : common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR);
  if (!apply) {
    final command = c.revokeRuntimePersistentRepair;
    _require(v.result.recordId == command.recordId &&
        v.result.recordSha256 == command.expectedRecordSha256 &&
        persistentRepairRevisionCovers(
            v.result.recordRevision, command.expectedRecordRevision) &&
        v.result.recordRevision != command.expectedRecordRevision);
  }
}

void validatePersistentRepairQuery(pb.QueryMutationResponse q) {
  final expected = q.hasReceipt() &&
      q.receipt.hasRef() &&
      persistentRepairMutationOperations.contains(q.receipt.ref.operation) &&
      q.receipt.state == common.MutationState.MUTATION_STATE_COMMITTED;
  _require(q.hasPersistentRepair() == expected);
  if (expected) {
    _require(q.hasCommittedProfileId() &&
        !q.hasTargetClear() &&
        !q.hasTemporaryTargetRoute());
    validatePersistentRepairMutationResult(
        q.persistentRepair, q.committedProfileId, q.receipt.ref.operation);
  }
}
