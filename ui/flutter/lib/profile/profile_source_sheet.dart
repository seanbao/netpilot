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
    showDragHandle: true,
    isScrollControlled: true,
    builder: (sheetContext) {
      Widget option({
        Key? key,
        required IconData icon,
        required String label,
        required String description,
        required VoidCallback select,
      }) =>
          ListTile(
            key: key,
            enabled: !profileMutationBlocked,
            leading: ExperienceIconTile(icon,
                tone: profileMutationBlocked
                    ? ExperienceTone.neutral
                    : ExperienceTone.action),
            title:
                Text(label, style: Theme.of(sheetContext).textTheme.titleSmall),
            subtitle: Text(description),
            trailing: const Icon(Icons.chevron_right_rounded, size: 20),
            onTap: profileMutationBlocked
                ? null
                : () => Navigator.pop(sheetContext, select),
          );
      const divider = Divider(indent: 68, endIndent: 16);
      return connectionAwareBottomSheet(
        sheetContext,
        controlsBuilder: controls,
        child: SafeArea(
          top: false,
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 20),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(children: [
                  Expanded(
                      child: Semantics(
                    header: true,
                    child: Text(title ?? (t.isZh ? '添加配置' : 'Add profile'),
                        style: Theme.of(sheetContext).textTheme.titleLarge),
                  )),
                  IconButton(
                    tooltip: t.close,
                    onPressed: () => Navigator.pop(sheetContext),
                    icon: const Icon(Icons.close_rounded),
                  ),
                ]),
                const SizedBox(height: NetPilotSpacing.xs),
                ExperienceSection(
                    child: Column(children: [
                  Semantics(
                    identifier: fileSemanticsIdentifier,
                    child: option(
                      icon: Icons.file_open_outlined,
                      label: t.chooseProfileFile,
                      description: t.isZh
                          ? '导入新配置，先查看内容再保存'
                          : 'Import a profile and review it before saving',
                      select: onPickFile,
                    ),
                  ),
                  if (onImportSubscription != null) ...[
                    divider,
                    option(
                      key: const Key('config-source-import-subscription'),
                      icon: Icons.cloud_download_outlined,
                      label: t.isZh ? '从订阅导入' : 'Import subscription',
                      description: t.isZh
                          ? '输入 HTTPS 地址，添加新配置'
                          : 'Add a profile from an HTTPS URL',
                      select: onImportSubscription,
                    ),
                  ],
                  if (onRestoreBackup != null) ...[
                    divider,
                    option(
                      key: const Key('config-source-backup'),
                      icon: Icons.restore_rounded,
                      label: t.isZh ? '从备份添加' : 'Add from backup',
                      description: t.isZh
                          ? '创建新配置，保留备份中的策略与规则'
                          : 'Add a profile with its saved policies and rules',
                      select: onRestoreBackup,
                    ),
                  ],
                ])),
              ],
            ),
          ),
        ),
      );
    },
  );
  if (context.mounted) action?.call();
}
