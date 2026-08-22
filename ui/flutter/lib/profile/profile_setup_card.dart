import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/experience_components.dart';

/// Introduces the next available profile action in the current workspace.
class ProfileSetupCard extends StatelessWidget {
  const ProfileSetupCard({
    super.key,
    required this.title,
    required this.body,
    required this.action,
    this.embedded = false,
  });

  final String title;
  final String body;
  final Widget action;
  final bool embedded;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: embedded
          ? const EdgeInsets.all(NetPilotSpacing.md)
          : const EdgeInsets.symmetric(vertical: NetPilotSpacing.lg),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          Semantics(
            header: true,
            child: Text(title,
                style: theme.textTheme.headlineSmall?.copyWith(
                    fontSize: 29, fontWeight: FontWeight.w700, height: 1.2)),
          ),
          const SizedBox(height: NetPilotSpacing.xs),
          Text(body,
              style: theme.textTheme.bodyMedium
                  ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
          const SizedBox(height: NetPilotSpacing.lg),
          action,
        ],
      ),
    );
  }
}

/// Entry points for creating the first profile, using the normal import flows.
class FirstProfileSources extends StatelessWidget {
  const FirstProfileSources({
    super.key,
    required this.fileIdentifier,
    required this.onPickFile,
    required this.enabled,
    this.onImportSubscription,
    this.onRestoreBackup,
  });

  final String fileIdentifier;
  final VoidCallback onPickFile;
  final bool enabled;
  final VoidCallback? onImportSubscription;
  final VoidCallback? onRestoreBackup;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    Widget source({
      required IconData icon,
      required String title,
      required String caption,
      required VoidCallback onTap,
    }) =>
        ListTile(
          enabled: enabled,
          onTap: enabled ? onTap : null,
          leading:
              ExperienceIconTile(icon, tone: ExperienceTone.action, size: 42),
          title: Text(title, style: theme.textTheme.titleMedium),
          subtitle: Text(caption),
          trailing: const Icon(Icons.chevron_right_rounded, size: 20),
          contentPadding:
              const EdgeInsets.symmetric(horizontal: 16, vertical: 11),
        );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        ExperienceSection(
          child: Column(
            children: [
              Semantics(
                identifier: fileIdentifier,
                child: source(
                  icon: Icons.file_open_outlined,
                  title: t.isZh ? 'YAML 文件' : 'YAML file',
                  caption: t.isZh ? '从设备选择' : 'Choose from your device',
                  onTap: onPickFile,
                ),
              ),
              if (onImportSubscription case final import?) ...[
                const Divider(indent: 72, endIndent: 16),
                Semantics(
                  identifier: 'netpilot.home.profile.import_subscription',
                  child: source(
                    icon: Icons.link_rounded,
                    title: t.isZh ? 'HTTPS 订阅' : 'HTTPS subscription',
                    caption: t.isZh ? '粘贴订阅链接' : 'Paste a subscription link',
                    onTap: import,
                  ),
                ),
              ],
            ],
          ),
        ),
        if (onRestoreBackup != null) ...[
          const SizedBox(height: NetPilotSpacing.sm),
          Semantics(
            identifier: 'netpilot.home.profile.restore_backup',
            child: TextButton.icon(
              onPressed: enabled ? onRestoreBackup : null,
              icon: const Icon(Icons.restore_rounded, size: 19),
              label: Text(t.isZh ? '从备份添加' : 'Add from backup'),
            ),
          ),
        ],
      ],
    );
  }
}
