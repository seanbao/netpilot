import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/runtime_attention.dart';

void main() {
  test('models severe runtime states with diagnostics and battery actions', () {
    final model = runtimeAttentionModel(
      state: 'running_without_tun',
      status: status(),
      hostDiagnostics: hostDiagnostics(
        AndroidBatteryOptimizationStateView.notExempt,
      ),
      exportDiagnosticsAvailable: true,
      batterySettingsAvailable: true,
    );

    expect(model.state, 'running_without_tun');
    expect(model.tone, RuntimeAttentionTone.severe);
    expect(model.icon, RuntimeAttentionIconKind.error);
    expect(model.isSevere, isTrue);
    expect(model.showExportAction, isTrue);
    expect(model.showBatterySettingsAction, isTrue);
    expect(model.action.kind, RuntimeAttentionActionKind.runningWithoutTun);
  });

  test('keeps battery action hidden when not severe or already exempt', () {
    final normal = runtimeAttentionModel(
      state: 'path_probe_partial_failure',
      status: status(),
      hostDiagnostics: hostDiagnostics(
        AndroidBatteryOptimizationStateView.notExempt,
      ),
      batterySettingsAvailable: true,
    );
    expect(normal.tone, RuntimeAttentionTone.normal);
    expect(normal.icon, RuntimeAttentionIconKind.warning);
    expect(normal.showBatterySettingsAction, isFalse);
    expect(
      normal.action.kind,
      RuntimeAttentionActionKind.pathProbePartialFailure,
    );

    final exempt = runtimeAttentionModel(
      state: 'path_probe_all_failed',
      status: status(),
      hostDiagnostics: hostDiagnostics(
        AndroidBatteryOptimizationStateView.exempt,
      ),
      batterySettingsAvailable: true,
    );
    expect(exempt.tone, RuntimeAttentionTone.severe);
    expect(exempt.showBatterySettingsAction, isFalse);
  });

  test('models an unverified data plane as non-severe probe guidance', () {
    final model = runtimeAttentionModel(
      state: 'running_data_plane_unverified',
      status: status(),
      hostDiagnostics: hostDiagnostics(
        AndroidBatteryOptimizationStateView.notExempt,
      ),
      exportDiagnosticsAvailable: true,
      batterySettingsAvailable: true,
    );

    expect(model.tone, RuntimeAttentionTone.normal);
    expect(model.icon, RuntimeAttentionIconKind.warning);
    expect(model.isSevere, isFalse);
    expect(model.showExportAction, isTrue);
    expect(model.showBatterySettingsAction, isFalse);
    expect(
      model.action.kind,
      RuntimeAttentionActionKind.runningDataPlaneUnverified,
    );
  });

  test('localizes unverified data-plane guidance without claiming health', () {
    const zh = AppStrings(AppLanguage.zh);
    const en = AppStrings(AppLanguage.en);

    final zhAction = zh.diagnosticNextAction('running_data_plane_unverified');
    final enAction = en.diagnosticNextAction('running_data_plane_unverified');

    expect(zhAction, contains('真实设备数据面验证尚不完整'));
    expect(zhAction, contains('候选路径探测只验证 Mihomo 出站'));
    expect(zhAction, contains('请用浏览器真实访问'));
    expect(zhAction, isNot(contains('VPN 运行状态正常')));
    expect(enAction,
        contains('Real device data-plane verification is incomplete'));
    expect(
        enAction, contains('Candidate path probes validate Mihomo outbound'));
    expect(enAction, contains('Use a browser'));
    expect(enAction, isNot(contains('VPN appears healthy')));
  });

  test('does not infer battery state when host diagnostics were not collected',
      () {
    final model = runtimeAttentionModel(
      state: 'path_probe_all_failed',
      status: status(),
      hostDiagnostics: null,
      batterySettingsAvailable: true,
    );

    expect(model.showBatterySettingsAction, isFalse);
  });

  test('classifies known actions and status-message fallback', () {
    expect(
      runtimeAttentionAction('waiting_system_vpn_confirmation').kind,
      RuntimeAttentionActionKind.waitingSystemVpnConfirmation,
    );
    expect(
      runtimeAttentionAction('vpn_core_start_timeout').kind,
      RuntimeAttentionActionKind.vpnCoreStartTimeout,
    );
    expect(
      runtimeAttentionAction('path_probe_all_failed').kind,
      RuntimeAttentionActionKind.pathProbeAllFailed,
    );
    expect(
      runtimeAttentionAction('running_data_plane_unverified').kind,
      RuntimeAttentionActionKind.runningDataPlaneUnverified,
    );
    expect(
      runtimeAttentionAction('ready').kind,
      RuntimeAttentionActionKind.ready,
    );
    expect(
      runtimeAttentionAction('unknown_state').kind,
      RuntimeAttentionActionKind.none,
    );

    final fallback = runtimeAttentionAction(
      'unknown_state',
      message: 'raw bridge failure',
    );
    expect(fallback.kind, RuntimeAttentionActionKind.statusMessage);
    expect(fallback.message, 'raw bridge failure');
  });
}

TunnelStatusView status() => const TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: TunnelLifecycleStateView.running,
        session: TunnelSessionIdentityView.absent(),
        artifactApply: TunnelArtifactApplyView.notRequired(),
      ),
      runtime: TunnelRuntimeView(
        transition: TunnelTransitionView(
          phase: TunnelTransitionPhaseView.idle,
        ),
      ),
    );

HostDiagnosticsView hostDiagnostics(
  AndroidBatteryOptimizationStateView batteryOptimization,
) {
  return HostDiagnosticsView(
    platform: AndroidHostDiagnosticsView(
      batteryOptimization: batteryOptimization,
    ),
  );
}
