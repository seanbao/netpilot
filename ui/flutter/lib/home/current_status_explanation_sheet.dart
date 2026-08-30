import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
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

const currentStatusExplanationDetailsSemanticsIdentifier =
    'netpilot.home.status.explanation.details';

// A dismissed sheet returns no result. An explicit result without a primary
// action opens the guide.
typedef _CurrentStatusSheetResult = ({HomeStatusPrimaryAction? action});

Future<void> showCurrentStatusExplanation(
  BuildContext context, {
  required HomeStatusExplanation Function() readExplanation,
  Listenable? changes,
  required VoidCallback onImport,
  required VoidCallback onOpenProfileDraft,
  required VoidCallback onStart,
  required VoidCallback onOpenDiagnostics,
  VoidCallback? onRecheckTunnelStatus,
}) async {
  final controls = ConnectionControlsScope.maybeOf(context);
  Widget buildSheet(BuildContext context) => CurrentStatusExplanationSheet(
        explanation: readExplanation(),
        canRecheckStatus: onRecheckTunnelStatus != null,
      );
  final result = await showModalBottomSheet<_CurrentStatusSheetResult>(
    context: context,
    barrierLabel: context.t.closeStatusExplanation,
    isScrollControlled: true,
    useSafeArea: true,
    showDragHandle: false,
    backgroundColor: NetPilotTheme.canvas,
    constraints: const BoxConstraints(maxWidth: 720),
    builder: (sheetContext) => connectionAwareBottomSheet(
      sheetContext,
      controlsBuilder: controls,
      allowStatusRecheck: onRecheckTunnelStatus == null,
      child: changes == null
          ? buildSheet(sheetContext)
          : ListenableBuilder(
              listenable: changes,
              builder: (context, _) => buildSheet(context),
            ),
    ),
  );
  if (!context.mounted || result == null) return;
  final requestedAction = result.action;
  if (requestedAction == null) {
    await showNetPilotHelpCenter(
      context,
      initialTopic: NetPilotHelpTopic.status,
    );
    return;
  }
  // A transition can settle while the sheet closes. Never execute an action
  // that has become unavailable, or substitute a different action for the tap.
  if (readExplanation().primaryAction != requestedAction) return;
  switch (requestedAction) {
    case HomeStatusPrimaryAction.importProfile:
      onImport();
    case HomeStatusPrimaryAction.openProfileDraft:
      onOpenProfileDraft();
    case HomeStatusPrimaryAction.startTunnel:
      onStart();
    case HomeStatusPrimaryAction.openDiagnostics:
      onOpenDiagnostics();
    case HomeStatusPrimaryAction.recheckStatus:
      onRecheckTunnelStatus?.call();
  }
}

class CurrentStatusExplanationSheet extends StatelessWidget {
  const CurrentStatusExplanationSheet({
    super.key,
    required this.explanation,
    this.canRecheckStatus = false,
  });

  final HomeStatusExplanation explanation;
  final bool canRecheckStatus;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final action = !canRecheckStatus &&
            explanation.primaryAction == HomeStatusPrimaryAction.recheckStatus
        ? null
        : explanation.primaryAction;
    return Semantics(
      identifier: currentStatusExplanationSemanticsIdentifier,
      container: true,
      child: SafeArea(
        top: false,
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxWidth: NetPilotLayout.maximumContentWidth,
            maxHeight: MediaQuery.sizeOf(context).height * 0.9,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              ExperienceSheetHeader(
                icon: Icons.info_outline,
                title: Text(t.currentStatusExplanation),
                trailing: Semantics(
                  identifier: currentStatusExplanationCloseSemanticsIdentifier,
                  button: true,
                  child: IconButton(
                    tooltip: t.closeStatusExplanation,
                    onPressed: () => Navigator.of(context).pop(),
                    icon: const Icon(Icons.close),
                  ),
                ),
              ),
              Flexible(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.symmetric(
                      horizontal: NetPilotSpacing.lg),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      ExperienceSection(
                        tone: ExperienceTone.action,
                        padding: const EdgeInsets.all(NetPilotSpacing.md),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Semantics(
                              header: true,
                              child: Text(
                                explanation.conclusion,
                                style: theme.textTheme.titleLarge?.copyWith(
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                            ),
                            if (action == null ||
                                explanation.nextStep !=
                                    explanation.primaryActionLabel) ...[
                              const SizedBox(height: NetPilotSpacing.xs),
                              Text(
                                explanation.nextStep,
                                style: theme.textTheme.bodyMedium?.copyWith(
                                  color: theme.colorScheme.onSurfaceVariant,
                                ),
                              ),
                            ],
                          ],
                        ),
                      ),
                      const SizedBox(height: NetPilotSpacing.sm),
                      Semantics(
                        identifier:
                            currentStatusExplanationDetailsSemanticsIdentifier,
                        child: ExperienceSection(
                            child: ExpansionTile(
                          tilePadding:
                              const EdgeInsets.symmetric(horizontal: 12),
                          childrenPadding: const EdgeInsets.fromLTRB(
                              12, 0, 12, NetPilotSpacing.sm),
                          shape: const Border(),
                          collapsedShape: const Border(),
                          leading: const ExperienceIconTile(
                            Icons.analytics_outlined,
                            tone: ExperienceTone.action,
                            size: 32,
                          ),
                          title: Text(t.statusDetails),
                          children: [
                            _StatusExplanationRow(
                              title: t.statusEvidence,
                              body: explanation.evidence,
                            ),
                            _StatusExplanationRow(
                              title: t.statusRoutingScope,
                              body: explanation.routingScope,
                            ),
                            _StatusExplanationRow(
                              title: t.statusEffectTiming,
                              body: explanation.effectTiming,
                            ),
                          ],
                        )),
                      ),
                      Align(
                        alignment: AlignmentDirectional.centerStart,
                        child: Semantics(
                          identifier:
                              currentStatusExplanationGuideSemanticsIdentifier,
                          button: true,
                          child: TextButton.icon(
                            onPressed: () => Navigator.of(context)
                                .pop<_CurrentStatusSheetResult>(
                                    const (action: null)),
                            icon: const Icon(Icons.help_outline, size: 18),
                            label: Text(t.viewStatusGuide),
                          ),
                        ),
                      ),
                      const SizedBox(height: NetPilotSpacing.sm),
                    ],
                  ),
                ),
              ),
              if (action != null)
                ConnectionActionDock(
                    controls: Padding(
                  padding: const EdgeInsets.fromLTRB(
                    NetPilotSpacing.lg,
                    NetPilotSpacing.sm,
                    NetPilotSpacing.lg,
                    NetPilotSpacing.md,
                  ),
                  child: Semantics(
                    identifier:
                        currentStatusExplanationPrimaryActionSemanticsIdentifier,
                    button: true,
                    child: FilledButton.icon(
                      onPressed: () => Navigator.of(context)
                          .pop<_CurrentStatusSheetResult>((action: action)),
                      icon: Icon(_primaryActionIcon(action)),
                      label: Text(explanation.primaryActionLabel,
                          textAlign: TextAlign.center),
                    ),
                  ),
                )),
            ],
          ),
        ),
      ),
    );
  }

  IconData _primaryActionIcon(HomeStatusPrimaryAction action) =>
      switch (action) {
        HomeStatusPrimaryAction.importProfile => Icons.add_outlined,
        HomeStatusPrimaryAction.openProfileDraft => Icons.edit_outlined,
        HomeStatusPrimaryAction.startTunnel => Icons.vpn_lock_outlined,
        HomeStatusPrimaryAction.openDiagnostics => Icons.speed_outlined,
        HomeStatusPrimaryAction.recheckStatus => Icons.sync_outlined,
      };
}

class _StatusExplanationRow extends StatelessWidget {
  const _StatusExplanationRow({
    required this.title,
    required this.body,
  });

  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: NetPilotSpacing.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            title,
            style: theme.textTheme.labelLarge?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: NetPilotSpacing.xxs),
          Text(body),
        ],
      ),
    );
  }
}
