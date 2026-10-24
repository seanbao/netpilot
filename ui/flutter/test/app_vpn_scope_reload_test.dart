import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_scope/app_vpn_scope_page.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';

void main() {
  for (final olderFails in [false, true]) {
    testWidgets('late scope reload cannot erase current edits $olderFails',
        (tester) async {
      final client = _ReloadClient();
      await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: AppVpnScopePage(client: client, profileId: 'profile-a'),
        ),
      ));
      await tester.pumpAndSettle();
      final reload = tester.widget<TextButton>(
          find.widgetWithText(TextButton, 'Reload configuration'));
      // Two taps can use the same rendered callback before another frame. Both
      // are reads; preserving the newer read must not depend on request ordering.
      reload.onPressed!();
      reload.onPressed!();
      await tester.pump();
      expect(client.reads, hasLength(2));
      client.reads.last.complete(AppVpnScopeView(
          mode: 'include',
          packages: const ['org.browser.app'],
          configurationRevision: 'new-revision'));
      await tester.pumpAndSettle();
      final extra = find.byKey(const ValueKey('app-scope-org.other.app'));
      await tester.scrollUntilVisible(extra, 160,
          scrollable: find
              .descendant(
                  of: find.byKey(const Key('app-scope-scroll')),
                  matching: find.byType(Scrollable))
              .first);
      await tester.pumpAndSettle();
      await tester.tap(extra);
      await tester.pumpAndSettle();
      expect(tester.widget<CheckboxListTile>(extra).value, isTrue);
      if (olderFails) {
        client.reads.first.completeError(StateError('old scope read failed'));
      } else {
        client.reads.first.complete(AppVpnScopeView(
            mode: 'include',
            packages: const ['org.old.app'],
            configurationRevision: 'old-revision'));
      }
      await tester.pumpAndSettle();
      expect(tester.widget<CheckboxListTile>(extra).value, isTrue,
          reason: 'A retained older read must not replace the current edit');
      expect(
          tester
              .widget<CheckboxListTile>(
                  find.byKey(const ValueKey('app-scope-org.browser.app')))
              .value,
          isTrue);
      expect(find.byKey(const ValueKey('app-scope-org.old.app')), findsNothing);
      expect(find.byKey(const Key('app-scope-error')), findsNothing);
      expect(client.writes, 0);
      expect(tester.takeException(), isNull);
    });
  }

  for (final olderFails in [false, true]) {
    testWidgets('older read cannot settle a newer pending reload $olderFails',
        (tester) async {
      final client = _ReloadClient();
      await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: AppVpnScopePage(client: client, profileId: 'profile-a'),
        ),
      ));
      await tester.pumpAndSettle();
      final reload = tester.widget<TextButton>(
          find.widgetWithText(TextButton, 'Reload configuration'));
      reload.onPressed!();
      reload.onPressed!();
      await tester.pump();
      expect(client.reads, hasLength(2));
      if (olderFails) {
        client.reads.first.completeError(StateError('old scope read failed'));
      } else {
        client.reads.first.complete(AppVpnScopeView(
            mode: 'include',
            packages: const ['org.old.app'],
            configurationRevision: 'old-revision'));
      }
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));
      final skeleton = find.byKey(const Key('experience-load-skeleton'));
      expect(skeleton, findsNothing);
      await tester.pump(const Duration(milliseconds: 50));
      expect(skeleton, findsOneWidget);
      expect(find.byKey(const Key('app-scope-error')), findsNothing);
      expect(find.byKey(const Key('app-scope-save')), findsNothing);
      client.reads.last.complete(AppVpnScopeView(
          mode: 'include',
          packages: const ['org.browser.app'],
          configurationRevision: 'new-revision'));
      await tester.pumpAndSettle();
      expect(skeleton, findsNothing);
      expect(find.byKey(const Key('app-scope-error')), findsNothing);
      expect(find.byKey(const Key('app-scope-save')), findsOneWidget);
      expect(client.writes, 0);
      expect(tester.takeException(), isNull);
    });
  }
}

class _ReloadClient implements DailyUseClientPort {
  bool firstRead = true;
  int writes = 0;
  final reads = <Completer<AppVpnScopeView>>[];

  @override
  Future<AppVpnScopeView> appVpnScope(String profileId) {
    if (firstRead) {
      firstRead = false;
      return Future.error(StateError('initial read unavailable'));
    }
    final read = Completer<AppVpnScopeView>();
    reads.add(read);
    return read.future;
  }

  @override
  Future<List<InstalledAppView>> installedApps() async => const [
        InstalledAppView(packageName: 'org.browser.app', label: 'Browser'),
        InstalledAppView(packageName: 'org.other.app', label: 'Other app'),
      ];

  @override
  Future<RuntimeMutationCommit> updateAppVpnScope(
      String profileId, AppVpnScopeView scope,
      {NetPilotMutationHandle? resumeHandle}) {
    writes++;
    throw StateError('this read-only journey must not save');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}
