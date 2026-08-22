import 'dart:convert';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'control_v1_go_json.dart';
import 'control_v1_errors.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;

const temporaryTargetMutationOperations = {
  common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
};
bool isTemporaryTargetMutation(pb.ExecuteRequest value) =>
    value.hasApplyRuntimeTemporaryTargetRoute() ||
    value.hasRevokeRuntimeTemporaryTargetRoute();
final _hash = RegExp(r'^sha256:[0-9a-f]{64}$');
final _record = RegExp(r'^ttr1:[0-9a-f]{32}$');
void _require(bool value) {
  if (!value) {
    throw const NetPilotControlV1Exception(
        'temporary target mutation identity is invalid');
  }
}

bool _text(String value) =>
    value.trim() == value &&
    value.isNotEmpty &&
    utf8.encode(value).length <= 128 &&
    !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(value);

/// uint64 revisions remain decimal unsigned integers on VM and Web; toInt()
/// would silently turn the high bit into a negative payload and change its hash.
String canonicalTemporaryTargetMutation(pb.ExecuteRequest value) {
  const q = goControlV1JsonString;
  if (value.hasApplyRuntimeTemporaryTargetRoute()) {
    final c = value.applyRuntimeTemporaryTargetRoute;
    _require(_text(c.profileId) &&
        RegExp(r'^ttrp1:[0-9a-f]{32}$').hasMatch(c.previewId) &&
        _hash.hasMatch(c.previewSha256) &&
        _hash.hasMatch(c.expectedSlotRevision));
    return '{"expected_slot_revision":${q(c.expectedSlotRevision)},"preview_id":${q(c.previewId)},"preview_sha256":${q(c.previewSha256)},"profile_id":${q(c.profileId)}}';
  }
  _require(value.hasRevokeRuntimeTemporaryTargetRoute());
  final c = value.revokeRuntimeTemporaryTargetRoute;
  _require(_text(c.profileId) &&
      _record.hasMatch(c.recordId) &&
      c.expectedRecordRevision != Int64.ZERO &&
      _hash.hasMatch(c.expectedRecordSha256) &&
      _hash.hasMatch(c.expectedSlotRevision));
  return '{"expected_record_revision":${c.expectedRecordRevision.toStringUnsigned()},"expected_record_sha256":${q(c.expectedRecordSha256)},"expected_slot_revision":${q(c.expectedSlotRevision)},"profile_id":${q(c.profileId)},"record_id":${q(c.recordId)}}';
}

String temporaryTargetMutationFingerprint(pb.ExecuteRequest command) =>
    'sha256:${sha256.convert(utf8.encode(canonicalTemporaryTargetMutation(command)))}';

bool temporaryTargetRevisionCovers(Int64 newer, Int64 older) =>
    BigInt.parse(newer.toStringUnsigned()) >=
    BigInt.parse(older.toStringUnsigned());

void validateTemporaryTargetMutationResult(
    pb.RuntimeTemporaryTargetRouteMutationResult result,
    String profileId,
    common.Operation operation) {
  _require(temporaryTargetMutationOperations.contains(operation) &&
      _text(profileId) &&
      result.profileId == profileId &&
      _record.hasMatch(result.recordId) &&
      result.recordRevision != Int64.ZERO &&
      _hash.hasMatch(result.recordSha256) &&
      _hash.hasMatch(result.slotRevision) &&
      result.expiresAtUnixMs > Int64.ZERO &&
      result.temporaryRoutesEpoch != Int64.ZERO &&
      temporaryTargetRevisionCovers(
          result.temporaryRoutesEpoch, result.recordRevision) &&
      result.appliesToNewConnections &&
      result.state ==
          (operation ==
                  common
                      .Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE
              ? pb.RuntimeTemporaryTargetRouteState
                  .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE
              : pb.RuntimeTemporaryTargetRouteState
                  .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED));
}

void validateTemporaryTargetMutationResponse(
    pb.ExecuteRequest command, pb.ExecuteResponse response) {
  canonicalTemporaryTargetMutation(command);
  final apply = command.hasApplyRuntimeTemporaryTargetRoute();
  _require(apply
      ? response.hasApplyRuntimeTemporaryTargetRoute()
      : response.hasRevokeRuntimeTemporaryTargetRoute());
  final result = apply
      ? response.applyRuntimeTemporaryTargetRoute
      : response.revokeRuntimeTemporaryTargetRoute;
  final profile = apply
      ? command.applyRuntimeTemporaryTargetRoute.profileId
      : command.revokeRuntimeTemporaryTargetRoute.profileId;
  _require(result.profileId == profile &&
      result.hasMutation() &&
      result.hasResult());
  validateTemporaryTargetMutationResult(
      result.result,
      profile,
      apply
          ? common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE
          : common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE);
  if (!apply) {
    final c = command.revokeRuntimeTemporaryTargetRoute;
    _require(result.result.recordId == c.recordId &&
        result.result.recordSha256 == c.expectedRecordSha256 &&
        temporaryTargetRevisionCovers(
            result.result.recordRevision, c.expectedRecordRevision));
  }
}

void validateTemporaryTargetQuery(pb.QueryMutationResponse query) {
  final expected = query.hasReceipt() &&
      query.receipt.hasRef() &&
      temporaryTargetMutationOperations.contains(query.receipt.ref.operation) &&
      query.receipt.state == common.MutationState.MUTATION_STATE_COMMITTED;
  _require(query.hasTemporaryTargetRoute() == expected);
  if (expected) {
    _require(query.hasCommittedProfileId() && !query.hasTargetClear());
    validateTemporaryTargetMutationResult(query.temporaryTargetRoute,
        query.committedProfileId, query.receipt.ref.operation);
  }
}
