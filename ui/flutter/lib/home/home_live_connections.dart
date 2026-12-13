import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import '../activity/access_path_map.dart';
import '../activity/target_evidence_presentation.dart';
import '../app/netpilot_theme.dart';
import '../app_scope/app_launcher_icon.dart';
import '../app_strings.dart';
import '../bridge/live_connection_telemetry.dart';
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../design/experience_components.dart';
import '../diagnostics/value_formatters.dart';
import '../platform/desktop/desktop_proxy_tile.dart';
import '../rules/routing_grant_status.dart';
import 'fastest_route_insights_card.dart';
import 'home_network_inspector.dart';
import 'home_network_scene.dart';
import 'home_selector_group_sheet.dart';
import 'home_session_routing_wins.dart';
import 'throughput_sparkline.dart';

enum _ConnectionFilter { all, rerouted, attention }

Future<bool> confirmCloseAllLiveConnections(BuildContext context,
    Future<LiveConnectionsCloseResult> Function() close) async {
  final zh = context.t.isZh;
  final messenger = ScaffoldMessenger.of(context);
  final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
            title: Text(zh ? '断开当前全部活跃连接？' : 'Close all active connections?'),
            actions: [
              TextButton(
                  onPressed: () => Navigator.pop(context, false),
                  child: Text(zh ? '取消' : 'Cancel')),
              FilledButton(
                  onPressed: () => Navigator.pop(context, true),
                  child: Text(zh ? '全部断开' : 'Close all')),
            ],
          ));
  if (confirmed != true || !context.mounted) return false;
  var result = LiveConnectionsCloseResult.error;
  try {
    result = await close();
  } catch (_) {
    // A missing transport receipt cannot confirm that the connections closed.
  }
  if (messenger.mounted) {
    messenger
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(
          content: Text(switch (result) {
        LiveConnectionsCloseResult.closed =>
          zh ? '已断开当前活跃连接' : 'Closed active connections',
        LiveConnectionsCloseResult.partial =>
          zh ? '未能确认全部连接已断开' : 'Could not confirm that all connections closed.',
        LiveConnectionsCloseResult.error =>
          zh ? '未能断开活跃连接' : 'Could not close active connections',
      })));
  }
  return result == LiveConnectionsCloseResult.closed;
}

bool _rerouted(HomeNetworkConnection line) =>
    line.observation.routeSource == RuntimeRouteSource.netpilot;

bool _attention(HomeNetworkConnection line, HomeNetworkScene scene) =>
    scene.unresolvedSuspects.contains(line.id) ||
    line.transfer?.recentDownloadRateDropped == true;

class _LiveConnectionProjection {
  _LiveConnectionProjection(HomeNetworkScene scene, String missingExit)
      : lines = List.of(scene.connections)
          ..sort((a, b) =>
              b.observation.lastEventAt.compareTo(a.observation.lastEventAt)),
        byId = {for (final node in scene.nodes) node.id: node} {
    for (final line in lines) {
      distinct.putIfAbsent(line.target, () => line);
      final isRerouted = _rerouted(line);
      final needsAttention = _attention(line, scene);
      if (isRerouted) {
        rerouted.add(line);
      }
      if (needsAttention) attention.add(line);
      // Recency can rotate the visible paths without changing any exit.
      topology.add((
        destination: targetEndpoint(line.target),
        relay: line.hops.lastOrNull,
        rerouted: isRerouted,
        problematic: needsAttention,
      ));
      hasError |= scene.unresolvedSuspects.contains(line.id);
      hasUnknownSource |=
          line.observation.routeSource == RuntimeRouteSource.unknown;
      hasYamlTransfer |=
          line.observation.routeSource == RuntimeRouteSource.yaml &&
              line.observation.downloadBytes > 0;
      for (final node in line.nodeIds) {
        final stats = nodeStats.putIfAbsent(node, _NodeStats.new);
        if (line.observation.active) {
          stats.active++;
          stats.hasError |= scene.unresolvedSuspects.contains(line.id);
          stats.attention |= needsAttention;
          stats.rerouted |= isRerouted;
        }
      }
      if (line.observation.active) {
        active++;
        activeUpload += line.observation.uploadBytes;
        activeDownload += line.observation.downloadBytes;
        activeByExit.update(
            line.hops.lastOrNull ?? missingExit, (count) => count + 1,
            ifAbsent: () => 1);
      }
    }

    int compareNodes(HomeNetworkNode a, HomeNetworkNode b) {
      final selectors = compareHomeSelectorPriority(a, b);
      if (selectors != 0) return selectors;
      final count = (nodeStats[b.id]?.active ?? 0)
          .compareTo(nodeStats[a.id]?.active ?? 0);
      if (count != 0) return count;
      final name = a.name.compareTo(b.name);
      return name != 0 ? name : a.kind.index.compareTo(b.kind.index);
    }

    // Select the six leading nodes in one pass.
    const limit = 6;
    for (final node in scene.nodes) {
      if (nodes.length == limit && compareNodes(node, nodes.last) >= 0) {
        continue;
      }
      final index = nodes.indexWhere((other) => compareNodes(node, other) < 0);
      nodes.insert(index < 0 ? nodes.length : index, node);
      if (nodes.length > limit) nodes.removeLast();
    }
  }

  final List<HomeNetworkConnection> lines;
  final Map<String, HomeNetworkNode> byId;
  final nodeStats = <String, _NodeStats>{};
  final activeByExit = <String, int>{};
  final nodes = <HomeNetworkNode>[];
  final distinct = <TargetIdentityView, HomeNetworkConnection>{};
  final topology = <AccessCircuitTopology>{};
  final rerouted = <HomeNetworkConnection>[];
  final attention = <HomeNetworkConnection>[];
  int active = 0;
  int activeUpload = 0, activeDownload = 0;
  bool hasError = false, hasUnknownSource = false, hasYamlTransfer = false;
}

class _NodeStats {
  int active = 0;
  bool hasError = false, attention = false, rerouted = false;
}

class _NodeTraffic {
  final bytes = ValueNotifier<RuntimeNodeTrafficView?>(null);
  final fraction = ValueNotifier<double?>(null);

  void dispose() {
    bytes.dispose();
    fraction.dispose();
  }
}

class HomeLiveConnections extends StatefulWidget {
  const HomeLiveConnections({
    super.key,
    required this.scene,
    required this.sessionTraffic,
    this.sessionTotals,
    this.telemetry,
    this.liveTelemetry,
    this.loadAppIcon,
    this.appFilter,
    this.onClearAppFilter,
    this.sessionRoutingWins,
    this.onClearTargetMemory,
    this.onRoutingInspectionChanged,
    this.inspectionChanges,
    this.throughput,
    this.desktopOwnerEpoch,
    required this.onInspectNode,
    required this.onInspectLine,
    required this.onBrowseNodes,
    required this.onBrowseLines,
    required this.onOpenMap,
    this.onOpenTarget,
    this.onOpenProfile,
    this.observationNotice,
    this.reroutedGroups,
    this.pathProbeResult,
    this.probeInProgress = false,
    this.onProbePaths,
    this.onConfigureAdaptiveRouting,
    this.smartRoutingEnabled,
    this.needsRoutingSetup,
    this.selectorOverrides,
    this.liveSelectorGroups = const {},
    this.liveSelectionCurrent,
    this.selectorsReadOnly = false,
    this.onSwitchSelector,
  });

  final HomeNetworkScene scene;
  final String? desktopOwnerEpoch;
  final ValueListenable<Map<String, RuntimeNodeTrafficView>?>? sessionTraffic;
  final ValueListenable<RuntimeNodeTrafficView?>? sessionTotals;
  final LiveConnectionTelemetrySnapshot? telemetry;
  final ValueListenable<LiveConnectionTelemetrySnapshot?>? liveTelemetry;
  final AppLauncherIconLoader? loadAppIcon;
  final HomeConnectionAppFilter? appFilter;
  final VoidCallback? onClearAppFilter;
  final HomeSessionRoutingWins? sessionRoutingWins;
  final ClearTargetMemory? onClearTargetMemory;
  final ValueChanged<bool>? onRoutingInspectionChanged;
  final Listenable? inspectionChanges;
  final ValueListenable<List<LiveThroughputSample>>? throughput;
  final ValueChanged<HomeNetworkNode> onInspectNode;
  final ValueChanged<HomeNetworkConnection> onInspectLine;
  final VoidCallback onBrowseNodes, onBrowseLines, onOpenMap;
  final ValueChanged<TargetIdentityView>? onOpenTarget;
  final VoidCallback? onOpenProfile;
  final String? observationNotice;
  final Widget? reroutedGroups;
  final PathProbeResultView? pathProbeResult;
  final bool probeInProgress;
  final VoidCallback? onProbePaths;
  final VoidCallback? onConfigureAdaptiveRouting;
  final bool? smartRoutingEnabled, needsRoutingSetup;
  final SelectorGroupOverridesView? selectorOverrides;
  final Map<String, LiveSelectorGroupView> liveSelectorGroups;
  final bool Function(String group)? liveSelectionCurrent;
  final bool selectorsReadOnly;
  final ValueChanged<HomeNetworkNode>? onSwitchSelector;

  @override
  State<HomeLiveConnections> createState() => _HomeLiveConnectionsState();
}

class _HomeLiveConnectionsState extends State<HomeLiveConnections> {
  _ConnectionFilter _filter = _ConnectionFilter.all;
  final _streamKey = GlobalKey();
  late final _localWins = HomeSessionRoutingWins();
  (HomeNetworkScene, String)? _projectionKey;
  late _LiveConnectionProjection _projection;
  PathProbeResultView? _lastProbe;
  Map<(String, String), PathProbeItemView> _measurements = const {};

  final _nodeTraffic = <String, _NodeTraffic>{};
  String? get _producer =>
      widget.desktopOwnerEpoch ??
      (widget.liveTelemetry == null
              ? widget.telemetry
              : widget.liveTelemetry!.value)
          ?.producerEpoch;
  String? _lastProducer;

  void _producerChanged() {
    final producer = _producer;
    if (producer != _lastProducer) setState(() => _lastProducer = producer);
  }

  @override
  void initState() {
    super.initState();
    _lastProducer = _producer;
    widget.liveTelemetry?.addListener(_producerChanged);
    widget.sessionTraffic?.addListener(_updateNodeTraffic);
  }

  @override
  void didUpdateWidget(HomeLiveConnections oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.liveTelemetry != oldWidget.liveTelemetry) {
      oldWidget.liveTelemetry?.removeListener(_producerChanged);
      widget.liveTelemetry?.addListener(_producerChanged);
    }
    _lastProducer = _producer;
    if (widget.appFilter != null && widget.appFilter != oldWidget.appFilter) {
      _filter = _ConnectionFilter.all;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (_streamKey.currentContext case final anchor?) {
          Scrollable.ensureVisible(anchor);
        }
      });
    }
    if (widget.sessionTraffic != oldWidget.sessionTraffic) {
      oldWidget.sessionTraffic?.removeListener(_updateNodeTraffic);
      widget.sessionTraffic?.addListener(_updateNodeTraffic);
      _updateNodeTraffic();
    }
  }

  Widget? _routingWins({bool linkOnly = false, bool compactHome = false}) {
    if (!mounted || widget.observationNotice != null) return null;
    final producer = _producer;
    if (widget.sessionRoutingWins == null && producer == null) return null;
    final wins = widget.sessionRoutingWins ??
        (_localWins..observe(widget.scene, producer));
    return FastestRouteInsightsCard.forSession(wins,
        producer: producer,
        compactHome: compactHome,
        hasRetainedReroutes: _projection.rerouted.isNotEmpty,
        linkOnly: linkOnly,
        onInspectTarget: widget.onOpenTarget,
        onClearTargetMemory: widget.onClearTargetMemory,
        onInspectionChanged: widget.onRoutingInspectionChanged);
  }

  void _updateNodeTraffic() {
    final totals = widget.sessionTraffic?.value;
    var peak = 0;
    for (final name in _nodeTraffic.keys) {
      final bytes = totals?[name];
      if (bytes != null && bytes.upload + bytes.download > peak) {
        peak = bytes.upload + bytes.download;
      }
    }
    for (final entry in _nodeTraffic.entries) {
      final bytes = totals?[entry.key];
      entry.value.bytes.value = bytes;
      entry.value.fraction.value = bytes == null
          ? null
          : peak == 0
              ? 0.0
              : (bytes.upload + bytes.download) / peak;
    }
  }

  @override
  void dispose() {
    widget.liveTelemetry?.removeListener(_producerChanged);
    widget.sessionTraffic?.removeListener(_updateNodeTraffic);
    for (final traffic in _nodeTraffic.values) {
      traffic.dispose();
    }
    super.dispose();
  }

  Widget? _selectorControl(HomeNetworkNode node) {
    final group = node.selectorGroup;
    final live = widget.liveSelectorGroups[node.name];
    final onSwitch = widget.onSwitchSelector;
    if (group == null ||
        (group.proxies.isEmpty && live == null && onSwitch == null)) {
      return null;
    }
    return HomeSelectorGroupControl(
      group: group,
      liveGroup: live,
      readOnly: widget.selectorsReadOnly,
      liveSelectionCurrent:
          widget.liveSelectionCurrent?.call(group.name) ?? true,
      manualSelection: widget.selectorOverrides?.selections[node.name],
      onSwitch: onSwitch == null ? null : () => onSwitch(node),
    );
  }

  void _showFilter(_ConnectionFilter filter) {
    setState(() => _filter = filter);
    if (_streamKey.currentContext case final anchor?) {
      Scrollable.ensureVisible(
        anchor,
        duration: ExperienceMotion.transition(context),
        curve: ExperienceMotion.curve,
      );
    }
  }

  Color _color(HomeNetworkConnection line) {
    if (line.quality == HomeNetworkConnectionQuality.needsAttention) {
      return NetPilotTheme.problemBright;
    }
    if (line.transfer?.recentDownloadRateDropped == true) {
      return NetPilotTheme.cautionBright;
    }
    if (line.direct) return NetPilotTheme.healthyBright;
    return line.observation.active || _rerouted(line)
        ? NetPilotTheme.brand
        : const Color(0xff94a3b8);
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    String text(String zh, String en) => t.isZh ? zh : en;
    final theme = Theme.of(context);
    final missingExit = text('出口待确认', 'Exit unconfirmed');
    String exit(HomeNetworkConnection line) =>
        line.hops.lastOrNull ?? missingExit;
    final projectionKey = (widget.scene, missingExit);
    if (_projectionKey != projectionKey) {
      _projection = _LiveConnectionProjection(widget.scene, missingExit);
      _projectionKey = projectionKey;
      final names = {for (final node in _projection.nodes) node.name};
      _nodeTraffic.removeWhere((name, signals) {
        if (names.contains(name)) return false;
        signals.dispose();
        return true;
      });
      for (final name in names) {
        _nodeTraffic.putIfAbsent(name, _NodeTraffic.new);
      }
      _updateNodeTraffic();
    }
    final projection = _projection;
    final grants = RoutingGrantStatus.maybeOf(context)?.active;
    String zeroReroutes() {
      if (widget.smartRoutingEnabled == false) {
        return text('智能选路已暂停，连接沿用原配置。',
            'Smart routing is paused. Connections follow the configured routes.');
      }
      if (grants?.isEmpty == true) {
        return text('当前配置还没有自动换线授权。',
            'No rules in this profile have permission to reroute.');
      }
      if (projection.lines.isEmpty) {
        return text('当前没有可查看的近期连接。', 'No recent connections to show.');
      }
      if (grants != null &&
          !grants.any((g) => g.permissions.withinOriginalGroup)) {
        return text('本次尚无换线记录。当前授权未开启组内换线。',
            'No reroutes recorded this session. Current permissions do not allow switching within a group.');
      }
      if (projection.hasUnknownSource) {
        return text('本次尚无已确认的换线，部分连接的线路来源待确认。',
            'No reroutes confirmed this session. Some connections have an unknown route.');
      }
      if (projection.hasYamlTransfer &&
          projection.attention.isEmpty &&
          projection.rerouted.isEmpty) {
        return text('近期连接在原线路上收到了数据，本次尚无换线记录。',
            'Recent connections received data on their configured routes. No reroutes recorded this session.');
      }
      return text('本次尚无换线记录。只有连接实际改走其他线路才会计入。',
          'No reroutes recorded this session. A connection counts when it actually takes another path.');
    }

    late final zeroLabel = zeroReroutes();

    if (_lastProbe != widget.pathProbeResult) {
      _lastProbe = widget.pathProbeResult;
      _measurements = {
        for (final item in _lastProbe?.results ?? const <PathProbeItemView>[])
          (item.path.type, item.path.name): item,
      };
    }
    void openLine(HomeNetworkConnection line) {
      if (widget.onOpenTarget case final open?) {
        open(line.target);
      } else {
        widget.onInspectLine(line);
      }
    }

    Widget panel(String title, Widget child, Widget action,
            {Widget? badge,
            bool separateBadge = false,
            bool separateAction = false,
            Widget? footer,
            bool fill = false,
            bool expandBody = false}) =>
        ExperienceSection(
          radius: NetPilotRadii.hero,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(10, 2, 10, 9),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ExperienceSectionHeading(
                  title,
                  trailing: separateAction
                      ? null
                      : Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            if (badge != null && !separateBadge) ...[
                              badge,
                              const SizedBox(width: 6),
                            ],
                            action,
                          ],
                        ),
                  compact: true,
                ),
                if (separateAction)
                  Align(
                      alignment: AlignmentDirectional.centerEnd, child: action),
                if (badge != null && separateBadge)
                  Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: badge),
                if (expandBody) Expanded(child: child) else child,
                if (fill) const Spacer(),
                if (footer != null) ...[
                  const SizedBox(height: 5),
                  const Divider(height: 1),
                  footer,
                ],
              ],
            ),
          ),
        );

    return LayoutBuilder(builder: (context, constraints) {
      final textScale = MediaQuery.textScalerOf(context).scale(1);
      final scaled = textScale > 1.3;
      final posture = NetPilotLayout.postureOf(MediaQuery.sizeOf(context));
      final wide = !scaled &&
          constraints.maxWidth >= 692 &&
          posture == NetPilotPosture.wideFold;
      final book = !wide &&
          !scaled &&
          constraints.maxWidth >= 480 &&
          posture != NetPilotPosture.slab;
      final distinct = projection.distinct;
      final slim = posture == NetPilotPosture.slab || scaled;
      final current = widget.observationNotice == null;
      final telemetry = current && widget.liveTelemetry != null
          ? widget.liveTelemetry!
          : AlwaysStoppedAnimation<LiveConnectionTelemetrySnapshot?>(
              current ? widget.telemetry : null);
      int activeCount() => telemetry.value?.activeCount ?? projection.active;
      final displayed =
          distinct.values.take(slim ? 3 : 4).toList(growable: false);
      final producer =
          widget.desktopOwnerEpoch ?? telemetry.value?.producerEpoch;
      final wins = widget.sessionRoutingWins ??
          (_localWins..observe(widget.scene, producer));
      final ownerMatches = wins.matchesProducer(producer) ||
          producer == null && widget.sessionRoutingWins != null && current;
      final reroutedCount = ownerMatches ? wins.reroutes : 0;
      final trialCount = ownerMatches ? wins.trials : 0;
      final attentionCount = projection.attention.length;
      final showSetup = current &&
          attentionCount == 0 &&
          reroutedCount == 0 &&
          (widget.needsRoutingSetup ??
              widget.onConfigureAdaptiveRouting != null);
      final showTotals = current && textScale <= 1 && (wide || book);
      final hasRecentWin = projection.rerouted.any((line) =>
          line.observation.routeDecision?.reason !=
          RuntimeRouteChangeReason.trial);
      Future<void> openImpact() async {
        final changed = widget.onRoutingInspectionChanged;

        final updates = widget.inspectionChanges ?? telemetry;
        changed?.call(true);
        try {
          await showAutopilotImpactSheet(
            context,
            rerouted: projection.rerouted,
            sessionReroutes: wins.reroutes,
            fallbackCount: wins.fallbacks,
            comparisonCount: wins.comparisons,
            winsLink: telemetry.value == null && hasRecentWin
                ? null
                : ListenableBuilder(
                    listenable: updates,
                    builder: (_, __) =>
                        _routingWins(linkOnly: true) ??
                        const SizedBox.shrink()),
            onOpenLine: openLine,
          );
        } finally {
          changed?.call(false);
        }
      }

      Widget buildPilot(RuntimeNodeTrafficView? aggregate,
          {bool sessionTotal = true}) {
        final active = activeCount();
        return current &&
                (projection.lines.isNotEmpty ||
                    reroutedCount > 0 ||
                    widget.needsRoutingSetup != null ||
                    showSetup ||
                    aggregate != null)
            ? _PilotStatusStrip(
                tone: attentionCount == 0
                    ? ExperienceTone.action
                    : projection.hasError
                        ? ExperienceTone.error
                        : ExperienceTone.caution,
                label: reroutedCount == 0 &&
                        attentionCount == 0 &&
                        widget.smartRoutingEnabled != null
                    ? zeroLabel
                    : projection.lines.isEmpty && reroutedCount == 0
                        ? text('等待本次连接的访问记录', 'Waiting for access records')
                        : attentionCount > 0 && reroutedCount > 0
                            ? text(
                                '发现 $attentionCount 条异常/降速 · 已换线 $reroutedCount 条',
                                '$attentionCount need attention · $reroutedCount rerouted')
                            : attentionCount > 0
                                ? text(
                                    '发现 $attentionCount 条异常/降速',
                                    attentionCount == 1
                                        ? '1 connection needs attention'
                                        : '$attentionCount connections need attention')
                                : reroutedCount > 0
                                    ? text(
                                        '本次有 $reroutedCount 条连接换过线路',
                                        reroutedCount == 1
                                            ? '1 connection was rerouted this session'
                                            : '$reroutedCount connections were rerouted this session')
                                    : projection.hasUnknownSource
                                        ? text('暂无异常回退 · 部分选路来源待确认',
                                            'No recorded fallback · Some routes are unconfirmed')
                                        : text('原配置直通运行 · 暂无异常回退',
                                            'Configured routes active · No fallback observed'),
                details: [
                  if (wins.fallbacks > 0)
                    text('首包回退 ${wins.fallbacks} 次',
                        'First-packet fallbacks: ${wins.fallbacks}'),
                  if (wins.comparisons > 0)
                    text('根据传输记录选线 ${wins.comparisons} 次',
                        'Selected using transfer history: ${wins.comparisons}'),
                  if (trialCount > 0)
                    text('获准试用 $trialCount 条', 'Approved trials: $trialCount'),
                  if (attentionCount == 0 &&
                      reroutedCount == 0 &&
                      projection.lines.isNotEmpty)
                    text('$active 条活跃', '$active active'),
                ],
                traffic: aggregate,
                trafficIsSessionTotal: aggregate != null && sessionTotal,
                isAdaptiveAction: showSetup,
                action: attentionCount > 0
                    ? text('立即筛选', 'Filter now')
                    : reroutedCount > 0
                        ? text('查看换线', 'View reroutes')
                        : showSetup
                            ? text('开启智能选路', 'Enable smart routing')
                            : text('查看拓扑', 'View topology'),
                onPressed: attentionCount > 0
                    ? () => _showFilter(_ConnectionFilter.attention)
                    : reroutedCount > 0
                        ? hasRecentWin
                            ? () => _showFilter(_ConnectionFilter.rerouted)
                            : openImpact
                        : showSetup
                            ? widget.onConfigureAdaptiveRouting
                            : widget.onOpenMap,
                onOpenProblem: attentionCount == 0
                    ? null
                    : () => openLine(projection.attention.first),
                onOpenImpact: reroutedCount > 0 ? openImpact : null,
              )
            : const SizedBox.shrink();
      }

      Widget pilotWithTotals(RuntimeNodeTrafficView? total) {
        if (total != null) return buildPilot(total);
        if (context.t.isDesktop) {
          // The per-node map credits every hop. Desktop measures the session independently.
          return DesktopSessionTraffic(
              owner: widget.desktopOwnerEpoch, builder: buildPilot);
        }
        return buildPilot(
            activeCount() == 0
                ? null
                : (
                    upload: projection.activeUpload,
                    download: projection.activeDownload
                  ),
            sessionTotal: false);
      }

      final totals = widget.sessionTotals;
      final pilot = ValueListenableBuilder(
          valueListenable: telemetry,
          builder: (_, sample, __) => !showTotals
              ? buildPilot(null)
              : totals == null
                  ? pilotWithTotals(sample?.sessionTraffic)
                  : ValueListenableBuilder<RuntimeNodeTrafficView?>(
                      valueListenable: totals,
                      builder: (_, total, __) => pilotWithTotals(total),
                    ));
      final telemetryBadge = current && (!slim || reroutedCount > 0)
          ? Container(
              padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2.5),
              decoration: BoxDecoration(
                color: const Color(0xfff1f5f9),
                borderRadius: BorderRadius.circular(6),
              ),
              child: ValueListenableBuilder(
                  valueListenable: telemetry,
                  builder: (_, sample, __) {
                    final active = sample?.activeCount ?? projection.active;
                    return Text(
                      reroutedCount > 0
                          ? text('$active 活跃 · $reroutedCount 已换线',
                              '$active active · $reroutedCount rerouted')
                          : text('$active 条活跃', '$active active'),
                      style: theme.textTheme.labelSmall?.copyWith(
                        fontSize: 10.5,
                        fontWeight: FontWeight.w600,
                        color: const Color(0xff475569),
                      ),
                    );
                  }),
            )
          : null;
      final browse = _PanelLink(
        label: text('查看全部', 'View all'),
        tooltip: text('展开全量观测', 'Browse all observations'),
        icon: Icons.list_rounded,
        onPressed: widget.onBrowseLines,
      );
      final fullMap = _PanelLink(
        label: text('完整图', 'Full map'),
        tooltip: text('打开完整线路图', 'Open full path map'),
        onPressed: widget.onOpenMap,
        icon: Icons.open_in_full_rounded,
      );
      final routeMap = AeroGridEntrance(
          order: 0,
          child: panel(
            text('实时线路流向', 'Live paths'),
            distinct.isEmpty
                ? Padding(
                    padding: const EdgeInsets.symmetric(vertical: 8),
                    child: Text(text('打开常用应用访问一次，记录会出现在这里。',
                        'Use one of your apps to see its observed connection here.')),
                  )
                : scaled || constraints.maxWidth < 240
                    ? Column(children: [
                        for (final line in distinct.values.take(3))
                          ListTile(
                            dense: true,
                            minTileHeight: NetPilotLayout.minimumTouchTarget,
                            leading: Icon(Icons.circle,
                                size: 7, color: _color(line)),
                            title: Text(targetEndpoint(line.target)),
                            subtitle: Text(exit(line)),
                            onTap: () => widget.onInspectLine(line),
                          ),
                      ])
                    : AccessPathCircuit(
                        motionScope: _filter,
                        motionTopology: projection.topology,
                        paths: [
                          for (final line in displayed)
                            (
                              destination: targetEndpoint(line.target),
                              compactDestination: line.target.port == 443
                                  ? line.target.value
                                  : targetEndpoint(line.target),
                              relay: exit(line),
                              relayDetail: (projection
                                                  .activeByExit[exit(line)] ??
                                              0) >
                                          0 &&
                                      current
                                  ? text(
                                      '${projection.activeByExit[exit(line)]} 条活跃',
                                      '${projection.activeByExit[exit(line)]} active')
                                  : text('最近记录', 'Recent'),
                              color: _color(line),
                              active: current && line.observation.active,
                              packet: null,
                              direct: line.direct,
                              problematic: _attention(line, widget.scene),
                              rerouted: _rerouted(line),
                              onRelay: switch (
                                  projection.byId[line.exitNodeId]) {
                                final node? => () => widget.onInspectNode(node),
                                null => null,
                              },
                              onDestination: () => widget.onInspectLine(line),
                            ),
                        ],
                        liveReadings: current ? telemetry : null,
                        readPacket: current
                            ? (i) {
                                final line = displayed[i];
                                final sample = telemetry.value
                                        ?.packetSampleFor(line.observation) ??
                                    line.transfer?.packetSampleAt(
                                        DateTime.now().millisecondsSinceEpoch);
                                return sample == null
                                    ? null
                                    : (line.id, sample);
                              }
                            : null,
                        deviceLabel: text('本机应用', 'Device apps'),
                        deviceDetail: text('最近记录', 'Recent'),
                        readDeviceDetail: current
                            ? () {
                                final active = activeCount();
                                return text('$active 条活跃', '$active active');
                              }
                            : null,
                        engineLabel: text('分流引擎', 'Rules engine'),
                        engineDetail: current
                            ? text('已接管', 'In session')
                            : text('上次记录', 'Last read'),
                        height: slim ? 170 : 218,
                        onDevice: widget.onOpenProfile,
                      ),
            fullMap,
            badge: telemetryBadge,
            separateBadge: !wide && reroutedCount > 0,
            expandBody: wide && distinct.isNotEmpty,
          ));

      final matrixWidth = (wide
              ? (constraints.maxWidth - 8) * 5 / 12
              : book
                  ? (constraints.maxWidth - 8) * 5 / 12
                  : constraints.maxWidth) -
          20;
      const tileGap = 6.0;
      final twoColumns = matrixWidth >= 224 && !scaled;
      Widget buildNodeGrid() {
        Widget nodeTile(HomeNetworkNode node) => KeyedSubtree(
              key: ValueKey((node.kind, node.name)),
              child: _NodeCell(
                key: ValueKey(node.id),
                node: node,
                stats: projection.nodeStats[node.id],
                traffic: _nodeTraffic[node.name]!,
                probe: current && node.configured
                    ? _measurements[(
                        node.kind == HomeNetworkNodeKind.group
                            ? 'proxy_group'
                            : 'node',
                        node.name
                      )]
                    : null,
                current: current,
                onTap: () => widget.onInspectNode(node),
                selectorControl: _selectorControl(node),
              ),
            );
        final tiles = projection.nodes.map(nodeTile).toList();
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: tileGap,
          children: [
            if (twoColumns)
              for (var index = 0; index < tiles.length; index += 2)
                IntrinsicHeight(
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    spacing: tileGap,
                    children: [
                      Expanded(child: tiles[index]),
                      Expanded(
                        child: index + 1 < tiles.length
                            ? tiles[index + 1]
                            : const SizedBox.shrink(),
                      ),
                    ],
                  ),
                )
            else
              ...tiles,
          ],
        );
      }

      final browseNodes = _PanelLink(
        label: text('节点', 'Nodes'),
        tooltip: text('全部节点', 'All nodes'),
        onPressed: widget.onBrowseNodes,
        icon: Icons.hub_outlined,
      );
      final showProbe = current && widget.onProbePaths != null;
      final matrix = AeroGridEntrance(
          order: 1,
          child: panel(
            text('出口与策略组', 'Exits and groups'),
            buildNodeGrid(),
            showProbe
                ? Wrap(alignment: WrapAlignment.end, spacing: 3, children: [
                    _PanelLink(
                      buttonKey: const Key('live-connections-probe'),
                      label: widget.probeInProgress
                          ? text('测速中', 'Testing')
                          : text('测速', 'Probe'),
                      tooltip: widget.probeInProgress
                          ? text('正在测量出口延迟', 'Measuring exit latency')
                          : text('测试出口延迟', 'Probe exit latency'),
                      onPressed:
                          widget.probeInProgress ? null : widget.onProbePaths,
                      icon: widget.probeInProgress
                          ? Icons.hourglass_top_rounded
                          : Icons.speed_rounded,
                    ),
                    browseNodes,
                  ])
                : browseNodes,
            separateAction: showProbe && (matrixWidth < 244 || scaled),
            fill: wide && projection.nodes.isNotEmpty,
            footer: wide && projection.nodes.isNotEmpty
                ? Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: _PanelLink(
                      label: text('全部 ${projection.byId.length} 个节点 · 查看列表',
                          '${projection.byId.length} entries · Browse nodes'),
                      onPressed: widget.onBrowseNodes,
                      icon: Icons.chevron_right_rounded,
                    ),
                  )
                : null,
          ));
      final appFilter = widget.appFilter;
      List<HomeNetworkConnection> forApp(List<HomeNetworkConnection> lines) =>
          appFilter == null
              ? lines
              : lines
                  .where((line) => appFilter.matches(line, telemetry.value))
                  .toList();
      final allLines = forApp(projection.lines);
      final reroutedLines = forApp(projection.rerouted);
      final attentionLines = forApp(projection.attention);
      final selected = switch (_filter) {
        _ConnectionFilter.all => allLines,
        _ConnectionFilter.rerouted => reroutedLines,
        _ConnectionFilter.attention => attentionLines,
      };
      final filters = Wrap(
        spacing: 5,
        children: [
          for (final (kind, label, count) in [
            (_ConnectionFilter.all, text('全部', 'All'), allLines.length),
            (
              _ConnectionFilter.rerouted,
              text('已换线', 'Rerouted'),
              appFilter == null && reroutedCount > reroutedLines.length
                  ? reroutedCount
                  : reroutedLines.length
            ),
            (
              _ConnectionFilter.attention,
              text('需关注', 'Check'),
              attentionLines.length
            ),
          ])
            _ConnectionSegment(
              key: ValueKey('live-connections-filter-${kind.name}'),
              label: '$label $count',
              selected: _filter == kind,
              onTap: () => setState(() => _filter = kind),
            ),
        ],
      );
      final streamBody = Column(
        key: ValueKey((_filter, selected.isEmpty)),
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (appFilter != null && widget.onClearAppFilter != null)
            Align(
                alignment: AlignmentDirectional.centerStart,
                child: appFilter.chip(context, widget.onClearAppFilter!)),
          if (_filter == _ConnectionFilter.rerouted &&
              widget.reroutedGroups != null)
            widget.reroutedGroups!,
          if (selected.isEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 8),
              child: Text(
                  _filter != _ConnectionFilter.rerouted || !current
                      ? text('此筛选暂无记录', 'No matching observations')
                      : appFilter != null
                          ? text('这个应用近期没有换线记录。',
                              'No recent reroutes for this app.')
                          : reroutedCount > 0
                              ? text('本次有过换线，近期列表已没有对应的连接。',
                                  'Earlier reroutes are no longer in the recent connections list.')
                              : zeroLabel,
                  style: theme.textTheme.bodySmall),
            ),
          if (wide && selected.isNotEmpty)
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 5),
              decoration: BoxDecoration(
                color: const Color(0xfff8fafc),
                borderRadius: BorderRadius.circular(6),
              ),
              child: DefaultTextStyle(
                style: (theme.textTheme.labelSmall ?? const TextStyle())
                    .copyWith(
                        fontSize: 10,
                        fontWeight: FontWeight.w700,
                        color: NetPilotTheme.graphMuted),
                child: Row(children: [
                  const SizedBox(width: 13),
                  Expanded(
                    flex: 5,
                    child: Text(text('目标', 'Target')),
                  ),
                  if (!scaled) ...[
                    const SizedBox(width: 6),
                    SizedBox(
                      width: 40,
                      child: Text(text('协议', 'Proto'),
                          textAlign: TextAlign.center),
                    ),
                  ],
                  const SizedBox(width: 8),
                  Expanded(
                    flex: 3,
                    child: Text(text('命中规则', 'Rule')),
                  ),
                  const SizedBox(width: 6),
                  SizedBox(
                    width: 84,
                    child:
                        Text(text('传输', 'Transfer'), textAlign: TextAlign.end),
                  ),
                  const SizedBox(width: 8),
                  SizedBox(
                    width: 128,
                    child: Text(text('实际出口', 'Exit'), textAlign: TextAlign.end),
                  ),
                  const SizedBox(width: 52),
                ]),
              ),
            ),
          for (final line in selected.take(12)) ...[
            const Divider(height: 1, color: Color(0xffeef2f7)),
            _ConnectionRow(
              key: ValueKey(('connection-row', line.id)),
              rowKey: ValueKey(line.id),
              line: line,
              exit: exit(line),
              accent: _color(line),
              problematic: _attention(line, widget.scene),
              showDetails: wide,
              showProtocol: !scaled,
              showComparison:
                  _filter == _ConnectionFilter.rerouted || appFilter != null,
              telemetry: telemetry,
              loadAppIcon: widget.loadAppIcon,
              onTap: () => widget.onInspectLine(line),
            ),
          ],
        ],
      );
      // Counters change every sample. History changes with the scene or producer.
      final winsCard = current && _filter == _ConnectionFilter.all
          ? _routingWins(compactHome: true)
          : null;
      final stream = AeroGridEntrance(
          key: _streamKey,
          order: 2,
          child: panel(
            text('实时连接证据流', 'Live connection evidence'),
            Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              if (widget.observationNotice case final notice?)
                Text(notice, style: theme.textTheme.labelSmall),
              if (current && widget.throughput != null)
                ValueListenableBuilder(
                    valueListenable: widget.throughput!,
                    builder: (_, samples, __) => ExperienceAnimatedSize(
                        child: samples.length < 2
                            ? const SizedBox.shrink()
                            : Padding(
                                padding: const EdgeInsets.only(bottom: 6),
                                child: ThroughputSparkline(samples: samples),
                              ))),
              ExperienceAnimatedSize(
                  child: winsCard == null
                      ? const SizedBox.shrink()
                      : Padding(
                          padding: const EdgeInsets.only(bottom: 6),
                          child: winsCard)),
              if (!wide) filters,
              AnimatedSwitcher(
                duration: ExperienceMotion.transition(context),
                switchInCurve: ExperienceMotion.curve,
                switchOutCurve: ExperienceMotion.curve,
                transitionBuilder: (child, animation) => FadeTransition(
                  opacity: animation,
                  child: SlideTransition(
                    position: Tween<Offset>(
                      begin: const Offset(0, 0.03),
                      end: Offset.zero,
                    ).animate(animation),
                    child: child,
                  ),
                ),
                child: streamBody,
              ),
              if (current && _filter == _ConnectionFilter.rerouted)
                _routingWins(linkOnly: true) ?? const SizedBox.shrink(),
            ]),
            wide
                ? Row(mainAxisSize: MainAxisSize.min, children: [
                    filters,
                    const SizedBox(width: 8),
                    browse,
                  ])
                : browse,
          ));
      if (wide) {
        return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              pilot,
              IntrinsicHeight(
                child: Row(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Expanded(flex: 7, child: routeMap),
                      const SizedBox(width: 8),
                      Expanded(flex: 5, child: matrix),
                    ]),
              ),
              const SizedBox(height: 8),
              stream,
            ]);
      }
      return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        pilot,
        routeMap,
        const SizedBox(height: 8),
        if (book)
          Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Expanded(flex: 5, child: matrix),
            const SizedBox(width: 8),
            Expanded(flex: 7, child: stream),
          ])
        else ...[
          matrix,
          const SizedBox(height: 8),
          stream,
        ],
      ]);
    });
  }
}

class _PilotStatusStrip extends StatelessWidget {
  const _PilotStatusStrip({
    required this.tone,
    required this.label,
    required this.details,
    required this.traffic,
    required this.trafficIsSessionTotal,
    required this.isAdaptiveAction,
    required this.action,
    required this.onPressed,
    this.onOpenImpact,
    this.onOpenProblem,
  });

  final ExperienceTone tone;
  final String label, action;
  final List<String> details;
  final RuntimeNodeTrafficView? traffic;
  final bool trafficIsSessionTotal, isAdaptiveAction;
  final VoidCallback? onPressed;
  final VoidCallback? onOpenImpact, onOpenProblem;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final (surface, accent) = tone.palette(theme.colorScheme);
    final t = context.t;
    final readings = Row(children: [
      DecoratedBox(
        decoration: BoxDecoration(
          color: accent,
          shape: BoxShape.circle,
          boxShadow: [
            BoxShadow(color: accent.withValues(alpha: .23), blurRadius: 5)
          ],
        ),
        child: const SizedBox.square(dimension: 7),
      ),
      const SizedBox(width: 8),
      Expanded(
        child: Wrap(
          spacing: 9,
          runSpacing: 3,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text(label,
                style: theme.textTheme.labelMedium
                    ?.copyWith(color: accent, fontWeight: FontWeight.w700)),
            for (final detail in details)
              Text(detail,
                  style: theme.textTheme.labelSmall
                      ?.copyWith(color: NetPilotTheme.graphMuted)),
            if (traffic case final bytes?)
              Tooltip(
                message: trafficIsSessionTotal
                    ? (t.isZh ? '本次会话传输总量' : 'Session traffic total')
                    : (t.isZh
                        ? '已观测活跃连接的传输量'
                        : 'Observed active connection traffic'),
                child: Container(
                  key: const Key('live-connections-session-traffic'),
                  padding:
                      const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
                  decoration: BoxDecoration(
                    color: const Color(0xfff1f5f9),
                    borderRadius: BorderRadius.circular(6),
                  ),
                  child: Text(
                    '↑${formatByteCount(bytes.upload)}  ↓${formatByteCount(bytes.download)}',
                    style: theme.textTheme.labelSmall?.copyWith(
                      fontFamily: 'monospace',
                      fontWeight: FontWeight.w700,
                      color: NetPilotTheme.graphMuted,
                    ),
                  ),
                ),
              ),
          ],
        ),
      ),
    ]);
    final status = onOpenProblem == null
        ? readings
        : Semantics(
            button: true,
            hint: t.isZh ? '查看异常目标' : 'Open the affected target',
            child: InkWell(
                onTap: onOpenProblem,
                borderRadius: BorderRadius.circular(8),
                child: ConstrainedBox(
                    constraints: const BoxConstraints(minHeight: 48),
                    child: readings)),
          );
    final style = TextButton.styleFrom(
      foregroundColor: isAdaptiveAction ? NetPilotTheme.brand : accent,
      backgroundColor: isAdaptiveAction ? NetPilotTheme.graphBlue : surface,
      minimumSize: const Size(48, 30),
      tapTargetSize: MaterialTapTargetSize.padded,
      visualDensity: VisualDensity.standard,
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 3),
      shape: const StadiumBorder(),
      textStyle:
          theme.textTheme.labelSmall?.copyWith(fontWeight: FontWeight.w700),
    );
    final actionLabel = Text(action, textAlign: TextAlign.center);
    final button = isAdaptiveAction
        ? TextButton.icon(
            key: const Key('live-connections-enable-adaptive'),
            onPressed: onPressed,
            style: style,
            iconAlignment: IconAlignment.end,
            icon: const Icon(Icons.arrow_forward_rounded, size: 14),
            label: actionLabel,
          )
        : TextButton(onPressed: onPressed, style: style, child: actionLabel);
    final actions = onOpenImpact == null
        ? button
        : Wrap(
            alignment: WrapAlignment.end,
            spacing: 6,
            children: [
              button,
              FilledButton(
                key: const Key('live-connections-impact-report'),
                onPressed: onOpenImpact,
                style: FilledButton.styleFrom(
                  backgroundColor: NetPilotTheme.brand,
                  foregroundColor: Colors.white,
                  minimumSize: const Size(48, 30),
                  tapTargetSize: MaterialTapTargetSize.padded,
                  visualDensity: VisualDensity.standard,
                  padding:
                      const EdgeInsets.symmetric(horizontal: 10, vertical: 3),
                  shape: const StadiumBorder(),
                  textStyle: theme.textTheme.labelSmall
                      ?.copyWith(fontWeight: FontWeight.w700),
                ),
                child: Text(t.isZh ? '换线记录' : 'Reroutes'),
              ),
            ],
          );
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: ExperienceSection(
        tone: tone,
        radius: 10,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 10),
          child: LayoutBuilder(builder: (context, constraints) {
            final scale = MediaQuery.textScalerOf(context).scale(1);
            final stackActions = onOpenImpact == null
                ? constraints.maxWidth < 520 && scale > 1.3
                : constraints.maxWidth < 520 * scale;
            if (stackActions) {
              return Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Padding(
                      padding: const EdgeInsets.only(top: 7), child: status),
                  Align(
                      alignment: AlignmentDirectional.centerEnd,
                      child: actions),
                ],
              );
            }
            return Row(children: [
              Expanded(child: status),
              const SizedBox(width: 6),
              actions,
            ]);
          }),
        ),
      ),
    );
  }
}

class _PanelLink extends StatelessWidget {
  const _PanelLink({
    this.buttonKey,
    required this.label,
    required this.icon,
    required this.onPressed,
    this.tooltip,
  });

  final String label;
  final Key? buttonKey;
  final String? tooltip;
  final IconData icon;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) => Tooltip(
        message: tooltip ?? label,
        child: TextButton.icon(
          key: buttonKey,
          onPressed: onPressed,
          icon: Icon(icon, size: 15),
          label: Text(label),
          style: TextButton.styleFrom(
            visualDensity: VisualDensity.standard,
            tapTargetSize: MaterialTapTargetSize.padded,
            foregroundColor: NetPilotTheme.brand,
            disabledForegroundColor: NetPilotTheme.graphMuted,
            minimumSize: const Size(48, 32),
            padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 2),
            textStyle: Theme.of(context)
                .textTheme
                .labelSmall
                ?.copyWith(fontWeight: FontWeight.w700),
          ),
        ),
      );
}

class _ConnectionSegment extends StatelessWidget {
  const _ConnectionSegment({
    super.key,
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Semantics(
        button: true,
        selected: selected,
        child: ExperienceTactile(
          pressedScale: 0.95,
          child: Material(
            type: MaterialType.transparency,
            child: InkWell(
              borderRadius: BorderRadius.circular(999),
              onTap: onTap,
              child: ConstrainedBox(
                constraints: const BoxConstraints(minWidth: 48, minHeight: 48),
                child: Center(
                  widthFactor: 1,
                  child: AnimatedContainer(
                    duration: ExperienceMotion.transition(context),
                    curve: ExperienceMotion.curve,
                    constraints: const BoxConstraints(minHeight: 28),
                    padding:
                        const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                    decoration: BoxDecoration(
                      color: selected
                          ? NetPilotTheme.brand
                          : const Color(0xfff1f5f9),
                      borderRadius: BorderRadius.circular(999),
                      boxShadow: selected
                          ? [
                              BoxShadow(
                                color:
                                    NetPilotTheme.brand.withValues(alpha: .24),
                                blurRadius: 6,
                                offset: const Offset(0, 2),
                              ),
                            ]
                          : null,
                    ),
                    child: Text(label,
                        style: Theme.of(context).textTheme.labelSmall?.copyWith(
                              color: selected
                                  ? Colors.white
                                  : const Color(0xff475569),
                              fontWeight: FontWeight.w700,
                            )),
                  ),
                ),
              ),
            ),
          ),
        ),
      );
}

class _ConnectionRow extends StatelessWidget {
  const _ConnectionRow({
    super.key,
    required this.rowKey,
    required this.line,
    required this.exit,
    required this.accent,
    required this.problematic,
    required this.showDetails,
    required this.showProtocol,
    required this.showComparison,
    required this.onTap,
    required this.telemetry,
    this.loadAppIcon,
  });

  final Key rowKey;
  final HomeNetworkConnection line;
  final String exit;
  final Color accent;
  final bool problematic, showDetails, showProtocol, showComparison;
  final VoidCallback onTap;
  final ValueListenable<LiveConnectionTelemetrySnapshot?> telemetry;
  final AppLauncherIconLoader? loadAppIcon;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final t = context.t;
    final (fill, border, ink) = problematic
        ? (
            NetPilotTheme.problemSurface,
            NetPilotTheme.problemBorder,
            NetPilotTheme.problem
          )
        : line.direct
            ? (
                NetPilotTheme.healthySurface,
                NetPilotTheme.healthyBorder,
                NetPilotTheme.healthy
              )
            : (
                const Color(0xffeff4ff),
                const Color(0xffbfdbfe),
                NetPilotTheme.brand
              );
    final muted = theme.textTheme.labelSmall?.copyWith(
        fontFamily: 'monospace', fontSize: 11, color: NetPilotTheme.graphMuted);
    final sample = line.transfer;
    final rate = sample?.averageDownloadBytesPerSecond;
    final observation = line.observation;
    final comparison = homeNetworkRouteComparison(context, line);
    final traffic = ValueListenableBuilder(
        valueListenable: telemetry,
        builder: (_, sample, __) {
          final liveCounters = sample?.countersFor(observation);
          return Wrap(
              alignment: showDetails ? WrapAlignment.end : WrapAlignment.start,
              spacing: showDetails ? 5 : 6,
              runSpacing: showDetails ? 0 : 1,
              children: [
                Text(
                    '↑ ${formatByteCount(liveCounters?.upload ?? observation.uploadBytes)}',
                    style: muted),
                Text(
                    '↓ ${formatByteCount(liveCounters?.download ?? observation.downloadBytes)}',
                    style: muted),
                if (rate != null && rate > 0)
                  Tooltip(
                    message:
                        t.isZh ? '实测平均下载速度' : 'Measured mean download rate',
                    child: Text('↓ ${homeNetworkTransferRate(rate)}',
                        style: muted),
                  ),
              ]);
        });
    return InkWell(
      key: rowKey,
      onTap: onTap,
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 48),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 4),
          child: Row(children: [
            Icon(Icons.circle, size: 7, color: accent),
            const SizedBox(width: 7),
            Expanded(
              flex: 5,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(targetEndpoint(line.target),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.labelLarge?.copyWith(
                          fontFamily: 'monospace',
                          fontSize: 12.2,
                          fontWeight: FontWeight.w700,
                          color: NetPilotTheme.ink)),
                  ValueListenableBuilder(
                      valueListenable: telemetry,
                      builder: (_, sample, __) {
                        final owner = sample?.ownerFor(observation);
                        return owner == null
                            ? const SizedBox.shrink()
                            : Padding(
                                padding: const EdgeInsets.only(top: 3),
                                child: HomeConnectionOwnerBadge(
                                    owner: owner, loadAppIcon: loadAppIcon),
                              );
                      }),
                  if (_rerouted(line) ||
                      sample?.recentDownloadRateDropped == true)
                    Padding(
                      padding: const EdgeInsets.only(top: 3),
                      child: Wrap(spacing: 4, runSpacing: 3, children: [
                        if (_rerouted(line))
                          Tooltip(
                              message: comparison ?? exit,
                              child: ExperienceStatusPill(
                                label: homeNetworkRouteReasonLabel(
                                    context, observation.routeDecision?.reason),
                                tone: ExperienceTone.action,
                                maxLines: 2,
                              )),
                        if (comparison != null)
                          ValueListenableBuilder(
                              valueListenable: telemetry,
                              builder: (_, sample, __) => showComparison ||
                                      (sample?.throughput != null &&
                                          sample!.matches(observation)) ||
                                      sample?.ownerFor(observation) != null ||
                                      sample?.countersFor(observation) != null
                                  ? ExperienceStatusPill(
                                      label: comparison,
                                      tone: ExperienceTone.action,
                                      maxLines: 3)
                                  : const SizedBox.shrink()),
                        if (sample?.recentDownloadRateDropped == true)
                          ExperienceStatusPill(
                            label: t.isZh ? '下载变慢' : 'Download slowed',
                            tone: ExperienceTone.caution,
                            maxLines: 2,
                          ),
                      ]),
                    ),
                  if (!showDetails)
                    Padding(
                      padding: const EdgeInsets.only(top: 2),
                      child: traffic,
                    ),
                ],
              ),
            ),
            if (showProtocol) ...[
              const SizedBox(width: 6),
              SizedBox(
                width: 40,
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: const Color(0xfff1f5f9),
                    borderRadius: BorderRadius.circular(5),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(vertical: 3),
                    child: Text(line.target.protocol.toUpperCase(),
                        textAlign: TextAlign.center,
                        style: theme.textTheme.labelSmall?.copyWith(
                            fontFamily: 'monospace',
                            fontSize: 10,
                            fontWeight: FontWeight.w700,
                            color: const Color(0xff475569))),
                  ),
                ),
              ),
            ],
            if (showDetails) ...[
              const SizedBox(width: 8),
              Expanded(
                flex: 3,
                child: Text(
                    line.observation.rule.isEmpty ? '—' : line.observation.rule,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: muted),
              ),
              const SizedBox(width: 6),
              SizedBox(
                width: 84,
                child: traffic,
              ),
            ],
            const SizedBox(width: 8),
            SizedBox(
              width: showDetails ? 128 : 80,
              child: Align(
                alignment: AlignmentDirectional.centerEnd,
                child: Tooltip(
                  message: exit,
                  child: Container(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 6, vertical: 3),
                    decoration: BoxDecoration(
                      color: fill,
                      borderRadius: BorderRadius.circular(6),
                      border: Border.all(color: border),
                    ),
                    child: Text(exit,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.labelSmall?.copyWith(
                            fontSize: 10.8,
                            color: ink,
                            fontWeight: FontWeight.w700)),
                  ),
                ),
              ),
            ),
            if (showDetails) ...[
              const SizedBox(width: 8),
              ConstrainedBox(
                constraints: const BoxConstraints(minWidth: 44),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  mainAxisAlignment: MainAxisAlignment.end,
                  children: [
                    Text(
                      t.isZh ? '详情' : 'Open',
                      style: theme.textTheme.labelSmall?.copyWith(
                        fontSize: 11,
                        fontWeight: FontWeight.w700,
                        color: NetPilotTheme.brand,
                      ),
                    ),
                    const Icon(Icons.chevron_right_rounded,
                        size: 14, color: NetPilotTheme.brand),
                  ],
                ),
              ),
            ] else ...[
              const SizedBox(width: 3),
              Icon(Icons.chevron_right,
                  size: 15, color: theme.colorScheme.outline),
            ],
          ]),
        ),
      ),
    );
  }
}

class _NodeCell extends StatelessWidget {
  const _NodeCell({
    super.key,
    required this.node,
    required this.stats,
    required this.traffic,
    required this.probe,
    required this.current,
    required this.onTap,
    this.selectorControl,
  });

  final HomeNetworkNode node;
  final _NodeStats? stats;
  final _NodeTraffic traffic;
  final PathProbeItemView? probe;
  final bool current;
  final VoidCallback onTap;
  final Widget? selectorControl;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final count = stats?.active ?? 0;
    final hasError = current && stats?.hasError == true;
    final hasAttention = current && stats?.attention == true;
    final rerouted = current && stats?.rerouted == true;
    final attentionTone =
        hasError ? ExperienceTone.error : ExperienceTone.caution;
    final (:label, :technical) = homeNetworkNodeTag(context, node);
    final caption = theme.textTheme.labelSmall
        ?.copyWith(fontSize: 10.5, color: NetPilotTheme.graphMuted);
    final monoCaption =
        caption?.copyWith(fontFamily: 'monospace', fontSize: 10.2);
    final protocol = ExperienceStatusPill(label: label, monospace: technical);
    final measurement = probe;
    final latency =
        measurement != null && (!measurement.ok || measurement.delayMs >= 0)
            ? HomeProbeLatencyPill(measurement: measurement)
            : null;
    final statuses = [
      if (rerouted)
        Tooltip(
          message: t.isZh ? '承载已换线连接' : 'Carrying rerouted connections',
          child: const Icon(Icons.circle, size: 7, color: NetPilotTheme.brand),
        ),
      if (hasAttention)
        Tooltip(
          message:
              t.isZh ? '承载需关注连接' : 'Carrying connections that need attention',
          child: Icon(Icons.circle,
              size: 7, color: attentionTone.palette(theme.colorScheme).$2),
        ),
    ];
    return ExperienceTactile(
      pressedScale: 0.975,
      child: Material(
        color: rerouted
            ? const Color(0xffeff4ff)
            : count > 0
                ? Colors.white
                : const Color(0xfffafbfd),
        animateColor: true,
        animationDuration: ExperienceMotion.transition(context),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(8),
          side: BorderSide(
              color: hasAttention
                  ? attentionTone.border(theme.colorScheme)
                  : rerouted
                      ? const Color(0xffbfdbfe)
                      : count > 0
                          ? const Color(0xffcbd5e1)
                          : NetPilotTheme.hairline),
        ),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          hoverColor: const Color(0xfff5f9ff),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(9, 8, 9, 8),
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              SizedBox(
                width: double.infinity,
                child: Wrap(
                  alignment: WrapAlignment.spaceBetween,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  spacing: 4,
                  runSpacing: 2,
                  children: [
                    Text(node.name,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.labelLarge?.copyWith(
                            fontSize: 12.2,
                            fontWeight: FontWeight.w700,
                            color: NetPilotTheme.ink)),
                    Text(
                        current
                            ? (t.isZh ? '$count 活跃' : '$count active')
                            : '—',
                        style: caption?.copyWith(
                            fontWeight: FontWeight.w700,
                            color: hasAttention
                                ? attentionTone.palette(theme.colorScheme).$2
                                : count > 0
                                    ? NetPilotTheme.healthy
                                    : NetPilotTheme.graphMuted)),
                  ],
                ),
              ),
              const SizedBox(height: 4),
              ValueListenableBuilder(
                valueListenable: traffic.bytes,
                builder: (_, bytes, __) {
                  final label = bytes != null
                      ? '↑${formatByteCount(bytes.upload)} ↓${formatByteCount(bytes.download)}'
                      : stats != null
                          ? (t.isZh ? '已记录' : 'Observed')
                          : current
                              ? (t.isZh ? '待命' : 'Standby')
                              : '—';
                  return Tooltip(
                      message: label,
                      child: Text(label,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: bytes != null ? monoCaption : caption));
                },
              ),
              const SizedBox(height: 4),
              if (latency != null)
                Wrap(
                  spacing: 5,
                  runSpacing: 4,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [protocol, latency, ...statuses],
                )
              else
                Row(children: [
                  Flexible(child: protocol),
                  for (final status in statuses)
                    Padding(
                      padding: const EdgeInsetsDirectional.only(start: 5),
                      child: status,
                    ),
                ]),
              if (selectorControl != null) ...[
                const SizedBox(height: 5),
                selectorControl!,
              ],
              if (current)
                ValueListenableBuilder(
                  valueListenable: traffic.fraction,
                  builder: (context, fraction, _) => fraction == null
                      ? const SizedBox.shrink()
                      : Padding(
                          padding: const EdgeInsets.only(top: 5),
                          child: ClipRRect(
                            borderRadius: BorderRadius.circular(999),
                            child: SizedBox(
                                height: 3,
                                child: Stack(fit: StackFit.expand, children: [
                                  const ColoredBox(color: Color(0xffeef2f7)),
                                  _NodeTrafficBar(
                                    fraction: fraction,
                                    color: hasAttention
                                        ? attentionTone
                                            .palette(theme.colorScheme)
                                            .$2
                                        : NetPilotTheme.brand,
                                    duration:
                                        ExperienceMotion.inspection(context) ==
                                                Duration.zero
                                            ? Duration.zero
                                            : const Duration(milliseconds: 420),
                                  ),
                                ])),
                          ),
                        ),
                ),
            ]),
          ),
        ),
      ),
    );
  }
}

class _NodeTrafficBar extends ImplicitlyAnimatedWidget {
  const _NodeTrafficBar(
      {required this.fraction, required this.color, required super.duration})
      : super(curve: ExperienceMotion.curve);
  final double fraction;
  final Color color;

  @override
  ImplicitlyAnimatedWidgetState<_NodeTrafficBar> createState() =>
      _NodeTrafficBarState();
}

class _NodeTrafficBarState
    extends ImplicitlyAnimatedWidgetState<_NodeTrafficBar> {
  Tween<double>? _fill;
  late Animation<double> _fraction;

  @override
  void initState() {
    super.initState();
    if (widget.duration != Duration.zero && widget.fraction > 0) {
      _fill!.begin = 0;
      controller.forward();
    }
  }

  @override
  void forEachTween(TweenVisitor<dynamic> visitor) {
    _fill = visitor(_fill, widget.fraction,
        (value) => Tween<double>(begin: value as double)) as Tween<double>?;
  }

  @override
  void didUpdateTweens() {
    _fraction = _fill!.animate(animation);
  }

  @override
  Widget build(BuildContext context) => RepaintBoundary(
          child: CustomPaint(
        key: const ValueKey('home-node-traffic-fill'),
        painter: _NodeTrafficPainter(
            _fraction, widget.color, Directionality.of(context)),
      ));
}

class _NodeTrafficPainter extends CustomPainter {
  _NodeTrafficPainter(this.fraction, this.color, this.direction)
      : super(repaint: fraction);

  final Animation<double> fraction;
  final Color color;
  final TextDirection direction;

  @override
  void paint(Canvas canvas, Size size) {
    final width = size.width * fraction.value;
    final left = direction == TextDirection.rtl ? size.width - width : 0.0;
    canvas.drawRect(
        Rect.fromLTWH(left, 0, width, size.height), Paint()..color = color);
  }

  @override
  bool shouldRepaint(covariant _NodeTrafficPainter old) =>
      old.fraction != fraction ||
      old.color != color ||
      old.direction != direction;
}
