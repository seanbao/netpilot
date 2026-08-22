import 'dart:io';
import 'package:fixnum/fixnum.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/control_v1_temporary_target_contract.dart';
import 'package:netpilot/bridge/control_v1_temporary_target_mutations.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/temporary_target_route_models.dart';
import '../scoped_temporary_target_core_fixture_test.dart';

/// Historical exchanges from the controlled Go Core/native pipeline. UI fakes
/// below explicitly retime these facts; they do not represent live network use.
class TemporaryWirePair {
  TemporaryWirePair(int index) {
    final base =
        'android/app/src/test/resources/temporary_target_core/${index.toString().padLeft(2, '0')}';
    request = pb.RequestEnvelope.fromBuffer(
        File('$base.request.pb').readAsBytesSync());
    response = pb.ResponseEnvelope.fromBuffer(
        File('$base.response.pb').readAsBytesSync());
  }
  late final pb.RequestEnvelope request;
  late final pb.ResponseEnvelope response;
}

final temporaryWirePairs = List.generate(13, (i) => TemporaryWirePair(i + 1));
TemporaryWirePair temporaryReadPair(
        pb.RuntimeTemporaryTargetExecutionState state) =>
    temporaryWirePairs.firstWhere((p) =>
        p.response.execute.hasReadRuntimeTemporaryTargetRoute() &&
        p.response.execute.readRuntimeTemporaryTargetRoute.records
            .any((r) => r.executionStatus.state == state));
TemporaryWirePair get temporaryPreviewPair =>
    temporaryWirePairs.firstWhere((p) =>
        p.response.execute.hasPreviewRuntimeTemporaryTargetRoute() &&
        p.response.execute.previewRuntimeTemporaryTargetRoute
            .hasSelectedPath());

class ScriptedTemporaryRoutes implements TemporaryTargetRouteClientPort {
  ScriptedTemporaryRoutes({int Function()? nowMs})
      : nowMs = nowMs ?? (() => DateTime.now().millisecondsSinceEpoch);
  final int Function() nowMs;
  pb.RuntimeTemporaryTargetExecutionState state = pb
      .RuntimeTemporaryTargetExecutionState
      .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE;
  bool empty = false, stale = false;
  Object? readError;
  Future<void> Function()? beforeRead, beforePreview;
  Future<void> Function(TemporaryTargetRoutesView)? afterRead;
  common.StateVersion? sourceVersion;
  final previewRequests = <pb.PreviewRuntimeTemporaryTargetRouteRequest>[];
  int reads = 0;
  final template =
      temporaryPreviewPair.response.execute.previewRuntimeTemporaryTargetRoute;
  String get profileId => template.profileId;
  String get configuration => template.authority.configurationRevision;
  String get slot => template.slotRevision;
  TargetIdentityView get target =>
      temporaryTargetIdentityView(template.matchScope.exactTarget);
  pb.RuntimeTemporaryTargetObservationRef get observation =>
      temporaryPreviewPair
          .request.execute.previewRuntimeTemporaryTargetRoute.observation;
  ProfileView get profile => ProfileView(
      id: profileId,
      sourceName: 'Test subscription',
      configHash: configuration,
      engine: 'mihomo',
      nodes: [],
      proxyGroups: [],
      rules: [],
      warnings: []);

  @override
  Future<TemporaryTargetRoutesView> readTarget(
      String profileId, TargetIdentityView target) async {
    reads++;
    await beforeRead?.call();
    if (readError != null) throw readError!;
    final pair = temporaryReadPair(state);
    final value =
        pair.response.execute.readRuntimeTemporaryTargetRoute.deepCopy();
    if (sourceVersion != null) value.sourceStateVersion = sourceVersion!;
    final now = Int64(nowMs() - (stale ? 60000 : 0));
    final delta = now - value.observedAtUnixMs;
    value.observedAtUnixMs = now;
    value.slotRevision = slot;
    for (final record in value.records) {
      record.slotRevision = slot;
      record.createdAtUnixMs += delta;
      record.expiresAtUnixMs += delta;
      record.executionStatus.observedAtUnixMs += delta;
      for (final use in record.recentUses) {
        use.endedUnixNs += delta * Int64(1000000);
      }
    }
    if (empty) {
      value.records.clear();
      value.emptySlotExecutionStatus =
          pb.RuntimeTemporaryTargetRouteExecutionStatus(
              state: pb.RuntimeTemporaryTargetExecutionState
                  .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE,
              observedAtUnixMs: now,
              reasonCode: 'scripted_unavailable');
    }
    final view = TemporaryTargetRoutesView(
        pb.ReadRuntimeTemporaryTargetRouteRequest(
            targetSlot: pb.RuntimeTemporaryTargetSlotSelector(
                profileId: profileId,
                target: temporaryTargetIdentityProto(target))),
        value);
    await afterRead?.call(view);
    return view;
  }

  @override
  Future<TemporaryTargetRoutesView> readRecord(
          String profileId, String recordId) =>
      throw UnimplementedError();
  @override
  Future<TemporaryTargetRoutesView> readProfile(String profileId) =>
      throw UnimplementedError();
  @override
  Future<TemporaryTargetPreviewView> preview(
      pb.PreviewRuntimeTemporaryTargetRouteRequest request) async {
    previewRequests.add(request.deepCopy());
    await beforePreview?.call();
    final value = template.deepCopy();
    value.durationSeconds =
        request.durationSeconds == 0 ? 900 : request.durationSeconds;
    value.slotRevision = request.expectedSlotRevision;
    if (request.hasSelectedPath()) {
      value.selectedPath = value.candidates
          .firstWhere((c) => c.path.path == request.selectedPath)
          .path;
      value.previewValidUntilUnixMs = Int64(nowMs() + 30000);
      if (request.verifiedComparisonIdentitySha256.isNotEmpty) {
        // Explicit UI fixture projection; no native or business success claim.
        value.matchScope = pb.RuntimeTemporaryTargetMatchScope(
            domainAndVerifiedAddresses:
                pb.RuntimeTemporaryTargetDomainAddresses(
                    target: request.observation.target,
                    addresses: [
              pb.RuntimeTemporaryTargetVerifiedAddress(
                  address: '183.2.172.177',
                  verificationIdentitySha256:
                      request.verifiedComparisonIdentitySha256,
                  verifiedAtUnixMs: Int64(nowMs()),
                  validUntilUnixMs: Int64(nowMs() + 120000))
            ]));
      }
    } else {
      value.clearSelectedPath();
      value.clearPreviewId();
      value.clearPreviewSha256();
      value.clearPreviewValidUntilUnixMs();
    }
    return TemporaryTargetPreviewView(request, value);
  }
}

class ScriptedTemporaryMutations implements TemporaryTargetMutationClientPort {
  final sends = <PreparedTemporaryTargetMutation>[],
      queries = <PreparedTemporaryTargetMutation>[];
  Future<void> Function()? afterSend;
  bool dropReply = false;
  common.MutationState queryState =
      common.MutationState.MUTATION_STATE_COMMITTED;
  @override
  PreparedTemporaryTargetMutation prepare(pb.ExecuteRequest command) {
    final now = DateTime.now().millisecondsSinceEpoch;
    return PreparedTemporaryTargetMutation(
        command,
        NetPilotMutationHandle(common.MutationRef(
            operation: command.hasApplyRuntimeTemporaryTargetRoute()
                ? common
                    .Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE
                : common
                    .Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
            logicalId: 'm1:$now:${now + 3600000}:${'b' * 32}',
            createdUnixMs: Int64(now),
            expiresUnixMs: Int64(now + 3600000),
            payloadFingerprint: temporaryTargetMutationFingerprint(command))));
  }

  pb.RuntimeTemporaryTargetRouteMutationResponse _result(
      PreparedTemporaryTargetMutation prepared) {
    final current = scopedTemporaryCorePair(
        prepared.isApply ? 'installed-apply' : 'installed-revoke');
    final currentProfile = prepared.isApply
        ? current.$1.execute.applyRuntimeTemporaryTargetRoute.profileId
        : current.$1.execute.revokeRuntimeTemporaryTargetRoute.profileId;
    final value = prepared.profileId == currentProfile
        ? current.$2.execute
        : temporaryWirePairs
            .firstWhere((p) => prepared.isApply
                ? p.response.execute.hasApplyRuntimeTemporaryTargetRoute()
                : p.response.execute.hasRevokeRuntimeTemporaryTargetRoute())
            .response
            .execute;
    final result = (prepared.isApply
            ? value.applyRuntimeTemporaryTargetRoute
            : value.revokeRuntimeTemporaryTargetRoute)
        .deepCopy();
    result.mutation.ref = prepared.handle.toProto();
    return result;
  }

  @override
  Future<pb.RuntimeTemporaryTargetRouteMutationResponse> sendPrepared(
      PreparedTemporaryTargetMutation command,
      {required Future<void> Function(PreparedTemporaryTargetMutation)
          persistBeforeSend}) async {
    await persistBeforeSend(command);
    sends.add(command);
    await afterSend?.call();
    if (dropReply) {
      throw NetPilotMutationPendingException(
          handle: command.handle, message: 'scripted lost reply');
    }
    return _result(command)..freeze();
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedTemporaryTargetMutation command) async {
    queries.add(command);
    final result = _result(command);
    result.mutation.state = queryState;
    return pb.QueryMutationResponse(
        receipt: result.mutation,
        committedProfileId:
            queryState == common.MutationState.MUTATION_STATE_COMMITTED
                ? command.profileId
                : null,
        temporaryTargetRoute:
            queryState == common.MutationState.MUTATION_STATE_COMMITTED
                ? result.result
                : null)
      ..freeze();
  }
}
