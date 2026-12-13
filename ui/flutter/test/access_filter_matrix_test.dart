import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/access_path_map.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';

import 'support/product_test_fonts.dart';
import 'support/target_evidence_fixtures.dart';

const _snapshot = 1788830090000;
const _paths = ['all', 'direct', 'node', 'group'];
const _results = ['全部记录', '需检查', '检查通过', '没有明确结果'];
const _protocols = ['全部协议', 'TCP', 'UDP'];

typedef _Sample = ({
  String path,
  String result,
  String protocol,
  TargetIdentityView target,
});

// TCP and UDP deliberately share addresses. A match must preserve the endpoint
// identity when switching between the list, map and detail.
final _samples = [
  for (final path in _paths.skip(1))
    for (final result in _results.skip(1))
      for (final protocol in _protocols.skip(1))
        (
          path: path,
          result: result,
          protocol: protocol,
          target: TargetIdentityView(
            kind: 'domain',
            value: '$path-${_results.indexOf(result)}.example',
            port: 443,
            protocol: protocol.toLowerCase(),
            family: 'any',
          ),
        ),
];

List<TargetIdentityView> _matches(
        String path, String result, String protocol) =>
    _samples
        .where((s) =>
            (path == 'all' || s.path == path) &&
            (result == '全部记录' || s.result == result) &&
            (protocol == '全部协议' || s.protocol == protocol))
        .map((s) => s.target)
        .toList();

TargetEvidenceItemView _item(_Sample sample) {
  final passed = sample.result == '检查通过';
  final failed = sample.result == '需检查';
  return TargetEvidenceItemView(
    target: TargetSummaryView(
      target: sample.target,
      epoch: 1,
      issuedAtUnixMs: _snapshot - 100,
      lastUsedUnixMs: _snapshot - 1,
      retainedRecordCount: 1,
      retainedEventCount: 1,
      recentResult: TargetRecentResultView(
        pathType: sample.path == 'group' ? 'proxy_group' : sample.path,
        pathName: switch (sample.path) {
          'node' => 'Edge',
          'group' => 'Daily',
          _ => '',
        },
        pathGraphGeneration: '1',
        level: passed ? 'application' : 'dial',
        verificationId: passed ? 'check:one' : '',
        source: passed ? 'active_probe' : 'passive',
        outcome: failed ? 'failure' : 'success',
        failureCode: failed ? 'connection_refused' : '',
        observedAtUnixMs: _snapshot - 1,
        validUntilUnixMs: _snapshot + 60000,
        sameTimeCount: 1,
      ),
    ),
  );
}

const _phone = Size(393, 852);
const _fold = Size(896, 632);

Future<TargetEvidenceFixtureClient> _mount(WidgetTester tester,
    {Size size = _phone}) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = size;
  addTearDown(tester.view.reset);
  final client = TargetEvidenceFixtureClient()
    ..firstList = targetFixturePage(
        scopeStatus: 'current', items: _samples.map(_item).toList());
  addTearDown(client.targetOperations.dispose);
  await tester.pumpWidget(AppStringsScope(
    language: AppLanguage.zh,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      theme: NetPilotTheme.data(),
      builder: (context, child) => MediaQuery(
          data: MediaQuery.of(context).copyWith(disableAnimations: true),
          child: child!),
      home: Scaffold(
        body: TargetEvidencePage(
          client: client,
          profile: client.profile,
          nowUnixMs: _snapshot + 1,
          inlineDetails: true,
          targetOperations: client.targetOperations,
          onOpenDiagnostics: () {},
          onOpenConfiguration: () {},
          connectionControlsBuilder: (_,
                  {required localOperationInProgress, required compact}) =>
              const SizedBox.shrink(),
        ),
      ),
    ),
  ));
  await tester.pumpAndSettle();
  return client;
}

Finder _key(String name) => find.byKey(Key('target-$name'));
Finder _row(TargetIdentityView target) =>
    _key('domain-${target.value}:443-${target.protocol}-any');
Finder _chip(String label) => find.widgetWithText(FilterChip, label);
TargetIdentityView _detail(WidgetTester tester) =>
    tester.widget<TargetDetailsPage>(find.byType(TargetDetailsPage)).target;

Future<void> _reveal(WidgetTester tester, Finder item) async {
  if (item.hitTestable().evaluate().isNotEmpty) return;
  if (item.evaluate().isEmpty) {
    final scroll = find
        .descendant(of: _key('list-scroll'), matching: find.byType(Scrollable))
        .first;
    tester.state<ScrollableState>(scroll).position.jumpTo(0);
    await tester.pumpAndSettle();
    if (item.evaluate().isEmpty) {
      await tester.scrollUntilVisible(item, 200,
          scrollable: scroll, maxScrolls: 12);
    }
  }
  await tester.ensureVisible(item);
  await tester.pumpAndSettle();
}

Future<void> _tap(WidgetTester tester, Finder item) async {
  await _reveal(tester, item);
  expect(item.hitTestable(), findsOneWidget);
  await tester.tap(item);
  await tester.pumpAndSettle();
}

Future<void> _checkCount(WidgetTester tester, int count) async {
  final bar = _key('list-count');
  await _reveal(tester, bar);
  expect(tester.widget<Text>(bar).data,
      count == 18 ? '18 个目标' : '匹配 $count / 18 个目标');
}

Future<void> _filter(
    WidgetTester tester, String path, String result, String protocol) async {
  if (path != 'all') await _tap(tester, _key('path-$path'));
  await _tap(tester, _key('list-filters'));
  if (result != '全部记录') await _tap(tester, _chip(result));
  if (protocol != '全部协议') await _tap(tester, _chip(protocol));
  for (final option in [..._results, ..._protocols]) {
    expect(tester.widget<FilterChip>(_chip(option)).selected,
        option == result || option == protocol,
        reason: option);
  }
  await _tap(tester, _key('done-filters'));
  await _reveal(tester, _key('path-all'));
  for (final kind in _paths) {
    final chip = tester.widget<FilterChip>(_key('path-$kind'));
    expect(chip.selected, kind == path && (path != 'all' || result == '全部记录'));
    // The path strip summarizes address + protocol, before the result filter.
    final total = protocol == '全部协议' ? 18 : 9;
    expect((chip.label as Text).data,
        endsWith(' ${kind == 'all' ? total : total ~/ 3}'));
  }
}

void main() {
  setUpAll(loadProductTestFonts);

  for (final path in _paths) {
    for (final result in _results) {
      for (final protocol in _protocols) {
        testWidgets('Access list, map and return · $path · $result · $protocol',
            (tester) async {
          final client = await _mount(tester);
          final expected = _matches(path, result, protocol);
          await _filter(tester, path, result, protocol);
          await _checkCount(tester, expected.length);
          await _tap(tester, _key('toggle-spatial'));
          final map = _key('access-path-map');
          await _reveal(tester, map);
          expect(
              tester.widget<AccessPathMap>(map).targets.map((t) => t.identity),
              unorderedEquals(expected));
          await _tap(tester, _key('toggle-spatial'));
          expect(map, findsNothing);
          await _tap(tester, _row(expected.first));
          expect(_detail(tester), expected.first);
          await tester.pageBack();
          await tester.pumpAndSettle();
          expect(find.byType(TargetDetailsPage), findsNothing);
          await _checkCount(tester, expected.length);
          expect(_row(expected.first), findsOneWidget);
          expect(client.listReads, 1);
          expect(client.detailReads, 1);
          expect(tester.takeException(), isNull);
        });
      }
    }
  }

  testWidgets('Removing individual filters preserves the other axes',
      (tester) async {
    await _mount(tester);
    await _filter(tester, 'group', '没有明确结果', 'UDP');
    await _tap(tester, find.widgetWithText(ActionChip, '没有明确结果'));
    await _checkCount(tester, 3);
    await _tap(tester, _key('attention-shortcut'));
    await _checkCount(tester, 1);
    await _tap(tester, _key('path-all'));
    await _checkCount(tester, 9);
    await _tap(tester, find.widgetWithText(ActionChip, 'UDP'));
    await _checkCount(tester, 18);
    await _tap(tester, _key('path-node'));
    await _checkCount(tester, 6);
    await _tap(tester, _key('path-node'));
    await _checkCount(tester, 18);
    await _tap(tester, _key('attention-shortcut'));
    await _checkCount(tester, 6);
    await _tap(tester, _key('attention-shortcut'));
    await _checkCount(tester, 18);
  });

  testWidgets('Reset filters preserves search, empty reset clears it',
      (tester) async {
    final client = await _mount(tester);
    await _filter(tester, 'node', '检查通过', 'TCP');
    final search = _key('search-${client.profile.id}');
    await tester.enterText(search, 'node-');
    await tester.pumpAndSettle();
    await _checkCount(tester, 1);
    await _tap(tester, _key('list-filters'));
    await _tap(tester, _key('reset-filters'));
    await _tap(tester, _key('done-filters'));
    await _checkCount(tester, 6);
    expect(tester.widget<TextField>(search).controller!.text, 'node-');
    await _tap(tester, _key('clear-search'));
    await _checkCount(tester, 18);
    await _filter(tester, 'direct', '需检查', 'UDP');
    await tester.enterText(search, 'absent-');
    await tester.pumpAndSettle();
    await _tap(tester, _key('reset-browse'));
    await _checkCount(tester, 18);
    expect(tester.widget<TextField>(search).controller!.text, isEmpty);
  });

  testWidgets('A map detail follows the selected protocol at one address',
      (tester) async {
    final client = await _mount(tester);
    await _filter(tester, 'direct', '需检查', 'TCP');
    await _tap(tester, _key('toggle-spatial'));
    for (final protocol in ['TCP', 'UDP']) {
      if (protocol == 'UDP') {
        await _tap(tester, _key('list-filters'));
        await _tap(tester, _chip('UDP'));
        await _tap(tester, _key('done-filters'));
      }
      final target = _matches('direct', '需检查', protocol).single;
      await _checkCount(tester, 1);
      await _tap(tester, find.byKey(const Key('access-map-open')));
      expect(_detail(tester), target);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      final map = _key('access-path-map');
      await _reveal(tester, map);
      expect(tester.widget<AccessPathMap>(map).targets.single.identity, target);
    }
    expect(client.listReads, 1);
    expect(client.detailReads, 2);
  });

  testWidgets('Changing the result and protocol updates the adjacent detail',
      (tester) async {
    await _mount(tester, size: _fold);
    await _filter(tester, 'node', '需检查', 'TCP');
    TargetIdentityView selected(String result, String protocol) =>
        _matches('node', result, protocol).single;
    await _tap(tester, _row(selected('需检查', 'TCP')));
    await _tap(tester, _key('list-filters'));
    await _tap(tester, _chip('UDP'));
    expect(_detail(tester), selected('需检查', 'UDP'));
    await _tap(tester, _chip('检查通过'));
    expect(_detail(tester), selected('检查通过', 'UDP'));
    await _tap(tester, _chip('全部协议'));
    await _tap(tester, _chip('全部记录'));
    await _tap(tester, _key('done-filters'));
    expect(_detail(tester), selected('检查通过', 'UDP'));
    await _tap(tester, _key('close-detail'));
    await _checkCount(tester, 6);
  });

  testWidgets('Fold with detail open returns to the filtered list',
      (tester) async {
    final client = await _mount(tester, size: _fold);
    await _filter(tester, 'group', '检查通过', 'TCP');
    final expected = _matches('group', '检查通过', 'TCP').single;
    await _tap(tester, _row(expected));
    expect(_key('list-scroll'), findsOneWidget);
    expect(_detail(tester), expected);
    tester.view.physicalSize = _phone;
    await tester.pumpAndSettle();
    expect(_detail(tester), expected);
    expect(_key('list-scroll'), findsNothing);
    await _tap(tester, _key('close-detail'));
    expect(find.byType(TargetDetailsPage), findsNothing);
    await _checkCount(tester, 1);
    expect(_row(expected), findsOneWidget);
    expect(client.detailReads, 1);
  });
}
