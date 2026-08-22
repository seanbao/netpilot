import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../help/netpilot_help_center.dart';
import 'home_status_explanation.dart';

const currentStatusExplanationSemanticsIdentifier =
    'netpilot.home.status.explanation';
const currentStatusExplanationCloseSemanticsIdentifier =
    'netpilot.home.status.explanation.close';
const currentStatusExplanationGuideSemanticsIdentifier =
    'netpilot.home.status.explanation.guide';
const currentStatusExplanationPrimaryActionSemanticsIdentifier =
    'netpilot.home.status.explanation.primary_action';

enum _CurrentStatusSheetResult { openGuide, runPrimaryAction }

Future<void> showCurrentStatusExplanation(
  BuildContext context, {
  required ProfileView? profile,
  required bool profileAuthorityUnavailable,
  required RuntimeConfigView? runtimeConfig,
  required TunnelStatusView tunnelStatus,
  required bool smartRouting,
  required VoidCallback onImport,
  required VoidCallback onStart,
  required VoidCallback onOpenDiagnostics,
}) async {
  final explanation = homeStatusExplanation(
    t: context.t,
    profile: profile,
    profileAuthorityUnavailable: profileAuthorityUnavailable,
    runtimeConfig: runtimeConfig,
    tunnelStatus: tunnelStatus,
    smartRouting: smartRouting,
  );
  final result = await showModalBottomSheet<_CurrentStatusSheetResult>(
    context: context,
    barrierLabel: context.t.closeStatusExplanation,
    isScrollControlled: true,
    showDragHandle: true,
    builder: (sheetContext) => CurrentStatusExplanationSheet(
      explanation: explanation,
    ),
  );
  if (!context.mounted || result == null) return;
  if (result == _CurrentStatusSheetResult.openGuide) {
    await showNetPilotHelpCenter(
      context,
      initialTopic: NetPilotHelpTopic.status,
    );
    return;
  }
  switch (explanation.primaryAction) {
    case HomeStatusPrimaryAction.importProfile:
      onImport();
    case HomeStatusPrimaryAction.startTunnel:
      onStart();
    case HomeStatusPrimaryAction.openDiagnostics:
      onOpenDiagnostics();
    case null:
      break;
  }
}

class CurrentStatusExplanationSheet extends StatelessWidget {
  const CurrentStatusExplanationSheet({
    super.key,
    required this.explanation,
  });

  final HomeStatusExplanation explanation;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Semantics(
      identifier: currentStatusExplanationSemanticsIdentifier,
      container: true,
      label: '${t.currentStatusExplanation}，${explanation.conclusion}',
      child: SafeArea(
        top: false,
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(
            NetPilotSpacing.md,
            0,
            NetPilotSpacing.md,
            NetPilotSpacing.lg,
          ),
          child: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(
                maxWidth: NetPilotLayout.maximumContentWidth,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Padding(
                        padding: EdgeInsets.only(top: 3),
                        child: Icon(Icons.info_outline),
                      ),
                      const SizedBox(width: NetPilotSpacing.sm),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              t.currentStatusExplanation,
                              style: Theme.of(context).textTheme.headlineSmall,
                            ),
                            const SizedBox(height: NetPilotSpacing.xxs),
                            Text(t.currentStatusExplanationSummary),
                          ],
                        ),
                      ),
                      Semantics(
                        identifier:
                            currentStatusExplanationCloseSemanticsIdentifier,
                        button: true,
                        child: IconButton(
                          tooltip: t.closeStatusExplanation,
                          onPressed: () => Navigator.of(context).pop(),
                          icon: const Icon(Icons.close),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: NetPilotSpacing.md),
                  _StatusExplanationRow(
                    icon: Icons.fact_check_outlined,
                    title: t.statusConclusion,
                    body: explanation.conclusion,
                    emphasized: true,
                  ),
                  const SizedBox(height: NetPilotSpacing.sm),
                  _StatusExplanationRow(
                    icon: Icons.policy_outlined,
                    title: t.statusEvidence,
                    body: explanation.evidence,
                  ),
                  const SizedBox(height: NetPilotSpacing.sm),
                  _StatusExplanationRow(
                    icon: Icons.account_tree_outlined,
                    title: t.statusRoutingScope,
                    body: explanation.routingScope,
                  ),
                  const SizedBox(height: NetPilotSpacing.sm),
                  _StatusExplanationRow(
                    icon: Icons.schedule_outlined,
                    title: t.statusEffectTiming,
                    body: explanation.effectTiming,
                  ),
                  const SizedBox(height: NetPilotSpacing.sm),
                  _StatusExplanationRow(
                    icon: Icons.arrow_forward_outlined,
                    title: t.statusNextStep,
                    body: explanation.nextStep,
                  ),
                  const SizedBox(height: NetPilotSpacing.md),
                  Wrap(
                    spacing: NetPilotSpacing.sm,
                    runSpacing: NetPilotSpacing.sm,
                    alignment: WrapAlignment.end,
                    children: [
                      Semantics(
                        identifier:
                            currentStatusExplanationGuideSemanticsIdentifier,
                        button: true,
                        child: OutlinedButton.icon(
                          onPressed: () => Navigator.of(context).pop(
                            _CurrentStatusSheetResult.openGuide,
                          ),
                          icon: const Icon(Icons.menu_book_outlined),
                          label: Text(t.viewStatusGuide),
                        ),
                      ),
                      if (explanation.primaryAction != null)
                        Semantics(
                          identifier:
                              currentStatusExplanationPrimaryActionSemanticsIdentifier,
                          button: true,
                          child: FilledButton.icon(
                            onPressed: () => Navigator.of(context).pop(
                              _CurrentStatusSheetResult.runPrimaryAction,
                            ),
                            icon: Icon(
                              _primaryActionIcon(explanation.primaryAction!),
                            ),
                            label: Text(explanation.primaryActionLabel),
                          ),
                        ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  IconData _primaryActionIcon(HomeStatusPrimaryAction action) =>
      switch (action) {
        HomeStatusPrimaryAction.importProfile => Icons.add_outlined,
        HomeStatusPrimaryAction.startTunnel => Icons.vpn_lock_outlined,
        HomeStatusPrimaryAction.openDiagnostics => Icons.speed_outlined,
      };
}

class _StatusExplanationRow extends StatelessWidget {
  const _StatusExplanationRow({
    required this.icon,
    required this.title,
    required this.body,
    this.emphasized = false,
  });

  final IconData icon;
  final String title;
  final String body;
  final bool emphasized;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: emphasized
            ? colors.primaryContainer.withValues(alpha: 0.55)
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
