import '../bridge/models.dart';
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
  List<PathRefView> availablePaths,
);
typedef RuntimeRuleDraftEditor = Future<RuleOverlayDraft?> Function(
  RuleOverlayDraft draft,
  List<PathRefView> availablePaths,
);

/// Exact runtime snapshot authorized by one asynchronous user interaction.
///
/// A confirmation or editor result is valid only while both the active
/// profile and the Core state version still identify this snapshot.
final class RuntimeRuleInteractionOwner {
  const RuntimeRuleInteractionOwner._({
    required this.profileId,
    required this.stateVersion,
  });

  final String profileId;
  final CoreStateVersionView stateVersion;

  static RuntimeRuleInteractionOwner? capture({
    required ProfileView? profile,
    required RuntimeConfigView? runtimeConfig,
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
    );
  }

  bool matches({
    required ProfileView? profile,
    required RuntimeConfigView? runtimeConfig,
  }) {
    return profile?.id == profileId &&
        runtimeConfig?.profileId == profileId &&
        runtimeConfig?.stateVersion == stateVersion;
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
    );
    if (owner == null) {
      return;
    }
    final edited = await editRule(rule, runtimeConfig.availablePaths);
    if (edited == null ||
        !isActive() ||
        !owner.matches(
          profile: currentProfile(),
          runtimeConfig: currentRuntimeConfig(),
        )) {
      return;
    }
    await addRuleOverlay(
      draft: edited,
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
    );
    if (owner == null) {
      return;
    }
    final edited = await editRule(draft, runtimeConfig.availablePaths);
    if (edited == null ||
        !isActive() ||
        !owner.matches(
          profile: currentProfile(),
          runtimeConfig: currentRuntimeConfig(),
        )) {
      return;
    }
    await addRuleOverlay(
      draft: edited,
      commands: commands,
      saveMutation: saveMutation,
    );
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
