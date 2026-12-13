import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/path_diagnostics_panel.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  testWidgets('Go submits only an enabled probe and busy probes show progress',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(360, 640);
    tester.platformDispatcher.textScaleFactorTestValue = 1.3;
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    final controller = TextEditingController();
    addTearDown(controller.dispose);
    final submitted = <String>[];
    Widget panel({required bool busy, required bool running}) =>
        _wrap(PathDiagnosticsPanel(
          profile: _profile(),
          busy: busy,
          tunnelStatus: tunnelStatusFixture(
              state: running
                  ? TunnelLifecycleStateView.running
                  : TunnelLifecycleStateView.stopped,
              controlEndpointActive: running),
          hostDiagnostics: null,
          probeUrlController: controller,
          result: null,
          onProbe: () => submitted.add(controller.text),
          onStartTunnel: () => fail('Keyboard submit started the tunnel'),
          onStopTunnel: () {},
          exportingDiagnostics: false,
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ));

    final field = find.byType(TextField);
    const url = 'https://probe.example/path';
    await tester.pumpWidget(panel(busy: false, running: true));
    await tester.ensureVisible(field);
    await tester.enterText(field, url);
    await tester.pumpAndSettle();
    expect(find.textContaining('仅用于手动探测'), findsOneWidget);
    expect(tester.widget<TextField>(field).textInputAction, TextInputAction.go);
    await tester.testTextInput.receiveAction(TextInputAction.go);
    expect(submitted, [url]);

    await tester.enterText(field, 'wrong://missing');
    await tester.pumpAndSettle();
    expect(find.textContaining('HTTP 或 HTTPS'), findsOneWidget);
    final invalidButton = find.ancestor(
        of: find.text('探测路径'), matching: find.bySubtype<FilledButton>());
    expect(tester.widget<FilledButton>(invalidButton).onPressed, isNull);
    await tester.testTextInput.receiveAction(TextInputAction.go);
    expect(submitted, [url]);
    for (final port in [0, 65536]) {
      await tester.enterText(field, 'https://probe.example:$port/path');
      await tester.pumpAndSettle();
      expect(find.textContaining('65535'), findsOneWidget);
      expect(tester.widget<FilledButton>(invalidButton).onPressed, isNull);
      await tester.testTextInput.receiveAction(TextInputAction.go);
      expect(submitted, [url]);
    }
    await tester.enterText(field, 'https://[2001:db8::1]:65535/path');
    await tester.pumpAndSettle();
    expect(tester.widget<FilledButton>(invalidButton).onPressed, isNotNull);
    await tester.enterText(field, url);
    await tester.pumpWidget(panel(busy: true, running: true));
    final button = find.ancestor(
        of: find.text('探测路径'), matching: find.bySubtype<FilledButton>());
    final spinner = find.descendant(
        of: button, matching: find.byType(CircularProgressIndicator));
    expect(tester.getSize(spinner), const Size.square(18));
    expect(tester.widget<FilledButton>(button).onPressed, isNull);
    tester.widget<TextField>(field).onSubmitted!(url);
    await tester.pumpWidget(panel(busy: false, running: false));
    await tester.showKeyboard(field);
    await tester.testTextInput.receiveAction(TextInputAction.go);
    expect(submitted, [url]);
    expect(tester.takeException(), isNull);
  });

  testWidgets('path measurements keep their animation across a reordered read',
      (tester) async {
    final controller = TextEditingController(text: 'https://example.com');
    addTearDown(controller.dispose);
    Widget panel(PathProbeResultView result) => _wrap(PathDiagnosticsPanel(
          profile: _profile(),
          busy: false,
          tunnelStatus: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
            controlEndpointActive: true,
          ),
          hostDiagnostics: null,
          probeUrlController: controller,
          result: result,
          onProbe: () {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          exportingDiagnostics: false,
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ));
    final measurement =
        find.byKey(const ValueKey(('proxy_group:Proxy', 'Proxy')));
    final bar = find.descendant(
      of: measurement,
      matching: find.byType(TweenAnimationBuilder<double>),
    );
    await tester.pumpWidget(panel(_probeResult()));
    await tester.pumpAndSettle();
    final element = tester.element(bar);
    final fill =
        find.descendant(of: bar, matching: find.byType(FractionallySizedBox));
    final widthFactor = tester.widget<FractionallySizedBox>(fill).widthFactor;
    expect(widthFactor, 1);
    final settledHeight =
        tester.getSize(find.byType(PathDiagnosticsPanel)).height;
    await tester.pumpWidget(panel(_probeResult(reversed: true)));
    expect(tester.element(bar), same(element));
    expect(tester.widget<FractionallySizedBox>(fill).widthFactor, widthFactor);
    await tester.pumpAndSettle();
    expect(tester.getSize(find.byType(PathDiagnosticsPanel)).height,
        closeTo(settledHeight, 0.001));
  });

  testWidgets('PathDiagnosticsPanel renders running probe results and presets',
      (tester) async {
    final controller =
        TextEditingController(text: 'https://cp.cloudflare.com/generate_204');
    var probeCount = 0;
    var exportCount = 0;

    await tester.pumpWidget(
      _wrap(
        PathDiagnosticsPanel(
          profile: _profile(),
          busy: false,
          tunnelStatus: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
            controlHost: '127.0.0.1',
            controlPort: 39100,
            controlEndpointActive: true,
          ),
          hostDiagnostics: null,
          probeUrlController: controller,
          result: _probeResult(),
          onProbe: () => probeCount++,
          onStartTunnel: () {},
          onStopTunnel: () {},
          exportingDiagnostics: false,
          onExportDiagnostics: () => exportCount++,
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    expect(find.text('路径诊断'), findsOneWidget);
    expect(find.text('探测路径'), findsOneWidget);
    expect(find.text('https://www.google.com'), findsOneWidget);
    expect(find.text('期望状态码: 200-599'), findsOneWidget);
    expect(find.text('已写入样本: 2'), findsOneWidget);
    expect(find.text('运行配置已更新，将用于后续新连接'), findsOneWidget);
    expect(find.text('路径来源: 运行策略'), findsOneWidget);
    expect(find.text('DIRECT'), findsOneWidget);
    expect(find.text('Proxy'), findsWidgets);
    expect(find.text('188 ms'), findsOneWidget);
    expect(find.text('探测超时'), findsOneWidget);

    final changed = find.byKey(const Key('probe-previous-target'));
    final restore = find.byKey(const Key('probe-restore-address'));
    expect(changed, findsOneWidget);
    await tester.ensureVisible(restore);
    await tester.tap(restore);
    await tester.pumpAndSettle();
    expect(controller.text, 'https://www.google.com');
    expect(changed, findsNothing);
    expect(probeCount, 0);
    await tester.tap(find.text('示例站点'));
    await tester.pumpAndSettle();
    expect(controller.text, 'https://example.com');
    expect(changed, findsOneWidget);

    await tester.ensureVisible(find.text('探测路径'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('探测路径'));
    expect(probeCount, 1);

    await tester.tap(find.text('导出诊断'));
    expect(exportCount, 1);

    controller.dispose();
  });

  testWidgets('PathDiagnosticsPanel renders startup attention when not running',
      (tester) async {
    final controller = TextEditingController(text: 'https://www.baidu.com');
    var stopCount = 0;

    await tester.pumpWidget(
      _wrap(
        PathDiagnosticsPanel(
          profile: _profile(),
          busy: false,
          tunnelStatus: tunnelStatusFixture(
            state: TunnelLifecycleStateView.awaitingAuthorization,
            hostRuntimeActive: true,
            transitionPhase: TunnelTransitionPhaseView.awaitingAuthorization,
            transitionElapsedMs: 2000,
            transitionTimeoutMs: 10000,
          ),
          hostDiagnostics: null,
          probeUrlController: controller,
          result: null,
          onProbe: () {},
          onStartTunnel: () {},
          onStopTunnel: () => stopCount++,
          exportingDiagnostics: false,
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    expect(find.text('取消连接'), findsOneWidget);
    expect(find.text('等待系统确认'), findsNWidgets(2));
    expect(find.text('启动状态'), findsOneWidget);
    expect(find.textContaining('Android 正在请求系统 VPN 确认'), findsOneWidget);
    expect(find.text('启动 VPN 后可用'), findsOneWidget);

    await tester.tap(find.text('取消连接'));
    expect(stopCount, 1);

    controller.dispose();
  });

  testWidgets('PathDiagnosticsPanel can defer export to its parent overview',
      (tester) async {
    final controller = TextEditingController(text: 'https://example.com');

    await tester.pumpWidget(
      _wrap(
        PathDiagnosticsPanel(
          profile: _profile(),
          busy: false,
          tunnelStatus: tunnelStatusFixture(
            state: TunnelLifecycleStateView.failed,
            message: 'start failed',
          ),
          hostDiagnostics: null,
          probeUrlController: controller,
          result: null,
          onProbe: () {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          exportingDiagnostics: false,
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
          showExportAction: false,
        ),
      ),
    );

    expect(find.text('路径诊断'), findsOneWidget);
    expect(find.text('重新检查状态'), findsOneWidget);
    expect(find.text('导出诊断'), findsNothing);
    controller.dispose();
  });

  testWidgets('PathDiagnosticsPanel warns about truncated successful results',
      (tester) async {
    final controller = TextEditingController(text: 'https://www.google.com');

    await tester.pumpWidget(
      _wrap(
        PathDiagnosticsPanel(
          profile: _profile(),
          busy: false,
          tunnelStatus: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
            controlHost: '127.0.0.1',
            controlPort: 39100,
            controlEndpointActive: true,
          ),
          hostDiagnostics: null,
          probeUrlController: controller,
          result: _truncatedSuccessfulProbeResult(),
          onProbe: () {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          exportingDiagnostics: false,
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    expect(
      find.text('已探测 1/2 条候选路径，其中 1 条通过；未探测路径的结果未知。'),
      findsOneWidget,
    );
    expect(find.byIcon(Icons.warning_amber_outlined), findsWidgets);

    controller.dispose();
  });

  testWidgets('PathDiagnosticsPanel exposes failed tunnel status recheck',
      (tester) async {
    final controller = TextEditingController(text: 'https://www.baidu.com');
    var resolved = false;

    await tester.pumpWidget(
      _wrap(
        PathDiagnosticsPanel(
          profile: _profile(),
          busy: true,
          tunnelStatus: tunnelStatusFixture(
            state: TunnelLifecycleStateView.failed,
            message: 'start failed',
          ),
          hostDiagnostics: null,
          probeUrlController: controller,
          result: null,
          onProbe: () {},
          onStartTunnel: () {},
          onStopTunnel: () => resolved = true,
          exportingDiagnostics: false,
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    final recheck = find.widgetWithText(OutlinedButton, '重新检查状态');
    expect(recheck, findsOneWidget);
    expect(tester.widget<OutlinedButton>(recheck).onPressed, isNotNull);

    await tester.tap(recheck);
    await tester.pump();

    expect(resolved, isTrue);
    controller.dispose();
  });
}

Widget _wrap(Widget child) {
  return AppStringsScope(
    language: AppLanguage.zh,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      home: Scaffold(body: SingleChildScrollView(child: child)),
    ),
  );
}

ProfileView _profile() {
  return ProfileView.fromJson({
    'id': 'profile_123',
    'source_name': 'home.yaml',
    'engine': 'mihomo',
  });
}

PathProbeResultView _probeResult({bool reversed = false}) {
  final rows = [
    {
      'path': {'type': 'direct'},
      'tag': 'direct',
      'ok': false,
      'error': 'timeout',
    },
    {
      'path': {'type': 'proxy_group', 'name': 'Proxy'},
      'tag': 'Proxy',
      'ok': true,
      'delay_ms': 188,
    },
  ];
  return PathProbeResultView.fromJson({
    'url': 'https://www.google.com',
    'expected': '200-599',
    'path_source': 'runtime_policy',
    'record_samples': true,
    'samples_recorded': true,
    'sample_count': 2,
    'cache_updated': true,
    'reload_requested': true,
    'results': reversed ? rows.reversed.toList() : rows,
  });
}

PathProbeResultView _truncatedSuccessfulProbeResult() {
  return PathProbeResultView.fromJson({
    'url': 'https://www.google.com',
    'expected': '200-599',
    'path_source': 'runtime_policy',
    'record_samples': true,
    'samples_recorded': true,
    'sample_count': 1,
    'path_count_total': 2,
    'max_paths': 1,
    'paths_truncated': true,
    'results': [
      {
        'path': {'type': 'proxy_group', 'name': 'Proxy'},
        'tag': 'Proxy',
        'ok': true,
        'delay_ms': 188,
      },
    ],
  });
}
