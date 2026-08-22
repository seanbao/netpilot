import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/tunnel_lifecycle.dart';
import '../diagnostics/value_formatters.dart';
import 'profile_hydration_state.dart';
import '../widgets/presentation.dart';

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

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return AlertDialog(
      title: Text(t.renameProfile),
      content: TextField(
        controller: _controller,
        autofocus: true,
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
          onPressed: () {
            final value = _controller.text.trim();
            if (value.isEmpty) {
              setState(() => _showValidation = true);
              return;
            }
            Navigator.of(context).pop(value);
          },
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
    required this.busy,
    required this.tunnelStatus,
    this.editorHasUnsavedChanges = false,
    required this.onSelectProfile,
    required this.onRenameProfile,
    required this.onDeleteProfile,
  });

  final List<ProfileSummaryView> profiles;
  final ProfileView? currentProfile;
  final bool busy;
  final TunnelStatusView tunnelStatus;
  final bool editorHasUnsavedChanges;
  final ValueChanged<ProfileSummaryView> onSelectProfile;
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
    final items = profiles
        .where((summary) => summary.id.isNotEmpty)
        .toList(growable: false);
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              t.savedProfiles,
              style: Theme.of(context).textTheme.titleMedium,
            ),
            if (tunnelBlocked || editorHasUnsavedChanges) ...[
              const SizedBox(height: 6),
              Text(
                editorHasUnsavedChanges
                    ? t.profileDraftBlocksSavedProfileActions
                    : t.profileSwitchBlocked,
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ],
            const SizedBox(height: 4),
            for (final summary in items)
              _ProfileSummaryTile(
                summary: summary,
                active: summary.active || summary.id == currentProfile?.id,
                enabled: !blocked,
                onSelect: () => onSelectProfile(summary),
                onRename: () => onRenameProfile(summary),
                onDelete: () => onDeleteProfile(summary),
              ),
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
    return Card(
      margin: EdgeInsets.zero,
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
    required this.enabled,
    required this.onSelect,
    required this.onRename,
    required this.onDelete,
  });

  final ProfileSummaryView summary;
  final bool active;
  final bool enabled;
  final VoidCallback onSelect;
  final VoidCallback onRename;
  final VoidCallback onDelete;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final tile = ListTile(
      enabled: enabled,
      onTap: !active && enabled ? onSelect : null,
      contentPadding: EdgeInsets.zero,
      leading: Icon(
        active ? Icons.check_circle_outline : Icons.description_outlined,
      ),
      title: Text(
        summary.sourceName,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
      subtitle: Text(
        '${summary.nodeCount} ${t.nodes} · ${summary.proxyGroupCount} ${t.groups} · ${summary.ruleCount} ${t.staticRules}',
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
      trailing: PopupMenuButton<_ProfileAction>(
        tooltip: t.profileActions(summary.sourceName),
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
        icon: const Icon(Icons.more_vert),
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
    return Card(
      margin: EdgeInsets.zero,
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
