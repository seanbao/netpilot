import 'dart:ui' show SemanticsAction, Tristate;

import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/config/config_node_field.dart';
import 'package:netpilot/config/config_widgets.dart';
import 'package:netpilot/profile/profile_editor_state.dart';
import 'package:netpilot/profile/profile_hydration_state.dart';
import 'package:netpilot/profile/profile_import_state.dart';
import 'package:netpilot/widgets/presentation.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  for (final language in AppLanguage.values) {
    testWidgets(
        'adding a profile has one visible lock reason and preview still works ${language.name}',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final controller = TextEditingController();
      addTearDown(controller.dispose);
      var previews = 0;
      final zh = language == AppLanguage.zh;
      for (final size in [const Size(426, 624), const Size(854, 604)]) {
        tester.view.physicalSize = size;
        await tester.pumpWidget(_wrap(
            ConfigPage(
              profile: _profile(),
              profiles: [_summary('profile-a', 'home.yaml', active: true)],
              profileManagerTunnelStatus:
                  tunnelStatusFixture(state: TunnelLifecycleStateView.running),
              editorSnapshot: _editor(ProfileEditorStatus.saved),
              controller: controller,
              busy: false,
              profileMutationBlocked: true,
              compiledHash: null,
              compiledConfig: null,
              compiledWarnings: const [],
              compiledRuntimeRules: const [],
              onPickFile: () => fail('profile changes blocked'),
              onSave: () {},
              onDiscard: () {},
              onPreview: () => previews++,
              onOpenRouting: () {},
              onOpenRules: () {},
              onSelectProfile: (_) {},
              onRenameProfile: (_) {},
              onDeleteProfile: (_) {},
            ),
            language: language));
        await tester.pumpAndSettle();
        final source =
            find.bySemanticsIdentifier(configSourcesSemanticsIdentifier);
        expect(source, findsOneWidget);
        final button =
            find.widgetWithText(FilledButton, zh ? '添加配置' : 'Add profile');
        expect(tester.widget<FilledButton>(button).onPressed, isNull);
        expect(
            find.descendant(
                of: source, matching: find.byIcon(Icons.lock_outline_rounded)),
            findsOneWidget);
        final reason = find
            .textContaining(zh ? '断开 VPN 后可添加' : 'Disconnect the VPN to add');
        expect(reason, findsOneWidget);
        final preview = find.bySemanticsIdentifier(
            configPreviewProfileArtifactSemanticsIdentifier);
        expect(tester.getRect(reason).bottom,
            lessThan(tester.getRect(preview).top));
        expect(preview.hitTestable(), findsOneWidget);
        await tester.tap(preview);
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
      }
      expect(previews, 2);
    });
  }
  testWidgets('profile inventory and shortcuts adapt to the available pane',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);
    var opens = 0;
    for (final width in [393.0, 780.0, 1100.0]) {
      await tester.pumpWidget(_wrap(Align(
        alignment: Alignment.topCenter,
        child: SizedBox(
            width: width,
            child: ConfigPage(
              profile: _profile(),
              profiles: [_summary('profile-a', 'home.yaml', active: true)],
              profileManagerTunnelStatus: TunnelStatusView.stopped(),
              editorSnapshot: _editor(ProfileEditorStatus.saved),
              controller: controller,
              busy: false,
              profileMutationBlocked: false,
              compiledHash: null,
              compiledConfig: null,
              compiledWarnings: const [],
              compiledRuntimeRules: const [],
              onPickFile: () {},
              onSave: () {},
              onDiscard: () {},
              onPreview: null,
              onOpenRouting: () => opens++,
              onOpenRules: () {},
              onOpenAppScope: () {},
              onOpenLocalDrafts: () {},
              onSelectProfile: (_) {},
              onRenameProfile: (_) {},
              onDeleteProfile: (_) {},
            )),
      )));
      await tester.pumpAndSettle();
      final inventory =
          tester.getRect(find.byKey(const Key('config-selected-inventory')));
      final shortcuts =
          tester.getRect(find.byKey(const Key('config-quick-actions')));
      if (width == 393) {
        expect(inventory.bottom, lessThan(shortcuts.top));
      } else {
        expect(inventory.right, lessThan(shortcuts.left));
      }
      await tester
          .tap(find.bySemanticsIdentifier(configRoutingSemanticsIdentifier));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      final nodes = find.byKey(const Key('config-open-nodes'));
      expect(nodes.hitTestable(), findsOneWidget);
      await tester.tap(nodes);
      await tester.pumpAndSettle();
      final browser = find.byType(BottomSheet);
      final search = find.byKey(const Key('configured-nodes-search'));
      final group = find.descendant(of: browser, matching: find.text('Proxy'));
      final node = find.descendant(of: browser, matching: find.text('node-a'));
      expect(group, findsOneWidget);
      expect(node, findsOneWidget);
      await tester.enterText(search, 'node-');
      await tester.pumpAndSettle();
      await tester.tap(node);
      await tester.pumpAndSettle();
      expect(find.bySemanticsIdentifier('netpilot.config.node_details.close'),
          findsOneWidget);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(tester.widget<TextField>(search).controller!.text, 'node-');
      expect(node.hitTestable(), findsOneWidget);
      await tester.enterText(search, 'select');
      await tester.pumpAndSettle();
      expect(node, findsNothing);
      await tester.tap(group);
      await tester.pumpAndSettle();
      expect(find.descendant(of: browser, matching: find.text('node-a')),
          findsOneWidget);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
    }
    expect(opens, 3);
  });

  testWidgets(
      'active HTTPS subscription can be checked once the editor is idle and saved',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);
    final reviews = <ProfileSubscriptionReview>[];
    final refresh = find.byKey(const Key('config-subscription-refresh'));
    final https = _SubscriptionMaintenance('https://example.test/feed');
    Future<void> show(_SubscriptionMaintenance client,
        {bool busy = false,
        ProfileEditorStatus status = ProfileEditorStatus.saved}) async {
      await tester.pumpWidget(_wrap(ConfigPage(
          profile: _profile(),
          profiles: [_summary('profile-a', 'home.yaml', active: true)],
          profileManagerTunnelStatus: TunnelStatusView.stopped(),
          editorSnapshot: _editor(status),
          controller: controller,
          busy: busy,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () {},
          onSave: () {},
          onDiscard: () {},
          onPreview: () {},
          onMaintainProfile: () {},
          onSelectProfile: (_) {},
          onRenameProfile: (_) {},
          onDeleteProfile: (_) {},
          profileMaintenanceClient: client,
          onReviewSubscriptionUpdate: reviews.add)));
      await tester.pumpAndSettle();
    }

    await show(_SubscriptionMaintenance(null));
    expect(refresh, findsNothing);
    await show(_SubscriptionMaintenance('http://example.test/feed'));
    expect(refresh, findsNothing);
    await show(https, busy: true);
    expect(tester.widget<ActionChip>(refresh).onPressed, isNull);
    await show(https, status: ProfileEditorStatus.modified);
    expect(tester.widget<ActionChip>(refresh).onPressed, isNull);
    expect(reviews, isEmpty);
    await show(https);
    expect(
        find.descendant(of: refresh, matching: find.byIcon(Icons.sync_rounded)),
        findsOneWidget);
    await tester.ensureVisible(refresh);
    await tester.tap(refresh);
    expect(reviews, [
      (
        source: (
          profileId: 'profile-a',
          urlSha256: 'url-hash',
          sourceId: 'source-id'
        ),
        requireAvailableUpdate: false
      )
    ]);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'rule distribution uses every rule for widths, legend and speech in ${language.name}',
        (tester) async {
      _useLargeViewport(tester);
      final controller = TextEditingController();
      addTearDown(controller.dispose);
      final zh = language == AppLanguage.zh;
      Future<void> show(List<String> kinds) async {
        await tester.pumpWidget(_wrap(
            ConfigPage(
              profile: _profile(rules: [
                for (final kind in kinds) RouteRuleView.fromJson({'kind': kind})
              ]),
              profiles: [_summary('profile-a', 'home.yaml', active: true)],
              profileManagerTunnelStatus: TunnelStatusView.stopped(),
              editorSnapshot: _editor(ProfileEditorStatus.saved),
              controller: controller,
              busy: false,
              profileMutationBlocked: false,
              compiledHash: null,
              compiledConfig: null,
              compiledWarnings: const [],
              compiledRuntimeRules: const [],
              onPickFile: () {},
              onSave: () {},
              onDiscard: () {},
              onPreview: () {},
              onSelectProfile: (_) {},
              onRenameProfile: (_) {},
              onDeleteProfile: (_) {},
            ),
            language: language));
        await tester.pumpAndSettle();
      }

      await show([
        ...List.filled(6, 'DOMAIN'),
        ...List.filled(5, 'DOMAIN-SUFFIX'),
        ...List.filled(4, 'DOMAIN-KEYWORD'),
        'IP-CIDR',
        'IP-CIDR',
        'IP-CIDR6',
        'GEOIP',
        'GEOSITE',
        'MATCH',
        'FINAL',
      ]);
      final counts = [6, 5, 4, 3, 4];
      final labels = zh
          ? ['精确域名', '域名后缀', '域名关键词', 'IP 网段', '其他']
          : [
              'Exact domain',
              'Domain suffix',
              'Domain keyword',
              'IP range',
              'Other'
            ];
      final summary = [
        zh ? '共 22 条规则' : '22 rules in total',
        for (var i = 0; i < counts.length; i++)
          zh ? '${labels[i]} ${counts[i]} 条' : '${labels[i]} ${counts[i]}',
      ].join(zh ? '，' : ', ');
      final chart = find.bySemanticsLabel(summary);
      expect(chart, findsOneWidget);
      final bar = find.descendant(of: chart, matching: find.byType(ClipRRect));
      final blocks =
          find.descendant(of: bar, matching: find.byType(ColoredBox));
      expect(blocks, findsNWidgets(5));
      for (var i = 0; i < counts.length; i++) {
        expect(find.text('${labels[i]} (${counts[i]})'), findsOneWidget);
        expect(tester.getSize(blocks.at(i)).width,
            closeTo(tester.getSize(bar).width * counts[i] / 22, .01));
        expect(tester.getSize(blocks.at(i)).height, 6);
      }
      await show(['GEOIP', 'GEOSITE', 'FINAL', 'MATCH']);
      expect(
          find.text(zh ? '地理规则 (2)' : 'Geographic rules (2)'), findsOneWidget);
      expect(
          find.text(zh ? '其余流量 (2)' : 'Remaining traffic (2)'), findsOneWidget);
      expect(find.textContaining(zh ? '其他 (' : 'Other ('), findsNothing);
      await show(['PROCESS-NAME-REGEX', 'AND', 'IN-PORT']);
      expect(find.text(zh ? '进程名称正则 (1)' : 'Process name regex (1)'),
          findsOneWidget);
      expect(
          find.text(zh ? '全部条件匹配 (1)' : 'All conditions (1)'), findsOneWidget);
      expect(find.text(zh ? '入站端口 (1)' : 'Inbound port (1)'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('finds the last of 4096 nodes and opens its exact traffic action',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(320, 600);
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetViewInsets);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    final nodes = [
      for (var index = 0; index < 4096; index++)
        NodeView(
          displayName: 'Relay $index',
          type: index == 4095 ? 'wireguard' : 'socks5',
          endpointHash: '0123456789abcdef',
        ),
    ];
    final viewedTraffic = <NodeView>[];
    await tester.pumpWidget(_wrap(ConfiguredNodeField(
      nodes: nodes,
      onViewNodeConnections: viewedTraffic.add,
    )));

    final browser = find.byKey(const Key('configured-nodes-browse'));
    final search = find.byKey(const Key('configured-nodes-search'));
    final farNode = find.text('Relay 4095');
    Future<void> close(String id, String label) async {
      final target = find.bySemanticsIdentifier(id);
      final data = tester.getSemantics(target).getSemanticsData();
      expect(data.label, label);
      expect(data.hasAction(SemanticsAction.tap), isTrue);
      await tester.tap(target);
      await tester.pumpAndSettle();
      expect(
          find.byType(BottomSheet),
          id == 'netpilot.config.node_details.close'
              ? findsOneWidget
              : findsNothing);
    }

    expect(farNode, findsNothing);
    await tester.tap(browser);
    await tester.pumpAndSettle();
    final searchSemantics =
        find.bySemanticsIdentifier('netpilot.config.node_browser.search');
    expect(tester.getSemantics(searchSemantics).label, contains('搜索节点名称或类型'));
    expect(farNode, findsNothing);
    tester.view.viewInsets = const FakeViewPadding(bottom: 220);
    await tester.pumpAndSettle();
    await tester.enterText(search, 'missing-test-node');
    await tester.pumpAndSettle();
    expect(find.text('没有匹配的节点'), findsOneWidget);
    final clear = find.byTooltip('清空搜索');
    await tester.ensureVisible(clear);
    await tester.tap(clear);
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, isEmpty);
    expect(
        find.descendant(
            of: find.byType(BottomSheet), matching: find.text('Relay 0')),
        findsOneWidget);
    await tester.enterText(search, ' ReLaY 4095 ');
    await tester.pumpAndSettle();
    expect(farNode.hitTestable(), findsOneWidget);
    tester.view.resetViewInsets();
    await tester.pumpAndSettle();
    await close('netpilot.config.node_browser.close', '关闭节点列表');

    await tester.tap(browser);
    await tester.pumpAndSettle();
    await tester.enterText(search, 'WIREGUARD');
    await tester.pumpAndSettle();
    await tester.tap(farNode);
    await tester.pumpAndSettle();
    expect(find.text('端点指纹'), findsNothing);
    final details = find.text('技术细节');
    await tester.ensureVisible(details);
    await tester.tap(details);
    await tester.pumpAndSettle();
    expect(find.text('0123456789abcdef'), findsOneWidget);
    expect(
        find.descendant(
            of: find.byType(BottomSheet).last,
            matching: find.text('wireguard')),
        findsOneWidget);
    await close('netpilot.config.node_details.close', '关闭节点详情');
    expect(viewedTraffic, isEmpty);
    expect(tester.widget<TextField>(search).controller!.text, 'WIREGUARD');
    expect(farNode.hitTestable(), findsOneWidget);
    await tester.enterText(search, '4095');
    await tester.pumpAndSettle();
    await tester.tap(farNode);
    await tester.pumpAndSettle();
    expect(find.text('端点指纹'), findsNothing);
    expect(tester.takeException(), isNull);
    await tester.tap(find.byKey(const Key('configured-node-view-connections')));
    await tester.pumpAndSettle();
    expect(viewedTraffic.single, same(nodes.last));
  });

  testWidgets('saved profiles stay selectable before a profile is active',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(390, 800);
    addTearDown(tester.view.reset);
    final controller = TextEditingController();
    addTearDown(controller.dispose);
    final saved = _summary('profile-a', 'Work.yaml');
    ProfileSummaryView? selected;
    await tester.pumpWidget(_wrap(ConfigPage(
      profile: null,
      profiles: [saved],
      hasSavedProfiles: true,
      profileHydration: const ProfileHydrationState.noActiveProfile(attempt: 1),
      profileManagerTunnelStatus: TunnelStatusView.stopped(),
      editorSnapshot: _editor(ProfileEditorStatus.empty),
      controller: controller,
      busy: false,
      profileMutationBlocked: false,
      compiledHash: null,
      compiledConfig: null,
      compiledWarnings: const [],
      compiledRuntimeRules: const [],
      onPickFile: () {},
      onSave: () {},
      onDiscard: () {},
      onPreview: null,
      onSelectProfile: (profile) => selected = profile,
      onRenameProfile: (_) {},
      onDeleteProfile: (_) {},
      onOpenRouting: () {},
      onOpenRules: () {},
      onOpenAppScope: () {},
    )));
    await tester.pumpAndSettle();
    expect(find.text('还没有配置'), findsNothing);
    expect(find.byKey(const Key('config-quick-actions')), findsNothing);
    await tester.tap(find.textContaining('Work'));
    await tester.pumpAndSettle();
    expect(selected, same(saved));
    expect(tester.takeException(), isNull);
  });

  testWidgets('local drafts remain discoverable without any saved profile',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);
    var opened = 0;
    await tester.pumpWidget(_wrap(ConfigPage(
        profile: null,
        editorSnapshot: _editor(ProfileEditorStatus.empty),
        controller: controller,
        busy: true,
        profileMutationBlocked: true,
        compiledHash: null,
        compiledConfig: null,
        compiledWarnings: const [],
        compiledRuntimeRules: const [],
        onPickFile: () {},
        onSave: () {},
        onDiscard: () {},
        onPreview: () {},
        onOpenLocalDrafts: () => opened++)));
    final entry = find.byKey(const Key('config-local-drafts'));
    await tester.ensureVisible(entry);
    await tester.tap(entry);
    await tester.pump();
    expect(
        opened, 1); // Read-only working data does not need profile authority.
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'ConfigPage waits for saved profile hydration before adding $language',
        (tester) async {
      _useLargeViewport(tester);
      final semantics = tester.ensureSemantics();
      try {
        final controller = TextEditingController();
        addTearDown(controller.dispose);
        final ticket = _hydrationTicket();
        var picked = 0;
        Widget page(ProfileHydrationState hydration, {ProfileView? profile}) =>
            _wrap(
                ConfigPage(
                    profile: profile,
                    profileHydration: hydration,
                    hasSavedProfiles: true,
                    editorSnapshot: _editor(profile == null
                        ? ProfileEditorStatus.empty
                        : ProfileEditorStatus.saved),
                    controller: controller,
                    busy: false,
                    profileMutationBlocked: false,
                    compiledHash: null,
                    compiledConfig: null,
                    compiledWarnings: const [],
                    compiledRuntimeRules: const [],
                    onPickFile: () => picked++,
                    onOpenRouting: () {},
                    onOpenRules: () {},
                    onOpenAppScope: () {},
                    onSave: () {},
                    onDiscard: () {},
                    onPreview: () {}),
                language: language);
        final source =
            find.bySemanticsIdentifier(configSourcesSemanticsIdentifier);
        for (final loading in [
          const ProfileHydrationState.catalogLoading(attempt: 1),
          for (final phase in [
            ProfileHydrationPhase.detail,
            ProfileHydrationPhase.content,
            ProfileHydrationPhase.runtime
          ])
            ProfileHydrationState.hydrating(ticket: ticket, phase: phase),
        ]) {
          await tester.pumpWidget(page(loading));
          await tester.pump();
          expect(find.byKey(const Key('config-quick-actions')), findsNothing);
          expect(
              find.text(
                  language == AppLanguage.zh ? '还没有配置' : 'No profiles yet'),
              findsNothing);
          expect(
              tester
                  .widget<FilledButton>(find.descendant(
                      of: source,
                      matching: find.byWidgetPredicate(
                          (widget) => widget is FilledButton)))
                  .onPressed,
              isNull);
          final nodes = _semanticsBranch(tester.getSemantics(source));
          expect(
              nodes.any((node) =>
                  node.getSemanticsData().hasAction(SemanticsAction.tap)),
              false);
          expect(
              nodes.any((node) =>
                  node.getSemanticsData().flagsCollection.isEnabled ==
                  Tristate.isFalse),
              true);
          await tester.tap(source);
          await tester.pump();
          expect(find.byType(BottomSheet), findsNothing);
          expect(picked, 0);
        }
        await tester.pumpWidget(page(
            ProfileHydrationState.ready(ticket: ticket),
            profile: _profile()));
        await tester.pumpAndSettle();
        expect(find.bySemanticsIdentifier(configRoutingSemanticsIdentifier),
            findsOneWidget);
        expect(find.bySemanticsIdentifier(configRulesSemanticsIdentifier),
            findsOneWidget);
        expect(find.byKey(const Key('config-app-scope')), findsOneWidget);
        final action = _semanticsBranch(tester.getSemantics(source))
            .singleWhere((node) =>
                node.getSemanticsData().hasAction(SemanticsAction.tap));
        expect(action.getSemanticsData().flagsCollection.isEnabled,
            Tristate.isTrue);
        tester.binding.renderViews.first.owner!.semanticsOwner!
            .performAction(action.id, SemanticsAction.tap);
        await tester.pumpAndSettle();
        final file = find
            .bySemanticsIdentifier(configPickProfileFileSemanticsIdentifier);
        expect(file, findsOneWidget);
        await tester.tap(file);
        await tester.pumpAndSettle();
        expect(picked, 1);
      } finally {
        semantics.dispose();
      }
    });
    testWidgets(
        'ConfigPage keeps adding available after hydration failure $language',
        (tester) async {
      _useLargeViewport(tester);
      final semantics = tester.ensureSemantics();
      try {
        final controller = TextEditingController();
        addTearDown(controller.dispose);
        var picked = 0;
        for (final phase in [
          ProfileHydrationPhase.catalog,
          ProfileHydrationPhase.content
        ]) {
          await tester.pumpWidget(_wrap(
              ConfigPage(
                  profile: null,
                  profileHydration: ProfileHydrationState.failed(
                      attempt: 1,
                      failure: ProfileHydrationFailure(
                          phase: phase,
                          cause: StateError('fixture read failed'),
                          stackTrace: StackTrace.current)),
                  hasSavedProfiles: true,
                  editorSnapshot: _editor(ProfileEditorStatus.empty),
                  controller: controller,
                  busy: false,
                  profileMutationBlocked: false,
                  compiledHash: null,
                  compiledConfig: null,
                  compiledWarnings: const [],
                  compiledRuntimeRules: const [],
                  onPickFile: () => picked++,
                  onSave: () {},
                  onDiscard: () {},
                  onPreview: () {}),
              language: language));
          await tester.pumpAndSettle();
          final source =
              find.bySemanticsIdentifier(configSourcesSemanticsIdentifier);
          final action = _semanticsBranch(tester.getSemantics(source))
              .singleWhere((node) =>
                  node.getSemanticsData().hasAction(SemanticsAction.tap));
          expect(action.getSemanticsData().flagsCollection.isEnabled,
              Tristate.isTrue);
          tester.binding.renderViews.first.owner!.semanticsOwner!
              .performAction(action.id, SemanticsAction.tap);
          await tester.pumpAndSettle();
          final file = find
              .bySemanticsIdentifier(configPickProfileFileSemanticsIdentifier);
          expect(file, findsOneWidget);
          await tester.tap(file);
          await tester.pumpAndSettle();
        }
        expect(picked, 2);
      } finally {
        semantics.dispose();
      }
    });
    testWidgets('source chooser reviews the task before dispatch $language',
        (tester) async {
      final controller = TextEditingController();
      addTearDown(controller.dispose);
      final actions = <String>[];
      await tester.pumpWidget(AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: Scaffold(
                body: ConfigPage(
          profile: null,
          editorSnapshot: _editor(ProfileEditorStatus.empty),
          controller: controller,
          busy: false,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () => actions.add('file'),
          onImportSubscription: () => actions.add('import-subscription'),
          onRestoreBackup: () => actions.add('backup'),
          onOpenRouting: () => fail('routing requires a loaded profile'),
          onOpenRules: () => fail('rules require a loaded profile'),
          onOpenAppScope: () => fail('scope requires a loaded profile'),
          onOpenLocalDrafts: () => actions.add('drafts'),
          onSave: () => actions.add('save'),
          onDiscard: () {},
          onPreview: () {},
        ))),
      ));
      expect(
          find.text(language == AppLanguage.zh
              ? 'YAML 文件 · HTTPS 订阅 · NetPilot 备份'
              : 'YAML file · HTTPS subscription · NetPilot backup'),
          findsOneWidget);
      expect(find.bySemanticsIdentifier(configSourcesSemanticsIdentifier),
          findsOneWidget);
      expect(find.byKey(const Key('config-quick-actions')), findsNothing);
      expect(find.bySemanticsIdentifier(configRoutingSemanticsIdentifier),
          findsNothing);
      expect(find.bySemanticsIdentifier(configRulesSemanticsIdentifier),
          findsNothing);
      expect(find.byKey(const Key('config-app-scope')), findsNothing);
      expect(find.bySemanticsIdentifier(configRawYamlSemanticsIdentifier),
          findsOneWidget);
      await tester.tap(find.byKey(const Key('config-local-drafts')));
      await tester.pumpAndSettle();
      expect(actions.removeLast(), 'drafts');
      Future<void> open() async {
        await tester
            .tap(find.bySemanticsIdentifier(configSourcesSemanticsIdentifier));
        await tester.pumpAndSettle();
      }

      await open();
      expect(actions, isEmpty);
      expect(find.byKey(const Key('config-source-subscription')), findsNothing);
      expect(
          find.bySemanticsIdentifier(configPickProfileFileSemanticsIdentifier),
          findsOneWidget);
      Navigator.of(tester.element(
              find.byKey(const Key('config-source-import-subscription'))))
          .pop();
      await tester.pumpAndSettle();
      expect(actions, isEmpty);
      for (final (finder, action) in [
        (
          find.bySemanticsIdentifier(configPickProfileFileSemanticsIdentifier),
          'file'
        ),
        (
          find.byKey(const Key('config-source-import-subscription')),
          'import-subscription'
        ),
        (find.byKey(const Key('config-source-backup')), 'backup'),
      ]) {
        await open();
        await tester.tap(finder);
        await tester.pumpAndSettle();
        expect(actions.removeLast(), action);
        expect(actions, isEmpty);
        expect(find.byType(BottomSheet), findsNothing);
      }
      expect(tester.takeException(), isNull);
    });
  }
  testWidgets(
      'current profile and its maintenance stay together above other saved profiles',
      (tester) async {
    tester.view.physicalSize = const Size(390, 740);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final controller = TextEditingController();
    addTearDown(controller.dispose);
    final actions = <String>[];
    await tester.pumpWidget(_wrap(ConfigPage(
      profile: _profile(),
      profiles: [
        for (var i = 0; i < 10; i++) _summary('other-$i', 'other-$i.yaml'),
        _summary('profile-a', 'home.yaml', active: true),
      ],
      profileManagerTunnelStatus:
          tunnelStatusFixture(state: TunnelLifecycleStateView.running),
      editorSnapshot: _editor(ProfileEditorStatus.saved),
      controller: controller,
      busy: false,
      profileMutationBlocked: true,
      compiledHash: 'abc',
      compiledConfig: null,
      compiledWarnings: const [],
      compiledRuntimeRules: const [],
      onPickFile: () => actions.add('pick'),
      onSave: () => actions.add('save'),
      onDiscard: () => actions.add('discard'),
      onPreview: () => actions.add('preview'),
      onSelectProfile: (_) => actions.add('select'),
      onRenameProfile: (_) => actions.add('rename'),
      onDeleteProfile: (_) => actions.add('delete'),
      onMaintainProfile: () => actions.add('maintain'),
    )));

    final current = find.text('home.yaml');
    final maintain =
        find.bySemanticsIdentifier(configMaintainProfileSemanticsIdentifier);
    final other = find.text('other-0.yaml');
    expect(maintain.hitTestable(), findsOneWidget);
    expect(tester.getTopLeft(current).dy,
        lessThan(tester.getTopLeft(maintain).dy));
    expect(
        tester.getTopLeft(maintain).dy, lessThan(tester.getTopLeft(other).dy));
    await tester.tap(other);
    await tester.tap(maintain);
    await tester.pump();
    expect(actions, ['maintain']);
  });
  testWidgets('ConfigPage omits the development sample from product UI', (
    tester,
  ) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: null,
          editorSnapshot: _editor(ProfileEditorStatus.empty),
          controller: controller,
          busy: false,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () {},
          onSave: () {},
          onDiscard: () {},
          onPreview: () {},
        ),
      ),
    );

    expect(find.text('还没有配置'), findsOneWidget);
    expect(find.text('YAML 文件'), findsOneWidget);
    await _expandRawYaml(tester);
    expect(find.text('载入示例'), findsNothing);
    expect(find.byIcon(Icons.science_outlined), findsNothing);
  });

  testWidgets('ConfigPage protects a new draft and emits draft actions',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController(text: 'mode: rule');
    addTearDown(controller.dispose);
    var picked = false;
    var sampled = false;
    var saved = false;
    var discarded = false;
    var previewed = false;

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: null,
          editorSnapshot: _editor(ProfileEditorStatus.newDraft),
          controller: controller,
          busy: false,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () => picked = true,
          onLoadSample: () => sampled = true,
          onSave: () => saved = true,
          onDiscard: () => discarded = true,
          onPreview: () => previewed = true,
        ),
      ),
    );

    expect(find.text('原始 YAML（敏感）'), findsOneWidget);
    expect(find.byType(TextField), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '载入示例'), findsNothing);
    await _expandRawYaml(tester);
    expect(find.text('mode: rule'), findsOneWidget);
    expect(find.text('新配置草稿尚未保存。'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(configSourcesSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(configSaveProfileSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(configDiscardProfileSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(
        configPreviewProfileArtifactSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(find.widgetWithText(FilledButton, '选择 YAML 文件'), findsNothing);
    expect(
      tester
          .widget<OutlinedButton>(
            find.widgetWithText(OutlinedButton, '载入示例'),
          )
          .onPressed,
      isNull,
    );

    await tester.tap(find.widgetWithText(FilledButton, '预览并导入'));
    await tester.tap(find.widgetWithText(OutlinedButton, '丢弃修改'));
    await tester.tap(find.widgetWithText(OutlinedButton, '预览配置'));
    await tester.pump();

    expect(picked, isFalse);
    expect(sampled, isFalse);
    expect(saved, isTrue);
    expect(discarded, isTrue);
    expect(previewed, isTrue);
  });

  testWidgets('ConfigPage renders empty saved and inconsistent editor states',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);
    var picked = false;
    var sampled = false;
    var previewed = false;

    Widget page(ProfileEditorStatus status) => _wrap(
          ConfigPage(
            profile: null,
            editorSnapshot: _editor(status),
            controller: controller,
            busy: false,
            profileMutationBlocked: false,
            compiledHash: null,
            compiledConfig: null,
            compiledWarnings: const [],
            compiledRuntimeRules: const [],
            onPickFile: () => picked = true,
            onLoadSample: () => sampled = true,
            onSave: () {},
            onDiscard: () {},
            onPreview: () => previewed = true,
          ),
        );

    await tester.pumpWidget(page(ProfileEditorStatus.empty));

    expect(
      find.text('还没有配置'),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(configSaveProfileSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(configDiscardProfileSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(
        configPreviewProfileArtifactSemanticsIdentifier,
      ),
      findsNothing,
    );
    await tester.tap(find.widgetWithText(FilledButton, '添加配置'));
    await tester.pumpAndSettle();
    await tester.tap(
        find.bySemanticsIdentifier(configPickProfileFileSemanticsIdentifier));
    await tester.pumpAndSettle();
    await _expandRawYaml(tester);
    await tester.tap(find.widgetWithText(OutlinedButton, '载入示例'));
    expect(picked, isTrue);
    expect(sampled, isTrue);

    await tester.pumpWidget(page(ProfileEditorStatus.saved));
    expect(find.text('编辑内容与已保存配置一致。'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '已保存'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '丢弃修改'), findsNothing);
    await tester.tap(find.widgetWithText(OutlinedButton, '预览配置'));
    expect(previewed, isTrue);

    await tester.pumpWidget(page(ProfileEditorStatus.inconsistent));
    expect(
      find.text('编辑器与已保存配置的绑定不一致，请重新选择配置。'),
      findsOneWidget,
    );
    for (final label in ['保存不可用', '丢弃修改', '预览配置']) {
      expect(find.text(label), findsNothing);
    }
  });

  testWidgets('ConfigPage hides resolved actions for a clean saved profile',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController(text: 'mode: rule');
    addTearDown(controller.dispose);

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: _profile(),
          editorSnapshot: _editor(ProfileEditorStatus.saved),
          controller: controller,
          busy: false,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () {},
          onLoadSample: () {},
          onSave: () {},
          onDiscard: () {},
          onPreview: () {},
        ),
      ),
    );

    expect(
      find.bySemanticsIdentifier(configSourcesSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(
        configPreviewProfileArtifactSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(configSaveProfileSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(configDiscardProfileSemanticsIdentifier),
      findsNothing,
    );
    expect(find.text('编辑内容与已保存配置一致。'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '已保存'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '丢弃修改'), findsNothing);
  });

  testWidgets('ConfigPage keeps an expanded editor across saved to modified',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController(text: 'mode: rule');
    addTearDown(controller.dispose);

    Widget page(ProfileEditorStatus status) => _wrap(
          ConfigPage(
            profile: _profile(),
            editorSnapshot: _editor(status),
            controller: controller,
            busy: false,
            profileMutationBlocked: false,
            compiledHash: null,
            compiledConfig: null,
            compiledWarnings: const [],
            compiledRuntimeRules: const [],
            onPickFile: () {},
            onLoadSample: () {},
            onSave: () {},
            onDiscard: () {},
            onPreview: () {},
          ),
        );

    await tester.pumpWidget(page(ProfileEditorStatus.saved));
    await _expandRawYaml(tester);
    expect(find.byType(TextField), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'mode: global');
    expect(
        tester
            .widget<EditableText>(find.byType(EditableText))
            .focusNode
            .hasFocus,
        isTrue);

    await tester.pumpWidget(page(ProfileEditorStatus.modified));
    await tester.pump();

    expect(find.byType(TextField), findsOneWidget);
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller?.text,
      'mode: global',
    );
    expect(
        tester
            .widget<EditableText>(find.byType(EditableText))
            .focusNode
            .hasFocus,
        isTrue);
    expect(find.widgetWithText(FilledButton, '保存修改'), findsOneWidget);
  });

  testWidgets('compact draft keeps actions and preview result beside YAML',
      (tester) async {
    tester.view.physicalSize = const Size(320, 600);
    tester.view.devicePixelRatio = 1;
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    final controller = TextEditingController(text: 'mode: global');
    addTearDown(controller.dispose);
    var saved = 0;
    await tester.pumpWidget(_wrap(ConfigPage(
      profile: _profile(),
      editorSnapshot: _editor(ProfileEditorStatus.modified),
      controller: controller,
      busy: false,
      profileMutationBlocked: false,
      compiledHash: 'preview-draft-artifact',
      compiledConfig: null,
      compiledWarnings: const [],
      compiledRuntimeRules: const [],
      onPickFile: () {},
      onSave: () => saved++,
      onDiscard: () {},
      onPreview: () {},
      onMaintainProfile: () {},
      onOpenLocalDrafts: () {},
      onOpenRouting: () {},
      onOpenRules: () {},
    )));
    final pageScroll = find
        .descendant(
          of: find.byKey(configPageScrollKey),
          matching: find.byType(Scrollable),
        )
        .first;
    await tester.scrollUntilVisible(find.text('原始 YAML（敏感）'), 140,
        scrollable: pageScroll);
    await tester.pumpAndSettle();
    final editorCard =
        find.byKey(const ValueKey('netpilot.config.raw_yaml.card'));
    expect(find.byType(TextField), findsNothing);
    await _expandRawYaml(tester);
    expect(tester.getTopLeft(find.byType(TextField)).dy,
        lessThan(tester.view.physicalSize.height));
    final save =
        find.bySemanticsIdentifier(configSaveProfileSemanticsIdentifier);
    final discard =
        find.bySemanticsIdentifier(configDiscardProfileSemanticsIdentifier);
    final preview = find
        .bySemanticsIdentifier(configPreviewProfileArtifactSemanticsIdentifier);
    final result =
        find.bySemanticsIdentifier(configPreviewResultSemanticsIdentifier);
    for (final element in [save, discard, preview]) {
      expect(
          find.descendant(of: editorCard, matching: element), findsOneWidget);
    }
    expect(
      tester.getTopLeft(save).dy -
          tester.getBottomLeft(find.byType(TextField)).dy,
      inInclusiveRange(0, 24),
    );
    await tester.scrollUntilVisible(result, 160, scrollable: pageScroll);
    await tester.pumpAndSettle();
    expect(tester.getTopLeft(result).dy - tester.getBottomLeft(editorCard).dy,
        inInclusiveRange(0, 40));
    await tester.ensureVisible(save);
    await tester.pumpAndSettle();
    await tester.tap(save);
    expect(saved, 1);
    expect(tester.takeException(), isNull);
  });

  testWidgets('ConfigPage saves or discards only a modified bound profile',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController(text: 'mode: global');
    addTearDown(controller.dispose);
    var saved = false;
    var discarded = false;

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: null,
          editorSnapshot: _editor(ProfileEditorStatus.modified),
          controller: controller,
          busy: false,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () {},
          onLoadSample: () {},
          onSave: () => saved = true,
          onDiscard: () => discarded = true,
          onPreview: () {},
        ),
      ),
    );

    await _expandRawYaml(tester);
    expect(find.text('当前配置有未保存的修改。'), findsOneWidget);
    final yamlField = tester.widget<TextField>(
        find.byKey(const PageStorageKey('netpilot.config.raw_yaml.editor')));
    expect(yamlField.enableIMEPersonalizedLearning, isFalse);
    expect(yamlField.autocorrect, isFalse);
    expect(yamlField.enableSuggestions, isFalse);
    expect(yamlField.smartQuotesType, SmartQuotesType.disabled);
    expect(yamlField.smartDashesType, SmartDashesType.disabled);
    expect(find.widgetWithText(FilledButton, '选择 YAML 文件'), findsNothing);
    expect(
      tester
          .widget<OutlinedButton>(
            find.widgetWithText(OutlinedButton, '载入示例'),
          )
          .onPressed,
      isNull,
    );
    await tester.tap(find.widgetWithText(FilledButton, '保存修改'));
    await tester.tap(find.widgetWithText(OutlinedButton, '丢弃修改'));
    await tester.pump();

    expect(saved, isTrue);
    expect(discarded, isTrue);
  });

  testWidgets('ConfigPage disables editor actions while busy', (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: null,
          editorSnapshot: _editor(ProfileEditorStatus.modified),
          controller: controller,
          busy: true,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () {},
          onLoadSample: () {},
          onSave: () {},
          onDiscard: () {},
          onPreview: () {},
        ),
      ),
    );

    await _expandRawYaml(tester);
    expect(find.widgetWithText(FilledButton, '选择 YAML 文件'), findsNothing);
    expect(
      tester
          .widget<FilledButton>(
            find.widgetWithText(FilledButton, '保存修改'),
          )
          .onPressed,
      isNull,
    );
    for (final label in ['载入示例', '丢弃修改', '预览配置']) {
      expect(
        tester
            .widget<OutlinedButton>(
              find.widgetWithText(OutlinedButton, label),
            )
            .onPressed,
        isNull,
      );
    }
  });

  testWidgets(
      'connected YAML scrolls and copies while draft actions are disabled',
      (tester) async {
    _useLargeViewport(tester);
    final yaml = List.generate(50, (i) => '# line $i').join('\n');
    final controller = TextEditingController(text: yaml);
    addTearDown(controller.dispose);
    String? copied;
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') copied = call.arguments['text'];
      return null;
    });
    addTearDown(() =>
        messenger.setMockMethodCallHandler(SystemChannels.platform, null));
    await tester.pumpWidget(_wrap(
      ConfigPage(
        profile: null,
        editorSnapshot: _editor(ProfileEditorStatus.modified),
        controller: controller,
        busy: false,
        profileMutationBlocked: true,
        compiledHash: null,
        compiledConfig: null,
        compiledWarnings: const [],
        compiledRuntimeRules: const [],
        onPickFile: () {},
        onLoadSample: () {},
        onSave: () {},
        onDiscard: () {},
        onPreview: () => fail('draft preview is blocked'),
      ),
    ));
    await _expandRawYaml(tester);
    final field =
        find.byKey(const PageStorageKey('netpilot.config.raw_yaml.editor'));
    final yamlField = tester.widget<TextField>(field);
    expect(yamlField.enabled, isTrue);
    expect(yamlField.readOnly, isTrue);
    expect(yamlField.enableInteractiveSelection, isTrue);
    expect(find.textContaining('可滚动或复制'), findsOneWidget);
    await tester.drag(field, const Offset(0, -160));
    await tester.pumpAndSettle();
    final scrollable =
        find.descendant(of: field, matching: find.byType(Scrollable));
    expect(tester.state<ScrollableState>(scrollable).position.pixels,
        greaterThan(0));
    await tester.tap(field);
    await tester.pump();
    final editable = tester.state<EditableTextState>(find.byType(EditableText));
    editable.updateEditingValue(const TextEditingValue(text: 'replacement'));
    expect(controller.text, yaml);
    editable.selectAll(SelectionChangedCause.keyboard);
    expect(controller.selection.textInside(controller.text), yaml);
    editable.copySelection(SelectionChangedCause.keyboard);
    await tester.pump();
    expect(copied, yaml);
    expect(find.widgetWithText(FilledButton, '选择 YAML 文件'), findsNothing);
    expect(
      tester
          .widget<FilledButton>(
            find.widgetWithText(FilledButton, '保存修改'),
          )
          .onPressed,
      isNull,
    );
    for (final label in ['载入示例', '丢弃修改', '预览配置']) {
      expect(
        tester
            .widget<OutlinedButton>(
              find.widgetWithText(OutlinedButton, label),
            )
            .onPressed,
        isNull,
      );
    }
  });

  testWidgets('ConfigPage renders profile and compiled preview sections',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);
    final profile = _profile(
      warnings: const ['unsupported field'],
      rules: [_rule(0)],
    );
    final viewedTraffic = <NodeView>[];

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: profile,
          editorSnapshot: _editor(ProfileEditorStatus.saved),
          controller: controller,
          busy: false,
          profileMutationBlocked: false,
          compiledHash: 'compiled-hash',
          compiledConfig: _compiledConfig(),
          compiledExecutionSummary: _executionSummary(),
          compiledWarnings: const ['compile warning'],
          compiledRuntimeRules: [_compiledRuntimeRule()],
          onPickFile: () {},
          onLoadSample: () {},
          onSave: () {},
          onDiscard: () {},
          onPreview: () {},
          onViewNodeConnections: viewedTraffic.add,
        ),
      ),
    );

    expect(find.text('导入提示'), findsOneWidget);
    expect(find.text('配置检查提示：unsupported field'), findsOneWidget);
    expect(find.text('配置节点'), findsNothing);
    expect(find.text('node-a'), findsNothing);
    await tester.tap(find.text('配置内容'));
    await tester.pumpAndSettle();
    expect(find.text('配置节点'), findsOneWidget);
    expect(find.text('node-a'), findsOneWidget);
    await tester.tap(find.text('node-a'));
    await tester.pumpAndSettle();
    expect(find.text('配置类型'), findsOneWidget);
    expect(find.text('vless'), findsOneWidget);
    expect(find.textContaining('hash-a'), findsNothing);
    await tester.tap(find.text('查看此节点流量'));
    await tester.pumpAndSettle();
    expect(viewedTraffic.single, same(profile.nodes.single));
    expect(find.text('静态规则列表'), findsOneWidget);
    expect(find.text('匹配内容：Proxy · 出口：policy-0'), findsOneWidget);
    expect(find.text('预览配置指纹: compiled-hash'), findsNothing);
    await tester.tap(find.text('预览标识'));
    await tester.pumpAndSettle();
    expect(find.text('预览配置指纹: compiled-hash'), findsOneWidget);
    expect(find.text('预览提示'), findsOneWidget);
    expect(find.text('配置检查提示：compile warning'), findsOneWidget);
    expect(find.text('运行配置中的 NetPilot 规则'), findsNothing);
    await tester.tap(find.text('路径规则（1）'));
    await tester.pumpAndSettle();
    expect(find.text('运行配置中的 NetPilot 规则'), findsOneWidget);
    expect(find.text('精确域名 example.com'), findsOneWidget);
    expect(find.textContaining('固定路径规则'), findsWidgets);
    expect(find.text('路径来源'), findsOneWidget);
    expect(find.text('来源 ID'), findsNothing);
    expect(find.text('fixed-rule-1'), findsNothing);
    expect(find.text('选择路径'), findsOneWidget);
    expect(find.text('选择原因'), findsOneWidget);
    expect(find.text('待处理'), findsOneWidget);
    expect(find.text('编辑规则'), findsOneWidget);
    expect(find.text('运行方式预览'), findsNothing);
    await tester.tap(find.text('运行参数'));
    await tester.pumpAndSettle();
    expect(find.text('运行方式预览'), findsOneWidget);
    expect(find.text('Android 创建并交给代理内核'), findsOneWidget);
    expect(find.text('代理内核是否另建 VPN 接口'), findsOneWidget);
    await tester.tap(find.text('查看运行配置'));
    await tester.pumpAndSettle();
    expect(find.byType(ProfileArtifactPreviewPanel), findsOneWidget);
    // The preview's nested scroll position must not collide with the
    // expansion tile's stored boolean when the details are reopened.
    await tester.tap(find.text('查看运行配置'));
    await tester.pumpAndSettle();
    expect(find.byType(ProfileArtifactPreviewPanel), findsNothing);
    await tester.tap(find.text('查看运行配置'));
    await tester.pumpAndSettle();
    expect(find.byType(ProfileArtifactPreviewPanel), findsOneWidget);
    expect(tester.takeException(), isNull);
    expect(
      find.bySemanticsIdentifier(
        configProfileArtifactPreviewSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(configPageScrollSemanticsIdentifier),
      findsOneWidget,
    );
  });

  testWidgets(
      'import preview reuses the profile analysis and refreshes capability changes',
      (tester) async {
    _useLargeViewport(tester);
    var profile = _profile(warnings: const [
      'profile contains PROCESS/UID routing rules or referenced classical rules that Core cannot audit; tunnel startup requires Host connection-owner resolution'
    ]);
    Future<void> show({bool ownerRules = false}) =>
        tester.pumpWidget(_wrap(ImportProfilePreviewDialog(
            profile: profile,
            androidConnectionOwnerRulesAvailable: ownerRules)));
    final structure = find.byWidgetPredicate(
        (w) => w.runtimeType.toString() == '_ImportYamlStructureXRay');
    final assessment = find.byType(ProfileImportAssessmentCard);
    await show();
    final original = tester.widget(structure);
    final initial =
        tester.widget<ProfileImportAssessmentCard>(assessment).presentation;
    await show();
    expect(tester.widget(structure), same(original));
    expect(tester.widget<ProfileImportAssessmentCard>(assessment).presentation,
        same(initial));
    await show(ownerRules: true);
    expect(tester.widget(structure), same(original));
    expect(
        tester
            .widget<ProfileImportAssessmentCard>(assessment)
            .presentation
            .readiness,
        isNot(initial.readiness));
    profile = _profile();
    await show(ownerRules: true);
    expect(tester.widget(structure), isNot(same(original)));
    expect(
        tester
            .widget<ProfileImportAssessmentCard>(assessment)
            .presentation
            .ownerRules,
        isNull);
  });

  testWidgets('ImportProfilePreviewDialog returns confirmation result',
      (tester) async {
    _useLargeViewport(tester);
    ProfileImportDecision? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) {
            return FilledButton(
              onPressed: () async {
                result = await showDialog<ProfileImportDecision>(
                  context: context,
                  builder: (_) => ImportProfilePreviewDialog(
                    profile: _profile(warnings: const ['preview warning']),
                  ),
                );
              },
              child: const Text('open'),
            );
          },
        ),
      ),
    );

    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();

    expect(find.text('导入预览'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(importProfilePreviewNameSemanticsIdentifier),
      findsOneWidget,
    );
    expect(tester.widget<TextField>(find.byType(TextField)).controller?.text,
        'home');
    expect(find.text('导入来源：home.yaml'), findsOneWidget);
    expect(find.text('可以导入，但有 1 项需要确认'), findsOneWidget);
    expect(find.textContaining('启动能力以设备兼容性校验为准'), findsOneWidget);
    expect(find.text('配置检查提示：preview warning'), findsNothing);
    expect(find.text('0123456789ab'), findsNothing);
    await tester.tap(find.text('技术详情（1）'));
    await tester.pumpAndSettle();
    expect(find.text('配置检查提示：preview warning'), findsNothing);
    expect(find.text('另有 1 项配置检查提示。'), findsOneWidget);
    expect(find.text('0123456789ab'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(
        importProfilePreviewCancelSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(
        importProfilePreviewConfirmSemanticsIdentifier,
      ),
      findsOneWidget,
    );

    await tester.enterText(find.byType(TextField), '   ');
    await tester.tap(find.widgetWithText(FilledButton, '确认导入'));
    await tester.pump();
    expect(find.text('请输入配置名称。'), findsOneWidget);

    await tester.enterText(find.byType(TextField), '  家庭网络  ');
    await tester.tap(find.widgetWithText(FilledButton, '确认导入'));
    await tester.pumpAndSettle();

    expect(result, isA<ProfileImportSaveDecision>());
    expect((result! as ProfileImportSaveDecision).sourceName, '家庭网络');
  });

  testWidgets('clean import preview leads with a ready conclusion',
      (tester) async {
    _useLargeViewport(tester);

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) => FilledButton(
            onPressed: () => showDialog<ProfileImportDecision>(
              context: context,
              builder: (_) => ImportProfilePreviewDialog(profile: _profile()),
            ),
            child: const Text('open'),
          ),
        ),
      ),
    );

    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();

    expect(find.text('已通过导入检查'), findsOneWidget);
    expect(find.textContaining('启动 VPN 时会检查设备兼容性'), findsOneWidget);
    expect(find.textContaining('连接后可选择自动选路的范围'), findsOneWidget);
    expect(find.text('节点'), findsOneWidget);
    expect(find.text('代理组'), findsOneWidget);
    expect(find.text('静态规则'), findsOneWidget);
    expect(find.text('1'), findsNWidgets(3));
    expect(find.text('mihomo'), findsNothing);
    expect(find.text('0123456789ab'), findsNothing);
    final details = find.text('配置详情');
    expect(details, findsOneWidget);
    expect(
      find.bySemanticsIdentifier(
        importProfilePreviewTechnicalDetailsSemanticsIdentifier,
      ),
      findsOneWidget,
    );

    await tester.tap(details);
    await tester.pumpAndSettle();
    expect(find.text('mihomo'), findsOneWidget);
    expect(find.text('0123456789ab'), findsOneWidget);
  });

  testWidgets('import preview explains rules that block Android VPN startup',
      (tester) async {
    _useLargeViewport(tester);
    ProfileImportDecision? decision;
    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) => FilledButton(
            onPressed: () async {
              decision = await showDialog<ProfileImportDecision>(
                context: context,
                builder: (_) => ImportProfilePreviewDialog(
                  profile: _profile(warnings: const [
                    'profile contains PROCESS/UID routing rules or referenced classical rules that Core cannot audit; tunnel startup requires Host connection-owner resolution',
                    'owner-rule-locations-v1:2|UID@rules[1]@1,'
                        'CLASSICAL-RULE-SET@rule-providers[referenced]@3',
                  ]),
                ),
              );
            },
            child: const Text('open'),
          ),
        ),
      ),
    );

    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();

    expect(find.text('此配置无法在 Android 上连接 VPN'), findsOneWidget);
    expect(find.text('UID · rules[1]'), findsOneWidget);
    expect(find.text('无法检查的外部经典规则集 · rules[3] → rule-providers[referenced]'),
        findsOneWidget);
    expect(find.textContaining('保留原文件，在副本中替换'), findsOneWidget);
    expect(find.text('已通过导入检查'), findsNothing);

    await tester.tap(find.widgetWithText(FilledButton, '确认导入'));
    await tester.pumpAndSettle();
    expect(decision, isA<ProfileImportSaveDecision>());
  });

  testWidgets('the import preview fits large text on a compact screen',
      (tester) async {
    tester.view.physicalSize = const Size(320, 600);
    tester.view.devicePixelRatio = 1;
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    ProfileImportDecision? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) => FilledButton(
            onPressed: () async {
              result = await showDialog<ProfileImportDecision>(
                context: context,
                builder: (_) => ImportProfilePreviewDialog(profile: _profile()),
              );
            },
            child: const Text('open'),
          ),
        ),
        language: AppLanguage.en,
      ),
    );

    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();
    final details = find.text('Profile details');
    await tester.ensureVisible(details);
    await tester.tap(details);
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.text('0123456789ab'));

    expect(tester.takeException(), isNull);
    expect(find.text('Static rules'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Import'));
    await tester.pumpAndSettle();
    expect((result! as ProfileImportSaveDecision).sourceName, 'home');
  });

  testWidgets(
      'duplicate import preview names the saved profile and cancel changes nothing',
      (tester) async {
    _useLargeViewport(tester);
    ProfileImportDecision? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) {
            return FilledButton(
              onPressed: () async {
                result = await showDialog<ProfileImportDecision>(
                  context: context,
                  builder: (_) => ImportProfilePreviewDialog(
                    profile: _profile(),
                    exactDuplicateProfiles: [
                      _summary(
                        'profile-existing',
                        '已保存机场.yaml',
                        active: true,
                      ),
                    ],
                  ),
                );
              },
              child: const Text('open'),
            );
          },
        ),
      ),
    );

    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();

    expect(find.text('已存在内容完全相同的配置：'), findsOneWidget);
    expect(find.text('已保存机场.yaml'), findsOneWidget);
    expect(find.text('当前使用'), findsOneWidget);
    expect(
      find.text(
        '推荐直接使用已有配置。只有确实需要独立副本时才另存，并使用不同名称；取消不会更改任何配置。',
      ),
      findsOneWidget,
    );
    expect(find.widgetWithText(OutlinedButton, '另存为副本'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '使用已有配置'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '确认导入'), findsNothing);

    await tester.tap(find.widgetWithText(TextButton, '取消'));
    await tester.pumpAndSettle();

    expect(result, isNull);
  });

  testWidgets('duplicate preview uses the selected existing profile',
      (tester) async {
    _useLargeViewport(tester);
    ProfileImportDecision? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) => FilledButton(
            onPressed: () async {
              result = await showDialog<ProfileImportDecision>(
                context: context,
                builder: (_) => ImportProfilePreviewDialog(
                  profile: _profile(),
                  exactDuplicateProfiles: [
                    _summary('profile-inactive', '备用配置'),
                    _summary('profile-active', '当前配置', active: true),
                  ],
                ),
              );
            },
            child: const Text('open'),
          ),
        ),
      ),
    );

    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();

    final activeChoice = tester.widget<ListTile>(
      find.byKey(
        const ValueKey('netpilot.import_preview.existing.profile-active'),
      ),
    );
    final inactiveChoice = tester.widget<ListTile>(
      find.byKey(
        const ValueKey('netpilot.import_preview.existing.profile-inactive'),
      ),
    );
    expect(activeChoice.selected, isTrue);
    expect(inactiveChoice.selected, isFalse);

    await tester.tap(find.widgetWithText(FilledButton, '使用已有配置'));
    await tester.pumpAndSettle();

    expect(result, isA<ProfileImportUseExistingDecision>());
    expect(
      (result! as ProfileImportUseExistingDecision).profileId,
      'profile-active',
    );
  });

  testWidgets('English duplicate preview requires explicit Import as copy',
      (tester) async {
    _useLargeViewport(tester);
    ProfileImportDecision? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) {
            return FilledButton(
              onPressed: () async {
                result = await showDialog<ProfileImportDecision>(
                  context: context,
                  builder: (_) => ImportProfilePreviewDialog(
                    profile: _profile(),
                    exactDuplicateProfiles: [
                      _summary('profile-existing', 'home', active: true),
                    ],
                  ),
                );
              },
              child: const Text('open'),
            );
          },
        ),
        language: AppLanguage.en,
      ),
    );

    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();

    expect(
      find.text('The same content is already saved as:'),
      findsOneWidget,
    );
    expect(find.text('home'), findsWidgets);
    expect(find.text('Import source: home.yaml'), findsOneWidget);
    expect(
      find.text(
        'Use the existing profile unless you need an independent copy. '
        'Copies require a different name. Cancel makes no changes.',
      ),
      findsOneWidget,
    );

    await tester.tap(find.widgetWithText(OutlinedButton, 'Import as copy'));
    await tester.pump();
    expect(find.text('Choose a different name for the copy.'), findsOneWidget);

    await tester.enterText(find.byType(TextField), 'Office');
    await tester.tap(
      find.widgetWithText(OutlinedButton, 'Import as copy'),
    );
    await tester.pumpAndSettle();

    expect(result, isA<ProfileImportSaveDecision>());
    expect((result! as ProfileImportSaveDecision).sourceName, 'Office');
  });

  testWidgets('StaticRuleList and CompiledRuntimeRuleList limit visible items',
      (tester) async {
    _useLargeViewport(tester);

    await tester.pumpWidget(
      _wrap(
        ListView(
          children: [
            StaticRuleList(
              rules: List.generate(7, _rule),
            ),
            CompiledRuntimeRuleList(
              rules: List.generate(
                9,
                (index) => _compiledRuntimeRule(
                  matchValue: 'example-$index.com',
                ),
              ),
            ),
          ],
        ),
      ),
    );

    expect(find.text('匹配内容：Proxy · 出口：policy-0'), findsOneWidget);
    expect(find.text('匹配内容：Proxy · 出口：policy-5'), findsOneWidget);
    expect(find.text('匹配内容：Proxy · 出口：policy-6'), findsNothing);
    expect(find.text('精确域名 example-0.com'), findsOneWidget);
    expect(find.text('精确域名 example-7.com'), findsOneWidget);
    expect(find.text('精确域名 example-8.com'), findsNothing);
  });

  testWidgets('static rules use the same localized conditions as the preview',
      (tester) async {
    await tester.pumpWidget(_wrap(StaticRuleList(
      rules: [
        for (final kind in ['not', 'DST-PORT', 'AND', 'GEOSITE'])
          RouteRuleView.fromJson(
              {'kind': kind, 'target': 'example', 'policy': 'REJECT'}),
      ],
    )));
    for (final label in ['反向匹配', '目标端口', '全部条件匹配', '站点分类']) {
      expect(find.text(label), findsOneWidget);
    }
    expect(find.text('未知'), findsNothing);
  });

  testWidgets('StaticRuleList renders MATCH as a fallback outbound',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        StaticRuleList(
          rules: [
            RouteRuleView.fromJson({
              'raw': 'MATCH,PROXY',
              'kind': 'MATCH',
              'target': '',
              'policy': 'PROXY',
            }),
            RouteRuleView.fromJson({
              'raw': 'MATCH,SELECT',
              'kind': 'MATCH',
              'target': 'SELECT',
              'policy': '',
            }),
          ],
        ),
      ),
    );

    expect(find.text('其余流量（MATCH）'), findsNWidgets(2));
    expect(find.text('默认出口：PROXY'), findsOneWidget);
    expect(find.text('默认出口：SELECT'), findsOneWidget);
    expect(find.textContaining('SELECT ->'), findsNothing);
    expect(find.byKey(const Key('static-rule-list-view-all')), findsNothing);
  });

  testWidgets('all static rules scroll lazily and search every field',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(390, 560);
    addTearDown(tester.view.reset);
    final rules = [
      ...List.generate(120, _rule),
      RouteRuleView.fromJson({
        'raw': 'raw-only',
        'kind': 'match',
        'target': 'legacy-only',
        'policy': 'Backup',
      }),
    ];
    await tester.pumpWidget(_wrap(
        SingleChildScrollView(child: StaticRuleList(rules: rules)),
        language: AppLanguage.en));
    final trigger = find.byKey(const Key('static-rule-list-view-all'));
    expect(find.text('View all 121 rules'), findsOneWidget);
    await tester.ensureVisible(trigger);
    await tester.tap(trigger);
    await tester.pumpAndSettle();
    final list = find.byType(ListView);
    expect(tester.widget<ListView>(list).shrinkWrap, isFalse);
    expect(find.text('121 matching rules'), findsOneWidget);
    expect(find.text('Default outbound: Backup'), findsNothing);
    final scrollable =
        find.descendant(of: list, matching: find.byType(Scrollable)).first;
    await tester.scrollUntilVisible(find.text('Default outbound: Backup'), 480,
        scrollable: scrollable);
    expect(find.text('Default outbound: Backup').hitTestable(), findsOneWidget);
    final search = find.widgetWithText(TextField, 'Search rules');
    expect(search.hitTestable(), findsOneWidget);
    await tester.tap(search);
    await tester.enterText(search, 'domain-suffix');
    await tester.pump();
    expect(find.text('120 matching rules'), findsOneWidget);
    expect(tester.state<ScrollableState>(scrollable).position.pixels, 0);
    tester.view.viewInsets = const FakeViewPadding(bottom: 210);
    await tester.pumpAndSettle();
    for (final query in [
      ' RAW-ONLY ',
      'MaTcH',
      'LEGACY-ONLY',
      'bAcKuP',
      'Remaining traffic'
    ]) {
      await tester.enterText(search, query);
      await tester.pump();
      expect(find.text('1 matching rule'), findsOneWidget);
      expect(find.text('Default outbound: Backup'), findsOneWidget);
    }
    await tester.enterText(search, 'missing value');
    await tester.pump();
    expect(find.text('0 matching rules'), findsOneWidget);
    expect(find.text('Default outbound: Backup'), findsNothing);
    expect(find.text('No matching rules'), findsOneWidget);
    tester.view.viewInsets = FakeViewPadding.zero;
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.text('Clear search'));
    await tester.tap(find.text('Clear search'));
    await tester.pump();
    expect(find.text('121 matching rules'), findsOneWidget);
    await tester.enterText(search, 'none');
    await tester.pump();
    await tester.tap(find.byTooltip('Clear search'));
    await tester.pump();
    expect(find.text('121 matching rules'), findsOneWidget);
    expect(tester.widget<TextField>(search).controller!.text, isEmpty);
    expect(find.byTooltip('Clear search'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'static rule search tolerates detached results and reuses matches during IME layout',
      (tester) async {
    final last = _CountingRule();
    final rules = [...List.generate(40, _rule), last];
    await tester.pumpWidget(_wrap(
        SingleChildScrollView(child: StaticRuleList(rules: rules)),
        language: AppLanguage.en));
    final trigger = find.byKey(const Key('static-rule-list-view-all'));
    await tester.ensureVisible(trigger);
    await tester.tap(trigger);
    await tester.pumpAndSettle();
    final field = tester
        .widget<TextField>(find.widgetWithText(TextField, 'Search rules'));
    final list = tester.widget<ListView>(find.byType(ListView));
    expect(
        list.keyboardDismissBehavior, ScrollViewKeyboardDismissBehavior.onDrag);
    final scroll = list.controller!;
    final position = scroll.position;
    scroll.detach(position);
    try {
      field.controller!.text = 'no such rule';
      field.onChanged!(field.controller!.text);
    } finally {
      scroll.attach(position);
    }
    await tester.pump();
    expect(find.text('0 matching rules'), findsOneWidget);
    final reads = last.reads;
    expect(reads, greaterThan(0));
    addTearDown(tester.view.resetViewInsets);
    for (final bottom in [80.0, 160.0, 200.0]) {
      tester.view.viewInsets = FakeViewPadding(bottom: bottom);
      await tester.pump();
    }
    expect(last.reads, reads);
    expect(tester.takeException(), isNull);
  });

  testWidgets('CompiledRuntimeRuleList exposes source actions by stable id',
      (tester) async {
    _useLargeViewport(tester);
    RuleOverlayView? editedRule;
    DecisionCacheView? clearedCache;

    await tester.pumpWidget(
      _wrap(
        CompiledRuntimeRuleList(
          rules: [
            _compiledRuntimeRule(),
            _compiledRuntimeRule(
              source: 'decision_cache',
              sourceId: 'cache-rule-1',
              matchValue: 'cached.example.com',
              reason: 'lowest measured latency',
              path: PathRefView(type: 'direct', name: ''),
            ),
          ],
          runtimeConfig: _runtimeConfig(),
          onEditRuleSource: (rule) => editedRule = rule,
          onClearCacheSource: (cache) => clearedCache = cache,
        ),
      ),
    );

    await tester.tap(find.widgetWithText(OutlinedButton, '编辑规则'));
    await tester.tap(find.widgetWithText(OutlinedButton, '清除此学习记录'));
    await tester.pump();

    expect(editedRule?.id, 'fixed-rule-1');
    expect(clearedCache?.id, 'cache-rule-1');
  });

  testWidgets('CompiledRuntimeRuleList explains stale source ids',
      (tester) async {
    _useLargeViewport(tester);

    await tester.pumpWidget(
      _wrap(
        CompiledRuntimeRuleList(
          rules: [
            _compiledRuntimeRule(sourceId: 'missing-rule'),
            _compiledRuntimeRule(
              source: 'decision_cache',
              sourceId: 'missing-cache',
              matchValue: 'cached.example.com',
            ),
          ],
          runtimeConfig: RuntimeConfigView.fromJson({
            'state_version': const {
              'lineage': 's1:11111111111111111111111111111111',
              'generation': 1,
            },
            'available_paths': [
              {'type': 'direct'},
              {'type': 'proxy_group', 'name': 'Proxy'},
            ],
          }),
          onEditRuleSource: (_) {},
          onClearCacheSource: (_) {},
        ),
      ),
    );

    expect(find.textContaining('来源记录已变化'), findsNWidgets(2));
    expect(find.widgetWithText(OutlinedButton, '编辑规则'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '清除此学习记录'), findsNothing);
  });
}

void _useLargeViewport(WidgetTester tester) {
  tester.view.physicalSize = const Size(1100, 1600);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

List<SemanticsNode> _semanticsBranch(SemanticsNode root) {
  final nodes = <SemanticsNode>[root];
  root.visitChildren((child) {
    nodes.addAll(_semanticsBranch(child));
    return true;
  });
  return nodes;
}

ProfileHydrationRetryTicket _hydrationTicket() => ProfileHydrationRetryTicket(
    target: ProfileHydrationTarget.fromSummary(
        summary: _summary('profile-a', 'home.yaml', active: true),
        catalogStateVersion: CoreStateVersionView.fromJson({
          'lineage': 's1:11111111111111111111111111111111',
          'generation': 1,
        })),
    attempt: 1);

ProfileEditorSnapshot _editor(ProfileEditorStatus status) =>
    ProfileEditorSnapshot(
      status: status,
      contentSha256: 'sha256:${'a' * 64}',
      profileId: switch (status) {
        ProfileEditorStatus.saved ||
        ProfileEditorStatus.modified ||
        ProfileEditorStatus.inconsistent =>
          'profile-a',
        ProfileEditorStatus.empty || ProfileEditorStatus.newDraft => '',
      },
      baseContentSha256: switch (status) {
        ProfileEditorStatus.saved ||
        ProfileEditorStatus.modified ||
        ProfileEditorStatus.inconsistent =>
          'sha256:${'b' * 64}',
        ProfileEditorStatus.empty || ProfileEditorStatus.newDraft => '',
      },
    );

Widget _wrap(
  Widget child, {
  AppLanguage language = AppLanguage.zh,
}) {
  return AppStringsScope(
    language: language,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      home: Scaffold(
        body: SizedBox(
          width: 1100,
          height: 1600,
          child: child,
        ),
      ),
    ),
  );
}

Future<void> _expandRawYaml(WidgetTester tester) async {
  if (find.byType(TextField).evaluate().isNotEmpty) return;
  await tester.tap(find.text('原始 YAML（敏感）'));
  await tester.pumpAndSettle();
  expect(find.byType(TextField), findsOneWidget);
}

class _SubscriptionMaintenance extends Fake implements DailyUseClientPort {
  _SubscriptionMaintenance(this.url);
  final String? url;

  @override
  Future<ProfileLifecycleView> profileLifecycle(String profileId) async =>
      ProfileLifecycleView(
          profileId: profileId,
          configurationRevision: 'revision',
          revisions: const [],
          subscription: url == null
              ? null
              : ProfileSubscriptionView(
                  url: url!,
                  displayUrl: url!,
                  urlSha256: 'url-hash',
                  sourceId: 'source-id',
                  lastAppliedAt: 1));
}

ProfileView _profile({
  List<String> warnings = const [],
  List<RouteRuleView>? rules,
}) {
  return ProfileView(
    id: 'profile-a',
    sourceName: 'home.yaml',
    configHash: '0123456789abcdef',
    engine: 'mihomo',
    nodes: [
      NodeView.fromJson({
        'display_name': 'node-a',
        'type': 'vless',
        'endpoint_hash': 'hash-a',
      }),
    ],
    proxyGroups: [
      ProxyGroupView.fromJson({
        'name': 'Proxy',
        'type': 'select',
        'proxies': ['node-a'],
      }),
    ],
    rules: rules ?? [_rule(0)],
    warnings: warnings,
  );
}

ProfileSummaryView _summary(
  String id,
  String sourceName, {
  bool active = false,
}) =>
    ProfileSummaryView(
      id: id,
      sourceName: sourceName,
      engine: 'mihomo',
      configHash: '0123456789abcdef',
      importedAt: 1,
      updatedAt: 1,
      contentSizeBytes: 10,
      contentSha256:
          'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      nodeCount: 1,
      proxyGroupCount: 1,
      ruleCount: 1,
      warningCount: 0,
      active: active,
    );

class _CountingRule extends RouteRuleView {
  _CountingRule()
      : super(raw: 'raw', kind: 'kind', target: 'target', policy: 'policy');
  int reads = 0;
  @override
  String get raw {
    reads++;
    return super.raw;
  }
}

RouteRuleView _rule(int index) {
  return RouteRuleView.fromJson({
    'raw': 'DOMAIN-SUFFIX,example-$index.com,Proxy',
    'kind': 'DOMAIN-SUFFIX',
    'target': 'Proxy',
    'policy': 'policy-$index',
  });
}

CompiledRuntimeRuleView _compiledRuntimeRule({
  String source = 'fixed_overlay',
  String sourceId = 'fixed-rule-1',
  String matchValue = 'example.com',
  PathRefView? path,
  String reason = 'manually fixed path',
}) {
  return CompiledRuntimeRuleView(
    source: source,
    sourceId: sourceId,
    matchKind: 'DOMAIN',
    matchValue: matchValue,
    path: path ?? PathRefView(type: 'proxy_group', name: 'Proxy'),
    reason: reason,
  );
}

RuntimeConfigView _runtimeConfig() {
  return RuntimeConfigView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'available_paths': [
      {'type': 'direct'},
      {'type': 'proxy_group', 'name': 'Proxy'},
    ],
    'rule_overlays': [
      {
        'id': 'fixed-rule-1',
        'enabled': true,
        'kind': 'DOMAIN',
        'value': 'example.com',
        'strategy': 'balanced',
        'fixed_path': {'type': 'proxy_group', 'name': 'Proxy'},
      },
    ],
    'decision_cache': [
      {
        'id': 'cache-rule-1',
        'match_kind': 'DOMAIN',
        'match_value': 'cached.example.com',
        'selected_path': {'type': 'direct'},
        'reason': 'lowest measured latency',
      },
    ],
  });
}

String _compiledConfig() {
  return '''
tun:
  enable: false
  auto-route: false
  strict-route: false
dns:
  enable: true
  enhanced-mode: fake-ip
rules:
  - DOMAIN,example.com,Proxy
  - MATCH,DIRECT
''';
}

MihomoExecutionSummaryView _executionSummary() {
  return const MihomoExecutionSummaryView(
    tunExecutionMode: TunnelTunExecutionModeView.hostExternalFd,
    hostAutoRouteEnabled: true,
    hostStrictRouteEnabled: true,
    configTunEnabled: false,
    configAutoRouteEnabled: false,
    configStrictRouteEnabled: false,
    configRouteAutoDetectInterfaceEnabled: false,
    dnsHijackEnabled: true,
    tunStack: 'mixed',
    tunMtu: 9000,
    routeRuleCount: 2,
    proxyCount: 1,
    proxyGroupCount: 1,
    firstMatchRuleTarget: 'DIRECT',
  );
}
