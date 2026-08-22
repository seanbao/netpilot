import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_route.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';
import '../widgets/tunnel_presentation.dart';

const advancedConnectionBarSemanticsIdentifier = 'netpilot.advanced.connection';
const advancedProfilesSemanticsIdentifier = 'netpilot.advanced.profiles';
const advancedPolicySemanticsIdentifier = 'netpilot.advanced.policy';
const advancedRulesSemanticsIdentifier = 'netpilot.advanced.rules';
const advancedDiagnosticsSemanticsIdentifier = 'netpilot.advanced.diagnostics';

class AdvancedWorkspace extends StatelessWidget {
  const AdvancedWorkspace({
    super.key,
    required this.route,
    required this.profile,
    required this.tunnelStatus,
    required this.busy,
    required this.stopInProgress,
    required this.failureResolutionInProgress,
    required this.onSectionSelected,
    required this.onStartTunnel,
    required this.onRunSecondaryTunnelAction,
    required this.child,
  }) : assert(route != HomeRoute.home);

  final HomeRoute route;
  final ProfileView? profile;
  final TunnelStatusView tunnelStatus;
  final bool busy;
  final bool stopInProgress;
  final bool failureResolutionInProgress;
  final ValueChanged<int> onSectionSelected;
  final VoidCallback onStartTunnel;
  final VoidCallback onRunSecondaryTunnelAction;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(
            NetPilotSpacing.md,
            NetPilotSpacing.xs,
            NetPilotSpacing.md,
            NetPilotSpacing.xxs,
          ),
          child: _AdvancedConnectionBar(
            profile: profile,
            tunnelStatus: tunnelStatus,
            busy: busy,
            stopInProgress: stopInProgress,
            failureResolutionInProgress: failureResolutionInProgress,
            onStartTunnel: onStartTunnel,
            onRunSecondaryTunnelAction: onRunSecondaryTunnelAction,
          ),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: NetPilotSpacing.md),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(NetPilotRadii.card),
            child: _AdvancedSectionNavigation(
              selectedIndex: route.advancedSectionIndex,
              labels: [
                t.profile,
                t.policy,
                t.rules,
                t.diagnostics,
              ],
              onSelected: onSectionSelected,
            ),
          ),
        ),
        const SizedBox(height: NetPilotSpacing.xxs),
        Expanded(
          child: KeyedSubtree(
            key: ValueKey<HomeRoute>(route),
            child: child,
          ),
        ),
      ],
    );
  }
}

class _AdvancedSectionNavigation extends StatefulWidget {
  const _AdvancedSectionNavigation({
    required this.selectedIndex,
    required this.labels,
    required this.onSelected,
  });

  final int selectedIndex;
  final List<String> labels;
  final ValueChanged<int> onSelected;

  @override
  State<_AdvancedSectionNavigation> createState() =>
      _AdvancedSectionNavigationState();
}

class _AdvancedSectionNavigationState
    extends State<_AdvancedSectionNavigation> {
  final _scrollController = ScrollController();
  final _destinationKeys = List<GlobalKey>.generate(4, (_) => GlobalKey());

  static const _identifiers = [
    advancedProfilesSemanticsIdentifier,
    advancedPolicySemanticsIdentifier,
    advancedRulesSemanticsIdentifier,
    advancedDiagnosticsSemanticsIdentifier,
  ];
  static const _icons = [
    Icons.description_outlined,
    Icons.route_outlined,
    Icons.rule_outlined,
    Icons.speed_outlined,
  ];
  static const _selectedIcons = [
    Icons.description,
    Icons.route,
    Icons.rule,
    Icons.speed,
  ];

  @override
  void initState() {
    super.initState();
    _revealSelectedDestination();
  }

  @override
  void didUpdateWidget(covariant _AdvancedSectionNavigation oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.selectedIndex != widget.selectedIndex) {
      _revealSelectedDestination();
    }
  }

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  void _revealSelectedDestination() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final destinationContext =
          _destinationKeys[widget.selectedIndex].currentContext;
      if (destinationContext == null) return;
      Scrollable.ensureVisible(
        destinationContext,
        alignment: 0.5,
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOut,
      );
    });
  }

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: colors.surfaceContainerLow,
        border: Border.all(color: colors.outlineVariant),
        borderRadius: BorderRadius.circular(NetPilotRadii.card),
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final textScale = MediaQuery.textScalerOf(context).scale(1);
          final fitsAll = constraints.maxWidth >= 320 && textScale <= 1.3;
          final navigation = fitsAll
              ? SizedBox(
                  width: constraints.maxWidth,
                  child: Padding(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 4, vertical: 6),
                    child: Row(
                      children: [
                        for (var index = 0;
                            index < widget.labels.length;
                            index += 1)
                          Expanded(
                            child: _destination(
                              context,
                              index,
                              compact: true,
                            ),
                          ),
                      ],
                    ),
                  ),
                )
              : Padding(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 4, vertical: 6),
                  child: Row(
                    children: [
                      for (var index = 0;
                          index < widget.labels.length;
                          index += 1)
                        _destination(context, index, compact: false),
                    ],
                  ),
                );
          return Scrollbar(
            controller: _scrollController,
            child: SingleChildScrollView(
              controller: _scrollController,
              scrollDirection: Axis.horizontal,
              physics: fitsAll
                  ? const NeverScrollableScrollPhysics()
                  : const ClampingScrollPhysics(),
              child: navigation,
            ),
          );
        },
      ),
    );
  }

  Widget _destination(
    BuildContext context,
    int index, {
    required bool compact,
  }) {
    final colors = Theme.of(context).colorScheme;
    final selected = widget.selectedIndex == index;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 2),
      child: Semantics(
        key: _destinationKeys[index],
        identifier: _identifiers[index],
        label: widget.labels[index],
        button: true,
        selected: selected,
        onTap: () => widget.onSelected(index),
        child: ExcludeSemantics(
          child: Material(
            color: selected ? colors.primaryContainer : Colors.transparent,
            borderRadius: BorderRadius.circular(NetPilotRadii.control),
            child: InkWell(
              borderRadius: BorderRadius.circular(NetPilotRadii.control),
              onTap: () => widget.onSelected(index),
              child: compact
                  ? Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 4,
                        vertical: 7,
                      ),
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(
                            selected ? _selectedIcons[index] : _icons[index],
                            size: 20,
                          ),
                          const SizedBox(height: 2),
                          FittedBox(
                            fit: BoxFit.scaleDown,
                            child: Text(
                              widget.labels[index],
                              maxLines: 1,
                              style: Theme.of(context).textTheme.labelMedium,
                            ),
                          ),
                        ],
                      ),
                    )
                  : ConstrainedBox(
                      constraints: const BoxConstraints(minWidth: 96),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 12,
                          vertical: 10,
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Icon(
                              selected ? _selectedIcons[index] : _icons[index],
                              size: 20,
                            ),
                            const SizedBox(width: 7),
                            Text(widget.labels[index], maxLines: 1),
                          ],
                        ),
                      ),
                    ),
            ),
          ),
        ),
      ),
    );
  }
}

class _AdvancedConnectionBar extends StatelessWidget {
  const _AdvancedConnectionBar({
    required this.profile,
    required this.tunnelStatus,
    required this.busy,
    required this.stopInProgress,
    required this.failureResolutionInProgress,
    required this.onStartTunnel,
    required this.onRunSecondaryTunnelAction,
  });

  final ProfileView? profile;
  final TunnelStatusView tunnelStatus;
  final bool busy;
  final bool stopInProgress;
  final bool failureResolutionInProgress;
  final VoidCallback onStartTunnel;
  final VoidCallback onRunSecondaryTunnelAction;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final action = TunnelActionState(
      state: tunnelStatus.lifecycle.state,
      session: tunnelStatus.lifecycle.session,
      hasProfile: profile != null,
      busy: busy,
      stopInProgress: stopInProgress,
      failureResolutionInProgress: failureResolutionInProgress,
    );
    final useSecondary = action.isRunning ||
        action.isPending ||
        action.hasRetainedRecoveryOwner ||
        action.hasCorruptSession;
    final stateLabel = tunnelOutcomeLabel(
      t,
      action.state,
      hasProfile: profile != null,
    );

    Widget statusSummary() => Row(
          children: [
            Icon(
              action.isRunning
                  ? Icons.shield
                  : action.isError
                      ? Icons.error_outline
                      : Icons.shield_outlined,
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    stateLabel,
                    style: Theme.of(context).textTheme.titleSmall,
                  ),
                ],
              ),
            ),
          ],
        );

    Widget tunnelAction({required bool stacked}) {
      if (useSecondary) {
        final label = secondaryTunnelLabel(t, action);
        return Semantics(
          identifier: tunnelStopSemanticsIdentifier,
          button: true,
          child: stacked
              ? OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    minimumSize:
                        const Size(64, NetPilotLayout.minimumTouchTarget),
                  ),
                  onPressed: action.canRunSecondaryAction
                      ? onRunSecondaryTunnelAction
                      : null,
                  child: Text(label, textAlign: TextAlign.center),
                )
              : OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    minimumSize:
                        const Size(64, NetPilotLayout.minimumTouchTarget),
                  ),
                  onPressed: action.canRunSecondaryAction
                      ? onRunSecondaryTunnelAction
                      : null,
                  icon: Icon(secondaryTunnelIcon(action)),
                  label: Text(label),
                ),
        );
      }
      final label = startTunnelLabel(t, action);
      return Semantics(
        identifier: tunnelStartSemanticsIdentifier,
        button: true,
        child: stacked
            ? FilledButton(
                style: FilledButton.styleFrom(
                  minimumSize:
                      const Size(64, NetPilotLayout.minimumTouchTarget),
                ),
                onPressed: action.canStart ? onStartTunnel : null,
                child: Text(label, textAlign: TextAlign.center),
              )
            : FilledButton.icon(
                style: FilledButton.styleFrom(
                  minimumSize:
                      const Size(64, NetPilotLayout.minimumTouchTarget),
                ),
                onPressed: action.canStart ? onStartTunnel : null,
                icon: Icon(startTunnelIcon(action)),
                label: Text(label),
              ),
      );
    }

    return Semantics(
      identifier: advancedConnectionBarSemanticsIdentifier,
      container: true,
      explicitChildNodes: true,
      child: Card(
        margin: EdgeInsets.zero,
        child: LayoutBuilder(
          builder: (context, constraints) {
            final textScale = MediaQuery.textScalerOf(context).scale(1);
            final stacked = constraints.maxWidth < 280 || textScale > 1.3;
            return Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: NetPilotSpacing.md,
                vertical: NetPilotSpacing.xs,
              ),
              child: stacked
                  ? Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        statusSummary(),
                        const SizedBox(height: 8),
                        tunnelAction(stacked: true),
                      ],
                    )
                  : Row(
                      children: [
                        Expanded(child: statusSummary()),
                        const SizedBox(width: 8),
                        tunnelAction(stacked: false),
                      ],
                    ),
            );
          },
        ),
      ),
    );
  }
}
