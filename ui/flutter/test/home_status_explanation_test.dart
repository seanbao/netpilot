import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/current_status_explanation_sheet.dart';
import 'package:netpilot/home/home_status_explanation.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  const t = AppStrings(AppLanguage.zh);
  test('startup timeout explains the last result without overriding authority',
      () {
    for (final language in AppLanguage.values) {
      final strings = AppStrings(language);
      HomeStatusExplanation explain({bool stale = false, bool busy = false}) =>
          homeStatusExplanation(
              t: strings,
              profile: _profile,
              profileAuthorityUnavailable: false,
              runtimeConfig: _runtime,
              tunnelStatus: networkStartFailureFixture(reason: 'DNS_MISSING'),
              smartRouting: true,
              busy: busy,
              statusReadUnconfirmed: stale);
      final issue = explain();
      expect(issue.evidence, contains('DNS'));
      expect(issue.evidence, isNot(contains('private host detail')));
      expect(issue.primaryActionLabel, strings.retry);
      expect(issue.primaryAction, HomeStatusPrimaryAction.startTunnel);
      expect(explain(busy: true).primaryAction, isNull);
      expect(explain(stale: true).primaryAction,
          HomeStatusPrimaryAction.recheckStatus);
      expect(explain(stale: true).evidence, isNot(contains('DNS')));
    }
  });

  for (final language in AppLanguage.values) {
    test(
        'local Start preparation explains progress without another Start ${language.name}',
        () {
      final strings = AppStrings(language);
      final explanation = homeStatusExplanation(
        t: strings,
        profile: _profile,
        profileAuthorityUnavailable: false,
        runtimeConfig: _runtime,
        tunnelStatus: TunnelStatusView.stopped(),
        smartRouting: true,
        busy: true,
        startInProgress: true,
      );
      expect(explanation.conclusion, strings.preparingConnection);
      expect(explanation.evidence, strings.statusEvidencePreparing);
      expect(explanation.nextStep, strings.statusNextPending);
      expect(explanation.primaryAction, isNull);
    });

    test(
        'stopped historical failure does not replace current status ${language.name}',
        () {
      final strings = AppStrings(language);
      final explanation = homeStatusExplanation(
        t: strings,
        profile: _profile,
        profileAuthorityUnavailable: false,
        runtimeConfig: _runtime,
        tunnelStatus: _stoppedStartFailure(),
        smartRouting: true,
      );
      expect(explanation.conclusion, strings.connectionStopped);
      expect(_stoppedStartFailure().lifecycle.artifactApply.failure, isNotNull);
      expect(explanation.conclusion, isNot(contains(_privateFailureDetail)));
      expect(explanation.evidence, strings.statusEvidenceReady);
      expect(explanation.primaryAction, HomeStatusPrimaryAction.startTunnel);
      expect(explanation.primaryActionLabel, strings.connect);
    });

    testWidgets(
        'stopped current status sheet does not label history as active failure ${language.name}',
        (tester) async {
      final strings = AppStrings(language);
      final explanation = homeStatusExplanation(
        t: strings,
        profile: _profile,
        profileAuthorityUnavailable: false,
        runtimeConfig: _runtime,
        tunnelStatus: _stoppedStartFailure(),
        smartRouting: true,
      );
      await tester.pumpWidget(
        AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            home: Scaffold(
              body: CurrentStatusExplanationSheet(explanation: explanation),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.textContaining(strings.connectionStopped), findsOneWidget);
      expect(find.textContaining(strings.connectionFailed), findsNothing);
      expect(find.textContaining(strings.operationFailedWithDiagnostics),
          findsNothing);
      expect(find.textContaining(_privateFailureDetail), findsNothing);
      expect(find.text(strings.waitingPermission), findsNothing);
      expect(find.text(strings.statusEvidenceRunning), findsNothing);
      expect(find.text(strings.connect), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  test('connection details show only the current fixed startup stage', () {
    String evidence(String detail, int timestamp) {
      final status = TunnelStatusView(
        lifecycle: const TunnelLifecycleView(
          state: TunnelLifecycleStateView.starting,
          session: TunnelSessionIdentityView.absent(),
          artifactApply: TunnelArtifactApplyView.notRequired(),
        ),
        runtime: TunnelRuntimeView.withEvents(
          transition: const TunnelTransitionView(
              phase: TunnelTransitionPhaseView.startingRuntime),
          observedAt: 1000,
          events: [
            TunnelRuntimeEventView(
              kind: TunnelRuntimeEventKindView.lifecycleChanged,
              lifecycleState: TunnelLifecycleStateView.starting,
              detail: detail,
              observedAt: timestamp,
            )
          ],
        ),
      );
      return homeStatusExplanation(
        t: const AppStrings(AppLanguage.en),
        profile: _profile,
        profileAuthorityUnavailable: false,
        runtimeConfig: _runtime,
        tunnelStatus: status,
        smartRouting: true,
      ).evidence;
    }

    expect(evidence('vpn_start_stage=validating_config', 1000),
        contains('physical network'));
    expect(evidence('vpn_start_stage=awaiting_monitor', 1000),
        contains('connection monitor'));
    expect(evidence('vpn_start_stage=awaiting_monitor', 999),
        isNot(contains('connection monitor')));
    expect(evidence('unexpected diagnostic detail', 1000),
        isNot(contains('unexpected')));
  });

  HomeStatusExplanation explain(
          {bool preparing = false,
          bool running = false,
          bool statusReadUnconfirmed = false}) =>
      homeStatusExplanation(
        t: t,
        profile: _profile,
        profileAuthorityUnavailable: false,
        runtimeConfig: _runtime,
        tunnelStatus: running ? _running : TunnelStatusView.stopped(),
        smartRouting: true,
        busy: preparing,
        startInProgress: preparing,
        statusReadUnconfirmed: statusReadUnconfirmed,
      );

  Future<void> openLiveSheet(
      WidgetTester tester, ValueNotifier<HomeStatusExplanation> explanation,
      {required VoidCallback onStart,
      required VoidCallback onDiagnostics,
      VoidCallback? onRecheckTunnelStatus}) async {
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(home: Scaffold(body: Builder(builder: (context) {
        return TextButton(
          onPressed: () => showCurrentStatusExplanation(context,
              changes: explanation,
              readExplanation: () => explanation.value,
              onImport: () {},
              onOpenProfileDraft: () {},
              onStart: onStart,
              onOpenDiagnostics: onDiagnostics,
              onRecheckTunnelStatus: onRecheckTunnelStatus),
          child: const Text('Open'),
        );
      }))),
    ));
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
  }

  testWidgets('open status details follow preparation and published connection',
      (tester) async {
    final explanation = ValueNotifier(explain(preparing: true));
    addTearDown(explanation.dispose);
    var starts = 0;
    var diagnostics = 0;
    await openLiveSheet(tester, explanation,
        onStart: () => starts++, onDiagnostics: () => diagnostics++);
    expect(find.text(t.preparingConnection), findsOneWidget);
    expect(
        find.bySemanticsIdentifier(
            currentStatusExplanationPrimaryActionSemanticsIdentifier),
        findsNothing);

    explanation.value = explain(running: true);
    await tester.pumpAndSettle();
    expect(find.text(t.preparingConnection), findsNothing);
    expect(find.text('VPN 已连接'), findsOneWidget);
    await tester.tap(find.bySemanticsIdentifier(
        currentStatusExplanationPrimaryActionSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(starts, 0);
    expect(diagnostics, 1);
  });

  testWidgets('a stale status action cannot submit Start or a different action',
      (tester) async {
    final explanation = ValueNotifier(explain());
    addTearDown(explanation.dispose);
    var starts = 0;
    var diagnostics = 0;
    await openLiveSheet(tester, explanation,
        onStart: () => starts++, onDiagnostics: () => diagnostics++);
    expect(find.text(t.connect), findsOneWidget);
    // The model advances before the next frame replaces the visible button.
    explanation.value = explain(running: true);
    await tester.tap(find.bySemanticsIdentifier(
        currentStatusExplanationPrimaryActionSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(starts, 0);
    expect(diagnostics, 0);
  });

  testWidgets('unconfirmed connection details can recheck without a mutation',
      (tester) async {
    final explanation = ValueNotifier(explain(statusReadUnconfirmed: true));
    addTearDown(explanation.dispose);
    var reads = 0;
    await openLiveSheet(tester, explanation,
        onStart: () => fail('unconfirmed state cannot start'),
        onDiagnostics: () => fail('recheck must not open diagnostics'),
        onRecheckTunnelStatus: () => reads++);
    expect(find.text(t.connectionStatusUnconfirmed), findsOneWidget);
    expect(find.text(t.recheckStatus), findsOneWidget);
    await tester.tap(find.bySemanticsIdentifier(
        currentStatusExplanationPrimaryActionSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(reads, 1);
  });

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

    expect(explanation.conclusion, '尚未连接');
    expect(explanation.evidence, contains('Android 当前确认 VPN 已停止'));
    expect(explanation.routingScope, '原配置规则默认决定出口；自动调整仅限已明确授权的范围');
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

    expect(explanation.conclusion, 'VPN 已连接');
    expect(explanation.evidence, contains('系统 VPN 接口和本机代理内核均已就绪'));
    expect(explanation.evidence, contains('不保证每个目标都可访问'));
    expect(explanation.evidence, contains('状态更新时间'));
    expect(explanation.routingScope, '关闭，仅执行导入 YAML');
    expect(explanation.nextStep, contains('是否畅通以实际访问为准'));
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
              data: MediaQueryData(
                size: Size(320, 640),
                textScaler: TextScaler.linear(2),
              ),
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
    final actionBefore = tester.getRect(action);
    expect(action.hitTestable(), findsOneWidget);
    expect(find.text(explanation.evidence), findsNothing);
    final details = find.text('依据与选路');
    await tester.scrollUntilVisible(
      details,
      180,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.tap(details);
    await tester.pumpAndSettle();
    expect(find.text(explanation.evidence), findsOneWidget);
    expect(tester.getRect(action), actionBefore);
    expect(action.hitTestable(), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}

const _privateFailureDetail = 'https://private.invalid/geodata?token=secret';

// Synthetic Host shape, not a captured device/Core receipt. A stopped Start
// failure remains observable without claiming a retained cleanup owner.
TunnelStatusView _stoppedStartFailure() => tunnelStatusFixture(
      state: TunnelLifecycleStateView.stopped,
      hostRuntimeActive: false,
      ingressActive: false,
      controlEndpointActive: false,
      nativeOwnerConfirmed: false,
      artifactApply: artifactApplyFixture(
        state: TunnelArtifactApplyStateView.failed,
        recoveryRequired: false,
        failure: const TunnelFailureView.local(
          message:
              'native operation failed after dispatch: $_privateFailureDetail',
          retryable: false,
        ),
      ),
    );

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
