import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models.dart';
import '../config/config_widgets.dart';
import '../diagnostics/diagnostic_export_policy.dart';
import '../profile/profile_import_coordinator.dart';
import '../profile/profile_import_state.dart';
import '../profile/profile_widgets.dart';
import '../rules/rule_overlay_dialog.dart';
import '../widgets/presentation.dart';

const diagnosticExportSummarySemanticsIdentifier =
    'netpilot.diagnostics.export.summary';
const diagnosticExportFullEvidenceSemanticsIdentifier =
    'netpilot.diagnostics.export.full_connection_evidence';
const diagnosticExportPrivacyCancelSemanticsIdentifier =
    'netpilot.diagnostics.export.cancel';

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
    List<PathRefView> availablePaths,
  ) {
    return showRuleOverlayEditDialog(
      context: context,
      rule: rule,
      availablePaths: availablePaths,
    );
  }

  Future<RuleOverlayDraft?> reviewRuleOverlay(
    RuleOverlayDraft draft,
    List<PathRefView> availablePaths,
  ) {
    return showRuleOverlayDraftDialog(
      context: context,
      draft: draft,
      availablePaths: availablePaths,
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
