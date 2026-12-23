import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/atlas_sections.dart';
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
      final layout = AtlasPageLayout(MediaQuery.sizeOf(sheetContext).width);
      Widget option({
        Key? key,
        required IconData icon,
        required String label,
        required String description,
        required VoidCallback select,
      }) =>
          ExperienceTactile(
            enabled: !profileMutationBlocked,
            child: ListTile(
              key: key,
              enabled: !profileMutationBlocked,
              contentPadding: const EdgeInsets.symmetric(vertical: 2),
              horizontalTitleGap: 13,
              leading: Container(
                width: 38,
                height: 38,
                decoration: BoxDecoration(
                  color: profileMutationBlocked
                      ? colors.surfaceContainer
                      : colors.primaryContainer,
                  borderRadius: BorderRadius.circular(13),
                ),
                child: Icon(icon,
                    size: 22,
                    color: profileMutationBlocked
                        ? colors.onSurfaceVariant
                        : colors.primary),
              ),
              title: Text(label,
                  style: theme.textTheme.titleMedium
                      ?.copyWith(fontSize: 15, height: 1.4)),
              subtitle: Text(
                description,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: colors.onSurfaceVariant,
                ),
              ),
              trailing: Icon(
                profileMutationBlocked
                    ? Icons.lock_outline_rounded
                    : Icons.chevron_right_rounded,
                size: 18,
                color: colors.onSurfaceVariant,
              ),
              onTap: profileMutationBlocked
                  ? null
                  : () => Navigator.pop(sheetContext, select),
            ),
          );
      return connectionAwareBottomSheet(
        sheetContext,
        controlsBuilder: controls,
        child: SafeArea(
          top: false,
          child: SingleChildScrollView(
            padding: EdgeInsets.fromLTRB(layout.inset, 0, layout.inset, 20),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ExperienceSheetHeader(
                  icon: Icons.folder_open_outlined,
                  title: Text(title ?? (t.isZh ? '接入配置源' : 'Add profile'),
                      style: theme.textTheme.headlineSmall),
                  trailing: IconButton(
                    tooltip: t.close,
                    onPressed: () => Navigator.pop(sheetContext),
                    icon: const Icon(Icons.close_rounded, size: 20),
                  ),
                ),
                if (profileMutationBlocked)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 8),
                    child: ExperienceInfoStrip(
                      child: Text(t.isDesktop
                          ? (t.isZh
                              ? '断开后可添加配置。'
                              : 'Disconnect to add a profile.')
                          : t.isZh
                              ? '断开 VPN 后可添加配置。'
                              : 'Disconnect the VPN to add a profile.'),
                    ),
                  ),
                layout.group(sheetContext, [
                  Semantics(
                    identifier: fileSemanticsIdentifier,
                    child: option(
                      icon: Icons.file_open_outlined,
                      label: t.chooseProfileFile,
                      description: t.isZh
                          ? '预览后保存，原文件保持不变'
                          : 'Preview and save without changing the file',
                      select: onPickFile,
                    ),
                  ),
                  if (onImportSubscription != null)
                    option(
                      key: const Key('config-source-import-subscription'),
                      icon: Icons.link_rounded,
                      label: t.isZh ? '从订阅导入' : 'Import subscription',
                      description: t.isZh
                          ? '通过 HTTPS 订阅预览节点和规则'
                          : 'Preview nodes and rules from an HTTPS URL',
                      select: onImportSubscription,
                    ),
                  if (onRestoreBackup != null)
                    option(
                      key: const Key('config-source-backup'),
                      icon: Icons.restore_rounded,
                      label: t.isZh ? '从备份添加' : 'Add from backup',
                      description: t.isZh
                          ? '从 NetPilot 备份创建独立配置'
                          : 'Create a separate profile from a NetPilot backup',
                      select: onRestoreBackup,
                    ),
                ]),
              ],
            ),
          ),
        ),
      );
    },
  );
  if (context.mounted) action?.call();
}
