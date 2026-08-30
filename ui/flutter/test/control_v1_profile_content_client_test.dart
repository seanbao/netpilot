import 'dart:convert';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as control;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/daily_use_models.dart';

import 'support/control_v1_test_support.dart';

void main() {
  test(
      'daily mutations retain Core canonical scalar presence and empty subscription removal',
      () async {
    final host = _ProfileContentHost();
    final actual = <String>[];
    final client = testControlV1Client(
        nowMs: () => _now,
        exchange: (bytes, timeout) async {
          final request = control.RequestEnvelope.fromBuffer(bytes);
          if (!request.hasExecute()) return host.exchange(bytes, timeout);
          actual.add(request.mutationRef.payloadFingerprint);
          return Uint8List.fromList(control.ResponseEnvelope(
            protocolVersion: netPilotProtocolVersion,
            schemaFingerprint: netPilotSchemaFingerprint,
            requestId: request.requestId,
            completedUnixMs: Int64(_now + 1),
            error: common.StructuredError(
                code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
                message: 'fixture terminal rejection',
                retryable: false),
          ).writeToBuffer());
        });
    final lease = host.registerCompleted('{}',
        token: 'pc1:$_now:${_now + 600000}:${'a' * 32}');
    final operations = <Future<Object?> Function()>[
      () => client.dailyUse!.applyProfileUpdate(ProfileUpdateView(
          kind: ProfileUpdateKindView.backup,
          sourceName: '',
          configurationRevision: '',
          contentLease: lease)),
      () => client.dailyUse!
          .updateSubscription('profile-a', _oldContentSha256, ''),
      () => client.dailyUse!.updateAppVpnScope(
          'profile-a',
          AppVpnScopeView(
              mode: 'all',
              packages: const [],
              configurationRevision: _oldContentSha256)),
    ];
    for (final operation in operations) {
      await expectLater(
          operation(),
          throwsA(isA<NetPilotControlV1Exception>().having(
              (e) => e.code,
              'terminal rejection',
              common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT)));
    }
    final expected = [
      {
        'command': {
          'content_descriptor': {
            'content_sha256': lease.descriptor.contentSha256,
            'content_size_bytes': 2
          },
          'kind': 'PROFILE_UPDATE_KIND_BACKUP'
        }
      },
      {
        'expected_configuration_revision': _oldContentSha256,
        'profile_id': 'profile-a',
        'url': ''
      },
      {
        'expected_configuration_revision': _oldContentSha256,
        'profile_id': 'profile-a',
        'scope': {'mode': 'APP_VPN_SCOPE_MODE_ALL'}
      },
    ]
        .map((value) =>
            'sha256:${sha256.convert(utf8.encode(jsonEncode(value)))}')
        .toList();
    expect(actual, expected);
  });

  test('OP125 uploads at most 48 KiB and resumes an accepted append by query',
      () async {
    final host = _ProfileContentHost(failAfterAcceptingFirstAppend: true);
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
    );
    final content = List<String>.filled(100000, 'x').join();

    final lease = await client.putProfileContent(content);

    expect(lease.descriptor.contentSizeBytes, 100000);
    expect(
      lease.descriptor.contentSha256,
      'sha256:${sha256.convert(utf8.encode(content))}',
    );
    expect(host.appendOffsets, const [0, 49152, 98304]);
    expect(host.appendSizes, const [49152, 49152, 1696]);
    expect(host.appendSizes.every((size) => size <= 48 * 1024), isTrue);
    expect(
      host.actions,
      const [
        reads.PutProfileContentRequest_Action.begin,
        reads.PutProfileContentRequest_Action.query,
        reads.PutProfileContentRequest_Action.append,
        reads.PutProfileContentRequest_Action.query,
        reads.PutProfileContentRequest_Action.append,
        reads.PutProfileContentRequest_Action.append,
        reads.PutProfileContentRequest_Action.finalize,
      ],
    );
    expect(host.leaseTokens.toSet(), {lease.opaqueToken});
    expect(host.completedContent(lease), content);

    await client.releaseProfileContent(lease);
    expect(
      host.actions.last,
      reads.PutProfileContentRequest_Action.release,
    );
  });

  test(
      'staged import/save carry exact lease while mutation hash excludes token',
      () async {
    final host = _ProfileContentHost();
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
    );
    const content = 'rules: []';
    final first = host.registerCompleted(content, token: 'lease-a');
    final second = host.registerCompleted(content, token: 'lease-b');

    final preview = await client.importStagedProfile(
      first,
      sourceName: 'picked.yaml',
    );
    await client.saveStagedProfile(
      first,
      sourceName: 'picked.yaml',
      profileId: 'profile-existing',
      expectedProfileContentSha256: _oldContentSha256,
    );
    await client.saveStagedProfile(
      second,
      sourceName: 'picked.yaml',
      profileId: 'profile-existing',
      expectedProfileContentSha256: _oldContentSha256,
    );

    expect(preview.sourceName, 'picked.yaml');
    expect(host.importLeaseTokens, const ['lease-a']);
    expect(host.saveLeaseTokens, const ['lease-a', 'lease-b']);
    expect(host.saveExpectedHashes, const [
      _oldContentSha256,
      _oldContentSha256,
    ]);
    expect(host.savePayloadFingerprints, hasLength(2));
    expect(
      host.savePayloadFingerprints[0],
      host.savePayloadFingerprints[1],
      reason: 'lease token and lifetime must not enter MutationRef identity',
    );

    await client.releaseProfileContent(first);
    await client.releaseProfileContent(second);
  });

  test('profile content lease tokens accept 256 bytes and reject 257 bytes',
      () async {
    final host = _ProfileContentHost();
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
    );
    final maximumToken = List<String>.filled(256, 'a').join();
    final maximumLease = host.registerCompleted(
      'rules: []',
      token: maximumToken,
    );

    expect(
      (await client.importStagedProfile(
        maximumLease,
        sourceName: 'maximum-token.yaml',
      ))
          .sourceName,
      'maximum-token.yaml',
    );

    final oversizedLease = host.registerCompleted(
      'rules: []',
      token: List<String>.filled(257, 'a').join(),
    );
    await expectLater(
      client.importStagedProfile(
        oversizedLease,
        sourceName: 'oversized-token.yaml',
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(host.importLeaseTokens, [maximumToken]);
  });

  test('raw import/save ignore release failure after business success',
      () async {
    final host = _ProfileContentHost(failRelease: true);
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
    );

    final imported = await client.importProfile(
      'rules: []',
      sourceName: 'import.yaml',
    );
    final saved = await client.saveProfile(
      'rules: []',
      sourceName: 'save.yaml',
      profileId: 'profile-existing',
      expectedProfileContentSha256: _oldContentSha256,
    );

    expect(imported.sourceName, 'import.yaml');
    expect(saved.profileId, 'profile-existing');
    expect(host.releaseAttempts, 2);
  });

  test('raw import preserves its primary failure when release also fails',
      () async {
    final host = _ProfileContentHost(
      failImport: true,
      failRelease: true,
    );
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
    );

    await expectLater(
      client.importProfile('rules: []', sourceName: 'invalid.yaml'),
      throwsA(
        isA<NetPilotControlV1Exception>()
            .having(
              (error) => error.code,
              'code',
              common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            )
            .having(
              (error) => error.message,
              'message',
              'profile import failed',
            ),
      ),
    );
    expect(host.releaseAttempts, 1);
  });
}

final class _ProfileContentHost {
  _ProfileContentHost({
    this.failAfterAcceptingFirstAppend = false,
    this.failImport = false,
    this.failRelease = false,
  });

  final bool failAfterAcceptingFirstAppend;
  final bool failImport;
  final bool failRelease;
  final Map<String, _Stage> _stages = {};
  final List<reads.PutProfileContentRequest_Action> actions = [];
  final List<String> leaseTokens = [];
  final List<int> appendOffsets = [];
  final List<int> appendSizes = [];
  final List<String> importLeaseTokens = [];
  final List<String> saveLeaseTokens = [];
  final List<String> saveExpectedHashes = [];
  final List<String> savePayloadFingerprints = [];
  int releaseAttempts = 0;
  bool _failedAcceptedAppend = false;

  ProfileContentLeaseView registerCompleted(
    String content, {
    required String token,
  }) {
    final bytes = utf8.encode(content);
    final lease = ProfileContentLeaseView(
      opaqueToken: token,
      descriptor: ProfileContentDescriptorView(
        contentSizeBytes: bytes.length,
        contentSha256: 'sha256:${sha256.convert(bytes)}',
      ),
      createdUnixMs: _now,
      expiresUnixMs: _now + 10 * 60 * 1000,
    );
    _stages[token] = _Stage(lease)
      ..bytes.addAll(bytes)
      ..state = reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE;
    return lease;
  }

  String completedContent(ProfileContentLeaseView lease) {
    final stage = _stages[lease.opaqueToken]!;
    expect(
      stage.state,
      reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE,
    );
    return utf8.decode(stage.bytes);
  }

  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
    final request = control.RequestEnvelope.fromBuffer(bytes);
    final response = switch (request.whichRequest()) {
      control.RequestEnvelope_Request.negotiate => _negotiate(request),
      control.RequestEnvelope_Request.execute => _execute(request),
      _ => throw StateError('unexpected request'),
    };
    final acceptedAppend = request.hasExecute() &&
        request.execute.whichOperation() ==
            control.ExecuteRequest_Operation.putProfileContent &&
        request.execute.putProfileContent.whichAction() ==
            reads.PutProfileContentRequest_Action.append;
    if (failAfterAcceptingFirstAppend &&
        acceptedAppend &&
        !_failedAcceptedAppend) {
      _failedAcceptedAppend = true;
      throw StateError('response lost after append was accepted');
    }
    return Uint8List.fromList(response.writeToBuffer());
  }

  control.ResponseEnvelope _negotiate(control.RequestEnvelope request) {
    return _envelope(
      request,
      negotiate: common.NegotiateResponse(
        selectedProtocolVersion: netPilotProtocolVersion,
        schemaFingerprint: netPilotSchemaFingerprint,
        platform: common.Platform.PLATFORM_ANDROID,
        platformVersion: 'android-test',
        coreVersion: 'core-test',
        diagnosticSchemaVersion: 11,
        features: const ['binary_exchange'],
        limits: common.TransportLimits(
          maxRequestBytes: 64 * 1024,
          maxResponseBytes: 2 * 1024 * 1024,
          maxInFlightRequests: 2,
          defaultDeadlineMs: 5000,
        ),
        operations: [
          for (final operation in request.negotiate.requestedOperations)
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
    if (request.execute.whichOperation() ==
            control.ExecuteRequest_Operation.putProfileContent &&
        request.execute.putProfileContent.whichAction() ==
            reads.PutProfileContentRequest_Action.release &&
        failRelease) {
      releaseAttempts += 1;
      return _envelope(
        request,
        error: common.StructuredError(
          code: common.ErrorCode.ERROR_CODE_UNAVAILABLE,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          message: 'profile lease release failed',
          retryable: false,
        ),
      );
    }
    if (request.execute.whichOperation() ==
            control.ExecuteRequest_Operation.importProfile &&
        failImport) {
      return _envelope(
        request,
        error: common.StructuredError(
          code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
          message: 'profile import failed',
          retryable: false,
        ),
      );
    }
    final result = switch (request.execute.whichOperation()) {
      control.ExecuteRequest_Operation.putProfileContent =>
        control.ExecuteResponse(
          putProfileContent: _put(request.execute.putProfileContent),
        ),
      control.ExecuteRequest_Operation.importProfile =>
        control.ExecuteResponse(importProfile: _import(request)),
      control.ExecuteRequest_Operation.saveProfile =>
        control.ExecuteResponse(saveProfile: _save(request)),
      _ => throw StateError('unexpected execute operation'),
    };
    return _envelope(request, execute: result);
  }

  reads.PutProfileContentResponse _put(
    reads.PutProfileContentRequest request,
  ) {
    actions.add(request.whichAction());
    final lease = _leaseForAction(request);
    leaseTokens.add(lease.opaqueToken);
    var replayed = false;
    switch (request.whichAction()) {
      case reads.PutProfileContentRequest_Action.begin:
        _stages.putIfAbsent(lease.opaqueToken, () => _Stage(lease));
      case reads.PutProfileContentRequest_Action.query:
        replayed = true;
      case reads.PutProfileContentRequest_Action.append:
        final stage = _requireStage(lease);
        final append = request.append;
        final offset = append.offsetBytes.toInt();
        appendOffsets.add(offset);
        appendSizes.add(append.chunk.length);
        expect(append.chunk.length, inInclusiveRange(1, 48 * 1024));
        expect(
          append.chunkSha256,
          'sha256:${sha256.convert(append.chunk)}',
        );
        expect(offset, stage.bytes.length);
        stage.bytes.addAll(append.chunk);
      case reads.PutProfileContentRequest_Action.finalize:
        final stage = _requireStage(lease);
        expect(stage.bytes.length, lease.descriptor.contentSizeBytes);
        expect(
          'sha256:${sha256.convert(stage.bytes)}',
          lease.descriptor.contentSha256,
        );
        stage.state =
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE;
      case reads.PutProfileContentRequest_Action.release:
        final stage = _stages.putIfAbsent(
          lease.opaqueToken,
          () => _Stage(lease),
        );
        stage.state =
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED;
      case reads.PutProfileContentRequest_Action.notSet:
        throw StateError('OP125 action missing');
    }
    final stage = _requireStage(lease);
    return reads.PutProfileContentResponse(
      lease: _leaseProto(lease),
      state: stage.state,
      bytesReceived: Int64(stage.bytes.length),
      replayed: replayed,
    );
  }

  reads.ImportProfileResponse _import(control.RequestEnvelope request) {
    final lease = _envelopeLease(request);
    final value = request.execute.importProfile;
    _requireDescriptor(value.contentDescriptor, lease.descriptor);
    _requireComplete(lease);
    importLeaseTokens.add(lease.opaqueToken);
    return reads.ImportProfileResponse(
      profile: _profile(
        id: 'preview',
        sourceName: value.sourceName,
        descriptor: lease.descriptor,
      ),
    );
  }

  reads.SaveProfileResponse _save(control.RequestEnvelope request) {
    final lease = _envelopeLease(request);
    final value = request.execute.saveProfile;
    _requireDescriptor(value.contentDescriptor, lease.descriptor);
    _requireComplete(lease);
    expect(value.hasProfileId(), isTrue);
    expect(value.hasExpectedProfileContentSha256(), isTrue);
    saveLeaseTokens.add(lease.opaqueToken);
    saveExpectedHashes.add(value.expectedProfileContentSha256);
    savePayloadFingerprints.add(request.mutationRef.payloadFingerprint);
    return reads.SaveProfileResponse(
      profileId: value.profileId,
      mutation: common.MutationReceipt(
        ref: request.mutationRef.clone(),
        state: common.MutationState.MUTATION_STATE_COMMITTED,
        stateVersion: common.StateVersion(
          lineage: _lineage,
          generation: Int64.ONE,
        ),
        terminalUnixMs: Int64(_now + 1),
      ),
    );
  }

  ProfileContentLeaseView _leaseForAction(
    reads.PutProfileContentRequest request,
  ) {
    final proto = switch (request.whichAction()) {
      reads.PutProfileContentRequest_Action.begin => request.begin.lease,
      reads.PutProfileContentRequest_Action.append => request.append.lease,
      reads.PutProfileContentRequest_Action.query => request.query.lease,
      reads.PutProfileContentRequest_Action.finalize => request.finalize.lease,
      reads.PutProfileContentRequest_Action.release => request.release.lease,
      reads.PutProfileContentRequest_Action.notSet =>
        throw StateError('OP125 action missing'),
    };
    return _leaseView(proto);
  }

  ProfileContentLeaseView _envelopeLease(control.RequestEnvelope request) {
    expect(request.hasProfileContentLease(), isTrue);
    return _leaseView(request.profileContentLease);
  }

  _Stage _requireStage(ProfileContentLeaseView lease) {
    final stage = _stages[lease.opaqueToken];
    if (stage == null) {
      throw StateError('stage not found');
    }
    _requireDescriptor(stage.lease.descriptor, lease.descriptor);
    expect(stage.lease.createdUnixMs, lease.createdUnixMs);
    expect(stage.lease.expiresUnixMs, lease.expiresUnixMs);
    return stage;
  }

  void _requireComplete(ProfileContentLeaseView lease) {
    expect(
      _requireStage(lease).state,
      reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE,
    );
  }

  void _requireDescriptor(
    dynamic actual,
    ProfileContentDescriptorView expected,
  ) {
    final size = actual is reads.ProfileContentDescriptor
        ? actual.contentSizeBytes.toInt()
        : (actual as ProfileContentDescriptorView).contentSizeBytes;
    final hash = actual is reads.ProfileContentDescriptor
        ? actual.contentSha256
        : (actual as ProfileContentDescriptorView).contentSha256;
    expect(size, expected.contentSizeBytes);
    expect(hash, expected.contentSha256);
  }

  control.ResponseEnvelope _envelope(
    control.RequestEnvelope request, {
    common.NegotiateResponse? negotiate,
    control.ExecuteResponse? execute,
    common.StructuredError? error,
  }) {
    return control.ResponseEnvelope(
      protocolVersion: netPilotProtocolVersion,
      schemaFingerprint: netPilotSchemaFingerprint,
      requestId: request.requestId,
      completedUnixMs: Int64(_now + 1),
      negotiate: negotiate,
      execute: execute,
      error: error,
    );
  }
}

final class _Stage {
  _Stage(this.lease);

  final ProfileContentLeaseView lease;
  final List<int> bytes = [];
  reads.PutProfileContentState state =
      reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING;
}

reads.Profile _profile({
  required String id,
  required String sourceName,
  required ProfileContentDescriptorView descriptor,
}) {
  return reads.Profile(
    id: id,
    sourceName: sourceName,
    configHash: 'config-hash',
    engine: 'mihomo',
    contentSizeBytes: Int64(descriptor.contentSizeBytes),
    contentSha256: descriptor.contentSha256,
  );
}

reads.ProfileContentLease _leaseProto(ProfileContentLeaseView lease) {
  return reads.ProfileContentLease(
    opaqueToken: lease.opaqueToken,
    descriptor: reads.ProfileContentDescriptor(
      contentSizeBytes: Int64(lease.descriptor.contentSizeBytes),
      contentSha256: lease.descriptor.contentSha256,
    ),
    createdUnixMs: Int64(lease.createdUnixMs),
    expiresUnixMs: Int64(lease.expiresUnixMs),
  );
}

ProfileContentLeaseView _leaseView(reads.ProfileContentLease lease) {
  return ProfileContentLeaseView(
    opaqueToken: lease.opaqueToken,
    descriptor: ProfileContentDescriptorView(
      contentSizeBytes: lease.descriptor.contentSizeBytes.toInt(),
      contentSha256: lease.descriptor.contentSha256,
    ),
    createdUnixMs: lease.createdUnixMs.toInt(),
    expiresUnixMs: lease.expiresUnixMs.toInt(),
  );
}

const _now = 1735689600000;
const _lineage = 's1:11111111111111111111111111111111';
const _oldContentSha256 =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _mutationOperations = <common.Operation>{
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
