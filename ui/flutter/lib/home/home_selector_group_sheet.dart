import 'package:flutter/material.dart';

import '../activity/target_evidence_presentation.dart';
import '../app/netpilot_theme.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
import 'home_network_inspector.dart';

typedef HomeSelectorSelectionAction = Future<RuntimeConfigView?> Function(
  SelectorGroupSelectionAction action, {
  required bool closeExistingConnections,
});

String _selectedMember(ProxyGroupView group, String? override) =>
    override ?? group.defaultSelected ?? group.proxies.first;

class HomeSelectorGroupControl extends StatelessWidget {
  const HomeSelectorGroupControl({
    super.key,
    required this.group,
    required this.manualSelection,
    this.onSwitch,
  });

  final ProxyGroupView group;
  final String? manualSelection;
  final VoidCallback? onSwitch;

  @override
  Widget build(BuildContext context) {
    final member = _selectedMember(group, manualSelection);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Tooltip(
          message: targetText(context, '当前 · $member', 'Current · $member'),
          child: Text(member,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: Theme.of(context)
                  .textTheme
                  .labelMedium
                  ?.copyWith(color: NetPilotTheme.brandDeep)),
        ),
        if (manualSelection != null || onSwitch != null)
          Wrap(
            spacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              if (manualSelection != null)
                ExperienceStatusPill(
                  label: targetText(context, '手动', 'Manual'),
                  tone: ExperienceTone.action,
                ),
              if (onSwitch != null)
                TextButton(
                  key: ValueKey('home-selector-switch:${group.name}'),
                  onPressed: onSwitch,
                  style: TextButton.styleFrom(
                    backgroundColor: NetPilotTheme.graphBlue,
                    foregroundColor: NetPilotTheme.brandDeep,
                    minimumSize: const Size(0, 28),
                    padding:
                        const EdgeInsets.symmetric(horizontal: 10, vertical: 3),
                    shape: const StadiumBorder(),
                    tapTargetSize: MaterialTapTargetSize.padded,
                    textStyle: Theme.of(context).textTheme.labelMedium,
                  ),
                  child: Text(targetText(context, '切换', 'Switch')),
                ),
            ],
          ),
      ],
    );
  }
}

Future<void> showSelectorGroupSheet(
  BuildContext context, {
  required ProxyGroupView group,
  required SelectorGroupOverridesView overrides,
  required HomeSelectorSelectionAction onSelectGroupMember,
  PathProbeResultView? probeSession,
  Future<bool>? savedGrant,
}) {
  savedGrant?.ignore();
  return showHomeNetworkInspectionSheet<void>(
    context,
    constraints: const BoxConstraints(maxWidth: 560),
    builder: (context) => _SelectorGroupSheet(
      group: group,
      initialOverride: overrides.selections[group.name],
      onSelectGroupMember: onSelectGroupMember,
      probeSession: probeSession,
      savedGrant: savedGrant,
    ),
  );
}

class _SelectorGroupSheet extends StatefulWidget {
  const _SelectorGroupSheet({
    required this.group,
    required this.initialOverride,
    required this.onSelectGroupMember,
    required this.probeSession,
    required this.savedGrant,
  });

  final ProxyGroupView group;
  final String? initialOverride;
  final HomeSelectorSelectionAction onSelectGroupMember;
  final PathProbeResultView? probeSession;
  final Future<bool>? savedGrant;

  @override
  State<_SelectorGroupSheet> createState() => _SelectorGroupSheetState();
}

class _SelectorGroupSheetState extends State<_SelectorGroupSheet> {
  late String? _override = widget.initialOverride;
  bool _closeExisting = false;
  bool _busy = false;
  bool _failed = false;
  SelectorGroupSelectionAction? _confirmed;

  Future<void> _apply(SelectorGroupSelectionAction action) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _failed = false;
      _confirmed = null;
    });
    RuntimeConfigView? runtime;
    try {
      runtime = await widget.onSelectGroupMember(action,
          closeExistingConnections: _closeExisting);
    } catch (_) {
      // Preserve the last confirmed selection when readback is unavailable.
    }
    if (!mounted) return;
    setState(() {
      _busy = false;
      _failed = runtime == null;
      if (runtime != null) {
        _override = runtime.selectorOverrides.selections[widget.group.name];
        _confirmed = action;
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final group = widget.group;
    final activeMember = _selectedMember(group, _override);
    String text(String zh, String en) => targetText(context, zh, en);
    final style = Theme.of(context).textTheme;
    final inlineReset = MediaQuery.textScalerOf(context).scale(1) <= 1.3;
    final reset = _override == null
        ? null
        : TextButton(
            key: const Key('home-selector-reset'),
            onPressed: _busy
                ? null
                : () => _apply(
                      SelectorGroupSelectionAction.resetGroup(
                          groupName: group.name),
                    ),
            child: Text(text('恢复默认', 'Reset default')),
          );
    final measurements = <String, PathProbeItemView>{
      for (final item
          in widget.probeSession?.results ?? const <PathProbeItemView>[])
        if (!item.ok || item.delayMs >= 0)
          (item.path.type == 'direct' ? 'DIRECT' : item.path.name): item,
    };
    final status = _busy
        ? text('正在切换策略组…', 'Updating selector group…')
        : _failed
            ? text('未能确认切换，请重试', 'Could not confirm the selection. Try again.')
            : switch (_confirmed) {
                SelectGroupMemberAction(:final memberName) => text(
                    '已切换至 $memberName · 作用于新连接',
                    'Switched to $memberName · Applies to new connections'),
                ResetGroupSelectionAction() => text('已恢复默认 · 作用于新连接',
                    'Default restored · Applies to new connections'),
                _ => null,
              };

    return SafeArea(
      top: false,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 12),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Flexible(
              child: CustomScrollView(
                shrinkWrap: true,
                slivers: [
                  SliverToBoxAdapter(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        HomeNetworkInspectionHeader(
                          icon: Icons.alt_route_rounded,
                          title: group.name,
                          subtitle: text('策略组切换', 'Selector group'),
                          closeLabel: text('关闭策略组切换', 'Close selector group'),
                          titleMaxLines:
                              MediaQuery.sizeOf(context).height < 480 ? 1 : 2,
                          trailingAction: inlineReset ? reset : null,
                        ),
                        if (!inlineReset && reset != null)
                          Align(
                            alignment: AlignmentDirectional.centerEnd,
                            child: reset,
                          ),
                        const SizedBox(height: 10),
                        if (widget.savedGrant != null)
                          FutureBuilder<bool>(
                            future: widget.savedGrant,
                            builder: (context, snapshot) => snapshot.data ==
                                    true
                                ? Padding(
                                    padding: const EdgeInsets.only(bottom: 10),
                                    child: ExperienceSection(
                                      child: Padding(
                                        padding: const EdgeInsets.all(10),
                                        child: Row(
                                          crossAxisAlignment:
                                              CrossAxisAlignment.start,
                                          children: [
                                            const Icon(Icons.info_outline,
                                                size: 17,
                                                color: NetPilotTheme.brandDeep),
                                            const SizedBox(width: 8),
                                            Expanded(
                                              child: Text(
                                                text(
                                                  '手动切换后，该组已保存的自动换线授权将暂停生效，可按需重新确认',
                                                  'Manual switching pauses the saved auto-routing grant on this group until re-confirmed.',
                                                ),
                                                style: style.bodySmall
                                                    ?.copyWith(
                                                        color: NetPilotTheme
                                                            .graphMuted),
                                              ),
                                            ),
                                          ],
                                        ),
                                      ),
                                    ),
                                  )
                                : const SizedBox.shrink(),
                          ),
                      ],
                    ),
                  ),
                  SliverList.builder(
                    itemCount: group.proxies.length,
                    itemBuilder: (context, index) {
                      final member = group.proxies[index];
                      final active = member == activeMember;
                      return Padding(
                        padding: const EdgeInsets.only(bottom: 6),
                        child: Semantics(
                          selected: active,
                          child: ExperienceTactile(
                            child: Material(
                              color: active
                                  ? NetPilotTheme.graphBlue
                                  : NetPilotTheme.fieldSurface,
                              shape: RoundedRectangleBorder(
                                borderRadius:
                                    BorderRadius.circular(NetPilotRadii.card),
                                side: BorderSide(
                                    color: active
                                        ? const Color(0xffbfdbfe)
                                        : NetPilotTheme.hairline),
                              ),
                              clipBehavior: Clip.antiAlias,
                              child: InkWell(
                                key: ValueKey('home-selector-member:$member'),
                                onTap: _busy
                                    ? null
                                    : () => _apply(
                                        SelectorGroupSelectionAction.select(
                                            groupName: group.name,
                                            memberName: member)),
                                child: ConstrainedBox(
                                  constraints: const BoxConstraints(
                                      minHeight:
                                          NetPilotLayout.minimumTouchTarget),
                                  child: Padding(
                                    padding: const EdgeInsets.symmetric(
                                        horizontal: 12, vertical: 9),
                                    child: Wrap(
                                      alignment: WrapAlignment.spaceBetween,
                                      crossAxisAlignment:
                                          WrapCrossAlignment.center,
                                      spacing: 12,
                                      runSpacing: 5,
                                      children: [
                                        Text(member, style: style.titleSmall),
                                        if (active ||
                                            measurements.containsKey(member))
                                          Wrap(
                                            crossAxisAlignment:
                                                WrapCrossAlignment.center,
                                            spacing: 6,
                                            runSpacing: 4,
                                            children: [
                                              if (active)
                                                ExperienceStatusPill(
                                                  label: text('当前', 'Current'),
                                                  icon: Icons.check_rounded,
                                                  tone: ExperienceTone.action,
                                                ),
                                              if (measurements[member]
                                                  case final measurement?)
                                                HomeProbeLatencyPill(
                                                    measurement: measurement),
                                            ],
                                          ),
                                      ],
                                    ),
                                  ),
                                ),
                              ),
                            ),
                          ),
                        ),
                      );
                    },
                  ),
                ],
              ),
            ),
            const SizedBox(height: 4),
            ExperienceSection(
              child: SwitchListTile(
                key: const Key('home-selector-close-existing'),
                title: Text(
                    text('同时断开该组旧连接',
                        'Close existing connections in this group'),
                    style: style.titleSmall),
                value: _closeExisting,
                onChanged: _busy
                    ? null
                    : (value) => setState(() => _closeExisting = value),
                contentPadding:
                    const EdgeInsetsDirectional.only(start: 12, end: 8),
                dense: true,
              ),
            ),
            if (status != null)
              Padding(
                padding: const EdgeInsetsDirectional.only(start: 4, top: 8),
                child: Semantics(
                  liveRegion: true,
                  child: Text(status,
                      maxLines: 3,
                      overflow: TextOverflow.ellipsis,
                      style: style.bodySmall?.copyWith(
                          color: _failed
                              ? NetPilotTheme.problem
                              : NetPilotTheme.graphMuted)),
                ),
              ),
          ],
        ),
      ),
    );
  }
}
