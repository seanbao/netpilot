import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/connection_readiness.dart';
import 'package:netpilot/diagnostics/path_diagnostics_panel_model.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('uses probe action with verification attention before any probe', () {
    final model = pathDiagnosticsPanelModel(
      profile: profile(),
      busy: false,
      tunnelStatus: runningStatus(),
      result: null,
      exportingDiagnostics: false,
    );

    expect(model.primaryAction, PathDiagnosticsPrimaryActionKind.probePaths);
    expect(model.primaryActionEnabled, isTrue);
    expect(model.primaryActionShowsProgress, isFalse);
    expect(model.exportDiagnosticsEnabled, isTrue);
    expect(model.showSecondaryAction, isFalse);
    expect(model.probeInputEnabled, isTrue);
    expect(model.probePresetEnabled, isTrue);
    expect(model.showTunnelDetails, isTrue);
    expect(model.showTunnelDiagnostics, isTrue);
    expect(model.attention, PathDiagnosticsAttentionKind.runtime);
    expect(model.diagnosticState, 'running_data_plane_unverified');
    expect(model.resultItems, isEmpty);
  });

  test('shows runtime attention when every path probe fails', () {
    final result = pathProbeResult(okCount: 0);
    final model = pathDiagnosticsPanelModel(
      profile: profile(),
      busy: false,
      tunnelStatus: runningStatus(),
      result: result,
      exportingDiagnostics: false,
    );

    expect(model.primaryAction, PathDiagnosticsPrimaryActionKind.probePaths);
    expect(model.diagnosticState, 'path_probe_all_failed');
    expect(model.showTunnelDetails, isTrue);
    expect(model.showTunnelDiagnostics, isTrue);
    expect(model.attention, PathDiagnosticsAttentionKind.runtime);
    expect(model.resultItems, result.results);
  });

  test('shows tunnel attention and cancel action while startup is pending', () {
    final model = pathDiagnosticsPanelModel(
      profile: profile(),
      busy: false,
      tunnelStatus: tunnelStatusFixture(
        state: TunnelLifecycleStateView.starting,
        message: 'requesting VPN start',
        transitionPhase: TunnelTransitionPhaseView.requestingHostRuntime,
        transitionElapsedMs: 500,
      ),
      result: null,
      exportingDiagnostics: false,
    );

    expect(model.primaryAction, PathDiagnosticsPrimaryActionKind.startTunnel);
    expect(model.primaryActionEnabled, isFalse);
    expect(model.primaryActionShowsProgress, isTrue);
    expect(model.showSecondaryAction, isTrue);
    expect(model.secondaryActionEnabled, isTrue);
    expect(model.showTunnelDetails, isTrue);
    expect(model.showTunnelDiagnostics, isTrue);
    expect(model.attention, PathDiagnosticsAttentionKind.tunnel);
    expect(model.diagnosticState, 'starting');
  });

  test(
      'keeps exact pending VPN start cancellable while other controls are busy',
      () {
    final model = pathDiagnosticsPanelModel(
      profile: profile(),
      busy: true,
      tunnelStatus: tunnelStatusFixture(
        state: TunnelLifecycleStateView.awaitingAuthorization,
        message: 'waiting',
      ),
      result: pathProbeResult(okCount: 1),
      exportingDiagnostics: true,
    );

    expect(model.exportDiagnosticsEnabled, isFalse);
    expect(model.exportDiagnosticsInProgress, isTrue);
    expect(model.primaryAction, PathDiagnosticsPrimaryActionKind.startTunnel);
    expect(model.primaryActionEnabled, isFalse);
    expect(model.primaryActionShowsProgress, isTrue);
    expect(model.showSecondaryAction, isTrue);
    expect(model.secondaryActionEnabled, isTrue);
    expect(model.probeInputEnabled, isFalse);
    expect(model.probePresetEnabled, isFalse);
    expect(model.attention, PathDiagnosticsAttentionKind.tunnel);
    expect(model.resultItems.length, 2);

    final stopping = pathDiagnosticsPanelModel(
      profile: profile(),
      busy: true,
      stopInProgress: true,
      tunnelStatus: tunnelStatusFixture(
        state: TunnelLifecycleStateView.awaitingAuthorization,
        message: 'waiting',
      ),
      result: pathProbeResult(okCount: 1),
      exportingDiagnostics: true,
    );
    expect(stopping.showSecondaryAction, isTrue);
    expect(stopping.secondaryActionEnabled, isFalse);
  });

  test('failed tunnel without a session exposes authoritative status recheck',
      () {
    final model = pathDiagnosticsPanelModel(
      profile: profile(),
      busy: false,
      tunnelStatus: tunnelStatusFixture(
        state: TunnelLifecycleStateView.failed,
        message: 'start failed',
      ),
      result: null,
      exportingDiagnostics: false,
    );

    expect(model.action.hasSecondaryAction, isTrue);
    expect(
      model.action.secondaryButtonKind,
      TunnelSecondaryButtonKind.recheckStatus,
    );
    expect(model.showSecondaryAction, isTrue);
    expect(model.secondaryActionEnabled, isTrue);
  });

  test('requires a profile before starting a stopped tunnel', () {
    final model = pathDiagnosticsPanelModel(
      profile: null,
      busy: false,
      tunnelStatus: tunnelStatusFixture(),
      result: null,
      exportingDiagnostics: false,
    );

    expect(model.primaryAction, PathDiagnosticsPrimaryActionKind.startTunnel);
    expect(model.primaryActionEnabled, isFalse);
    expect(model.primaryActionShowsProgress, isFalse);
    expect(model.showTunnelDetails, isFalse);
    expect(model.diagnosticState, 'stopped');
    expect(model.action.startButtonKind.name, 'profileRequired');
  });
}

ProfileView profile() {
  return ProfileView(
    id: 'profile',
    sourceName: 'profile.yaml',
    configHash: 'hash',
    engine: 'mihomo',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
  );
}

TunnelStatusView runningStatus() {
  return tunnelStatusFixture(
    state: TunnelLifecycleStateView.running,
    message: 'VPN running',
    hostRuntimeActive: true,
    ingressActive: true,
    controlEndpointActive: true,
    monitor: const RuntimeMonitorStatusView(
      connectionState: RuntimeMonitorConnectionStateView.connected,
    ),
  );
}

PathProbeResultView pathProbeResult({required int okCount}) {
  return PathProbeResultView(
    url: 'https://www.google.com',
    expected: '200-599',
    pathSource: 'available_paths',
    recordSamples: true,
    samplesRecorded: true,
    sampleCount: 2,
    sampleError: '',
    cacheUpdated: false,
    reloadRequested: false,
    pathCountTotal: 2,
    maxPaths: 0,
    pathsTruncated: false,
    results: [
      PathProbeItemView(
        path: PathRefView(type: 'direct', name: ''),
        tag: 'direct',
        ok: okCount > 0,
        delayMs: okCount > 0 ? 12 : -1,
        statusCode: okCount > 0 ? 200 : 0,
        expected: '200-599',
        error: okCount > 0 ? '' : 'timeout',
      ),
      PathProbeItemView(
        path: PathRefView(type: 'selector', name: 'Proxy'),
        tag: 'Proxy',
        ok: okCount > 1,
        delayMs: okCount > 1 ? 260 : -1,
        statusCode: okCount > 1 ? 200 : 0,
        expected: '200-599',
        error: okCount > 1 ? '' : 'failed',
      ),
    ],
  );
}
