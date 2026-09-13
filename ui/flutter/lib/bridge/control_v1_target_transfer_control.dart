import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';

import 'control_v1_adapters.dart';
import 'control_v1_daily_use.dart';
import 'control_v1_enhancement_target_cache.dart';
import 'control_v1_errors.dart';
import 'control_v1_go_json.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'target_evidence_models.dart';

abstract interface class TargetTransferControlClientProvider {
  TargetTransferControlClientPort? get targetTransferControl;
}

abstract interface class TargetTransferControlClientPort {
  PreparedTargetTransferControlMutation prepare(pb.ExecuteRequest command);
  Future<pb.RuntimeTargetTransferControlMutationResponse> sendPrepared(
      PreparedTargetTransferControlMutation command,
      {required Future<void> Function() persistBeforeSend});
  Future<pb.QueryMutationResponse> query(
      PreparedTargetTransferControlMutation command);
}

void _require(bool valid) {
  if (!valid) {
    throw const NetPilotControlV1Exception(
        'target transfer control command or response is incomplete or miscorrelated');
  }
}

String targetTransferControlFingerprint(pb.ExecuteRequest command) {
  _require(command.hasSetRuntimeTargetTransferPaused());
  final c = command.setRuntimeTargetTransferPaused;
  _require(c.profileId.isNotEmpty &&
      c.profileId == c.profileId.trim() &&
      utf8.encode(c.profileId).length <= 256 &&
      !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(c.profileId) &&
      enhancementCacheHash(c.expectedConfigurationRevision) &&
      c.hasExpectedControlRevision() &&
      c.expectedControlRevision != Int64(-1) &&
      c.hasPaused() &&
      c.hasTarget());
  final target = enhancementCacheTargetView(c.target);
  _require({'tcp', 'udp'}.contains(target.protocol));
  const q = goControlV1JsonString;
  final t = c.target;
  final canonical =
      '{"expected_configuration_revision":${q(c.expectedConfigurationRevision)},"expected_control_revision":${c.expectedControlRevision.toStringUnsigned()},"paused":${c.paused},"profile_id":${q(c.profileId)},"target":{"family":${q(t.family)},"kind":${q(t.kind)},"port":${t.port},"protocol":${q(t.protocol)},"value":${q(t.value)}}}';
  return 'sha256:${sha256.convert(utf8.encode(canonical))}';
}

class PreparedTargetTransferControlMutation {
  PreparedTargetTransferControlMutation(
      pb.ExecuteRequest value, NetPilotMutationHandle ref)
      : command = value.deepCopy()..freeze(),
        handle = NetPilotMutationHandle(ref.toProto()) {
    validate();
  }
  final pb.ExecuteRequest command;
  final NetPilotMutationHandle handle;
  pb.SetRuntimeTargetTransferPausedRequest get request =>
      command.setRuntimeTargetTransferPaused;
  String get profileId => request.profileId;
  TargetIdentityView get target => enhancementCacheTargetView(request.target);
  bool get paused => request.paused;
  void validate() {
    final ref = handle.toProto();
    final match = RegExp(r'^m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$')
        .firstMatch(ref.logicalId);
    _require(match != null &&
        match.group(3) != '0' * 32 &&
        int.tryParse(match.group(1)!) == handle.createdUnixMs &&
        int.tryParse(match.group(2)!) == handle.expiresUnixMs &&
        handle.createdUnixMs > 0 &&
        handle.expiresUnixMs > handle.createdUnixMs &&
        handle.expiresUnixMs - handle.createdUnixMs <=
            30 * 24 * 60 * 60 * 1000 &&
        ref.operation ==
            common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED &&
        ref.payloadFingerprint == targetTransferControlFingerprint(command));
  }
}

class ControlV1TargetTransferControlClient
    implements TargetTransferControlClientPort {
  ControlV1TargetTransferControlClient(this._execute,
      {required this.prepareHandle});
  final DailyUseExecute _execute;
  final NetPilotMutationHandle Function(common.Operation, String) prepareHandle;

  @override
  PreparedTargetTransferControlMutation prepare(pb.ExecuteRequest command) =>
      PreparedTargetTransferControlMutation(
          command,
          prepareHandle(
              common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
              targetTransferControlFingerprint(command)));

  void _receipt(common.MutationReceipt receipt,
      PreparedTargetTransferControlMutation command,
      {bool committed = false}) {
    final terminal = {
      common.MutationState.MUTATION_STATE_COMMITTED,
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      common.MutationState.MUTATION_STATE_EXPIRED,
      common.MutationState.MUTATION_STATE_OUTCOME_EVICTED
    }.contains(receipt.state);
    _require(receipt.hasRef() &&
        receipt.ref == command.handle.toProto() &&
        receipt.state != common.MutationState.MUTATION_STATE_UNSPECIFIED &&
        common.MutationState.values.contains(receipt.state) &&
        (!committed ||
            receipt.state == common.MutationState.MUTATION_STATE_COMMITTED) &&
        receipt.hasStateVersion() ==
            (receipt.state != common.MutationState.MUTATION_STATE_NOT_FOUND) &&
        terminal == (receipt.terminalUnixMs > Int64.ZERO));
    if (receipt.hasStateVersion()) {
      controlV1StateVersionView(receipt.stateVersion);
    }
  }

  void _result(pb.RuntimeTargetTransferControlMutationResult result,
      PreparedTargetTransferControlMutation command) {
    final c = command.request;
    _require(result.configurationRevision == c.expectedConfigurationRevision &&
        result.previousControlRevision == c.expectedControlRevision &&
        result.controlRevision == c.expectedControlRevision + Int64.ONE &&
        result.hasTarget() &&
        result.target == c.target &&
        result.hasPaused() &&
        result.paused == c.paused &&
        result.appliesToNewConnections);
  }

  @override
  Future<pb.RuntimeTargetTransferControlMutationResponse> sendPrepared(
      PreparedTargetTransferControlMutation command,
      {required Future<void> Function() persistBeforeSend}) async {
    command.validate();
    await persistBeforeSend();
    void validate(pb.ExecuteResponse response) {
      final result = response.setRuntimeTargetTransferPaused;
      _require(result.profileId == command.profileId &&
          result.hasMutation() &&
          result.hasResult());
      _receipt(result.mutation, command, committed: true);
      _result(result.result, command);
    }

    final response = await _execute(command.handle.operation, command.command,
        pb.ExecuteResponse_Result.setRuntimeTargetTransferPaused,
        mutation: true,
        resumeHandle: command.handle,
        validateMutationResult: validate);
    validate(response);
    return response.setRuntimeTargetTransferPaused.deepCopy()..freeze();
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedTargetTransferControlMutation command) async {
    command.validate();
    final response = (await _execute(
            common.Operation.OPERATION_QUERY_MUTATION,
            pb.ExecuteRequest(
                queryMutation:
                    pb.QueryMutationRequest(ref: command.handle.toProto())),
            pb.ExecuteResponse_Result.queryMutation))
        .queryMutation;
    _require(response.hasReceipt());
    _receipt(response.receipt, command);
    final committed =
        response.receipt.state == common.MutationState.MUTATION_STATE_COMMITTED;
    final rejected = response.receipt.state ==
        common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    _require(response.hasCommittedProfileId() == committed &&
        (!committed || response.committedProfileId == command.profileId) &&
        response.hasTargetTransferControl() == committed &&
        response.hasTerminalError() == rejected &&
        !response.hasTargetClear() &&
        !response.hasTemporaryTargetRoute() &&
        !response.hasPersistentRepair() &&
        !response.hasEnhancementGrant() &&
        !response.hasEnhancementTargetCache());
    if (committed) _result(response.targetTransferControl, command);
    if (rejected) {
      final error = response.terminalError;
      _require(error.code != common.ErrorCode.ERROR_CODE_UNSPECIFIED &&
          common.ErrorCode.values.contains(error.code) &&
          error.origin != common.ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED &&
          common.ErrorOrigin.values.contains(error.origin) &&
          error.message.trim().isNotEmpty &&
          !error.retryable);
    }
    return response.deepCopy()..freeze();
  }
}
