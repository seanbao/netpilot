import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/advanced_workspace.dart';
import 'package:netpilot/widgets/tunnel_presentation.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  for (final state in [
    TunnelLifecycleStateView.running,
    TunnelLifecycleStateView.starting,
    TunnelLifecycleStateView.awaitingAuthorization,
  ]) {
    testWidgets('advanced workspace keeps ${state.name} escape without Profile',
        (tester) async {
      var stopCount = 0;
      await tester.pumpWidget(
        _app(
          AdvancedWorkspace(
            route: HomeRoute.advancedProfiles,
            profile: null,
            tunnelStatus: tunnelStatusFixture(state: state),
            busy: true,
            stopInProgress: false,
            failureResolutionInProgress: false,
            onSectionSelected: (_) {},
            onStartTunnel: () => fail('Start requires a hydrated Profile'),
            onRunSecondaryTunnelAction: () => stopCount += 1,
            child: const SizedBox(),
          ),
        ),
      );
      final escape = find.bySemanticsIdentifier(tunnelStopSemanticsIdentifier);
      expect(escape, findsOneWidget);
      await tester.tap(escape);
      expect(stopCount, 1);
      expect(find.bySemanticsIdentifier(tunnelStartSemanticsIdentifier),
          findsNothing);
    });
  }

  testWidgets('advanced workspace exposes four sections and one current child',
      (tester) async {
    var selectedSection = -1;
    await tester.pumpWidget(
      _app(
        AdvancedWorkspace(
          route: HomeRoute.advancedPolicy,
          profile: null,
          tunnelStatus: TunnelStatusView.stopped(),
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onSectionSelected: (index) => selectedSection = index,
          onStartTunnel: () {},
          onRunSecondaryTunnelAction: () {},
          child: const Text('policy-only-child'),
        ),
      ),
    );

    expect(find.text('policy-only-child'), findsOneWidget);
    expect(find.text('配置'), findsOneWidget);
    expect(find.text('策略'), findsOneWidget);
    expect(find.text('规则'), findsOneWidget);
    expect(find.text('诊断'), findsOneWidget);
    for (final identifier in [
      advancedProfilesSemanticsIdentifier,
      advancedPolicySemanticsIdentifier,
      advancedRulesSemanticsIdentifier,
      advancedDiagnosticsSemanticsIdentifier,
    ]) {
      final destination = find.bySemanticsIdentifier(identifier);
      expect(destination, findsOneWidget);
      expect(tester.widget<Semantics>(destination).properties.onTap, isNotNull);
    }
    expect(
      find.bySemanticsIdentifier(advancedConnectionBarSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(tunnelStartSemanticsIdentifier),
      findsOneWidget,
    );

    await tester.tap(find.text('规则'));
    expect(selectedSection, 2);
  });

  testWidgets(
      'advanced connection bar keeps only the outcome and action at 360px',
      (tester) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      _app(
        AdvancedWorkspace(
          route: HomeRoute.advancedProfiles,
          profile: ProfileView.fromJson({
            'id': 'profile-a',
            'source_name': 'profile-a-with-a-long-name.yaml',
            'config_hash': 'hash-a',
            'engine': 'mihomo',
          }),
          tunnelStatus: TunnelStatusView.stopped(),
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onSectionSelected: (_) {},
          onStartTunnel: () {},
          onRunSecondaryTunnelAction: () {},
          child: const Text('profiles-only-child'),
        ),
      ),
    );

    final bar =
        find.bySemanticsIdentifier(advancedConnectionBarSemanticsIdentifier);
    expect(
        find.descendant(of: bar, matching: find.text('已准备')), findsOneWidget);
    expect(
      find.descendant(
        of: bar,
        matching: find.text('profile-a-with-a-long-name.yaml'),
      ),
      findsNothing,
    );
    expect(
      find.descendant(of: bar, matching: find.textContaining('当前策略')),
      findsNothing,
    );
    expect(find.widgetWithText(FilledButton, '连接'), findsOneWidget);
    expect(tester.getRect(bar).height, lessThanOrEqualTo(76));
    expect(
      tester
          .getRect(
            find.bySemanticsIdentifier(advancedProfilesSemanticsIdentifier),
          )
          .top,
      lessThanOrEqualTo(100),
    );
  });

  testWidgets('advanced connection bar keeps Stop as an escape action',
      (tester) async {
    var stopCount = 0;
    final running = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      profileId: 'profile-a',
    );
    await tester.pumpWidget(
      _app(
        AdvancedWorkspace(
          route: HomeRoute.advancedDiagnostics,
          profile: ProfileView.fromJson({
            'id': 'profile-a',
            'source_name': 'profile-a.yaml',
            'config_hash': 'hash-a',
            'engine': 'mihomo',
          }),
          tunnelStatus: running,
          busy: true,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onSectionSelected: (_) {},
          onStartTunnel: () {},
          onRunSecondaryTunnelAction: () => stopCount += 1,
          child: const SizedBox(),
        ),
      ),
    );

    final stop = find.bySemanticsIdentifier(tunnelStopSemanticsIdentifier);
    expect(stop, findsOneWidget);
    expect(find.textContaining('当前策略'), findsNothing);
    await tester.tap(stop);
    expect(stopCount, 1);
  });

  testWidgets(
      'advanced navigation reveals the current section at 360px and 2x text',
      (tester) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          home: MediaQuery(
            data: const MediaQueryData(textScaler: TextScaler.linear(2)),
            child: Scaffold(
              body: AdvancedWorkspace(
                route: HomeRoute.advancedDiagnostics,
                profile: null,
                tunnelStatus: TunnelStatusView.stopped(),
                busy: false,
                stopInProgress: false,
                failureResolutionInProgress: false,
                onSectionSelected: (_) {},
                onStartTunnel: () {},
                onRunSecondaryTunnelAction: () {},
                child: const Text('diagnostics-only-child'),
              ),
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    final diagnostics =
        find.bySemanticsIdentifier(advancedDiagnosticsSemanticsIdentifier);
    expect(diagnostics, findsOneWidget);
    final rect = tester.getRect(diagnostics);
    expect(rect.left, greaterThanOrEqualTo(0));
    expect(rect.right, lessThanOrEqualTo(360));
    expect(find.text('diagnostics-only-child'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('advanced navigation shows all four sections at 360px by default',
      (tester) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      _app(
        AdvancedWorkspace(
          route: HomeRoute.advancedProfiles,
          profile: null,
          tunnelStatus: TunnelStatusView.stopped(),
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onSectionSelected: (_) {},
          onStartTunnel: () {},
          onRunSecondaryTunnelAction: () {},
          child: const Text('profiles-only-child'),
        ),
      ),
    );
    await tester.pumpAndSettle();

    for (final identifier in [
      advancedProfilesSemanticsIdentifier,
      advancedPolicySemanticsIdentifier,
      advancedRulesSemanticsIdentifier,
      advancedDiagnosticsSemanticsIdentifier,
    ]) {
      final rect = tester.getRect(find.bySemanticsIdentifier(identifier));
      expect(rect.left, greaterThanOrEqualTo(0));
      expect(rect.right, lessThanOrEqualTo(360));
    }
    final horizontal = find.byWidgetPredicate(
      (widget) =>
          widget is SingleChildScrollView &&
          widget.scrollDirection == Axis.horizontal,
    );
    expect(horizontal, findsOneWidget);
    expect(
      tester
          .state<ScrollableState>(
            find.descendant(
              of: horizontal,
              matching: find.byType(Scrollable),
            ),
          )
          .position
          .maxScrollExtent,
      0,
    );
    expect(tester.takeException(), isNull);
  });
}

Widget _app(Widget child) => AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(home: Scaffold(body: child)),
    );
