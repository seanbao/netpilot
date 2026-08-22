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
    barrierLabel: context.t.closeSettings,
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
                    child: Column(
                      children: [
                        const _LanguageSettingsTile(),
                        const Divider(),
                        Semantics(
                          identifier:
                              appSettingsQuickSettingsSemanticsIdentifier,
                          container: true,
                          child: _SettingsDisclosureTile(
                            icon: Icons.dashboard_customize_outlined,
                            title: t.quickSettings,
                            summary: t.quickSettingsSummary,
                            paragraphs: [
                              t.quickSettingsSettingsBenefit,
                              t.quickSettingsSettingsSteps,
                              t.quickSettingsSettingsBoundary,
                            ],
                          ),
                        ),
                        const Divider(),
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
                        const Divider(),
                        _SettingsDisclosureTile(
                          icon: Icons.fact_check_outlined,
                          title: t.diagnosticsData,
                          summary: t.diagnosticsDataSummary,
                          paragraphs: [t.diagnosticsDataSettingsBody],
                        ),
                        const Divider(),
                        Semantics(
                          identifier: appSettingsLicensesSemanticsIdentifier,
                          button: true,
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
                        const Divider(),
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

class _SettingsDisclosureTile extends StatelessWidget {
  const _SettingsDisclosureTile({
    required this.icon,
    required this.title,
    required this.summary,
    required this.paragraphs,
  });

  final IconData icon;
  final String title;
  final String summary;
  final List<String> paragraphs;

  @override
  Widget build(BuildContext context) {
    return ExpansionTile(
      leading: Icon(icon),
      title: Text(title),
      subtitle: Text(summary),
      shape: const Border(),
      collapsedShape: const Border(),
      childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
      expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (var index = 0; index < paragraphs.length; index += 1) ...[
          Text(paragraphs[index]),
          if (index + 1 < paragraphs.length) const SizedBox(height: 10),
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
      segments: const [
        ButtonSegment(value: AppLanguage.zh, label: Text('中文')),
        ButtonSegment(value: AppLanguage.en, label: Text('English')),
      ],
      selected: {current},
      onSelectionChanged: selectLanguage,
    );

    return LayoutBuilder(
      builder: (context, constraints) {
        final textScale = MediaQuery.textScalerOf(context).scale(1);
        final stacked = constraints.maxWidth < 340 || textScale > 1.3;
        if (!stacked) {
          return ListTile(
            leading: const Icon(Icons.language),
            title: Text(t.languageSetting),
            trailing: selector,
          );
        }
        return Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  const Icon(Icons.language),
                  const SizedBox(width: 16),
                  Expanded(
                    child: Text(
                      t.languageSetting,
                      style: Theme.of(context).textTheme.titleMedium,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 4),
              Align(
                alignment: AlignmentDirectional.centerEnd,
                child: selector,
              ),
            ],
          ),
        );
      },
    );
  }
}
