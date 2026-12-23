import 'dart:async';

import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../activity/target_evidence_presentation.dart';
import '../app/netpilot_theme.dart';
import '../bridge/models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../design/netpilot_haptics.dart';
import 'home_network_inspector.dart';
import 'home_selector_selection_result.dart';
import 'home_selector_probe_history.dart';

typedef HomeSelectorSnapshot = ({
  bool canSwitch,
  bool liveSelectionCurrent,
  bool groupProbeCurrent,
  (String, BigInt)? liveRevision,
  LiveSelectorGroupView? liveGroup,
  SelectorGroupOverridesView overrides,
});

typedef HomeSelectorGroupProbe = Future<PathProbeResultView?> Function();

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
  HomeSelectorGroupProbe? onProbeGroup,
  SelectorProbeBatches? Function()? recentProbes,
  DateTime Function()? now,
  Map<String, String> memberTypes = const {},
  NetPilotHaptics haptics = const NetPilotHaptics(),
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
    onProbeGroup: onProbeGroup,
    recentProbes: recentProbes,
    now: now,
    memberTypes: memberTypes,
    haptics: haptics,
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
    this.onProbeGroup,
    this.recentProbes,
    this.now,
    this.memberTypes = const {},
    this.haptics = const NetPilotHaptics(),
    this.onBack,
  });

  Future<void> show(BuildContext context) {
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
  final HomeSelectorGroupProbe? onProbeGroup;
  final SelectorProbeBatches? Function()? recentProbes;
  final DateTime Function()? now;
  final Map<String, String> memberTypes;
  final NetPilotHaptics haptics;

  @override
  State<HomeSelectorMemberPicker> createState() => _SelectorGroupSheetState();
}

class _SelectorGroupSheetState extends State<HomeSelectorMemberPicker> {
  final _search = TextEditingController();
  // A refreshed member inventory can change the viewport type while editing.
  final _searchFieldKey = GlobalKey();
  late SelectorGroupOverridesView _overrides = widget.overrides;
  late LiveSelectorGroupView? _liveGroup = widget.liveGroup;
  bool _reading = false;
  int _readGeneration = 0;
  bool _closeExisting = false;
  bool _busy = false;
  bool _groupProbeInvalidated = false;
  bool _liveUnconfirmed = false;
  bool _probing = false;
  bool _probeFailed = false;
  bool _fastestFirst = false;
  bool _reachableOnly = false;
  SelectorProbeBatches? _localBatches;
  bool _unconfirmedBatch = false;
  bool _readFailed = false;
  Timer? _ageTimer;
  SelectorProbeBatch? _timedBatch;
  String? _pendingMember, _lastLiveMember;
  DateTime get _now => widget.now?.call() ?? DateTime.now();
  (BigInt, (String, BigInt)?)? _probeRevision;

  HomeSelectorSelectionStatus? _outcome;
  SelectorGroupSelectionAction? _confirmed;

  @override
  void initState() {
    super.initState();
    _refresh(force: widget.recentProbes?.call() != null);
  }

  @override
  void dispose() {
    _ageTimer?.cancel();
    _search.dispose();
    super.dispose();
  }

  void _clearSearch() => setState(_search.clear);

  SelectorProbeBatches? _batches(HomeSelectorSnapshot? selection) {
    if (selection?.canSwitch == false) return null;
    if (widget.recentProbes case final remembered?) {
      final batches = remembered();
      if (batches != null || !_unconfirmedBatch) return batches;
    }
    return _probeRevision ==
            (
              (selection?.overrides ?? _overrides).controlRevision,
              selection?.liveRevision
            )
        ? _localBatches
        : null;
  }

  void _updateAgeTimer(SelectorProbeBatch? batch) {
    if (identical(batch, _timedBatch) && _ageTimer?.isActive == true) return;
    _ageTimer?.cancel();
    _timedBatch = batch;
    if (batch == null) return;
    final age = _now.difference(batch.measuredAt);
    final nextMinute = Duration(minutes: age.inMinutes + 1) - age;
    _ageTimer = Timer(nextMinute, () {
      if (!mounted) return;
      setState(() {});
      // Refresh the local roster and network along with its visible age. This
      // read never probes members. Pick fastest also rechecks at the tap.
      if (widget.recentProbes != null &&
          ModalRoute.isCurrentOf(context) == true &&
          WidgetsBinding.instance.lifecycleState == AppLifecycleState.resumed &&
          !_probing) {
        unawaited(_refresh(force: true));
      }
    });
  }

  Future<void> _probeGroup() async {
    final probe = widget.onProbeGroup;
    final selection = widget.currentSelection?.call();
    if (_probing || _busy || probe == null || selection?.canSwitch == false) {
      return;
    }
    final revision = (
      (selection?.overrides ?? _overrides).controlRevision,
      selection?.liveRevision,
    );
    setState(() {
      _probing = true;
      _probeFailed = false;
    });
    PathProbeResultView? result;
    try {
      result = await probe();
    } catch (_) {
      // Keep the last readings available when the batch cannot be run.
    }
    if (!mounted) return;
    final current = widget.currentSelection?.call();
    final currentRevision = (
      (current?.overrides ?? _overrides).controlRevision,
      current?.liveRevision,
    );
    setState(() {
      _probing = false;
      if (current?.canSwitch == false || currentRevision != revision) {
        return;
      }
      _probeFailed = result == null || result.results.isEmpty;
      if (!_probeFailed) {
        _readFailed = false;
        _unconfirmedBatch =
            widget.recentProbes != null && widget.recentProbes!.call() == null;
        _localBatches = widget.recentProbes == null || _unconfirmedBatch
            ? (
                latest: SelectorProbeBatch(result!, _now),
                previous: !_unconfirmedBatch && _probeRevision == revision
                    ? _localBatches?.latest
                    : null
              )
            : null;
        _probeRevision = revision;
      }
    });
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
      _readFailed = snapshot == null;
      if (snapshot != null && widget.currentSelection == null) {
        _liveGroup = snapshot.groups[widget.group.name];
        _liveUnconfirmed = _confirmed != null &&
            !selectorReadbackMatches(_liveGroup, _confirmed!);
      }
    });
  }

  Future<void> _apply(SelectorGroupSelectionAction action,
      {SelectorProbeBatch? measured}) async {
    final apply = widget.onSelectGroupMember;
    final selection = widget.currentSelection?.call();
    if (_busy || _probing || apply == null || selection?.canSwitch == false) {
      return;
    }
    setState(() {
      _busy = true;
      _pendingMember =
          action is SelectGroupMemberAction ? action.memberName : null;
      final live = selection == null ? _liveGroup : selection.liveGroup;
      if (selection?.liveSelectionCurrent != false &&
          !_liveUnconfirmed &&
          live != null &&
          live.now.isNotEmpty) {
        _lastLiveMember = live.now;
      }
      _outcome = null;
    });
    HomeSelectorSelectionResult result;
    try {
      final verified = measured == null ||
          widget.readLiveSelectors == null ||
          await _read(force: true) != null;
      if (!mounted) return;
      if (measured != null &&
          (!verified ||
              !measured.isFresh(_now) ||
              !identical(_batches(widget.currentSelection?.call())?.latest,
                  measured))) {
        result = const HomeSelectorSelectionResult(
            HomeSelectorSelectionStatus.conflict);
      } else {
        result = await apply(action, closeExistingConnections: _closeExisting);
      }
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
      _pendingMember = null;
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
        if (!_liveUnconfirmed) _lastLiveMember = live!.now;
        _confirmed = action;
      } else if (result.committed) {
        _liveUnconfirmed = live == null;
        _confirmed = null;
      }
    });
    if (confirmed && action is SelectGroupMemberAction && !_liveUnconfirmed) {
      unawaited(widget.haptics.selectionClick());
    }
  }

  @override
  Widget build(BuildContext context) => switch (widget.selectionChanges) {
        final changes? => ListenableBuilder(
            listenable: changes, builder: (context, _) => _body(context)),
        null => _body(context),
      };

  Widget _preference(BuildContext context, String? saved, Widget? reset,
      {required bool compact}) {
    String text(String zh, String en) => targetText(context, zh, en);
    final style = Theme.of(context).textTheme;
    return DecoratedBox(
      key: const Key('home-selector-preference'),
      decoration: const BoxDecoration(
        gradient: LinearGradient(
            colors: [NetPilotTheme.graphBlue, NetPilotTheme.graphDeep]),
      ),
      child: Padding(
        padding: const EdgeInsetsDirectional.fromSTEB(12, 0, 8, 0),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(children: [
              const Icon(Icons.alt_route_rounded,
                  size: 17, color: NetPilotTheme.navigation),
              const SizedBox(width: 8),
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.symmetric(vertical: 8),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      if (!compact)
                        Text(
                          saved == null
                              ? text('跟随配置', 'Profile default')
                              : text('本组默认 · $saved', 'Group default · $saved'),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: style.titleSmall
                              ?.copyWith(color: NetPilotTheme.brandDeep),
                        ),
                      if (!compact) const SizedBox(height: 2),
                      Text(
                        compact
                            ? text('重连保留选择，选路授权不变',
                                'Kept on reconnect. Permissions unchanged.')
                            : saved == null
                                ? text('点选设为本组默认成员，重连保留。',
                                    'Choose a group default to keep across reconnects.')
                                : text('对新连接生效，重连保留。',
                                    'Applies to new connections across reconnects.'),
                        style: style.bodySmall
                            ?.copyWith(color: NetPilotTheme.graphMuted),
                      ),
                    ],
                  ),
                ),
              ),
              if (reset != null) reset,
            ]),
            // Group, rule (including MATCH) and target permissions can all
            // apply. A saved group record alone cannot tell us which is live.
            if (!compact)
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Row(children: [
                  const Icon(Icons.auto_awesome_rounded,
                      size: 16, color: NetPilotTheme.selectedRoute),
                  const SizedBox(width: 9),
                  Expanded(
                    child: Text(
                      text('智能选路仍可在原授权范围内改选。',
                          'Smart routing can still choose another route where authorized.'),
                      style: style.bodySmall
                          ?.copyWith(color: NetPilotTheme.selectedRoute),
                    ),
                  ),
                ]),
              ),
          ],
        ),
      ),
    );
  }

  Widget _body(BuildContext context) {
    final group = widget.group;
    final selection = widget.currentSelection?.call();
    final live = selection == null ? _liveGroup : selection.liveGroup;
    final dynamic = live?.usesProvider ?? group.proxies.isEmpty;
    final overrides = selection?.overrides ?? _overrides;
    final override = overrides.selections[group.name];
    final effective = live?.effectiveMembers ?? group.proxies;
    final bounded = live != null && effective.length >= 512;
    final missingInventory = live == null && selection?.liveRevision != null;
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
    final busy = _busy || _probing;
    final canProbe = scopeAvailable && widget.onProbeGroup != null;
    final showSearch = members.length >= 6 || _search.text.isNotEmpty;
    // A compact read-only picker stays useful to callers with just a few rows.
    final showTools = showSearch || widget.onProbeGroup != null;
    String text(String zh, String en) => targetText(context, zh, en);
    final style = Theme.of(context).textTheme;
    final resetLabel = text('恢复默认', 'Reset default');
    final compactReset = MediaQuery.sizeOf(context).width <
        MediaQuery.textScalerOf(context).scale(240);
    final reset = override == null || !canChange
        ? null
        : TextButton(
            key: const Key('home-selector-reset'),
            style: TextButton.styleFrom(
              minimumSize: const Size(48, 48),
              padding: const EdgeInsets.symmetric(horizontal: 8),
            ),
            onPressed: busy
                ? null
                : () => _apply(
                      SelectorGroupSelectionAction.resetGroup(
                          groupName: group.name),
                    ),
            child: compactReset
                ? Tooltip(
                    message: resetLabel,
                    excludeFromSemantics: true,
                    child:
                        Icon(Icons.restore_rounded, semanticLabel: resetLabel))
                : Text(resetLabel),
          );
    final memberNames = members.toSet();
    String pathName(PathProbeItemView item) =>
        item.path.type == 'direct' ? 'DIRECT' : item.path.name;
    bool validReading(PathProbeItemView item) => !item.ok || item.delayMs >= 0;
    final measurements = <String, PathProbeItemView>{
      for (final item
          in widget.probeSession?.results ?? const <PathProbeItemView>[])
        if (validReading(item) &&
            memberNames.contains(pathName(item)) &&
            (item.path.type != 'proxy_group' ||
                !_groupProbeInvalidated &&
                    selection?.groupProbeCurrent != false &&
                    overrides.controlRevision ==
                        widget.overrides.controlRevision) &&
            (!dynamic ||
                item.path.type == 'direct' ||
                group.proxies.contains(item.path.name)))
          pathName(item): item,
    };
    final batches = _batches(selection);
    final batch = batches?.latest;
    final currentBatch = batch != null;
    final recent = batch?.readings ?? const <String, PathProbeItemView>{};
    _updateAgeTimer(batch);
    final age = batch == null
        ? 0
        : _now.difference(batch.measuredAt).inMinutes.clamp(0, 1 << 31);
    final stale = batch != null && !batch.isFresh(_now);
    final unconfirmed = batch != null && (_readFailed || _unconfirmedBatch);
    final measuredLabel = age == 0
        ? text('刚刚测得', 'Measured just now')
        : text('$age 分钟前测得', 'Measured ${age}m ago');
    final native = liveStale && showTools ? null : live?.memberLatencyMs;
    // Native health history has no timestamp or network identity. After a
    // manual batch is retired it can still be displayed, but cannot select
    // a member without an independently scoped measurement.
    final needsScopedReading =
        !currentBatch && canProbe && widget.recentProbes != null;
    int? nativeDelayFor(String member) =>
        measurements.containsKey(member) ? null : native?[member];
    int? reachableDelay(String member) {
      if (recent[member] case final item?) return item.ok ? item.delayMs : null;
      if (currentBatch || _probeFailed) return null;
      if (nativeDelayFor(member) case final delay?) return delay;
      final item = measurements[member];
      return item?.ok == true ? item!.delayMs : null;
    }

    final hasReadings = recent.isNotEmpty ||
        showTools &&
            (measurements.isNotEmpty ||
                (native?.keys.any(memberNames.contains) ?? false));
    String? fastest;
    int? fastestDelay;
    if (hasReadings && !_probeFailed && !stale && !unconfirmed) {
      for (final member in members) {
        if (needsScopedReading && measurements[member]?.ok != true) continue;
        final delay = reachableDelay(member);
        if (delay != null &&
            (fastestDelay == null ||
                delay < fastestDelay ||
                delay == fastestDelay && member == source.member)) {
          fastest = member;
          fastestDelay = delay;
        }
      }
    }
    final query = _search.text.trim().toLowerCase();
    final keepConfirmed =
        scopeAvailable && (_busy || liveStale) && _lastLiveMember != null;
    final selectedMember = keepConfirmed ? _lastLiveMember : source.member;
    final hideTimeouts = hasReadings && _reachableOnly;
    final noneReachable = hideTimeouts &&
        members.isNotEmpty &&
        !members.any((member) => reachableDelay(member) != null);
    final visibleMembers = [
      for (final (index, member) in members.indexed)
        if ((query.isEmpty ||
                member.toLowerCase().contains(query) ||
                (widget.memberTypes[member]?.toLowerCase().contains(query) ??
                    false)) &&
            (!hideTimeouts ||
                member == selectedMember ||
                reachableDelay(member) != null))
          (index: index, name: member),
    ];
    if (hasReadings && _fastestFirst) {
      visibleMembers.sort((a, b) {
        final aDelay = reachableDelay(a.name);
        final bDelay = reachableDelay(b.name);
        if (aDelay == null && bDelay != null) return 1;
        if (aDelay != null && bDelay == null) return -1;
        final byDelay = (aDelay ?? 0).compareTo(bDelay ?? 0);
        return byDelay != 0 ? byDelay : a.index.compareTo(b.index);
      });
    }
    final confirmed = _confirmed;
    final liveUnconfirmed = confirmed != null && liveStale;
    // The connection-aware sheet already reserves the keyboard inset.
    final keyboardInset = ConnectionControlsScope.maybeOf(context) == null
        ? MediaQuery.viewInsetsOf(context).bottom
        : 0.0;
    final availableHeight = MediaQuery.sizeOf(context).height -
        MediaQuery.viewInsetsOf(context).bottom;
    final compact = availableHeight < 460;
    // Leave room for the filtered roster beneath the speed tools when the
    // keyboard or larger type takes much of the available height.
    final compactPreference = compact ||
        availableHeight < MediaQuery.textScalerOf(context).scale(550);
    final header = HomeNetworkInspectionHeader(
      onBack: widget.onBack,
      icon: Icons.alt_route_rounded,
      title: group.name,
      subtitle: canChange
          ? text('选择默认成员', 'Choose group default')
          : text('策略组成员', 'Group members'),
      closeLabel: text('关闭策略组切换', 'Close selector group'),
      titleMaxLines: compact ? 1 : 2,
    );
    final status = !scopeAvailable
        ? null
        : _busy
            ? text('正在更新默认成员…', 'Updating group default…')
            : switch (_outcome) {
                HomeSelectorSelectionStatus.busy =>
                  text('正在执行其他操作，请稍候', 'Another operation is in progress'),
                HomeSelectorSelectionStatus.conflict =>
                  text('策略组选择已变化，请重试', 'The selector changed. Try again.'),
                HomeSelectorSelectionStatus.failed => text('未能确认切换，请重试',
                    'Could not confirm the selection. Try again.'),
                _ when liveUnconfirmed => text('选择已保存，实时切换待确认',
                    'Selection saved. Live switch unconfirmed.'),
                // A newer live inventory may supersede the choice while this
                // sheet stays open. Don't describe an old member as current.
                _
                    when confirmed != null &&
                        !selectorReadbackMatches(live, confirmed) =>
                  null,
                _ => switch (confirmed) {
                    SelectGroupMemberAction(:final memberName) => text(
                        '新连接默认使用 $memberName',
                        'New connections default to $memberName'),
                    ResetGroupSelectionAction() => text('已恢复默认 · 作用于新连接',
                        'Default restored · Applies to new connections'),
                    _ => null,
                  },
              };

    return SafeArea(
      top: false,
      child: Padding(
        padding: EdgeInsets.fromLTRB(16, 4, 16, 12 + keyboardInset),
        child: SheetListLayout(
          header: compact ? null : header,
          shrinkWrap: members.length <= compactSheetListLimit,
          preferredHeight: ((MediaQuery.sizeOf(context).height -
                      MediaQuery.viewInsetsOf(context).bottom -
                      MediaQuery.paddingOf(context).bottom) *
                  .72)
              .clamp(220.0, 680.0),
          builder: (shrinkWrap) => CustomScrollView(
            keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
            shrinkWrap: shrinkWrap,
            slivers: [
              SliverToBoxAdapter(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (compact) header,
                    const SizedBox(height: 10),
                    if (dynamic)
                      Padding(
                        padding: const EdgeInsets.only(bottom: 8),
                        child: Align(
                          alignment: AlignmentDirectional.centerStart,
                          child: _dynamicPill(context),
                        ),
                      ),
                    ExperienceAnimatedSize(
                        child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                          if (bounded)
                            Text(text(
                                '实时清单展示前 ${effective.length} 个成员。可搜索已加载的成员，整组测速最多覆盖这批成员。',
                                'Showing the first ${effective.length} live members. Search covers loaded members. Group tests cover up to this batch.')),
                          if (missingInventory)
                            Text(text('实时清单未包含此组，当前仅显示配置中的成员。',
                                'This group is absent from the live inventory. Showing configured members.')),
                          if (!scopeAvailable)
                            Text(context
                                        .dependOnInheritedWidgetOfExactType<
                                            AppStringsScope>()
                                        ?.strings
                                        .isDesktop ==
                                    true
                                ? text('当前连接暂不可用', 'Connection unavailable')
                                : text(
                                    'VPN 会话暂不可用', 'VPN session unavailable')),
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
                          if (_reading)
                            ExperienceLoadFeedback(
                                refreshing: members.isNotEmpty,
                                label: members.isNotEmpty
                                    ? text('正在刷新', 'Refreshing')
                                    : text('正在读取实时节点', 'Reading live members')),
                          if (scopeAvailable && members.isEmpty && !_reading)
                            Padding(
                              padding: const EdgeInsets.only(bottom: 8),
                              child: Row(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  const Icon(Icons.info_outline,
                                      size: 17,
                                      color: NetPilotTheme.graphMuted),
                                  const SizedBox(width: 8),
                                  Expanded(
                                      child: Text(
                                    widget.onSelectGroupMember == null
                                        ? text(
                                            '该策略组依赖订阅集或动态筛选，连接 VPN 后可查看并切换实时节点。',
                                            'This group resolves nodes dynamically; connect VPN to inspect and switch live members.')
                                        : text('暂时无法读取实时节点。',
                                            'Live members are temporarily unavailable.'),
                                    style: style.bodySmall?.copyWith(
                                        color: NetPilotTheme.graphMuted),
                                  )),
                                ],
                              ),
                            ),
                          if ((liveStale ||
                                  scopeAvailable && members.isEmpty) &&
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
                        ])),
                    if (showSearch)
                      Padding(
                        key: _searchFieldKey,
                        padding: const EdgeInsets.only(bottom: 8),
                        child: TextField(
                          key: const Key('home-selector-search'),
                          enableIMEPersonalizedLearning: false,
                          autocorrect: false,
                          enableSuggestions: false,
                          controller: _search,
                          onChanged: (_) => setState(() {}),
                          textInputAction: TextInputAction.search,
                          decoration: InputDecoration(
                            labelText: text('搜索成员', 'Search members'),
                            prefixIcon: const Icon(Icons.search),
                            suffixIcon: _search.text.isEmpty
                                ? null
                                : IconButton(
                                    tooltip: text('清空搜索', 'Clear search'),
                                    onPressed: _clearSearch,
                                    icon: const Icon(Icons.close),
                                  ),
                          ),
                        ),
                      ),
                    if (canProbe || hasReadings)
                      Padding(
                        padding: const EdgeInsets.only(bottom: 8),
                        child: Wrap(
                          spacing: 6,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          children: [
                            if (canProbe)
                              OutlinedButton.icon(
                                key: const Key('home-selector-probe'),
                                onPressed: busy || members.isEmpty
                                    ? null
                                    : _probeGroup,
                                icon: const Icon(Icons.speed, size: 18),
                                label: Text(_probing
                                    ? text('测速中…', 'Testing…')
                                    : text('测速', 'Test speed')),
                              ),
                            if (hasReadings)
                              FilledButton.tonal(
                                key: const Key('home-selector-pick-fastest'),
                                onPressed: busy ||
                                        _reading ||
                                        !canChange ||
                                        fastest == null ||
                                        fastest == source.member
                                    ? null
                                    : () => _apply(
                                          SelectorGroupSelectionAction.select(
                                            groupName: group.name,
                                            memberName: fastest!,
                                          ),
                                          measured: batch,
                                        ),
                                child: Text(text('选最快', 'Pick fastest')),
                              ),
                            if (batch != null)
                              ExperienceStatusPill(
                                label: stale
                                    ? text('$measuredLabel · 已过期',
                                        '$measuredLabel · Expired')
                                    : unconfirmed
                                        ? text('$measuredLabel · 待确认',
                                            '$measuredLabel · Unconfirmed')
                                        : measuredLabel,
                                tone: stale || unconfirmed
                                    ? ExperienceTone.caution
                                    : ExperienceTone.neutral,
                              ),
                          ],
                        ),
                      ),
                    ExperienceAnimatedSize(
                        child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                          if (_probing)
                            ExperienceLoadFeedback(
                                refreshing: hasReadings,
                                label: hasReadings
                                    ? text('正在刷新', 'Refreshing')
                                    : text('正在测速', 'Testing speed')),
                          if (canProbe && _probeFailed)
                            Semantics(
                              liveRegion: true,
                              child: Text(text('测速未完成，请重试。',
                                  'Speed test could not finish. Try again.')),
                            ),
                        ])),
                    if (hasReadings)
                      Wrap(
                        spacing: 6,
                        children: [
                          ChoiceChip(
                            label: Text(text('默认顺序', 'Default')),
                            selected: !_fastestFirst,
                            onSelected: (_) =>
                                setState(() => _fastestFirst = false),
                            materialTapTargetSize: MaterialTapTargetSize.padded,
                          ),
                          ChoiceChip(
                            label: Text(text('延迟最快', 'Fastest first')),
                            selected: _fastestFirst,
                            onSelected: (_) =>
                                setState(() => _fastestFirst = true),
                            materialTapTargetSize: MaterialTapTargetSize.padded,
                          ),
                          FilterChip(
                            key: const Key('selector-hide-timeouts'),
                            label: Text(text('仅看可用', 'Reachable only')),
                            selected: _reachableOnly,
                            onSelected: (value) =>
                                setState(() => _reachableOnly = value),
                            materialTapTargetSize: MaterialTapTargetSize.padded,
                          ),
                        ],
                      ),
                    if (noneReachable && query.isEmpty)
                      ExperienceMessage(
                        icon: Icons.wifi_off_rounded,
                        title: text('没有测得可用成员。', 'No reachable members.'),
                        action: TextButton(
                          onPressed: () =>
                              setState(() => _reachableOnly = false),
                          child: Text(text('显示全部节点', 'Show all nodes')),
                        ),
                      )
                    else if (visibleMembers.isEmpty && members.isNotEmpty)
                      ExperienceMessage(
                        icon: Icons.search_off,
                        title: query.isNotEmpty
                            ? bounded || missingInventory
                                ? text('已加载的成员中没有匹配项。',
                                    'No matches in the loaded members.')
                                : text('没有匹配的成员。', 'No matching members.')
                            : text('没有测得可用成员。', 'No reachable members.'),
                        action: query.isEmpty
                            ? null
                            : TextButton(
                                key: const Key('home-selector-clear-search'),
                                onPressed: _clearSearch,
                                child: Text(text('清空搜索', 'Clear search')),
                              ),
                      ),
                  ],
                ),
              ),
              SliverList.builder(
                itemCount: visibleMembers.length,
                itemBuilder: (context, index) {
                  final member = visibleMembers[index].name;
                  final pending = scopeAvailable && member == _pendingMember;
                  final active = keepConfirmed
                      ? member == _lastLiveMember
                      : !liveUnconfirmed && member == source.member;
                  // Avoid a redundant write for a verified preference. A live
                  // default can still be saved and stale switches retried.
                  final alreadyApplied =
                      !liveStale && override == member && live?.now == member;
                  final enabled =
                      !busy && canChange && (!alreadyApplied || _closeExisting);
                  final latest = recent[member];
                  final previous = batches?.previous?.readings[member];
                  final delta = latest?.ok == true && previous?.ok == true
                      ? latest!.delayMs - previous!.delayMs
                      : null;
                  final nativeDelay =
                      currentBatch ? null : nativeDelayFor(member);
                  final measurement =
                      currentBatch ? null : measurements[member];
                  final latency = latest != null
                      ? HomeProbeLatencyPill(
                          measurement: latest,
                          selectorColors: showTools,
                          delta: delta)
                      : nativeDelay != null
                          ? HomeProbeLatencyPill.native(
                              delayMs: nativeDelay, selectorColors: showTools)
                          : measurement != null
                              ? HomeProbeLatencyPill(
                                  measurement: measurement,
                                  selectorColors: showTools)
                              : null;
                  return Padding(
                    padding: const EdgeInsets.only(bottom: 6),
                    child: Semantics(
                      button: true,
                      enabled: enabled,
                      selected: active,
                      child: ExperienceTactile(
                        child: Material(
                          color: active
                              ? NetPilotTheme.graphBlue
                              : NetPilotTheme.surfaceCard,
                          shape: RoundedRectangleBorder(
                            borderRadius:
                                BorderRadius.circular(NetPilotRadii.card),
                            side: BorderSide(
                                color: active
                                    ? const Color(0xff8fbaff)
                                    : NetPilotTheme.graphBorder),
                          ),
                          clipBehavior: Clip.antiAlias,
                          child: InkWell(
                            key: ValueKey('home-selector-member:$member'),
                            onTap: !enabled
                                ? null
                                : () => _apply(
                                    SelectorGroupSelectionAction.select(
                                        groupName: group.name,
                                        memberName: member)),
                            child: ConstrainedBox(
                              constraints: const BoxConstraints(
                                  minHeight: NetPilotLayout.minimumTouchTarget),
                              child: Padding(
                                padding: const EdgeInsets.symmetric(
                                    horizontal: 12, vertical: 9),
                                child: Wrap(
                                  alignment: WrapAlignment.spaceBetween,
                                  crossAxisAlignment: WrapCrossAlignment.center,
                                  spacing: 12,
                                  runSpacing: 5,
                                  children: [
                                    Row(
                                        mainAxisSize: MainAxisSize.min,
                                        children: [
                                          Icon(
                                              active
                                                  ? Icons
                                                      .radio_button_checked_rounded
                                                  : Icons
                                                      .radio_button_off_rounded,
                                              size: 18,
                                              color: active
                                                  ? NetPilotTheme.navigation
                                                  : const Color(0xff8398b3)),
                                          const SizedBox(width: 10),
                                          Flexible(
                                              child: Text(member,
                                                  style: style.titleSmall
                                                      ?.copyWith(
                                                          color: active
                                                              ? NetPilotTheme
                                                                  .navigation
                                                              : NetPilotTheme
                                                                  .graphInk))),
                                        ]),
                                    if (active ||
                                        pending ||
                                        member == source.member ||
                                        latency != null)
                                      Wrap(
                                        crossAxisAlignment:
                                            WrapCrossAlignment.center,
                                        spacing: 6,
                                        runSpacing: 4,
                                        children: [
                                          if (active)
                                            ExperienceStatusPill(
                                              label: keepConfirmed && liveStale
                                                  ? text(
                                                      '上次确认', 'Last confirmed')
                                                  : source.label,
                                              icon: Icons.check_rounded,
                                              tone: ExperienceTone.action,
                                            ),
                                          if (!active &&
                                              member == source.member &&
                                              liveStale)
                                            ExperienceStatusPill(
                                                label: source.label),
                                          if (pending)
                                            Semantics(
                                                liveRegion: true,
                                                child: ExperienceStatusPill(
                                                    label: text(
                                                        '切换中…', 'Switching…'))),
                                          if (latency != null) latency,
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
          footer: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (canChange) const SizedBox(height: 4),
              if (canChange)
                ExperienceSection(
                  child: Column(children: [
                    _preference(context, override, reset,
                        compact: compactPreference),
                    SwitchListTile(
                      key: const Key('home-selector-close-existing'),
                      title: Text(
                          text('同时断开该组旧连接',
                              'Close existing connections in this group'),
                          style: style.titleSmall),
                      value: _closeExisting,
                      onChanged: busy
                          ? null
                          : (value) => setState(() => _closeExisting = value),
                      contentPadding:
                          const EdgeInsetsDirectional.only(start: 12, end: 8),
                      dense: true,
                    ),
                  ]),
                ),
              ExperienceAnimatedSize(
                  child: status == null
                      ? const SizedBox.shrink()
                      : Padding(
                          padding: const EdgeInsetsDirectional.only(
                              start: 4, top: 8),
                          child: Semantics(
                            liveRegion: true,
                            child: Text(status,
                                maxLines: 3,
                                overflow: TextOverflow.ellipsis,
                                style: style.bodySmall?.copyWith(
                                    color: _outcome ==
                                                HomeSelectorSelectionStatus
                                                    .failed ||
                                            _outcome ==
                                                HomeSelectorSelectionStatus
                                                    .conflict
                                        ? NetPilotTheme.problem
                                        : NetPilotTheme.graphMuted)),
                          ),
                        )),
            ],
          ),
        ),
      ),
    );
  }
}
