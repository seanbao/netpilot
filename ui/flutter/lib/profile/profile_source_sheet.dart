import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';

/// Both first use and profile management share the same explicit source choice.
/// Opening or dismissing the sheet performs no download or mutation.
Future<void> showProfileSourceSheet(
  BuildContext context, {
  required VoidCallback onPickFile,
  required String fileSemanticsIdentifier,
  bool profileMutationBlocked = false,
  VoidCallback? onImportSubscription,
  VoidCallback? onRestoreBackup,
  String? title,
}) async {
  final t = context.t;
  final controls = ConnectionControlsScope.maybeOf(context);
  final action = await showModalBottomSheet<VoidCallback>(
    context: context,
    sheetAnimationStyle: ExperienceMotion.inspection(context) == Duration.zero
        ? AnimationStyle.noAnimation
        : null,
    showDragHandle: false,
    useSafeArea: true,
    backgroundColor: NetPilotTheme.canvas,
    constraints: const BoxConstraints(maxWidth: 640),
    isScrollControlled: true,
    builder: (sheetContext) {
      final theme = Theme.of(sheetContext);
      final colors = theme.colorScheme;
      Widget option({
        Key? key,
        required IconData icon,
        required String label,
        required String description,
        required VoidCallback select,
        bool highlighted = false,
      }) =>
          ExperienceSection(
            tone: highlighted && !profileMutationBlocked
                ? ExperienceTone.action
                : ExperienceTone.neutral,
            child: ExperienceTactile(
              enabled: !profileMutationBlocked,
              child: ListTile(
                key: key,
                enabled: !profileMutationBlocked,
                contentPadding:
                    const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
                leading: ExperienceIconTile(
                  icon,
                  size: 34,
                  tone: profileMutationBlocked
                      ? ExperienceTone.neutral
                      : (highlighted
                          ? ExperienceTone.action
                          : ExperienceTone.neutral),
                ),
                title: Text(label, style: theme.textTheme.titleSmall),
                subtitle: Text(
                  description,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: colors.onSurfaceVariant,
                  ),
                ),
                trailing: Icon(
                  Icons.chevron_right_rounded,
                  size: 18,
                  color: profileMutationBlocked
                      ? colors.onSurfaceVariant
                      : colors.primary,
                ),
                onTap: profileMutationBlocked
                    ? null
                    : () => Navigator.pop(sheetContext, select),
              ),
            ),
          );
      return connectionAwareBottomSheet(
        sheetContext,
        controlsBuilder: controls,
        child: SafeArea(
          top: false,
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 16),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ExperienceSheetHeader(
                  icon: Icons.folder_open_outlined,
                  title: Text(title ?? (t.isZh ? '接入配置源' : 'Add profile')),
                  trailing: IconButton(
                    tooltip: t.close,
                    onPressed: () => Navigator.pop(sheetContext),
                    icon: const Icon(Icons.close_rounded, size: 20),
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.fromLTRB(8, 0, 8, 8),
                  child: Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: ExperienceStatusPill(
                      label: t.isZh ? '原样只读' : 'Read-only YAML',
                      tone: ExperienceTone.action,
                    ),
                  ),
                ),
                if (profileMutationBlocked)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 8),
                    child: ExperienceInfoStrip(
                      child: Text(t.isZh
                          ? '断开 VPN 后可添加配置。'
                          : 'Disconnect the VPN to add a profile.'),
                    ),
                  ),
                Semantics(
                  identifier: fileSemanticsIdentifier,
                  child: option(
                    icon: Icons.file_open_outlined,
                    label: t.chooseProfileFile,
                    description: t.isZh
                        ? '读取本地 Clash / Mihomo YAML，透视校验后保存'
                        : 'Inspect local Clash / Mihomo YAML before saving',
                    select: onPickFile,
                    highlighted: true,
                  ),
                ),
                if (onImportSubscription != null) ...[
                  const SizedBox(height: 8),
                  option(
                    key: const Key('config-source-import-subscription'),
                    icon: Icons.cloud_download_outlined,
                    label: t.isZh ? '从订阅导入' : 'Import subscription',
                    description: t.isZh
                        ? '拉取 HTTPS 订阅并预览节点与规则'
                        : 'Fetch an HTTPS URL and inspect before saving',
                    select: onImportSubscription,
                  ),
                ],
                if (onRestoreBackup != null) ...[
                  const SizedBox(height: 8),
                  option(
                    key: const Key('config-source-backup'),
                    icon: Icons.restore_rounded,
                    label: t.isZh ? '从备份添加' : 'Add from backup',
                    description: t.isZh
                        ? '还原备份归档中的配置、策略与覆盖规则'
                        : 'Restore profile with its saved policies and rules',
                    select: onRestoreBackup,
                  ),
                ],
              ],
            ),
          ),
        ),
      );
    },
  );
  if (context.mounted) action?.call();
}
