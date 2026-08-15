import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_diagnostics_export_adapter.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as control;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';

import 'support/control_v1_test_support.dart';

void main() {
  test('client uploads exact chunks then uses bounded non-busy polling',
      () async {
    final host = _DiagnosticsExportHost(completeAfterQueries: 2);
    final delays = <Duration>[];
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => '21011111111111111111111111111111',
      activityRequestPollInterval: const Duration(milliseconds: 7),
      activityRequestMaxQueries: 3,
      activityRequestDelay: (delay) async => delays.add(delay),
    );
    final text = 'x' * (controlV1DiagnosticsExportChunkBytes + 17);

    final result = await client.exportDiagnostics(
      text,
      fileName: 'netpilot-diagnostics.txt',
    );

    expect(result.exported, isTrue);
    expect(result.uri, 'content://documents/netpilot-diagnostics.txt');
    expect(host.actions, [
      pb.ExportDiagnosticsRequest_Action.begin,
      pb.ExportDiagnosticsRequest_Action.appendChunk,
      pb.ExportDiagnosticsRequest_Action.query,
      pb.ExportDiagnosticsRequest_Action.query,
    ]);
    expect(host.chunkSizes, [controlV1DiagnosticsExportChunkBytes, 17]);
    expect(host.logicalIds.toSet(), hasLength(1));
    expect(delays, [
      const Duration(milliseconds: 7),
      const Duration(milliseconds: 7),
    ]);
    expect(host.uploadBuffersReleasedBeforePolling, isTrue);
    expect(
      host.uploadRequestBuffers,
      everyElement(everyElement(0)),
    );
  });

  test('client maps typed cancellation without another transport fallback',
      () async {
    final host = _DiagnosticsExportHost(cancelOnFirstQuery: true);
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => '21022222222222222222222222222222',
      activityRequestPollInterval: const Duration(milliseconds: 1),
      activityRequestMaxQueries: 2,
      activityRequestDelay: (_) async {},
    );

    final result = await client.exportDiagnostics(
      'cancel me',
      fileName: 'cancel.txt',
    );

    expect(result.exported, isFalse);
    expect(result.fileName, 'cancel.txt');
    expect(result.uri, isEmpty);
    expect(host.uploadBuffersReleasedBeforePolling, isTrue);
    expect(host.uploadRequestBuffers, everyElement(everyElement(0)));
  });

  test('client returns the provider actual completion file name', () async {
    final host = _DiagnosticsExportHost(
      completedFileName: 'netpilot-diagnostics.plain',
    );
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => '21077777777777777777777777777777',
      activityRequestPollInterval: const Duration(milliseconds: 1),
      activityRequestMaxQueries: 1,
      activityRequestDelay: (_) async {},
    );

    final result = await client.exportDiagnostics(
      'actual provider name',
      fileName: 'netpilot-diagnostics.txt',
    );

    expect(result.exported, isTrue);
    expect(result.fileName, 'netpilot-diagnostics.plain');
    expect(result.uri, 'content://documents/netpilot-diagnostics.plain');
  });

  test('terminal begin releases unsent chunks without transmitting them',
      () async {
    final host = _DiagnosticsExportHost(cancelOnBegin: true);
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => '21055555555555555555555555555555',
      activityRequestPollInterval: const Duration(milliseconds: 1),
      activityRequestMaxQueries: 1,
      activityRequestDelay: (_) async {},
    );

    final result = await client.exportDiagnostics(
      'x' * (controlV1DiagnosticsExportChunkBytes + 1),
      fileName: 'cancel-before-append.txt',
    );

    expect(result.exported, isFalse);
    expect(host.actions, [pb.ExportDiagnosticsRequest_Action.begin]);
    expect(host.chunkSizes, [controlV1DiagnosticsExportChunkBytes]);
    expect(host.uploadRequestBuffers, hasLength(1));
    expect(host.uploadRequestBuffers.single, everyElement(0));
  });

  test('transport exception releases the submitted append wire buffer',
      () async {
    final host = _DiagnosticsExportHost(failOnAppend: true);
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => '21066666666666666666666666666666',
      activityRequestPollInterval: const Duration(milliseconds: 1),
      activityRequestMaxQueries: 1,
      activityRequestDelay: (_) async {},
    );

    await expectLater(
      client.exportDiagnostics(
        'x' * (controlV1DiagnosticsExportChunkBytes + 1),
        fileName: 'transport-failure.txt',
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    expect(host.actions, [
      pb.ExportDiagnosticsRequest_Action.begin,
      pb.ExportDiagnosticsRequest_Action.appendChunk,
    ]);
    expect(host.uploadRequestBuffers, hasLength(2));
    expect(host.uploadRequestBuffers, everyElement(everyElement(0)));
  });

  test('client requires OP210 negotiation and enforces its query budget',
      () async {
    final missing = _DiagnosticsExportHost(omitOperation: true);
    final missingClient = testControlV1Client(
      exchange: missing.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => '21033333333333333333333333333333',
      activityRequestPollInterval: const Duration(milliseconds: 1),
      activityRequestMaxQueries: 1,
      activityRequestDelay: (_) async {},
    );
    await expectLater(
      missingClient.exportDiagnostics('data', fileName: 'report.txt'),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(missing.actions, isEmpty);

    final pending = _DiagnosticsExportHost(completeAfterQueries: 99);
    var delays = 0;
    final boundedClient = testControlV1Client(
      exchange: pending.exchange,
      nowMs: () => _now,
      activityRequestNonce: () => '21044444444444444444444444444444',
      activityRequestPollInterval: const Duration(milliseconds: 1),
      activityRequestMaxQueries: 1,
      activityRequestDelay: (_) async => delays += 1,
    );
    await expectLater(
      boundedClient.exportDiagnostics('data', fileName: 'report.txt'),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.retryable,
          'retryable',
          isTrue,
        ),
      ),
    );
    expect(delays, 1);
    expect(
      pending.actions.where(
        (action) => action == pb.ExportDiagnosticsRequest_Action.query,
      ),
      hasLength(1),
    );
    expect(pending.uploadBuffersReleasedBeforePolling, isTrue);
    expect(pending.uploadRequestBuffers, everyElement(everyElement(0)));
  });
}

final class _DiagnosticsExportHost {
  _DiagnosticsExportHost({
    this.completeAfterQueries = 1,
    this.cancelOnFirstQuery = false,
    this.cancelOnBegin = false,
    this.failOnAppend = false,
    this.omitOperation = false,
    this.completedFileName,
  });

  final int completeAfterQueries;
  final bool cancelOnFirstQuery;
  final bool cancelOnBegin;
  final bool failOnAppend;
  final bool omitOperation;
  final String? completedFileName;
  final List<pb.ExportDiagnosticsRequest_Action> actions = [];
  final List<int> chunkSizes = [];
  final List<String> logicalIds = [];
  final List<Uint8List> uploadRequestBuffers = [];
  bool uploadBuffersReleasedBeforePolling = false;
  final Map<int, Uint8List> _chunks = {};
  pb.ActivityRequestRef? _ref;
  pb.DiagnosticsExportManifest? _manifest;
  var _sequence = 0;
  var _queries = 0;

  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
    final request = control.RequestEnvelope.fromBuffer(bytes);
    final export =
        request.whichRequest() == control.RequestEnvelope_Request.execute &&
                request.execute.whichOperation() ==
                    control.ExecuteRequest_Operation.exportDiagnostics
            ? request.execute.exportDiagnostics
            : null;
    final action = export?.whichAction();
    if (action == pb.ExportDiagnosticsRequest_Action.begin ||
        action == pb.ExportDiagnosticsRequest_Action.appendChunk) {
      uploadRequestBuffers.add(bytes);
    } else if (action == pb.ExportDiagnosticsRequest_Action.query) {
      uploadBuffersReleasedBeforePolling = uploadRequestBuffers.every(
        (buffer) => buffer.every((value) => value == 0),
      );
    }
    final response = switch (request.whichRequest()) {
      control.RequestEnvelope_Request.negotiate => _negotiate(request),
      control.RequestEnvelope_Request.execute => _execute(request),
      _ => throw StateError('unexpected control request'),
    };
    if (failOnAppend &&
        action == pb.ExportDiagnosticsRequest_Action.appendChunk) {
      throw StateError('simulated append transport failure');
    }
    return Uint8List.fromList(response.writeToBuffer());
  }

  control.ResponseEnvelope _negotiate(control.RequestEnvelope request) {
    final requested = request.negotiate.requestedOperations.where(
      (operation) =>
          !omitOperation ||
          operation != common.Operation.OPERATION_EXPORT_DIAGNOSTICS,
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
              owner: operation.value >= 100 && operation.value < 200
                  ? common.OperationOwner.OPERATION_OWNER_CORE
                  : common.OperationOwner.OPERATION_OWNER_PLATFORM_HOST,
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
    expect(request.execute.whichOperation(),
        control.ExecuteRequest_Operation.exportDiagnostics);
    final export = request.execute.exportDiagnostics;
    actions.add(export.whichAction());
    _sequence += 1;
    switch (export.whichAction()) {
      case pb.ExportDiagnosticsRequest_Action.begin:
        _ref = export.begin.ref.clone();
        _manifest = export.begin.manifest.clone();
        _accept(export.begin.firstChunk);
      case pb.ExportDiagnosticsRequest_Action.appendChunk:
        _requireSameRef(export.appendChunk.ref);
        _accept(export.appendChunk.chunk);
      case pb.ExportDiagnosticsRequest_Action.query:
        _requireSameRef(export.query.ref);
        _queries += 1;
      case pb.ExportDiagnosticsRequest_Action.notSet:
        throw StateError('OP210 request omitted its action');
    }
    final cancelled = cancelOnBegin &&
            export.whichAction() == pb.ExportDiagnosticsRequest_Action.begin ||
        cancelOnFirstQuery && _queries >= 1;
    final completed = !cancelled && _queries >= completeAfterQueries;
    final state = cancelled
        ? pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_CANCELLED
        : completed
            ? pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED
            : pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING;
    final updated = _now + _sequence;
    final manifest = _manifest!;
    final ref = _ref!;
    final bytesReceived = _chunks.values.fold<int>(
      0,
      (total, chunk) => total + chunk.length,
    );
    return _envelope(
      request,
      execute: control.ExecuteResponse(
        exportDiagnostics: pb.ExportDiagnosticsResponse(
          receipt: pb.ActivityRequestReceipt(
            ref: ref.clone(),
            state: state,
            replayed: false,
            updatedUnixMs: Int64(updated),
            terminalUnixMs:
                state == pb.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING
                    ? null
                    : Int64(updated),
          ),
          progress: pb.DiagnosticsExportProgress(
            manifest: manifest.clone(),
            chunksReceived: _chunks.length,
            bytesReceived: Int64(bytesReceived),
          ),
          completed: completed
              ? pb.DiagnosticsExportCompleted(
                  fileName: completedFileName ?? manifest.fileName,
                  destinationUri:
                      'content://documents/${completedFileName ?? manifest.fileName}',
                  bytesWritten: manifest.contentSizeBytes,
                  contentSha256: manifest.contentSha256,
                )
              : null,
          cancelled: cancelled
              ? pb.ActivityRequestCancelled(reason: 'user_cancelled')
              : null,
        ),
      ),
    );
  }

  void _accept(pb.DiagnosticsExportChunk chunk) {
    chunkSizes.add(chunk.data.length);
    logicalIds.add(_ref!.logicalId);
    _chunks[chunk.index] = Uint8List.fromList(chunk.data);
  }

  void _requireSameRef(pb.ActivityRequestRef ref) {
    expect(ref.writeToBuffer(), _ref!.writeToBuffer());
    logicalIds.add(ref.logicalId);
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

const Set<common.Operation> _mutationOperations = {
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
  common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
  common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
  common.Operation.OPERATION_START_TUNNEL,
  common.Operation.OPERATION_STOP_TUNNEL,
  common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
};
