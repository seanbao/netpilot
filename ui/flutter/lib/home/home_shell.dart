import 'package:flutter/material.dart';

import '../app_operation_state.dart';
import '../app_route.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/tunnel_status_refresh_coordinator.dart';
import '../widgets/presentation.dart';
import 'app_settings_sheet.dart';

const homePrimaryHomeSemanticsIdentifier = 'netpilot.nav.home';
const homePrimaryAdvancedSemanticsIdentifier = 'netpilot.nav.advanced';
const homeOperationErrorSemanticsIdentifier = 'netpilot.operation_error';
const homeSettingsSemanticsIdentifier = 'netpilot.settings.open';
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
                child: Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                  decoration: BoxDecoration(
                    color: Theme.of(context).colorScheme.tertiaryContainer,
                    borderRadius: BorderRadius.circular(999),
                  ),
                  child: Text(
                    t.previewLabel,
                    style: Theme.of(context).textTheme.labelSmall?.copyWith(
                          color:
                              Theme.of(context).colorScheme.onTertiaryContainer,
                          fontWeight: FontWeight.w700,
                        ),
                  ),
                ),
              ),
            ],
          ),
          actions: [
            TextButton.icon(
              onPressed: () {
                final next = context.appLanguage == AppLanguage.zh
                    ? AppLanguage.en
                    : AppLanguage.zh;
                context.setAppLanguage(next);
              },
              icon: const Icon(Icons.language),
              label: Text(context.appLanguage == AppLanguage.zh ? 'EN' : '中文'),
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
        bottomNavigationBar: NavigationBar(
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
    );
  }
}
