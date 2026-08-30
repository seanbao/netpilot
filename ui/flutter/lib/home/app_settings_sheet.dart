import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/connection_controls.dart';

const appSettingsSemanticsIdentifier = 'netpilot.settings';
const appSettingsCloseSemanticsIdentifier = 'netpilot.settings.close';
const appSettingsQuickSettingsSemanticsIdentifier =
    'netpilot.settings.quick_settings';
const appSettingsPrivacySemanticsIdentifier = 'netpilot.settings.privacy';
const appSettingsOpenDiagnosticsSemanticsIdentifier =
    'netpilot.settings.diagnostics.open';
const appSettingsVersionSemanticsIdentifier = 'netpilot.settings.version';
const appSettingsLicensesSemanticsIdentifier = 'netpilot.settings.licenses';

enum _SettingsSheetAction { acknowledgeQuickSettings, openDiagnostics }

Future<void> showNetPilotSettingsSheet(
  BuildContext context, {
  HostApplicationDiagnosticsView? appDiagnostics,
  bool openQuickSettingsGuide = false,
  Future<void> Function()? onQuickSettingsAcknowledged,
  VoidCallback? onOpenDiagnostics,
}) async {
  final controls = ConnectionControlsScope.maybeOf(context);
  final action = await showModalBottomSheet<_SettingsSheetAction>(
    context: context,
    barrierLabel: context.t.closeSettings,
    isScrollControlled: true,
    showDragHandle: false,
    builder: (sheetContext) => connectionAwareBottomSheet(
      sheetContext,
      controlsBuilder: controls,
      child: AppSettingsSheet(
        appDiagnostics: appDiagnostics,
        openQuickSettingsGuide: openQuickSettingsGuide,
        onOpenDiagnostics: onOpenDiagnostics == null
            ? null
            : () => Navigator.of(sheetContext)
                .pop(_SettingsSheetAction.openDiagnostics),
      ),
    ),
  );
  if (!context.mounted) return;
  switch (action) {
    case _SettingsSheetAction.acknowledgeQuickSettings:
      await onQuickSettingsAcknowledged?.call();
    case _SettingsSheetAction.openDiagnostics:
      onOpenDiagnostics?.call();
    case null:
      break;
  }
}

class AppSettingsSheet extends StatelessWidget {
  const AppSettingsSheet({
    super.key,
    this.appDiagnostics,
    this.openQuickSettingsGuide = false,
    this.onOpenDiagnostics,
  });

  final HostApplicationDiagnosticsView? appDiagnostics;
  final bool openQuickSettingsGuide;
  final VoidCallback? onOpenDiagnostics;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Semantics(
      identifier: appSettingsSemanticsIdentifier,
      container: true,
      child: SafeArea(
        top: false,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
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
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          t.settings,
                          style: Theme.of(context).textTheme.headlineSmall,
                        ),
                      ),
                      Semantics(
                        identifier: appSettingsCloseSemanticsIdentifier,
                        button: true,
                        child: IconButton(
                          tooltip: t.closeSettings,
                          onPressed: () => Navigator.of(context).pop(),
                          icon: const Icon(Icons.close),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Flexible(
                    child: SingleChildScrollView(
                      child: Card(
                        child: Column(
                          children: [
                            const _LanguageSettingsTile(),
                            const Divider(height: 1),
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
                                        onPressed: () => Navigator.of(context)
                                            .pop(_SettingsSheetAction
                                                .acknowledgeQuickSettings),
                                        child: Text(t.quickSettingsAcknowledge),
                                      )
                                    : null,
                              ),
                            ),
                            const Divider(height: 1),
                            Semantics(
                              identifier: appSettingsPrivacySemanticsIdentifier,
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
                            const Divider(height: 1),
                            if (onOpenDiagnostics != null)
                              Semantics(
                                identifier:
                                    appSettingsOpenDiagnosticsSemanticsIdentifier,
                                child: ListTile(
                                  dense: true,
                                  minTileHeight: 48,
                                  leading:
                                      const Icon(Icons.fact_check_outlined),
                                  title: Text(
                                      t.isZh ? '系统诊断' : 'System diagnostics'),
                                  subtitle: Text(t.diagnosticsDataSummary),
                                  trailing: const Icon(Icons.chevron_right),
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
                            const Divider(height: 1),
                            Semantics(
                              identifier:
                                  appSettingsLicensesSemanticsIdentifier,
                              button: true,
                              child: ListTile(
                                dense: true,
                                minTileHeight: 48,
                                leading: const Icon(Icons.gavel_outlined),
                                title: Text(t.openSourceLicenses),
                                subtitle: Text(t.openSourceLicensesBody),
                                trailing: const Icon(Icons.chevron_right),
                                onTap: () => _showLicenses(context),
                              ),
                            ),
                            const Divider(height: 1),
                            Semantics(
                              identifier: appSettingsVersionSemanticsIdentifier,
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
                          ],
                        ),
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
      leading: Icon(icon),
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
    void selectLanguage(Set<AppLanguage> selection) {
      final next = selection.first;
      if (next != current) context.setAppLanguage(next);
    }

    final selector = SegmentedButton<AppLanguage>(
      showSelectedIcon: false,
      style: const ButtonStyle(
        minimumSize: WidgetStatePropertyAll(Size(48, 48)),
        padding: WidgetStatePropertyAll(
          EdgeInsets.symmetric(horizontal: 12, vertical: 10),
        ),
      ),
      segments: const [
        ButtonSegment(value: AppLanguage.zh, label: Text('中文')),
        ButtonSegment(value: AppLanguage.en, label: Text('English')),
      ],
      selected: {current},
      onSelectionChanged: selectLanguage,
    );

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 6, 16, 6),
      child: SizedBox(
        width: double.infinity,
        child: Wrap(
          alignment: WrapAlignment.spaceBetween,
          crossAxisAlignment: WrapCrossAlignment.center,
          spacing: 16,
          runSpacing: 8,
          children: [
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.language,
                    color: Theme.of(context).colorScheme.onSurfaceVariant),
                const SizedBox(width: 16),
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
