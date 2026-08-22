import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/profile/profile_widgets.dart';

void main() {
  for (final language in AppLanguage.values) {
    testWidgets(
        'same-name profiles identify the selected delete record in ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      final added =
          DateTime(2026, 10, 12, 10, 0, 5).millisecondsSinceEpoch ~/ 1000;
      final original = _summary('original-private-id', added);
      final copy = _summary('restored-private-id', added + 14, active: true);
      final profiles = [copy, original];
      final selected = <String>[];
      final deleted = <String>[];
      await tester.pumpWidget(_wrap(language, Builder(builder: (context) {
        return ProfileManagerCard(
          profiles: profiles,
          currentProfile: null,
          busy: false,
          tunnelStatus: TunnelStatusView.stopped(),
          onSelectProfile: (summary) => selected.add(summary.id),
          onRenameProfile: (_) {},
          onDeleteProfile: (summary) async {
            if (await HomeDialogs(context)
                .confirmDeleteProfile(summary, profiles: profiles)) {
              deleted.add(summary.id);
            }
          },
        );
      })));
      await tester.pumpAndSettle();

      final oldTime =
          '${t.isZh ? '内容导入于' : 'Content imported'} 2026-10-12 10:00:05';
      final newTime =
          '${t.isZh ? '内容导入于' : 'Content imported'} 2026-10-12 10:00:19';
      expect(find.text(oldTime), findsOneWidget);
      expect(find.text(newTime), findsOneWidget);
      expect(find.text('Work'), findsNWidgets(2));
      expect(find.text(original.id), findsNothing);
      expect(find.text(copy.id), findsNothing);

      Finder tile(ProfileSummaryView summary) => find.ancestor(
          of: find.byKey(ValueKey('profile-record-context-${summary.id}')),
          matching: find.byType(ListTile));
      await tester.tap(tile(original));
      await tester.pumpAndSettle();
      expect(selected, [original.id]);
      Future<void> openDelete(ProfileSummaryView summary) async {
        await tester.tap(find.descendant(
            of: tile(summary), matching: find.byIcon(Icons.more_horiz)));
        await tester.pumpAndSettle();
        await tester.tap(find.text(t.deleteProfile));
        await tester.pumpAndSettle();
      }

      await openDelete(original);
      final dialog = find.byType(AlertDialog);
      expect(
          find.descendant(of: dialog, matching: find.textContaining(oldTime)),
          findsOneWidget);
      expect(
          find.descendant(of: dialog, matching: find.textContaining(newTime)),
          findsNothing);
      expect(
          find.descendant(
              of: dialog,
              matching: find.textContaining(
                  t.isZh ? '未选择的配置' : 'Not currently selected')),
          findsOneWidget);
      expect(deleted, isEmpty);
      await tester.tap(find.widgetWithText(TextButton, t.cancel));
      await tester.pumpAndSettle();
      expect(deleted, isEmpty);
      expect(find.text('Work'), findsNWidgets(2));

      await openDelete(copy);
      expect(
          find.descendant(of: dialog, matching: find.textContaining(newTime)),
          findsOneWidget);
      expect(
          find.descendant(of: dialog, matching: find.textContaining(oldTime)),
          findsNothing);
      expect(
          find.descendant(
              of: dialog,
              matching: find.textContaining(
                  t.isZh ? '当前选择的配置' : 'Currently selected profile')),
          findsOneWidget);
      await tester.tap(find.widgetWithText(FilledButton, t.deleteProfile));
      await tester.pumpAndSettle();
      expect(deleted, [copy.id]);
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets(
        'same profile content update shows import time without claiming a new creation in ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      final firstImport =
          DateTime(2026, 10, 18, 1, 53).millisecondsSinceEpoch ~/ 1000;
      final nextImport =
          DateTime(2026, 10, 18, 2, 6).millisecondsSinceEpoch ~/ 1000;
      final original = _summary('stable-private-id', firstImport);
      final updated = ProfileSummaryView(
        id: original.id,
        sourceName: original.sourceName,
        engine: original.engine,
        configHash: 'updated-config-hash',
        importedAt: nextImport,
        updatedAt: nextImport + 5,
        contentSizeBytes: 234,
        contentSha256: 'updated-content-hash',
        nodeCount: 0,
        proxyGroupCount: 1,
        ruleCount: 2,
        warningCount: 0,
        active: false,
      );
      final deleted = <String>[];
      Future<void> openDelete(ProfileSummaryView summary) async {
        await tester.pumpWidget(_wrap(language, Builder(builder: (context) {
          return ProfileManagerCard(
            profiles: [summary],
            currentProfile: null,
            busy: false,
            tunnelStatus: TunnelStatusView.stopped(),
            onSelectProfile: (_) {},
            onRenameProfile: (_) {},
            onDeleteProfile: (selected) async {
              if (await HomeDialogs(context)
                  .confirmDeleteProfile(selected, profiles: [summary])) {
                deleted.add(selected.id);
              }
            },
          );
        })));
        await tester.pumpAndSettle();
        // Unique cards stay compact; the destructive action discloses context.
        expect(find.byKey(ValueKey('profile-record-context-${summary.id}')),
            findsNothing);
        await tester.tap(find.byIcon(Icons.more_horiz));
        await tester.pumpAndSettle();
        await tester.tap(find.text(t.deleteProfile));
        await tester.pumpAndSettle();
      }

      await openDelete(original);
      final importLabel = t.isZh ? '内容导入于' : 'Content imported';
      expect(find.textContaining('$importLabel 2026-10-18 01:53:00'),
          findsOneWidget);
      await tester.tap(find.widgetWithText(TextButton, t.cancel));
      await tester.pumpAndSettle();
      expect(deleted, isEmpty);

      await openDelete(updated);
      expect(find.textContaining('$importLabel 2026-10-18 02:06:00'),
          findsOneWidget);
      expect(
          find.textContaining(
              '${t.isZh ? '最近更新' : 'Last updated'} 2026-10-18 02:06:05'),
          findsOneWidget);
      expect(find.textContaining('2026-10-18 01:53:00'), findsNothing);
      expect(find.textContaining(t.isZh ? '添加于' : 'Added '), findsNothing);
      expect(find.text(updated.id), findsNothing);
      await tester.tap(find.widgetWithText(FilledButton, t.deleteProfile));
      await tester.pumpAndSettle();
      expect(deleted, [original.id]);
    });
  }

  for (final unknownTime in [false, true]) {
    testWidgets(
        'same-name equal-time records retain distinct snapshot positions: unknown=$unknownTime',
        (tester) async {
      final stamp = unknownTime
          ? 0
          : DateTime(2026, 10, 12, 10).millisecondsSinceEpoch ~/ 1000;
      final first = _summary('first-private-id', stamp);
      final second = _summary('second-private-id', stamp);
      final profiles = [first, second];
      await tester.pumpWidget(_wrap(AppLanguage.zh, Builder(builder: (context) {
        return ProfileManagerCard(
          profiles: profiles,
          currentProfile: null,
          busy: false,
          tunnelStatus: TunnelStatusView.stopped(),
          onSelectProfile: (_) {},
          onRenameProfile: (_) {},
          onDeleteProfile: (summary) => HomeDialogs(context)
              .confirmDeleteProfile(summary, profiles: profiles),
        );
      })));
      await tester.pumpAndSettle();
      expect(find.textContaining('同名条目 1/2'), findsOneWidget);
      expect(find.textContaining('同名条目 2/2'), findsOneWidget);
      if (unknownTime) {
        expect(find.textContaining('保存时间未记录'), findsNWidgets(2));
        expect(find.textContaining('1970'), findsNothing);
      }
      final secondTile = find.ancestor(
          of: find.byKey(ValueKey('profile-record-context-${second.id}')),
          matching: find.byType(ListTile));
      await tester.tap(find.descendant(
          of: secondTile, matching: find.byIcon(Icons.more_horiz)));
      await tester.pumpAndSettle();
      await tester.tap(find.text('删除配置'));
      await tester.pumpAndSettle();
      expect(
          find.descendant(
              of: find.byType(AlertDialog),
              matching: find.textContaining('同名条目 2/2')),
          findsOneWidget);
      expect(
          find.descendant(
              of: find.byType(AlertDialog),
              matching: find.textContaining('同名条目 1/2')),
          findsNothing);
      await tester.tap(find.widgetWithText(TextButton, '取消'));
      await tester.pumpAndSettle();
    });
  }

  testWidgets('unique profile cards keep their compact summary',
      (tester) async {
    final summary = _summary('unique-private-id', 1791800000);
    await tester.pumpWidget(_wrap(
        AppLanguage.zh,
        ProfileManagerCard(
          profiles: [summary],
          currentProfile: null,
          busy: false,
          tunnelStatus: TunnelStatusView.stopped(),
          onSelectProfile: (_) {},
          onRenameProfile: (_) {},
          onDeleteProfile: (_) {},
        )));
    expect(find.byKey(ValueKey('profile-record-context-${summary.id}')),
        findsNothing);
    expect(find.byTooltip('配置操作：Work'), findsOneWidget);
  });
}

Widget _wrap(AppLanguage language, Widget child) => AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          home: Scaffold(body: SingleChildScrollView(child: child))),
    );

ProfileSummaryView _summary(String id, int added, {bool active = false}) =>
    ProfileSummaryView(
      id: id,
      sourceName: 'Work',
      engine: 'mihomo',
      configHash: 'same-config-hash',
      importedAt: added,
      updatedAt: added,
      contentSizeBytes: 123,
      contentSha256: 'same-content-hash',
      nodeCount: 0,
      proxyGroupCount: 1,
      ruleCount: 1,
      warningCount: 0,
      active: active,
    );
