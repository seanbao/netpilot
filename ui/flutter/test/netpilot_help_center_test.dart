import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/help/netpilot_help_center.dart';

import 'support/product_test_fonts.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);
  for (final language in AppLanguage.values) {
    for (final size in const [
      Size(320, 640),
      Size(360, 780),
      Size(760, 840),
      Size(854, 604),
      Size(1070, 760)
    ]) {
      testWidgets(
          'All six Help topics show requested content and close $size $language',
          (tester) async {
        tester.view.physicalSize = size;
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.reset);
        final t = AppStrings(language);
        await tester.pumpWidget(AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                theme: NetPilotTheme.data(),
                home: Scaffold(
                    body: Builder(
                        builder: (context) => TextButton(
                            child: const Text('Help Test'),
                            onPressed: () =>
                                showNetPilotHelpCenter(context)))))));
        await tester.tap(find.text('Help Test'));
        await tester.pumpAndSettle();
        final wide = size.width >= 660;
        final close = find
            .bySemanticsIdentifier(netPilotHelpCenterCloseSemanticsIdentifier);
        final anchor = tester.getTopLeft(close);
        final content = {
          t.helpGettingStarted: t.helpStepImport,
          t.helpUnderstandStatus: t.helpStatusEvidenceBoundary,
          t.helpRoutingAndYaml: t.helpRoutingPlan,
          t.helpStrategiesAndRules: t.helpStrategies,
          t.helpDiagnosticsAndRecovery: t.helpDiagnosticsRefresh,
          t.helpGlossary: t.helpGlossaryProfile,
        };
        String? previous;
        for (final entry in content.entries) {
          final item = find.text(entry.key);
          await Scrollable.ensureVisible(tester.element(item), alignment: .25);
          await tester.pumpAndSettle();
          final tile =
              find.ancestor(of: item, matching: find.byType(InkWell)).first;
          expect(tester.getSize(tile).height, greaterThanOrEqualTo(48));
          final menu = tester.getTopLeft(tile);
          if (previous != null) {
            await tester.tap(item.hitTestable());
            await tester.pumpAndSettle();
            expect(find.text(previous), findsNothing);
          }
          expect(find.text(entry.value), findsOneWidget);
          if (entry.key == t.helpUnderstandStatus) {
            expect(find.text(t.helpStatusZeroReroutes), findsOneWidget);
          }
          if (entry.key == t.helpRoutingAndYaml) {
            expect(find.text(t.helpRoutingPriority), findsOneWidget);
            expect(find.text(t.helpRoutingComparisons), findsOneWidget);
          }
          expect(item.hitTestable(), findsOneWidget);
          expect(tester.getTopLeft(close), anchor);
          if (wide) expect(tester.getTopLeft(tile), menu);
          if (!wide) {
            await tester.tap(item.hitTestable());
            await tester.pumpAndSettle();
            expect(find.text(entry.value), findsNothing);
          }
          previous = entry.value;
          expect(tester.takeException(), isNull);
        }
        await tester.tap(find
            .bySemanticsIdentifier(netPilotHelpCenterCloseSemanticsIdentifier)
            .hitTestable());
        await tester.pumpAndSettle();
        expect(find.byType(NetPilotHelpCenterSheet), findsNothing);
      });
    }
  }
}
