import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/daily_match_card.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/temporary_target_route_panel.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/temporary_target_route_models.dart';
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/rules/ordinary_traffic_scope.dart';
import 'support/product_test_fonts.dart';
import 'support/target_evidence_fixtures.dart';
import 'support/tunnel_status_fixtures.dart';
import 'enhancement_grants_page_test.dart' show h, config, grantAuthorityTunnel;
import 'ordinary_target_observation_page_test.dart'
    show ordinaryEvent, ordinarySummary, controls;
import 'ordinary_traffic_setup_test.dart' show OrdinaryHost, rule;

class _CatalogHost extends OrdinaryHost {
  _CatalogHost(super.rows);
  String catalog = h();

  @override
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
          pb.ReadEnhancementGrantChoicesRequest request) async =>
      (await super.choices(request))..catalogIdentitySha256 = catalog;
}

class _UnreadableTemporary extends Fake
    implements TemporaryTargetRouteClientPort {
  @override
  Future<TemporaryTargetRoutesView> readTarget(
      String profileId, TargetIdentityView target) async {
    throw StateError('No temporary routing status in this fixture');
  }
}

void main() {
  setUpAll(loadProductTestFonts);

  testWidgets('rotating the detail snapshot keeps its reviewed rule catalog',
      (t) async {
    final profile = targetFixtureProfile('p');
    final observations = TargetEvidenceFixtureClient(profile: profile);
    addTearDown(observations.targetOperations.dispose);
    final host = _CatalogHost([
      for (var i = 0; i < 511; i++) rule(i)..originalAdapter = 'original-group',
      rule(511, kind: 'Match'),
    ]);
    TargetEvidencePageView detail(int snapshot, int ruleIndex) {
      return targetFixturePage(
        profile: profile,
        details: true,
        snapshot: 'observation-$snapshot',
        items: [
          ordinarySummary(
              event: ordinaryEvent(
            observedMs: 1788830000000 + snapshot,
            ruleIndex: ruleIndex,
            ruleType: 'Domain',
          )),
        ],
      );
    }

    TunnelStatusView tunnel() => tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: profile.id,
          monitor: RuntimeMonitorStatusView(
            connectionState: RuntimeMonitorConnectionStateView.connected,
            routeAuthoritySource:
                grantAuthorityTunnel().runtime.monitor!.routeAuthoritySource,
            adaptiveRoutePlan: AdaptiveRoutePlanStatusView(
              installed: true,
              defaultEntryAbsent: true,
              profileId: profile.id,
              profileContentSha256: profile.contentSha256,
              catalogIdentitySha256: host.catalog,
              canonicalPolicySha256: h(),
              networkContextId: 'current-network',
              generation: 1,
              planCount: 0,
              droppedPlanCount: 0,
              validUntilUnixMs: 1999999999999,
              templateCount: 0,
              targetPlanCount: 0,
              overlayPlanCount: 0,
              enforcementMode: AdaptiveRouteEnforcementModeView.observe,
            ),
          ),
        );
    final authority = ValueNotifier(0);
    addTearDown(authority.dispose);
    observations.firstDetails = detail(1, 10);
    await t.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          home: TargetDetailsPage(
        client: observations,
        profile: profile,
        target: targetFixtureIdentity,
        connectionControlsBuilder: controls,
        onOpenDiagnostics: () {},
        onChanged: (_) {},
        isCurrentOwner: () => true,
        authority: authority,
        targetOperations: observations.targetOperations,
        dailyRoutingClient: host,
        onOpenDailyRule: (_) {},
        readDailyTunnelStatus: tunnel,
        temporaryClient: _UnreadableTemporary(),
        loadTemporaryAuthoritySource: () async =>
            (config: config(), tunnel: tunnel()),
        reviewedConfigurationRevision: h(),
      )),
    ));
    await t.pumpAndSettle();
    final card = find.byType(DailyMatchCard);
    final originalState = t.state(card);
    const pages = [0, 128, 256, 384];
    expect(host.offsets, pages);
    expect(find.textContaining('Exact domain site10.example'), findsOneWidget);

    // This is the existing detail readback after a target operation.
    Future<void> readBack(int snapshot, int ruleIndex) async {
      observations.firstDetails = detail(snapshot, ruleIndex);
      t
          .widget<TemporaryTargetRoutePanel>(
              find.byType(TemporaryTargetRoutePanel))
          .onChanged(targetFixtureVersion);
      await t.pumpAndSettle();
    }

    await readBack(2, 10);
    expect(observations.detailReads, 2);
    expect(t.state(card), same(originalState));
    expect(host.offsets, pages);

    await readBack(3, 11);
    expect(find.textContaining('Exact domain site11.example'), findsOneWidget);
    expect(host.offsets, [...pages, ...pages]);

    host.catalog = h('b');
    // The authority update may occur with an unchanged observation snapshot.
    authority.value++;
    await t.pumpAndSettle();
    expect(host.offsets, [...pages, ...pages, ...pages]);

    await t.tap(find.byKey(const Key('target-details-refresh')));
    await t.pumpAndSettle();
    expect(host.offsets, [...pages, ...pages, ...pages, ...pages]);
    expect(host.previews, 0);
    expect(host.sends, 0);
    expect(t.takeException(), isNull);
  });

  for (final same in [true, false]) {
    testWidgets(
        'older actual visit is explained and only its current matching rule can open: $same',
        (t) async {
      final host = OrdinaryHost([
        rule(0)..value = 'fixed.example',
        rule(1)..value = 'download.example',
        rule(2, kind: 'Match')
      ]);
      const target = TargetIdentityView(
          kind: 'domain',
          value: 'download.example',
          port: 443,
          protocol: 'tcp',
          family: 'any');
      final old = pb.RuntimeEnhancementTargetCacheEntry(
          target: enhancementCacheTarget(target),
          observedAtUnixMs: Int64(1),
          source: pb.RuntimeEnhancementTargetCacheSource(
              configurationRevision: h(),
              bindingOrdinal: 1,
              ruleSpace: 'main',
              ruleFingerprint: same ? h() : h('b'),
              originalAdapter: 'Review'));
      DailyRuleHint? opened;
      const preview = Key('configured-rule-card-preview');
      await t.pumpWidget(AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: Scaffold(
                  body: Align(
                alignment: Alignment.topCenter,
                child: RepaintBoundary(
                  key: preview,
                  child: ColoredBox(
                    color: NetPilotTheme.canvas,
                    child: SizedBox(
                      width: 393,
                      child: Padding(
                        padding: const EdgeInsets.fromLTRB(12, 12, 12, 0),
                        child: DailyMatchCard(
                            profile: targetFixtureProfile('p'),
                            target: target,
                            revision: h(),
                            client: host,
                            scoped: old,
                            source: () async => (
                                  config: config(),
                                  tunnel: grantAuthorityTunnel()
                                ),
                            current: () => true,
                            open: (v) => opened = v),
                      ),
                    ),
                  ),
                ),
              )))));
      await t.pumpAndSettle();
      final section = find.ancestor(
        of: find.text('原配置匹配'),
        matching: find.byType(ExperienceSection),
      );
      expect(section, findsOneWidget);
      if (same) {
        expect(find.textContaining('精确域名 download.example'), findsOneWidget);
        await expectLater(
            find.byKey(preview),
            matchesGoldenFile(
                'goldens/access_workspace_configured_rule_zh.png'));
        await t.tap(find.text('查看这条规则的选路范围'));
        expect(opened!.matches(host.rows[1]), true);
      } else {
        expect(find.textContaining('原出口是'), findsOneWidget);
        expect(find.text('查看这条规则的选路范围'), findsNothing);
      }
      expect(host.previews, 0);
      expect(host.sends, 0);
    });
  }
}
