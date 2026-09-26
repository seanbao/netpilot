import 'support/target_address_finder.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/activity/target_recent_result.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';

import 'support/product_test_fonts.dart';
import 'support/target_evidence_fixtures.dart';

const _snapshot = 1788830090000;
TargetRecentResultView _recent(
        {String level = 'dial',
        String outcome = 'success',
        int simultaneous = 1}) =>
    TargetRecentResultView(
        pathType: 'direct',
        pathName: '',
        pathGraphGeneration: '1',
        level: level,
        verificationId: level == 'dial' ? '' : 'check:one',
        source: level == 'dial' ? 'passive' : 'active_probe',
        outcome: outcome,
        failureCode: outcome == 'failure' ? 'connection_refused' : '',
        observedAtUnixMs: _snapshot - 1,
        validUntilUnixMs: _snapshot + 60000,
        sameTimeCount: simultaneous);
TargetEvidenceItemView _item(String domain, TargetRecentResultView? recent) =>
    TargetEvidenceItemView(
        target: TargetSummaryView(
            target: TargetIdentityView(
                kind: 'domain',
                value: domain,
                port: 443,
                protocol: 'tcp',
                family: 'any'),
            epoch: 1,
            issuedAtUnixMs: _snapshot - 100,
            lastUsedUnixMs: _snapshot - 1,
            retainedRecordCount: 1,
            retainedEventCount: recent?.sameTimeCount ?? 0,
            recentResult: recent));
TargetEvidenceFixtureClient _client({String scope = 'current'}) =>
    TargetEvidenceFixtureClient()
      ..firstList = targetFixturePage(scopeStatus: scope, items: [
        _item('download.example', _recent()),
        _item('check.example', _recent(level: 'http')),
        _item('failed.example', _recent(outcome: 'failure')),
        _item('unknown.example', null),
      ]);
Widget _app(Widget child,
        {AppLanguage language = AppLanguage.en, double scale = 1}) =>
    AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context)
                    .copyWith(textScaler: TextScaler.linear(scale)),
                child: child!),
            home: Scaffold(
                body: RepaintBoundary(
                    key: const Key('recent-preview'),
                    child: ColoredBox(
                        color: NetPilotTheme.canvas, child: child)))));
Widget _list(TargetEvidenceFixtureClient client,
        {int now = _snapshot + 1, bool reportProblem = false}) =>
    TargetEvidencePage(
        client: client,
        profile: client.profile,
        nowUnixMs: now,
        preferRecentProblems: reportProblem,
        spatialByDefault: reportProblem,
        onOpenDiagnostics: () {},
        onOpenConfiguration: () {},
        connectionControlsBuilder: (_,
                {required localOperationInProgress, required compact}) =>
            const SizedBox.shrink());
Future<void> _tap(WidgetTester tester, Finder finder) async {
  await tester.ensureVisible(finder);
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadProductTestFonts);

  testWidgets(
      'a result clock mounted inactive waits for resume and the earliest future expiry',
      (tester) async {
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    final now = DateTime.now().millisecondsSinceEpoch;
    var builds = 0;
    await tester.pumpWidget(TargetResultClock(
      boundaries: [now + 20000, now - 1, now + 5000, now + 18000],
      builder: (_, __) {
        builds++;
        return const SizedBox();
      },
    ));
    final initial = builds;
    await tester.pump(const Duration(seconds: 6));
    expect(builds, initial);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pump();
    final resumed = builds;
    expect(resumed, initial + 1);
    await tester.pump(const Duration(seconds: 2));
    expect(builds, resumed);
    await tester.pump(const Duration(seconds: 4));
    expect(builds, resumed + 1);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets(
      'reporting a problem focuses qualified failures and falls back as evidence expires',
      (tester) async {
    final client = _client();
    await tester.pumpWidget(_app(_list(client, reportProblem: true)));
    await tester.pumpAndSettle();
    final map = find.byKey(const Key('target-access-path-map'));
    expect(map, findsOneWidget);
    expect(find.descendant(of: map, matching: find.text('failed.example')),
        findsWidgets);
    expect(find.descendant(of: map, matching: find.text('check.example')),
        findsNothing);
    expect(
        tester
            .widget<FilterChip>(
                find.byKey(const Key('target-attention-shortcut')))
            .selected,
        isTrue);

    final filters = find.byKey(const Key('target-list-filters'));
    await _tap(tester, filters);
    expect(
        tester
            .widget<FilterChip>(
                find.widgetWithText(FilterChip, 'Needs attention'))
            .selected,
        isTrue);
    await _tap(tester, filters);
    expect(
        tester
            .widget<FilterChip>(
                find.byKey(const Key('target-attention-shortcut')))
            .selected,
        isTrue);

    await tester.pumpWidget(
        _app(_list(client, now: _snapshot + 60001, reportProblem: true)));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('target-recent-problems-fallback')),
        findsOneWidget);
    expect(find.byKey(const Key('access-map-next')), findsOneWidget);
    expect(client.listReads, 1);
    expect(client.detailReads, 0);
  });
  testWidgets('collapsed filter chips remove one condition and keep the search',
      (tester) async {
    final client = _client();
    await tester.pumpWidget(_app(_list(client)));
    await tester.pumpAndSettle();
    final search = find.byType(TextField);
    await tester.enterText(search, '.example');
    await tester.pumpAndSettle();
    final filters = find.byKey(const Key('target-list-filters'));
    await _tap(tester, filters);
    expect(tester.widget<TextField>(search).focusNode!.hasFocus, isFalse);
    await _tap(tester, find.widgetWithText(FilterChip, 'Check passed'));
    await _tap(tester, find.widgetWithText(FilterChip, 'TCP'));
    await _tap(tester, filters);

    final result = find.widgetWithText(ActionChip, 'Check passed');
    final protocol = find.widgetWithText(ActionChip, 'TCP');
    expect(result, findsOneWidget);
    expect(protocol, findsOneWidget);
    await _tap(tester, protocol);
    expect(protocol, findsNothing);
    expect(targetAddressFinder('failed.example:443'), findsNothing);
    await _tap(tester, result);
    expect(result, findsNothing);
    expect(tester.widget<TextField>(search).controller!.text, '.example');
    expect(targetAddressFinder('failed.example:443'), findsOneWidget);
    expect(client.listReads, 1);
    expect(client.detailReads, 0);
    expect(client.clearCalls, isEmpty);
  });
  testWidgets('attention shortcut filters only qualified loaded matches',
      (tester) async {
    final client = _client();
    await tester.pumpWidget(_app(_list(client)));
    await tester.pumpAndSettle();
    final attention = find.byKey(const Key('target-attention-shortcut'));
    final search = find.byType(TextField);
    expect(find.text('Needs attention · 1'), findsOneWidget);
    await tester.enterText(search, 'check.example');
    await tester.pumpAndSettle();
    expect(attention, findsNothing);
    await tester.enterText(search, '.example');
    await tester.pumpAndSettle();
    await _tap(tester, attention);
    expect(tester.widget<FilterChip>(attention).selected, isTrue);
    expect(tester.widget<TextField>(search).controller!.text, '.example');
    expect(targetAddressFinder('failed.example:443'), findsOneWidget);
    expect(targetAddressFinder('check.example:443'), findsNothing);
    expect(find.text('Connection attempt failed'), findsOneWidget);
    expect(find.text('All protocols'), findsNothing);
    await _tap(tester, attention);
    expect(targetAddressFinder('check.example:443'), findsOneWidget);
    expect(tester.widget<TextField>(search).controller!.text, '.example');
    expect(client.listReads, 1);
    expect(client.detailReads, 0);
    expect(client.clearCalls, isEmpty);
  });
  testWidgets('expired failure leaves a reversible empty filter',
      (tester) async {
    final client = _client();
    await tester.pumpWidget(_app(_list(client)));
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-attention-shortcut')));
    await tester.pumpWidget(_app(_list(client, now: _snapshot + 60000)));
    await tester.pumpAndSettle();
    expect(find.text('Needs attention · 0'), findsOneWidget);
    expect(targetAddressFinder('failed.example:443'), findsNothing);
    await _tap(tester, find.byKey(const Key('target-reset-browse')));
    expect(targetAddressFinder('failed.example:443'), findsOneWidget);
    expect(find.byKey(const Key('target-attention-shortcut')), findsNothing);
    expect(client.listReads, 1);
    expect(client.detailReads, 0);
  });
  testWidgets('protocol filters refine the failures opened from Connection',
      (tester) async {
    final client = _client();
    await tester.pumpWidget(_app(_list(client, reportProblem: true)));
    await tester.pumpAndSettle();
    final toggle = find.byKey(const Key('target-list-filters'));
    await _tap(tester, toggle);
    final failure = find.widgetWithText(FilterChip, 'Needs attention');
    expect(tester.widget<FilterChip>(failure).selected, isTrue);
    await _tap(tester, find.widgetWithText(FilterChip, 'UDP'));
    expect(tester.widget<FilterChip>(failure).selected, isTrue);
    expect(find.byKey(const Key('target-list-empty')), findsOneWidget);
    await _tap(tester, toggle);
    await _tap(tester, find.widgetWithText(ActionChip, 'UDP'));
    expect(find.text('Needs attention · 1'), findsOneWidget);
    expect(find.byKey(const Key('target-list-empty')), findsNothing);
    expect(client.listReads, 1);
    expect(client.detailReads, 0);
    expect(client.clearCalls, isEmpty);
  });
  testWidgets(
      'result filter uses full target summary and expires without reading or issuing work',
      (tester) async {
    final client = _client();
    await tester.pumpWidget(_app(_list(client)));
    await tester.pumpAndSettle();
    expect(find.text('Check passed'), findsNothing); // Filters start folded.
    await _tap(tester, find.byKey(const Key('target-list-filters')));
    await _tap(tester, find.text('Check passed'));
    expect(targetAddressFinder('check.example:443'), findsOneWidget);
    expect(targetAddressFinder('download.example:443'), findsNothing);
    expect(targetAddressFinder('failed.example:443'), findsNothing);
    expect(client.detailReads, 0); // No N+1 detail lookup to guess a verdict.
    expect(client.listReads, 1);
    await tester.pumpWidget(_app(_list(client, now: _snapshot + 60000)));
    await tester.pumpAndSettle();
    expect(targetAddressFinder('check.example:443'), findsNothing);
    expect(find.text('No matching targets in loaded records'), findsOneWidget);
    await _tap(tester, find.text('No clear result'));
    expect(targetAddressFinder('download.example:443'), findsOneWidget);
    expect(targetAddressFinder('check.example:443'), findsOneWidget);
    expect(client.listReads, 1);
    expect(client.clearCalls, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'retained scope and simultaneous observations do not produce a passed filter result',
      (tester) async {
    final client = _client(scope: 'network_changed');
    await tester.pumpWidget(_app(_list(client)));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('target-attention-shortcut')), findsNothing);
    await _tap(tester, find.byKey(const Key('target-list-filters')));
    await _tap(tester, find.text('Check passed'));
    expect(find.text('No matching targets in loaded records'), findsOneWidget);
    await tester.pumpWidget(_app(TargetRecentResultSummary(
        value: _recent(level: 'http', simultaneous: 2),
        snapshotUnixMs: _snapshot,
        nowUnixMs: _snapshot + 1,
        currentNetworkVerified: true)));
    await tester.pumpAndSettle();
    expect(
        find.text(
            'Several records share the same time. No single result is shown.'),
        findsOneWidget);
    expect(find.text('Web check passed'), findsNothing);
    expect(find.textContaining('Observed path'), findsNothing);
  });
  for (final (level, expected) in [
    ('dns', 'Domain resolved. Access has not been checked.'),
    ('dial', 'Connection opened. Access has not been checked.'),
    (
      'bidirectional',
      'Data was sent and received. Access has not been checked.'
    ),
    ('tls', 'Secure connection check passed'),
    ('http', 'Web check passed'),
    ('application', 'This app action succeeded')
  ]) {
    testWidgets('latest $level retains the scope of its evidence',
        (tester) async {
      await tester.pumpWidget(_app(TargetRecentResultSummary(
          value: _recent(level: level),
          snapshotUnixMs: _snapshot,
          nowUnixMs: _snapshot + 1,
          currentNetworkVerified: true)));
      expect(find.text(expected), findsOneWidget);
      expect(find.textContaining('This is a past record'), findsOneWidget);
      await tester.pumpWidget(_app(TargetRecentResultSummary(
          value: _recent(level: level),
          snapshotUnixMs: _snapshot,
          nowUnixMs: _snapshot - 1,
          currentNetworkVerified: true)));
      expect(find.text('Record time does not match. Reload to check again.'),
          findsOneWidget);
      expect(find.text(expected), findsNothing);
    });
  }
  for (final language in [AppLanguage.zh, AppLanguage.en]) {
    for (final scale in [1.0, 2.0]) {
      testWidgets(
          'target results readable with real fonts ${language.name} $scale',
          (tester) async {
        tester.view.physicalSize = const Size(390, 844);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        await tester.pumpWidget(
            _app(_list(_client()), language: language, scale: scale));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
        if (scale == 1) {
          await expectLater(find.byKey(const Key('recent-preview')),
              matchesGoldenFile('goldens/target_results_${language.name}.png'));
        }
        await tester.drag(
            find.byKey(const Key('target-list-scroll')), const Offset(0, -650));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }
  }
}
