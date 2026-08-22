import '../bridge/models.dart';
import 'rule_draft_store.dart';
import 'runtime_mutation_action_coordinator.dart';
import 'runtime_rule_command_coordinator.dart';

typedef RuntimeRuleActiveChecker = bool Function();
typedef RuntimeRuleProfileProvider = ProfileView? Function();
typedef RuntimeRuleConfigProvider = RuntimeConfigView? Function();
typedef RuntimeRuleMutationSaver = Future<void> Function(
  RuntimeConfigMutationAction action,
);
typedef RuntimeRuleConfirmation = Future<bool> Function();
typedef RuntimeRuleEditor = Future<RuleOverlayDraft?> Function(
  RuleOverlayView rule,
  List<PathRefView> availablePaths, {
  required bool Function() isCurrent,
  RuleDraftSession? draftSession,
});
typedef RuntimeRuleDraftEditor = Future<RuleOverlayDraft?> Function(
  RuleOverlayDraft draft,
  List<PathRefView> availablePaths, {
  required bool Function() isCurrent,
  RuleDraftSession? draftSession,
});

/// Core configuration authority for one asynchronous user interaction.
/// Legacy Hosts without a configuration revision retain the exact state fence.
final class RuntimeRuleInteractionOwner {
  const RuntimeRuleInteractionOwner._({
    required this.profileId,
    required this.stateVersion,
    required this.configurationRevision,
  });

  final String profileId;
  final CoreStateVersionView stateVersion;
  final String configurationRevision;

  static RuntimeRuleInteractionOwner? capture({
    required ProfileView? profile,
    required RuntimeConfigView? runtimeConfig,
    bool useConfigurationRevision = false,
  }) {
    if (profile == null ||
        profile.id.isEmpty ||
        runtimeConfig == null ||
        runtimeConfig.profileId != profile.id) {
      return null;
    }
    return RuntimeRuleInteractionOwner._(
      profileId: profile.id,
      stateVersion: runtimeConfig.stateVersion,
      configurationRevision:
          useConfigurationRevision ? runtimeConfig.configurationRevision : '',
    );
  }

  bool matches({
    required ProfileView? profile,
    required RuntimeConfigView? runtimeConfig,
  }) {
    return profile?.id == profileId &&
        runtimeConfig?.profileId == profileId &&
        (configurationRevision.isNotEmpty
            ? runtimeConfig?.configurationRevision == configurationRevision
            : runtimeConfig?.stateVersion == stateVersion);
  }
}

class RuntimeRuleActionCoordinator {
  const RuntimeRuleActionCoordinator();

  Future<void> updatePolicy({
    required RuntimePolicyView policy,
    required RuntimeRuleCommandCoordinator commands,
    required RuntimeRuleMutationSaver saveMutation,
  }) {
    return saveMutation(
      (onCommitted) => commands.updatePolicy(
        policy,
        onCommitted: onCommitted,
      ),
    );
  }

  Future<void> addRuleOverlay({
    required RuleOverlayDraft draft,
    required RuntimeRuleCommandCoordinator commands,
    required RuntimeRuleMutationSaver saveMutation,
  }) {
    return saveMutation(
      (onCommitted) => commands.upsertRule(
        draft,
        onCommitted: onCommitted,
      ),
    );
  }

  Future<void> reviewAndEditRuleOverlay({
    required RuleOverlayView rule,
    required RuntimeRuleProfileProvider currentProfile,
    required RuntimeRuleConfigProvider currentRuntimeConfig,
    required RuntimeRuleActiveChecker isActive,
    required RuntimeRuleEditor editRule,
    void Function()? onExpired,
    RuleDraftStore? draftStore,
    void Function()? onDraftCleanupError,
    required RuntimeRuleCommandCoordinator commands,
    required RuntimeRuleMutationSaver saveMutation,
  }) async {
    final runtimeConfig = currentRuntimeConfig();
    if (runtimeConfig == null) {
      return;
    }
    final owner = RuntimeRuleInteractionOwner.capture(
      profile: currentProfile(),
      runtimeConfig: runtimeConfig,
      useConfigurationRevision: true,
    );
    if (owner == null) {
      return;
    }
    final draftSession = _draftSession(
      store: draftStore,
      ruleId: rule.id,
      currentProfile: currentProfile,
      currentRuntimeConfig: currentRuntimeConfig,
      isActive: isActive,
    );
    bool isCurrent() =>
        isActive() &&
        (draftSession?.isCurrent ??
            owner.matches(
              profile: currentProfile(),
              runtimeConfig: currentRuntimeConfig(),
            ));
    final edited = await editRule(
      rule,
      runtimeConfig.availablePaths,
      isCurrent: isCurrent,
      draftSession: draftSession,
    );
    if (edited == null || !isActive()) {
      return;
    }
    // The dialog checks before closing. Keep the exact owner fence here too:
    // a change between that check and this continuation must not be silent.
    if (!isCurrent()) {
      onExpired?.call();
      return;
    }
    await _saveReviewedDraft(
      draft: edited.copyWithConfigurationRevision(
        draftSession?.reviewedBaseline.configurationRevision ??
            owner.configurationRevision,
      ),
      session: draftSession,
      onDraftCleanupError: onDraftCleanupError,
      commands: commands,
      saveMutation: saveMutation,
    );
  }

  Future<void> reviewAndAddRuleOverlay({
    required RuleOverlayDraft draft,
    required RuntimeRuleProfileProvider currentProfile,
    required RuntimeRuleConfigProvider currentRuntimeConfig,
    required RuntimeRuleActiveChecker isActive,
    required RuntimeRuleDraftEditor editRule,
    void Function()? onExpired,
    RuleDraftStore? draftStore,
    void Function()? onDraftCleanupError,
    required RuntimeRuleCommandCoordinator commands,
    required RuntimeRuleMutationSaver saveMutation,
  }) async {
    final runtimeConfig = currentRuntimeConfig();
    if (runtimeConfig == null) {
      return;
    }
    final owner = RuntimeRuleInteractionOwner.capture(
      profile: currentProfile(),
      runtimeConfig: runtimeConfig,
      useConfigurationRevision: true,
    );
    if (owner == null) {
      return;
    }
    final draftSession = _draftSession(
      store: draftStore,
      ruleId: draft.id,
      currentProfile: currentProfile,
      currentRuntimeConfig: currentRuntimeConfig,
      isActive: isActive,
    );
    bool isCurrent() =>
        isActive() &&
        (draftSession?.isCurrent ??
            owner.matches(
              profile: currentProfile(),
              runtimeConfig: currentRuntimeConfig(),
            ));
    final edited = await editRule(
      draft,
      runtimeConfig.availablePaths,
      isCurrent: isCurrent,
      draftSession: draftSession,
    );
    if (edited == null || !isActive()) {
      return;
    }
    // The dialog checks before closing. Keep the exact owner fence here too:
    // a change between that check and this continuation must not be silent.
    if (!isCurrent()) {
      onExpired?.call();
      return;
    }
    await _saveReviewedDraft(
      draft: edited.copyWithConfigurationRevision(
        draftSession?.reviewedBaseline.configurationRevision ??
            owner.configurationRevision,
      ),
      session: draftSession,
      onDraftCleanupError: onDraftCleanupError,
      commands: commands,
      saveMutation: saveMutation,
    );
  }

  RuleDraftSession? _draftSession({
    required RuleDraftStore? store,
    required String ruleId,
    required RuntimeRuleProfileProvider currentProfile,
    required RuntimeRuleConfigProvider currentRuntimeConfig,
    required RuntimeRuleActiveChecker isActive,
  }) {
    RuleDraftBaseline? current() {
      final profile = currentProfile();
      final config = currentRuntimeConfig();
      if (!isActive() ||
          profile == null ||
          config == null ||
          profile.id != config.profileId ||
          config.configurationRevision.isEmpty) {
        return null;
      }
      RuleOverlayDraft? original;
      for (final rule in config.ruleOverlays) {
        if (rule.id == ruleId) original = rule.toDraft();
      }
      return RuleDraftBaseline(
        profileId: profile.id,
        configurationRevision: config.configurationRevision,
        profileContentSha256: profile.contentSha256,
        policySha256: config.routingPolicy?.policySha256 ?? '',
        availablePaths: config.availablePaths,
        originalRule: original,
        runtimePolicy: config.runtimePolicy,
      );
    }

    final baseline = current();
    if (store == null || baseline == null) return null;
    return RuleDraftSession(
        store: store,
        currentBaseline: current,
        baseline: baseline,
        ruleId: ruleId);
  }

  Future<void> _saveReviewedDraft({
    required RuleOverlayDraft draft,
    required RuleDraftSession? session,
    void Function()? onDraftCleanupError,
    required RuntimeRuleCommandCoordinator commands,
    required RuntimeRuleMutationSaver saveMutation,
  }) async {
    var committed = false;
    try {
      await saveMutation((onCommitted) => commands.upsertRule(
            draft,
            onCommitted: (commit) {
              committed = true;
              onCommitted(commit);
            },
          ));
    } finally {
      // A committed receipt is the only permission to delete working data.
      // Hydration failure after commit must not turn this into a resubmission.
      if (committed && session != null) {
        try {
          await session.discard();
        } catch (_) {
          onDraftCleanupError?.call();
        }
      }
    }
  }

  Future<void> deleteRuleOverlay({
    required RuleOverlayView rule,
    required RuntimeRuleProfileProvider currentProfile,
    required RuntimeRuleConfigProvider currentRuntimeConfig,
    required RuntimeRuleActiveChecker isActive,
    required RuntimeRuleConfirmation confirmDelete,
    required RuntimeRuleCommandCoordinator commands,
    required RuntimeRuleMutationSaver saveMutation,
  }) async {
    final owner = RuntimeRuleInteractionOwner.capture(
      profile: currentProfile(),
      runtimeConfig: currentRuntimeConfig(),
    );
    if (owner == null || rule.id.isEmpty) {
      return;
    }
    final confirmed = await confirmDelete();
    if (!confirmed ||
        !isActive() ||
        !owner.matches(
          profile: currentProfile(),
          runtimeConfig: currentRuntimeConfig(),
        )) {
      return;
    }
    await saveMutation(
      (onCommitted) => commands.deleteRule(
        rule,
        onCommitted: onCommitted,
      ),
    );
  }

  Future<void> clearDecisionCache({
    required RuntimeRuleProfileProvider currentProfile,
    required RuntimeRuleConfigProvider currentRuntimeConfig,
    required RuntimeRuleActiveChecker isActive,
    required RuntimeRuleConfirmation confirmClear,
    required RuntimeRuleCommandCoordinator commands,
    required RuntimeRuleMutationSaver saveMutation,
  }) async {
    final owner = RuntimeRuleInteractionOwner.capture(
      profile: currentProfile(),
      runtimeConfig: currentRuntimeConfig(),
    );
    if (owner == null) {
      return;
    }
    final confirmed = await confirmClear();
    if (!confirmed ||
        !isActive() ||
        !owner.matches(
          profile: currentProfile(),
          runtimeConfig: currentRuntimeConfig(),
        )) {
      return;
    }
    await saveMutation(
      (onCommitted) => commands.clearAllDecisionCache(
        onCommitted: onCommitted,
      ),
    );
  }

  Future<void> clearDecisionCacheEntry({
    required DecisionCacheView cache,
    required RuntimeRuleCommandCoordinator commands,
    required RuntimeRuleMutationSaver saveMutation,
  }) {
    return saveMutation(
      (onCommitted) => commands.clearDecisionCacheEntry(
        cache,
        onCommitted: onCommitted,
      ),
    );
  }

  Future<void> restoreDecisionCache({
    required RuntimeChangeView change,
    required RuntimeRuleCommandCoordinator commands,
    required RuntimeRuleMutationSaver saveMutation,
  }) {
    return saveMutation(
      (onCommitted) => commands.restoreDecisionCache(
        change,
        onCommitted: onCommitted,
      ),
    );
  }

  Future<void> clearRuntimeDiagnostics({
    required RuntimeRuleProfileProvider currentProfile,
    required RuntimeRuleConfigProvider currentRuntimeConfig,
    required RuntimeRuleActiveChecker isActive,
    required RuntimeRuleConfirmation confirmClear,
    required RuntimeRuleCommandCoordinator commands,
    required RuntimeRuleMutationSaver saveMutation,
  }) async {
    final owner = RuntimeRuleInteractionOwner.capture(
      profile: currentProfile(),
      runtimeConfig: currentRuntimeConfig(),
    );
    if (owner == null) {
      return;
    }
    final confirmed = await confirmClear();
    if (!confirmed ||
        !isActive() ||
        !owner.matches(
          profile: currentProfile(),
          runtimeConfig: currentRuntimeConfig(),
        )) {
      return;
    }
    await saveMutation(
      (onCommitted) => commands.clearRuntimeDiagnostics(
        onCommitted: onCommitted,
      ),
    );
  }
}
