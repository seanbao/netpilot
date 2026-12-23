import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:fixnum/fixnum.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/enhancement_grants_page.dart';
import 'package:netpilot/rules/ordinary_traffic_scope.dart';
import 'support/tunnel_status_fixtures.dart';
import 'support/enhancement_cache_fixtures.dart' show CacheIntentStore;
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/target_verification_models.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/design/netpilot_haptics.dart';

class _SaveHaptics extends NetPilotHaptics {
  int confirmations = 0;
  @override
  Future<void> mediumImpact() async {
    confirmations++;
  }
}

String h([String c = 'a']) => 'sha256:${c * 64}';
common.StateVersion version() =>
    common.StateVersion(lineage: 's1:${'a' * 32}', generation: Int64(1));

// UI/transport fixtures only; never source, native execution or Android proof.
class Grants implements EnhancementGrantClientPort {
  int previews = 0, prepares = 0, sends = 0, queries = 0, choiceReads = 0;
  bool pending = false;
  bool saved = false;
  String savedState = 'active';
  String savedSourceProfile = 'p';
  Object? choiceError;
  Object? previewError;
  Completer<void>? choiceGate;
  Completer<void>? previewGate;
  Completer<void>? sendGate;
  Completer<void>? queryGate;
  common.MutationState queryState = common.MutationState.MUTATION_STATE_UNKNOWN;
  int staleChoiceFailures = 0;
  int stalePreviewFailures = 0;
  int Function()? actualCoreGeneration;
  VoidCallback? onVersionConflict;
  void Function(int readCount)? afterChoiceRead;
  String? refreshedCatalogIdentity;
  String? refreshedGroupSelection;
  String groupName = 'Proxy';
  bool includeOtherGroup = false;
  final additionalGroupNames = <String>[];
  String otherGroupSelection = 'first';
  int? reviewDeadlineUnixMs;
  String reviewId = 'egrp1:${'a' * 32}';
  String reviewSha256 = h();
  final choiceGenerations = <int>[];
  final previewGenerations = <int>[];
  final previewFrozenInputs = <bool>[];
  pb.ReadEnhancementGrantChoicesResponse? lastChoices;
  pb.EnhancementGrantReview? lastReview;
  pb.ExecuteRequest? lastPreparedCommand;
  pb.PreviewEnhancementGrantRequest? lastPreview;
  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String p) async =>
      pb.ReadEnhancementGrantsResponse(
          profileId: p,
          sourceStateVersion: version(),
          configurationRevision: h(),
          collectionRevision: h(),
          slots: saved
              ? [
                  pb.EnhancementGrantSlot(
                      profileId: p,
                      desiredState: savedState,
                      revision: Int64(1),
                      slotRevision: h(),
                      record: pb.EnhancementGrantRecord(
                          recordId: 'egr1:${'b' * 32}',
                          revision: Int64(1),
                          identitySha256: h(),
                          source: pb.EnhancementGrantSource(
                              profileId: savedSourceProfile,
                              contentSha256: h('c'),
                              configurationRevision: h('d')),
                          permissions: pb.EnhancementGrantPermissions(
                              withinOriginalGroup: true,
                              directToProxy: false,
                              proxyToDirect: false,
                              activeProbe: false,
                              hedge: false),
                          scope: pb.EnhancementGrantScope(
                              group: pb.EnhancementGrantGroupBinding(
                                  name: 'Proxy',
                                  semanticSha256: h(),
                                  memberSetSha256: h()))))
                ]
              : []);
  @override
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
      pb.ReadEnhancementGrantChoicesRequest r) async {
    choiceReads++;
    if (choiceGate != null) await choiceGate!.future;
    choiceGenerations.add(r.expectedStateVersion.generation.toInt());
    if (choiceError != null) throw choiceError!;
    if (staleChoiceFailures > 0) {
      staleChoiceFailures--;
      throw const NetPilotControlV1Exception('source generation advanced',
          code: common.ErrorCode.ERROR_CODE_CONFLICT);
    }
    final choiceCount =
        1 + (includeOtherGroup ? 1 : 0) + additionalGroupNames.length;
    final result = pb.ReadEnhancementGrantChoicesResponse(
        profileId: r.profileId,
        sourceStateVersion: r.expectedStateVersion.deepCopy(),
        configurationRevision: h(),
        catalogIdentitySha256:
            choiceReads > 1 ? refreshedCatalogIdentity ?? h() : h(),
        kind: r.kind,
        totalChoices: choiceCount,
        nextOffset: choiceCount,
        groups: [
          pb.EnhancementGrantGroupChoice(
              name: groupName,
              kind: 'Selector',
              strategy: 'select',
              selectionMode: 'manual',
              rawSelected: choiceReads > 1
                  ? refreshedGroupSelection ?? 'first'
                  : 'first',
              effectiveMemberCount: 2),
          if (includeOtherGroup)
            pb.EnhancementGrantGroupChoice(
                name: 'Other',
                kind: 'Selector',
                strategy: 'select',
                selectionMode: 'manual',
                rawSelected: otherGroupSelection,
                effectiveMemberCount: 2),
          for (final name in additionalGroupNames)
            pb.EnhancementGrantGroupChoice(
                name: name,
                kind: 'Selector',
                strategy: 'select',
                selectionMode: 'manual',
                rawSelected: 'first',
                effectiveMemberCount: 2)
        ]);
    afterChoiceRead?.call(choiceReads);
    lastChoices = result;
    return result;
  }

  @override
  Future<pb.EnhancementGrantReview> preview(
      pb.PreviewEnhancementGrantRequest r) async {
    previews++;
    lastPreview = r.deepCopy();
    previewGenerations.add(r.expectedStateVersion.generation.toInt());
    previewFrozenInputs.add(r.isFrozen);
    await previewGate?.future;
    final actual = actualCoreGeneration?.call();
    if (actual != null &&
        (r.expectedStateVersion.lineage != version().lineage ||
            r.expectedStateVersion.generation != Int64(actual))) {
      onVersionConflict?.call();
      throw const NetPilotControlV1Exception('actual Core version differs',
          code: common.ErrorCode.ERROR_CODE_CONFLICT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);
    }
    if (stalePreviewFailures > 0) {
      stalePreviewFailures--;
      if (includeOtherGroup) otherGroupSelection = 'replacement';
      throw const NetPilotControlV1Exception('review source advanced',
          code: common.ErrorCode.ERROR_CODE_CONFLICT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);
    }
    if (previewError != null) throw previewError!;
    final reviewed = pb.EnhancementGrantReview(
        profileId: 'p',
        reviewId: reviewId,
        reviewSha256: reviewSha256,
        collectionRevision: h(),
        slotRevision: h(),
        scopeSha256: h(),
        configurationRevision: h(),
        validUntilUnixMs: Int64(reviewDeadlineUnixMs ??
            DateTime.now().millisecondsSinceEpoch + 30000),
        scope: pb.EnhancementGrantScope(
            group: pb.EnhancementGrantGroupBinding(
                name: r.hasGroup() ? r.group.groupName : 'Proxy',
                semanticSha256: h(),
                memberSetSha256: h())),
        permissions: pb.EnhancementGrantPermissions(
            withinOriginalGroup: r.permissions.withinOriginalGroup,
            directToProxy: r.permissions.directToProxy,
            proxyToDirect: r.permissions.proxyToDirect,
            activeProbe: r.permissions.activeProbe,
            backgroundHandshake:
                r.permissions.backgroundHandshake ? true : null,
            hedge: r.permissions.hedge,
            otherGroups: r.permissions.otherGroupNames.map((name) =>
                pb.EnhancementGrantGroupBinding(
                    name: name, semanticSha256: h(), memberSetSha256: h()))),
        originalGroup: pb.EnhancementGrantGroupChoice(
            name: r.hasGroup() ? r.group.groupName : 'Proxy',
            effectiveMemberCount: 2));
    lastReview = reviewed;
    return reviewed;
  }

  @override
  PreparedEnhancementGrantMutation prepare(pb.ExecuteRequest r) {
    prepares++;
    lastPreparedCommand = r.deepCopy();
    final now = DateTime.now().millisecondsSinceEpoch;
    return PreparedEnhancementGrantMutation(
        r,
        NetPilotMutationHandle(common.MutationRef(
            logicalId: 'm1:$now:${now + 600000}:${'a' * 32}',
            operation: enhancementGrantMutationOperation(r),
            payloadFingerprint: enhancementGrantMutationFingerprint(r),
            createdUnixMs: Int64(now),
            expiresUnixMs: Int64(now + 600000))));
  }

  @override
  Future<pb.EnhancementGrantMutationResponse> send(
      PreparedEnhancementGrantMutation p,
      {required Future<void> Function() persistBeforeSend}) async {
    await persistBeforeSend();
    sends++;
    await sendGate?.future;
    if (pending) throw StateError('reply lost');
    saved = true;
    savedState = p.command.hasRevokeEnhancementGrant() ? 'revoked' : 'active';
    return pb.EnhancementGrantMutationResponse(
        mutation: common.MutationReceipt(
            ref: p.handle.toProto(),
            state: common.MutationState.MUTATION_STATE_COMMITTED,
            stateVersion: version(),
            terminalUnixMs: Int64(DateTime.now().millisecondsSinceEpoch)),
        result: pb.EnhancementGrantMutationResult(
            profileId: 'p',
            recordId: 'egr1:${'b' * 32}',
            revision: Int64(1),
            recordSha256: h(),
            slotRevision: h(),
            collectionEpoch: Int64(1),
            desiredState: savedState));
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedEnhancementGrantMutation p) async {
    queries++;
    await queryGate?.future;
    if (queryState == common.MutationState.MUTATION_STATE_COMMITTED) {
      saved = true;
    }
    return pb.QueryMutationResponse(
        receipt:
            common.MutationReceipt(ref: p.handle.toProto(), state: queryState));
  }
}

class _OverlappingGrants extends Grants {
  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String p) async {
    final response = await super.read(p);
    final group = response.slots.single
      ..scopeSha256 = h('1')
      ..record.origin = 'explicit_review_confirm'
      ..record.source.configurationRevision = response.configurationRevision;
    final rule = group.deepCopy()
      ..scopeSha256 = h('2')
      ..record.recordId = 'egr1:${'c' * 32}'
      ..record.scope = pb.EnhancementGrantScope(
          rule: pb.EnhancementGrantRuleBinding(
              kind: 'MATCH',
              originalAdapter: 'Proxy',
              originalAdapterType: 'group',
              originalGroup: group.record.scope.group.deepCopy()));
    return response..slots.insert(0, rule);
  }
}

class _PagedGrants extends Grants {
  final offsets = <int>[];

  @override
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
      pb.ReadEnhancementGrantChoicesRequest request) async {
    offsets.add(request.offset);
    final response = await super.choices(request);
    final page =
        response.groups.skip(request.offset).take(request.limit).toList();
    return response
      ..groups.clear()
      ..groups.addAll(page)
      ..nextOffset = request.offset + page.length;
  }
}

RuntimeConfigView config({int generation = 1, String? revision}) =>
    RuntimeConfigView(
        profileId: 'p',
        stateVersion: CoreStateVersionView(
            lineage: 's1:${'a' * 32}', generation: generation),
        configurationRevision: revision ?? h(),
        runtimePolicy: RuntimePolicyView(
            enabled: false,
            candidatePaths: const [],
            strategy: 'balanced',
            logLevel: 'error',
            cacheTtlSeconds: 604800,
            suspectThreshold: 2,
            probeTimeoutMs: 5000,
            probeExpected: 'auto',
            bandwidthBytes: 524288),
        availablePaths: const [],
        ruleOverlays: const [],
        decisionCache: const [],
        observations: const [],
        observationTotal: 0,
        metricSamples: const [],
        metricSampleTotal: 0);

class DeleteFailingGrantIntentStore extends CacheIntentStore {
  bool failDelete = true;
  @override
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView expected) async {
    if (failDelete) throw StateError('local pending delete unavailable');
    return super.delete(expected);
  }
}

class ReadFailingGrantIntentStore extends CacheIntentStore {
  @override
  Future<TargetOperationIntentSnapshotView> read() async =>
      throw StateError('pending operation read unavailable');
}

class UnknownPriorVerification extends Fake
    implements TargetVerificationClientPort {
  final queries = <TargetVerificationCommandView>[];
  @override
  Future<TargetVerificationReceiptView> query(
      TargetVerificationCommandView command) async {
    queries.add(command);
    return TargetVerificationReceiptView(pb.VerifyRuntimeTargetResponse(
        ticket: command.facts.ticket,
        disposition: 'not_found',
        reasonCode: 'verification_unknown',
        manualScope: 'manual_target_no_app_identity'));
  }
}

CacheIntentStore priorVerificationStore([CacheIntentStore? store]) {
  final request = pb.RequestEnvelope()
    ..mergeFromProto3Json(jsonDecode(File(
            '../../contracts/netpilot/v1/testdata/verify_runtime_target/begin.request.json')
        .readAsStringSync()));
  final begin = request.execute.verifyRuntimeTarget.begin.deepCopy()
    ..profileId = 'previous-profile';
  begin.target.value = 'flash.sec.miui.com';
  final intent = PendingTargetOperationView.verification(
      command: TargetVerificationCommandView(begin),
      createdUnixMs: 1735689600000,
      intentId: 'toi1_${'b' * 32}',
      profileDisplayName: 'Previous YAML');
  return (store ?? CacheIntentStore())
    ..snapshot = TargetOperationIntentSnapshotView(
        pb.TargetOperationIntentSnapshot(
            revision: 'pti1_${'d' * 32}', intent: intent.facts));
}

TunnelStatusView grantAuthorityTunnel({
  String? ownerEpoch,
  String? artifactSha256,
  int sessionGeneration = 1,
  int sessionRevision = 1,
  int observedAt = 1,
  ScopedEnhancementExecutionStatusView? scoped,
}) =>
    tunnelStatusFixture(
        state: TunnelLifecycleStateView.running,
        profileId: 'p',
        session: TunnelSessionCursorView(
            opaqueId: 'grant-test-session',
            generation: sessionGeneration,
            revision: sessionRevision,
            updatedAt: observedAt),
        observedAt: observedAt,
        monitor: RuntimeMonitorStatusView(
            connectionState: RuntimeMonitorConnectionStateView.connected,
            scopedEnhancement: scoped,
            routeAuthoritySource: RouteAuthoritySourceView(
                ownerEpoch: ownerEpoch ?? 'rm1:${'a' * 32}:1',
                artifactSha256: artifactSha256 ?? h(),
                profileId: 'p')));

/// The same synchronous snapshot projection wired by HomePagePresenter.
/// isCurrent deliberately remains true while this source changes.
class GrantSourceAuthority extends ChangeNotifier {
  RuntimeConfigView runtimeConfig = config();
  TunnelStatusView tunnel = grantAuthorityTunnel();
  String profileContentSha256 = h();
  bool stopInProgress = false;
  bool authorityReady = true;
  int sourceReads = 0;

  EnhancementGrantAuthorityToken? get token =>
      EnhancementGrantAuthorityToken.fromSnapshot(
          profileId: 'p',
          profileContentSha256: profileContentSha256,
          config: runtimeConfig,
          tunnel: tunnel,
          authorityReady: authorityReady,
          stopInProgress: stopInProgress);

  void publish() => notifyListeners();
}

Future<void> show(WidgetTester t, Grants client,
    {bool ordinaryTraffic = false,
    NetPilotHaptics haptics = const NetPilotHaptics(),
    String? restoreGrantSha256,
    VoidCallback? onOrdinarySetupFinished,
    String? currentPolicyName,
    String? currentPolicyId,
    VoidCallback? onOpenRoutingPolicy,
    VoidCallback? onOpenAppScope,
    bool settle = true,
    String sourceProfile = 'p',
    bool Function()? current,
    int Function()? configGeneration,
    int Function()? nowMs,
    CacheIntentStore? intentStore,
    TargetVerificationClientPort? verificationClient,
    Listenable? authority,
    GrantSourceAuthority? sourceAuthority,
    ConnectionControlsBuilder? connectionControlsBuilder,
    AppLanguage language = AppLanguage.zh,
    Size viewport = const Size(1100, 1800),
    ThemeData? theme,
    double textScale = 1,
    ScopedEnhancementExecutionStatusView? scoped}) async {
  t.view.physicalSize = viewport;
  t.view.devicePixelRatio = 1;
  addTearDown(t.view.resetPhysicalSize);
  addTearDown(t.view.resetDevicePixelRatio);
  final operations = TargetOperationCoordinator(
      store: intentStore ?? CacheIntentStore(),
      clearClient: null,
      verificationClient: verificationClient,
      enhancementGrantClient: client);
  await operations.refresh();
  addTearDown(operations.dispose);
  await t.pumpWidget(AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          debugShowCheckedModeBanner: false,
          theme: theme,
          builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context)
                    .copyWith(textScaler: TextScaler.linear(textScale)),
                child: child!,
              ),
          home: EnhancementGrantsPage(
              haptics: haptics,
              ordinaryTraffic: ordinaryTraffic,
              restoreGrantSha256: restoreGrantSha256,
              onOrdinarySetupFinished: onOrdinarySetupFinished,
              currentPolicyName: currentPolicyName,
              currentPolicyId: currentPolicyId,
              onOpenRoutingPolicy: onOpenRoutingPolicy,
              onOpenAppScope: onOpenAppScope,
              client: client,
              operations: operations,
              profileId: 'p',
              profileName: 'Personal YAML',
              isCurrent: current ?? () => true,
              nowMs: nowMs,
              authority: sourceAuthority ?? authority,
              observedRuntime: sourceAuthority?.tunnel.runtime,
              authorityToken:
                  sourceAuthority == null ? null : () => sourceAuthority.token,
              connectionControlsBuilder: connectionControlsBuilder,
              loadSource: () async {
                if (sourceAuthority != null) {
                  sourceAuthority.sourceReads++;
                  return (
                    config: sourceAuthority.runtimeConfig,
                    tunnel: sourceAuthority.tunnel
                  );
                }
                return (
                  config: config(generation: configGeneration?.call() ?? 1),
                  tunnel: tunnelStatusFixture(
                      state: TunnelLifecycleStateView.running,
                      profileId: 'p',
                      monitor: RuntimeMonitorStatusView(
                          connectionState:
                              RuntimeMonitorConnectionStateView.connected,
                          scopedEnhancement: scoped,
                          routeAuthoritySource: RouteAuthoritySourceView(
                              ownerEpoch: 'rm1:${'a' * 32}:1',
                              artifactSha256: h(),
                              profileId: sourceProfile)))
                );
              }))));
  if (settle) await t.pumpAndSettle();
}

Future<void> openGrantBoundaries(WidgetTester t) async {
  final custom = find.byKey(const Key('grant-preset-custom'));
  await t.scrollUntilVisible(custom, 160,
      scrollable: find.byType(Scrollable).first);
  await Scrollable.ensureVisible(t.element(custom), alignment: .5);
  await t.pumpAndSettle();
  await t.tap(custom);
  await t.pumpAndSettle();
}

Future<void> review(WidgetTester t) async {
  final groupChoice = find.byWidgetPredicate(
      (w) => w is RadioListTile<String> && w.value == 'Proxy');
  final editorScroll = find.byType(Scrollable).first;
  final position = t.state<ScrollableState>(editorScroll).position;
  await t.scrollUntilVisible(
      groupChoice, (position.viewportDimension / 2).clamp(32, 200).toDouble(),
      scrollable: editorScroll);
  // Long translated copy can leave only the radio's leading edge visible.
  // Scroll the complete choice into the actual editor viewport before tapping.
  await Scrollable.ensureVisible(t.element(groupChoice), alignment: .5);
  await t.pumpAndSettle();
  expectInViewport(t, groupChoice);
  await t.tap(groupChoice);
  await t.pump();
  await openGrantBoundaries(t);
  final within = find.byKey(const Key('grant-within'));
  await t.scrollUntilVisible(within, 300,
      scrollable: find.byType(Scrollable).first);
  await Scrollable.ensureVisible(t.element(within), alignment: .5);
  await t.pumpAndSettle();
  expectInViewport(t, within);
  if (!t.widget<CheckboxListTile>(within).value!) {
    await t.tap(within);
  }
  await t.pump();
  await t.scrollUntilVisible(find.byKey(const Key('grant-preview')), 300,
      scrollable: find.byType(Scrollable).first);
  await t.tap(find.byKey(const Key('grant-preview')));
  await t.pumpAndSettle();
}

Future<void> selectOriginalAndOtherGroup(WidgetTester t) async {
  final original = find.byWidgetPredicate(
      (w) => w is RadioListTile<String> && w.value == 'Proxy');
  await t.scrollUntilVisible(original, 300,
      scrollable: find.byType(Scrollable).first);
  await Scrollable.ensureVisible(t.element(original), alignment: .5);
  await t.pumpAndSettle();
  await t.tap(original);
  await t.pump();
  await openGrantBoundaries(t);
  final expand = find.text('单独允许使用其他组');
  await t.scrollUntilVisible(expand, 300,
      scrollable: find.byType(Scrollable).first);
  await Scrollable.ensureVisible(t.element(expand), alignment: .5);
  await t.pumpAndSettle();
  expectInViewport(t, expand);
  await t.tap(expand);
  await t.pumpAndSettle();
  final other = find.byWidgetPredicate((w) =>
      w is CheckboxListTile &&
      w.title is Text &&
      (w.title! as Text).data == 'Other');
  await t.scrollUntilVisible(other, 300,
      scrollable: find.byType(Scrollable).first);
  await Scrollable.ensureVisible(t.element(other), alignment: .5);
  await t.pumpAndSettle();
  expectInViewport(t, other);
  await t.tap(other);
  await t.pump();
}

Future<void> closeReview(WidgetTester t) async {
  await t.tap(find.byKey(const Key('grant-review-close')));
  await t.pumpAndSettle();
}

void expectInViewport(WidgetTester t, Finder finder) {
  expect(finder.hitTestable(), findsOneWidget);
  final rect = t.getRect(finder);
  final size = t.view.physicalSize / t.view.devicePixelRatio;
  expect(rect.top, greaterThanOrEqualTo(0));
  expect(rect.bottom, lessThanOrEqualTo(size.height));
  expect(rect.left, greaterThanOrEqualTo(0));
  expect(rect.right, lessThanOrEqualTo(size.width));
}

ScopedEnhancementExecutionStatusView status(int until,
        {bool udpEnabled = false, bool udpSniffBlocked = false}) =>
    ScopedEnhancementExecutionStatusView(
        installed: true,
        current: true,
        scopeCount: 1,
        ownerEpoch: 'rm1:${'a' * 32}:1',
        artifactSha256: h(),
        validUntilUnixMs: until,
        tcpOnly: !udpEnabled,
        udpEnabled: udpEnabled,
        udpSniffBlocked: udpSniffBlocked);

void main() {
  test('only an active matching group can remain after rule revocation',
      () async {
    final saved = await (_OverlappingGrants()..saved = true).read('p');
    final id = saved.slots.first.record.recordId;
    expect(rulesWithSavedGroup(saved, 100), {id});
    for (final change in <void Function(pb.EnhancementGrantSlot)>[
      (s) => s.desiredState = 'revoked',
      (s) => s.desiredState = 'needs_review',
      (s) => s.record.expiresAtUnixMs = Int64(100),
      (s) => s.record.origin = 'implicit_legacy',
      (s) => s.profileId = 'other',
      (s) => s.record.source.profileId = 'other',
      (s) => s.record.source.configurationRevision = h('4'),
      (s) => s.record.source.contentSha256 = h('5'),
      (s) => s.record.scope.group.name = 'Other',
      (s) => s.record.scope.group.memberSetSha256 = h('6'),
      (s) => s.record.scope.group.semanticSha256 = h('7'),
    ]) {
      final changed = saved.deepCopy();
      change(changed.slots.last);
      expect(rulesWithSavedGroup(changed, 100), isEmpty);
    }
    final revoked = saved.deepCopy()..slots.first.desiredState = 'revoked';
    expect(rulesWithSavedGroup(revoked, 100), isEmpty);
    expect(rulesWithSavedGroup(saved, 100), {id});
  });
  for (final language in AppLanguage.values) {
    testWidgets(
        'overlapping rule and selector explain priority in ${language.name}',
        (t) async {
      final client = _OverlappingGrants()..saved = true;
      await show(t, client, language: language, viewport: const Size(856, 605));
      final priority = find.byKey(const Key('grant-scope-priority'));
      await t.ensureVisible(priority);
      await t.pumpAndSettle();
      expect(
          t.widget<Text>(priority).data,
          contains(language == AppLanguage.zh
              ? '规则优先于策略组，权限不叠加'
              : 'rule takes priority over its group'));
      final stillApplies = find.textContaining(language == AppLanguage.zh
          ? '「Proxy」的组授权仍保留'
          : '“Proxy” group permission will remain');
      await t.ensureVisible(stillApplies);
      await t.pumpAndSettle();
      expect(stillApplies, findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '如需新增或修改授权'
              : 'Choose actions to add or edit'),
          findsOneWidget);
      expect(client.sends, 0);
      expect(t.takeException(), isNull);
    });
  }

  testWidgets(
      'the full height of a wide custom permission card opens the editor',
      (t) async {
    final client = Grants();
    await show(t, client);
    final custom = find.byKey(const Key('grant-preset-custom'));
    final preview = find.byKey(const Key('grant-quick-preview-safe'));
    expect(t.getBottomLeft(custom).dy, closeTo(t.getBottomLeft(preview).dy, 1));
    await t.tapAt(t.getRect(custom).bottomCenter - const Offset(0, 12));
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-within')), findsOneWidget);
    expect(client.sends, 0);
  });

  testWidgets(
      'closing a quick preset preview restores focus to its selected card',
      (t) async {
    final client = Grants();
    await show(t, client);
    final preview = find.byKey(const Key('grant-quick-preview-safe'));
    await t.ensureVisible(preview);
    await t.tap(preview);
    await t.pumpAndSettle();
    final close = find.byKey(const Key('grant-review-close'));
    expect(close, findsOneWidget);
    await t.tap(close);
    await t.pumpAndSettle();
    final card = find.byKey(const Key('grant-preset-safe'));
    final focus = t
        .widget<InkWell>(
            find.descendant(of: card, matching: find.byType(InkWell)))
        .focusNode!;
    expect(focus.hasPrimaryFocus, isTrue);
    expect(t.widget<Semantics>(card).properties.selected, isTrue);
    expect(client.sends, 0);
  });
  for (final language in AppLanguage.values) {
    final zh = language == AppLanguage.zh;
    for (final viewport in [const Size(360, 640), const Size(760, 900)]) {
      for (final scale in [1.2, 1.3]) {
        testWidgets(
            'sample rollover keeps the editor and one tap refreshes only an expired preview in ${language.name} at $viewport, ${scale}x',
            (t) async {
          const scope = '日常代理';
          var now = 1800000000000;
          final c = Grants()..additionalGroupNames.add(scope);
          final store = CacheIntentStore();
          final authority = GrantSourceAuthority();
          addTearDown(authority.dispose);
          void renewSource() => authority.tunnel =
              grantAuthorityTunnel(scoped: status(now + 30000));
          renewSource();
          await show(t, c,
              nowMs: () => now,
              sourceAuthority: authority,
              intentStore: store,
              language: language,
              viewport: viewport,
              textScale: scale,
              theme: NetPilotTheme.data());
          final preview = find.byKey(const Key('grant-preview'));
          final confirm = find.byKey(const Key('grant-confirm'));
          final sheet = find.byKey(const Key('grant-review-sheet'));
          final refreshPreview = find.byKey(const Key('grant-refresh-preview'));

          await t.tap(find.text(zh ? '更换策略组' : 'Change proxy group'));
          await t.pumpAndSettle();
          final choice = find.widgetWithText(RadioListTile<String>, scope);
          await t.ensureVisible(choice);
          await t.pumpAndSettle();
          await t.tap(choice);
          await t.pumpAndSettle();
          final safe = find.byKey(const Key('grant-preset-safe'));
          await t.ensureVisible(safe);
          await t.pumpAndSettle();
          await t.tap(safe);
          await t.pumpAndSettle();
          expect(c.previews, 0);

          now += 30000;
          await t.pump(const Duration(seconds: 30));
          expect(authority.sourceReads, 1);
          expect(c.choiceReads, 1);
          expect(c.previews, 0);
          expectInViewport(t, preview);
          expect(t.getSize(preview).height, greaterThanOrEqualTo(48));
          expect(t.widget<OutlinedButton>(preview).onPressed, isNotNull);
          expect(find.text(zh ? '预览授权范围' : 'Preview permission scope'),
              findsOneWidget);
          expect(find.byKey(const Key('grant-snapshot-stale')), findsNothing);
          expect(t.widget<Semantics>(safe).properties.selected, isTrue);
          expect(
              t
                  .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
                  .groupValue,
              scope);
          expect(find.byKey(const Key('grant-choices-status')), findsNothing);
          expect(find.byKey(const Key('grant-preview-reason')), findsNothing);
          expect(t.takeException(), isNull);

          renewSource();
          c.reviewDeadlineUnixMs = now + 30000;
          await t.tap(preview);
          await t.pumpAndSettle();
          expect(authority.sourceReads, 2);
          expect(c.choiceReads, 2);
          expect(c.previews, 1);
          expect(c.lastPreview!.group.groupName, scope);
          expect(c.lastPreview!.permissions.withinOriginalGroup, isTrue);
          expectInViewport(t, sheet);
          expectInViewport(t, confirm);
          expect(t.getSize(confirm).height, greaterThanOrEqualTo(48));
          final route = ModalRoute.of(t.element(sheet));
          final previousConfirm = t.widget<FilledButton>(confirm).onPressed!;
          final deadline = find.byKey(const Key('grant-review-deadline'));
          final firstDeadline = t.widget<Text>(deadline).data;
          expect([c.prepares, c.sends, store.creates], [0, 0, 0]);

          now += 30000;
          await t.pump(const Duration(seconds: 30));
          expect(ModalRoute.of(t.element(sheet)), same(route));
          expect(confirm, findsNothing);
          expectInViewport(t, refreshPreview);
          expect(t.getSize(refreshPreview).height, greaterThanOrEqualTo(48));
          expect(find.text(zh ? '重新预览' : 'Review again'), findsOneWidget);
          expect(
              find.text(zh
                  ? '已保留选择。请重新预览后确认。'
                  : 'Choices kept. Review again before confirming.'),
              findsOneWidget);
          expect(c.choiceReads, 2);
          expect(c.previews, 1);
          expect(t.takeException(), isNull);

          renewSource();
          final gate = Completer<void>();
          c
            ..previewGate = gate
            ..reviewId = 'egrp1:${'b' * 32}'
            ..reviewSha256 = h('b')
            ..reviewDeadlineUnixMs = now + 30000;
          await t.tap(refreshPreview);
          await t.pump();
          expect(confirm, findsNothing);
          expect(t.widget<FilledButton>(refreshPreview).onPressed, isNull);
          expect(ModalRoute.of(t.element(sheet)), same(route));
          expect(c.choiceReads, 3);
          expect(c.previews, 2);
          expect([c.prepares, c.sends, store.creates], [0, 0, 0]);
          gate.complete();
          await t.pumpAndSettle();
          expect(ModalRoute.of(t.element(sheet)), same(route));
          expect(refreshPreview, findsNothing);
          expect(find.byKey(const Key('grant-review-invalid')), findsNothing);
          expect(t.widget<Text>(deadline).data, isNot(firstDeadline));
          expect(c.lastPreview!.group.groupName, scope);
          expectInViewport(t, confirm);
          previousConfirm();
          await t.pump();
          expect([c.prepares, c.sends, store.creates], [0, 0, 0]);
          await t.tap(confirm);
          await t.pumpAndSettle();
          expect([c.prepares, c.sends, store.creates], [1, 1, 1]);
          final confirmation = c.lastPreparedCommand!.confirmEnhancementGrant;
          expect(confirmation.reviewId, c.reviewId);
          expect(confirmation.reviewSha256, c.reviewSha256);
          expect(t.takeException(), isNull);
        });
      }
    }
  }

  testWidgets(
      '17 seconds of runtime validity never lock a saved profile or its suggested group',
      (t) async {
    var now = 1800000000000;
    final c = Grants()
      ..saved = true
      ..groupName = '日常代理';
    final authority = GrantSourceAuthority()
      ..tunnel = grantAuthorityTunnel(scoped: status(now + 17000));
    addTearDown(authority.dispose);
    await show(t, c,
        nowMs: () => now,
        sourceAuthority: authority,
        viewport: const Size(860, 609),
        theme: NetPilotTheme.data());
    final safe = find.byKey(const Key('grant-preset-safe'));
    expect(find.text('已授权'), findsOneWidget);
    expect(find.byKey(const Key('grant-status-deadline')), findsNothing);
    await t.scrollUntilVisible(safe, 180,
        scrollable: find.byType(Scrollable).first);
    await t.ensureVisible(safe);
    await t.pumpAndSettle();
    final y = t.getTopLeft(safe).dy;
    now += 45000;
    await t.pump(const Duration(seconds: 45));
    await t.pumpAndSettle();
    expect(t.getTopLeft(safe).dy, closeTo(y, 1));
    expect(find.text('上次记录 · 仅 TCP'), findsOneWidget);
    expect(find.byKey(const Key('grant-snapshot-stale')), findsNothing);
    expect(t.widget<Semantics>(safe).properties.enabled, isTrue);
    expect([authority.sourceReads, c.choiceReads, c.previews, c.sends],
        [1, 1, 0, 0]);
    await t.tap(safe);
    await t.pumpAndSettle();
    expect(t.widget<Semantics>(safe).properties.selected, isTrue);
    c.reviewDeadlineUnixMs = now + 30000;
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
    expect([authority.sourceReads, c.choiceReads, c.previews, c.sends],
        [2, 2, 1, 0]);
    expect(c.lastPreview!.group.groupName, '日常代理');
    expect(t.takeException(), isNull);
  });

  testWidgets('a changed group behind the same name requires a new selection',
      (t) async {
    var now = 1800000000000;
    final c = Grants()..refreshedGroupSelection = 'different';
    await show(t, c, nowMs: () => now, scoped: status(now + 17000));
    await t.tap(find.byKey(const Key('grant-preset-safe')));
    await t.pumpAndSettle();
    now += 18000;
    await t.pump(const Duration(seconds: 18));
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(find.text('原选范围已变化，请重新选择。'), findsOneWidget);
    expect([c.choiceReads, c.previews, c.prepares, c.sends], [2, 0, 0, 0]);
  });

  testWidgets(
      'runtime rollover while preview is pending keeps the original response and deadline',
      (t) async {
    var now = 1800000000000;
    final gate = Completer<void>();
    final c = Grants()
      ..previewGate = gate
      ..reviewDeadlineUnixMs = now + 24000;
    await show(t, c, nowMs: () => now, scoped: status(now + 17000));
    await t.tap(find.byKey(const Key('grant-preset-safe')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pump();
    now += 18000;
    await t.pump(const Duration(seconds: 18));
    gate.complete();
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
    expect([c.choiceReads, c.previews, c.sends], [1, 1, 0]);
    now += 6000;
    await t.pump(const Duration(seconds: 6));
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(find.byKey(const Key('grant-refresh-preview')), findsOneWidget);
    expect([c.choiceReads, c.previews, c.sends], [1, 1, 0]);
  });

  testWidgets(
      'manual scope refresh restores a draft and clears a removed group',
      (t) async {
    const scope = '日常代理';
    var now = 1800000000000;
    final c = Grants()..groupName = scope;
    final authority = GrantSourceAuthority();
    addTearDown(authority.dispose);
    void renewSource() =>
        authority.tunnel = grantAuthorityTunnel(scoped: status(now + 30000));
    renewSource();
    await show(t, c,
        nowMs: () => now,
        sourceAuthority: authority,
        theme: NetPilotTheme.data());
    await t.tap(find.byKey(const Key('grant-preset-safe')));
    await t.pumpAndSettle();
    final selection = find.byType(RadioGroup<String>);
    final preview = find.byKey(const Key('grant-preview'));
    final refresh = find.byTooltip('刷新');
    Future<void> refreshExpiredScope() async {
      now += 30000;
      await t.pump(const Duration(seconds: 30));
      expect(find.byKey(const Key('grant-snapshot-stale')), findsNothing);
      await t.ensureVisible(refresh);
      await t.pumpAndSettle();
      expectInViewport(t, refresh);
      renewSource();
      await t.tap(refresh);
      await t.pumpAndSettle();
    }

    await refreshExpiredScope();
    expect(t.widget<RadioGroup<String>>(selection).groupValue, scope);
    expect(t.widget<OutlinedButton>(preview).onPressed, isNotNull);
    expect(c.choiceReads, 2);
    expect(c.previews, 0);

    c.groupName = 'Replacement';
    await refreshExpiredScope();
    expect(t.widget<RadioGroup<String>>(selection).groupValue, isNull);
    expect(find.text('原选范围已变化，请重新选择。'), findsOneWidget);
    expect(t.widget<OutlinedButton>(preview).onPressed, isNull);
    expect(c.choiceReads, 3);
    expect([c.previews, c.prepares, c.sends], [0, 0, 0]);
    expect(t.takeException(), isNull);
  });

  testWidgets(
      'manual refresh rebinds a selected group that moved to a later page',
      (t) async {
    const scope = '日常代理';
    final c = _PagedGrants()
      ..additionalGroupNames.addAll(List.generate(70, (i) => 'Group $i'))
      ..additionalGroupNames.insert(32, scope);
    await show(t, c, language: AppLanguage.en);
    await t.tap(find.text('Next page'));
    await t.pumpAndSettle();
    final daily = find.widgetWithText(RadioListTile<String>, scope);
    await t.ensureVisible(daily);
    await t.tap(daily);
    await t.pumpAndSettle();
    c.additionalGroupNames
      ..remove(scope)
      ..insert(66, scope);
    await t.ensureVisible(find.byTooltip('Refresh'));
    await t.tap(find.byTooltip('Refresh'));
    await t.pumpAndSettle();
    expect(c.offsets, [0, 32, 0, 32, 64]);
    expect(
        t
            .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
            .groupValue,
        scope);
    expect([c.previews, c.prepares, c.sends], [0, 0, 0]);
  });

  testWidgets('missing draft reads at most eight extra catalog pages',
      (t) async {
    final c = _PagedGrants()
      ..additionalGroupNames.addAll(List.generate(400, (i) => 'Group $i'));
    await show(t, c, language: AppLanguage.en);
    await t.tap(find.text('Next page'));
    await t.pumpAndSettle();
    final item = find.widgetWithText(RadioListTile<String>, 'Group 33');
    await t.ensureVisible(item);
    await t.tap(item);
    await t.pumpAndSettle();
    c.additionalGroupNames.remove('Group 33');
    c.offsets.clear();
    await t.ensureVisible(find.byTooltip('Refresh'));
    await t.tap(find.byTooltip('Refresh'));
    await t.pumpAndSettle();
    expect(c.offsets, [for (var page = 0; page <= 8; page++) page * 32]);
    expect(find.text('The previous scope changed. Choose a scope again.'),
        findsOneWidget);
    expect([c.previews, c.prepares, c.sends], [0, 0, 0]);
  });

  for (final backDuringPreview in [false, true]) {
    testWidgets('back cancels slow review refresh (preview=$backDuringPreview)',
        (t) async {
      var now = 1800000000000;
      final c = Grants()..reviewDeadlineUnixMs = now + 30000;
      final authority = GrantSourceAuthority();
      addTearDown(authority.dispose);
      void renew() =>
          authority.tunnel = grantAuthorityTunnel(scoped: status(now + 30000));
      renew();
      await show(t, c, nowMs: () => now, sourceAuthority: authority);
      await t.tap(find.byKey(const Key('grant-preset-safe')));
      await t.pumpAndSettle();
      await t.tap(find.byKey(const Key('grant-preview')));
      await t.pumpAndSettle();
      now += 30000;
      await t.pump(const Duration(seconds: 30));
      renew();
      c.reviewDeadlineUnixMs = now + 30000;
      final gate = Completer<void>();
      if (backDuringPreview) {
        c.previewGate = gate;
      } else {
        c.choiceGate = gate;
      }
      final refresh = find.byKey(const Key('grant-refresh-preview'));
      await t.ensureVisible(refresh);
      await t.tap(refresh);
      await t.pump();
      if (backDuringPreview) {
        await t.binding.handlePopRoute();
      } else {
        await t.tap(find.byKey(const Key('grant-review-close')));
      }
      await t.pumpAndSettle();
      final sheet = find.byKey(const Key('grant-review-sheet'));
      expect(sheet, findsNothing);
      gate.complete();
      await t.pumpAndSettle();
      expect(sheet, findsNothing);
      expect(c.previews, backDuringPreview ? 2 : 1);
      expect([c.prepares, c.sends], [0, 0]);
      expect(t.takeException(), isNull);
    });
  }

  testWidgets(
      'losing VPN authority during refresh retires the automatic preview',
      (t) async {
    var now = 1800000000000;
    final c = Grants();
    final authority = GrantSourceAuthority();
    addTearDown(authority.dispose);
    authority.tunnel = grantAuthorityTunnel(scoped: status(now + 30000));
    await show(t, c, nowMs: () => now, sourceAuthority: authority);
    await t.tap(find.byKey(const Key('grant-preset-safe')));
    await t.pumpAndSettle();
    now += 30000;
    await t.pump(const Duration(seconds: 30));
    expect(find.text('预览授权范围'), findsOneWidget);
    authority.tunnel = grantAuthorityTunnel(scoped: status(now + 30000));
    c.afterChoiceRead = (_) {
      authority.stopInProgress = true;
      authority.publish();
    };
    final preview = find.byKey(const Key('grant-preview'));
    await t.tap(preview);
    await t.pumpAndSettle();
    expect(c.choiceReads, 2);
    expect(t.widget<OutlinedButton>(preview).onPressed, isNull);
    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expect([c.previews, c.prepares, c.sends], [0, 0, 0]);
  });

  for (final change in [
    'unchanged',
    'removed',
    'changed descriptor',
    'new group'
  ]) {
    testWidgets('aged cross-group selections with $change catalog', (t) async {
      var now = 1800000000000;
      final c = Grants()
        ..includeOtherGroup = true
        ..additionalGroupNames.add('Backup');
      final authority = GrantSourceAuthority();
      addTearDown(authority.dispose);
      authority.tunnel = grantAuthorityTunnel(scoped: status(now + 30000));
      await show(t, c, nowMs: () => now, sourceAuthority: authority);
      await selectOriginalAndOtherGroup(t);
      Finder group(String name) => find.widgetWithText(CheckboxListTile, name);
      await t.ensureVisible(group('Backup'));
      await t.tap(group('Backup'));
      await t.pumpAndSettle();
      final within = find.byKey(const Key('grant-within'));
      await t.ensureVisible(within);
      await t.tap(within);
      await t.pumpAndSettle();
      now += 30000;
      await t.pump(const Duration(seconds: 30));
      authority.tunnel = grantAuthorityTunnel(scoped: status(now + 30000));
      c.reviewDeadlineUnixMs = now + 30000;
      switch (change) {
        case 'removed':
          c.includeOtherGroup = false;
        case 'changed descriptor':
          c.otherGroupSelection = 'replacement';
        case 'new group':
          c.additionalGroupNames.add('New');
      }
      await t.tap(find.byKey(const Key('grant-preview')));
      await t.pumpAndSettle();
      expect(c.choiceReads, 2);
      if (change == 'unchanged') {
        expect(c.previews, 1);
        expect(c.lastPreview!.permissions.otherGroupNames, ['Backup', 'Other']);
        expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
      } else {
        expect(c.previews, 0);
        expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
        expectInViewport(t, find.byKey(const Key('grant-other-group-review')));
        expect(
            t
                .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
                .groupValue,
            'Proxy');
        expect(t.widget<CheckboxListTile>(group('Backup')).value, isFalse);
        if (change == 'removed') {
          expect(group('Other'), findsNothing);
        } else {
          expect(t.widget<CheckboxListTile>(group('Other')).value, isFalse);
        }
        final draft = find.byKey(const Key('grant-other-group-draft'));
        expect(t.widget<Text>(draft).data, contains('Backup, Other'));
        expect(t.widget<Text>(draft).data, contains('请从当前列表重新勾选'));
      }
      expect(c.prepares, 0);
      expect(c.sends, 0);
      expect(t.takeException(), isNull);
    });
  }

  for (final (udp, sniffBlocked, language) in [
    (true, false, AppLanguage.zh),
    (true, true, AppLanguage.en),
    (false, true, AppLanguage.en),
  ]) {
    testWidgets(
        'grant context reports UDP $udp and recognition limit $sniffBlocked in ${language.name}',
        (tester) async {
      const now = 1800000000000;
      await show(tester, Grants(),
          nowMs: () => now,
          language: language,
          scoped: status(now + 60000,
              udpEnabled: udp, udpSniffBlocked: sniffBlocked));
      final label = language == AppLanguage.zh
          ? '已加载 · TCP 与 UDP/QUIC'
          : udp
              ? 'Loaded · TCP & UDP/QUIC'
              : 'Loaded · TCP only';
      expect(find.text(label), findsOneWidget);
      final snapshot =
          tester.widget<Text>(find.byKey(const Key('grant-context-snapshot')));
      expect(snapshot.data, contains(udp ? 'UDP/QUIC' : 'TCP only'));
      expect(
          find.text(
              'Target identification is limited for some UDP/QUIC traffic.'),
          sniffBlocked ? findsOneWidget : findsNothing);
      expect(tester.takeException(), isNull);
    });
  }
  for (final nativeContext in ['expired', 'unknown']) {
    testWidgets(
        '$nativeContext Native context still permits one exact saved-record revoke',
        (t) async {
      final c = Grants()..saved = true;
      final original = await c.read('p');
      final originalSlot = original.slots.single;
      final store = CacheIntentStore();
      pb.TargetOperationIntent? persisted;
      store.afterCreate = () {
        persisted = store.snapshot.facts.intent.deepCopy();
      };
      var now = 1000000;
      final authority =
          nativeContext == 'unknown' ? GrantSourceAuthority() : null;
      if (authority != null) addTearDown(authority.dispose);
      await show(t, c,
          intentStore: store,
          sourceAuthority: authority,
          nowMs: () => now,
          scoped: status(now + 2000),
          viewport: const Size(393, 851));

      if (authority != null) {
        authority.authorityReady = false;
        authority.publish();
        await t.pump();
      } else {
        now += 2100;
        await t.pump(const Duration(milliseconds: 2100));
      }
      expect(find.byKey(const Key('grant-snapshot-stale')),
          authority == null ? findsNothing : findsOneWidget);
      expect(c.choiceReads, 1);
      expect(c.previews, 0);
      expect(c.prepares, 0);
      expect(c.sends, 0);
      final revoke = find.widgetWithText(TextButton, '撤销');
      await t.scrollUntilVisible(revoke, 200,
          scrollable: find.byType(Scrollable).first);
      await Scrollable.ensureVisible(t.element(revoke), alignment: .5);
      await t.pumpAndSettle();
      expectInViewport(t, revoke);
      expect(t.widget<TextButton>(revoke).onPressed, isNotNull);
      await t.tap(revoke);
      await t.pumpAndSettle();

      expect(c.previews, 0);
      expect(c.prepares, 1);
      expect(c.sends, 1);
      expect(c.queries, 0);
      expect(store.creates, 1);
      expect(store.deletes, 1);
      expect(store.snapshot.intent, isNull);
      expect(persisted, isNotNull);
      expect(persisted!.hasEnhancementGrantRevoke(), true);
      expect(persisted!.hasEnhancementGrantConfirm(), false);
      final intent = persisted!.enhancementGrantRevoke;
      expect(intent.command.profileId, original.profileId);
      expect(intent.command.recordId, originalSlot.record.recordId);
      expect(
          intent.command.expectedRecordRevision, originalSlot.record.revision);
      expect(intent.command.expectedRecordSha256,
          originalSlot.record.identitySha256);
      expect(intent.command.expectedCollectionRevision,
          original.collectionRevision);
      expect(intent.command.expectedSlotRevision, originalSlot.slotRevision);
      expect(intent.reviewedRecord.writeToBuffer(),
          originalSlot.record.writeToBuffer());
      expect((await c.read('p')).slots.single.desiredState, 'revoked');
      expect(find.text('授权已撤销。'), findsOneWidget);
      expect(t.takeException(), isNull);
    });
  }

  testWidgets('unknown prior operation cannot be replaced by a saved revoke',
      (t) async {
    final c = Grants()..saved = true;
    final store = priorVerificationStore();
    final before = store.snapshot.facts.writeToBuffer();
    final verification = UnknownPriorVerification();
    await show(t, c,
        intentStore: store,
        verificationClient: verification,
        viewport: const Size(393, 851));
    final revoke = find.widgetWithText(TextButton, '撤销');
    await t.scrollUntilVisible(revoke, 200,
        scrollable: find.byType(Scrollable).first);
    await Scrollable.ensureVisible(t.element(revoke), alignment: .5);
    await t.pumpAndSettle();
    expectInViewport(t, revoke);
    expect(t.widget<TextButton>(revoke).onPressed, isNull);
    expect(verification.queries, hasLength(1));
    expect(c.previews, 0);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(c.queries, 0);
    expect(store.creates, 0);
    expect(store.deletes, 0);
    expect(store.snapshot.facts.writeToBuffer(), before);
    expect((await c.read('p')).slots.single.desiredState, 'active');
    expect(t.takeException(), isNull);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'grant technical fields are fixed bounded paths only in ${language.name}',
        (t) async {
      const safe =
          'read_enhancement_grant_choices.catalog_reference.state_version';
      const unknown =
          'read_enhancement_grant_choices.private_profile_identifier';
      final tooLong = 'preview_enhancement_grant.${'private' * 32}';
      final c = Grants()
        ..choiceError = NetPilotControlV1Exception.withFieldViolations(
            'enhancement grant references changed or review expired; read and review again',
            code: common.ErrorCode.ERROR_CODE_CONFLICT,
            origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
            fieldViolations: {
              safe: 'PRIVATE_DESCRIPTION_URL_DO_NOT_DISPLAY',
              unknown: 'PRIVATE_PERMISSION_DATA_DO_NOT_DISPLAY',
              tooLong: 'PRIVATE_NATIVE_CONTENT_DO_NOT_DISPLAY',
              'preview_enhancement_grant.私有字段': 'PRIVATE_VALUE',
              'https://private.invalid/profile': 'PRIVATE_URL',
            });
      await show(t, c, language: language);
      final normal =
          t.widget<Text>(find.byKey(const Key('grant-preview-error'))).data!;
      expect(
          normal,
          contains(language == AppLanguage.zh
              ? '配置、连接或审阅已变化'
              : 'The configuration, connection or review changed'));
      expect(find.textContaining(safe), findsNothing);
      final readsBeforeDetails = c.choiceReads;
      await t.tap(find.byKey(const Key('grant-preview-error-details')));
      await t.pumpAndSettle();
      final fields = t
          .widget<SelectableText>(
              find.byKey(const Key('grant-error-technical-fields')))
          .data!;
      expect(fields, safe);
      expect(find.textContaining('PRIVATE_'), findsNothing);
      expect(find.textContaining(unknown), findsNothing);
      expect(find.textContaining(tooLong), findsNothing);
      expect(c.choiceReads, readsBeforeDetails);
      expect(c.previews, 0);
      expect(c.sends, 0);
    });

    testWidgets(
        'unknown grant technical fields are omitted in ${language.name}',
        (t) async {
      final c = Grants()
        ..choiceError = NetPilotControlV1Exception.withFieldViolations(
            'unchanged safe source message',
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
            fieldViolations: {
              'read_enhancement_grant_choices.private_input': 'PRIVATE_VALUE',
            });
      await show(t, c, language: language);
      await t.tap(find.byKey(const Key('grant-preview-error-details')));
      await t.pumpAndSettle();
      expect(
          find.byKey(const Key('grant-error-technical-fields')), findsNothing);
      expect(find.textContaining('PRIVATE_'), findsNothing);
      expect(find.textContaining('private_input'), findsNothing);
      final details = t
          .widget<SelectableText>(
              find.byKey(const Key('grant-error-technical-text')))
          .data!;
      expect(details, contains('unchanged safe source message'));
      expect(details, contains('ERROR_CODE_FAILED_PRECONDITION'));
      expect(details, contains('ERROR_ORIGIN_CORE'));
      expect(c.sends, 0);
    });

    for (final state in [
      ('active', '已授权', 'Authorized'),
      ('needs_review', '需重新审阅', 'Review required'),
      ('imported_pending_review', '导入后待审阅', 'Imported; review required'),
      ('revoked', '已撤销', 'Revoked'),
      ('expired', '已到期', 'Expired'),
      ('future_internal_state', '状态未知', 'Unknown state'),
    ]) {
      testWidgets(
          '${state.$1} saved state has a ${language.name} label without claiming execution',
          (t) async {
        final c = Grants()
          ..saved = true
          ..savedState = state.$1;
        final zh = language == AppLanguage.zh;
        await show(t, c, language: language, viewport: const Size(393, 851));
        final details = find.text(zh ? '全部权限明细' : 'All permission details');
        await t.scrollUntilVisible(details, 160,
            scrollable: find.byType(Scrollable).first);
        expect(find.text(zh ? '原组内' : 'Within original group'), findsOneWidget);
        expect(find.text(zh ? '并发尝试' : 'Parallel attempts'), findsNothing);
        await t.tap(details);
        await t.pumpAndSettle();
        for (final (label, allowed) in [
          (zh ? '原组内' : 'Within original group', true),
          (zh ? '跨组' : 'Across groups', false),
          (zh ? '直连→代理' : 'Direct → proxy', false),
          (zh ? '代理→直连' : 'Proxy → direct', false),
          (zh ? '后台比较线路' : 'Background comparison', false),
          (zh ? '并发尝试' : 'Parallel attempts', false),
        ]) {
          final value =
              allowed ? (zh ? '允许' : 'Allowed') : (zh ? '不允许' : 'Not allowed');
          expect(find.text('$label · $value'), findsOneWidget);
        }
        final savedCopy = AppStrings(language).savedReroutingPermission;
        final savedState = find.text([
          "${zh ? '保存状态' : 'Saved state'}: ${zh ? state.$2 : state.$3}",
          if (state.$1 == 'active') savedCopy,
        ].join('\n'));
        expect(find.textContaining(savedCopy),
            state.$1 == 'active' ? findsOneWidget : findsNothing);
        await t.scrollUntilVisible(savedState, 200,
            scrollable: find.byType(Scrollable).first);
        await Scrollable.ensureVisible(t.element(savedState), alignment: .5);
        await t.pumpAndSettle();
        expectInViewport(t, savedState);
        final caption = find.ancestor(
            of: savedState, matching: find.byType(ExperienceInfoStrip));
        expect(
            find.descendant(
                of: caption, matching: find.byIcon(Icons.info_outline_rounded)),
            findsOneWidget);
        if (state.$1 == 'active') {
          expect(find.text(zh ? '已授权' : 'Saved'), findsOneWidget);
        }
        final savedCard = find.ancestor(
            of: savedState, matching: find.byType(ExperienceSection));
        expect(
            find.descendant(
                of: savedCard, matching: find.textContaining(state.$1)),
            findsNothing);
        expect(
            find.text(zh ? '撤销' : 'Revoke'),
            state.$1 == 'revoked' || state.$1 == 'imported_pending_review'
                ? findsNothing
                : findsOneWidget);
        expect(
            find.text(zh ? '结束待审阅' : 'End pending review'),
            state.$1 == 'imported_pending_review'
                ? findsOneWidget
                : findsNothing);
        if (state.$1 == 'imported_pending_review') {
          expect(
              find.textContaining(zh
                  ? '本机待审阅记录不会执行'
                  : 'This local pending-review record does not execute'),
              findsOneWidget);
        }
        expect(c.previews, 0);
        expect(c.prepares, 0);
        expect(c.sends, 0);
        expect(t.takeException(), isNull);
      });
    }

    testWidgets(
      'explicitly ending imported review in ${language.name} preserves source CAS and later preview cancellation stays revoked',
      (t) async {
        final c = Grants()
          ..saved = true
          ..savedState = 'imported_pending_review'
          ..savedSourceProfile = 'original-imported-profile';
        final original = await c.read('p');
        final originalSlot = original.slots.single;
        final store = CacheIntentStore();
        pb.TargetOperationIntent? persisted;
        store.afterCreate = () {
          persisted = store.snapshot.facts.intent.deepCopy();
        };
        final zh = language == AppLanguage.zh;
        await show(t, c,
            language: language,
            intentStore: store,
            viewport: const Size(393, 851));
        final imported = find.text(zh ? '导入后待审阅' : 'Imported; review required');
        expect(imported, findsOneWidget);
        expect(c.previews, 0);
        expect(c.prepares, 0);
        expect(c.sends, 0);
        final revoke = find.widgetWithText(
            TextButton, zh ? '结束待审阅' : 'End pending review');
        await t.scrollUntilVisible(revoke, 200,
            scrollable: find.byType(Scrollable).first);
        // The action is below the translated disclosure. Complete the scroll
        // frame before checking its full hit-testable rectangle, as review() does.
        await Scrollable.ensureVisible(t.element(revoke), alignment: .5);
        await t.pumpAndSettle();
        expectInViewport(t, revoke);
        await t.tap(revoke);
        await t.pumpAndSettle();
        expect(
          find.byKey(const Key('grant-end-imported-dialog')),
          findsOneWidget,
        );
        expect(
          find.descendant(
              of: find.byKey(const Key('grant-end-imported-dialog')),
              matching: find.textContaining(zh
                  ? '来源配置的授权不受影响'
                  : 'permissions on the source configuration are unaffected')),
          findsOneWidget,
        );
        expect(
          find.descendant(
              of: find.byKey(const Key('grant-end-imported-dialog')),
              matching: find.textContaining(
                  zh ? '保留撤销历史' : 'retain the revocation history')),
          findsOneWidget,
        );
        expect(c.prepares, 0);
        expect(c.sends, 0);
        await t.tap(find.text(zh ? '取消' : 'Cancel'));
        await t.pumpAndSettle();
        expect(
          (await c.read('p')).slots.single.desiredState,
          'imported_pending_review',
        );
        expect(store.creates, 0);
        expect(c.sends, 0);
        await t.tap(revoke);
        await t.pumpAndSettle();
        await t.tap(find.byKey(const Key('grant-end-imported-confirm')));
        await t.pumpAndSettle();

        expect(c.previews, 0);
        expect(c.prepares, 1);
        expect(c.sends, 1);
        expect(c.queries, 0);
        expect(store.creates, 1);
        expect(store.deletes, 1);
        expect(store.snapshot.intent, isNull);
        expect(persisted, isNotNull);
        expect(persisted!.hasEnhancementGrantRevoke(), true);
        expect(persisted!.hasEnhancementGrantConfirm(), false);
        final intent = persisted!.enhancementGrantRevoke;
        expect(intent.command.profileId, 'p');
        expect(intent.command.recordId, originalSlot.record.recordId);
        expect(intent.command.expectedRecordRevision,
            originalSlot.record.revision);
        expect(intent.command.expectedRecordSha256,
            originalSlot.record.identitySha256);
        expect(intent.command.expectedSlotRevision, originalSlot.slotRevision);
        expect(intent.command.expectedCollectionRevision,
            original.collectionRevision);
        expect(intent.reviewedRecord.source.profileId,
            'original-imported-profile');
        expect(intent.reviewedRecord.writeToBuffer(),
            originalSlot.record.writeToBuffer());
        expect((await c.read('p')).slots.single.record.writeToBuffer(),
            originalSlot.record.writeToBuffer());
        expect(
            find.text(zh ? '授权已撤销。' : 'Permission revoked.'), findsOneWidget);
        final revokedState = find.text(zh ? '已撤销' : 'Revoked');
        // Ending collapses the pending disclosure; return to its saved-state
        // row to read the terminal status, without changing the viewport checks.
        await t.scrollUntilVisible(revokedState, -200,
            scrollable: find.byType(Scrollable).first);
        await t.pumpAndSettle();
        expect(revokedState, findsOneWidget);
        final allPermissions =
            find.text(zh ? '全部权限明细' : 'All permission details');
        await t.ensureVisible(allPermissions);
        await t.tap(allPermissions);
        await t.pumpAndSettle();

        expect(find.text(zh ? '保存状态: 已撤销' : 'Saved state: Revoked'),
            findsOneWidget);
        expect(
            find.textContaining(AppStrings(language).savedReroutingPermission),
            findsNothing);
        expect(find.textContaining('imported_pending_review'), findsNothing);
        expect(find.text(zh ? '撤销' : 'Revoke'), findsNothing);
        expect(find.text(zh ? '结束待审阅' : 'End pending review'), findsNothing);
        await review(t);
        expect(find.byKey(const Key('grant-review-sheet')), findsOneWidget);
        expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
        expect(find.byKey(const Key('grant-save-done')), findsNothing);
        expect(find.byKey(const Key('grant-save-outcome')), findsNothing);
        await closeReview(t);
        expect((await c.read('p')).slots.single.desiredState, 'revoked');
        expect(c.previews, 1);
        expect(c.prepares, 1);
        expect(c.sends, 1);
        expect(store.creates, 1);
        expect(t.takeException(), isNull);
      },
    );

    testWidgets(
      'imported review dialog rejects a replaced owner ${language.name}',
      (t) async {
        final c = Grants()
          ..saved = true
          ..savedState = 'imported_pending_review'
          ..savedSourceProfile = 'source-owner';
        final store = CacheIntentStore();
        var current = true;
        await show(
          t,
          c,
          language: language,
          intentStore: store,
          current: () => current,
        );
        final end = find.widgetWithText(
          TextButton,
          language == AppLanguage.zh ? '结束待审阅' : 'End pending review',
        );
        await t.ensureVisible(end);
        await t.tap(end);
        await t.pumpAndSettle();
        current = false;
        await t.tap(find.byKey(const Key('grant-end-imported-confirm')));
        await t.pumpAndSettle();
        expect(c.prepares, 0);
        expect(c.sends, 0);
        expect(store.creates, 0);
        expect(
          (await c.read('p')).slots.single.desiredState,
          'imported_pending_review',
        );
        expect(t.takeException(), isNull);
      },
    );

    testWidgets(
      'same-scope imported conflict explains explicit ending without mutating ${language.name}',
      (t) async {
        final c = Grants()
          ..saved = true
          ..savedState = 'imported_pending_review'
          ..savedSourceProfile = 'source-owner'
          ..previewError = const NetPilotControlV1Exception(
            'enhancement grant references changed or review expired; read and review again',
            code: common.ErrorCode.ERROR_CODE_CONFLICT,
            origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
          );
        final store = CacheIntentStore();
        await show(t, c, language: language, intentStore: store);
        await review(t);
        final message =
            t.widget<Text>(find.byKey(const Key('grant-preview-error'))).data!;
        expect(
          message,
          contains(
            language == AppLanguage.zh
                ? '先明确结束本配置'
                : 'explicitly end that local pending review first',
          ),
        );
        expect(
          message,
          contains(
            language == AppLanguage.zh
                ? '来源配置的授权不受影响'
                : 'source-configuration permissions are unaffected',
          ),
        );
        expect(c.previews, 1);
        expect(c.prepares, 0);
        expect(c.sends, 0);
        expect(store.creates, 0);
        expect(
          (await c.read('p')).slots.single.desiredState,
          'imported_pending_review',
        );
        expect(
          find.byKey(const Key('grant-end-imported-dialog')),
          findsNothing,
        );
        expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
        expect(t.takeException(), isNull);
      },
    );

    testWidgets(
        'source failure explains refresh in ${language.name} and keeps technical details and original intent separate',
        (t) async {
      const technical =
          'enhancement grant needs a current trusted native source';
      final c = Grants()
        ..choiceError = const NetPilotControlV1Exception(technical,
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);
      final store = priorVerificationStore();
      final original = store.snapshot.facts.writeToBuffer();
      final verification = UnknownPriorVerification();
      await show(t, c,
          language: language,
          intentStore: store,
          verificationClient: verification,
          viewport: const Size(393, 851));
      final message =
          t.widget<Text>(find.byKey(const Key('grant-preview-error'))).data!;
      expect(
          message,
          contains(language == AppLanguage.zh
              ? '当前连接的规则来源尚未确认'
              : 'The rule source for this connection is unconfirmed'));
      expect(
          message,
          contains(language == AppLanguage.zh
              ? '本次未保存或更改授权'
              : 'This did not save or change permission'));
      expect(find.textContaining(technical), findsNothing);
      expectInViewport(t, find.byKey(const Key('grant-preview')));
      await t.tap(find.byKey(const Key('grant-preview-error-details')));
      await t.pumpAndSettle();
      expect(find.byType(AlertDialog), findsOneWidget);
      expect(find.byKey(const Key('grant-error-details')), findsNothing);
      final details = t
          .widget<SelectableText>(
              find.byKey(const Key('grant-error-technical-text')))
          .data!;
      expect(details, contains(technical));
      expect(details, contains('ERROR_CODE_FAILED_PRECONDITION'));
      expect(details, contains('ERROR_ORIGIN_CORE'));
      expect(c.choiceReads, 2); // The existing bounded source reread only.
      expect(c.previews, 0);
      expect(c.prepares, 0);
      expect(c.sends, 0);
      expect(store.creates, 0);
      expect(store.deletes, 0);
      expect(store.snapshot.facts.writeToBuffer(), original);
      expect(t.takeException(), isNull);
    });

    testWidgets(
        'read-only preview transport failure in ${language.name} does not claim a sent operation',
        (t) async {
      const technical = 'native bridge transport disconnected';
      final c = Grants()
        ..previewError = const NetPilotControlV1Exception(technical,
            code: common.ErrorCode.ERROR_CODE_UNAVAILABLE,
            origin: common.ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
            retryable: true);
      await show(t, c, language: language, viewport: const Size(393, 851));
      await review(t);
      final message =
          t.widget<Text>(find.byKey(const Key('grant-preview-error'))).data!;
      expect(
          message,
          contains(language == AppLanguage.zh
              ? '与本机服务的通信暂时不可用'
              : 'Communication with the local service is unavailable'));
      expect(
          message,
          isNot(contains(language == AppLanguage.zh
              ? '结果待确认'
              : 'Outcome is unconfirmed')));
      expect(find.textContaining(technical), findsNothing);
      expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
      expectInViewport(t, find.byKey(const Key('grant-preview')));
      expect(c.choiceReads, 1);
      expect(c.previews, 1);
      expect(c.prepares, 0);
      expect(c.sends, 0);
      expect(c.queries, 0);
      expect(t.takeException(), isNull);
    });
  }
  testWidgets(
      'old unknown verification allows read-only preview but never save or changes to its exact record',
      (t) async {
    final c = Grants();
    final store = priorVerificationStore();
    final priorBytes = store.snapshot.facts.writeToBuffer();
    final prior = store.snapshot.intent!.verificationCommand;
    final verification = UnknownPriorVerification();
    await show(t, c,
        intentStore: store,
        verificationClient: verification,
        viewport: const Size(393, 851));
    await review(t);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(c.queries, 0);
    expect(store.creates, 0);
    expect(store.deletes, 0);
    expect(store.snapshot.facts.writeToBuffer(), priorBytes);
    expectInViewport(t, find.byKey(const Key('grant-review-save-blocked')));
    expect(find.textContaining('仅预览，尚未保存'), findsOneWidget);
    expectInViewport(t, find.byKey(const Key('grant-confirm')));
    expect(
        t
            .widget<FilledButton>(find.byKey(const Key('grant-confirm')))
            .onPressed,
        isNull);
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pump();
    expect(c.prepares, 0);
    expect(c.sends, 0);
    await t.tap(find.byKey(const Key('grant-review-query')));
    await t.pumpAndSettle();
    expect(verification.queries,
        hasLength(2)); // Initial recovery plus explicit query.
    expect(verification.queries.every((q) => q.facts == prior.facts), true);
    expect(store.snapshot.facts.writeToBuffer(), priorBytes);
    expect(store.snapshot.intent!.verificationCommand.deadlineUnixMs,
        prior.deadlineUnixMs);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(c.queries, 0);
    expect(store.creates, 0);
    expect(store.deletes, 0);
    expect(
        t
            .widget<FilledButton>(find.byKey(const Key('grant-confirm')))
            .onPressed,
        isNull);
    await closeReview(t);
    expect(
        t.widget<CheckboxListTile>(find.byKey(const Key('grant-within'))).value,
        true);
    expect(t.takeException(), isNull);
  });
  testWidgets(
      'Stop invalidates read-only pending preview while original query and record remain',
      (t) async {
    final c = Grants();
    final store = priorVerificationStore();
    final priorBytes = store.snapshot.facts.writeToBuffer();
    final verification = UnknownPriorVerification();
    final authority = GrantSourceAuthority();
    addTearDown(authority.dispose);
    await show(t, c,
        intentStore: store,
        verificationClient: verification,
        sourceAuthority: authority,
        current: () => true,
        viewport: const Size(393, 851),
        connectionControlsBuilder: (context,
                {required bool localOperationInProgress,
                required bool compact}) =>
            OutlinedButton(
                key: const Key('grant-test-stop'),
                onPressed: () {
                  authority.stopInProgress = true;
                  authority.publish();
                },
                child: const Text('断开连接')));
    await review(t);
    expectInViewport(t, find.byKey(const Key('grant-test-stop')).last);
    await t.tap(find.byKey(const Key('grant-test-stop')).last);
    await t.pump();
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expectInViewport(t, find.byKey(const Key('grant-review-invalid')));
    expectInViewport(t, find.byKey(const Key('grant-review-query')));
    await t.tap(find.byKey(const Key('grant-review-query')));
    await t.pumpAndSettle();
    expect(verification.queries, hasLength(2));
    expect(store.snapshot.facts.writeToBuffer(), priorBytes);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(store.creates, 0);
    expect(store.deletes, 0);
    expect(authority.sourceReads, 1);
    expect(c.choiceReads, 1);
  });
  testWidgets('owner replacement invalidates read-only pending preview',
      (t) async {
    final c = Grants();
    final store = priorVerificationStore();
    final priorBytes = store.snapshot.facts.writeToBuffer();
    final authority = GrantSourceAuthority();
    addTearDown(authority.dispose);
    await show(t, c,
        intentStore: store,
        verificationClient: UnknownPriorVerification(),
        sourceAuthority: authority,
        current: () => true);
    await review(t);
    authority.tunnel = grantAuthorityTunnel(ownerEpoch: 'rm1:${'b' * 32}:2');
    authority.publish();
    await t.pump();
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(find.byKey(const Key('grant-review-invalid')), findsOneWidget);
    expect(store.snapshot.facts.writeToBuffer(), priorBytes);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(store.creates, 0);
    expect(store.deletes, 0);
    expect(authority.sourceReads, 1);
  });
  testWidgets('expired read-only review retains the exact pending record',
      (t) async {
    var now = 1800000000000;
    final c = Grants()..reviewDeadlineUnixMs = now + 5000;
    final store = priorVerificationStore();
    final priorBytes = store.snapshot.facts.writeToBuffer();
    await show(t, c,
        intentStore: store,
        verificationClient: UnknownPriorVerification(),
        nowMs: () => now,
        scoped: status(now + 50000));
    await review(t);
    now += 5001;
    await t.pump(const Duration(milliseconds: 5001));
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(find.byKey(const Key('grant-review-invalid')), findsOneWidget);
    expect(find.byKey(const Key('grant-review-query')), findsOneWidget);
    expect(store.snapshot.facts.writeToBuffer(), priorBytes);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(store.creates, 0);
    expect(store.deletes, 0);
  });
  testWidgets('failed source refresh with old pending cannot reuse the review',
      (t) async {
    final c = Grants();
    final store = priorVerificationStore();
    final priorBytes = store.snapshot.facts.writeToBuffer();
    await show(t, c,
        intentStore: store, verificationClient: UnknownPriorVerification());
    await review(t);
    await closeReview(t);
    c.staleChoiceFailures = 3;
    await t.ensureVisible(find.byTooltip('刷新'));
    await t.tap(find.byTooltip('刷新'));
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-error')), findsOneWidget);
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(
        t
            .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
            .onPressed,
        isNull);
    expect(store.snapshot.facts.writeToBuffer(), priorBytes);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(store.creates, 0);
    expect(store.deletes, 0);
  });
  testWidgets('failed pending-slot read still blocks pure preview and edits',
      (t) async {
    final c = Grants();
    final store = priorVerificationStore(ReadFailingGrantIntentStore());
    final priorBytes = store.snapshot.facts.writeToBuffer();
    await show(t, c,
        intentStore: store, verificationClient: UnknownPriorVerification());
    final group = find.byWidgetPredicate(
        (w) => w is RadioListTile<String> && w.value == 'Proxy');
    expect(t.widget<RadioListTile<String>>(group).enabled, false);
    expect(
        t
            .widget<Semantics>(find.byKey(const Key('grant-preset-custom')))
            .properties
            .enabled,
        isFalse);
    expect(find.byKey(const Key('grant-within')), findsNothing);
    expect(
        t
            .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
            .onPressed,
        isNull);
    expect(c.previews, 0);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(store.creates, 0);
    expect(store.deletes, 0);
    expect(store.snapshot.facts.writeToBuffer(), priorBytes);
  });
  testWidgets(
      'same-profile Stop immediately invalidates review with isCurrent still true',
      (t) async {
    final c = Grants();
    final authority = GrantSourceAuthority();
    addTearDown(authority.dispose);
    final inProgressArguments = <bool>[];
    await show(t, c,
        viewport: const Size(393, 851),
        current: () => true,
        sourceAuthority: authority,
        connectionControlsBuilder: (context,
            {required bool localOperationInProgress, required bool compact}) {
          inProgressArguments.add(localOperationInProgress);
          expect(compact, true);
          return OutlinedButton(
              key: const Key('grant-test-stop'),
              onPressed: () {
                authority.stopInProgress = true;
                authority.publish();
              },
              child: const Text('断开连接'));
        });
    await review(t);
    expectInViewport(t, find.byKey(const Key('grant-test-stop')).last);
    expectInViewport(t, find.byKey(const Key('grant-confirm')));
    expect(inProgressArguments.last, false);
    await t.tap(find.byKey(const Key('grant-test-stop')).last);
    await t.pump();
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expectInViewport(t, find.byKey(const Key('grant-review-invalid')));
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(c.previews, 1);
    expect(authority.sourceReads, 1);
    expect(c.choiceReads, 1);
    await closeReview(t);
    final scrollable = find.byType(Scrollable).first;
    t.state<ScrollableState>(scrollable).position.jumpTo(0);
    await t.pumpAndSettle();
    await t.scrollUntilVisible(find.byKey(const Key('grant-draft-scope')), 300,
        scrollable: scrollable);
    expect(find.textContaining('草稿范围: Proxy'), findsOneWidget);
    await t.scrollUntilVisible(find.byKey(const Key('grant-within')), 300,
        scrollable: find.byType(Scrollable).first);
    expect(
        t.widget<CheckboxListTile>(find.byKey(const Key('grant-within'))).value,
        true);
  });
  testWidgets('same-profile owner replacement invalidates review without reads',
      (t) async {
    final c = Grants();
    final authority = GrantSourceAuthority();
    addTearDown(authority.dispose);
    await show(t, c, current: () => true, sourceAuthority: authority);
    await review(t);
    authority.tunnel = grantAuthorityTunnel(ownerEpoch: 'rm1:${'b' * 32}:2');
    authority.publish();
    await t.pump();
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(find.byKey(const Key('grant-review-invalid')), findsOneWidget);
    expect(authority.sourceReads, 1);
    expect(c.choiceReads, 1);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  for (final change in <String, void Function(GrantSourceAuthority)>{
    'artifact': (a) => a.tunnel = grantAuthorityTunnel(artifactSha256: h('b')),
    'session': (a) => a.tunnel = grantAuthorityTunnel(sessionGeneration: 2),
    'configuration revision': (a) => a.runtimeConfig = config(revision: h('b')),
    'profile content': (a) => a.profileContentSha256 = h('b'),
    'stopped lifecycle': (a) => a.tunnel = TunnelStatusView.stopped(),
  }.entries) {
    testWidgets('same-profile ${change.key} change invalidates reviewed source',
        (t) async {
      final c = Grants();
      final authority = GrantSourceAuthority();
      addTearDown(authority.dispose);
      await show(t, c, current: () => true, sourceAuthority: authority);
      await review(t);
      change.value(authority);
      authority.publish();
      await t.pump();
      expect(find.byKey(const Key('grant-confirm')), findsNothing);
      expect(find.byKey(const Key('grant-review-invalid')), findsOneWidget);
      expect(authority.sourceReads, 1);
      expect(c.choiceReads, 1);
      expect(c.previews, 1);
      expect(c.prepares, 0);
      expect(c.sends, 0);
    });
  }
  testWidgets('ordinary telemetry notification keeps reviewed source and draft',
      (t) async {
    final c = Grants();
    final authority = GrantSourceAuthority();
    addTearDown(authority.dispose);
    await show(t, c, current: () => true, sourceAuthority: authority);
    await review(t);
    final original = authority.token;
    authority.runtimeConfig = config(generation: 2);
    authority.tunnel = grantAuthorityTunnel(sessionRevision: 2, observedAt: 2);
    expect(authority.token, original);
    authority.publish();
    await t.pump();
    expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
    expect(find.byKey(const Key('grant-review-invalid')), findsNothing);
    expect(authority.sourceReads, 1);
    expect(c.choiceReads, 1);
    expect(c.previews, 1);
    await closeReview(t);
    expect(
        t.widget<CheckboxListTile>(find.byKey(const Key('grant-within'))).value,
        true);
    expect(
        t
            .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
            .groupValue,
        'Proxy');
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  testWidgets('unknown authority invalidates review without submitting',
      (t) async {
    final c = Grants();
    final authority = GrantSourceAuthority();
    addTearDown(authority.dispose);
    await show(t, c, current: () => true, sourceAuthority: authority);
    await review(t);
    authority.authorityReady = false;
    authority.publish();
    await t.pump();
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(find.byKey(const Key('grant-review-invalid')), findsOneWidget);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(authority.sourceReads, 1);
  });
  testWidgets(
      'known server save plus local delete failure is not an unknown outcome or resend',
      (t) async {
    final c = Grants();
    final store = DeleteFailingGrantIntentStore();
    final haptics = _SaveHaptics();
    await show(t, c,
        haptics: haptics, intentStore: store, viewport: const Size(393, 851));
    await review(t);
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pumpAndSettle();
    expectInViewport(t, find.byKey(const Key('grant-save-error')));
    final localFailure =
        t.widget<Text>(find.byKey(const Key('grant-save-error'))).data!;
    expect(localFailure, contains('授权已保存，但本机待处理记录整理失败'));
    expect(haptics.confirmations, 1);
    expect(localFailure, isNot(contains('结果待确认')));
    expect(
        find.textContaining('local pending delete unavailable'), findsNothing);
    expect(store.snapshot.intent, isNotNull);
    expect(store.deletes, 0);
    expect(c.sends, 1);
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    store.failDelete = false;
    await t.tap(find.byKey(const Key('grant-review-query')));
    await t.pumpAndSettle();
    expect(c.sends, 1);
    expect(c.queries, 1);
    expect(store.deletes, 1);
    expect(store.snapshot.intent, isNull);
    expectInViewport(t, find.byKey(const Key('grant-save-done')));
    expect(haptics.confirmations, 1);
  });
  testWidgets('a terminally rejected grant produces no save haptic', (t) async {
    final client = Grants()
      ..pending = true
      ..queryState = common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    final haptics = _SaveHaptics();
    await show(t, client, haptics: haptics);
    await review(t);
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('grant-review-query')));
    await t.pumpAndSettle();
    expect(client.queries, 1);
    expect(haptics.confirmations, 0);
  });
  testWidgets(
      'querying another profile terminal grant does not dismiss its slot or claim this profile saved',
      (t) async {
    final c = Grants();
    final store = CacheIntentStore();
    final reviewed = await c.preview(pb.PreviewEnhancementGrantRequest());
    reviewed.profileId = 'other';
    final prepared = c.prepare(pb.ExecuteRequest(
        confirmEnhancementGrant: pb.ConfirmEnhancementGrantRequest(
            profileId: 'other',
            reviewId: reviewed.reviewId,
            reviewSha256: reviewed.reviewSha256,
            expectedCollectionRevision: reviewed.collectionRevision,
            expectedSlotRevision: reviewed.slotRevision)));
    await store.create(
        store.snapshot.revision,
        PendingTargetOperationView.enhancementGrant(
            command: prepared,
            reviewed: reviewed,
            profileDisplayName: 'Other YAML'));
    c.queryState = common.MutationState.MUTATION_STATE_COMMITTED;
    await show(t, c, intentStore: store);
    final before = store.snapshot;
    await t.scrollUntilVisible(find.text('查询操作结果'), 300,
        scrollable: find.byType(Scrollable).first);
    await t.tap(find.text('查询操作结果'));
    await t.pumpAndSettle();
    expect(store.snapshot.facts, before.facts);
    expect(store.snapshot.intent!.profileId, 'other');
    expect(store.deletes, 0);
    expect(c.sends, 0);
    expect(c.queries, 2);
    expect(find.byKey(const Key('grant-page-outcome')), findsNothing);
  });
  testWidgets(
      'phone Done directly reveals saved permissions without another scroll or read',
      (t) async {
    final c = Grants();
    await show(t, c, viewport: const Size(393, 851));
    await review(t);
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pumpAndSettle();
    expectInViewport(t, find.byKey(const Key('grant-save-done')));
    final readsAfterSave = c.choiceReads;
    await t.tap(find.byKey(const Key('grant-save-done')));
    await t.pumpAndSettle();
    // No ensureVisible, drag or scroll is allowed after the Done action.
    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expectInViewport(t, find.text('已保存的授权'));
    expectInViewport(t, find.text('已授权'));
    expect(c.choiceReads, readsAfterSave);
    expect(c.previews, 1);
    expect(c.prepares, 1);
    expect(c.sends, 1);
    expect(c.queries, 0);
    expect(t.takeException(), isNull);
  });
  testWidgets(
      'phone preview immediately exposes fixed save action and saved list then new review',
      (t) async {
    var now = 1800000000000;
    final c = Grants()..reviewDeadlineUnixMs = now + 20000;
    await show(t, c,
        viewport: const Size(393, 851),
        nowMs: () => now,
        scoped: status(now + 5000));
    await review(t);
    expect(c.previews, 1);
    expect(c.sends, 0);
    expectInViewport(t, find.byKey(const Key('grant-review-sheet')));
    // No ensureVisible/scroll is allowed to find the next action after preview.
    expectInViewport(t, find.byKey(const Key('grant-confirm')));
    expect(find.text('确认并保存授权'), findsOneWidget);
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pumpAndSettle();
    expect(c.sends, 1);
    expectInViewport(t, find.byKey(const Key('grant-save-outcome')));
    expectInViewport(t, find.byKey(const Key('grant-save-done')));
    final readsAfterSave = c.choiceReads;
    now += 5001;
    await t.pump(const Duration(milliseconds: 5001));
    await t.tap(find.byKey(const Key('grant-save-done')));
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-snapshot-stale')), findsNothing);
    final refreshScope = find.byTooltip('刷新');
    await t.scrollUntilVisible(find.byKey(const Key('grant-within')), 200,
        scrollable: find.byType(Scrollable).first);
    await t.pumpAndSettle();
    expect(find.textContaining('连接此配置后'), findsNothing);
    expect(
        t.widget<CheckboxListTile>(find.byKey(const Key('grant-within'))).value,
        isTrue);
    expect(
        t
            .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
            .onPressed,
        isNotNull);
    expect(find.text('预览授权范围'), findsOneWidget);
    expect(c.choiceReads, readsAfterSave);
    expect(c.previews, 1);
    expect(c.prepares, 1);
    expect(c.sends, 1);
    expect(c.queries, 0);
    await t.scrollUntilVisible(refreshScope, -200,
        scrollable: find.byType(Scrollable).first);
    await t.ensureVisible(refreshScope);
    await t.pumpAndSettle();
    await t.tap(refreshScope);
    await t.pumpAndSettle();
    await t.scrollUntilVisible(find.byKey(const Key('grant-within')), 200,
        scrollable: find.byType(Scrollable).first);
    expect(c.choiceReads, readsAfterSave + 1);
    expect(c.previews, 1);
    expect(c.prepares, 1);
    expect(c.sends, 1);
    expect(c.queries, 0);
    expect(
        t.widget<CheckboxListTile>(find.byKey(const Key('grant-within'))).value,
        isTrue);
    expect(
        t
            .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
            .groupValue,
        'Proxy');
    expect(
        t
            .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
            .onPressed,
        isNotNull);
    await t.drag(find.byType(ListView), const Offset(0, 2000));
    await t.pumpAndSettle();
    await t.scrollUntilVisible(find.text('已授权'), 200,
        scrollable: find.byType(Scrollable).first);
    expect(find.text('已授权'), findsOneWidget);
    await review(t);
    expectInViewport(t, find.byKey(const Key('grant-confirm')));
    expect(c.previews, 2);
    expect(c.sends, 1);
    expect(find.byKey(const Key('grant-save-done')), findsNothing);
    expect(find.byKey(const Key('grant-save-outcome')), findsNothing);
    expect(t.takeException(), isNull);
  });
  testWidgets(
      'phone preview failure and in-progress feedback stay by preview without saving',
      (t) async {
    final gate = Completer<void>();
    final c = Grants()
      ..previewGate = gate
      ..previewError = StateError('preview unavailable');
    await show(t, c, viewport: const Size(393, 851));
    await t.scrollUntilVisible(find.text('Proxy'), 300,
        scrollable: find.byType(Scrollable).first);
    await t.tap(find.text('Proxy'));
    await t.pump();
    await openGrantBoundaries(t);
    await t.scrollUntilVisible(find.byKey(const Key('grant-within')), 300,
        scrollable: find.byType(Scrollable).first);
    await t.tap(find.byKey(const Key('grant-within')));
    await t.pump();
    expectInViewport(t, find.byKey(const Key('grant-preview')));
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pump();
    expectInViewport(t, find.byKey(const Key('grant-preview-busy')));
    gate.complete();
    await t.pumpAndSettle();
    expectInViewport(t, find.byKey(const Key('grant-preview-error')));
    expectInViewport(t, find.byKey(const Key('grant-preview')));
    expect(find.textContaining('preview unavailable'), findsNothing);
    expect(t.widget<Text>(find.byKey(const Key('grant-preview-error'))).data,
        contains('预览未完成'));
    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expect(c.previews, 1);
    expect(c.sends, 0);
  });
  testWidgets(
      'phone save blocks duplicate taps and lost reply keeps visible original query',
      (t) async {
    final gate = Completer<void>();
    final c = Grants()
      ..sendGate = gate
      ..pending = true;
    final store = CacheIntentStore();
    final haptics = _SaveHaptics();
    await show(t, c,
        haptics: haptics, intentStore: store, viewport: const Size(393, 851));
    await review(t);
    final originalConfirm = t
        .widget<FilledButton>(find.byKey(const Key('grant-confirm')))
        .onPressed!;
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pump();
    expect(c.sends, 1);
    final pendingBytes = store.snapshot.facts.writeToBuffer();
    expectInViewport(t, find.byKey(const Key('grant-save-busy')));
    expect(haptics.confirmations, 0);
    expect(
        t
            .widget<FilledButton>(find.byKey(const Key('grant-confirm')))
            .onPressed,
        isNull);
    originalConfirm(); // Even a callback captured before the busy state is fenced.
    await t.pump();
    expect(c.prepares, 1);
    expect(c.sends, 1);
    expect(store.creates, 1);
    expect(store.deletes, 0);
    expect(store.snapshot.facts.writeToBuffer(), pendingBytes);
    gate.complete();
    await t.pumpAndSettle();
    expectInViewport(t, find.byKey(const Key('grant-save-error')));
    expectInViewport(t, find.byKey(const Key('grant-review-query')));
    expect(t.widget<Text>(find.byKey(const Key('grant-save-error'))).data,
        contains('结果待确认，仅查询原操作'));
    expect(find.textContaining('reply lost'), findsNothing);
    originalConfirm(); // A lost reply cannot turn the original action into a resend.
    await t.pump();
    expect(c.prepares, 1);
    expect(c.sends, 1);
    expect(store.snapshot.facts.writeToBuffer(), pendingBytes);
    await t.tap(find.byKey(const Key('grant-review-query')));
    await t.pumpAndSettle();
    expect(c.queries, 1);
    expect(c.prepares, 1);
    expect(c.sends, 1);
    expect(store.creates, 1);
    expect(store.deletes, 0);
    expect(store.snapshot.facts.writeToBuffer(), pendingBytes);
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    c.queryState = common.MutationState.MUTATION_STATE_COMMITTED;
    expect(haptics.confirmations, 0);
    await t.tap(find.byKey(const Key('grant-review-query')));
    await t.pumpAndSettle();
    expect(c.queries, 2);
    expect(c.sends, 1);
    expect(haptics.confirmations, 1);
    originalConfirm();
    await t.pumpAndSettle();
    expect(haptics.confirmations, 1);
    expectInViewport(t, find.byKey(const Key('grant-save-done')));
    expect(t.takeException(), isNull);
  });
  testWidgets(
      'phone expired review visibly rejects save and preserves editable permission intent',
      (t) async {
    var now = 1800000000000;
    final c = Grants()..reviewDeadlineUnixMs = now + 5000;
    await show(t, c,
        nowMs: () => now,
        viewport: const Size(393, 851),
        scoped: status(now + 50000));
    await review(t);
    now += 5001;
    await t.pump(const Duration(milliseconds: 5001));
    expectInViewport(t, find.byKey(const Key('grant-review-invalid')));
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    await closeReview(t);
    await t.scrollUntilVisible(find.byKey(const Key('grant-within')), 200,
        scrollable: find.byType(Scrollable).first);
    expect(
        t.widget<CheckboxListTile>(find.byKey(const Key('grant-within'))).value,
        true);
    await t.scrollUntilVisible(find.byKey(const Key('grant-preview')), 200,
        scrollable: find.byType(Scrollable).first);
    expect(
        t
            .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
            .onPressed,
        isNotNull);
    expect(find.text('预览授权范围'), findsOneWidget);
    expect(c.choiceReads, 1);
    expect(c.previews, 1);
    expect(c.queries, 0);
    expect(find.byKey(const Key('grant-snapshot-stale')), findsNothing);
    expect(find.textContaining('范围已过期'), findsNothing);
    final refreshScope = find.byTooltip('刷新');
    await t.scrollUntilVisible(refreshScope, 200,
        scrollable: find.byType(Scrollable).first);
    await t.ensureVisible(refreshScope);
    await t.pumpAndSettle();
    await t.tap(refreshScope);
    await t.pumpAndSettle();
    await t.scrollUntilVisible(find.byKey(const Key('grant-within')), -200,
        scrollable: find.byType(Scrollable).first);
    expect(c.choiceReads, 2);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(c.queries, 0);
    expect(
        t.widget<CheckboxListTile>(find.byKey(const Key('grant-within'))).value,
        isTrue);
    expect(
        t
            .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
            .groupValue,
        'Proxy');
    expect(
        t
            .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
            .onPressed,
        isNotNull);
    expect(c.previews, 1); // Manual refresh does not submit a new Preview.
    expect(c.sends, 0);
  });
  testWidgets(
      'collection status is a timestamped historical snapshot not live proof',
      (t) async {
    final c = Grants();
    const now = 1800000000000;
    await show(t, c, nowMs: () => now, scoped: status(now + 60000));
    expect(find.text('已加载 · 仅 TCP'), findsOneWidget);
    expect(find.byKey(const Key('grant-last-read')), findsNothing);
    await t.tap(find.byKey(const Key('grant-runtime-details')));
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-last-read')), findsOneWidget);
    expect(find.byKey(const Key('grant-status-deadline')), findsOneWidget);
    expect(find.textContaining('不会撤销已保存的授权'), findsOneWidget);
    expect(find.textContaining('集合声明期限'), findsNothing);
    expect(c.previews, 0);
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  testWidgets(
      'runtime sample elapses while the independent review remains confirmable',
      (t) async {
    var now = 1800000000000;
    final c = Grants()..reviewDeadlineUnixMs = now + 10000;
    await show(t, c, nowMs: () => now, scoped: status(now + 5000));
    await review(t);
    expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
    expect(find.byKey(const Key('grant-review-deadline')), findsOneWidget);
    now += 5001;
    await t.pump(const Duration(milliseconds: 5001));
    expect(find.byKey(const Key('grant-snapshot-stale'), skipOffstage: false),
        findsNothing);
    expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
    expect(find.byKey(const Key('grant-review-invalid')), findsNothing);
    expect(find.text('已加载 · 仅 TCP', skipOffstage: false), findsNothing);
    expect([c.choiceReads, c.previews, c.prepares, c.sends, c.queries],
        [1, 1, 0, 0, 0]);
    final original = c.lastReview!;
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pumpAndSettle();
    expect([c.prepares, c.sends], [1, 1]);
    expect(c.lastPreparedCommand!.confirmEnhancementGrant.reviewId,
        original.reviewId);
    await t.pumpWidget(const SizedBox());
    await t.pump(const Duration(minutes: 6));
    expect(t.takeException(), isNull);
  });
  testWidgets(
      'an already elapsed declaration is never shown valid even when cached current is true',
      (t) async {
    const now = 1800000000000;
    final c = Grants();
    await show(t, c, nowMs: () => now, scoped: status(now - 1));
    expect(find.text('上次记录 · 仅 TCP'), findsOneWidget);
    expect(find.text('已加载 · 仅 TCP'), findsNothing);
    expect(c.choiceReads, 1);
    expect(c.previews, 0);
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  testWidgets(
      'shorter review deadline invalidates preview before collection deadline',
      (t) async {
    var now = 1800000000000;
    final c = Grants()..reviewDeadlineUnixMs = now + 5000;
    await show(t, c, nowMs: () => now, scoped: status(now + 50000));
    await review(t);
    now += 5001;
    await t.pump(const Duration(milliseconds: 5001));
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(find.byKey(const Key('grant-review-invalid')), findsOneWidget);
    expect(find.byKey(const Key('grant-snapshot-stale'), skipOffstage: false),
        findsNothing);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  testWidgets(
      'changed current page fence invalidates cached valid status and review',
      (t) async {
    const now = 1800000000000;
    var current = true;
    final c = Grants()..reviewDeadlineUnixMs = now + 10000;
    await show(t, c,
        current: () => current, nowMs: () => now, scoped: status(now + 50000));
    await review(t);
    current = false;
    await show(t, c,
        current: () => current, nowMs: () => now, scoped: status(now + 50000));
    expect(find.text('已加载 · 仅 TCP'), findsNothing);
    expect(find.byKey(const Key('grant-snapshot-stale'), skipOffstage: false),
        findsOneWidget);
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(c.choiceReads, 1);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  testWidgets(
      'Confirm checks elapsed review deadline again before preparing a mutation',
      (t) async {
    var now = 1800000000000;
    final c = Grants()..reviewDeadlineUnixMs = now + 5000;
    await show(t, c, nowMs: () => now, scoped: status(now + 50000));
    await review(t);
    expectInViewport(t, find.byKey(const Key('grant-confirm')));
    now += 5001;
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pump();
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(find.byKey(const Key('grant-review-invalid')), findsOneWidget);
    expect(find.byKey(const Key('grant-snapshot-stale'), skipOffstage: false),
        findsNothing);
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  testWidgets(
      'actual Core CONFLICT rereads source and retries only choices once without consent',
      (t) async {
    final c = Grants()..staleChoiceFailures = 1;
    var sourceReads = 0;
    await show(t, c, configGeneration: () => ++sourceReads);
    expect(c.choiceReads, 2);
    expect(sourceReads, 2);
    expect(c.choiceGenerations, [1, 2]);
    expect(c.previews, 0);
    expect(c.sends, 0);
    expect(find.text('Proxy'), findsOneWidget);
  });
  testWidgets('repeated Core CONFLICT ends after two reads and never reviews',
      (t) async {
    final c = Grants()..staleChoiceFailures = 3;
    var sourceReads = 0;
    await show(t, c, configGeneration: () => ++sourceReads);
    expect(c.choiceReads, 2);
    expect(sourceReads, 2);
    expect(c.choiceGenerations, [1, 2]);
    expect(c.previews, 0);
    expect(c.sends, 0);
    expect(find.byKey(const Key('grant-error')), findsOneWidget);
  });
  testWidgets(
      'preview conflict with actual newer same-source state preserves selection and only rereads once',
      (t) async {
    final c = Grants()..stalePreviewFailures = 1;
    var generation = 1;
    await show(t, c, configGeneration: () => generation);
    generation = 2;
    await review(t);
    expect(c.choiceGenerations, [1, 2]);
    expect(c.previews, 2);
    expect(c.lastPreview!.expectedStateVersion.generation, Int64(2));
    expect(c.lastPreview!.group.groupName, 'Proxy');
    expect(c.lastPreview!.permissions.withinOriginalGroup, true);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(find.byKey(const Key('grant-review-sheet')), findsOneWidget);
  });
  testWidgets(
      'version-aware Preview Back Preview reuses the validated fresh state without another stale CAS',
      (t) async {
    var generation = 1;
    final authority = GrantSourceAuthority();
    final c = Grants()..actualCoreGeneration = () => generation;
    await show(t, c, sourceAuthority: authority);
    generation = 2;
    authority.runtimeConfig = config(generation: generation);
    authority.publish();
    await t.pump();
    await review(t);
    expect(c.previewGenerations, [1, 2]);
    expect(c.choiceGenerations, [1, 2]);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    await t.tap(find.byKey(const Key('grant-review-close')));
    await t.pumpAndSettle();
    // Explicit edits retire the review even when the final permission returns
    // to the same value. This path needs a new Preview, not cached redisplay.
    await t.ensureVisible(find.byKey(const Key('grant-within')));
    await t.tap(find.byKey(const Key('grant-within')));
    await t.pump();
    await t.tap(find.byKey(const Key('grant-within')));
    await t.pump();
    expect(
        t.widget<CheckboxListTile>(find.byKey(const Key('grant-within'))).value,
        isTrue);
    expect(
        t
            .widget<RadioGroup<String>>(find.ancestor(
                of: find.byWidgetPredicate(
                    (w) => w is RadioListTile<String> && w.value == 'Proxy'),
                matching:
                    find.byWidgetPredicate((w) => w is RadioGroup<String>)))
            .groupValue,
        'Proxy');
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(c.previewGenerations, [1, 2, 2]);
    expect(c.choiceGenerations, [1, 2]);
    expect(authority.sourceReads, 2);
    expect(c.lastPreview!.group.groupName, 'Proxy');
    expect(c.lastPreview!.permissions.withinOriginalGroup, isTrue);
    expect(c.lastPreview!.permissions.otherGroupNames, isEmpty);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(find.byKey(const Key('grant-review-sheet')), findsOneWidget);
    expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
  });
  for (final changed in ['owner', 'configuration', 'catalogue', 'binding']) {
    testWidgets('version-aware preview still invalidates changed $changed',
        (t) async {
      var generation = 1;
      final authority = GrantSourceAuthority();
      final c = Grants()..actualCoreGeneration = () => generation;
      c.onVersionConflict = () {
        if (changed == 'owner') {
          authority.tunnel =
              grantAuthorityTunnel(ownerEpoch: 'rm1:${'b' * 32}:2');
        } else if (changed == 'configuration') {
          authority.runtimeConfig =
              config(generation: generation, revision: h('b'));
        }
      };
      if (changed == 'catalogue') c.refreshedCatalogIdentity = h('b');
      if (changed == 'binding') c.refreshedGroupSelection = 'replacement';
      await show(t, c, sourceAuthority: authority);
      generation = 2;
      authority.runtimeConfig = config(generation: generation);
      authority.publish();
      await t.pump();
      await review(t);
      expect(c.previewGenerations, [1]);
      expect(c.choiceReads,
          changed == 'owner' || changed == 'configuration' ? 1 : 2);
      expect(c.prepares, 0);
      expect(c.sends, 0);
      expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
      expect(find.byKey(const Key('grant-snapshot-stale')), findsOneWidget);
    });
  }
  testWidgets(
      'version-aware repeated conflict keeps the original single bounded recovery',
      (t) async {
    var generation = 1;
    final authority = GrantSourceAuthority();
    final c = Grants()..actualCoreGeneration = () => generation;
    c.afterChoiceRead = (count) {
      if (count == 2) {
        generation = 3;
        authority.runtimeConfig = config(generation: generation);
      }
    };
    await show(t, c, sourceAuthority: authority);
    generation = 2;
    authority.runtimeConfig = config(generation: generation);
    authority.publish();
    await t.pump();
    await review(t);
    expect(c.previewGenerations, [1, 2]);
    expect(c.choiceGenerations, [1, 2]);
    expect(authority.sourceReads, 2);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expect(find.byKey(const Key('grant-preview-error')), findsOneWidget);
  });
  testWidgets(
      'version-aware preview error appears once in the reachable footer',
      (t) async {
    final c = Grants()
      ..previewError = const NetPilotControlV1Exception('same-state conflict',
          code: common.ErrorCode.ERROR_CODE_CONFLICT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);
    await show(t, c, viewport: const Size(393, 851));
    await review(t);
    final error =
        t.widget<Text>(find.byKey(const Key('grant-preview-error'))).data!;
    expect(find.text(error), findsOneWidget);
    expect(find.byKey(const Key('grant-error')), findsOneWidget);
    expect(
        find.byKey(const Key('grant-preview-error-details')), findsOneWidget);
    expectInViewport(t, find.byKey(const Key('grant-preview-error')));
    expectInViewport(t, find.byKey(const Key('grant-preview')));
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  testWidgets(
      'retained review reopens immutable original evidence and deadline without RPC or renewal',
      (t) async {
    var now = 1800000000000;
    final c = Grants()..reviewDeadlineUnixMs = now + 30000;
    final authority = GrantSourceAuthority();
    await show(t, c, sourceAuthority: authority, nowMs: () => now);
    await review(t);
    final original = c.lastReview!.deepCopy();
    final deadline =
        t.widget<Text>(find.byKey(const Key('grant-review-deadline'))).data;
    await closeReview(t);
    now += 1000;
    authority.runtimeConfig = config(generation: 2);
    authority.tunnel = grantAuthorityTunnel(sessionRevision: 2, observedAt: 2);
    authority.publish();
    await t.pump();
    // Port aliases cannot alter already reviewed evidence or extend its lease.
    c.lastReview!
      ..reviewId = 'egrp1:${'b' * 32}'
      ..reviewSha256 = h('b')
      ..validUntilUnixMs = Int64(now + 600000);
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(c.previews, 1);
    expect(c.choiceReads, 1);
    expect(authority.sourceReads, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(t.widget<Text>(find.byKey(const Key('grant-review-deadline'))).data,
        deadline);
    expect(find.byKey(const Key('grant-review-read-at')), findsOneWidget);
    expect(find.byKey(const Key('grant-review-snapshot')), findsOneWidget);
    // The same original reviewed ID/hash reaches Prepare only after this new,
    // explicit Confirm action; reopening itself never sends a mutation.
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pumpAndSettle();
    expect(c.prepares, 1);
    expect(c.sends, 1);
    expect(c.lastPreparedCommand!.confirmEnhancementGrant.reviewId,
        original.reviewId);
    expect(c.lastPreparedCommand!.confirmEnhancementGrant.reviewSha256,
        original.reviewSha256);
  });
  for (final changed in ['owner', 'configuration', 'catalogue', 'binding']) {
    testWidgets(
        'retained review rejects known changed $changed without redisplay',
        (t) async {
      final c = Grants();
      final authority = GrantSourceAuthority();
      await show(t, c, sourceAuthority: authority);
      await review(t);
      await closeReview(t);
      if (changed == 'owner') {
        authority.tunnel =
            grantAuthorityTunnel(ownerEpoch: 'rm1:${'b' * 32}:2');
        authority.publish();
      } else if (changed == 'configuration') {
        authority.runtimeConfig = config(revision: h('b'));
        authority.publish();
      } else if (changed == 'catalogue') {
        c.lastChoices!.catalogIdentitySha256 = h('b');
      } else {
        c.lastChoices!.groups.single.rawSelected = 'replacement';
      }
      await t.pump();
      if (t
              .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
              .onPressed !=
          null) {
        await t.tap(find.byKey(const Key('grant-preview')));
        await t.pumpAndSettle();
      }
      expect(c.previews, 1);
      expect(c.prepares, 0);
      expect(c.sends, 0);
      expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
      expect(find.byKey(const Key('grant-snapshot-stale')), findsOneWidget);
    });
  }
  testWidgets(
      'retained review expiry after Back cannot be renewed by reopening',
      (t) async {
    var now = 1800000000000;
    final c = Grants()..reviewDeadlineUnixMs = now + 5000;
    await show(t, c, nowMs: () => now);
    await review(t);
    await closeReview(t);
    now += 5001;
    await t.pump(const Duration(milliseconds: 5001));
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expect(find.byKey(const Key('grant-snapshot-stale')), findsNothing);
    expect(
        t
            .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
            .groupValue,
        'Proxy');
    expect(c.previews, 1);
    expect(c.choiceReads, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  testWidgets(
      'retained read-only review reopens with exact older pending record',
      (t) async {
    final c = Grants();
    final store = priorVerificationStore();
    final bytes = store.snapshot.facts.writeToBuffer();
    await show(t, c,
        intentStore: store, verificationClient: UnknownPriorVerification());
    await review(t);
    await closeReview(t);
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(c.previews, 1);
    expect(c.choiceReads, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(store.snapshot.facts.writeToBuffer(), bytes);
    expect(store.creates, 0);
    expect(store.deletes, 0);
    expect(find.byKey(const Key('grant-review-save-blocked')), findsOneWidget);
    expect(
        t
            .widget<FilledButton>(find.byKey(const Key('grant-confirm')))
            .onPressed,
        isNull);
  });
  testWidgets('retained review is retired by an unknown Confirm outcome',
      (t) async {
    final c = Grants()..pending = true;
    final store = CacheIntentStore();
    await show(t, c, intentStore: store);
    await review(t);
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pumpAndSettle();
    expect(c.prepares, 1);
    expect(c.sends, 1);
    final bytes = store.snapshot.facts.writeToBuffer();
    await closeReview(t);
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    // A new read-only Preview may disclose the draft, but the old Review is
    // never redisplayed as a new mutation or replayed after the lost outcome.
    expect(c.previews, 2);
    expect(c.prepares, 1);
    expect(c.sends, 1);
    expect(store.snapshot.facts.writeToBuffer(), bytes);
    expect(
        t
            .widget<FilledButton>(find.byKey(const Key('grant-confirm')))
            .onPressed,
        isNull);
  });
  testWidgets('immutable Preview input includes the original bounded fallback',
      (t) async {
    var generation = 1;
    final c = Grants()..actualCoreGeneration = () => generation;
    await show(t, c, configGeneration: () => generation);
    generation = 2;
    await review(t);
    expect(c.previewFrozenInputs, [true, true]);
    expect(c.previewGenerations, [1, 2]);
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  for (final editBack in [false, true]) {
    testWidgets(
        'late draft ${editBack ? 'ABA' : 'edit'} retires pending Preview',
        (t) async {
      final gate = Completer<void>();
      final c = Grants()..previewGate = gate;
      await show(t, c);
      final group = find.byWidgetPredicate(
          (w) => w is RadioListTile<String> && w.value == 'Proxy');
      await t.ensureVisible(group);
      await t.tap(group);
      await t.pump();
      await openGrantBoundaries(t);
      final within = find.byKey(const Key('grant-within'));
      await t.ensureVisible(within);
      await t.tap(within);
      await t.pump();
      final savedCallback = t.widget<CheckboxListTile>(within).onChanged!;
      await t.tap(find.byKey(const Key('grant-preview')));
      await t.pump();
      savedCallback(false);
      if (editBack) savedCallback(true);
      await t.pump();
      gate.complete();
      await t.pumpAndSettle();
      expect(c.previews, 1);
      expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
      expect(find.byKey(const Key('grant-confirm')), findsNothing);
      expect(t.widget<CheckboxListTile>(within).value, editBack);
      expect(c.prepares, 0);
      expect(c.sends, 0);
      if (editBack) {
        // Only a new explicit action may review the edited-back draft.
        await t.tap(find.byKey(const Key('grant-preview')));
        await t.pumpAndSettle();
        expect(c.previews, 2);
        expect(find.byKey(const Key('grant-review-sheet')), findsOneWidget);
      }
    });
  }
  testWidgets(
      'known other-group descriptor change cannot reopen a retained review',
      (t) async {
    final c = Grants()..includeOtherGroup = true;
    await show(t, c);
    await selectOriginalAndOtherGroup(t);
    await t.ensureVisible(find.byKey(const Key('grant-within')));
    await t.tap(find.byKey(const Key('grant-within')));
    await t.pump();
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    await closeReview(t);
    c.lastChoices!.groups
        .singleWhere((row) => row.name == 'Other')
        .rawSelected = 'replacement';
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(c.previews, 1);
    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expect(find.byKey(const Key('grant-snapshot-stale')), findsOneWidget);
    expect(c.prepares, 0);
    expect(c.sends, 0);
  });
  testWidgets(
      'same-generation preview conflict remains rejected without blind repeat',
      (t) async {
    final c = Grants()..stalePreviewFailures = 1;
    await show(t, c);
    await review(t);
    expect(c.choiceReads, 1);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expect(find.byKey(const Key('grant-preview-error')), findsOneWidget);
  });
  testWidgets(
      'repeated preview conflict ends after one actual newer-source retry',
      (t) async {
    final c = Grants()..stalePreviewFailures = 3;
    var generation = 1;
    await show(t, c, configGeneration: () => generation);
    generation = 2;
    await review(t);
    expect(c.choiceGenerations, [1, 2]);
    expect(c.previews, 2);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expect(find.byKey(const Key('grant-preview-error')), findsOneWidget);
  });
  testWidgets(
      'changed selected binding during preview conflict cannot be rebound automatically',
      (t) async {
    final c = Grants()
      ..stalePreviewFailures = 1
      ..refreshedGroupSelection = 'replacement';
    var generation = 1;
    await show(t, c, configGeneration: () => generation);
    generation = 2;
    await review(t);
    expect(c.choiceGenerations, [1, 2]);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expect(find.byKey(const Key('grant-snapshot-stale')), findsOneWidget);
  });
  testWidgets(
      'phone refresh keeps cross-group intent visible but requires a new explicit selection',
      (t) async {
    final c = Grants()..includeOtherGroup = true;
    await show(t, c, viewport: const Size(393, 851));
    await selectOriginalAndOtherGroup(t);
    final other = find.byWidgetPredicate((w) =>
        w is CheckboxListTile &&
        w.title is Text &&
        (w.title! as Text).data == 'Other');
    expect(t.widget<CheckboxListTile>(other).value, isTrue);
    expect(c.previews, 0);
    final refresh = find.byTooltip('刷新');
    await t.scrollUntilVisible(refresh, -300,
        scrollable: find.byType(Scrollable).first);
    await Scrollable.ensureVisible(t.element(refresh), alignment: .5);
    await t.pumpAndSettle();
    await t.tap(refresh.hitTestable());
    await t.pumpAndSettle();
    expect(c.choiceReads, 2);
    expect(c.previews, 0);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    final original = find.byWidgetPredicate(
        (w) => w is RadioListTile<String> && w.value == 'Proxy');
    await t.scrollUntilVisible(original, 300,
        scrollable: find.byType(Scrollable).first);
    await Scrollable.ensureVisible(t.element(original), alignment: .5);
    await t.pumpAndSettle();
    await t.tap(original); // The same displayed scope is selected explicitly.
    await t.pump();
    final draft = find.byKey(const Key('grant-other-group-draft'));
    await t.scrollUntilVisible(draft, 200,
        scrollable: find.byType(Scrollable).first);
    expect(t.widget<Text>(draft).data, contains('Other'));
    expect(t.widget<Text>(draft).data, contains('请从当前列表重新勾选'));
    await t.scrollUntilVisible(other, 200,
        scrollable: find.byType(Scrollable).first);
    await Scrollable.ensureVisible(t.element(other), alignment: .5);
    await t.pumpAndSettle();
    expectInViewport(t, other);
    expect(t.widget<CheckboxListTile>(other).value, isFalse);
    // A display-only cross-group draft is not a permission or a Preview input.
    expect(
        t
            .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
            .onPressed,
        isNull);
    await t.tap(other);
    await t.pump();
    expect(find.byKey(const Key('grant-other-group-draft')), findsNothing);
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(c.lastPreview!.permissions.otherGroupNames, ['Other']);
    expect(c.lastPreview!.permissions.withinOriginalGroup, isFalse);
    expect(c.previews, 1);
    expect(c.choiceReads, 2);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(t.takeException(), isNull);
  });
  testWidgets(
      'reselecting group A previews only A and leaves group B as a display-only draft',
      (t) async {
    final c = Grants()..additionalGroupNames.addAll(['A', 'B']);
    await show(t, c, viewport: const Size(393, 851));
    Future<void> revealChoice(Finder choice) async {
      await t.scrollUntilVisible(choice, 200,
          scrollable: find.byType(Scrollable).first);
      await Scrollable.ensureVisible(t.element(choice), alignment: .5);
      await t.pumpAndSettle();
      expect(choice.hitTestable(), findsOneWidget);
    }

    final original = find.byWidgetPredicate(
        (w) => w is RadioListTile<String> && w.value == 'Proxy');
    await revealChoice(original);
    await t.tap(original);
    await t.pump();
    await openGrantBoundaries(t);
    final expand = find.text('单独允许使用其他组');
    await revealChoice(expand);
    await t.tap(expand);
    await t.pumpAndSettle();
    Finder group(String name) => find.byWidgetPredicate((w) =>
        w is CheckboxListTile &&
        w.title is Text &&
        (w.title! as Text).data == name);
    for (final name in ['A', 'B']) {
      await revealChoice(group(name));
      await t.tap(group(name));
      await t.pump();
    }
    await t.scrollUntilVisible(find.byTooltip('刷新'), -300,
        scrollable: find.byType(Scrollable).first);
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('刷新'));
    await t.pumpAndSettle();
    await revealChoice(original);
    await t.tap(original);
    await t.pump();
    final draft = find.byKey(const Key('grant-other-group-draft'));
    await t.scrollUntilVisible(draft, 200,
        scrollable: find.byType(Scrollable).first);
    expect(t.widget<Text>(draft).data, contains('A, B'));
    await revealChoice(group('A'));
    expect(t.widget<CheckboxListTile>(group('A')).value, isFalse);
    await t.tap(group('A'));
    await t.pump();
    await t.ensureVisible(draft);
    expect(t.widget<Text>(draft).data, contains('此前选择的其他组: B\n'));
    expect(t.widget<Text>(draft).data, isNot(contains('A, B')));
    await t.ensureVisible(group('B'));
    expect(t.widget<CheckboxListTile>(group('B')).value, isFalse);
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(c.lastPreview!.permissions.otherGroupNames, ['A']);
    expect(c.previews, 1);
    expect(c.choiceReads, 2);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    await closeReview(t);
    await t.ensureVisible(draft);
    expect(t.widget<Text>(draft).data, contains('此前选择的其他组: B\n'));
    expect(t.takeException(), isNull);
  });
  testWidgets(
      'owner change keeps a clearable cross-group draft without losing the other permission intents',
      (t) async {
    final c = Grants()..includeOtherGroup = true;
    final authority = GrantSourceAuthority();
    addTearDown(authority.dispose);
    await show(t, c, sourceAuthority: authority);
    await selectOriginalAndOtherGroup(t);
    final within = find.byKey(const Key('grant-within'));
    final proxyToDirect = find.byWidgetPredicate((w) =>
        w is CheckboxListTile &&
        w.title is Text &&
        (w.title! as Text).data == '单独允许代理 → 直连');
    final activeProbe = find.byKey(const Key('grant-active-probe'));
    await t.ensureVisible(activeProbe);
    expect(
        find.descendant(of: activeProbe, matching: find.text('先允许在直连与代理之间切换。')),
        findsOneWidget);
    for (final choice in [within, proxyToDirect, activeProbe]) {
      await t.ensureVisible(choice);
      await t.tap(choice);
      await t.pump();
    }
    authority.tunnel = grantAuthorityTunnel(ownerEpoch: 'rm1:${'b' * 32}:2');
    authority.publish();
    await t.pump();
    expect(c.choiceReads, 1);
    expect(authority.sourceReads, 1);
    expect(c.previews, 0);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    await t.scrollUntilVisible(
        find.byKey(const Key('grant-refresh-scope')), -300,
        scrollable: find.byType(Scrollable).first);
    await t.tap(find.byKey(const Key('grant-refresh-scope')));
    await t.pumpAndSettle();
    final original = find.byWidgetPredicate(
        (w) => w is RadioListTile<String> && w.value == 'Proxy');
    await t.ensureVisible(original);
    await t.tap(original);
    await t.pump();
    for (final choice in [within, proxyToDirect, activeProbe]) {
      await t.ensureVisible(choice);
      expect(t.widget<CheckboxListTile>(choice).value, isTrue);
    }
    final draft = find.byKey(const Key('grant-other-group-draft'));
    await t.ensureVisible(draft);
    expect(t.widget<Text>(draft).data, contains('Other'));
    final other = find.byWidgetPredicate((w) =>
        w is CheckboxListTile &&
        w.title is Text &&
        (w.title! as Text).data == 'Other');
    await t.ensureVisible(other);
    expect(t.widget<CheckboxListTile>(other).value, isFalse);
    final clear = find.byKey(const Key('grant-clear-other-group-draft'));
    await t.ensureVisible(clear);
    await t.tap(clear);
    await t.pump();
    expect(find.byKey(const Key('grant-other-group-draft')), findsNothing);
    expect(c.previews, 0);
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(c.lastPreview!.permissions.otherGroupNames, isEmpty);
    expect(c.lastPreview!.permissions.withinOriginalGroup, isTrue);
    expect(c.lastPreview!.permissions.proxyToDirect, isTrue);
    expect(c.lastPreview!.permissions.directToProxy, isFalse);
    expect(c.lastPreview!.permissions.activeProbe, isTrue);
    expect(c.lastPreview!.permissions.backgroundHandshake, isTrue);
    expect(find.byKey(const Key('grant-reviewed-background')), findsOneWidget);
    expect(c.previews, 1);
    expect(c.choiceReads, 2);
    expect(authority.sourceReads, 2);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    expect(t.takeException(), isNull);
  });
  testWidgets(
      'changed other-group descriptor never retries Preview and keeps the permission draft',
      (t) async {
    final c = Grants()
      ..includeOtherGroup = true
      ..stalePreviewFailures = 1;
    var generation = 1;
    await show(t, c, configGeneration: () => generation);
    final original = find.byWidgetPredicate(
        (w) => w is RadioListTile<String> && w.value == 'Proxy');
    await t.ensureVisible(original);
    await t.tap(original);
    await t.pumpAndSettle();
    await openGrantBoundaries(t);
    final expand = find.text('单独允许使用其他组');
    await t.ensureVisible(expand);
    await t.tap(expand);
    await t.pumpAndSettle();
    final other = find.byWidgetPredicate((w) =>
        w is CheckboxListTile &&
        w.title is Text &&
        (w.title! as Text).data == 'Other');
    await t.ensureVisible(other);
    await t.tap(other);
    await t.pumpAndSettle();
    generation = 2;
    await t.ensureVisible(find.byKey(const Key('grant-preview')));
    await t.tap(find.byKey(const Key('grant-preview')));
    await t.pumpAndSettle();
    expect(c.otherGroupSelection, 'replacement');
    expect(c.lastPreview!.permissions.otherGroupNames, ['Other']);
    // Check the new generation's descriptor, never resubmit a changed binding.
    expect(c.choiceGenerations, [1, 2]);
    expect(c.previews, 1);
    expect(c.prepares, 0);
    expect(c.sends, 0);
    // The error footer must not collapse the user's original expanded scope.
    // Return to the same section without tapping/reopening it or its permission.
    await t.scrollUntilVisible(expand, -300,
        scrollable: find.byType(Scrollable).first);
    await t.pumpAndSettle();
    expect(find.byKey(const PageStorageKey<String>('grant-other-groups')),
        findsOneWidget);
    await t.ensureVisible(other);
    expect(other.hitTestable(), findsOneWidget);
    expect(t.widget<CheckboxListTile>(other).value, isTrue);
    expect(find.byKey(const Key('grant-review-sheet')), findsNothing);
    expect(find.byKey(const Key('grant-preview-error')), findsOneWidget);
  });
  testWidgets(
      'opening original group authorization only reads, never probes or confirms',
      (t) async {
    final c = Grants();
    await show(t, c);
    expect(c.choiceReads, 1);
    expect(c.previews, 0);
    expect(c.sends, 0);
    expect(find.text('暂无最新数据'), findsOneWidget);
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
  });
  for (final language in AppLanguage.values) {
    testWidgets(
        'Preview explains an active revoke and a receipt query in ${language.name}',
        (t) async {
      final zh = language == AppLanguage.zh;
      final client = Grants()
        ..saved = true
        ..pending = true
        ..sendGate = Completer<void>();
      await show(t, client, language: language);
      final reason = find.byKey(const Key('grant-preview-reason'));
      await t.tap(find.text(zh ? '撤销' : 'Revoke'));
      await t.pump();
      expect(
          t.widget<Text>(reason).data, zh ? '正在撤销授权…' : 'Revoking permission…');
      client.sendGate!.complete();
      await t.pumpAndSettle();
      client.queryGate = Completer<void>();
      await t.tap(find.text(zh ? '查询操作结果' : 'Query outcome'));
      await t.pump();
      expect(t.widget<Text>(reason).data,
          zh ? '正在查询操作结果…' : 'Querying the operation receipt…');
      client.queryGate!.complete();
      await t.pumpAndSettle();
      expect(client.sends, 1);
      expect(client.queries, 1);
    });

    testWidgets('Preview explains an expired review in ${language.name}',
        (t) async {
      var now = 1800000000000;
      final client = Grants()..reviewDeadlineUnixMs = now + 5000;
      await show(t, client,
          language: language, nowMs: () => now, scoped: status(now + 50000));
      await review(t);
      now += 5001;
      await t.pump(const Duration(milliseconds: 5001));
      expect(find.byKey(const Key('grant-confirm')), findsNothing);
      expect(
          find.text(language == AppLanguage.zh
              ? '已保留选择。请重新预览后确认。'
              : 'Choices kept. Review again before confirming.'),
          findsOneWidget);
      await closeReview(t);
      expect(
          t
              .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
              .groupValue,
          'Proxy');
      expect(find.byKey(const Key('grant-snapshot-stale')), findsNothing);
      expect(client.sends, 0);
    });
  }

  testWidgets('The suggested group still requires a permission before preview',
      (tester) async {
    final client = Grants();
    await show(tester, client);
    final preview = find.byKey(const Key('grant-preview'));
    final missing = find.byKey(const Key('grant-preview-reason'));
    expect(
        tester
            .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
            .groupValue,
        'Proxy');
    expect(tester.getCenter(missing).dy, tester.getCenter(preview).dy);
    expect(tester.getTopRight(missing).dx,
        lessThan(tester.getTopLeft(preview).dx));
    tester.view.physicalSize = const Size(360, 780);
    await tester.pumpAndSettle();
    expect(tester.getBottomLeft(missing).dy,
        lessThanOrEqualTo(tester.getTopLeft(preview).dy));
    tester.view.physicalSize = const Size(1100, 1800);
    await tester.pumpAndSettle();
    await openGrantBoundaries(tester);
    expect(tester.widget<Text>(missing).data, '至少允许一项行为');
    await tester.ensureVisible(find.byKey(const Key('grant-within')));
    await tester.tap(find.byKey(const Key('grant-within')));
    await tester.pumpAndSettle();
    expect(missing, findsNothing);
    expect(tester.widget<OutlinedButton>(preview).onPressed, isNotNull);
    expect(client.previews, 0);
    expect(client.sends, 0);
  });

  testWidgets('another connected profile cannot supply initial grant source',
      (t) async {
    final c = Grants();
    await show(t, c, sourceProfile: 'other');
    expect(c.choiceReads, 0);
    expect(c.sends, 0);
    expect(find.textContaining('当前范围来源尚未确认'), findsOneWidget);
    expect(find.textContaining('连接此配置后'), findsNothing);
    expect(
        t
            .widget<OutlinedButton>(
                find.byKey(const Key('grant-refresh-scope')))
            .onPressed,
        isNotNull);
    expect(c.previews, 0);
    expect(c.prepares, 0);
  });
  testWidgets(
      'Preview is separate from Confirm and every permission is explicit',
      (t) async {
    final c = Grants();
    await show(t, c);
    await review(t);
    expect(c.previews, 1);
    expect(c.sends, 0);
    final p = c.lastPreview!.permissions;
    expect(p.hasWithinOriginalGroup() && p.withinOriginalGroup, true);
    expect(
        p.hasDirectToProxy() &&
            p.hasProxyToDirect() &&
            p.hasActiveProbe() &&
            p.hasHedge(),
        true);
    expect(
        p.directToProxy || p.proxyToDirect || p.activeProbe || p.hedge, false);
    expectInViewport(t, find.byKey(const Key('grant-confirm')));
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pumpAndSettle();
    expect(c.sends, 1);
    expectInViewport(t, find.byKey(const Key('grant-save-outcome')));
    await t.tap(find.byKey(const Key('grant-save-done')));
    await t.pumpAndSettle();
    expect(find.text('暂无最新数据'), findsOneWidget);
  });
  testWidgets('permission edit invalidates the old review without writing',
      (t) async {
    final c = Grants();
    await show(t, c);
    await review(t);
    expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
    await closeReview(t);
    await t.ensureVisible(find.byKey(const Key('grant-within')));
    await t.tap(find.byKey(const Key('grant-within')));
    await t.pump();
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(c.sends, 0);
  });
  testWidgets('failed source refresh invalidates the previous review',
      (t) async {
    final c = Grants();
    await show(t, c);
    await review(t);
    expect(find.byKey(const Key('grant-confirm')), findsOneWidget);
    await closeReview(t);
    c.staleChoiceFailures = 3;
    await t.ensureVisible(find.byTooltip('刷新'));
    await t.tap(find.byTooltip('刷新'));
    await t.pumpAndSettle();
    expect(find.byKey(const Key('grant-error')), findsOneWidget);
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expect(c.previews, 1);
    expect(c.sends, 0);
  });
  testWidgets('lost Confirm result offers only query and never resubmits',
      (t) async {
    final c = Grants()..pending = true;
    await show(t, c);
    await review(t);
    expectInViewport(t, find.byKey(const Key('grant-confirm')));
    await t.tap(find.byKey(const Key('grant-confirm')));
    await t.pumpAndSettle();
    expect(c.sends, 1);
    expect(find.byKey(const Key('grant-confirm')), findsNothing);
    expectInViewport(t, find.byKey(const Key('grant-review-query')));
    await t.tap(find.byKey(const Key('grant-review-query')));
    await t.pumpAndSettle();
    expect(c.queries, 1);
    expect(c.sends, 1);
  });
  testWidgets('late source read after page disposal cannot submit an operation',
      (t) async {
    final c = Grants();
    final source =
        Completer<({RuntimeConfigView config, TunnelStatusView tunnel})>();
    final operations = TargetOperationCoordinator(
        store: CacheIntentStore(),
        clearClient: null,
        verificationClient: null,
        enhancementGrantClient: c);
    await operations.refresh();
    addTearDown(operations.dispose);
    await t.pumpWidget(AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: EnhancementGrantsPage(
                client: c,
                operations: operations,
                profileId: 'p',
                profileName: 'Personal YAML',
                isCurrent: () => true,
                loadSource: () => source.future))));
    await t.pump();
    expect(c.choiceReads, 0);
    await t.pump(const Duration(milliseconds: 150));
    expect(find.byKey(const Key('experience-load-skeleton')), findsOneWidget);
    expect(find.byKey(const Key('grant-refresh-scope')), findsNothing);
    expect(find.textContaining('连接此配置后'), findsNothing);
    await t.pumpWidget(const SizedBox());
    source.complete((
      config: config(),
      tunnel: tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: 'p',
          monitor: RuntimeMonitorStatusView(
              connectionState: RuntimeMonitorConnectionStateView.connected,
              routeAuthoritySource: RouteAuthoritySourceView(
                  ownerEpoch: 'rm1:${'a' * 32}:1',
                  artifactSha256: h(),
                  profileId: 'p')))
    ));
    await t.pumpAndSettle();
    expect(c.choiceReads, 0);
    expect(c.previews, 0);
    expect(c.sends, 0);
    expect(t.takeException(), isNull);
  });
}
