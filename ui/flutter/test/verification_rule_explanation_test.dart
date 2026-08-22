import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/verification_rule_explanation.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/target_rule_explanation_validation.dart';

void main() {
  test('actual rule and unknown barrier remain distinct from later predicates',
      () {
    final response = _response();
    validateTargetRuleExplanation(response);
    final bad = <pb.VerifyRuntimeTargetResponse>[];
    bad.add(response.deepCopy()..ruleExplanation.later[0].index = 3);
    bad.add(response.deepCopy()..ruleExplanation.complete = true);
    bad.add(response.deepCopy()..ruleExplanation.rowsTruncated = true);
    bad.add(response.deepCopy()
      ..ruleExplanation.later[0].predicateResult = 'unknown');
    bad.add(response.deepCopy()
      ..ruleExplanation.matchedFingerprint = 'sha256:${'f' * 64}');
    bad.add(
        response.deepCopy()..ruleExplanation.validUntilUnixMs += Int64(120001));
    bad.add(response.deepCopy()..comparisonIdentitySha256 = '');
    for (final item in bad) {
      expect(() => validateTargetRuleExplanation(item), throwsFormatException);
    }
    response.ruleExplanation = pb.RuntimeTargetRuleExplanation(
        status: 'unavailable', reasonCode: 'source_changed_or_expired');
    validateTargetRuleExplanation(response);
    response.ruleExplanation.later.add(_row(1, 'matches'));
    expect(
        () => validateTargetRuleExplanation(response), throwsFormatException);
  });

  for (final language in AppLanguage.values) {
    for (final scale in [1.0, 1.3, 2.0]) {
      testWidgets('rule explanation ${language.name} at $scale',
          (tester) async {
        await _pump(tester, _response().ruleExplanation,
            language: language, scale: scale);
        final zh = language == AppLanguage.zh;
        expect(
            find.textContaining(zh ? '本次验证先命中第 1 条规则' : 'first matched rule 1'),
            findsOneWidget);
        expect(find.textContaining(zh ? '但本次没有执行' : 'but was not executed'),
            findsOneWidget);
        final details = find.text(zh ? '查看规则顺序' : 'View rule order');
        await tester.ensureVisible(details);
        await tester.tap(details);
        await tester.pumpAndSettle();
        expect(
            find.textContaining(
                zh ? '条件未知 · 未执行' : 'Predicate unknown · Not executed'),
            findsOneWidget);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }
  }

  testWidgets('expiry hides stale rows without a user refresh or any request',
      (tester) async {
    final value = _response().ruleExplanation
      ..validUntilUnixMs = Int64(DateTime.now().millisecondsSinceEpoch + 1000);
    await _pump(tester, value);
    expect(find.textContaining('本次验证先命中'), findsOneWidget);
    await tester.pump(const Duration(milliseconds: 1200));
    expect(find.textContaining('这次规则解释已失效'), findsOneWidget);
    expect(find.textContaining('本次验证先命中'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('current owner loss does not display retained rows as current',
      (tester) async {
    await _pump(tester, _response().ruleExplanation, owner: false);
    expect(find.textContaining('这次规则解释已失效'), findsOneWidget);
    expect(find.textContaining('本次验证先命中'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}

Future<void> _pump(WidgetTester tester, pb.RuntimeTargetRuleExplanation value,
    {AppLanguage language = AppLanguage.zh,
    double scale = 1,
    bool owner = true}) async {
  tester.view.physicalSize = const Size(360, 640);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(AppStringsScope(
    language: language,
    onLanguageChanged: (_) {},
    child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: MediaQuery(
          data: MediaQueryData(textScaler: TextScaler.linear(scale)),
          child: Scaffold(
              body: SingleChildScrollView(
                  padding: const EdgeInsets.all(16),
                  child: VerificationRuleExplanationCard(
                      explanation: value, currentOwner: owner))),
        )),
  ));
}

pb.RuntimeTargetRuleShadowRow _row(int index, String predicate) =>
    pb.RuntimeTargetRuleShadowRow(
        index: index,
        fingerprint: 'sha256:${'b' * 64}',
        path: 'DIRECT',
        predicateResult: predicate);

pb.VerifyRuntimeTargetResponse _response() {
  final now = DateTime.now().millisecondsSinceEpoch;
  return pb.VerifyRuntimeTargetResponse(
    disposition: 'completed',
    comparisonIdentitySha256: 'sha256:${'a' * 64}',
    originalAdapter: 'Imported proxy group',
    ruleFingerprint: 'sha256:${'c' * 64}',
    endedUnixNs: Int64(now) * Int64(1000000),
    ruleExplanation: pb.RuntimeTargetRuleExplanation(
      status: 'available',
      reasonCode: 'same_match_snapshot',
      snapshotSha256: 'sha256:${'d' * 64}',
      configurationRevision: 'sha256:${'e' * 64}',
      nativeRevision: 'sha256:${'f' * 64}',
      matchedIndex: 0,
      matchedFingerprint: 'sha256:${'c' * 64}',
      originalPath: 'Imported proxy group',
      totalRules: 5,
      later: [_row(1, 'matches'), _row(2, 'unknown')],
      capturedAtUnixMs: Int64(now),
      validUntilUnixMs: Int64(now + 60000),
    ),
  );
}
