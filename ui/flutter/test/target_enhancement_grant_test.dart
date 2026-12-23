import 'dart:async';
import 'dart:typed_data';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart' show SemanticsProperties;
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_operation_outcome.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/rules/enhancement_grants_page.dart';
import 'package:netpilot/rules/routing_layout.dart';
import 'support/control_v1_test_support.dart';
import 'support/enhancement_cache_fixtures.dart';
import 'support/tunnel_status_fixtures.dart';
import 'enhancement_grants_page_test.dart' as old;

pb.EnhancementGrantRuleBinding rule() => pb.EnhancementGrantRuleBinding(
    ruleSpace: 'main',
    bindingOrdinal: 0,
    ruleFingerprint: cacheHash(),
    kind: 'DOMAIN',
    value: cacheTarget.value,
    originalAdapterType: 'group',
    originalAdapter: 'Proxy',
    originalAdapterSha256: cacheHash(),
    originalGroup: pb.EnhancementGrantGroupBinding(
        name: 'Proxy',
        semanticSha256: cacheHash(),
        memberSetSha256: cacheHash()));
pb.EnhancementGrantScope scope(String kind) => kind == 'group'
    ? pb.EnhancementGrantScope(
        group: pb.EnhancementGrantGroupBinding(
            name: 'Proxy',
            semanticSha256: cacheHash(),
            memberSetSha256: cacheHash()))
    : kind == 'rule'
        ? pb.EnhancementGrantScope(rule: rule())
        : pb.EnhancementGrantScope(
            target: pb.EnhancementGrantTargetBinding(
                kind: cacheTarget.kind,
                value: cacheTarget.value,
                port: cacheTarget.port,
                protocol: cacheTarget.protocol,
                family: cacheTarget.family,
                rule: rule()));
pb.EnhancementGrantPermissions permissions() => pb.EnhancementGrantPermissions(
    withinOriginalGroup: true,
    directToProxy: false,
    proxyToDirect: false,
    activeProbe: false,
    hedge: false);
pb.EnhancementGrantReview review(String kind) => pb.EnhancementGrantReview(
    profileId: 'p',
    reviewId: 'egrp1:${'b' * 32}',
    reviewSha256: cacheHash(),
    configurationRevision: cacheHash(),
    collectionRevision: cacheHash(),
    slotRevision: cacheHash(),
    scopeSha256: cacheHash(),
    validUntilUnixMs: Int64(cacheNow + 30000),
    scope: scope(kind),
    permissions: permissions(),
    originalGroup: pb.EnhancementGrantGroupChoice(
        name: 'Proxy', kind: 'Selector', effectiveMemberCount: 2));
pb.EnhancementGrantRecord record(String kind) => pb.EnhancementGrantRecord(
    schemaVersion: 1,
    recordId: 'egr1:${'c' * 32}',
    revision: Int64(2),
    identitySha256: cacheHash(),
    source: pb.EnhancementGrantSource(
        profileId: 'p',
        contentSha256: cacheHash(),
        configurationRevision: cacheHash()),
    scope: scope(kind),
    permissions: permissions(),
    createdAtUnixMs: Int64(cacheNow),
    origin: 'explicit_review_confirm',
    reviewSha256: cacheHash());

pb.EnhancementGrantSlot savedSlot(
        pb.EnhancementGrantRecord value, String state) =>
    pb.EnhancementGrantSlot(
        profileId: 'p',
        desiredState: state,
        record: value,
        scopeSha256: cacheHash(),
        slotRevision: cacheHash());

pb.ExecuteRequest confirmation(pb.EnhancementGrantReview r) =>
    pb.ExecuteRequest(
        confirmEnhancementGrant: pb.ConfirmEnhancementGrantRequest(
            profileId: r.profileId,
            reviewId: r.reviewId,
            reviewSha256: r.reviewSha256,
            expectedCollectionRevision: r.collectionRevision,
            expectedSlotRevision: r.slotRevision));
pb.ExecuteRequest revocation(pb.EnhancementGrantRecord r) => pb.ExecuteRequest(
    revokeEnhancementGrant: pb.RevokeEnhancementGrantRequest(
        profileId: r.source.profileId,
        recordId: r.recordId,
        expectedRecordRevision: r.revision,
        expectedRecordSha256: r.identitySha256,
        expectedCollectionRevision: cacheHash(),
        expectedSlotRevision: cacheHash()));
pb.EnhancementGrantTargetChoice choice(String ref, {int ordinal = 0}) =>
    pb.EnhancementGrantTargetChoice(
        observationRef: ref,
        target: enhancementCacheTarget(cacheTarget),
        rule: pb.EnhancementGrantRuleChoice(
            bindingOrdinal: ordinal,
            ruleSpace: 'main',
            ruleIndex: ordinal,
            ruleFingerprint: cacheHash(),
            kind: 'DOMAIN',
            value: cacheTarget.value,
            descriptorKnown: true,
            originalAdapter: 'Proxy',
            adapterKind: 'group',
            adapterIsGroup: true,
            disposition: 'route'),
        issuedAtUnixMs: Int64(cacheNow),
        validUntilUnixMs: Int64(cacheNow + 30000));
pb.ReadEnhancementGrantChoicesRequest choiceRequest(
        {int offset = 0, String? revision}) =>
    pb.ReadEnhancementGrantChoicesRequest(
        profileId: 'p',
        expectedStateVersion: cacheVersion(),
        expectedConfigurationRevision: cacheHash(),
        expectedOwnerEpoch: 'rm1:${'a' * 32}:1',
        expectedArtifactSha256: cacheHash(),
        kind:
            pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET,
        limit: 16,
        offset: offset,
        target: enhancementCacheTarget(cacheTarget),
        expectedChoicesRevision: revision);
pb.ReadEnhancementGrantChoicesResponse choiceResponse() =>
    pb.ReadEnhancementGrantChoicesResponse(
        profileId: 'p',
        sourceStateVersion: cacheVersion(),
        configurationRevision: cacheHash(),
        catalogIdentitySha256: cacheHash(),
        kind:
            pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET,
        targetReviewSupported: true,
        targets: [
          choice('native-observation-a'),
          choice('native-observation-b', ordinal: 1)
        ],
        totalChoices: 2,
        nextOffset: 2,
        choicesRevision: cacheHash('d'));

class TargetWireHost {
  final commands = <pb.RequestEnvelope>[];
  pb.ReadEnhancementGrantChoicesResponse choices = choiceResponse();
  pb.EnhancementGrantReview reviewed = review('target');
  pb.QueryMutationResponse? query;
  pb.EnhancementGrantMutationResponse? commit;
  bool dropCommit = false;
  final ops = [
    common.Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES,
    common.Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,
    common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
    common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
    common.Operation.OPERATION_QUERY_MUTATION,
    common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
    common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT
  ];
  NetPilotControlV1Client client() => NetPilotControlV1Client(
      nowMs: () => cacheNow,
      hostBinding: ControlV1HostBinding(
          platform: common.Platform.PLATFORM_ANDROID,
          exchange: exchange,
          inlineProfileSourceName: 'test',
          negotiationTimeout: const Duration(seconds: 5),
          requiredOperations: ops,
          optionalOperations: []));
  Future<Uint8List> exchange(Uint8List raw, Duration timeout) async {
    final request = pb.RequestEnvelope.fromBuffer(raw);
    final response = pb.ResponseEnvelope(
        protocolVersion: 1,
        schemaFingerprint: netPilotSchemaFingerprint,
        requestId: request.requestId,
        completedUnixMs: Int64(cacheNow),
        traceContext: request.hasTraceContext() ? request.traceContext : null);
    if (request.hasNegotiate()) {
      response.negotiate = common.NegotiateResponse(
          selectedProtocolVersion: 1,
          schemaFingerprint: netPilotSchemaFingerprint,
          platform: common.Platform.PLATFORM_ANDROID,
          coreVersion: 'test',
          platformVersion: 'test',
          diagnosticSchemaVersion: 11,
          features: ['binary_exchange'],
          limits: common.TransportLimits(
              maxRequestBytes: 65536,
              maxResponseBytes: 2097152,
              maxInFlightRequests: 2,
              defaultDeadlineMs: 5000),
          operations: ops.map((op) => common.OperationCapability(
              operation: op,
              owner: common.OperationOwner.OPERATION_OWNER_CORE,
              enabled: true,
              mutationRefRequired: [
                common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
                common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT
              ].contains(op),
              maxRequestBytes: 65536,
              maxResponseBytes: 2097152,
              tunnelArtifactHostExecutionCapability: [
                common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
                common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT
              ].contains(op)
                  ? testTunnelArtifactHostExecutionCapability()
                  : null)));
    } else {
      commands.add(request.deepCopy());
      final c = request.execute;
      if (c.hasReadEnhancementGrantChoices()) {
        response.execute =
            pb.ExecuteResponse(readEnhancementGrantChoices: choices);
      } else if (c.hasPreviewEnhancementGrant()) {
        response.execute = pb.ExecuteResponse(
            previewEnhancementGrant:
                pb.PreviewEnhancementGrantResponse(review: reviewed));
      } else if (c.hasQueryMutation()) {
        response.execute = pb.ExecuteResponse(
            queryMutation: query ??
                pb.QueryMutationResponse(
                    receipt: commit!.mutation,
                    committedProfileId: 'p',
                    enhancementGrant: commit!.result));
      } else {
        final confirm = c.hasConfirmEnhancementGrant();
        commit = pb.EnhancementGrantMutationResponse(
            mutation: common.MutationReceipt(
                ref: request.mutationRef,
                state: common.MutationState.MUTATION_STATE_COMMITTED,
                stateVersion: cacheVersion(),
                terminalUnixMs: Int64(cacheNow)),
            result: pb.EnhancementGrantMutationResult(
                profileId: 'p',
                recordId: confirm
                    ? 'egr1:${'c' * 32}'
                    : c.revokeEnhancementGrant.recordId,
                revision: Int64(3),
                recordSha256: cacheHash(),
                slotRevision: cacheHash(),
                collectionEpoch: Int64(4),
                desiredState: confirm ? 'active' : 'revoked'));
        if (dropCommit) throw TimeoutException('commit acknowledgement lost');
        response.execute = confirm
            ? pb.ExecuteResponse(confirmEnhancementGrant: commit)
            : pb.ExecuteResponse(revokeEnhancementGrant: commit);
      }
    }
    return response.writeToBuffer();
  }
}

class TargetPageClient extends old.Grants {
  bool available = true, ambiguous = true;
  bool wrongMatch = false;
  bool includeAlternateGroup = false;
  bool fixedAlternative = false, directMatch = false;
  int? targetDeadlineUnixMs;
  TargetIdentityView endpoint = cacheTarget;
  CacheIntentStore? store;
  Completer<void>? beforeGrantPersistence;
  final savedSlots = <pb.EnhancementGrantSlot>[];

  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async {
    final response = await super.read(profileId);
    response.slots.addAll(savedSlots.map((slot) => slot.deepCopy()));
    return response;
  }

  @override
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
      pb.ReadEnhancementGrantChoicesRequest r) async {
    if (r.kind !=
        pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET) {
      final result = await super.choices(r);
      if (includeAlternateGroup) {
        result.groups.add(pb.EnhancementGrantGroupChoice(
            name: 'ALT',
            kind: 'Selector',
            strategy: 'select',
            selectionMode: 'manual',
            rawSelected: 'alternate',
            effectiveMemberCount: 1));
        result.totalChoices = 2;
        result.nextOffset = 2;
      }
      return result;
    }
    choiceReads++;
    final response = choiceResponse();
    response.sourceStateVersion = r.expectedStateVersion;
    for (final row in response.targets) {
      row.target = enhancementCacheTarget(endpoint);
    }
    for (final row in response.targets.where((row) =>
        directMatch ||
        fixedAlternative && row.observationRef == 'native-observation-b')) {
      row.rule
        ..originalAdapter = 'DIRECT'
        ..adapterKind = 'direct'
        ..adapterIsGroup = false;
    }
    if (targetDeadlineUnixMs case final deadline?) {
      for (final value in response.targets) {
        value.validUntilUnixMs = Int64(deadline);
      }
    }
    if (!available) {
      response.targets.clear();
      response.totalChoices = 0;
      response.nextOffset = 0;
    } else if (!ambiguous) {
      response.targets.removeLast();
      response.totalChoices = 1;
      response.nextOffset = 1;
    }
    return response;
  }

  @override
  Future<pb.EnhancementGrantReview> preview(
      pb.PreviewEnhancementGrantRequest r) async {
    previews++;
    lastPreview = r.deepCopy();
    final v = review('target');
    v.scope.target
      ..kind = endpoint.kind
      ..value = endpoint.value
      ..port = endpoint.port
      ..protocol = endpoint.protocol
      ..family = endpoint.family;
    v.permissions = pb.EnhancementGrantPermissions(
        withinOriginalGroup: r.permissions.withinOriginalGroup,
        directToProxy: r.permissions.directToProxy,
        proxyToDirect: r.permissions.proxyToDirect,
        activeProbe: r.permissions.activeProbe,
        backgroundHandshake: r.permissions.backgroundHandshake ? true : null,
        hedge: r.permissions.hedge,
        otherGroups: r.permissions.otherGroupNames.map((name) =>
            pb.EnhancementGrantGroupBinding(
                name: name,
                semanticSha256: cacheHash(),
                memberSetSha256: cacheHash())));
    if (r.target.observationRef == 'native-observation-b') {
      v.scope.target.rule.bindingOrdinal = 1;
    }
    if (directMatch ||
        fixedAlternative && r.target.observationRef == 'native-observation-b') {
      v.scope.target.rule
        ..originalAdapter = 'DIRECT'
        ..originalAdapterType = 'direct'
        ..clearOriginalGroup();
      v.clearOriginalGroup();
    }
    if (wrongMatch) v.scope.target.rule.originalAdapter = 'Different';
    return v;
  }

  @override
  Future<pb.EnhancementGrantMutationResponse> send(
      PreparedEnhancementGrantMutation p,
      {required Future<void> Function() persistBeforeSend}) async {
    if (beforeGrantPersistence case final gate?) await gate.future;
    await persistBeforeSend();
    if (store != null) {
      expect(store!.snapshot.intent!.enhancementGrantCommand.handle.toProto(),
          p.handle.toProto());
    }
    sends++;
    if (pending) throw TimeoutException('unknown');
    final confirm = p.command.hasConfirmEnhancementGrant();
    if (!confirm) {
      for (final slot in savedSlots) {
        if (slot.record.recordId == p.command.revokeEnhancementGrant.recordId) {
          slot.desiredState = 'revoked';
        }
      }
    }
    return pb.EnhancementGrantMutationResponse(
        mutation: common.MutationReceipt(
            ref: p.handle.toProto(),
            state: common.MutationState.MUTATION_STATE_COMMITTED,
            stateVersion: cacheVersion(),
            terminalUnixMs: Int64(cacheNow)),
        result: pb.EnhancementGrantMutationResult(
            profileId: 'p',
            recordId: 'egr1:${'c' * 32}',
            revision: Int64(3),
            recordSha256: cacheHash(),
            slotRevision: cacheHash(),
            collectionEpoch: Int64(4),
            desiredState: confirm ? 'active' : 'revoked'));
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedEnhancementGrantMutation p) async {
    queries++;
    return pb.QueryMutationResponse(
        receipt: common.MutationReceipt(
            ref: p.handle.toProto(),
            state: queryState,
            stateVersion:
                queryState == common.MutationState.MUTATION_STATE_NOT_FOUND
                    ? null
                    : cacheVersion()));
  }
}

/// This journey's desired read returns only its actual fixture commit. It does
/// not claim native installation or any successful request to the target.
class SavedTargetJourneyClient extends TargetPageClient {
  pb.TargetOperationIntent? persistedBeforeSend;
  PreparedEnhancementGrantMutation? sent;
  pb.EnhancementGrantMutationResponse? committed;

  @override
  Future<pb.EnhancementGrantMutationResponse> send(
      PreparedEnhancementGrantMutation p,
      {required Future<void> Function() persistBeforeSend}) async {
    sent = p;
    final response = await super.send(p, persistBeforeSend: () async {
      await persistBeforeSend();
      persistedBeforeSend = store!.snapshot.intent!.facts.deepCopy();
    });
    committed = response.deepCopy();
    return response;
  }

  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async {
    final response = await super.read(profileId);
    final commit = committed;
    if (commit == null) return response;
    final reviewed = persistedBeforeSend!.enhancementGrantConfirm.reviewed;
    final savedRecord = record('target')
      ..recordId = commit.result.recordId
      ..revision = commit.result.revision
      ..identitySha256 = commit.result.recordSha256
      ..scope = reviewed.scope.deepCopy()
      ..permissions = reviewed.permissions.deepCopy()
      ..reviewSha256 = reviewed.reviewSha256;
    response.slots.add(pb.EnhancementGrantSlot(
        profileId: profileId,
        desiredState: commit.result.desiredState,
        slotRevision: commit.result.slotRevision,
        record: savedRecord));
    return response;
  }
}

TargetOperationCoordinator coordinator(
        TargetPageClient client, CacheIntentStore store) =>
    TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        enhancementGrantClient: client);
Future<void> showTarget(
  WidgetTester t,
  TargetPageClient client,
  TargetOperationCoordinator owner, {
  bool Function()? current,
  int Function()? nowMs,
  bool offline = false,
  bool targetOnly = false,
  AppLanguage language = AppLanguage.en,
  Size viewport = const Size(1100, 2000),
  double textScale = 1,
}) async {
  t.view.physicalSize = viewport;
  t.view.devicePixelRatio = 1;
  addTearDown(t.view.resetPhysicalSize);
  addTearDown(t.view.resetDevicePixelRatio);
  await t.pumpWidget(AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context)
                    .copyWith(textScaler: TextScaler.linear(textScale)),
                child: child!,
              ),
          home: EnhancementGrantsPage(
              client: client,
              operations: owner,
              profileId: 'p',
              profileName: 'Original YAML',
              initialTarget: client.endpoint,
              targetOnly: targetOnly,
              isCurrent: current ?? () => true,
              nowMs: nowMs ?? () => cacheNow,
              loadSource: () async => (
                    config: old.config(),
                    tunnel: tunnelStatusFixture(
                        state: offline
                            ? TunnelLifecycleStateView.stopped
                            : TunnelLifecycleStateView.running,
                        profileId: 'p',
                        monitor: RuntimeMonitorStatusView(
                            connectionState:
                                RuntimeMonitorConnectionStateView.connected,
                            routeAuthoritySource: RouteAuthoritySourceView(
                                ownerEpoch: 'rm1:${'a' * 32}:1',
                                artifactSha256: cacheHash(),
                                profileId: 'p')))
                  )))));
  await t.pumpAndSettle();
}

void main() {
  testWidgets(
      'presets start neutral and fixed targets retire the within-group choice',
      (tester) async {
    final client = TargetPageClient()..fixedAlternative = true;
    final owner = coordinator(client, CacheIntentStore());
    addTearDown(owner.dispose);
    await owner.refresh();
    await showTarget(tester, client, owner);
    final safe = find.byKey(const Key('grant-preset-safe'));
    final boost = find.byKey(const Key('grant-preset-boost'));
    final custom = find.byKey(const Key('grant-preset-custom'));
    final within = find.byKey(const Key('grant-within'));
    SemanticsProperties semantics(Finder card) =>
        tester.widget<Semantics>(card).properties;
    Finder match(String ref) => find
        .byWidgetPredicate((w) => w is RadioListTile<String> && w.value == ref);
    Future<void> tap(Finder finder) async {
      await tester.ensureVisible(finder);
      await tester.tap(finder);
      await tester.pumpAndSettle();
    }

    for (final card in [safe, boost, custom]) {
      expect(semantics(card).selected, isFalse);
    }
    await tap(match('native-observation-a'));
    await tap(safe);
    expect(semantics(safe).selected, isTrue);
    expect(within, findsNothing);
    await tap(match('native-observation-b'));
    expect(semantics(safe).selected, isFalse);
    expect(semantics(safe).enabled, isFalse);
    expect(semantics(boost).enabled, isTrue);
    expect(
        find.descendant(
            of: safe, matching: find.byIcon(Icons.lock_outline_rounded)),
        findsOneWidget);
    expect(semantics(custom).selected, isFalse);
    expect(semantics(custom).enabled, isTrue);
    await tap(custom);
    expect(tester.widget<CheckboxListTile>(within).value, isFalse);
    expect(tester.widget<CheckboxListTile>(within).onChanged, isNull);
    expect(
        tester
            .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
            .onPressed,
        isNull);

    await tap(match('native-observation-a'));
    await tap(boost);
    expect(semantics(boost).selected, isTrue);
    await tap(custom);
    expect(
        tester
            .widget<CheckboxListTile>(find.byKey(const Key('grant-hedge')))
            .value,
        isTrue);
    expect(
        tester
            .widget<CheckboxListTile>(
                find.byKey(const Key('grant-active-probe')))
            .value,
        isFalse);
    expect(client.previews, 0);
    expect(tester.takeException(), isNull);
  });
  test(
      'TARGET preview never manufactures endpoint from a suffix or accepts a mismatched filter row',
      () async {
    final host = TargetWireHost();
    final c = host.client().enhancementGrants;
    host.choices.targets.first.target.port = 8443;
    await expectLater(
        c.choices(choiceRequest()), throwsA(isA<NetPilotControlV1Exception>()));
    final request = pb.PreviewEnhancementGrantRequest(
        profileId: 'p',
        target: pb.EnhancementGrantTargetReference(
            observationRef: 'native-observation-a',
            target: pb.RuntimeTargetIdentity(
                kind: 'domain',
                value: '*.example.test',
                port: 443,
                protocol: 'tcp',
                family: 'any')),
        permissions: pb.EnhancementGrantPermissionIntent(
            withinOriginalGroup: true,
            directToProxy: false,
            proxyToDirect: false,
            activeProbe: false,
            hedge: false));
    await expectLater(
        c.preview(request), throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.commands.where((r) => r.execute.hasPreviewEnhancementGrant()),
        isEmpty);
  });
  test(
      'binary TARGET choices preserves two real refs for one exact endpoint without selecting an ordinal',
      () async {
    final host = TargetWireHost();
    final c = host.client().enhancementGrants;
    final result = await c.choices(choiceRequest());
    expect(result.targets.length, 2);
    expect(result.isFrozen, true);
    expect(host.commands.single.execute.readEnhancementGrantChoices.target,
        enhancementCacheTarget(cacheTarget));
    expect(host.commands.single.hasMutationRef(), false);
  });
  test(
      'TARGET continuation requires exact visible revision and never refreshes a stale fence',
      () async {
    final host = TargetWireHost();
    final c = host.client().enhancementGrants;
    await expectLater(c.choices(choiceRequest(offset: 1)),
        throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.commands, isEmpty);
    host.choices = choiceResponse()
      ..targets.removeAt(0)
      ..nextOffset = 2;
    await c.choices(choiceRequest(offset: 1, revision: cacheHash('d')));
    host.choices.choicesRevision = cacheHash('f');
    await expectLater(
        c.choices(choiceRequest(offset: 1, revision: cacheHash('d'))),
        throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.commands.length, 2);
  });
  test(
      'TARGET preview sends only actual observed ref plus exact endpoint and independent permissions',
      () async {
    final host = TargetWireHost();
    final c = host.client().enhancementGrants;
    final result = await c.preview(pb.PreviewEnhancementGrantRequest(
        profileId: 'p',
        expectedStateVersion: cacheVersion(),
        expectedConfigurationRevision: cacheHash(),
        catalogIdentitySha256: cacheHash(),
        target: pb.EnhancementGrantTargetReference(
            observationRef: 'native-observation-a',
            target: enhancementCacheTarget(cacheTarget)),
        permissions: pb.EnhancementGrantPermissionIntent(
            withinOriginalGroup: true,
            directToProxy: false,
            proxyToDirect: false,
            activeProbe: false,
            hedge: false)));
    expect(result.scope.target.rule.bindingOrdinal, 0);
    expect(
        host.commands.single.execute.previewEnhancementGrant.hasRule(), false);
    expect(host.commands.single.hasMutationRef(), false);
  });
  test(
      'malformed ref, changed target and missing independent permission cannot dispatch or be accepted',
      () async {
    final host = TargetWireHost();
    final c = host.client().enhancementGrants;
    final request = pb.PreviewEnhancementGrantRequest(
        profileId: 'p',
        expectedConfigurationRevision: cacheHash(),
        target: pb.EnhancementGrantTargetReference(
            target: enhancementCacheTarget(cacheTarget)),
        permissions: pb.EnhancementGrantPermissionIntent(
            withinOriginalGroup: true,
            directToProxy: false,
            proxyToDirect: false,
            activeProbe: false,
            hedge: false));
    await expectLater(
        c.preview(request), throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.commands, isEmpty);
    request.target.observationRef = 'native-observation-a';
    host.reviewed.scope.target.port = 8443;
    await expectLater(
        c.preview(request), throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.commands.length, 1);
  });
  test(
      'lost grant commit sends once and exact compact Query recovers without re-Confirm',
      () async {
    final host = TargetWireHost()..dropCommit = true;
    final c = host.client().enhancementGrants;
    final p = c.prepare(confirmation(review('target')));
    await expectLater(c.send(p, persistBeforeSend: () async {}),
        throwsA(isA<NetPilotMutationPendingException>()));
    expect(host.commands.length, 1);
    final outcome = await c.query(p);
    expect(outcome.enhancementGrant.desiredState, 'active');
    expect(host.commands.last.execute.queryMutation.ref, p.handle.toProto());
    expect(
        host.commands
            .where((r) => r.execute.hasConfirmEnhancementGrant())
            .length,
        1);
  });
  test(
      'grant Query rejects wrong profile/record/ref, missing compact result and unrelated typed outcomes',
      () async {
    for (final modify in <void Function(pb.QueryMutationResponse)>[
      (v) => v.committedProfileId = 'other',
      (v) => v.receipt.ref.payloadFingerprint = cacheHash('f'),
      (v) => v.enhancementGrant.recordId = 'wrong',
      (v) => v.clearEnhancementGrant(),
      (v) => v.enhancementTargetCache =
          pb.RuntimeEnhancementTargetCacheMutationResult(),
    ]) {
      final host = TargetWireHost();
      final c = host.client().enhancementGrants;
      final p = c.prepare(revocation(record('target')));
      await c.send(p, persistBeforeSend: () async {});
      host.query = pb.QueryMutationResponse(
          receipt: host.commit!.mutation.deepCopy(),
          committedProfileId: 'p',
          enhancementGrant: host.commit!.result.deepCopy());
      modify(host.query!);
      await expectLater(c.query(p), throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
  for (final kind in ['group', 'rule', 'target']) {
    test(
        '$kind Confirm and Revoke persist complete original display scope before first send',
        () async {
      final store = CacheIntentStore();
      final c = TargetPageClient()..store = store;
      final owner = coordinator(c, store);
      await owner.refresh();
      await owner.changeEnhancementGrant(confirmation(review(kind)),
          reviewed: review(kind),
          profileDisplayName: 'Original',
          canSendReviewed: () => true);
      expect(owner.pending!.enhancementGrantScope, scope(kind));
      expect(owner.pending!.endpoint == null, kind != 'target');
      await owner.dismissReviewed(owner.snapshot!);
      await owner.changeEnhancementGrant(revocation(record(kind)),
          reviewedRecord: record(kind),
          profileDisplayName: 'Original',
          canSendReviewed: () => true);
      expect(owner.pending!.isEnhancementGrantRevoke, true);
      expect(c.sends, 2);
      expect(TargetOperationOutcome.from(owner),
          TargetOperationOutcome.enhancementGrantRevoked);
      owner.dispose();
    });
  }
  test(
      'restart of unknown TARGET confirmation retains original Ref and NOT_FOUND is not settled or resubmitted',
      () async {
    final store = CacheIntentStore();
    final c = TargetPageClient()..pending = true;
    final first = coordinator(c, store);
    await first.refresh();
    await expectLater(
        first.changeEnhancementGrant(confirmation(review('target')),
            reviewed: review('target'),
            profileDisplayName: 'Old config',
            canSendReviewed: () => true),
        throwsA(anything));
    final frozen = store.snapshot.facts.writeToBuffer();
    final ref = first.pending!.enhancementGrantCommand.handle.toProto();
    first.dispose();
    store.snapshot = TargetOperationIntentSnapshotView(
        pb.TargetOperationIntentSnapshot.fromBuffer(frozen));
    c.queryState = common.MutationState.MUTATION_STATE_NOT_FOUND;
    final restored = coordinator(c, store);
    await restored.refresh();
    expect(restored.pending!.enhancementGrantCommand.handle.toProto(), ref);
    expect(c.sends, 1);
    expect(c.queries, 1);
    expect(restored.canDismiss, false);
    expect(restored.canEndUnconfirmed, true);
    expect(store.deletes, 0);
    await restored.endUnconfirmedReviewed(restored.snapshot!);
    expect(store.deletes, 1);
    expect(c.sends, 1);
    restored.dispose();
  });
  test(
      'persist acknowledgement loss or owner change forbids first Confirm and preserves user intent',
      () async {
    for (final lose in [true, false]) {
      final store = CacheIntentStore()..failAfterCreate = lose;
      final c = TargetPageClient();
      var current = true;
      if (!lose) {
        store.afterCreate = () {
          current = false;
        };
      }
      final owner = coordinator(c, store);
      await owner.refresh();
      await expectLater(
          owner.changeEnhancementGrant(confirmation(review('target')),
              reviewed: review('target'),
              profileDisplayName: 'Original',
              canSendReviewed: () => current),
          throwsA(anything));
      expect(c.sends, 0);
      expect(store.snapshot.intent, isNotNull);
      owner.dispose();
    }
  });
  test(
      'tampered restored scope/reference/permissions fails instead of rebuilding authority',
      () {
    final c = TargetPageClient();
    final intent = PendingTargetOperationView.enhancementGrant(
        command: c.prepare(confirmation(review('target'))),
        reviewed: review('target'));
    for (final mutate in <void Function(pb.TargetOperationIntent)>[
      (v) => v.enhancementGrantConfirm.command.reviewId = 'different',
      (v) => v.enhancementGrantConfirm.mutationRef.payloadFingerprint =
          cacheHash('f'),
      (v) => v.enhancementGrantConfirm.reviewed.scope.target.port = 0,
      (v) => v.enhancementGrantConfirm.reviewed.permissions.clearHedge(),
    ]) {
      final v = intent.facts.deepCopy();
      mutate(v);
      expect(() => PendingTargetOperationView(v), throwsA(anything));
    }
  });
  testWidgets(
      'ambiguous target entry is read-only and requires actual occurrence selection',
      (t) async {
    final c = TargetPageClient(), store = CacheIntentStore();
    final owner = coordinator(c, store);
    await owner.refresh();
    await showTarget(t, c, owner);
    expect(find.byType(RadioListTile<String>), findsNWidgets(2));
    expect(
        t
            .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
            .onPressed,
        isNull);
    expect(c.prepares, 0);
    expect(c.previews, 0);
    expect(c.sends, 0);
    await t.pumpWidget(const SizedBox());
    owner.dispose();
  });
  for (final revoke in [false, true]) {
    testWidgets(
        'target A preserves target B’s pending ${revoke ? 'revocation' : 'save'} in the same profile',
        (t) async {
      final client = TargetPageClient()
        ..ambiguous = false
        ..pending = true;
      final store = CacheIntentStore();
      final owner = coordinator(client, store);
      addTearDown(owner.dispose);
      await owner.refresh();
      final other = record('target')..scope.target.port = 8443;
      final reviewed = review('target')..scope = other.scope.deepCopy();
      client.savedSlots.add(savedSlot(record('target'), 'active'));
      await expectLater(
          owner.changeEnhancementGrant(
              revoke ? revocation(other) : confirmation(reviewed),
              reviewedRecord: revoke ? other : null,
              reviewed: revoke ? null : reviewed,
              profileDisplayName: 'Original YAML',
              canSendReviewed: () => true),
          throwsA(isA<TimeoutException>()));
      final before = store.snapshot;
      await showTarget(t, client, owner, targetOnly: true);
      expect(
          t
              .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
              .groupValue,
          'native-observation-a');
      client.queryState = common.MutationState.MUTATION_STATE_COMMITTED;
      await t.tap(find.text('Query outcome'));
      await t.pumpAndSettle();
      expect(client.queries, 1);
      expect(client.sends, 1);
      expect(owner.confirmedTerminal, isTrue);
      expect(store.deletes, 0);
      expect(store.snapshot.facts, before.facts);
      expect(find.byKey(const Key('grant-page-outcome')), findsNothing);
      expect(find.text('Permission revoked.'), findsNothing);
      expect(
          find.text(
              'Permission saved. Check Access to see whether a new connection used it.'),
          findsNothing);
      expect(find.text('Saved'), findsOneWidget);
      final card = find.byKey(const Key('pending-target-operation'));
      expect(
          find.descendant(
              of: card,
              matching:
                  find.text('${cacheTarget.value}:8443 · TCP · Any IP family')),
          findsOneWidget);
      expect(
          find.descendant(
              of: card, matching: find.text('Configuration: Original YAML')),
          findsOneWidget);
      expect(client.savedSlots.single.desiredState, 'active');
    });
  }

  testWidgets('query preserves a replacement handle for the same target',
      (t) async {
    final client = TargetPageClient()..ambiguous = false;
    final store = CacheIntentStore();
    final owner = coordinator(client, store);
    addTearDown(owner.dispose);
    Future<TargetOperationIntentSnapshotView> savedIntent(
        CacheIntentStore storage, String id) {
      final reviewed = review('target')..reviewId = 'egrp1:${id * 32}';
      return storage.create(
          'pti1_empty',
          PendingTargetOperationView.enhancementGrant(
              command: client.prepare(confirmation(reviewed)),
              reviewed: reviewed,
              profileDisplayName: 'Original YAML'));
    }

    final original = await savedIntent(store, 'a');
    await owner.refresh();
    await showTarget(t, client, owner, targetOnly: true);
    final replacement = await savedIntent(CacheIntentStore(), 'd');
    expect(original.intent!.enhancementGrantCommand.handle.toProto(),
        isNot(replacement.intent!.enhancementGrantCommand.handle.toProto()));
    store.snapshot = replacement;
    client.queryState = common.MutationState.MUTATION_STATE_COMMITTED;
    await t.tap(find.text('Query outcome'));
    await t.pumpAndSettle();
    expect(owner.confirmedTerminal, isTrue);
    expect(store.snapshot.facts, replacement.facts);
    expect(store.deletes, 0);
    expect(find.byKey(const Key('grant-page-outcome')), findsNothing);
    expect(find.byKey(const Key('pending-target-operation')), findsOneWidget);
  });

  testWidgets(
      'target editor does not settle a different saved record on the same endpoint',
      (t) async {
    final client = TargetPageClient()..ambiguous = false;
    final store = CacheIntentStore();
    final owner = coordinator(client, store);
    addTearDown(owner.dispose);
    client.savedSlots.add(savedSlot(record('target'), 'active'));
    final other = record('target')..recordId = 'egr1:${'e' * 32}';
    final pending = await store.create(
        'pti1_empty',
        PendingTargetOperationView.enhancementGrant(
            command: client.prepare(revocation(other)),
            reviewedRecord: other,
            profileDisplayName: 'Original YAML'));
    await owner.refresh();
    await showTarget(t, client, owner, targetOnly: true);
    client.queryState = common.MutationState.MUTATION_STATE_COMMITTED;
    await t.tap(find.text('Query outcome'));
    await t.pumpAndSettle();
    expect(owner.confirmedTerminal, isTrue);
    expect(store.snapshot.facts, pending.facts);
    expect(store.deletes, 0);
    expect(find.byKey(const Key('grant-page-outcome')), findsNothing);
    expect(find.text('Saved'), findsOneWidget);
  });

  for (final state in [
    common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
    common.MutationState.MUTATION_STATE_COMMITTED,
    common.MutationState.MUTATION_STATE_EXPIRED,
  ]) {
    testWidgets(
        'offline target shows its own queried revocation receipt: ${state.name}',
        (t) async {
      final client = TargetPageClient()
        ..available = false
        ..pending = true;
      client.savedSlots.add(savedSlot(record('target'), 'active'));
      final store = CacheIntentStore();
      final owner = coordinator(client, store);
      addTearDown(owner.dispose);
      await owner.refresh();
      await showTarget(t, client, owner, targetOnly: true, offline: true);
      await t.tap(find.text('Revoke'));
      await t.pumpAndSettle();
      expect(store.snapshot.intent!.isEnhancementGrantRevoke, isTrue);
      client.queryState = state;
      await t.tap(find.text('Query outcome'));
      await t.pumpAndSettle();
      final outcome = find.byKey(const Key('grant-page-outcome'));
      expect(outcome.hitTestable(), findsOneWidget);
      expect(
          t.widget<Text>(outcome).data,
          switch (state) {
            common.MutationState.MUTATION_STATE_REJECTED_TERMINAL =>
              'Revocation was rejected. Check the saved permission record.',
            common.MutationState.MUTATION_STATE_COMMITTED =>
              'Permission revoked.',
            _ =>
              'The original receipt is unavailable. Revocation is unconfirmed. Check the saved permission record.',
          });
      expect(store.deletes,
          state == common.MutationState.MUTATION_STATE_EXPIRED ? 0 : 1);
      expect(client.sends, 1);
      expect(client.queries, 1);
      expect(client.previews, 0);
    });
  }
  testWidgets(
      'map editor shows only exact saved permissions and preselects a unique actual match without consenting',
      (t) async {
    final c = TargetPageClient()..ambiguous = false;
    final store = CacheIntentStore();
    final owner = coordinator(c, store);
    addTearDown(owner.dispose);
    final otherPort = record('target')..scope.target.port = 8443;
    c.savedSlots.addAll([
      savedSlot(record('group'), 'active'),
      savedSlot(otherPort, 'active'),
      savedSlot(record('target'), 'revoked'),
    ]);
    await owner.refresh();
    await showTarget(t, c, owner, targetOnly: true);

    expect(find.text('Target rerouting permission'), findsOneWidget);
    expect(find.byType(ExperienceSegmentedControl<int>), findsNothing);
    expect(
        find.textContaining('rule or proxy group permissions may still apply'),
        findsOneWidget);
    expect(find.text('Revoked'), findsOneWidget);
    expect(find.text('Saved'), findsNothing);
    expect(find.textContaining(':8443'), findsNothing);
    expect(find.text('Revoke'), findsNothing);

    final choices = find.ancestor(
        of: find.byType(RadioListTile<String>),
        matching: find.byType(RadioGroup<String>));
    expect(t.widget<RadioGroup<String>>(choices).groupValue,
        'native-observation-a');
    await old.openGrantBoundaries(t);
    final within = find.byKey(const Key('grant-within'));
    final previewButton = find.byKey(const Key('grant-preview'));
    expect(t.widget<CheckboxListTile>(within).value, false);
    expect(t.widget<OutlinedButton>(previewButton).onPressed, isNull);
    expect(c.previews, 0);
    expect(c.prepares, 0);
    expect(c.sends, 0);

    await t.ensureVisible(within);
    await t.tap(within);
    await t.pumpAndSettle();
    await t.ensureVisible(previewButton);
    await t.tap(previewButton);
    await t.pumpAndSettle();
    expect(c.lastPreview!.target.target, enhancementCacheTarget(cacheTarget));
    expect(c.lastPreview!.target.observationRef, 'native-observation-a');
    expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  testWidgets(
      'a target switch closes its open review and clears its permission draft',
      (t) async {
    final client = TargetPageClient()..ambiguous = false;
    final owner = coordinator(client, CacheIntentStore());
    addTearDown(owner.dispose);
    await owner.refresh();
    await showTarget(t, client, owner, targetOnly: true);
    final quick = find.byKey(const Key('grant-quick-preview-fastest'));
    await t.ensureVisible(quick);
    await t.tap(quick);
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
    client.endpoint = cacheOtherTarget;
    await showTarget(t, client, owner, targetOnly: true);
    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    final preset =
        t.widget<Semantics>(find.byKey(const Key('grant-preset-boost')));
    expect(preset.properties.selected, isFalse);
    expect(client.sends, 0);
  });

  testWidgets(
      'retargeting while a revoke is pending prevents dispatch for the old target',
      (t) async {
    final client = TargetPageClient();
    final slot = savedSlot(record('target'), 'active');
    client.savedSlots.add(slot);
    final owner = coordinator(client, CacheIntentStore());
    addTearDown(owner.dispose);
    await owner.refresh();
    await showTarget(t, client, owner, targetOnly: true);
    final gate = client.beforeGrantPersistence = Completer<void>();
    await t.tap(find.text('Revoke'));
    await t.pump();
    expect(client.prepares, 1);
    client.endpoint = cacheOtherTarget;
    await showTarget(t, client, owner, targetOnly: true);
    gate.complete();
    await t.pumpAndSettle();
    expect(client.sends, 0);
    expect(slot.desiredState, 'active');
    expect(find.text('Permission revoked.'), findsNothing);
    expect(find.text('Revoke'), findsNothing);
  });

  testWidgets('map editor revokes only the exact target’s saved permission',
      (t) async {
    final c = TargetPageClient();
    final store = CacheIntentStore();
    final owner = coordinator(c, store);
    addTearDown(owner.dispose);
    final group = record('group')..recordId = 'egrp:broader';
    final exact = record('target');
    c.savedSlots.addAll([
      savedSlot(group, 'active'),
      savedSlot(exact, 'active'),
    ]);
    await owner.refresh();
    await showTarget(t, c, owner, targetOnly: true);

    final choices = find.ancestor(
        of: find.byType(RadioListTile<String>).first,
        matching: find.byType(RadioGroup<String>));
    expect(t.widget<RadioGroup<String>>(choices).groupValue, isNull);
    final revoke = find.text('Revoke');
    expect(revoke, findsOneWidget);
    await t.tap(revoke);
    await t.pumpAndSettle();

    expect(c.prepares, 1);
    expect(c.sends, 1);
    expect(
        c.lastPreparedCommand!.revokeEnhancementGrant.recordId, exact.recordId);
    expect(c.savedSlots.first.desiredState, 'active');
    expect(find.text('Revoked'), findsOneWidget);
    expect(find.text('Revoke'), findsNothing);
  });

  testWidgets(
      'exact-target presets track individual edits and require Preview then Confirm',
      (t) async {
    final store = CacheIntentStore();
    final client = SavedTargetJourneyClient()
      ..ambiguous = false
      ..includeAlternateGroup = true
      ..store = store;
    final owner = coordinator(client, store);
    addTearDown(owner.dispose);
    await owner.refresh();
    await showTarget(t, client, owner, targetOnly: true);

    Finder keyed(String key) => find.byKey(Key(key));
    Finder permission(String title) => find.ancestor(
          of: find.text(title),
          matching: find.byType(CheckboxListTile),
        );
    bool checked(Finder finder) => t.widget<CheckboxListTile>(finder).value!;
    bool selected(String preset) =>
        t.widget<Semantics>(keyed('grant-preset-$preset')).properties.selected!;
    Future<void> tap(Finder finder) async {
      await t.ensureVisible(finder);
      await t.tap(finder);
      await t.pumpAndSettle();
    }

    final within = keyed('grant-within');
    final probe = keyed('grant-active-probe');
    final hedge = keyed('grant-hedge');
    final toDirect = permission('Separately allow proxy → DIRECT');
    final toProxy = permission('Separately allow DIRECT → proxy');
    final otherGroup = permission('ALT');
    final preview = keyed('grant-preview');
    final confirm = keyed('grant-confirm');

    expect(selected('custom'), isFalse);
    expect(t.widget<OutlinedButton>(preview).onPressed, isNull);
    await tap(keyed('grant-preset-custom'));
    expect(t.widget<CheckboxListTile>(within).focusNode!.hasFocus, isTrue);
    expect(checked(within), isFalse);
    await tap(keyed('grant-preset-safe'));
    expect(selected('safe'), isTrue);
    await tap(keyed('grant-preset-custom'));
    expect(checked(within), isTrue);
    for (final checkbox in [probe, hedge, toDirect, toProxy]) {
      expect(checked(checkbox), isFalse);
    }
    expect(t.widget<CheckboxListTile>(toProxy).onChanged, isNull);
    await tap(probe);
    await tap(toDirect);
    await tap(find.text('Separately allow other groups'));
    await tap(otherGroup);
    expect(checked(otherGroup), isTrue);
    await tap(keyed('grant-preset-boost'));
    expect(selected('boost'), isTrue);
    await tap(keyed('grant-preset-custom'));
    expect(checked(within), isTrue);
    expect(checked(probe), isFalse);
    expect(checked(hedge), isTrue);
    expect(checked(toDirect), isTrue);
    expect(checked(toProxy), isFalse);
    await tap(hedge);
    expect(selected('custom'), isTrue);
    expect(checked(hedge), isFalse);
    await tap(hedge);
    expect(selected('boost'), isTrue);

    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expect(client.previews, 0);
    expect(client.prepares, 0);
    expect(client.sends, 0);
    expect(store.creates, 0);
    await tap(preview);
    final request = client.lastPreview!;
    expect(request.target.target, enhancementCacheTarget(cacheTarget));
    expect(request.permissions.withinOriginalGroup, isTrue);
    expect(request.permissions.activeProbe, isFalse);
    expect(request.permissions.hedge, isTrue);
    expect(request.permissions.proxyToDirect, isTrue);
    expect(request.permissions.directToProxy, isFalse);
    expect(request.permissions.otherGroupNames, isEmpty);
    expect(find.text('Background comparison · Not allowed'), findsOneWidget);
    expect(find.textContaining('Only the winner carries application data.'),
        findsOneWidget);
    expect(client.previews, 1);
    expect(client.prepares, 0);
    expect(client.sends, 0);
    expect(store.creates, 0);

    await tap(confirm);
    expect(client.sends, 1);
    expect(store.creates, 1);
    final saved = client.persistedBeforeSend!.enhancementGrantConfirm.reviewed;
    expect(saved.permissions.activeProbe, isFalse);
    expect(saved.permissions.hedge, isTrue);
  });

  testWidgets('safe preset clears remembered cross-group choices in the editor',
      (t) async {
    final client = TargetPageClient()..includeAlternateGroup = true;
    final owner = coordinator(client, CacheIntentStore());
    addTearDown(owner.dispose);
    await owner.refresh();
    await showTarget(t, client, owner);

    await t.tap(find.byType(RadioListTile<String>).first);
    await t.pumpAndSettle();
    await old.openGrantBoundaries(t);
    await t.tap(find.text('Separately allow other groups'));
    await t.pumpAndSettle();
    await t.tap(find.text('ALT'));
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Refresh'));
    await t.pumpAndSettle();
    final draft = find.byKey(const Key('grant-other-group-draft'));
    expect(draft, findsOneWidget);
    await t.tap(find.byType(RadioListTile<String>).first);
    await t.pumpAndSettle();
    final safe = find.byKey(const Key('grant-preset-safe'));
    await t.tap(safe);
    await t.pumpAndSettle();
    expect(t.widget<Semantics>(safe).properties.selected, isTrue);
    expect(draft, findsNothing);
    expect(client.previews, 0);
    expect(client.sends, 0);
  });
  testWidgets(
      'exact target ordinary journey reviews actual match then saves durable permission, not target success',
      (t) async {
    final c = SavedTargetJourneyClient(), store = CacheIntentStore();
    c.store = store;
    final owner = coordinator(c, store);
    await owner.refresh();
    await showTarget(t, c, owner);
    await t.tap(find.byType(RadioListTile<String>).at(1));
    await t.pumpAndSettle();
    await old.openGrantBoundaries(t);
    await t.ensureVisible(find.byKey(const Key('grant-within')));
    await t.tap(find.byKey(const Key('grant-within')));
    await t.pumpAndSettle();
    await t.ensureVisible(find.byKey(const Key('grant-preview')));
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(c.lastPreview!.target.observationRef, 'native-observation-b');
    expect(c.lastPreview!.target.target, enhancementCacheTarget(cacheTarget));
    expect(c.lastPreview!.hasRule(), false);
    expect(c.prepares, 0);
    await t.ensureVisible(find.byKey(const Key('grant-confirm')));
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pumpAndSettle();
    expect(c.sends, 1);
    final persisted = c.persistedBeforeSend!.enhancementGrantConfirm;
    expect(persisted.reviewed.scope.target.rule.bindingOrdinal, 1);
    expect(persisted.reviewed.scope.target.value, cacheTarget.value);
    expect(persisted.command, c.sent!.command.confirmEnhancementGrant);
    expect(persisted.mutationRef, c.sent!.handle.toProto());
    expect(c.committed!.mutation.ref, persisted.mutationRef);
    expect(c.committed!.mutation.state,
        common.MutationState.MUTATION_STATE_COMMITTED);
    expect(c.committed!.result.desiredState, 'active');
    expect(store.creates, 1);
    expect(store.deletes, 1);
    expect(owner.pending, isNull);
    expect(store.snapshot.intent, isNull);
    expect(owner.canCreate, true);
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(find.byKey(const Key('grant-save-outcome')), findsOneWidget);
    expect(
        find.textContaining(
            'Check Access to see whether a new connection used it.'),
        findsOneWidget);
    await t.tap(find.byKey(const Key('grant-save-done')));
    await t.pumpAndSettle();
    final details = find.text('All permission details');
    await t.scrollUntilVisible(details, 160,
        scrollable: find.byType(Scrollable).first);
    expect(find.text('Saved'), findsOneWidget);
    expect(find.textContaining('Saved state: Authorized'), findsNothing);
    await t.tap(details);
    await t.pumpAndSettle();
    expect(find.textContaining('Saved state: Authorized'), findsOneWidget);
    final savedCard = find.ancestor(
        of: find.textContaining('Saved state: Authorized'),
        matching: find.byType(RoutingPanel));
    expect(savedCard, findsOneWidget);
    expect(
        find.descendant(
            of: savedCard,
            matching: find.textContaining(
                'Permission saved. Check Access to see whether a new connection used it.')),
        findsOneWidget);
    expect(
        find.descendant(
            of: savedCard,
            matching: find.text(
                '${cacheTarget.value}:${cacheTarget.port} · TCP · Any IP family')),
        findsOneWidget);
    expect(c.sends, 1);
    expect(c.queries, 0);
    await t.pumpWidget(const SizedBox());
    owner.dispose();
  });
  testWidgets(
      'no actual match never probes, guesses port or offers usable Preview',
      (t) async {
    final c = TargetPageClient()..available = false, store = CacheIntentStore();
    final owner = coordinator(c, store);
    await owner.refresh();
    await showTarget(t, c, owner);
    expect(find.textContaining('No reviewable actual match'), findsOneWidget);
    expect(c.previews, 0);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    await t.pumpWidget(const SizedBox());
    owner.dispose();
  });
  testWidgets('changed actual original rule in Preview cannot become a Confirm',
      (t) async {
    final c = TargetPageClient()..wrongMatch = true, store = CacheIntentStore();
    final owner = coordinator(c, store);
    await owner.refresh();
    await showTarget(t, c, owner);
    await t.tap(find.byType(RadioListTile<String>).first);
    await t.pumpAndSettle();
    await old.openGrantBoundaries(t);
    await t.ensureVisible(find.byKey(const Key('grant-within')));
    await t.tap(find.byKey(const Key('grant-within')));
    await t.pumpAndSettle();
    await t.ensureVisible(find.byKey(const Key('grant-preview')));
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    await t.pumpWidget(const SizedBox());
    owner.dispose();
  });
  testWidgets(
      'TARGET other-group and DIRECT permissions are independent and explicitly reviewed',
      (t) async {
    final c = TargetPageClient()..includeAlternateGroup = true;
    final store = CacheIntentStore();
    final owner = coordinator(c, store);
    await owner.refresh();
    await showTarget(t, c, owner);
    await t.tap(find.byType(RadioListTile<String>).first);
    await t.pumpAndSettle();
    await old.openGrantBoundaries(t);
    final expansion = find.text('Separately allow other groups');
    await t.ensureVisible(expansion);
    await t.tap(expansion);
    await t.pumpAndSettle();
    await t.ensureVisible(find.text('ALT'));
    await t.tap(find.text('ALT'));
    await t.pumpAndSettle();
    await t.ensureVisible(find.byKey(const Key('grant-preview')));
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    final p = c.lastPreview!.permissions;
    expect(p.otherGroupNames, ['ALT']);
    expect(p.withinOriginalGroup, false);
    expect(p.proxyToDirect, false);
    expect(p.directToProxy, false);
    expect(p.activeProbe, false);
    expect(p.hedge, false);
    expect(find.textContaining('rule and group permissions are not combined'),
        findsOneWidget);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    await t.pumpWidget(const SizedBox());
    owner.dispose();
  });
  testWidgets(
      'target occurrence expiry invalidates held review without any reread, probe or send',
      (t) async {
    final c = TargetPageClient();
    final store = CacheIntentStore();
    final owner = coordinator(c, store);
    await owner.refresh();
    var now = cacheNow;
    await showTarget(t, c, owner, nowMs: () => now);
    await t.tap(find.byType(RadioListTile<String>).first);
    await t.pumpAndSettle();
    await old.openGrantBoundaries(t);
    await t.ensureVisible(find.byKey(const Key('grant-within')));
    await t.tap(find.byKey(const Key('grant-within')));
    await t.pumpAndSettle();
    await t.ensureVisible(find.byKey(const Key('grant-preview')));
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    final reads = c.choiceReads;
    now += 30001;
    await t.pump(const Duration(seconds: 31));
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(c.choiceReads, reads);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    await t.pumpWidget(const SizedBox());
    owner.dispose();
  });
  testWidgets(
      'retained target expiry is independent of the later review deadline',
      (t) async {
    final c = TargetPageClient()..targetDeadlineUnixMs = cacheNow + 1000;
    final owner = coordinator(c, CacheIntentStore());
    await owner.refresh();
    var now = cacheNow;
    await showTarget(t, c, owner, nowMs: () => now);
    await t.tap(find.byType(RadioListTile<String>).first);
    await t.pumpAndSettle();
    await old.openGrantBoundaries(t);
    await t.ensureVisible(find.byKey(const Key('grant-within')));
    await t.tap(find.byKey(const Key('grant-within')));
    await t.pump();
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    await old.closeReview(t);
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(c.previews, 1);
    final reads = c.choiceReads;
    now +=
        1001; // The review still has almost29 seconds; its target has expired.
    await t.pump(const Duration(milliseconds: 1001));
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(find.byKey(const Key('grant-snapshot-stale')), findsOneWidget);
    expect(c.previews, 1);
    expect(c.choiceReads, reads);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    await t.pumpWidget(const SizedBox());
    owner.dispose();
  });
  test(
      'review expiry while persisting blocks Confirm but keeps exact saved metadata for Query only',
      () async {
    final c = TargetPageClient();
    final store = CacheIntentStore();
    final owner = coordinator(c, store);
    await owner.refresh();
    var now = cacheNow;
    store.afterCreate = () {
      now += 30001;
    };
    final reviewed = review('target');
    await expectLater(
        owner.changeEnhancementGrant(confirmation(reviewed),
            reviewed: reviewed,
            profileDisplayName: 'Original',
            canSendReviewed: () => now < reviewed.validUntilUnixMs.toInt()),
        throwsA(anything));
    expect(c.sends, 0);
    expect(store.snapshot.intent!.enhancementGrantScope.target.value,
        cacheTarget.value);
    expect(owner.locallyUnsent, true);
    owner.dispose();
  });
}
