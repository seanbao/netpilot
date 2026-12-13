import 'dart:io';
import 'dart:ui' as ui;
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/config/config_widgets.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_screen.dart';
import 'package:netpilot/home/home_shell.dart';
import 'support/control_v1_test_support.dart';
import 'support/product_test_fonts.dart';

void main() {
  setUpAll(loadProductTestFonts);
  for (final language in AppLanguage.values) {
    testWidgets(
        'daily destinations and return preserve the task in ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(393, 873);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      MockBridge.reset();
      final bridge = testNetPilotBridge();
      await bridge.saveProfile(sampleConfig, sourceName: 'Daily.yaml');
      final controller = HomeController(bridge: bridge);
      if (Platform.environment['NETPILOT_NAVIGATION_PREVIEW'] != null) {
        await precacheReliefBackground(tester);
      }
      await tester.pumpWidget(AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          theme: NetPilotTheme.data(),
          builder: (context, child) => RepaintBoundary(
              key: const Key('daily-navigation-preview'), child: child!),
          home: HomeScreen(controllerFactory: () => controller),
        ),
      ));
      await tester.pumpAndSettle();
      final original = controller.contentController.text;
      final owner = controller.state.workspace.profile!.contentSha256;
      Future<void> tap(String identifier) async {
        await tester.tap(find.bySemanticsIdentifier(identifier));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
      }

      Future<void> openConfigEntry(String identifier) async {
        final entry = find.bySemanticsIdentifier(identifier);
        final scrollable = find
            .descendant(
                of: find.byKey(configPageScrollKey),
                matching: find.byType(Scrollable))
            .first;
        // Closing a preview can shorten the list above the restored offset.
        // Search from the beginning when the entry is outside the lazy viewport.
        if (entry.evaluate().isEmpty) {
          tester.state<ScrollableState>(scrollable).position.jumpTo(0);
          await tester.pumpAndSettle();
        }
        await tester.scrollUntilVisible(entry, 180, scrollable: scrollable);
        await tester.pumpAndSettle();
        await tap(identifier);
      }

      Future<void> capture(String name) async {
        final dir = Platform.environment['NETPILOT_NAVIGATION_PREVIEW'];
        if (dir == null) return;
        final boundary = tester.renderObject<RenderRepaintBoundary>(
            find.byKey(const Key('daily-navigation-preview')));
        await tester.runAsync(() async {
          final image = await boundary.toImage(pixelRatio: 2);
          final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
          final file = File('$dir/${language.name}-$name.png');
          await file.parent.create(recursive: true);
          await file.writeAsBytes(bytes!.buffer.asUint8List());
          image.dispose();
        });
      }

      final strings = AppStrings(language);
      await capture('home-stopped');
      await tap('netpilot.start_tunnel');
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.running);
      expect(find.text(strings.connectionRunning), findsOneWidget);
      await capture('home-running');
      await tap('netpilot.nav.activity');
      expect(find.text(strings.connectionRunning), findsOneWidget);
      expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
          findsOneWidget);
      await capture('access-running');
      await tap('netpilot.nav.profiles');
      expect(find.text(strings.connectionRunning), findsOneWidget);
      await capture('configuration-running');
      await tap('netpilot.stop_tunnel');
      // The mock publishes stopping before the next authoritative poll sees
      // stopped. Advance the normal polling clock without forcing controller state.
      for (var i = 0;
          i < 4 &&
              controller.state.tunnelStatus.lifecycle.state !=
                  TunnelLifecycleStateView.stopped;
          i++) {
        await tester.pump(const Duration(seconds: 1));
      }
      await tester.pumpAndSettle();
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.stopped);
      expect(controller.state.workspace.profile!.contentSha256, owner);
      expect(controller.contentController.text, original);
      await capture('configuration');
      await tap(configPreviewProfileArtifactSemanticsIdentifier);
      expect(
          find
              .bySemanticsIdentifier(configPreviewResultSemanticsIdentifier)
              .hitTestable(),
          findsOneWidget,
          reason:
              'The preview result must appear next to the action without scrolling');
      expect(controller.state.workspace.profile!.contentSha256, owner);
      expect(controller.contentController.text, original);
      await capture('preview-result');
      await tap(configSourcesSemanticsIdentifier);
      await capture('sources');
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(controller.state.workspace.profile!.contentSha256, owner);
      expect(controller.contentController.text, original);
      await openConfigEntry(configRoutingSemanticsIdentifier);
      expect(controller.state.route, HomeRoute.advancedPolicy);
      await capture('routing');
      await tap(homeBackSemanticsIdentifier);
      expect(controller.state.route, HomeRoute.advancedProfiles);

      // This is the actual shared editor controller; navigation must never
      // replace its draft with the saved source or submit it as a side effect.
      controller.contentController.text = '$original\n# unsaved daily draft\n';
      await tester.pumpAndSettle();
      await openConfigEntry(configRulesSemanticsIdentifier);
      expect(controller.state.route, HomeRoute.advancedRules);
      await capture('rules');
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(controller.state.route, HomeRoute.advancedProfiles);
      expect(controller.contentController.text,
          endsWith('# unsaved daily draft\n'));
      expect(controller.state.workspace.profile!.contentSha256, owner);

      await openConfigEntry(configRulesSemanticsIdentifier);
      await tap('netpilot.nav.profiles');
      expect(controller.state.route, HomeRoute.advancedProfiles);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(controller.state.route, HomeRoute.home);

      expect(find.bySemanticsIdentifier('netpilot.home.daily_routing'),
          findsOneWidget);
      expect(find.bySemanticsIdentifier('netpilot.home.policy.open'),
          findsNothing);
      await tap('netpilot.nav.profiles');
      await openConfigEntry(configRoutingSemanticsIdentifier);
      expect(controller.state.route, HomeRoute.advancedPolicy);
      expect(find.bySemanticsIdentifier('netpilot.home.policy.sheet'),
          findsNothing,
          reason: 'The configuration entry opens the shared settings page');
      // This development Host has no authoritative policy bundle or built-in
      // catalog. Real picker behavior is covered by the settings control tests
      // with an authoritative runtime fixture; navigation must not grant that
      // missing authority merely to make this legacy Host selectable.
      expect(controller.state.workspace.runtimeConfig!.routingPolicy, isNull);
      expect(find.text(strings.strategySyncRequired), findsOneWidget);
      final policyCard =
          find.bySemanticsIdentifier('netpilot.home.policy.open');
      expect(
          tester
              .widget<InkWell>(find
                  .descendant(of: policyCard, matching: find.byType(InkWell))
                  .first)
              .onTap,
          isNull);
      await tester.ensureVisible(policyCard);
      await tester.pumpAndSettle();
      expect(policyCard.hitTestable(), findsOneWidget);
      await tap('netpilot.home.policy.open');
      expect(find.bySemanticsIdentifier('netpilot.home.policy.sheet'),
          findsNothing,
          reason: 'Missing policy authority keeps preset selection closed');
      expect(controller.state.route, HomeRoute.advancedPolicy);
      expect(controller.contentController.text,
          endsWith('# unsaved daily draft\n'));
      await tap(homeBackSemanticsIdentifier);
      expect(controller.state.route, HomeRoute.advancedProfiles);
      await tap('netpilot.nav.activity');
      await tester.tap(find.byKey(const Key('target-open-diagnostics')));
      await tester.pumpAndSettle();
      expect(controller.state.route, HomeRoute.advancedDiagnostics);
      expect(find.bySemanticsIdentifier('netpilot.diagnostics.scroll'),
          findsOneWidget);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(controller.state.route, HomeRoute.activity);
      expect(controller.contentController.text,
          endsWith('# unsaved daily draft\n'));
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
}
