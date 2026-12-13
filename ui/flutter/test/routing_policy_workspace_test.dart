import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/rules/routing_policy_workspace.dart';

import 'support/product_test_fonts.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);

  for (final language in AppLanguage.values) {
    testWidgets(
        'Policy remains open across fold and resize in ${language.name}',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(812, 898);
      addTearDown(tester.view.reset);
      final actions = <String>[];
      const status = Key('status');
      const details = Key('details');
      await tester.pumpWidget(AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: Scaffold(
            body: RoutingPolicyWorkspace(
              status: const SizedBox(key: status, height: 180),
              onOpenCustom: () => actions.add('custom'),
              onOpenGrants: () => actions.add('grants'),
              onOpenLearning: () => actions.add('learning'),
              overview: const Card(
                child: ExpansionTile(
                    title: Text('Scope'),
                    children: [SizedBox(key: details, height: 120)]),
              ),
            ),
          ),
        ),
      ));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Scope'));
      await tester.pumpAndSettle();
      final grants = find.byKey(const Key('original-rule-enhancement-entry'));
      for (final size in const [
        Size(812, 898),
        Size(360, 780),
        Size(1070, 760)
      ]) {
        tester.view.physicalSize = size;
        await tester.pumpAndSettle();
        expect(find.byKey(details), findsOneWidget);
        final summary = tester.getRect(find.byKey(status));
        final entry = tester.getRect(grants);
        if (size.width > 700) {
          expect(entry.left, greaterThan(summary.right));
        } else {
          expect(entry.top, greaterThan(summary.bottom));
        }
        expect(tester.takeException(), isNull);
      }
      for (final item in [
        grants,
        find.byKey(const Key('rules-enhancement-learning')),
        find.byKey(const Key('routing-custom-open'))
      ]) {
        await tester.ensureVisible(item);
        await tester.pumpAndSettle();
        expect(tester.getSize(item).height, greaterThanOrEqualTo(48));
        await tester.tap(item.hitTestable());
        await tester.pumpAndSettle();
      }
      expect(actions, ['grants', 'learning', 'custom']);
    });
  }
}
