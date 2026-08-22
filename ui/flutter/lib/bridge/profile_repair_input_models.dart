import 'dart:convert';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'control_v1_adapters.dart';
import 'control_v1_daily_use.dart';
import 'control_v1_errors.dart';
import 'control_v1_go_json.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'gen/netpilot/v1/read_models.pb.dart' as reads;
import 'models.dart';
import 'persistent_repair_models.dart';
import 'scoped_persistent_repair_validation.dart';
import 'scoped_temporary_target_validation.dart';

final _hash = RegExp(r'^sha256:[0-9a-f]{64}$');
bool _text(String v, int max) =>
    v.isNotEmpty &&
    v == v.trim() &&
    utf8.encode(v).length <= max &&
    !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(v);
void _require(bool v) {
  if (!v) {
    throw const NetPilotControlV1Exception(
        'restored repair input is invalid or miscorrelated');
  }
}

void validateProfileRepairInput(pb.ProfileRepairInput v) {
  validateScopedTemporaryTargetKnownFields(v);
  _require(v.writeToBuffer().length <= 32 * 1024 &&
      v.hasTarget() &&
      v.hasScope() &&
      _hash.hasMatch(v.identitySha256) &&
      (v.hasScopedRecipe()
          ? v.selectedPath.isEmpty
          : _text(v.selectedPath, 512)) &&
      !{'REJECT', 'REJECT-DROP', 'PASS'}.contains(v.selectedPath) &&
      _text(v.address, 45) &&
      {'enabled', 'disabled', 'needs_review'}.contains(v.previousState));
  final t = v.target;
  _require(t.kind == 'domain' &&
      _text(t.value, 253) &&
      t.port >= 1 &&
      t.port <= 65535 &&
      {'tcp', 'udp'}.contains(t.protocol) &&
      {'any', 'ipv4', 'ipv6'}.contains(t.family));
  validatePersistentRepairScope(v.scope);
  if (v.hasScopedRecipe()) validateScopedPersistentRecipe(v.scopedRecipe);
}

String profileRepairInputPathLabel(pb.ProfileRepairInput v) =>
    v.hasScopedRecipe()
        ? scopedPersistentRecipeLabel(v.scopedRecipe)
        : v.selectedPath;

String profileRepairInputDeletionFingerprint(
    pb.DeleteProfileRepairInputRequest v) {
  validateScopedTemporaryTargetKnownFields(v);
  _require(_text(v.profileId, 128) &&
      [v.expectedConfigurationRevision, v.expectedInputsRevision, v.inputSha256]
          .every(_hash.hasMatch));
  const q = goControlV1JsonString;
  final raw =
      '{"expected_configuration_revision":${q(v.expectedConfigurationRevision)},"expected_inputs_revision":${q(v.expectedInputsRevision)},"input_sha256":${q(v.inputSha256)},"profile_id":${q(v.profileId)}}';
  return 'sha256:${sha256.convert(utf8.encode(raw))}';
}

class PreparedProfileRepairInputDeletion {
  PreparedProfileRepairInputDeletion(
      pb.DeleteProfileRepairInputRequest command, NetPilotMutationHandle handle)
      : command = command.deepCopy()..freeze(),
        handle = NetPilotMutationHandle(handle.toProto()) {
    final h = this.handle,
        match = RegExp(r'^m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$')
            .firstMatch(h.logicalId);
    _require(
        h.operation == common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT &&
            h.payloadFingerprint ==
                profileRepairInputDeletionFingerprint(this.command) &&
            match != null &&
            match.group(3) != '0' * 32 &&
            int.tryParse(match.group(1)!) == h.createdUnixMs &&
            int.tryParse(match.group(2)!) == h.expiresUnixMs &&
            h.createdUnixMs > 0 &&
            h.expiresUnixMs > h.createdUnixMs &&
            h.expiresUnixMs - h.createdUnixMs <= 30 * 24 * 60 * 60 * 1000);
  }
  final pb.DeleteProfileRepairInputRequest command;
  final NetPilotMutationHandle handle;
}

class ProfileRepairInputsView {
  ProfileRepairInputsView(
      {required this.profileId,
      required this.configurationRevision,
      required this.inputsRevision,
      required this.sourceStateVersion,
      required Iterable<pb.ProfileRepairInput> inputs})
      : inputs = List.unmodifiable(inputs.map((v) => v.deepCopy()..freeze()));
  final String profileId, configurationRevision, inputsRevision;
  final CoreStateVersionView sourceStateVersion;
  final List<pb.ProfileRepairInput> inputs;
}

abstract interface class ProfileRepairInputClientProvider {
  ProfileRepairInputClientPort? get profileRepairInputs;
}

abstract interface class ProfileRepairInputClientPort {
  Future<ProfileRepairInputsView> read(String profileId);
  PreparedProfileRepairInputDeletion prepare(
      pb.DeleteProfileRepairInputRequest command);
  Future<reads.RuntimeMutationResponse> sendPrepared(
      PreparedProfileRepairInputDeletion command,
      {required Future<void> Function() persistBeforeSend});
  Future<pb.QueryMutationResponse> query(
      PreparedProfileRepairInputDeletion command);
}

class ControlV1ProfileRepairInputClient
    implements ProfileRepairInputClientPort {
  ControlV1ProfileRepairInputClient(this._execute,
      {required this.prepareHandle});
  final DailyUseExecute _execute;
  final NetPilotMutationHandle Function(common.Operation, String) prepareHandle;
  @override
  Future<ProfileRepairInputsView> read(String profileId) async {
    _require(_text(profileId, 128));
    String configuration = '', revision = '';
    int? total;
    CoreStateVersionView? version;
    final items = <pb.ProfileRepairInput>[], ids = <String>{};
    for (var page = 0; page < 33; page++) {
      final value = (await _execute(
              common.Operation.OPERATION_READ_PROFILE_REPAIR_INPUTS,
              pb.ExecuteRequest(
                  readProfileRepairInputs: pb.ReadProfileRepairInputsRequest(
                      profileId: profileId,
                      offset: items.length,
                      limit: 8,
                      expectedConfigurationRevision: configuration,
                      expectedInputsRevision: revision)),
              pb.ExecuteResponse_Result.readProfileRepairInputs))
          .readProfileRepairInputs;
      _require(value.writeToBuffer().length <= 320 * 1024 &&
          value.profileId == profileId &&
          value.hasSourceStateVersion() &&
          _hash.hasMatch(value.configurationRevision) &&
          _hash.hasMatch(value.inputsRevision) &&
          value.offset == items.length &&
          value.totalCount <= 256 &&
          value.offset <= value.totalCount &&
          value.inputs.length <= 8 &&
          value.offset + value.inputs.length <= value.totalCount &&
          value.complete ==
              (value.offset + value.inputs.length == value.totalCount) &&
          (value.complete || value.inputs.isNotEmpty) &&
          (total == null ||
              (value.totalCount == total &&
                  value.configurationRevision == configuration &&
                  value.inputsRevision == revision)));
      final incoming = controlV1StateVersionView(value.sourceStateVersion);
      _require(version == null || incoming.covers(version));
      version = incoming;
      configuration = value.configurationRevision;
      revision = value.inputsRevision;
      total = value.totalCount;
      for (final input in value.inputs) {
        validateProfileRepairInput(input);
        _require(ids.add(input.identitySha256));
        items.add(input);
      }
      if (value.complete) {
        return ProfileRepairInputsView(
            profileId: profileId,
            configurationRevision: configuration,
            inputsRevision: revision,
            sourceStateVersion: version,
            inputs: items);
      }
    }
    throw const NetPilotControlV1Exception(
        'restored repair pagination exceeded its bound');
  }

  @override
  PreparedProfileRepairInputDeletion prepare(
          pb.DeleteProfileRepairInputRequest c) =>
      PreparedProfileRepairInputDeletion(
          c,
          prepareHandle(common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
              profileRepairInputDeletionFingerprint(c)));
  @override
  Future<reads.RuntimeMutationResponse> sendPrepared(
      PreparedProfileRepairInputDeletion command,
      {required Future<void> Function() persistBeforeSend}) async {
    await persistBeforeSend();
    void validate(pb.ExecuteResponse r) {
      final v = r.deleteProfileRepairInput;
      _require(v.hasMutation() && v.profileId == command.command.profileId);
      _receipt(v.mutation, command, committed: true);
    }

    final response = await _execute(
        common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
        pb.ExecuteRequest(deleteProfileRepairInput: command.command),
        pb.ExecuteResponse_Result.deleteProfileRepairInput,
        mutation: true,
        resumeHandle: command.handle,
        validateMutationResult: validate);
    validate(response);
    return response.deleteProfileRepairInput.deepCopy()..freeze();
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedProfileRepairInputDeletion command) async {
    final v = (await _execute(
            common.Operation.OPERATION_QUERY_MUTATION,
            pb.ExecuteRequest(
                queryMutation:
                    pb.QueryMutationRequest(ref: command.handle.toProto())),
            pb.ExecuteResponse_Result.queryMutation))
        .queryMutation;
    _require(v.hasReceipt());
    _receipt(v.receipt, command);
    final committed =
            v.receipt.state == common.MutationState.MUTATION_STATE_COMMITTED,
        rejected = v.receipt.state ==
            common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    _require(v.hasCommittedProfileId() == committed &&
        (!committed || v.committedProfileId == command.command.profileId) &&
        v.hasTerminalError() == rejected &&
        !v.hasTargetClear() &&
        !v.hasTemporaryTargetRoute() &&
        !v.hasPersistentRepair());
    if (rejected) {
      _require(
          v.terminalError.code != common.ErrorCode.ERROR_CODE_UNSPECIFIED &&
              common.ErrorCode.values.contains(v.terminalError.code) &&
              v.terminalError.origin !=
                  common.ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED &&
              common.ErrorOrigin.values.contains(v.terminalError.origin) &&
              v.terminalError.message.trim().isNotEmpty &&
              !v.terminalError.retryable);
    }
    return v.deepCopy()..freeze();
  }

  void _receipt(
      common.MutationReceipt r, PreparedProfileRepairInputDeletion command,
      {bool committed = false}) {
    _require(r.hasRef() &&
        r.ref == command.handle.toProto() &&
        common.MutationState.values.contains(r.state) &&
        r.state != common.MutationState.MUTATION_STATE_UNSPECIFIED &&
        (!committed ||
            r.state == common.MutationState.MUTATION_STATE_COMMITTED));
    final hasVersion = r.state != common.MutationState.MUTATION_STATE_NOT_FOUND;
    final terminal = {
      common.MutationState.MUTATION_STATE_COMMITTED,
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      common.MutationState.MUTATION_STATE_EXPIRED,
      common.MutationState.MUTATION_STATE_OUTCOME_EVICTED
    }.contains(r.state);
    _require(r.hasStateVersion() == hasVersion &&
        terminal == (r.terminalUnixMs > Int64.ZERO));
    if (hasVersion) controlV1StateVersionView(r.stateVersion);
  }
}
