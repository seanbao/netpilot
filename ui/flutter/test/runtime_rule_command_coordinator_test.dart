import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';
import 'package:netpilot/rules/runtime_mutation_coordinator.dart';
import 'package:netpilot/rules/runtime_mutation_state.dart';
import 'package:netpilot/rules/runtime_rule_command_coordinator.dart';

void main() {
  test('policy mutation commits then hydrates active profile', () async {
    final harness = _Harness();
    RuntimeMutationCommit? observedCommit;

    final update = await harness.coordinator.updatePolicy(
      _policy(),
      onCommitted: (commit) => observedCommit = commit,
    );

    expect(harness.calls, [
      'upsert_policy:profile-a:balanced:new',
      'hydrate:profile-a',
    ]);
    expect(observedCommit?.stateVersion, _version(7));
    expect(update?.workspace.runtimeConfig?.stateVersion, _version(8));
  });

  test('rule command preserves explicit create and update intent', () async {
    final create = _Harness();
    await create.coordinator.upsertRule(_draft(id: ''));
    expect(create.calls.first, 'upsert_rule:profile-a::new');

    final update = _Harness();
    await update.coordinator.upsertRule(_draft(id: 'rule-1'));
    expect(update.calls.first, 'upsert_rule:profile-a:rule-1:new');
  });

  test('clear cache uses explicit all or match scope', () async {
    final all = _Harness();
    await all.coordinator.clearAllDecisionCache();
    expect(all.calls.first, 'clear_cache:profile-a:::new');

    final one = _Harness();
    await one.coordinator.clearDecisionCacheEntry(_cache());
    expect(one.calls.first, 'clear_cache:profile-a:DOMAIN:api.example.com:new');
  });

  test('restore sends only Core-owned runtime change identity', () async {
    final harness = _Harness();

    await harness.coordinator.restoreDecisionCache(_changeWithCache());

    expect(harness.calls.first, 'restore_cache:profile-a:change-1:new');
  });

  test('skips mutation when active profile or rollback snapshot is absent',
      () async {
    final noProfile = _Harness(hasProfile: false);
    expect(await noProfile.coordinator.updatePolicy(_policy()), isNull);
    expect(noProfile.calls, isEmpty);

    final noSnapshot = _Harness();
    expect(
      await noSnapshot.coordinator.restoreDecisionCache(
        RuntimeChangeView(
          id: 'change-1',
          kind: 'decision_cache',
          action: 'clear_match',
          targetId: 'cache-1',
          matchKind: 'DOMAIN',
          matchValue: 'api.example.com',
          selectedPath: 'Proxy',
          summary: 'removed',
          rollbackAction: 'restore_cache',
          createdAt: 1700000000,
        ),
      ),
      isNull,
    );
    expect(noSnapshot.calls, isEmpty);
  });

  test('delete requires a durable server-owned rule identity', () async {
    final harness = _Harness();
    final missing = RuleOverlayView.fromJson({
      'kind': 'DOMAIN',
      'value': 'api.example.com',
      'candidate_paths': [
        {'type': 'direct'},
      ],
    });

    expect(await harness.coordinator.deleteRule(missing), isNull);
    expect(harness.calls, isEmpty);
  });

  test('diagnostic clearing uses the same compact mutation pipeline', () async {
    final harness = _Harness();

    final update = await harness.coordinator.clearRuntimeDiagnostics();

    expect(harness.calls, [
      'clear_diagnostics:profile-a:new',
      'hydrate:profile-a',
    ]);
    expect(update?.workspace.runtimeConfig?.stateVersion, _version(8));
  });
}

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );

class _Harness {
  _Harness({bool hasProfile = true})
      : profile = hasProfile ? _profile('profile-a') : null {
    final runtimeMutation = RuntimeMutationCoordinator(
      current: () => ProfileWorkspaceSnapshot(
        profile: profile,
        catalog: null,
        runtimeConfig: null,
        compiledPreview: const CompiledProfilePreview.empty(),
        pathProbeResult: null,
      ),
      hydrateRuntimeConfig: (profileId) async {
        calls.add('hydrate:$profileId');
        return _runtimeConfig();
      },
      recovery: RuntimeMutationRecoveryCoordinator(),
    );
    coordinator = RuntimeRuleCommandCoordinator(
      currentProfile: () => profile,
      runtimeMutation: runtimeMutation,
      upsertRuntimePolicy: _upsertRuntimePolicy,
      upsertRuleOverlay: _upsertRuleOverlay,
      deleteRuleOverlay: _deleteRuleOverlay,
      clearDecisionCache: _clearDecisionCache,
      restoreDecisionCache: _restoreDecisionCache,
      clearRuntimeDiagnostics: _clearRuntimeDiagnostics,
    );
  }

  final ProfileView? profile;
  final calls = <String>[];
  late final RuntimeRuleCommandCoordinator coordinator;

  Future<RuntimeMutationCommit> _upsertRuntimePolicy(
    String profileId,
    RuntimePolicyView policy, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add(
        'upsert_policy:$profileId:${policy.strategy}:${_resume(resumeHandle)}');
    return _commit(
      common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
      resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> _upsertRuleOverlay(
    String profileId,
    RuleOverlayDraft draft, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('upsert_rule:$profileId:${draft.id}:${_resume(resumeHandle)}');
    return _commit(
      common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
      resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> _deleteRuleOverlay(
    String profileId,
    String ruleId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('delete_rule:$profileId:$ruleId:${_resume(resumeHandle)}');
    return _commit(
      common.Operation.OPERATION_DELETE_RULE_OVERLAY,
      resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> _clearDecisionCache(
    String profileId, {
    String? matchKind,
    String? matchValue,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add(
      'clear_cache:$profileId:${matchKind ?? ''}:${matchValue ?? ''}:${_resume(resumeHandle)}',
    );
    return _commit(
      common.Operation.OPERATION_CLEAR_DECISION_CACHE,
      resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> _restoreDecisionCache(
    String profileId,
    String runtimeChangeId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add(
      'restore_cache:$profileId:$runtimeChangeId:${_resume(resumeHandle)}',
    );
    return _commit(
      common.Operation.OPERATION_RESTORE_DECISION_CACHE,
      resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> _clearRuntimeDiagnostics(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('clear_diagnostics:$profileId:${_resume(resumeHandle)}');
    return _commit(
      common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
      resumeHandle,
    );
  }

  String _resume(NetPilotMutationHandle? handle) =>
      handle == null ? 'new' : handle.logicalId;
}

RuntimeMutationCommit _commit(
  common.Operation operation,
  NetPilotMutationHandle? resumeHandle,
) {
  final handle = resumeHandle ??
      NetPilotMutationHandle(
        common.MutationRef(
          logicalId: 'm1:1000:2000:11111111111111111111111111111111',
          operation: operation,
          payloadFingerprint:
              'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
          createdUnixMs: Int64(1000),
          expiresUnixMs: Int64(2000),
        ),
      );
  return RuntimeMutationCommit(
    profileId: 'profile-a',
    handle: handle,
    stateVersion: _version(7),
  );
}

RuntimeConfigView _runtimeConfig() => RuntimeConfigView.fromJson({
      'profile_id': 'profile-a',
      'state_version': _version(8).toJson(),
      'runtime_policy': {'enabled': true, 'strategy': 'balanced'},
    });

ProfileView _profile(String id) => ProfileView.fromJson({
      'id': id,
      'source_name': '$id.yaml',
      'config_hash': 'hash-$id',
    });

RuntimePolicyView _policy() => RuntimePolicyView(
      enabled: true,
      candidatePaths: [PathRefView(type: 'direct', name: '')],
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    );

RuleOverlayDraft _draft({required String id}) => RuleOverlayDraft(
      id: id,
      kind: 'DOMAIN',
      value: 'api.example.com',
      strategy: 'balanced',
      candidatePaths: [PathRefView(type: 'proxy_group', name: 'Proxy')],
    );

DecisionCacheView _cache() => DecisionCacheView.fromJson({
      'id': 'cache-1',
      'match_kind': 'DOMAIN',
      'match_value': 'api.example.com',
      'selected_path': {'type': 'proxy_group', 'name': 'Proxy'},
      'strategy': 'latency_first',
    });

RuntimeChangeView _changeWithCache() => RuntimeChangeView(
      id: 'change-1',
      kind: 'decision_cache',
      action: 'clear_match',
      targetId: 'cache-1',
      matchKind: 'DOMAIN',
      matchValue: 'api.example.com',
      selectedPath: 'Proxy',
      summary: 'removed',
      rollbackAction: 'restore_cache',
      previousDecisionCache: _cache(),
      createdAt: 1700000000,
    );
