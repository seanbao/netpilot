import 'dart:io';
import 'dart:convert';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_target_evidence.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;

pb.ExecuteResponse fixture(String path) => (pb.ResponseEnvelope()
      ..mergeFromProto3Json(jsonDecode(
          File('../../contracts/netpilot/v1/testdata/$path.response.json')
              .readAsStringSync())))
    .execute;
pb.RequestEnvelope requestFixture(String path) => pb.RequestEnvelope()
  ..mergeFromProto3Json(jsonDecode(
      File('../../contracts/netpilot/v1/testdata/$path.request.json')
          .readAsStringSync()));

class Transport {
  late pb.ExecuteResponse Function(pb.ExecuteRequest) respond;
  final requests = <pb.ExecuteRequest>[];
  final handles = <NetPilotMutationHandle?>[];
  final mutations = <bool>[];
  Future<pb.ExecuteResponse> execute(common.Operation op,
      pb.ExecuteRequest request, pb.ExecuteResponse_Result result,
      {bool mutation = false,
      Duration? timeout,
      NetPilotMutationHandle? resumeHandle,
      ProfileContentLeaseView? profileContentLease,
      void Function(pb.ExecuteResponse)? validateMutationResult}) async {
    requests.add(request.clone());
    handles.add(resumeHandle);
    mutations.add(mutation);
    final response = respond(request);
    expect(response.whichResult(), result);
    validateMutationResult?.call(response);
    return response;
  }

  ControlV1TargetEvidenceClient get client =>
      ControlV1TargetEvidenceClient(execute);
}

const target = TargetIdentityView(
    kind: 'domain',
    value: 'example.test',
    port: 443,
    protocol: 'tcp',
    family: 'any');
TargetClearCommandView command() {
  final c = requestFixture('clear_runtime_target_evidence/minimal')
      .execute
      .clearRuntimeTargetEvidence;
  return TargetClearCommandView(
      profileId: c.profileId,
      configurationRevision: c.expectedConfigurationRevision,
      scopeIdentitySha256: c.expectedScopeIdentitySha256,
      scopeEpoch: c.expectedScopeEpoch.toInt(),
      target: target,
      targetEpoch: c.expectedTargetEpoch.toInt());
}

void main() {
  // Historical producer body, decoded with the current compatible message.
  // Mutations below are codec controls, not a new Native/device exchange.
  pb.ExecuteResponse ordinaryFixture() => pb.ResponseEnvelope.fromBuffer(File(
              'android/app/src/test/resources/scoped_transfer_page_final_current/ordinary-dial.response.pb')
          .readAsBytesSync())
      .execute;
  Future<TargetEvidencePageView> readOrdinary(
      Transport transport, pb.ExecuteResponse response) {
    transport.respond = (_) => response;
    final page = response.readRuntimeTargetEvidence;
    final t = page.selectedTarget;
    return transport.client.targetDetails(
        page.profileId,
        TargetIdentityView(
            kind: t.kind,
            value: t.value,
            port: t.port,
            protocol: t.protocol,
            family: t.family));
  }

  test(
      'historical metadata preserves absent facts and original configuration independently of today',
      () async {
    final original = ordinaryFixture();
    final transport = Transport();
    final old = await readOrdinary(transport, original);
    final oldEvent = old.items.first.ordinaryEvent!;
    expect(oldEvent.ruleType, isEmpty);
    expect(oldEvent.ordinaryObservation!.configurationSourceKind, isEmpty);
    final response = original.deepCopy();
    final page = response.readRuntimeTargetEvidence;
    page.configurationRevision = 'sha256:${'c' * 64}';
    for (final item in page.items) {
      final e = item.detail.rawEvent;
      e.ruleType = 'RuleSet';
      e.ruleProviderName = 'office-domains';
      e.ruleProviderRevision = 'sha256:${'d' * 64}';
      e.ordinaryObservation.configurationSourceKind = 'file';
      e.ordinaryObservation.configurationSourceName = '出差 2026.yaml';
    }
    final current = await readOrdinary(transport, response);
    final event = current.items.first.ordinaryEvent!;
    expect(event.ruleType, 'RuleSet');
    expect(event.ruleProviderName, 'office-domains');
    expect(event.ruleProviderRevision, 'sha256:${'d' * 64}');
    expect(event.ordinaryObservation!.configurationSourceName, '出差 2026.yaml');
    expect(event.ordinaryObservation!.configurationRevision,
        oldEvent.ordinaryObservation!.configurationRevision);
    expect(event.ordinaryObservation!.configurationRevision,
        isNot(current.configurationRevision));
    for (final label in ['Office-2026.yaml', '\u3400\u4dbf\u4e00\u9fff.yaml']) {
      for (final item in page.items) {
        item.detail.rawEvent.ordinaryObservation.configurationSourceName =
            label;
      }
      expect(
          (await readOrdinary(transport, response))
              .items
              .first
              .ordinaryEvent!
              .ordinaryObservation!
              .configurationSourceName,
          label);
    }
    // FEFF is not Go White_Space. Combining marks are allowed in a provider
    // label, while the separately constrained file display label excludes them.
    for (final item in page.items) {
      item.detail.rawEvent.ruleProviderName = '\uFEFFe\u0301';
    }
    expect(
        (await readOrdinary(transport, response))
            .items
            .first
            .ordinaryEvent!
            .ruleProviderName,
        '\uFEFFe\u0301');
    for (final item in page.items) {
      final m = item.detail.rawEvent.ordinaryObservation;
      m.configurationSourceKind = 'subscription';
      m.configurationSourceName = '';
      m.subscriptionUrlSha256 = 'sha256:${'e' * 64}';
    }
    final subscription = await readOrdinary(transport, response);
    expect(
        subscription.items.first.ordinaryEvent!.ordinaryObservation!
            .subscriptionUrlSha256,
        'sha256:${'e' * 64}');
    expect(transport.mutations.every((mutation) => !mutation), true);
  });
  for (final bad in [
    'inventedType',
    'providerWithoutType',
    'providerPath',
    'providerUrl',
    'providerUtf8',
    'revisionWithoutProvider',
    'revisionInvalid',
    'filePath',
    'fileToken',
    'fileUtf8',
    'fileAccent',
    'fileCombining',
    'fileNewUnicodeLetter',
    'fileNewUnicodeDigit',
    'fileBom',
    'providerEdgeSpace',
    'providerControl',
    'orphanName',
    'unknownName',
    'fileUrlHash',
    'subscriptionNoHash',
    'subscriptionName',
    'subscriptionUrl'
  ]) {
    test('historical metadata rejects $bad before presentation', () async {
      final response = ordinaryFixture();
      final e = response.readRuntimeTargetEvidence.items.first.detail.rawEvent;
      final m = e.ordinaryObservation;
      switch (bad) {
        case 'inventedType':
          e.ruleType = 'DOMAIN';
        case 'providerWithoutType':
          e.ruleProviderName = 'office';
        case 'providerPath':
          e.ruleType = 'RuleSet';
          e.ruleProviderName = '/private/rules';
        case 'providerUrl':
          e.ruleType = 'RuleSet';
          e.ruleProviderName = 'https://example.test/rules?token=x';
        case 'providerUtf8':
          e.ruleType = 'RuleSet';
          e.ruleProviderName = '界' * 86;
        case 'revisionWithoutProvider':
          e.ruleType = 'RuleSet';
          e.ruleProviderRevision = 'sha256:${'d' * 64}';
        case 'revisionInvalid':
          e.ruleType = 'RuleSet';
          e.ruleProviderName = 'office';
          e.ruleProviderRevision = 'current';
        case 'filePath':
          m.configurationSourceKind = 'file';
          m.configurationSourceName = '/private/config.yaml';
        case 'fileToken':
          m.configurationSourceKind = 'file';
          m.configurationSourceName = 'access_token.yaml';
        case 'fileUtf8':
          m.configurationSourceKind = 'file';
          m.configurationSourceName = '界' * 43;
        case 'fileAccent':
          m.configurationSourceKind = 'file';
          m.configurationSourceName = 'é.yaml';
        case 'fileCombining':
          m.configurationSourceKind = 'file';
          m.configurationSourceName = 'e\u0301.yaml';
        case 'fileNewUnicodeLetter':
          m.configurationSourceKind = 'file';
          m.configurationSourceName = '\u{11f02}.yaml';
        case 'fileNewUnicodeDigit':
          m.configurationSourceKind = 'file';
          m.configurationSourceName = '\u{11f50}.yaml';
        case 'fileBom':
          m.configurationSourceKind = 'file';
          m.configurationSourceName = '\uFEFFoffice.yaml';
        case 'providerEdgeSpace':
          e.ruleType = 'RuleSet';
          e.ruleProviderName = '\u00A0office';
        case 'providerControl':
          e.ruleType = 'RuleSet';
          e.ruleProviderName = '\u0085office';
        case 'orphanName':
          m.configurationSourceName = 'inferred.yaml';
        case 'unknownName':
          m.configurationSourceKind = 'unknown';
          m.configurationSourceName = 'inferred.yaml';
        case 'fileUrlHash':
          m.configurationSourceKind = 'file';
          m.subscriptionUrlSha256 = 'sha256:${'d' * 64}';
        case 'subscriptionNoHash':
          m.configurationSourceKind = 'subscription';
        case 'subscriptionName':
          m.configurationSourceKind = 'subscription';
          m.subscriptionUrlSha256 = 'sha256:${'d' * 64}';
          m.configurationSourceName = 'inferred';
        case 'subscriptionUrl':
          m.configurationSourceKind = 'subscription';
          m.subscriptionUrlSha256 = 'https://example.test/config?token=x';
      }
      await expectLater(readOrdinary(Transport(), response),
          throwsA(isA<NetPilotControlV1Exception>()));
    });
  }
  test(
      'exact empty TCP retains explicit false control independently of learning',
      () async {
    final response = fixture('read_runtime_target_evidence/detail');
    final page = response.readRuntimeTargetEvidence;
    page.items.clear();
    page.offset = 0;
    page.totalRetainedItems = 0;
    page.complete = true;
    page.nextPageToken = '';
    page.targetFound = false;
    page.transferControl =
        pb.RuntimeTargetTransferControl(revision: Int64.ZERO, paused: false);
    final transport = Transport()..respond = (_) => response;
    final result = await transport.client.targetDetails('profile-home', target);
    expect(result.items, isEmpty);
    expect(result.targetFound, false);
    expect(result.transferControl!.revision, Int64.ZERO);
    expect(result.transferControl!.paused, false);
    page.clearTransferControl();
    expect(
        (await transport.client.targetDetails('profile-home', target))
            .transferControl,
        isNull);
    page.transferControl =
        pb.RuntimeTargetTransferControl(revision: Int64.ZERO);
    await expectLater(transport.client.targetDetails('profile-home', target),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  test(
      'list cannot smuggle target control; continuation cannot change frozen control',
      () async {
    final list = fixture('read_runtime_target_evidence/list');
    list.readRuntimeTargetEvidence.transferControl =
        pb.RuntimeTargetTransferControl(revision: Int64.ZERO, paused: false);
    final transport = Transport()..respond = (_) => list;
    await expectLater(transport.client.listTargets('profile-home'),
        throwsA(isA<NetPilotControlV1Exception>()));
    final first = fixture('read_runtime_target_evidence/detail');
    first.readRuntimeTargetEvidence.transferControl =
        pb.RuntimeTargetTransferControl(revision: Int64.ZERO, paused: false);
    transport.respond = (_) => first;
    final captured = await transport.client
        .targetDetails('profile-home', target, pageSize: 1);
    final next = fixture('read_runtime_target_evidence/continuation');
    next.readRuntimeTargetEvidence.transferControl =
        pb.RuntimeTargetTransferControl(revision: Int64.ONE, paused: false);
    transport.respond = (_) => next;
    await expectLater(transport.client.nextPage(captured),
        throwsA(isA<NetPilotControlV1Exception>()));
    next.readRuntimeTargetEvidence.transferControl.revision = Int64.ZERO;
    expect((await transport.client.nextPage(captured)).transferControl,
        captured.transferControl);
  });
  test(
      'list carries a qualified recent observation; details preserve layer and raw identity',
      () async {
    final transport = Transport()
      ..respond = (_) => fixture('read_runtime_target_evidence/list');
    final list = await transport.client.listTargets('profile-home');
    expect(list.scopeStatus, 'retained');
    expect(list.currentNetworkVerified, isFalse);
    expect(list.items.single.detail, isNull);
    expect(list.items.single.target.retainedEventCount, 1);
    expect(list.items.single.target.recentResult!.outcome, 'unknown');
    expect(list.items.single.target.recentResult!.level, 'dial');
    expect(list.items.single.target.recentResult!.sameTimeCount, 1);
    transport.respond = (_) => fixture('read_runtime_target_evidence/detail');
    final detail = await transport.client
        .targetDetails('profile-home', target, pageSize: 1);
    expect(detail.items.single.detail!.level, 'dial');
    expect(detail.items.single.detail!.summary.successCount, 0);
    expect(detail.items.single.detail!.observation!.producerTargetEpoch, 0);
    expect(detail.items.single.detail!.rawEvent!.attemptId,
        detail.items.single.detail!.observation!.attemptId);
    expect(
        detail.items.single.detail!.rawEvent!.startedUnixNs,
        fixture('read_runtime_target_evidence/detail')
            .readRuntimeTargetEvidence
            .items
            .single
            .detail
            .rawEvent
            .startedUnixNs
            .toString());
    expect(transport.mutations, everyElement(isFalse));
  });
  for (final rule in [
    (space: 'main', index: 0, known: true, resolution: 'concrete_rule'),
    (
      space: 'sub:download-scope',
      index: 17,
      known: true,
      resolution: 'concrete_rule'
    ),
    (space: '', index: 0, known: false, resolution: 'unmatched'),
    (space: '', index: 91, known: false, resolution: ''),
    (space: 'main', index: 0, known: true, resolution: 'profile_fallback'),
    (space: '', index: 0, known: false, resolution: 'engine_mode'),
    (space: '', index: 0, known: false, resolution: 'special_proxy'),
    (
      space: 'future:table',
      index: 4,
      known: true,
      resolution: 'future_resolution'
    ),
  ]) {
    test(
        'raw rule projection keeps ${rule.space}/${rule.index}/${rule.known}/${rule.resolution}',
        () async {
      final response = fixture('read_runtime_target_evidence/detail');
      final raw =
          response.readRuntimeTargetEvidence.items.single.detail.rawEvent
            ..ruleSpace = rule.space
            ..ruleIndex = rule.index
            ..ruleIndexKnown = rule.known
            ..resolutionKind = rule.resolution;
      final fingerprint = raw.ruleFingerprint;
      final transport = Transport()..respond = (_) => response;
      final page = await transport.client.targetDetails('profile-home', target);
      final projected = page.items.single.detail!.rawEvent!;
      expect(projected.ruleSpace, rule.space);
      expect(projected.ruleIndexKnown, rule.known);
      expect(projected.ruleIndex, rule.known ? rule.index : null);
      expect(projected.resolutionKind, rule.resolution);
      expect(projected.ruleFingerprint, fingerprint);
      expect(transport.mutations, [false]);
      expect(transport.requests, hasLength(1));
    });
  }
  for (final invalid in [
    'expired',
    'future',
    'zero_count',
    'excess_count',
    'passive_tls',
    'probe_application',
    'failure_without_code',
    'success_with_code',
    'unknown_path',
    'direct_name',
    'missing_generation',
    'missing_verification'
  ]) {
    test('rejects recent result $invalid before presentation', () async {
      final response = fixture('read_runtime_target_evidence/list');
      final page = response.readRuntimeTargetEvidence;
      final v = page.items.single.target.recentResult;
      switch (invalid) {
        case 'expired':
          v.validUntilUnixMs = page.snapshotUnixMs;
        case 'future':
          v.observedAtUnixMs = page.snapshotUnixMs + Int64.ONE;
        case 'zero_count':
          v.sameTimeCount = 0;
        case 'excess_count':
          v.sameTimeCount = 2;
        case 'passive_tls':
          v.level = 'tls';
          v.verificationId = 'tls:1';
        case 'probe_application':
          v.level = 'application';
          v.source = 'active_probe';
          v.verificationId = 'task:1';
        case 'failure_without_code':
          v.outcome = 'failure';
        case 'success_with_code':
          v.outcome = 'success';
          v.failureCode = 'connection_refused';
        case 'unknown_path':
          v.path.type = 'proxy';
        case 'direct_name':
          v.path.name = 'AUTO';
        case 'missing_generation':
          v.path.graphGeneration = Int64.ZERO;
        case 'missing_verification':
          v.level = 'http';
          v.source = 'active_probe';
      }
      final transport = Transport()..respond = (_) => response;
      await expectLater(transport.client.listTargets('profile-home'),
          throwsA(isA<NetPilotControlV1Exception>()));
      expect(transport.mutations, [false]);
    });
  }
  test('recent result preserves unsigned path generation and supports absence',
      () async {
    final response = fixture('read_runtime_target_evidence/list');
    response.readRuntimeTargetEvidence.items.single.target.recentResult.path
        .graphGeneration = Int64.parseHex('ffffffffffffffff');
    final transport = Transport()..respond = (_) => response;
    final page = await transport.client.listTargets('profile-home');
    expect(page.items.single.target.recentResult!.pathGraphGeneration,
        '18446744073709551615');
    response.readRuntimeTargetEvidence.items.single.target.clearRecentResult();
    expect(
        (await transport.client.listTargets('profile-home'))
            .items
            .single
            .target
            .recentResult,
        isNull);
  });
  test('ordinary address filter is echoed and binds summary rows', () async {
    const address = (kind: 'domain', value: 'example.test', port: 443);
    final result = fixture('read_runtime_target_evidence/list');
    final page = result.readRuntimeTargetEvidence;
    final transport = Transport()
      ..respond = (request) {
        final first = request.readRuntimeTargetEvidence.firstPage;
        expect(first.hasTarget(), isFalse);
        expect(first.address, controlV1TargetAddress(address));
        return result;
      };
    await expectLater(transport.client.listAddress('profile-home', address),
        throwsA(isA<NetPilotControlV1Exception>()));
    page.selectedAddress = controlV1TargetAddress(address);
    expect(
        (await transport.client.listAddress('profile-home', address))
            .selectedAddress,
        address);
    page.items.single.target.target.port = 8443;
    await expectLater(transport.client.listAddress('profile-home', address),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  test('continuation preserves frozen source and offsets', () async {
    final transport = Transport()
      ..respond = (_) => fixture('read_runtime_target_evidence/detail');
    final first = await transport.client
        .targetDetails('profile-home', target, pageSize: 1);
    transport.respond = (request) {
      expect(request.readRuntimeTargetEvidence.pageToken, first.nextPageToken);
      return fixture('read_runtime_target_evidence/continuation');
    };
    final next = await transport.client.nextPage(first);
    expect(next.offset, 1);
    expect(next.complete, isTrue);
    expect(next.snapshotId, first.snapshotId);
    await expectLater(transport.client.nextPage(next),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  for (final changed in [
    'state',
    'scope',
    'offset',
    'snapshot',
    'configuration'
  ]) {
    test('continuation rejects changed $changed without merging', () async {
      final transport = Transport()
        ..respond = (_) => fixture('read_runtime_target_evidence/detail');
      final first = await transport.client
          .targetDetails('profile-home', target, pageSize: 1);
      final response = fixture('read_runtime_target_evidence/continuation');
      final page = response.readRuntimeTargetEvidence;
      switch (changed) {
        case 'state':
          page.sourceStateVersion.generation += Int64.ONE;
        case 'scope':
          page.scope.epoch += Int64.ONE;
        case 'offset':
          page.offset = 0;
        case 'snapshot':
          page.snapshotId = 'rts1_other';
        case 'configuration':
          page.configurationRevision = 'sha256:${'f' * 64}';
      }
      transport.respond = (_) => response;
      await expectLater(transport.client.nextPage(first),
          throwsA(isA<NetPilotControlV1Exception>()));
    });
  }
  test('clear uses user mutation and exact recoverable CAS command', () async {
    final transport = Transport()
      ..respond = (_) => fixture('clear_runtime_target_evidence/minimal');
    final handle = NetPilotMutationHandle(
        requestFixture('clear_runtime_target_evidence/minimal').mutationRef);
    final commit =
        await transport.client.clearTarget(command(), resumeHandle: handle);
    expect(transport.mutations, [true]);
    expect(transport.handles.single, same(handle));
    expect(
        transport.requests.single.clearRuntimeTargetEvidence,
        requestFixture('clear_runtime_target_evidence/minimal')
            .execute
            .clearRuntimeTargetEvidence);
    expect(commit.result.targetEpoch, 4);
    expect(commit.result.previousTargetEpoch, 3);
    expect(commit.result.appliesToNewConnections, isTrue);
  });
  test(
      'uncertain clear preserves the same handle and query recovers historical result',
      () async {
    final transport = Transport();
    final handle = NetPilotMutationHandle(
        requestFixture('clear_runtime_target_evidence/minimal').mutationRef);
    transport.respond = (_) => throw NetPilotMutationPendingException(
        handle: handle, message: 'lost response');
    await expectLater(
        transport.client.clearTarget(command(), resumeHandle: handle),
        throwsA(isA<NetPilotMutationPendingException>()
            .having((e) => e.handle, 'handle', same(handle))));
    transport.respond = (_) => fixture('query_mutation/target-clear');
    final query = await transport.client.queryClear(command(), handle);
    expect(query.status.state, common.MutationState.MUTATION_STATE_COMMITTED);
    expect(query.result!.targetEpoch, 4);
    expect(transport.mutations, [true, false]);
  });
  test('mismatched clear response or handle never releases recovery identity',
      () async {
    final transport = Transport();
    final response = fixture('clear_runtime_target_evidence/minimal');
    response.clearRuntimeTargetEvidence.result.targetEpoch = Int64(3);
    transport.respond = (_) => response;
    await expectLater(transport.client.clearTarget(command()),
        throwsA(isA<NetPilotControlV1Exception>()));
    final ref = requestFixture('clear_runtime_target_evidence/minimal')
        .mutationRef
      ..payloadFingerprint = 'sha256:${'f' * 64}';
    await expectLater(
        transport.client.queryClear(command(), NetPilotMutationHandle(ref)),
        throwsA(isA<NetPilotControlV1Exception>()));
    expect(transport.requests.length, 1);
  });
  test('only validated terminal rejection uses the dedicated rejection type',
      () async {
    final transport = Transport();
    final response = fixture('query_mutation/target-clear');
    final q = response.queryMutation;
    q.clearTargetClear();
    q.clearCommittedProfileId();
    q.receipt.state = common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    q.terminalError = common.StructuredError(
        code: common.ErrorCode.ERROR_CODE_CONFLICT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        message: 'target changed');
    transport.respond = (_) => response;
    final handle = NetPilotMutationHandle(
        requestFixture('clear_runtime_target_evidence/minimal').mutationRef);
    await expectLater(
        transport.client.queryClear(command(), handle),
        throwsA(isA<TargetClearRejectedException>().having(
            (e) => e.code, 'code', common.ErrorCode.ERROR_CODE_CONFLICT)));
    q.receipt.ref.logicalId = 'wrong';
    await expectLater(
        transport.client.queryClear(command(), handle),
        throwsA(isA<NetPilotControlV1Exception>().having(
            (e) => e is TargetClearRejectedException, 'terminal', isFalse)));
  });
  test('oversized pages and requested pages fail within the response budget',
      () async {
    final transport = Transport();
    final response = fixture('read_runtime_target_evidence/list');
    final row = response.readRuntimeTargetEvidence.items.single.clone();
    response.readRuntimeTargetEvidence.items
        .addAll(List.generate(8, (_) => row.clone()));
    response.readRuntimeTargetEvidence.totalRetainedItems = 9;
    transport.respond = (_) => response;
    await expectLater(transport.client.listTargets('profile-home'),
        throwsA(isA<NetPilotControlV1Exception>()));
    await expectLater(
        transport.client.targetDetails('profile-home', target, pageSize: 3),
        throwsA(isA<NetPilotControlV1Exception>()));
    expect(transport.requests.length, 1);
  });
}
