import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/widgets/presentation.dart';

void main() {
  testWidgets('Metric and status banner render provided text', (tester) async {
    await tester.pumpWidget(
      _wrap(
        const Column(
          children: [
            Metric(label: 'Latency', value: '123 ms'),
            StatusBanner(message: 'Ready'),
            StatusBanner(message: 'Failed', isError: true),
          ],
        ),
      ),
    );

    expect(find.text('Latency'), findsOneWidget);
    expect(find.text('123 ms'), findsOneWidget);
    expect(find.text('Ready'), findsOneWidget);
    expect(find.text('Failed'), findsOneWidget);
  });

  testWidgets('WarningList limits visible warnings', (tester) async {
    await tester.pumpWidget(
      _wrap(
        WarningList(
          title: 'Warnings',
          warnings: List.generate(8, (index) => 'warning-$index'),
        ),
      ),
    );

    expect(find.text('Warnings'), findsOneWidget);
    expect(find.text('warning-0'), findsOneWidget);
    expect(find.text('warning-5'), findsOneWidget);
    expect(find.text('warning-6'), findsNothing);
  });

  testWidgets('NodeList renders imported node summaries', (tester) async {
    await tester.pumpWidget(
      _wrap(
        NodeList(
          nodes: [
            NodeView.fromJson({
              'display_name': 'node-a',
              'type': 'vless',
              'endpoint_hash': 'hash-a',
            }),
          ],
        ),
      ),
    );

    expect(find.text('节点列表'), findsOneWidget);
    expect(find.text('node-a'), findsOneWidget);
    expect(find.text('vless · hash-a'), findsOneWidget);
  });

  testWidgets('ProfileArtifactPreviewPanel truncates large configs', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        ProfileArtifactPreviewPanel(config: List.filled(1300, 'x').join()),
      ),
    );

    expect(find.textContaining('...'), findsOneWidget);
  });

  testWidgets('CompiledExecutionSummaryPanel renders typed Mihomo summary',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        const CompiledExecutionSummaryPanel(
          summary: MihomoExecutionSummaryView(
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
            routeRuleCount: 5,
            proxyCount: 2,
            proxyGroupCount: 1,
            firstMatchRuleTarget: 'DIRECT',
          ),
        ),
      ),
    );

    expect(find.text('执行预览'), findsOneWidget);
    expect(find.text('TUN 执行模式'), findsOneWidget);
    expect(find.text('Host 外部 FD'), findsOneWidget);
    expect(find.text('Mihomo 配置内置 TUN'), findsOneWidget);
    expect(find.text('Host 自动路由'), findsOneWidget);
    expect(find.text('Host 严格路由'), findsOneWidget);
    expect(find.text('Mihomo 自动路由'), findsOneWidget);
    expect(find.text('Mihomo 严格路由'), findsOneWidget);
    expect(find.text('Mihomo 自动检测接口'), findsOneWidget);
    expect(find.text('DNS 劫持'), findsOneWidget);
    expect(find.text('mixed / 9000'), findsOneWidget);
    expect(find.text('DIRECT'), findsOneWidget);
    expect(find.text('5'), findsOneWidget);
    expect(find.text('1'), findsOneWidget);
    expect(find.text('2'), findsOneWidget);
    expect(find.text('启用'), findsNWidgets(3));
    expect(find.text('关闭'), findsNWidgets(4));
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
