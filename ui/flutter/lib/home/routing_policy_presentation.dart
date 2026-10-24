import '../app_strings.dart';
import '../bridge/models.dart';

enum RoutingPolicyPresentationKind {
  loading,
  builtIn,
  custom,
  unavailable,
}

final class RoutingPolicyPresentation {
  const RoutingPolicyPresentation({
    required this.kind,
    this.builtInId,
    this.compatibility,
  });

  final RoutingPolicyPresentationKind kind;
  final String? builtInId;
  final RoutingPolicyCompatibilityView? compatibility;

  bool get needsAttention =>
      compatibility != null &&
      compatibility != RoutingPolicyCompatibilityView.applicable;
}

RoutingPolicyPresentation routingPolicyPresentation(
  RuntimeConfigView? config,
) {
  if (config == null) {
    return const RoutingPolicyPresentation(
      kind: RoutingPolicyPresentationKind.loading,
    );
  }
  final policy = config.routingPolicy;
  if (policy == null || !policy.authoritative) {
    return RoutingPolicyPresentation(
      kind: RoutingPolicyPresentationKind.unavailable,
      compatibility: policy?.compatibility,
    );
  }
  return switch (policy.mode) {
    RoutingPolicyModeView.builtIn => RoutingPolicyPresentation(
        kind: RoutingPolicyPresentationKind.builtIn,
        builtInId: policy.builtIn!.id,
        compatibility: policy.compatibility,
      ),
    RoutingPolicyModeView.custom => RoutingPolicyPresentation(
        kind: RoutingPolicyPresentationKind.custom,
        compatibility: policy.compatibility,
      ),
  };
}

bool isConservativeRoutingPolicy(String? id) =>
    const {'stable-v1', 'direct-first-v1', 'proxy-first-v1'}.contains(id);

String routingPolicyName(
  AppStrings t,
  RoutingPolicyPresentation presentation,
) =>
    switch (presentation.kind) {
      RoutingPolicyPresentationKind.loading => t.strategyLoading,
      RoutingPolicyPresentationKind.builtIn =>
        t.policyName(presentation.builtInId!),
      RoutingPolicyPresentationKind.custom => t.customStrategy,
      RoutingPolicyPresentationKind.unavailable => t.strategySyncRequired,
    };

String routingPolicyDescription(
  AppStrings t,
  RoutingPolicyPresentation presentation,
) {
  final compatibility = presentation.compatibility;
  if (compatibility != null &&
      compatibility != RoutingPolicyCompatibilityView.applicable) {
    return switch (compatibility) {
      RoutingPolicyCompatibilityView.applicable => '',
      RoutingPolicyCompatibilityView.needsPathSelection => t.strategyNeedsPath,
      RoutingPolicyCompatibilityView.profileChanged => t.strategyProfileChanged,
      RoutingPolicyCompatibilityView.templateUnavailable =>
        t.strategyTemplateUnavailable,
      RoutingPolicyCompatibilityView.migrationRequired =>
        t.strategyMigrationRequired,
    };
  }
  return switch (presentation.kind) {
    RoutingPolicyPresentationKind.loading => t.strategyLoadingBody,
    RoutingPolicyPresentationKind.builtIn =>
      t.policyDescription(presentation.builtInId!),
    RoutingPolicyPresentationKind.custom => t.customStrategyDescription,
    RoutingPolicyPresentationKind.unavailable => t.strategySyncRequiredBody,
  };
}
