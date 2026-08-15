import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_attention.dart';

void main() {
  test('models awaiting authorization as a normal startup status', () {
    final model = tunnelAttentionModel(
      status: status(
        state: TunnelLifecycleStateView.awaitingAuthorization,
        message: 'waiting system confirmation',
        runtime: const TunnelRuntimeView(
          transition: TunnelTransitionView(
            phase: TunnelTransitionPhaseView.awaitingAuthorization,
          ),
          hostRuntimeActive: false,
        ),
      ),
      hostDiagnostics: null,
      exportDiagnosticsAvailable: true,
      appSettingsAvailable: true,
      batterySettingsAvailable: true,
    );

    expect(model.tone, TunnelAttentionTone.normal);
    expect(model.icon, TunnelAttentionIconKind.status);
    expect(model.title, TunnelAttentionTitleKind.status);
    expect(model.body, TunnelAttentionBodyKind.waitingPermission);
    expect(model.showExportAction, isTrue);
    expect(model.showAppSettingsAction, isFalse);
    expect(model.showBatterySettingsAction, isFalse);
    expect(model.lines.map((line) => line.kind), [
      TunnelAttentionLineKind.nextStep,
      TunnelAttentionLineKind.serviceState,
    ]);
    expect(model.lines.first.nextStep,
        TunnelAttentionNextStepKind.waitingPermission);
  });

  test('models pending startup progress, watchdog, and typed recent events',
      () {
    final model = tunnelAttentionModel(
      status: status(
        state: TunnelLifecycleStateView.starting,
        message: 'requesting VPN start',
        runtime: TunnelRuntimeView.withEvents(
          transition: const TunnelTransitionView(
            phase: TunnelTransitionPhaseView.requestingHostRuntime,
            elapsedMs: 1200,
            timeoutMs: 15000,
          ),
          hostRuntimeActive: true,
          events: const [
            TunnelRuntimeEventView(
              kind: TunnelRuntimeEventKindView.startRequested,
              observedAt: 1000,
              detail: 'requesting VPN start',
              lifecycleState: TunnelLifecycleStateView.starting,
            ),
            TunnelRuntimeEventView(
              kind: TunnelRuntimeEventKindView.startDelivered,
              observedAt: 1001,
              detail: 'start service requested',
            ),
            TunnelRuntimeEventView(
              kind: TunnelRuntimeEventKindView.lifecycleChanged,
              observedAt: 1002,
              detail: 'service created',
              lifecycleState: TunnelLifecycleStateView.starting,
            ),
            TunnelRuntimeEventView(
              kind: TunnelRuntimeEventKindView.lifecycleChanged,
              observedAt: 1003,
              detail: 'VPN running',
              lifecycleState: TunnelLifecycleStateView.running,
            ),
            TunnelRuntimeEventView(
              kind: TunnelRuntimeEventKindView.stopped,
              observedAt: 1004,
              detail: 'stopped',
            ),
          ],
        ),
      ),
      hostDiagnostics: null,
    );

    expect(model.body, TunnelAttentionBodyKind.pending);
    expect(model.lines.map((line) => line.kind), [
      TunnelAttentionLineKind.serviceState,
      TunnelAttentionLineKind.startProgress,
      TunnelAttentionLineKind.watchdog,
      TunnelAttentionLineKind.event,
      TunnelAttentionLineKind.event,
      TunnelAttentionLineKind.event,
      TunnelAttentionLineKind.event,
    ]);
    expect(model.lines.first.serviceActive, isTrue);
    final progress = model.lines[1];
    expect(progress.startRequestElapsedMs, 1200);
    expect(progress.startRequestTimeoutMs, 15000);

    final events = model.lines
        .where((line) => line.kind == TunnelAttentionLineKind.event)
        .map((line) => line.event!)
        .toList();
    expect(events.map((event) => event.raw), [
      'start service requested',
      'service created',
      'VPN running',
      'stopped',
    ]);
    expect(events[2].status, 'running');
    expect(events[2].message, 'VPN running');
    expect(events[3].hasStatus, isFalse);
  });

  test('models startup errors with typed host settings evidence', () {
    final model = tunnelAttentionModel(
      status: status(
        state: TunnelLifecycleStateView.failed,
        message: 'VPN startup did not finish within 45000ms',
        runtime: const TunnelRuntimeView(
          transition: TunnelTransitionView(
            phase: TunnelTransitionPhaseView.startingRuntime,
            elapsedMs: 45000,
            timeoutMs: 45000,
          ),
          hostRuntimeActive: true,
        ),
      ),
      hostDiagnostics: HostDiagnosticsView(
        platform: AndroidHostDiagnosticsView(
          batteryOptimization: AndroidBatteryOptimizationStateView.notExempt,
        ),
      ),
      exportDiagnosticsAvailable: true,
      appSettingsAvailable: true,
      batterySettingsAvailable: true,
    );

    expect(model.tone, TunnelAttentionTone.error);
    expect(model.icon, TunnelAttentionIconKind.error);
    expect(model.title, TunnelAttentionTitleKind.help);
    expect(model.body, TunnelAttentionBodyKind.error);
    expect(model.showExportAction, isTrue);
    expect(model.showAppSettingsAction, isTrue);
    expect(model.showBatterySettingsAction, isTrue);
    expect(model.lines.map((line) => line.kind), [
      TunnelAttentionLineKind.nextStep,
      TunnelAttentionLineKind.serviceState,
      TunnelAttentionLineKind.startProgress,
    ]);
    expect(model.lines.first.nextStep,
        TunnelAttentionNextStepKind.startupNotFinished);
  });

  test('classifies typed lifecycle next steps without localization', () {
    expect(
      tunnelAttentionNextStep(
        TunnelLifecycleStateView.failed,
        'Android did not deliver VpnService start within 15000ms',
      ),
      TunnelAttentionNextStepKind.startRequestNotDelivered,
    );
    expect(
      tunnelAttentionNextStep(
        TunnelLifecycleStateView.failed,
        'vpn permission denied',
      ),
      TunnelAttentionNextStepKind.permissionDenied,
    );
    expect(
      tunnelAttentionNextStep(
        TunnelLifecycleStateView.failed,
        'unexpected failure',
      ),
      TunnelAttentionNextStepKind.genericError,
    );
    expect(
      tunnelAttentionNextStep(
        TunnelLifecycleStateView.running,
        'VPN running',
      ),
      TunnelAttentionNextStepKind.none,
    );
  });
}

TunnelStatusView status({
  required TunnelLifecycleStateView state,
  required String message,
  required TunnelRuntimeView runtime,
}) {
  return TunnelStatusView(
    lifecycle: TunnelLifecycleView(
      state: state,
      session: const TunnelSessionIdentityView.absent(),
      artifactApply: const TunnelArtifactApplyView.notRequired(),
      failure: message.isEmpty
          ? null
          : TunnelFailureView.local(
              message: message,
              retryable: false,
            ),
    ),
    runtime: runtime,
  );
}
