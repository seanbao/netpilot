import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/current_status_explanation_sheet.dart';
import 'package:netpilot/home/home_status_explanation.dart';

void main() {
  const t = AppStrings(AppLanguage.zh);

  test('status explanation does not guess before Profile authority settles',
      () {
    final explanation = homeStatusExplanation(
      t: t,
      profile: null,
      profileAuthorityUnavailable: true,
      runtimeConfig: null,
      tunnelStatus: TunnelStatusView.stopped(),
      smartRouting: true,
    );

    expect(explanation.conclusion, contains('正在读取当前配置'));
    expect(explanation.evidence, contains('不会把“没有配置”当作最终结论'));
    expect(explanation.routingScope, contains('暂时不能判断'));
    expect(explanation.primaryAction, isNull);
  });

  test('ready status explains authority and offers an exact next action', () {
    final explanation = homeStatusExplanation(
      t: t,
      profile: _profile,
      profileAuthorityUnavailable: false,
      runtimeConfig: _runtime,
      tunnelStatus: TunnelStatusView.stopped(),
      smartRouting: true,
    );

    expect(explanation.conclusion, contains('已准备'));
    expect(explanation.evidence, contains('Android 当前确认 VPN 已停止'));
    expect(explanation.routingScope, contains('具体 YAML 规则保持原出口'));
    expect(explanation.effectTiming, contains('均只影响新连接'));
    expect(explanation.primaryAction, HomeStatusPrimaryAction.startTunnel);
    expect(explanation.primaryActionLabel, '连接');
  });

  test('running status states the resource and real-traffic boundary', () {
    final explanation = homeStatusExplanation(
      t: t,
      profile: _profile,
      profileAuthorityUnavailable: false,
      runtimeConfig: _runtime,
      tunnelStatus: _running,
      smartRouting: false,
    );

    expect(explanation.conclusion, contains('连接运行中'));
    expect(explanation.evidence, contains('系统 VPN 接口和本机代理内核均已就绪'));
    expect(explanation.evidence, contains('不保证每个目标都可访问'));
    expect(explanation.evidence, contains('状态更新时间'));
    expect(explanation.routingScope, '关闭，仅执行导入 YAML');
    expect(explanation.nextStep, contains('实际访问结果才证明目标可达'));
    expect(
      explanation.primaryAction,
      HomeStatusPrimaryAction.openDiagnostics,
    );
    expect(explanation.primaryActionLabel, '查看运行证据');
  });

  testWidgets('status explanation remains scrollable at compact 2x text', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(320, 640);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    const explanation = HomeStatusExplanation(
      conclusion: '连接运行中 · VPN 运行资源已就绪',
      evidence: 'Android Host 报告 TUN 入口与本机控制端口均已就绪。',
      routingScope: '原 YAML 具体规则保留；仅兜底流量可自动选路',
      effectTiming: '均以新连接为准。',
      nextStep: '打开实际需要访问的网站或 App。',
      primaryAction: HomeStatusPrimaryAction.openDiagnostics,
      primaryActionLabel: '查看运行证据',
    );

    await tester.pumpWidget(
      AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: const MaterialApp(
          home: Scaffold(
            body: MediaQuery(
              data: MediaQueryData(textScaler: TextScaler.linear(2)),
              child: CurrentStatusExplanationSheet(
                explanation: explanation,
              ),
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('当前状态说明'), findsOneWidget);
    expect(tester.takeException(), isNull);
    final action = find.bySemanticsIdentifier(
      currentStatusExplanationPrimaryActionSemanticsIdentifier,
    );
    await tester.scrollUntilVisible(
      action,
      180,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
    expect(action, findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}

final _profile = ProfileView(
  id: 'profile-a',
  sourceName: 'profile.yaml',
  configHash: 'config',
  engine: 'mihomo',
  nodes: const [],
  proxyGroups: const [],
  rules: const [],
  warnings: const [],
  contentSizeBytes: 10,
  contentSha256:
      'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
);

final _runtime = RuntimeConfigView.fromJson({
  'profile_id': 'profile-a',
  'state_version': const {
    'lineage': 's1:11111111111111111111111111111111',
    'generation': 1,
  },
  'runtime_policy': const {
    'enabled': true,
    'strategy': 'balanced',
    'candidate_paths': [
      {'type': 'direct'},
    ],
  },
  'available_paths': const [
    {'type': 'direct'},
  ],
});

const _running = TunnelStatusView(
  lifecycle: TunnelLifecycleView(
    state: TunnelLifecycleStateView.running,
    session: TunnelSessionIdentityView.absent(),
    artifactApply: TunnelArtifactApplyView.notRequired(),
  ),
  runtime: TunnelRuntimeView(
    transition: TunnelTransitionView(phase: TunnelTransitionPhaseView.idle),
    hostRuntimeActive: true,
    ingressActive: true,
    controlEndpointActive: true,
    nativeOwnerConfirmed: true,
    observedAt: 1700000000000,
  ),
);
