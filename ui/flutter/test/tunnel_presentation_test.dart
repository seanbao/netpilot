import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/connection_readiness.dart';
import 'package:netpilot/widgets/tunnel_presentation.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('tunnel action presentation maps labels and icons', () {
    const t = AppStrings(AppLanguage.zh);

    expect(
      startTunnelLabel(
        t,
        const TunnelActionState(
          state: TunnelLifecycleStateView.stopped,
          session: TunnelSessionIdentityView.absent(),
          hasProfile: false,
          busy: false,
        ),
      ),
      '导入配置后可连接',
    );
    expect(
      startTunnelLabel(
        t,
        const TunnelActionState(
          state: TunnelLifecycleStateView.stopped,
          session: TunnelSessionIdentityView.absent(),
          hasProfile: true,
          busy: false,
        ),
      ),
      '连接',
    );
    expect(
      tunnelOutcomeLabel(
        t,
        TunnelLifecycleStateView.stopped,
        hasProfile: true,
      ),
      '已准备',
    );
    expect(
      tunnelOutcomeLabel(
        t,
        TunnelLifecycleStateView.running,
        hasProfile: true,
      ),
      '连接运行中',
    );
    expect(
      tunnelOutcomeLabel(
        t,
        TunnelLifecycleStateView.starting,
        hasProfile: true,
      ),
      '正在连接',
    );
    expect(
      tunnelOutcomeLabel(
        t,
        TunnelLifecycleStateView.stopping,
        hasProfile: true,
      ),
      '正在断开',
    );
    expect(
      startTunnelLabel(
        t,
        const TunnelActionState(
          state: TunnelLifecycleStateView.failed,
          session: TunnelSessionIdentityView.absent(),
          hasProfile: true,
          busy: false,
        ),
      ),
      '重试',
    );
    expect(
      secondaryTunnelLabel(
        t,
        const TunnelActionState(
          state: TunnelLifecycleStateView.awaitingAuthorization,
          session: TunnelSessionIdentityView.absent(),
          hasProfile: true,
          busy: false,
        ),
      ),
      '取消连接',
    );
    expect(
      secondaryTunnelLabel(
        t,
        const TunnelActionState(
          state: TunnelLifecycleStateView.running,
          session: TunnelSessionIdentityView.absent(),
          hasProfile: true,
          busy: false,
        ),
      ),
      '断开',
    );
    expect(t.statusLabel('starting'), '启动中');
    expect(t.statusLabel('stopping'), '停止中');
    expect(
      startTunnelIcon(
        const TunnelActionState(
          state: TunnelLifecycleStateView.failed,
          session: TunnelSessionIdentityView.absent(),
          hasProfile: true,
          busy: false,
        ),
      ),
      Icons.refresh_outlined,
    );
    expect(
      secondaryTunnelIcon(
        const TunnelActionState(
          state: TunnelLifecycleStateView.failed,
          session: TunnelSessionIdentityView.absent(),
          hasProfile: true,
          busy: false,
        ),
      ),
      Icons.sync_outlined,
    );
    expect(
      secondaryTunnelLabel(
        t,
        const TunnelActionState(
          state: TunnelLifecycleStateView.failed,
          session: TunnelSessionIdentityView.absent(),
          hasProfile: true,
          busy: false,
        ),
      ),
      '重新检查状态',
    );
    expect(
      secondaryTunnelIcon(
        TunnelActionState(
          state: TunnelLifecycleStateView.failed,
          session: TunnelSessionIdentityView.corrupt(
            CorruptTunnelSnapshotView(
              sha256:
                  'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
              sizeBytes: 128,
            ),
          ),
          hasProfile: true,
          busy: false,
        ),
      ),
      Icons.restore_outlined,
    );
  });

  testWidgets('TunnelStatusPanel does not verify an unverified data plane',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        TunnelStatusPanel(
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
          ),
          healthState: 'running_data_plane_unverified',
        ),
      ),
    );

    expect(find.textContaining('运行中'), findsOneWidget);
    expect(find.byIcon(Icons.verified_user_outlined), findsNothing);
    expect(find.byIcon(Icons.info_outline), findsOneWidget);
  });

  testWidgets('TunnelStatusPanel verifies a ready data plane', (tester) async {
    await tester.pumpWidget(
      _wrap(
        TunnelStatusPanel(
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
          ),
          healthState: 'ready',
        ),
      ),
    );

    expect(find.byIcon(Icons.verified_user_outlined), findsOneWidget);
  });

  testWidgets('TunnelStatusPanel renders typed runtime apply failure',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        TunnelStatusPanel(
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
            artifactApply: artifactApplyFixture(
              state: TunnelArtifactApplyStateView.failed,
              target: _version(12),
              applied: _version(11),
              failure: const TunnelFailureView.local(
                message: 'compile rejected',
                retryable: false,
              ),
            ),
          ),
          healthState: 'running_data_plane_unverified',
        ),
      ),
    );

    expect(find.textContaining('运行中的 VPN 应用失败'), findsOneWidget);
    expect(find.textContaining('NetPilot 未将其视为成功'), findsOneWidget);
    expect(find.textContaining('compile rejected'), findsNothing);
    expect(find.byIcon(Icons.error_outline), findsOneWidget);
  });

  testWidgets(
      'TunnelStatusPanel keeps retained cleanup recovery visible as a failure',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        TunnelStatusPanel(
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.failed,
            message: 'native cleanup retained its exact owner',
            artifactApply: artifactApplyFixture(
              state: TunnelArtifactApplyStateView.failed,
              target: _version(14),
              applied: _version(14),
              recoveryRequired: true,
              failure: const TunnelFailureView.local(
                message: 'native cleanup retained its exact owner',
                retryable: false,
              ),
            ),
          ),
          healthState: 'stopped',
        ),
      ),
    );

    expect(find.textContaining('失败'), findsWidgets);
    expect(
      find.textContaining('NetPilot 未将其视为成功'),
      findsWidgets,
    );
    expect(find.textContaining('native cleanup retained'), findsNothing);
    expect(find.byIcon(Icons.error_outline), findsWidgets);
  });

  testWidgets('TunnelDiagnosticsMetrics renders status diagnostics',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        TunnelDiagnosticsMetrics(
          profileName: '日常配置',
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
            profileId: 'profile_1234567890abcdef',
            controlPort: 39100,
            hostRuntimeActive: true,
            ingressActive: false,
            controlEndpointActive: true,
            monitor: const RuntimeMonitorStatusView(
              connectionState: RuntimeMonitorConnectionStateView.stopped,
            ),
          ),
          hostDiagnostics: HostDiagnosticsView(
            platform: AndroidHostDiagnosticsView(
              os: const AndroidOsDiagnosticsView(sdkInt: 36, release: '16'),
              device: AndroidDeviceDiagnosticsView(
                manufacturer: 'OPPO',
                model: 'PLP120',
                supportedAbis: ['arm64-v8a'],
              ),
              batteryOptimization:
                  AndroidBatteryOptimizationStateView.notExempt,
            ),
          ),
        ),
      ),
    );

    expect(find.text('配置'), findsOneWidget);
    expect(find.text('日常配置'), findsOneWidget);
    expect(find.textContaining('profile_12'), findsNothing);
    expect(find.text('本机代理控制接口'), findsOneWidget);
    expect(find.text('39100'), findsOneWidget);
    expect(find.text('Android VPN 服务'), findsOneWidget);
    expect(find.text('活跃'), findsWidgets);
    expect(find.text('系统 VPN 接口'), findsOneWidget);
    expect(find.text('未活跃'), findsWidgets);
    expect(find.text('Android 环境'), findsOneWidget);
    expect(find.text('Android 16 / SDK 36'), findsOneWidget);
    expect(find.text('电池优化'), findsOneWidget);
    expect(find.text('后台运行可能被系统限制'), findsOneWidget);
  });

  testWidgets('TunnelAttentionPanel renders pending help and actions',
      (tester) async {
    var exported = false;
    var openedSettings = false;

    await tester.pumpWidget(
      _wrap(
        TunnelAttentionPanel(
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.awaitingAuthorization,
            hostRuntimeActive: true,
            transitionPhase: TunnelTransitionPhaseView.awaitingAuthorization,
            transitionElapsedMs: 1500,
            transitionTimeoutMs: 10000,
            events: [
              const TunnelRuntimeEventView(
                kind: TunnelRuntimeEventKindView.startRequested,
                observedAt: 100,
                detail: 'requesting VPN start',
                lifecycleState: TunnelLifecycleStateView.starting,
              ),
              const TunnelRuntimeEventView(
                kind: TunnelRuntimeEventKindView.authorizationRequested,
                observedAt: 200,
                detail: 'waiting for VPN permission',
                lifecycleState: TunnelLifecycleStateView.awaitingAuthorization,
              ),
            ],
          ),
          hostDiagnostics: null,
          onExportDiagnostics: () => exported = true,
          onOpenAppSettings: () => openedSettings = true,
          onOpenBatterySettings: null,
        ),
      ),
    );

    expect(find.text('启动状态'), findsOneWidget);
    expect(find.textContaining('Android 正在请求系统 VPN 确认'), findsOneWidget);
    expect(find.textContaining('如果没有看到系统弹窗'), findsOneWidget);
    expect(find.text('启动事件'), findsOneWidget);
    expect(find.byIcon(Icons.file_download_outlined), findsOneWidget);
    expect(find.text('打开系统设置'), findsNothing);

    await tester.tap(find.byIcon(Icons.file_download_outlined));
    expect(exported, isTrue);
    expect(openedSettings, isFalse);
  });

  testWidgets('RuntimeAttentionPanel renders severe runtime guidance',
      (tester) async {
    var openedBattery = false;

    await tester.pumpWidget(
      _wrap(
        RuntimeAttentionPanel(
          state: 'running_without_tun',
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
          ),
          hostDiagnostics: HostDiagnosticsView(
            platform: AndroidHostDiagnosticsView(
              batteryOptimization:
                  AndroidBatteryOptimizationStateView.notExempt,
            ),
          ),
          onExportDiagnostics: () {},
          onOpenBatterySettings: () => openedBattery = true,
        ),
      ),
    );

    expect(find.text('运行状态需要处理'), findsOneWidget);
    expect(find.textContaining('系统 VPN 接口尚未建立'), findsOneWidget);
    expect(find.text('打开电池优化'), findsOneWidget);

    await tester.tap(find.text('打开电池优化'));
    expect(openedBattery, isTrue);
  });
}

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );

Widget _wrap(Widget child) {
  return AppStringsScope(
    language: AppLanguage.zh,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      home: Scaffold(body: SingleChildScrollView(child: child)),
    ),
  );
}
