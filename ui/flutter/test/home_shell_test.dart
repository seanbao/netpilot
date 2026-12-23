import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_connection_controls.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/diagnostics/tunnel_status_refresh_coordinator.dart';
import 'package:netpilot/help/netpilot_help_center.dart';
import 'package:netpilot/home/advanced_workspace.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/design/experience_navigation.dart';

import 'support/control_v1_test_support.dart';
import 'support/tunnel_status_fixtures.dart';

void main() {
  for (final viewport in [const Size(320, 640), const Size(880, 620)]) {
    testWidgets(
        'operation errors close or expire without clearing replacements at $viewport',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = viewport;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final c = HomeController(bridge: testNetPilotBridge());
      Future<void> fail(String message) => c.runOperation(() async {
            throw StateError(message);
          });
      await fail("first");
      final original = c.state.operation.error!;
      await tester.pumpWidget(_wrap(
          language: AppLanguage.zh,
          child: ListenableBuilder(
              listenable: c,
              builder: (context, _) => HomeShell(
                  route: HomeRoute.home,
                  page: const SizedBox(),
                  operation: c.state.operation,
                  onDismissOperationError: c.dismissOperationError,
                  onRouteSelected: (_) {}))));
      expect(find.text('操作未完成，请重试。'), findsOneWidget);
      await tester.tap(find.byKey(const Key('dismiss-operation-error')));
      await tester.pumpAndSettle();
      expect(c.state.operation.error, isNull);
      await fail("second");
      await tester.pump(const Duration(seconds: 6));
      await fail("third");
      c.dismissOperationError(original);
      await tester.pump(const Duration(seconds: 3));
      expect(c.state.operation.error?.detail, contains('third'));
      await tester.pump(const Duration(seconds: 5));
      expect(c.state.operation.error, isNull);
      await fail("pending");
      await tester.pumpWidget(const SizedBox());
      c.dispose();
      await tester.pump(const Duration(seconds: 9));
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('access and profiles advance only the visible session clock',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(854, 604);
    addTearDown(tester.view.reset);
    MockBridge.reset();
    final bridge = _StatusBridge();
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'Daily.yaml');
    final controller = HomeController(
        bridge: bridge, tunnelSampleClock: tester.binding.clock.stopwatch());
    addTearDown(controller.dispose);
    await controller.start();
    final session = TunnelSessionCursorView(
        opaqueId: 'a' * 64, generation: 1, revision: 1, updatedAt: 1);
    var reads = 0;
    var millis = 101000;
    bridge.read = () async {
      reads++;
      return tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: saved.profileId,
          session: session,
          hostRuntimeActive: true,
          ingressActive: true,
          controlEndpointActive: true,
          nativeOwnerConfirmed: true,
          activeElapsedMs: millis);
    };
    await controller.syncTunnelStatus();
    controller.selectDestination(HomeRoute.activity);
    var builds = 0;
    await tester.pumpWidget(_wrap(
        language: AppLanguage.zh,
        child: ListenableBuilder(
            listenable: controller.presentationChanges,
            builder: (context, _) {
              builds++;
              return HomeShell(
                  route: controller.state.route,
                  page: const SizedBox.expand(),
                  operation: controller.state.operation,
                  hasProfile: true,
                  connectionIdentity: HomeConnectionIdentity(
                      controller: controller, onShowEvidence: () {}),
                  connectionAction: HomeConnectionControls(
                      controller: controller, actionOnly: true),
                  onRouteSelected: controller.selectDestination);
            })));
    expect(find.text('00:01:41'), findsOneWidget);
    final initialBuilds = builds;
    await tester.pump(const Duration(seconds: 4));
    expect(find.text('00:01:45'), findsOneWidget);
    expect(builds, initialBuilds);
    expect(reads, 1);
    controller.selectDestination(HomeRoute.advancedProfiles);
    await tester.pump();
    expect(find.text('00:01:45'), findsOneWidget);
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('00:01:46'), findsOneWidget);
    millis = 135000;
    await controller.syncTunnelStatus();
    await tester.pump();
    expect(find.text('00:02:15'), findsOneWidget);
    await tester.pump(const Duration(seconds: 2));
    expect(find.text('00:02:17'), findsOneWidget);
    expect(reads, 2);
    bridge.read = () async => throw StateError('status unavailable');
    await controller.syncTunnelStatus();
    await tester.pumpAndSettle();
    expect(find.textContaining(RegExp(r'\d+:\d\d:\d\d')), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'only the session duration follows counter reads and hides unconfirmed samples',
      (tester) async {
    MockBridge.reset();
    final bridge = _StatusBridge();
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'Daily.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final session = TunnelSessionCursorView(
        opaqueId: 'a' * 64, generation: 1, revision: 1, updatedAt: 1);
    Future<void> sample(int? elapsed, {String? profileId}) async {
      bridge.read = () async => tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
            profileId: profileId ?? saved.profileId,
            session: session,
            hostRuntimeActive: true,
            ingressActive: true,
            controlEndpointActive: true,
            nativeOwnerConfirmed: true,
            activeElapsedMs: elapsed,
          );
      await controller.syncTunnelStatus();
      await tester.pump();
    }

    await sample(1200);
    var builds = 0;
    await tester.pumpWidget(_wrap(
      language: AppLanguage.zh,
      child: ListenableBuilder(
        listenable: controller.presentationChanges,
        builder: (context, _) {
          builds++;
          return HomeShell(
            route: HomeRoute.home,
            page: const SizedBox.expand(),
            operation: controller.state.operation,
            hasProfile: true,
            connectionIdentity: HomeConnectionIdentity(
                controller: controller, onShowEvidence: () {}),
            connectionAction: HomeConnectionControls(
                controller: controller, actionOnly: true),
            onRouteSelected: (_) {},
          );
        },
      ),
    ));
    final clock = find.textContaining(RegExp(r'\d+:\d\d:\d\d'));
    expect(find.text('00:00:01'), findsOneWidget);
    final initial = builds;
    await sample(3723987);
    expect(find.text('01:02:03'), findsOneWidget);
    await tester.pump(const Duration(seconds: 4));
    expect(find.text('01:02:03'), findsOneWidget);
    await sample(null);
    expect(clock, findsNothing);
    await sample(-1);
    expect(clock, findsNothing);
    await sample(3728000);
    expect(find.text('01:02:08'), findsOneWidget);
    expect(builds, initial);

    bridge.read = () async => throw StateError('status unavailable');
    await controller.syncTunnelStatus();
    await tester.pumpAndSettle();
    expect(controller.state.tunnelStatusUnconfirmed, isTrue);
    expect(clock, findsNothing);
    await sample(3731000);
    expect(find.text('01:02:11'), findsOneWidget);
    await sample(3732000, profileId: 'another-profile');
    expect(clock, findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('folding preserves one independent status, action and navigation',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final profile =
        await bridge.saveProfile(sampleConfig, sourceName: 'Daily.yaml');
    MockBridge.startTunnelSnapshot(profile.profileId);
    final controller = HomeController(bridge: bridge);
    await controller.start();
    var opens = 0;
    await tester.pumpWidget(_wrap(
      language: AppLanguage.zh,
      child: HomeShell(
        route: HomeRoute.home,
        page: const SizedBox.expand(),
        operation: const UiOperationState.idle(),
        hasProfile: true,
        connectionIdentity: HomeConnectionIdentity(
            controller: controller, onShowEvidence: () => opens++),
        connectionAction:
            HomeConnectionControls(controller: controller, actionOnly: true),
        onRouteSelected: (_) {},
      ),
    ));
    final details = find.bySemanticsIdentifier('netpilot.home.status.explain');
    final stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
    final nav = find.byType(ExperienceNavigation);
    for (final size in [
      const Size(393, 873),
      const Size(780, 840),
      const Size(1140, 760),
      const Size(320, 760)
    ]) {
      tester.view.physicalSize = size;
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(find.text('VPN 已连接'), findsOneWidget);
      expect(find.text('Daily'), findsOneWidget);
      expect(find.text('00:00:01'), findsOneWidget);
      expect(find.text('NetPilot'), findsOneWidget);
      expect(stop.hitTestable(), findsOneWidget);
      expect(details.hitTestable(), findsOneWidget);
      expect(tester.getSize(stop).height, greaterThanOrEqualTo(48));
      expect(tester.getSize(details).height, greaterThanOrEqualTo(48));
      expect(tester.getRect(stop).overlaps(tester.getRect(details)), isFalse);
      final body =
          tester.getRect(find.byKey(const ValueKey('home-workspace-body')));
      expect(body.width, size.width);
      expect(tester.getRect(nav).center.dx, closeTo(size.width / 2, .1));
      if (size.width < 600) {
        expect(tester.getRect(nav).top, greaterThanOrEqualTo(body.bottom));
      } else {
        expect(tester.getRect(nav).bottom,
            lessThanOrEqualTo(tester.getRect(details).top));
      }
      await tester.tap(details);
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.running);
    }
    expect(opens, 4);
    await tester.pumpWidget(const SizedBox.shrink());
    controller.dispose();
  });

  testWidgets(
      'keyboard collapses mounted navigation and route chrome stays 52 pixels high',
      (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    Widget shell(HomeRoute route, double keyboard) => _wrap(
          language: AppLanguage.en,
          child: Builder(
              builder: (context) => MediaQuery(
                    data: MediaQuery.of(context).copyWith(
                        viewInsets: EdgeInsets.only(bottom: keyboard)),
                    child: HomeShell(
                        route: route,
                        page: const SizedBox(),
                        operation: const UiOperationState.idle(),
                        onRouteSelected: (_) {},
                        onBack: () {}),
                  )),
        );
    await tester.pumpWidget(shell(HomeRoute.home, 0));
    final navigation = find.byType(ExperienceNavigation);
    final element = tester.element(navigation);
    final accessSemantics = find.semantics.byPredicate(
        (node) => node.identifier == activityDestinationIdentifier);
    expect(accessSemantics, findsOneWidget);
    final dock =
        find.ancestor(of: navigation, matching: find.byType(AnimatedAlign));
    final height = tester.getSize(dock).height;
    expect(tester.getSize(find.byType(AppBar)).height, 52);
    await tester.pumpWidget(shell(HomeRoute.advancedDiagnostics, 260));
    await tester.pump(const Duration(milliseconds: 90));
    expect(tester.getSize(dock).height, inExclusiveRange(0, height));
    expect(tester.getSize(find.byType(AppBar)).height, 52);
    await tester.pumpAndSettle();
    expect(tester.getSize(dock).height, 0);
    expect(accessSemantics, findsNothing);
    await tester.pumpWidget(shell(HomeRoute.activity, 0));
    await tester.pumpAndSettle();
    expect(tester.element(navigation), same(element));
    expect(tester.getSize(dock).height, height);
  });

  testWidgets('navigation paints the new page once during its transition',
      (tester) async {
    var paints = 0;
    Widget shell(HomeRoute route) => _wrap(
          language: AppLanguage.en,
          child: HomeShell(
            route: route,
            page: CustomPaint(
                key: ValueKey(route), painter: _CountPaints(() => paints++)),
            operation: const UiOperationState.idle(),
            onRouteSelected: (_) {},
          ),
        );
    await tester.pumpWidget(shell(HomeRoute.home));
    await tester.pumpAndSettle();
    paints = 0;
    await tester.pumpWidget(shell(HomeRoute.activity));
    for (var frame = 0; frame < 8; frame++) {
      await tester.pump(const Duration(milliseconds: 16));
    }
    expect(paints, 1);
    await tester.pumpAndSettle();
    final page = find.byKey(const ValueKey(HomeRoute.activity));
    final fade = find.ancestor(of: page, matching: find.byType(FadeTransition));
    expect(tester.renderObject(page).parent,
        same(tester.renderObject(fade.first)));
  });

  testWidgets(
      'bottom marker retargets mid-flight and settles immediately with reduced motion',
      (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
    var route = HomeRoute.home;
    var presses = 0;
    await tester.pumpWidget(_wrap(
      language: AppLanguage.zh,
      child: StatefulBuilder(
          builder: (context, update) => HomeShell(
                route: route,
                page: Center(
                    child: TextButton(
                  key: const Key('current-page-action'),
                  onPressed: () => presses++,
                  child: Text(route.name),
                )),
                operation: const UiOperationState.idle(),
                onRouteSelected: (next) => update(() => route = next),
              )),
    ));
    final marker = find.byKey(const ValueKey('primary-destination-marker'));
    final home = find.bySemanticsIdentifier(connectionDestinationIdentifier);
    final activity = find.bySemanticsIdentifier(activityDestinationIdentifier);
    final profiles = find.bySemanticsIdentifier(profilesDestinationIdentifier);
    double position(Finder item) => tester.getCenter(item).dx;
    expect(position(marker), closeTo(position(home), .1));
    await tester.tap(profiles);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    final beforeRetarget = position(marker);
    expect(
        beforeRetarget, inExclusiveRange(position(home), position(profiles)));
    await tester.tap(activity);
    await tester.pump();
    expect(position(marker), closeTo(beforeRetarget, .1));
    await tester.tap(find.byKey(const Key('current-page-action')));
    expect(presses, 1);
    await tester.pumpAndSettle();
    expect(position(marker), closeTo(position(activity), .1));

    tester.platformDispatcher.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(disableAnimations: true);
    await tester.pump();
    await tester.tap(home);
    await tester.pump();
    expect(position(marker), closeTo(position(home), .1));
    expect(find.text(HomeRoute.home.name), findsOneWidget);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'advanced connection bar keeps stale status distinct ${language.name}',
        (tester) async {
      var stops = 0;
      final t = AppStrings(language);
      await tester.pumpWidget(_wrap(
          language: language,
          child: Scaffold(
              body: AdvancedWorkspace(
                  route: HomeRoute.advancedDiagnostics,
                  profile: null,
                  tunnelStatus: tunnelStatusFixture(
                      state: TunnelLifecycleStateView.running,
                      ingressActive: true,
                      controlEndpointActive: true),
                  statusReadUnconfirmed: true,
                  busy: true,
                  stopInProgress: false,
                  failureResolutionInProgress: false,
                  onStartTunnel: () => fail('stale read cannot start'),
                  onRunSecondaryTunnelAction: () => stops++,
                  child: const SizedBox()))));
      expect(find.text(t.connectionStatusUnconfirmed), findsOneWidget);
      expect(find.text(t.connectionRunning), findsNothing);
      expect(find.byIcon(Icons.check_circle_outline), findsNothing);
      await tester.tap(find.bySemanticsIdentifier('netpilot.stop_tunnel'));
      expect(stops, 1);
    });
    testWidgets(
        'stale established authority exposes explicit read-only recheck ${language.name}',
        (tester) async {
      var retries = 0;
      final t = AppStrings(language);
      await tester.pumpWidget(_wrap(
        language: language,
        child: HomeShell(
          route: HomeRoute.home,
          page: const SizedBox(),
          operation: const UiOperationState.idle().withTunnelReadWarning(
              const TunnelStatusReadWarning(generation: 7)),
          tunnelAuthorityState: TunnelAuthoritySyncState.ready,
          onRetryTunnelAuthority: () => retries++,
          onRouteSelected: (_) {},
        ),
      ));
      expect(find.text(t.tunnelStatusReadWarning), findsOneWidget);
      expect(find.text(t.tunnelAuthorityUnavailable), findsNothing);
      await tester
          .ensureVisible(find.byKey(const Key('tunnel-read-warning-recheck')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('tunnel-read-warning-recheck')));
      expect(retries, 1);
      expect(tester.takeException(), isNull);
    });
    testWidgets('detached Stop offers a status check ${language.name}',
        (tester) async {
      var reads = 0;
      final t = AppStrings(language);
      await tester.pumpWidget(_wrap(
        language: language,
        child: HomeShell(
          route: HomeRoute.home,
          page: const SizedBox(),
          operation: const UiOperationState.idle(),
          stopAwaitingConfirmation: true,
          onRetryTunnelAuthority: () => reads++,
          onRouteSelected: (_) {},
        ),
      ));
      expect(
          find.text(t.connectionStopAwaitingConfirmationBody), findsOneWidget);
      final recheck = find.text(t.recheckStatus);
      await tester.ensureVisible(recheck);
      await tester.tap(recheck);
      expect(reads, 1);
      expect(tester.takeException(), isNull);
    });
  }
  for (final language in AppLanguage.values) {
    for (final running in [true, false]) {
      testWidgets(
          'diagnostic ${running ? 'Stop' : 'Start'} stays at the same touch target '
          'when export feedback appears and expires ${language.name}',
          (tester) async {
        tester.view.physicalSize = const Size(360, 800);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        final semantics = tester.ensureSemantics();
        try {
          var starts = 0;
          var stops = 0;
          final profile = ProfileView(
            id: 'profile-a',
            sourceName: 'home.yaml',
            configHash: 'config',
            engine: 'mihomo',
            nodes: const [],
            proxyGroups: const [],
            rules: const [],
            warnings: const [],
          );
          final status = tunnelStatusFixture(
            state: running
                ? TunnelLifecycleStateView.running
                : TunnelLifecycleStateView.stopped,
            ingressActive: running,
            controlEndpointActive: running,
          );
          Future<void> showFeedback(bool visible) => tester.pumpWidget(_wrap(
                language: language,
                child: HomeShell(
                  route: HomeRoute.advancedDiagnostics,
                  operation: visible
                      ? const UiOperationState.idle().showNotice(
                          const UiMessage(UiMessageKind.diagnosticsExported))
                      : const UiOperationState.idle(),
                  onRouteSelected: (_) {},
                  page: AdvancedWorkspace(
                    route: HomeRoute.advancedDiagnostics,
                    profile: profile,
                    tunnelStatus: status,
                    busy: false,
                    stopInProgress: false,
                    failureResolutionInProgress: false,
                    onStartTunnel: () => starts++,
                    onRunSecondaryTunnelAction: () => stops++,
                    child: const SingleChildScrollView(
                      child: SizedBox(height: 1200, child: Text('Diagnostics')),
                    ),
                  ),
                ),
              ));
          final action = find.bySemanticsIdentifier(
              running ? 'netpilot.stop_tunnel' : 'netpilot.start_tunnel');
          final connectionStatus =
              find.bySemanticsIdentifier('netpilot.connection.status');

          await showFeedback(false);
          final actionBefore = tester.getRect(action);
          final statusBefore = tester.getRect(connectionStatus);
          final originalTouch = actionBefore.center;
          await tester.tapAt(originalTouch);

          await showFeedback(true);
          expect(find.text(AppStrings(language).diagnosticsExported),
              findsOneWidget);
          expect(tester.getRect(action), actionBefore);
          expect(tester.getRect(connectionStatus), statusBefore);
          final notice = tester.getSemantics(
              find.text(AppStrings(language).diagnosticsExported));
          expect(
              notice.getSemanticsData().flagsCollection.isLiveRegion, isTrue);
          await tester.tapAt(originalTouch);

          await showFeedback(false);
          expect(find.text(AppStrings(language).diagnosticsExported),
              findsNothing);
          expect(tester.getRect(action), actionBefore);
          expect(tester.getRect(connectionStatus), statusBefore);
          await tester.tapAt(originalTouch);
          expect(starts, running ? 0 : 3);
          expect(stops, running ? 3 : 0);
          expect(tester.takeException(), isNull);
        } finally {
          semantics.dispose();
        }
      });
    }
  }

  testWidgets('read warning remains separate from a true operation failure',
      (tester) async {
    final operation = const UiOperationState.idle()
        .showError(const UiMessage(UiMessageKind.profileTextRequired))
        .withTunnelReadWarning(const TunnelStatusReadWarning(generation: 8));
    await tester.pumpWidget(_wrap(
        language: AppLanguage.en,
        child: HomeShell(
          route: HomeRoute.home,
          page: const Text('last confirmed running display'),
          operation: operation,
          onRouteSelected: (_) {},
          onPointerDown: () {},
          onPointerUp: () {},
          onPointerCancel: () {},
        )));
    expect(find.textContaining('Connection status could not be read yet'),
        findsOneWidget);
    expect(find.textContaining('this does not mean the operation failed'),
        findsOneWidget);
    expect(find.textContaining('Choose a YAML file'), findsOneWidget);
    expect(find.text('last confirmed running display'), findsOneWidget);
    expect(find.bySemanticsIdentifier('netpilot.tunnel_status_read_warning'),
        findsOneWidget);
    expect(find.bySemanticsIdentifier(homeOperationErrorSemanticsIdentifier),
        findsOneWidget);
    expect(tester.takeException(), isNull);
  });
  testWidgets('HomeShell renders one page and three task destinations',
      (tester) async {
    var language = AppLanguage.zh;
    HomeRoute? selectedRoute;
    var pointerDown = 0;
    var pointerUp = 0;
    var pointerCancel = 0;

    Widget buildShell(HomeRoute route) => _wrap(
          language: language,
          onLanguageChanged: (next) => language = next,
          child: HomeShell(
            route: route,
            page: Text('page-${route.name}'),
            operation: const UiOperationState.idle(),
            onRouteSelected: (route) => selectedRoute = route,
            onPointerDown: () => pointerDown += 1,
            onPointerUp: () => pointerUp += 1,
            onPointerCancel: () => pointerCancel += 1,
          ),
        );

    await tester.pumpWidget(buildShell(HomeRoute.home));

    expect(find.text('NetPilot'), findsOneWidget);
    expect(find.text('预览版'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(homePreviewBadgeSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.byIcon(Icons.settings_outlined), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(homeHelpSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('连接'), findsOneWidget);
    expect(find.text('访问'), findsOneWidget);
    expect(find.text('控制'), findsNothing);
    expect(find.text('规则'), findsNothing);
    expect(find.text('系统诊断'), findsNothing);
    expect(find.text('配置'), findsOneWidget);
    expect(find.text('page-home'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(homePrimaryHomeSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(profilesDestinationIdentifier),
      findsOneWidget,
    );
    expect(find.byIcon(Icons.arrow_back), findsNothing);

    await tester.tap(find.bySemanticsIdentifier(homeHelpSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(
      find.bySemanticsIdentifier(netPilotHelpCenterSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('使用帮助'), findsOneWidget);
    expect(find.textContaining('在「配置」添加 Clash/Mihomo YAML'), findsOneWidget);
    expect(find.textContaining('只有明确授权的规则、目标或策略组'), findsNothing);
    expect(find.textContaining('跨组与直连/代理互切需独立授权'), findsNothing);
    expect(find.textContaining('所有普通规则的新连接都可参与选路'), findsNothing);
    await tester.ensureVisible(find.text('YAML 与 NetPilot 选路'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('YAML 与 NetPilot 选路').hitTestable());
    await tester.pumpAndSettle();
    expect(find.textContaining('原配置默认决定出口'), findsOneWidget);
    expect(find.textContaining('只有明确授权的规则、目标或策略组'), findsOneWidget);
    expect(find.textContaining('跨组与直连/代理互切需独立授权'), findsOneWidget);
    expect(find.textContaining('拒绝、固定路径和本地访问边界始终有效'), findsOneWidget);
    expect(find.textContaining('所有普通规则的新连接都可参与选路'), findsNothing);
    await tester.tap(
      find.bySemanticsIdentifier(netPilotHelpCenterCloseSemanticsIdentifier),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byIcon(Icons.settings_outlined));
    await tester.pumpAndSettle();
    expect(find.text('设置'), findsOneWidget);
    expect(find.text('数据与隐私'), findsOneWidget);
    expect(find.text('了解本地存储、远程访问与导出边界'), findsOneWidget);
    expect(
      find.textContaining('配置、规则和运行记录默认写入 App 私有存储'),
      findsNothing,
    );
    await tester.tap(find.text('数据与隐私'));
    await tester.pumpAndSettle();
    expect(
      find.textContaining('配置、规则和运行记录默认写入 App 私有存储'),
      findsOneWidget,
    );
    expect(find.text('关于 NetPilot'), findsOneWidget);
    await tester.ensureVisible(find.text('关于 NetPilot'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('关于 NetPilot'));
    await tester.pumpAndSettle();
    expect(find.textContaining('NetPilot 不提供节点、订阅市场或代理服务'), findsOneWidget);
    expect(find.textContaining('测试覆盖仍不全面'), findsOneWidget);
    expect(find.textContaining('让所有网络请求走最合适的路径'), findsOneWidget);
    expect(find.textContaining('获得最好的网络体验'), findsOneWidget);
    expect(find.text('开源许可证'), findsOneWidget);
    expect(find.textContaining('GPL-3.0-only'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(appSettingsLicensesSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('版本信息暂不可用'), findsOneWidget);
    final closeSettings =
        find.bySemanticsIdentifier(appSettingsCloseSemanticsIdentifier);
    await tester.ensureVisible(closeSettings);
    await tester.pumpAndSettle();
    await tester.tap(closeSettings);
    await tester.pumpAndSettle();
    await tester.tap(find.bySemanticsIdentifier(profilesDestinationIdentifier));
    expect(selectedRoute, HomeRoute.advancedProfiles);
    expect(pointerDown, greaterThan(0));
    expect(pointerUp, greaterThan(0));

    await tester.pumpWidget(buildShell(HomeRoute.advancedPolicy));
    expect(find.text('page-advancedPolicy'), findsOneWidget);
    expect(find.byIcon(Icons.arrow_back), findsNothing);

    await tester.tap(find.byIcon(Icons.settings_outlined));
    await tester.pumpAndSettle();
    await tester.tap(find.text('English'));
    expect(language, AppLanguage.en);
    await tester.tap(find.byTooltip('关闭设置'));
    await tester.pumpAndSettle();
    await tester.pumpWidget(buildShell(HomeRoute.advancedPolicy));
    expect(find.text('Smart routing'), findsOneWidget);
    expect(find.text('Connect'), findsOneWidget);
    expect(find.text('Setup'), findsOneWidget);

    final gesture = await tester.startGesture(const Offset(20, 20));
    await gesture.cancel();
    await tester.pump();
    expect(pointerCancel, greaterThan(0));
  });

  testWidgets('all setup and diagnostic routes select their parent destination',
      (tester) async {
    for (final route in HomeRoute.values) {
      HomeRoute? selected;
      await tester.pumpWidget(_wrap(
          language: AppLanguage.zh,
          child: ExperienceNavigation(
              route: route, onSelected: (r) => selected = r)));
      final expected = switch (route) {
        HomeRoute.home => connectionDestinationIdentifier,
        HomeRoute.activity ||
        HomeRoute.advancedDiagnostics =>
          activityDestinationIdentifier,
        _ => profilesDestinationIdentifier,
      };
      for (final identifier in [
        connectionDestinationIdentifier,
        activityDestinationIdentifier,
        profilesDestinationIdentifier
      ]) {
        final destination = find.bySemanticsIdentifier(identifier);
        expect(destination, findsOneWidget);
        expect(tester.widget<Semantics>(destination).properties.selected,
            identifier == expected);
      }
      await tester
          .tap(find.bySemanticsIdentifier(profilesDestinationIdentifier));
      expect(selected, HomeRoute.advancedProfiles,
          reason: 'Setup always opens its root, including from a child page');
    }
  });

  testWidgets('secondary page has a titled, explicit back action',
      (tester) async {
    var backs = 0;
    await tester.pumpWidget(_wrap(
      language: AppLanguage.zh,
      child: HomeShell(
        route: HomeRoute.advancedRules,
        page: const Text('rules body'),
        operation: const UiOperationState.idle(),
        onRouteSelected: (_) {},
        onBack: () => backs++,
        onPointerDown: () {},
        onPointerUp: () {},
        onPointerCancel: () {},
      ),
    ));
    expect(find.text('覆盖规则'), findsOneWidget);
    await tester.tap(find.bySemanticsIdentifier(homeBackSemanticsIdentifier));
    expect(backs, 1);
  });

  testWidgets('HomeShell renders localized operation banners and progress',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        language: AppLanguage.zh,
        child: HomeShell(
          route: HomeRoute.home,
          page: const SizedBox(),
          operation: const UiOperationState.idle()
              .begin(busyPhase: 'probe')
              .showNotice(const UiMessage(UiMessageKind.routingReloaded)),
          onRouteSelected: (_) {},
          onPointerDown: () {},
          onPointerUp: () {},
          onPointerCancel: () {},
        ),
      ),
    );

    expect(find.text('运行配置已更新，将用于后续新连接'), findsOneWidget);
    expect(find.byType(LinearProgressIndicator), findsOneWidget);
  });

  testWidgets('HomeShell settings show the authoritative app version',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        language: AppLanguage.zh,
        child: HomeShell(
          route: HomeRoute.home,
          page: const SizedBox(),
          operation: const UiOperationState.idle(),
          appDiagnostics: const HostApplicationDiagnosticsView(
            versionName: '0.1.1',
            versionCode: 2,
          ),
          onRouteSelected: (_) {},
          onPointerDown: () {},
          onPointerUp: () {},
          onPointerCancel: () {},
        ),
      ),
    );

    await tester.tap(find.byIcon(Icons.settings_outlined));
    await tester.pumpAndSettle();

    expect(find.text('版本信息：0.1.1 (2)'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier('netpilot.settings.privacy'),
      findsOneWidget,
    );
  });

  for (final language in AppLanguage.values) {
    testWidgets('Settings shows a direct diagnostics shortcut ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final t = AppStrings(language);
      var diagnosticsOpens = 0;
      await tester.pumpWidget(_wrap(
        language: language,
        child: MediaQuery(
          data: const MediaQueryData(textScaler: TextScaler.linear(2)),
          child: HomeShell(
            route: HomeRoute.home,
            page: const SizedBox(),
            operation: const UiOperationState.idle(),
            onRouteSelected: (_) =>
                fail('Settings must not select a primary destination'),
            onOpenDiagnostics: () => diagnosticsOpens++,
          ),
        ),
      ));

      final shortcut = find
          .bySemanticsIdentifier(appSettingsOpenDiagnosticsSemanticsIdentifier);
      Future<void> openSettings() async {
        await tester
            .tap(find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier));
        await tester.pumpAndSettle();
        final scroll = find.descendant(
            of: find.byType(AppSettingsSheet),
            matching: find.byType(Scrollable));
        await tester.scrollUntilVisible(shortcut, 140, scrollable: scroll);
        await tester.pumpAndSettle();
        expect(find.text(t.diagnostics).hitTestable(), findsOneWidget);
        expect(find.byTooltip(t.closeSettings).hitTestable(), findsOneWidget);
      }

      await openSettings();
      expect(diagnosticsOpens, 0);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(find.byType(AppSettingsSheet), findsNothing);
      expect(diagnosticsOpens, 0);

      await openSettings();
      await tester.tap(shortcut.hitTestable());
      await tester.pumpAndSettle();
      expect(find.byType(AppSettingsSheet), findsOneWidget);
      expect(diagnosticsOpens, 1);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('Settings stays scrollable at compact width and 2x text', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      _wrap(
        language: AppLanguage.zh,
        child: const MediaQuery(
          data: MediaQueryData(textScaler: TextScaler.linear(2)),
          child: AppSettingsSheet(
            appDiagnostics: HostApplicationDiagnosticsView(
              versionName: '0.1.1',
              versionCode: 2002,
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('设置'), findsOneWidget);
    expect(tester.takeException(), isNull);
    final about = find.text('关于 NetPilot');
    await tester.scrollUntilVisible(
      about,
      180,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
    expect(about, findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Home help and settings remain usable at compact 2x text', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(320, 640);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      _wrap(
        language: AppLanguage.zh,
        child: MediaQuery(
          data: const MediaQueryData(textScaler: TextScaler.linear(2)),
          child: HomeShell(
            route: HomeRoute.home,
            page: const SizedBox(),
            operation: const UiOperationState.idle(),
            onRouteSelected: (_) {},
            onPointerDown: () {},
            onPointerUp: () {},
            onPointerCancel: () {},
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(
      find.bySemanticsIdentifier(homeHelpSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier),
      findsOneWidget,
    );
    expect(tester.takeException(), isNull);

    await tester.tap(find.bySemanticsIdentifier(homeHelpSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(find.text('使用帮助'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('HomeShell gives error banner precedence over notice',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        language: AppLanguage.en,
        child: HomeShell(
          route: HomeRoute.home,
          page: const SizedBox(),
          operation: const UiOperationState.idle().showError(
            const UiMessage(UiMessageKind.profileTextRequired),
          ),
          onRouteSelected: (_) {},
          onPointerDown: () {},
          onPointerUp: () {},
          onPointerCancel: () {},
        ),
      ),
    );

    expect(find.textContaining('Choose a YAML file'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(homeOperationErrorSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.byType(LinearProgressIndicator), findsNothing);
  });

  testWidgets('HomeShell keeps a critical error fully visible at 2x text',
      (tester) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    const message = '操作未完成，NetPilot 未将其视为成功。请重试；若仍失败，请导出诊断日志。';

    await tester.pumpWidget(
      _wrap(
        language: AppLanguage.zh,
        child: MediaQuery(
          data: const MediaQueryData(textScaler: TextScaler.linear(2)),
          child: HomeShell(
            route: HomeRoute.home,
            page: const SizedBox(),
            operation: const UiOperationState.idle()
                .showError(UiMessage.text(message)),
            onRouteSelected: (_) {},
            onPointerDown: () {},
            onPointerUp: () {},
            onPointerCancel: () {},
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    final viewport = tester.getRect(
      find.byKey(const Key('home-status-notices')),
    );
    final messageBounds = tester.getRect(find.text(message));
    expect(messageBounds.top, greaterThanOrEqualTo(viewport.top));
    expect(messageBounds.bottom, lessThanOrEqualTo(viewport.bottom));
    expect(tester.takeException(), isNull);
  });

  for (final size in [const Size(320, 640), const Size(360, 800)]) {
    for (final language in AppLanguage.values) {
      testWidgets(
          'HomeShell keeps error, recovery and primary action reachable at 2x on $size ${language.name}',
          (tester) async {
        tester.view.physicalSize = size;
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        final t = AppStrings(language);
        var retries = 0;
        var primaryActions = 0;

        await tester.pumpWidget(_wrap(
          language: language,
          child: MediaQuery(
            data: const MediaQueryData(textScaler: TextScaler.linear(2)),
            child: HomeShell(
              route: HomeRoute.home,
              pendingTargetOperation: const SizedBox(
                  height: 88, child: Center(child: Text('Pending target'))),
              page: Column(children: [
                TextButton(
                  key: const Key('primary-connection-action'),
                  onPressed: () => primaryActions++,
                  child: Text(t.startVpn),
                ),
                const Expanded(child: SizedBox()),
              ]),
              operation: const UiOperationState.idle()
                  .showError(UiMessage.text(t.operationFailedWithDiagnostics)),
              tunnelAuthorityState: TunnelAuthoritySyncState.failed,
              onRetryTunnelAuthority: () => retries++,
              onRouteSelected: (_) {},
              onPointerDown: () {},
              onPointerUp: () {},
              onPointerCancel: () {},
            ),
          ),
        ));
        await tester.pumpAndSettle();

        final viewport =
            tester.getRect(find.byKey(const Key('home-status-notices')));
        final error = find.text(t.operationFailedWithDiagnostics);
        final authority = find.text(t.tunnelAuthorityUnavailable);
        expect(
            tester.getRect(error).top, lessThan(tester.getRect(authority).top));
        expect(tester.getRect(error).top, lessThan(viewport.bottom));
        expect(find.byKey(const Key('primary-connection-action')).hitTestable(),
            findsOneWidget);
        await tester.tap(find.byKey(const Key('primary-connection-action')));
        expect(primaryActions, 1);

        await tester.scrollUntilVisible(
          find.text(t.retry),
          80,
          scrollable: find.descendant(
            of: find.byKey(const Key('home-status-notices')),
            matching: find.byType(Scrollable),
          ),
        );
        await tester.pumpAndSettle();
        await tester.tap(find.text(t.retry));
        expect(retries, 1);
        expect(tester.takeException(), isNull);
      });
    }
  }

  testWidgets('HomeShell exposes unknown and failed tunnel authority',
      (tester) async {
    var retries = 0;
    Future<void> pump(TunnelAuthoritySyncState authorityState) {
      return tester.pumpWidget(
        _wrap(
          language: AppLanguage.zh,
          child: HomeShell(
            route: HomeRoute.home,
            page: const SizedBox(),
            operation: const UiOperationState.idle(),
            tunnelAuthorityState: authorityState,
            onRetryTunnelAuthority: () => retries += 1,
            onRouteSelected: (_) {},
            onPointerDown: () {},
            onPointerUp: () {},
            onPointerCancel: () {},
          ),
        ),
      );
    }

    await pump(TunnelAuthoritySyncState.unknown);
    expect(find.textContaining('正在向 Android 确认 VPN 当前状态'), findsOneWidget);

    await pump(TunnelAuthoritySyncState.failed);
    expect(find.textContaining('无法确认 VPN 当前状态'), findsOneWidget);
    expect(find.text('重试'), findsOneWidget);
    await tester.tap(find.text('重试'));
    expect(retries, 1);
  });
}

class _StatusBridge extends NetPilotBridge {
  _StatusBridge()
      : super(
            controlV1Client: testMockControlV1Client(),
            inlineProfileSourceName: 'test-inline');

  Future<TunnelStatusView> Function()? read;

  @override
  Future<TunnelStatusView> tunnelStatus() =>
      read?.call() ?? super.tunnelStatus();
}

class _CountPaints extends CustomPainter {
  _CountPaints(this.record);
  final VoidCallback record;

  @override
  void paint(Canvas canvas, Size size) => record();

  @override
  bool shouldRepaint(_CountPaints oldDelegate) => false;
}

Widget _wrap({
  required AppLanguage language,
  ValueChanged<AppLanguage>? onLanguageChanged,
  required Widget child,
}) {
  return AppStringsScope(
    language: language,
    onLanguageChanged: onLanguageChanged ?? (_) {},
    child: MaterialApp(
      theme: NetPilotTheme.data(),
      themeMode: ThemeMode.light,
      home: child,
    ),
  );
}
