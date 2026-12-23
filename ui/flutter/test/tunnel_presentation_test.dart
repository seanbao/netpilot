import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/connection_readiness.dart';
import 'package:netpilot/widgets/tunnel_presentation.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('local Start preparation does not invent a Host session or Cancel', () {
    for (final language in AppLanguage.values) {
      final t = AppStrings(language);
      final preparing = TunnelActionState(
        status: TunnelStatusView.stopped(),
        hasProfile: true,
        busy: true,
        startInProgress: true,
      );
      expect(startTunnelLabel(t, preparing), t.preparingConnection);
      expect(preparing.isPreparingStart, isTrue);
      expect(preparing.isPending, isFalse);
      expect(preparing.canStart, isFalse);
      expect(preparing.hasSecondaryAction, isFalse);
      expect(preparing.canCancelStart, isFalse);

      final unrelatedWork = TunnelActionState(
        status: TunnelStatusView.stopped(),
        hasProfile: true,
        busy: true,
      );
      expect(unrelatedWork.isPreparingStart, isFalse);
      expect(startTunnelLabel(t, unrelatedWork), t.connect);
    }
  });

  test('pending state without a Host session exposes no cancel action', () {
    for (final state in [
      TunnelLifecycleStateView.awaitingAuthorization,
      TunnelLifecycleStateView.starting,
    ]) {
      final action = TunnelActionState(
        status: tunnelStatusFixture(
            state: state,
            sessionIdentity: const TunnelSessionIdentityView.absent()),
        hasProfile: true,
        busy: false,
      );
      expect(action.hasSecondaryAction, isFalse, reason: state.name);
      expect(action.canCancelStart, isFalse, reason: state.name);
      expect(action.canRunSecondaryAction, isFalse, reason: state.name);
    }
  });

  for (final language in AppLanguage.values) {
    test(
        'durable Stop needs current progress to show disconnecting ${language.name}',
        () {
      final t = AppStrings(language);
      final detached = tunnelStatusFixture(
        state: TunnelLifecycleStateView.stopping,
        hostRuntimeActive: false,
        ingressActive: false,
        controlEndpointActive: false,
        nativeOwnerConfirmed: false,
      );
      expect(connectionStatusLabel(t, detached),
          t.connectionStopAwaitingConfirmation);
      expect(connectionStatusLabel(t, detached, stopInProgress: true),
          t.disconnecting);
      expect(connectionStatusLabel(t, detached, statusReadUnconfirmed: true),
          t.connectionStatusUnconfirmed);
      final action = TunnelActionState(
        status: detached,
        hasProfile: true,
        busy: false,
      );
      expect(action.canStart, isFalse);
      expect(action.canRunSecondaryAction, isFalse);
      expect(startTunnelLabel(t, action), t.connectionStopAwaitingConfirmation);

      for (final (transition, startedAt, observedAt, nativeOwner) in [
        (TunnelTransitionPhaseView.idle, null, null, null),
        (TunnelTransitionPhaseView.idle, null, 20, true),
        (TunnelTransitionPhaseView.stoppingRuntime, null, 20, null),
        (TunnelTransitionPhaseView.stoppingRuntime, 10, null, null),
        (TunnelTransitionPhaseView.stoppingRuntime, 10, 9, false),
      ]) {
        final status = tunnelStatusFixture(
          state: TunnelLifecycleStateView.stopping,
          transitionPhase: transition,
          transitionStartedAt: startedAt,
          observedAt: observedAt,
          nativeOwnerConfirmed: nativeOwner,
        );
        expect(connectionStatusLabel(t, status),
            t.connectionStopAwaitingConfirmation);
      }

      final live = tunnelStatusFixture(
        state: TunnelLifecycleStateView.stopping,
        transitionPhase: TunnelTransitionPhaseView.stoppingRuntime,
        transitionStartedAt: 10,
        observedAt: 20,
      );
      expect(connectionStatusLabel(t, live), t.disconnecting);
      expect(
          startTunnelLabel(t,
              TunnelActionState(status: live, hasProfile: true, busy: false)),
          t.disconnecting);
      expect(connectionStatusLabel(t, live, statusReadUnconfirmed: true),
          t.connectionStatusUnconfirmed);
    });

    test('stopped state keeps historical failure in details ${language.name}',
        () {
      final t = AppStrings(language);
      // Synthetic Host shape: this is not a captured device/Core receipt.
      const privateDetail = 'https://private.invalid/geodata?token=secret';
      final status = tunnelStatusFixture(
        state: TunnelLifecycleStateView.stopped,
        hostRuntimeActive: false,
        ingressActive: false,
        controlEndpointActive: false,
        nativeOwnerConfirmed: false,
        artifactApply: artifactApplyFixture(
          state: TunnelArtifactApplyStateView.failed,
          recoveryRequired: false,
          failure: const TunnelFailureView.local(
            message: 'native operation failed after dispatch: $privateDetail',
            retryable: false,
          ),
        ),
      );
      final label = connectionStatusLabel(t, status);
      expect(label, t.connectionStopped);
      expect(status.lifecycle.artifactApply.failure, isNotNull);
      expect(label, isNot(contains(privateDetail)));
      expect(label, isNot(contains(t.waitingPermission)));

      final action = TunnelActionState(
        status: status,
        hasProfile: true,
        busy: false,
      );
      expect(action.canStart, isTrue);
      expect(action.hasRetainedRecoveryOwner, isFalse);
      expect(action.hasSecondaryAction, isFalse);
      expect(action.canCancelStart, isFalse);
      expect(startTunnelLabel(t, action), t.connect);
      expect(connectionStatusLabel(t, status, preparing: true),
          t.preparingConnection);
      expect(connectionStatusLabel(t, TunnelStatusView.stopped()),
          t.connectionStopped);
    });
  }

  test('retained failed owner has a distinct confirmed Stop action', () {
    const t = AppStrings(AppLanguage.zh);
    final action = TunnelActionState(
      status: tunnelStatusFixture(
          state: TunnelLifecycleStateView.failed,
          session: TunnelSessionCursorView(
            opaqueId: List.filled(64, 'a').join(),
            generation: 1,
            revision: 2,
            updatedAt: 2000,
          )),
      hasProfile: true,
      busy: false,
    );
    expect(secondaryTunnelLabel(t, action), t.stopAndRecoverTunnel);
    expect(secondaryTunnelIcon(action), Icons.stop_circle_outlined);
    expect(action.canStart, isFalse);
  });

  test('published Host state takes priority over local Start preparation', () {
    const t = AppStrings(AppLanguage.zh);
    for (final state in [
      TunnelLifecycleStateView.awaitingAuthorization,
      TunnelLifecycleStateView.starting,
      TunnelLifecycleStateView.running,
      TunnelLifecycleStateView.stopping,
      TunnelLifecycleStateView.failed,
    ]) {
      final status = tunnelStatusFixture(state: state);
      final action = TunnelActionState(
        status: status,
        hasProfile: true,
        busy: true,
        startInProgress: true,
      );
      expect(action.isPreparingStart, isFalse, reason: state.name);
      expect(startTunnelLabel(t, action), isNot(t.preparingConnection),
          reason: state.name);
      if (action.isPending) {
        expect(action.hasSecondaryAction, isTrue);
        expect(action.canCancelStart, isTrue);
        expect(action.canRunSecondaryAction, isTrue);
      }
    }
  });

  test('tunnel action presentation maps labels and icons', () {
    const t = AppStrings(AppLanguage.zh);

    expect(
      startTunnelLabel(
        t,
        TunnelActionState(
          status: TunnelStatusView.stopped(),
          hasProfile: false,
          busy: false,
        ),
      ),
      '导入配置后可连接',
    );
    expect(
      startTunnelLabel(
        t,
        TunnelActionState(
          status: TunnelStatusView.stopped(),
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
      ),
      '尚未连接',
    );
    expect(
      tunnelOutcomeLabel(
        t,
        TunnelLifecycleStateView.running,
      ),
      'VPN 已连接',
    );
    expect(
      tunnelOutcomeLabel(
        t,
        TunnelLifecycleStateView.starting,
      ),
      '正在连接',
    );
    expect(
      tunnelOutcomeLabel(
        t,
        TunnelLifecycleStateView.stopping,
      ),
      t.connectionStopAwaitingConfirmation,
    );
    expect(
      startTunnelLabel(
        t,
        TunnelActionState(
          status: tunnelStatusFixture(state: TunnelLifecycleStateView.failed),
          hasProfile: true,
          busy: false,
        ),
      ),
      '重试',
    );
    expect(
      secondaryTunnelLabel(
        t,
        TunnelActionState(
          status: tunnelStatusFixture(
              state: TunnelLifecycleStateView.awaitingAuthorization),
          hasProfile: true,
          busy: false,
        ),
      ),
      '取消连接',
    );
    expect(
      secondaryTunnelLabel(
        t,
        TunnelActionState(
          status: tunnelStatusFixture(
              state: TunnelLifecycleStateView.running,
              sessionIdentity: const TunnelSessionIdentityView.absent()),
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
        TunnelActionState(
          status: tunnelStatusFixture(state: TunnelLifecycleStateView.failed),
          hasProfile: true,
          busy: false,
        ),
      ),
      Icons.refresh_outlined,
    );
    expect(
      secondaryTunnelIcon(
        TunnelActionState(
          status: tunnelStatusFixture(state: TunnelLifecycleStateView.failed),
          hasProfile: true,
          busy: false,
        ),
      ),
      Icons.sync_outlined,
    );
    expect(
      secondaryTunnelLabel(
        t,
        TunnelActionState(
          status: tunnelStatusFixture(state: TunnelLifecycleStateView.failed),
          hasProfile: true,
          busy: false,
        ),
      ),
      '重新检查状态',
    );
    expect(
      secondaryTunnelIcon(
        TunnelActionState(
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.failed,
            corruptSnapshot: CorruptTunnelSnapshotView(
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

  testWidgets('network timeouts show the same cause in status and metrics',
      (tester) async {
    final status = networkStartFailureFixture(reason: 'DNS_MISSING');
    await tester.pumpWidget(_wrap(Column(
      children: [
        TunnelStatusPanel(status: status, healthState: 'stopped'),
        TunnelDiagnosticsMetrics(status: status, hostDiagnostics: null),
      ],
    )));
    expect(find.text('等待网络超时'), findsOneWidget);
    expect(find.text('当时的网络没有提供可用的 DNS。'), findsNWidgets(2));
    expect(find.textContaining('运行配置变更已提交'), findsNothing);
    expect(find.textContaining('private host detail'), findsNothing);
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
