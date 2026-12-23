part of 'home_live_connections.dart';

/// A live, edge-to-edge view of the same paths. Actions stay within reach
/// while paging the map or scrolling an expanded connection on a small screen.
class HomeExpandedRouteMap extends StatelessWidget {
  const HomeExpandedRouteMap(
      {super.key, required this.child, this.onBrowseNodes, this.onBrowseLines});

  final Widget child;
  final VoidCallback? onBrowseNodes, onBrowseLines;

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    final action = AtlasSessionAction.maybeOf(context);
    final controls = ConnectionControlsScope.maybeOf(context);
    const sky = Color(0xffeef7ff);
    final tools = [
      if (onBrowseNodes != null)
        (
          Icons.hub_outlined,
          zh ? '节点' : 'Nodes',
          zh ? '查看节点列表' : 'Browse nodes',
          onBrowseNodes!
        ),
      if (onBrowseLines != null)
        (
          Icons.format_list_bulleted_rounded,
          zh ? '连接列表' : 'Connections',
          zh ? '查看连接列表' : 'Browse connections',
          onBrowseLines!
        ),
    ];
    final screen = Scaffold(
        key: const Key('atlas-fullscreen'),
        backgroundColor: sky,
        appBar: AppBar(
            automaticallyImplyLeading: false,
            shape: const Border(),
            toolbarHeight: 54,
            titleSpacing: 0,
            backgroundColor: sky,
            scrolledUnderElevation: 0,
            title: Padding(
              padding: const EdgeInsetsDirectional.only(start: 4, end: 12),
              child: Row(children: [
                Semantics(
                    identifier: homeNetworkInspectionCloseSemanticsIdentifier,
                    child: IconButton(
                        tooltip: zh ? '关闭完整图' : 'Close full map',
                        onPressed: () => Navigator.pop(context),
                        icon: const Icon(Icons.arrow_back_rounded,
                            color: NetPilotTheme.ink, size: 22))),
                Expanded(child: LayoutBuilder(builder: (context, box) {
                  final scale = MediaQuery.textScalerOf(context).scale(14) / 14;
                  final compact = box.maxWidth < (zh ? 256 : 348) * scale;
                  final narrow = box.maxWidth < (zh ? 190 : 230) * scale;
                  final title = zh
                      ? '线路图'
                      : compact
                          ? 'Map'
                          : 'Route map';
                  // A very narrow split window or large system text can
                  // leave less space than the two action hit targets and title.
                  final menu = tools.length > 1 &&
                      box.maxWidth < 2 * 48 + 10 + (zh ? 62 : 48) * scale;
                  return Row(children: [
                    Expanded(
                        child: Align(
                            alignment: AlignmentDirectional.centerStart,
                            child: FittedBox(
                                fit: BoxFit.scaleDown,
                                child: Text(title,
                                    maxLines: 1,
                                    style: const TextStyle(
                                        color: NetPilotTheme.ink,
                                        fontWeight: FontWeight.w700,
                                        fontSize: 20))))),
                    if (menu)
                      PopupMenuButton<int>(
                          tooltip: zh ? '线路图工具' : 'Map tools',
                          icon: const Icon(Icons.more_horiz_rounded,
                              color: NetPilotTheme.brand),
                          onSelected: (index) => tools[index].$4(),
                          itemBuilder: (_) => [
                                for (final (index, tool) in tools.indexed)
                                  PopupMenuItem<int>(
                                    value: index,
                                    child: Row(
                                        mainAxisSize: MainAxisSize.min,
                                        children: [
                                          Icon(tool.$1,
                                              color: NetPilotTheme.brand,
                                              size: 19),
                                          const SizedBox(width: 12),
                                          Flexible(child: Text(tool.$2)),
                                        ]),
                                  ),
                              ])
                    else if (tools.isNotEmpty)
                      Stack(children: [
                        const Positioned.fill(
                          top: 2,
                          bottom: 2,
                          child: DecoratedBox(
                              decoration: ShapeDecoration(
                            color: Color(0xeaffffff),
                            shape: StadiumBorder(),
                          )),
                        ),
                        Material(
                          type: MaterialType.transparency,
                          child: Row(mainAxisSize: MainAxisSize.min, children: [
                            for (final (i, tool) in tools.indexed) ...[
                              if (i > 0)
                                const SizedBox(
                                    height: 16,
                                    child: VerticalDivider(
                                        width: 1, color: Color(0xffdce7f4))),
                              Tooltip(
                                  message: tool.$3,
                                  child: TextButton(
                                    onPressed: tool.$4,
                                    style: TextButton.styleFrom(
                                      foregroundColor: NetPilotTheme.brand,
                                      minimumSize: const Size(48, 44),
                                      padding: EdgeInsets.symmetric(
                                          horizontal: compact ? 6 : 12),
                                      tapTargetSize:
                                          MaterialTapTargetSize.padded,
                                      textStyle: Theme.of(context)
                                          .textTheme
                                          .labelLarge
                                          ?.copyWith(
                                              fontSize: 13,
                                              fontWeight: FontWeight.w700),
                                    ),
                                    child: narrow
                                        ? Icon(tool.$1,
                                            semanticLabel: tool.$2, size: 19)
                                        : Row(
                                            mainAxisSize: MainAxisSize.min,
                                            children: [
                                                if (!compact) ...[
                                                  Icon(tool.$1, size: 17),
                                                  const SizedBox(width: 6)
                                                ],
                                                Text(tool.$2, maxLines: 1),
                                              ]),
                                  )),
                            ],
                          ]),
                        ),
                      ]),
                  ]);
                })),
                if (action != null) ...[
                  const SizedBox(width: 8),
                  ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 130),
                    child: action,
                  ),
                ],
              ]),
            )),
        body: SafeArea(
            child: Column(children: [
          Expanded(
              child: LayoutBuilder(
                  builder: (context, box) => SingleChildScrollView(
                        child:
                            AtlasViewport(height: box.maxHeight, child: child),
                      ))),
          if (controls != null && action == null)
            controls(context, localOperationInProgress: false, compact: true),
        ])));
    if (!context.t.isDesktop) return screen;
    void close() {
      Navigator.maybePop(context);
    }

    return CallbackShortcuts(
      bindings: {
        for (final key in DesktopNavigationShortcuts.back) key: close,
      },
      // The live canvas owns initial focus so paging works before a click.
      // Back still bubbles here from the canvas and the toolbar.
      child: screen,
    );
  }
}

/// A viewport onto the retained connections, never a list of policy candidates.
/// Keep selection bound to the observed session and flow, not the slot on screen.
class _HomeRouteAtlas extends StatefulWidget {
  const _HomeRouteAtlas({
    required this.host,
    required this.returnedFocus,
    required this.onExpand,
    required this.projection,
    required this.producer,
    required this.lines,
    required this.allLines,
    required this.filter,
    required this.emptySelection,
    required this.reviewRoutes,
    required this.filters,
    required this.wide,
    required this.book,
    required this.telemetry,
    super.key,
    required this.onBrowse,
    required this.onInspect,
    required this.onResetFilter,
  });
  final HomeLiveConnections host;
  final HomeMapFocus? returnedFocus;
  final ValueChanged<HomeMapFocus> onExpand;
  final String? producer;
  final _LiveConnectionProjection projection;
  final List<HomeNetworkConnection> lines, allLines;
  final HomeConnectionFilter filter;
  final String? emptySelection;
  final VoidCallback? reviewRoutes;
  final Widget filters;
  final bool wide, book;
  final ValueListenable<LiveConnectionTelemetrySnapshot?> telemetry;
  final VoidCallback onBrowse;
  final ValueChanged<HomeNetworkConnection> onInspect;
  final VoidCallback onResetFilter;
  @override
  State<_HomeRouteAtlas> createState() => _HomeRouteAtlasState();
}

class _HomeRouteAtlasState extends State<_HomeRouteAtlas> {
  int _page = 0;
  // A new sample can reorder sockets without changing the displayed topology.
  // Keep existing destinations and their exits in place while the user taps.
  final _slots = <(TargetIdentityView, String)>[];
  final _exitSlots = <String>[];
  bool get _compact =>
      NetPilotLayout.compactControlsOf(MediaQuery.sizeOf(context));
  bool get _full => widget.host.fullscreen;
  String? _lineId;
  String? _hub;
  bool _comparing = false;
  bool get _fresh => widget.host.observationNotice == null;
  String _text(String zh, String en) => context.t.isZh ? zh : en;
  String _exit(HomeNetworkConnection line) {
    final direct = _text('直连', 'Direct');
    final unknown = _text('出口待确认', 'Exit unconfirmed');
    if (line.direct) return direct;
    final name = line.hops.lastOrNull;
    if (name == null) return unknown;
    // User-defined node names can be identical to the translated labels.
    return name == direct || name == unknown
        ? '${_text('节点', 'Node')} · $name'
        : name;
  }

  HomeMapFocus get _focus => (
        filter: widget.filter,
        comparing: _comparing,
        producer: widget.producer,
        lineId: _lineId,
        relay: _hub,
        slots: List.unmodifiable(_slots),
        exits: List.unmodifiable(_exitSlots),
      );

  void openMap() {
    if (!_full) widget.onExpand(_focus);
  }

  Future<void> _explain() async {
    final controls = ConnectionControlsScope.maybeOf(context);
    final title = _text('读懂线路图', 'Reading the map');
    final close = _text('关闭图例', 'Close map guide');
    final done = _text('知道了', 'Got it');
    final tips = [
      (
        _blue,
        Icons.horizontal_rule_rounded,
        _text('代理节点 · 数字表示近期连接数',
            'Proxy exit · The number is its recent connection count.')
      ),
      (
        _green,
        Icons.horizontal_rule_rounded,
        _text('直连 · 未经过代理节点', 'Direct · No proxy exit on this path.')
      ),
      (
        _red,
        Icons.more_horiz_rounded,
        _text('需关注 · 红色虚线表示连接出错或反复未见回传，橙色表示下载速率持续下降',
            'Red dashes flag a connection to check. Amber indicates a drop in download speed.')
      ),
      (
        NetPilotTheme.selectedRoute,
        Icons.auto_awesome_rounded,
        _text(
            '智能选线 · 紫色分支表示 NetPilot 为这次连接改选了出口。点选目标，再点双箭头对比原线路和实际出口。试用线路的效果还在观察中。',
            'Smart routes · Violet branches show exits selected by NetPilot. Select a destination and tap its badge to compare routes. A trial does not establish a speed gain.')
      ),
      (
        _muted,
        Icons.info_outline_rounded,
        _text('点出口看分组，点目标看收发记录。动态光点表示近期有传输活动。底图不代表地理位置。',
            'Tap an exit for its group, or a target for traffic details. Moving pulses indicate recent transfers. The background does not show geographic locations.')
      )
    ];
    final owner = widget.producer;
    final review = await showModalBottomSheet<bool>(
        context: context,
        useSafeArea: true,
        isScrollControlled: true,
        barrierColor: const Color(0x4d0c2549),
        backgroundColor: Colors.transparent,
        elevation: 0,
        showDragHandle: false,
        sheetAnimationStyle:
            ExperienceMotion.inspection(context) == Duration.zero
                ? AnimationStyle.noAnimation
                : null,
        builder: (sheet) => BackdropFilter(
            filter: ImageFilter.blur(sigmaX: 4, sigmaY: 4),
            child: Material(
                color: Colors.white,
                clipBehavior: Clip.antiAlias,
                borderRadius:
                    const BorderRadius.vertical(top: Radius.circular(30)),
                child: Padding(
                    padding: const EdgeInsets.fromLTRB(10, 15, 10, 12),
                    child: connectionAwareBottomSheet(sheet,
                        controlsBuilder: controls,
                        child: SingleChildScrollView(
                            padding: const EdgeInsets.symmetric(horizontal: 10),
                            child: Column(
                                crossAxisAlignment: CrossAxisAlignment.stretch,
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  Row(children: [
                                    Expanded(child: Text(title, style: _title)),
                                    HomeNetworkInspectionCloseButton(
                                        label: close)
                                  ]),
                                  const SizedBox(height: 8),
                                  for (final (i, (color, icon, tip))
                                      in tips.indexed) ...[
                                    if (i > 0)
                                      const Divider(
                                          height: 1, color: Color(0xffdce6f3)),
                                    Padding(
                                        padding: const EdgeInsets.symmetric(
                                            vertical: 13),
                                        child: Row(children: [
                                          Icon(icon, color: color, size: 23),
                                          const SizedBox(width: 12),
                                          Expanded(
                                              child: Text(tip,
                                                  style: _meta.copyWith(
                                                      fontSize: 14,
                                                      height: 1.55,
                                                      color: i == 3
                                                          ? _blue
                                                          : _muted)))
                                        ]))
                                  ],
                                  const SizedBox(height: 10),
                                  if (widget.reviewRoutes != null)
                                    TextButton.icon(
                                      key: const Key('atlas-guide-review'),
                                      onPressed: () =>
                                          Navigator.pop(sheet, true),
                                      icon: const Icon(Icons.route_outlined),
                                      label: Text(_text(
                                          '查看选路依据', 'Review route choices')),
                                    ),
                                  FilledButton(
                                      onPressed: () => Navigator.pop(sheet),
                                      style: FilledButton.styleFrom(
                                          backgroundColor: _blue,
                                          minimumSize: const Size(48, 46),
                                          shape: RoundedRectangleBorder(
                                              borderRadius:
                                                  BorderRadius.circular(15))),
                                      child: Text(done))
                                ])))))));
    if (review == true && mounted && owner == widget.producer && _fresh) {
      widget.reviewRoutes?.call();
    }
  }

  void _clear() {
    _hub = null;
    _lineId = null;
    _comparing = false;
  }

  void _initialSelection([HomeMapFocus? focus]) {
    _page = 0;
    _clear();
    if (focus != null) {
      if (focus.producer != widget.producer || focus.filter != widget.filter) {
        return;
      }
      _slots
        ..clear()
        ..addAll(focus.slots);
      _exitSlots
        ..clear()
        ..addAll(focus.exits);
      if (focus.relay case final relay?) {
        if (widget.lines.any((line) => _exit(line) == relay)) _hub = relay;
      } else if (focus.lineId case final id?) {
        final line = widget.lines.where((l) => l.id == id).firstOrNull;
        _lineId = line?.id;
        _comparing = focus.comparing &&
            line != null &&
            homeNetworkRouteComparison(context, line) != null;
      }
      return;
    }
    // Keep a multi-route filter as an overview until a destination is chosen.
    // Several sockets can still represent a single target and exit.
    final first = widget.lines.firstOrNull;
    final oneRoute = widget.filter != HomeConnectionFilter.all &&
        first != null &&
        widget.lines.every((line) =>
            line.target == first.target &&
            line.direct == first.direct &&
            line.hops.lastOrNull == first.hops.lastOrNull);
    if (oneRoute) {
      _lineId = first.id;
      _comparing = widget.filter == HomeConnectionFilter.rerouted &&
          homeNetworkRouteComparison(context, first) != null;
    }
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (!_initialized) {
      _initialized = true;
      _initialSelection(widget.host.initialFocus);
    }
    // The expanded route owns its own scroll view. On entry or when its
    // viewport changes, reveal an existing selection in the new layout.
    if (_full) {
      final size = MediaQuery.sizeOf(context);
      if (_fullWindow != size && (_lineId != null || _hub != null)) {
        _revealPanel(reflow: true);
      }
      _fullWindow = size;
    }
  }

  bool _initialized = false;
  Size? _fullWindow;

  @override
  void didUpdateWidget(_HomeRouteAtlas old) {
    super.didUpdateWidget(old);
    if (!identical(widget.returnedFocus, old.returnedFocus)) {
      // The status action can be several screens below the map. Back is
      // not a request to scroll past it. Only bring a new choice into view.
      final before = (old.filter, _lineId, _hub, _comparing);
      _initialSelection(widget.returnedFocus);
      if (before != (widget.filter, _lineId, _hub, _comparing)) {
        _revealPanel(reflow: true);
      }
    } else if (old.filter != widget.filter ||
        old.host.appFilter != widget.host.appFilter) {
      _initialSelection();
      if (_full) _revealPanel(reflow: true);
    } else if ((old.producer != null &&
            widget.producer != old.producer &&
            _fresh) ||
        _lineId != null && !widget.lines.any((l) => l.id == _lineId) ||
        _hub != null && !widget.lines.any((l) => _exit(l) == _hub)) {
      _clear();
    } else if (!_full &&
        (old.wide != widget.wide || old.book != widget.book) &&
        (_lineId != null || _hub != null)) {
      // The bottom sheet and the side panel have different scroll anchors.
      // Re-establish the map first when a fold moves the selected path.
      _revealPanel(reflow: true);
    }
  }

  void _returnToMap() {
    setState(_clear);
    if (_full || !widget.wide) {
      _revealPanel(reflow: true);
    }
  }

  void _revealPanel({bool reflow = false}) {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final focused = _lineId != null || _hub != null;
      if (reflow || focused) {
        final showMap = widget.wide || !focused || (reflow && !_full);
        Scrollable.ensureVisible(context,
            alignment: showMap ? 0 : 1,
            alignmentPolicy: showMap
                ? ScrollPositionAlignmentPolicy.keepVisibleAtStart
                : ScrollPositionAlignmentPolicy.keepVisibleAtEnd,
            duration:
                reflow ? Duration.zero : ExperienceMotion.transition(context),
            curve: ExperienceMotion.curve);
      }
    });
  }

  bool locate(HomeNetworkConnection requested) {
    if (!_fresh) return false;
    final line = widget.lines
        .where((l) =>
            l.id == requested.id &&
            l.target == requested.target &&
            l.observation.createdAt == requested.observation.createdAt)
        .firstOrNull;
    if (line == null) return false;
    _select(line, compare: true);
    Scrollable.ensureVisible(context, alignment: 0);
    return true;
  }

  void _pick(HomeNetworkConnection line) {
    if (line.id == _lineId) return _returnToMap();
    _select(line, compare: widget.filter == HomeConnectionFilter.rerouted);
  }

  void _select(HomeNetworkConnection line, {required bool compare}) {
    setState(() {
      _clear();
      _lineId = line.id;
      _comparing = compare && homeNetworkRouteComparison(context, line) != null;
    });
    _revealPanel();
  }

  void _pickRelay(String name) {
    if (_hub == name) return _returnToMap();
    setState(() {
      _clear();
      _hub = name;
    });
    _revealPanel();
  }

  // Group only flows with the same transport, host, port and observed exit.
  // The selected flow keeps its identity for actions and inspection.
  List<List<HomeNetworkConnection>> _pages(
      Map<String, List<HomeNetworkConnection>> groups,
      int limit,
      HomeNetworkConnection? selected) {
    if (_comparing && selected != null) {
      return [
        [selected]
      ];
    }
    final distinct = <(TargetIdentityView, String), HomeNetworkConnection>{};
    for (final line in widget.lines) {
      final key = (line.target, _exit(line));
      final old = distinct[key];
      if (old == null ||
          old != selected &&
              (line == selected || _priority(line) > _priority(old))) {
        distinct[key] = line;
      }
    }
    _slots.removeWhere((key) => !distinct.containsKey(key));
    _exitSlots.removeWhere((key) => !groups.containsKey(key));
    final previous = _slots.toSet();
    final previousExits = _exitSlots.toSet();
    _slots.addAll(distinct.keys.where((key) => !previous.contains(key)));
    _exitSlots.addAll(groups.keys.where((key) => !previousExits.contains(key)));
    final order = {for (final (i, k) in _slots.indexed) k: i};
    final pages = <List<HomeNetworkConnection>>[];
    final remaining = {for (final key in _slots) distinct[key]!};
    while (remaining.isNotEmpty) {
      final exits = <String>{};
      final page = <HomeNetworkConnection>[];
      void take(HomeNetworkConnection line) {
        if (page.length >= limit ||
            page.contains(line) ||
            !remaining.contains(line)) {
          return;
        }
        final name = _exit(line);
        if (exits.length >= 3 && !exits.contains(name)) return;
        exits.add(name);
        page.add(line);
      }

      // Keep the same overview on expansion. Make room for the other
      // exits even if one busy exit owns most of the newest connections.
      // In full screen, a selected target stays on its existing page.
      if (pages.isEmpty) {
        if (!_full && selected != null) take(selected);
        if (!_full && groups[_hub] != null) {
          take(distinct[(groups[_hub]!.first.target, _hub)]!);
        }
        for (final line in remaining) {
          if (_priority(line) > 0 &&
              (limit > 3 || !exits.contains(_exit(line)))) {
            take(line);
          }
          if (page.length >= 2) break;
        }
      }
      for (final line in remaining) {
        if (exits.length >= 3 || page.length == limit) break;
        if (!exits.contains(_exit(line))) take(line);
      }
      for (final line in remaining) {
        if (page.length >= limit) break;
        take(line);
      }
      final names = _exitSlots.where(exits.contains).toList();
      if (names.length == 3 && page.any((l) => l.direct)) {
        final direct = _text('直连', 'Direct');
        names.remove(direct);
        names.insert(1, direct);
      }
      page.sort((a, b) {
        final x = _exit(a), y = _exit(b);
        if (x != y) return names.indexOf(x).compareTo(names.indexOf(y));
        return order[(a.target, x)]!.compareTo(order[(b.target, y)]!);
      });
      pages.add(page);
      if (!_full) break;
      remaining.removeAll(page);
    }
    return pages;
  }

  int _priority(HomeNetworkConnection line) => _needsCheck(line)
      ? 2
      : _rerouted(line)
          ? 1
          : 0;
  bool _needsCheck(HomeNetworkConnection line) =>
      homeConnectionAttention(line, widget.host.scene);
  TargetBrand? _brand(HomeNetworkConnection line) =>
      line.target.kind == 'domain'
          ? TargetBrand.lookup(line.target.value)
          : null;

  Widget _icon(HomeNetworkConnection line, {double size = 23}) {
    if (_brand(line) case final brand?) return brand.icon(size);
    final host = line.target.value;
    return ValueListenableBuilder(
        valueListenable: widget.telemetry,
        builder: (context, live, _) {
          final owner = live?.ownerFor(line.observation);
          if (owner?.packageName != null && widget.host.loadAppIcon != null) {
            return AppLauncherIcon(
                packageName: owner!.packageName,
                uid: owner.uid,
                size: size,
                load: widget.host.loadAppIcon);
          }
          if (line.target.kind != 'domain' || host.isEmpty) {
            return Icon(Icons.language_rounded,
                color: NetPilotTheme.brand, size: size);
          }
          return TargetDomainMark(host: host, size: _compact ? 16 : 19);
        });
  }

  static const _muted = Color(0xff536b8d);
  static const _blue = Color(0xff165bfc);
  static const _green = Color(0xff00a58b);
  static const _red = Color(0xffeb5048);
  TextStyle get _title => TextStyle(
      fontSize: _compact ? 16 : 18,
      height: 1.3,
      letterSpacing: -.35,
      fontWeight: FontWeight.w700,
      color: NetPilotTheme.ink);
  static const _meta = TextStyle(
      fontSize: 12, height: 1.4, color: _muted, fontWeight: FontWeight.w500);

  List<HomeNetworkConnection> _matching(HomeNetworkConnection line) =>
      widget.lines
          .where((l) =>
              l.target == line.target &&
              _exit(l) == _exit(line) &&
              _rerouted(l) == _rerouted(line) &&
              _needsCheck(l) == _needsCheck(line) &&
              (!_rerouted(line) ||
                  l.observation.routeDecision?.reason ==
                      line.observation.routeDecision?.reason))
          .toList();
  String _count(int n) =>
      _text('$n 条连接', n == 1 ? '1 connection' : '$n connections');
  Widget _sum(List<HomeNetworkConnection> lines,
          Widget Function(String bytes) builder) =>
      ValueListenableBuilder(
          valueListenable: widget.telemetry,
          builder: (_, live, __) {
            final bytes = lines.fold<int>(
                0,
                (n, l) =>
                    n +
                    (live?.countersFor(l.observation)?.download ??
                        l.observation.downloadBytes));
            return builder(formatByteCount(bytes));
          });

  String _routeBadge(HomeNetworkConnection line) =>
      switch (line.observation.routeDecision?.reason) {
        RuntimeRouteChangeReason.fallback => _text('备用接管', 'Backup'),
        RuntimeRouteChangeReason.trial => _text('试用线路', 'Trial'),
        RuntimeRouteChangeReason.transferComparison =>
          _text('传输优选', 'Optimized'),
        _ => _text('智能选线', 'Smart route'),
      };

  String _alertStatus(HomeNetworkConnection line) {
    if (line.transfer?.recentDownloadRateDropped == true) {
      return _text('速率下降', 'Rate dropped');
    }
    if (line.observation.noReplySignal) {
      return _text('多次未见回传', 'Repeatedly unanswered');
    }
    return switch (line.observation.reason.trim().toLowerCase()) {
      'timeout' || 'deadline exceeded' => _text('连接超时', 'Timed out'),
      'connection refused' => _text('连接被拒绝', 'Connection refused'),
      'tcp_response_timeout' => _text('TLS 响应超时', 'TLS timeout'),
      'pre-connect candidate failed before winner' =>
        _text('候选未连通', 'Candidate failed'),
      _ => _text('建议检查', 'Check connection'),
    };
  }

  Widget _tag(HomeNetworkConnection line, {bool compare = false}) {
    final alert = _needsCheck(line);
    final slow = alert && line.transfer?.recentDownloadRateDropped == true;
    final color = alert
        ? slow
            ? NetPilotTheme.caution
            : NetPilotTheme.problem
        : NetPilotTheme.selectedRoute;
    final active = compare && _comparing;
    final ink = active ? Colors.white : color;
    return DecoratedBox(
        decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(8),
            color: active
                ? color
                : alert
                    ? color.withValues(alpha: .09)
                    : NetPilotTheme.selectedRouteSurface),
        child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 5),
            child: Row(mainAxisSize: MainAxisSize.min, children: [
              if (compare) ...[
                Icon(
                    active
                        ? Icons.unfold_less_rounded
                        : Icons.compare_arrows_rounded,
                    color: ink,
                    size: 15),
                const SizedBox(width: 4),
              ],
              Text(alert ? _text('需关注', 'Check') : _routeBadge(line),
                  style: TextStyle(
                      height: 1.15,
                      fontSize: 11,
                      color: ink,
                      fontWeight: FontWeight.w600)),
            ])));
  }

  // Keep the exit or transfer total legible when the secondary count cannot fit.
  Widget _caption(String full, String short, {Color color = _muted}) =>
      LayoutBuilder(builder: (context, box) {
        final style = _meta.copyWith(color: color);
        final measure = TextPainter(
            text: TextSpan(
                text: full,
                style: DefaultTextStyle.of(context).style.merge(style)),
            textDirection: Directionality.of(context),
            textScaler: MediaQuery.textScalerOf(context),
            maxLines: 1)
          ..layout(maxWidth: box.maxWidth);
        final compact = measure.didExceedMaxLines;
        measure.dispose();
        return Text(compact ? short : full,
            semanticsLabel: full,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: style);
      });

  Widget _record(HomeNetworkConnection line,
      {bool grouped = false, double? height, bool outsideMap = false}) {
    final matches = grouped ? _matching(line) : [line];
    return InkWell(
        onTap: outsideMap
            ? () => widget.host.onInspectLine(line)
            : () => _pick(line),
        borderRadius: BorderRadius.circular(12),
        child: Container(
            height: height ?? (widget.wide || widget.book ? 62 : 54),
            decoration: const BoxDecoration(
                border: Border(bottom: BorderSide(color: Color(0xffe6eef8)))),
            child: Row(children: [
              Container(
                  width: _compact ? 32 : 38,
                  height: _compact ? 32 : 38,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                      borderRadius: BorderRadius.circular(12),
                      color: const Color(0xffeff4fb)),
                  child: _icon(line, size: _compact ? 18 : 22)),
              SizedBox(width: _compact ? 8 : 10),
              Expanded(
                  child: Column(
                      mainAxisSize: MainAxisSize.min,
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                    Text(line.target.value,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: _title.copyWith(
                            fontSize: _compact ? 13 : 14,
                            letterSpacing: -.15,
                            fontWeight:
                                _compact ? FontWeight.w600 : FontWeight.w700)),
                    const SizedBox(height: 3),
                    _caption(
                        '${_exit(line)} · ${grouped ? _count(matches.length) : "${line.target.protocol.toUpperCase()} ${line.target.port}"}',
                        _exit(line))
                  ])),
              const SizedBox(width: 4),
              if (_needsCheck(line) || _rerouted(line))
                _tag(line)
              else
                _sum(matches, (bytes) => Text('↓ $bytes', style: _meta)),
              const SizedBox(width: 6),
              const Icon(Icons.chevron_right_rounded, size: 18, color: _muted),
            ])));
  }

  Widget _heading(String title, String action,
          {int? total, VoidCallback? review}) =>
      Row(children: [
        Expanded(
            child: total == null
                ? Text(title,
                    style: _title, maxLines: 1, overflow: TextOverflow.ellipsis)
                : Text.rich(
                    TextSpan(text: title, children: [
                      TextSpan(
                          text: '  $total', style: _meta.copyWith(fontSize: 14))
                    ]),
                    style: _title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis)),
        TextButton(
            key: review == null ? null : const Key('atlas-choice-summary'),
            onPressed: review ?? widget.onBrowse,
            style: TextButton.styleFrom(
                foregroundColor: _blue,
                padding: EdgeInsets.zero,
                minimumSize: const Size(48, 40)),
            child: Row(mainAxisSize: MainAxisSize.min, children: [
              Text(action,
                  style: TextStyle(
                      fontSize: _compact ? 12 : 13,
                      fontWeight: FontWeight.w600)),
              const Icon(Icons.chevron_right_rounded, size: 17),
            ]))
      ]);

  Widget _metrics({bool dense = false}) {
    final history = widget.host.throughput;
    // The list control on the map already opens every connection.
    // Put the decision review next to the live sample it explains.
    final review = !_full &&
            _fresh &&
            widget.filter == HomeConnectionFilter.all &&
            widget.lines.any((line) =>
                line.observation.routeSource != RuntimeRouteSource.unknown &&
                line.observation.routeDecision?.review != null)
        ? widget.reviewRoutes
        : null;
    final compact = dense || MediaQuery.sizeOf(context).width < 380;
    Widget volumes() => ValueListenableBuilder(
        valueListenable: widget.telemetry,
        builder: (context, sample, _) {
          final total = sample?.sessionTraffic;
          if (total == null) {
            return Text(_text('等待速率采样', 'Waiting for a rate sample'),
                style: _meta);
          }
          return Wrap(spacing: 18, runSpacing: 6, children: [
            Text(
                '${_text("已接收", "Received")}  ${formatByteCount(total.download)}'),
            Text('${_text("已发送", "Sent")}  ${formatByteCount(total.upload)}'),
          ]);
        });
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      _heading(
          _text('实时流量', 'Traffic'),
          review != null
              ? _text('选路依据', 'Route choices')
              : widget.wide || widget.book
                  ? _text('连接列表', 'Connections')
                  : _count(widget.lines.length),
          review: review),
      SizedBox(
          height: widget.book
              ? 10
              : compact
                  ? 0
                  : 4),
      if (history == null)
        volumes()
      else
        ValueListenableBuilder(
            valueListenable: history,
            builder: (_, samples, __) => samples.length < 2
                ? volumes()
                : ThroughputSparkline(
                    samples: samples,
                    atlas: true,
                    chartHeight: widget.book
                        ? 50
                        : compact
                            ? 28
                            : 38))
    ]);
  }

  Widget _close() => IconButton(
      key: const Key('route-clear'),
      onPressed: _returnToMap,
      tooltip: _text('返回线路总览', 'Back to overview'),
      icon: const Icon(Icons.close_rounded, color: _muted, size: 21));

  Future<void> _showEndpoint(TargetIdentityView target) async {
    final zh = context.t.isZh;
    final addressStyle =
        _title.copyWith(fontSize: 16, fontWeight: FontWeight.w600);
    final copy = await showDialog<bool>(
      context: context,
      builder: (dialog) => AlertDialog(
        scrollable: true,
        title: Text(zh ? '连接目标' : 'Destination'),
        content: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            SelectableText(target.value, style: addressStyle),
            const SizedBox(height: 8),
            Text(
                [
                  target.protocol.toUpperCase(),
                  if (target.port > 0)
                    zh ? '端口 ${target.port}' : 'Port ${target.port}',
                  if (target.family == 'ipv4' || target.family == 'ipv6')
                    targetAddressFamily(dialog, target.family),
                ].join('  ·  '),
                style: _meta),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dialog, false),
            child: Text(zh ? '关闭' : 'Close'),
          ),
          FilledButton.icon(
            key: const Key('route-copy-address'),
            onPressed: () => Navigator.pop(dialog, true),
            icon: const Icon(Icons.copy_rounded, size: 16),
            label: Text(zh ? '复制完整地址' : 'Copy full address'),
          ),
        ],
      ),
    );
    if (mounted && copy == true) await copyTargetEndpoint(context, target);
  }

  Widget _lineDetail(HomeNetworkConnection line) {
    final host = widget.host;
    final check =
        _fresh && canVerifyObservedTarget(line.target) ? host.onCheck : null;
    final adjust = _fresh ? host.onAdjustRouting : null;
    final changed = _rerouted(line);
    final comparison = homeNetworkRouteComparison(context, line);
    final alert = _needsCheck(line);
    final selectionNote =
        homeSelectionEvidence(context, line, compact: !widget.wide);
    final reason = changed && selectionNote == null
        ? homeRouteReason(context, line)
        : null;
    // YAML identifies the observed exit, even when the original candidate
    // won. It carries neither the authorization snapshot nor a failed dial.
    final keptProxy = line.observation.routeSource == RuntimeRouteSource.yaml &&
        line.observation.rule.trim().toUpperCase() == 'MATCH' &&
        line.exitNodeId != null &&
        !line.direct &&
        line.observation.routeDecision?.originalAdapter != 'DIRECT';
    final proxyNote = keptProxy
        ? _text('沿用原代理，未记录与直连的比较结果。',
            'Original proxy kept. No direct comparison recorded.')
        : null;
    final choiceColor = HomeRouteOutcome.of(line.observation).color;
    final note = selectionNote != null
        ? Semantics(
            button: true,
            label: _text('查看选路依据', 'View route evidence'),
            child: InkWell(
                key: const Key('route-selection-evidence'),
                borderRadius: BorderRadius.circular(12),
                onTap: () => widget.onInspect(line),
                child: ConstrainedBox(
                    constraints: const BoxConstraints(minHeight: 48),
                    child: Padding(
                        padding: const EdgeInsets.symmetric(vertical: 4),
                        child: Row(children: [
                          Icon(
                              line.observation.routeDecision?.review?.basis ==
                                      RuntimeSelectionBasis.tlsRace
                                  ? Icons.bolt_rounded
                                  : Icons.alt_route_rounded,
                              size: 17,
                              color: choiceColor),
                          const SizedBox(width: 6),
                          Expanded(
                              child: Text(selectionNote,
                                  style: _meta.copyWith(
                                      color: choiceColor,
                                      fontWeight: FontWeight.w600,
                                      height: 1.35))),
                          const SizedBox(width: 3),
                          Icon(Icons.chevron_right_rounded,
                              size: 17, color: choiceColor),
                        ])))))
        : proxyNote == null
            ? null
            : Text(proxyNote, key: const Key('route-kept-proxy'), style: _meta);
    final status = alert
        ? _alertStatus(line)
        : line.quality == HomeNetworkConnectionQuality.twoWay
            ? _text('双向收发', 'Two-way traffic')
            : line.observation.uploadBytes > 0 &&
                    line.observation.downloadBytes == 0
                ? _text('仅见发送', 'Sent only')
                : _text('待确认', 'Unconfirmed');
    void compare() => setState(() => _comparing = !_comparing);
    final compareHint = _comparing
        ? _text('收起线路对比', 'End comparison')
        : _text('对比原线路与实际线路', 'Compare routes');
    final badge = comparison == null
        ? _tag(line)
        : Semantics(
            button: true,
            toggled: _comparing,
            child: Tooltip(
                message: compareHint,
                child: InkWell(
                    key: const Key('route-compare'),
                    onTap: compare,
                    borderRadius: BorderRadius.circular(12),
                    child: Container(
                        height: 48,
                        alignment: Alignment.center,
                        padding: const EdgeInsets.symmetric(horizontal: 4),
                        child: _tag(line, compare: true)))));
    final showCheck = check != null && (alert || adjust == null);
    Widget? secondaryAction, secondaryIcon;
    if (check != null && adjust != null) {
      final key = Key(showCheck ? 'route-adjust' : 'route-check');
      final label =
          showCheck ? _text('调整选路', 'Routing') : _text('检查访问', 'Check');
      final icon = Icon(
          showCheck ? Icons.route_outlined : Icons.monitor_heart_outlined,
          size: 21);
      void perform() => (showCheck ? adjust : check)(line.target);
      secondaryIcon = IconButton(
          key: key,
          tooltip: label,
          onPressed: perform,
          color: _blue,
          icon: icon);
      secondaryAction = widget.wide || widget.book
          ? TextButton.icon(
              key: key, onPressed: perform, icon: icon, label: Text(label))
          : secondaryIcon;
    }
    final title = Row(children: [
      Expanded(
        child: Tooltip(
          message: _text('查看完整地址', 'Show full address'),
          child: InkWell(
            key: const Key('route-show-address'),
            borderRadius: BorderRadius.circular(12),
            onTap: () => _showEndpoint(line.target),
            child: ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 48),
              child: Row(children: [
                _icon(line, size: _compact ? 20 : 24),
                SizedBox(width: _compact ? 6 : 9),
                Flexible(
                    child: Text(line.target.value,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: widget.wide
                            ? _title.copyWith(fontSize: _compact ? 14 : 16)
                            : _title)),
                const Icon(Icons.chevron_right_rounded,
                    size: 16, color: _muted),
              ]),
            ),
          ),
        ),
      ),
      if (alert || changed) badge,
      if (!widget.book && !widget.wide && secondaryAction != null)
        secondaryAction,
      if (widget.wide || !widget.book) _close()
    ]);
    final transport =
        '${line.target.protocol.toUpperCase()} · ${line.target.port}';
    final info = Text(
        widget.wide
            ? '$transport   ·   $status'
            : widget.book
                ? '$transport   │  ${comparison ?? _exit(line)}'
                : '$transport   │  ${comparison ?? _exit(line)}  │ $status',
        style: _meta,
        maxLines: 2,
        overflow: TextOverflow.ellipsis);
    final totals = ValueListenableBuilder(
        valueListenable: widget.telemetry,
        builder: (context, sample, _) {
          final reading = homeInlineLineReadings(context, line,
              traffic: sample?.countersFor(line.observation));
          return Wrap(spacing: 22, runSpacing: 5, children: [
            for (final (down, label, value) in [
              (true, _text('收', 'Rx'), reading.received),
              (false, _text('发', 'Tx'), reading.sent)
            ])
              Flex(
                  direction: widget.wide ? Axis.vertical : Axis.horizontal,
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: widget.wide
                      ? CrossAxisAlignment.start
                      : CrossAxisAlignment.center,
                  children: [
                    Row(mainAxisSize: MainAxisSize.min, children: [
                      Icon(down ? Icons.south_rounded : Icons.north_rounded,
                          color: down ? _blue : _green, size: 15),
                      Text(' $label ', style: _meta)
                    ]),
                    if (widget.wide) const SizedBox(height: 6),
                    Text(value,
                        style: _title.copyWith(
                            fontSize: widget.wide && !_compact ? 17 : 14))
                  ])
          ]);
        });
    final button = FilledButton.styleFrom(
        minimumSize: const Size(48, 45),
        padding: const EdgeInsets.symmetric(horizontal: 8),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(15)),
        textStyle: Theme.of(context)
            .textTheme
            .labelLarge
            ?.copyWith(fontSize: 14, fontWeight: FontWeight.w600));
    final actions = Row(children: [
      Expanded(
          child: FilledButton.tonal(
              key: const Key('route-inspect'),
              onPressed: () => widget.onInspect(line),
              style: button.copyWith(
                  backgroundColor:
                      const WidgetStatePropertyAll(Color(0xffeaf1ff)),
                  foregroundColor: const WidgetStatePropertyAll(_blue)),
              child:
                  Row(mainAxisAlignment: MainAxisAlignment.center, children: [
                Flexible(child: Text(_text('选路记录', 'Details'))),
                const Icon(Icons.chevron_right_rounded, size: 18)
              ]))),
      if (check != null || adjust != null) ...[
        const SizedBox(width: 12),
        Expanded(
            child: FilledButton.icon(
                key: Key(showCheck ? 'route-check' : 'route-adjust'),
                style: button.copyWith(
                    backgroundColor: const WidgetStatePropertyAll(_blue),
                    elevation: const WidgetStatePropertyAll(3),
                    shadowColor:
                        const WidgetStatePropertyAll(Color(0x60165bfc))),
                onPressed: () => (showCheck ? check : adjust)!(line.target),
                icon: Icon(
                    showCheck
                        ? Icons.monitor_heart_outlined
                        : Icons.route_outlined,
                    size: 18),
                label: Text(showCheck
                    ? _text('检查访问', 'Check')
                    : _text('调整选路', 'Routing'))))
      ]
    ]);
    if (widget.wide) {
      final original = homeOriginalRoute(context, line);
      return LayoutBuilder(builder: (context, box) {
        // A phone in landscape can have less than 180 dp of side panel
        // height. Keep the route, condition and secondary action visible
        // together. The full evidence remains available via route-inspect.
        if (box.maxHeight < 255) {
          return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                title,
                Expanded(
                    child: Row(children: [
                  Expanded(
                      child: Column(
                          mainAxisSize: MainAxisSize.min,
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                        Flexible(
                            child: Text(comparison ?? _exit(line),
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: _meta.copyWith(
                                    color: changed
                                        ? NetPilotTheme.selectedRoute
                                        : NetPilotTheme.ink,
                                    fontWeight: FontWeight.w600))),
                        const SizedBox(height: 3),
                        Flexible(
                            child: Text('$transport · $status',
                                style: _meta,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis)),
                      ])),
                  if (secondaryIcon != null) secondaryIcon,
                ])),
                const SizedBox(height: 5),
                actions,
              ]);
        }
        final dense = box.maxHeight < 500;
        final facts = Container(
            padding: EdgeInsets.symmetric(
                horizontal: dense ? 12 : 16, vertical: dense ? 6 : 12),
            decoration: BoxDecoration(
                color: const Color(0xffeff4fb),
                borderRadius: BorderRadius.circular(16)),
            child: Column(children: [
              if (reason != null) ...[
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 6),
                  child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Icon(Icons.auto_awesome_rounded,
                            size: 16, color: NetPilotTheme.selectedRoute),
                        const SizedBox(width: 7),
                        Expanded(
                            child: Text(reason,
                                style: _meta.copyWith(
                                    fontSize: 13,
                                    height: 1.4,
                                    color: NetPilotTheme.selectedRoute,
                                    fontWeight: FontWeight.w600))),
                      ]),
                ),
                const Divider(height: 12, color: NetPilotTheme.graphBorder),
              ] else if (note != null) ...[
                note,
                const Divider(height: 12, color: NetPilotTheme.graphBorder),
              ],
              for (final (name, value) in [
                if (original != null && original != _exit(line))
                  (_text('原配置', 'Original'), original),
                (_text('实际出口', 'Exit'), _exit(line)),
                if (line.observation.rule.isNotEmpty)
                  (_text('匹配规则', 'Rule'), line.observation.rule),
                if (homeConnectionTime(context, line.observation)
                    case final time?)
                  time,
              ])
                Padding(
                    padding: EdgeInsets.symmetric(vertical: dense ? 4 : 9),
                    child: Row(children: [
                      Text(name, style: _meta),
                      const SizedBox(width: 10),
                      Expanded(
                          child: Text(value,
                              textAlign: TextAlign.end,
                              style: _meta.copyWith(
                                  fontSize: 13, color: NetPilotTheme.ink)))
                    ]))
            ]));
        // Keep close and the primary actions anchored even if a long rule or
        // an IPv6 address forces the evidence to wrap in a short side panel.
        final body = SingleChildScrollView(
            primary: false,
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  info,
                  SizedBox(height: dense ? 10 : 22),
                  facts,
                  SizedBox(height: dense ? 12 : 24),
                  if (alert && line.observation.noReplySignal) ...[
                    Text(
                        _text('同一路线多次仅见发送。应用可能只需上报数据，请结合实际访问判断。',
                            'Repeated sends without a reply. The app may only need to upload data. Check in the app.'),
                        style: _meta.copyWith(height: 1.45)),
                    const SizedBox(height: 10),
                  ],
                  totals,
                  if (secondaryAction != null)
                    Align(
                        alignment: Alignment.centerLeft,
                        child: secondaryAction),
                ]));
        return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              title,
              Expanded(child: body),
              const SizedBox(height: 8),
              actions,
            ]);
      });
    }
    final evidence =
        Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      title,
      info,
      const SizedBox(height: 6),
      totals,
      if (homeConnectionTime(context, line.observation)
          case (final label, final stamp))
        Padding(
            padding: const EdgeInsets.only(top: 4),
            child: Wrap(spacing: 8, children: [
              Text(label, style: _meta),
              Text(stamp, style: _meta)
            ])),
    ]);
    if (widget.book) {
      return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Expanded(child: evidence),
        const SizedBox(width: 32),
        Expanded(
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Expanded(child: Text(status, style: _title.copyWith(fontSize: 14))),
            if (secondaryAction != null) secondaryAction,
            _close(),
          ]),
          if (reason != null) Text(reason, style: _meta),
          if (note != null) note,
          const SizedBox(height: 12),
          actions
        ]))
      ]);
    }
    // Keep actions reachable when a long decision wraps on a phone.
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Expanded(
          child: SingleChildScrollView(
              primary: false,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  evidence,
                  if (note != null) ...[const SizedBox(height: 4), note]
                ],
              ))),
      const SizedBox(height: 4),
      actions,
      const SizedBox(height: 11),
    ]);
  }

  Widget _readout(
      HomeNetworkConnection? selected, List<HomeNetworkConnection>? group) {
    final host = widget.host;
    if (selected != null) return _lineDetail(selected);
    if (group != null) {
      final node = widget.projection.byId[group.first.exitNodeId];
      return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Row(children: [
          Expanded(
              child: Text('$_hub · ${group.length}',
                  maxLines: 1, overflow: TextOverflow.ellipsis, style: _title)),
          if (node != null)
            TextButton(
                onPressed: () => host.onInspectNode(node),
                child: Text(_text('出口详情', 'Exit details'))),
          _close()
        ]),
        Expanded(
            child: ListView.builder(
                key: ValueKey(('route-group-records', _hub!)),
                primary: false,
                padding: EdgeInsets.zero,
                itemCount: group.length,
                itemBuilder: (context, index) => _record(group[index]))),
      ]);
    }
    if (!_fresh) return Text(host.observationNotice!, style: _meta);
    if (!widget.wide && !widget.book) return _metrics();
    // The empty map still explains the selected filter. Use the same
    // app scope as the list for the explicitly labelled recent preview.
    final outsideMap = widget.lines.isEmpty && widget.allLines.isNotEmpty;
    final preview = outsideMap ? widget.allLines : widget.lines;
    final distinct = <(TargetIdentityView, String)>{};
    final recent = <HomeNetworkConnection>[];
    for (final priority in [2, 1, 0]) {
      for (final l in preview) {
        if (recent.length >= (widget.wide ? 6 : 2)) break;
        if (_priority(l) == priority && distinct.add((l.target, _exit(l)))) {
          recent.add(l);
        }
      }
    }
    final heading = _heading(
        outsideMap
            ? _text('全部连接', 'All connections')
            : switch (widget.filter) {
                HomeConnectionFilter.all => _text('近期连接', 'Recent'),
                HomeConnectionFilter.rerouted => _text('近期改选', 'Rerouted'),
                HomeConnectionFilter.attention => _text('需关注', 'Check'),
              },
        _text('查看全部', 'View all'),
        total: preview.length);
    Widget previewRow(HomeNetworkConnection line, {double? height}) =>
        _record(line,
            grouped: !outsideMap, outsideMap: outsideMap, height: height);
    if (widget.wide) {
      // This card shares the map's exact height. A complete-row preview
      // avoids a cut-off last record and a second scroll gesture on the home
      // screen. The heading always opens the full list.
      return LayoutBuilder(builder: (context, box) {
        final dense = box.maxHeight < 380 || (_compact && box.maxHeight < 420);
        final scale = MediaQuery.textScalerOf(context).scale(1);
        final minRow = scale > 1.1
            ? 62.0
            : _compact
                ? 49.0
                : 52.0;
        final divider = SizedBox(
            height: dense ? 14 : 26,
            child: const Divider(thickness: 1, color: Color(0xffdce6f3)));
        if (box.maxHeight < 242 * math.max(1, scale)) {
          return SingleChildScrollView(
              primary: false,
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    _metrics(dense: true),
                    divider,
                    heading,
                  ]));
        }
        return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _metrics(dense: dense),
              divider,
              heading,
              Expanded(child: LayoutBuilder(builder: (context, space) {
                final count =
                    math.min((space.maxHeight / minRow).floor(), recent.length);
                if (count == 0) return const SizedBox.shrink();
                final row = math.min(72.0, space.maxHeight / count);
                return Column(children: [
                  for (final l in recent.take(count))
                    previewRow(l, height: row),
                ]);
              })),
            ]);
      });
    }
    final records = Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [heading, for (final l in recent) previewRow(l)]);
    return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Expanded(child: _metrics()),
      Container(
          width: 1,
          height: 160,
          margin: const EdgeInsets.symmetric(horizontal: 26),
          color: const Color(0xffe2ecf8)),
      Expanded(child: records)
    ]);
  }

  Widget _graph(
      List<HomeNetworkConnection> displayed,
      Map<String, List<HomeNetworkConnection>> groups,
      HomeNetworkConnection? selected,
      double height) {
    final host = widget.host;
    final wide = widget.wide;
    final telemetry = widget.telemetry;
    final index = selected == null ? null : displayed.indexOf(selected);
    final original = selected != null && _comparing
        ? homeOriginalRoute(context, selected)
        : null;

    final sharedPorts = {
      for (final a in displayed)
        if (displayed.any((b) =>
            a.target.protocol != b.target.protocol &&
            targetEndpoint(a.target) == targetEndpoint(b.target)))
          targetEndpoint(a.target),
    };
    return AccessPathCircuit(
      height: height,
      horizontal: wide,
      selectedIndex: index,
      selectedRelay: _hub,
      originalRelay: original,
      onExpand: _full ? null : openMap,
      motionScope: widget.filter,
      motionTopology: widget.projection.topology,
      paths: [
        for (final line in displayed)
          (
            destination: sharedPorts.contains(targetEndpoint(line.target))
                ? '${line.target.protocol.toUpperCase()} ${targetEndpoint(line.target)}'
                : targetEndpoint(line.target),
            compactDestination: sharedPorts
                    .contains(targetEndpoint(line.target))
                ? '${line.target.protocol.toUpperCase()} ${targetEndpoint(line.target)}'
                : (line.target.port == 443 || displayed.length > 1) &&
                        !displayed.any((l) =>
                            l.target.value == line.target.value &&
                            l.target.port != line.target.port)
                    ? (wide || widget.book || selected == line && _comparing
                        ? line.target.value
                        : _brand(line)?.label(context.t.isZh) ??
                            line.target.value)
                    : targetEndpoint(line.target),
            relay: _exit(line),
            relayDetail: '${groups[_exit(line)]!.length}',
            color: homeConnectionAttention(line, host.scene)
                ? line.transfer?.recentDownloadRateDropped == true
                    ? NetPilotTheme.cautionBright
                    : _red
                : _rerouted(line)
                    ? NetPilotTheme.selectedRoute
                    : line.hops.isEmpty
                        ? NetPilotTheme.graphMuted
                        : line.direct
                            ? _green
                            : _blue,
            active: _fresh && line.observation.active,
            packet: null,
            direct: line.direct,
            problematic: homeConnectionAttention(line, host.scene),
            rerouted: _rerouted(line),
            onRelay: () => _pickRelay(_exit(line)),
            onDestination: () => _pick(line),
          )
      ],
      destinationIcon: (i) => _icon(displayed[i],
          size: _compact
              ? (wide || widget.book ? 21 : 19)
              : wide || widget.book
                  ? 26
                  : 23),
      destinationDetail: (i) {
        final line = displayed[i];
        final matches = _matching(line);
        final alert = _needsCheck(line);
        final label = alert
            ? _text('需关注', 'Check')
            : _rerouted(line)
                ? _routeBadge(line)
                : _count(matches.length);
        if (alert) {
          // Do not show the aggregate bytes of other connections as evidence
          // for the selected flow's warning.
          final slow = line.transfer?.recentDownloadRateDropped == true;
          return _caption(_alertStatus(line), label,
              color: slow ? NetPilotTheme.caution : NetPilotTheme.problem);
        }
        return _sum(
            matches,
            (bytes) => _caption('$label · ↓ $bytes', label,
                color: _rerouted(line) ? NetPilotTheme.selectedRoute : _muted));
      },
      liveReadings: _fresh ? telemetry : null,
      readPacket: !_fresh
          ? null
          : (i) {
              final line = displayed[i];
              final sample = telemetry.value
                      ?.packetSampleFor(line.observation) ??
                  line.transfer
                      ?.packetSampleAt(DateTime.now().millisecondsSinceEpoch);
              return sample == null ? null : (line.id, sample);
            },
      deviceLabel: _text('本机', 'Device'),
      deviceDetail: _text('最近记录', 'Recent'),
      readDeviceDetail: !_fresh
          ? null
          : () {
              final n =
                  telemetry.value?.activeCount ?? widget.projection.active;
              return _text('$n 条活跃', '$n active');
            },
      engineLabel: _text('分流引擎', 'Rules engine'),
      engineDetail:
          _fresh ? _text('已接管', 'In session') : _text('上次记录', 'Last read'),
      onDevice: host.onOpenProfile,
    );
  }

  Widget _circle(IconData icon, String label, VoidCallback callback) =>
      IconButton(
          tooltip: label,
          onPressed: callback,
          icon: Container(
              decoration: const BoxDecoration(
                  color: Color(0xfaffffff),
                  shape: BoxShape.circle,
                  boxShadow: [
                    BoxShadow(
                        color: Color(0x193066a1),
                        blurRadius: 15,
                        offset: Offset(0, 5))
                  ]),
              width: _compact ? 34 : 40,
              height: _compact ? 34 : 40,
              child: Icon(icon,
                  color: NetPilotTheme.ink, size: _compact ? 20 : 23)),
          padding: EdgeInsets.all(_compact ? 7 : 4));

  Widget _legend() => Tooltip(
      message: _text('读懂线路图', 'Reading the map'),
      child: InkWell(
          key: const Key('route-legend'),
          onTap: _explain,
          borderRadius: BorderRadius.circular(22),
          child: ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 48),
              child: Align(
                  alignment: Alignment.centerLeft,
                  child: FittedBox(
                      fit: BoxFit.scaleDown,
                      child: Container(
                          height: _compact ? 30 : 34,
                          padding: const EdgeInsets.symmetric(horizontal: 11),
                          decoration: BoxDecoration(
                              color: const Color(0xe6ffffff),
                              borderRadius: BorderRadius.circular(22)),
                          child: Row(mainAxisSize: MainAxisSize.min, children: [
                            for (final (name, ink) in [
                              (_text('代理', 'Proxy'), _blue),
                              (_text('直连', 'Direct'), _green),
                              if (widget.lines.any(_rerouted))
                                (
                                  _text('智能选线', 'Smart'),
                                  NetPilotTheme.selectedRoute
                                ),
                              (_text('需关注', 'Check'), _red)
                            ]) ...[
                              if (ink == NetPilotTheme.selectedRoute)
                                const Icon(Icons.auto_awesome_rounded,
                                    size: 14,
                                    color: NetPilotTheme.selectedRoute)
                              else if (ink == _red)
                                Row(children: [
                                  for (var i = 0; i < 3; i++)
                                    Container(
                                        width: 4,
                                        height: 2,
                                        margin: const EdgeInsets.only(right: 1),
                                        color: ink)
                                ])
                              else
                                Container(
                                    width: 14,
                                    height: 3,
                                    decoration: BoxDecoration(
                                        color: ink,
                                        borderRadius:
                                            BorderRadius.circular(4))),
                              const SizedBox(width: 5),
                              Text(name,
                                  style: _meta.copyWith(
                                      fontSize: _compact ? 11 : 12,
                                      fontWeight: FontWeight.w600)),
                              const SizedBox(width: 11)
                            ],
                            const Icon(Icons.info_outline_rounded,
                                color: _muted, size: 15),
                          ])))))));

  Widget _dock(HomeNetworkConnection? selected,
      List<HomeNetworkConnection>? group, double inset) {
    final wide = widget.wide;
    final focused = selected != null || group != null;
    final child = _readout(selected, group);
    return Container(
        decoration: BoxDecoration(
            color: Colors.white,
            borderRadius: wide
                ? BorderRadius.circular(28)
                : const BorderRadius.vertical(top: Radius.circular(30)),
            boxShadow: const [
              BoxShadow(
                  color: Color(0x11245a99),
                  blurRadius: 24,
                  offset: Offset(0, -5))
            ]),
        clipBehavior: Clip.antiAlias,
        child: Material(
            type: MaterialType.transparency,
            child: Stack(children: [
              Positioned.fill(
                  child: Padding(
                      padding: EdgeInsets.fromLTRB(
                          wide ? 18 : inset,
                          wide
                              ? 10
                              : focused
                                  ? 15
                                  : 14,
                          wide ? 18 : inset,
                          wide ? 12 : 1),
                      child: group != null ||
                              selected != null && !widget.book ||
                              wide && _fresh
                          ? child
                          : SingleChildScrollView(
                              primary: false, child: child))),
              if (!wide)
                Align(
                    alignment: Alignment.topCenter,
                    child: Semantics(
                        button: !focused,
                        label: focused
                            ? _text('返回线路总览', 'Back to overview')
                            : _text('查看连接列表', 'Browse connections'),
                        child: GestureDetector(
                            behavior: HitTestBehavior.opaque,
                            onVerticalDragEnd: (d) {
                              if ((d.primaryVelocity ?? 0) < -180) {
                                widget.onBrowse();
                              }
                              if ((d.primaryVelocity ?? 0) > 180) {
                                _returnToMap();
                              }
                            },
                            onTap: focused ? null : widget.onBrowse,
                            child: SizedBox(
                                height: focused ? 16 : 48,
                                width: 80,
                                child: Align(
                                    alignment: Alignment.topCenter,
                                    child: Container(
                                        width: 35,
                                        height: 4,
                                        margin: const EdgeInsets.only(top: 9),
                                        decoration: BoxDecoration(
                                            color: const Color(0xffccd5e1),
                                            borderRadius:
                                                BorderRadius.circular(5))))))))
            ])));
  }

  @override
  Widget build(BuildContext context) {
    final host = widget.host;
    final lines = widget.lines;
    final selected = _lineId == null
        ? null
        : lines.where((l) => l.id == _lineId).firstOrNull;
    final focused = selected != null || _hub != null;
    final groups = <String, List<HomeNetworkConnection>>{};
    for (final line in lines) {
      (groups[_exit(line)] ??= []).add(line);
    }
    final viewport = AtlasViewport.maybeOf(context);
    final size = MediaQuery.sizeOf(context);
    final scale = MediaQuery.textScalerOf(context).scale(1);
    final wide = widget.wide;
    final book = widget.book;
    return LayoutBuilder(builder: (context, box) {
      final narrow = box.maxWidth < 380;
      final inset = wide || book
          ? 28.0
          : narrow
              ? 16.0
              : 20.0;
      final mini = box.maxWidth < 270 || scale > 1.3;
      final showDock = (widget.allLines.isNotEmpty ||
              (host.throughput?.value.length ?? 0) > 1) &&
          (!_full || focused);
      final dockHeight = !showDock || wide
          ? 0.0
          : book
              ? 207.0
              : focused
                  ? (selected != null &&
                          selected.observation.routeDecision?.review != null
                      ? 236.0
                      : (narrow ? 186.0 : 195.0))
                  : (narrow ? 155.0 : 174.0);
      final side =
          !wide || !showDock ? 0.0 : (box.maxWidth * .34).clamp(276.0, 368.0);
      final available = viewport?.height ??
          (box.hasBoundedHeight ? box.maxHeight : size.height * .79);
      final filterSpace = host.appFilter == null ? 0.0 : 48.0;
      // Reserve both tool rows and one touch target per endpoint. The full
      // map pages through every connection even on a short split screen.
      final singleBar = !mini &&
          available - filterSpace < 268 &&
          box.maxWidth - side >= 410 &&
          lines.isNotEmpty;
      final inlinePager = _full &&
          !singleBar &&
          box.maxWidth - side >=
              (context.t.isZh ? 520 : 610) * math.max(1, scale);
      final toolHeight = singleBar ? 48.0 : 108.0;
      final room = available - filterSpace - toolHeight;
      // In a short portrait window, give the complete map its own screen
      // and place metrics immediately below it instead of slicing the graph.
      final belowFold = !wide &&
          !_full &&
          viewport != null &&
          available < 348 + filterSpace + dockHeight;
      final longLabels = !wide &&
          box.maxWidth < 480 &&
          lines.any(
              (line) => _brand(line) == null && line.target.value.length > 8);
      final graphRoom = room - (belowFold ? 0.0 : dockHeight);
      final limit = box.maxWidth < 328 ||
              scale > 1.15 ||
              (!wide && graphRoom < 240)
          ? 3
          : wide
              ? ((room - (_full && !inlinePager && lines.length > 6 ? 48 : 0)) /
                      50)
                  .floor()
                  .clamp(3, 6)
              : longLabels
                  ? 4
                  : 6;
      final pages = _pages(groups, limit, selected);
      // Looking at a relay on page N must not move a target to page 1.
      // If the pane is resized, follow the exact selection to its new page.
      var page = math.min(_page, math.max(0, pages.length - 1));
      if (focused && pages.isNotEmpty) {
        bool focusedPage(List<HomeNetworkConnection> group) => selected != null
            ? group.contains(selected)
            : group.any((line) => _exit(line) == _hub);
        if (!focusedPage(pages[page])) {
          final target = pages.indexWhere(focusedPage);
          if (target >= 0) page = target;
        }
      }
      if (!_comparing) _page = page;
      final displayed = pages.isEmpty ? <HomeNetworkConnection>[] : pages[page];
      void turn(int delta) {
        if (page + delta < 0 || page + delta >= pages.length) return;
        setState(() {
          _clear();
          _page = page + delta;
        });
        _revealPanel(reflow: true);
      }

      final minHeight = dockHeight +
          (wide
              ? toolHeight + math.max(3, displayed.length) * 50.0
              : belowFold
                  ? math.max(toolHeight + 150, available - filterSpace)
                  : 348.0) +
          filterSpace +
          (pages.length > 1 && !inlinePager ? 48 : 0);
      final height = lines.isEmpty && !showDock && !_full
          ? (mini
                  ? 312.0
                  : widget.emptySelection != null
                      ? 268.0
                      : 220.0) +
              filterSpace
          : math.max(minHeight, available);
      final mapActions = <Widget>[
        if (focused)
          _circle(
              Icons.gps_fixed_rounded, _text('回到总览', 'Recenter'), _returnToMap),
        if (lines.isEmpty && !_full)
          TextButton(
              onPressed: openMap,
              child: Tooltip(
                  message: _text('打开完整线路图', 'Open full path map'),
                  child: Text(_text('完整图', 'Full map'))))
        else
          _circle(
              _full ? Icons.fullscreen_exit_rounded : Icons.fullscreen_rounded,
              _full
                  ? _text('退出全屏', 'Exit full screen')
                  : _text('打开完整线路图', 'Open full path map'),
              _full ? () => Navigator.pop(context) : openMap),
      ];
      final pager = pages.length < 2
          ? null
          : Row(mainAxisSize: MainAxisSize.min, children: [
              IconButton(
                  tooltip: _text('上一页', 'Previous paths'),
                  icon: const Icon(Icons.chevron_left_rounded),
                  onPressed: page > 0 ? () => turn(-1) : null),
              Semantics(
                  liveRegion: true,
                  label: _text('第 ${page + 1} 页，共 ${pages.length} 页',
                      'Page ${page + 1} of ${pages.length}'),
                  excludeSemantics: true,
                  child: Text('${page + 1} / ${pages.length}', style: _meta)),
              IconButton(
                  tooltip: _text('下一页', 'Next paths'),
                  icon: const Icon(Icons.chevron_right_rounded),
                  onPressed: page + 1 < pages.length ? () => turn(1) : null),
            ]);
      final map =
          Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Padding(
            padding: EdgeInsets.only(left: inset, right: inset - 4),
            child: Row(children: [
              Expanded(
                  child: singleBar
                      ? SingleChildScrollView(
                          scrollDirection: Axis.horizontal,
                          primary: false,
                          child: widget.filters)
                      : widget.filters),
              if (pager != null && inlinePager) pager,
              if (!_full)
                _circle(Icons.format_list_bulleted_rounded,
                    _text('查看连接列表', 'Browse connections'), widget.onBrowse),
              if (singleBar) ...[
                IconButton(
                    key: const Key('route-legend'),
                    onPressed: _explain,
                    tooltip: _text('读懂线路图', 'Reading the map'),
                    icon: const Icon(Icons.info_outline_rounded)),
                ...mapActions,
              ]
            ])),
        if (host.appFilter != null && host.onClearAppFilter != null)
          Align(
              alignment: AlignmentDirectional.centerStart,
              child: host.appFilter!.chip(context, host.onClearAppFilter!)),
        if (pager != null && !inlinePager) Center(child: pager),
        Expanded(child: LayoutBuilder(builder: (context, graphBox) {
          if (lines.isEmpty) {
            final all = widget.filter == HomeConnectionFilter.all;
            final waiting = all && host.appFilter == null;
            final attention = widget.filter == HomeConnectionFilter.attention;
            final explanation = widget.emptySelection;
            return Center(
                child: SingleChildScrollView(
                    primary: false,
                    padding:
                        const EdgeInsets.symmetric(horizontal: 20, vertical: 4),
                    child: Column(mainAxisSize: MainAxisSize.min, children: [
                      Container(
                          width: 48,
                          height: 48,
                          decoration: const BoxDecoration(
                              shape: BoxShape.circle,
                              color: Color(0xeaffffff),
                              boxShadow: [
                                BoxShadow(
                                    color: Color(0x19165396),
                                    offset: Offset(0, 5),
                                    blurRadius: 16)
                              ]),
                          child: Icon(
                              waiting
                                  ? Icons.radar_rounded
                                  : attention
                                      ? Icons.visibility_outlined
                                      : Icons.alt_route_rounded,
                              color: explanation == null
                                  ? _blue
                                  : NetPilotTheme.selectedRoute,
                              size: 25)),
                      const SizedBox(height: 10),
                      Text(
                          waiting
                              ? context.t.isDesktop
                                  ? _text('等待应用通过本地代理或 TUN 联网',
                                      'Waiting for traffic through the local proxy or TUN')
                                  : _full
                                      ? _text('等待本次连接的访问记录',
                                          'Waiting for access records')
                                      : _text('使用 VPN 范围内的应用联网，即可查看线路。',
                                          'Use an app included in the VPN to see its connections here.')
                              : !all && host.appFilter == null
                                  ? attention
                                      ? _text('近期没有需要关注的连接',
                                          'No recent connections need attention')
                                      : _text(
                                          '近期没有改选出口的连接', 'No recent reroutes')
                                  : _text(
                                      '此筛选暂无记录', 'No matching observations'),
                          textAlign: TextAlign.center,
                          style: _title.copyWith(fontSize: 15)),
                      if (explanation != null) ...[
                        const SizedBox(height: 6),
                        ConstrainedBox(
                          constraints: const BoxConstraints(maxWidth: 360),
                          child: Text(explanation,
                              key: const Key('atlas-empty-selection-evidence'),
                              textAlign: TextAlign.center,
                              style: _meta),
                        ),
                      ],
                      if (!all)
                        Padding(
                            padding: const EdgeInsets.only(top: 6),
                            child: Wrap(
                                alignment: WrapAlignment.center,
                                spacing: 6,
                                crossAxisAlignment: WrapCrossAlignment.center,
                                children: [
                                  if (explanation != null &&
                                      widget.reviewRoutes != null)
                                    FilledButton.icon(
                                      key: const Key('atlas-review-routes'),
                                      onPressed: widget.reviewRoutes,
                                      style: FilledButton.styleFrom(
                                          backgroundColor:
                                              NetPilotTheme.navigation),
                                      icon: const Icon(Icons.route_outlined,
                                          size: 17),
                                      label: Text(_text(
                                          '查看选路依据', 'Review route choices')),
                                    ),
                                  TextButton.icon(
                                      onPressed: widget.onResetFilter,
                                      icon: const Icon(Icons.arrow_back_rounded,
                                          size: 16),
                                      label: Text(
                                          _text('查看全部线路', 'Show all paths'))),
                                ])),
                    ])));
          }
          if (mini) {
            return ListView(
                primary: false,
                padding: EdgeInsets.symmetric(horizontal: inset),
                children: [
                  for (final line in displayed)
                    ListTile(
                        title: Text(line.target.value),
                        subtitle: Text(_exit(line)),
                        onTap: () => _pick(line))
                ]);
          }
          final graph = _graph(displayed, groups, selected, graphBox.maxHeight);
          return pages.length < 2
              ? graph
              : GestureDetector(
                  onHorizontalDragEnd: (d) {
                    if ((d.primaryVelocity ?? 0).abs() > 150) {
                      turn(d.primaryVelocity! < 0 ? 1 : -1);
                    }
                  },
                  child: graph);
        })),
        if (!singleBar)
          Padding(
              padding: EdgeInsets.fromLTRB(inset, 0, inset - 4, wide ? 11 : 9),
              child: Row(children: [
                Expanded(child: _legend()),
                ...mapActions,
              ])),
        if (dockHeight > 0)
          SizedBox(
              height: dockHeight, child: _dock(selected, groups[_hub], inset)),
      ]);
      final surface = SizedBox(
          height: height,
          child: ReliefBackground(
              mapInsets: EdgeInsets.fromLTRB(
                  wide || book ? 0 : -7,
                  _full
                      ? -70
                      : wide
                          ? -48
                          : book
                              ? -123
                              : -46,
                  side > 0
                      ? side - 62
                      : wide || book
                          ? 0
                          : -7,
                  math.max(0, dockHeight - 32)),
              child: Row(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Expanded(child: map),
                    if (side > 0)
                      SizedBox(
                          width: side,
                          child: Padding(
                              padding: EdgeInsets.fromLTRB(
                                  4,
                                  height < 440 ? 6 : 12,
                                  box.maxWidth < 960 ? 14 : 22,
                                  8),
                              child: _dock(selected, groups[_hub], inset)))
                  ])));
      // The full screen is a separate route. Only a visible, embedded map
      // consumes Back to leave its detail panel before leaving the app.
      final dismissFocus =
          !_full && focused && TickerMode.valuesOf(context).enabled;
      return PopScope<void>(
        canPop: !dismissFocus,
        onPopInvokedWithResult: (didPop, _) {
          if (didPop && _full && mounted && _fresh) {
            widget.host.onMapClosed?.call(_focus);
          } else if (!didPop && dismissFocus && mounted) {
            _returnToMap();
          }
        },
        child: _full && context.t.isDesktop
            ? CallbackShortcuts(
                bindings: {
                    if (page > 0)
                      DesktopNavigationShortcuts.previous: () => turn(-1),
                    if (page + 1 < pages.length)
                      DesktopNavigationShortcuts.next: () => turn(1),
                  },
                child:
                    Focus(autofocus: true, skipTraversal: true, child: surface))
            : surface,
      );
    });
  }
}
