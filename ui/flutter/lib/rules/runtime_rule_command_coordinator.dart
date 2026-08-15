import '../bridge/control_v1_errors.dart';
import '../bridge/models.dart';
import 'runtime_mutation_coordinator.dart';
import 'runtime_mutation_state.dart';

typedef RuntimeCommandProfileProvider = ProfileView? Function();
typedef UpsertRuntimePolicyCommand = Future<RuntimeMutationCommit> Function(
  String profileId,
  RuntimePolicyView policy, {
  NetPilotMutationHandle? resumeHandle,
});
typedef UpsertRuleOverlayCommand = Future<RuntimeMutationCommit> Function(
  String profileId,
  RuleOverlayDraft draft, {
  NetPilotMutationHandle? resumeHandle,
});
typedef DeleteRuleOverlayCommand = Future<RuntimeMutationCommit> Function(
  String profileId,
  String ruleId, {
  NetPilotMutationHandle? resumeHandle,
});
typedef ClearDecisionCacheCommand = Future<RuntimeMutationCommit> Function(
  String profileId, {
  String? matchKind,
  String? matchValue,
  NetPilotMutationHandle? resumeHandle,
});
typedef RestoreDecisionCacheCommand = Future<RuntimeMutationCommit> Function(
  String profileId,
  String runtimeChangeId, {
  NetPilotMutationHandle? resumeHandle,
});
typedef ClearRuntimeDiagnosticsCommand = Future<RuntimeMutationCommit> Function(
  String profileId, {
  NetPilotMutationHandle? resumeHandle,
});

class RuntimeRuleCommandCoordinator {
  const RuntimeRuleCommandCoordinator({
    required RuntimeCommandProfileProvider currentProfile,
    required RuntimeMutationCoordinator runtimeMutation,
    required UpsertRuntimePolicyCommand upsertRuntimePolicy,
    required UpsertRuleOverlayCommand upsertRuleOverlay,
    required DeleteRuleOverlayCommand deleteRuleOverlay,
    required ClearDecisionCacheCommand clearDecisionCache,
    required RestoreDecisionCacheCommand restoreDecisionCache,
    required ClearRuntimeDiagnosticsCommand clearRuntimeDiagnostics,
  })  : _currentProfile = currentProfile,
        _runtimeMutation = runtimeMutation,
        _upsertRuntimePolicy = upsertRuntimePolicy,
        _upsertRuleOverlay = upsertRuleOverlay,
        _deleteRuleOverlay = deleteRuleOverlay,
        _clearDecisionCache = clearDecisionCache,
        _restoreDecisionCache = restoreDecisionCache,
        _clearRuntimeDiagnostics = clearRuntimeDiagnostics;

  final RuntimeCommandProfileProvider _currentProfile;
  final RuntimeMutationCoordinator _runtimeMutation;
  final UpsertRuntimePolicyCommand _upsertRuntimePolicy;
  final UpsertRuleOverlayCommand _upsertRuleOverlay;
  final DeleteRuleOverlayCommand _deleteRuleOverlay;
  final ClearDecisionCacheCommand _clearDecisionCache;
  final RestoreDecisionCacheCommand _restoreDecisionCache;
  final ClearRuntimeDiagnosticsCommand _clearRuntimeDiagnostics;

  Future<RuntimeConfigMutationSaveUpdate?> updatePolicy(
    RuntimePolicyView policy, {
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(
      operation: RuntimeMutationOperation.upsertPolicy,
      payload: policy.toJson(),
      onCommitted: onCommitted,
      mutation: (profile, resumeHandle) => _upsertRuntimePolicy(
        profile.id,
        policy,
        resumeHandle: resumeHandle,
      ),
    );
  }

  Future<RuntimeConfigMutationSaveUpdate?> upsertRule(
    RuleOverlayDraft draft, {
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(
      operation: RuntimeMutationOperation.upsertRule,
      payload: draft.toJson(),
      onCommitted: onCommitted,
      mutation: (profile, resumeHandle) => _upsertRuleOverlay(
        profile.id,
        draft,
        resumeHandle: resumeHandle,
      ),
    );
  }

  Future<RuntimeConfigMutationSaveUpdate?> deleteRule(
    RuleOverlayView rule, {
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    if (rule.id.isEmpty) {
      return Future.value(null);
    }
    return _withProfile(
      operation: RuntimeMutationOperation.deleteRule,
      payload: {'rule_id': rule.id},
      onCommitted: onCommitted,
      mutation: (profile, resumeHandle) => _deleteRuleOverlay(
        profile.id,
        rule.id,
        resumeHandle: resumeHandle,
      ),
    );
  }

  Future<RuntimeConfigMutationSaveUpdate?> clearAllDecisionCache({
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(
      operation: RuntimeMutationOperation.clearDecisionCache,
      payload: const {'scope': 'all'},
      onCommitted: onCommitted,
      mutation: (profile, resumeHandle) => _clearDecisionCache(
        profile.id,
        resumeHandle: resumeHandle,
      ),
    );
  }

  Future<RuntimeConfigMutationSaveUpdate?> clearDecisionCacheEntry(
    DecisionCacheView cache, {
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(
      operation: RuntimeMutationOperation.clearDecisionCache,
      payload: {
        'match_kind': cache.matchKind,
        'match_value': cache.matchValue,
      },
      onCommitted: onCommitted,
      mutation: (profile, resumeHandle) => _clearDecisionCache(
        profile.id,
        matchKind: cache.matchKind,
        matchValue: cache.matchValue,
        resumeHandle: resumeHandle,
      ),
    );
  }

  Future<RuntimeConfigMutationSaveUpdate?> restoreDecisionCache(
    RuntimeChangeView change, {
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    final cache = change.previousDecisionCache;
    if (cache == null || change.id.isEmpty) {
      return Future.value(null);
    }
    return _withProfile(
      operation: RuntimeMutationOperation.restoreDecisionCache,
      payload: {'runtime_change_id': change.id},
      onCommitted: onCommitted,
      mutation: (profile, resumeHandle) => _restoreDecisionCache(
        profile.id,
        change.id,
        resumeHandle: resumeHandle,
      ),
    );
  }

  Future<RuntimeConfigMutationSaveUpdate?> clearRuntimeDiagnostics({
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(
      operation: RuntimeMutationOperation.clearDiagnostics,
      payload: const {},
      onCommitted: onCommitted,
      mutation: (profile, resumeHandle) => _clearRuntimeDiagnostics(
        profile.id,
        resumeHandle: resumeHandle,
      ),
    );
  }

  Future<RuntimeConfigMutationSaveUpdate?> _withProfile({
    required RuntimeMutationOperation operation,
    required Object payload,
    RuntimeMutationCommitObserver? onCommitted,
    required Future<RuntimeMutationCommit> Function(
      ProfileView profile,
      NetPilotMutationHandle? resumeHandle,
    ) mutation,
  }) async {
    final profile = _currentProfile();
    if (profile == null || profile.id.isEmpty) {
      return null;
    }
    final intent = RuntimeMutationIntent(
      operation: operation,
      profileId: profile.id,
      payload: payload,
    );
    return _runtimeMutation.save(
      intent: intent,
      mutation: (resumeHandle) => mutation(profile, resumeHandle),
      onCommitted: onCommitted,
    );
  }
}
