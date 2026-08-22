import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/daily_match_card.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/rules/ordinary_traffic_scope.dart';
import 'support/target_evidence_fixtures.dart' show targetFixtureProfile;
import 'enhancement_grants_page_test.dart' show h, config, grantAuthorityTunnel;
import 'ordinary_traffic_setup_test.dart' show OrdinaryHost, rule;

void main() {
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
      await t.pumpWidget(AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: DailyMatchCard(
                      profile: targetFixtureProfile('p'),
                      target: target,
                      revision: h(),
                      client: host,
                      scoped: old,
                      source: () async =>
                          (config: config(), tunnel: grantAuthorityTunnel()),
                      current: () => true,
                      open: (v) => opened = v)))));
      await t.pumpAndSettle();
      expect(find.text('原配置匹配'), findsOneWidget);
      if (same) {
        expect(find.textContaining('Domain download.example'), findsOneWidget);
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
