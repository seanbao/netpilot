import 'package:fixnum/fixnum.dart';
import 'control_v1_adapters.dart';
import 'control_v1_daily_use.dart';
import 'control_v1_errors.dart';
import 'control_v1_persistent_repair_contract.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;

abstract interface class PersistentRepairMutationClientProvider {
  PersistentRepairMutationClientPort? get persistentRepairMutations;
}

abstract interface class PersistentRepairMutationClientPort {
  PreparedPersistentRepairMutation prepare(pb.ExecuteRequest command);
  Future<pb.RuntimePersistentRepairMutationResponse> sendPrepared(
      PreparedPersistentRepairMutation command,
      {required Future<void> Function(PreparedPersistentRepairMutation)
          persistBeforeSend});
  Future<pb.QueryMutationResponse> query(
      PreparedPersistentRepairMutation command);
}

/// Copying the exact command is mandatory: a recovered reference grants query
/// authority only. Replacing any field requires a new, explicitly reviewed action.
class PreparedPersistentRepairMutation {
  PreparedPersistentRepairMutation(
      pb.ExecuteRequest command, NetPilotMutationHandle handle)
      : command = command.deepCopy()..freeze(),
        handle = NetPilotMutationHandle(handle.toProto()) {
    validate();
  }
  final pb.ExecuteRequest command;
  final NetPilotMutationHandle handle;
  bool get isApply => command.hasApplyRuntimePersistentRepair();
  bool get isToggle => command.hasSetRuntimePersistentRepairEnabled();
  String get profileId => persistentRepairMutationProfile(command);
  void validate() {
    final operation = persistentRepairOperation(command);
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
            persistentRepairMutationFingerprint(command)) {
      throw const NetPilotControlV1Exception(
          'persistent repair command and recovery reference differ');
    }
  }
}

/// Uses the negotiated binary transport and existing journal. Installation and
/// actual traffic are read separately; no committed receipt implies either.
class ControlV1PersistentRepairMutationClient
    implements PersistentRepairMutationClientPort {
  ControlV1PersistentRepairMutationClient(this._execute,
      {required this.prepareHandle});
  final DailyUseExecute _execute;
  final NetPilotMutationHandle Function(common.Operation, String) prepareHandle;
  @override
  PreparedPersistentRepairMutation prepare(pb.ExecuteRequest command) {
    final frozen = command.deepCopy()..freeze();
    final fingerprint = persistentRepairMutationFingerprint(frozen);
    final operation = persistentRepairOperation(frozen);
    return PreparedPersistentRepairMutation(
        frozen, prepareHandle(operation, fingerprint));
  }

  @override
  Future<pb.RuntimePersistentRepairMutationResponse> sendPrepared(
      PreparedPersistentRepairMutation prepared,
      {required Future<void> Function(PreparedPersistentRepairMutation)
          persistBeforeSend}) async {
    prepared.validate();
    await persistBeforeSend(prepared);
    final response = await _execute(
        prepared.handle.operation,
        prepared.command,
        prepared.isToggle
            ? pb.ExecuteResponse_Result.setRuntimePersistentRepairEnabled
            : prepared.isApply
                ? pb.ExecuteResponse_Result.applyRuntimePersistentRepair
                : pb.ExecuteResponse_Result.revokeRuntimePersistentRepair,
        mutation: true,
        resumeHandle: prepared.handle,
        validateMutationResult: (response) =>
            validatePersistentRepairMutationResponse(
                prepared.command, response));
    validatePersistentRepairMutationResponse(prepared.command, response);
    final result = prepared.isToggle
        ? response.setRuntimePersistentRepairEnabled
        : prepared.isApply
            ? response.applyRuntimePersistentRepair
            : response.revokeRuntimePersistentRepair;
    _receipt(result.mutation, prepared, requireCommitted: true);
    return result.deepCopy()..freeze();
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedPersistentRepairMutation prepared) async {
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
    validatePersistentRepairQuery(response);
    final committed =
        response.receipt.state == common.MutationState.MUTATION_STATE_COMMITTED;
    final rejected = response.receipt.state ==
        common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    _require(response.hasCommittedProfileId() == committed &&
        (!committed || response.committedProfileId == prepared.profileId) &&
        response.hasTerminalError() == rejected &&
        !response.hasTargetClear() &&
        !response.hasTemporaryTargetRoute());
    if (rejected) {
      final error = response.terminalError;
      _require(error.code != common.ErrorCode.ERROR_CODE_UNSPECIFIED &&
          common.ErrorCode.values.contains(error.code) &&
          error.origin != common.ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED &&
          common.ErrorOrigin.values.contains(error.origin) &&
          error.message.trim().isNotEmpty &&
          !error.retryable);
    }
    if (committed) {
      validatePersistentRepairCommandResult(
          prepared.command, response.persistentRepair);
    }
    return response.deepCopy()..freeze();
  }

  void _receipt(
      common.MutationReceipt receipt, PreparedPersistentRepairMutation prepared,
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
          'persistent repair mutation outcome is miscorrelated or incomplete');
    }
  }
}
