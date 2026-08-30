import 'dart:async';
import 'dart:math' as math;
import 'dart:ui' show PathMetric;

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../bridge/models/runtime_models.dart';
import '../bridge/target_evidence_models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';
import 'target_recent_result.dart';

typedef AccessPathTarget = ({
  TargetIdentityView identity,
  TargetRecentPresentation result
});

typedef AccessPathRelay = ({String id, String label});
typedef AccessPathRouteVisual = ({
  AccessPathRelay? relay,
  bool lowerRate,
});

typedef AccessMapReadout = ({
  String title,
  String? subtitle,
  List<String> facts,
});

typedef AccessMapLineReadings = ({
  String sent,
  String received,
  List<String> facts,
});

typedef _RouteGroup = ({
  String? relayId,
  String? path,
  TargetResultCategory category,
  bool lowerRate,
  RuntimeRouteSource routeSource,
});

typedef _MapBranch = ({_RouteGroup group, List<int> indices});
typedef _MapFrame = ({
  List<_MapBranch> branches,
  List<AccessPathTarget> targets,
  List<AccessPathRouteVisual?> visuals,
  int emphasized,
});

typedef _RouteZoom = ({
  _RouteGroup group,
  _MapFrame previous,
  bool expanding,
  double initialOpenness,
});

typedef _StoredMapSelection = ({
  Object scope,
  TargetIdentityView target,
  bool insideGroup,
});

/// A planar view of connection evidence, with the device below the relays
/// and destinations. Each link follows an observed route when available.
class AccessPathMap extends StatefulWidget {
  const AccessPathMap(
      {super.key,
      required this.targets,
      this.onOpen,
      this.onInspectLine,
      this.onCheckLine,
      this.onAdjustRouting,
      this.onInspectRelay,
      this.onBrowseRelays,
      this.onBrowseLines,
      this.connectionFilter,
      this.lineReadings,
      this.relayReadout,
      this.deviceReadout,
      this.onOpenDevice,
      this.relayConnectionCounts = const {},
      this.routeVisuals = const {},
      this.liveSession = false,
      this.startInOverview = false,
      this.observationNotice,
      this.selectionScope,
      this.initialTarget})
      : assert(targets.length > 0);

  final List<AccessPathTarget> targets;
  final ValueChanged<TargetIdentityView>? onOpen;
  final ValueChanged<TargetIdentityView>? onInspectLine;
  final ValueChanged<TargetIdentityView>? onCheckLine;
  final ValueChanged<TargetIdentityView>? onAdjustRouting;
  final ValueChanged<String>? onInspectRelay;
  final VoidCallback? onBrowseRelays;
  final VoidCallback? onBrowseLines;
  final Widget? connectionFilter;
  final AccessMapLineReadings Function(TargetIdentityView)? lineReadings;
  final AccessMapReadout? Function(String)? relayReadout;
  final AccessMapReadout? deviceReadout;
  final VoidCallback? onOpenDevice;
  final Map<String, int> relayConnectionCounts;
  final Map<TargetIdentityView, AccessPathRouteVisual> routeVisuals;
  final bool liveSession;
  final bool startInOverview;
  final String? observationNotice;
  final Object? selectionScope;
  final TargetIdentityView? initialTarget;

  @override
  State<AccessPathMap> createState() => _AccessPathMapState();
}

class _AccessPathMapState extends State<AccessPathMap>
    with SingleTickerProviderStateMixin {
  static const _windowSize = 6;
  static const _selectionStorageKey =
      ValueKey<String>('netpilot-home-map-selection');
  double _horizontalTravel = 0;
  int _index = 0;
  late bool _hasTargetSelection;
  TargetIdentityView? _requestedTarget;
  bool _restoredSelection = false;
  bool _deviceSelected = false;
  String? _selectedRelay;
  _RouteGroup? _expandedGroup;
  _RouteZoom? _zoom;
  late final AnimationController _zoomController;
  final _groupFocus = FocusNode(debugLabel: 'Selected connection group');
  final _targetFocus = FocusNode(debugLabel: 'Selected connection');
  final _pointers = <int, Offset>{};
  double? _pinchStart;
  bool _pinched = false;
  bool _pinchApplied = false;

  @override
  void initState() {
    super.initState();
    _zoomController = AnimationController(vsync: this, value: 1)
      ..addStatusListener((status) {
        if (status == AnimationStatus.completed) _zoom = null;
      });
    _hasTargetSelection = !widget.startInOverview;
    _index = math.max(0, _preferredIndex());
  }

  int _preferredIndex() => widget.targets
      .indexWhere((item) => item.identity == widget.initialTarget);

  @override
  void didUpdateWidget(AccessPathMap oldWidget) {
    super.didUpdateWidget(oldWidget);
    final previous = oldWidget.targets[_index].identity;
    final chosen = _hasTargetSelection
        ? _requestedTarget ?? previous
        : widget.initialTarget ?? previous;
    final index =
        widget.targets.indexWhere((target) => target.identity == chosen);
    final retained = index >= 0
        ? index
        : widget.targets.indexWhere((target) => target.identity == previous);
    _index =
        retained < 0 ? math.min(_index, widget.targets.length - 1) : retained;
    final expanded = _expandedGroup;
    if (expanded != null) {
      final currentGroup = _expandableGroupAt(_index);
      final nextGroup =
          index >= 0 || currentGroup == expanded ? currentGroup : null;
      if (nextGroup == expanded) return;
      final restoreFocus = _targetFocus.hasFocus || _groupFocus.hasFocus;
      _expandedGroup = nextGroup;
      _zoom = null;
      _zoomController.stop();
      if (restoreFocus) _restoreZoomFocus(expanded: nextGroup != null);
    }
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (!_restoredSelection && widget.selectionScope != null) {
      _restoredSelection = true;
      final storage = PageStorage.maybeOf(context);
      final saved =
          storage?.readState(context, identifier: _selectionStorageKey);
      if (saved is _StoredMapSelection &&
          saved.scope == widget.selectionScope) {
        _requestedTarget = saved.target;
        _hasTargetSelection = true;
        final index = widget.targets
            .indexWhere((target) => target.identity == saved.target);
        if (index >= 0) {
          _index = index;
          if (saved.insideGroup) _expandedGroup = _expandableGroupAt(index);
        }
      } else if (saved != null) {
        storage?.writeState(context, null, identifier: _selectionStorageKey);
      }
    }
    if (ExperienceMotion.inspection(context) == Duration.zero &&
        _zoomController.isAnimating) {
      _zoomController.value = 1;
    }
  }

  @override
  void dispose() {
    _groupFocus.dispose();
    _targetFocus.dispose();
    _zoomController.dispose();
    super.dispose();
  }

  void _select(int index) {
    if (index < 0 || index >= widget.targets.length) return;
    final target = widget.targets[index].identity;
    if (index == _index &&
        _hasTargetSelection &&
        !_deviceSelected &&
        _selectedRelay == null &&
        (!widget.liveSession || _requestedTarget == target)) {
      return;
    }
    setState(() {
      _index = index;
      _hasTargetSelection = true;
      if (widget.liveSession) _requestedTarget = target;
      _deviceSelected = false;
      _selectedRelay = null;
    });
    _saveSelection();
  }

  void _selectRelay(String id) {
    if (widget.relayReadout == null) {
      widget.onInspectRelay?.call(id);
      return;
    }
    setState(() {
      _deviceSelected = false;
      _selectedRelay = id;
    });
  }

  void _returnToConnections() => setState(() {
        _deviceSelected = false;
        _selectedRelay = null;
      });

  void _showOverview(_MapFrame frame) {
    setState(() {
      if (_expandedGroup case final group?) {
        _startZoom(group, frame, expanding: false);
      }
      _expandedGroup = null;
      _hasTargetSelection = false;
      _requestedTarget = null;
      _index = math.max(0, _preferredIndex());
      _deviceSelected = false;
      _selectedRelay = null;
    });
    PageStorage.maybeOf(context)
        ?.writeState(context, null, identifier: _selectionStorageKey);
  }

  _RouteGroup _groupFor(AccessPathTarget target) {
    final visual = widget.routeVisuals[target.identity];
    return (
      relayId: visual?.relay?.id,
      path: visual?.relay == null ? target.result.path : null,
      category: target.result.category,
      lowerRate: visual?.lowerRate == true,
      routeSource: target.result.routeSource,
    );
  }

  _RouteGroup? _expandableGroupAt(int index) {
    if (widget.targets.length <= _windowSize) return null;
    final group = _groupFor(widget.targets[index]);
    final hasPeers =
        widget.targets.where((target) => _groupFor(target) == group).take(2);
    return hasPeers.length == 2 ? group : null;
  }

  void _saveSelection() {
    if (widget.selectionScope case final scope?) {
      final _StoredMapSelection selection = (
        scope: scope,
        target: _requestedTarget ?? widget.targets[_index].identity,
        insideGroup: _expandedGroup != null,
      );
      PageStorage.maybeOf(context)
          ?.writeState(context, selection, identifier: _selectionStorageKey);
    }
  }

  double _openness(_RouteZoom zoom) {
    final target = zoom.expanding ? 1.0 : 0.0;
    final t = ExperienceMotion.curve.transform(_zoomController.value);
    return zoom.initialOpenness + (target - zoom.initialOpenness) * t;
  }

  void _startZoom(_RouteGroup group, _MapFrame previous,
      {required bool expanding}) {
    final inProgress = _zoom;
    final initial = inProgress?.group == group
        ? _openness(inProgress!)
        : expanding
            ? 0.0
            : 1.0;
    final duration = ExperienceMotion.inspection(context);
    if (duration == Duration.zero ||
        !previous.branches.any((branch) => branch.group == group)) {
      _zoom = null;
      _zoomController.value = 1;
      return;
    }
    _zoom = (
      group: group,
      previous: previous,
      expanding: expanding,
      initialOpenness: initial,
    );
    _zoomController.duration = duration * (expanding ? 1 - initial : initial);
    _zoomController.forward(from: 0);
  }

  void _restoreZoomFocus({required bool expanded}) {
    if (FocusManager.instance.highlightMode != FocusHighlightMode.traditional &&
        !MediaQuery.accessibleNavigationOf(context)) {
      return;
    }
    final node = expanded ? _targetFocus : _groupFocus;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || (_expandedGroup != null) != expanded) return;
      if (node.context?.mounted == true) {
        node.requestFocus();
      } else if (_targetFocus.context?.mounted == true) {
        _targetFocus.requestFocus();
      }
    });
  }

  void _expand(_MapBranch branch, _MapFrame previous, {int? targetIndex}) {
    if (branch.indices.length < 2) return;
    if (targetIndex != null && _expandedGroup == branch.group) {
      _select(targetIndex);
      return;
    }
    setState(() {
      _startZoom(branch.group, previous, expanding: true);
      _expandedGroup = branch.group;
      _hasTargetSelection = true;
      _deviceSelected = false;
      _selectedRelay = null;
      _index = targetIndex ??
          (branch.indices.contains(_index) ? _index : branch.indices.first);
      if (widget.liveSession) {
        _requestedTarget = widget.targets[_index].identity;
      }
    });
    _saveSelection();
    _restoreZoomFocus(expanded: true);
  }

  void _collapse(_MapFrame previous) {
    final group = _expandedGroup;
    if (group == null) return;
    setState(() {
      _startZoom(group, previous, expanding: false);
      _expandedGroup = null;
      _deviceSelected = false;
      _selectedRelay = null;
    });
    _saveSelection();
    _restoreZoomFocus(expanded: false);
  }

  void _pointerDown(PointerDownEvent event) {
    if (_pointers.isEmpty) {
      _pinched = false;
      _pinchApplied = false;
    }
    _pointers[event.pointer] = event.localPosition;
    if (_pointers.length == 2) {
      _pinched = true;
      _horizontalTravel = 0;
      _pinchStart = (_pointers.values.first - _pointers.values.last).distance;
    } else if (_pointers.length > 2) {
      _pinchStart = null;
    }
  }

  void _finishPointer(PointerEvent event) {
    _pointers.remove(event.pointer);
    _pinchStart = _pointers.length == 2
        ? (_pointers.values.first - _pointers.values.last).distance
        : null;
    if (_pointers.isEmpty && _pinched) {
      // The pointer-up dispatch can still produce a tap. Clear the guard
      // afterwards so independent keyboard and accessibility taps work.
      scheduleMicrotask(() {
        if (_pointers.isEmpty) _pinched = false;
      });
    }
  }

  void _pointerMove(PointerMoveEvent event,
      {required ValueChanged<Offset> zoomIn, required VoidCallback zoomOut}) {
    if (!_pointers.containsKey(event.pointer)) return;
    _pointers[event.pointer] = event.localPosition;
    final initial = _pinchStart;
    if (_pointers.length != 2 ||
        _pinchApplied ||
        initial == null ||
        initial < 12) {
      return;
    }
    final first = _pointers.values.first;
    final second = _pointers.values.last;
    final scale = (first - second).distance / initial;
    if (scale >= 1.25 || scale <= .8) {
      _pinchApplied = true;
      if (scale >= 1.25) {
        zoomIn(Offset.lerp(first, second, .5)!);
      } else {
        zoomOut();
      }
    }
  }

  Future<void> _pickTarget(_MapFrame previous) async {
    final targets = widget.targets;
    final current = targets[_index].identity;
    final controls = ConnectionControlsScope.maybeOf(context);
    final chosen = await showModalBottomSheet<TargetIdentityView>(
      context: context,
      useSafeArea: true,
      showDragHandle: true,
      builder: (sheetContext) => connectionAwareBottomSheet(
        sheetContext,
        controlsBuilder: controls,
        child: SafeArea(
          top: false,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(20, 0, 20, 10),
                child: Text(
                    targetText(sheetContext, '选择目标', 'Choose destination'),
                    style: Theme.of(sheetContext).textTheme.titleLarge),
              ),
              Expanded(
                child: ListView.builder(
                  itemCount: targets.length,
                  itemBuilder: (context, index) {
                    final target = targets[index];
                    return ListTile(
                      selected: target.identity == current,
                      leading: Icon(target.result.icon,
                          color: targetRecentColor(
                              context, target.result.category)),
                      title: Text(targetEndpoint(target.identity)),
                      subtitle: Text(
                          '${targetProtocol(target.identity)} · ${target.result.label}'),
                      onTap: () =>
                          Navigator.of(sheetContext).pop(target.identity),
                    );
                  },
                ),
              ),
            ],
          ),
        ),
      ),
    );
    if (!mounted || chosen == null) return;
    final index = widget.targets.indexWhere((item) => item.identity == chosen);
    if (index < 0) return;
    final group = _groupFor(widget.targets[index]);
    final related = [
      for (final (i, target) in widget.targets.indexed)
        if (_groupFor(target) == group) i,
    ];
    if (widget.targets.length > _windowSize && related.length > 1) {
      _expand((group: group, indices: related), previous, targetIndex: index);
      return;
    }
    setState(() {
      _index = index;
      _hasTargetSelection = true;
      if (widget.liveSession) _requestedTarget = chosen;
      _expandedGroup = null;
      _zoom = null;
      _zoomController.stop();
      _deviceSelected = false;
      _selectedRelay = null;
    });
    _saveSelection();
    _restoreZoomFocus(expanded: false);
  }

  Widget _endpointLabel(TargetIdentityView identity,
      {required bool showPort, required TextStyle? style}) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Flexible(
          child: Text(identity.value,
              maxLines: 1, overflow: TextOverflow.ellipsis, style: style),
        ),
        if (showPort) Text(':${identity.port}', style: style),
      ],
    );
  }

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context);
    final groups = <_RouteGroup, List<int>>{};
    for (final (index, target) in widget.targets.indexed) {
      groups.putIfAbsent(_groupFor(target), () => []).add(index);
    }
    final grouped = widget.targets.length > _windowSize &&
        groups.values.any((items) => items.length > 1);
    final expanded = grouped ? groups[_expandedGroup] : null;
    final overview = grouped && expanded == null;
    final branches = <_MapBranch>[
      if (overview)
        for (final group in groups.entries)
          (group: group.key, indices: group.value)
      else
        for (final index
            in expanded ?? List<int>.generate(widget.targets.length, (i) => i))
          (group: _groupFor(widget.targets[index]), indices: [index]),
    ];
    final position = math.max(
        0, branches.indexWhere((item) => item.indices.contains(_index)));
    final selectedBranch = branches[position];
    final selected = widget.targets[selectedBranch.indices.contains(_index)
        ? _index
        : selectedBranch.indices.first];
    final start = (position ~/ _windowSize) * _windowSize;
    final emphasized = position - start;
    final slice = branches.skip(start).take(_windowSize).toList();
    final visible = [
      for (final branch in slice)
        widget.targets[
            branch.indices.contains(_index) ? _index : branch.indices.first],
    ];
    final canSwipe = branches.length > _windowSize;
    final onOpen = widget.onOpen;
    final inspectLine = widget.onInspectLine ?? onOpen;
    final relayId = _selectedRelay;
    final device = _deviceSelected ? widget.deviceReadout : null;
    final relay = relayId == null ? null : widget.relayReadout?.call(relayId);
    final readout = device ?? relay;
    final showingSummary =
        widget.startInOverview && !_hasTargetSelection && readout == null;
    final focusedTarget =
        !showingSummary && readout == null ? emphasized : null;
    final focusedRelayId = relay == null ? null : relayId;
    final canCheck = focusedTarget != null &&
        selectedBranch.indices.length == 1 &&
        selected.identity.protocol == 'tcp' &&
        widget.onCheckLine != null &&
        (selected.result.category == TargetResultCategory.needsAttention ||
            selectedBranch.group.lowerRate);
    final canAdjust = focusedTarget != null &&
        selectedBranch.indices.length == 1 &&
        widget.onAdjustRouting != null;
    final primaryActionStyle = TextButton.styleFrom(
      backgroundColor: theme.colorScheme.primaryContainer,
      foregroundColor: theme.colorScheme.onPrimaryContainer,
    );
    final readings = focusedTarget != null && selectedBranch.indices.length == 1
        ? widget.lineReadings?.call(selected.identity)
        : null;
    final facts = readout?.facts ?? readings?.facts ?? const <String>[];
    final colorScheme = theme.colorScheme;
    String groupTitle(AccessPathTarget target) =>
        widget.routeVisuals[target.identity]?.relay?.label ??
        target.result.path ??
        text('未记录走哪条线路', 'No route recorded');
    String groupCaption(AccessPathTarget target, {required bool compact}) {
      final viaNode = widget.routeVisuals[target.identity]?.relay != null;
      final path = !viaNode ? groupTitle(target) : text('经节点', 'Via node');
      if (!widget.liveSession) return path;
      if (compact) {
        return switch (target.result.routeSource) {
          RuntimeRouteSource.netpilot when viaNode => text('改走节点', 'To node'),
          RuntimeRouteSource.netpilot when path == text('直连', 'Direct') =>
            text('改走直连', 'To direct'),
          RuntimeRouteSource.netpilot => text('已换线', 'Rerouted'),
          RuntimeRouteSource.yaml => text('按原配置', 'Original'),
          RuntimeRouteSource.unknown => path,
        };
      }
      return switch (target.result.routeSource) {
        RuntimeRouteSource.netpilot => text('换线 · $path', 'Rerouted · $path'),
        RuntimeRouteSource.yaml => text('原配置 · $path', 'Original · $path'),
        RuntimeRouteSource.unknown => path,
      };
    }

    String groupSize(int count) => widget.liveSession
        ? text(
            '$count 个目标', count == 1 ? '1 destination' : '$count destinations')
        : text(
            '$count 条线路', count == 1 ? '1 connection' : '$count connections');

    String groupState(_RouteGroup group) {
      final state = group.lowerRate &&
              group.category != TargetResultCategory.needsAttention
          ? text('下载比之前慢', 'Download slowed')
          : _graphCategoryLabel(context, group.category, widget.liveSession);
      final source = targetRouteSourceLabel(context, group.routeSource) ??
          (widget.liveSession
              ? text('选路来源待确认', 'Routing source unconfirmed')
              : null);
      return source == null ? state : '$state · $source';
    }

    String targetDescription(AccessPathTarget target) => [
          targetEndpoint(target.identity),
          targetProtocol(target.identity),
          target.result.label,
          if (targetRouteSourceLabel(context, target.result.routeSource)
              case final source?)
            source,
        ].join(' · ');

    void selectPosition(int index) {
      if (index >= 0 && index < branches.length) {
        _select(branches[index].indices.first);
      }
    }

    final repeatHosts = <String, int>{};
    for (final item in visible) {
      repeatHosts.update(item.identity.value, (count) => count + 1,
          ifAbsent: () => 1);
    }
    final visuals = [
      for (final item in visible) widget.routeVisuals[item.identity],
    ];
    // Keep the plot height tied to the complete map, so moving between
    // pages or expanding a group does not resize it during a gesture.
    final singleLine = widget.targets.length == 1;
    final spacious = widget.startInOverview &&
        widget.targets.length <= 3 &&
        MediaQuery.sizeOf(context).height >= 830;
    final plotHeight = singleLine && visuals.single?.relay == null
        ? 128.0
        : spacious
            ? 316.0
            : widget.targets.length <= 3
                ? 184.0
                : widget.liveSession
                    ? 214.0
                    : 228.0;
    final frame = (
      branches: slice,
      targets: visible,
      visuals: visuals,
      emphasized: emphasized,
    );
    final hasLowerRate = visuals.any((item) => item?.lowerRate == true);
    final problemCount = showingSummary
        ? widget.targets
            .where((target) =>
                target.result.category == TargetResultCategory.needsAttention ||
                widget.routeVisuals[target.identity]?.lowerRate == true)
            .length
        : 0;
    final selectedTargetUnavailable = widget.liveSession &&
        _requestedTarget != null &&
        _requestedTarget != selected.identity;
    final header = Padding(
        padding: widget.startInOverview
            ? const EdgeInsets.only(bottom: 8)
            : const EdgeInsets.fromLTRB(16, 10, 6, 0),
        child: Row(children: [
          Expanded(
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                Text(
                    widget.liveSession
                        ? text('近期连接', 'Recent connections')
                        : text('访问路径图', 'Access path map'),
                    style: (widget.startInOverview
                            ? theme.textTheme.headlineSmall
                            : theme.textTheme.titleMedium)
                        ?.copyWith(color: NetPilotTheme.graphInk)),
                if (!widget.startInOverview || grouped || canSwipe)
                  Text(
                      overview
                          ? text('点开线路组或双指放大', 'Tap a group or pinch to expand')
                          : expanded != null
                              ? text(
                                  '${groupTitle(selected)} · ${groupSize(expanded.length)}${canSwipe ? '，横滑切换' : ''}',
                                  '${groupTitle(selected)} · ${groupSize(expanded.length)}${canSwipe ? '. Swipe for more' : ''}')
                              : branches.length > _windowSize
                                  ? text('横滑换组 · 点选线路或目标',
                                      'Swipe for more · Tap a line or destination')
                                  : widget.onInspectRelay != null
                                      ? text('点选线路、节点或目标',
                                          'Tap a line, relay or destination')
                                      : inspectLine == null
                                          ? text('点选目标', 'Tap a destination')
                                          : text('点选线路或目标',
                                              'Tap a line or destination'),
                      style: theme.textTheme.bodySmall
                          ?.copyWith(color: NetPilotTheme.graphMuted)),
                if (widget.observationNotice case final notice?)
                  Text(
                    notice,
                    key: const Key('access-map-observation-notice'),
                    style: theme.textTheme.bodySmall
                        ?.copyWith(color: ExperienceColors.caution),
                  ),
                if (selectedTargetUnavailable)
                  Text(
                    text('上次选中的地址暂无近期记录',
                        'No recent records for the last selection'),
                    key: const Key('access-map-target-unavailable'),
                    style: theme.textTheme.bodySmall
                        ?.copyWith(color: NetPilotTheme.graphMuted),
                  ),
              ])),
          if (expanded != null)
            IconButton(
              key: const Key('access-map-zoom-out'),
              tooltip: text('缩回总览', 'Zoom out to groups'),
              icon: const Icon(Icons.zoom_out_rounded,
                  color: NetPilotTheme.graphInk),
              onPressed: () => _collapse(frame),
            ),
          if (widget.onBrowseRelays != null)
            TextButton.icon(
              key: const Key('network-map-nodes'),
              style: TextButton.styleFrom(
                foregroundColor: colorScheme.primary,
                minimumSize: const Size(48, 48),
                padding: const EdgeInsets.symmetric(horizontal: 8),
              ),
              onPressed: widget.onBrowseRelays,
              icon: const Icon(Icons.hub_outlined, size: 17),
              label: Text(text('节点', 'Nodes')),
            ),
          if (widget.onBrowseLines != null)
            TextButton.icon(
              key: const Key('network-map-lines'),
              style: TextButton.styleFrom(
                minimumSize: const Size(48, 48),
                padding: const EdgeInsets.symmetric(horizontal: 8),
              ),
              onPressed: widget.onBrowseLines,
              icon: const Icon(Icons.list_rounded, size: 18),
              label: Text(text('列表', 'List')),
            ),
        ]));
    final headerDuration = ExperienceMotion.inspection(context);
    final animateReroutes = headerDuration != Duration.zero &&
        TickerMode.valuesOf(context).enabled &&
        ModalRoute.isCurrentOf(context) != false &&
        visible.any((target) =>
            target.result.routeSource == RuntimeRouteSource.netpilot);
    final animatedHeader = headerDuration == Duration.zero
        ? header
        : AnimatedSize(
            duration: headerDuration,
            curve: ExperienceMotion.curve,
            alignment: Alignment.topCenter,
            child: header,
          );
    final selectedPath = selected.result.path;
    final selectedVisual = visuals[emphasized];
    final isDirect =
        selectedPath == text('直连', 'Direct') && selectedVisual?.relay == null;
    final shownOnMap = selectedPath != null &&
        (selectedPath == selectedVisual?.relay?.label ||
            (isDirect && visible.length > 1 && visible.length <= 3));
    final lineColor = _flowColor(selected, selectedVisual);
    final detail = showingSummary
        ? _ConnectionMapSummary(
            count: problemCount,
            address: selected.identity,
            result: selectedBranch.group.lowerRate &&
                    selected.result.category !=
                        TargetResultCategory.needsAttention
                ? text('最近的下载比之前慢', 'Recent download slowed')
                : selected.result.label,
            onSelect: () {
              if (selectedBranch.indices.length > 1) {
                _expand(selectedBranch, frame, targetIndex: _index);
              } else {
                _select(_index);
              }
            },
          )
        : _SelectionDock(
            heading: Semantics(
              liveRegion: true,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (readout != null) ...[
                    Text(readout.title,
                        key: const Key('access-map-object-title'),
                        style: theme.textTheme.titleMedium?.copyWith(
                            color: NetPilotTheme.graphInk,
                            fontWeight: FontWeight.w700)),
                    if (readout.subtitle != null)
                      Text(readout.subtitle!,
                          style:
                              const TextStyle(color: NetPilotTheme.graphMuted)),
                  ] else if (selectedBranch.indices.length > 1) ...[
                    Text(groupTitle(selected),
                        style: theme.textTheme.titleMedium
                            ?.copyWith(color: NetPilotTheme.graphInk)),
                    Text(
                      '${groupSize(selectedBranch.indices.length)} · ${groupState(selectedBranch.group)}',
                      style: const TextStyle(color: NetPilotTheme.graphMuted),
                    ),
                  ] else ...[
                    if (widget.startInOverview)
                      _ConnectionMapAddress(
                        target: selected.identity,
                        onClear: () => _showOverview(frame),
                      )
                    else
                      TargetAddress(
                          target: selected.identity,
                          style: theme.textTheme.titleMedium?.copyWith(
                              color: NetPilotTheme.graphInk,
                              fontWeight: FontWeight.w700)),
                    const SizedBox(height: 4),
                    Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        if (widget.startInOverview) ...[
                          Padding(
                            padding: const EdgeInsets.only(top: 3),
                            child: Icon(selected.result.icon,
                                size: 14, color: lineColor),
                          ),
                          const SizedBox(width: 7),
                        ],
                        Flexible(
                          child: Text(
                            selectedVisual?.lowerRate == true &&
                                    selected.result.category !=
                                        TargetResultCategory.needsAttention
                                ? text('最近的下载比之前慢', 'Recent download slowed')
                                : selected.result.label,
                            key: const Key('access-map-selected-result'),
                            style: theme.textTheme.labelLarge
                                ?.copyWith(color: lineColor),
                          ),
                        ),
                      ],
                    ),
                    if (targetRouteSourceLabel(
                            context, selected.result.routeSource)
                        case final source?)
                      Text(source,
                          key: const Key('access-map-selected-route-source'),
                          style: theme.textTheme.bodySmall?.copyWith(
                              color: selected.result.routeSource ==
                                      RuntimeRouteSource.netpilot
                                  ? NetPilotTheme.brandDeep
                                  : NetPilotTheme.graphMuted)),
                    if (!widget.startInOverview || !shownOnMap)
                      Text(
                          selected.result.path == null
                              ? text('未记录走哪条线路', 'No route recorded')
                              : widget.liveSession
                                  ? text('实际线路 · ${selected.result.path}',
                                      'Actual route · ${selected.result.path}')
                                  : text('观察路径 · ${selected.result.path}',
                                      'Observed path · ${selected.result.path}'),
                          key: const Key('access-map-selected-path'),
                          style: theme.textTheme.bodySmall
                              ?.copyWith(color: NetPilotTheme.graphMuted)),
                  ],
                ],
              ),
            ),
            readings: readings,
            facts: facts,
            actions: [
              if (canCheck)
                TextButton.icon(
                  key: const Key('access-map-check-line'),
                  style: primaryActionStyle,
                  onPressed: () => widget.onCheckLine!(selected.identity),
                  icon: const Icon(Icons.fact_check_outlined, size: 18),
                  label: Text(text('检查访问', 'Check access')),
                ),
              if (device != null && widget.onOpenDevice != null)
                TextButton.icon(
                  style: primaryActionStyle,
                  onPressed: widget.onOpenDevice,
                  icon: const Icon(Icons.folder_open_outlined, size: 18),
                  label: Text(text('打开配置', 'Open configuration')),
                ),
              if (relay != null && widget.onInspectRelay != null)
                TextButton.icon(
                  key: const Key('access-map-relay-details'),
                  style: primaryActionStyle,
                  onPressed: () => widget.onInspectRelay!(relayId!),
                  icon: const Icon(Icons.hub_outlined, size: 18),
                  label: Text(text('节点详情', 'Node details')),
                ),
              if (readout != null)
                TextButton(
                  onPressed: _returnToConnections,
                  child: Text(text('回到线路', 'Back to connections')),
                )
              else if (selectedBranch.indices.length > 1)
                TextButton.icon(
                  key: const Key('access-map-zoom-in'),
                  style: primaryActionStyle,
                  onPressed: () => _expand(selectedBranch, frame),
                  icon: const Icon(Icons.zoom_in_rounded, size: 18),
                  label: Text(text('展开线路组', 'Expand connections')),
                )
              else if (widget.onInspectLine != null)
                TextButton.icon(
                  key: const Key('access-map-line-details'),
                  style: canCheck || canAdjust ? null : primaryActionStyle,
                  onPressed: () => inspectLine!(selected.identity),
                  icon: const Icon(Icons.show_chart, size: 17),
                  label: Text(text('线路详情', 'Line details')),
                ),
              if (canAdjust)
                TextButton.icon(
                  key: const Key('access-map-adjust-routing'),
                  style: canCheck ? null : primaryActionStyle,
                  onPressed: () => widget.onAdjustRouting!(selected.identity),
                  icon: const Icon(Icons.alt_route_rounded, size: 18),
                  label: Text(text('调整目标选路', 'Adjust target routing')),
                ),
              if (branches.length > 1 &&
                  readout == null &&
                  (!widget.startInOverview || canSwipe || grouped))
                Row(mainAxisSize: MainAxisSize.min, children: [
                  IconButton(
                    key: const Key('access-map-previous'),
                    tooltip: overview
                        ? text('上一组线路', 'Previous connection group')
                        : text('上一个目标', 'Previous destination'),
                    onPressed: position == 0
                        ? null
                        : () => selectPosition(position - 1),
                    icon: const Icon(Icons.chevron_left_rounded),
                  ),
                  if (widget.targets.length > _windowSize)
                    Tooltip(
                      message: text('选择目标', 'Choose destination'),
                      child: TextButton(
                        key: const Key('access-map-pick'),
                        onPressed: () => _pickTarget(frame),
                        style: TextButton.styleFrom(
                            padding: const EdgeInsets.symmetric(horizontal: 8)),
                        child: Text('${position + 1} / ${branches.length}'),
                      ),
                    )
                  else
                    Text('${position + 1} / ${branches.length}',
                        style: const TextStyle(color: NetPilotTheme.graphInk)),
                  IconButton(
                    key: const Key('access-map-next'),
                    tooltip: overview
                        ? text('下一组线路', 'Next connection group')
                        : text('下一个目标', 'Next destination'),
                    onPressed: position == branches.length - 1
                        ? null
                        : () => selectPosition(position + 1),
                    icon: const Icon(Icons.chevron_right_rounded),
                  ),
                ]),
              if (onOpen != null &&
                  !canCheck &&
                  readout == null &&
                  selectedBranch.indices.length == 1)
                TextButton.icon(
                  key: const Key('access-map-open'),
                  style: canAdjust || widget.onInspectLine != null
                      ? null
                      : primaryActionStyle,
                  onPressed: () => onOpen(selected.identity),
                  icon: const Icon(Icons.arrow_forward_rounded, size: 17),
                  label: Text(text('查看目标记录', 'Open target record')),
                ),
            ],
          );
    final diagram = Column(children: [
      if (!widget.startInOverview) animatedHeader,
      Padding(
        padding: EdgeInsets.only(top: widget.startInOverview ? 0 : 4),
        child: Ink(
          decoration: const BoxDecoration(
            gradient: LinearGradient(
              begin: Alignment.topCenter,
              end: Alignment.bottomCenter,
              colors: [NetPilotTheme.graphDeep, NetPilotTheme.graphBlue],
            ),
          ),
          height: plotHeight,
          child: LayoutBuilder(builder: (context, constraints) {
            final box = constraints.biggest;
            final source = Offset(box.width / 2, box.height - 24);
            return AnimatedBuilder(
                animation: _zoomController,
                builder: (context, _) {
                  final zoom = _zoom;
                  final anchor =
                      zoom == null ? null : _zoomAnchor(zoom, frame, box);
                  final openness =
                      zoom != null && anchor != null ? _openness(zoom) : 1.0;
                  final open = anchor != null && zoom!.expanding;
                  final foregroundOpacity = anchor == null
                      ? 1.0
                      : open
                          ? openness
                          : 1 - openness;
                  // Keep names out of the crowded launch point until the
                  // separating endpoints have room for readable labels.
                  final labelOpacity =
                      open ? ((openness - .78) / .22).clamp(0.0, 1.0) : 1.0;
                  final rest = _flowDestinations(visible.length, box);
                  final ends = open
                      ? [
                          for (final end in rest)
                            Offset.lerp(anchor, end, openness)!
                        ]
                      : rest;
                  final plot = _layoutPlot(box, source, ends, visuals);
                  final (
                    relayNames: relayNames,
                    relays: relays,
                    relayWidth: relayWidth,
                    lines: lines
                  ) = plot;
                  final direct = [
                    for (final (i, item) in visible.indexed)
                      if (visuals[i]?.relay == null &&
                          item.result.path == text('直连', 'Direct'))
                        i,
                  ];
                  final singleDirect = widget.startInOverview &&
                          visible.length > 1 &&
                          visible.length <= 3 &&
                          direct.length == 1 &&
                          zoom == null
                      ? lines[direct.single].branch.computeMetrics().first
                      : null;
                  final directLabel = singleDirect
                      ?.getTangentForOffset(singleDirect.length * .54)
                      ?.position;
                  final twoWayDirect = directLabel != null &&
                      visible[direct.single].result.category ==
                          TargetResultCategory.checkPassed;
                  final compactLabels = widget.liveSession &&
                      visible.length > 3 &&
                      box.width < 490;
                  final labelWidth = math.min(
                      110.0,
                      compactLabels
                          ? math.max(
                              20.0, (box.width - 60) / (visible.length - 1) - 4)
                          : box.width *
                              (visible.length > 3 ? 1.76 : .92) /
                              visible.length);
                  return Listener(
                    key: const Key('access-map-canvas'),
                    behavior: HitTestBehavior.opaque,
                    onPointerDown: _pointerDown,
                    onPointerMove: grouped
                        ? (event) => _pointerMove(event, zoomIn: (point) {
                              if (!overview) return;
                              final hit =
                                  _nearestLine(point, lines, emphasized);
                              final eligible = [
                                for (final (i, branch) in slice.indexed)
                                  if (branch.indices.length > 1) i,
                              ];
                              if (eligible.isEmpty) return;
                              final index = hit != null &&
                                      eligible.contains(hit.index)
                                  ? hit.index
                                  : eligible.reduce((a, b) =>
                                      (ends[a] - point).distanceSquared <=
                                              (ends[b] - point).distanceSquared
                                          ? a
                                          : b);
                              _expand(slice[index], frame);
                            }, zoomOut: () {
                              if (expanded != null) _collapse(frame);
                            })
                        : null,
                    onPointerUp: _finishPointer,
                    onPointerCancel: _finishPointer,
                    child: GestureDetector(
                      behavior: HitTestBehavior.opaque,
                      onHorizontalDragStart:
                          canSwipe ? (_) => _horizontalTravel = 0 : null,
                      onHorizontalDragUpdate: canSwipe
                          ? (event) {
                              if (!_pinched) {
                                _horizontalTravel += event.delta.dx;
                              }
                            }
                          : null,
                      onHorizontalDragEnd: canSwipe
                          ? (_) {
                              if (!_pinched && _horizontalTravel.abs() >= 32) {
                                selectPosition(start +
                                    (_horizontalTravel < 0
                                        ? _windowSize
                                        : -_windowSize));
                              }
                            }
                          : null,
                      onTapUp: inspectLine == null &&
                              widget.lineReadings == null &&
                              !overview
                          ? null
                          : (event) {
                              if (_pinched) return;
                              final hit = _nearestLine(
                                  event.localPosition, lines, emphasized);
                              if (hit == null) return;
                              if (slice[hit.index].indices.length > 1) {
                                _expand(slice[hit.index], frame);
                                return;
                              }
                              final relay = visuals[hit.index]?.relay;
                              if (hit.trunk &&
                                  relay != null &&
                                  (widget.onInspectRelay != null ||
                                      widget.relayReadout != null) &&
                                  visuals
                                          .where((item) =>
                                              item?.relay?.id == relay.id)
                                          .length >
                                      1) {
                                _selectRelay(relay.id);
                                return;
                              }
                              selectPosition(start + hit.index);
                              if (widget.lineReadings == null) {
                                inspectLine?.call(visible[hit.index].identity);
                              }
                            },
                      child: Stack(children: [
                        if (anchor != null && foregroundOpacity < 1)
                          Positioned.fill(
                              child: _ZoomGhost(
                                  zoom: zoom!,
                                  box: box,
                                  source: source,
                                  anchor: anchor,
                                  openness: openness)),
                        Positioned.fill(
                            child: Opacity(
                          opacity: foregroundOpacity,
                          alwaysIncludeSemantics: true,
                          child: Stack(children: [
                            Positioned.fill(
                              child: TweenAnimationBuilder<double>(
                                key: ValueKey((
                                  focusedTarget != null
                                      ? selected.identity
                                      : null,
                                  focusedRelayId,
                                  device != null,
                                )),
                                tween: Tween(begin: .5, end: 0),
                                duration: focusedTarget != null ||
                                        focusedRelayId != null
                                    ? ExperienceMotion.inspection(context)
                                    : Duration.zero,
                                curve: Curves.easeOutCubic,
                                builder: (_, pulse, __) => CustomPaint(
                                  painter: _FlowPainter(
                                    ends: ends,
                                    targets: visible,
                                    lines: lines,
                                    visuals: visuals,
                                    pulse: pulse,
                                    selectedRelay: focusedRelayId,
                                    deviceSelected: device != null,
                                    emphasized: focusedTarget,
                                  ),
                                ),
                              ),
                            ),
                            if (animateReroutes)
                              Positioned.fill(
                                child: _RerouteMotion(branches: [
                                  for (final (i, target) in visible.indexed)
                                    if (target.result.routeSource ==
                                        RuntimeRouteSource.netpilot)
                                      lines[i].branch,
                                ]),
                              ),
                            for (final (i, end) in ends.indexed)
                              Positioned(
                                  left: (end.dx - labelWidth / 2)
                                      .clamp(
                                          6.0,
                                          math.max(
                                              6.0, box.width - labelWidth - 6))
                                      .toDouble(),
                                  width: labelWidth,
                                  top: end.dy -
                                      (slice[i].indices.length > 1 ? 40 : 25),
                                  height: 22,
                                  child: Opacity(
                                    opacity: labelOpacity,
                                    child: IgnorePointer(
                                      child: ExcludeSemantics(
                                        child: Container(
                                          decoration: i == focusedTarget &&
                                                  widget.startInOverview
                                              ? BoxDecoration(
                                                  color: Color.alphaBlend(
                                                    _flowColor(visible[i],
                                                            visuals[i])
                                                        .withValues(alpha: .08),
                                                    NetPilotTheme.graphDeep,
                                                  ),
                                                  borderRadius:
                                                      BorderRadius.circular(8),
                                                )
                                              : null,
                                          alignment: Alignment.center,
                                          child: slice[i].indices.length > 1
                                              ? Text(
                                                  groupCaption(visible[i],
                                                      compact: compactLabels),
                                                  maxLines: 1,
                                                  overflow:
                                                      TextOverflow.ellipsis,
                                                  style: theme
                                                      .textTheme.labelSmall
                                                      ?.copyWith(
                                                          color: NetPilotTheme
                                                              .graphMuted))
                                              : _endpointLabel(
                                                  visible[i].identity,
                                                  showPort: repeatHosts[
                                                          visible[i]
                                                              .identity
                                                              .value]! >
                                                      1,
                                                  style: theme
                                                      .textTheme.labelSmall
                                                      ?.copyWith(
                                                    color: i == focusedTarget
                                                        ? _flowColor(visible[i],
                                                            visuals[i])
                                                        : NetPilotTheme
                                                            .graphMuted,
                                                    fontWeight:
                                                        i == focusedTarget
                                                            ? FontWeight.w700
                                                            : FontWeight.w500,
                                                  ),
                                                ),
                                        ),
                                      ),
                                    ),
                                  )),
                            if (directLabel case final point?)
                              Positioned.fromRect(
                                rect: Rect.fromCenter(
                                    center: point, width: 52, height: 23),
                                child: IgnorePointer(
                                  child: DecoratedBox(
                                    decoration: BoxDecoration(
                                      color: twoWayDirect
                                          ? NetPilotTheme.healthySurface
                                          : NetPilotTheme.graphDeep,
                                      borderRadius: BorderRadius.circular(8),
                                    ),
                                    child: Center(
                                      child: Text(text('直连', 'Direct'),
                                          style: theme.textTheme.labelSmall
                                              ?.copyWith(
                                            color: twoWayDirect
                                                ? NetPilotTheme.healthy
                                                : NetPilotTheme.brand,
                                          )),
                                    ),
                                  ),
                                ),
                              ),
                            for (final relay in relays.entries)
                              Positioned.fromRect(
                                rect: Rect.fromCenter(
                                    center: relay.value,
                                    width: relayWidth,
                                    height: 48),
                                child: Tooltip(
                                  message: text(
                                      '查看节点 · ${relayNames[relay.key]!}',
                                      'Inspect node · ${relayNames[relay.key]!}'),
                                  child: InkResponse(
                                    key: ValueKey(
                                        ('access-map-relay', relay.key)),
                                    onTap: widget.onInspectRelay == null &&
                                            widget.relayReadout == null
                                        ? null
                                        : () => _selectRelay(relay.key),
                                    containedInkWell: true,
                                    radius: 24,
                                    child: Center(
                                      child: _RelayMarker(
                                        label: relayNames[relay.key]!,
                                        connections: widget
                                            .relayConnectionCounts[relay.key],
                                        selected: widget.relayReadout == null
                                            ? null
                                            : relay.key == focusedRelayId,
                                        emphasized: focusedTarget != null &&
                                            relay.key ==
                                                visuals[focusedTarget]
                                                    ?.relay
                                                    ?.id,
                                        compact: relayWidth < 96,
                                      ),
                                    ),
                                  ),
                                ),
                              ),
                            for (final i in [
                              for (var i = 0; i < ends.length; i++)
                                if (i != emphasized) i,
                              emphasized,
                            ])
                              Positioned.fromRect(
                                rect: Rect.fromCenter(
                                    center: ends[i], width: 48, height: 48),
                                child: Semantics(
                                  button: true,
                                  selected: i == focusedTarget,
                                  label: slice[i].indices.length > 1
                                      ? text(
                                          '${groupTitle(visible[i])} · ${groupState(slice[i].group)} · ${groupSize(slice[i].indices.length)}，点按展开',
                                          '${groupTitle(visible[i])} · ${groupState(slice[i].group)} · ${groupSize(slice[i].indices.length)}, tap to expand')
                                      : targetDescription(visible[i]),
                                  child: InkResponse(
                                    focusNode: i != emphasized
                                        ? null
                                        : slice[i].indices.length > 1
                                            ? _groupFocus
                                            : _targetFocus,
                                    key: slice[i].indices.length > 1
                                        ? ValueKey(
                                            'access-map-group-${start + i}')
                                        : ValueKey((
                                            'access-map-target',
                                            visible[i].identity
                                          )),
                                    onTap: () {
                                      if (_pinched) return;
                                      if (slice[i].indices.length > 1) {
                                        _expand(slice[i], frame);
                                      } else {
                                        selectPosition(start + i);
                                      }
                                    },
                                    containedInkWell: true,
                                    radius: 24,
                                    hoverColor: NetPilotTheme.brand
                                        .withValues(alpha: .12),
                                    focusColor: NetPilotTheme.brand
                                        .withValues(alpha: .24),
                                    child: slice[i].indices.length > 1
                                        ? Center(
                                            child: _GroupCount(
                                              count: slice[i].indices.length,
                                              color: _flowColor(
                                                  visible[i], visuals[i]),
                                            ),
                                          )
                                        : const SizedBox.expand(),
                                  ),
                                ),
                              ),
                          ]),
                        )),
                        Positioned.fromRect(
                          rect: Rect.fromCenter(
                              center: source, width: 110, height: 48),
                          child: Center(
                            child: _DeviceMarker(
                              label: text('本机', 'This device'),
                              selected: widget.deviceReadout == null
                                  ? null
                                  : device != null,
                              onTap: widget.deviceReadout == null
                                  ? widget.onBrowseLines
                                  : () => setState(() {
                                        _deviceSelected = true;
                                        _selectedRelay = null;
                                      }),
                            ),
                          ),
                        ),
                      ]),
                    ),
                  );
                });
          }),
        ),
      ),
    ]);
    final legend = ColoredBox(
      color:
          widget.startInOverview ? NetPilotTheme.graphBlue : Colors.transparent,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 8, 14, 12),
        child: Center(
          child: Wrap(
            spacing: 12,
            runSpacing: 5,
            children: [
              for (final category in widget.startInOverview
                  ? visible.map((item) => item.result.category).toSet()
                  : singleLine
                      ? [selected.result.category]
                      : TargetResultCategory.values)
                _PathLegend(category,
                    key: ValueKey(('access-map-legend', category)),
                    liveSession: widget.liveSession),
              if (hasLowerRate)
                _PathKey(
                  icon: Icons.show_chart,
                  color: _lowerRateColor,
                  label: text('下载比之前慢', 'Download slowed'),
                ),
              for (final source
                  in visible.map((item) => item.result.routeSource).toSet())
                if (targetRouteSourceLabel(context, source) case final label?)
                  _PathKey(
                    icon: source == RuntimeRouteSource.netpilot
                        ? Icons.alt_route_rounded
                        : Icons.horizontal_rule_rounded,
                    color: source == RuntimeRouteSource.netpilot
                        ? NetPilotTheme.brandDeep
                        : NetPilotTheme.graphMuted,
                    label: label,
                  ),
            ],
          ),
        ),
      ),
    );
    final detailPane = headerDuration == Duration.zero
        ? detail
        : AnimatedSize(
            duration: headerDuration,
            alignment: Alignment.topCenter,
            curve: ExperienceMotion.curve,
            child: detail,
          );
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      if (widget.startInOverview) animatedHeader,
      if (widget.connectionFilter case final filter?)
        Align(alignment: AlignmentDirectional.centerStart, child: filter),
      Material(
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NetPilotRadii.hero),
          side: BorderSide(color: theme.colorScheme.outlineVariant),
        ),
        clipBehavior: Clip.antiAlias,
        color: theme.colorScheme.surfaceContainerLowest,
        child: LayoutBuilder(builder: (context, constraints) {
          final sideBySide = widget.liveSession &&
              widget.startInOverview &&
              constraints.maxWidth >= NetPilotLayout.dashboardColumnsMinWidth &&
              MediaQuery.textScalerOf(context).scale(1) <= 1.3;
          final readings = Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              legend,
              const Divider(height: 1),
              detailPane,
            ],
          );
          if (!sideBySide) return Column(children: [diagram, readings]);
          return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Expanded(child: diagram),
            SizedBox(
              key: const Key('access-map-wide-readings'),
              width: (constraints.maxWidth * .32).clamp(208.0, 272.0),
              child: DecoratedBox(
                decoration: BoxDecoration(
                  border: BorderDirectional(
                      start:
                          BorderSide(color: theme.colorScheme.outlineVariant)),
                ),
                child: readings,
              ),
            ),
          ]);
        }),
      ),
    ]);
  }
}

List<Offset> _flowDestinations(int count, Size size) {
  final tall = size.height >= 270 && count <= 3;
  final margin = math.min(tall ? 52.0 : 30.0, size.width / 2);
  return [
    for (var i = 0; i < count; i++)
      Offset(
        count == 1
            ? size.width / 2
            : margin + (size.width - 2 * margin) * i / (count - 1),
        tall ? (i.isOdd ? 47 : 66) : (count > 3 && i.isOdd ? 72 : 40),
      ),
  ];
}

Offset? _zoomAnchor(_RouteZoom zoom, _MapFrame frame, Size size) {
  final overview = zoom.expanding ? zoom.previous : frame;
  final index =
      overview.branches.indexWhere((branch) => branch.group == zoom.group);
  return index < 0
      ? null
      : _flowDestinations(overview.targets.length, size)[index];
}

typedef _MapPlot = ({
  Map<String, String> relayNames,
  Map<String, Offset> relays,
  double relayWidth,
  List<_FlowLine> lines,
});

_MapPlot _layoutPlot(Size box, Offset source, List<Offset> ends,
    List<AccessPathRouteVisual?> visuals) {
  final relayNames = {
    for (final visual in visuals)
      if (visual?.relay case final relay?) relay.id: relay.label,
  };
  final relayWidth = relayNames.isEmpty
      ? 0.0
      : (box.width / relayNames.length - 8)
          .clamp(48.0, relayNames.length == 1 ? 116.0 : 108.0)
          .toDouble();
  double relayX(int index, String id) {
    if (box.height < 270 || relayNames.length != 1) {
      return box.width * (index + .5) / relayNames.length;
    }
    final destinations = [
      for (final (i, point) in ends.indexed)
        if (visuals[i]?.relay?.id == id) point.dx,
    ];
    final center = destinations.reduce((a, b) => a + b) / destinations.length;
    return center.clamp(relayWidth / 2 + 8, box.width - relayWidth / 2 - 8);
  }

  final relays = <String, Offset>{
    for (final (index, id) in relayNames.keys.indexed)
      id: Offset(relayX(index, id), box.height * .52),
  };
  final relayPoints = relays.values.toList();
  final relayStamps = [
    for (final point in relayPoints)
      Rect.fromCenter(center: point, width: relayWidth, height: 40).inflate(3),
  ];
  final lanes = _routingSlots(box.width, relayPoints, relayWidth);
  final usedLanes = <double>{};
  final lines = <_FlowLine>[];
  for (final (index, end) in ends.indexed) {
    final relay = relays[visuals[index]?.relay?.id];
    Offset? bypass;
    if (relay == null && lanes.isNotEmpty) {
      final desired = (source.dx + end.dx) / 2;
      final free = lanes.where((lane) => !usedLanes.contains(lane)).toList();
      final lane = (free.isNotEmpty ? free : lanes)
          .reduce((a, b) => (a - desired).abs() <= (b - desired).abs() ? a : b);
      usedLanes.add(lane);
      bypass = Offset(lane, relayPoints.first.dy);
    }
    lines.add(_FlowLine(source, end, relay,
        bypass: bypass, relayStamps: relayStamps));
  }
  return (
    relayNames: relayNames,
    relays: relays,
    relayWidth: relayWidth,
    lines: lines
  );
}

class _ZoomGhost extends StatelessWidget {
  const _ZoomGhost({
    required this.zoom,
    required this.box,
    required this.source,
    required this.anchor,
    required this.openness,
  });

  final _RouteZoom zoom;
  final Size box;
  final Offset source, anchor;
  final double openness;

  @override
  Widget build(BuildContext context) {
    final frame = zoom.previous;
    final original = _flowDestinations(frame.targets.length, box);
    final ends = zoom.expanding
        ? original
        : [for (final end in original) Offset.lerp(anchor, end, openness)!];
    final plot = _layoutPlot(box, source, ends, frame.visuals);
    return IgnorePointer(
      child: ExcludeSemantics(
        child: Opacity(
          key: const Key('access-map-zoom-ghost'),
          opacity: zoom.expanding ? 1 - openness : openness,
          child: Stack(children: [
            Positioned.fill(
              child: CustomPaint(
                painter: _FlowPainter(
                  ends: ends,
                  targets: frame.targets,
                  lines: plot.lines,
                  visuals: frame.visuals,
                  pulse: 0,
                  selectedRelay: null,
                  deviceSelected: false,
                  emphasized: frame.emphasized,
                ),
              ),
            ),
            for (final (index, end) in ends.indexed)
              if (frame.branches[index].indices.length > 1)
                Positioned.fromRect(
                  rect: Rect.fromCenter(center: end, width: 34, height: 34),
                  child: _GroupCount(
                    count: frame.branches[index].indices.length,
                    color:
                        _flowColor(frame.targets[index], frame.visuals[index]),
                  ),
                ),
          ]),
        ),
      ),
    );
  }
}

List<double> _routingSlots(
    double width, List<Offset> relays, double stampWidth) {
  if (relays.isEmpty) return const [];
  final slots = <double>[];
  void between(double left, double right) {
    final span = right - left;
    if (span <= 0) return;
    final count = ((span - 6) / 23).floor().clamp(1, 3);
    for (var i = 0; i < count; i++) {
      slots.add(left + span * (i + .5) / count);
    }
  }

  var left = 0.0;
  for (final relay in relays) {
    between(left, relay.dx - stampWidth / 2);
    left = relay.dx + stampWidth / 2;
  }
  between(left, width);
  return slots;
}

/// Each branch rises from the device, optionally through an observed relay.
/// Aligned endpoints still bend gently, so the map has no straight links.
Path _flowCurve(Offset from, Offset to) {
  final rise = to.dy - from.dy;
  final bow = (from.dx - to.dx).abs() < 24 ? 26.0 : 0.0;
  return Path()
    ..moveTo(from.dx, from.dy)
    ..cubicTo(from.dx + bow, from.dy + rise * .53, to.dx + bow,
        to.dy - rise * .45, to.dx, to.dy);
}

class _FlowLine {
  _FlowLine(Offset source, Offset target, Offset? relay,
      {Offset? bypass, List<Rect> relayStamps = const []})
      : trunk = relay == null ? null : _flowCurve(source, relay),
        branch = bypass == null
            ? _flowCurve(relay ?? source, target)
            : _bypassCurve(source, target, bypass, relayStamps);

  final Path? trunk;
  final Path branch;
}

/// Leave room to read and tap the relay stamps without visually joining
/// another flow to a relay it did not traverse.
Path _bypassCurve(
    Offset source, Offset target, Offset slot, List<Rect> relayStamps) {
  final below = source.dy - slot.dy;
  final above = slot.dy - target.dy;
  final smooth = Path()
    ..moveTo(source.dx, source.dy)
    ..cubicTo(source.dx, source.dy - below * .44, slot.dx, slot.dy + below * .6,
        slot.dx, slot.dy)
    ..cubicTo(slot.dx, slot.dy - above * .63, target.dx,
        target.dy + above * .48, target.dx, target.dy);
  final clearsNodes = smooth.computeMetrics().every((curve) {
    for (var distance = 0.0; distance < curve.length; distance += 5) {
      final point = curve.getTangentForOffset(distance)?.position;
      if (point != null && relayStamps.any((stamp) => stamp.contains(point))) {
        return false;
      }
    }
    return true;
  });
  if (clearsNodes) return smooth;

  final low = slot.dy + 25;
  final high = slot.dy - 25;
  return Path()
    ..moveTo(source.dx, source.dy)
    ..cubicTo(source.dx, (source.dy + low) / 2, slot.dx, low + 18, slot.dx, low)
    ..cubicTo(slot.dx + 3, low - 16, slot.dx - 3, high + 16, slot.dx, high)
    ..cubicTo(slot.dx, high - 17, target.dx, (target.dy + high) / 2, target.dx,
        target.dy);
}

({int index, bool trunk})? _nearestLine(
    Offset tap, List<_FlowLine> lines, int selected) {
  ({int index, bool trunk})? nearest;
  var distance = 18.0;
  for (final index in [
    selected,
    for (var i = 0; i < lines.length; i++)
      if (i != selected) i
  ]) {
    final line = lines[index];
    for (final (path, trunk) in [
      (line.branch, false),
      if (line.trunk case final trunk?) (trunk, true),
    ]) {
      for (final curve in path.computeMetrics()) {
        final count = math.max(1, (curve.length / 6).ceil());
        for (var i = 0; i <= count; i++) {
          final sample = curve.getTangentForOffset(curve.length * i / count);
          if (sample == null) continue;
          final gap = (tap - sample.position).distance;
          if (gap < distance) {
            distance = gap;
            nearest = (index: index, trunk: trunk);
          }
        }
      }
    }
  }
  return nearest;
}

class _DeviceMarker extends StatelessWidget {
  const _DeviceMarker(
      {required this.label, required this.selected, this.onTap});

  final String label;
  final bool? selected;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final active = selected == true;
    final foreground =
        active ? theme.colorScheme.onPrimary : NetPilotTheme.graphInk;
    return Semantics(
      key: const Key('access-map-device'),
      selected: selected,
      child: Material(
        color: active ? theme.colorScheme.primary : NetPilotTheme.graphDeep,
        animateColor: true,
        animationDuration: ExperienceMotion.transition(context),
        shape: StadiumBorder(
            side: BorderSide(
                color: active
                    ? theme.colorScheme.primary
                    : NetPilotTheme.graphBorder)),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          child: SizedBox(
            height: 48,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 13),
              child: Row(mainAxisSize: MainAxisSize.min, children: [
                Icon(Icons.devices_rounded, size: 18, color: foreground),
                const SizedBox(width: 7),
                Flexible(
                  child: Text(label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.labelMedium?.copyWith(
                          color: foreground, fontWeight: FontWeight.w700)),
                ),
              ]),
            ),
          ),
        ),
      ),
    );
  }
}

class _ConnectionMapSummary extends StatelessWidget {
  const _ConnectionMapSummary({
    required this.count,
    required this.address,
    required this.result,
    required this.onSelect,
  });

  final int count;
  final TargetIdentityView address;
  final String result;
  final VoidCallback onSelect;

  @override
  Widget build(BuildContext context) {
    if (count == 0) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Padding(
      key: const Key('access-map-overview'),
      padding: const EdgeInsets.all(12),
      child: SizedBox(
        width: double.infinity,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              targetText(
                  context,
                  '$count 条线路建议检查',
                  count == 1
                      ? '1 connection needs a check'
                      : '$count connections need a check'),
              style: theme.textTheme.labelLarge?.copyWith(color: colors.error),
            ),
            const SizedBox(height: 8),
            Text(address.value, style: theme.textTheme.titleLarge),
            const SizedBox(height: 4),
            Text(result,
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: colors.onSurfaceVariant,
                )),
            const SizedBox(height: 8),
            TextButton.icon(
              key: const Key('access-map-overview-select'),
              style: TextButton.styleFrom(
                backgroundColor: colors.primaryContainer,
                foregroundColor: colors.onPrimaryContainer,
              ),
              icon: const Icon(Icons.chevron_right_rounded, size: 18),
              iconAlignment: IconAlignment.end,
              label: Text(targetText(context, '查看线路', 'View connection')),
              onPressed: onSelect,
            ),
          ],
        ),
      ),
    );
  }
}

class _ConnectionMapAddress extends StatelessWidget {
  const _ConnectionMapAddress({required this.target, required this.onClear});

  final TargetIdentityView target;
  final VoidCallback onClear;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final protocol = target.family == 'any'
        ? target.protocol.toUpperCase()
        : targetProtocol(target);
    return Row(children: [
      Expanded(
        child: Wrap(
          spacing: 10,
          runSpacing: 4,
          alignment: WrapAlignment.spaceBetween,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text(target.value, style: theme.textTheme.titleLarge),
            Text('$protocol · ${target.port}',
                style: theme.textTheme.labelMedium?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                )),
          ],
        ),
      ),
      IconButton(
        key: const Key('access-map-clear-selection'),
        tooltip: targetText(context, '返回线路总览', 'Back to connection overview'),
        onPressed: onClear,
        icon: const Icon(Icons.close_rounded, size: 19),
      ),
    ]);
  }
}

class _LineVolumes extends StatelessWidget {
  const _LineVolumes(this.readings);

  final AccessMapLineReadings readings;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    Widget metric(IconData icon, String label, String value) => Expanded(
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              Icon(icon, size: 14, color: theme.colorScheme.onSurfaceVariant),
              const SizedBox(width: 4),
              Flexible(child: Text(label, style: theme.textTheme.bodySmall)),
            ]),
            const SizedBox(height: 3),
            Text(value, style: theme.textTheme.titleMedium),
          ]),
        );
    return Column(key: const Key('access-map-inline-volumes'), children: [
      const Divider(),
      const SizedBox(height: 8),
      Row(children: [
        metric(Icons.arrow_upward_rounded, targetText(context, '发送', 'Sent'),
            readings.sent),
        const SizedBox(height: 36, child: VerticalDivider(width: 20)),
        metric(Icons.arrow_downward_rounded,
            targetText(context, '接收', 'Received'), readings.received),
      ]),
      const SizedBox(height: 5),
    ]);
  }
}

class _SelectionDock extends StatelessWidget {
  const _SelectionDock(
      {required this.heading,
      required this.readings,
      required this.facts,
      required this.actions});

  final Widget heading;
  final AccessMapLineReadings? readings;
  final List<String> facts;
  final List<Widget> actions;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      key: const Key('access-map-inline-readout'),
      padding: const EdgeInsets.fromLTRB(14, 10, 14, 10),
      child: LayoutBuilder(builder: (context, constraints) {
        final wide = constraints.maxWidth >= 600 &&
            MediaQuery.textScalerOf(context).scale(1) <= 1.3 &&
            (facts.isNotEmpty || actions.isNotEmpty);
        final controls = [
          if (readings case final volume?) _LineVolumes(volume),
          if (facts.isNotEmpty)
            Wrap(
              key: const Key('access-map-inline-facts'),
              spacing: 7,
              runSpacing: 6,
              children: [
                for (final fact in facts)
                  DecoratedBox(
                    decoration: BoxDecoration(
                      color: NetPilotTheme.graphBlue,
                      borderRadius: BorderRadius.circular(7),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 9, vertical: 5),
                      child: Text(fact,
                          style: theme.textTheme.bodySmall
                              ?.copyWith(color: NetPilotTheme.graphInk)),
                    ),
                  ),
              ],
            ),
          if (facts.isNotEmpty && actions.isNotEmpty) const SizedBox(height: 4),
          if (actions.isNotEmpty)
            Wrap(
              spacing: 8,
              runSpacing: 4,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: actions,
            ),
        ];
        return wide
            ? Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Expanded(flex: 4, child: heading),
                  const SizedBox(width: 16),
                  Expanded(
                      flex: 6,
                      child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: controls)),
                ],
              )
            : Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  heading,
                  if (controls.isNotEmpty) const SizedBox(height: 8),
                  ...controls,
                ],
              );
      }),
    );
  }
}

Color _pathColor(TargetResultCategory category) => switch (category) {
      TargetResultCategory.checkPassed => ExperienceColors.positive,
      TargetResultCategory.needsAttention => NetPilotTheme.problem,
      TargetResultCategory.unconfirmed => NetPilotTheme.graphMuted,
    };

const _lowerRateColor = ExperienceColors.caution;

Color _flowColor(AccessPathTarget target, AccessPathRouteVisual? visual) =>
    visual?.lowerRate == true &&
            target.result.category != TargetResultCategory.needsAttention
        ? _lowerRateColor
        : _pathColor(target.result.category);

class _GroupCount extends StatelessWidget {
  const _GroupCount({required this.count, required this.color});

  final int count;
  final Color color;

  @override
  Widget build(BuildContext context) => Container(
        width: 34,
        height: 34,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: NetPilotTheme.graphBlue,
          shape: BoxShape.circle,
          border: Border.all(color: color, width: 1.3),
        ),
        child: Text('$count',
            style: Theme.of(context)
                .textTheme
                .labelLarge
                ?.copyWith(color: color, fontWeight: FontWeight.w800)),
      );
}

class _RelayMarker extends StatelessWidget {
  const _RelayMarker({
    required this.label,
    required this.connections,
    required this.emphasized,
    required this.selected,
    required this.compact,
  });

  final String label;
  final int? connections;
  final bool? selected;
  final bool emphasized, compact;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final active = selected == true;
    final color = active
        ? colors.onPrimary
        : emphasized
            ? colors.onPrimaryContainer
            : NetPilotTheme.brand;
    final style = theme.textTheme.labelSmall?.copyWith(
        color: active || emphasized ? color : NetPilotTheme.graphInk,
        fontWeight: FontWeight.w700);
    final icon = Icon(Icons.hub_outlined, size: 15, color: color);
    final name =
        Text(label, maxLines: 1, overflow: TextOverflow.ellipsis, style: style);
    return Semantics(
        selected: selected,
        child: AnimatedContainer(
          duration: ExperienceMotion.transition(context),
          curve: ExperienceMotion.curve,
          height: compact ? 38 : 33,
          padding: EdgeInsets.symmetric(horizontal: compact ? 4 : 8),
          alignment: Alignment.center,
          decoration: BoxDecoration(
            color: active
                ? colors.primary
                : emphasized
                    ? colors.primaryContainer
                    : NetPilotTheme.graphBlue,
            borderRadius: BorderRadius.circular(10),
            border: Border.all(
                color: active
                    ? colors.primary
                    : emphasized
                        ? colors.primary.withValues(alpha: .5)
                        : NetPilotTheme.graphBorder,
                width: active ? 1.4 : 1),
          ),
          child: compact
              ? Column(mainAxisAlignment: MainAxisAlignment.center, children: [
                  icon,
                  name,
                ])
              : Row(children: [
                  icon,
                  const SizedBox(width: 6),
                  Expanded(child: name),
                  if (connections case final count?) ...[
                    const SizedBox(width: 4),
                    Text('$count', style: style?.copyWith(color: color)),
                  ],
                ]),
        ));
  }
}

String _graphCategoryLabel(
    BuildContext context, TargetResultCategory category, bool liveSession) {
  if (!liveSession) return targetResultCategoryLabel(context, category);
  return switch (category) {
    TargetResultCategory.needsAttention =>
      targetText(context, '建议检查', 'Check suggested'),
    TargetResultCategory.checkPassed =>
      targetText(context, '双向收发', 'Two-way data'),
    TargetResultCategory.unconfirmed =>
      targetText(context, '未见双向数据', 'No two-way data'),
  };
}

class _PathLegend extends StatelessWidget {
  const _PathLegend(this.category, {super.key, required this.liveSession});
  final TargetResultCategory category;
  final bool liveSession;

  @override
  Widget build(BuildContext context) => _PathKey(
        icon: switch (category) {
          TargetResultCategory.needsAttention => Icons.error_outline_rounded,
          TargetResultCategory.checkPassed => Icons.circle,
          TargetResultCategory.unconfirmed => Icons.circle_outlined,
        },
        color: _pathColor(category),
        label: _graphCategoryLabel(context, category, liveSession),
      );
}

class _PathKey extends StatelessWidget {
  const _PathKey(
      {required this.icon, required this.color, required this.label});

  final IconData icon;
  final Color color;
  final String label;

  @override
  Widget build(BuildContext context) =>
      Row(mainAxisSize: MainAxisSize.min, children: [
        Icon(icon, size: 13, color: color),
        const SizedBox(width: 5),
        Flexible(
          child: Text(label,
              style: Theme.of(context)
                  .textTheme
                  .labelSmall
                  ?.copyWith(color: NetPilotTheme.graphMuted)),
        ),
      ]);
}

class _RerouteMotion extends StatefulWidget {
  const _RerouteMotion({required this.branches});

  final List<Path> branches;

  @override
  State<_RerouteMotion> createState() => _RerouteMotionState();
}

class _RerouteMotionState extends State<_RerouteMotion>
    with SingleTickerProviderStateMixin {
  late final AnimationController _progress;

  @override
  void initState() {
    super.initState();
    _progress = AnimationController(
        vsync: this, duration: const Duration(milliseconds: 1700))
      ..repeat();
  }

  @override
  void dispose() {
    _progress.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => IgnorePointer(
        child: RepaintBoundary(
          key: const Key('access-map-reroute-motion'),
          child: CustomPaint(
            painter: _RerouteMotionPainter(_progress, [
              for (final branch in widget.branches) ...branch.computeMetrics(),
            ]),
            willChange: true,
          ),
        ),
      );
}

class _RerouteMotionPainter extends CustomPainter {
  _RerouteMotionPainter(this.progress, this.branches)
      : super(repaint: progress);

  final Animation<double> progress;
  final List<PathMetric> branches;

  @override
  void paint(Canvas canvas, Size size) {
    final glow = Paint();
    final rim = Paint();
    final light = Paint();
    for (final (index, branch) in branches.indexed) {
      final phase = (progress.value + .19 * index) % 1;
      final point = branch
          .getTangentForOffset(branch.length * (.08 + .84 * phase))
          ?.position;
      if (point == null) continue;
      final alpha = math.min(1.0, math.min(phase, 1 - phase) * 12);
      canvas.drawCircle(point, 7,
          glow..color = NetPilotTheme.brandDeep.withValues(alpha: .28 * alpha));
      canvas.drawCircle(point, 4.4,
          rim..color = NetPilotTheme.brandDeep.withValues(alpha: alpha));
      canvas.drawCircle(
          point, 2.5, light..color = Colors.white.withValues(alpha: alpha));
    }
  }

  @override
  bool shouldRepaint(covariant _RerouteMotionPainter old) =>
      old.progress != progress || old.branches != branches;
}

class _FlowPainter extends CustomPainter {
  const _FlowPainter({
    required this.ends,
    required this.targets,
    required this.lines,
    required this.visuals,
    required this.pulse,
    required this.selectedRelay,
    required this.deviceSelected,
    required this.emphasized,
  });

  final List<Offset> ends;
  final List<AccessPathTarget> targets;
  final List<_FlowLine> lines;
  final List<AccessPathRouteVisual?> visuals;
  final double pulse;
  final String? selectedRelay;
  final bool deviceSelected;
  final int? emphasized;

  @override
  void paint(Canvas canvas, Size size) {
    final focusedRelays = {
      if (selectedRelay != null) selectedRelay,
      if (emphasized != null && !deviceSelected)
        visuals[emphasized!]?.relay?.id,
    };
    final drawnTrunks = <String>{};
    for (final i in [
      for (var i = 0; i < lines.length; i++)
        if (i != emphasized) i,
      if (emphasized != null) emphasized!,
    ]) {
      final relay = visuals[i]?.relay?.id;
      final focused = selectedRelay == null
          ? i == emphasized && !deviceSelected
          : relay == selectedRelay;
      final category = targets[i].result.category;
      final color = _flowColor(targets[i], visuals[i]);
      final line = lines[i];
      final ink = Paint()
        ..style = PaintingStyle.stroke
        ..strokeCap = StrokeCap.round
        ..strokeWidth = focused ? 3 : 1.7
        ..color = color.withValues(
            alpha: focused
                ? 1
                : (emphasized == null && selectedRelay == null ? .85 : .57));
      if (line.trunk case final trunk? when drawnTrunks.add(relay!)) {
        final highlighted = focusedRelays.contains(relay);
        const sharedLinkColor = NetPilotTheme.graphMuted;
        _paintLink(
            canvas,
            trunk,
            Paint()
              ..style = PaintingStyle.stroke
              ..strokeCap = StrokeCap.round
              ..strokeWidth = highlighted ? 2.7 : 2.1
              ..color =
                  sharedLinkColor.withValues(alpha: highlighted ? .88 : .62),
            sharedLinkColor,
            focused: highlighted);
      }
      _paintLink(canvas, line.branch, ink, color,
          focused: focused,
          dashed: targets[i].result.path == null,
          rerouted:
              targets[i].result.routeSource == RuntimeRouteSource.netpilot);
      _paintDestination(canvas, ends[i], category, color, focused);
    }
  }

  void _paintLink(Canvas canvas, Path route, Paint ink, Color color,
      {required bool focused, bool dashed = false, bool rerouted = false}) {
    if (dashed) {
      for (final curve in route.computeMetrics()) {
        for (double start = 0; start < curve.length; start += 8) {
          canvas.drawPath(
              curve.extractPath(start, math.min(start + 4, curve.length)), ink);
        }
      }
      return;
    }
    if (focused) {
      canvas.drawPath(
          route,
          Paint()
            ..style = PaintingStyle.stroke
            ..strokeCap = StrokeCap.round
            ..strokeWidth = 8 + 6 * pulse
            ..color = color.withValues(alpha: .16 + .18 * pulse));
    }
    if (rerouted) {
      canvas.drawPath(
          route,
          Paint()
            ..style = PaintingStyle.stroke
            ..strokeCap = StrokeCap.round
            ..strokeWidth = ink.strokeWidth + 3.5
            ..color = NetPilotTheme.brandDeep.withValues(alpha: .78));
    }
    canvas.drawPath(route, ink);
  }

  void _paintDestination(Canvas canvas, Offset end,
      TargetResultCategory category, Color color, bool focused) {
    final dot = focused ? 7.0 : 5.0;
    canvas.drawCircle(end, dot + 4,
        Paint()..color = color.withValues(alpha: focused ? .26 : .13));
    final marker = Paint()..color = color;
    switch (category) {
      case TargetResultCategory.needsAttention:
        canvas.drawCircle(end, dot + 1, marker);
        final mark = Paint()
          ..color = NetPilotTheme.graphBlue
          ..strokeCap = StrokeCap.round
          ..strokeWidth = 1.5;
        canvas.drawLine(
            end.translate(0, -.54 * dot), end.translate(0, .05 * dot), mark);
        canvas.drawCircle(end.translate(0, .53 * dot), .9, mark);
      case TargetResultCategory.checkPassed:
        canvas.drawCircle(end, dot, marker);
      case TargetResultCategory.unconfirmed:
        canvas.drawCircle(
            end,
            dot - 1,
            marker
              ..style = PaintingStyle.stroke
              ..strokeWidth = 2);
    }
  }

  @override
  bool shouldRepaint(covariant _FlowPainter old) =>
      old.ends != ends ||
      old.targets != targets ||
      old.lines != lines ||
      old.visuals != visuals ||
      old.pulse != pulse ||
      old.selectedRelay != selectedRelay ||
      old.deviceSelected != deviceSelected ||
      old.emphasized != emphasized;
}
