import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';
import 'package:netpilot/rules/runtime_mutation_state.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('only the same pending intent can explicitly resume its handle', () {
    final recovery = RuntimeMutationRecoveryCoordinator();
    final intent = _intent('balanced');
    final handle = _handle();

    expect(recovery.claim(intent).kind,
        RuntimeMutationRecoveryClaimKind.newMutation);
    recovery.mutationNeedsResume(
      intent,
      NetPilotMutationPendingException(handle: handle, message: 'lost'),
    );
    expect(
      () => recovery.claim(_intent('latency_first')),
      throwsA(isA<RuntimeMutationRecoveryException>()),
    );
    final resume = recovery.claim(intent);
    expect(resume.kind, RuntimeMutationRecoveryClaimKind.resumeMutation);
    expect(resume.resumeHandle?.logicalId, handle.logicalId);
  });

  test('committed state exposes hydration only and completes after UI apply',
      () {
    final recovery = RuntimeMutationRecoveryCoordinator();
    final intent = _intent('balanced');
    recovery.claim(intent);
    recovery.mutationCommitted(intent, _commit());

    final claim = recovery.claim(intent);
    expect(claim.requiresMutation, isFalse);
    expect(claim.committed?.commit.stateVersion, _version(7));
    recovery.complete(intent);
    expect(recovery.pending, isNull);
  });

  test('hydrated save update keeps Core snapshot separate from platform state',
      () {
    var hydrationCompleted = false;
    final config = RuntimeConfigView.fromJson({
      'profile_id': 'profile-a',
      'state_version': _version(8).toJson(),
      'runtime_policy': {'enabled': true, 'strategy': 'manual_order'},
    });
    final update = RuntimeConfigMutationSaveUpdate.fromHydratedConfig(
      current: _workspace(),
      config: config,
      committedVersion: _version(7),
      completeHydration: () => hydrationCompleted = true,
    );

    expect(update.workspace.runtimeConfig, same(config));
    expect(update.committedVersion, _version(7));
    expect(update.uiUpdate.notice?.kind, UiMessageKind.runtimeApplyCommitted);
    expect(update.uiUpdate.tunnelAction, isNull);
    update.completeHydration();
    expect(hydrationCompleted, isTrue);
  });

  test('preserved operation strips stale notice but keeps authorities', () {
    final status = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      message: 'VPN running',
    );
    void completeHydration() {}
    final base = RuntimeConfigMutationSaveUpdate.fromHydratedConfig(
      current: _workspace(),
      config: RuntimeConfigView.fromJson({
        'profile_id': 'profile-a',
        'state_version': _version(8).toJson(),
        'runtime_policy': {'enabled': true, 'strategy': 'balanced'},
      }),
      committedVersion: _version(7),
      completeHydration: completeHydration,
    );
    final result = RuntimeConfigMutationSaveUpdate(
      workspace: base.workspace,
      hydratedConfig: base.hydratedConfig,
      uiUpdate: RuntimeMutationUiUpdate.fromRuntimeReload(
        reload: RuntimeReloadView(
          smartRouting: true,
          reloadAttempted: true,
          reloadApplied: true,
          reloadReason: 'applied',
        ),
        tunnelStatus: status,
      ),
      committedVersion: base.committedVersion,
      completeHydration: completeHydration,
    );

    final preserved = runtimeMutationPreserveOperationUpdate(result: result);

    expect(preserved.workspace, same(result.workspace));
    expect(preserved.hydratedConfig, same(result.hydratedConfig));
    expect(preserved.committedVersion, same(result.committedVersion));
    expect(preserved.completeHydration, same(completeHydration));
    expect(preserved.uiUpdate.notice, isNull);
    expect(preserved.uiUpdate.tunnelAction?.status, same(status));
    expect(preserved.shouldDismissNotice, isFalse);
  });

  test('hydrated save update rejects an older current-profile snapshot', () {
    final currentRuntimeConfig = RuntimeConfigView.fromJson({
      'profile_id': 'profile-a',
      'state_version': _version(9).toJson(),
      'runtime_policy': {'enabled': true, 'strategy': 'sticky'},
    });
    final current = ProfileWorkspaceSnapshot(
      profile: _workspace().profile,
      catalog: null,
      runtimeConfig: currentRuntimeConfig,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    );
    final staleHydration = RuntimeConfigView.fromJson({
      'profile_id': 'profile-a',
      'state_version': _version(8).toJson(),
      'runtime_policy': {'enabled': true, 'strategy': 'balanced'},
    });

    expect(
      () => RuntimeConfigMutationSaveUpdate.fromHydratedConfig(
        current: current,
        config: staleHydration,
        committedVersion: _version(7),
        completeHydration: () {},
      ),
      throwsStateError,
    );
  });

  test('intent identity is stable for equal payload and differs by payload',
      () {
    expect(_intent('balanced'), _intent('balanced'));
    expect(_intent('balanced'), isNot(_intent('sticky')));
  });

  test('pre-commit failure releases the global runtime mutation slot', () {
    final recovery = RuntimeMutationRecoveryCoordinator();
    final intent = _intent('balanced');
    recovery.claim(intent);

    recovery.mutationFailed(intent);

    expect(recovery.pending, isNull);
    expect(recovery.claim(_intent('sticky')).kind,
        RuntimeMutationRecoveryClaimKind.newMutation);
  });

  test('post-commit failure retains receipt and exact retry stage', () {
    final recovery = RuntimeMutationRecoveryCoordinator();
    final intent = _intent('balanced');
    recovery.claim(intent);
    recovery.mutationCommitted(intent, _commit());

    try {
      recovery.hydrationFailed(
        intent,
        stage: 'tunnel_status',
        error: StateError('status failed'),
        stackTrace: StackTrace.current,
      );
    } on RuntimePostCommitHydrationException catch (error) {
      expect(error.hydration.stage, 'tunnel_status');
      expect(error.hydration.commit.stateVersion, _version(7));
    }
    expect(recovery.pending, isA<RuntimeCommittedNeedsHydration>());
  });

  test('resumed transport loss cannot replace the original durable handle', () {
    final recovery = RuntimeMutationRecoveryCoordinator();
    final intent = _intent('balanced');
    final first = _handle();
    recovery.claim(intent);
    recovery.mutationNeedsResume(
      intent,
      NetPilotMutationPendingException(handle: first, message: 'lost'),
    );
    recovery.claim(intent);
    final other = NetPilotMutationHandle(
      first.toProto()
        ..logicalId = 'm1:1000:2000:22222222222222222222222222222222',
    );

    expect(
      () => recovery.mutationNeedsResume(
        intent,
        NetPilotMutationPendingException(handle: other, message: 'lost again'),
      ),
      throwsA(isA<RuntimeMutationRecoveryException>()),
    );
  });

  test('completed same-payload action starts a fresh logical intent', () {
    final recovery = RuntimeMutationRecoveryCoordinator();
    final intent = _intent('balanced');
    recovery.claim(intent);
    recovery.mutationCommitted(intent, _commit());
    recovery.complete(intent);

    expect(recovery.claim(intent).kind,
        RuntimeMutationRecoveryClaimKind.newMutation);
  });
}

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );

RuntimeMutationIntent _intent(String strategy) => RuntimeMutationIntent(
      operation: RuntimeMutationOperation.upsertPolicy,
      profileId: 'profile-a',
      payload: {'strategy': strategy},
    );

NetPilotMutationHandle _handle() => NetPilotMutationHandle(
      common.MutationRef(
        logicalId: 'm1:1000:2000:11111111111111111111111111111111',
        operation: common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
        payloadFingerprint:
            'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        createdUnixMs: Int64(1000),
        expiresUnixMs: Int64(2000),
      ),
    );

RuntimeMutationCommit _commit() => RuntimeMutationCommit(
      profileId: 'profile-a',
      handle: _handle(),
      stateVersion: _version(7),
    );

ProfileWorkspaceSnapshot _workspace() => ProfileWorkspaceSnapshot(
      profile: ProfileView.fromJson({
        'id': 'profile-a',
        'source_name': 'profile-a.yaml',
        'config_hash': 'hash-a',
      }),
      catalog: null,
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    );
