import 'dart:ui' as ui;
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/design/connection_controls.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  for (final language in AppLanguage.values) {
    testWidgets(
        'stale status keeps exact Stop without a healthy claim ${language.name}',
        (tester) async {
      var stopped = false;
      await _mount(tester,
          language: language,
          statusReadUnconfirmed: true,
          onStop: () => stopped = true);
      expect(find.text(AppStrings(language).connectionStatusUnconfirmed),
          findsOneWidget);
      expect(find.text(AppStrings(language).connectionRunning), findsNothing);
      expect(find.byIcon(Icons.check_circle_rounded), findsNothing);
      expect(find.byIcon(Icons.help_outline_rounded), findsOneWidget);
      await tester.tap(find.bySemanticsIdentifier('netpilot.stop_tunnel'));
      expect(stopped, isTrue);
      await _mount(tester, language: language);
      expect(find.byIcon(Icons.check_circle_rounded), findsOneWidget);
      expect(find.text(AppStrings(language).connectionStatusUnconfirmed),
          findsNothing);
    });
  }
  for (final language in AppLanguage.values) {
    for (final (ingress, control) in [
      (false, true),
      (null, true),
      (true, false),
      (true, null),
    ]) {
      testWidgets(
          'unready running session stays actionable without healthy state '
          '${language.name} $ingress $control', (tester) async {
        var stopped = false;
        await _mount(tester,
            language: language,
            status: tunnelStatusFixture(
                state: TunnelLifecycleStateView.running,
                ingressActive: ingress,
                controlEndpointActive: control),
            onStop: () => stopped = true);
        expect(find.text(AppStrings(language).connectionNeedsAttention),
            findsOneWidget);
        expect(find.byIcon(Icons.check_circle_rounded), findsNothing);
        expect(find.byIcon(Icons.error_rounded), findsOneWidget);
        final status = find.bySemanticsIdentifier('netpilot.connection.status');
        expect(tester.getSemantics(status).label,
            AppStrings(language).connectionNeedsAttention);
        await tester.tap(find.bySemanticsIdentifier('netpilot.stop_tunnel'));
        expect(stopped, isTrue);
        expect(tester.takeException(), isNull);
      });
    }
  }
  for (final language in AppLanguage.values) {
    testWidgets(
        'compact controls name local Start preparation ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      await _mount(tester,
          language: language,
          startInProgress: true,
          profile: _profile,
          status: TunnelStatusView.stopped());
      expect(find.text(t.preparingConnection), findsNWidgets(2));
      expect(find.text(t.connectionStopped), findsNothing);
      expect(find.bySemanticsIdentifier('netpilot.stop_tunnel'), findsNothing);
      expect(tester.widget<FilledButton>(find.byType(FilledButton)).onPressed,
          isNull);
      expect(tester.takeException(), isNull);
    });
  }

  for (final language in AppLanguage.values) {
    testWidgets(
        'compact controls keep a visible status beside the action ${language.name}',
        (tester) async {
      await _mount(tester, language: language);
      final status = find.bySemanticsIdentifier('netpilot.connection.status');
      final action = find.bySemanticsIdentifier('netpilot.stop_tunnel');
      expect(status.hitTestable(), findsOneWidget);
      expect(action.hitTestable(), findsOneWidget);
      expect(tester.getRect(action).left,
          greaterThan(tester.getRect(status).right));
      expect(tester.getSize(action).width, lessThan(200));
      expect(tester.getSize(action).height, greaterThanOrEqualTo(48));
      final style =
          tester.widget<OutlinedButton>(find.byType(OutlinedButton)).style!;
      expect(style.backgroundColor?.resolve({}), NetPilotTheme.obsidian);
      expect(style.foregroundColor?.resolve({}), Colors.white);
      expect(style.side?.resolve({}), BorderSide.none);
      expect(tester.takeException(), isNull);
    });
  }

  for (final width in [320.0, 360.0]) {
    testWidgets('large English Stop preserves modal body space at $width',
        (tester) async {
      var stopped = false;
      final semantics = tester.ensureSemantics();
      try {
        await _mount(tester,
            language: AppLanguage.en,
            width: width,
            scale: 2,
            onStop: () => stopped = true);
        expect(find.text('Stop'), findsOneWidget);
        expect(find.byTooltip('Disconnect'), findsOneWidget);
        expect(find.text('Running'), findsOneWidget);
        expect(
            tester
                .getSemantics(
                    find.bySemanticsIdentifier('netpilot.connection.status'))
                .label,
            'VPN connected');
        final action = find.bySemanticsIdentifier('netpilot.stop_tunnel');
        final actionNode = tester.getSemantics(action);
        expect(actionNode.label, contains('Disconnect'));
        expect(actionNode.getSemanticsData().hasAction(ui.SemanticsAction.tap),
            isTrue);
        expect(
            tester
                .getSize(find.bySemanticsIdentifier(
                    connectionControlsSemanticsIdentifier))
                .height,
            lessThanOrEqualTo(80));
        expect(tester.getSize(action).height, greaterThanOrEqualTo(48));
        tester.binding.renderViews.first.owner!.semanticsOwner!
            .performAction(actionNode.id, ui.SemanticsAction.tap);
        expect(stopped, isTrue);
        expect(tester.takeException(), isNull);
      } finally {
        semantics.dispose();
      }
    });
  }

  testWidgets(
      'pending Stop does not allow duplicate submission from compact controls',
      (tester) async {
    var stopped = false;
    await _mount(tester,
        language: AppLanguage.en,
        scale: 2,
        stopInProgress: true,
        onStop: () => stopped = true);
    final actionNode =
        tester.getSemantics(find.bySemanticsIdentifier('netpilot.stop_tunnel'));
    expect(actionNode.getSemanticsData().hasAction(ui.SemanticsAction.tap),
        isFalse);
    final button = tester.widget<OutlinedButton>(find.byType(OutlinedButton));
    expect(button.onPressed, isNull);
    await tester.tap(find.bySemanticsIdentifier('netpilot.stop_tunnel'));
    expect(stopped, isFalse);
  });
}

Future<void> _mount(WidgetTester tester,
    {required AppLanguage language,
    double width = 360,
    double scale = 1,
    bool startInProgress = false,
    bool stopInProgress = false,
    bool statusReadUnconfirmed = false,
    ProfileView? profile,
    TunnelStatusView? status,
    VoidCallback? onStop}) async {
  tester.view.physicalSize = Size(width, 640);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: Scaffold(
              body: MediaQuery(
                  data: MediaQueryData(textScaler: TextScaler.linear(scale)),
                  child: Align(
                      alignment: Alignment.topCenter,
                      child: ConnectionControlBar(
                          compact: true,
                          profile: profile,
                          tunnelStatus: status ??
                              tunnelStatusFixture(
                                  state: TunnelLifecycleStateView.running,
                                  ingressActive: true,
                                  controlEndpointActive: true),
                          busy: true,
                          startInProgress: startInProgress,
                          statusReadUnconfirmed: statusReadUnconfirmed,
                          stopInProgress: stopInProgress,
                          failureResolutionInProgress: false,
                          onStartTunnel: () {},
                          onRunSecondaryTunnelAction: onStop ?? () {})))))));
  await tester.pumpAndSettle();
}

final _profile = ProfileView(
  id: 'profile-a',
  sourceName: 'home.yaml',
  configHash: 'config',
  engine: 'mihomo',
  nodes: const [],
  proxyGroups: const [],
  rules: const [],
  warnings: const [],
);
