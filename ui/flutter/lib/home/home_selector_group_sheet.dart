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

String? _selectedMember(ProxyGroupView group, String? override) =>
    group.proxies.isEmpty
        ? null
        : override ?? group.defaultSelected ?? group.proxies.first;

Widget _dynamicPill(BuildContext context) => ExperienceStatusPill(
      label: targetText(context, '动态组', 'Dynamic'),
      tone: ExperienceTone.neutral,
    );

class HomeStoppedSelectorGroups extends StatelessWidget {
  const HomeStoppedSelectorGroups({super.key, required this.groups});

  final Iterable<ProxyGroupView> groups;

  @override
  Widget build(BuildContext context) => Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (final group in groups)
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: ExperienceSection(
                child: Padding(
                  padding: const EdgeInsets.all(10),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(group.name,
                          style: Theme.of(context).textTheme.titleSmall),
                      HomeSelectorGroupControl(
                        group: group,
                        manualSelection: null,
                        onSwitch: () => showSelectorGroupSheet(
                          context,
                          group: group,
                          overrides: SelectorGroupOverridesView.empty,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
        ],
      );
}

class HomeSelectorGroupControl extends StatelessWidget {
  const HomeSelectorGroupControl({
    super.key,
    required this.group,
    required this.manualSelection,
    this.liveGroup,
    this.onSwitch,
  });

  final ProxyGroupView group;
  final String? manualSelection;
  final LiveSelectorGroupView? liveGroup;
  final VoidCallback? onSwitch;

  @override
  Widget build(BuildContext context) {
    final member = liveGroup?.now ?? _selectedMember(group, manualSelection);
    final usesProvider = liveGroup?.usesProvider ?? group.proxies.isEmpty;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (member != null)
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
        if (usesProvider || manualSelection != null || onSwitch != null)
          Wrap(
            spacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              if (usesProvider) _dynamicPill(context),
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
  HomeSelectorSelectionAction? onSelectGroupMember,
  LiveSelectorGroupView? liveGroup,
  Future<LiveSelectorGroupView?> Function()? readLiveGroup,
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
      liveGroup: liveGroup,
      readLiveGroup: readLiveGroup,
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
    required this.liveGroup,
    required this.readLiveGroup,
    required this.probeSession,
    required this.savedGrant,
  });

  final ProxyGroupView group;
  final String? initialOverride;
  final HomeSelectorSelectionAction? onSelectGroupMember;
  final LiveSelectorGroupView? liveGroup;
  final Future<LiveSelectorGroupView?> Function()? readLiveGroup;
  final PathProbeResultView? probeSession;
  final Future<bool>? savedGrant;

  @override
  State<_SelectorGroupSheet> createState() => _SelectorGroupSheetState();
}

class _SelectorGroupSheetState extends State<_SelectorGroupSheet> {
  late String? _override = widget.initialOverride;
  late LiveSelectorGroupView? _liveGroup = widget.liveGroup;
  late bool _dynamic =
      widget.liveGroup?.usesProvider ?? widget.group.proxies.isEmpty;
  bool _reading = false;
  bool _closeExisting = false;
  bool _busy = false;
  bool _failed = false;
  SelectorGroupSelectionAction? _confirmed;

  @override
  void initState() {
    super.initState();
    _refresh();
  }

  Future<LiveSelectorGroupView?> _read() async {
    try {
      return await widget.readLiveGroup?.call();
    } catch (_) {
      return null;
    }
  }

  Future<void> _refresh() async {
    if (widget.readLiveGroup == null || _reading || _busy) return;
    setState(() => _reading = true);
    final group = await _read();
    if (!mounted) return;
    setState(() {
      _reading = false;
      _liveGroup = group;
      if (group != null) _dynamic = group.usesProvider;
    });
  }

  Future<void> _apply(SelectorGroupSelectionAction action) async {
    final apply = widget.onSelectGroupMember;
    if (_busy || _reading || apply == null) return;
    final verifyLive = _liveGroup != null;
    setState(() {
      _busy = true;
      _failed = false;
      _confirmed = null;
    });
    RuntimeConfigView? runtime;
    try {
      runtime = await apply(action, closeExistingConnections: _closeExisting);
    } catch (_) {
      // Preserve the last confirmed selection when readback is unavailable.
    }
    if (!mounted) return;
    final live = runtime != null && verifyLive ? await _read() : null;
    if (!mounted) return;
    final confirmed = runtime != null &&
        (!verifyLive ||
            live != null &&
                switch (action) {
                  SelectGroupMemberAction(:final memberName) =>
                    live.now == memberName,
                  ResetGroupSelectionAction() =>
                    live.now == live.defaultSelected ||
                        live.now == live.effectiveDefault,
                  _ => false,
                });
    setState(() {
      _busy = false;
      _failed = !confirmed;
      if (runtime != null) {
        _override = runtime.selectorOverrides.selections[widget.group.name];
        if (verifyLive) _liveGroup = live;
      }
      if (confirmed) _confirmed = action;
    });
  }

  @override
  Widget build(BuildContext context) {
    final group = widget.group;
    final live = _liveGroup;
    final members =
        live?.effectiveMembers ?? (_dynamic ? const <String>[] : group.proxies);
    final activeMember = live?.now ?? _selectedMember(group, _override);
    final canChange = widget.onSelectGroupMember != null && members.isNotEmpty;
    String text(String zh, String en) => targetText(context, zh, en);
    final style = Theme.of(context).textTheme;
    final inlineReset = MediaQuery.textScalerOf(context).scale(1) <= 1.3;
    final reset = _override == null || !canChange
        ? null
        : TextButton(
            key: const Key('home-selector-reset'),
            onPressed: _busy || _reading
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
        if (!_dynamic && (!item.ok || item.delayMs >= 0))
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
                        if (_dynamic)
                          Padding(
                            padding: const EdgeInsets.only(bottom: 8),
                            child: Align(
                              alignment: AlignmentDirectional.centerStart,
                              child: _dynamicPill(context),
                            ),
                          ),
                        if (members.isEmpty)
                          Padding(
                            padding: const EdgeInsets.only(bottom: 8),
                            child: Row(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                const Icon(Icons.info_outline,
                                    size: 17, color: NetPilotTheme.graphMuted),
                                const SizedBox(width: 8),
                                Expanded(
                                    child: Text(
                                  widget.onSelectGroupMember == null
                                      ? text(
                                          '该策略组依赖订阅集或动态筛选，连接 VPN 后可查看并切换实时节点。',
                                          'This group resolves nodes dynamically; connect VPN to inspect and switch live members.')
                                      : _reading
                                          ? text('正在读取实时节点…',
                                              'Reading live members…')
                                          : text('暂时无法读取实时节点。',
                                              'Live members are temporarily unavailable.'),
                                  style: style.bodySmall?.copyWith(
                                      color: NetPilotTheme.graphMuted),
                                )),
                              ],
                            ),
                          ),
                        if (members.isEmpty &&
                            widget.readLiveGroup != null &&
                            !_reading)
                          Align(
                            alignment: AlignmentDirectional.centerStart,
                            child: TextButton(
                              onPressed: _refresh,
                              child: Text(text('重试', 'Retry')),
                            ),
                          ),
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
                    itemCount: members.length,
                    itemBuilder: (context, index) {
                      final member = members[index];
                      final active = member == activeMember;
                      final nativeDelay = live?.memberLatencyMs[member];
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
                                onTap: _busy || _reading || !canChange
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
                                            nativeDelay != null ||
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
                                              if (nativeDelay != null)
                                                HomeProbeLatencyPill.native(
                                                    delayMs: nativeDelay)
                                              else if (measurements[member]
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
            if (canChange) const SizedBox(height: 4),
            if (canChange)
              ExperienceSection(
                child: SwitchListTile(
                  key: const Key('home-selector-close-existing'),
                  title: Text(
                      text('同时断开该组旧连接',
                          'Close existing connections in this group'),
                      style: style.titleSmall),
                  value: _closeExisting,
                  onChanged: _busy || _reading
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
