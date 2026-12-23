import 'dart:ui' show ImageFilter;
import 'dart:math' as math;
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import '../activity/access_path_map.dart';
import '../activity/target_evidence_presentation.dart';
import '../app/netpilot_theme.dart';
import '../app_scope/app_launcher_icon.dart';
import '../app_strings.dart';
import '../bridge/control_v1_transport.dart' show DesktopNavigationShortcuts;
import '../bridge/live_connection_telemetry.dart';
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/target_verification_models.dart' show canVerifyObservedTarget;
import '../design/experience_components.dart';
import '../design/atlas_viewport.dart';
import '../design/connection_controls.dart';
import '../design/target_brand.dart';
import '../design/relief_background.dart';
import '../diagnostics/value_formatters.dart';
import '../platform/desktop/desktop_proxy_tile.dart';
import '../rules/routing_grant_status.dart';
import 'fastest_route_insights_card.dart';
import 'home_network_inspector.dart';
import 'home_network_scene.dart';
import 'home_route_outcome.dart';
import 'home_selector_group_sheet.dart';
import 'home_session_routing_wins.dart';
import 'throughput_sparkline.dart';

part 'home_route_atlas.dart';

typedef HomeMapFocus = ({
  HomeConnectionFilter filter,
  bool comparing,
  String? producer,
  String? lineId,
  String? relay,
  List<(TargetIdentityView, String)> slots,
  List<String> exits,
});

enum HomeConnectionFilter { all, rerouted, attention }

// Both maps stay mounted while the expanded route is open. A request
// belongs only to the map that opened the connection list.
typedef HomeMapLocation = ({
  bool fullscreen,
  HomeNetworkConnection line,
  bool fromReview
});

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

bool homeConnectionAttention(
        HomeNetworkConnection line, HomeNetworkScene scene) =>
    scene.unresolvedSuspects.contains(line.id) ||
    line.transfer?.recentDownloadRateDropped == true;

class _LiveConnectionProjection {
  _LiveConnectionProjection(HomeNetworkScene scene)
      : lines = List.of(scene.connections)
          ..sort((a, b) =>
              b.observation.lastEventAt.compareTo(a.observation.lastEventAt)),
        byId = {for (final node in scene.nodes) node.id: node} {
    for (final line in lines) {
      final isRerouted = _rerouted(line);
      final needsAttention = homeConnectionAttention(line, scene);
      if (isRerouted) {
        rerouted.add(line);
      }
      // Keep the purple filter tied to an actual change of exit. A scoped
      // decision can also retain the original route. Candidate presence alone
      // never proves that a second connection was made.
      final review = line.observation.routeDecision?.review;
      if (line.observation.routeSource == RuntimeRouteSource.yaml &&
          review != null &&
          review.basis != RuntimeSelectionBasis.fixed) {
        keptAfterSelection++;
        if (review.directCandidate) {
          keptWithDirectCandidate++;
          if (review.tlsRaceSkip case final skip?) {
            skippedWithDirect[skip] = (skippedWithDirect[skip] ?? 0) + 1;
          }
        }
        if (review.directRaced) keptAfterDirectRace++;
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
  final nodes = <HomeNetworkNode>[];
  final topology = <AccessCircuitTopology>{};
  final rerouted = <HomeNetworkConnection>[];
  final attention = <HomeNetworkConnection>[];
  int active = 0;
  int activeUpload = 0, activeDownload = 0;
  final skippedWithDirect = <RuntimeTlsRaceSkip, int>{};
  int keptAfterSelection = 0,
      keptWithDirectCandidate = 0,
      keptAfterDirectRace = 0;
  bool hasError = false, hasUnknownSource = false;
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
    this.onCheck,
    this.onAdjustRouting,
    this.onBrowseFiltered,
    this.onReviewRoutes,
    this.mapLocation,
    required this.onExpandSelection,
    this.onMapClosed,
    this.fullscreen = false,
    this.initialFilter = HomeConnectionFilter.all,
    this.initialFocus,
    this.guideVisible = false,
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
  final bool fullscreen;
  final HomeConnectionFilter initialFilter;
  final HomeMapFocus? initialFocus;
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
  final VoidCallback onBrowseNodes, onBrowseLines;
  final VoidCallback? onReviewRoutes;
  final ValueChanged<TargetIdentityView>? onOpenTarget,
      onCheck,
      onAdjustRouting;
  final void Function(HomeConnectionFilter, HomeNetworkConnection?)?
      onBrowseFiltered;
  final ValueListenable<HomeMapLocation?>? mapLocation;
  final Future<HomeMapFocus?> Function(HomeMapFocus) onExpandSelection;
  final ValueChanged<HomeMapFocus>? onMapClosed;
  final VoidCallback? onOpenProfile;
  final bool guideVisible;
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
  late HomeConnectionFilter _filter = widget.initialFilter;
  final _atlasKey = GlobalKey<_HomeRouteAtlasState>();
  HomeMapFocus? _returnedFocus;

  Future<void> _expandMap(HomeMapFocus initial) async {
    final app = widget.appFilter;
    final focus = await widget.onExpandSelection(initial);
    if (!mounted ||
        focus == null ||
        widget.appFilter != app ||
        focus.producer != _producer ||
        widget.observationNotice != null) {
      return;
    }
    setState(() {
      _filter = focus.filter;
      _returnedFocus = focus;
    });
  }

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
    widget.mapLocation?.addListener(_locate);
    widget.liveTelemetry?.addListener(_producerChanged);
    widget.sessionTraffic?.addListener(_updateNodeTraffic);
  }

  @override
  void didUpdateWidget(HomeLiveConnections oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.mapLocation != oldWidget.mapLocation) {
      oldWidget.mapLocation?.removeListener(_locate);
      widget.mapLocation?.addListener(_locate);
    }
    if (widget.liveTelemetry != oldWidget.liveTelemetry) {
      oldWidget.liveTelemetry?.removeListener(_producerChanged);
      widget.liveTelemetry?.addListener(_producerChanged);
    }
    _lastProducer = _producer;
    if (widget.appFilter != null && widget.appFilter != oldWidget.appFilter) {
      _filter = HomeConnectionFilter.all;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (_atlasKey.currentContext case final anchor?) {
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
    widget.mapLocation?.removeListener(_locate);
    widget.liveTelemetry?.removeListener(_producerChanged);
    widget.sessionTraffic?.removeListener(_updateNodeTraffic);
    for (final traffic in _nodeTraffic.values) {
      traffic.dispose();
    }
    super.dispose();
  }

  void _locate() {
    final request = widget.mapLocation?.value;
    if (request == null || request.fullscreen != widget.fullscreen) return;
    void unavailable() => ScaffoldMessenger.maybeOf(context)?.showSnackBar(
        SnackBar(
            content: Text(targetText(context, '这条连接已不在当前线路图中',
                'This connection is no longer on the map.'))));
    if (_atlasKey.currentState?.locate(request.line) == true) return;
    // The review also contains exits hidden by the reroutes filter. Reveal
    // a row only on explicit Locate, never on closing the sheet.
    if (_filter != HomeConnectionFilter.all && request.fromReview) {
      final producer = _producer;
      setState(() => _filter = HomeConnectionFilter.all);
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted ||
            producer != _producer ||
            _filter != HomeConnectionFilter.all) {
          return;
        }
        if (_atlasKey.currentState?.locate(request.line) != true) unavailable();
      });
    } else {
      unavailable();
    }
  }

  void _inspect(HomeNetworkConnection line) {
    if (_filter != HomeConnectionFilter.all &&
        widget.onBrowseFiltered != null) {
      widget.onBrowseFiltered!(_filter, line);
    } else {
      widget.onInspectLine(line);
    }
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

  void _showFilter(HomeConnectionFilter filter) {
    setState(() => _filter = filter);
    if (_atlasKey.currentContext case final anchor?) {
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
    if (_rerouted(line)) return NetPilotTheme.selectedRoute;
    if (line.direct) return NetPilotTheme.healthyBright;
    return line.observation.active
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
      _projection = _LiveConnectionProjection(widget.scene);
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
    final grantStatus = RoutingGrantStatus.maybeOf(context);
    final grants = grantStatus?.active;
    final review =
        grants?.isEmpty == true && (grantStatus?.reviewCount ?? 0) > 0;
    final kept = projection.keptAfterSelection;
    late final keptSummary = text('$kept 条连接经选路后保留原出口',
        'Kept the original route on $kept ${kept == 1 ? 'connection' : 'connections'}');
    String zeroReroutes() {
      if (widget.smartRoutingEnabled == false) {
        return text('智能选路已暂停', 'Smart routing is paused');
      }
      if (review) {
        return text(
            '配置已变更，选路授权待确认', 'Profile changed. Review routing permissions.');
      }
      if (grants?.isEmpty == true) {
        return text('当前配置还没有自动换线授权。',
            'No rules in this profile have permission to reroute.');
      }
      if (projection.lines.isEmpty) {
        return text('当前没有可查看的近期连接。', 'No recent connections to show.');
      }
      if (kept > 0) {
        final raced = projection.keptAfterDirectRace;
        final candidates = projection.keptWithDirectCandidate;
        if (raced == kept) {
          return text('$kept 条连接在直连与代理握手竞速后保留了原出口。',
              '$keptSummary after racing direct against proxy.');
        }
        // Explain the recorded gate only for its own subset. A minority
        // reason must not stand in for unrelated TCP or UDP connections.
        if (raced == 0) {
          for (final entry in projection.skippedWithDirect.entries) {
            final n = entry.value;
            if (n * 2 <= candidates) continue;
            final reason = homeTlsRaceSkipLabel(context, entry.key)!;
            return text('$keptSummary。$n 条可选直连但未竞速（$reason）。',
                '$keptSummary. Direct was eligible on $n, but no race ran ($reason).');
          }
        }
        final detail = raced > 0
            ? text('其中 $raced 条有直连参与握手竞速。', 'Direct raced on $raced of them.')
            : candidates > 0
                ? text('其中 $candidates 条有直连候选，未记录直连竞速。',
                    'Direct eligible on $candidates, no direct race recorded.')
                : text('这些连接没有直连候选。', 'Direct was not a candidate.');
        return text('$keptSummary。$detail', '$keptSummary. $detail');
      }
      if (projection.hasUnknownSource) {
        return text('本次尚无已确认的换线，部分连接的线路来源待确认。',
            'No reroutes confirmed this session. Some connections have an unknown route.');
      }
      if (grants != null) {
        return text('已保存授权，近期连接未记录选路依据。可在连接详情核对命中规则。',
            'Permissions saved. No recent selection evidence. Check the matched rule in connection details.');
      }
      return text('本次尚无换线记录。只有连接实际改走其他线路才会计入。',
          'No reroutes recorded this session. A connection counts when it actually takes another path.');
    }

    late final zeroLabel = zeroReroutes();
    // The strip reports the observed route. Keep the explanation for the
    // empty Smart routing filter, where the user asked why it is empty.
    String configuredRouteSummary() {
      if (widget.smartRoutingEnabled == false || grants?.isEmpty == true) {
        return zeroLabel;
      }
      if (projection.lines.isEmpty) {
        return text('等待新的访问', 'Waiting for connections');
      }
      if (kept > 0) return keptSummary;
      if (projection.hasUnknownSource) {
        return text('部分线路待确认', 'Some routes unconfirmed');
      }
      return text('按原配置连接', 'Using configured routes');
    }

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
        _inspect(line);
      }
    }

    Widget panel(String title, Widget child, Widget action,
            {bool separateAction = false, Widget? footer}) =>
        ExperienceSection(
          radius: NetPilotRadii.hero,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(10, 2, 10, 9),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ExperienceSectionHeading(
                  title,
                  trailing: separateAction ? null : action,
                  compact: true,
                ),
                if (separateAction)
                  Align(
                      alignment: AlignmentDirectional.centerEnd, child: action),
                child,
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
      // Decide from this panel, not the window behind a split or companion.
      final paneSize =
          Size(constraints.maxWidth, MediaQuery.sizeOf(context).height);
      final posture = NetPilotLayout.postureOf(paneSize);
      final wide = !scaled &&
          (posture == NetPilotPosture.wideFold ||
              constraints.maxWidth >= 700 && paneSize.aspectRatio >= 1.28);
      final book = !wide &&
          !scaled &&
          constraints.maxWidth >= 480 &&
          posture != NetPilotPosture.slab;
      final slim = posture == NetPilotPosture.slab || scaled;
      final current = widget.observationNotice == null;
      final telemetry = current && widget.liveTelemetry != null
          ? widget.liveTelemetry!
          : AlwaysStoppedAnimation<LiveConnectionTelemetrySnapshot?>(
              current ? widget.telemetry : null);
      int activeCount() => telemetry.value?.activeCount ?? projection.active;
      final producer =
          widget.desktopOwnerEpoch ?? telemetry.value?.producerEpoch;
      final wins = widget.sessionRoutingWins ??
          (_localWins..observe(widget.scene, producer));
      final ownerMatches = wins.matchesProducer(producer) ||
          producer == null && widget.sessionRoutingWins != null && current;
      final reroutedCount = ownerMatches ? wins.reroutes : 0;
      final trialCount = ownerMatches ? wins.trials : 0;
      final attentionCount = projection.attention.length;
      // The first-connection guide sits above the entire map. Once it has
      // scrolled away, keep its action with the explanation below the map.
      // Do not insert or reposition a strip on an empty map while scrolling.
      final afterGuide = projection.lines.isNotEmpty &&
          AtlasViewport.maybeOf(context)?.pastHeader == true;
      final showSetup = current &&
          (!widget.guideVisible || afterGuide) &&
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
                    ? configuredRouteSummary()
                    : projection.lines.isEmpty && reroutedCount == 0
                        ? text('等待本次连接的访问记录', 'Waiting for access records')
                        : attentionCount > 0 && reroutedCount > 0
                            ? text(
                                '$attentionCount 条连接需关注 · 本次智能选线 $reroutedCount 条',
                                '$attentionCount need attention · $reroutedCount rerouted this session')
                            : attentionCount > 0
                                ? text(
                                    '$attentionCount 条连接需关注',
                                    attentionCount == 1
                                        ? '1 connection needs attention'
                                        : '$attentionCount connections need attention')
                                : reroutedCount > 0
                                    ? text(
                                        'NetPilot 已为 $reroutedCount 条连接改选线路',
                                        reroutedCount == 1
                                            ? '1 connection was rerouted this session'
                                            : '$reroutedCount connections were rerouted this session')
                                    : projection.hasUnknownSource
                                        ? text('暂无异常回退 · 部分选路来源待确认',
                                            'No recorded fallback · Some routes are unconfirmed')
                                        : text('按原配置连接 · 暂无回退记录',
                                            'Configured routes active · No fallback observed'),
                details: [
                  if (wins.fallbacks > 0)
                    text('备用接管 ${wins.fallbacks} 次',
                        'Backup routes: ${wins.fallbacks}'),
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
                    ? text('查看详情', 'Show issues')
                    : reroutedCount > 0
                        ? text('查看选线', 'View routes')
                        : showSetup
                            ? widget.smartRoutingEnabled == false
                                ? text('选路设置', 'Routing settings')
                                : review
                                    ? text('重新确认', 'Review rules')
                                    : text('选择规则', 'Choose rules')
                            : text('展开线路图', 'Expand map'),
                onPressed: attentionCount > 0
                    ? () => _showFilter(HomeConnectionFilter.attention)
                    : reroutedCount > 0
                        ? hasRecentWin
                            ? () => _showFilter(HomeConnectionFilter.rerouted)
                            : openImpact
                        : showSetup
                            ? widget.onConfigureAdaptiveRouting
                            : () => _atlasKey.currentState?.openMap(),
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
                          ? text('当前活跃 $active 条 · 本次智能选线 $reroutedCount 条',
                              '$active active now · $reroutedCount rerouted this session')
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
      // The chart can fit a landscape viewport that is still too small for
      // two independent information panels below it.
      const tileGap = 8.0;
      final tileWidth = 130 * math.max(1.0, textScale);
      final panelInset = AtlasViewport.maybeOf(context) == null ? 0.0 : 12.0;
      const panelGap = 10.0;
      final gridWidth =
          (constraints.maxWidth - 2 * panelInset - panelGap) * 5 / 12 - 22;
      final pairPanels = (book || wide) &&
          projection.nodes.isNotEmpty &&
          projection.lines.isNotEmpty &&
          gridWidth >= tileWidth * 2 + tileGap;
      Widget buildNodeGrid() => LayoutBuilder(builder: (context, grid) {
            // Allow names, member controls and both counters to share a tile.
            final columns = ((grid.maxWidth + tileGap) / (tileWidth + tileGap))
                .floor()
                .clamp(1, 3);
            Widget nodeTile(HomeNetworkNode node, {bool fullRow = false}) =>
                KeyedSubtree(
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
                    inlineSelector: fullRow &&
                        grid.maxWidth >= 308 * math.max(1.0, textScale),
                  ),
                );
            // A selector carries an interactive member row. Mixing it with a
            // plain exit stretched the shorter card to nearly twice its height.
            // Keep the ranking within each section and fill partial rows.
            final groups = <HomeNetworkNode>[], exits = <HomeNetworkNode>[];
            for (final node in projection.nodes) {
              (node.selectorGroup == null ? exits : groups).add(node);
            }
            final rows = <Widget>[];
            for (final section in [groups, exits]) {
              for (var index = 0; index < section.length; index += columns) {
                final end = math.min(index + columns, section.length);
                if (end - index == 1) {
                  rows.add(nodeTile(section[index], fullRow: true));
                } else {
                  rows.add(IntrinsicHeight(
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      spacing: tileGap,
                      children: [
                        for (var i = index; i < end; i++)
                          Expanded(child: nodeTile(section[i])),
                      ],
                    ),
                  ));
                }
              }
            }
            return Column(
              key: const ValueKey('live-exit-grid'),
              crossAxisAlignment: CrossAxisAlignment.stretch,
              spacing: tileGap,
              children: rows,
            );
          });

      final browseNodes = _PanelLink(
        label: text('节点', 'Nodes'),
        tooltip: text('全部节点', 'All nodes'),
        onPressed: widget.onBrowseNodes,
        icon: Icons.hub_outlined,
      );
      final showProbe = current && widget.onProbePaths != null;
      final matrix = AeroGridEntrance(
          order: 1,
          child: LayoutBuilder(
              builder: (context, box) => panel(
                    text('出口与策略组', 'Exits and groups'),
                    buildNodeGrid(),
                    showProbe
                        ? Wrap(
                            alignment: WrapAlignment.end,
                            spacing: 3,
                            children: [
                                _PanelLink(
                                  buttonKey:
                                      const Key('live-connections-probe'),
                                  label: widget.probeInProgress
                                      ? text('测速中', 'Testing')
                                      : text('测速', 'Probe'),
                                  tooltip: widget.probeInProgress
                                      ? text(
                                          '正在测量出口延迟', 'Measuring exit latency')
                                      : text('测试出口延迟', 'Probe exit latency'),
                                  onPressed: widget.probeInProgress
                                      ? null
                                      : widget.onProbePaths,
                                  icon: widget.probeInProgress
                                      ? Icons.hourglass_top_rounded
                                      : Icons.speed_rounded,
                                ),
                                browseNodes,
                              ])
                        : browseNodes,
                    separateAction: showProbe &&
                        box.maxWidth < (t.isZh ? 270 : 322) * textScale,
                    footer: wide && projection.nodes.isNotEmpty
                        ? Align(
                            alignment: AlignmentDirectional.centerStart,
                            child: _PanelLink(
                              label: text(
                                  '全部 ${projection.byId.length} 个节点 · 查看列表',
                                  '${projection.byId.length} entries · Browse nodes'),
                              onPressed: widget.onBrowseNodes,
                              icon: Icons.chevron_right_rounded,
                            ),
                          )
                        : null,
                  )));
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
        HomeConnectionFilter.all => allLines,
        HomeConnectionFilter.rerouted => reroutedLines,
        HomeConnectionFilter.attention => attentionLines,
      };
      void browseSelected() {
        if (_filter == HomeConnectionFilter.all ||
            selected.isEmpty ||
            widget.onBrowseFiltered == null) {
          widget.onBrowseLines();
        } else {
          widget.onBrowseFiltered!(_filter, null);
        }
      }

      final filters = Wrap(
        spacing: 5,
        children: [
          for (final (kind, label, count) in [
            (HomeConnectionFilter.all, text('全部', 'All'), allLines.length),
            (
              HomeConnectionFilter.rerouted,
              text(wide || book ? 'NetPilot 选线' : '智能选线', 'Smart routes'),
              // Each count must describe exactly what tapping that tab shows.
              // Session totals can outlive the recent connection window.
              reroutedLines.length
            ),
            (
              HomeConnectionFilter.attention,
              text('需关注', 'Check'),
              attentionLines.length
            ),
          ])
            _ConnectionSegment(
              key: ValueKey('live-connections-filter-${kind.name}'),
              label: label,
              count: count,
              alert: kind == HomeConnectionFilter.attention,
              assisted: kind == HomeConnectionFilter.rerouted,
              selected: _filter == kind,
              onTap: () => setState(() => _filter = kind),
            ),
        ],
      );
      final browse = _PanelLink(
        label: text('查看全部', 'View all'),
        tooltip: text('展开全量观测', 'Browse all observations'),
        icon: Icons.list_rounded,
        onPressed: browseSelected,
      );
      final emptySelection = current &&
              _filter == HomeConnectionFilter.rerouted &&
              selected.isEmpty
          ? appFilter != null
              ? text('这个应用近期没有换线记录。', 'No recent reroutes for this app.')
              : reroutedCount > 0
                  ? text('本次有过换线，近期列表已没有对应的连接。',
                      'Earlier reroutes are no longer in the recent connections list.')
                  : zeroLabel
          : null;
      final routeMap = _HomeRouteAtlas(
        host: widget,
        onExpand: _expandMap,
        returnedFocus: _returnedFocus,
        projection: projection,
        lines: selected,
        allLines: allLines,
        filter: _filter,
        emptySelection: emptySelection,
        reviewRoutes:
            current && allLines.isNotEmpty ? widget.onReviewRoutes : null,
        filters: filters,
        wide: wide,
        book: book,
        telemetry: telemetry,
        onBrowse: browseSelected,
        onInspect: _inspect,
        onResetFilter: () => setState(() => _filter = HomeConnectionFilter.all),
        key: _atlasKey,
        producer: producer,
      );
      if (widget.fullscreen) {
        return HomeExpandedRouteMap(
          onBrowseNodes: projection.byId.isEmpty ? null : widget.onBrowseNodes,
          onBrowseLines: allLines.isEmpty ? null : browseSelected,
          child: routeMap,
        );
      }
      final streamBody = LayoutBuilder(
          key: ValueKey((_filter, selected.isEmpty)),
          builder: (context, box) {
            // Fixed protocol, transfer, exit and detail columns need ~350 dp.
            // Reserve ~200 dp for the endpoint and ~120 for the matched rule.
            final tabular = textScale <= 1.1 &&
                box.maxWidth >= 690 * math.max(1.0, textScale);
            // Keep a balanced two-panel preview next to at most six exits.
            // Both list actions still open the entire filtered projection.
            final previewLimit =
                pairPanels ? 1 + (projection.nodes.length + 1) ~/ 2 : 12;
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (_filter == HomeConnectionFilter.rerouted &&
                    widget.reroutedGroups != null)
                  widget.reroutedGroups!,
                if (selected.isEmpty)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 8),
                    child: Text(
                        emptySelection == null
                            ? text('此筛选暂无记录', 'No matching observations')
                            : text('这里只显示 NetPilot 实际改选出口的连接。',
                                'Only connections that switched routes appear here.'),
                        style: theme.textTheme.bodySmall),
                  ),
                if (tabular && selected.isNotEmpty)
                  Container(
                    padding: const EdgeInsets.all(5),
                    decoration: BoxDecoration(
                      color: NetPilotTheme.graphDeep,
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: DefaultTextStyle(
                      style: (theme.textTheme.labelSmall ?? const TextStyle())
                          .copyWith(
                              fontSize: 10,
                              fontWeight: FontWeight.w700,
                              color: NetPilotTheme.graphMuted),
                      child: _EvidenceColumns(
                          target: Text(text('目标', 'Target')),
                          protocol: Text(text('协议', 'Proto'),
                              textAlign: TextAlign.center),
                          rule: Text(text('命中规则', 'Rule')),
                          transfer: Text(text('传输', 'Transfer'),
                              textAlign: TextAlign.end),
                          exit: Text(text('实际出口', 'Exit'),
                              textAlign: TextAlign.end),
                          action: const SizedBox.shrink()),
                    ),
                  ),
                for (final line in selected.take(previewLimit)) ...[
                  const Divider(height: 1, color: Color(0xffeef2f7)),
                  _ConnectionRow(
                    key: ValueKey(('connection-row', line.id)),
                    rowKey: ValueKey(line.id),
                    line: line,
                    exit: exit(line),
                    accent: _color(line),
                    problematic: homeConnectionAttention(line, widget.scene),
                    tabular: tabular,
                    showComparison: _filter == HomeConnectionFilter.rerouted ||
                        appFilter != null,
                    telemetry: telemetry,
                    loadAppIcon: widget.loadAppIcon,
                    onTap: () => _inspect(line),
                  ),
                ],
                if (selected.length > previewLimit)
                  Align(
                      alignment: AlignmentDirectional.centerEnd,
                      child: _PanelLink(
                        label: text('查看全部 ${selected.length} 条连接',
                            'View all ${selected.length} connections'),
                        onPressed: browseSelected,
                        icon: Icons.chevron_right_rounded,
                      )),
              ],
            );
          });
      // Counters change every sample. History changes with the scene or producer.
      final winsCard = current && _filter == HomeConnectionFilter.all
          ? _routingWins(compactHome: true)
          : null;
      final stream = AeroGridEntrance(
          order: 2,
          child: panel(
              text('连接明细', 'Connection activity'),
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                if (telemetryBadge != null)
                  Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: telemetryBadge),
                if (widget.observationNotice case final notice?)
                  Text(notice, style: theme.textTheme.labelSmall),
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
                if (current && _filter == HomeConnectionFilter.rerouted)
                  _routingWins(linkOnly: true) ?? const SizedBox.shrink(),
              ]),
              browse));
      // While the first-connection card owns the authorization action, show
      // topology here instead of a second, disabled "Enable" button.
      final guideOnly = widget.guideVisible &&
          current &&
          projection.lines.isEmpty &&
          reroutedCount == 0 &&
          AtlasViewport.maybeOf(context) != null;
      final leadWithAction = !current ||
          (showSetup && allLines.isEmpty) ||
          (AtlasViewport.maybeOf(context) == null &&
              (widget.guideVisible && widget.needsRoutingSetup == null ||
                  showSetup ||
                  scaled ||
                  MediaQuery.sizeOf(context).height < 550));
      final margin = EdgeInsets.symmetric(horizontal: panelInset);
      return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        if (leadWithAction) Padding(padding: margin, child: pilot),
        routeMap,
        const SizedBox(height: 8),
        Padding(
            padding: margin,
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (!leadWithAction && !guideOnly) pilot,
                  // Session decisions can include two large action groups.
                  // Give them a full row so they do not push the right-hand
                  // evidence panel several hundred pixels below the exits.
                  if (pairPanels) ...[
                    Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Expanded(flex: 5, child: matrix),
                          const SizedBox(width: panelGap),
                          Expanded(flex: 7, child: stream),
                        ])
                  ] else
                    matrix,
                  ExperienceAnimatedSize(
                      child: winsCard == null
                          ? const SizedBox.shrink()
                          : Padding(
                              padding: const EdgeInsets.only(top: 10),
                              child: winsCard)),
                  if (!pairPanels) ...[const SizedBox(height: 10), stream],
                ]))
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
    required this.count,
    required this.alert,
    required this.assisted,
    required this.selected,
    required this.onTap,
  });
  final String label;
  final int count;
  final bool alert, selected, assisted;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final window = MediaQuery.sizeOf(context);
    final slim = window.width < 380 || NetPilotLayout.compactControlsOf(window);
    const muted = Color(0xff526989);
    final highlighted = assisted && (count > 0 || selected);
    return Semantics(
        button: true,
        selected: selected,
        child: ExperienceTactile(
            pressedScale: 0.95,
            child: InkWell(
                borderRadius: BorderRadius.circular(999),
                onTap: onTap,
                child: ConstrainedBox(
                    constraints:
                        const BoxConstraints(minWidth: 48, minHeight: 48),
                    child: Center(
                        widthFactor: 1,
                        child: AnimatedContainer(
                            duration: ExperienceMotion.transition(context),
                            curve: ExperienceMotion.curve,
                            constraints:
                                BoxConstraints(minHeight: slim ? 30 : 32),
                            padding: EdgeInsets.symmetric(
                                horizontal: slim ? 9 : 11,
                                vertical: slim ? 5 : 6),
                            decoration: BoxDecoration(
                                color: highlighted
                                    ? (selected
                                        ? NetPilotTheme.selectedRoute
                                        : NetPilotTheme.selectedRouteSurface)
                                    : selected
                                        ? const Color(0xff0e2141)
                                        : const Color(0xacffffff),
                                borderRadius: BorderRadius.circular(999),
                                border: Border.all(
                                    color: selected
                                        ? Colors.transparent
                                        : const Color(0xdcffffff))),
                            child: Text.rich(
                                TextSpan(text: '$label ', children: [
                                  TextSpan(
                                      text: '$count',
                                      style: TextStyle(
                                          color: selected
                                              ? (highlighted
                                                  ? Colors.white
                                                  : const Color(0xffd1dbea))
                                              : highlighted
                                                  ? NetPilotTheme.selectedRoute
                                                  : alert && count > 0
                                                      ? const Color(0xffdd393a)
                                                      : const Color(
                                                          0xff6e84a3)))
                                ]),
                                style: TextStyle(
                                    fontSize: slim ? 11.5 : 12,
                                    height: 1.34,
                                    color: selected
                                        ? Colors.white
                                        : highlighted
                                            ? NetPilotTheme.selectedRoute
                                            : muted,
                                    fontWeight: FontWeight.w600))))))));
  }
}

// Keep headings and cells aligned. These columns are only used when the
// evidence panel (not the whole display) has enough room for a table.
class _EvidenceColumns extends StatelessWidget {
  const _EvidenceColumns(
      {required this.target,
      required this.protocol,
      required this.rule,
      required this.transfer,
      required this.exit,
      required this.action});
  final Widget target, protocol, rule, transfer, exit, action;
  @override
  Widget build(BuildContext context) => Row(spacing: 8, children: [
        Expanded(flex: 5, child: target),
        SizedBox(width: 42, child: protocol),
        Expanded(flex: 3, child: rule),
        SizedBox(width: 90, child: transfer),
        SizedBox(width: 128, child: exit),
        SizedBox(width: 52, child: action),
      ]);
}

class _ConnectionRow extends StatelessWidget {
  const _ConnectionRow({
    super.key,
    required this.rowKey,
    required this.line,
    required this.exit,
    required this.accent,
    required this.problematic,
    required this.tabular,
    required this.showComparison,
    required this.onTap,
    required this.telemetry,
    this.loadAppIcon,
  });

  final Key rowKey;
  final HomeNetworkConnection line;
  final String exit;
  final Color accent;
  final bool problematic, tabular, showComparison;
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
              alignment: tabular ? WrapAlignment.end : WrapAlignment.start,
              spacing: tabular ? 5 : 6,
              runSpacing: tabular ? 0 : 1,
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
    final protocol = Container(
      decoration: BoxDecoration(
        color: NetPilotTheme.fieldSurface,
        borderRadius: BorderRadius.circular(6),
      ),
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 3),
      child: Text(line.target.protocol.toUpperCase(),
          textAlign: TextAlign.center,
          style: theme.textTheme.labelSmall?.copyWith(
              fontFamily: 'monospace',
              fontSize: 10,
              fontWeight: FontWeight.w700,
              color: NetPilotTheme.graphMuted)),
    );
    final rule = Tooltip(
        message: observation.rule,
        child: Text(observation.rule.isEmpty ? '—' : observation.rule,
            maxLines: 1, overflow: TextOverflow.ellipsis, style: muted));
    final destination = Row(children: [
      Icon(Icons.circle, size: 7, color: accent),
      const SizedBox(width: 7),
      Expanded(
          child: Text(targetEndpoint(line.target),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.labelLarge?.copyWith(
                  fontSize: 12.5,
                  letterSpacing: -.1,
                  fontWeight: FontWeight.w700,
                  color: NetPilotTheme.ink))),
      if (!tabular)
        const Icon(Icons.chevron_right_rounded,
            size: 17, color: NetPilotTheme.graphMuted),
    ]);
    final route = Tooltip(
        message: exit,
        child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
            decoration: BoxDecoration(
                color: fill,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: border)),
            child: Text(exit,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.labelSmall?.copyWith(
                    fontSize: 11, color: ink, fontWeight: FontWeight.w700))));
    final tags = ValueListenableBuilder(
      valueListenable: telemetry,
      builder: (_, live, __) {
        final owner = live?.ownerFor(observation);
        final displayComparison = showComparison ||
            owner != null ||
            live?.countersFor(observation) != null ||
            (live?.throughput != null && live!.matches(observation));
        final badges = <Widget>[
          if (owner != null)
            HomeConnectionOwnerBadge(
                owner: owner, loadAppIcon: loadAppIcon, iconSize: 20),
          if (!tabular) ...[protocol, if (observation.rule.isNotEmpty) rule],
          if (_rerouted(line))
            Tooltip(
                message: comparison ?? exit,
                child: ExperienceStatusPill(
                    label: homeNetworkRouteReasonLabel(
                        context, observation.routeDecision?.reason),
                    tone: ExperienceTone.action,
                    maxLines: 2)),
          if (comparison != null && displayComparison)
            ExperienceStatusPill(
                label: comparison, tone: ExperienceTone.action, maxLines: 2),
          if (sample?.recentDownloadRateDropped == true)
            ExperienceStatusPill(
                label: t.isZh ? '下载变慢' : 'Download slowed',
                tone: ExperienceTone.caution,
                maxLines: 2),
        ];
        if (badges.isEmpty) return const SizedBox.shrink();
        return Padding(
            padding: const EdgeInsets.only(top: 4),
            child: Wrap(
                spacing: 6,
                runSpacing: 4,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: badges));
      },
    );
    return InkWell(
      key: rowKey,
      onTap: onTap,
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 48),
        child: Padding(
          padding:
              EdgeInsets.symmetric(horizontal: 5, vertical: tabular ? 6 : 9),
          child: tabular
              ? _EvidenceColumns(
                  target: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [destination, tags]),
                  protocol: protocol,
                  rule: rule,
                  transfer: traffic,
                  exit: Align(
                      alignment: AlignmentDirectional.centerEnd, child: route),
                  action:
                      Row(mainAxisAlignment: MainAxisAlignment.end, children: [
                    Flexible(
                        child: Text(t.isZh ? '详情' : 'Open',
                            style: theme.textTheme.labelSmall?.copyWith(
                                fontSize: 11,
                                fontWeight: FontWeight.w700,
                                color: NetPilotTheme.brand))),
                    const Icon(Icons.chevron_right_rounded,
                        size: 14, color: NetPilotTheme.brand)
                  ]))
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                      destination,
                      Padding(
                          padding: const EdgeInsetsDirectional.only(start: 14),
                          child: tags),
                      Padding(
                          padding: const EdgeInsetsDirectional.only(
                              top: 4, start: 14),
                          child: Wrap(
                              spacing: 8,
                              runSpacing: 4,
                              alignment: WrapAlignment.spaceBetween,
                              crossAxisAlignment: WrapCrossAlignment.center,
                              children: [traffic, route])),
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
    required this.inlineSelector,
  });

  final HomeNetworkNode node;
  final _NodeStats? stats;
  final _NodeTraffic traffic;
  final PathProbeItemView? probe;
  final bool current;
  final VoidCallback onTap;
  final Widget? selectorControl;
  final bool inlineSelector;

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
          message:
              t.isZh ? '此出口有 NetPilot 选中的线路' : 'Carrying rerouted connections',
          child: const Icon(Icons.circle,
              size: 7, color: NetPilotTheme.selectedRoute),
        ),
      if (hasAttention)
        Tooltip(
          message:
              t.isZh ? '承载需关注连接' : 'Carrying connections that need attention',
          child: Icon(Icons.circle,
              size: 7, color: attentionTone.palette(theme.colorScheme).$2),
        ),
    ];
    final overview =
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
            Text(current ? (t.isZh ? '$count 活跃' : '$count active') : '—',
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
                  maxLines: 2,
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
    ]);
    return ExperienceTactile(
      pressedScale: 0.975,
      child: Material(
        color: rerouted
            ? NetPilotTheme.selectedRouteSurface
            : count > 0
                ? Colors.white
                : const Color(0xfffafbfd),
        animateColor: true,
        animationDuration: ExperienceMotion.transition(context),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(14),
          side: BorderSide(
              color: hasAttention
                  ? attentionTone.border(theme.colorScheme)
                  : rerouted
                      ? const Color(0xffd7ccff)
                      : count > 0
                          ? NetPilotTheme.graphBorder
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
              if (inlineSelector && selectorControl != null)
                Row(children: [
                  Expanded(child: overview),
                  const SizedBox(width: 16),
                  Expanded(child: selectorControl!),
                ])
              else ...[
                overview,
                if (selectorControl != null) ...[
                  const SizedBox(height: 5),
                  selectorControl!
                ]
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
                                        : rerouted
                                            ? NetPilotTheme.selectedRoute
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
