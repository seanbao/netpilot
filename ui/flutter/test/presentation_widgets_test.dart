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
    expect(find.text('配置检查提示：warning-0'), findsOneWidget);
    expect(find.text('配置检查提示：warning-5'), findsOneWidget);
    expect(find.text('配置检查提示：warning-6'), findsNothing);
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
    expect(
      find.text('协议：vless · 地址指纹：hash-a'),
      findsOneWidget,
    );
    expect(find.textContaining('不显示真实服务器地址'), findsOneWidget);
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

    expect(find.text('运行方式预览'), findsOneWidget);
    expect(find.text('系统 VPN 接口由谁创建'), findsOneWidget);
    expect(find.text('Android 创建并交给代理内核'), findsOneWidget);
    expect(find.text('代理内核是否另建 VPN 接口'), findsOneWidget);
    expect(find.text('Android 自动接管流量'), findsOneWidget);
    expect(find.text('Android 严格路由'), findsOneWidget);
    expect(find.text('代理内核是否再次接管路由'), findsOneWidget);
    expect(find.text('代理内核严格路由'), findsOneWidget);
    expect(find.text('代理内核自动选择出口网卡'), findsOneWidget);
    expect(find.text('DNS 请求接管'), findsOneWidget);
    expect(find.text('混合网络栈 / 9000 字节'), findsOneWidget);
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
