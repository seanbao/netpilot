import 'dart:async';

import 'package:flutter/material.dart';

import '../activity/access_path_map.dart';
import '../activity/target_evidence_presentation.dart';
import '../activity/target_recent_result.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../config/config_node_field.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../diagnostics/value_formatters.dart';
import '../profile/profile_name_presentation.dart';
import 'home_network_inspector.dart';
import 'home_network_scene.dart';

/// The home map watches the exact applied VPN session. Fetching or rotating it
/// only reads retained observations. The control surface continues to own VPN
/// operations independently.
class HomeTrafficOverview extends StatefulWidget {
  const HomeTrafficOverview(
      {super.key,
      required this.owner,
      required this.minimumStateVersion,
      required this.read,
      this.snapshotAuthorityConfirmed = true,
      this.profile,
      this.onOpen,
      this.onCheck,
      this.onAdjustRouting,
      this.onOpenConfiguration});

  final RuntimeEvidenceOwner owner;
  final CoreStateVersionView minimumStateVersion;
  final Future<RuntimeConfigView> Function(String profileId) read;
  final bool snapshotAuthorityConfirmed;
  final ProfileView? profile;
  final ValueChanged<TargetIdentityView>? onOpen;
  final ValueChanged<TargetIdentityView>? onCheck;
  final ValueChanged<TargetIdentityView>? onAdjustRouting;
  final VoidCallback? onOpenConfiguration;

  @override
  State<HomeTrafficOverview> createState() => _HomeTrafficOverviewState();
}

class _HomeTrafficOverviewState extends State<HomeTrafficOverview>
    with WidgetsBindingObserver {
  RuntimeConfigView? _snapshot;
  Timer? _refresh;
  int _generation = 0;
  bool _visible = false, _foreground = true, _reading = false, _failed = false;
  bool _needsFreshRead = true;

  bool get _active =>
      mounted && _visible && _foreground && widget.snapshotAuthorityConfirmed;

  bool get _hasFreshSnapshot =>
      _foreground &&
      widget.snapshotAuthorityConfirmed &&
      !_needsFreshRead &&
      _snapshot?.stateVersion.covers(widget.minimumStateVersion) == true;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    final lifecycle = WidgetsBinding.instance.lifecycleState;
    _foreground = lifecycle == null || lifecycle == AppLifecycleState.resumed;
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final visible = ModalRoute.isCurrentOf(context) != false;
    if (_visible == visible) return;
    _visible = visible;
    _restart();
  }

  @override
  void didUpdateWidget(HomeTrafficOverview oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.owner != widget.owner ||
        oldWidget.profile?.contentSha256 != widget.profile?.contentSha256 ||
        !widget.minimumStateVersion
            .sameLineage(oldWidget.minimumStateVersion)) {
      _restart(clear: true);
    } else if (oldWidget.snapshotAuthorityConfirmed !=
        widget.snapshotAuthorityConfirmed) {
      _needsFreshRead = true;
      _restart();
    } else if (oldWidget.minimumStateVersion != widget.minimumStateVersion &&
        !_reading &&
        _snapshot?.stateVersion.covers(widget.minimumStateVersion) == false) {
      _restart();
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    final foreground = state == AppLifecycleState.resumed;
    if (foreground == _foreground) return;
    setState(() {
      _foreground = foreground;
      _needsFreshRead = true;
      _restart();
    });
  }

  void _restart({bool clear = false}) {
    _generation++;
    _refresh?.cancel();
    _reading = false;
    if (clear) {
      _snapshot = null;
      _failed = false;
      _needsFreshRead = true;
    }
    if (_active) unawaited(_read());
  }

  Future<void> _read() async {
    if (!_active || _reading) return;
    _reading = true;
    final generation = _generation;
    bool current() => _active && generation == _generation;
    try {
      final snapshot = await widget
          .read(widget.owner.profileId)
          .timeout(const Duration(seconds: 5));
      if (!current()) return;
      final minimum = widget.minimumStateVersion;
      if (snapshot.profileId != widget.owner.profileId ||
          !snapshot.stateVersion.sameLineage(minimum)) {
        setState(() {
          _snapshot = null;
          _needsFreshRead = true;
          _failed = true;
        });
        return;
      }
      final previousVersion = _snapshot?.stateVersion;
      if (!snapshot.stateVersion.covers(minimum) ||
          previousVersion != null &&
              !snapshot.stateVersion.covers(previousVersion)) {
        throw const FormatException(
            'Traffic preview profile or version changed');
      }
      setState(() {
        _snapshot = snapshot;
        _failed = false;
        _needsFreshRead = false;
      });
    } catch (_) {
      if (current()) {
        setState(() {
          _needsFreshRead = true;
          _failed = true;
        });
      }
    } finally {
      if (current()) {
        _reading = false;
        _refresh?.cancel();
        _refresh = Timer(const Duration(seconds: 8), () => unawaited(_read()));
      }
    }
  }

  @override
  void dispose() {
    _refresh?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    String text(String zh, String en) => t.isZh ? zh : en;
    final snapshot = _snapshot;
    final scene = HomeNetworkScene.build(
        profile: widget.profile, snapshot: snapshot, owner: widget.owner);
    final targets = <TargetIdentityView, HomeNetworkConnection>{};
    for (final line in scene.connections) {
      final row = line.observation;
      final existing = targets[line.target]?.observation;
      if (existing == null ||
          row.active && !existing.active ||
          row.active == existing.active &&
              row.lastEventAt > existing.lastEventAt) {
        targets[line.target] = line;
      }
    }
    final ordered = targets.keys.toList()
      ..sort((a, b) {
        final exitA = targets[a]!.exitNodeId;
        final exitB = targets[b]!.exitNodeId;
        final byExit = exitA == null
            ? (exitB == null ? 0 : 1)
            : (exitB == null ? -1 : exitA.compareTo(exitB));
        if (byExit != 0) return byExit;
        final endpoint = targetEndpoint(a).compareTo(targetEndpoint(b));
        return endpoint == 0 ? a.protocol.compareTo(b.protocol) : endpoint;
      });
    if (ordered.isEmpty) {
      final title = !widget.snapshotAuthorityConfirmed
          ? text('等待确认 VPN 会话', 'Waiting to confirm the VPN session')
          : _failed
              ? text('连接记录暂不可读', 'Connection records are unavailable')
              : snapshot == null
                  ? text('正在读取本次连接', 'Reading this connection')
                  : text('等待本次连接的访问记录', 'Waiting for access records');
      final theme = Theme.of(context);
      final wait = Padding(
        padding: const EdgeInsets.fromLTRB(4, 8, 4, 10),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Semantics(
                header: true,
                child: Text(title, style: theme.textTheme.headlineSmall)),
            if (!_failed && snapshot != null) ...[
              const SizedBox(height: 6),
              Text(
                  text('打开常用应用访问一次，记录会出现在这里。',
                      'Use one of your apps to see its observed connection here.'),
                  style: theme.textTheme.bodyMedium
                      ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
            ],
            if (_failed && widget.snapshotAuthorityConfirmed)
              TextButton(onPressed: _read, child: Text(t.retry)),
          ],
        ),
      );
      final nodes = widget.profile?.nodes;
      if (nodes == null || nodes.isEmpty) return wait;
      return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        wait,
        const SizedBox(height: 10),
        ConfiguredNodeField(nodes: nodes),
      ]);
    }

    final nodes = {for (final node in scene.nodes) node.id: node};
    final counts = <String, int>{};
    var mostRecentObservation = 0;
    for (final line in scene.connections) {
      if (line.observation.lastEventAt > mostRecentObservation) {
        mostRecentObservation = line.observation.lastEventAt;
      }
      for (final nodeId in line.nodeIds) {
        counts.update(nodeId, (count) => count + 1, ifAbsent: () => 1);
      }
    }
    AccessPathRelay? relayFor(HomeNetworkConnection line) {
      final node = nodes[line.exitNodeId];
      return node == null ? null : (id: node.id, label: node.name);
    }

    final owner = widget.owner;
    final profileHash = widget.profile?.contentSha256;
    final version = widget.minimumStateVersion;
    bool sameSceneOwner() =>
        mounted &&
        widget.owner == owner &&
        widget.profile?.contentSha256 == profileHash &&
        widget.minimumStateVersion.sameLineage(version);
    final check = _hasFreshSnapshot && widget.onCheck != null
        ? (TargetIdentityView target) {
            if (sameSceneOwner() && _hasFreshSnapshot) {
              widget.onCheck?.call(target);
            }
          }
        : null;
    final open = widget.onOpen == null
        ? null
        : (TargetIdentityView target) {
            if (sameSceneOwner()) widget.onOpen?.call(target);
          };
    final adjust = _hasFreshSnapshot && widget.onAdjustRouting != null
        ? (TargetIdentityView target) {
            if (sameSceneOwner() && _hasFreshSnapshot) {
              widget.onAdjustRouting?.call(target);
            }
          }
        : null;
    final observationNotice = _hasFreshSnapshot
        ? null
        : mostRecentObservation > 0
            ? text('上次观察 · ${formatUnixTimestampMinute(mostRecentObservation)}',
                'Last observations · ${formatUnixTimestampMinute(mostRecentObservation)}')
            : text('显示上次观察', 'Showing last observations');

    Future<void> inspectNode(HomeNetworkNode node) => showHomeNodeDetails(
          context,
          Future.value(
              (node: node, connections: scene.connectionsForNode(node.id))),
          onOpen: open,
          onCheck: check,
          onAdjustRouting: adjust,
        );
    Future<void> browseNodes() async {
      final inventory = scene.nodes.toList()
        ..sort((a, b) {
          final traffic = (counts[b.id] ?? 0).compareTo(counts[a.id] ?? 0);
          return traffic == 0 ? a.name.compareTo(b.name) : traffic;
        });
      final node = await _choose(
        title: text('线路节点', 'Network nodes'),
        closeLabel: text('关闭节点列表', 'Close node list'),
        searchLabel: text('搜索节点或类型', 'Search nodes or types'),
        items: inventory,
        icon: Icons.hub_outlined,
        name: (node) => node.name,
        searchPath: (node) => node.protocol,
        description: (node) {
          final count = counts[node.id] ?? 0;
          final traffic = count == 0
              ? text('暂无近期连接', 'No recent connections')
              : text('$count 条近期连接', '$count recent connections');
          return [if (node.protocol.isNotEmpty) node.protocol, traffic]
              .join(' · ');
        },
      );
      if (node != null && context.mounted && sameSceneOwner()) {
        await inspectNode(node);
      }
    }

    Future<void> browseLines() async {
      final lines = scene.connections.toList()
        ..sort((a, b) =>
            b.observation.lastEventAt.compareTo(a.observation.lastEventAt));
      final line = await _choose(
        title: text('近期线路', 'Recent connections'),
        closeLabel: text('关闭线路列表', 'Close connection list'),
        searchLabel: text('搜索目标或出口', 'Search destinations or exits'),
        items: lines,
        icon: Icons.timeline_rounded,
        name: (line) => targetEndpoint(line.target),
        searchPath: (line) =>
            '${line.hops.join(' ')} ${homeNetworkPath(context, line)}',
        description: (line) => [
          line.target.protocol.toUpperCase(),
          if (line.hops.isNotEmpty) homeNetworkPath(context, line),
          if (line.observation.lastEventAt > 0)
            formatUnixTimestampMinute(line.observation.lastEventAt),
          homeNetworkConnectionState(context, line),
        ].join(' · '),
      );
      if (line != null && context.mounted && sameSceneOwner()) {
        await showHomeLineDetails(context, line,
            onOpen: open, onCheck: check, onAdjustRouting: adjust);
      }
    }

    return LayoutBuilder(builder: (context, constraints) {
      if (constraints.maxWidth < 320 ||
          MediaQuery.textScalerOf(context).scale(1) > 1.3) {
        return ExperienceMessage(
          icon: Icons.hub_outlined,
          title: text('本次会话的近期记录有 ${ordered.length} 个目标',
              '${ordered.length} recent destinations in this session'),
          body: observationNotice,
          action: Wrap(spacing: 8, children: [
            TextButton(
              onPressed: browseLines,
              child: Text(text('浏览线路', 'Browse connections')),
            ),
            if (nodes.isNotEmpty)
              TextButton(
                onPressed: browseNodes,
                child: Text(text('浏览节点', 'Browse nodes')),
              ),
          ]),
        );
      }
      final mapScope = (
        widget.owner,
        widget.profile?.contentSha256,
        widget.minimumStateVersion.lineage,
      );
      final graph = AccessPathMap(
        liveSession: true,
        startInOverview: true,
        observationNotice: observationNotice,
        selectionScope: mapScope,
        onOpen: open,
        onCheckLine: check,
        onAdjustRouting: adjust,
        initialTarget: ordered.reduce((a, b) =>
            _attention(targets[b]!) > _attention(targets[a]!) ? b : a),
        onBrowseRelays: nodes.isEmpty ? null : browseNodes,
        onBrowseLines: browseLines,
        relayConnectionCounts: counts,
        lineReadings: (identity) =>
            homeInlineLineReadings(context, targets[identity]!),
        relayReadout: (id) {
          final node = nodes[id];
          if (node == null) return null;
          return homeInlineNodeReadout(
            context,
            (node: node, connections: scene.connectionsForNode(id)),
          );
        },
        deviceReadout: (
          title: text('本机', 'This device'),
          subtitle: widget.profile == null
              ? null
              : '${text('当前配置', 'Profile')} · '
                  '${profilePresentationName(widget.profile!.sourceName)}',
          facts: [
            text('${scene.connections.length} 条近期线路',
                '${scene.connections.length} recent connections'),
            text('${ordered.length} 个观测目标',
                '${ordered.length} observed destinations'),
          ],
        ),
        onOpenDevice: widget.onOpenConfiguration,
        onInspectRelay: (id) {
          if (nodes[id] case final node?) unawaited(inspectNode(node));
        },
        onInspectLine: (identity) => showHomeLineDetails(
            context, targets[identity]!,
            onOpen: open, onCheck: check, onAdjustRouting: adjust),
        routeVisuals: {
          for (final entry in targets.entries)
            entry.key: (
              relay: relayFor(entry.value),
              lowerRate:
                  entry.value.transfer?.recentDownloadRateDropped == true,
            ),
        },
        targets: [
          for (final identity in ordered)
            (
              identity: identity,
              result: _presentation(context, targets[identity]!)
            ),
        ],
      );
      final motion = ExperienceMotion.inspection(context);
      return TweenAnimationBuilder<double>(
        key: ValueKey(mapScope),
        tween: Tween(begin: motion == Duration.zero ? 1 : .88, end: 1),
        duration: motion,
        curve: ExperienceMotion.curve,
        child: graph,
        builder: (context, opacity, child) =>
            Opacity(opacity: opacity, child: child),
      );
    });
  }

  int _attention(HomeNetworkConnection line) {
    if (line.quality == HomeNetworkConnectionQuality.needsAttention) return 3;
    if (line.transfer?.recentDownloadRateDropped == true) return 2;
    return line.observation.active ? 1 : 0;
  }

  Future<T?> _choose<T>({
    required String title,
    required String closeLabel,
    required String searchLabel,
    required List<T> items,
    required IconData icon,
    required String Function(T) name,
    required String Function(T) description,
    required String Function(T) searchPath,
  }) {
    final hasConnectionControls =
        ConnectionControlsScope.maybeOf(context) != null;
    return showHomeNetworkInspectionSheet<T>(
      context,
      builder: (context) => Padding(
        padding: EdgeInsets.only(
            bottom: hasConnectionControls
                ? 0
                : MediaQuery.viewInsetsOf(context).bottom),
        child: _HomeNetworkChoices<T>(
          title: title,
          closeLabel: closeLabel,
          searchLabel: searchLabel,
          icon: icon,
          items: items,
          name: name,
          description: description,
          searchPath: searchPath,
        ),
      ),
    );
  }

  TargetRecentPresentation _presentation(
      BuildContext context, HomeNetworkConnection line) {
    final path = homeNetworkPath(context, line);
    final (category, icon) = switch (line.quality) {
      HomeNetworkConnectionQuality.needsAttention => (
          TargetResultCategory.needsAttention,
          Icons.error_outline
        ),
      HomeNetworkConnectionQuality.twoWay => (
          TargetResultCategory.checkPassed,
          Icons.swap_vert_rounded
        ),
      HomeNetworkConnectionQuality.unconfirmed => (
          TargetResultCategory.unconfirmed,
          Icons.info_outline
        ),
    };
    return TargetRecentPresentation(
        homeNetworkConnectionState(context, line), category, icon,
        path: path.isEmpty ? null : path);
  }
}

class _HomeNetworkChoices<T> extends StatefulWidget {
  const _HomeNetworkChoices({
    required this.title,
    required this.closeLabel,
    required this.searchLabel,
    required this.icon,
    required this.items,
    required this.name,
    required this.description,
    required this.searchPath,
  });

  final String title, closeLabel, searchLabel;
  final IconData icon;
  final List<T> items;
  final String Function(T) name, description, searchPath;

  @override
  State<_HomeNetworkChoices<T>> createState() => _HomeNetworkChoicesState<T>();
}

class _HomeNetworkChoicesState<T> extends State<_HomeNetworkChoices<T>> {
  final _search = TextEditingController();

  @override
  void dispose() {
    _search.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final query = _search.text.trim().toLowerCase();
    final matches = query.isEmpty
        ? widget.items
        : widget.items
            .where((item) =>
                widget.name(item).toLowerCase().contains(query) ||
                widget.searchPath(item).toLowerCase().contains(query))
            .toList(growable: false);
    final zh = context.t.isZh;
    void close() => Navigator.of(context).pop();
    return SafeArea(
      top: false,
      child: SizedBox(
        height: MediaQuery.sizeOf(context).height * .65,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 18),
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Row(children: [
              Expanded(
                child: Semantics(
                  header: true,
                  child: Text(widget.title,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: Theme.of(context).textTheme.titleLarge),
                ),
              ),
              Semantics(
                identifier: homeNetworkInspectionCloseSemanticsIdentifier,
                label: widget.closeLabel,
                button: true,
                enabled: true,
                onTap: close,
                excludeSemantics: true,
                child: IconButton(
                  tooltip: widget.closeLabel,
                  onPressed: close,
                  icon: const Icon(Icons.close),
                ),
              ),
            ]),
            Expanded(
              child: CustomScrollView(
                keyboardDismissBehavior:
                    ScrollViewKeyboardDismissBehavior.onDrag,
                slivers: [
                  SliverToBoxAdapter(
                    child: Padding(
                      padding: const EdgeInsets.symmetric(vertical: 8),
                      child: Semantics(
                        identifier: 'netpilot.home.network_choices.search',
                        child: TextField(
                          controller: _search,
                          textInputAction: TextInputAction.search,
                          decoration: InputDecoration(
                            isDense: true,
                            labelText: widget.searchLabel,
                            prefixIcon: const Icon(Icons.search),
                            suffixIcon: _search.text.isEmpty
                                ? null
                                : IconButton(
                                    tooltip: zh ? '清空搜索' : 'Clear search',
                                    icon: const Icon(Icons.cancel_outlined),
                                    onPressed: () => setState(_search.clear),
                                  ),
                          ),
                          onChanged: (_) => setState(() {}),
                        ),
                      ),
                    ),
                  ),
                  if (matches.isEmpty)
                    SliverToBoxAdapter(
                      child: Padding(
                        padding: const EdgeInsets.all(12),
                        child: Text(zh ? '没有匹配的记录' : 'No matching records'),
                      ),
                    ),
                  SliverList.builder(
                    itemCount: matches.length,
                    itemBuilder: (context, index) {
                      final item = matches[index];
                      return ListTile(
                        leading: ExperienceIconTile(widget.icon),
                        title: Text(widget.name(item)),
                        subtitle: Text(widget.description(item)),
                        trailing: const Icon(Icons.chevron_right_rounded),
                        onTap: () => Navigator.pop(context, item),
                      );
                    },
                  ),
                ],
              ),
            ),
          ]),
        ),
      ),
    );
  }
}
