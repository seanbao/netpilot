import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';
import 'package:netpilot/rules/runtime_mutation_action_coordinator.dart';
import 'package:netpilot/rules/rule_draft_store.dart';
import 'package:netpilot/rules/runtime_mutation_coordinator.dart';
import 'package:netpilot/rules/runtime_mutation_state.dart';
import 'package:netpilot/rules/runtime_rule_action_coordinator.dart';
import 'package:netpilot/rules/runtime_rule_command_coordinator.dart';

void main() {
  test('configuration revision survives telemetry and stamps reviewed draft',
      () async {
    final harness = _Harness(
        runtimeConfig:
            _runtimeConfig().copyWith(configurationRevision: 'config-a'));
    await harness.action.reviewAndAddRuleOverlay(
      draft: _draft(),
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      editRule: (draft, paths, {required isCurrent, draftSession}) async {
        harness.runtimeConfig =
            harness.runtimeConfig!.copyWith(stateVersion: _version(99));
        expect(isCurrent(), isTrue);
        return draft;
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );
    expect(harness.lastDraft!.expectedConfigurationRevision, 'config-a');
    expect(harness.events, contains('upsert_rule:profile-a:rule-1'));
  });

  test(
      'configuration change requires review and a changed Profile cannot adopt',
      () async {
    final harness = _Harness(
        runtimeConfig:
            _runtimeConfig().copyWith(configurationRevision: 'config-a'));
    var expired = false;
    await harness.action.reviewAndAddRuleOverlay(
      draft: _draft(),
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      draftStore: _DraftStore(),
      onExpired: () => expired = true,
      editRule: (draft, paths, {required isCurrent, draftSession}) async {
        final previous = draftSession!.reviewedBaseline;
        harness.runtimeConfig =
            harness.runtimeConfig!.copyWith(configurationRevision: 'config-b');
        expect(isCurrent(), isFalse);
        final newBaseline = draftSession.currentBaseline()!;
        harness.profile = _profile('profile-b');
        harness.runtimeConfig = _runtimeConfig(profileId: 'profile-b')
            .copyWith(configurationRevision: 'other');
        expect(draftSession.adoptReview(newBaseline), isFalse);
        expect(draftSession.reviewedBaseline, same(previous));
        return draft;
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );
    expect(expired, isTrue);
    expect(harness.lastDraft, isNull);
  });

  for (final failCommit in [false, true]) {
    test('draft cleanup requires an actual commit: fail=$failCommit', () async {
      final harness = _Harness(
          runtimeConfig:
              _runtimeConfig().copyWith(configurationRevision: 'config-a'))
        ..failUpsert = failCommit;
      final store = _DraftStore();
      final operation = harness.action.reviewAndAddRuleOverlay(
        draft: _draft(),
        currentProfile: () => harness.profile,
        currentRuntimeConfig: () => harness.runtimeConfig,
        isActive: () => true,
        draftStore: store,
        editRule: (draft, paths, {required isCurrent, draftSession}) async {
          await draftSession!.save(RuleDraftRecord(
              baseline: draftSession.reviewedBaseline,
              input: draft,
              writeId: 'draft-a',
              updatedAtMs: 1));
          return draft;
        },
        commands: harness.commands,
        saveMutation: harness.saveMutation,
      );
      if (failCommit) {
        await expectLater(operation, throwsStateError);
      } else {
        await operation;
      }
      expect(await store.load('profile-a', 'rule-1'),
          failCommit ? isNotNull : isNull);
    });
  }

  test(
      'post-commit draft deletion failure reports a notice without retrying Core',
      () async {
    final harness = _Harness(
        runtimeConfig:
            _runtimeConfig().copyWith(configurationRevision: 'config-a'));
    final store = _DraftStore()..failRemove = true;
    var noticed = false;
    await harness.action.reviewAndAddRuleOverlay(
      draft: _draft(),
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      draftStore: store,
      onDraftCleanupError: () => noticed = true,
      editRule: (draft, paths, {required isCurrent, draftSession}) async {
        await draftSession!.save(RuleDraftRecord(
            baseline: draftSession.reviewedBaseline,
            input: draft,
            writeId: 'draft-a',
            updatedAtMs: 1));
        return draft;
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );
    expect(noticed, isTrue);
    expect(harness.events.where((event) => event.startsWith('upsert_rule:')),
        hasLength(1));
    expect(await store.load('profile-a', 'rule-1'), isNotNull);
  });

  test('updates policy through mutation saver and command coordinator',
      () async {
    final harness = _Harness();

    await harness.action.updatePolicy(
      policy: _policy(strategy: 'manual_order'),
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const [
      'save-start',
      'upsert_policy:profile-a:manual_order',
      'save-update:true',
    ]);
  });

  test('adds rule overlay through mutation saver and command coordinator',
      () async {
    final harness = _Harness();

    await harness.action.addRuleOverlay(
      draft: _draft(id: 'rule-1'),
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const [
      'save-start',
      'upsert_rule:profile-a:rule-1',
      'save-update:true',
    ]);
  });

  test('review and edit skips when runtime config is unavailable', () async {
    final harness = _Harness(hasRuntimeConfig: false);

    await harness.action.reviewAndEditRuleOverlay(
      rule: _rule(id: 'rule-1'),
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      editRule: (_, __, {required isCurrent, draftSession}) async {
        harness.events.add('edit');
        return _draft(id: 'rule-1');
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, isEmpty);
  });

  test('review and edit passes available paths and saves edited draft',
      () async {
    final harness = _Harness();

    await harness.action.reviewAndEditRuleOverlay(
      rule: _rule(id: 'rule-1'),
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      editRule: (rule, availablePaths,
          {required isCurrent, draftSession}) async {
        harness.events.add(
          'edit:${rule.id}:${availablePaths.map((path) => path.label).join('|')}',
        );
        return _draft(id: 'edited-rule');
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const [
      'edit:rule-1:DIRECT|Proxy',
      'save-start',
      'upsert_rule:profile-a:edited-rule',
      'save-update:true',
    ]);
  });

  test('review and edit skips stale edited draft after deactivation', () async {
    final harness = _Harness();
    var active = true;

    await harness.action.reviewAndEditRuleOverlay(
      rule: _rule(id: 'rule-1'),
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => active,
      editRule: (_, __, {required isCurrent, draftSession}) async {
        harness.events.add('edit');
        active = false;
        return _draft(id: 'edited-rule');
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const ['edit']);
  });

  test('review and edit skips draft after runtime snapshot advances', () async {
    final harness = _Harness();

    await harness.action.reviewAndEditRuleOverlay(
      rule: _rule(id: 'rule-1'),
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      editRule: (_, __, {required isCurrent, draftSession}) async {
        harness.events.add('edit');
        harness.runtimeConfig = _runtimeConfig(generation: 9);
        return _draft(id: 'edited-rule');
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const ['edit']);
  });

  test('review and add saves a draft for the current runtime snapshot',
      () async {
    final harness = _Harness();

    await harness.action.reviewAndAddRuleOverlay(
      draft: _draft(id: ''),
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      editRule: (draft, availablePaths,
          {required isCurrent, draftSession}) async {
        harness.events.add(
          'review:${draft.kind}:${availablePaths.map((path) => path.label).join('|')}',
        );
        return _draft(id: 'reviewed-rule');
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const [
      'review:DOMAIN:DIRECT|Proxy',
      'save-start',
      'upsert_rule:profile-a:reviewed-rule',
      'save-update:true',
    ]);
  });

  test('review and add skips draft after runtime owner changes', () async {
    final harness = _Harness();

    await harness.action.reviewAndAddRuleOverlay(
      draft: _draft(id: ''),
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      editRule: (_, __, {required isCurrent, draftSession}) async {
        harness.events.add('review');
        harness
          ..profile = _profile('profile-b')
          ..runtimeConfig = _runtimeConfig(profileId: 'profile-b');
        return _draft(id: 'reviewed-rule');
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const ['review']);
  });

  test('delete rule requires active profile, durable rule, and confirmation',
      () async {
    final harness = _Harness();

    await harness.action.deleteRuleOverlay(
      rule: _rule(id: 'rule-1'),
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      confirmDelete: () async {
        harness.events.add('confirm-delete');
        return true;
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const [
      'confirm-delete',
      'save-start',
      'delete_rule:profile-a:rule-1',
      'save-update:true',
    ]);
  });

  test('delete rule skips confirmation without profile or rule id', () async {
    final noProfile = _Harness(hasProfile: false);

    await noProfile.action.deleteRuleOverlay(
      rule: _rule(id: 'rule-1'),
      currentProfile: () => noProfile.profile,
      currentRuntimeConfig: () => noProfile.runtimeConfig,
      isActive: () => true,
      confirmDelete: () async {
        noProfile.events.add('confirm-delete');
        return true;
      },
      commands: noProfile.commands,
      saveMutation: noProfile.saveMutation,
    );

    final noRuleId = _Harness();
    await noRuleId.action.deleteRuleOverlay(
      rule: _rule(id: ''),
      currentProfile: () => noRuleId.profile,
      currentRuntimeConfig: () => noRuleId.runtimeConfig,
      isActive: () => true,
      confirmDelete: () async {
        noRuleId.events.add('confirm-delete');
        return true;
      },
      commands: noRuleId.commands,
      saveMutation: noRuleId.saveMutation,
    );

    expect(noProfile.events, isEmpty);
    expect(noRuleId.events, isEmpty);
  });

  test('delete rule skips save when confirmation is cancelled or stale',
      () async {
    final cancelled = _Harness();
    await cancelled.action.deleteRuleOverlay(
      rule: _rule(id: 'rule-1'),
      currentProfile: () => cancelled.profile,
      currentRuntimeConfig: () => cancelled.runtimeConfig,
      isActive: () => true,
      confirmDelete: () async {
        cancelled.events.add('confirm-delete');
        return false;
      },
      commands: cancelled.commands,
      saveMutation: cancelled.saveMutation,
    );

    final inactive = _Harness();
    var active = true;
    await inactive.action.deleteRuleOverlay(
      rule: _rule(id: 'rule-1'),
      currentProfile: () => inactive.profile,
      currentRuntimeConfig: () => inactive.runtimeConfig,
      isActive: () => active,
      confirmDelete: () async {
        inactive.events.add('confirm-delete');
        active = false;
        return true;
      },
      commands: inactive.commands,
      saveMutation: inactive.saveMutation,
    );

    expect(cancelled.events, const ['confirm-delete']);
    expect(inactive.events, const ['confirm-delete']);
  });

  test('delete rule skips confirmation result after runtime owner changes',
      () async {
    final harness = _Harness();

    await harness.action.deleteRuleOverlay(
      rule: _rule(id: 'rule-1'),
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      confirmDelete: () async {
        harness.events.add('confirm-delete');
        harness
          ..profile = _profile('profile-b')
          ..runtimeConfig = _runtimeConfig(profileId: 'profile-b');
        return true;
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const ['confirm-delete']);
  });

  test('clear decision cache requires profile and confirmation', () async {
    final harness = _Harness();

    await harness.action.clearDecisionCache(
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      confirmClear: () async {
        harness.events.add('confirm-clear-cache');
        return true;
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const [
      'confirm-clear-cache',
      'save-start',
      'clear_cache:profile-a::',
      'save-update:true',
    ]);
  });

  test('clear decision cache skips confirmation after snapshot advances',
      () async {
    final harness = _Harness();

    await harness.action.clearDecisionCache(
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      confirmClear: () async {
        harness.events.add('confirm-clear-cache');
        harness.runtimeConfig = _runtimeConfig(generation: 9);
        return true;
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const ['confirm-clear-cache']);
  });

  test('clear decision cache entry and restore cache are direct mutations',
      () async {
    final harness = _Harness();

    await harness.action.clearDecisionCacheEntry(
      cache: _cache(),
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );
    await harness.action.restoreDecisionCache(
      change: _changeWithCache(),
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const [
      'save-start',
      'clear_cache:profile-a:DOMAIN:api.example.com',
      'save-update:true',
      'save-start',
      'restore_cache:profile-a:change-1',
      'save-update:true',
    ]);
  });

  test('clear runtime diagnostics requires profile and confirmation', () async {
    final harness = _Harness();

    await harness.action.clearRuntimeDiagnostics(
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      confirmClear: () async {
        harness.events.add('confirm-clear-diagnostics');
        return true;
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const [
      'confirm-clear-diagnostics',
      'save-start',
      'clear_diagnostics:profile-a',
      'save-update:true',
    ]);
  });

  test('clear diagnostics skips confirmation after runtime owner changes',
      () async {
    final harness = _Harness();

    await harness.action.clearRuntimeDiagnostics(
      currentProfile: () => harness.profile,
      currentRuntimeConfig: () => harness.runtimeConfig,
      isActive: () => true,
      confirmClear: () async {
        harness.events.add('confirm-clear-diagnostics');
        harness
          ..profile = _profile('profile-b')
          ..runtimeConfig = _runtimeConfig(profileId: 'profile-b');
        return true;
      },
      commands: harness.commands,
      saveMutation: harness.saveMutation,
    );

    expect(harness.events, const ['confirm-clear-diagnostics']);
  });
}

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );

class _Harness {
  _Harness({
    bool hasProfile = true,
    bool hasRuntimeConfig = true,
    RuntimeConfigView? runtimeConfig,
  })  : profile = hasProfile ? _profile('profile-a') : null,
        runtimeConfig =
            hasRuntimeConfig ? runtimeConfig ?? _runtimeConfig() : null {
    final runtimeMutation = RuntimeMutationCoordinator(
      current: () => ProfileWorkspaceSnapshot(
        profile: profile,
        catalog: null,
        runtimeConfig: this.runtimeConfig,
        compiledPreview: const CompiledProfilePreview.empty(),
        pathProbeResult: null,
      ),
      hydrateRuntimeConfig: (profileId) async {
        final current = this.runtimeConfig;
        return current != null && current.profileId == profileId
            ? current
            : _runtimeConfig(profileId: profileId);
      },
      recovery: RuntimeMutationRecoveryCoordinator(),
    );
    commands = RuntimeRuleCommandCoordinator(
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

  final RuntimeRuleActionCoordinator action =
      const RuntimeRuleActionCoordinator();
  ProfileView? profile;
  RuntimeConfigView? runtimeConfig;
  final events = <String>[];
  RuleOverlayDraft? lastDraft;
  bool failUpsert = false;
  late final RuntimeRuleCommandCoordinator commands;

  Future<void> saveMutation(RuntimeConfigMutationAction action) async {
    events.add('save-start');
    final update = await action((_) {});
    events.add('save-update:${update != null}');
    update?.completeHydration();
  }

  Future<RuntimeMutationCommit> _upsertRuntimePolicy(
    String profileId,
    RuntimePolicyView policy, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    events.add('upsert_policy:$profileId:${policy.strategy}');
    return _commit(
      profileId,
      common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
      resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> _upsertRuleOverlay(
    String profileId,
    RuleOverlayDraft draft, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    if (failUpsert) throw StateError('Core rejected rule');
    lastDraft = draft;
    events.add('upsert_rule:$profileId:${draft.id}');
    return _commit(
      profileId,
      common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
      resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> _deleteRuleOverlay(
    String profileId,
    String ruleId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    events.add('delete_rule:$profileId:$ruleId');
    return _commit(
      profileId,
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
    events.add('clear_cache:$profileId:${matchKind ?? ''}:${matchValue ?? ''}');
    return _commit(
      profileId,
      common.Operation.OPERATION_CLEAR_DECISION_CACHE,
      resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> _restoreDecisionCache(
    String profileId,
    String runtimeChangeId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    events.add('restore_cache:$profileId:$runtimeChangeId');
    return _commit(
      profileId,
      common.Operation.OPERATION_RESTORE_DECISION_CACHE,
      resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> _clearRuntimeDiagnostics(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    events.add('clear_diagnostics:$profileId');
    return _commit(
      profileId,
      common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
      resumeHandle,
    );
  }
}

RuntimeMutationCommit _commit(
  String profileId,
  common.Operation operation,
  NetPilotMutationHandle? resumeHandle,
) {
  return RuntimeMutationCommit(
    profileId: profileId,
    stateVersion: _version(7),
    handle: resumeHandle ??
        NetPilotMutationHandle(
          common.MutationRef(
            logicalId: 'm1:1000:2000:11111111111111111111111111111111',
            operation: operation,
            payloadFingerprint:
                'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
            createdUnixMs: Int64(1000),
            expiresUnixMs: Int64(2000),
          ),
        ),
  );
}

RuntimeConfigView _runtimeConfig({
  String profileId = 'profile-a',
  int generation = 8,
}) {
  return RuntimeConfigView.fromJson({
    'profile_id': profileId,
    'state_version': _version(generation).toJson(),
    'runtime_policy': {'enabled': true, 'strategy': 'balanced'},
    'available_paths': [
      {'type': 'direct'},
      {'type': 'proxy_group', 'name': 'Proxy'},
    ],
  });
}

ProfileView _profile(String id) {
  return ProfileView.fromJson({
    'id': id,
    'source_name': '$id.yaml',
    'config_hash': 'hash-$id',
  });
}

RuntimePolicyView _policy({String strategy = 'balanced'}) {
  return RuntimePolicyView(
    enabled: true,
    candidatePaths: [_path(type: 'direct', name: '')],
    strategy: strategy,
    logLevel: 'error',
    cacheTtlSeconds: 604800,
    suspectThreshold: 2,
    probeTimeoutMs: 5000,
    probeExpected: 'auto',
    bandwidthBytes: 512 * 1024,
  );
}

RuleOverlayDraft _draft({String id = 'rule-1'}) {
  return RuleOverlayDraft(
    id: id,
    enabled: true,
    kind: 'DOMAIN',
    value: 'api.example.com',
    strategy: 'balanced',
    candidatePaths: [_path(type: 'proxy_group', name: 'Proxy')],
  );
}

RuleOverlayView _rule({required String id}) {
  return RuleOverlayView.fromJson({
    'id': id,
    'enabled': true,
    'kind': 'DOMAIN',
    'value': 'api.example.com',
    'strategy': 'balanced',
    'candidate_paths': [
      {'type': 'proxy_group', 'name': 'Proxy'},
    ],
  });
}

DecisionCacheView _cache() {
  return DecisionCacheView.fromJson({
    'id': 'cache-1',
    'match_kind': 'DOMAIN',
    'match_value': 'api.example.com',
    'selected_path': {'type': 'proxy_group', 'name': 'Proxy'},
  });
}

RuntimeChangeView _changeWithCache() {
  return RuntimeChangeView.fromJson({
    'id': 'change-1',
    'kind': 'decision_cache',
    'action': 'clear_match',
    'target_id': 'cache-1',
    'match_kind': 'DOMAIN',
    'match_value': 'api.example.com',
    'selected_path': 'Proxy',
    'summary': 'removed',
    'rollback_action': 'restore_cache',
    'created_at': 1700000000,
    'previous_decision_cache': _cache().toJson(),
    'previous_metric_samples': [
      {
        'match_kind': 'DOMAIN',
        'match_value': 'api.example.com',
        'path': {'type': 'proxy_group', 'name': 'Proxy'},
        'success': true,
      },
    ],
  });
}

PathRefView _path({required String type, required String name}) {
  return PathRefView(type: type, name: name);
}

class _DraftStore implements RuleDraftStore {
  final records = <String, RuleDraftRecord>{};
  bool failRemove = false;
  @override
  Future<List<RuleDraftRecord>> list(String profileId) async =>
      records.values.where((record) => record.profileId == profileId).toList();
  @override
  Future<RuleDraftRecord?> load(String profileId, String ruleId) async =>
      records['$profileId/$ruleId'];
  @override
  Future<void> save(RuleDraftRecord record) async {
    records['${record.profileId}/${record.ruleId}'] = record;
  }

  @override
  Future<void> remove(
      String profileId, String ruleId, String expectedWriteId) async {
    if (failRemove) throw StateError('disk unavailable');
    if (records['$profileId/$ruleId']?.writeId == expectedWriteId) {
      records.remove('$profileId/$ruleId');
    }
  }
}
