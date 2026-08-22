import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_operation_state.dart';
import '../app_route.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/tunnel_status_refresh_coordinator.dart';
import '../help/netpilot_help_center.dart';
import '../widgets/presentation.dart';
import 'app_settings_sheet.dart';

const homePrimaryHomeSemanticsIdentifier = 'netpilot.nav.home';
const homePrimaryAdvancedSemanticsIdentifier = 'netpilot.nav.advanced';
const homeOperationErrorSemanticsIdentifier = 'netpilot.operation_error';
const homeSettingsSemanticsIdentifier = 'netpilot.settings.open';
const homeHelpSemanticsIdentifier = 'netpilot.help.open';
const homePreviewBadgeSemanticsIdentifier = 'netpilot.release_stage.preview';

class HomeShell extends StatelessWidget {
  const HomeShell({
    super.key,
    required this.route,
    required this.page,
    required this.operation,
    this.tunnelAuthorityState = TunnelAuthoritySyncState.ready,
    this.onRetryTunnelAuthority,
    required this.onPrimaryDestinationSelected,
    required this.onPointerDown,
    required this.onPointerUp,
    required this.onPointerCancel,
    this.appDiagnostics,
  });

  final HomeRoute route;
  final Widget page;
  final UiOperationState operation;
  final TunnelAuthoritySyncState tunnelAuthorityState;
  final VoidCallback? onRetryTunnelAuthority;
  final ValueChanged<int> onPrimaryDestinationSelected;
  final VoidCallback onPointerDown;
  final VoidCallback onPointerUp;
  final VoidCallback onPointerCancel;
  final HostApplicationDiagnosticsView? appDiagnostics;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final compactReleaseBadge = MediaQuery.textScalerOf(context).scale(1) > 1.3;
    return Listener(
      behavior: HitTestBehavior.translucent,
      onPointerDown: (_) => onPointerDown(),
      onPointerUp: (_) => onPointerUp(),
      onPointerCancel: (_) => onPointerCancel(),
      child: Scaffold(
        appBar: AppBar(
          title: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Text('NetPilot'),
              const SizedBox(width: 8),
              Semantics(
                identifier: homePreviewBadgeSemanticsIdentifier,
                label: t.previewStageNotice,
                child: Tooltip(
                  message: t.previewStageNotice,
                  child: Container(
                    padding: EdgeInsets.symmetric(
                      horizontal: compactReleaseBadge ? 5 : 8,
                      vertical: 3,
                    ),
                    decoration: BoxDecoration(
                      color: Theme.of(context).colorScheme.primaryContainer,
                      borderRadius: BorderRadius.circular(NetPilotRadii.pill),
                    ),
                    child: compactReleaseBadge
                        ? Icon(
                            Icons.science_outlined,
                            size: 18,
                            color: Theme.of(context)
                                .colorScheme
                                .onPrimaryContainer,
                          )
                        : Text(
                            t.previewLabel,
                            style: Theme.of(context)
                                .textTheme
                                .labelSmall
                                ?.copyWith(
                                  color: Theme.of(context)
                                      .colorScheme
                                      .onPrimaryContainer,
                                  fontWeight: FontWeight.w700,
                                ),
                          ),
                  ),
                ),
              ),
            ],
          ),
          actions: [
            Semantics(
              identifier: homeHelpSemanticsIdentifier,
              button: true,
              child: IconButton(
                tooltip: t.helpCenter,
                onPressed: () => showNetPilotHelpCenter(context),
                icon: const Icon(Icons.help_outline),
              ),
            ),
            Semantics(
              identifier: homeSettingsSemanticsIdentifier,
              button: true,
              child: IconButton(
                tooltip: t.settings,
                onPressed: () => showNetPilotSettingsSheet(
                  context,
                  appDiagnostics: appDiagnostics,
                ),
                icon: const Icon(Icons.settings_outlined),
              ),
            ),
          ],
        ),
        body: SafeArea(
          child: Column(
            children: [
              if (tunnelAuthorityState != TunnelAuthoritySyncState.ready)
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      StatusBanner(
                        message: tunnelAuthorityState ==
                                TunnelAuthoritySyncState.failed
                            ? t.tunnelAuthorityUnavailable
                            : t.tunnelAuthoritySyncing,
                        isError: tunnelAuthorityState ==
                            TunnelAuthoritySyncState.failed,
                      ),
                      if (tunnelAuthorityState ==
                              TunnelAuthoritySyncState.failed &&
                          onRetryTunnelAuthority != null)
                        Align(
                          alignment: Alignment.centerRight,
                          child: TextButton.icon(
                            onPressed: onRetryTunnelAuthority,
                            icon: const Icon(Icons.refresh),
                            label: Text(t.retry),
                          ),
                        ),
                    ],
                  ),
                ),
              if (operation.error != null)
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                  child: Semantics(
                    identifier: homeOperationErrorSemanticsIdentifier,
                    container: true,
                    child: StatusBanner(
                      message: operation.error!.text(t),
                      isError: true,
                    ),
                  ),
                ),
              if (operation.notice != null)
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                  child: StatusBanner(message: operation.notice!.text(t)),
                ),
              if (operation.busy) const LinearProgressIndicator(minHeight: 2),
              Expanded(child: page),
            ],
          ),
        ),
        bottomNavigationBar: DecoratedBox(
          decoration: BoxDecoration(
            border: Border(
              top: BorderSide(
                color: Theme.of(context).colorScheme.outlineVariant,
              ),
            ),
          ),
          child: NavigationBar(
            selectedIndex: route.isAdvanced ? 1 : 0,
            onDestinationSelected: onPrimaryDestinationSelected,
            destinations: [
              Semantics(
                identifier: homePrimaryHomeSemanticsIdentifier,
                child: NavigationDestination(
                  icon: const Icon(Icons.home_outlined),
                  selectedIcon: const Icon(Icons.home),
                  label: t.home,
                ),
              ),
              Semantics(
                identifier: homePrimaryAdvancedSemanticsIdentifier,
                child: NavigationDestination(
                  icon: const Icon(Icons.tune_outlined),
                  selectedIcon: const Icon(Icons.tune),
                  label: t.advanced,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
