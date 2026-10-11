import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/design/netpilot_haptics.dart';
import 'package:netpilot/home/home_selector_group_sheet.dart';
import 'package:netpilot/home/home_selector_selection_result.dart';

import 'support/selector_group_fixtures.dart';

const _members = [
  'Slow',
  'Warm',
  'Quick',
  'Amber',
  'Timeout node',
  'Failed node',
  'Untested'
];
const _searchKey = Key('home-selector-search');
const _probeKey = Key('home-selector-probe');
const _fastestKey = Key('home-selector-pick-fastest');

Finder _member(String name) =>
    find.byKey(ValueKey('home-selector-member:$name'));

PathProbeItemView _reading(String member, int delay, {String error = ''}) =>
    PathProbeItemView(
      path: PathRefView(type: 'node', name: member),
      tag: member,
      ok: error.isEmpty,
      delayMs: delay,
      statusCode: error.isEmpty ? 204 : 0,
      expected: '204',
      error: error,
    );

final _session = selectorProbeFixture(measurements: [
  _reading('Slow', 300),
  _reading('Warm', 120),
  _reading('Quick', 119),
  _reading('Amber', 299),
  _reading('Timeout node', -1, error: 'timeout'),
  _reading('Failed node', -1, error: 'connection refused'),
  _reading('Outside the group', 1),
]);

Future<void> _show(
  WidgetTester tester, {
  List<String> members = _members,
  Map<String, String> memberTypes = const {},
  PathProbeResultView? probeSession,
  HomeSelectorGroupProbe? onProbeGroup,
  HomeSelectorSelectionAction? onSelectGroupMember,
  Listenable? selectionChanges,
  HomeSelectorSnapshot Function()? currentSelection,
  NetPilotHaptics haptics = const NetPilotHaptics(),
  Size size = const Size(760, 900),
  double scale = 1,
  AppLanguage language = AppLanguage.en,
}) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = size;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(AppStringsScope(
    language: language,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      theme: NetPilotTheme.data(),
      builder: (context, child) => MediaQuery(
        data: MediaQuery.of(context).copyWith(
          textScaler: TextScaler.linear(scale),
          disableAnimations: true,
        ),
        child: child!,
      ),
      home: Scaffold(
        body: Builder(
          builder: (context) => TextButton(
            onPressed: () => showSelectorGroupSheet(
              context,
              group: ProxyGroupView(
                  name: 'Gateway', type: 'select', proxies: members),
              overrides: SelectorGroupOverridesView.empty,
              liveGroup: LiveSelectorGroupView(
                name: 'Gateway',
                now: members.first,
                defaultSelected: members.first,
                effectiveMembers: members,
                usesProvider: false,
              ),
              memberTypes: memberTypes,
              probeSession: probeSession,
              onProbeGroup: onProbeGroup,
              onSelectGroupMember: onSelectGroupMember,
              selectionChanges: selectionChanges,
              currentSelection: currentSelection,
              haptics: haptics,
            ),
            child: const Text('Open picker'),
          ),
        ),
      ),
    ),
  ));
  await tester.tap(find.text('Open picker'));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets(
      'selector searches names and known types in a lazy 200-member list',
      (tester) async {
    await _show(tester,
        members: List.generate(200, (i) => 'Region $i'),
        memberTypes: const {'Region 153': 'Hysteria2'});
    final search = find.byKey(_searchKey);
    expect(_member('Region 199'), findsNothing);
    expect(find.byKey(_probeKey), findsNothing);

    await tester.enterText(search, ' ReGion 199 ');
    await tester.pumpAndSettle();
    expect(_member('Region 199'), findsOneWidget);
    expect(_member('Region 1'), findsNothing);
    await tester.enterText(search, 'hYsTeRiA');
    await tester.pumpAndSettle();
    expect(_member('Region 153'), findsOneWidget);
    expect(_member('Region 199'), findsNothing);

    await tester.enterText(search, 'no such member');
    await tester.pumpAndSettle();
    expect(find.text('No matching members.'), findsOneWidget);
    await tester.tap(find.byKey(const Key('home-selector-clear-search')));
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, isEmpty);
    expect(_member('Region 0'), findsOneWidget);
    expect(_member('Region 199'), findsNothing);
  });

  testWidgets(
      'selector sorts and filters by reachability with accessible delay colors',
      (tester) async {
    await _show(tester, probeSession: _session);
    Color? badgeInk(String member, String label) => tester
        .widget<Text>(
            find.descendant(of: _member(member), matching: find.text(label)))
        .style
        ?.color;
    expect(badgeInk('Quick', '119 ms'), NetPilotTheme.healthy);
    expect(badgeInk('Warm', '120 ms'), NetPilotTheme.caution);
    expect(badgeInk('Amber', '299 ms'), NetPilotTheme.caution);
    expect(badgeInk('Slow', '300 ms'), NetPilotTheme.problem);
    expect(badgeInk('Timeout node', 'Timeout'), NetPilotTheme.problem);
    expect(badgeInk('Failed node', 'Failed'), NetPilotTheme.problem);
    expect(find.text('1 ms'), findsNothing);

    void expectOrder(List<String> names) {
      final positions = [
        for (final name in names) tester.getTopLeft(_member(name)).dy
      ];
      expect(positions, orderedEquals(positions.toList()..sort()));
    }

    expectOrder(_members);
    await tester.tap(find.text('Fastest first'));
    await tester.pumpAndSettle();
    expectOrder(const [
      'Quick',
      'Warm',
      'Amber',
      'Slow',
      'Timeout node',
      'Failed node',
      'Untested'
    ]);
    await tester.tap(find.text('Reachable only'));
    await tester.pumpAndSettle();
    expect(_member('Failed node'), findsNothing);
    expect(_member('Timeout node'), findsNothing);
    expect(_member('Untested'), findsNothing);
    expectOrder(const ['Quick', 'Warm', 'Amber', 'Slow']);
    await tester.tap(find.text('Default'));
    await tester.pumpAndSettle();
    expectOrder(const ['Slow', 'Warm', 'Quick', 'Amber']);
    expect(
        tester.widget<FilledButton>(find.byKey(_fastestKey)).onPressed, isNull);
  });

  testWidgets(
      'one group batch refreshes the sheet and Pick fastest switches with haptics',
      (tester) async {
    final pending = Completer<PathProbeResultView?>();
    final haptics = <Object?>[];
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'HapticFeedback.vibrate') haptics.add(call.arguments);
      return null;
    });
    addTearDown(() =>
        messenger.setMockMethodCallHandler(SystemChannels.platform, null));
    var probes = 0;
    final selections = <(String, String, bool)>[];
    await _show(
      tester,
      probeSession: _session,
      haptics: const NetPilotHaptics.forTesting(isAndroid: true),
      onProbeGroup: () {
        probes++;
        return pending.future;
      },
      onSelectGroupMember: (action, {required closeExistingConnections}) async {
        final selection = action as SelectGroupMemberAction;
        selections.add((
          selection.groupName,
          selection.memberName,
          closeExistingConnections
        ));
        return HomeSelectorSelectionResult(
          HomeSelectorSelectionStatus.confirmed,
          committed: true,
          liveReadback: LiveSelectorGroupsView(
            tunnelRunning: true,
            ownerEpoch: 'fixture',
            proxyRevision: BigInt.one,
            groups: {
              'Gateway': LiveSelectorGroupView(
                name: 'Gateway',
                now: selection.memberName,
                defaultSelected: _members.first,
                effectiveMembers: _members,
                usesProvider: false,
              ),
            },
          ),
        );
      },
    );
    final probe = find.byKey(_probeKey);
    await tester.tap(probe);
    await tester.pumpAndSettle();
    expect(find.text('Testing…'), findsOneWidget);
    expect(tester.widget<OutlinedButton>(probe).onPressed, isNull);
    await tester.tap(probe);
    expect(probes, 1);
    expect(
        tester.widget<FilledButton>(find.byKey(_fastestKey)).onPressed, isNull);

    pending.complete(selectorProbeFixture(measurements: [
      _reading('Quick', -1, error: 'timeout'),
      _reading('Warm', 464),
      _reading('Outside the group', 4),
    ]));
    await tester.pumpAndSettle();
    expect(find.text('Testing…'), findsNothing);
    expect(find.text('464 ms'), findsOneWidget);
    expect(find.text('119 ms'), findsNothing);
    expect(find.text('299 ms'), findsNothing);
    expect(find.text('4 ms'), findsNothing);
    expect(
        find.descendant(of: _member('Quick'), matching: find.text('Timeout')),
        findsOneWidget);

    await tester.tap(find.byKey(_fastestKey));
    await tester.pumpAndSettle();
    expect(selections, [('Gateway', 'Warm', false)]);
    expect(
        find.descendant(
            of: _member('Warm'), matching: find.text('Current member')),
        findsOneWidget);
    expect(haptics, contains('HapticFeedbackType.selectionClick'));
    expect(
        tester.widget<FilledButton>(find.byKey(_fastestKey)).onPressed, isNull);
  });

  testWidgets(
      'a probe failure can be retried and a dismissed picker ignores completion',
      (tester) async {
    final pending = Completer<PathProbeResultView?>();
    var calls = 0;
    await _show(
      tester,
      onProbeGroup: () async {
        if (++calls == 1) throw StateError('probe failed');
        return pending.future;
      },
    );
    final probe = find.byKey(_probeKey);
    await tester.tap(probe);
    await tester.pumpAndSettle();
    expect(
        find.text('Speed test could not finish. Try again.'), findsOneWidget);
    await tester.tap(probe);
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Close selector group'));
    await tester.pumpAndSettle();
    pending.complete(_session);
    await tester.pumpAndSettle();
    expect(probe, findsNothing);
    expect(calls, 2);
    expect(tester.takeException(), isNull);
  });

  testWidgets('provider revision changes discard pending and displayed probes',
      (tester) async {
    final revision = ValueNotifier(BigInt.one);
    addTearDown(revision.dispose);
    final pending = Completer<PathProbeResultView?>();
    var calls = 0;
    await _show(
      tester,
      selectionChanges: revision,
      currentSelection: () => (
        canSwitch: true,
        liveSelectionCurrent: true,
        groupProbeCurrent: true,
        liveRevision: ('owner', revision.value),
        liveGroup: null,
        overrides: SelectorGroupOverridesView.empty,
      ),
      onProbeGroup: () async => ++calls == 1 ? pending.future : _session,
    );
    final probe = find.byKey(_probeKey);
    await tester.tap(probe);
    revision.value += BigInt.one;
    pending.complete(_session);
    await tester.pumpAndSettle();
    expect(find.text('119 ms'), findsNothing);

    await tester.tap(probe);
    await tester.pumpAndSettle();
    expect(find.text('119 ms'), findsOneWidget);
    revision.value += BigInt.one;
    await tester.pumpAndSettle();
    expect(find.text('119 ms'), findsNothing);
  });

  for (final size in [const Size(360, 640), const Size(760, 900)]) {
    for (final language in AppLanguage.values) {
      for (final scale in [1.0, 1.2, 1.3]) {
        testWidgets('selector tools fit $size at $scale in ${language.name}',
            (tester) async {
          await _show(
            tester,
            size: size,
            scale: scale,
            language: language,
            probeSession: _session,
            onProbeGroup: () async => _session,
            onSelectGroupMember: (_,
                    {required closeExistingConnections}) async =>
                const HomeSelectorSelectionResult(
                    HomeSelectorSelectionStatus.failed),
          );
          for (final control in [
            find.byKey(_searchKey),
            find.byKey(_probeKey),
            find.byKey(_fastestKey),
            find.byType(FilterChip)
          ]) {
            await tester.ensureVisible(control);
            await tester.pumpAndSettle();
            expect(tester.getSize(control).height, greaterThanOrEqualTo(48));
            expect(control.hitTestable(), findsOneWidget);
          }
          await tester.enterText(find.byKey(_searchKey), 'Quick');
          await tester.pumpAndSettle();
          expect(_member('Quick'), findsOneWidget);
          expect(_member('Slow'), findsNothing);
          expect(tester.getSize(_member('Quick')).height,
              greaterThanOrEqualTo(48));
          expect(tester.takeException(), isNull);
        });
      }
    }
  }
}
