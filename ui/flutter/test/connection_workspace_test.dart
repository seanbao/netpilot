import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/design/experience_navigation.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/home/simple_home_page.dart';

import 'support/tunnel_status_fixtures.dart';
import 'support/product_test_fonts.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);
  for (final language in AppLanguage.values) {
    for (final size in [
      const Size(360, 640),
      const Size(393, 873),
      const Size(844, 390),
      const Size(1070, 760),
      const Size(1280, 800),
      const Size(980, 700),
      const Size(640, 360)
    ]) {
      for (final scale in [1.0, 1.3, 2.0]) {
        testWidgets(
            'connection escape remains visible ${language.name} '
            '${size.width}x${size.height} $scale', (tester) async {
          tester.view.physicalSize = size;
          tester.view.devicePixelRatio = 1;
          addTearDown(tester.view.resetPhysicalSize);
          addTearDown(tester.view.resetDevicePixelRatio);
          var stops = 0;
          HomeRoute? selected;
          await tester.pumpWidget(_surface(
            language: language,
            scale: scale,
            busy: true,
            onRoute: (value) => selected = value,
            child: _home(
              status: tunnelStatusFixture(
                state: TunnelLifecycleStateView.running,
                ingressActive: true,
                controlEndpointActive: true,
              ),
              busy: true,
              onStop: () => stops++,
            ),
          ));
          await tester.pump();

          if (scale == 2) {
            final directory =
                Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
            if (directory != null) {
              final boundary = tester.renderObject<RenderRepaintBoundary>(
                  find.byKey(const Key('workspace-preview')));
              await tester.runAsync(() async {
                final image = await boundary.toImage();
                final data =
                    await image.toByteData(format: ui.ImageByteFormat.png);
                await Directory(directory).create(recursive: true);
                await File(
                        '$directory/workspace-${language.name}-${size.width.toInt()}-2x.png')
                    .writeAsBytes(data!.buffer.asUint8List());
                image.dispose();
              });
            }
          }

          final stop =
              find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier);
          expect(
              tester
                  .getSize(find.byKey(const ValueKey('simple-home-page')))
                  .height,
              greaterThanOrEqualTo(64),
              reason: 'The pinned controls must leave readable scroll space');
          final before = tester.getRect(stop);
          expect(before.top, greaterThanOrEqualTo(0));
          expect(before.bottom, lessThanOrEqualTo(size.height));
          expect(before.height, greaterThanOrEqualTo(48));
          await tester.drag(find.byKey(const ValueKey('simple-home-page')),
              const Offset(0, -280));
          await tester.pump();
          expect(tester.getRect(stop), before);
          await tester.tap(stop);
          expect(stops, 1);

          for (final (identifier, target) in [
            (activityDestinationIdentifier, HomeRoute.activity),
            (profilesDestinationIdentifier, HomeRoute.advancedProfiles),
            (connectionDestinationIdentifier, HomeRoute.home),
          ]) {
            final destination = find.bySemanticsIdentifier(identifier);
            expect(
                tester.getSize(destination).height, greaterThanOrEqualTo(48));
            await tester.tap(destination);
            expect(selected, target);
          }
          expect(find.byType(LinearProgressIndicator), findsNothing);
          expect(tester.takeException(), isNull);
        });
      }
    }
  }

  testWidgets('first run import stays visible after scrolling at 2x',
      (tester) async {
    tester.view.physicalSize = const Size(360, 640);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    var imports = 0;
    await tester.pumpWidget(_surface(
      language: AppLanguage.zh,
      scale: 2,
      child:
          _home(status: TunnelStatusView.stopped(), onImport: () => imports++),
    ));
    final action = find
        .bySemanticsIdentifier(simpleHomePickProfileFileSemanticsIdentifier);
    final rect = tester.getRect(action);
    await tester.drag(
        find.byKey(const ValueKey('simple-home-page')), const Offset(0, -240));
    await tester.pump();
    expect(tester.getRect(action), rect);
    await tester.tap(action);
    expect(imports, 1);
    expect(find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
        findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('narrow Chinese home keeps the running label on one line at 2x',
      (tester) async {
    tester.view.physicalSize = const Size(320, 660);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(_surface(
      language: AppLanguage.zh,
      scale: 2,
      child: _home(
          status: tunnelStatusFixture(
        state: TunnelLifecycleStateView.running,
        ingressActive: true,
        controlEndpointActive: true,
      )),
    ));
    final label = const AppStrings(AppLanguage.zh).connectionRunning;
    final paragraph = tester.renderObject<RenderParagraph>(find.text(label));
    final boxes = paragraph.getBoxesForSelection(
      TextSelection(baseOffset: 0, extentOffset: label.length),
    );
    expect(boxes.map((box) => box.top).toSet(), hasLength(1));
    expect(
        find
            .bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier)
            .hitTestable(),
        findsOneWidget);
  });

  testWidgets('reduced motion updates live state and Stop immediately',
      (tester) async {
    var stops = 0;
    final connection = ValueNotifier(TunnelStatusView.stopped());
    addTearDown(connection.dispose);
    await tester.pumpWidget(_surface(
      language: AppLanguage.en,
      child: ValueListenableBuilder<TunnelStatusView>(
        valueListenable: connection,
        builder: (_, status, __) =>
            _home(status: status, onStop: () => stops++),
      ),
    ));
    await tester.pumpAndSettle();
    final status =
        find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier);
    final stoppedValue = tester.widget<Semantics>(status).properties.value;
    connection.value = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      ingressActive: true,
      controlEndpointActive: true,
    );
    await tester.pump();
    expect(tester.hasRunningAnimations, isFalse);
    expect(tester.widget<Semantics>(status).properties.liveRegion, isTrue);
    expect(
        tester.widget<Semantics>(status).properties.value, isNot(stoppedValue));
    await tester
        .tap(find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier));
    expect(stops, 1);
    expect(tester.takeException(), isNull);
  });

  test('action and semantic status tones have readable text contrast', () {
    final colors = NetPilotTheme.data().colorScheme;
    for (final (foreground, background) in [
      (colors.onSurface, colors.surface),
      (colors.onSurfaceVariant, colors.surfaceContainerLowest),
      (colors.onPrimary, colors.primary),
      (colors.primary, colors.primaryContainer),
      (ExperienceColors.positive, ExperienceColors.positiveSurface),
      (ExperienceColors.caution, ExperienceColors.cautionSurface),
      (colors.error, colors.errorContainer),
      (Colors.white, NetPilotTheme.brandDeep),
      (NetPilotTheme.graphMuted, NetPilotTheme.graphDeep),
    ]) {
      final a = foreground.computeLuminance();
      final b = background.computeLuminance();
      expect(((a > b ? a : b) + .05) / ((a < b ? a : b) + .05),
          greaterThanOrEqualTo(4.5));
    }
  });
}

Widget _surface({
  required AppLanguage language,
  required Widget child,
  double scale = 1,
  bool busy = false,
  ValueChanged<HomeRoute>? onRoute,
}) =>
    AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: RepaintBoundary(
          key: const Key('workspace-preview'),
          child: Builder(
              builder: (context) => MediaQuery(
                    data: MediaQuery.of(context).copyWith(
                        textScaler: TextScaler.linear(scale),
                        disableAnimations: true),
                    child: HomeShell(
                      route: HomeRoute.home,
                      page: child,
                      operation: busy
                          ? const UiOperationState.idle()
                              .begin(busyPhase: 'refresh')
                          : const UiOperationState.idle(),
                      onRouteSelected: onRoute ?? (_) {},
                      onPointerDown: () {},
                      onPointerUp: () {},
                      onPointerCancel: () {},
                    ),
                  )),
        ),
      ),
    );

Widget _home(
        {required TunnelStatusView status,
        bool busy = false,
        VoidCallback? onStop,
        VoidCallback? onImport}) =>
    SimpleHomePage(
      profile: null,
      profiles: const [],
      runtimeConfig: null,
      tunnelStatus: status,
      notificationPermission: null,
      busy: busy,
      stopInProgress: false,
      failureResolutionInProgress: false,
      onImport: onImport ?? () {},
      onSelectProfile: (_) {},
      onOpenPolicy: () {},
      onOpenProfiles: () {},
      onOpenDiagnostics: () {},
      onStart: () {},
      onStop: onStop ?? () {},
      onOpenSystemSettings: () {},
    );
