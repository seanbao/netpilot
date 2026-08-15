import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models.dart';

const appSettingsSemanticsIdentifier = 'netpilot.settings';
const appSettingsCloseSemanticsIdentifier = 'netpilot.settings.close';
const appSettingsQuickSettingsSemanticsIdentifier =
    'netpilot.settings.quick_settings';
const appSettingsPrivacySemanticsIdentifier = 'netpilot.settings.privacy';
const appSettingsVersionSemanticsIdentifier = 'netpilot.settings.version';
const appSettingsLicensesSemanticsIdentifier = 'netpilot.settings.licenses';

Future<void> showNetPilotSettingsSheet(
  BuildContext context, {
  HostApplicationDiagnosticsView? appDiagnostics,
}) {
  return showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    showDragHandle: true,
    builder: (sheetContext) => AppSettingsSheet(
      appDiagnostics: appDiagnostics,
    ),
  );
}

class AppSettingsSheet extends StatelessWidget {
  const AppSettingsSheet({
    super.key,
    this.appDiagnostics,
  });

  final HostApplicationDiagnosticsView? appDiagnostics;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Semantics(
      identifier: appSettingsSemanticsIdentifier,
      container: true,
      child: SafeArea(
        top: false,
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
          child: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 640),
              child: Column(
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
                  Card(
                    margin: EdgeInsets.zero,
                    child: ListTile(
                      leading: const Icon(Icons.language),
                      title: Text(t.languageName),
                      trailing: TextButton(
                        onPressed: () {
                          final next = context.appLanguage == AppLanguage.zh
                              ? AppLanguage.en
                              : AppLanguage.zh;
                          context.setAppLanguage(next);
                        },
                        child: Text(t.switchLanguage),
                      ),
                    ),
                  ),
                  const SizedBox(height: 12),
                  Semantics(
                    identifier: appSettingsQuickSettingsSemanticsIdentifier,
                    container: true,
                    child: _SettingsSection(
                      icon: Icons.dashboard_customize_outlined,
                      title: t.quickSettings,
                      paragraphs: [
                        t.quickSettingsSettingsBenefit,
                        t.quickSettingsSettingsSteps,
                        t.quickSettingsSettingsBoundary,
                      ],
                    ),
                  ),
                  const SizedBox(height: 12),
                  Semantics(
                    identifier: appSettingsPrivacySemanticsIdentifier,
                    container: true,
                    child: _SettingsSection(
                      icon: Icons.privacy_tip_outlined,
                      title: t.privacyAndData,
                      paragraphs: [
                        t.privacyLocalStorage,
                        t.privacyRemoteFlows,
                        t.privacyRedactionBoundary,
                      ],
                    ),
                  ),
                  const SizedBox(height: 12),
                  _SettingsSection(
                    icon: Icons.fact_check_outlined,
                    title: t.diagnosticsData,
                    paragraphs: [t.diagnosticsDataSettingsBody],
                  ),
                  const SizedBox(height: 12),
                  Semantics(
                    identifier: appSettingsLicensesSemanticsIdentifier,
                    button: true,
                    child: Card(
                      margin: EdgeInsets.zero,
                      child: ListTile(
                        leading: const Icon(Icons.gavel_outlined),
                        title: Text(t.openSourceLicenses),
                        subtitle: Text(t.openSourceLicensesBody),
                        trailing: const Icon(Icons.chevron_right),
                        onTap: () => showLicensePage(
                          context: context,
                          applicationName: 'NetPilot Preview',
                          applicationVersion: _versionValue(t),
                          applicationLegalese: t.licenseNoWarranty,
                        ),
                      ),
                    ),
                  ),
                  const SizedBox(height: 12),
                  Semantics(
                    identifier: appSettingsVersionSemanticsIdentifier,
                    container: true,
                    child: _SettingsSection(
                      icon: Icons.info_outline,
                      title: t.aboutNetPilot,
                      paragraphs: [
                        t.previewStageNotice,
                        t.productAdvantage,
                        t.productBoundary,
                        _versionLabel(t),
                      ],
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

class _SettingsSection extends StatelessWidget {
  const _SettingsSection({
    required this.icon,
    required this.title,
    required this.paragraphs,
  });

  final IconData icon;
  final String title;
  final List<String> paragraphs;

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(icon, size: 22),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    title,
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
              ],
            ),
            for (final paragraph in paragraphs) ...[
              const SizedBox(height: 10),
              Text(paragraph),
            ],
          ],
        ),
      ),
    );
  }
}
