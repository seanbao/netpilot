import 'dart:convert';
import 'dart:typed_data';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'support/control_v1_test_support.dart';

String h([String c = 'a']) => 'sha256:${c * 64}';
const profile = 'p';
pb.ExecuteRequest confirm() => pb.ExecuteRequest(
    confirmEnhancementGrant: pb.ConfirmEnhancementGrantRequest(
        profileId: profile,
        reviewId: 'egrp1:${'b' * 32}',
        reviewSha256: h(),
        expectedCollectionRevision: h('b'),
        expectedSlotRevision: h('c')));
pb.ExecuteRequest revoke() => pb.ExecuteRequest(
    revokeEnhancementGrant: pb.RevokeEnhancementGrantRequest(
        profileId: profile,
        recordId: 'egr1:${'a' * 32}',
        expectedRecordRevision: Int64(-2),
        expectedRecordSha256: h(),
        expectedCollectionRevision: h('b'),
        expectedSlotRevision: h('c')));
NetPilotMutationHandle handle(common.Operation op, String fingerprint) =>
    NetPilotMutationHandle(common.MutationRef(
        logicalId: 'm1:1800000000000:1800000600000:${'a' * 32}',
        operation: op,
        payloadFingerprint: fingerprint,
        createdUnixMs: Int64(1800000000000),
        expiresUnixMs: Int64(1800000600000)));

pb.EnhancementGrantRecord storedRecord([String sourceProfile = profile]) =>
    pb.EnhancementGrantRecord(
        schemaVersion: 1,
        recordId: 'egr1:${'b' * 32}',
        revision: Int64(2),
        identitySha256: h(),
        source: pb.EnhancementGrantSource(
            profileId: sourceProfile,
            contentSha256: h(),
            configurationRevision: h()),
        scope: pb.EnhancementGrantScope(
            group: pb.EnhancementGrantGroupBinding(
                name: 'Proxy', semanticSha256: h(), memberSetSha256: h())),
        permissions: pb.EnhancementGrantPermissions(
            withinOriginalGroup: true,
            directToProxy: false,
            proxyToDirect: false,
            activeProbe: false,
            hedge: false),
        origin: 'explicit_review_confirm',
        reviewSha256: h(),
        createdAtUnixMs: Int64(1800000000000));

pb.EnhancementGrantSlot storedSlot(String state,
        [pb.EnhancementGrantRecord? record]) =>
    pb.EnhancementGrantSlot(
        profileId: profile,
        scopeSha256: h(),
        slotRevision: h(),
        revision: Int64(3),
        desiredState: state,
        reason: 'portable_provenance_requires_rebind_review',
        changedAtUnixMs: Int64(1800000000001),
        record: record ?? storedRecord());

ControlV1EnhancementGrantClient storedClient(pb.EnhancementGrantSlot slot) =>
    ControlV1EnhancementGrantClient((op, r, result,
        {bool mutation = false,
        Duration? timeout,
        NetPilotMutationHandle? resumeHandle,
        profileContentLease,
        validateMutationResult}) async {
      expect(op, common.Operation.OPERATION_READ_ENHANCEMENT_GRANTS);
      expect(mutation, false);
      expect(r.readEnhancementGrants.profileId, profile);
      return pb.ExecuteResponse(
          readEnhancementGrants: pb.ReadEnhancementGrantsResponse(
              profileId: profile,
              sourceStateVersion: common.StateVersion(
                  lineage: 's1:${'a' * 32}', generation: Int64(2)),
              configurationRevision: h(),
              collectionRevision: h(),
              slots: [slot]));
    }, prepareHandle: handle);

// Client-boundary fixtures only; these DTOs do not attest a loaded native source.
common.StateVersion choicesVersion(int generation) => common.StateVersion(
    lineage: 's1:${'a' * 32}', generation: Int64(generation));

pb.RuntimeTargetIdentity choicesTarget() => pb.RuntimeTargetIdentity(
    kind: 'domain',
    value: 'example.com',
    port: 443,
    protocol: 'tcp',
    family: 'any');

pb.EnhancementGrantRuleChoice choicesRule() => pb.EnhancementGrantRuleChoice(
    bindingOrdinal: 0,
    ruleSpace: 'main',
    ruleIndex: 0,
    ruleFingerprint: h('f'),
    kind: 'DOMAIN',
    value: 'example.com',
    descriptorKnown: true,
    originalAdapter: 'Proxy',
    adapterKind: 'Selector',
    adapterIsGroup: true,
    disposition: 'route',
    disabled: false);

pb.ReadEnhancementGrantChoicesRequest choicesRequest(
    pb.EnhancementGrantChoiceKind kind,
    {bool continuation = false}) {
  final target = kind ==
      pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET;
  return pb.ReadEnhancementGrantChoicesRequest(
      profileId: profile,
      expectedStateVersion: choicesVersion(2),
      expectedConfigurationRevision: h('b'),
      expectedArtifactSha256: h('c'),
      expectedOwnerEpoch: 'rm1:${'a' * 32}:1',
      kind: kind,
      offset: continuation ? 1 : 0,
      limit: 2,
      target: target ? choicesTarget() : null,
      expectedChoicesRevision: target && continuation ? h('d') : null);
}

pb.ReadEnhancementGrantChoicesResponse choicesPage(
    pb.ReadEnhancementGrantChoicesRequest request,
    {int generation = 2}) {
  final group = request.kind ==
      pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP;
  final rule = request.kind ==
      pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE;
  final target = request.kind ==
      pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET;
  return pb.ReadEnhancementGrantChoicesResponse(
      profileId: request.profileId,
      sourceStateVersion: choicesVersion(generation),
      configurationRevision: request.expectedConfigurationRevision,
      catalogIdentitySha256: h('e'),
      kind: request.kind,
      totalChoices: request.offset + 1,
      nextOffset: request.offset + 1,
      groups: group
          ? [
              pb.EnhancementGrantGroupChoice(
                  name: 'Proxy',
                  kind: 'Selector',
                  strategy: 'select',
                  selectionMode: 'manual',
                  rawSelected: 'first',
                  effectiveMemberCount: 2)
            ]
          : null,
      rules: rule ? [choicesRule()] : null,
      targetReviewSupported: target,
      targets: target
          ? [
              pb.EnhancementGrantTargetChoice(
                  observationRef: 'actual-match-one',
                  target: request.target.deepCopy(),
                  rule: choicesRule(),
                  issuedAtUnixMs: Int64(1800000000000),
                  validUntilUnixMs: Int64(1800000030000))
            ]
          : null,
      choicesRevision: target ? h('d') : null);
}

ControlV1EnhancementGrantClient choicesClient(
        pb.ReadEnhancementGrantChoicesResponse Function(
                pb.ReadEnhancementGrantChoicesRequest)
            reply,
        List<pb.ExecuteRequest> requests) =>
    ControlV1EnhancementGrantClient((op, request, result,
        {bool mutation = false,
        Duration? timeout,
        NetPilotMutationHandle? resumeHandle,
        profileContentLease,
        validateMutationResult}) async {
      expect(op, common.Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES);
      expect(result, pb.ExecuteResponse_Result.readEnhancementGrantChoices);
      expect(request.hasReadEnhancementGrantChoices(), true);
      expect(mutation, false);
      expect(resumeHandle, null);
      expect(profileContentLease, null);
      expect(validateMutationResult, null);
      requests.add(request.deepCopy());
      return pb.ExecuteResponse(
          readEnhancementGrantChoices:
              reply(request.readEnhancementGrantChoices));
    }, prepareHandle: handle);

void main() {
  for (final kind in [
    pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP,
    pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE,
  ]) {
    final label = kind.name.split('_').last;
    test(
        '$label choices retain a same-lineage advanced source for next request',
        () async {
      final requests = <pb.ExecuteRequest>[];
      final responses = <pb.ReadEnhancementGrantChoicesResponse>[];
      final responseBytes = <Uint8List>[];
      final client = choicesClient((request) {
        final response = choicesPage(request, generation: 3);
        responses.add(response);
        responseBytes.add(response.writeToBuffer());
        return response;
      }, requests);
      final request = choicesRequest(kind);
      final originalRequest = request.deepCopy();
      final first = await client.choices(request);
      expect(first.sourceStateVersion, choicesVersion(3));
      expect(first.isFrozen, true);
      expect(identical(first, responses.first), false);
      expect(
          responses.first.writeToBuffer(), orderedEquals(responseBytes.first));
      expect(request, originalRequest);
      // Mutating the transport fixture cannot rewrite the retained result.
      responses.first.sourceStateVersion.generation = Int64(99);
      expect(first.sourceStateVersion, choicesVersion(3));
      final nextRequest = request.deepCopy()
        ..expectedStateVersion = first.sourceStateVersion.deepCopy();
      final second = await client.choices(nextRequest);
      expect(second.sourceStateVersion, choicesVersion(3));
      expect(second.isFrozen, true);
      expect(requests.length, 2);
      expect(requests.first.readEnhancementGrantChoices, originalRequest);
      expect(requests.last.readEnhancementGrantChoices, nextRequest);
      expect(requests.first.readEnhancementGrantChoices.expectedStateVersion,
          choicesVersion(2));
      expect(requests.last.readEnhancementGrantChoices.expectedStateVersion,
          choicesVersion(3));
      expect(request, originalRequest);
    });
  }
  for (final kind in [
    pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP,
    pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE,
    pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET,
  ]) {
    final label = kind.name.split('_').last;
    test('$label choices accept an unchanged source version', () async {
      final requests = <pb.ExecuteRequest>[];
      final request = choicesRequest(kind);
      final original = request.deepCopy();
      final result =
          await choicesClient(choicesPage, requests).choices(request);
      expect(result.sourceStateVersion, choicesVersion(2));
      expect(result.isFrozen, true);
      expect(requests.single.readEnhancementGrantChoices, original);
      expect(request, original);
    });
    final badVersions =
        <String, void Function(pb.ReadEnhancementGrantChoicesResponse)>{
      'older': (v) => v.sourceStateVersion.generation = Int64(1),
      'foreign-lineage': (v) => v.sourceStateVersion =
          common.StateVersion(lineage: 's1:${'b' * 32}', generation: Int64(3)),
      'zero': (v) => v.sourceStateVersion.generation = Int64.ZERO,
      'negative': (v) => v.sourceStateVersion.generation = Int64(-1),
      'malformed-lineage': (v) => v.sourceStateVersion.lineage = 'invalid',
      'missing': (v) => v.clearSourceStateVersion(),
    };
    for (final entry in badVersions.entries) {
      test('$label choices reject ${entry.key} source version', () async {
        final requests = <pb.ExecuteRequest>[];
        final request = choicesRequest(kind);
        final original = request.deepCopy();
        final client = choicesClient((request) {
          final response = choicesPage(request);
          entry.value(response);
          return response;
        }, requests);
        await expectLater(client.choices(request), throwsA(isA<Exception>()));
        expect(requests.length, 1);
        expect(request, original);
      });
    }
    final badReferences =
        <String, void Function(pb.ReadEnhancementGrantChoicesResponse)>{
      'profile': (v) => v.profileId = 'other-profile',
      'configuration': (v) => v.configurationRevision = h('f'),
      'kind': (v) => v.kind = kind ==
              pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP
          ? pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE
          : pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP,
      'catalog-hash': (v) => v.catalogIdentitySha256 = 'invalid',
      'page-offset': (v) => v.nextOffset = 0,
      'page-total': (v) => v.totalChoices = 0,
    };
    for (final entry in badReferences.entries) {
      test('$label choices retain the ${entry.key} response guard', () async {
        final requests = <pb.ExecuteRequest>[];
        final request = choicesRequest(kind);
        final original = request.deepCopy();
        final client = choicesClient((request) {
          final response = choicesPage(request);
          entry.value(response);
          return response;
        }, requests);
        await expectLater(client.choices(request),
            throwsA(isA<NetPilotControlV1Exception>()));
        expect(requests.length, 1);
        expect(request, original);
      });
    }
  }
  test('TARGET choices advance source without replacing the list revision',
      () async {
    final request = choicesRequest(
        pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET,
        continuation: true);
    final original = request.deepCopy();
    final requests = <pb.ExecuteRequest>[];
    final result = await choicesClient(
            (request) => choicesPage(request, generation: 3), requests)
        .choices(request);
    expect(result.sourceStateVersion, choicesVersion(3));
    expect(result.choicesRevision, original.expectedChoicesRevision);
    expect(result.targets.single.target, original.target);
    expect(result.isFrozen, true);
    expect(requests.single.readEnhancementGrantChoices, original);
    expect(request, original);
  });
  final badTargetPages =
      <String, void Function(pb.ReadEnhancementGrantChoicesResponse)>{
    'changed-list-revision': (v) => v.choicesRevision = h('f'),
    'missing-list-revision': (v) => v.clearChoicesRevision(),
    'different-target': (v) => v.targets.single.target.value = 'other.example',
    'missing-target': (v) => v.targets.single.clearTarget(),
    'missing-rule': (v) => v.targets.single.clearRule(),
    'invalid-target-lifetime': (v) =>
        v.targets.single.validUntilUnixMs = v.targets.single.issuedAtUnixMs,
  };
  for (final entry in badTargetPages.entries) {
    test('TARGET choices retain the ${entry.key} guard', () async {
      final request = choicesRequest(
          pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET,
          continuation: true);
      final original = request.deepCopy();
      final requests = <pb.ExecuteRequest>[];
      final client = choicesClient((request) {
        final response = choicesPage(request);
        entry.value(response);
        return response;
      }, requests);
      await expectLater(
          client.choices(request), throwsA(isA<NetPilotControlV1Exception>()));
      expect(requests.length, 1);
      expect(request, original);
    });
  }
  final badChoiceRequests =
      <String, void Function(pb.ReadEnhancementGrantChoicesRequest)>{
    'native-owner': (v) => v.expectedOwnerEpoch = 'invalid',
    'artifact-hash': (v) => v.expectedArtifactSha256 = 'invalid',
    'missing-continuation-revision': (v) => v.clearExpectedChoicesRevision(),
  };
  for (final entry in badChoiceRequests.entries) {
    test('TARGET choices reject ${entry.key} before dispatch', () async {
      final request = choicesRequest(
          pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET,
          continuation: true);
      entry.value(request);
      final original = request.deepCopy();
      final requests = <pb.ExecuteRequest>[];
      await expectLater(choicesClient(choicesPage, requests).choices(request),
          throwsA(isA<NetPilotControlV1Exception>()));
      expect(requests, isEmpty);
      expect(request, original);
    });
  }
  test(
      'portable revoke recovery keeps historical source and rejects changed command fences',
      () {
    final record = storedRecord('original-profile');
    final request = pb.ExecuteRequest(
        revokeEnhancementGrant: pb.RevokeEnhancementGrantRequest(
            profileId: profile,
            recordId: record.recordId,
            expectedRecordRevision: record.revision,
            expectedRecordSha256: record.identitySha256,
            expectedCollectionRevision: h('b'),
            expectedSlotRevision: h('c')));
    final prepared = PreparedEnhancementGrantMutation(
        request,
        handle(common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
            enhancementGrantMutationFingerprint(request)));
    final intent = PendingTargetOperationView.enhancementGrant(
        command: prepared,
        reviewedRecord: record,
        intentId: 'toi1_${'a' * 32}');
    final recovered = PendingTargetOperationView(
        pb.TargetOperationIntent.fromBuffer(intent.facts.writeToBuffer()));
    expect(recovered.facts.enhancementGrantRevoke.reviewedRecord, record);
    expect(recovered.facts.enhancementGrantRevoke.command.profileId, profile);
    for (final alter in <void Function(pb.TargetOperationIntent)>[
      (v) => v.enhancementGrantRevoke.command.profileId = 'other-owner',
      (v) => v.enhancementGrantRevoke.command.recordId = 'other-record',
      (v) =>
          v.enhancementGrantRevoke.command.expectedRecordRevision = Int64(99),
      (v) => v.enhancementGrantRevoke.command.expectedRecordSha256 = h('d'),
      (v) => v.enhancementGrantRevoke.command.expectedSlotRevision = h('d'),
      (v) =>
          v.enhancementGrantRevoke.command.expectedCollectionRevision = h('d'),
      (v) => v.enhancementGrantRevoke.reviewedRecord.clearSource(),
      (v) => v.enhancementGrantRevoke.reviewedRecord.clearPermissions(),
    ]) {
      final bad = intent.facts.deepCopy();
      alter(bad);
      expect(() => PendingTargetOperationView(bad), throwsA(isA<Exception>()));
    }
  });
  test(
      'inactive read metadata retains its original portable source without granting authority',
      () async {
    final record = storedRecord('original-profile');
    for (final state in [
      'imported_pending_review',
      'needs_review',
      'revoked',
      'expired'
    ]) {
      final result =
          await storedClient(storedSlot(state, record)).read(profile);
      expect(result.slots.single.profileId, profile);
      expect(result.slots.single.record.source.profileId, 'original-profile');
      expect(result.slots.single.record, record);
      expect(result.isFrozen, true);
    }
  });
  test('active read metadata still requires a local source', () async {
    await storedClient(storedSlot('active')).read(profile);
    await expectLater(
        storedClient(storedSlot('active', storedRecord('original-profile')))
            .read(profile),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  test(
      'unknown states wrong slot owners and malformed restored records stay rejected',
      () async {
    final pending =
        storedSlot('imported_pending_review', storedRecord('original-profile'));
    for (final bad in [
      pending.deepCopy()..desiredState = 'unknown',
      pending.deepCopy()..profileId = 'foreign-slot-owner',
      pending.deepCopy()..clearRecord(),
      pending.deepCopy()..record.clearSource(),
      pending.deepCopy()..record.clearPermissions(),
      pending.deepCopy()..record.source.contentSha256 = 'invalid',
    ]) {
      await expectLater(storedClient(bad).read(profile),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
  test(
      'real client binary negotiation and journal transport dispatch current Confirm and Revoke',
      () async {
    final host = GrantWireHost();
    final client = host.client();
    final current = client.enhancementGrants;
    final a = current.prepare(confirm());
    final b = current.prepare(revoke());
    expect(
        (await current.send(a, persistBeforeSend: () async {}))
            .result
            .desiredState,
        'active');
    expect(
        (await current.send(b, persistBeforeSend: () async {}))
            .result
            .desiredState,
        'revoked');
    expect(host.commands.length, 2);
    expect(host.commands[0].execute.hasConfirmEnhancementGrant(), true);
    expect(host.commands[1].execute.hasRevokeEnhancementGrant(), true);
    expect(host.commands[0].mutationRef, a.handle.toProto());
    expect(host.commands[1].mutationRef, b.handle.toProto());
  });
  test('current Confirm hash contains only exact review and CAS references',
      () {
    final canonical =
        '{"expected_collection_revision":"${h('b')}","expected_slot_revision":"${h('c')}","profile_id":"p","review_id":"egrp1:${'b' * 32}","review_sha256":"${h()}"}';
    expect(enhancementGrantMutationFingerprint(confirm()),
        'sha256:${sha256.convert(utf8.encode(canonical))}');
  });
  test('Revoke uint64 identity is preserved without signed narrowing', () {
    final canonical =
        '{"expected_collection_revision":"${h('b')}","expected_record_revision":18446744073709551614,"expected_record_sha256":"${h()}","expected_slot_revision":"${h('c')}","profile_id":"p","record_id":"egr1:${'a' * 32}"}';
    expect(enhancementGrantMutationFingerprint(revoke()),
        'sha256:${sha256.convert(utf8.encode(canonical))}');
  });
  test(
      'prepared Confirm is frozen and cannot replace intent with recovered ref',
      () {
    final command = confirm();
    final p = PreparedEnhancementGrantMutation(
        command,
        handle(common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
            enhancementGrantMutationFingerprint(command)));
    command.confirmEnhancementGrant.profileId = 'different';
    expect(p.command.confirmEnhancementGrant.profileId, 'p');
    expect(() => PreparedEnhancementGrantMutation(revoke(), p.handle),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  test('missing independent permission never dispatches Preview', () async {
    var calls = 0;
    final client = ControlV1EnhancementGrantClient((op, r, result,
        {bool mutation = false,
        Duration? timeout,
        NetPilotMutationHandle? resumeHandle,
        profileContentLease,
        validateMutationResult}) async {
      calls++;
      return pb.ExecuteResponse();
    }, prepareHandle: handle);
    await expectLater(
        client.preview(pb.PreviewEnhancementGrantRequest(
            profileId: 'p',
            group: pb.EnhancementGrantGroupReference(groupName: 'Proxy'),
            permissions: pb.EnhancementGrantPermissionIntent(
                withinOriginalGroup: true))),
        throwsA(isA<NetPilotControlV1Exception>()));
    expect(calls, 0);
  });
  test('choices do not accept invented or empty native owner reference',
      () async {
    var calls = 0;
    final client = ControlV1EnhancementGrantClient((op, r, result,
        {bool mutation = false,
        Duration? timeout,
        NetPilotMutationHandle? resumeHandle,
        profileContentLease,
        validateMutationResult}) async {
      calls++;
      return pb.ExecuteResponse();
    }, prepareHandle: handle);
    await expectLater(
        client.choices(
            pb.ReadEnhancementGrantChoicesRequest(profileId: 'p', limit: 32)),
        throwsA(isA<NetPilotControlV1Exception>()));
    expect(calls, 0);
  });
  test(
      'query unknown mutation uses exactly one reference and never sends Confirm',
      () async {
    final requests = <pb.ExecuteRequest>[];
    final client = ControlV1EnhancementGrantClient((op, r, result,
        {bool mutation = false,
        Duration? timeout,
        NetPilotMutationHandle? resumeHandle,
        profileContentLease,
        validateMutationResult}) async {
      requests.add(r);
      expect(mutation, false);
      return pb.ExecuteResponse(
          queryMutation: pb.QueryMutationResponse(
              receipt: common.MutationReceipt(
                  ref: r.queryMutation.ref,
                  stateVersion: common.StateVersion(
                      lineage: 's1:${'a' * 32}', generation: Int64(1)),
                  state: common.MutationState.MUTATION_STATE_UNKNOWN)));
    }, prepareHandle: handle);
    final p = client.prepare(confirm());
    await client.query(p);
    expect(requests.single.hasQueryMutation(), true);
    expect(requests.single.queryMutation.ref, p.handle.toProto());
  });
  test('desired active cannot be inferred from mismatched profile receipt',
      () async {
    final client = ControlV1EnhancementGrantClient(
        (op, r, result,
                {bool mutation = false,
                Duration? timeout,
                NetPilotMutationHandle? resumeHandle,
                profileContentLease,
                validateMutationResult}) async =>
            pb.ExecuteResponse(
                readEnhancementGrants: pb.ReadEnhancementGrantsResponse(
                    profileId: 'other',
                    sourceStateVersion: common.StateVersion(
                        lineage: 's1:${'a' * 32}', generation: Int64(1)),
                    configurationRevision: h(),
                    collectionRevision: h())),
        prepareHandle: handle);
    await expectLater(
        client.read('p'), throwsA(isA<NetPilotControlV1Exception>()));
  });
}

class GrantWireHost {
  static const now = 1800000000000;
  final commands = <pb.RequestEnvelope>[];
  final operations = [
    common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
    common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
    common.Operation.OPERATION_QUERY_MUTATION,
    common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
    common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT
  ];
  NetPilotControlV1Client client() => NetPilotControlV1Client(
      nowMs: () => now,
      hostBinding: ControlV1HostBinding(
          platform: common.Platform.PLATFORM_ANDROID,
          exchange: exchange,
          inlineProfileSourceName: 'test',
          negotiationTimeout: const Duration(seconds: 5),
          requiredOperations: operations,
          optionalOperations: const []));
  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
    final r = pb.RequestEnvelope.fromBuffer(bytes);
    final v = pb.ResponseEnvelope(
        protocolVersion: 1,
        schemaFingerprint: netPilotSchemaFingerprint,
        requestId: r.requestId,
        completedUnixMs: Int64(now));
    if (r.hasNegotiate()) {
      v.negotiate = common.NegotiateResponse(
          selectedProtocolVersion: 1,
          schemaFingerprint: netPilotSchemaFingerprint,
          platform: common.Platform.PLATFORM_ANDROID,
          platformVersion: 'test',
          coreVersion: 'test',
          diagnosticSchemaVersion: 11,
          features: ['binary_exchange'],
          limits: common.TransportLimits(
              maxRequestBytes: 65536,
              maxResponseBytes: 2097152,
              maxInFlightRequests: 2,
              defaultDeadlineMs: 5000),
          operations: operations.map((op) => common.OperationCapability(
              operation: op,
              owner: common.OperationOwner.OPERATION_OWNER_CORE,
              enabled: true,
              cancellable: false,
              mutationRefRequired:
                  op == common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT ||
                      op == common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
              maxRequestBytes: 65536,
              maxResponseBytes: 2097152,
              tunnelArtifactHostExecutionCapability: op ==
                          common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT ||
                      op == common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT
                  ? testTunnelArtifactHostExecutionCapability()
                  : null)));
    } else {
      commands.add(r.deepCopy());
      expect(r.mutationRef.payloadFingerprint,
          enhancementGrantMutationFingerprint(r.execute));
      final confirm = r.execute.hasConfirmEnhancementGrant();
      final record = confirm
          ? 'egr1:${'a' * 32}'
          : r.execute.revokeEnhancementGrant.recordId;
      final result = pb.EnhancementGrantMutationResponse(
          mutation: common.MutationReceipt(
              ref: r.mutationRef,
              state: common.MutationState.MUTATION_STATE_COMMITTED,
              stateVersion: common.StateVersion(
                  lineage: 's1:${'a' * 32}', generation: Int64(2)),
              terminalUnixMs: Int64(now)),
          result: pb.EnhancementGrantMutationResult(
              profileId: 'p',
              recordId: record,
              revision: Int64(-1),
              recordSha256: h(),
              slotRevision: h(),
              collectionEpoch: Int64(-1),
              desiredState: confirm ? 'active' : 'revoked'));
      v.execute = confirm
          ? pb.ExecuteResponse(confirmEnhancementGrant: result)
          : pb.ExecuteResponse(revokeEnhancementGrant: result);
    }
    return v.writeToBuffer();
  }
}
