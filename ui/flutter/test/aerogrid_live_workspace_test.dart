import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/access_path_map.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/live_connection_telemetry.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/design/atlas_viewport.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/rules/routing_grant_status.dart';
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/home/home_network_inspector.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/home/home_page_presenter.dart';
import 'package:netpilot/home/home_selector_group_sheet.dart';
import 'package:netpilot/home/home_selector_selection_result.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/home/home_traffic_overview.dart';
import 'package:netpilot/home/simple_home_page.dart';

import 'home_traffic_overview_test.dart'
    show disableMotion, trafficOwner, trafficSnapshot;
import 'support/control_v1_test_support.dart';
import 'support/product_test_fonts.dart';
import 'support/selector_group_fixtures.dart';
import 'support/target_evidence_fixtures.dart';
import 'support/tunnel_status_fixtures.dart';

const _impactAction = Key('live-connections-impact-report');

void main() {
  testWidgets('selector badge identifies the source of the member', (t) async {
    final group = ProxyGroupView(
        name: 'Group', type: 'select', proxies: ['first', 'second']);
    final configured = ProxyGroupView(
        name: 'Group',
        type: 'select',
        proxies: group.proxies,
        defaultSelected: 'second');
    final live = LiveSelectorGroupView(
        name: 'Group',
        now: 'first',
        defaultSelected: 'second',
        effectiveMembers: group.proxies,
        usesProvider: false);
    LiveSelectorGroupView membersOnly(String configuredDefault) =>
        LiveSelectorGroupView(
            name: group.name,
            now: '',
            defaultSelected: configuredDefault,
            effectiveMembers: group.proxies,
            usesProvider: false);
    for (final (g, saved, observed, label, member) in [
      (group, null, null, 'Live member not yet read', null),
      (group, null, membersOnly(''), 'Live member not yet read', null),
      (group, null, membersOnly('second'), 'Profile default', 'second'),
      (configured, null, null, 'Profile default', 'second'),
      (configured, 'second', null, 'Saved selection', 'second'),
      (configured, 'second', live, 'Current member', 'first'),
    ]) {
      await t.pumpWidget(AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: HomeSelectorGroupControl(
                      group: g,
                      manualSelection: saved,
                      liveGroup: observed)))));
      expect(find.text(label), findsOneWidget);
      if (member != null) expect(find.text(member), findsOneWidget);
      if (observed == null || observed.now.isEmpty) {
        expect(find.text('Current member'), findsNothing);
      }
    }
  });

  setUpAll(loadProductTestFonts);

  testWidgets(
      'node search, focus and scroll survive picker Back and system Back; Close exits the only sheet',
      (tester) async {
    final owner = trafficOwner('8');
    final profile = ProfileView(
        id: owner.profileId,
        sourceName: 'Daily.yaml',
        configHash: 'profile',
        engine: 'mihomo',
        nodes: const [],
        rules: const [],
        warnings: const [],
        proxyGroups: [
          for (var i = 0; i < 10; i++)
            ProxyGroupView(
                name: 'Gateway $i',
                type: 'select',
                proxies: ['Edge A', 'Edge B'])
        ]);
    final runtime = trafficSnapshot(owner, const []);
    await _showSelectorWorkspace(tester,
        size: const Size(393, 873),
        scale: 1,
        profile: profile,
        child: HomeTrafficOverview(
            owner: owner,
            profile: profile,
            minimumStateVersion: runtime.stateVersion,
            liveWorkspace: true,
            read: (_) async => runtime,
            onSelectGroupMember: (action,
                    {required closeExistingConnections}) async =>
                HomeSelectorSelectionResult.confirmed(runtime)));
    await tester.ensureVisible(find.byTooltip('全部节点'));
    await tester.tap(find.byTooltip('全部节点'));
    await tester.pumpAndSettle();
    final sheet = find.byType(BottomSheet);
    final search = find.descendant(of: sheet, matching: find.byType(TextField));
    await tester.enterText(search, 'Gate');
    await tester.pumpAndSettle();
    final focus = FocusManager.instance.primaryFocus;
    final inventory =
        find.descendant(of: sheet, matching: find.byType(CustomScrollView));
    final scroll = tester
        .state<ScrollableState>(find
            .descendant(of: inventory, matching: find.byType(Scrollable))
            .first)
        .position;
    scroll.jumpTo(32);
    await tester.pumpAndSettle();
    final offset = scroll.pixels;
    expect(offset, greaterThan(0));
    final switcher = find.descendant(
        of: sheet,
        matching: find.byKey(const Key('home-selector-switch:Gateway 0')));
    Future<void> open() async {
      final rect = tester.getRect(switcher);
      expect(rect.height, greaterThanOrEqualTo(48));
      expect(rect.width, greaterThanOrEqualTo(48));
      // This point is in the padded hit area, outside the painted 28dp pill.
      await tester.tapAt(Offset(rect.center.dx, rect.top + 1));
      await tester.pumpAndSettle();
      expect(sheet, findsOneWidget);
      expect(find.text('选择默认成员'), findsOneWidget);
      expect(find.byType(ConnectionControlBar, skipOffstage: false),
          findsOneWidget);
      tester.view.viewInsets = const FakeViewPadding(bottom: 240);
      await tester.pumpAndSettle();
      final stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
      expect(stop.hitTestable(), findsOneWidget);
      expect(tester.getRect(stop).bottom, lessThanOrEqualTo(873 - 240));
      tester.view.resetViewInsets();
      await tester.pumpAndSettle();
    }

    for (final systemBack in [false, true]) {
      await open();
      if (systemBack) {
        await tester.binding.handlePopRoute();
      } else {
        await tester.tap(find.byType(BackButton));
      }
      await tester.pumpAndSettle();
      expect(sheet, findsOneWidget);
      expect(tester.widget<TextField>(search).controller!.text, 'Gate');
      expect(scroll.pixels, closeTo(offset, .1));
      expect(FocusManager.instance.primaryFocus, same(focus));
    }
    await open();
    await tester.tap(find.byTooltip('关闭策略组切换'));
    await tester.pumpAndSettle();
    expect(sheet, findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('stopped Home offers a provider selector connection prompt',
      (tester) async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    await bridge.saveProfile(providerSelectorProfileYaml,
        sourceName: 'provider.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await controller.setSelectorGroupSelection(
        const SelectorGroupSelectionAction.select(
            groupName: 'Gateway', memberName: 'Provider Two'));
    disableMotion(tester);
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Builder(
          builder: (context) => HomePagePresenter(
            controller: controller,
            dialogs: HomeDialogs(context),
          ).build(context),
        ),
      ),
    ));
    await tester.pumpAndSettle();
    final switcher = find.byKey(const Key('home-selector-switch:Gateway'));
    expect(find.text('Provider Two'), findsOneWidget);
    expect(find.text('手动'), findsOneWidget);
    await tester.ensureVisible(switcher);
    await tester.tap(switcher);
    await tester.pumpAndSettle();
    expect(find.text('该策略组依赖订阅集或动态筛选，连接 VPN 后可查看并切换实时节点。'), findsOneWidget);
    expect(find.text('已保存选择 · Provider Two'), findsOneWidget);
    expect(find.byKey(const Key('home-selector-member:Provider One')),
        findsNothing);
    expect(find.byKey(const Key('home-selector-reset')), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'six Home cells pin both Selectors above ten proxies and align their row',
      (tester) async {
    final owner = trafficOwner('8');
    final names = List.generate(10, (index) => 'Edge $index');
    final profile = ProfileView(
      id: owner.profileId,
      sourceName: 'Many nodes.yaml',
      configHash: 'profile',
      engine: 'mihomo',
      nodes: [
        for (final name in names)
          NodeView(displayName: name, type: 'ss', endpointHash: name),
      ],
      proxyGroups: [
        ProxyGroupView(name: 'Proxy', type: 'select', proxies: names),
        ProxyGroupView(name: 'Streaming', type: 'select', proxies: ['DIRECT']),
      ],
      rules: const [],
      warnings: const [],
    );
    final runtime = trafficSnapshot(owner, const []).copyWith(
      selectorOverrides: SelectorGroupOverridesView(
          controlRevision: BigInt.one, selections: {'Proxy': names.first}),
    );
    await _showSelectorWorkspace(
      tester,
      size: const Size(1070, 760),
      scale: 1,
      profile: profile,
      child: HomeTrafficOverview(
        owner: owner,
        profile: profile,
        minimumStateVersion: runtime.stateVersion,
        liveWorkspace: true,
        read: (_) async => runtime,
        onSelectGroupMember: (_, {required closeExistingConnections}) async =>
            HomeSelectorSelectionResult.confirmed(runtime),
      ),
    );
    final proxy = find.byKey(const Key('group:Proxy'));
    final streaming = find.byKey(const Key('group:Streaming'));
    expect(proxy, findsOneWidget);
    expect(streaming, findsOneWidget);
    expect(tester.getRect(proxy).top, tester.getRect(streaming).top);
    expect(tester.getRect(proxy).bottom, tester.getRect(streaming).bottom);
    expect(
        names.where((name) =>
            find.byKey(ValueKey('proxy:$name')).evaluate().isNotEmpty),
        hasLength(4));

    await tester.tap(find.byTooltip('全部节点'));
    await tester.pumpAndSettle();
    final rows = find.descendant(
        of: find.byType(BottomSheet), matching: find.byType(ListTile));
    expect(tester.widget<ListTile>(rows.at(0)).title,
        isA<Text>().having((text) => text.data, 'title', 'Proxy'));
    expect(tester.widget<ListTile>(rows.at(1)).title,
        isA<Text>().having((text) => text.data, 'title', 'Streaming'));
    expect(tester.takeException(), isNull);
  });

  Future<void> verifySelectorReadback(WidgetTester tester,
      {required bool immediateBack}) async {
    final owner = trafficOwner('8');
    final profile = ProfileView(
      id: owner.profileId,
      sourceName: 'Hybrid.yaml',
      configHash: 'profile',
      engine: 'mihomo',
      nodes: const [],
      proxyGroups: [
        ProxyGroupView(
            name: 'Gateway',
            type: 'select',
            proxies: ['DIRECT', 'Static Relay', 'Nested']),
        ProxyGroupView(name: 'Streaming', type: 'select'),
      ],
      rules: const [],
      warnings: const [],
    );
    var runtime = trafficSnapshot(owner, const []);
    final probe = _probe(owner, const [
      ('direct', 'DIRECT', 23, ''),
      ('node', 'Static Relay', 51, ''),
      ('proxy_group', 'Nested', 81, ''),
    ]);
    var selected = 'Provider One';
    var sibling = 'Stream One';
    var reads = 0, trafficReads = 0, writes = 0;
    var selectionBusy = true;
    var stopped = false;
    final background = Completer<LiveSelectorGroupsView>();
    final connected = ValueNotifier(true);
    addTearDown(connected.dispose);
    LiveSelectorGroupsView snapshot() => stopped
        ? LiveSelectorGroupsView.stopped()
        : LiveSelectorGroupsView(
            tunnelRunning: true,
            ownerEpoch: 'rm1:${'a' * 32}:1',
            proxyRevision:
                runtime.selectorOverrides.controlRevision + BigInt.one,
            groups: {
              for (final (group, now, members) in [
                (
                  'Gateway',
                  selected,
                  [
                    'Provider One',
                    'Provider Two',
                    'DIRECT',
                    'Static Relay',
                    'Nested'
                  ]
                ),
                ('Streaming', sibling, ['Stream One', 'Stream Two']),
              ])
                group: LiveSelectorGroupView(
                    name: group,
                    now: now,
                    defaultSelected: members.first,
                    effectiveMembers: members,
                    usesProvider: true),
            },
          );
    final before = snapshot();
    await _showSelectorWorkspace(
      tester,
      size: const Size(393, 873),
      scale: 1,
      profile: profile,
      child: ValueListenableBuilder<bool>(
        valueListenable: connected,
        builder: (context, active, _) => !active
            ? const SizedBox.shrink()
            : HomeTrafficOverview(
                owner: owner,
                profile: profile,
                minimumStateVersion: runtime.stateVersion,
                liveWorkspace: true,
                runtimeConfig: runtime,
                pathProbeResult: probe,
                read: (_) async {
                  trafficReads++;
                  return runtime;
                },
                readLiveSelectorGroups: () async {
                  reads++;
                  if (reads == 2) return background.future;
                  if (reads == 3) throw TimeoutException('fixture OP167');
                  return snapshot();
                },
                onSelectGroupMember: (action,
                    {required closeExistingConnections}) async {
                  writes++;
                  if (selectionBusy) {
                    return const HomeSelectorSelectionResult(
                        HomeSelectorSelectionStatus.busy);
                  }
                  selected = (action as SelectGroupMemberAction).memberName;
                  sibling = 'Stream Two';
                  if (!immediateBack) {
                    return HomeSelectorSelectionResult.committedWithoutReadback(
                        runtime.selectorOverrides, BigInt.one, action);
                  }
                  runtime = runtime.copyWith(
                      selectorOverrides: SelectorGroupOverridesView(
                          controlRevision: BigInt.one,
                          selections: {'Gateway': selected}));
                  return HomeSelectorSelectionResult.confirmed(runtime);
                },
              ),
      ),
    );
    expect(reads, 1);
    await tester.pump(const Duration(seconds: 8));
    await tester.pump();
    expect(trafficReads, greaterThan(1));
    expect(reads, 1);
    Future<void> tap(Finder finder) async {
      await tester.ensureVisible(finder);
      await tester.pumpAndSettle();
      await tester.tap(finder);
      await tester.pumpAndSettle();
    }

    await tap(find.byTooltip('全部节点'));
    final modal = find.byType(BottomSheet).last;
    final gateway = find.descendant(
        of: modal,
        matching: find.byKey(const Key('home-selector-switch:Gateway')));
    await tap(gateway);
    expect(reads, 2);
    await tester.pump(const Duration(milliseconds: 150));
    expect(find.descendant(of: modal, matching: find.text('正在刷新')),
        findsOneWidget);
    expect(find.text('23 ms'), findsOneWidget);
    expect(find.text('51 ms'), findsOneWidget);
    expect(find.text('81 ms'), findsOneWidget);
    Finder member(String name) =>
        find.byKey(ValueKey('home-selector-member:$name'));
    Finder current(String name) =>
        find.descendant(of: member(name), matching: find.text('当前成员'));
    await tap(member('Provider Two'));
    expect(writes, 1);
    expect(find.text('正在执行其他操作，请稍候'), findsOneWidget);
    selectionBusy = false;
    await tap(member('Provider Two'));
    expect(writes, 2);
    expect(reads, 3);
    expect(member('Provider One'), findsOneWidget);
    expect(current('Provider One'), findsNothing);
    expect(
        find.descendant(
            of: member('Provider Two'), matching: find.text('已保存选择')),
        findsOneWidget);
    expect(find.descendant(of: modal, matching: find.text('当前成员尚未读取')),
        findsOneWidget);
    expect(find.text('重试读取'), findsOneWidget);
    expect(find.text('选择已保存，实时切换待确认'), findsOneWidget);
    expect(find.text('暂时无法读取实时节点。'), findsNothing);
    expect(find.text('81 ms'), findsNothing);
    expect(find.text('23 ms'), findsOneWidget);
    expect(find.text('51 ms'), findsOneWidget);

    Future<void> resume() async {
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pumpAndSettle();
    }

    if (immediateBack) {
      await tap(find.byType(BackButton));
      expect(reads, 3);
      expect(find.descendant(of: modal, matching: find.text('当前成员')),
          findsNothing);
      final gatewayRow = find.ancestor(
          of: gateway, matching: find.byType(HomeSelectorGroupControl));
      expect(find.descendant(of: gatewayRow, matching: find.text('已保存选择')),
          findsOneWidget);
      expect(
          find.descendant(of: gatewayRow, matching: find.text('Provider Two')),
          findsOneWidget);
      final siblingRow = find.ancestor(
          of: find.descendant(
              of: modal,
              matching:
                  find.byKey(const Key('home-selector-switch:Streaming'))),
          matching: find.byType(HomeSelectorGroupControl));
      expect(find.descendant(of: siblingRow, matching: find.text('当前成员尚未读取')),
          findsOneWidget);
      await tap(gateway);
    } else {
      await tap(find.text('重试读取'));
    }
    expect(writes, 2);
    expect(reads, 4);
    background.complete(before);
    await tester.pumpAndSettle();
    expect(current('Provider Two'), findsOneWidget);
    if (!immediateBack) {
      expect(find.text('新连接默认使用 Provider Two'), findsOneWidget);
    }
    await tap(find.byType(BackButton));
    expect(
        find
            .descendant(of: modal, matching: find.text('Stream Two'))
            .hitTestable(),
        findsOneWidget);
    expect(find.descendant(of: modal, matching: find.text('Stream One')),
        findsNothing);

    await tap(gateway);
    expect(reads, 4);
    await tap(find.byType(BackButton));
    expect(reads, 4);
    stopped = true;
    await resume();
    expect(reads, 5);
    expect(gateway, findsNothing);
    expect(find.text('VPN 会话暂不可用').hitTestable(), findsOneWidget);
    connected.value = false;
    await tester.pumpAndSettle();
    expect(find.byTooltip('关闭节点列表').hitTestable(), findsOneWidget);
    stopped = false;
    connected.value = true;
    await tester.pumpAndSettle();
    expect(reads, 6);
    expect(gateway, findsNothing);
    await tap(find.byTooltip('关闭节点列表'));
    expect(
        find.byKey(const Key('home-selector-switch:Gateway')), findsOneWidget);
    expect(tester.takeException(), isNull);
  }

  for (final immediateBack in [true, false]) {
    testWidgets(
        'selector readback retains cached inventory and refreshes sibling rows (immediate Back: $immediateBack)',
        (tester) =>
            verifySelectorReadback(tester, immediateBack: immediateBack));
  }

  testWidgets('inline selector keeps stale inventory during an authority check',
      (tester) async {
    final owner = trafficOwner('8');
    final group = ProxyGroupView(name: 'Gateway', type: 'select');
    final profile = ProfileView(
        id: owner.profileId,
        sourceName: 'Daily.yaml',
        configHash: 'profile',
        engine: 'mihomo',
        nodes: const [],
        rules: const [],
        warnings: const [],
        proxyGroups: [group]);
    final runtime = trafficSnapshot(owner, const []);
    final authority = ValueNotifier(true);
    addTearDown(authority.dispose);
    var rechecks = 0, writes = 0;
    await _showSelectorWorkspace(tester,
        size: const Size(393, 873),
        scale: 1,
        profile: profile,
        child: ValueListenableBuilder<bool>(
            valueListenable: authority,
            builder: (context, confirmed, _) => HomeTrafficOverview(
                owner: owner,
                profile: profile,
                minimumStateVersion: runtime.stateVersion,
                liveWorkspace: true,
                snapshotAuthorityConfirmed: confirmed,
                read: (_) async => runtime,
                recheckSelectorAuthority: () async {
                  rechecks++;
                  authority.value = true;
                },
                readLiveSelectorGroups: () async => LiveSelectorGroupsView(
                        tunnelRunning: true,
                        proxyRevision: BigInt.one,
                        ownerEpoch: 'rm1:${'a' * 32}:1',
                        groups: {
                          'Gateway': LiveSelectorGroupView(
                              name: 'Gateway',
                              now: 'Provider One',
                              defaultSelected: '',
                              usesProvider: true,
                              effectiveMembers: [
                                'Provider One',
                                'Provider Two'
                              ])
                        }),
                onSelectGroupMember: (action,
                    {required closeExistingConnections}) async {
                  writes++;
                  return HomeSelectorSelectionResult.confirmed(runtime);
                })));
    final sheet = find.byType(BottomSheet);
    await tester.ensureVisible(find.byTooltip('全部节点'));
    await tester.tap(find.byTooltip('全部节点'));
    await tester.pumpAndSettle();
    final open = find.descendant(
        of: sheet,
        matching: find.byKey(const Key('home-selector-switch:Gateway')));
    await tester.tap(open);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.textContaining('原授权范围'), findsOneWidget);
    expect(find.descendant(of: sheet, matching: find.text('当前成员')),
        findsOneWidget);
    authority.value = false;
    await tester.pumpAndSettle();
    final member = find.byKey(const Key('home-selector-member:Provider One'));
    expect(member, findsOneWidget);
    expect(tester.widget<InkWell>(member).onTap, isNull);
    expect(
        find.descendant(of: sheet, matching: find.text('当前成员')), findsNothing);
    expect(find.text('当前成员尚未读取'), findsWidgets);
    await tester.tap(find.text('重试读取'));
    await tester.pumpAndSettle();
    expect(rechecks, 1);
    expect(find.descendant(of: member, matching: find.text('当前成员')),
        findsOneWidget);
    expect(writes, 0);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'a bounded OP167 response still shows the current and configured default',
      (tester) async {
    final owner = trafficOwner('8');
    final group = ProxyGroupView(name: 'Large subscription', type: 'select');
    final profile = ProfileView(
        id: owner.profileId,
        sourceName: 'Large.yaml',
        configHash: 'profile',
        engine: 'mihomo',
        nodes: const [],
        proxyGroups: [group],
        rules: const [],
        warnings: const []);
    const current = 'Current beyond the inventory';
    const configuredDefault = 'Default beyond the inventory';
    await _showSelectorWorkspace(
      tester,
      size: const Size(393, 873),
      scale: 1,
      profile: profile,
      child: Builder(
          builder: (context) => TextButton(
                onPressed: () => showSelectorGroupSheet(context,
                    group: group,
                    overrides: SelectorGroupOverridesView.empty,
                    liveGroup: LiveSelectorGroupView(
                        name: group.name,
                        now: current,
                        defaultSelected: configuredDefault,
                        usesProvider: true,
                        effectiveMembers:
                            List.generate(512, (index) => 'Provider $index'))),
                child: const Text('Open'),
              )),
    );
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    final active = find.byKey(const Key('home-selector-member:$current'));
    expect(
        find.descendant(of: active, matching: find.text('当前成员')).hitTestable(),
        findsOneWidget);
    expect(
        find.text('配置默认节点 · $configuredDefault').hitTestable(), findsOneWidget);
    expect(find.byKey(const Key('home-selector-member:$configuredDefault')),
        findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'Home and Nodes switch a selector through OP166 and read back the choice',
      (tester) async {
    MockBridge.reset();
    final client = RecordingSelectorClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(selectorProfileYaml, sourceName: 'Daily.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final profile = controller.state.profile!;
    final initial = controller.state.runtimeConfig!;
    final owner = RuntimeEvidenceOwner(
      profileId: profile.id,
      session: trafficOwner('8').session,
      artifact: TunnelArtifactIdentityView(
        configSha256: 'a' * 64,
        sourceStateVersion: initial.stateVersion,
        smartRouting: true,
      ),
    );
    await _showSelectorWorkspace(
      tester,
      size: const Size(393, 873),
      scale: 1,
      profile: profile,
      child: AnimatedBuilder(
        animation: controller,
        builder: (context, _) => HomeTrafficOverview(
          owner: owner,
          profile: profile,
          minimumStateVersion: initial.stateVersion,
          liveWorkspace: true,
          read: (id) => bridge.runtimeConfig(id, preview: true),
          runtimeConfig: controller.state.runtimeConfig,
          onSelectGroupMember: controller.setSelectorGroupSelection,
          pathProbeResult: selectorProbeFixture(owner: owner),
        ),
      ),
    );
    final card = find.byKey(const Key('group:Gateway'));
    final switchGroup = find.byKey(const Key('home-selector-switch:Gateway'));
    Finder inCard(String label) =>
        find.descendant(of: card, matching: find.text(label));
    final close = find
        .bySemanticsIdentifier(homeNetworkInspectionCloseSemanticsIdentifier);
    final closeConnections =
        find.byKey(const Key('home-selector-close-existing'));
    final stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
    final reset = find.byKey(const Key('home-selector-reset'));
    Finder member(String name) =>
        find.byKey(ValueKey('home-selector-member:$name'));
    Finder badge(String name, String source) =>
        find.descendant(of: member(name), matching: find.text(source));
    Future<void> tap(Finder finder) async {
      await tester.ensureVisible(finder);
      await tester.pumpAndSettle();
      await tester.tap(finder);
      await tester.pumpAndSettle();
    }

    expect(inCard('Edge Japan'), findsOneWidget);
    await tap(switchGroup);
    expect(find.text('选择默认成员'), findsOneWidget);
    expect(stop.hitTestable(), findsOneWidget);
    expect(close.hitTestable(), findsOneWidget);
    expect(badge('Edge Japan', '配置默认'), findsOneWidget);
    expect(find.text('34 ms'), findsOneWidget);
    expect(find.text('超时'), findsOneWidget);
    expect(find.text('失败'), findsOneWidget);
    final smart = find.text('智能选路仍可在原授权范围内改选。');
    expect(smart.hitTestable(), findsOneWidget);
    expect(reset, findsNothing);
    expect(tester.widget<SwitchListTile>(closeConnections).value, isFalse);

    await tap(member('Edge West'));
    final first = client.calls.single;
    expect(first.closeExisting, isFalse);
    expect(first.controlRevision, BigInt.zero);
    expect(
        first.action,
        isA<SelectGroupMemberAction>()
            .having((action) => action.groupName, 'group', 'Gateway')
            .having((action) => action.memberName, 'member', 'Edge West'));
    expect(badge('Edge West', '已保存选择'), findsOneWidget);
    expect(find.text('选择已保存，实时切换待确认'), findsOneWidget);
    await tap(close.hitTestable());
    expect(inCard('Edge West'), findsOneWidget);
    expect(inCard('手动'), findsOneWidget);

    await tap(find.byTooltip('全部节点'));
    final inventory = find.byType(BottomSheet);
    expect(find.text('线路节点'), findsOneWidget);
    final rowSwitch = find.descendant(of: inventory, matching: switchGroup);
    await tap(rowSwitch);
    expect(smart.hitTestable(), findsOneWidget);
    expect(badge('Edge West', '已保存选择'), findsOneWidget);
    expect(stop.hitTestable(), findsOneWidget);
    expect(tester.widget<SwitchListTile>(closeConnections).value, isFalse);
    await tap(closeConnections);
    expect(tester.widget<SwitchListTile>(closeConnections).value, isTrue);
    await tap(member('Edge Japan'));
    expect(client.calls[1].closeExisting, isTrue);
    expect(badge('Edge Japan', '已保存选择'), findsOneWidget);
    await tap(reset);
    expect(
        client.calls[2].action,
        isA<ResetGroupSelectionAction>()
            .having((action) => action.groupName, 'group', 'Gateway'));
    expect(client.calls[2].closeExisting, isTrue);
    expect(smart.hitTestable(), findsOneWidget);
    expect(find.textContaining('暂停'), findsNothing);
    expect(badge('Edge Japan', '配置默认'), findsOneWidget);
    expect(find.text('选择已保存，实时切换待确认'), findsOneWidget);
    expect(reset, findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Home and Nodes probe the same live selector with keyboard room',
      (tester) async {
    final owner = trafficOwner('8');
    final runtime = trafficSnapshot(owner, const []);
    final authority = ValueNotifier(true);
    addTearDown(authority.dispose);
    final group = ProxyGroupView(
      name: 'Gateway',
      type: 'select',
      proxies: [...selectorFixtureGroup.proxies, 'Edge Dallas', 'Edge Atlanta'],
      defaultSelected: 'Edge West',
    );
    final profile = ProfileView(
      id: owner.profileId,
      sourceName: 'Daily.yaml',
      configHash: 'profile',
      engine: 'mihomo',
      nodes: const [],
      proxyGroups: [group],
      rules: const [],
      warnings: const [],
    );
    final groups = <String>[];
    var reads = 0;
    LiveSelectorGroupsView snapshot({int? delay}) => LiveSelectorGroupsView(
            tunnelRunning: true,
            ownerEpoch: 'rm1:${'a' * 32}:1',
            proxyRevision: BigInt.one,
            groups: {
              group.name: LiveSelectorGroupView(
                name: group.name,
                now: 'Edge West',
                defaultSelected: 'Edge West',
                effectiveMembers: group.proxies,
                usesProvider: false,
                memberLatencyMs: {if (delay != null) 'Edge Japan': delay},
              )
            });
    await _showSelectorWorkspace(
      tester,
      size: const Size(360, 640),
      scale: 1.3,
      profile: profile,
      child: ValueListenableBuilder(
        valueListenable: authority,
        builder: (context, confirmed, _) => HomeTrafficOverview(
          owner: owner,
          profile: profile,
          minimumStateVersion: runtime.stateVersion,
          liveWorkspace: true,
          runtimeConfig: runtime,
          snapshotAuthorityConfirmed: confirmed,
          read: (_) async => runtime,
          readLiveSelectorGroups: () async {
            reads++;
            return snapshot();
          },
          onSelectGroupMember: (_, {required closeExistingConnections}) async =>
              HomeSelectorSelectionResult.confirmed(runtime),
          onProbeGroup: (groupName) async {
            groups.add(groupName);
            return (
              measurements: _probe(owner, [('node', 'Edge Japan', 16, '')]),
              selectors: snapshot(delay: 16)
            );
          },
        ),
      ),
    );
    Future<void> tap(Finder target) async {
      await tester.ensureVisible(target);
      await tester.pumpAndSettle();
      await tester.tap(target);
      await tester.pumpAndSettle();
    }

    final switcher = find.byKey(const Key('home-selector-switch:Gateway'));
    final probe = find.byKey(const Key('home-selector-probe'));
    final close = find
        .bySemanticsIdentifier(homeNetworkInspectionCloseSemanticsIdentifier);
    await tap(switcher);
    final beforeProbe = reads;
    await tap(probe);
    expect(reads, beforeProbe,
        reason: 'the picker already has the verified post-probe snapshot');
    expect(find.text('16 ms'), findsOneWidget);
    await tap(close.hitTestable());

    await tap(find.byTooltip('全部节点'));
    await tap(
        find.descendant(of: find.byType(BottomSheet), matching: switcher));
    final search = find.byKey(const Key('home-selector-search'));
    await tester.enterText(search, 'Japan');
    tester.view.viewInsets = const FakeViewPadding(bottom: 245);
    await tester.pumpAndSettle();
    expect(search.hitTestable(), findsOneWidget);
    expect(tester.takeException(), isNull);
    tester.view.resetViewInsets();
    FocusManager.instance.primaryFocus?.unfocus();
    await tester.pumpAndSettle();
    await tap(probe);
    expect(find.text('16 ms'), findsOneWidget);
    expect(groups, ['Gateway', 'Gateway']);

    authority.value = false;
    await tester.pumpAndSettle();
    expect(probe, findsNothing);
    expect(find.text('16 ms'), findsNothing);
  });

  for (final size in const [
    Size(360, 640),
    Size(393, 873),
    Size(844, 390),
    Size(1070, 760),
    Size(1280, 800),
  ]) {
    for (final scale in [1.0, 1.3, 2.0]) {
      testWidgets('selector card, Nodes and picker fit $size at ${scale}x',
          (tester) async {
        final owner = trafficOwner('8');
        final group = ProxyGroupView(
          name: '国际线路与备用出口 International Gateway',
          type: 'Select',
          proxies: [
            ...selectorFixtureGroup.proxies,
            'A long member label for an existing edge in the current configuration'
          ],
          defaultSelected: selectorFixtureGroup.defaultSelected,
        );
        final profile = ProfileView(
          id: owner.profileId,
          sourceName: 'Daily.yaml',
          configHash: 'profile',
          engine: 'mihomo',
          nodes: const [],
          proxyGroups: [group],
          rules: const [],
          warnings: const [],
        );
        final runtime = trafficSnapshot(owner, const []).copyWith(
          selectorOverrides: SelectorGroupOverridesView(
              controlRevision: BigInt.one,
              selections: {group.name: 'Edge West'}),
        );
        await _showSelectorWorkspace(
          tester,
          size: size,
          scale: scale,
          profile: profile,
          child: HomeTrafficOverview(
            owner: owner,
            profile: profile,
            minimumStateVersion: targetFixtureVersion,
            liveWorkspace: true,
            read: (_) async => runtime,
            pathProbeResult: selectorProbeFixture(owner: owner),
            onSelectGroupMember: (action,
                    {required closeExistingConnections}) async =>
                HomeSelectorSelectionResult.confirmed(runtime),
          ),
        );
        final switchGroup =
            find.byKey(ValueKey('home-selector-switch:${group.name}'));
        await tester.ensureVisible(find.byTooltip('全部节点'));
        await tester.pumpAndSettle();
        await tester.tap(find.byTooltip('全部节点'));
        await tester.pumpAndSettle();
        final row = find.descendant(
            of: find.byType(BottomSheet), matching: switchGroup);
        await Scrollable.ensureVisible(tester.element(row), alignment: .5);
        await tester.pumpAndSettle();
        expect(row.hitTestable(), findsOneWidget);
        await tester.tap(row);
        await tester.pumpAndSettle();
        expect(find.text('选择默认成员').hitTestable(), findsOneWidget);
        expect(
            find
                .bySemanticsIdentifier(
                    homeNetworkInspectionCloseSemanticsIdentifier)
                .hitTestable(),
            findsOneWidget);
        expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
            findsOneWidget);
        expect(
            find.byKey(const Key('home-selector-close-existing')).hitTestable(),
            findsOneWidget);
        final memberList = find.descendant(
            of: find.byType(HomeSelectorMemberPicker),
            matching: find.byType(CustomScrollView));
        final pickerList = find
            .descendant(of: memberList, matching: find.byType(Scrollable))
            .first;
        await tester.scrollUntilVisible(find.text(group.proxies.last), 85,
            scrollable: pickerList);
        expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
            findsOneWidget);
        expect(tester.takeException(), isNull);
      });

      testWidgets('provider picker switches and resets at $size and ${scale}x',
          (tester) async {
        final owner = trafficOwner('8');
        final group = ProxyGroupView(
          name: '订阅节点与动态筛选 Subscription',
          type: 'select',
        );
        const first = 'Provider One';
        const second =
            'Provider Two · Long subscription label for the current region';
        final profile = ProfileView(
          id: owner.profileId,
          sourceName: 'Provider.yaml',
          configHash: 'provider',
          engine: 'mihomo',
          nodes: const [],
          proxyGroups: [group],
          rules: const [],
          warnings: const [],
        );
        await _showSelectorWorkspace(
          tester,
          size: size,
          scale: scale,
          profile: profile,
          connected: false,
          child: HomeStoppedSelectorGroup(group: group),
        );
        await tester
            .tap(find.byKey(ValueKey('home-selector-switch:${group.name}')));
        await tester.pumpAndSettle();
        expect(find.text('该策略组依赖订阅集或动态筛选，连接 VPN 后可查看并切换实时节点。'), findsOneWidget);
        expect(find.byKey(const Key('home-selector-member:Provider One')),
            findsNothing);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());

        final base = trafficSnapshot(owner, const []);
        var revision = BigInt.one;
        String? selected;
        RuntimeConfigView runtime() => base.copyWith(
              selectorOverrides: SelectorGroupOverridesView(
                controlRevision: revision,
                selections: selected == null ? {} : {group.name: selected!},
              ),
            );
        await _showSelectorWorkspace(
          tester,
          size: size,
          scale: scale,
          profile: profile,
          child: HomeTrafficOverview(
            owner: owner,
            profile: profile,
            minimumStateVersion: targetFixtureVersion,
            liveWorkspace: true,
            read: (_) async => runtime(),
            readLiveSelectorGroups: () async => LiveSelectorGroupsView(
              tunnelRunning: true,
              ownerEpoch: 'rm1:${'a' * 32}:1',
              proxyRevision: revision,
              groups: {
                group.name: LiveSelectorGroupView(
                  name: group.name,
                  now: selected ?? first,
                  defaultSelected: first,
                  effectiveMembers: const [first, second],
                  usesProvider: true,
                  memberLatencyMs: const {first: 31, second: 143},
                ),
              },
            ),
            onSelectGroupMember: (action,
                {required closeExistingConnections}) async {
              expect(closeExistingConnections, isFalse);
              selected = switch (action) {
                SelectGroupMemberAction(:final memberName) => memberName,
                ResetGroupSelectionAction() => null,
                _ => throw StateError('unexpected selector action'),
              };
              revision += BigInt.one;
              return HomeSelectorSelectionResult.confirmed(runtime());
            },
          ),
        );
        final sheet = find.byType(BottomSheet).last;
        Future<void> tap(Finder finder) async {
          await Scrollable.ensureVisible(tester.element(finder), alignment: .5);
          await tester.pumpAndSettle();
          expect(finder.hitTestable(), findsOneWidget);
          await tester.tap(finder);
          await tester.pumpAndSettle();
        }

        Finder member(String name) =>
            find.byKey(ValueKey('home-selector-member:$name'));
        Finder current(String name) =>
            find.descendant(of: member(name), matching: find.text('当前成员'));
        await tap(find.byTooltip('全部节点'));
        await tap(find.descendant(
            of: sheet,
            matching:
                find.byKey(ValueKey('home-selector-switch:${group.name}'))));
        expect(find.descendant(of: sheet, matching: find.text('动态组')),
            findsOneWidget);
        expect(current(first), findsOneWidget);
        expect(find.text('31 ms'), findsOneWidget);
        // Scroll the members, not the independently scrollable footer. The
        // second row can be outside the build cache on short landscape screens.
        final memberList = find.descendant(
            of: find.byType(HomeSelectorMemberPicker),
            matching: find.byType(CustomScrollView));
        final scrollable = find
            .descendant(of: memberList, matching: find.byType(Scrollable))
            .first;
        await tester.scrollUntilVisible(member(second), 70,
            scrollable: scrollable);
        expect(find.text('143 ms'), findsOneWidget);
        await tap(member(second));
        expect(selected, second);
        await tester.scrollUntilVisible(member(second), 70,
            scrollable: scrollable);
        expect(current(second), findsOneWidget);
        final reset = find.byKey(const Key('home-selector-reset'));
        await tester.scrollUntilVisible(reset, -70, scrollable: scrollable);
        await tap(reset);
        expect(selected, isNull);
        expect(revision, BigInt.from(3));
        await tester.scrollUntilVisible(member(first), -70,
            scrollable: scrollable);
        expect(current(first), findsOneWidget);
        expect(find.text('已恢复默认 · 作用于新连接'), findsOneWidget);
        expect(tester.takeException(), isNull);
      });
    }
  }

  const preview = Key('aerogrid-live-preview');
  for (final (posture, size) in [
    ('slab', const Size(393, 873)),
    ('book', const Size(780, 840)),
    ('wide', const Size(1140, 760)),
  ]) {
    testWidgets('live observations and filters use the $posture grid',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = size;
      addTearDown(tester.view.reset);
      disableMotion(tester);
      await precacheReliefBackground(tester);
      final owner = trafficOwner('8');
      final profile = ProfileView(
        id: owner.profileId,
        sourceName: 'Daily.yaml',
        configHash: 'preview',
        engine: 'mihomo',
        nodes: [
          NodeView(
              displayName: 'Edge Japan', type: 'hysteria2', endpointHash: 'jp'),
          NodeView(
              displayName: 'Edge West', type: 'vless', endpointHash: 'west'),
          NodeView(
              displayName: 'Edge East', type: 'anytls', endpointHash: 'east'),
          NodeView(
              displayName: 'Edge EU', type: 'hysteria2', endpointHash: 'eu'),
        ],
        proxyGroups: [
          ProxyGroupView(name: 'Gateway', type: 'select'),
          ProxyGroupView(name: 'Backup', type: 'fallback'),
        ],
        rules: const [],
        warnings: const [],
      );
      final snapshot = trafficSnapshot(
        owner,
        const [
          (
            host: 'docs.example',
            exit: 'Edge Japan',
            sent: 497,
            received: 82193,
            concern: false,
            probe: false
          ),
          (
            host: 'cdn.example',
            exit: 'DIRECT',
            sent: 203,
            received: 75290,
            concern: false,
            probe: false
          ),
          (
            host: 'api.example',
            exit: 'Edge West',
            sent: 180,
            received: 0,
            concern: true,
            probe: false
          ),
        ],
        routeSource: RuntimeRouteSource.yaml,
        rerouted: {
          'cdn.example': RuntimeRouteDecisionView(
            originalAdapter: 'Gateway',
            originalLeaf: 'Edge Japan',
            reason: RuntimeRouteChangeReason.fallback,
            grantSha256: 'sha256:${'b' * 64}',
          ),
        },
        observedNodes: {'Edge Japan', 'Edge West'},
      );
      final sample = _probe(owner, [
        ('node', 'Edge Japan', 34, ''),
        ('node', 'Edge West', 118, ''),
        ('node', 'Edge East', 248, ''),
        ('node', 'Edge EU', -1, 'context deadline exceeded'),
        ('proxy_group', 'Gateway', -1, 'connection refused'),
      ]);
      final opened = <TargetIdentityView>[];
      await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          debugShowCheckedModeBanner: false,
          theme: NetPilotTheme.data(),
          home: Scaffold(
            body: RepaintBoundary(
              key: preview,
              child: ColoredBox(
                color: NetPilotTheme.canvas,
                child: ListView(
                  padding: const EdgeInsets.all(10),
                  children: [
                    HomeTrafficOverview(
                      owner: owner,
                      profile: profile,
                      minimumStateVersion: targetFixtureVersion,
                      liveWorkspace: true,
                      sessionNodeTraffic: const AlwaysStoppedAnimation({
                        'Edge Japan': (upload: 488, download: 183424),
                        'Edge West': (upload: 536, download: 2048),
                      }),
                      readLiveConnectionTelemetry: (_) async =>
                          AndroidLiveConnectionTelemetry(
                              producerEpoch: 'rm1:${'d' * 32}:1',
                              capturedMs: 1,
                              sessionTraffic: (upload: 1024, download: 185472)),
                      pathProbeResult: sample,
                      onProbePaths: () {},
                      read: (_) async => snapshot,
                      onOpen: opened.add,
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ));
      await tester.pumpAndSettle();

      final map = tester.getRect(find.byType(AccessPathCircuit));
      final nodes = tester.getTopLeft(find.text('出口与策略组'));
      final stream = tester.getTopLeft(find.text('连接明细'));
      final metrics = tester.getTopLeft(find.text('实时流量'));
      expect(nodes.dy, greaterThan(map.bottom));
      expect(stream.dy, greaterThan(map.bottom));
      if (posture == 'wide') {
        expect(metrics.dx, greaterThan(map.right));
        expect(metrics.dy, lessThan(map.bottom));
      } else {
        expect(metrics.dy, greaterThan(map.bottom));
      }
      if (posture == 'slab') {
        expect(stream.dy, greaterThan(nodes.dy));
      } else {
        expect(stream.dx, greaterThan(nodes.dx));
        expect(tester.getTopLeft(find.textContaining('近期连接')).dx,
            greaterThan(metrics.dx - 1));
      }
      expect(tester.takeException(), isNull);
      expect(find.text('1 条连接需关注 · 本次智能选线 1 条'), findsOneWidget);
      expect(find.text('当前活跃 3 条 · 本次智能选线 1 条'), findsOneWidget);
      expect(find.text('备用接管'), findsWidgets);
      expect(find.text('HY2'), findsWidgets);
      expect(find.text('策略组'), findsWidgets);
      expect(find.byKey(const Key('live-connections-probe')), findsOneWidget);
      final telemetry =
          find.byKey(const Key('live-connections-session-traffic'));
      if (posture == 'slab') {
        expect(telemetry, findsNothing);
      } else {
        expect(
            find.descendant(
                of: telemetry, matching: find.text('↑1.0 KB  ↓181.1 KB')),
            findsOneWidget);
      }
      for (final (label, ink) in [
        ('34 ms', NetPilotTheme.healthy),
        ('118 ms', NetPilotTheme.brand),
        ('248 ms', NetPilotTheme.caution),
        ('超时', NetPilotTheme.problem),
        ('失败', NetPilotTheme.problem),
      ]) {
        final pill = find.text(label);
        final text = tester.widget<Text>(pill);
        expect(text.style?.color, ink);
        expect(text.style?.fontFamily, 'monospace');
        final frame = tester.widget<DecoratedBox>(
            find.ancestor(of: pill, matching: find.byType(DecoratedBox)).first);
        final surface = (frame.decoration as BoxDecoration).color!;
        final a = surface.computeLuminance(), b = ink.computeLuminance();
        expect((a + .05) / (b + .05), greaterThanOrEqualTo(4.5));
      }
      await expectLater(find.byKey(preview),
          matchesGoldenFile('goldens/aerogrid_live_$posture.png'));

      await tester.ensureVisible(find.text('查看详情'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('查看详情'));
      await tester.pumpAndSettle();
      expect(find.text('备用接管'), findsNothing);
      final filter =
          find.byKey(const ValueKey('live-connections-filter-rerouted'));
      await tester.ensureVisible(filter);
      await tester.pumpAndSettle();
      await tester.tap(filter);
      await tester.pumpAndSettle();
      final rerouted = find.descendant(
        of: find.byWidgetPredicate(
            (widget) => widget is InkWell && widget.key is ValueKey<String>),
        matching: find.text('cdn.example:443'),
      );
      await tester.ensureVisible(rerouted);
      await tester.pumpAndSettle();
      await tester.tap(rerouted);
      await tester.pumpAndSettle();
      final records = find.byKey(const Key('network-line-target'));
      await tester.ensureVisible(records);
      await tester.pumpAndSettle();
      await tester.tap(records);
      await tester.pumpAndSettle();
      expect(opened.single.value, 'cdn.example');
      expect(tester.takeException(), isNull);
    });
  }

  for (final size in [const Size(393, 873), const Size(1070, 760)]) {
    testWidgets(
        'offscreen guide hands rule choice to the status strip on $size',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = size;
      addTearDown(tester.view.reset);
      disableMotion(tester);
      final owner = trafficOwner('7');
      final profile = _impactProfile(owner);
      final snapshot = _impactSnapshot(owner, includeReroutes: false);
      var guides = 0, opens = 0;
      void noop() {}
      await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Scaffold(
              body: AtlasViewport(
                  height: size.height,
                  child: RoutingGrantStatus(
                      active: const [],
                      child: SimpleHomePage(
                        profile: profile,
                        profiles: const [],
                        runtimeConfig: snapshot,
                        tunnelStatus: _impactTunnel(profile),
                        notificationPermission: null,
                        busy: false,
                        stopInProgress: false,
                        failureResolutionInProgress: false,
                        onImport: noop,
                        onSelectProfile: (_) {},
                        onOpenPolicy: noop,
                        onOpenProfiles: noop,
                        onOpenDiagnostics: noop,
                        onStart: noop,
                        onStop: noop,
                        onOpenSystemSettings: noop,
                        connectionInHeader: true,
                        networkWorkspaceActive: true,
                        introduceProfile: true,
                        introducedProfileRoutingAvailable: true,
                        onConfigureIntroducedProfileRouting: () => guides++,
                        onDismissProfileIntroduction: noop,
                        trafficOverview: HomeTrafficOverview(
                          owner: owner,
                          profile: profile,
                          liveWorkspace: true,
                          smartRoutingEnabled: true,
                          minimumStateVersion: targetFixtureVersion,
                          read: (_) async => snapshot,
                          onConfigureAdaptiveRouting: () => opens++,
                        ),
                      ))),
            )),
      ));
      await tester.pumpAndSettle();
      final guide = find.byKey(const Key('home-import-configure-routing'));
      final setup = find.byKey(const Key('live-connections-enable-adaptive'));
      final workspace = tester.state(find.byType(HomeTrafficOverview));
      final scroll =
          Scrollable.of(tester.element(find.byType(HomeTrafficOverview)))
              .position;
      expect(guide.hitTestable(), findsOneWidget);
      expect(setup, findsNothing);
      scroll.jumpTo(size.height * .70);
      await tester.pumpAndSettle();
      expect(guide.hitTestable(), findsNothing);
      expect(setup.hitTestable(), findsOneWidget);
      expect(find.text('选择规则').hitTestable(), findsOneWidget);
      expect((guides, opens), (0, 0));
      await tester.tap(setup);
      expect((guides, opens), (0, 1));
      scroll.jumpTo(0);
      await tester.pumpAndSettle();
      expect(guide.hitTestable(), findsOneWidget);
      expect(setup, findsNothing);
      expect(tester.state(find.byType(HomeTrafficOverview)), same(workspace));
      expect(tester.takeException(), isNull);
    });
  }

  for (final size in [
    const Size(360, 640),
    const Size(393, 873),
    const Size(844, 390),
    const Size(814, 898),
    const Size(1070, 760),
    const Size(2248, 2480),
    const Size(2364, 1672)
  ]) {
    for (final scale in [1.0, 1.3]) {
      for (final language in AppLanguage.values) {
        testWidgets(
            'import guide keeps settings, rule choice and topology reachable in ${language.name} at $size, ${scale}x',
            (tester) async {
          tester.view.devicePixelRatio = 1;
          tester.view.physicalSize = size;
          tester.platformDispatcher.textScaleFactorTestValue = scale;
          addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
          addTearDown(tester.view.reset);
          disableMotion(tester);
          final owner = trafficOwner('7');
          final profile = _impactProfile(owner);
          final snapshot = _impactSnapshot(owner, includeReroutes: false);
          var showGuide = true;
          var opens = 0, policies = 0, apps = 0, rules = 0;
          var connected = false;
          late VoidCallback connect;
          void noop() {}

          await tester.pumpWidget(AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: StatefulBuilder(builder: (context, setState) {
                connect = () => setState(() => connected = true);
                return HomeShell(
                    route: HomeRoute.home,
                    operation: const UiOperationState.idle(),
                    onRouteSelected: (_) {},
                    page: SimpleHomePage(
                      profile: profile,
                      profiles: const [],
                      runtimeConfig: snapshot,
                      tunnelStatus: connected
                          ? _impactTunnel(profile)
                          : TunnelStatusView.stopped(),
                      notificationPermission: null,
                      busy: false,
                      stopInProgress: false,
                      failureResolutionInProgress: false,
                      onImport: noop,
                      onSelectProfile: (_) {},
                      currentPolicyLabel:
                          language == AppLanguage.zh ? '智能均衡' : 'Smart balance',
                      onOpenPolicy: () => policies++,
                      onOpenIntroducedProfileAppScope: () => apps++,
                      onOpenProfiles: noop,
                      onOpenDiagnostics: noop,
                      onStart: noop,
                      onStop: noop,
                      onOpenSystemSettings: noop,
                      connectionInHeader: true,
                      networkWorkspaceActive: true,
                      introduceProfile: showGuide,
                      introducedProfileRoutingAvailable: true,
                      onConfigureIntroducedProfileRouting: () => rules++,
                      onDismissProfileIntroduction: () =>
                          setState(() => showGuide = false),
                      trafficOverview: HomeTrafficOverview(
                        owner: owner,
                        profile: profile,
                        liveWorkspace: true,
                        minimumStateVersion: targetFixtureVersion,
                        read: (_) async => snapshot,
                        onConfigureAdaptiveRouting: () => opens++,
                      ),
                    ));
              }),
            ),
          ));
          await tester.pumpAndSettle();
          for (final (id, minHeight) in [
            ('home-import-setup-policy', 49.0),
            ('home-import-setup-app-scope', 48.0)
          ]) {
            final entry = find.byKey(Key(id));
            expect(
                tester.getSize(entry).height, greaterThanOrEqualTo(minHeight));
            expect(entry.hitTestable(), findsOneWidget);
            await tester.ensureVisible(entry);
            await tester.tap(entry);
          }
          expect((policies, apps, rules), (1, 1, 0));
          expect(find.byKey(const Key('home-import-configure-routing')),
              findsNothing);
          connect();
          await tester.pumpAndSettle();
          final guide =
              find.byKey(const Key('home-first-connection-next-step'));
          final adaptive =
              find.byKey(const Key('live-connections-enable-adaptive'));
          final workspace = tester.state(find.byType(HomeTrafficOverview));
          expect(guide.hitTestable(), findsOneWidget);
          expect(
              find
                  .text(language == AppLanguage.zh ? '选择规则' : 'Choose rules')
                  .hitTestable(),
              findsOneWidget);
          expect(adaptive, findsNothing);
          expect(
              find
                  .text(language == AppLanguage.zh ? '展开线路图' : 'Expand map')
                  .hitTestable(),
              findsOneWidget);
          for (final id in [
            'home-import-step2-policy',
            'home-import-step2-app-scope',
            'home-import-configure-routing'
          ]) {
            final entry = find.byKey(Key(id));
            expect(entry.hitTestable(), findsOneWidget);
            await tester.tap(entry);
          }
          expect((policies, apps, rules), (2, 2, 1));
          expect(find.byKey(_impactAction), findsNothing);

          await tester.tap(find.text(AppStrings(language).keepYamlForNow));
          await tester.pumpAndSettle();
          expect(guide, findsNothing);
          expect(
              tester.state(find.byType(HomeTrafficOverview)), same(workspace));
          expect(adaptive.hitTestable(), findsOneWidget);
          await tester.tap(adaptive);
          expect(opens, 1);
          expect(find.byKey(_impactAction), findsNothing);
          expect(tester.takeException(), isNull);
        });
      }
    }
  }

  for (final size in [
    const Size(360, 640),
    const Size(393, 873),
    const Size(844, 390),
    const Size(1070, 760),
    const Size(1280, 800),
  ]) {
    for (final scale in [1.0, 1.3, 2.0]) {
      for (final language in AppLanguage.values) {
        testWidgets(
            'autopilot impact shows runtime evidence in ${language.name} at $size ${scale}x',
            (tester) async {
          tester.view.devicePixelRatio = 1;
          tester.view.physicalSize = size;
          addTearDown(tester.view.reset);
          disableMotion(tester);
          final captureImpact = size == const Size(1070, 760) &&
              scale == 1 &&
              language == AppLanguage.zh;
          if (captureImpact) await precacheReliefBackground(tester);
          final owner = trafficOwner('8');
          final profile = _impactProfile(owner);
          final snapshot = _impactSnapshot(owner);
          // One confirmed switch predates the retained preview. The four wins
          // include that switch, and the separately labelled trial is history.
          var currentSnapshot = trafficSnapshot(owner, [
            (
              host: 'earlier.test',
              exit: 'DIRECT',
              sent: 100,
              received: 300,
              concern: false,
              probe: false
            )
          ], rerouted: {
            'earlier.test': RuntimeRouteDecisionView(
                originalAdapter: 'Original',
                grantSha256: 'sha256:${'a' * 64}',
                reason: RuntimeRouteChangeReason.unknown)
          });
          final opened = <TargetIdentityView>[];
          final opensTarget = scale < 2;
          String text(String zh, String en) =>
              language == AppLanguage.zh ? zh : en;
          Widget app({bool confirmed = true}) => AppStringsScope(
                language: language,
                onLanguageChanged: (_) {},
                child: MaterialApp(
                  debugShowCheckedModeBanner: false,
                  theme: NetPilotTheme.data(),
                  builder: (context, child) => MediaQuery(
                    data: MediaQuery.of(context).copyWith(
                      textScaler: TextScaler.linear(scale),
                    ),
                    child: RepaintBoundary(key: preview, child: child!),
                  ),
                  home: Scaffold(
                    body: ConnectionControlsScope(
                      controlsBuilder: (context,
                              {required compact,
                              required localOperationInProgress}) =>
                          ConnectionControlBar(
                        compact: compact,
                        profile: profile,
                        tunnelStatus: _impactTunnel(profile),
                        busy: localOperationInProgress,
                        stopInProgress: false,
                        failureResolutionInProgress: false,
                        onStartTunnel: () {},
                        onRunSecondaryTunnelAction: () {},
                      ),
                      child: ListView(
                        padding: const EdgeInsets.all(10),
                        children: [
                          HomeTrafficOverview(
                            owner: owner,
                            profile: profile,
                            minimumStateVersion: targetFixtureVersion,
                            snapshotAuthorityConfirmed: confirmed,
                            liveWorkspace: true,
                            read: (_) async => currentSnapshot,
                            onOpen: opensTarget ? opened.add : null,
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              );
          await tester.pumpWidget(app());
          await tester.pumpAndSettle();
          currentSnapshot = snapshot;
          await tester.pump(const Duration(seconds: 8));
          await tester.pumpAndSettle();
          final action = find.byKey(_impactAction);
          expect(
              find.text(text('备用接管 2 次', 'Backup routes: 2')), findsOneWidget);
          expect(
              find.text(
                  text('根据传输记录选线 1 次', 'Selected using transfer history: 1')),
              findsOneWidget);
          expect(find.text(text('获准试用 1 条', 'Approved trials: 1')),
              findsOneWidget);
          expect(find.text(text('查看选线', 'View routes')), findsOneWidget);
          await tester.ensureVisible(action);
          await tester.pumpAndSettle();
          await tester.tap(action);
          await tester.pumpAndSettle();

          final sheet = find.byType(BottomSheet);
          Finder inSheet(Finder matching) =>
              find.descendant(of: sheet, matching: matching);
          Finder connection(String target) => find
              .ancestor(
                of: inSheet(find.text(target)),
                matching: find.byType(ExperienceSection),
              )
              .first;
          final close = inSheet(find.bySemanticsIdentifier(
              homeNetworkInspectionCloseSemanticsIdentifier));
          final stop =
              inSheet(find.bySemanticsIdentifier('netpilot.stop_tunnel'));
          final scroll = find.descendant(
              of: inSheet(find.byType(ListView)),
              matching: find.byType(Scrollable));
          expect(
              find.text(text('NetPilot 选线记录', 'NetPilot routes')).hitTestable(),
              findsOneWidget);
          expect(close.hitTestable(), findsOneWidget);
          expect(stop.hitTestable(), findsOneWidget);
          expect(tester.takeException(), isNull);

          if (captureImpact) {
            await expectLater(
                find.byKey(preview),
                matchesGoldenFile(
                    'goldens/aerogrid_autopilot_impact_sheet.png'));
            final targets = [
              'download.example:443',
              'fallback.example:443',
              'trial.example:443',
              'backup.example:443',
            ];
            final offsets = [
              for (final target in targets)
                tester.getTopLeft(inSheet(find.text(target))).dy,
            ];
            for (var i = 1; i < offsets.length; i++) {
              expect(offsets[i], greaterThan(offsets[i - 1]));
            }
            final fallback = connection('fallback.example:443');
            expect(find.descendant(of: fallback, matching: find.text('备用接管')),
                findsOneWidget);
            expect(find.descendant(of: fallback, matching: find.text('平均下载')),
                findsNothing);
            expect(
                find.descendant(
                    of: connection('trial.example:443'),
                    matching: find.text('获准试用')),
                findsOneWidget);
          }

          for (final (label, value) in [
            (text('智能选线', 'Smart routes'), '4'),
            (text('备用接管', 'Backup routes'), '2'),
            (text('根据传输记录选线', 'Selected using transfer history'), '1'),
          ]) {
            final title = inSheet(find.text(label)).first;
            await tester.scrollUntilVisible(title, 90, scrollable: scroll);
            final tile = find
                .ancestor(of: title, matching: find.byType(ExperienceSection))
                .first;
            final number =
                find.descendant(of: tile, matching: find.text(value));
            expect(number, findsOneWidget);
            expect(tester.widget<Text>(number).style!.fontFamily, 'monospace');
          }

          final download = inSheet(find.text('download.example:443'));
          await tester.scrollUntilVisible(download, 100, scrollable: scroll);
          await tester.pumpAndSettle();
          final card = connection('download.example:443');
          Finder fact(String value) =>
              find.descendant(of: card, matching: find.text(value));
          for (final value in [
            text('根据传输记录选线', 'Selected using transfer history'),
            text('原配置出口', 'Original route'),
            'Gateway → Edge West',
            text('实际出口', 'Actual exit'),
            'Gateway → Edge Japan',
            text('平均下载', 'Average download'),
            '4.0 Mbps',
            text('峰值下载', 'Peak download'),
            '6.0 Mbps',
          ]) {
            expect(fact(value), findsOneWidget);
          }
          expect(inSheet(find.text('configured.example:443')), findsNothing);
          expect(inSheet(find.text('unconfirmed.example:443')), findsNothing);
          expect(close.hitTestable(), findsOneWidget);
          expect(stop.hitTestable(), findsOneWidget);
          expect(download.hitTestable(), findsOneWidget);
          await tester.tap(download);
          await tester.pumpAndSettle();
          expect(find.text(text('NetPilot 选线记录', 'NetPilot routes')),
              findsNothing);
          if (opensTarget) {
            expect(opened.single.value, 'download.example');
            expect(sheet, findsNothing);
          } else {
            expect(
                find.text(text('线路详情', 'Connection details')), findsOneWidget);
            expect(inSheet(find.text('download.example:443')), findsOneWidget);
            expect(stop.hitTestable(), findsOneWidget);
            await tester.tap(close);
            await tester.pumpAndSettle();
          }
          if (language == AppLanguage.zh && scale == 1) {
            await tester.pumpWidget(app(confirmed: false));
            await tester.pumpAndSettle();
            expect(action, findsNothing);
          }
          expect(tester.takeException(), isNull);
        });
      }

      testWidgets(
          'current probe and routing action stay usable at $size $scale',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = size;
        addTearDown(tester.view.reset);
        disableMotion(tester);
        final owner = trafficOwner('7');
        final profile = ProfileView(
          id: owner.profileId,
          sourceName: 'Daily.yaml',
          configHash: 'preview',
          engine: 'mihomo',
          nodes: [
            NodeView(displayName: 'Edge', type: 'vless', endpointHash: 'edge')
          ],
          proxyGroups: const [],
          rules: const [],
          warnings: const [],
        );
        var snapshot = trafficSnapshot(
            owner,
            const [
              (
                host: 'example.test',
                exit: 'Edge',
                sent: 64,
                received: 1024,
                concern: false,
                probe: false
              ),
            ],
            routeSource: RuntimeRouteSource.yaml,
            observedNodes: {'Edge'});
        final sample = _probe(owner, [('node', 'Edge', 100, '')]);
        var probes = 0, opens = 0;
        Widget app(PathProbeResultView? result,
                {bool probing = false, bool confirmed = true}) =>
            AppStringsScope(
              language: AppLanguage.zh,
              onLanguageChanged: (_) {},
              child: MaterialApp(
                theme: NetPilotTheme.data(),
                builder: (context, child) => MediaQuery(
                  data: MediaQuery.of(context)
                      .copyWith(textScaler: TextScaler.linear(scale)),
                  child: child!,
                ),
                home: Scaffold(
                    body: ListView(
                  padding: const EdgeInsets.all(10),
                  children: [
                    HomeTrafficOverview(
                      profile: profile,
                      owner: owner,
                      minimumStateVersion: targetFixtureVersion,
                      snapshotAuthorityConfirmed: confirmed,
                      liveWorkspace: true,
                      read: (_) async => snapshot,
                      pathProbeResult: result,
                      onProbePaths: () => probes++,
                      probeInProgress: probing,
                      onConfigureAdaptiveRouting: () => opens++,
                    )
                  ],
                )),
              ),
            );
        await tester.pumpWidget(app(sample));
        await tester.pumpAndSettle();
        final enable =
            find.byKey(const Key('live-connections-enable-adaptive'));
        final probe = find.byKey(const Key('live-connections-probe'));
        final traffic =
            find.byKey(const Key('live-connections-session-traffic'));
        expect(find.text('100 ms'), findsOneWidget);
        if (scale == 1.0 && size.width >= 844) {
          expect(
              find.descendant(
                  of: traffic, matching: find.text('↑64 B  ↓1.0 KB')),
              findsOneWidget);
        } else {
          expect(traffic, findsNothing);
        }
        await tester.ensureVisible(enable);
        await tester.pumpAndSettle();
        await tester.tap(enable);
        expect(opens, 1);
        await tester.ensureVisible(probe);
        await tester.pumpAndSettle();
        await tester.tap(probe);
        expect(probes, 1);
        await tester.pumpWidget(app(sample, probing: true));
        await tester.pumpAndSettle();
        expect(tester.widget<TextButton>(probe).onPressed, isNull);
        expect(find.text('测速中'), findsOneWidget);

        await tester.pumpWidget(
            app(_probe(trafficOwner('6'), [('node', 'Edge', 99, '')])));
        await tester.pumpAndSettle();
        expect(find.text('99 ms'), findsNothing);
        expect(find.text('100 ms'), findsNothing);
        await tester.pumpWidget(app(sample, confirmed: false));
        await tester.pumpAndSettle();
        expect(probe, findsNothing);
        expect(traffic, findsNothing);
        expect(find.text('100 ms'), findsNothing);
        if (size == const Size(393, 873) && scale == 1.0) {
          snapshot = trafficSnapshot(owner, const []);
          await tester.pumpWidget(app(sample));
          await tester.pumpAndSettle();
          expect(probe, findsOneWidget);
          expect(find.text('100 ms'), findsOneWidget);
          expect(find.byType(AccessPathCircuit), findsNothing);
          final openMap = find.byTooltip('打开完整线路图');
          await tester.ensureVisible(openMap);
          await tester.pumpAndSettle();
          await tester.tap(openMap);
          await tester.pumpAndSettle();
          final sheet = find.byKey(const Key('atlas-fullscreen'));
          expect(
              find.descendant(
                of: sheet,
                matching: find.text('等待本次连接的访问记录'),
              ),
              findsOneWidget);
        }
        expect(tester.takeException(), isNull);
      });

      testWidgets(
          'healthy full map keeps telemetry and controls at $size $scale',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = size;
        addTearDown(tester.view.reset);
        disableMotion(tester);
        final captureMap = size.width == 1070 && scale == 1;
        if (captureMap) await precacheReliefBackground(tester);
        final owner = trafficOwner('e');
        final profile = ProfileView(
          id: owner.profileId,
          sourceName: 'Daily.yaml',
          configHash: 'preview',
          engine: 'mihomo',
          nodes: [
            NodeView(
                displayName: 'Edge Japan',
                type: 'hysteria2',
                endpointHash: 'jp')
          ],
          proxyGroups: const [],
          rules: const [],
          warnings: const [],
        );
        final snapshot = trafficSnapshot(
          owner,
          [
            for (var i = 0; i < 7; i++)
              (
                host: 'direct$i.example',
                exit: 'DIRECT',
                sent: 200,
                received: 3200,
                concern: false,
                probe: false
              ),
            (
              host: 'direct0.example',
              exit: 'DIRECT',
              sent: 240,
              received: 4200,
              concern: false,
              probe: false
            ),
            (
              host: 'updates.example',
              exit: 'Edge Japan',
              sent: 497,
              received: 82193,
              concern: false,
              probe: false
            ),
          ],
          routeSource: RuntimeRouteSource.yaml,
          observedNodes: {'Edge Japan'},
        );
        await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            theme: NetPilotTheme.data(),
            builder: (context, child) => MediaQuery(
              data: MediaQuery.of(context)
                  .copyWith(textScaler: TextScaler.linear(scale)),
              child: RepaintBoundary(key: preview, child: child!),
            ),
            home: Scaffold(
              body: ConnectionControlsScope(
                controlsBuilder: (context,
                        {required compact,
                        required localOperationInProgress}) =>
                    ConnectionControlBar(
                  compact: compact,
                  profile: profile,
                  tunnelStatus: tunnelStatusFixture(
                    state: TunnelLifecycleStateView.running,
                    ingressActive: true,
                    controlEndpointActive: true,
                  ),
                  busy: false,
                  stopInProgress: false,
                  failureResolutionInProgress: false,
                  onStartTunnel: () {},
                  onRunSecondaryTunnelAction: () {},
                ),
                child: ListView(
                  padding: const EdgeInsets.all(10),
                  children: [
                    HomeTrafficOverview(
                      owner: owner,
                      profile: profile,
                      minimumStateVersion: targetFixtureVersion,
                      liveWorkspace: true,
                      read: (_) async => snapshot,
                    ),
                  ],
                ),
              ),
            ),
          ),
        ));
        await tester.pumpAndSettle();
        expect(find.text('按原配置连接 · 暂无回退记录'), findsOneWidget);
        await tester.ensureVisible(find.text('展开线路图'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('展开线路图'));
        await tester.pumpAndSettle();

        final full = find.byKey(const Key('atlas-fullscreen'));
        final close = find.bySemanticsIdentifier(
            homeNetworkInspectionCloseSemanticsIdentifier);
        expect(full, findsOneWidget);
        expect(find.byType(BottomSheet), findsNothing);
        expect(find.byKey(const Key('access-map-overview')), findsNothing);
        expect(find.text('点开线路组或双指放大'), findsNothing);
        expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
            findsOneWidget);
        expect(close.hitTestable(), findsOneWidget);
        final nodes = find.byTooltip('查看节点列表');
        final list = find.byTooltip('查看连接列表');
        expect(nodes.hitTestable(), findsOneWidget);
        expect(list.hitTestable(), findsOneWidget);
        expect(find.byKey(const ValueKey('live-connections-filter-all')),
            findsOneWidget);
        if (scale <= 1.3) {
          final paths = tester
              .widget<AccessPathCircuit>(find.byType(AccessPathCircuit))
              .paths;
          expect(paths.map((path) => path.relay).toSet(),
              containsAll(['直连', 'Edge Japan']));
          expect(paths, isNotEmpty);
          expect(
              paths.every((p) => p.destination.contains('.example')), isTrue);
        }
        if (captureMap) {
          await expectLater(find.byKey(preview),
              matchesGoldenFile('goldens/aerogrid_live_full_map.png'));
        }
        // Both inventory actions remain available without another map sheet.
        if (scale == 1) {
          for (final tool in [nodes, list]) {
            await tester.tap(tool);
            await tester.pumpAndSettle();
            expect(find.byType(BottomSheet), findsOneWidget);
            await tester.binding.handlePopRoute();
            await tester.pumpAndSettle();
            expect(full, findsOneWidget);
            expect(find.byType(BottomSheet), findsNothing);
          }
          final first = find.byKey(const ValueKey(('circuit-target', 0)));
          await tester.ensureVisible(first);
          await tester.tap(first);
          await tester.pumpAndSettle();
          expect(find.byKey(const Key('route-inspect')), findsOneWidget);
        }
        await tester.tap(close.hitTestable());
        await tester.pumpAndSettle();
        expect(full, findsNothing);
        if (scale == 1) {
          expect(find.byKey(const Key('route-inspect')), findsOneWidget);
        }
        expect(tester.takeException(), isNull);
      });
    }
  }
}

ProfileView _impactProfile(RuntimeEvidenceOwner owner) => ProfileView(
      id: owner.profileId,
      sourceName: 'Daily.yaml',
      configHash: 'preview',
      engine: 'mihomo',
      nodes: [
        NodeView(
            displayName: 'Edge Japan', type: 'hysteria2', endpointHash: 'jp'),
        NodeView(displayName: 'Edge West', type: 'vless', endpointHash: 'west'),
        NodeView(
            displayName: 'Edge East', type: 'anytls', endpointHash: 'east'),
      ],
      proxyGroups: [ProxyGroupView(name: 'Gateway', type: 'select')],
      rules: const [],
      warnings: const [],
    );

TunnelStatusView _impactTunnel(ProfileView profile) => tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      profileId: profile.id,
      ingressActive: true,
      controlEndpointActive: true,
    );

RuntimeConfigView _impactSnapshot(RuntimeEvidenceOwner owner,
    {bool includeReroutes = true}) {
  final producer = 'rm1:${'d' * 32}';
  final provenance = RuntimeEvidenceProvenanceView(
    profileId: owner.profileId,
    tunnelSession: owner.session,
    tunnelArtifact: owner.artifact,
    producerOpaqueId: producer,
    producerGeneration: 1,
    producerKind: 'connection_monitor',
  );
  RuntimeObservationView observed(
    String host,
    String exit,
    int at,
    RuntimeRouteChangeReason reason, {
    RuntimeRouteSource source = RuntimeRouteSource.netpilot,
    bool measured = false,
    bool originallyDirect = false,
  }) =>
      RuntimeObservationView(
        id: host,
        profileId: owner.profileId,
        state: 'active',
        network: 'tcp',
        host: host,
        destination: '$host:443',
        rule: 'MATCH',
        outbound: 'Gateway',
        outboundType: 'proxy',
        chain: [exit, 'Gateway'],
        uploadBytes: 400,
        downloadBytes: measured ? 1000000 : 8400,
        createdAt: 995,
        observedAt: at,
        closedAt: 0,
        suspect: false,
        reason: '',
        provenance: provenance,
        routeSource: source,
        routeDecision: RuntimeRouteDecisionView(
          originalAdapter: originallyDirect ? 'DIRECT' : 'Gateway',
          originalLeaf: originallyDirect
              ? ''
              : exit == 'Edge Japan'
                  ? 'Edge West'
                  : 'Edge Japan',
          reason: reason,
        ),
        transfer: measured
            ? RuntimeTransferObservationView(
                nativeOwnerEpoch: '$producer:1',
                attemptId: '${'c' * 32}:1',
                windows: const [
                  RuntimeTransferWindowView(
                    sequence: 1,
                    startedUnixNs: 1000000000000,
                    observedUnixNs: 1001000000000,
                    elapsedNs: 1000000000,
                    uploadStartBytes: 0,
                    uploadEndBytes: 100,
                    downloadStartBytes: 0,
                    downloadEndBytes: 250000,
                    terminal: false,
                  ),
                  RuntimeTransferWindowView(
                    sequence: 2,
                    startedUnixNs: 1001000000000,
                    observedUnixNs: 1002000000000,
                    elapsedNs: 1000000000,
                    uploadStartBytes: 100,
                    uploadEndBytes: 400,
                    downloadStartBytes: 250000,
                    downloadEndBytes: 1000000,
                    terminal: false,
                  ),
                ],
              )
            : null,
      );
  return trafficSnapshot(
    owner,
    const [],
    retained: [
      observed('configured.example', 'Edge West', 1004,
          RuntimeRouteChangeReason.transferComparison,
          source: RuntimeRouteSource.yaml),
      if (includeReroutes) ...[
        observed('fallback.example', 'Edge West', 1002,
            RuntimeRouteChangeReason.fallback),
        observed(
            'trial.example', 'Edge East', 1001, RuntimeRouteChangeReason.trial),
        observed('download.example', 'Edge Japan', 1003,
            RuntimeRouteChangeReason.transferComparison,
            measured: true),
        observed('backup.example', 'Edge East', 1000,
            RuntimeRouteChangeReason.fallback,
            originallyDirect: true),
        observed('unconfirmed.example', 'Edge West', 1005,
            RuntimeRouteChangeReason.fallback,
            source: RuntimeRouteSource.unknown),
      ],
    ],
  );
}

Future<void> _showSelectorWorkspace(
  WidgetTester tester, {
  required Size size,
  required double scale,
  required ProfileView profile,
  required Widget child,
  bool connected = true,
}) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = size;
  addTearDown(tester.view.reset);
  disableMotion(tester);
  await tester.pumpWidget(AppStringsScope(
    language: AppLanguage.zh,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      theme: NetPilotTheme.data(),
      builder: (context, child) => MediaQuery(
        data: MediaQuery.of(context)
            .copyWith(textScaler: TextScaler.linear(scale)),
        child: child!,
      ),
      home: Scaffold(
        body: ConnectionControlsScope(
          controlsBuilder: (context,
                  {required compact, required localOperationInProgress}) =>
              ConnectionControlBar(
            compact: compact,
            profile: profile,
            tunnelStatus: connected
                ? tunnelStatusFixture(
                    state: TunnelLifecycleStateView.running,
                    profileId: profile.id,
                    hostRuntimeActive: true,
                    ingressActive: true,
                    controlEndpointActive: true,
                    nativeOwnerConfirmed: true,
                  )
                : TunnelStatusView.stopped(),
            busy: false,
            stopInProgress: false,
            failureResolutionInProgress: false,
            onStartTunnel: () {},
            onRunSecondaryTunnelAction: () {},
          ),
          child: ListView(padding: const EdgeInsets.all(10), children: [child]),
        ),
      ),
    ),
  ));
  await tester.pumpAndSettle();
}

PathProbeResultView _probe(
        RuntimeEvidenceOwner owner, List<(String, String, int, String)> rows) =>
    PathProbeResultView(
      profileId: owner.profileId,
      url: 'https://example.test/probe',
      expected: 'auto',
      pathSource: 'available_paths',
      recordSamples: true,
      samplesRecorded: true,
      sampleCount: rows.length,
      sampleError: '',
      cacheUpdated: false,
      reloadRequested: false,
      pathCountTotal: rows.length,
      maxPaths: rows.length,
      pathsTruncated: false,
      provenance: RuntimeEvidenceProvenanceView(
        profileId: owner.profileId,
        tunnelSession: owner.session,
        tunnelArtifact: owner.artifact,
        producerOpaqueId: 'mp1:${'b' * 32}',
        producerGeneration: 1,
        producerKind: 'manual_probe',
      ),
      results: [
        for (final (type, name, delay, error) in rows)
          PathProbeItemView(
            path: PathRefView(type: type, name: name),
            tag: name,
            ok: error.isEmpty,
            delayMs: delay,
            statusCode: error.isEmpty ? 204 : 0,
            expected: 'auto',
            error: error,
          ),
      ],
    );
