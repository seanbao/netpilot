import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../platform/desktop/desktop_proxy_tile.dart';
import '../bridge/models.dart';
import '../design/connection_controls.dart';
import 'home_controller.dart';
import 'home_network_inspector.dart';
import '../design/experience_components.dart';

const appSettingsSemanticsIdentifier = 'netpilot.settings';
const appSettingsCloseSemanticsIdentifier = 'netpilot.settings.close';
const appSettingsQuickSettingsSemanticsIdentifier =
    'netpilot.settings.quick_settings';
const appSettingsPrivacySemanticsIdentifier = 'netpilot.settings.privacy';
const appSettingsOpenDiagnosticsSemanticsIdentifier =
    'netpilot.settings.diagnostics.open';
const appSettingsVersionSemanticsIdentifier = 'netpilot.settings.version';
const appSettingsLicensesSemanticsIdentifier = 'netpilot.settings.licenses';

enum _SettingsSheetAction { acknowledgeQuickSettings }

Future<void> showNetPilotSettingsSheet(
  BuildContext context, {
  HostApplicationDiagnosticsView? appDiagnostics,
  HomeController? controller,
  bool openQuickSettingsGuide = false,
  Future<void> Function()? onQuickSettingsAcknowledged,
  VoidCallback? onOpenDiagnostics,
}) async {
  final action = await showHomeNetworkInspectionSheet<_SettingsSheetAction>(
    context,
    barrierLabel: context.t.closeSettings,
    backgroundColor: NetPilotTheme.canvas,
    constraints: const BoxConstraints(maxWidth: 640),
    builder: (_) {
      AppSettingsSheet sheet(HostDiagnosticsView? diagnostics) =>
          AppSettingsSheet(
            appDiagnostics: diagnostics?.app ?? appDiagnostics,
            batteryOptimization: diagnostics?.android?.batteryOptimization,
            onOpenBatterySettings: controller?.openBatteryOptimizationSettings,
            openQuickSettingsGuide: openQuickSettingsGuide,
            onOpenDiagnostics: onOpenDiagnostics,
          );

      return controller == null
          ? sheet(null)
          : ListenableBuilder(
              listenable: controller.presentationChanges,
              builder: (context, _) => sheet(controller.state.hostDiagnostics),
            );
    },
  );
  if (!context.mounted) return;
  switch (action) {
    case _SettingsSheetAction.acknowledgeQuickSettings:
      await onQuickSettingsAcknowledged?.call();
    case null:
      break;
  }
}

class AppSettingsSheet extends StatelessWidget {
  const AppSettingsSheet({
    super.key,
    this.appDiagnostics,
    this.batteryOptimization,
    this.onOpenBatterySettings,
    this.openQuickSettingsGuide = false,
    this.onOpenDiagnostics,
  });

  final HostApplicationDiagnosticsView? appDiagnostics;
  final AndroidBatteryOptimizationStateView? batteryOptimization;
  final VoidCallback? onOpenBatterySettings;
  final bool openQuickSettingsGuide;
  final VoidCallback? onOpenDiagnostics;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final openBatterySettings = onOpenBatterySettings;
    return Semantics(
      identifier: appSettingsSemanticsIdentifier,
      container: true,
      child: SafeArea(
        top: false,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          child: Align(
            alignment: Alignment.topCenter,
            heightFactor: 1,
            child: ConstrainedBox(
              constraints: BoxConstraints(
                maxWidth: 640,
                maxHeight: MediaQuery.sizeOf(context).height * .82,
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Padding(
                    padding: const EdgeInsets.fromLTRB(4, 4, 4, 8),
                    child: HomeNetworkInspectionHeader(
                      icon: Icons.settings_outlined,
                      title: t.settings,
                      closeLabel: t.closeSettings,
                      closeIdentifier: appSettingsCloseSemanticsIdentifier,
                    ),
                  ),
                  Flexible(
                    child: SingleChildScrollView(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        spacing: 8,
                        children: [
                          const ExperienceSection(
                              child: _LanguageSettingsTile()),
                          ExperienceSection(
                            child: Column(children: [
                              if (t.desktopPlatform == TargetPlatform.linux ||
                                  t.desktopPlatform ==
                                      TargetPlatform.windows) ...[
                                const DesktopProxyTile(),
                                const Divider(
                                    height: 1, indent: 16, endIndent: 16),
                                const DesktopLaunchAtLoginTile(),
                              ] else
                                Semantics(
                                  identifier:
                                      appSettingsQuickSettingsSemanticsIdentifier,
                                  container: true,
                                  child: _SettingsDisclosureTile(
                                    icon: Icons.dashboard_customize_outlined,
                                    title: t.quickSettings,
                                    summary: t.quickSettingsSummary,
                                    initiallyExpanded: openQuickSettingsGuide,
                                    paragraphs: [
                                      t.quickSettingsSettingsBenefit,
                                      t.quickSettingsSettingsSteps,
                                      t.quickSettingsSettingsBoundary,
                                    ],
                                    action: openQuickSettingsGuide
                                        ? FilledButton(
                                            key: const Key(
                                                'quick-settings-guide-acknowledge'),
                                            onPressed: () => Navigator.of(
                                                    context)
                                                .pop(_SettingsSheetAction
                                                    .acknowledgeQuickSettings),
                                            child: Text(
                                                t.quickSettingsAcknowledge),
                                          )
                                        : null,
                                  ),
                                ),
                              if (!kIsWeb &&
                                  !t.isDesktop &&
                                  Theme.of(context).platform ==
                                      TargetPlatform.android &&
                                  openBatterySettings != null) ...[
                                const Divider(
                                    height: 1, indent: 16, endIndent: 16),
                                _BatterySettingsTile(
                                  state: batteryOptimization,
                                  onOpen: openBatterySettings,
                                ),
                              ],
                              const Divider(
                                  height: 1, indent: 16, endIndent: 16),
                              Semantics(
                                identifier:
                                    appSettingsPrivacySemanticsIdentifier,
                                container: true,
                                child: _SettingsDisclosureTile(
                                  icon: Icons.privacy_tip_outlined,
                                  title: t.privacyAndData,
                                  summary: t.privacySummary,
                                  paragraphs: [
                                    t.privacyLocalStorage,
                                    t.privacyRemoteFlows,
                                    t.privacyRedactionBoundary,
                                  ],
                                ),
                              ),
                              const Divider(
                                  height: 1, indent: 16, endIndent: 16),
                              if (onOpenDiagnostics != null)
                                Semantics(
                                  identifier:
                                      appSettingsOpenDiagnosticsSemanticsIdentifier,
                                  child: ListTile(
                                    dense: true,
                                    minTileHeight: 48,
                                    leading: const ExperienceIconTile(
                                      Icons.fact_check_outlined,
                                      tone: ExperienceTone.action,
                                      size: 32,
                                    ),
                                    title: Text(
                                        t.isZh ? '系统诊断' : 'System diagnostics'),
                                    subtitle: Text(t.diagnosticsDataSummary),
                                    trailing:
                                        const Icon(Icons.chevron_right_rounded),
                                    onTap: onOpenDiagnostics,
                                  ),
                                )
                              else
                                _SettingsDisclosureTile(
                                  icon: Icons.fact_check_outlined,
                                  title: t.diagnosticsData,
                                  summary: t.diagnosticsDataSummary,
                                  paragraphs: [t.diagnosticsDataSettingsBody],
                                ),
                            ]),
                          ),
                          ExperienceSection(
                            child: Column(children: [
                              Semantics(
                                identifier:
                                    appSettingsLicensesSemanticsIdentifier,
                                button: true,
                                child: ListTile(
                                  dense: true,
                                  minTileHeight: 48,
                                  leading: const ExperienceIconTile(
                                    Icons.gavel_outlined,
                                    size: 32,
                                  ),
                                  title: Text(t.openSourceLicenses),
                                  subtitle: Text(t.openSourceLicensesBody),
                                  trailing:
                                      const Icon(Icons.chevron_right_rounded),
                                  onTap: () => _showLicenses(context),
                                ),
                              ),
                              const Divider(
                                  height: 1, indent: 16, endIndent: 16),
                              Semantics(
                                identifier:
                                    appSettingsVersionSemanticsIdentifier,
                                container: true,
                                child: _SettingsDisclosureTile(
                                  icon: Icons.info_outline,
                                  title: t.aboutNetPilot,
                                  summary: _versionLabel(t),
                                  paragraphs: [
                                    t.previewStageNotice,
                                    t.productAdvantage,
                                    t.productBoundary,
                                  ],
                                ),
                              ),
                            ]),
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  void _showLicenses(BuildContext context) {
    final t = context.t;
    final controls = ConnectionControlsScope.maybeOf(context);
    final licenses = LicensePage(
      applicationName: 'NetPilot ${t.previewLabel}',
      applicationVersion: _versionValue(t),
      applicationLegalese: t.licenseNoWarranty,
    );
    Navigator.of(context).push<void>(MaterialPageRoute(
      builder: (context) => controls == null
          ? licenses
          : Scaffold(
              body: SafeArea(
                child: ConnectionPageBody(
                  controlsBuilder: controls,
                  localOperationInProgress: true,
                  // LicensePage uses BlockSemantics in its nested navigator.
                  // Keep that local to its content so the sibling session
                  // control remains exposed to assistive technology.
                  child: Semantics(
                    container: true,
                    explicitChildNodes: true,
                    child: licenses,
                  ),
                ),
              ),
            ),
    ));
  }

  String _versionLabel(AppStrings t) {
    final value = _versionValue(t);
    if (value == null) return t.versionInformationUnavailable;
    return '${t.versionInformation}：$value';
  }

  String? _versionValue(AppStrings t) {
    final name = appDiagnostics?.versionName?.trim() ?? '';
    final code = appDiagnostics?.versionCode;
    if (name.isEmpty) return null;
    return t.versionInformationValue(name, code);
  }
}

class _BatterySettingsTile extends StatelessWidget {
  const _BatterySettingsTile({required this.state, required this.onOpen});

  final AndroidBatteryOptimizationStateView? state;
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final status = switch (state) {
      AndroidBatteryOptimizationStateView.exempt =>
        t.backgroundBatteryUnrestricted,
      AndroidBatteryOptimizationStateView.notExempt =>
        t.backgroundBatteryOptimized,
      AndroidBatteryOptimizationStateView.notApplicable =>
        t.backgroundBatteryNotApplicable,
      null => t.backgroundBatteryUnavailable,
    };
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ListTile(
          minTileHeight: 48,
          leading: const ExperienceIconTile(
            Icons.battery_saver_outlined,
            tone: ExperienceTone.action,
            size: 32,
          ),
          title: Text(t.backgroundReliability),
          subtitle: Text(status),
        ),
        Padding(
          padding: const EdgeInsetsDirectional.only(end: 12, bottom: 4),
          child: Align(
            alignment: AlignmentDirectional.centerEnd,
            child: TextButton(
              onPressed: onOpen,
              style: TextButton.styleFrom(
                minimumSize: const Size.square(48),
                visualDensity: VisualDensity.standard,
              ),
              child: Text(t.openBackgroundBatterySettings),
            ),
          ),
        ),
      ],
    );
  }
}

class _SettingsDisclosureTile extends StatelessWidget {
  const _SettingsDisclosureTile({
    required this.icon,
    required this.title,
    required this.summary,
    required this.paragraphs,
    this.initiallyExpanded = false,
    this.action,
  });

  final IconData icon;
  final String title;
  final String summary;
  final List<String> paragraphs;
  final bool initiallyExpanded;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    return ExpansionTile(
      dense: true,
      minTileHeight: 48,
      initiallyExpanded: initiallyExpanded,
      leading: ExperienceIconTile(
        icon,
        tone:
            initiallyExpanded ? ExperienceTone.action : ExperienceTone.neutral,
        size: 32,
      ),
      title: Text(title),
      subtitle: Text(summary),
      shape: const Border(),
      collapsedShape: const Border(),
      childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
      expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (var index = 0; index < paragraphs.length; index += 1) ...[
          Text(paragraphs[index],
              style: Theme.of(context).textTheme.bodyMedium),
          if (index + 1 < paragraphs.length) const SizedBox(height: 8),
        ],
        if (action != null) ...[
          const SizedBox(height: 12),
          Align(alignment: AlignmentDirectional.centerEnd, child: action),
        ],
      ],
    );
  }
}

class _LanguageSettingsTile extends StatelessWidget {
  const _LanguageSettingsTile();

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final current = context.appLanguage;
    final selector = ExperienceSegmentedControl<AppLanguage>(
      segments: const [
        ButtonSegment(value: AppLanguage.zh, label: Text('中文')),
        ButtonSegment(value: AppLanguage.en, label: Text('English')),
      ],
      selected: current,
      onChanged: context.setAppLanguage,
    );

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
      child: SizedBox(
        width: double.infinity,
        child: Wrap(
          alignment: WrapAlignment.spaceBetween,
          crossAxisAlignment: WrapCrossAlignment.center,
          spacing: 12,
          runSpacing: 8,
          children: [
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                const ExperienceIconTile(
                  Icons.language_rounded,
                  tone: ExperienceTone.action,
                  size: 32,
                ),
                const SizedBox(width: 12),
                Flexible(
                  child: Text(
                    t.languageSetting,
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
              ],
            ),
            selector,
          ],
        ),
      ),
    );
  }
}
