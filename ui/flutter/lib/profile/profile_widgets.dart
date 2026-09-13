import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
import '../diagnostics/tunnel_lifecycle.dart';
import '../diagnostics/value_formatters.dart';
import 'profile_hydration_state.dart';
import '../widgets/presentation.dart';

/// Human-readable context for the exact saved record. List positions are only
/// a tie-breaker for equal names/timestamps; canonical names and IDs stay intact.
String profileRecordContext(
  ProfileSummaryView summary,
  AppStrings t, {
  List<ProfileSummaryView> profiles = const [],
}) {
  String timestamp(int seconds) {
    final second = DateTime.fromMillisecondsSinceEpoch(seconds * 1000)
        .second
        .toString()
        .padLeft(2, '0');
    return '${formatUnixTimestampMinute(seconds)}:$second';
  }

  final lines = <String>[];
  final sameNames = profiles
      .where((item) => item.sourceName.trim() == summary.sourceName.trim())
      .toList(growable: false);
  final index = sameNames.indexWhere((item) => item.id == summary.id);
  if (index >= 0 &&
      sameNames.any((item) =>
          item.id != summary.id &&
          item.importedAt == summary.importedAt &&
          item.updatedAt == summary.updatedAt)) {
    lines.add(t.isZh
        ? '同名条目 ${index + 1}/${sameNames.length}'
        : 'Same-name entry ${index + 1}/${sameNames.length}');
  }
  if (summary.importedAt > 0) {
    lines.add(t.isZh
        ? '内容导入于 ${timestamp(summary.importedAt)}'
        : 'Content imported ${timestamp(summary.importedAt)}');
  }
  if (summary.updatedAt > 0 && summary.updatedAt != summary.importedAt) {
    lines.add(t.isZh
        ? '最近更新 ${timestamp(summary.updatedAt)}'
        : 'Last updated ${timestamp(summary.updatedAt)}');
  }
  if (summary.importedAt <= 0 && summary.updatedAt <= 0) {
    lines.add(t.isZh ? '保存时间未记录' : 'Saved time not recorded');
  }
  return lines.join('\n');
}

class RenameProfileDialog extends StatefulWidget {
  const RenameProfileDialog({
    super.key,
    required this.initialName,
  });

  final String initialName;

  @override
  State<RenameProfileDialog> createState() => _RenameProfileDialogState();
}

class _RenameProfileDialogState extends State<RenameProfileDialog> {
  late final TextEditingController _controller;
  bool _showValidation = false;

  @override
  void initState() {
    super.initState();
    _controller = TextEditingController(text: widget.initialName);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _submit() {
    final value = _controller.text.trim();
    if (value.isEmpty) {
      setState(() => _showValidation = true);
      return;
    }
    Navigator.of(context).pop(value);
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return AlertDialog(
      scrollable: true,
      title: Text(t.renameProfile),
      content: TextField(
        controller: _controller,
        autofocus: true,
        textInputAction: TextInputAction.done,
        onSubmitted: (_) => _submit(),
        decoration: InputDecoration(
          labelText: t.profileName,
          errorText: _showValidation ? t.profileNameRequired : null,
        ),
        onChanged: (_) {
          if (_showValidation) {
            setState(() => _showValidation = false);
          }
        },
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(t.cancel),
        ),
        FilledButton(
          onPressed: _submit,
          child: Text(t.renameProfile),
        ),
      ],
    );
  }
}

class ProfileManagerCard extends StatelessWidget {
  const ProfileManagerCard({
    super.key,
    required this.profiles,
    required this.currentProfile,
    this.currentProfileActions,
    required this.busy,
    required this.tunnelStatus,
    this.editorHasUnsavedChanges = false,
    required this.onSelectProfile,
    this.onSwitchConnectedProfile,
    required this.onRenameProfile,
    required this.onDeleteProfile,
  });

  final List<ProfileSummaryView> profiles;
  final ProfileView? currentProfile;
  final Widget? currentProfileActions;
  final bool busy;
  final TunnelStatusView tunnelStatus;
  final bool editorHasUnsavedChanges;
  final ValueChanged<ProfileSummaryView> onSelectProfile;
  final ValueChanged<ProfileSummaryView>? onSwitchConnectedProfile;
  final ValueChanged<ProfileSummaryView> onRenameProfile;
  final ValueChanged<ProfileSummaryView> onDeleteProfile;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final tunnelBlocked = profileMutationBlockedByTunnelAuthority(
      state: tunnelStatus.lifecycle.state,
      session: tunnelStatus.lifecycle.session,
    );
    final blocked = busy || tunnelBlocked || editorHasUnsavedChanges;
    final canSwitchConnected = !busy &&
        !editorHasUnsavedChanges &&
        onSwitchConnectedProfile != null &&
        tunnelStatus.lifecycle.state == TunnelLifecycleStateView.running &&
        tunnelStatus.lifecycle.sessionCursor != null &&
        tunnelStatus.lifecycle.hostStateVersion != null &&
        tunnelStatus.lifecycle.profileId == currentProfile?.id &&
        tunnelStatus.preparingStart == null;
    final items = profiles
        .where((summary) => summary.id.isNotEmpty)
        .toList(growable: false);
    final nameCounts = <String, int>{};
    for (final summary in items) {
      final name = summary.sourceName.trim();
      nameCounts[name] = (nameCounts[name] ?? 0) + 1;
    }
    final displayed = [
      ...items.where((item) => item.id == currentProfile?.id),
      ...items.where((item) => item.id != currentProfile?.id),
    ];
    return ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Semantics(
                    header: true,
                    child: Text(t.savedProfiles,
                        style: Theme.of(context).textTheme.titleMedium),
                  ),
                ),
                Text('${items.length}',
                    style: Theme.of(context).textTheme.labelLarge?.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant)),
              ],
            ),
            if (editorHasUnsavedChanges ||
                tunnelBlocked && items.length > 1) ...[
              const SizedBox(height: 6),
              Text(
                editorHasUnsavedChanges
                    ? t.profileDraftBlocksSavedProfileActions
                    : canSwitchConnected
                        ? (t.isZh
                            ? '选择其他配置可切换并重新连接 VPN。'
                            : 'Choose another profile to switch and reconnect the VPN.')
                        : t.profileSwitchBlocked,
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ],
            const SizedBox(height: 12),
            for (final summary in displayed) ...[
              _ProfileSummaryTile(
                summary: summary,
                active: summary.active,
                loaded: summary.id == currentProfile?.id,
                enabled: !blocked,
                onSwitchConnected: canSwitchConnected && !summary.active
                    ? () => onSwitchConnectedProfile!(summary)
                    : null,
                recordContext: nameCounts[summary.sourceName.trim()]! > 1
                    ? profileRecordContext(summary, t, profiles: items)
                    : null,
                onSelect: () => onSelectProfile(summary),
                onRename: () => onRenameProfile(summary),
                onDelete: () => onDeleteProfile(summary),
              ),
              if (summary.id == currentProfile?.id &&
                  currentProfileActions != null)
                currentProfileActions!,
              if (summary != displayed.last) const SizedBox(height: 8),
            ],
          ],
        ),
      ),
    );
  }
}

class ProfileHydrationCard extends StatelessWidget {
  const ProfileHydrationCard({
    super.key,
    required this.state,
    required this.hasSavedProfiles,
    this.onRetry,
  });

  final ProfileHydrationState state;
  final bool hasSavedProfiles;
  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final failed = state.status == ProfileHydrationStatus.failed;
    final catalogFailed = failed &&
        (state.phase == ProfileHydrationPhase.catalog ||
            state.phase == ProfileHydrationPhase.unknown);
    final waiting = state.status == ProfileHydrationStatus.catalogLoading ||
        state.status == ProfileHydrationStatus.hydrating;
    final noActive = state.status == ProfileHydrationStatus.noActiveProfile &&
        hasSavedProfiles;
    final title = failed
        ? catalogFailed
            ? t.profileCatalogFailed
            : t.activeProfileHydrationFailed
        : noActive
            ? t.savedProfilesNeedSelection
            : state.status == ProfileHydrationStatus.catalogLoading
                ? t.profileCatalogLoading
                : t.activeProfileHydrating;
    final body = failed
        ? catalogFailed
            ? t.profileCatalogFailedBody
            : t.activeProfileHydrationFailedBody
        : noActive
            ? t.savedProfilesNeedSelectionBody
            : t.activeProfileHydrationBody;
    return ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                if (waiting)
                  const SizedBox(
                    width: 18,
                    height: 18,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                else
                  Icon(
                    failed ? Icons.error_outline : Icons.info_outline,
                    size: 18,
                  ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    title,
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(body),
            if (failed) ...[
              const SizedBox(height: 6),
              Text(
                '${t.status}: ${t.profileHydrationPhase(state.phase.name)}',
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ],
            if (failed && onRetry != null) ...[
              const SizedBox(height: 8),
              OutlinedButton.icon(
                onPressed: onRetry,
                icon: const Icon(Icons.refresh_outlined),
                label: Text(t.retryProfileHydration),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

enum _ProfileAction { rename, delete }

class _ProfileSummaryTile extends StatelessWidget {
  const _ProfileSummaryTile({
    required this.summary,
    required this.active,
    required this.loaded,
    required this.enabled,
    this.recordContext,
    required this.onSelect,
    this.onSwitchConnected,
    required this.onRename,
    required this.onDelete,
  });

  final ProfileSummaryView summary;
  final bool active;
  final bool loaded;
  final bool enabled;
  final String? recordContext;
  final VoidCallback onSelect;
  final VoidCallback? onSwitchConnected;
  final VoidCallback onRename;
  final VoidCallback onDelete;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final colors = Theme.of(context).colorScheme;
    final tile = Semantics(
      selected: active,
      child: DecoratedBox(
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
          border: Border.all(
            color: active ? colors.primary : colors.outlineVariant,
            width: active ? 1.5 : 1.0,
          ),
        ),
        child: Material(
          color: active
              ? Color.lerp(Colors.white, colors.primaryContainer, .55)!
              : colors.surfaceContainerLowest,
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
          clipBehavior: Clip.antiAlias,
          child: ListTile(
            enabled: enabled || onSwitchConnected != null,
            onTap: !active
                ? (onSwitchConnected ?? (enabled ? onSelect : null))
                : null,
            leading: Icon(
                active
                    ? Icons.check_circle_rounded
                    : Icons.description_outlined,
                color: active ? colors.primary : colors.onSurfaceVariant,
                size: 20),
            contentPadding:
                const EdgeInsets.only(left: 12, right: 4, top: 2, bottom: 2),
            title: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (active || loaded) ...[
                  DecoratedBox(
                    decoration: BoxDecoration(
                      color: active ? colors.primary : colors.surfaceContainer,
                      borderRadius: BorderRadius.circular(5),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 6, vertical: 1.5),
                      child: Text(
                        active
                            ? context.appLanguage == AppLanguage.zh
                                ? '当前选择'
                                : 'Selected'
                            : context.appLanguage == AppLanguage.zh
                                ? '编辑器已载入'
                                : 'Loaded in editor',
                        style: Theme.of(context).textTheme.labelSmall?.copyWith(
                              fontSize: 10,
                              color: active
                                  ? Colors.white
                                  : colors.onSurfaceVariant,
                              fontWeight: FontWeight.w700,
                            ),
                      ),
                    ),
                  ),
                  const SizedBox(height: 3),
                ],
                Text(
                  summary.sourceName,
                  style: active
                      ? Theme.of(context).textTheme.titleMedium
                      : Theme.of(context).textTheme.titleSmall,
                ),
              ],
            ),
            subtitle: Padding(
              padding: const EdgeInsets.only(top: 3),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    '${summary.nodeCount} ${t.nodes} · ${summary.proxyGroupCount} ${t.groups} · ${summary.ruleCount} ${t.staticRules}',
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: colors.onSurfaceVariant,
                        ),
                  ),
                  if (loaded && summary.contentSha256.isNotEmpty)
                    Text(
                        "${t.isZh ? '内容指纹' : 'Content fingerprint'} · ${shortHash(summary.contentSha256.split(':').last)}",
                        style: Theme.of(context)
                            .textTheme
                            .bodySmall
                            ?.copyWith(color: colors.onSurfaceVariant)),
                  if (recordContext != null) ...[
                    const SizedBox(height: 3),
                    Text(recordContext!,
                        key: ValueKey('profile-record-context-${summary.id}'),
                        style: Theme.of(context).textTheme.bodySmall),
                  ],
                  if (onSwitchConnected != null)
                    Text(t.isZh ? '切换并连接' : 'Switch and connect',
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(
                              color: colors.primary,
                              fontWeight: FontWeight.w600,
                            )),
                ],
              ),
            ),
            trailing: onSwitchConnected != null
                ? const Padding(
                    padding: EdgeInsets.all(10),
                    child: Icon(Icons.swap_horiz, size: 20),
                  )
                : PopupMenuButton<_ProfileAction>(
                    tooltip: recordContext == null
                        ? t.profileActions(summary.sourceName)
                        : '${t.profileActions(summary.sourceName)}\n$recordContext',
                    enabled: enabled,
                    onSelected: (action) {
                      switch (action) {
                        case _ProfileAction.rename:
                          onRename();
                        case _ProfileAction.delete:
                          onDelete();
                      }
                    },
                    itemBuilder: (context) => [
                      PopupMenuItem(
                        value: _ProfileAction.rename,
                        child: Row(
                          children: [
                            const Icon(Icons.edit_outlined),
                            const SizedBox(width: 10),
                            Text(t.renameProfile),
                          ],
                        ),
                      ),
                      PopupMenuItem(
                        value: _ProfileAction.delete,
                        child: Row(
                          children: [
                            Icon(
                              Icons.delete_outline,
                              color: Theme.of(context).colorScheme.error,
                            ),
                            const SizedBox(width: 10),
                            Text(
                              t.deleteProfile,
                              style: TextStyle(
                                color: Theme.of(context).colorScheme.error,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ],
                    icon: const Icon(Icons.more_horiz, size: 20),
                  ),
          ),
        ),
      ),
    );
    if (active) return tile;
    return Tooltip(
      message: t.switchProfile,
      child: tile,
    );
  }
}

class ProfileSummary extends StatelessWidget {
  const ProfileSummary({
    super.key,
    required this.profile,
  });

  final ProfileView profile;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              profile.sourceName,
              style: Theme.of(context).textTheme.titleMedium,
            ),
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                Metric(label: t.nodes, value: '${profile.nodes.length}'),
                Metric(label: t.groups, value: '${profile.proxyGroups.length}'),
                Metric(label: t.staticRules, value: '${profile.rules.length}'),
                Metric(label: t.engine, value: profile.engine),
                if (profile.configHash.isNotEmpty)
                  Metric(
                    label: t.configHash,
                    value: shortHash(profile.configHash),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
