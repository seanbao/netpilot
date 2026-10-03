import 'dart:async';

import 'package:flutter/material.dart';

import '../activity/target_evidence_presentation.dart';
import '../app/netpilot_theme.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
import '../design/netpilot_haptics.dart';
import 'home_network_inspector.dart';
import 'home_selector_selection_result.dart';

typedef HomeSelectorSnapshot = ({
  bool canSwitch,
  bool liveSelectionCurrent,
  bool groupProbeCurrent,
  LiveSelectorGroupView? liveGroup,
  SelectorGroupOverridesView overrides,
});

({String? member, String label}) _memberSelection(BuildContext context,
    ProxyGroupView group, String? saved, LiveSelectorGroupView? live,
    {bool current = true}) {
  if (current && live != null && live.now.isNotEmpty) {
    return (
      member: live.now,
      label: targetText(context, '当前成员', 'Current member')
    );
  }
  if (saved != null && saved.isNotEmpty) {
    return (
      member: saved,
      label: targetText(context, '已保存选择', 'Saved selection')
    );
  }
  final configured = current && live != null && live.defaultSelected.isNotEmpty
      ? live.defaultSelected
      : group.defaultSelected;
  if (configured != null && configured.isNotEmpty) {
    return (
      member: configured,
      label: targetText(context, '配置默认', 'Profile default')
    );
  }
  return (
    member: null,
    label: targetText(context, '当前成员尚未读取',
        current ? 'Live member not yet read' : 'Current member unread')
  );
}

Widget _dynamicPill(BuildContext context) => ExperienceStatusPill(
      label: targetText(context, '动态组', 'Dynamic'),
      tone: ExperienceTone.neutral,
    );

class HomeStoppedSelectorGroup extends StatelessWidget {
  const HomeStoppedSelectorGroup(
      {super.key, required this.group, this.overrides});

  final ProxyGroupView group;
  final SelectorGroupOverridesView? overrides;

  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.only(top: 8),
        child: ExperienceSection(
          child: Padding(
            padding: const EdgeInsets.all(10),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(group.name, style: Theme.of(context).textTheme.titleSmall),
                HomeSelectorGroupControl(
                  group: group,
                  readOnly: true,
                  manualSelection: overrides?.selections[group.name],
                  onSwitch: () => showSelectorGroupSheet(
                    context,
                    group: group,
                    overrides: overrides ?? SelectorGroupOverridesView.empty,
                  ),
                ),
              ],
            ),
          ),
        ),
      );
}

class HomeSelectorGroupControl extends StatelessWidget {
  const HomeSelectorGroupControl({
    super.key,
    required this.group,
    required this.manualSelection,
    this.liveGroup,
    this.liveSelectionCurrent = true,
    this.readOnly = false,
    this.onSwitch,
  });

  final ProxyGroupView group;
  final String? manualSelection;
  final LiveSelectorGroupView? liveGroup;
  final bool liveSelectionCurrent, readOnly;
  final VoidCallback? onSwitch;

  @override
  Widget build(BuildContext context) {
    final source = _memberSelection(context, group, manualSelection, liveGroup,
        current: liveSelectionCurrent);
    final usesProvider = liveGroup?.usesProvider ?? group.proxies.isEmpty;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 4,
          runSpacing: 2,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text(source.label, style: Theme.of(context).textTheme.labelSmall),
            if (source.member case final member?)
              Text(member,
                  style: Theme.of(context)
                      .textTheme
                      .labelMedium
                      ?.copyWith(color: NetPilotTheme.brandDeep)),
          ],
        ),
        if (!liveSelectionCurrent && source.member != null)
          Text(targetText(context, '当前成员尚未读取', 'Current member unread'),
              style: Theme.of(context).textTheme.labelSmall),
        if (usesProvider || manualSelection != null || onSwitch != null)
          Wrap(
            spacing: 6,
            runSpacing: 4,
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
                    minimumSize: const Size(48, 28),
                    visualDensity: VisualDensity.standard,
                    padding:
                        const EdgeInsets.symmetric(horizontal: 10, vertical: 3),
                    shape: const StadiumBorder(),
                    tapTargetSize: MaterialTapTargetSize.padded,
                    textStyle: Theme.of(context).textTheme.labelMedium,
                  ),
                  child: Text(readOnly
                      ? targetText(context, '查看', 'Inspect')
                      : targetText(context, '切换', 'Switch')),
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
  Future<LiveSelectorGroupsView?> Function({required bool force})?
      readLiveSelectors,
  Listenable? selectionChanges,
  HomeSelectorSnapshot Function()? currentSelection,
  PathProbeResultView? probeSession,
  Future<bool>? savedGrant,
}) {
  return HomeSelectorMemberPicker(
    group: group,
    overrides: overrides,
    onSelectGroupMember: onSelectGroupMember,
    liveGroup: liveGroup,
    readLiveSelectors: readLiveSelectors,
    selectionChanges: selectionChanges,
    currentSelection: currentSelection,
    probeSession: probeSession,
    savedGrant: savedGrant,
  ).show(context);
}

class HomeSelectorMemberPicker extends StatefulWidget {
  const HomeSelectorMemberPicker({
    super.key,
    required this.group,
    required this.overrides,
    this.onSelectGroupMember,
    this.liveGroup,
    this.readLiveSelectors,
    this.selectionChanges,
    this.currentSelection,
    this.probeSession,
    this.savedGrant,
    this.onBack,
  });

  Future<void> show(BuildContext context) {
    savedGrant?.ignore();
    return showHomeNetworkInspectionSheet<void>(context,
        constraints: const BoxConstraints(maxWidth: 560), builder: (_) => this);
  }

  final VoidCallback? onBack;
  final ProxyGroupView group;
  final SelectorGroupOverridesView overrides;
  final HomeSelectorSelectionAction? onSelectGroupMember;
  final LiveSelectorGroupView? liveGroup;
  final Future<LiveSelectorGroupsView?> Function({required bool force})?
      readLiveSelectors;
  final Listenable? selectionChanges;
  final HomeSelectorSnapshot Function()? currentSelection;
  final PathProbeResultView? probeSession;
  final Future<bool>? savedGrant;

  @override
  State<HomeSelectorMemberPicker> createState() => _SelectorGroupSheetState();
}

class _SelectorGroupSheetState extends State<HomeSelectorMemberPicker> {
  late SelectorGroupOverridesView _overrides = widget.overrides;
  late LiveSelectorGroupView? _liveGroup = widget.liveGroup;
  bool _reading = false;
  int _readGeneration = 0;
  bool _closeExisting = false;
  bool _busy = false;
  bool _groupProbeInvalidated = false;
  bool _liveUnconfirmed = false;

  HomeSelectorSelectionStatus? _outcome;
  SelectorGroupSelectionAction? _confirmed;

  @override
  void initState() {
    super.initState();
    _refresh();
  }

  Future<LiveSelectorGroupsView?> _read({required bool force}) async {
    try {
      return await widget.readLiveSelectors?.call(force: force);
    } catch (_) {
      return null;
    }
  }

  Future<void> _refresh({bool force = false}) async {
    if (widget.readLiveSelectors == null || _reading || _busy) return;
    final generation = ++_readGeneration;
    setState(() => _reading = true);
    final snapshot = await _read(force: force);
    if (!mounted || generation != _readGeneration) return;
    setState(() {
      _reading = false;
      if (snapshot != null && widget.currentSelection == null) {
        _liveGroup = snapshot.groups[widget.group.name];
        _liveUnconfirmed = _confirmed != null &&
            !selectorReadbackMatches(_liveGroup, _confirmed!);
      }
    });
  }

  Future<void> _apply(SelectorGroupSelectionAction action) async {
    final apply = widget.onSelectGroupMember;
    final selection = widget.currentSelection?.call();
    if (_busy || apply == null || selection?.canSwitch == false) {
      return;
    }
    setState(() {
      _busy = true;
      _outcome = null;
    });
    HomeSelectorSelectionResult result;
    try {
      result = await apply(action, closeExistingConnections: _closeExisting);
    } catch (_) {
      result =
          const HomeSelectorSelectionResult(HomeSelectorSelectionStatus.failed);
    }
    if (!mounted) return;
    final snapshot = result.liveReadback;
    final live = snapshot?.groups[widget.group.name];
    final confirmed = result.status == HomeSelectorSelectionStatus.confirmed ||
        result.committedOverrides != null;
    setState(() {
      _busy = false;
      _outcome = result.committedOverrides != null
          ? HomeSelectorSelectionStatus.confirmed
          : result.status;
      if (result.committed) {
        _readGeneration++;
        _reading = false;
        _groupProbeInvalidated = true;
      }
      _overrides = result.runtimeConfig?.selectorOverrides ??
          result.committedOverrides ??
          _overrides;
      if (snapshot != null && widget.currentSelection == null) {
        _liveGroup = live;
      }
      if (confirmed) {
        _liveUnconfirmed = !selectorReadbackMatches(live, action);
        _confirmed = action;
      } else if (result.committed) {
        _liveUnconfirmed = live == null;
        _confirmed = null;
      }
    });
    if (confirmed && action is SelectGroupMemberAction && !_liveUnconfirmed) {
      unawaited(const NetPilotHaptics().selectionClick());
    }
  }

  @override
  Widget build(BuildContext context) => switch (widget.selectionChanges) {
        final changes? => ListenableBuilder(
            listenable: changes, builder: (context, _) => _body(context)),
        null => _body(context),
      };

  Widget _body(BuildContext context) {
    final group = widget.group;
    final selection = widget.currentSelection?.call();
    final live = selection == null ? _liveGroup : selection.liveGroup;
    final dynamic = live?.usesProvider ?? group.proxies.isEmpty;
    final overrides = selection?.overrides ?? _overrides;
    final override = overrides.selections[group.name];
    final effective = live?.effectiveMembers ?? group.proxies;
    // OP167 can return a bounded inventory with the current member beyond it.
    final members =
        live != null && live.now.isNotEmpty && !effective.contains(live.now)
            ? [live.now, ...effective]
            : effective;
    final liveStale =
        selection == null ? _liveUnconfirmed : !selection.liveSelectionCurrent;
    final source =
        _memberSelection(context, group, override, live, current: !liveStale);
    final scopeAvailable = selection?.canSwitch != false;
    final canChange = scopeAvailable &&
        widget.onSelectGroupMember != null &&
        members.isNotEmpty;
    String text(String zh, String en) => targetText(context, zh, en);
    final style = Theme.of(context).textTheme;
    final inlineReset =
        (widget.onBack == null || MediaQuery.sizeOf(context).width >= 480) &&
            MediaQuery.textScalerOf(context).scale(1) <= 1.3;
    final reset = override == null || !canChange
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
        if ((!item.ok || item.delayMs >= 0) &&
            (item.path.type != 'proxy_group' ||
                !_groupProbeInvalidated &&
                    selection?.groupProbeCurrent != false &&
                    overrides.controlRevision ==
                        widget.overrides.controlRevision) &&
            (!dynamic ||
                item.path.type == 'direct' ||
                group.proxies.contains(item.path.name)))
          (item.path.type == 'direct' ? 'DIRECT' : item.path.name): item,
    };
    final liveUnconfirmed = _confirmed != null && liveStale;
    final status = !scopeAvailable
        ? null
        : _busy
            ? text('正在切换策略组…', 'Updating selector group…')
            : switch (_outcome) {
                HomeSelectorSelectionStatus.busy =>
                  text('正在执行其他操作，请稍候', 'Another operation is in progress'),
                HomeSelectorSelectionStatus.conflict =>
                  text('策略组选择已变化，请重试', 'The selector changed. Try again.'),
                HomeSelectorSelectionStatus.failed => text('未能确认切换，请重试',
                    'Could not confirm the selection. Try again.'),
                _ when liveUnconfirmed => text('选择已保存，实时切换待确认',
                    'Selection saved. Live switch unconfirmed.'),
                _ => switch (_confirmed) {
                    SelectGroupMemberAction(:final memberName) => text(
                        '已切换至 $memberName · 作用于新连接',
                        'Switched to $memberName · Applies to new connections'),
                    ResetGroupSelectionAction() => text('已恢复默认 · 作用于新连接',
                        'Default restored · Applies to new connections'),
                    _ => null,
                  },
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
                          onBack: widget.onBack,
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
                        if (dynamic)
                          Padding(
                            padding: const EdgeInsets.only(bottom: 8),
                            child: Align(
                              alignment: AlignmentDirectional.centerStart,
                              child: _dynamicPill(context),
                            ),
                          ),
                        if (!scopeAvailable)
                          Text(text('VPN 会话暂不可用', 'VPN session unavailable')),
                        if (live != null &&
                            live.defaultSelected.isNotEmpty &&
                            !members.contains(live.defaultSelected))
                          Padding(
                            padding: const EdgeInsets.only(bottom: 8),
                            child: Text(
                              text('配置默认节点 · ${live.defaultSelected}',
                                  'Configured default · ${live.defaultSelected}'),
                              style: style.bodySmall
                                  ?.copyWith(color: NetPilotTheme.graphMuted),
                            ),
                          ),
                        if (liveStale && source.member != null)
                          Text(text('当前成员尚未读取', 'Current member unread')),
                        if (!members.contains(source.member))
                          Padding(
                            padding: const EdgeInsets.only(bottom: 8),
                            child: Text([
                              source.label,
                              if (source.member != null) source.member!
                            ].join(' · ')),
                          ),
                        if (_reading && members.isNotEmpty)
                          Padding(
                            padding: const EdgeInsets.only(bottom: 8),
                            child: LinearProgressIndicator(
                              minHeight: 2,
                              value: ExperienceMotion.inspection(context) ==
                                      Duration.zero
                                  ? .35
                                  : null,
                              semanticsLabel:
                                  text('正在读取实时节点', 'Reading live members'),
                            ),
                          ),
                        if (scopeAvailable && members.isEmpty)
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
                        if ((liveStale || scopeAvailable && members.isEmpty) &&
                            widget.readLiveSelectors != null &&
                            !_reading &&
                            !_busy)
                          Align(
                            alignment: AlignmentDirectional.centerStart,
                            child: TextButton(
                              onPressed: () => _refresh(force: true),
                              child: Text(text('重试读取', 'Retry')),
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
                      final active = member == source.member;
                      final nativeDelay = live?.memberLatencyMs[member];
                      return Padding(
                        padding: const EdgeInsets.only(bottom: 6),
                        child: Semantics(
                          button: true,
                          enabled: !_busy && canChange,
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
                                onTap: _busy || !canChange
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
                                                  label: source.label,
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
                          color:
                              _outcome == HomeSelectorSelectionStatus.failed ||
                                      _outcome ==
                                          HomeSelectorSelectionStatus.conflict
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
