import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../config/config_widgets.dart';
import '../diagnostics/diagnostic_export_policy.dart';
import '../profile/profile_import_coordinator.dart';
import '../profile/profile_import_state.dart';
import '../profile/profile_save_impact.dart';
import '../profile/profile_widgets.dart';
import '../rules/rule_overlay_dialog.dart';
import '../widgets/presentation.dart';

const diagnosticExportSummarySemanticsIdentifier =
    'netpilot.diagnostics.export.summary';
const diagnosticExportFullEvidenceSemanticsIdentifier =
    'netpilot.diagnostics.export.full_connection_evidence';
const diagnosticExportPrivacyCancelSemanticsIdentifier =
    'netpilot.diagnostics.export.cancel';
const profileSaveImpactSemanticsIdentifier = 'netpilot.profile.save_impact';
const profileSaveImpactCancelSemanticsIdentifier =
    'netpilot.profile.save_impact.cancel';
const profileSaveImpactConfirmSemanticsIdentifier =
    'netpilot.profile.save_impact.confirm';

/// All modal interactions for the home presentation layer.
class HomeDialogs {
  const HomeDialogs(this.context);

  final BuildContext context;

  Future<ProfileImportDecision?> confirmProfileImport(
    ProfileImportPreviewResult preview,
  ) {
    return showDialog<ProfileImportDecision>(
      context: context,
      builder: (_) => ImportProfilePreviewDialog(
        profile: preview.profile,
        exactDuplicateProfiles: preview.exactContentMatches,
      ),
    );
  }

  Future<String?> requestProfileName(ProfileSummaryView summary) {
    return showDialog<String>(
      context: context,
      builder: (_) => RenameProfileDialog(
        initialName: summary.sourceName,
      ),
    );
  }

  Future<bool> confirmDeleteProfile(ProfileSummaryView summary) {
    final t = context.t;
    return _confirm(
      title: t.deleteProfile,
      body: t.deleteProfileConfirm(summary.sourceName),
      confirmLabel: t.deleteProfile,
    );
  }

  Future<ProfileSaveReviewDecision?> reviewProfileSaveImpact({
    required ProfileArtifactPreviewView preview,
    required RoutingPolicyBundleView? currentPolicy,
    required TunnelStatusView tunnelStatus,
  }) {
    final review = profileSaveImpactReview(
      preview: preview,
      currentPolicy: currentPolicy,
      tunnelStatus: tunnelStatus,
    );
    return showDialog<ProfileSaveReviewDecision>(
      context: context,
      builder: (dialogContext) {
        final t = dialogContext.t;
        return Semantics(
          identifier: profileSaveImpactSemanticsIdentifier,
          container: true,
          child: AlertDialog(
            title: Text(t.profileSaveImpactTitle),
            content: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 560),
              child: SingleChildScrollView(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(t.profileSaveImpactSummary),
                    const SizedBox(height: NetPilotSpacing.md),
                    _ProfileSaveImpactRow(
                      icon: Icons.inventory_2_outlined,
                      title: t.profileSaveArtifactImpact,
                      body: t.profileSaveArtifactImpactBody,
                    ),
                    const SizedBox(height: NetPilotSpacing.sm),
                    _ProfileSaveImpactRow(
                      icon: _profileSavePolicyImpactIcon(review.kind),
                      title: t.profileSavePolicyImpact,
                      body: _profileSavePolicyImpactBody(t, review.kind),
                      attention: review.kind ==
                              ProfileSavePolicyImpactKind.incompatible ||
                          review.kind == ProfileSavePolicyImpactKind.stale ||
                          review.kind ==
                              ProfileSavePolicyImpactKind.customNeedsAttention,
                    ),
                    const SizedBox(height: NetPilotSpacing.sm),
                    _ProfileSaveImpactRow(
                      icon: Icons.vpn_lock_outlined,
                      title: t.profileSaveRuntimeImpact,
                      body: review.runtimeBlocked
                          ? t.profileSaveRuntimeBlocked
                          : t.profileSaveRuntimeStopped,
                      attention: review.runtimeBlocked,
                    ),
                    const SizedBox(height: NetPilotSpacing.sm),
                    _ProfileSaveImpactRow(
                      icon: Icons.description_outlined,
                      title: t.profileSaveSourceFileImpact,
                      body: t.profileSaveSourceFileImpactBody,
                    ),
                    if (review.issues.isNotEmpty) ...[
                      const SizedBox(height: NetPilotSpacing.sm),
                      _ProfileSaveImpactRow(
                        icon: Icons.warning_amber_outlined,
                        title: t.profileSavePolicyIssues,
                        body: review.issues
                            .map((issue) => _profileSaveIssueText(t, issue))
                            .join('\n'),
                        attention: true,
                      ),
                    ],
                    const SizedBox(height: NetPilotSpacing.sm),
                    ExpansionTile(
                      tilePadding: EdgeInsets.zero,
                      childrenPadding: EdgeInsets.zero,
                      shape: const Border(),
                      collapsedShape: const Border(),
                      leading: const Icon(Icons.fingerprint_outlined),
                      title: Text(t.profileSaveTechnicalEvidence),
                      subtitle: Text(t.profileSaveTechnicalEvidenceSummary),
                      children: [
                        SelectableText(
                          [
                            '${t.previewArtifactHash}: ${review.artifactConfigSha256}',
                            if (review.oldPolicySha256.isNotEmpty)
                              '${t.profileSaveOldPolicyHash}: ${review.oldPolicySha256}',
                            if (review.newPolicySha256.isNotEmpty)
                              '${t.profileSaveNewPolicyHash}: ${review.newPolicySha256}',
                          ].join('\n'),
                          style: Theme.of(dialogContext)
                              .textTheme
                              .bodySmall
                              ?.copyWith(fontFamily: 'monospace'),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
            actions: [
              Semantics(
                identifier: profileSaveImpactCancelSemanticsIdentifier,
                button: true,
                child: TextButton(
                  onPressed: () => Navigator.of(dialogContext).pop(),
                  child: Text(review.canSave ? t.cancel : t.close),
                ),
              ),
              if (review.canSave)
                Semantics(
                  identifier: profileSaveImpactConfirmSemanticsIdentifier,
                  button: true,
                  child: FilledButton(
                    onPressed: () => Navigator.of(dialogContext).pop(
                      ProfileSaveReviewDecision(
                        routingPolicyReconcile: review.routingPolicyReconcile,
                      ),
                    ),
                    child: Text(
                      review.requiresExplicitPolicyDecision
                          ? t.saveAndUpdateStrategy
                          : t.confirmSaveProfile,
                    ),
                  ),
                ),
            ],
          ),
        );
      },
    );
  }

  Future<bool> confirmTunnelRecovery() {
    final t = context.t;
    return _confirm(
      title: t.recoverTunnelSession,
      body: t.recoverTunnelSessionBody,
      confirmLabel: t.recoverTunnelSession,
    );
  }

  Future<bool> confirmBuiltInPolicySelection(
    BuiltInPolicyResolutionView policy,
  ) {
    final t = context.t;
    return _confirm(
      title: t.policyName(policy.ref.id),
      body:
          '${t.policyDescription(policy.ref.id)}\n\n${t.strategyChangeConfirm}',
      confirmLabel: t.useThisStrategy,
    );
  }

  Future<bool> confirmCreateCustomPolicy() {
    final t = context.t;
    return _confirm(
      title: t.createCustomPolicy,
      body: t.createCustomPolicyConfirm,
      confirmLabel: t.createCustomPolicy,
    );
  }

  Future<bool> confirmAdaptiveRoutingMigration(
    AdaptiveRoutingMigrationPreviewView preview,
  ) {
    final t = context.t;
    return _confirm(
      title: t.routingModelUpgrade,
      body: '${t.routingModelVersion(
        preview.sourceModelVersion,
        preview.targetModelVersion,
      )}\n\n${t.routingModelUpgradeBody}\n\n${t.equivalentBehavior}',
      confirmLabel: t.applyUpgrade,
    );
  }

  Future<RuleOverlayDraft?> editRuleOverlay(
    RuleOverlayView rule,
    List<PathRefView> availablePaths, {
    required bool Function() isCurrent,
  }) {
    return showRuleOverlayEditDialog(
      context: context,
      rule: rule,
      availablePaths: availablePaths,
      isCurrent: isCurrent,
    );
  }

  Future<RuleOverlayDraft?> createRuleOverlay(
    RuleOverlayDraft draft,
    List<PathRefView> availablePaths, {
    required bool Function() isCurrent,
  }) {
    final t = context.t;
    return showRuleOverlayDraftDialog(
      context: context,
      title: t.newRule,
      submitLabel: t.addRule,
      draft: draft,
      availablePaths: availablePaths,
      isCurrent: isCurrent,
    );
  }

  Future<RuleOverlayDraft?> reviewRuleOverlay(
    RuleOverlayDraft draft,
    List<PathRefView> availablePaths, {
    required bool Function() isCurrent,
  }) {
    return showRuleOverlayDraftDialog(
      context: context,
      draft: draft,
      availablePaths: availablePaths,
      isCurrent: isCurrent,
    );
  }

  Future<bool> confirmDeleteRuleOverlay(RuleOverlayView rule) {
    final t = context.t;
    return _confirm(
      title: t.deleteRule,
      body: t.deleteRuleConfirm(matchTitle(context, rule.kind, rule.value)),
      confirmLabel: t.deleteRule,
    );
  }

  Future<bool> confirmClearDecisionCache() {
    final t = context.t;
    return _confirm(
      title: t.clearAllCache,
      body: t.clearAllCacheConfirm,
      confirmLabel: t.clearAllCache,
    );
  }

  Future<bool> confirmClearRuntimeDiagnostics() {
    final t = context.t;
    return _confirm(
      title: t.clearRuntimeDiagnostics,
      body: t.clearRuntimeDiagnosticsConfirm,
      confirmLabel: t.clearRuntimeDiagnostics,
    );
  }

  Future<DiagnosticExportEvidenceLevel?> chooseDiagnosticExportEvidenceLevel() {
    return showDialog<DiagnosticExportEvidenceLevel>(
      context: context,
      builder: (dialogContext) {
        final t = dialogContext.t;
        return AlertDialog(
          title: Text(t.diagnosticExportPrivacyTitle),
          content: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 520),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(t.diagnosticExportPrivacyBody),
                const SizedBox(height: 12),
                Semantics(
                  identifier: diagnosticExportSummarySemanticsIdentifier,
                  button: true,
                  child: ListTile(
                    contentPadding: EdgeInsets.zero,
                    leading: const Icon(Icons.privacy_tip_outlined),
                    title: Text(t.diagnosticExportSummary),
                    subtitle: Text(t.diagnosticExportSummaryBody),
                    onTap: () => Navigator.of(dialogContext).pop(
                      DiagnosticExportEvidenceLevel.summary,
                    ),
                  ),
                ),
                const Divider(),
                Semantics(
                  identifier: diagnosticExportFullEvidenceSemanticsIdentifier,
                  button: true,
                  child: ListTile(
                    contentPadding: EdgeInsets.zero,
                    leading: const Icon(Icons.fact_check_outlined),
                    title: Text(t.diagnosticExportFullEvidence),
                    subtitle: Text(t.diagnosticExportFullEvidenceBody),
                    onTap: () => Navigator.of(dialogContext).pop(
                      DiagnosticExportEvidenceLevel.fullConnectionEvidence,
                    ),
                  ),
                ),
              ],
            ),
          ),
          actions: [
            Semantics(
              identifier: diagnosticExportPrivacyCancelSemanticsIdentifier,
              button: true,
              child: TextButton(
                onPressed: () => Navigator.of(dialogContext).pop(),
                child: Text(t.cancel),
              ),
            ),
          ],
        );
      },
    );
  }

  Future<bool> _confirm({
    required String title,
    required String body,
    required String confirmLabel,
  }) async {
    return await showDialog<bool>(
          context: context,
          builder: (dialogContext) {
            final t = dialogContext.t;
            return AlertDialog(
              title: Text(title),
              content: Text(body),
              actions: [
                TextButton(
                  onPressed: () => Navigator.of(dialogContext).pop(false),
                  child: Text(t.cancel),
                ),
                FilledButton(
                  onPressed: () => Navigator.of(dialogContext).pop(true),
                  child: Text(confirmLabel),
                ),
              ],
            );
          },
        ) ??
        false;
  }
}

class _ProfileSaveImpactRow extends StatelessWidget {
  const _ProfileSaveImpactRow({
    required this.icon,
    required this.title,
    required this.body,
    this.attention = false,
  });

  final IconData icon;
  final String title;
  final String body;
  final bool attention;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: attention
            ? colors.tertiaryContainer.withValues(alpha: 0.55)
            : colors.surfaceContainerLow,
        border: Border.all(color: colors.outlineVariant),
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.sm),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Icon(icon, size: 20),
            const SizedBox(width: NetPilotSpacing.sm),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(title, style: Theme.of(context).textTheme.labelLarge),
                  const SizedBox(height: NetPilotSpacing.xxs),
                  Text(body),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

IconData _profileSavePolicyImpactIcon(ProfileSavePolicyImpactKind kind) =>
    switch (kind) {
      ProfileSavePolicyImpactKind.unchanged => Icons.check_circle_outline,
      ProfileSavePolicyImpactKind.reResolved => Icons.sync_outlined,
      ProfileSavePolicyImpactKind.customNeedsAttention ||
      ProfileSavePolicyImpactKind.incompatible ||
      ProfileSavePolicyImpactKind.stale =>
        Icons.warning_amber_outlined,
      ProfileSavePolicyImpactKind.policyEvidenceUnavailable =>
        Icons.info_outline,
    };

String _profileSavePolicyImpactBody(
  AppStrings t,
  ProfileSavePolicyImpactKind kind,
) =>
    switch (kind) {
      ProfileSavePolicyImpactKind.policyEvidenceUnavailable =>
        t.profileSavePolicyEvidenceUnavailable,
      ProfileSavePolicyImpactKind.unchanged => t.profileSavePolicyUnchanged,
      ProfileSavePolicyImpactKind.reResolved => t.profileSavePolicyReResolved,
      ProfileSavePolicyImpactKind.customNeedsAttention =>
        t.profileSaveCustomNeedsAttention,
      ProfileSavePolicyImpactKind.incompatible =>
        t.profileSavePolicyIncompatible,
      ProfileSavePolicyImpactKind.stale => t.profileSavePolicyStale,
    };

String _profileSaveIssueText(AppStrings t, RoutingPolicyIssueView issue) {
  final path = issue.path?.label ?? '';
  return path.isEmpty
      ? t.profileSavePolicyIssue(issue.code)
      : t.profileSavePolicyIssueWithPath(issue.code, path);
}
