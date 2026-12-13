import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/design/relief_background.dart';
import 'package:netpilot/profile/profile_setup_card.dart';

import 'support/product_test_fonts.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);

  testWidgets(
      'the first profile chooser exposes only real sources and blocks taps while busy',
      (tester) async {
    await precacheReliefBackground(tester);
    final calls = <String>[];
    Future<void> show({required bool enabled, bool localOnly = false}) async {
      await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: Scaffold(
            body: ReliefBackground(
              child: Center(
                child: SizedBox(
                  width: 324,
                  child: ProfileSetupCard(
                    title: const AppStrings(AppLanguage.zh)
                        .profileSourceRequiredTitle,
                    body: '选择配置来源',
                    illustrationSize: 140,
                    action: FirstProfileSources(
                      fileIdentifier: 'file',
                      onPickFile: () => calls.add('file'),
                      onImportSubscription:
                          localOnly ? null : () => calls.add('subscription'),
                      onRestoreBackup:
                          localOnly ? null : () => calls.add('backup'),
                      enabled: enabled,
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ));
      await tester.pumpAndSettle();
    }

    await show(enabled: true);
    final choices = [
      find.bySemanticsIdentifier('file'),
      find.bySemanticsIdentifier('netpilot.home.profile.import_subscription'),
      find.bySemanticsIdentifier('netpilot.home.profile.restore_backup'),
    ];
    await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
    for (final choice in choices) {
      await tester.tap(choice);
      await tester.pumpAndSettle();
    }
    expect(calls, ['file', 'subscription', 'backup']);
    calls.clear();
    await show(enabled: false);
    for (final choice in choices) {
      expect(
          tester
              .getSemantics(choice)
              .getSemanticsData()
              .hasAction(SemanticsAction.tap),
          isFalse);
      await tester.tapAt(tester.getCenter(choice));
    }
    expect(calls, isEmpty);

    await show(enabled: true, localOnly: true);
    expect(choices.first.hitTestable(), findsOneWidget);
    for (final absent in choices.skip(1)) {
      expect(absent, findsNothing);
    }
    expect(calls, isEmpty);
  });
}
