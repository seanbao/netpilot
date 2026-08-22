import '../bridge/models.dart';
import '../diagnostics/tunnel_lifecycle.dart';

enum ProfileSavePolicyImpactKind {
  policyEvidenceUnavailable,
  unchanged,
  reResolved,
  customNeedsAttention,
  incompatible,
  stale,
}

final class ProfileSaveImpactReview {
  ProfileSaveImpactReview({
    required this.kind,
    required this.canSave,
    required this.runtimeBlocked,
    required this.artifactConfigSha256,
    required this.oldPolicySha256,
    required this.newPolicySha256,
    required List<RoutingPolicyIssueView> issues,
    required this.routingPolicyReconcile,
  }) : issues = List<RoutingPolicyIssueView>.unmodifiable(issues);

  final ProfileSavePolicyImpactKind kind;
  final bool canSave;
  final bool runtimeBlocked;
  final String artifactConfigSha256;
  final String oldPolicySha256;
  final String newPolicySha256;
  final List<RoutingPolicyIssueView> issues;
  final RoutingPolicyReconcileDecisionView? routingPolicyReconcile;

  bool get requiresExplicitPolicyDecision => routingPolicyReconcile != null;
}

final class ProfileSaveReviewDecision {
  const ProfileSaveReviewDecision({this.routingPolicyReconcile});

  final RoutingPolicyReconcileDecisionView? routingPolicyReconcile;
}

ProfileSaveImpactReview profileSaveImpactReview({
  required ProfileArtifactPreviewView preview,
  required RoutingPolicyBundleView? currentPolicy,
  required TunnelStatusView tunnelStatus,
}) {
  final runtimeBlocked = profileMutationBlockedByTunnelAuthority(
    state: tunnelStatus.lifecycle.state,
    session: tunnelStatus.lifecycle.session,
  );
  final impact = preview.routingPolicyImpact;
  if (impact == null) {
    return ProfileSaveImpactReview(
      kind: ProfileSavePolicyImpactKind.policyEvidenceUnavailable,
      canSave: !runtimeBlocked,
      runtimeBlocked: runtimeBlocked,
      artifactConfigSha256: preview.result.configHash,
      oldPolicySha256: '',
      newPolicySha256: '',
      issues: const [],
      routingPolicyReconcile: null,
    );
  }
  final policyOwnerIsCurrent = currentPolicy?.authoritative == true &&
      currentPolicy!.profileId == preview.baseProfileId &&
      currentPolicy.policySha256 == impact.oldPolicySha256 &&
      currentPolicy.resolvedProfileContentSha256 ==
          impact.oldProfileContentSha256 &&
      impact.newProfileContentSha256 == preview.contentDescriptor.contentSha256;
  if (!policyOwnerIsCurrent) {
    return _blockedReview(
      preview: preview,
      impact: impact,
      kind: ProfileSavePolicyImpactKind.stale,
      runtimeBlocked: runtimeBlocked,
    );
  }
  if (!impact.requiresUserDecision) {
    return ProfileSaveImpactReview(
      kind: impact.policyBytesChanged
          ? ProfileSavePolicyImpactKind.reResolved
          : ProfileSavePolicyImpactKind.unchanged,
      canSave: !runtimeBlocked,
      runtimeBlocked: runtimeBlocked,
      artifactConfigSha256: preview.result.configHash,
      oldPolicySha256: impact.oldPolicySha256,
      newPolicySha256: impact.newPolicySha256,
      issues: impact.issues,
      routingPolicyReconcile: null,
    );
  }
  if (impact.newPolicySha256.isEmpty) {
    return _blockedReview(
      preview: preview,
      impact: impact,
      kind: ProfileSavePolicyImpactKind.incompatible,
      runtimeBlocked: runtimeBlocked,
    );
  }
  switch (currentPolicy.mode) {
    case RoutingPolicyModeView.builtIn:
      if (impact.compatibility != RoutingPolicyCompatibilityView.applicable ||
          currentPolicy.builtIn == null) {
        return _blockedReview(
          preview: preview,
          impact: impact,
          kind: ProfileSavePolicyImpactKind.incompatible,
          runtimeBlocked: runtimeBlocked,
        );
      }
      PathRefView? selectedProxyPath;
      if (currentPolicy.runtimePolicy.strategy == 'manual_order') {
        for (final path in currentPolicy.runtimePolicy.candidatePaths) {
          if (path.type != 'direct') {
            selectedProxyPath = path;
            break;
          }
        }
      }
      final decision =
          RoutingPolicyReconcileDecisionView.acceptBuiltInResolution(
        expectedCurrentPolicySha256: impact.oldPolicySha256,
        expectedProfileContentSha256: impact.newProfileContentSha256,
        ref: currentPolicy.builtIn!,
        selectedProxyPath: selectedProxyPath,
      );
      return ProfileSaveImpactReview(
        kind: ProfileSavePolicyImpactKind.reResolved,
        canSave: !runtimeBlocked,
        runtimeBlocked: runtimeBlocked,
        artifactConfigSha256: preview.result.configHash,
        oldPolicySha256: impact.oldPolicySha256,
        newPolicySha256: impact.newPolicySha256,
        issues: impact.issues,
        routingPolicyReconcile: decision,
      );
    case RoutingPolicyModeView.custom:
      final decision =
          RoutingPolicyReconcileDecisionView.acknowledgeCustomNeedsAttention(
        expectedCurrentPolicySha256: impact.oldPolicySha256,
      );
      return ProfileSaveImpactReview(
        kind: ProfileSavePolicyImpactKind.customNeedsAttention,
        canSave: !runtimeBlocked,
        runtimeBlocked: runtimeBlocked,
        artifactConfigSha256: preview.result.configHash,
        oldPolicySha256: impact.oldPolicySha256,
        newPolicySha256: impact.newPolicySha256,
        issues: impact.issues,
        routingPolicyReconcile: decision,
      );
  }
}

ProfileSaveImpactReview _blockedReview({
  required ProfileArtifactPreviewView preview,
  required RoutingPolicyImpactView impact,
  required ProfileSavePolicyImpactKind kind,
  required bool runtimeBlocked,
}) {
  return ProfileSaveImpactReview(
    kind: kind,
    canSave: false,
    runtimeBlocked: runtimeBlocked,
    artifactConfigSha256: preview.result.configHash,
    oldPolicySha256: impact.oldPolicySha256,
    newPolicySha256: impact.newPolicySha256,
    issues: impact.issues,
    routingPolicyReconcile: null,
  );
}
