import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as control;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';

import 'support/control_v1_test_support.dart';

void main() {
  test('client begins then uses same-ref bounded non-busy queries', () async {
    final host = _ProfileFileHost(completeAfterQueries: 2);
    final delays = <Duration>[];
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => _nonce,
      activityRequestPollInterval: const Duration(milliseconds: 7),
      profileFileMaxQueries: 3,
      activityRequestDelay: (delay) async => delays.add(delay),
    );

    final result = await client.pickProfileFile();

    expect(result?.sourceName, 'profile.yaml');
    expect(result?.contentLease.opaqueToken, _leaseToken);
    expect(
      result?.contentLease.descriptor.contentSha256,
      _contentSha256,
    );
    expect(host.actions, [
      pb.PickProfileFileRequest_Action.begin,
      pb.PickProfileFileRequest_Action.query,
      pb.PickProfileFileRequest_Action.query,
    ]);
    expect(host.logicalIds.toSet(), hasLength(1));
    expect(delays, [
      const Duration(milliseconds: 7),
      const Duration(milliseconds: 7),
    ]);
    expect(
      host.responseBuffers.every((bytes) => bytes.every((byte) => byte == 0)),
      isTrue,
    );
    expect(
      host.requestBuffers.every((bytes) => bytes.every((byte) => byte == 0)),
      isTrue,
    );
  });

  test('typed cancellation is terminal and never retries another begin',
      () async {
    final host = _ProfileFileHost(cancelOnFirstQuery: true);
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => _nonce,
      activityRequestPollInterval: const Duration(milliseconds: 1),
      profileFileMaxQueries: 2,
      activityRequestDelay: (_) async {},
    );

    expect(await client.pickProfileFile(), isNull);
    expect(
      host.actions.where(
        (action) => action == pb.PickProfileFileRequest_Action.begin,
      ),
      hasLength(1),
    );
  });

  for (final brokerCode in [
    'PROFILE_FILE_SOURCE_INVALID',
    'PROFILE_FILE_TOO_LARGE',
  ]) {
    test(
        'Host file $brokerCode preserves the broker code without rebinding or retrying',
        () async {
      final host = _ProfileFileHost(
          failureOnFirstQuery: true, failureBrokerCode: brokerCode);
      final client = testControlV1Client(
        exchange: host.exchange,
        nowMs: () => _now,
        activityRequestNonce: () => _nonce,
        profileFileMaxQueries: 2,
        activityRequestDelay: (_) async {},
      );
      await expectLater(
        client.pickProfileFile(),
        throwsA(isA<NetPilotControlV1Exception>()
            .having(
                (e) => e.activityRequestBrokerCode, 'broker code', brokerCode)
            .having((e) => e.code, 'code',
                common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION)
            .having((e) => e.origin, 'origin',
                common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
            .having((e) => e.retryable, 'retryable', isFalse)),
      );
      expect(host.actions, [
        pb.PickProfileFileRequest_Action.begin,
        pb.PickProfileFileRequest_Action.query,
      ]);
      expect(host.logicalIds.toSet(), hasLength(1));
    });
  }

  test('a terminal OP211 expiry takes precedence on the last allowed query',
      () async {
    final host = _ProfileFileHost(expireOnFirstQuery: true);
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => _nonce,
      profileFileMaxQueries: 1,
      activityRequestDelay: (_) async {},
    );
    await expectLater(
        client.pickProfileFile(), throwsA(isA<ProfileFilePickerExpired>()));
    expect(host.actions, [
      pb.PickProfileFileRequest_Action.begin,
      pb.PickProfileFileRequest_Action.query,
    ]);
    expect(host.logicalIds.toSet(), hasLength(1));
  });

  test('client requires OP211 negotiation and enforces query budget', () async {
    final missing = _ProfileFileHost(omitOperation: true);
    final missingClient = testControlV1Client(
      exchange: missing.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => _nonce,
      activityRequestPollInterval: const Duration(milliseconds: 1),
      profileFileMaxQueries: 1,
      activityRequestDelay: (_) async {},
    );
    await expectLater(
      missingClient.pickProfileFile(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(missing.actions, isEmpty);

    final pending = _ProfileFileHost(completeAfterQueries: 99);
    var delays = 0;
    final boundedClient = testControlV1Client(
      exchange: pending.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => _nonce,
      activityRequestPollInterval: const Duration(milliseconds: 1),
      profileFileMaxQueries: 1,
      activityRequestDelay: (_) async => delays += 1,
    );
    await expectLater(
      boundedClient.pickProfileFile(),
      throwsA(
        isA<ProfileFilePickerTimedOut>().having(
          (error) => error.retryable,
          'retryable',
          isTrue,
        ),
      ),
    );
    expect(delays, 1);
    expect(pending.actions, [
      pb.PickProfileFileRequest_Action.begin,
      pb.PickProfileFileRequest_Action.query,
    ]);
  });
}

final class _ProfileFileHost {
  _ProfileFileHost({
    this.completeAfterQueries = 1,
    this.cancelOnFirstQuery = false,
    this.expireOnFirstQuery = false,
    this.failureOnFirstQuery = false,
    this.failureBrokerCode = 'PROFILE_FILE_SOURCE_INVALID',
    this.omitOperation = false,
  });

  final int completeAfterQueries;
  final bool cancelOnFirstQuery;
  final bool expireOnFirstQuery;
  final bool failureOnFirstQuery;
  final String failureBrokerCode;
  final bool omitOperation;
  final List<pb.PickProfileFileRequest_Action> actions = [];
  final List<String> logicalIds = [];
  final List<Uint8List> requestBuffers = [];
  final List<Uint8List> responseBuffers = [];
  pb.ActivityRequestRef? _ref;
  var _queries = 0;
  var _sequence = 0;

  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
    requestBuffers.add(bytes);
    final request = control.RequestEnvelope.fromBuffer(bytes);
    final response = switch (request.whichRequest()) {
      control.RequestEnvelope_Request.negotiate => _negotiate(request),
      control.RequestEnvelope_Request.execute => _execute(request),
      _ => throw StateError('unexpected control request'),
    };
    final responseBytes = Uint8List.fromList(response.writeToBuffer());
    responseBuffers.add(responseBytes);
    return responseBytes;
  }

  control.ResponseEnvelope _negotiate(control.RequestEnvelope request) {
    final requested = request.negotiate.requestedOperations.where(
      (operation) =>
          !omitOperation ||
          operation != common.Operation.OPERATION_PICK_PROFILE_FILE,
    );
    return _envelope(
      request,
      negotiate: common.NegotiateResponse(
        selectedProtocolVersion: 1,
        schemaFingerprint: netPilotSchemaFingerprint,
        platform: common.Platform.PLATFORM_ANDROID,
        platformVersion: 'android-test',
        coreVersion: 'core-test',
        diagnosticSchemaVersion: 11,
        features: const ['binary_exchange', 'typed_activity_requests'],
        limits: common.TransportLimits(
          maxRequestBytes: 64 * 1024,
          maxResponseBytes: 2 * 1024 * 1024,
          maxInFlightRequests: 2,
          defaultDeadlineMs: 5000,
        ),
        operations: [
          for (final operation in requested)
            common.OperationCapability(
              operation: operation,
              owner: controlV1OperationOwner(operation),
              enabled: true,
              cancellable: false,
              mutationRefRequired: _mutationOperations.contains(operation),
              maxRequestBytes: 64 * 1024,
              maxResponseBytes: 2 * 1024 * 1024,
              tunnelArtifactHostExecutionCapability: {
                common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
                common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
              }.contains(operation)
                  ? testTunnelArtifactHostExecutionCapability()
                  : null,
            ),
        ],
      ),
    );
  }

  control.ResponseEnvelope _execute(control.RequestEnvelope request) {
    expect(
      request.execute.whichOperation(),
      control.ExecuteRequest_Operation.pickProfileFile,
    );
    final picker = request.execute.pickProfileFile;
    actions.add(picker.whichAction());
    _sequence += 1;
    switch (picker.whichAction()) {
      case pb.PickProfileFileRequest_Action.begin:
        _ref = picker.begin.ref.clone();
      case pb.PickProfileFileRequest_Action.query:
        expect(picker.query.ref.writeToBuffer(), _ref!.writeToBuffer());
        _queries += 1;
      case pb.PickProfileFileRequest_Action.notSet:
        throw StateError('OP211 request omitted its action');
    }
    logicalIds.add(_ref!.logicalId);
    final cancelled = cancelOnFirstQuery && _queries >= 1;
    final failed = failureOnFirstQuery && _queries >= 1;
    final expired = expireOnFirstQuery && _queries >= 1;
    final completed =
        !cancelled && !failed && !expired && _queries >= completeAfterQueries;
    final state = expired
        ? pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_EXPIRED
        : failed
            ? pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_FAILED
            : cancelled
                ? pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_CANCELLED
                : completed
                    ? pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED
                    : pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING;
    final updated = expired ? _ref!.expiresUnixMs.toInt() : _now + _sequence;
    return _envelope(
      request,
      execute: control.ExecuteResponse(
        pickProfileFile: pb.PickProfileFileResponse(
          receipt: pb.ActivityRequestReceipt(
            ref: _ref!.clone(),
            state: state,
            replayed: false,
            updatedUnixMs: Int64(updated),
            terminalUnixMs:
                state == pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING
                    ? null
                    : Int64(updated),
            terminalError: failed
                ? common.StructuredError(
                    code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                    origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                    message: 'selected profile file is invalid',
                    retryable: false,
                    metadata: [MapEntry('broker_code', failureBrokerCode)])
                : null,
          ),
          completed: completed
              ? pb.PickedProfileFile(
                  sourceName: 'profile.yaml',
                  contentLease: _lease(),
                )
              : null,
          cancelled: cancelled
              ? pb.ActivityRequestCancelled(reason: 'user_cancelled')
              : null,
          expired: expired
              ? pb.ActivityRequestExpired(expiredUnixMs: _ref!.expiresUnixMs)
              : null,
        ),
      ),
    );
  }

  control.ResponseEnvelope _envelope(
    control.RequestEnvelope request, {
    common.NegotiateResponse? negotiate,
    control.ExecuteResponse? execute,
  }) =>
      control.ResponseEnvelope(
        protocolVersion: 1,
        schemaFingerprint: netPilotSchemaFingerprint,
        requestId: request.requestId,
        completedUnixMs: Int64(_now + 1),
        negotiate: negotiate,
        execute: execute,
      );
}

const int _now = 1735689600000;
const String _nonce = '21111111111111111111111111111111';
const String _leaseToken = 'picked-profile-lease';
const String _contentSha256 =
    'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';

pb.ProfileContentLease _lease() => pb.ProfileContentLease(
      opaqueToken: _leaseToken,
      descriptor: pb.ProfileContentDescriptor(
        contentSizeBytes: Int64(23),
        contentSha256: _contentSha256,
      ),
      createdUnixMs: Int64(_now),
      expiresUnixMs: Int64(_now + 60000),
    );

const Set<common.Operation> _mutationOperations = {
  common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
  common.Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
  common.Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY,
  common.Operation.OPERATION_APPLY_PROFILE_UPDATE,
  common.Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
  common.Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
  common.Operation.OPERATION_SAVE_PROFILE,
  common.Operation.OPERATION_ACTIVATE_PROFILE,
  common.Operation.OPERATION_RENAME_PROFILE,
  common.Operation.OPERATION_DELETE_PROFILE,
  common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
  common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
  common.Operation.OPERATION_DELETE_RULE_OVERLAY,
  common.Operation.OPERATION_CLEAR_DECISION_CACHE,
  common.Operation.OPERATION_RESTORE_DECISION_CACHE,
  common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
  common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
  common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
  common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
  common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
  common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
  common.Operation.OPERATION_START_TUNNEL,
  common.Operation.OPERATION_STOP_TUNNEL,
  common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
};
