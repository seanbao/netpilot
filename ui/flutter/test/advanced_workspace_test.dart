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
          onStartTunnel: () {},
          onRunSecondaryTunnelAction: () {},
          child: const Text('profiles-only-child'),
        ),
      ),
    );

    final bar =
        find.bySemanticsIdentifier(advancedConnectionBarSemanticsIdentifier);
    expect(
        find.descendant(of: bar, matching: find.text('尚未连接')), findsOneWidget);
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
    expect(find.text('profiles-only-child'), findsOneWidget);
    expect(find.bySemanticsIdentifier(advancedPolicySemanticsIdentifier),
        findsNothing);
    expect(tester.takeException(), isNull);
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
}

Widget _app(Widget child) => AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(home: Scaffold(body: child)),
    );
