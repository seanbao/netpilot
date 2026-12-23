import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/connection_readiness.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('catalog replacement retires only the old profile guidance', () {
    final issue = networkStartFailureFixture(
        metadata: const {'vpn_start_config': 'PROVIDERS_UNAVAILABLE'});
    final target = issue.lifecycle.artifactApply.targetCoreStateVersion!;
    final newer = CoreStateVersionView(
        lineage: target.lineage, generation: target.generation + 1);
    final restored = CoreStateVersionView(
        lineage: 's1:22222222222222222222222222222222', generation: 1);
    expect(issue.forCatalog(target).lastStartNetworkIssue,
        StartNetworkIssue.providers);
    expect(issue.forCatalog(null), same(issue));
    for (final catalog in [newer, restored]) {
      final display = issue.forCatalog(catalog);
      expect(display.lastStartNetworkIssue, isNull);
      expect(display.forCatalog(catalog), same(display));
      expect(display.forCatalog(target).lastStartNetworkIssue,
          StartNetworkIssue.providers);
      expect(display.lifecycle, same(issue.lifecycle));
      expect(display.runtime, same(issue.runtime));
      expect(display.lifecycle.failure, isNotNull);
      expect(
          networkStartFailureFixture()
              .forCatalog(catalog)
              .lastStartNetworkIssue,
          StartNetworkIssue.unvalidated);
    }
    expect(issue.lastStartNetworkIssue, StartNetworkIssue.providers);
  });

  test('service cleanup outlives the stopped VPN and keeps the same retry hint',
      () {
    for (final active in [true, false]) {
      final status = networkStartFailureFixture(hostActive: active);
      expect(status.lastStartNetworkIssue, StartNetworkIssue.unvalidated);
      expect(vpnReadiness(hasProfile: true, tunnelStatus: status).state,
          VpnReadinessState.ready);
    }
  });

  test('a stopped startup timeout only offers the existing retry action', () {
    for (final reason in [
      'UNVALIDATED',
      'NO_INTERNET',
      'SUSPENDED',
      'BLOCKED',
      'AWAITING_NETWORK',
      'LOST',
      'DNS_MISSING',
      'CALLBACK_UNAVAILABLE'
    ]) {
      final status = networkStartFailureFixture(reason: reason);
      expect(status.lastStartNetworkIssue, isNotNull);
      final action =
          TunnelActionState(status: status, hasProfile: true, busy: false);
      expect(action.startButtonKind, TunnelStartButtonKind.retry);
      expect(action.canStart, isTrue);
      expect(action.hasSecondaryAction, isFalse);
      expect(
          TunnelActionState(status: status, hasProfile: true, busy: true)
              .canStart,
          isFalse);
      expect(
          TunnelActionState(
                  status: status,
                  hasProfile: true,
                  busy: false,
                  startInProgress: true)
              .startButtonKind,
          TunnelStartButtonKind.pendingStatus);
    }
  });

  test('startup hints require the same failed apply and stopped Host outcome',
      () {
    for (final status in [
      networkStartFailureFixture(reason: 'OTHER'),
      networkStartFailureFixture(reason: 'PROVIDERS_UNAVAILABLE'),
      networkStartFailureFixture(
          metadata: const {'vpn_start_config': 'unknown'}),
      networkStartFailureFixture(metadata: const {
        'vpn_start_config': 'PROVIDERS_UNAVAILABLE',
        'vpn_start_network': 'DNS_MISSING'
      }),
      networkStartFailureFixture(origin: 1),
      networkStartFailureFixture(code: 3),
      networkStartFailureFixture(mismatched: true),
      networkStartFailureFixture(retryable: true),
      networkStartFailureFixture(recovery: true),
      networkStartFailureFixture(ingress: true),
      networkStartFailureFixture(state: TunnelLifecycleStateView.running),
      networkStartFailureFixture(state: TunnelLifecycleStateView.starting),
      networkStartFailureFixture(state: TunnelLifecycleStateView.stopping),
      TunnelStatusView.stopped(),
    ]) {
      expect(status.lastStartNetworkIssue, isNull);
    }
  });

  test(
      'notification readiness only requires settings when permission is denied',
      () {
    final unknown = notificationReadiness(null);
    expect(unknown.state, NotificationReadinessState.unknown);
    expect(unknown.ok, isFalse);
    expect(unknown.needsSystemSettings, isFalse);

    final notRequired = notificationReadiness(
      NotificationPermissionView(
        granted: false,
        required: false,
        requested: false,
      ),
    );
    expect(notRequired.state, NotificationReadinessState.notRequired);
    expect(notRequired.ok, isTrue);

    final ready = notificationReadiness(
      NotificationPermissionView(
        granted: true,
        required: true,
        requested: true,
      ),
    );
    expect(ready.state, NotificationReadinessState.ready);
    expect(ready.ok, isTrue);

    final missing = notificationReadiness(
      NotificationPermissionView(
        granted: false,
        required: true,
        requested: true,
      ),
    );
    expect(missing.state, NotificationReadinessState.missing);
    expect(missing.ok, isFalse);
    expect(missing.needsSystemSettings, isTrue);
  });

  test('vpn readiness separates healthy running from broken running', () {
    expect(
      vpnReadiness(
        hasProfile: false,
        tunnelStatus: status(TunnelLifecycleStateView.stopped),
      ).state,
      VpnReadinessState.profileRequired,
    );
    expect(
      vpnReadiness(
        hasProfile: true,
        tunnelStatus: status(TunnelLifecycleStateView.stopped),
      ).state,
      VpnReadinessState.ready,
    );
    expect(
      vpnReadiness(
        hasProfile: true,
        tunnelStatus: status(TunnelLifecycleStateView.starting),
      ).state,
      VpnReadinessState.pending,
    );
    expect(
      vpnReadiness(
        hasProfile: true,
        tunnelStatus: status(TunnelLifecycleStateView.failed),
      ).state,
      VpnReadinessState.error,
    );

    final healthy = vpnReadiness(
      hasProfile: true,
      tunnelStatus: status(
        TunnelLifecycleStateView.running,
        tunActive: true,
        commandServerActive: true,
      ),
    );
    expect(healthy.state, VpnReadinessState.runningHealthy);
    expect(healthy.ok, isTrue);

    final unhealthy = vpnReadiness(
      hasProfile: true,
      tunnelStatus: status(
        TunnelLifecycleStateView.running,
        tunActive: true,
        commandServerActive: false,
      ),
    );
    expect(unhealthy.state, VpnReadinessState.runningUnhealthy);
    expect(unhealthy.ok, isFalse);
  });

  test('tunnel action state gates start stop cancel and retry consistently',
      () {
    var action = actionState(TunnelLifecycleStateView.stopped);
    expect(action.canStart, isTrue);
    expect(action.canRunSecondaryAction, isFalse);
    expect(action.startButtonKind, TunnelStartButtonKind.startVpn);

    action = actionState(
      TunnelLifecycleStateView.stopped,
      hasProfile: false,
    );
    expect(action.canStart, isFalse);
    expect(action.startButtonKind, TunnelStartButtonKind.profileRequired);

    action = actionState(TunnelLifecycleStateView.running, busy: true);
    expect(action.canStart, isFalse);
    expect(action.canRunSecondaryAction, isTrue);
    expect(action.secondaryButtonKind, TunnelSecondaryButtonKind.stop);

    action = actionState(
      TunnelLifecycleStateView.running,
      busy: true,
      stopInProgress: true,
    );
    expect(action.canRunSecondaryAction, isFalse);

    action = actionState(TunnelLifecycleStateView.starting);
    expect(action.canStart, isFalse);
    expect(action.canCancelStart, isTrue);
    expect(action.startButtonKind, TunnelStartButtonKind.pendingStatus);
    expect(action.secondaryButtonKind, TunnelSecondaryButtonKind.cancelStart);

    action = actionState(TunnelLifecycleStateView.starting, busy: true);
    expect(action.canStart, isFalse);
    expect(action.canCancelStart, isTrue);
    expect(action.canRunSecondaryAction, isTrue);

    action = actionState(
      TunnelLifecycleStateView.starting,
      busy: true,
      stopInProgress: true,
    );
    expect(action.canCancelStart, isFalse);
    expect(action.canRunSecondaryAction, isFalse);

    action = actionState(
      TunnelLifecycleStateView.starting,
      busy: true,
      hasSession: false,
    );
    expect(action.canCancelStart, isFalse);

    action = actionState(TunnelLifecycleStateView.stopping);
    expect(action.canStart, isFalse);
    expect(action.canRunSecondaryAction, isFalse);
    expect(action.startButtonKind, TunnelStartButtonKind.stopping);

    action = actionState(TunnelLifecycleStateView.failed);
    expect(action.canStart, isTrue);
    expect(action.hasSecondaryAction, isTrue);
    expect(action.canRunSecondaryAction, isTrue);
    expect(action.startButtonKind, TunnelStartButtonKind.retry);
    expect(
      action.secondaryButtonKind,
      TunnelSecondaryButtonKind.recheckStatus,
    );

    action = actionState(
      TunnelLifecycleStateView.failed,
      hasSession: false,
    );
    expect(action.canStart, isTrue);
    expect(action.hasSecondaryAction, isTrue);
    expect(action.canRunSecondaryAction, isTrue);

    action = actionState(
      TunnelLifecycleStateView.failed,
      hasSession: true,
    );
    expect(action.hasRetainedRecoveryOwner, isTrue);
    expect(action.canStart, isFalse);
    expect(action.hasSecondaryAction, isTrue);
    expect(action.canRunSecondaryAction, isTrue);
    expect(
      action.secondaryButtonKind,
      TunnelSecondaryButtonKind.stopRecovery,
    );

    action = actionState(TunnelLifecycleStateView.failed, busy: true);
    expect(action.canRunSecondaryAction, isTrue);

    action = actionState(
      TunnelLifecycleStateView.failed,
      failureResolutionInProgress: true,
    );
    expect(action.hasSecondaryAction, isTrue);
    expect(action.canRunSecondaryAction, isFalse);

    action = actionState(
      TunnelLifecycleStateView.failed,
      corruptSession: true,
    );
    expect(
      action.secondaryButtonKind,
      TunnelSecondaryButtonKind.recoverSession,
    );
    expect(action.canRunSecondaryAction, isTrue);

    action = actionState(TunnelLifecycleStateView.stopped, busy: true);
    expect(action.canStart, isFalse);
    expect(action.canRunSecondaryAction, isFalse);
  });

  test('an unsettled stop keeps start closed after status reaches stopped', () {
    final action = actionState(
      TunnelLifecycleStateView.stopped,
      stopInProgress: true,
    );

    expect(action.canStart, isFalse);
  });

  test('connection readiness aggregates profile paths notification and tunnel',
      () {
    final readiness = connectionReadiness(
      profile: profile(),
      runtimeConfig: runtimeConfig(paths: [
        PathRefView(type: 'direct', name: ''),
        PathRefView(type: 'selector', name: 'Proxy'),
      ]),
      tunnelStatus: status(TunnelLifecycleStateView.stopped),
      notificationPermission: NotificationPermissionView(
        granted: true,
        required: true,
        requested: true,
      ),
      busy: false,
    );

    expect(readiness.hasProfile, isTrue);
    expect(readiness.profileSourceName, 'profile.yaml');
    expect(readiness.hasPaths, isTrue);
    expect(readiness.pathCount, 2);
    expect(readiness.notification.state, NotificationReadinessState.ready);
    expect(readiness.vpn.state, VpnReadinessState.ready);
    expect(readiness.action.canStart, isTrue);
  });

  test('connection readiness marks running without command server unhealthy',
      () {
    final readiness = connectionReadiness(
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      tunnelStatus: status(
        TunnelLifecycleStateView.running,
        tunActive: true,
        commandServerActive: false,
      ),
      notificationPermission: null,
      busy: false,
    );

    expect(readiness.vpn.state, VpnReadinessState.runningUnhealthy);
    expect(readiness.vpn.ok, isFalse);
    expect(readiness.action.canStart, isFalse);
    expect(readiness.action.canRunSecondaryAction, isTrue);
  });
}

TunnelStatusView status(
  TunnelLifecycleStateView state, {
  bool tunActive = false,
  bool commandServerActive = false,
}) {
  return tunnelStatusFixture(
    state: state,
    ingressActive: tunActive,
    controlEndpointActive: commandServerActive,
  );
}

TunnelActionState actionState(
  TunnelLifecycleStateView state, {
  bool hasProfile = true,
  bool busy = false,
  bool stopInProgress = false,
  bool failureResolutionInProgress = false,
  bool? hasSession,
  bool corruptSession = false,
}) {
  final useSession = hasSession ??
      (state == TunnelLifecycleStateView.awaitingAuthorization ||
          state == TunnelLifecycleStateView.starting ||
          state == TunnelLifecycleStateView.running ||
          state == TunnelLifecycleStateView.stopping);
  return TunnelActionState(
    status: tunnelStatusFixture(
        state: state,
        sessionIdentity: corruptSession
            ? TunnelSessionIdentityView.corrupt(
                CorruptTunnelSnapshotView(
                  sha256: List.filled(64, 'c').join(),
                  sizeBytes: 128,
                ),
              )
            : useSession
                ? TunnelSessionIdentityView.session(
                    TunnelSessionCursorView(
                      opaqueId: 'session-1',
                      generation: 1,
                      revision: 1,
                      updatedAt: 1,
                    ),
                  )
                : const TunnelSessionIdentityView.absent()),
    hasProfile: hasProfile,
    busy: busy,
    stopInProgress: stopInProgress,
    failureResolutionInProgress: failureResolutionInProgress,
  );
}

ProfileView profile() {
  return ProfileView(
    id: 'profile-1',
    sourceName: 'profile.yaml',
    configHash: 'abc123',
    engine: 'mihomo',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
  );
}

RuntimeConfigView runtimeConfig({
  List<PathRefView> paths = const [],
}) {
  return RuntimeConfigView(
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    ),
    runtimePolicy: RuntimePolicyView(
      enabled: true,
      candidatePaths: paths,
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    ),
    availablePaths: paths,
    ruleOverlays: const [],
    decisionCache: const [],
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0,
  );
}
