import 'support/target_address_finder.dart';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/activity/target_verification_page.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/target_verification_models.dart';
import 'package:netpilot/design/connection_controls.dart';

import 'support/product_test_fonts.dart';
import 'support/target_evidence_fixtures.dart';
import 'support/tunnel_status_fixtures.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);

  for (final size in const [Size(360, 780), Size(814, 898)]) {
    testWidgets(
        'no configuration offers setup and diagnostics without unusable record controls at $size',
        (tester) async {
      _size(tester, size);
      var config = 0, diagnostics = 0;
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: Scaffold(
                  body: TargetEvidencePage(
                      profile: null,
                      client: null,
                      inlineDetails: true,
                      connectionControlsBuilder: (_,
                              {required compact,
                              required localOperationInProgress}) =>
                          const SizedBox.shrink(),
                      onOpenDiagnostics: () => diagnostics++,
                      onOpenConfiguration: () => config++)))));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('target-list-refresh')), findsNothing);
      expect(find.text('按目标合并显示'), findsNothing);
      expect(find.text('先选择配置'), findsOneWidget);
      await tester.tap(find.text('查看配置').hitTestable());
      await tester
          .tap(find.byKey(const Key('target-open-diagnostics')).hitTestable());
      expect((config, diagnostics), (1, 1));
      expect(tester.takeException(), isNull);
    });
  }
  for (final language in AppLanguage.values) {
    for (final scale in [1.0, 2.0]) {
      testWidgets(
          'initial empty records stay concise and actionable ${language.name} $scale',
          (tester) async {
        _size(tester, Size(scale == 1 ? 393 : 360, scale == 1 ? 873 : 640));
        await precacheReliefBackground(tester);
        final client = TargetEvidenceFixtureClient()
          ..firstList =
              targetFixturePage(items: [], scopeStatus: 'uninitialized');
        final verification = _VerificationClient();
        var diagnostics = 0;
        await tester.pumpWidget(_app(client,
            language: language,
            scale: scale,
            tunnel: TunnelStatusView.stopped(),
            verification: verification,
            onDiagnostics: () => diagnostics++));
        await tester.pumpAndSettle();
        expect(
            find.byKey(const Key('target-list-initial-empty')), findsOneWidget);
        expect(find.byKey(const Key('target-scope-message')), findsNothing);
        expect(find.byKey(const Key('target-list-count')), findsNothing);
        expect(find.byType(TextField).hitTestable(), findsOneWidget);
        expect(find.byType(FilterChip), findsNothing);
        expect(find.byKey(const Key('target-list-empty')), findsNothing);
        expect(
            find.text(language == AppLanguage.zh
                ? '连接后查看记录'
                : 'Connect to see records'),
            findsOneWidget);
        expect(
            find.textContaining(language == AppLanguage.zh
                ? '连接后访问网站或应用'
                : 'Connect and use a website or app'),
            findsOneWidget);
        await _preview(tester, 'empty-${language.name}-${scale}x');
        if (scale == 1) {
          await expectLater(
              find.byKey(const Key('target-empty-preview')),
              matchesGoldenFile(
                  'goldens/target_records_empty_${language.name}.png'));
        }
        final diagnostic = find.byKey(const Key('target-open-diagnostics'));
        await tester.ensureVisible(diagnostic);
        await tester.pumpAndSettle();
        await _preview(tester, 'empty-actions-${language.name}-${scale}x');
        await tester.tap(diagnostic);
        expect(diagnostics, 1);
        final verify = find.byKey(const Key('target-open-verification'));
        await tester.ensureVisible(verify);
        await tester.pumpAndSettle();
        await tester.tap(verify);
        await tester.pumpAndSettle();
        expect(find.byType(TargetVerificationPage), findsOneWidget);
        expect(verification.reads, 0,
            reason: 'Opening the form must not start a verification request');
        expect(tester.takeException(), isNull);
      });
    }
  }

  for (final state in <TunnelLifecycleStateView?>[
    null,
    TunnelLifecycleStateView.running,
    TunnelLifecycleStateView.starting,
    TunnelLifecycleStateView.stopping,
    TunnelLifecycleStateView.failed,
  ]) {
    testWidgets('uninitialized records do not infer disconnected from $state',
        (tester) async {
      final client = TargetEvidenceFixtureClient()
        ..firstList =
            targetFixturePage(items: [], scopeStatus: 'uninitialized');
      await tester.pumpWidget(_app(client,
          tunnel: state == null ? null : tunnelStatusFixture(state: state)));
      await tester.pumpAndSettle();
      expect(find.text('Connect to see records'), findsNothing);
      final title = switch (state) {
        TunnelLifecycleStateView.starting ||
        TunnelLifecycleStateView.stopping =>
          'Waiting for the connection state',
        TunnelLifecycleStateView.failed => 'Check the connection state',
        _ => 'No access records yet',
      };
      expect(find.text(title), findsOneWidget);
      expect(find.byKey(const Key('target-open-diagnostics')), findsOneWidget);
    });
  }

  for (final scope in [
    'retained',
    'network_changed',
    'stale_configuration',
    'disabled'
  ]) {
    testWidgets('empty $scope scope keeps its boundary and reload action',
        (tester) async {
      final client = TargetEvidenceFixtureClient()
        ..firstList = targetFixturePage(items: [], scopeStatus: scope);
      await tester.pumpWidget(_app(client));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('target-list-initial-empty')), findsNothing);
      expect(find.byKey(const Key('target-scope-message')), findsOneWidget);
      final title = switch (scope) {
        'network_changed' => 'Network scope changed',
        'stale_configuration' => 'Records belong to an earlier configuration',
        'disabled' => 'Target fallback is off',
        _ => 'Retained target records',
      };
      expect(find.text(title), findsOneWidget);
      expect(find.byType(TextField).hitTestable(), findsOneWidget);
      expect(find.byType(FilterChip), findsNothing);
      await tester.tap(find.byKey(const Key('target-list-refresh')));
      await tester.pumpAndSettle();
      expect(client.listReads, 2);
    });
  }

  testWidgets(
      'failed refresh replaces initial empty guidance and retry can recover',
      (tester) async {
    final client = TargetEvidenceFixtureClient()
      ..firstList = targetFixturePage(items: [], scopeStatus: 'uninitialized');
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    client.listError = StateError('read unavailable');
    await tester.tap(find.byKey(const Key('target-list-refresh')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);
    expect(find.byType(TextField).hitTestable(), findsOneWidget);
    expect(find.byKey(const Key('target-list-initial-empty')), findsNothing);
    expect(find.byKey(const Key('target-list-empty')), findsNothing);
    expect(find.byKey(const Key('target-scope-message')), findsNothing);
    client.listError = null;
    await tester.tap(find.byKey(const Key('target-list-refresh')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('target-list-error')), findsNothing);
    expect(find.byKey(const Key('target-list-initial-empty')), findsOneWidget);
    expect(client.listReads, 3);
  });

  testWidgets(
      'verified current network with no records never implies healthy access',
      (tester) async {
    final client = TargetEvidenceFixtureClient()
      ..firstList = targetFixturePage(items: [], scopeStatus: 'current');
    await tester.pumpWidget(_app(client,
        tunnel: tunnelStatusFixture(state: TunnelLifecycleStateView.running)));
    await tester.pumpAndSettle();
    expect(find.text('No access records yet'), findsOneWidget);
    expect(find.textContaining('Reload after browsing or check an address'),
        findsOneWidget);
    expect(find.byKey(const Key('target-scope-message')), findsNothing);
  });

  for (final limit in ['capacity', 'history', 'raw']) {
    testWidgets(
        'empty $limit retention warning is not hidden by initial guidance',
        (tester) async {
      final client = TargetEvidenceFixtureClient()
        ..firstList = targetFixturePage(
            items: [],
            scopeStatus: 'current',
            retention: TargetRetentionView(
                targetLimit: 256,
                targetPathLimit: 256,
                eventsPerTargetPathLimit: 8,
                rawEventLimit: 128,
                capacitySaturated: limit == 'capacity',
                historyTrimmed: limit == 'history',
                rawRetentionSaturated: limit == 'raw',
                retainedScopeOnly: true));
      await tester.pumpWidget(_app(client));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('target-list-initial-empty')), findsNothing);
      expect(find.textContaining('Records may be incomplete'), findsOneWidget);
      await tester.tap(find.byKey(const Key('target-scope-message')));
      await tester.pumpAndSettle();
      expect(find.textContaining('This is not a complete access history.'),
          findsOneWidget);
    });
  }

  testWidgets(
      'search and protocol filters stay available when loaded records do not match',
      (tester) async {
    final client = TargetEvidenceFixtureClient();
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final search = find.byKey(const ValueKey('target-search-profile-a'));
    await tester.ensureVisible(search);
    await tester.enterText(search, 'absent.example');
    await tester.pumpAndSettle();
    final empty = find.byKey(const Key('target-list-empty'));
    await tester.ensureVisible(empty);
    await tester.pumpAndSettle();
    expect(find.text('No matching targets in loaded records'), findsOneWidget);
    expect(find.byKey(const Key('target-reset-browse')), findsOneWidget);
    expect(find.byKey(const Key('target-list-initial-empty')), findsNothing);
    await tester.ensureVisible(search);
    await tester.enterText(search, '');
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.byKey(const Key('target-list-filters')));
    await tester.tap(find.byKey(const Key('target-list-filters')));
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.text('UDP'));
    await tester.tap(find.text('UDP'));
    await tester.pumpAndSettle();
    expect(find.text('No matching targets in loaded records'), findsOneWidget);
    await tester.tap(find.text('All protocols'));
    await tester.pumpAndSettle();
    expect(targetAddressFinder('example.test:443'), findsOneWidget);
    expect(client.listReads, 1);
  });

  testWidgets('a VPN graph link preserves UDP even without a matching record',
      (tester) async {
    const destination = TargetIdentityView(
        kind: 'domain',
        value: 'resolver.example',
        port: 53,
        protocol: 'udp',
        family: 'any');
    final client = TargetEvidenceFixtureClient()
      ..firstList = targetFixturePage(items: [], scopeStatus: 'current');
    final verification = _VerificationClient();
    await tester.pumpWidget(_app(client,
        verification: verification, initialFocusedTarget: destination));
    await tester.pumpAndSettle();
    final verify = find.byKey(const Key('target-check-search'));
    await tester.ensureVisible(verify);
    await tester.tap(verify);
    await tester.pumpAndSettle();
    final page = tester
        .widget<TargetVerificationPage>(find.byType(TargetVerificationPage));
    expect(page.initialTarget, destination);
    expect(verification.reads, 0);
  });

  testWidgets(
      'a pasted address can still be checked after a records read error',
      (tester) async {
    final client = TargetEvidenceFixtureClient()
      ..listError = StateError('read unavailable');
    final verification = _VerificationClient();
    await tester.pumpWidget(_app(client, verification: verification));
    await tester.pumpAndSettle();
    const address = 'example.test:8443';
    await tester.enterText(
        find.byKey(const ValueKey('target-search-profile-a')), address);
    await tester.pumpAndSettle();
    final verify = find.byKey(const Key('target-check-search'));
    await tester.ensureVisible(verify);
    await tester.tap(verify);
    await tester.pumpAndSettle();
    final page = tester
        .widget<TargetVerificationPage>(find.byType(TargetVerificationPage));
    expect(page.initialAddress, address);
    expect(verification.reads, 0);
  });
}

Widget _app(
  TargetEvidenceFixtureClient client, {
  AppLanguage language = AppLanguage.en,
  double scale = 1,
  TunnelStatusView? tunnel,
  TargetVerificationClientPort? verification,
  VoidCallback? onDiagnostics,
  TargetIdentityView? initialFocusedTarget,
}) {
  Widget controls(BuildContext context,
          {required bool localOperationInProgress, required bool compact}) =>
      ConnectionControlBar(
          compact: compact,
          profile: client.profile,
          tunnelStatus: tunnel ?? TunnelStatusView.stopped(),
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onStartTunnel: () {},
          onRunSecondaryTunnelAction: () {});
  return AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        builder: (context, child) => MediaQuery(
            data: MediaQuery.of(context)
                .copyWith(textScaler: TextScaler.linear(scale)),
            child: child!),
        home: Scaffold(
            body: RepaintBoundary(
                key: const Key('target-empty-preview'),
                child: ColoredBox(
                    color: NetPilotTheme.canvas,
                    child: ConnectionPageBody(
                      controlsBuilder: controls,
                      localOperationInProgress: false,
                      child: TargetEvidencePage(
                          client: client,
                          profile: client.profile,
                          tunnelStatus: tunnel,
                          initialFocusedTarget: initialFocusedTarget,
                          initialSearch: initialFocusedTarget == null
                              ? ''
                              : '${initialFocusedTarget.value}:${initialFocusedTarget.port}',
                          targetOperations: client.targetOperations,
                          verificationClient: verification,
                          connectionControlsBuilder: controls,
                          onOpenDiagnostics: onDiagnostics ?? () {},
                          onOpenConfiguration: () {}),
                    )))),
      ));
}

void _size(WidgetTester tester, Size size) {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

Future<void> _preview(WidgetTester tester, String name) async {
  final dir = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
  if (dir == null) return;
  final boundary = tester.renderObject<RenderRepaintBoundary>(
      find.byKey(const Key('target-empty-preview')));
  await tester.runAsync(() async {
    final image = await boundary.toImage();
    final data = await image.toByteData(format: ui.ImageByteFormat.png);
    await Directory(dir).create(recursive: true);
    await File('$dir/$name.png').writeAsBytes(data!.buffer.asUint8List());
    image.dispose();
  });
  await tester.pumpAndSettle();
}

class _VerificationClient extends Fake implements TargetVerificationClientPort {
  int reads = 0;
  @override
  Future<TargetVerificationContextView> context(String profileId) async {
    reads++;
    throw StateError('No verification context in this rendering fixture');
  }
}
