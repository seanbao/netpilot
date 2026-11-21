import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../bridge/models/runtime_models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/target_verification_models.dart';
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

typedef AccessMapTrafficTotals = ({
  int connections,
  int direct,
  int viaNode,
  int rerouted,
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

// Keep the static map geometry and hit targets outside the telemetry listener.
Widget _liveReading(
        ValueListenable<Object?>? source, Widget Function() build) =>
    source == null
        ? build()
        : ValueListenableBuilder(
            valueListenable: source, builder: (_, __, ___) => build());

/// A planar view of connection evidence, with the device below the relays
/// and destinations. Each link follows an observed route when available.
class AccessPathMap extends StatefulWidget {
  const AccessPathMap(
      {super.key,
      required this.targets,
      this.onOpen,
      this.recordAction,
      this.onInspectLine,
      this.onCheckLine,
      this.onAdjustRouting,
      this.onInspectRelay,
      this.onBrowseRelays,
      this.onBrowseLines,
      this.connectionFilter,
      this.closeButton,
      this.trafficTotals,
      this.lineReadings,
      this.relayReadout,
      this.deviceReadout,
      this.onOpenDevice,
      this.relayConnectionCounts = const {},
      this.routeVisuals = const {},
      this.packetSamples = const {},
      this.liveReadings,
      this.readPacket,
      this.liveSession = false,
      this.startInOverview = false,
      this.observationNotice,
      this.selectionScope,
      this.initialTarget})
      : assert(targets.length > 0);

  final List<AccessPathTarget> targets;
  final ValueChanged<TargetIdentityView>? onOpen;

  /// Access uses the same per-target action for the list, map and picker.
  final VoidCallback? Function(TargetIdentityView)? recordAction;
  final ValueChanged<TargetIdentityView>? onInspectLine;
  final ValueChanged<TargetIdentityView>? onCheckLine;
  final ValueChanged<TargetIdentityView>? onAdjustRouting;
  final ValueChanged<String>? onInspectRelay;
  final VoidCallback? onBrowseRelays;
  final VoidCallback? onBrowseLines;
  final Widget? connectionFilter;
  final Widget? closeButton;
  final AccessMapTrafficTotals? trafficTotals;
  final AccessMapLineReadings Function(TargetIdentityView)? lineReadings;
  final AccessMapReadout? Function(String)? relayReadout;
  final AccessMapReadout? deviceReadout;
  final VoidCallback? onOpenDevice;
  final Map<String, int> relayConnectionCounts;
  final Map<TargetIdentityView, AccessPathRouteVisual> routeVisuals;
  final Map<TargetIdentityView, (String, int)> packetSamples;
  final ValueListenable<Object?>? liveReadings;
  final (String, int)? Function(TargetIdentityView)? readPacket;
  (String, int)? packetFor(TargetIdentityView target) =>
      readPacket?.call(target) ?? packetSamples[target];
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
  (TargetIdentityView, int)? _selectedPacket;
  late bool _hasTargetSelection;
  TargetIdentityView? _requestedTarget;
  bool _restoredSelection = false;
  bool _deviceSelected = false;
  String? _selectedRelay;
  _RouteGroup? _expandedGroup;
  Map<_RouteGroup, List<int>>? _cachedGroups;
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

  // Zoom frames use light curves and never replace a settled, collision-checked plot.
  ({
    Size box,
    Offset source,
    List<Offset> ends,
    List<AccessPathRouteVisual?> visuals,
    _MapPlot plot
  })? _lastPlot;

  _MapPlot _visiblePlot(Size box, Offset source, List<Offset> ends,
      List<AccessPathRouteVisual?> visuals) {
    if (_zoom != null) {
      return _layoutPlot(box, source, ends, visuals, avoidCollisions: false);
    }
    final last = _lastPlot;
    if (last != null &&
        last.box == box &&
        last.source == source &&
        listEquals(last.ends, ends) &&
        listEquals(last.visuals, visuals)) {
      return last.plot;
    }
    final plot = _layoutPlot(box, source, ends, visuals);
    _lastPlot =
        (box: box, source: source, ends: ends, visuals: visuals, plot: plot);
    return plot;
  }

  int _preferredIndex() => widget.targets
      .indexWhere((item) => item.identity == widget.initialTarget);

  @override
  void didUpdateWidget(AccessPathMap oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!identical(widget.targets, oldWidget.targets) ||
        !identical(widget.routeVisuals, oldWidget.routeVisuals)) {
      _cachedGroups = null;
    }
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

  bool _canSelectTarget(TargetIdentityView target) =>
      widget.recordAction == null || widget.recordAction!(target) != null;

  int? _firstSelectable(_MapBranch branch) => branch.indices
      .where((i) => _canSelectTarget(widget.targets[i].identity))
      .firstOrNull;

  void _select(int index) {
    if (index < 0 || index >= widget.targets.length) return;
    final target = widget.targets[index].identity;
    if (!_canSelectTarget(target)) return;
    if (ExperienceMotion.inspection(context) != Duration.zero) {
      setState(
          () => _selectedPacket = (target, (_selectedPacket?.$2 ?? 0) + 1));
    }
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

  (String, int)? _branchSample(_MapBranch branch) {
    (String, int)? newest;
    for (final i in branch.indices) {
      final identity = widget.targets[i].identity;
      final sample = widget.packetFor(identity);
      if (sample != null && (newest == null || sample.$2 > newest.$2)) {
        newest = sample;
      }
    }
    return newest;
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

  Map<_RouteGroup, List<int>> get _groups {
    if (_cachedGroups case final groups?) return groups;
    final groups = <_RouteGroup, List<int>>{};
    for (final (index, target) in widget.targets.indexed) {
      groups.putIfAbsent(_groupFor(target), () => []).add(index);
    }
    return _cachedGroups = groups;
  }

  _RouteGroup? _expandableGroupAt(int index) {
    if (widget.targets.length <= _windowSize) return null;
    final group = _groupFor(widget.targets[index]);
    return _groups[group]!.length > 1 ? group : null;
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
    final index = targetIndex ??
        (branch.indices.contains(_index) &&
                _canSelectTarget(widget.targets[_index].identity)
            ? _index
            : _firstSelectable(branch));
    if (index == null || !_canSelectTarget(widget.targets[index].identity)) {
      return;
    }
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
      _index = index;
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
                    final enabled =
                        mounted && _canSelectTarget(target.identity);
                    return ListTile(
                      enabled: enabled,
                      selected: target.identity == current,
                      leading: Icon(target.result.icon,
                          color: targetRecentColor(
                              context, target.result.category)),
                      title: Text(targetEndpoint(target.identity)),
                      subtitle: Text(
                          '${targetProtocol(context, target.identity)} · ${target.result.label}'),
                      onTap: enabled
                          ? () =>
                              Navigator.of(sheetContext).pop(target.identity)
                          : null,
                    );
                  },
                ),
              ),
            ],
          ),
        ),
      ),
    );
    if (!mounted || chosen == null || !_canSelectTarget(chosen)) return;
    final index = widget.targets.indexWhere((item) => item.identity == chosen);
    if (index < 0) return;
    final group = _groupFor(widget.targets[index]);
    final related = _groups[group]!;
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
    final groups = _groups;
    final grouped = widget.targets.length > _windowSize &&
        groups.length < widget.targets.length;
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
    VoidCallback? openRecord(TargetIdentityView target) {
      if (widget.recordAction case final action?) return action(target);
      final open = widget.onOpen;
      return open == null ? null : () => open(target);
    }

    final onOpen = openRecord(selected.identity);
    final canInspectLines = widget.onInspectLine != null ||
        widget.onOpen != null ||
        widget.recordAction != null;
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
        canVerifyObservedTarget(selected.identity) &&
        widget.onCheckLine != null &&
        (selected.result.category == TargetResultCategory.needsAttention ||
            selectedBranch.group.lowerRate);
    final canAdjust = focusedTarget != null &&
        selectedBranch.indices.length == 1 &&
        widget.onAdjustRouting != null &&
        (widget.recordAction == null || onOpen != null);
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
          targetProtocol(context, target.identity),
          target.result.label,
          if (targetRouteSourceLabel(context, target.result.routeSource)
              case final source?)
            source,
        ].join(' · ');

    final selectable = branches.map(_firstSelectable).toList();
    final previousPosition =
        selectable.lastIndexWhere((i) => i != null, position - 1);
    final nextPosition = selectable.indexWhere((i) => i != null, position + 1);
    void selectPosition(int index) {
      if (index >= 0 && index < branches.length) {
        if (selectable[index] case final target?) _select(target);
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
    final attentionTone = widget.targets.any((target) =>
            target.result.category == TargetResultCategory.needsAttention)
        ? ExperienceTone.error
        : ExperienceTone.caution;
    final selectedTargetUnavailable = widget.liveSession &&
        _requestedTarget != null &&
        _requestedTarget != selected.identity;
    final header = Padding(
        padding: widget.startInOverview
            ? const EdgeInsets.only(bottom: 8)
            : const EdgeInsets.fromLTRB(16, 10, 6, 0),
        child: LayoutBuilder(builder: (context, constraints) {
          final heading =
              Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Semantics(
                header: true,
                child: Text(
                    widget.liveSession
                        ? text('近期连接', 'Recent connections')
                        : text('访问路径图', 'Access path map'),
                    style: (widget.startInOverview
                            ? theme.textTheme.headlineSmall
                            : theme.textTheme.titleMedium)
                        ?.copyWith(color: NetPilotTheme.graphInk))),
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
                                  : !canInspectLines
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
          ]);
          final actions = [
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
          ];
          final close = widget.closeButton;
          final stackActions = actions.length >= 2 &&
              (constraints.maxWidth < 470 ||
                  MediaQuery.textScalerOf(context).scale(1) > 1.3);
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(children: [
                Expanded(child: heading),
                if (!stackActions) ...actions,
                if (close != null) close,
              ]),
              if (stackActions)
                Wrap(
                  alignment: WrapAlignment.end,
                  children: actions,
                ),
            ],
          );
        }));
    final headerDuration = ExperienceMotion.inspection(context);
    final allowPackets = headerDuration != Duration.zero &&
        TickerMode.valuesOf(context).enabled &&
        ModalRoute.isCurrentOf(context) != false;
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
            problemCount: problemCount,
            attentionTone: attentionTone,
            destinations: widget.targets.length,
            totals: widget.trafficTotals,
            unconfirmedDestinations: widget.targets
                .where((target) =>
                    target.result.category == TargetResultCategory.unconfirmed)
                .length,
            address: selected.identity,
            grouped: selectedBranch.indices.length > 1,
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
            volumes: readings == null
                ? null
                : _liveReading(
                    widget.liveReadings,
                    () =>
                        _LineVolumes(widget.lineReadings!(selected.identity))),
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
                  onPressed: () => widget.onInspectLine!(selected.identity),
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
                    onPressed: previousPosition < 0
                        ? null
                        : () => selectPosition(previousPosition),
                    icon: const Icon(Icons.chevron_left_rounded),
                  ),
                  if (widget.targets.length > _windowSize)
                    Tooltip(
                      message: text('选择目标', 'Choose destination'),
                      child: TextButton(
                        key: const Key('access-map-pick'),
                        onPressed: selectable.any((i) => i != null)
                            ? () => _pickTarget(frame)
                            : null,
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
                    onPressed: nextPosition < 0
                        ? null
                        : () => selectPosition(nextPosition),
                    icon: const Icon(Icons.chevron_right_rounded),
                  ),
                ]),
              if ((onOpen != null || widget.recordAction != null) &&
                  !canCheck &&
                  readout == null &&
                  selectedBranch.indices.length == 1)
                TextButton.icon(
                  key: const Key('access-map-open'),
                  style: canAdjust || widget.onInspectLine != null
                      ? null
                      : primaryActionStyle,
                  onPressed: onOpen,
                  icon: const Icon(Icons.arrow_forward_rounded, size: 17),
                  label: Text(text('查看目标记录', 'Open target record')),
                ),
            ],
          );
    Widget diagram({double minimumHeight = 0}) => Column(children: [
          if (!widget.startInOverview) animatedHeader,
          Padding(
            padding: EdgeInsets.only(top: widget.startInOverview ? 0 : 4),
            child: Ink(
              decoration: const BoxDecoration(
                gradient: LinearGradient(
                  begin: Alignment.topCenter,
                  end: Alignment.bottomCenter,
                  colors: [
                    Colors.white,
                    NetPilotTheme.graphDeep,
                    NetPilotTheme.graphBlue
                  ],
                ),
              ),
              height: math.max(plotHeight, minimumHeight),
              child: LayoutBuilder(builder: (context, constraints) {
                final box = constraints.biggest;
                final source = Offset(box.width / 2, box.height - 30);
                final canvas = AnimatedBuilder(
                    animation: _zoomController,
                    builder: (context, _) {
                      final zoom = _zoom;
                      final anchor =
                          zoom == null ? null : _zoomAnchor(zoom, frame, box);
                      final openness = zoom != null && anchor != null
                          ? _openness(zoom)
                          : 1.0;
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
                      final plot = _visiblePlot(box, source, ends, visuals);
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
                          ? lines[direct.single].branchMetrics.first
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
                              ? math.max(20.0,
                                  (box.width - 60) / (visible.length - 1) - 4)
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
                                                  (ends[b] - point)
                                                      .distanceSquared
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
                          excludeFromSemantics: widget.recordAction != null,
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
                                  if (!_pinched &&
                                      _horizontalTravel.abs() >= 32) {
                                    selectPosition(start +
                                        (_horizontalTravel < 0
                                            ? _windowSize
                                            : -_windowSize));
                                  }
                                }
                              : null,
                          onTapUp: !canInspectLines &&
                                  widget.lineReadings == null &&
                                  !overview
                              ? null
                              : (event) {
                                  if (_pinched) return;
                                  final hit = _nearestLine(
                                      event.localPosition, lines, emphasized);
                                  if (hit == null ||
                                      selectable[start + hit.index] == null) {
                                    return;
                                  }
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
                                    final target = visible[hit.index].identity;
                                    if (widget.onInspectLine
                                        case final inspect?) {
                                      inspect(target);
                                    } else {
                                      openRecord(target)?.call();
                                    }
                                  }
                                },
                          child: Stack(children: [
                            const Positioned.fill(
                              child: IgnorePointer(
                                child: RepaintBoundary(
                                  child: CustomPaint(
                                    painter: _FlowGridPainter(),
                                    isComplex: true,
                                  ),
                                ),
                              ),
                            ),
                            if (anchor != null && foregroundOpacity < 1)
                              Positioned.fill(
                                  child: RepaintBoundary(
                                      child: _ZoomGhost(
                                          zoom: zoom!,
                                          box: box,
                                          source: source,
                                          anchor: anchor,
                                          openness: openness))),
                            Positioned.fill(
                                child: Opacity(
                              opacity: foregroundOpacity,
                              alwaysIncludeSemantics: true,
                              child: Stack(children: [
                                Positioned.fill(
                                  child: RepaintBoundary(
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
                                  )),
                                ),
                                if (allowPackets)
                                  Positioned.fill(
                                    child: RepaintBoundary(
                                        child: _liveReading(
                                            widget.liveReadings,
                                            () => _RerouteMotion(
                                                  selected: _selectedPacket,
                                                  paths: {
                                                    for (final (i, target)
                                                        in visible.indexed)
                                                      target.identity: lines[i]
                                                  },
                                                  samples: {
                                                    for (final (i, branch)
                                                        in slice.indexed)
                                                      if (_branchSample(branch)
                                                          case final sample?)
                                                        visible[i].identity:
                                                            sample,
                                                  },
                                                ))),
                                  ),
                                for (final (i, end) in ends.indexed)
                                  Positioned(
                                      left: (end.dx - labelWidth / 2)
                                          .clamp(
                                              6.0,
                                              math.max(6.0,
                                                  box.width - labelWidth - 6))
                                          .toDouble(),
                                      width: labelWidth,
                                      top: end.dy -
                                          (slice[i].indices.length > 1
                                              ? 40
                                              : 25),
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
                                                            .withValues(
                                                                alpha: .08),
                                                        NetPilotTheme.graphDeep,
                                                      ),
                                                      borderRadius:
                                                          BorderRadius.circular(
                                                              8),
                                                    )
                                                  : null,
                                              alignment: Alignment.center,
                                              child: slice[i].indices.length > 1
                                                  ? Text(
                                                      groupCaption(visible[i],
                                                          compact:
                                                              compactLabels),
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
                                                        fontFamily: 'monospace',
                                                        color:
                                                            i == focusedTarget
                                                                ? _flowColor(
                                                                    visible[i],
                                                                    visuals[i])
                                                                : NetPilotTheme
                                                                    .graphMuted,
                                                        fontWeight: i ==
                                                                focusedTarget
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
                                          borderRadius:
                                              BorderRadius.circular(8),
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
                                            connections:
                                                widget.relayConnectionCounts[
                                                    relay.key],
                                            selected: widget.relayReadout ==
                                                    null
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
                                      container: widget.recordAction != null,
                                      enabled: widget.recordAction == null
                                          ? null
                                          : selectable[start + i] != null,
                                      selected: i == focusedTarget &&
                                          selectable[start + i] != null,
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
                                        onTap: selectable[start + i] == null
                                            ? null
                                            : () {
                                                if (_pinched) return;
                                                if (slice[i].indices.length >
                                                    1) {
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
                                                  count:
                                                      slice[i].indices.length,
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
                            Positioned(
                              left: 0,
                              right: 0,
                              top: source.dy - 24,
                              height: 48,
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
                return RepaintBoundary(child: canvas);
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
          if (!sideBySide) return Column(children: [diagram(), readings]);
          final readingsWidth =
              (constraints.maxWidth * .38).clamp(230.0, 330.0);
          final minimumHeight = widget.closeButton == null
              ? 0.0
              : MediaQuery.textScalerOf(context).scale(1) > 1
                  ? 310.0
                  : 288.0;
          return Stack(children: [
            PositionedDirectional(
              top: 0,
              bottom: 0,
              start: 0,
              end: readingsWidth,
              child: const ColoredBox(color: NetPilotTheme.graphBlue),
            ),
            PositionedDirectional(
              top: 0,
              bottom: 0,
              end: 0,
              width: readingsWidth,
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: NetPilotTheme.fieldSurface,
                  border: BorderDirectional(
                      start:
                          BorderSide(color: theme.colorScheme.outlineVariant)),
                ),
              ),
            ),
            Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Expanded(child: diagram(minimumHeight: minimumHeight)),
              SizedBox(
                key: const Key('access-map-wide-readings'),
                width: readingsWidth,
                child: readings,
              ),
            ]),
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
    List<AccessPathRouteVisual?> visuals,
    {bool avoidCollisions = true}) {
  final relayNames = {
    for (final visual in visuals)
      if (visual?.relay case final relay?) relay.id: relay.label,
  };
  final relayWidth = relayNames.isEmpty
      ? 0.0
      : (box.width / relayNames.length - 8)
          .clamp(48.0, relayNames.length == 1 ? 132.0 : 108.0)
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
        bypass: bypass,
        relayStamps: relayStamps,
        avoidCollisions: avoidCollisions));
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
    final plot =
        _layoutPlot(box, source, ends, frame.visuals, avoidCollisions: false);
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
                  rect: Rect.fromCenter(center: end, width: 44, height: 28),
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
  _FlowLine(this.source, this.target, this.relay,
      {this.bypass, this.relayStamps = const [], required this.avoidCollisions})
      : trunk = relay == null ? null : _flowCurve(source, relay),
        branch = bypass == null
            ? _flowCurve(relay ?? source, target)
            : _bypassCurve(source, target, bypass, relayStamps,
                avoidCollisions: avoidCollisions);

  final Offset source, target;
  final Offset? relay, bypass;
  final List<Rect> relayStamps;
  final bool avoidCollisions;
  final Path? trunk;
  final Path branch;
  late final branchMetrics = branch.computeMetrics().toList(growable: false);

  bool hasSameGeometry(_FlowLine other) =>
      source == other.source &&
      target == other.target &&
      relay == other.relay &&
      bypass == other.bypass &&
      (bypass == null ||
          avoidCollisions == other.avoidCollisions &&
              listEquals(relayStamps, other.relayStamps));
}

/// Leave room to read and tap the relay stamps without visually joining
/// another flow to a relay it did not traverse.
Path _bypassCurve(
    Offset source, Offset target, Offset slot, List<Rect> relayStamps,
    {required bool avoidCollisions}) {
  final below = source.dy - slot.dy;
  final above = slot.dy - target.dy;
  final smooth = Path()
    ..moveTo(source.dx, source.dy)
    ..cubicTo(source.dx, source.dy - below * .44, slot.dx, slot.dy + below * .6,
        slot.dx, slot.dy)
    ..cubicTo(slot.dx, slot.dy - above * .63, target.dx,
        target.dy + above * .48, target.dx, target.dy);
  if (!avoidCollisions) return smooth;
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
      child: DecoratedBox(
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(NetPilotRadii.pill),
          boxShadow: [
            BoxShadow(
              color:
                  (active ? theme.colorScheme.primary : NetPilotTheme.graphInk)
                      .withValues(alpha: active ? .22 : .07),
              blurRadius: 10,
              offset: const Offset(0, 3),
            ),
          ],
        ),
        child: Material(
          color:
              active ? theme.colorScheme.primary : NetPilotTheme.fieldSurface,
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
                padding: const EdgeInsets.symmetric(horizontal: 14),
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
      ),
    );
  }
}

class _ConnectionMapSummary extends StatelessWidget {
  const _ConnectionMapSummary({
    required this.problemCount,
    required this.attentionTone,
    required this.destinations,
    required this.totals,
    required this.unconfirmedDestinations,
    required this.address,
    required this.grouped,
    required this.result,
    required this.onSelect,
  });

  final int problemCount, destinations, unconfirmedDestinations;
  final ExperienceTone attentionTone;
  final AccessMapTrafficTotals? totals;
  final TargetIdentityView address;
  final bool grouped;
  final String result;
  final VoidCallback onSelect;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final typography = Theme.of(context).textTheme;
    final traffic = totals;
    final unresolved = traffic == null
        ? 0
        : traffic.connections - traffic.direct - traffic.viaNode;
    final metrics = <(String, int)>[
      (text('目标', 'Destinations'), destinations),
      if (traffic != null) ...[
        (text('连接', 'Connections'), traffic.connections),
        (text('直连', 'Direct'), traffic.direct),
        (text('经节点', 'Via node'), traffic.viaNode),
        (text('已换线', 'Rerouted'), traffic.rerouted),
        if (unresolved > 0) (text('出口待确认', 'Exit unconfirmed'), unresolved),
      ],
    ];
    return Padding(
      key: const Key('access-map-overview'),
      padding: const EdgeInsets.all(10),
      child: ExperienceSection(
        radius: NetPilotRadii.hero,
        child: Padding(
          padding: const EdgeInsets.all(10),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              ExperienceStatusPill(
                dot: true,
                maxLines: 4,
                tone: problemCount > 0
                    ? attentionTone
                    : unconfirmedDestinations > 0
                        ? ExperienceTone.neutral
                        : ExperienceTone.positive,
                label: problemCount == 0
                    ? unconfirmedDestinations > 0
                        ? text('已读记录中暂无异常 · $unconfirmedDestinations 个目标待确认',
                            'No issues flagged in these records · $unconfirmedDestinations destinations unverified')
                        : text('全部连接平稳', 'Connections steady')
                    : text(
                        '$problemCount 个目标需关注',
                        problemCount == 1
                            ? '1 destination needs attention'
                            : '$problemCount destinations need attention'),
              ),
              const SizedBox(height: 8),
              LayoutBuilder(builder: (context, constraints) {
                const gap = 6.0;
                final columns = switch (metrics.length) {
                  5 || 6 => 3,
                  4 => 2,
                  _ => metrics.length,
                };
                return Column(
                  spacing: gap,
                  children: [
                    for (var start = 0;
                        start < metrics.length;
                        start += columns)
                      IntrinsicHeight(
                        child: Row(
                          spacing: gap,
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            for (final (label, value)
                                in metrics.skip(start).take(columns))
                              Expanded(
                                  child: DecoratedBox(
                                decoration: BoxDecoration(
                                  color: NetPilotTheme.fieldSurface,
                                  borderRadius: BorderRadius.circular(
                                      NetPilotRadii.control),
                                  border:
                                      Border.all(color: NetPilotTheme.hairline),
                                ),
                                child: Padding(
                                  padding: const EdgeInsets.symmetric(
                                      horizontal: 7, vertical: 4),
                                  child: Wrap(
                                    spacing: 6,
                                    crossAxisAlignment:
                                        WrapCrossAlignment.center,
                                    children: [
                                      Text('$value',
                                          style: typography.labelMedium
                                              ?.copyWith(
                                                  color:
                                                      NetPilotTheme.engineNavy,
                                                  fontFamily: 'monospace')),
                                      Text(label,
                                          style: typography.labelSmall
                                              ?.copyWith(
                                                  color: NetPilotTheme
                                                      .graphMuted)),
                                    ],
                                  ),
                                ),
                              )),
                          ],
                        ),
                      ),
                  ],
                );
              }),
              if (unconfirmedDestinations > 0 && problemCount > 0)
                Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: Text(
                    text(
                        '$unconfirmedDestinations 个目标收发待确认',
                        unconfirmedDestinations == 1
                            ? 'Traffic unconfirmed for 1 destination'
                            : 'Traffic unconfirmed for $unconfirmedDestinations destinations'),
                    style: typography.bodySmall
                        ?.copyWith(color: NetPilotTheme.graphMuted),
                  ),
                ),
              const SizedBox(height: 8),
              Container(
                width: double.infinity,
                decoration: BoxDecoration(
                  color: NetPilotTheme.graphBlue,
                  borderRadius: BorderRadius.circular(NetPilotRadii.control),
                ),
                padding: const EdgeInsets.fromLTRB(8, 7, 8, 0),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(targetEndpoint(address),
                        style: typography.labelLarge?.copyWith(
                            color: NetPilotTheme.engineNavy,
                            fontFamily: 'monospace')),
                    Text(result,
                        style: typography.bodySmall
                            ?.copyWith(color: NetPilotTheme.graphMuted)),
                    TextButton.icon(
                      key: const Key('access-map-overview-select'),
                      style: TextButton.styleFrom(
                        padding: EdgeInsets.zero,
                        alignment: AlignmentDirectional.centerStart,
                      ),
                      icon: const Icon(Icons.chevron_right_rounded, size: 17),
                      iconAlignment: IconAlignment.end,
                      label: Text(grouped
                          ? text('展开线路组', 'Expand connections')
                          : text('查看此连接', 'View connection')),
                      onPressed: onSelect,
                    ),
                  ],
                ),
              ),
            ],
          ),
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
        : targetProtocol(context, target);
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
    Widget metric(IconData icon, Color accent, String label, String value) =>
        Expanded(
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: NetPilotTheme.graphDeep,
              borderRadius: BorderRadius.circular(11),
              border: Border.all(
                  color: NetPilotTheme.graphBorder.withValues(alpha: .65)),
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(children: [
                      Icon(icon, size: 14, color: accent),
                      const SizedBox(width: 4),
                      Flexible(
                          child: Text(label,
                              style: theme.textTheme.bodySmall
                                  ?.copyWith(color: NetPilotTheme.graphMuted))),
                    ]),
                    const SizedBox(height: 3),
                    Text(value, style: theme.textTheme.titleMedium),
                  ]),
            ),
          ),
        );
    return Padding(
      key: const Key('access-map-inline-volumes'),
      padding: const EdgeInsets.only(top: 6, bottom: 6),
      child: Row(children: [
        metric(Icons.arrow_upward_rounded, NetPilotTheme.brand,
            targetText(context, '发送', 'Sent'), readings.sent),
        const SizedBox(width: 8),
        metric(Icons.arrow_downward_rounded, NetPilotTheme.healthy,
            targetText(context, '接收', 'Received'), readings.received),
      ]),
    );
  }
}

class _SelectionDock extends StatelessWidget {
  const _SelectionDock(
      {required this.heading,
      required this.volumes,
      required this.facts,
      required this.actions});

  final Widget heading;
  final Widget? volumes;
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
          if (volumes != null) volumes!,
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
    switch (target.result.category) {
      TargetResultCategory.needsAttention => NetPilotTheme.problem,
      _ when visual?.lowerRate == true => _lowerRateColor,
      TargetResultCategory.checkPassed
          when target.result.routeSource == RuntimeRouteSource.netpilot =>
        NetPilotTheme.brand,
      final category => _pathColor(category),
    };

class _GroupCount extends StatelessWidget {
  const _GroupCount({required this.count, required this.color});

  final int count;
  final Color color;

  @override
  Widget build(BuildContext context) => Container(
        constraints: const BoxConstraints(minWidth: 36),
        padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
        decoration: BoxDecoration(
          color: Color.alphaBlend(color.withValues(alpha: .075), Colors.white),
          borderRadius: BorderRadius.circular(NetPilotRadii.pill),
          border: Border.all(color: color.withValues(alpha: .23)),
          boxShadow: [
            BoxShadow(
              color: color.withValues(alpha: .12),
              blurRadius: 6,
              offset: const Offset(0, 1),
            ),
          ],
        ),
        child: Text(
          '$count',
          textAlign: TextAlign.center,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: Theme.of(context).textTheme.labelMedium?.copyWith(
              color: color,
              fontWeight: FontWeight.w700,
              fontFamily: 'monospace'),
        ),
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
          height: compact ? 38 : 34,
          padding: EdgeInsets.symmetric(horizontal: compact ? 4 : 9),
          alignment: Alignment.center,
          decoration: BoxDecoration(
            color: active
                ? colors.primary
                : emphasized
                    ? colors.primaryContainer
                    : Colors.white,
            borderRadius: BorderRadius.circular(NetPilotRadii.pill),
            border: Border.all(
              color: active
                  ? colors.primary
                  : emphasized
                      ? colors.primary.withValues(alpha: .5)
                      : NetPilotTheme.graphBorder,
            ),
            boxShadow: [
              BoxShadow(
                color: NetPilotTheme.graphInk
                    .withValues(alpha: active ? .16 : .05),
                blurRadius: 8,
                offset: const Offset(0, 2),
              ),
            ],
          ),
          child: compact
              ? Column(mainAxisAlignment: MainAxisAlignment.center, children: [
                  icon,
                  Flexible(child: name),
                ])
              : Row(children: [
                  icon,
                  const SizedBox(width: 6),
                  Expanded(child: name),
                  if (connections != null &&
                      MediaQuery.textScalerOf(context).scale(1) <= 1.3) ...[
                    const SizedBox(width: 5),
                    DecoratedBox(
                      decoration: BoxDecoration(
                        color: active
                            ? Colors.white.withValues(alpha: .2)
                            : colors.primaryContainer,
                        borderRadius: BorderRadius.circular(NetPilotRadii.pill),
                      ),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 5.5, vertical: 1),
                        child: Text('$connections',
                            style: style?.copyWith(
                                fontFamily: 'monospace',
                                color: active
                                    ? colors.onPrimary
                                    : colors.onPrimaryContainer)),
                      ),
                    ),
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
  const _RerouteMotion(
      {required this.paths, required this.samples, required this.selected});

  final Map<TargetIdentityView, _FlowLine> paths;
  final Map<TargetIdentityView, (String, int)> samples;
  final (TargetIdentityView, int)? selected;

  @override
  State<_RerouteMotion> createState() => _RerouteMotionState();
}

class _RerouteMotionState extends State<_RerouteMotion>
    with SingleTickerProviderStateMixin, WidgetsBindingObserver {
  late final AnimationController _progress;
  Set<TargetIdentityView> _playing = {};
  bool _foreground = true;

  @override
  void initState() {
    super.initState();
    final binding = WidgetsBinding.instance;
    binding.addObserver(this);
    _foreground = binding.lifecycleState == null ||
        binding.lifecycleState == AppLifecycleState.resumed;
    _progress = AnimationController(
        vsync: this, duration: const Duration(milliseconds: 1350))
      ..addStatusListener((status) {
        if (status == AnimationStatus.completed) setState(_playing.clear);
      });
    _update(null);
  }

  void _update(_RerouteMotion? previous) {
    final tapped = widget.selected;
    final fresh = {
      for (final entry in widget.samples.entries)
        if (previous?.samples[entry.key] != entry.value) entry.key,
    };
    if (previous != null &&
        tapped != null &&
        tapped != previous.selected &&
        widget.paths.containsKey(tapped.$1)) {
      _playing = {tapped.$1};
    } else if (fresh.isNotEmpty) {
      _playing = fresh;
    } else {
      _playing = _playing.intersection(widget.paths.keys.toSet());
      _playing.removeWhere((id) =>
          previous?.samples.containsKey(id) == true &&
          !widget.samples.containsKey(id));
      if (_playing.isEmpty) _progress.stop();
      return;
    }
    if (_foreground) _progress.forward(from: 0);
  }

  @override
  void didUpdateWidget(_RerouteMotion oldWidget) {
    super.didUpdateWidget(oldWidget);
    _update(oldWidget);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    if (!_foreground && _progress.isAnimating) setState(_progress.stop);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _progress.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => !_progress.isAnimating
      ? const SizedBox.expand()
      : IgnorePointer(
          key: const Key('access-map-reroute-motion'),
          child: CustomPaint(
            painter: _RerouteMotionPainter(_progress, [
              for (final id in _playing)
                if (widget.paths[id] case final path?) path
            ]),
            willChange: true,
          ),
        );
}

class _RerouteMotionPainter extends CustomPainter {
  _RerouteMotionPainter(this.progress, this.branches)
      : super(repaint: progress);

  final Animation<double> progress;
  final List<_FlowLine> branches;
  late final metrics = [
    for (final line in branches) ...line.branchMetrics,
  ];

  @override
  void paint(Canvas canvas, Size size) {
    if (progress.value >= 1) return;
    final wake = Paint()
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round
      ..strokeWidth = 3.2;
    final glow = Paint();
    final rim = Paint();
    final light = Paint();
    for (final (index, branch) in metrics.indexed) {
      final phase = progress.value * 1.12 - .06 * (index % 3);
      if (phase <= 0 || phase >= 1) continue;
      final headOffset = branch.length * (.08 + .84 * phase);
      final point = branch.getTangentForOffset(headOffset)?.position;
      if (point == null) continue;
      final alpha = math.min(1.0, math.min(phase, 1 - phase) * 12);
      final tailStart = math.max(branch.length * .05, headOffset - 22);
      if (headOffset > tailStart) {
        canvas.drawPath(
          branch.extractPath(tailStart, headOffset),
          wake
            ..color =
                NetPilotTheme.brandHighlight.withValues(alpha: .65 * alpha),
        );
      }
      canvas.drawCircle(point, 7.8,
          glow..color = NetPilotTheme.brandDeep.withValues(alpha: .28 * alpha));
      canvas.drawCircle(point, 4.6,
          rim..color = NetPilotTheme.brandDeep.withValues(alpha: alpha));
      canvas.drawCircle(point, 2.6,
          light..color = NetPilotTheme.brandHighlight.withValues(alpha: alpha));
    }
  }

  @override
  bool shouldRepaint(covariant _RerouteMotionPainter old) =>
      old.progress != progress || !listEquals(old.branches, branches);
}

class _FlowGridPainter extends CustomPainter {
  const _FlowGridPainter();

  @override
  void paint(Canvas canvas, Size size) => _paintDotMatrix(
        canvas,
        size,
        top: 14,
        color: NetPilotTheme.graphBorder.withValues(alpha: .72),
      );

  @override
  bool shouldRepaint(covariant _FlowGridPainter old) => false;
}

void _paintDotMatrix(Canvas canvas, Size size,
    {required double top, required Color color}) {
  final paint = Paint()..color = color;
  for (double y = top; y < size.height - 8; y += 18) {
    for (double x = 14; x < size.width - 8; x += 18) {
      canvas.drawCircle(Offset(x, y), .9, paint);
    }
  }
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
      final color = _flowColor(targets[i], visuals[i]);
      final accent = switch (color) {
        NetPilotTheme.problem => NetPilotTheme.problemBright,
        NetPilotTheme.healthy => NetPilotTheme.healthyBright,
        _lowerRateColor => NetPilotTheme.cautionBright,
        _ => color,
      };
      final line = lines[i];
      final ink = Paint()
        ..style = PaintingStyle.stroke
        ..strokeCap = StrokeCap.round
        ..strokeWidth = focused ? 2.6 : 1.65
        ..color = accent.withValues(
            alpha: focused
                ? 1
                : (emphasized == null && selectedRelay == null ? .86 : .56));
      if (line.trunk case final trunk? when drawnTrunks.add(relay!)) {
        final highlighted = focusedRelays.contains(relay);
        const sharedLinkColor = NetPilotTheme.graphMuted;
        _paintLink(
            canvas,
            trunk,
            Paint()
              ..style = PaintingStyle.stroke
              ..strokeCap = StrokeCap.round
              ..strokeWidth = highlighted ? 2.2 : 1.55
              ..color =
                  sharedLinkColor.withValues(alpha: highlighted ? .90 : .62),
            sharedLinkColor,
            focused: highlighted);
      }
      _paintLink(canvas, line.branch, ink, accent,
          focused: focused,
          dashed: targets[i].result.path == null,
          rerouted:
              targets[i].result.routeSource == RuntimeRouteSource.netpilot);
      _paintDestination(canvas, ends[i], color, focused);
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
            ..strokeWidth = ink.strokeWidth + 2
            ..color = NetPilotTheme.brand.withValues(alpha: .21));
    }
    canvas.drawPath(route, ink);
  }

  void _paintDestination(Canvas canvas, Offset end, Color color, bool focused) {
    final dot = focused ? 4.5 : 3.3;
    canvas.drawCircle(
        end, dot + 1.3, Paint()..color = NetPilotTheme.fieldSurface);
    canvas.drawCircle(end, dot, Paint()..color = color);
  }

  @override
  bool shouldRepaint(covariant _FlowPainter old) {
    if (old.pulse != pulse ||
        old.selectedRelay != selectedRelay ||
        old.deviceSelected != deviceSelected ||
        old.emphasized != emphasized ||
        !listEquals(old.ends, ends)) {
      return true;
    }
    for (var i = 0; i < lines.length; i++) {
      final result = targets[i].result;
      final previous = old.targets[i].result;
      if (!lines[i].hasSameGeometry(old.lines[i]) ||
          visuals[i]?.relay?.id != old.visuals[i]?.relay?.id ||
          _flowColor(targets[i], visuals[i]) !=
              _flowColor(old.targets[i], old.visuals[i]) ||
          (result.path == null) != (previous.path == null) ||
          (result.routeSource == RuntimeRouteSource.netpilot) !=
              (previous.routeSource == RuntimeRouteSource.netpilot)) {
        return true;
      }
    }
    return false;
  }
}

typedef AccessCircuitPath = ({
  String destination,
  String compactDestination,
  String relay,
  String relayDetail,
  Color color,
  bool active,
  (String, int)? packet,
  bool direct,
  bool problematic,
  bool rerouted,
  VoidCallback? onRelay,
  VoidCallback onDestination,
});

typedef AccessCircuitTopology = ({
  String destination,
  String? relay,
  bool rerouted,
  bool problematic,
});

/// A compact circuit over the same observed paths as the detailed map.
class AccessPathCircuit extends StatefulWidget {
  const AccessPathCircuit({
    super.key,
    required this.paths,
    required this.deviceLabel,
    required this.deviceDetail,
    required this.engineLabel,
    required this.engineDetail,
    required this.height,
    this.onDevice,
    this.motionScope,
    this.motionTopology,
    this.liveReadings,
    this.readPacket,
    this.readDeviceDetail,
  });

  final List<AccessCircuitPath> paths;
  final String deviceLabel, deviceDetail, engineLabel, engineDetail;
  final double height;
  final VoidCallback? onDevice;
  final Object? motionScope;
  final ValueListenable<Object?>? liveReadings;
  final (String, int)? Function(int pathIndex)? readPacket;
  (String, int)? packetAt(int pathIndex) =>
      readPacket?.call(pathIndex) ?? paths[pathIndex].packet;
  final String Function()? readDeviceDetail;

  /// The full topology when [paths] is a limited recent selection.
  final Set<AccessCircuitTopology>? motionTopology;

  @override
  State<AccessPathCircuit> createState() => _AccessPathCircuitState();
}

typedef _CircuitEdge = (String?, String?);

class _AccessPathCircuitState extends State<AccessPathCircuit> {
  final _motion = GlobalKey<_CircuitMotionLayerState>();

  @override
  Widget build(BuildContext context) {
    final paths = widget.paths;
    final theme = Theme.of(context);
    final relays = <String, AccessCircuitPath>{};
    for (final path in paths) {
      final previous = relays[path.relay];
      if (previous == null ||
          (path.rerouted && !previous.rerouted) ||
          (path.active && !previous.active && !previous.rerouted)) {
        relays[path.relay] = path;
      }
    }
    return Container(
      height: widget.height,
      decoration: BoxDecoration(
        color: const Color(0xfff8fafd),
        border: Border.all(color: const Color(0xffe7ecf4)),
        borderRadius: BorderRadius.circular(10),
      ),
      clipBehavior: Clip.antiAlias,
      child: LayoutBuilder(builder: (context, constraints) {
        final width = constraints.maxWidth;
        final compact = width < 440;
        final (deviceEnd, engineEnd, relayEnd) = !compact
            ? (.18, .38, .69)
            : MediaQuery.textScalerOf(context).scale(11.5) > 11.5
                ? (.21, .43, .68)
                : (.18, .37, .63);
        final bands = [
          0.0,
          width * deviceEnd,
          width * engineEnd,
          width * relayEnd,
          width
        ];
        const columnHeadHeight = 20.0;
        Rect cell(int column, double y) {
          final span = bands[column + 1] - bands[column];
          final inset = compact ? 2.5 : math.max(8.0, span * .12);
          return Rect.fromCenter(
            center: Offset(bands[column] + span / 2, y),
            width: math.min(span - inset * 2, column < 2 ? 110 : 170),
            height: column < 2 ? constraints.maxHeight - columnHeadHeight : 48,
          );
        }

        double row(int index, int size) =>
            columnHeadHeight +
            (constraints.maxHeight - columnHeadHeight) * (index + .5) / size;
        final relayRects = {
          for (final (i, relay) in relays.keys.indexed)
            relay: cell(2, row(i, relays.length)),
        };
        final device = cell(0, row(0, 1));
        final engine = cell(1, row(0, 1));
        final endpoints = [
          for (final (i, _) in paths.indexed) cell(3, row(i, paths.length)),
        ];
        final active = paths.any((path) => path.active);
        final links = <_CircuitLink>[
          (
            edge: (null, null),
            start: device.centerRight,
            end: engine.centerLeft,
            color: NetPilotTheme.brand,
            direct: false,
            gradient: active,
            active: active
          ),
          for (final path in relays.values)
            (
              edge: (path.relay, null),
              start: engine.centerRight,
              end: relayRects[path.relay]!.centerLeft,
              color: path.color,
              direct: path.direct,
              gradient: path.active && !path.direct && !path.problematic,
              active: path.active
            ),
          for (final (i, path) in paths.indexed)
            (
              edge: (path.relay, path.destination),
              start: relayRects[path.relay]!.centerRight,
              end: endpoints[i].centerLeft,
              color: path.color,
              direct: path.direct,
              gradient: path.active && !path.direct && !path.problematic,
              active: path.active
            ),
        ];
        Widget chip(
          Rect rect,
          String label, {
          String? detail,
          String? tooltip,
          Color surface = Colors.white,
          Gradient? surfaceGradient,
          Color border = const Color(0xffdce3ee),
          Color ink = const Color(0xff0b1324),
          Color detailInk = const Color(0xff475569),
          double borderWidth = 1,
          List<BoxShadow>? shadows,
          bool monoLabel = false,
          bool monoDetail = false,
          bool wrap = false,
          double radius = 8,
          VoidCallback? onTap,
        }) =>
            Positioned.fromRect(
              rect: rect,
              child: Tooltip(
                message:
                    tooltip ?? (detail == null ? label : '$label · $detail'),
                child: ExperienceTactile(
                  enabled: onTap != null,
                  pressedScale: 0.96,
                  child: Material(
                    type: MaterialType.transparency,
                    child: InkWell(
                      borderRadius: BorderRadius.circular(radius),
                      onTap: onTap,
                      child: Center(
                        child: AnimatedContainer(
                          duration: ExperienceMotion.transition(context),
                          curve: ExperienceMotion.curve,
                          width: double.infinity,
                          padding: EdgeInsets.symmetric(
                              horizontal: compact ? 4 : 8,
                              vertical: detail == null ? 6 : 5),
                          constraints: BoxConstraints(
                              minHeight: detail == null ? 29 : 37),
                          decoration: BoxDecoration(
                            color: surfaceGradient == null ? surface : null,
                            gradient: surfaceGradient,
                            borderRadius: BorderRadius.circular(radius),
                            border:
                                Border.all(color: border, width: borderWidth),
                            boxShadow: shadows ??
                                [
                                  BoxShadow(
                                    color: NetPilotTheme.ink
                                        .withValues(alpha: .04),
                                    blurRadius: 4,
                                    offset: const Offset(0, 1),
                                  ),
                                ],
                          ),
                          child: Column(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Text(
                                label,
                                maxLines: wrap ? null : 1,
                                overflow: wrap
                                    ? TextOverflow.clip
                                    : TextOverflow.ellipsis,
                                textAlign: TextAlign.center,
                                style: theme.textTheme.labelSmall?.copyWith(
                                  fontFamily: monoLabel ? 'monospace' : null,
                                  fontSize: monoLabel
                                      ? (compact ? 9.5 : 10.5)
                                      : (detail == null && compact
                                          ? 10.5
                                          : 11.5),
                                  height: 1.15,
                                  fontWeight: FontWeight.w700,
                                  color: ink,
                                ),
                              ),
                              if (detail != null) ...[
                                const SizedBox(height: 3),
                                Text(detail,
                                    maxLines: wrap ? null : 1,
                                    overflow: wrap
                                        ? TextOverflow.clip
                                        : TextOverflow.ellipsis,
                                    textAlign: TextAlign.center,
                                    style: theme.textTheme.labelSmall?.copyWith(
                                        fontFamily:
                                            monoDetail ? 'monospace' : null,
                                        fontSize: 9.8,
                                        height: 1,
                                        fontWeight: FontWeight.w600,
                                        color: detailInk)),
                              ],
                            ],
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            );
        final columns = [
          targetText(context, '本机', 'Device'),
          targetText(context, '引擎', 'Engine'),
          targetText(context, '出口', 'Outbound'),
          targetText(context, '目标', 'Target'),
        ];
        final motion = ExperienceMotion.inspection(context);
        return Stack(children: [
          Positioned.fill(
            child: IgnorePointer(
              child: RepaintBoundary(
                child: CustomPaint(
                  painter: _CircuitPainter(bands, links),
                  isComplex: true,
                ),
              ),
            ),
          ),
          Positioned.fill(
            child: _liveReading(
                widget.liveReadings,
                () => _CircuitMotionLayer(
                      key: _motion,
                      packets: {
                        for (final (i, path) in paths.indexed)
                          (path.relay, path.destination): widget.packetAt(i)
                      },
                      scope: _CircuitMotionKey(
                        widget.motionScope,
                        widget.motionTopology ??
                            {
                              for (final path in paths)
                                (
                                  destination: path.destination,
                                  relay: path.relay,
                                  rerouted: path.rerouted,
                                  problematic: path.problematic,
                                ),
                            },
                      ),
                      links: links,
                      animate: motion != Duration.zero &&
                          TickerMode.valuesOf(context).enabled,
                    )),
          ),
          Positioned.fill(
              child: GestureDetector(
            excludeFromSemantics: true,
            behavior: HitTestBehavior.opaque,
            onTapUp: (tap) {
              _CircuitEdge? nearest;
              var distance = 24.0;
              for (final link in links) {
                final metric = _circuitLinkPath(link.start, link.end)
                    .computeMetrics()
                    .firstOrNull;
                if (metric == null) continue;
                for (var offset = 0.0; offset <= metric.length; offset += 3) {
                  final point = metric.getTangentForOffset(offset)?.position;
                  if (point == null) continue;
                  final d = (tap.localPosition - point).distance;
                  if (d < distance) {
                    nearest = link.edge;
                    distance = d;
                  }
                }
              }
              if (nearest != null) _motion.currentState?.select(nearest);
            },
          )),
          for (final (index, title) in columns.indexed)
            Positioned(
              top: 5,
              left: bands[index],
              width: bands[index + 1] - bands[index],
              child: Text(title,
                  textAlign: TextAlign.center,
                  style: theme.textTheme.labelSmall?.copyWith(
                      fontSize: 10,
                      fontWeight: FontWeight.w600,
                      letterSpacing: 0.3,
                      color: NetPilotTheme.graphMuted)),
            ),
          _liveReading(
              widget.liveReadings,
              () => chip(device, widget.deviceLabel,
                  detail:
                      widget.readDeviceDetail?.call() ?? widget.deviceDetail,
                  wrap: true,
                  border: const Color(0xffcbd5e1),
                  borderWidth: 1.3,
                  detailInk: NetPilotTheme.brand,
                  radius: 9,
                  onTap: widget.onDevice)),
          chip(engine, widget.engineLabel,
              detail: widget.engineDetail,
              wrap: true,
              surface: NetPilotTheme.engineNavy,
              surfaceGradient: const LinearGradient(
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
                colors: [Color(0xff0d254c), Color(0xff133875)],
              ),
              border: const Color(0xff38bdf8).withValues(alpha: .42),
              borderWidth: 1.2,
              shadows: [
                BoxShadow(
                  color: NetPilotTheme.engineNavy.withValues(alpha: .26),
                  blurRadius: 10,
                  offset: const Offset(0, 3),
                ),
              ],
              ink: Colors.white,
              detailInk: const Color(0xff7dd3fc),
              radius: 9),
          for (final path in relays.values)
            chip(relayRects[path.relay]!, path.relay,
                detail: path.relayDetail,
                surface: path.problematic
                    ? NetPilotTheme.problemSurface
                    : path.direct
                        ? NetPilotTheme.healthySurface
                        : const Color(0xffeff6ff),
                border: path.problematic
                    ? NetPilotTheme.problemBorder
                    : path.direct
                        ? NetPilotTheme.healthyBorder
                        : path.active
                            ? NetPilotTheme.brand
                            : const Color(0xff93c5fd),
                ink: path.problematic
                    ? NetPilotTheme.problem
                    : path.direct
                        ? NetPilotTheme.healthy
                        : NetPilotTheme.ink,
                detailInk: path.problematic
                    ? NetPilotTheme.problem
                    : path.active
                        ? NetPilotTheme.healthy
                        : NetPilotTheme.graphMuted,
                borderWidth: path.active && !path.direct && !path.problematic
                    ? 1.5
                    : 1.2,
                shadows: path.active && !path.direct && !path.problematic
                    ? [
                        BoxShadow(
                          color: NetPilotTheme.brand.withValues(alpha: .14),
                          blurRadius: 8,
                          offset: const Offset(0, 2),
                        ),
                      ]
                    : null,
                radius: 8,
                onTap: path.onRelay == null
                    ? null
                    : () {
                        _motion.currentState?.select((path.relay, null));
                        path.onRelay!();
                      }),
          for (final (i, path) in paths.indexed)
            chip(endpoints[i],
                compact ? path.compactDestination : path.destination,
                surface: path.problematic
                    ? NetPilotTheme.problemSurface
                    : Colors.white,
                border: path.problematic
                    ? NetPilotTheme.problemBorder
                    : const Color(0xffdce3ee),
                ink: path.problematic
                    ? NetPilotTheme.problem
                    : path.direct
                        ? NetPilotTheme.healthy
                        : NetPilotTheme.ink,
                monoLabel: true,
                radius: 6,
                tooltip: path.destination, onTap: () {
              _motion.currentState?.select((path.relay, path.destination));
              path.onDestination();
            }),
        ]);
      }),
    );
  }
}

typedef _CircuitLink = ({
  _CircuitEdge edge,
  Offset start,
  Offset end,
  Color color,
  bool direct,
  bool gradient,
  bool active,
});

class _CircuitPainter extends CustomPainter {
  const _CircuitPainter(this.bands, this.links);

  final List<double> bands;
  final List<_CircuitLink> links;

  @override
  void paint(Canvas canvas, Size size) {
    _paintDotMatrix(canvas, size,
        top: 26, color: const Color(0xffdce3ee).withValues(alpha: .72));
    final guide = Paint()
      ..color = const Color(0xffe7edf5)
      ..strokeWidth = 1;
    for (final x in bands.skip(1).take(3)) {
      canvas.drawLine(Offset(x, 0), Offset(x, size.height), guide);
    }
    final portRing = Paint()..color = Colors.white;
    for (final link in links) {
      final start = link.start;
      final end = link.end;
      final path = _circuitLinkPath(start, end);
      if (link.gradient) {
        canvas.drawPath(
          path,
          Paint()
            ..color = NetPilotTheme.brand.withValues(alpha: .10)
            ..style = PaintingStyle.stroke
            ..strokeCap = StrokeCap.round
            ..strokeWidth = 6,
        );
      }
      final ink = Paint()
        ..color = link.color
        ..style = PaintingStyle.stroke
        ..strokeCap = StrokeCap.round
        ..strokeWidth = link.gradient ? 2.3 : 1.85;
      if (link.gradient) {
        ink.shader = const LinearGradient(
          colors: [NetPilotTheme.brand, NetPilotTheme.cyan],
        ).createShader(
            Rect.fromLTWH(start.dx, 0, end.dx - start.dx, size.height));
      }
      if (link.direct) {
        for (final metric in path.computeMetrics()) {
          for (double offset = 0; offset < metric.length; offset += 7) {
            canvas.drawPath(
                metric.extractPath(offset, math.min(offset + 4, metric.length)),
                ink);
          }
        }
      } else {
        canvas.drawPath(path, ink);
      }
      // Precision PCB terminal junction ports at start and end of each wire.
      final portFill = Paint()
        ..color = link.gradient ? NetPilotTheme.cyan : link.color;
      final startFill = Paint()
        ..color = link.gradient ? NetPilotTheme.brand : link.color;
      canvas.drawCircle(start, 3.2, portRing);
      canvas.drawCircle(start, 2.0, startFill);
      canvas.drawCircle(end, 3.2, portRing);
      canvas.drawCircle(end, 2.0, portFill);
    }
  }

  @override
  bool shouldRepaint(covariant _CircuitPainter old) {
    if (!listEquals(bands, old.bands) || links.length != old.links.length) {
      return true;
    }
    for (final (index, link) in links.indexed) {
      final previous = old.links[index];
      if (link.start != previous.start ||
          link.end != previous.end ||
          link.color != previous.color ||
          link.direct != previous.direct ||
          link.gradient != previous.gradient) {
        return true;
      }
    }
    return false;
  }
}

Path _circuitLinkPath(Offset start, Offset end) {
  final bend = (end.dx - start.dx) * .55;
  return Path()
    ..moveTo(start.dx, start.dy)
    ..cubicTo(start.dx + bend, start.dy, end.dx - bend, end.dy, end.dx, end.dy);
}

class _CircuitMotionKey {
  const _CircuitMotionKey(this.scope, this.topology);

  final Object? scope;
  final Set<AccessCircuitTopology> topology;

  @override
  bool operator ==(Object other) =>
      other is _CircuitMotionKey &&
      scope == other.scope &&
      setEquals(topology, other.topology);

  @override
  int get hashCode => Object.hash(scope, Object.hashAllUnordered(topology));
}

class _CircuitMotionLayer extends StatefulWidget {
  const _CircuitMotionLayer({
    required super.key,
    required this.links,
    required this.packets,
    required this.scope,
    required this.animate,
  });

  final List<_CircuitLink> links;
  final Map<_CircuitEdge, (String, int)?> packets;
  final _CircuitMotionKey scope;
  final bool animate;

  @override
  State<_CircuitMotionLayer> createState() => _CircuitMotionLayerState();
}

class _CircuitMotionLayerState extends State<_CircuitMotionLayer>
    with SingleTickerProviderStateMixin, WidgetsBindingObserver {
  late final AnimationController _controller;
  late final Animation<double> _progress;
  Set<_CircuitEdge> _edges = {};
  bool _foreground = true;

  @override
  void initState() {
    super.initState();
    final binding = WidgetsBinding.instance;
    binding.addObserver(this);
    _foreground = binding.lifecycleState == null ||
        binding.lifecycleState == AppLifecycleState.resumed;
    _controller = AnimationController(
        vsync: this, duration: const Duration(milliseconds: 1350))
      ..addStatusListener((status) {
        if (status == AnimationStatus.completed) setState(_edges.clear);
      });
    _progress = _controller.drive(CurveTween(curve: Curves.easeInOutCubic));
    _updatePackets(null);
  }

  void _play(Set<_CircuitEdge> edges) {
    _edges = edges;
    if (edges.isEmpty || !_foreground || !widget.animate) {
      _controller.stop();
    } else {
      _controller.forward(from: 0);
    }
  }

  void select(_CircuitEdge edge) {
    if (widget.animate && _foreground) setState(() => _play({edge}));
  }

  void _updatePackets(_CircuitMotionLayer? old) {
    final fresh = <_CircuitEdge>{};
    final eligible = <_CircuitEdge>{};
    for (final entry in widget.packets.entries) {
      if (entry.value == null) continue;
      final route = {(null, null), (entry.key.$1, null), entry.key};
      eligible.addAll(route);
      if (old == null ||
          old.scope != widget.scope ||
          old.packets.containsKey(entry.key) &&
              old.packets[entry.key] != entry.value) {
        fresh.addAll(route);
      }
    }
    if (fresh.isNotEmpty || old?.scope != widget.scope || !widget.animate) {
      _play(fresh);
    } else if (old != null && !mapEquals(old.packets, widget.packets)) {
      _edges = _edges.intersection(eligible);
      if (_edges.isEmpty) _controller.stop();
    }
  }

  @override
  void didUpdateWidget(_CircuitMotionLayer oldWidget) {
    super.didUpdateWidget(oldWidget);
    _updatePackets(oldWidget);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    if (!_foreground && _controller.isAnimating) setState(() => _play({}));
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (!widget.animate || !_controller.isAnimating) {
      return const SizedBox.expand();
    }
    return IgnorePointer(
      child: RepaintBoundary(
        child: CustomPaint(
          painter: _CircuitCometPainter(widget.links, _edges, _progress),
          willChange: true,
        ),
      ),
    );
  }
}

typedef _CircuitComet = ({Offset start, Offset end, Color color, int stagger});

class _CircuitCometPainter extends CustomPainter {
  _CircuitCometPainter(
      List<_CircuitLink> links, Set<_CircuitEdge> edges, this.progress)
      : comets = [
          for (final (index, link) in links.indexed)
            if (edges.contains(link.edge))
              (
                start: link.start,
                end: link.end,
                color: link.gradient ? const Color(0xff38bdf8) : link.color,
                stagger: index % 3,
              ),
        ],
        super(repaint: progress);

  final Animation<double> progress;
  final List<_CircuitComet> comets;
  late final _trails = [
    for (final comet in comets)
      for (final metric
          in _circuitLinkPath(comet.start, comet.end).computeMetrics())
        (comet, metric),
  ];

  @override
  void paint(Canvas canvas, Size size) {
    final value = progress.value;
    if (value >= 1) return;
    final arc = Paint()
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round
      ..strokeWidth = 3.2;
    final glow = Paint();
    for (final (comet, metric) in _trails) {
      final phase = value * 1.12 - comet.stagger * .06;
      if (phase <= .02 || phase >= .98) continue;
      final head = metric.length * phase;
      final tail = math.max(0.0, head - 24);
      final alpha = math.min(1.0, math.min(phase, 1 - phase) * 5.0);
      canvas.drawPath(metric.extractPath(tail, head),
          arc..color = comet.color.withValues(alpha: .72 * alpha));
      if (metric.getTangentForOffset(head)?.position case final point?) {
        canvas.drawCircle(
            point, 5, glow..color = comet.color.withValues(alpha: .28 * alpha));
        canvas.drawCircle(
            point, 2.5, glow..color = Colors.white.withValues(alpha: alpha));
      }
    }
  }

  @override
  bool shouldRepaint(covariant _CircuitCometPainter old) =>
      progress != old.progress || !listEquals(comets, old.comets);
}
