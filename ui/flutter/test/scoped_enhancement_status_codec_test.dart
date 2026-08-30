import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_adapters.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;

// Codec controls only. Hand-authored metadata is not a native collection,
// execution actor, installation proof, or authority to dial/probe.
void main() {
  test('canonical 32-hex network context decodes current and stale metadata',
      () {
    for (final current in [true, false]) {
      final response = _response(_installed()..current = current);
      final status = controlV1TunnelStatusView(response)
          .runtime
          .monitor!
          .scopedEnhancement!;
      expect(status.installed, isTrue);
      expect(status.current, current);
      expect(status.scopeCount, 2);
      expect(status.validUntilUnixMs, 20000);
      expect(status.tcpOnly, isTrue);
    }
  });
  test('UDP availability and partial sniff blocking survive the wire', () {
    for (final (enabled, blocked) in [
      (true, false),
      (true, true),
      (false, true)
    ]) {
      final response = _response(_installed()
        ..tcpOnly = !enabled
        ..udpEnabled = enabled
        ..udpSniffBlocked = blocked);
      final wire = pb.TunnelStatusResponse.fromBuffer(response.writeToBuffer());
      final status =
          controlV1TunnelStatusView(wire).runtime.monitor!.scopedEnhancement!;
      expect(status.tcpOnly, !enabled);
      expect(status.udpEnabled, enabled);
      expect(status.udpSniffBlocked, blocked);
    }
  });
  test('empty metadata remains distinct from absent optional status', () {
    final response = _response(pb.ScopedEnhancementExecutionStatus(
        installed: false, current: false, tcpOnly: true));
    expect(
        controlV1TunnelStatusView(response)
            .runtime
            .monitor!
            .scopedEnhancement!
            .installed,
        isFalse);
    response.runtime.monitor.clearScopedEnhancement();
    expect(
        controlV1TunnelStatusView(response).runtime.monitor!.scopedEnhancement,
        isNull);
  });
  test('64-hex and noncanonical network identities remain rejected', () {
    for (final id in [
      'network:${'c' * 64}',
      'network:${'c' * 31}',
      'network:${'c' * 33}',
      'network:${'C' * 32}',
      'network:guessed',
      ''
    ]) {
      expect(
          () => controlV1TunnelStatusView(
              _response(_installed()..networkContextId = id)),
          throwsFormatException,
          reason: id);
    }
  });
  test(
      'network-width repair keeps presence, counters, and source fences strict',
      () {
    final mutations = <void Function(pb.ScopedEnhancementExecutionStatus)>[
      (s) => s.clearInstalled(),
      (s) => s.clearCurrent(),
      (s) => s.clearTcpOnly(),
      (s) => s.tcpOnly = false,
      (s) => s.udpEnabled = true,
      (s) => s
        ..current = false
        ..udpSniffBlocked = true,
      (s) => s.scopeCount = 0,
      (s) => s.scopeCount = 65,
      (s) => s.ownerEpoch = 'guessed',
      (s) => s.loadedArtifactSha256 = '',
      (s) => s.validUntilUnixMs = Int64.ZERO,
      (s) => s.androidNetworkGeneration = Int64.ZERO,
      (s) => s.networkGeneration = Int64.ZERO,
      (s) => s.dnsEpoch = Int64.ZERO,
      (s) => s.routeEpoch = Int64.ZERO,
      (s) => s.nativeEpoch = Int64.ZERO,
      (s) => s.ruleRevision = '',
      (s) => s.proxyRevision = '',
    ];
    for (final change in mutations) {
      final s = _installed();
      change(s);
      expect(
          () => controlV1TunnelStatusView(_response(s)), throwsFormatException);
    }
  });
}

pb.ScopedEnhancementExecutionStatus _installed() =>
    pb.ScopedEnhancementExecutionStatus(
      installed: true,
      current: true,
      scopeCount: 2,
      ownerEpoch: 'rm1:${'a' * 32}:1',
      loadedArtifactSha256: 'sha256:${'b' * 64}',
      validUntilUnixMs: Int64(20000),
      tcpOnly: true,
      networkContextId: 'network:${'c' * 32}',
      androidNetworkGeneration: Int64(1),
      networkGeneration: Int64(2),
      dnsEpoch: Int64(3),
      routeEpoch: Int64(4),
      nativeEpoch: Int64(7),
      ruleRevision: 'sha256:${'d' * 64}',
      proxyRevision: 'sha256:${'e' * 64}',
    );

pb.TunnelStatusResponse _response(pb.ScopedEnhancementExecutionStatus status) =>
    pb.TunnelStatusResponse(
      lifecycle: pb.TunnelLifecycleSnapshot(
        state: pb.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
        session: pb.TunnelSessionExpectation(absent: true),
        hostStateVersion: pb.HostStateVersion(
            lineage: 'h1:${'a' * 32}', generation: Int64(1)),
        artifactApply: pb.TunnelArtifactApplySnapshot(
          state: pb.TunnelArtifactApplyState
              .TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED,
          recoveryRequired: false,
        ),
      ),
      runtime: pb.TunnelRuntimeSnapshot(
        transition: pb.TunnelTransitionSnapshot(
            phase: pb.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_IDLE),
        monitor: pb.RuntimeMonitorStatus(
          connectionState: pb.RuntimeMonitorConnectionState
              .RUNTIME_MONITOR_CONNECTION_STATE_STOPPED,
          scopedEnhancement: status,
        ),
      ),
    );
