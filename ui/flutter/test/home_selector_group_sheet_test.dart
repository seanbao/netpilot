import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/design/netpilot_haptics.dart';
import 'package:netpilot/home/home_selector_group_sheet.dart';
import 'package:netpilot/home/home_selector_probe_history.dart';
import 'package:netpilot/home/home_selector_selection_result.dart';

import 'support/selector_group_fixtures.dart';
import 'home_traffic_overview_test.dart' show trafficOwner;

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
  SelectorProbeBatches? Function()? recentProbes,
  DateTime Function()? now,
  HomeSelectorSelectionAction? onSelectGroupMember,
  SelectorGroupOverridesView? overrides,
  Listenable? selectionChanges,
  HomeSelectorSnapshot Function()? currentSelection,
  Future<LiveSelectorGroupsView?> Function({required bool force})?
      readLiveSelectors,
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
              overrides: overrides ?? SelectorGroupOverridesView.empty,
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
              recentProbes: recentProbes,
              now: now,
              onSelectGroupMember: onSelectGroupMember,
              selectionChanges: selectionChanges,
              currentSelection: currentSelection,
              readLiveSelectors: readLiveSelectors,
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
      'selector keeps the default, smart routing scope and reset action '
      'visible at the end of the list', (tester) async {
    final members = List.generate(75, (i) => 'Member $i');
    final saved = SelectorGroupOverridesView(
        controlRevision: BigInt.one, selections: {'Gateway': members.first});
    var writes = 0;
    await _show(tester,
        members: members,
        size: const Size(860, 608),
        language: AppLanguage.zh,
        overrides: saved, onSelectGroupMember: (action,
            {required closeExistingConnections}) async {
      writes++;
      expect(action, isA<ResetGroupSelectionAction>());
      expect(closeExistingConnections, isFalse);
      return HomeSelectorSelectionResult.committedWithoutReadback(
          saved, BigInt.two, action);
    });
    final scroll = find
        .descendant(
            of: find.byType(CustomScrollView),
            matching: find.byType(Scrollable))
        .first;
    await tester.scrollUntilVisible(_member(members.last), 500,
        scrollable: scroll);
    expect(_member(members.last).hitTestable(), findsOneWidget);
    expect(find.text('本组默认 · Member 0').hitTestable(), findsOneWidget);
    expect(find.byIcon(Icons.push_pin_rounded), findsNothing);
    expect(find.textContaining('重连保留').hitTestable(), findsOneWidget);
    final permission = find.text('智能选路仍可在原授权范围内改选。');
    expect(permission.hitTestable(), findsOneWidget);
    expect(find.byTooltip('关闭策略组切换').hitTestable(), findsOneWidget);
    final reset = find.byKey(const Key('home-selector-reset'));
    expect(reset.hitTestable(), findsOneWidget);
    await tester.tap(reset);
    await tester.pumpAndSettle();
    expect(writes, 1);
    expect(reset, findsNothing);
    expect(find.text('跟随配置'), findsOneWidget);
    expect(permission.hitTestable(), findsOneWidget);
    expect(find.textContaining('暂停'), findsNothing);
    expect(find.text('选择已保存，实时切换待确认'), findsOneWidget);
  });

  testWidgets(
      'repeated taps cannot resubmit a confirmed manual member unless closing '
      'old connections was explicitly requested', (tester) async {
    final writes = <bool>[];
    await _show(tester,
        members: const ['A', 'B'],
        overrides: SelectorGroupOverridesView(
            controlRevision: BigInt.one, selections: const {'Gateway': 'A'}),
        onSelectGroupMember: (action,
            {required closeExistingConnections}) async {
      writes.add(closeExistingConnections);
      return const HomeSelectorSelectionResult(
          HomeSelectorSelectionStatus.failed);
    });
    expect(tester.widget<InkWell>(_member('A')).onTap, isNull);
    expect(tester.widget<InkWell>(_member('B')).onTap, isNotNull);
    await tester.tap(_member('A'));
    expect(writes, isEmpty);
    await tester.tap(find.byKey(const Key('home-selector-close-existing')));
    await tester.pumpAndSettle();
    await tester.tap(_member('A'));
    await tester.pumpAndSettle();
    expect(writes, [true]);
  });

  testWidgets(
      'the configured default can be saved and retried without readback',
      (tester) async {
    var writes = 0;
    await _show(tester, members: const ['A', 'B'], onSelectGroupMember: (action,
        {required closeExistingConnections}) async {
      writes++;
      return HomeSelectorSelectionResult.committedWithoutReadback(
          SelectorGroupOverridesView.empty, BigInt.from(writes), action);
    });
    for (final count in [1, 2]) {
      await tester.tap(_member('A'));
      await tester.pumpAndSettle();
      expect(writes, count);
      expect(find.text('Group default · A'), findsOneWidget);
      expect(find.text('Selection saved. Live switch unconfirmed.'),
          findsOneWidget);
    }
  });

  testWidgets(
      'later selector readback supersedes a success notice without changing smart routing',
      (tester) async {
    final current = ValueNotifier('A');
    addTearDown(current.dispose);
    const members = ['A', 'B', 'C'];
    LiveSelectorGroupView live() => LiveSelectorGroupView(
        name: 'Gateway',
        now: current.value,
        defaultSelected: 'A',
        effectiveMembers: members,
        usesProvider: false);
    await _show(tester,
        members: members,
        selectionChanges: current,
        currentSelection: () => (
              canSwitch: true,
              liveSelectionCurrent: true,
              groupProbeCurrent: true,
              liveRevision: ('owner', BigInt.one),
              liveGroup: live(),
              overrides: SelectorGroupOverridesView(
                  controlRevision: BigInt.one,
                  selections: {'Gateway': current.value}),
            ),
        onSelectGroupMember: (action,
            {required closeExistingConnections}) async {
          current.value = (action as SelectGroupMemberAction).memberName;
          return HomeSelectorSelectionResult(
              HomeSelectorSelectionStatus.confirmed,
              committed: true,
              liveReadback: LiveSelectorGroupsView(
                  tunnelRunning: true,
                  ownerEpoch: 'owner',
                  proxyRevision: BigInt.one,
                  groups: {'Gateway': live()}));
        });
    await tester.tap(_member('B'));
    await tester.pumpAndSettle();
    expect(find.text('New connections default to B'), findsOneWidget);
    current.value = 'C';
    await tester.pumpAndSettle();
    expect(find.text('New connections default to B'), findsNothing);
    expect(find.text('Group default · C'), findsOneWidget);
    expect(find.textContaining('where authorized'), findsOneWidget);
    expect(tester.widget<InkWell>(_member('C')).onTap, isNull);
  });

  testWidgets(
      'the 513th member cannot be ruled out by a search of the bounded live roster',
      (tester) async {
    final members = List.generate(513, (i) => 'Node ${i + 1}');
    await _show(tester, members: members.take(512).toList());
    expect(find.textContaining('first 512 live members'), findsOneWidget);
    await tester.enterText(find.byKey(_searchKey), members.last);
    await tester.pumpAndSettle();
    expect(find.text('No matches in the loaded members.'), findsOneWidget);
    expect(find.text('No matching members.'), findsNothing);
  });
  testWidgets(
      '250 members use a bounded viewport that survives keyboard filtering',
      (tester) async {
    final members = List.generate(250, (i) => i < 12 ? 'Near $i' : 'Node $i');
    await _show(tester,
        members: members,
        size: const Size(530, 360),
        onSelectGroupMember: (_, {required closeExistingConnections}) async =>
            fail('scrolling and filtering must not select a member'));
    final list = find.byType(CustomScrollView);
    final builtMembers = find.byWidgetPredicate((w) =>
        w.key is ValueKey<String> &&
        (w.key! as ValueKey<String>).value.startsWith('home-selector-member:'));
    expect(tester.widget<CustomScrollView>(list).shrinkWrap, isFalse);
    expect(builtMembers.evaluate().length, inExclusiveRange(0, 30));
    expect(_member('Node 249'), findsNothing);
    final scroll =
        find.descendant(of: list, matching: find.byType(Scrollable)).first;
    await tester.scrollUntilVisible(_member('Node 249'), 620,
        scrollable: scroll);
    expect(_member('Node 249').hitTestable(), findsOneWidget);
    tester.state<ScrollableState>(scroll).position.jumpTo(0);
    await tester.pumpAndSettle();
    final search = find.byKey(_searchKey);
    await tester.tap(search);
    tester.view.viewInsets = const FakeViewPadding(bottom: 190);
    await tester.pumpAndSettle();
    expect(tester.getSize(list).height, lessThanOrEqualTo(170));
    final heightWithKeyboard = tester.getSize(list).height;
    for (final query in ['Near', 'Node 249', 'missing']) {
      await tester.enterText(search, query);
      await tester.pumpAndSettle();
      expect(tester.widget<CustomScrollView>(list).shrinkWrap, isFalse);
      expect(tester.getSize(list).height, heightWithKeyboard);
    }
    expect(tester.testTextInput.hasAnyClients, isTrue);
    await tester.enterText(search, '');
    await tester.pump();
    expect(tester.widget<CustomScrollView>(list).shrinkWrap, isFalse);
    tester.view.viewInsets = const FakeViewPadding(bottom: 300);
    await tester.pumpAndSettle();
    expect(tester.getSize(list).height, inExclusiveRange(0, 60));
    expect(tester.takeException(), isNull);
  });

  testWidgets('reset stays accessible on a narrow screen with large text',
      (tester) async {
    final saved = SelectorGroupOverridesView(
        controlRevision: BigInt.one, selections: const {'Gateway': 'A'});
    await _show(tester,
        members: const ['A', 'B'],
        size: const Size(320, 640),
        scale: 2,
        overrides: saved, onSelectGroupMember: (action,
            {required closeExistingConnections}) async {
      expect(action, isA<ResetGroupSelectionAction>());
      return HomeSelectorSelectionResult.committedWithoutReadback(
          saved, BigInt.two, action);
    });
    final reset = find.byKey(const Key('home-selector-reset'));
    expect(find.byTooltip('Reset default').hitTestable(), findsOneWidget);
    expect(tester.getSize(reset).width, greaterThanOrEqualTo(48));
    await tester.tap(reset);
    await tester.pumpAndSettle();
    expect(reset, findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a two-member picker fits the height of its contents',
      (tester) async {
    await _show(tester, members: const ['Near', 'Far']);
    final list = find.byType(CustomScrollView);
    expect(tester.widget<CustomScrollView>(list).shrinkWrap, isTrue);
    expect(tester.getSize(list).height, lessThan(450));
    expect(_member('Far').hitTestable(), findsOneWidget);
  });

  testWidgets('selector retains members while a slow local refresh is pending',
      (tester) async {
    final gate = Completer<LiveSelectorGroupsView?>();
    await _show(tester, readLiveSelectors: ({required force}) => gate.future);
    await tester.pump(const Duration(milliseconds: 150));
    expect(find.text('Refreshing'), findsOneWidget);
    expect(_member('Slow'), findsOneWidget);
    expect(find.byKey(const Key('experience-load-skeleton')), findsNothing);
    expect(tester.hasRunningAnimations, isFalse);
    gate.complete(null);
    await tester.pumpAndSettle();
    expect(find.text('Refreshing'), findsNothing);
    expect(_member('Slow'), findsOneWidget);
  });

  final time = DateTime.utc(2026, 12, 3);
  SelectorProbeScope scope(
      {String profile = 'profile-home',
      String session = '8',
      String network = 'wifi-1',
      String epoch = 'epoch-1',
      String url = 'https://probe.test'}) {
    final runtime = trafficOwner(session);
    return (
      owner: RuntimeEvidenceOwner(
          profileId: profile,
          session: runtime.session,
          artifact: runtime.artifact),
      profileHash: 'hash',
      profileEpoch: 1,
      configurationRevision: 'rev',
      controlRevision: BigInt.one,
      ownerEpoch: epoch,
      proxyRevision: BigInt.one,
      network: network,
      routeNetwork: null,
      url: url,
      expected: '204',
      timeoutMs: 3000
    );
  }

  LiveSelectorGroupView group(String name,
          [List<String> members = const ['A', 'B']]) =>
      LiveSelectorGroupView(
          name: name,
          effectiveMembers: members,
          now: members.first,
          defaultSelected: members.first,
          usesProvider: false);

  test(
      'manual probe history retains the eight most recently measured groups and their last two batches',
      () {
    final history = SelectorProbeHistory();
    final groups = List.generate(9, (i) => group('Group $i'));
    final batches = List.generate(11,
        (i) => SelectorProbeBatch(_session, time.add(Duration(minutes: i))));
    for (var i = 0; i < 8; i++) {
      history.record(scope(), groups[i], batches[i]);
    }
    history.record(scope(), groups.first, batches[8]);
    history.record(scope(), groups.first, batches[9]);
    history.record(scope(), groups.last, batches[10]);
    expect(history.lookup(scope(), groups.first),
        (latest: batches[9], previous: batches[8]));
    expect(history.lookup(scope(), groups[1]), isNull);
    expect(
        groups.where((g) => history.lookup(scope(), g) != null), hasLength(8));
  });

  test(
      'changes to profile, session, runtime epoch, network, target or ordered roster retire both batches',
      () {
    final history = SelectorProbeHistory();
    final gateway = group('Gateway');
    final batch = SelectorProbeBatch(_session, time);
    for (final other in [
      scope(profile: 'other'),
      scope(session: '9'),
      scope(epoch: 'epoch-2'),
      scope(network: 'cellular-2'),
      scope(url: 'https://other.test'),
      null
    ]) {
      history.record(scope(), gateway, batch);
      history.reconcile(other, {gateway.name: gateway});
      expect(history.lookup(scope(), gateway), isNull);
      history.reconcile(scope(), {gateway.name: gateway});
      expect(history.lookup(scope(), gateway), isNull,
          reason: 'Returning to an old context cannot restore it');
    }
    history.record(scope(), gateway, batch);
    final reordered = group('Gateway', ['B', 'A']);
    history.reconcile(scope(), {gateway.name: reordered});
    expect(history.lookup(scope(), gateway), isNull);
    expect(history.lookup(scope(), reordered), isNull);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'reopen immediately shows age, deltas and expiry in ${language.name}',
        (tester) async {
      final history = SelectorProbeHistory();
      final gateway = group('Gateway');
      var clock = time;
      final zh = language == AppLanguage.zh;
      var calls = 0;
      await _show(tester,
          members: gateway.effectiveMembers,
          language: language,
          now: () => clock,
          recentProbes: () => history.lookup(scope(), gateway),
          onSelectGroupMember: (_, {required closeExistingConnections}) async =>
              const HomeSelectorSelectionResult(
                  HomeSelectorSelectionStatus.failed),
          onProbeGroup: () async {
            final first = calls++ == 0;
            final result = selectorProbeFixture(measurements: [
              _reading('A', first ? 108 : 132),
              _reading('B', first ? 60 : 48)
            ]);
            history.record(scope(), gateway, SelectorProbeBatch(result, clock));
            return result;
          });
      await tester.tap(find.byKey(_probeKey));
      await tester.pumpAndSettle();
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      clock = time.add(const Duration(minutes: 2));
      await tester.tap(find.text('Open picker'));
      await tester.pumpAndSettle();
      expect(calls, 1);
      expect(find.text(zh ? '2 分钟前测得' : 'Measured 2m ago'), findsOneWidget);
      expect(find.text('60 ms'), findsOneWidget);
      await tester.tap(find.byKey(_probeKey));
      await tester.pumpAndSettle();
      expect(
          find.descendant(of: _member('B'), matching: find.text('48 ms (-12)')),
          findsOneWidget);
      expect(
          find.descendant(
              of: _member('A'), matching: find.text('132 ms (+24)')),
          findsOneWidget);
      expect(tester.widget<FilledButton>(find.byKey(_fastestKey)).onPressed,
          isNotNull);
      clock = clock.add(SelectorProbeBatch.freshness);
      await tester.pump(SelectorProbeBatch.freshness);
      expect(find.textContaining(zh ? '已过期' : 'Expired'), findsOneWidget);
      expect(tester.widget<FilledButton>(find.byKey(_fastestKey)).onPressed,
          isNull);
      expect(find.text('48 ms (-12)'), findsOneWidget);
      expect(calls, 2);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets(
      'Pick fastest rechecks the network before switching and ignores '
      'native latencies left over from the retired batch', (tester) async {
    final gateway = LiveSelectorGroupView(
        name: 'Gateway',
        now: 'A',
        defaultSelected: 'A',
        effectiveMembers: const ['A', 'B'],
        memberLatencyMs: const {'A': 120, 'B': 30},
        usesProvider: false);
    final snapshot = LiveSelectorGroupsView(
        tunnelRunning: true,
        ownerEpoch: 'epoch-1',
        proxyRevision: BigInt.one,
        groups: {'Gateway': gateway});
    final history = SelectorProbeHistory();
    final result = selectorProbeFixture(
        measurements: [_reading('A', 120), _reading('B', 30)]);
    history.record(scope(), gateway, SelectorProbeBatch(result, time));
    var network = 'wifi-1';
    var switches = 0;
    await _show(tester,
        members: gateway.effectiveMembers,
        now: () => time,
        recentProbes: () => history.lookup(scope(), gateway),
        readLiveSelectors: ({required force}) async {
          expect(force, isTrue);
          history.reconcile(scope(network: network), snapshot.groups);
          return snapshot;
        },
        onProbeGroup: () async => result,
        onSelectGroupMember: (_, {required closeExistingConnections}) async {
          switches++;
          return const HomeSelectorSelectionResult(
              HomeSelectorSelectionStatus.confirmed);
        });
    expect(tester.widget<FilledButton>(find.byKey(_fastestKey)).onPressed,
        isNotNull);
    network = 'cellular-2';
    await tester.tap(find.byKey(_fastestKey));
    await tester.pumpAndSettle();
    expect(switches, 0);
    expect(find.text('Measured just now'), findsNothing);
    expect(find.text('30 ms'), findsOneWidget);
    expect(
        tester.widget<FilledButton>(find.byKey(_fastestKey)).onPressed, isNull);
  });

  testWidgets(
      'a saved selection without any confirmed live member keeps '
      'its saved label until readback', (tester) async {
    final snapshot = LiveSelectorGroupsView(
        tunnelRunning: true,
        ownerEpoch: 'epoch-1',
        proxyRevision: BigInt.one,
        groups: {
          'Gateway': LiveSelectorGroupView(
              name: 'Gateway',
              now: '',
              defaultSelected: '',
              effectiveMembers: const ['A', 'B'],
              usesProvider: false)
        });
    await _show(tester,
        members: const ['A', 'B'],
        readLiveSelectors: ({required force}) async => snapshot,
        onSelectGroupMember: (action,
                {required closeExistingConnections}) async =>
            HomeSelectorSelectionResult.committedWithoutReadback(
                SelectorGroupOverridesView.empty, BigInt.one, action));
    await tester.tap(_member('B'));
    await tester.pumpAndSettle();
    expect(
        find.descendant(
            of: _member('B'), matching: find.text('Saved selection')),
        findsOneWidget);
    expect(find.byIcon(Icons.check_rounded), findsNothing);
  });

  testWidgets(
      'pending indicator stays on the tapped row while the last confirmed member keeps its checkmark',
      (tester) async {
    final pending = Completer<HomeSelectorSelectionResult>();
    await _show(tester,
        members: const ['A', 'B'],
        onSelectGroupMember: (_, {required closeExistingConnections}) =>
            pending.future);
    await tester.tap(_member('B'));
    await tester.pump();
    expect(find.descendant(of: _member('B'), matching: find.text('Switching…')),
        findsOneWidget);
    expect(
        find.descendant(
            of: _member('A'), matching: find.byIcon(Icons.check_rounded)),
        findsOneWidget);
    expect(
        find.descendant(
            of: _member('B'), matching: find.byIcon(Icons.check_rounded)),
        findsNothing);
    pending.complete(HomeSelectorSelectionResult(
        HomeSelectorSelectionStatus.confirmed,
        committed: true,
        liveReadback: LiveSelectorGroupsView(
            tunnelRunning: true,
            ownerEpoch: 'new',
            proxyRevision: BigInt.two,
            groups: {
              'Gateway': group('Gateway', ['B', 'A'])
            })));
    await tester.pumpAndSettle();
    expect(find.text('Switching…'), findsNothing);
    expect(
        find.descendant(
            of: _member('B'), matching: find.byIcon(Icons.check_rounded)),
        findsOneWidget);
  });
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

  for (final language in AppLanguage.values) {
    testWidgets(
        'reachable filter keeps a timed-out current member and offers a reset in ${language.name}',
        (tester) async {
      const names = ['Current', 'Second', 'Third'];
      final zh = language == AppLanguage.zh;
      final failures = selectorProbeFixture(measurements: [
        for (final name in names) _reading(name, -1, error: 'timeout'),
      ]);
      final mixed = selectorProbeFixture(measurements: [
        _reading('Current', -1, error: 'timeout'),
        _reading('Second', 15),
        _reading('Third', -1, error: 'refused'),
      ]);
      var probes = 0;
      await _show(tester,
          members: names,
          language: language,
          onProbeGroup: () async => probes++ == 0 ? mixed : failures);
      final filter = find.byKey(const Key('selector-hide-timeouts'));
      expect(filter, findsNothing);
      await tester.tap(find.byKey(const Key('home-selector-probe')));
      await tester.pumpAndSettle();
      expect(tester.widget<FilterChip>(filter).selected, isFalse);
      await tester.tap(filter);
      await tester.pumpAndSettle();
      expect(_member('Current'), findsOneWidget);
      expect(
          find.descendant(
              of: _member('Current'),
              matching: find.text(zh ? '当前成员' : 'Current member')),
          findsOneWidget);
      expect(_member('Second'), findsOneWidget);
      expect(_member('Third'), findsNothing);
      await tester.tap(find.byKey(const Key('home-selector-probe')));
      await tester.pumpAndSettle();
      expect(_member('Current'), findsOneWidget);
      expect(_member('Second'), findsNothing);
      expect(find.text(zh ? '没有测得可用成员。' : 'No reachable members.'),
          findsOneWidget);
      await tester.tap(find.text(zh ? '显示全部节点' : 'Show all nodes'));
      await tester.pumpAndSettle();
      expect(tester.widget<FilterChip>(filter).selected, isFalse);
      for (final name in names) {
        expect(_member(name), findsOneWidget);
      }
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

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
    expect(find.text('New connections default to Warm'), findsOneWidget);
    expect(find.textContaining('where authorized'), findsOneWidget);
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

  for (final size in const [
    Size(360, 640),
    Size(420, 840),
    Size(760, 900),
    Size(1070, 900)
  ]) {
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
