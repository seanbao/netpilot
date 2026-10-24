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

class ProfileManagerCard extends StatefulWidget {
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
  State<ProfileManagerCard> createState() => _ProfileManagerCardState();
}

class _ProfileManagerCardState extends State<ProfileManagerCard> {
  List<ProfileSummaryView>? _catalog;
  String? _loadedId;
  ProfileSummaryView? _loaded;
  final _others = <ProfileSummaryView>[];
  final _byName = <String, List<ProfileSummaryView>>{};
  (bool, bool, AppLanguage, double?)? _rowInputs;
  Widget? _savedRows;
  Widget? _loadedRow;

  void _indexCatalog() {
    final id = widget.currentProfile?.id;
    if (identical(_catalog, widget.profiles) && _loadedId == id) return;
    _catalog = widget.profiles;
    _loadedId = id;
    _loaded = null;
    _others.clear();
    _byName.clear();
    for (final summary in widget.profiles) {
      if (summary.id.isEmpty) continue;
      (_byName[summary.sourceName.trim()] ??= []).add(summary);
      if (summary.id == id) {
        _loaded = summary;
      } else {
        _others.add(summary);
      }
    }
    _rowInputs = null;
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final tunnelStatus = widget.tunnelStatus;
    final editorHasUnsavedChanges = widget.editorHasUnsavedChanges;
    final tunnelBlocked = profileMutationBlockedByTunnelAuthority(
      state: tunnelStatus.lifecycle.state,
      session: tunnelStatus.lifecycle.session,
    );
    final blocked = widget.busy || tunnelBlocked || editorHasUnsavedChanges;
    final canSwitchConnected = !widget.busy &&
        !editorHasUnsavedChanges &&
        widget.onSwitchConnectedProfile != null &&
        tunnelStatus.lifecycle.state == TunnelLifecycleStateView.running &&
        tunnelStatus.lifecycle.sessionCursor != null &&
        tunnelStatus.lifecycle.hostStateVersion != null &&
        tunnelStatus.lifecycle.profileId == widget.currentProfile?.id &&
        tunnelStatus.preparingStart == null;
    _indexCatalog();
    final count = _others.length + (_loaded == null ? 0 : 1);
    final listHeight =
        _others.length > 6 ? MediaQuery.sizeOf(context).height * .60 : null;
    final inputs = (blocked, canSwitchConnected, t.language, listHeight);
    if (_rowInputs != inputs) {
      _rowInputs = inputs;
      Widget row(ProfileSummaryView summary) {
        final names = _byName[summary.sourceName.trim()]!;
        return _ProfileSummaryTile(
          summary: summary,
          active: summary.active,
          loaded: summary.id == _loadedId,
          enabled: !blocked,
          onSwitchConnected: canSwitchConnected && !summary.active
              ? () => widget.onSwitchConnectedProfile?.call(summary)
              : null,
          recordContext: names.length > 1
              ? profileRecordContext(summary, t, profiles: names)
              : null,
          onSelect: () => widget.onSelectProfile(summary),
          onRename: () => widget.onRenameProfile(summary),
          onDelete: () => widget.onDeleteProfile(summary),
        );
      }

      _loadedRow = _loaded == null ? null : row(_loaded!);
      _savedRows = listHeight == null
          ? Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              spacing: 8,
              children: [for (final summary in _others) row(summary)])
          : SizedBox(
              height: listHeight,
              child: ListView.separated(
                primary: false,
                padding: EdgeInsets.zero,
                itemCount: _others.length,
                itemBuilder: (_, index) => row(_others[index]),
                separatorBuilder: (_, __) => const SizedBox(height: 8),
              ));
    }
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
                Text('$count',
                    style: Theme.of(context).textTheme.labelLarge?.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant)),
              ],
            ),
            if (editorHasUnsavedChanges || tunnelBlocked && count > 1) ...[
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
            if (_loadedRow != null) ...[
              _loadedRow!,
              if (widget.currentProfileActions case final actions?) actions,
              if (_others.isNotEmpty) const SizedBox(height: 8),
            ],
            if (_others.isNotEmpty) _savedRows!,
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
