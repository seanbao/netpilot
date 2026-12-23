import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart'
    show MatrixUtils, SemanticsAction, SemanticsNode;
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/design/connection_choice_field.dart';
import 'package:netpilot/design/relief_background.dart';
import 'package:netpilot/profile/profile_setup_card.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/config/config_node_field.dart';
import 'package:netpilot/home/current_status_explanation_sheet.dart';
import 'package:netpilot/home/simple_home_page.dart';
import 'package:netpilot/home/home_selector_group_sheet.dart';
import 'package:netpilot/profile/profile_hydration_state.dart';

import 'package:netpilot/rules/routing_grant_status.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;

import 'support/tunnel_status_fixtures.dart';

void main() {
  testWidgets(
      'offline startup timeout explains recovery and clears on the next status',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    var diagnostics = 0;
    for (final (size, scale, language) in const [
      (Size(360, 538), 1.0, AppLanguage.zh),
      (Size(814, 694), 1.0, AppLanguage.en),
      (Size(1120, 472), 1.0, AppLanguage.zh),
      (Size(320, 534), 1.6, AppLanguage.en),
    ]) {
      tester.view.physicalSize = size;
      final t = AppStrings(language);
      final status = networkStartFailureFixture();
      await tester.pumpWidget(_app(
          _home(
              connectionInHeader: true,
              status: status,
              onOpenDiagnostics: () => diagnostics++),
          language: language,
          textScale: scale));
      await tester.pumpAndSettle();
      expect(find.textContaining('Android'), findsOneWidget);
      final advice = tester.widget<Text>(find.textContaining('Android')).data!;
      expect(advice.contains('\n'), size.width < 620 || scale > 1.3);
      expect(find.textContaining('private host detail'), findsNothing);
      expect(find.text('导入其他配置'), findsNothing);
      final diagnostic = find.widgetWithText(TextButton, t.diagnostics);
      await tester.ensureVisible(diagnostic);
      await tester.pumpAndSettle();
      await tester.tap(diagnostic);
      expect(tester.takeException(), isNull);
    }
    expect(diagnostics, 4);
    for (final page in [
      _home(
          connectionInHeader: true,
          status: networkStartFailureFixture(),
          startInProgress: true),
      _home(
          connectionInHeader: true,
          status: networkStartFailureFixture(),
          statusReadUnconfirmed: true),
      _home(connectionInHeader: true),
    ]) {
      await tester.pumpWidget(_app(page));
      await tester.pumpAndSettle();
      expect(find.text('等待网络超时'), findsNothing);
      expect(find.textContaining('private host detail'), findsNothing);
    }
    expect(find.text('VPN 未连接'), findsOneWidget);
  });

  testWidgets('unavailable providers do not prompt for VPN permission again',
      (tester) async {
    await tester.pumpWidget(_app(_home(
        connectionInHeader: true,
        introduceProfile: true,
        status: networkStartFailureFixture(
            metadata: const {'vpn_start_config': 'PROVIDERS_UNAVAILABLE'}))));
    await tester.pumpAndSettle();
    expect(find.text('配置资源未就绪'), findsOneWidget);
    expect(find.textContaining('规则集或节点列表'), findsOneWidget);
    expect(find.textContaining('系统的 VPN 连接请求'), findsNothing);
    expect(find.textContaining('private host detail'), findsNothing);
    expect(find.text('等待网络超时'), findsNothing);
    final failed = networkStartFailureFixture(
        metadata: const {'vpn_start_config': 'PROVIDERS_UNAVAILABLE'});
    final original = failed.lifecycle.artifactApply.targetCoreStateVersion!;
    await tester.pumpWidget(_app(_home(
        connectionInHeader: true,
        introduceProfile: true,
        status: failed.forCatalog(CoreStateVersionView(
            lineage: original.lineage, generation: original.generation + 1)))));
    await tester.pumpAndSettle();
    expect(find.text('配置资源未就绪'), findsNothing);
    expect(find.textContaining('系统的 VPN 连接请求'), findsOneWidget);
  });

  testWidgets('first use replaces the permission hint after network timeout',
      (tester) async {
    await tester.pumpWidget(_app(_home(
        connectionInHeader: true,
        introduceProfile: true,
        status: networkStartFailureFixture(reason: 'DNS_MISSING'))));
    await tester.pumpAndSettle();
    expect(find.textContaining('DNS'), findsOneWidget);
    expect(find.textContaining('通知权限可跳过'), findsNothing);
    expect(find.text('等待网络超时'), findsOneWidget);
  });

  for (final size in const [Size(360, 538), Size(814, 694), Size(1120, 472)]) {
    testWidgets('offline welcome and first-use controls at $size',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = size;
      addTearDown(tester.view.reset);
      var skipped = false;
      var imports = 0;
      await tester.pumpWidget(_app(StatefulBuilder(
        builder: (context, setState) => _home(
          connectionInHeader: true,
          introduceProfile: !skipped,
          introducedProfileRoutingAvailable: true,
          onDismissProfileIntroduction: () => setState(() => skipped = true),
          onImport: () => imports++,
          trafficOverview: const Text('Saved nodes'),
          ordinaryTrafficEntry: const Text('Routing'),
        ),
      )));
      await tester.pumpAndSettle();
      expect(find.byType(ProfileImportOrbit), findsOneWidget);
      expect(find.byKey(const Key('home-import-setup-policy')).hitTestable(),
          findsOneWidget);
      expect(find.textContaining('通知权限可跳过'), findsOneWidget);
      await tester.tap(find.text('跳过引导'));
      await tester.pumpAndSettle();
      expect(skipped, isTrue);
      expect(find.text('VPN 未连接'), findsOneWidget);
      expect(find.byType(ReliefBackground), findsOneWidget);
      expect(find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
          findsNothing);
      await tester.tap(find.text('导入其他配置'));
      expect(imports, 1);
      await tester.ensureVisible(find.text('Routing'));
      await tester.pumpAndSettle();
      expect(find.text('Routing').hitTestable(), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('first-use settings reflow beneath the single header action',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    var policies = 0, apps = 0;
    for (final size in const [
      Size(814, 684),
      Size(854, 436),
      Size(426, 375),
      Size(640, 204)
    ]) {
      tester.view.physicalSize = size;
      await tester.pumpWidget(_app(_home(
        connectionInHeader: true,
        introduceProfile: true,
        introducedProfileRoutingAvailable: true,
        onDismissProfileIntroduction: () {},
        onOpenPolicy: () => policies++,
        onOpenIntroducedProfileAppScope: () => apps++,
        trafficOverview: const Text('Saved nodes'),
      )));
      await tester.pumpAndSettle();
      final policy = find.byKey(const Key('home-import-setup-policy'));
      final scope = find.byKey(const Key('home-import-setup-app-scope'));
      expect(find.text('点右上角「连接」').hitTestable(), findsOneWidget);
      expect(find.text('跳过引导').hitTestable(), findsOneWidget);
      expect(find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
          findsNothing);
      expect(policy.hitTestable(), findsOneWidget);
      expect(scope.hitTestable(), findsOneWidget);
      expect(tester.getRect(policy).overlaps(tester.getRect(scope)), isFalse);
      if (size.width >= 800) {
        expect(tester.getRect(policy).top, tester.getRect(scope).top);
        expect(tester.getRect(find.byType(ProfileImportOrbit)).right,
            lessThan(tester.getRect(policy).left));
        expect(tester.getRect(find.text('Saved nodes')).top, lessThan(310));
      } else if (size.width < 600) {
        expect(tester.getRect(scope).top,
            greaterThan(tester.getRect(policy).bottom));
        expect(find.byType(ProfileImportOrbit), findsNothing);
      }
      await tester.tap(policy);
      await tester.tap(scope);
      expect(tester.takeException(), isNull);
    }
    expect((policies, apps), (4, 4));
  });

  testWidgets('home reminders align and keep independent targets when resized',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    var guides = 0, dismissals = 0, settings = 0;
    for (final (width, scale, language, inline) in const [
      (854.0, 1.0, AppLanguage.zh, true),
      (360.0, 1.0, AppLanguage.zh, false),
      (854.0, 1.0, AppLanguage.en, true),
      (640.0, 1.6, AppLanguage.en, false),
      (320.0, 2.0, AppLanguage.zh, false),
    ]) {
      tester.view.physicalSize = Size(width, 2400);
      final t = AppStrings(language);
      await tester.pumpWidget(_app(
          _home(
            connectionInHeader: true,
            networkWorkspaceActive: true,
            trafficOverview: const SizedBox(height: 20),
            status: tunnelStatusFixture(
              state: TunnelLifecycleStateView.running,
              profileId: _profile.id,
              ingressActive: true,
              controlEndpointActive: true,
            ),
            onOpenQuickSettingsGuide: () => guides++,
            onAcknowledgeQuickSettingsHint: () => dismissals++,
            onOpenSystemSettings: () => settings++,
            notificationPermission: NotificationPermissionView(
              required: true,
              granted: false,
              requested: true,
            ),
          ),
          language: language,
          textScale: scale));
      await tester.pumpAndSettle();
      final guide = find.bySemanticsIdentifier(
          simpleHomeQuickSettingsGuideSemanticsIdentifier);
      final dismiss = find.bySemanticsIdentifier(
          simpleHomeQuickSettingsAcknowledgeSemanticsIdentifier);
      final open = find.widgetWithText(OutlinedButton, t.openSystemSettings);
      final quick =
          tester.getRect(find.byIcon(Icons.dashboard_customize_outlined));
      final notify =
          tester.getRect(find.byIcon(Icons.notifications_off_outlined));
      expect(quick.left, notify.left);
      expect(tester.getRect(guide).right,
          closeTo(tester.getRect(open).right, 0.1));
      expect(tester.getRect(guide).overlaps(tester.getRect(dismiss)), isFalse);
      for (final (icon, button) in [
        (quick, guide),
        (quick, dismiss),
        (notify, open)
      ]) {
        final rect = tester.getRect(button);
        if (inline) {
          expect(rect.center.dy, closeTo(icon.center.dy, 0.1));
        } else {
          expect(rect.top, greaterThan(icon.bottom));
        }
        expect(rect.height, greaterThanOrEqualTo(48));
        expect(button.hitTestable(), findsOneWidget);
        await tester.tap(button);
      }
      expect(tester.takeException(), isNull);
    }
    expect((guides, dismissals, settings), (5, 5, 5));
  });

  testWidgets('offline welcome yields to pending or unconfirmed session state',
      (tester) async {
    for (final state in [
      _home(connectionInHeader: true, startInProgress: true),
      _home(connectionInHeader: true, statusReadUnconfirmed: true),
      _home(connectionInHeader: true, status: _runningStatus()),
    ]) {
      await tester.pumpWidget(_app(state));
      await tester.pumpAndSettle();
      expect(find.byType(ProfileImportOrbit), findsNothing);
      expect(find.text('VPN 未连接'), findsNothing);
      expect(find.text('导入其他配置'), findsNothing);
    }
  });

  testWidgets(
      'detached failed Stop readback restores Connect on its stopped successor',
      (tester) async {
    const t = AppStrings(AppLanguage.zh);
    final old = TunnelSessionCursorView(
        opaqueId: 'a' * 64, generation: 4, revision: 2, updatedAt: 1234);
    var starts = 0;
    Future<void> show(TunnelLifecycleStateView state,
        TunnelSessionCursorView cursor, bool requiresRecovery) async {
      final status = tunnelStatusFixture(
          state: state,
          profileId: _profile.id,
          session: cursor,
          artifactApply: artifactApplyFixture(
              state: TunnelArtifactApplyStateView.failed,
              recoveryRequired: requiresRecovery),
          hostRuntimeActive: false,
          ingressActive: false,
          controlEndpointActive: false,
          nativeOwnerConfirmed: false);
      await tester
          .pumpWidget(_app(_home(status: status, onStart: () => starts++)));
      await tester.pumpAndSettle();
    }

    await show(TunnelLifecycleStateView.failed, old, true);
    await show(TunnelLifecycleStateView.stopping, old, true);
    expect(starts, 0);
    await tester.pumpWidget(const SizedBox());
    await show(
        TunnelLifecycleStateView.stopped,
        TunnelSessionCursorView(
            opaqueId: 'b' * 64, generation: 5, revision: 1, updatedAt: 1250),
        false);
    final connect = find.text(t.connect);
    expect(connect, findsWidgets);
    await tester.tap(connect.first);
    await tester.pump();
    expect(starts, 1);
  });

  testWidgets(
      'the configured and live overviews crossfade in the same scroll view',
      (tester) async {
    final group = ProxyGroupView(name: 'Group', type: 'select');
    await tester.pumpWidget(_app(_home(
      stoppedSelectorGroups: [group],
      trafficOverview: const Text('Configured overview'),
    )));
    await tester.pumpAndSettle();
    final page = find.byKey(const ValueKey('simple-home-page'));
    final scrollable =
        find.descendant(of: page, matching: find.byType(Scrollable)).first;
    final scrollState = tester.state(scrollable);
    await tester.pumpWidget(_app(_home(
      status: tunnelStatusFixture(
        state: TunnelLifecycleStateView.running,
        profileId: _profile.id,
        ingressActive: true,
        controlEndpointActive: true,
      ),
      networkWorkspaceActive: true,
      trafficOverview: const Text('Live overview'),
    )));
    await tester.pump(const Duration(milliseconds: 50));
    expect(find.text('Configured overview'), findsOneWidget);
    expect(find.text('Live overview'), findsOneWidget);
    expect(tester.state(scrollable), same(scrollState));
    await tester.pumpAndSettle();
    expect(find.text('Configured overview'), findsNothing);
    expect(find.text('Live overview'), findsOneWidget);
  });

  testWidgets(
      'stopped selector inventory builds only nearby groups and reaches the last',
      (tester) async {
    final groups = [
      for (var i = 0; i < 150; i++)
        ProxyGroupView(name: 'Group $i', type: 'select')
    ];
    await tester.pumpWidget(_app(_home(stoppedSelectorGroups: groups)));
    await tester.pumpAndSettle();
    final mounted = find.byType(HomeStoppedSelectorGroup, skipOffstage: false);
    expect(mounted.evaluate().length, inExclusiveRange(0, 30));
    expect(find.text('Group 149'), findsNothing);
    final viewport = find
        .descendant(
            of: find.byKey(const ValueKey('simple-home-page')),
            matching: find.byType(Scrollable))
        .first;
    await tester.scrollUntilVisible(find.text('Group 149'), 750,
        scrollable: viewport, maxScrolls: 80);
    expect(find.text('Group 149'), findsOneWidget);
    expect(mounted.evaluate().length, lessThan(30));
    await tester
        .tap(find.byKey(const ValueKey('home-selector-switch:Group 149')));
    await tester.pumpAndSettle();
    expect(find.byType(BottomSheet), findsOneWidget);
  });

  testWidgets('live workspace gives the graph full width and keeps Stop pinned',
      (tester) async {
    tester.view.physicalSize = const Size(820, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    var stops = 0;
    var detailsOpened = 0;
    const graph = Key('test-live-workspace');
    final status = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      profileId: _profile.id,
      ingressActive: true,
      controlEndpointActive: true,
    );

    await tester.pumpWidget(_app(_home(
      status: status,
      networkWorkspaceActive: true,
      introduceProfile: true,
      trafficOverview: const SizedBox(key: graph, height: 300),
      onOpenConnectionDetails: () => detailsOpened++,
      onStop: () => stops++,
    )));
    final bar = find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier);
    final details = find
        .bySemanticsIdentifier(simpleHomeStatusExplanationSemanticsIdentifier);
    final stop = find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier);
    expect(tester.getSize(bar).height, lessThan(90));
    final graphRect = tester.getRect(find.byKey(graph));
    expect(graphRect.width, greaterThan(700));
    expect(
        tester
            .getTopLeft(
                find.byKey(const Key('home-first-connection-next-step')))
            .dy,
        greaterThan(graphRect.bottom));
    expect(
        find.bySemanticsIdentifier(simpleHomeCurrentProfileSemanticsIdentifier),
        findsNothing);
    expect(stop.hitTestable(), findsOneWidget);
    await tester.tap(details);
    await tester.tap(stop);
    expect(detailsOpened, 1);
    expect(stops, 1);

    await tester.pumpWidget(_app(_home(
      status: status,
      statusReadUnconfirmed: true,
      networkWorkspaceActive: true,
      trafficOverview: const SizedBox(key: graph, height: 300),
    )));
    expect(
        find.bySemanticsIdentifier(simpleHomeCurrentProfileSemanticsIdentifier),
        findsOneWidget);
    expect(stop.hitTestable(), findsOneWidget);
  });

  testWidgets(
      'first-run import stays in one centered connection dock on wide screens',
      (tester) async {
    tester.view.physicalSize = const Size(820, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(_app(_homeWithoutProfile(
      hydration: const ProfileHydrationState.noActiveProfile(attempt: 0),
      status: TunnelStatusView.stopped(),
      onStop: () {},
    )));
    final dock =
        find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier);
    final note =
        find.bySemanticsIdentifier(simpleHomeOnboardingSemanticsIdentifier);
    expect(find.descendant(of: dock, matching: note), findsOneWidget);
    expect(tester.getCenter(dock).dx, 410);
    expect(tester.getSize(dock).width, inInclusiveRange(500, 680));
    expect(
      find.bySemanticsIdentifier(simpleHomePickProfileFileSemanticsIdentifier),
      findsOneWidget,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('step one shares the normal dock and uses its existing Connect',
      (tester) async {
    tester.view.physicalSize = const Size(390, 844);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(_app(_home(
      introduceProfile: true,
      introducedProfileRoutingAvailable: true,
      onDismissProfileIntroduction: () {},
    )));
    final dock =
        find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier);
    final guide = find.byKey(const Key('home-import-connect-step'));
    expect(find.descendant(of: dock, matching: guide), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
      findsOneWidget,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'single configured node opens at the center of its foldable accessibility bounds',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(814, 898);
    addTearDown(tester.view.reset);
    await tester.pumpWidget(_app(_home(
      trafficOverview: ConfiguredNodeField(nodes: [
        NodeView(displayName: 'Fold relay', type: 'direct', endpointHash: ''),
      ]),
    )));
    final chip = find.byKey(const ValueKey(('configured-node-point', 0)));
    await tester.ensureVisible(chip);
    await tester.pumpAndSettle();
    final button = find.semantics
        .byPredicate((node) =>
            node.label.contains('Fold relay') &&
            node.getSemanticsData().hasAction(SemanticsAction.tap))
        .evaluate()
        .single;
    var bounds = button.rect;
    for (SemanticsNode? node = button; node != null; node = node.parent) {
      if (node.transform case final transform?) {
        bounds = MatrixUtils.transformRect(transform, bounds);
      }
    }
    expect(bounds, tester.getRect(chip));
    await tester.tapAt(bounds.center);
    await tester.pumpAndSettle();
    expect(find.bySemanticsIdentifier('netpilot.config.node_details.close'),
        findsOneWidget);
  });

  testWidgets(
      'step-one keyboard reflow keeps a configured-node selection alive',
      (tester) async {
    tester.view.physicalSize = const Size(820, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetViewInsets);
    final nodes = [
      for (final id in [1, 2, 3, 4, 5, 6, 4096])
        NodeView(
            displayName: 'Test-Node-$id', type: 'socks5', endpointHash: ''),
    ];
    await tester.pumpWidget(_app(_home(
      introduceProfile: true,
      introducedProfileRoutingAvailable: true,
      onDismissProfileIntroduction: () {},
      trafficOverview: ConfiguredNodeField(nodes: nodes),
    )));
    final guide =
        find.byKey(const Key('home-import-connect-step'), skipOffstage: false);
    final list = find.byKey(const Key('simple-home-page'), skipOffstage: false);
    final inList =
        find.descendant(of: list, matching: guide, skipOffstage: false);
    expect(guide, findsOneWidget);
    expect(inList, findsNothing);
    await tester.tap(find.byKey(const Key('configured-nodes-browse')));
    await tester.pumpAndSettle();
    final search = find.byKey(const Key('configured-nodes-search'));
    await tester.enterText(search, 'Test-Node-4096');
    tester.view.viewInsets = const FakeViewPadding(bottom: 390);
    await tester.pumpAndSettle();
    expect(inList, findsOneWidget);
    final result = find.widgetWithText(ListTile, 'Test-Node-4096');
    expect(result, findsOneWidget);

    tester.view.resetViewInsets();
    await tester.pumpAndSettle();
    expect(inList, findsNothing);
    await tester.tap(result);
    await tester.pumpAndSettle();
    expect(find.bySemanticsIdentifier('netpilot.config.node_details.close'),
        findsOneWidget);
    expect(
        find.descendant(
            of: find.byType(BottomSheet).last,
            matching: find.text('Test-Node-4096')),
        findsOneWidget);
    await tester
        .tap(find.bySemanticsIdentifier('netpilot.config.node_details.close'));
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, 'Test-Node-4096');
    expect(result.hitTestable(), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'wide setup centers Connect and shows one routing entry at a time',
      (tester) async {
    tester.view.physicalSize = const Size(820, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    var starts = 0;
    var stops = 0;
    var guideOpens = 0;
    var ordinaryOpens = 0;
    const graph = Key('wide-setup-graph');
    const ordinaryEntry = Key('wide-setup-ordinary-routing');
    const connectGuide = Key('home-import-connect-step');
    const chooseRouting = Key('home-import-configure-routing');
    final dock =
        find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier);
    final start =
        find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier);
    final stop = find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier);
    final running = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      profileId: _profile.id,
      ingressActive: true,
      controlEndpointActive: true,
    );

    Future<void> showHome({required bool connected, bool introduce = true}) =>
        tester.pumpWidget(_app(_home(
          status: connected ? running : TunnelStatusView.stopped(),
          introduceProfile: introduce,
          introducedProfileRoutingAvailable: true,
          networkWorkspaceActive: connected,
          trafficOverview: const SizedBox(key: graph, height: 180),
          ordinaryTrafficEntry: TextButton(
            key: ordinaryEntry,
            onPressed: () => ordinaryOpens++,
            child: const Text('Ordinary routing'),
          ),
          onConfigureIntroducedProfileRouting: () => guideOpens++,
          onStart: () => starts++,
          onStop: () => stops++,
        )));

    await showHome(connected: false);
    expect(find.descendant(of: dock, matching: find.byKey(connectGuide)),
        findsOneWidget);
    expect(tester.getCenter(dock).dx, 410);
    expect(tester.getSize(dock).width, inInclusiveRange(600, 680));
    expect(tester.getCenter(find.byKey(graph)).dx, 410);
    expect(find.byKey(ordinaryEntry), findsNothing);
    expect(find.byKey(chooseRouting), findsNothing);
    await tester.tap(start);
    expect(starts, 1);

    await showHome(connected: true);
    expect(find.byKey(connectGuide), findsNothing);
    expect(find.byKey(chooseRouting).hitTestable(), findsOneWidget);
    expect(find.byKey(ordinaryEntry), findsNothing);
    expect(tester.getSize(find.byKey(graph)).width, greaterThan(700));
    expect(stop.hitTestable(), findsOneWidget);
    await tester.tap(find.byKey(chooseRouting));
    expect(guideOpens, 1);

    await showHome(connected: true, introduce: false);
    expect(find.byKey(chooseRouting), findsNothing);
    expect(find.byKey(ordinaryEntry).hitTestable(), findsOneWidget);
    await tester.tap(find.byKey(ordinaryEntry));
    expect(ordinaryOpens, 1);
    await tester.tap(stop);
    expect(stops, 1);
    expect(tester.takeException(), isNull);
  });

  testWidgets('saved YAML guides a large-text user from Connect to routing',
      (tester) async {
    tester.view.physicalSize = const Size(320, 700);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    var starts = 0;
    var routingOpens = 0;
    var dismissals = 0;
    const strings = AppStrings(AppLanguage.zh);
    const chart = Key('guide-chart');
    const connectGuide = Key('home-import-connect-step');
    const routingGuide = Key('home-first-connection-next-step');
    const chooseRouting = Key('home-import-configure-routing');

    Widget page(TunnelStatusView status,
            {bool introduce = true, bool starting = false}) =>
        _app(
          _home(
            status: status,
            startInProgress: starting,
            introduceProfile: introduce,
            introducedProfileRoutingAvailable: true,
            networkWorkspaceActive: true,
            trafficOverview: const SizedBox(height: 160, key: chart),
            ordinaryTrafficEntry: TextButton(
                onPressed: () => routingOpens++,
                child: Text(strings.automaticRerouting)),
            onStart: () => starts++,
            onConfigureIntroducedProfileRouting: () => routingOpens++,
            onDismissProfileIntroduction: () => dismissals++,
          ),
          textScale: 2,
        );

    await tester.pumpWidget(page(TunnelStatusView.stopped()));
    expect(find.byKey(connectGuide).hitTestable(), findsOneWidget);
    expect(
        find.descendant(
          of: find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier),
          matching: find.byKey(connectGuide),
        ),
        findsNothing);
    expect(find.textContaining('通知权限可跳过'), findsOneWidget);
    expect(find.textContaining('系统的 VPN 连接请求，请同意'), findsOneWidget);
    expect(find.byKey(chooseRouting), findsNothing);
    final start =
        find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier);
    expect(start.hitTestable(), findsOneWidget);
    await tester.tap(start);
    expect(starts, 1);
    await tester.pumpWidget(page(TunnelStatusView.stopped(), starting: true));
    expect(find.textContaining('VPN 正在连接'), findsOneWidget);

    final running = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      profileId: _profile.id,
      ingressActive: true,
      controlEndpointActive: true,
    );
    await tester.pumpWidget(page(running));
    expect(find.byKey(connectGuide), findsNothing);
    expect(tester.getTopLeft(find.byKey(routingGuide)).dy,
        lessThan(tester.getTopLeft(find.byKey(chart)).dy));
    expect(
      find
          .bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier)
          .hitTestable(),
      findsOneWidget,
    );
    await tester.ensureVisible(find.byKey(chooseRouting));
    await tester.pump();
    expect(find.text('选择规则'), findsOneWidget);
    expect(find.textContaining('为新 TCP 连接选线，仅限你授权的规则'), findsOneWidget);
    expect(find.textContaining('可在首页「自动换线」中设置'), findsNothing);
    expect(find.byTooltip(strings.reopenAutomaticRerouting), findsOneWidget);
    expect(find.text(strings.automaticRerouting), findsNothing);
    await tester.tap(find.byKey(chooseRouting));
    expect(routingOpens, 1);
    await tester.ensureVisible(find.text('暂按原配置'));
    await tester.pump();
    await tester.tap(find.text('暂按原配置'));
    expect(dismissals, 1);
    expect(routingOpens, 1);
    await tester.pumpWidget(page(running, introduce: false));
    await tester.pumpAndSettle();
    expect(find.byKey(routingGuide), findsNothing);
    expect(find.byType(SnackBar), findsNothing);
    final reopen = find.text(strings.automaticRerouting);
    await tester.ensureVisible(reopen);
    await tester.pumpAndSettle();
    await tester.tap(reopen);
    expect(routingOpens, 2);
    expect(tester.takeException(), isNull);
  });

  testWidgets('optional rerouting keeps independent choices across a fold',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    var dismissed = 0, opened = 0;
    final rules = find.byKey(const Key('home-import-configure-routing'));
    final keep = find.byKey(const Key('home-import-keep-routing'));
    final guide = find.byKey(const Key('home-first-connection-next-step'));
    for (final language in AppLanguage.values) {
      for (final size in const [Size(426, 624), Size(854, 604)]) {
        tester.view.physicalSize = size;
        await tester.pumpWidget(_app(
            _home(
              connectionInHeader: true,
              status: tunnelStatusFixture(
                state: TunnelLifecycleStateView.running,
                profileId: _profile.id,
                ingressActive: true,
                controlEndpointActive: true,
              ),
              introduceProfile: true,
              introducedProfileRoutingAvailable: true,
              onConfigureIntroducedProfileRouting: () => opened++,
              onDismissProfileIntroduction: () => dismissed++,
            ),
            language: language));
        await tester.pumpAndSettle();
        expect(
            find.textContaining(language == AppLanguage.zh ? '可选' : 'optional'),
            findsOneWidget);
        expect(
            find.textContaining(AppStrings(language).reopenAutomaticRerouting),
            findsNothing);
        final box = tester.getRect(guide);
        for (final choice in [rules, keep]) {
          expect(choice.hitTestable(), findsOneWidget);
          expect(tester.getSize(choice).height, greaterThanOrEqualTo(48));
          expect(box.contains(tester.getCenter(choice)), isTrue);
        }
        expect(tester.getRect(keep).overlaps(tester.getRect(rules)), isFalse);
        expect(tester.takeException(), isNull);
      }
    }
    expect((opened, dismissed), (0, 0));
    await tester.tap(keep);
    expect((opened, dismissed), (0, 1));
    await tester.tap(rules);
    expect((opened, dismissed), (1, 1));
  });

  testWidgets('setup cannot open routing for a different running profile',
      (tester) async {
    final status = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      profileId: 'other-profile',
      ingressActive: true,
      controlEndpointActive: true,
    );
    await tester.pumpWidget(_app(_home(
      status: status,
      introduceProfile: true,
      introducedProfileRoutingAvailable: true,
      onConfigureIntroducedProfileRouting: () => fail('wrong profile'),
    )));
    expect(find.textContaining('VPN 正在使用另一份配置'), findsOneWidget);
    expect(
        find.byKey(const Key('home-import-configure-routing')), findsNothing);
  });

  testWidgets('a current group grant completes routing setup', (tester) async {
    final group = pb.EnhancementGrantRecord();
    group.ensureScope().ensureGroup();
    await tester.pumpWidget(_app(RoutingGrantStatus(
        active: [group],
        child: _home(
            status: tunnelStatusFixture(
                state: TunnelLifecycleStateView.running,
                profileId: _profile.id,
                ingressActive: true,
                controlEndpointActive: true),
            introduceProfile: true,
            introducedProfileRoutingAvailable: true))));
    expect(
        find.byKey(const Key('home-import-configure-routing')), findsNothing);
    expect(find.text('回到常用应用试一次'), findsOneWidget);
  });

  testWidgets('a single target grant leaves daily routing setup available',
      (tester) async {
    final target = pb.EnhancementGrantRecord();
    target.ensureScope().ensureTarget();
    var opened = 0;
    await tester.pumpWidget(_app(RoutingGrantStatus(
        active: [target],
        child: _home(
            status: tunnelStatusFixture(
                state: TunnelLifecycleStateView.running,
                profileId: _profile.id,
                ingressActive: true,
                controlEndpointActive: true),
            introduceProfile: true,
            introducedProfileRoutingAvailable: true,
            onConfigureIntroducedProfileRouting: () => opened++))));
    await tester.pumpAndSettle();
    final choose = find.byKey(const Key('home-import-configure-routing'));
    await tester.ensureVisible(choose);
    await tester.tap(choose);
    expect(opened, 1);
    expect(find.text('回到常用应用试一次'), findsNothing);
  });

  for (final connected in [false, true]) {
    testWidgets(
        'guide ranking opens the picker directly (connected: $connected)',
        (tester) async {
      final selected = <String>[];
      await tester.pumpWidget(_app(_home(
        connectionInHeader: true,
        status: connected
            ? tunnelStatusFixture(
                state: TunnelLifecycleStateView.running,
                profileId: _profile.id,
                ingressActive: true,
                controlEndpointActive: true,
              )
            : TunnelStatusView.stopped(),
        introduceProfile: true,
        introducedProfileRoutingAvailable: true,
        onConfigureIntroducedProfileRouting: () =>
            fail('Ranking must not start a rule grant'),
        onDismissProfileIntroduction: () => fail('Keep the guide open'),
        onOpenPolicy: () => fail('Unexpected navigation to routing settings'),
        introductionRanking: _ranking((policy) => selected.add(policy.ref.id)),
      )));
      await tester.pumpAndSettle();
      final shortcut = find.byKey(Key(
          connected ? 'home-import-step2-policy' : 'home-import-setup-policy'));
      final sheet =
          find.bySemanticsIdentifier(simpleHomePolicySheetSemanticsIdentifier);
      await tester.ensureVisible(shortcut);
      await tester.tap(shortcut);
      await tester.pumpAndSettle();
      expect(sheet, findsOneWidget);
      await tester.tap(find.byTooltip('关闭策略选择'));
      await tester.pumpAndSettle();
      expect(selected, isEmpty);
      await tester.tap(shortcut);
      await tester.pumpAndSettle();
      await tester.tap(find.text('稳定优先'));
      await tester.pumpAndSettle();
      expect(sheet, findsNothing);
      expect(selected, ['stable-v1']);
      expect(shortcut, findsOneWidget);
      if (connected) {
        expect(find.byKey(const Key('home-import-configure-routing')),
            findsOneWidget);
      }
    });
  }

  testWidgets('guide picker locks while busy or paused without granting access',
      (tester) async {
    var busy = false, paused = false, settings = 0;
    late StateSetter update;
    await tester.pumpWidget(_app(StatefulBuilder(builder: (context, setState) {
      update = setState;
      return _home(
        busy: busy,
        smartRouting: !paused,
        introduceProfile: true,
        introducedProfileRoutingAvailable: true,
        onOpenPolicy: () => settings++,
        introductionRanking: _ranking((_) => fail('Cannot change ranking')),
      );
    })));
    await tester.pumpAndSettle();
    final shortcut = find.byKey(const Key('home-import-setup-policy'));
    await tester.ensureVisible(shortcut);
    await tester.tap(shortcut);
    await tester.pumpAndSettle();
    final tile = find.descendant(
      of: find.byKey(const ValueKey('simple-policy-stable-v1')),
      matching: find.byType(ListTile),
    );
    expect(tester.widget<ListTile>(tile).onTap, isNotNull);
    update(() => busy = true);
    await tester.pumpAndSettle();
    expect(tester.widget<ListTile>(tile).onTap, isNull);
    update(() {
      busy = false;
      paused = true;
    });
    await tester.pumpAndSettle();
    expect(tester.widget<ListTile>(tile).onTap, isNull);
    await tester.tap(find.byTooltip('关闭策略选择'));
    await tester.pumpAndSettle();
    await tester.ensureVisible(shortcut);
    await tester.tap(shortcut);
    await tester.pumpAndSettle();
    expect(settings, 1);
    expect(tile, findsNothing);
  });

  testWidgets('all routing pauses lead to settings before asking for rules',
      (tester) async {
    var policies = 0;
    for (final (enabled, config) in [
      (false, _runtime),
      (true, _runtime.copyWith(adaptiveRoutingPolicy: _adaptive(false))),
      (
        true,
        _runtime.copyWith(
            routingPolicy: _bundle('smart-balanced-v1', 'balanced',
                dynamicRulesEnabled: false))
      ),
    ]) {
      await tester.pumpWidget(_app(_home(
        smartRouting: enabled,
        runtimeConfig: config,
        status: tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: _profile.id,
          ingressActive: true,
          controlEndpointActive: true,
        ),
        introduceProfile: true,
        introducedProfileRoutingAvailable: true,
        onConfigureIntroducedProfileRouting: () =>
            fail('cannot approve while paused'),
        introductionRanking: _ranking((_) => fail('cannot rank while paused')),
        onOpenPolicy: () => policies++,
      )));
      await tester.pumpAndSettle();
      expect(find.textContaining('恢复后可选择规则'), findsOneWidget);
      expect(
          find.byKey(const Key('home-import-configure-routing')), findsNothing);
      expect(find.byKey(const Key('home-import-step2-policy')), findsNothing);
      final settings =
          find.byKey(const Key('home-import-open-routing-settings'));
      await tester.ensureVisible(settings);
      await tester.tap(settings);
    }
    expect(policies, 3);
  });

  testWidgets('setup waits for current routing information', (tester) async {
    await tester.pumpWidget(_app(_home(
      status: tunnelStatusFixture(
        state: TunnelLifecycleStateView.running,
        profileId: _profile.id,
        ingressActive: true,
        controlEndpointActive: true,
      ),
      introduceProfile: true,
      introducedProfileRoutingAvailable: true,
    )));
    final button = tester.widget<FilledButton>(
      find.byKey(const Key('home-import-configure-routing')),
    );
    expect(button.onPressed, isNull);
    expect(find.textContaining('暂时无法读取这份配置的换线规则'), findsOneWidget);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'home marks retained running state unconfirmed ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      await tester.pumpWidget(_app(
          _home(status: _runningStatus(), statusReadUnconfirmed: true),
          language: language));
      expect(find.text(t.connectionStatusUnconfirmed), findsOneWidget);
      expect(find.text(t.connectionRunning), findsNothing);
      expect(find.byIcon(Icons.check_circle_outline), findsNothing);
      expect(find.byIcon(Icons.help_outline_rounded), findsOneWidget);
      final semantics = tester.getSemantics(
          find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier));
      expect(semantics.value, t.connectionStatusUnconfirmed);
      await tester.tap(find.bySemanticsIdentifier(
          simpleHomeStatusExplanationSemanticsIdentifier));
      await tester.pumpAndSettle();
      await tester.tap(find.bySemanticsIdentifier(
          currentStatusExplanationDetailsSemanticsIdentifier));
      await tester.pumpAndSettle();
      expect(find.text(t.tunnelStatusReadWarning), findsOneWidget);
      expect(find.text(t.statusEvidenceRunning), findsNothing);
      expect(tester.takeException(), isNull);
    });
  }
  for (final language in AppLanguage.values) {
    testWidgets(
        'home permission boundary is explicit without any grant evidence ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(393, 873);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      await tester.pumpWidget(_app(_home(), language: language));
      final purpose = tester
          .widget<Text>(find.byKey(const Key('home-policy-purpose')))
          .data!;
      expect(
          purpose,
          contains(language == AppLanguage.zh
              ? '原配置默认决定出口'
              : 'Original profile rules control routing by default'));
      expect(
          purpose,
          contains(language == AppLanguage.zh
              ? '仅已明确授权'
              : 'only explicitly authorized scopes'));
      expect(find.text('以原规则为起点，自动调整后续访问的路径'), findsNothing);
      expect(find.text('Adapts future connections from your original rules'),
          findsNothing);
      await tester
          .ensureVisible(find.byKey(const Key('home-routing-details-toggle')));
      await tester.tap(find.byKey(const Key('home-routing-details-toggle')));
      await tester.pumpAndSettle();
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '自动调整仅限已明确授权'
              : 'automatic adaptation is limited to explicitly authorized scopes'),
          findsOneWidget);
      expect(tester.takeException(), isNull);
    });
    testWidgets(
        'home permission wording preserves actual route facts at default text ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(393, 873);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      await tester.pumpWidget(_app(
        _home(status: _runningStatus()),
        language: language,
      ));
      await tester
          .ensureVisible(find.byKey(const Key('home-routing-details-toggle')));
      await tester.tap(find.byKey(const Key('home-routing-details-toggle')));
      await tester.pumpAndSettle();
      expect(
          find.text(language == AppLanguage.zh
              ? '新连接首选：AUTO · 备用：直连'
              : 'New connections prefer AUTO · Backup: Direct'),
          findsOneWidget);
      expect(
          find.text(language == AppLanguage.zh
              ? '选择原因：综合当前速度与可用性'
              : 'Selection reason: Best known balance of speed and availability'),
          findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
  for (final language in AppLanguage.values) {
    testWidgets('home names local Start preparation ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      await tester.pumpWidget(_app(
        _home(
          busy: true,
          startInProgress: true,
        ),
        language: language,
      ));
      final status =
          find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier);
      expect(
          find.descendant(
              of: status, matching: find.text(t.preparingConnection)),
          findsNWidgets(2));
      expect(
          find.descendant(of: status, matching: find.text(t.connectionStopped)),
          findsNothing);
      expect(find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier),
          findsNothing);
      final start = find.descendant(
          of: find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
          matching: find.byType(FilledButton));
      expect(tester.widget<FilledButton>(start).onPressed, isNull);

      // An unrelated task can block the button without claiming a connection is being prepared.
      await tester.pumpWidget(_app(
        _home(busy: true),
        language: language,
      ));
      expect(find.text(t.preparingConnection), findsNothing);
      expect(
          find.descendant(of: status, matching: find.text(t.connectionStopped)),
          findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  for (final language in AppLanguage.values) {
    for (final hydration in [
      const ProfileHydrationState.catalogLoading(attempt: 1),
      ProfileHydrationState.failed(
        attempt: 1,
        failure: ProfileHydrationFailure(
          phase: ProfileHydrationPhase.content,
          cause: StateError('profile content unavailable'),
          stackTrace: StackTrace.empty,
        ),
      ),
      const ProfileHydrationState.noActiveProfile(attempt: 1),
    ]) {
      final t = AppStrings(language);
      final cases = [
        (
          name: 'running',
          status: tunnelStatusFixture(state: TunnelLifecycleStateView.running),
          label: t.disconnect,
        ),
        (
          name: 'starting',
          status: tunnelStatusFixture(state: TunnelLifecycleStateView.starting),
          label: t.cancelConnection,
        ),
        (
          name: 'awaiting authorization',
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.awaitingAuthorization,
          ),
          label: t.cancelConnection,
        ),
        (
          name: 'retained recovery owner',
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.failed,
            session: TunnelSessionCursorView(
              opaqueId: 'retained-session',
              generation: 1,
              revision: 2,
              updatedAt: 1,
            ),
            artifactApply: artifactApplyFixture(
              state: TunnelArtifactApplyStateView.failed,
              recoveryRequired: true,
            ),
          ),
          label: t.stopAndRecoverTunnel,
        ),
        (
          name: 'corrupt recovery owner',
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.failed,
            corruptSnapshot: CorruptTunnelSnapshotView(
              sha256: List.filled(64, 'c').join(),
              sizeBytes: 128,
            ),
          ),
          label: t.recoverTunnelSession,
        ),
      ];
      for (final scenario in cases) {
        testWidgets(
            'profile unavailable keeps ${scenario.name} escape action '
            '${hydration.status.name} ${language.name}', (tester) async {
          var stopCount = 0;
          var startCount = 0;
          await tester.pumpWidget(
            _app(
              _homeWithoutProfile(
                hydration: hydration,
                status: scenario.status,
                onStop: () => stopCount += 1,
                onStart: () => startCount += 1,
              ),
              language: language,
            ),
          );

          final escape =
              find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier);
          expect(escape, findsOneWidget);
          expect(
            find.descendant(of: escape, matching: find.text(scenario.label)),
            findsOneWidget,
          );
          expect(
            tester
                .widget<OutlinedButton>(find.descendant(
                    of: escape, matching: find.byType(OutlinedButton)))
                .onPressed,
            isNotNull,
            reason: 'A retained Host owner must keep its real escape action',
          );
          expect(
            find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
            findsNothing,
          );
          await tester.ensureVisible(escape);
          await tester.tap(escape);
          expect(stopCount, 1);
          expect(startCount, 0);
          expect(tester.takeException(), isNull);
        });
      }
    }
  }

  testWidgets('profile unavailable disables duplicate Stop until Host settles',
      (tester) async {
    var stopCount = 0;
    const hydration = ProfileHydrationState.catalogLoading(attempt: 1);
    for (final status in [
      tunnelStatusFixture(state: TunnelLifecycleStateView.running),
      tunnelStatusFixture(state: TunnelLifecycleStateView.stopping),
    ]) {
      await tester.pumpWidget(
        _app(
          _homeWithoutProfile(
            hydration: hydration,
            status: status,
            stopInProgress: true,
            onStop: () => stopCount += 1,
          ),
        ),
      );
      final escape =
          find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier);
      expect(escape, findsOneWidget);
      final button = find.descendant(
        of: escape,
        matching: find.byType(OutlinedButton),
      );
      expect(tester.widget<OutlinedButton>(button).onPressed, isNull);
    }
    await tester.pumpWidget(
      _app(
        _homeWithoutProfile(
          hydration: hydration,
          status: TunnelStatusView.stopped(),
          onStop: () => stopCount += 1,
        ),
      ),
    );
    expect(
      find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
      findsNothing,
    );
    expect(stopCount, 0);
  });

  testWidgets(
      'profile recovery keeps Stop reachable on compact 2x text screens',
      (tester) async {
    tester.view.physicalSize = const Size(360, 640);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    for (final language in AppLanguage.values) {
      var stopCount = 0;
      await tester.pumpWidget(const SizedBox());
      await tester.pumpWidget(
        _app(
          Builder(
            builder: (context) => MediaQuery(
              data: MediaQuery.of(context).copyWith(
                textScaler: const TextScaler.linear(2),
              ),
              child: _homeWithoutProfile(
                hydration: ProfileHydrationState.failed(
                  attempt: 1,
                  failure: ProfileHydrationFailure(
                    phase: ProfileHydrationPhase.content,
                    cause: StateError('profile content unavailable'),
                    stackTrace: StackTrace.empty,
                  ),
                ),
                status: tunnelStatusFixture(
                  state: TunnelLifecycleStateView.running,
                ),
                onStop: () => stopCount += 1,
              ),
            ),
          ),
          language: language,
        ),
      );
      final escape = find.widgetWithText(
        OutlinedButton,
        AppStrings(language).disconnect,
      );
      await tester.scrollUntilVisible(
        escape,
        200,
        scrollable: find.byType(Scrollable).first,
      );
      await Scrollable.ensureVisible(tester.element(escape), alignment: 0.5);
      await tester.pumpAndSettle();
      expect(find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier),
          findsOneWidget);
      await tester.tap(escape);
      expect(stopCount, 1);
      expect(tester.takeException(), isNull);
    }
  });

  testWidgets('policy settings picker follows completed catalog loading',
      (tester) async {
    BuiltInPolicyCatalogView? catalog;
    var loading = true;
    late StateSetter update;
    await tester.pumpWidget(
      _app(
        StatefulBuilder(
          builder: (context, setState) {
            update = setState;
            return _policySettingsControl(catalog: catalog, loading: loading);
          },
        ),
      ),
    );
    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pump();
    expect(find.byType(CircularProgressIndicator), findsOneWidget);

    update(() {
      catalog = _catalog;
      loading = false;
    });
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 250));

    final sheet =
        find.bySemanticsIdentifier(simpleHomePolicySheetSemanticsIdentifier);
    expect(
      find.descendant(of: sheet, matching: find.text('稳定优先')),
      findsOneWidget,
    );
    expect(find.byType(CircularProgressIndicator), findsNothing);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'policy settings picker recovers from read failure ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      BuiltInPolicyCatalogView? catalog;
      var loading = true;
      var error = '';
      var busy = false;
      var retryCount = 0;
      BuiltInPolicyResolutionView? selected;
      late StateSetter update;
      await tester.pumpWidget(
        _app(
          StatefulBuilder(
            builder: (context, setState) {
              update = setState;
              return _policySettingsControl(
                catalog: catalog,
                loading: loading,
                error: error,
                busy: busy,
                onSelect: (value) => selected = value,
                onRefresh: () {
                  retryCount += 1;
                  update(() {
                    loading = true;
                    error = '';
                  });
                },
              );
            },
          ),
          language: language,
        ),
      );
      await tester.tap(
        find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
      );
      await tester.pump();

      update(() {
        loading = false;
        error = 'catalog read failed';
        busy = true;
      });
      await tester.pumpAndSettle();
      expect(find.text(t.strategyUnavailable), findsOneWidget);
      expect(find.text(t.strategyCatalogRetryHint), findsOneWidget);
      final retry = find.widgetWithText(OutlinedButton, t.retry);
      expect(tester.widget<OutlinedButton>(retry).onPressed, isNull);

      update(() => busy = false);
      await tester.pumpAndSettle();
      await tester.tap(retry);
      await tester.pump();
      await tester.pump();
      expect(retryCount, 1);
      expect(find.text(t.strategyLoading), findsOneWidget);
      expect(find.text(t.strategyUnavailable), findsNothing);
      expect(selected, isNull);

      update(() {
        catalog = _catalog;
        loading = false;
      });
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const ValueKey('simple-policy-stable-v1')));
      await tester.pumpAndSettle();
      expect(selected, same(_catalog.policies[1]));
      expect(retryCount, 1);
      expect(
        find.bySemanticsIdentifier(simpleHomePolicySheetSemanticsIdentifier),
        findsNothing,
      );
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets(
      'policy settings picker blocks stale choices during refresh and busy',
      (tester) async {
    var loading = false;
    var busy = false;
    var selectedCount = 0;
    late StateSetter update;
    await tester.pumpWidget(
      _app(
        StatefulBuilder(
          builder: (context, setState) {
            update = setState;
            return _policySettingsControl(
              catalog: _catalog,
              loading: loading,
              busy: busy,
              onSelect: (_) => selectedCount += 1,
            );
          },
        ),
      ),
    );
    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    final policy = find.byKey(const ValueKey('simple-policy-stable-v1'));
    expect(policy, findsOneWidget);

    update(() => loading = true);
    await tester.pump();
    await tester.pump();
    expect(policy, findsNothing);
    expect(find.text('正在加载策略'), findsOneWidget);

    update(() {
      loading = false;
      busy = true;
    });
    await tester.pumpAndSettle();
    final tile = find.descendant(of: policy, matching: find.byType(ListTile));
    expect(tester.widget<ListTile>(tile).onTap, isNull);
    await tester.tap(policy);
    expect(selectedCount, 0);

    await tester.tap(find.byTooltip('关闭策略选择'));
    await tester.pumpAndSettle();
    update(() => busy = false);
    await tester.pumpAndSettle();
    expect(selectedCount, 0);
    expect(tester.takeException(), isNull);
  });

  for (final change in ['profile', 'content']) {
    testWidgets('policy settings picker invalidates changed $change owner',
        (tester) async {
      var profile = _profile;
      var selectedCount = 0;
      late StateSetter update;
      await tester.pumpWidget(
        _app(
          StatefulBuilder(
            builder: (context, setState) {
              update = setState;
              return _policySettingsControl(
                profile: profile,
                catalog: _catalog,
                onSelect: (_) => selectedCount += 1,
              );
            },
          ),
        ),
      );
      await tester.tap(
        find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
      );
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('simple-policy-stable-v1')),
          findsOneWidget);

      update(() {
        profile = ProfileView.fromJson({
          'id': change == 'profile' ? 'profile-b' : _profile.id,
          'source_name': 'updated.yaml',
          'content_sha256': change == 'content' ? _policyHash : _profileHash,
        });
      });
      await tester.pumpAndSettle();

      expect(
          find.byKey(const ValueKey('simple-policy-stable-v1')), findsNothing);
      expect(find.text('配置已变化，请关闭此窗口后重新选择策略。'), findsOneWidget);
      await tester.tap(find.byTooltip('关闭策略选择'));
      await tester.pumpAndSettle();
      expect(selectedCount, 0);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('policy settings picker selects an applicable catalog entry',
      (tester) async {
    BuiltInPolicyResolutionView? selected;
    await tester.pumpWidget(_app(_policySettingsControl(
        catalog: _catalog, onSelect: (value) => selected = value)));
    await tester.tap(
        find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(find.text('需在策略设置中选择路径'), findsOneWidget);
    await tester.tap(find.text('稳定优先'));
    await tester.pumpAndSettle();
    expect(selected?.ref.id, 'stable-v1');
    expect(find.bySemanticsIdentifier(simpleHomePolicySheetSemanticsIdentifier),
        findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('policy settings picker expands the remaining Core catalog',
      (tester) async {
    await tester
        .pumpWidget(_app(_policySettingsControl(catalog: _fullCatalog)));
    await tester.tap(
        find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(find.text('低延迟'), findsOneWidget);
    expect(find.text('稳定优先'), findsOneWidget);
    expect(find.text('大流量'), findsNothing);
    expect(find.text('更多策略（3）'), findsOneWidget);
    await tester.ensureVisible(find.text('更多策略（3）'));
    await tester.tap(find.text('更多策略（3）'));
    await tester.pumpAndSettle();
    expect(find.text('大流量'), findsOneWidget);
    expect(find.text('收起更多策略'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'simple home opens shared policy settings without a second picker', (
    tester,
  ) async {
    var openedSettings = 0;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary, _summaryB],
          runtimeConfig: _runtime,
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: NotificationPermissionView(
            granted: true,
            required: true,
            requested: true,
          ),
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onOpenPolicy: () => openedSettings++,
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    expect(
      find.bySemanticsIdentifier(simpleHomeCurrentProfileSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.byType(ConnectionChoiceField<String>), findsNothing);
    expect(find.text('通知权限已就绪'), findsNothing);
    expect(
      find.byKey(const ValueKey('simple-policy-smart-balanced-v1')),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
      findsOneWidget,
    );

    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pumpAndSettle();

    expect(openedSettings, 1);
    expect(
      find.bySemanticsIdentifier(simpleHomePolicySheetSemanticsIdentifier),
      findsNothing,
    );
    expect(find.byKey(const ValueKey('simple-policy-stable-v1')), findsNothing);
    expect(find.text('智能均衡'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'simple home uses a concise profile name and opens canonical details', (
    tester,
  ) async {
    var openedProfiles = false;
    final technicalProfile = ProfileView(
      id: _profile.id,
      sourceName: 'netpilot-l4b-api29.yaml.txt',
      configHash: _profile.configHash,
      engine: _profile.engine,
      nodes: _profile.nodes,
      proxyGroups: _profile.proxyGroups,
      rules: _profile.rules,
      warnings: _profile.warnings,
      contentSizeBytes: _profile.contentSizeBytes,
      contentSha256: _profile.contentSha256,
    );
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: technicalProfile,
          profiles: [_summary],
          runtimeConfig: _runtime,
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onOpenPolicy: () {},
          onOpenProfiles: () => openedProfiles = true,
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    final profileCard =
        find.bySemanticsIdentifier(simpleHomeCurrentProfileSemanticsIdentifier);
    expect(
      find.descendant(
        of: profileCard,
        matching: find.text('netpilot-l4b-api29'),
      ),
      findsOneWidget,
    );
    expect(find.text('netpilot-l4b-api29.yaml.txt'), findsNothing);
    expect(
      find.descendant(
        of: profileCard,
        matching: find.text('0 节点 · 0 静态规则'),
      ),
      findsNothing,
    );

    await tester.tap(profileCard);
    expect(openedProfiles, isTrue);
  });

  testWidgets(
      'simple home explains the connection and navigates to policy settings', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    var openedSettings = 0;
    var started = false;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _runtime,
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: NotificationPermissionView(
            granted: true,
            required: true,
            requested: true,
          ),
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onOpenPolicy: () => openedSettings++,
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () => started = true,
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    final status =
        find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier);
    expect(status, findsOneWidget);
    expect(
      find.bySemanticsIdentifier('netpilot.home.health'),
      findsNothing,
    );
    expect(
      find.text('配置已就绪，连接后检查网络状态'),
      findsNothing,
    );
    expect(find.text('智能均衡'), findsOneWidget);
    expect(find.text('自动选路：连接后生成选路方案'), findsNothing);
    await tester.tap(find.byType(ExpansionTile));
    await tester.pumpAndSettle();
    expect(
      find.text(
        '介入范围：原配置规则默认决定出口；自动调整仅限已明确授权的范围',
      ),
      findsOneWidget,
    );
    expect(find.textContaining('方案版本'), findsNothing);
    expect(
      find.byKey(const ValueKey('simple-policy-smart-balanced-v1')),
      findsNothing,
    );
    expect(find.text('稳定优先'), findsNothing);
    expect(find.textContaining('TTL'), findsNothing);
    expect(
      find.bySemanticsIdentifier(
          simpleHomeStatusExplanationSemanticsIdentifier),
      findsOneWidget,
    );
    await tester.tap(
      find.bySemanticsIdentifier(
          simpleHomeStatusExplanationSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    expect(
      find.bySemanticsIdentifier(currentStatusExplanationSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('当前状态说明'), findsOneWidget);
    expect(
      find.descendant(
        of: find.byType(CurrentStatusExplanationSheet),
        matching: find.text('尚未连接'),
      ),
      findsOneWidget,
    );
    expect(find.textContaining('Android 当前确认 VPN 已停止'), findsNothing);
    await tester.tap(find.text('依据与选路'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Android 当前确认 VPN 已停止'), findsOneWidget);
    expect(
      find.text('原配置规则默认决定出口；自动调整仅限已明确授权的范围'),
      findsOneWidget,
    );
    expect(find.textContaining('均只影响新连接'), findsOneWidget);
    expect(find.textContaining('如系统请求 VPN 授权'), findsOneWidget);
    final primaryStatusAction = find.bySemanticsIdentifier(
      currentStatusExplanationPrimaryActionSemanticsIdentifier,
    );
    await tester.ensureVisible(primaryStatusAction);
    await tester.tap(primaryStatusAction);
    await tester.pumpAndSettle();
    expect(started, isTrue);
    expect(
      find.bySemanticsIdentifier(currentStatusExplanationSemanticsIdentifier),
      findsNothing,
    );
    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    expect(openedSettings, 1);
    expect(find.text('智能均衡'), findsOneWidget);
    expect(find.bySemanticsIdentifier(simpleHomePolicySheetSemanticsIdentifier),
        findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('simple home makes YAML-only mode explicit', (tester) async {
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _runtime,
          tunnelStatus: _runningStatus(),
          notificationPermission: null,
          smartRouting: false,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onOpenPolicy: () {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    expect(find.text('自动选路：已关闭，仅执行导入 YAML'), findsNothing);
    expect(find.text('已关闭自动选路，使用原配置规则'), findsOneWidget);
    await tester.tap(find.byType(ExpansionTile));
    await tester.pumpAndSettle();
    expect(find.text('介入范围：关闭，仅执行导入 YAML'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(simpleHomeRouteSummarySemanticsIdentifier),
      findsNothing,
    );
  });

  testWidgets('simple home identifies custom policy and opens its details', (
    tester,
  ) async {
    var opened = false;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _customRuntime,
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
          onOpenPolicy: () => opened = true,
        ),
      ),
    );

    expect(
      find.bySemanticsIdentifier(simpleHomeCurrentPolicySemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('自定义策略'), findsOneWidget);
    expect(find.text('高级策略参数已经单独调整'), findsOneWidget);
    expect(find.byIcon(Icons.check_circle), findsNothing);

    await tester.tap(find.text('查看策略'));
    expect(opened, isTrue);
  });

  testWidgets(
      'simple home separates compact status and actionable recovery detail',
      (tester) async {
    var openedDiagnostics = false;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _runtime,
          tunnelStatus: TunnelStatusView.failed('synthetic failure'),
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onOpenPolicy: () {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () => openedDiagnostics = true,
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    expect(find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier),
        findsOneWidget);
    expect(find.text('连接出现问题；可重试或查看系统诊断'), findsOneWidget);
    expect(find.text('系统诊断'), findsOneWidget);
    await tester.tap(find.text('系统诊断'));
    expect(openedDiagnostics, isTrue);
  });

  testWidgets('simple home shows an authoritative ordinary route summary', (
    tester,
  ) async {
    var openedPolicy = false;
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(
      MediaQuery(
        data: const MediaQueryData(textScaler: TextScaler.linear(2)),
        child: _app(
          SimpleHomePage(
            profile: _profile,
            profiles: [_summary],
            runtimeConfig: _runtime,
            tunnelStatus: _runningStatus(),
            notificationPermission: null,
            busy: false,
            stopInProgress: false,
            failureResolutionInProgress: false,
            onImport: () {},
            onSelectProfile: (_) {},
            onOpenProfiles: () {},
            onOpenDiagnostics: () {},
            onStart: () {},
            onStop: () {},
            onOpenSystemSettings: () {},
            onOpenPolicy: () => openedPolicy = true,
          ),
        ),
      ),
    );

    expect(find.text('新连接首选：AUTO · 备用：直连'), findsNothing);
    await tester.tap(find.byKey(const Key('home-routing-details')));
    await tester.pumpAndSettle();
    expect(
      find.bySemanticsIdentifier(simpleHomeRouteSummarySemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('新连接首选：AUTO · 备用：直连'), findsOneWidget);
    expect(find.text('选择原因：综合当前速度与可用性'), findsOneWidget);
    final routeSummary =
        find.bySemanticsIdentifier(simpleHomeRouteSummarySemanticsIdentifier);
    await tester.ensureVisible(routeSummary);
    await tester.pumpAndSettle();
    await tester.tap(routeSummary);
    expect(openedPolicy, isTrue);
    expect(find.textContaining('方案版本'), findsNothing);
    expect(find.textContaining('适用网络标识'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('simple home exposes sync action when policy truth is missing', (
    tester,
  ) async {
    var refreshed = false;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _runtimeWithoutRoutingPolicy,
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onOpenPolicy: () {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
          onRefreshPolicy: () => refreshed = true,
        ),
      ),
    );

    expect(find.text('当前策略待同步'), findsOneWidget);
    expect(find.text('暂时无法确认当前策略，重新同步后再选择'), findsOneWidget);
    await tester.tap(find.text('重新同步'));
    expect(refreshed, isTrue);
  });

  testWidgets('simple home remains usable at 2x text scale', (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(
      MediaQuery(
        data: const MediaQueryData(textScaler: TextScaler.linear(2)),
        child: _app(
          SimpleHomePage(
            profile: null,
            profiles: const [],
            runtimeConfig: null,
            tunnelStatus: TunnelStatusView.stopped(),
            notificationPermission: null,
            busy: false,
            stopInProgress: false,
            failureResolutionInProgress: false,
            onImport: () {},
            onSelectProfile: (_) {},
            onOpenPolicy: () {},
            onOpenProfiles: () {},
            onOpenDiagnostics: () {},
            onStart: () {},
            onStop: () {},
            onOpenSystemSettings: () {},
          ),
        ),
      ),
    );
    expect(find.text('导入连接配置'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(
        simpleHomePickProfileFileSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(find.text('导入配置'), findsOneWidget);
    expect(find.text('打开高级工作区'), findsNothing);
    expect(find.text('控制'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'unknown profile authority never masquerades as an empty first-run catalog',
      (tester) async {
    var retried = false;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: null,
          profiles: const [],
          runtimeConfig: null,
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: null,
          busy: true,
          stopInProgress: false,
          failureResolutionInProgress: false,
          profileHydration: ProfileHydrationState.failed(
            attempt: 1,
            failure: ProfileHydrationFailure(
              phase: ProfileHydrationPhase.catalog,
              cause: StateError('platform bootstrap unavailable'),
              stackTrace: StackTrace.empty,
            ),
          ),
          onRetryProfileHydration: () => retried = true,
          onImport: () {},
          onSelectProfile: (_) {},
          onOpenPolicy: () {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    expect(find.text('暂时无法读取已保存配置'), findsOneWidget);
    expect(find.textContaining('不会把它当作未导入'), findsOneWidget);
    expect(find.text('选择 YAML 文件'), findsNothing);
    expect(
      find.bySemanticsIdentifier(simpleHomePickProfileFileSemanticsIdentifier),
      findsNothing,
    );
    await tester.tap(find.text('重试恢复'));
    expect(retried, isTrue);
  });

  testWidgets(
      'simple home keeps connection action stable when opening policy settings',
      (
    tester,
  ) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    var openedSettings = 0;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _runtime,
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onOpenPolicy: () => openedSettings++,
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    expect(
      find.byKey(const ValueKey('simple-policy-smart-balanced-v1')),
      findsNothing,
    );
    expect(find.text('低延迟'), findsNothing);
    expect(find.text('稳定优先'), findsNothing);
    expect(find.text('大流量'), findsNothing);
    expect(
      tester
          .getRect(
            find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
          )
          .bottom,
      lessThanOrEqualTo(800),
    );

    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    expect(openedSettings, 1);
    expect(find.bySemanticsIdentifier(simpleHomePolicySheetSemanticsIdentifier),
        findsNothing);
    expect(
        find
            .bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier)
            .hitTestable(),
        findsOneWidget);
    expect(find.text('低延迟'), findsNothing);
    expect(find.text('稳定优先'), findsNothing);
    expect(find.text('大流量'), findsNothing);
    expect(tester.takeException(), isNull);
  });
}

Widget _app(
  Widget child, {
  AppLanguage language = AppLanguage.zh,
  double? textScale,
}) =>
    AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        home: Scaffold(body: child),
        builder: textScale == null
            ? null
            : (context, child) => MediaQuery(
                  data: MediaQuery.of(context)
                      .copyWith(textScaler: TextScaler.linear(textScale)),
                  child: child!,
                ),
      ),
    );

Widget _homeWithoutProfile({
  required ProfileHydrationState hydration,
  required TunnelStatusView status,
  required VoidCallback onStop,
  VoidCallback? onStart,
  bool stopInProgress = false,
}) =>
    SimpleHomePage(
      profile: null,
      profiles: const [],
      runtimeConfig: null,
      tunnelStatus: status,
      notificationPermission: null,
      profileHydration: hydration,
      busy: true,
      stopInProgress: stopInProgress,
      failureResolutionInProgress: false,
      onImport: () {},
      onSelectProfile: (_) {},
      onOpenPolicy: () {},
      onOpenProfiles: () {},
      onOpenDiagnostics: () {},
      onStart: onStart ?? () {},
      onStop: onStop,
      onOpenSystemSettings: () {},
    );

IntroductionRanking _ranking(
        ValueChanged<BuiltInPolicyResolutionView> review) =>
    (
      catalog: _catalog,
      loading: false,
      error: '',
      onRefresh: () {},
      onSelect: review,
    );

Widget _home({
  bool connectionInHeader = false,
  bool smartRouting = true,
  RuntimeConfigView? runtimeConfig,
  VoidCallback? onOpenQuickSettingsGuide,
  VoidCallback? onAcknowledgeQuickSettingsHint,
  VoidCallback? onOpenSystemSettings,
  NotificationPermissionView? notificationPermission,
  VoidCallback? onImport,
  VoidCallback? onOpenPolicy,
  IntroductionRanking? introductionRanking,
  VoidCallback? onOpenIntroducedProfileAppScope,
  ProfileView? profile,
  bool busy = false,
  bool startInProgress = false,
  bool statusReadUnconfirmed = false,
  TunnelStatusView? status,
  bool networkWorkspaceActive = false,
  bool introduceProfile = false,
  bool introducedProfileRoutingAvailable = false,
  VoidCallback? onConfigureIntroducedProfileRouting,
  VoidCallback? onDismissProfileIntroduction,
  VoidCallback? onStart,
  List<ProxyGroupView> stoppedSelectorGroups = const [],
  Widget? trafficOverview,
  Widget? ordinaryTrafficEntry,
  VoidCallback? onOpenConnectionDetails,
  VoidCallback? onOpenDiagnostics,
  VoidCallback? onStop,
}) =>
    SimpleHomePage(
      profile: profile ?? _profile,
      smartRouting: smartRouting,
      profiles: [_summary],
      runtimeConfig: runtimeConfig ?? _runtime,
      tunnelStatus: status ?? TunnelStatusView.stopped(),
      notificationPermission: notificationPermission,
      showQuickSettingsHint: onOpenQuickSettingsGuide != null,
      onOpenQuickSettingsGuide: onOpenQuickSettingsGuide,
      onAcknowledgeQuickSettingsHint: onAcknowledgeQuickSettingsHint,
      busy: busy,
      startInProgress: startInProgress,
      statusReadUnconfirmed: statusReadUnconfirmed,
      networkWorkspaceActive: networkWorkspaceActive,
      introduceProfile: introduceProfile,
      introducedProfileRoutingAvailable: introducedProfileRoutingAvailable,
      onConfigureIntroducedProfileRouting: onConfigureIntroducedProfileRouting,
      onDismissProfileIntroduction: onDismissProfileIntroduction,
      trafficOverview: trafficOverview,
      stoppedSelectorGroups: stoppedSelectorGroups,
      ordinaryTrafficEntry: ordinaryTrafficEntry,
      onOpenConnectionDetails: onOpenConnectionDetails,
      stopInProgress: false,
      failureResolutionInProgress: false,
      connectionInHeader: connectionInHeader,
      onImport: onImport ?? () {},
      onSelectProfile: (_) {},
      onOpenPolicy: onOpenPolicy ?? () {},
      introductionRanking: introductionRanking,
      onOpenIntroducedProfileAppScope: onOpenIntroducedProfileAppScope,
      onOpenProfiles: () {},
      onOpenDiagnostics: onOpenDiagnostics ?? () {},
      onStart: onStart ?? () {},
      onStop: onStop ?? () {},
      onOpenSystemSettings: onOpenSystemSettings ?? () {},
    );

Widget _policySettingsControl({
  required BuiltInPolicyCatalogView? catalog,
  ProfileView? profile,
  bool loading = false,
  String error = '',
  bool busy = false,
  ValueChanged<BuiltInPolicyResolutionView>? onSelect,
  VoidCallback? onRefresh,
}) =>
    RoutingPolicyControl(
      profile: profile ?? _profile,
      config: _runtime,
      catalog: catalog,
      loading: loading,
      error: error,
      smartRouting: true,
      busy: busy,
      refreshing: false,
      tunnelStatus: TunnelStatusView.stopped(),
      onSelect: onSelect ?? (_) {},
      onRefreshCatalog: onRefresh,
      onOpenPolicy: () {},
    );

const _profileHash =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _policyHash =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';

final _profile = ProfileView(
  id: 'profile-a',
  sourceName: 'home.yaml',
  configHash: 'config',
  engine: 'mihomo',
  nodes: const [],
  proxyGroups: const [],
  rules: const [],
  warnings: const [],
  contentSizeBytes: 10,
  contentSha256: _profileHash,
);

final _summary = ProfileSummaryView(
  id: 'profile-a',
  sourceName: 'home.yaml',
  engine: 'mihomo',
  configHash: 'config',
  importedAt: 1,
  updatedAt: 1,
  contentSizeBytes: 10,
  contentSha256: _profileHash,
  nodeCount: 0,
  proxyGroupCount: 0,
  ruleCount: 0,
  warningCount: 0,
  active: true,
);

final _summaryB = ProfileSummaryView(
  id: 'profile-b',
  sourceName: 'backup.yaml',
  engine: 'mihomo',
  configHash: 'config-b',
  importedAt: 1,
  updatedAt: 1,
  contentSizeBytes: 10,
  contentSha256:
      'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
  nodeCount: 0,
  proxyGroupCount: 0,
  ruleCount: 0,
  warningCount: 0,
  active: false,
);

final _policy = RuntimePolicyView(
  enabled: true,
  candidatePaths: [PathRefView(type: 'direct', name: '')],
  strategy: 'balanced',
  logLevel: 'error',
  cacheTtlSeconds: 604800,
  suspectThreshold: 2,
  probeTimeoutMs: 5000,
  probeExpected: 'auto',
  bandwidthBytes: 524288,
);

RoutingPolicyBundleView _bundle(String id, String strategy,
        {bool dynamicRulesEnabled = true}) =>
    RoutingPolicyBundleView(
      profileId: 'profile-a',
      mode: RoutingPolicyModeView.builtIn,
      builtIn: BuiltInPolicyRefView(id: id, version: 1),
      runtimePolicy: _policy.copyWith(strategy: strategy),
      dynamicRulesEnabled: dynamicRulesEnabled,
      policySha256: _policyHash,
      resolvedProfileContentSha256: _profileHash,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    );

AdaptiveRoutingPolicySummaryView _adaptive(bool enabled) =>
    AdaptiveRoutingPolicySummaryView(
      schemaVersion: 1,
      canonicalPolicySha256:
          'sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff',
      adaptiveScope: AdaptiveRoutingScopeView.fallbackOnly,
      enforcementMode: AdaptiveRoutingEnforcementModeView.enforce,
      optimizationEnabled: enabled,
      allowedPathCount: 1,
      directAllowed: true,
      proxyAllowed: false,
      connectionFallbackEnabled: false,
      maxParallelAttempts: 1,
    );

final _runtime = RuntimeConfigView(
  profileId: 'profile-a',
  stateVersion: CoreStateVersionView(
    lineage: 's1:11111111111111111111111111111111',
    generation: 7,
  ),
  runtimePolicy: _policy,
  routingPolicy: _bundle('smart-balanced-v1', 'balanced'),
  adaptiveRoutingPolicy: _adaptive(true),
  adaptiveRoutingMigration: AdaptiveRoutingMigrationPreviewView(
    state: AdaptiveRoutingMigrationStateView.notRequired,
    sourceModelVersion: 2,
    targetModelVersion: 2,
    currentCanonicalPolicySha256:
        'sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff',
    targetCanonicalPolicySha256:
        'sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff',
    behaviorEquivalent: true,
  ),
  availablePaths: [PathRefView(type: 'direct', name: '')],
  ruleOverlays: const [],
  decisionCache: const [],
  observations: const [],
  observationTotal: 0,
  metricSamples: const [],
  metricSampleTotal: 0,
);

final _customPolicy = _policy.copyWith(strategy: 'manual_order');

final _customRuntime = _runtime.copyWith(
  runtimePolicy: _customPolicy,
  routingPolicy: RoutingPolicyBundleView(
    profileId: 'profile-a',
    mode: RoutingPolicyModeView.custom,
    runtimePolicy: _customPolicy,
    dynamicRulesEnabled: true,
    policySha256:
        'sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
    resolvedProfileContentSha256: _profileHash,
    compatibility: RoutingPolicyCompatibilityView.applicable,
    issues: const [],
    migrationState: RoutingPolicyMigrationStateView.adopted,
  ),
);

final _runtimeWithoutRoutingPolicy = RuntimeConfigView.fromJson({
  'profile_id': 'profile-a',
  'state_version': const {
    'lineage': 's1:11111111111111111111111111111111',
    'generation': 7,
  },
  'runtime_policy': const {
    'enabled': true,
    'strategy': 'balanced',
    'candidate_paths': [
      {'type': 'direct'},
    ],
  },
  'available_paths': const [
    {'type': 'direct'},
  ],
});

TunnelStatusView _runningStatus() => TunnelStatusView(
      lifecycle: const TunnelLifecycleView(
        state: TunnelLifecycleStateView.running,
        session: TunnelSessionIdentityView.absent(),
        artifactApply: TunnelArtifactApplyView.notRequired(),
      ),
      runtime: TunnelRuntimeView(
        transition: const TunnelTransitionView(
          phase: TunnelTransitionPhaseView.idle,
        ),
        monitor: RuntimeMonitorStatusView(
          connectionState: RuntimeMonitorConnectionStateView.connected,
          adaptiveRoutePlanRefreshState:
              AdaptiveRoutePlanRefreshStateView.ready,
          adaptiveRoutePlan: AdaptiveRoutePlanStatusView(
            installed: true,
            profileId: 'profile-a',
            profileContentSha256: _profileHash,
            canonicalPolicySha256:
                'sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff',
            networkContextId: 'network:opaque',
            generation: 9,
            planCount: 1,
            droppedPlanCount: 0,
            primary: const AdaptiveRoutePathView(
              type: 'proxy_group',
              name: 'AUTO',
            ),
            secondary: const AdaptiveRoutePathView(type: 'direct', name: ''),
            confidenceBps: 8000,
            validUntilUnixMs: DateTime.now().millisecondsSinceEpoch + 60 * 1000,
            hedgeDelayMs: 350,
            eligibleCandidateCount: 2,
            constraintClass: AdaptiveRouteConstraintClassView.fallback,
            constraintSource: AdaptiveRouteConstraintSourceView.profileFallback,
            enforcementMode: AdaptiveRouteEnforcementModeView.enforce,
            reason: AdaptiveRoutePlanReasonView.highestWeightedScore,
          ),
        ),
      ),
    );

final _catalog = BuiltInPolicyCatalogView(
  profileId: 'profile-a',
  profileContentSha256: _profileHash,
  stateVersion: CoreStateVersionView(
    lineage: 's1:11111111111111111111111111111111',
    generation: 7,
  ),
  catalogSha256:
      'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
  policies: [
    BuiltInPolicyResolutionView(
      ref: const BuiltInPolicyRefView(id: 'smart-balanced-v1', version: 1),
      displayNameKey: 'policy.smart_balanced.name',
      descriptionKey: 'policy.smart_balanced.description',
      iconKey: 'sparkles',
      displayOrder: 1,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      resolved: _bundle('smart-balanced-v1', 'balanced'),
      issues: const [],
      requiresProxyPathSelection: false,
    ),
    BuiltInPolicyResolutionView(
      ref: const BuiltInPolicyRefView(id: 'stable-v1', version: 1),
      displayNameKey: 'policy.stable.name',
      descriptionKey: 'policy.stable.description',
      iconKey: 'stable',
      displayOrder: 2,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      resolved: _bundle('stable-v1', 'sticky'),
      issues: const [],
      requiresProxyPathSelection: false,
    ),
    BuiltInPolicyResolutionView(
      ref: const BuiltInPolicyRefView(id: 'proxy-first-v1', version: 1),
      displayNameKey: 'policy.proxy_first.name',
      descriptionKey: 'policy.proxy_first.description',
      iconKey: 'proxy_first',
      displayOrder: 3,
      compatibility: RoutingPolicyCompatibilityView.needsPathSelection,
      issues: const [
        RoutingPolicyIssueView(
          code: 'routing_policy.proxy_path_required',
          messageKey: 'policy.issue.proxy_path_required',
          field: 'selected_proxy_path',
        ),
      ],
      requiresProxyPathSelection: true,
    ),
  ],
);

BuiltInPolicyResolutionView _applicablePolicy(
  String id,
  String strategy,
  int displayOrder,
) =>
    BuiltInPolicyResolutionView(
      ref: BuiltInPolicyRefView(id: id, version: 1),
      displayNameKey: 'policy.$id.name',
      descriptionKey: 'policy.$id.description',
      iconKey: id,
      displayOrder: displayOrder,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      resolved: _bundle(id, strategy),
      issues: const [],
      requiresProxyPathSelection: false,
    );

final _fullCatalog = BuiltInPolicyCatalogView(
  profileId: 'profile-a',
  profileContentSha256: _profileHash,
  stateVersion: CoreStateVersionView(
    lineage: 's1:11111111111111111111111111111111',
    generation: 7,
  ),
  catalogSha256:
      'sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd',
  policies: [
    _applicablePolicy('smart-balanced-v1', 'balanced', 1),
    _applicablePolicy('low-latency-v1', 'latency_first', 2),
    _applicablePolicy('stable-v1', 'sticky', 3),
    _applicablePolicy('large-transfer-v1', 'bandwidth_first', 4),
    _applicablePolicy('direct-first-v1', 'manual_order', 5),
    _applicablePolicy('proxy-first-v1', 'manual_order', 6),
  ],
);
