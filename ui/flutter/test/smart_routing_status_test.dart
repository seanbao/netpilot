import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/routing_grant_status.dart';
import 'package:netpilot/rules/smart_routing_status_banner.dart';

import 'enhancement_grants_page_test.dart' show config, status;
import 'target_enhancement_grant_test.dart' show record, savedSlot;

class _GrantReads extends Fake implements EnhancementGrantClientPort {
  final reads = <Completer<pb.ReadEnhancementGrantsResponse>>[];
  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) {
    final read = Completer<pb.ReadEnhancementGrantsResponse>();
    reads.add(read);
    return read.future;
  }
}

void main() {
  testWidgets('configuration review never grants the new app an old permission',
      (tester) async {
    final client = _GrantReads();
    Future<void> show(String revision) => tester.pumpWidget(MaterialApp(
          home: RoutingGrantReader(
              client: client,
              profileId: 'p',
              configurationRevision: revision,
              child: Builder(builder: (context) {
                final status = RoutingGrantStatus.maybeOf(context)!;
                return Text([
                  status.active?.length,
                  status.reviewCount,
                  status.needsFullReview
                ].join('/'));
              })),
        ));
    pb.EnhancementGrantSlot pending([String kind = 'target']) => savedSlot(
        record(kind)..source.configurationRevision = 'old', 'needs_review')
      ..reason = 'configuration_changed';
    await show('current');
    client.reads.single.complete(pb.ReadEnhancementGrantsResponse(
        profileId: 'p',
        configurationRevision: 'current',
        slots: [
          pending(),
          pending()..record.source.profileId = 'unrelated',
          pending()..record.expiresAtUnixMs = Int64.ONE,
          pending()..record.origin = 'import',
          pending()..desiredState = 'revoked',
          pending()..desiredState = 'expired',
          pending()..reason = 'unrelated',
        ]));
    await tester.pumpAndSettle();
    expect(find.text('0/1/true'), findsOneWidget);
    await show('next');
    expect(find.text('null/0/false'), findsOneWidget);
    final match = pending('rule');
    match.record.scope.rule
      ..kind = 'MATCH'
      ..ruleSpace = 'main'
      ..value = ''
      ..originalAdapter = 'Proxy';
    match.record.permissions = pb.EnhancementGrantPermissions(
        withinOriginalGroup: false,
        hedge: false,
        activeProbe: false,
        directToProxy: false,
        proxyToDirect: true);
    client.reads.last.complete(pb.ReadEnhancementGrantsResponse(
        profileId: 'p', configurationRevision: 'next', slots: [match]));
    await tester.pumpAndSettle();
    expect(find.text('0/1/false'), findsOneWidget);
    await tester.pump(const Duration(seconds: 20));
    client.reads.last.completeError(StateError('unavailable'));
    await tester.pumpAndSettle();
    expect(find.text('null/0/false'), findsOneWidget);
  });

  testWidgets(
      'only explicitly confirmed current slots reach the routing status',
      (tester) async {
    final client = _GrantReads();
    Future<void> show(String revision) => tester.pumpWidget(MaterialApp(
          home: RoutingGrantReader(
              client: client,
              profileId: 'p',
              configurationRevision: revision,
              child: Builder(
                  builder: (context) => Text(
                      '${RoutingGrantStatus.maybeOf(context)?.active?.length}'))),
        ));
    await show('old');
    await show('current');
    final valid = record('rule')..source.configurationRevision = 'current';
    client.reads.last.complete(pb.ReadEnhancementGrantsResponse(
        profileId: 'p',
        configurationRevision: 'current',
        slots: [
          savedSlot(valid, 'active'),
          savedSlot(valid, 'revoked'),
          savedSlot(valid, 'imported_pending_review'),
          savedSlot(valid.deepCopy()..origin = 'import', 'active'),
          savedSlot(valid.deepCopy()..expiresAtUnixMs = Int64.ONE, 'active'),
          savedSlot(valid.deepCopy()..source.profileId = 'another', 'active'),
          savedSlot(
              valid.deepCopy()..source.configurationRevision = 'old', 'active'),
        ]));
    await tester.pumpAndSettle();
    expect(find.text('1'), findsOneWidget);
    client.reads.first.complete(pb.ReadEnhancementGrantsResponse(
        profileId: 'p', configurationRevision: 'old'));
    await tester.pumpAndSettle();
    expect(find.text('1'), findsOneWidget);
    await show('next');
    expect(find.text('null'), findsOneWidget);
    client.reads.last.complete(pb.ReadEnhancementGrantsResponse(
        profileId: 'other', configurationRevision: 'next'));
    await tester.pumpAndSettle();
    expect(find.text('null'), findsOneWidget);
    await tester.pump(const Duration(seconds: 20));
    client.reads.last.completeError(StateError('unavailable'));
    await tester.pumpAndSettle();
    expect(find.text('null'), findsOneWidget);
  });

  testWidgets(
      'paused and disconnected routing report saved permissions honestly',
      (tester) async {
    final runtime = config();
    final grant = record('group')..permissions.directToProxy = true;
    var resumes = 0;
    var enables = 0;
    final sample = status(DateTime.now().millisecondsSinceEpoch + 60000);
    RouteAuthoritySourceView source(
            {String profile = 'p', String? owner, String? artifact}) =>
        RouteAuthoritySourceView(
            profileId: profile,
            ownerEpoch: owner ?? sample.ownerEpoch,
            artifactSha256: artifact ?? sample.artifactSha256);
    Future<void> show(String id,
        {bool paused = false,
        bool connected = true,
        bool busy = false,
        bool disabled = false,
        List<pb.EnhancementGrantRecord>? grants,
        RouteAuthoritySourceView? authority,
        bool showBoundaryPills = true,
        ScopedEnhancementExecutionStatusView? execution,
        RoutingPolicyCompatibilityView compatibility =
            RoutingPolicyCompatibilityView.applicable}) async {
      final bundle = RoutingPolicyBundleView(
          profileId: 'p',
          mode: RoutingPolicyModeView.builtIn,
          builtIn: BuiltInPolicyRefView(id: id, version: 1),
          runtimePolicy: runtime.runtimePolicy,
          dynamicRulesEnabled: !paused,
          policySha256: 'policy',
          resolvedProfileContentSha256: 'profile',
          compatibility: RoutingPolicyCompatibilityView.applicable,
          issues: const [],
          migrationState: RoutingPolicyMigrationStateView.adopted);
      final candidate = BuiltInPolicyResolutionView(
          ref: const BuiltInPolicyRefView(id: 'large-transfer-v1', version: 1),
          displayNameKey: '',
          descriptionKey: '',
          iconKey: '',
          displayOrder: 0,
          compatibility: compatibility,
          issues: const [],
          requiresProxyPathSelection: false);
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: RoutingGrantStatus(
                      active: grants ?? [grant],
                      child: SmartRoutingStatusBanner(
                          config: runtime.copyWith(routingPolicy: bundle),
                          profileName: 'Profile',
                          paused: paused,
                          connected: connected,
                          execution: execution,
                          source: authority,
                          onResumeSmartRouting:
                              disabled ? () => enables++ : null,
                          showBoundaryPills: showBoundaryPills,
                          busy: busy,
                          catalog: BuiltInPolicyCatalogView(
                              profileId: 'p',
                              profileContentSha256: 'profile',
                              policies: [candidate],
                              stateVersion: runtime.stateVersion,
                              catalogSha256: ''),
                          onSelect: (_) => fail('Unexpected selection'),
                          onOpenGrants: () => fail('Unexpected authorization'),
                          onOpenCustom: () => resumes++))))));
    }

    await show('stable-v1', paused: true);
    expect(find.textContaining('Smart routing is paused'), findsOneWidget);
    expect(find.textContaining('Original YAML'), findsNothing);
    await tester.tap(find.text('Resume in advanced customization'));
    expect(resumes, 1);
    expect(find.byKey(const Key('smart-routing-mismatch')), findsNothing);
    expect(find.byKey(const Key('smart-routing-authorize-cta')), findsNothing);
    await show('stable-v1', paused: true, disabled: true);
    expect(enables, 0);
    await tester.tap(find.text('Enable smart routing'));
    expect(enables, 1);
    expect(resumes, 1);
    expect(find.text('Resume in advanced customization'), findsNothing);
    await show('stable-v1', grants: const []);
    expect(find.text('No rerouting permissions saved'), findsOneWidget);
    expect(find.textContaining('Original YAML'), findsNothing);
    expect(
        find.byKey(const Key('smart-routing-authorize-cta')), findsOneWidget);
    await show('stable-v1', showBoundaryPills: false);
    expect(find.text('DIRECT / proxy'), findsNothing);
    expect(find.textContaining('Loading status unconfirmed'), findsOneWidget);
    await show('stable-v1', execution: sample, authority: source());
    expect(find.textContaining('1 saved · 1 loaded'), findsOneWidget);
    await show('stable-v1',
        grants: [grant, record('rule')],
        execution: sample,
        authority: source());
    expect(find.textContaining('2 saved · 1 loaded'), findsOneWidget);
    expect(find.textContaining('Smart routing is active'), findsNothing);
    for (final mismatch in [
      null,
      source(profile: 'other'),
      source(owner: 'old'),
      source(artifact: 'old'),
    ]) {
      await show('stable-v1', execution: sample, authority: mismatch);
      expect(find.textContaining('Loading status unconfirmed'), findsOneWidget);
      expect(find.textContaining('1 loaded'), findsNothing);
    }
    await show('stable-v1', connected: false);
    expect(find.textContaining('Connect this profile'), findsOneWidget);
    await show('stable-v1', execution: status(1), authority: source());
    expect(find.textContaining('Loading status unconfirmed'), findsOneWidget);
    for (final id in ['stable-v1', 'direct-first-v1', 'proxy-first-v1']) {
      await show(id);
      expect(find.text('Switch to Large transfer'), findsOneWidget);
      await show(id, busy: true);
      expect(find.text('Switch to Large transfer'), findsNothing);
      await show(id,
          compatibility: RoutingPolicyCompatibilityView.templateUnavailable);
      expect(find.byKey(const Key('smart-routing-mismatch')), findsOneWidget);
      expect(find.text('Switch to Large transfer'), findsNothing);
    }
    await show('low-latency-v1');
    expect(find.byKey(const Key('smart-routing-mismatch')), findsNothing);
    grant.permissions.directToProxy = false;
    await show('stable-v1');
    expect(find.byKey(const Key('smart-routing-mismatch')), findsNothing);
  });
}
