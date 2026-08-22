import 'package:fixnum/fixnum.dart';
import 'control_v1_adapters.dart';
import 'control_v1_daily_use.dart';
import 'control_v1_errors.dart';
import 'control_v1_temporary_target_contract.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;

abstract interface class TemporaryTargetMutationClientProvider {
  TemporaryTargetMutationClientPort? get temporaryTargetMutations;
}

abstract interface class TemporaryTargetMutationClientPort {
  PreparedTemporaryTargetMutation prepare(pb.ExecuteRequest command);
  Future<pb.RuntimeTemporaryTargetRouteMutationResponse> sendPrepared(
      PreparedTemporaryTargetMutation command,
      {required Future<void> Function(PreparedTemporaryTargetMutation)
          persistBeforeSend});
  Future<pb.QueryMutationResponse> query(
      PreparedTemporaryTargetMutation command);
}

/// Copying the exact command is mandatory: a recovered reference grants query
/// authority only. Replacing any field requires a new, explicitly reviewed action.
class PreparedTemporaryTargetMutation {
  PreparedTemporaryTargetMutation(
      pb.ExecuteRequest command, NetPilotMutationHandle handle)
      : command = command.deepCopy()..freeze(),
        handle = NetPilotMutationHandle(handle.toProto()) {
    validate();
  }
  final pb.ExecuteRequest command;
  final NetPilotMutationHandle handle;
  bool get isApply => command.hasApplyRuntimeTemporaryTargetRoute();
  String get profileId => isApply
      ? command.applyRuntimeTemporaryTargetRoute.profileId
      : command.revokeRuntimeTemporaryTargetRoute.profileId;
  void validate() {
    final operation = isApply
        ? common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE
        : common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE;
    final r = handle.toProto();
    final match = RegExp(r'^m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$')
        .firstMatch(r.logicalId);
    if (match == null ||
        match.group(3) == '0' * 32 ||
        r.operation != operation ||
        int.tryParse(match.group(1)!) != handle.createdUnixMs ||
        int.tryParse(match.group(2)!) != handle.expiresUnixMs ||
        handle.createdUnixMs <= 0 ||
        handle.expiresUnixMs <= handle.createdUnixMs ||
        handle.expiresUnixMs - handle.createdUnixMs >
            30 * 24 * 60 * 60 * 1000 ||
        handle.payloadFingerprint !=
            temporaryTargetMutationFingerprint(command)) {
      throw const NetPilotControlV1Exception(
          'temporary target command and recovery reference differ');
    }
  }
}

/// Uses the negotiated binary transport and existing journal. Installation and
/// actual traffic are read separately; no committed receipt implies either.
class ControlV1TemporaryTargetMutationClient
    implements TemporaryTargetMutationClientPort {
  ControlV1TemporaryTargetMutationClient(this._execute,
      {required this.prepareHandle});
  final DailyUseExecute _execute;
  final NetPilotMutationHandle Function(common.Operation, String) prepareHandle;
  @override
  PreparedTemporaryTargetMutation prepare(pb.ExecuteRequest command) {
    final frozen = command.deepCopy()..freeze();
    final fingerprint = temporaryTargetMutationFingerprint(frozen);
    final operation = frozen.hasApplyRuntimeTemporaryTargetRoute()
        ? common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE
        : common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE;
    return PreparedTemporaryTargetMutation(
        frozen, prepareHandle(operation, fingerprint));
  }

  @override
  Future<pb.RuntimeTemporaryTargetRouteMutationResponse> sendPrepared(
      PreparedTemporaryTargetMutation prepared,
      {required Future<void> Function(PreparedTemporaryTargetMutation)
          persistBeforeSend}) async {
    prepared.validate();
    await persistBeforeSend(prepared);
    final response = await _execute(
        prepared.handle.operation,
        prepared.command,
        prepared.isApply
            ? pb.ExecuteResponse_Result.applyRuntimeTemporaryTargetRoute
            : pb.ExecuteResponse_Result.revokeRuntimeTemporaryTargetRoute,
        mutation: true,
        resumeHandle: prepared.handle,
        validateMutationResult: (response) =>
            validateTemporaryTargetMutationResponse(
                prepared.command, response));
    validateTemporaryTargetMutationResponse(prepared.command, response);
    final result = prepared.isApply
        ? response.applyRuntimeTemporaryTargetRoute
        : response.revokeRuntimeTemporaryTargetRoute;
    _receipt(result.mutation, prepared, requireCommitted: true);
    return result.deepCopy()..freeze();
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedTemporaryTargetMutation prepared) async {
    prepared.validate();
    final response = (await _execute(
            common.Operation.OPERATION_QUERY_MUTATION,
            pb.ExecuteRequest(
                queryMutation:
                    pb.QueryMutationRequest(ref: prepared.handle.toProto())),
            pb.ExecuteResponse_Result.queryMutation))
        .queryMutation;
    _require(response.hasReceipt());
    _receipt(response.receipt, prepared);
    validateTemporaryTargetQuery(response);
    final committed =
        response.receipt.state == common.MutationState.MUTATION_STATE_COMMITTED;
    final rejected = response.receipt.state ==
        common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    _require(response.hasCommittedProfileId() == committed &&
        (!committed || response.committedProfileId == prepared.profileId) &&
        response.hasTerminalError() == rejected &&
        !response.hasTargetClear());
    if (rejected) {
      final error = response.terminalError;
      _require(error.code != common.ErrorCode.ERROR_CODE_UNSPECIFIED &&
          common.ErrorCode.values.contains(error.code) &&
          error.origin != common.ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED &&
          common.ErrorOrigin.values.contains(error.origin) &&
          error.message.trim().isNotEmpty &&
          !error.retryable);
    }
    if (committed && !prepared.isApply) {
      final c = prepared.command.revokeRuntimeTemporaryTargetRoute,
          r = response.temporaryTargetRoute;
      _require(r.recordId == c.recordId &&
          r.recordSha256 == c.expectedRecordSha256 &&
          temporaryTargetRevisionCovers(
              r.recordRevision, c.expectedRecordRevision));
    }
    return response.deepCopy()..freeze();
  }

  void _receipt(
      common.MutationReceipt receipt, PreparedTemporaryTargetMutation prepared,
      {bool requireCommitted = false}) {
    _require(receipt.hasRef() &&
        receipt.ref == prepared.handle.toProto() &&
        receipt.state != common.MutationState.MUTATION_STATE_UNSPECIFIED &&
        common.MutationState.values.contains(receipt.state) &&
        (!requireCommitted ||
            receipt.state == common.MutationState.MUTATION_STATE_COMMITTED));
    final hasVersion =
        receipt.state != common.MutationState.MUTATION_STATE_NOT_FOUND;
    final terminal = {
      common.MutationState.MUTATION_STATE_COMMITTED,
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      common.MutationState.MUTATION_STATE_EXPIRED,
      common.MutationState.MUTATION_STATE_OUTCOME_EVICTED
    }.contains(receipt.state);
    _require(receipt.hasStateVersion() == hasVersion &&
        terminal == (receipt.terminalUnixMs > Int64.ZERO));
    if (hasVersion) controlV1StateVersionView(receipt.stateVersion);
  }

  void _require(bool valid) {
    if (!valid) {
      throw const NetPilotControlV1Exception(
          'temporary target mutation outcome is miscorrelated or incomplete');
    }
  }
}
