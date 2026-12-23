part of 'access_path_map.dart';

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
    this.horizontal = false,
    this.selectedIndex,
    this.selectedRelay,
    this.originalRelay,
    this.destinationIcon,
    this.destinationDetail,
    this.onExpand,
  });

  final List<AccessCircuitPath> paths;
  final String deviceLabel, deviceDetail, engineLabel, engineDetail;
  final double height;
  final bool horizontal;
  final int? selectedIndex;
  final String? selectedRelay;
  final String? originalRelay;
  final Widget? Function(int index)? destinationIcon;
  final Widget Function(int index)? destinationDetail;
  final VoidCallback? onExpand;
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

const _directInk = Color(0xff00a58b);
const _mapShadow = [
  BoxShadow(color: Color(0x20245386), blurRadius: 10, offset: Offset(0, 4)),
  BoxShadow(color: Color(0x12245386), blurRadius: 2, offset: Offset(0, 1)),
];

typedef _CircuitLink = ({
  _CircuitEdge edge,
  Offset start,
  Offset end,
  Color color,
  bool dashed,
  bool horizontal,
  bool dimmed,
  bool selected,
});

Path _circuitLinkPath(Offset start, Offset end, bool horizontal) {
  final diff = end - start;
  final a = start +
      (horizontal
          ? Offset(diff.dx * .5, 0)
          : Offset(diff.dx * .04, diff.dy * .53));
  final b = end -
      (horizontal
          ? Offset(diff.dx * .46, 0)
          : Offset(diff.dx * .06, diff.dy * .5));
  return Path()
    ..moveTo(start.dx, start.dy)
    ..cubicTo(a.dx, a.dy, b.dx, b.dy, end.dx, end.dy);
}

class _AccessPathCircuitState extends State<AccessPathCircuit> {
  final _motion = GlobalKey<_CircuitMotionLayerState>();

  @override
  Widget build(BuildContext context) {
    final paths = widget.paths;
    final relays = {for (final path in paths) path.relay: path};
    final horizontal = widget.horizontal;
    final original = paths.length == 1 ? widget.originalRelay : null;
    final selected = widget.selectedIndex;
    final focus =
        selected != null ? paths[selected].relay : widget.selectedRelay;
    final motion = ExperienceMotion.inspection(context);
    final topology = _CircuitMotionKey(
      widget.motionScope,
      widget.motionTopology ??
          {
            for (final p in paths)
              (
                destination: p.destination,
                relay: p.relay,
                rerouted: p.rerouted,
                problematic: p.problematic
              ),
          },
    );
    return SizedBox(
      height: widget.height,
      child: LayoutBuilder(builder: (context, constraints) {
        final width = constraints.maxWidth, height = constraints.maxHeight;
        final compact =
            NetPilotLayout.compactControlsOf(MediaQuery.sizeOf(context));
        final slim = width < 560;
        final small = height < (compact && !horizontal ? 214 : 240);
        final stagger = slim && paths.length > 3;
        final gap = (horizontal ? height : width) / math.max(1, paths.length);
        // Wide portrait folds have room for six destinations, but not six
        // full hostnames on one line. Split only at a real DNS separator.
        String? wrappedLabel(String name) {
          if (horizontal ||
              small ||
              name.length < (slim ? 12 : math.max(12, (gap - 12) / 7)) ||
              name.length > 24 ||
              name.contains(':') ||
              name.contains(' ') ||
              MediaQuery.textScalerOf(context).scale(1) > 1.1) {
            return null;
          }
          final stops = RegExp(r'\.')
              .allMatches(name)
              .map((m) => m.end)
              .where((pos) => pos >= 3 && pos < name.length - 2);
          if (stops.isEmpty || RegExp(r'^[\d.]+$').hasMatch(name)) return null;
          final center = name.length / 2;
          final pos = stops.reduce(
              (a, b) => (a - center).abs() < (b - center).abs() ? a : b);
          return '${name.substring(0, pos)}\n${name.substring(pos)}';
        }

        final wrapped = paths
            .map((p) =>
                paths.length > 3 ? wrappedLabel(p.compactDestination) : null)
            .toList();
        // Keep a full touch target at the edge. Give the saved space to
        // the relay fan-out and to the destination label column.
        final source = horizontal
            ? Offset((width * .077).clamp(35.0, 56.0), height * .5)
            : Offset(width * .5, height - 26);
        final count = relays.length + (original == null ? 0 : 1);
        // Destinations are ordered by exit. Bias an uneven pair towards
        // its larger fan without moving either pill off the canvas.
        final relayWidth = horizontal
            ? math.min(200.0, width * .34)
            : math.min(width / count - 6, slim ? 156.0 : 199.0);
        var pairOffset = 0.0;
        if (relays.length == 2 && original == null) {
          final first = paths.where((p) => p.relay == relays.keys.first);
          pairOffset = (first.length / paths.length - .5) * .28;
        }
        Offset junction(int i) {
          final ratio = switch (count) {
            3 => .5 + (i - 1) * (horizontal ? .34 : .323),
            2 => (i == 0 ? .245 : .755) + pairOffset,
            _ => (i + .5) / count,
          };
          if (horizontal) {
            var y = height * ratio;
            // Each comparison marker needs 49 dp above its anchor for the
            // caption and 24 below for the chip. Leave room for both even
            // with the landscape taskbar and the compact toolbar visible.
            if (original != null && height >= 146) {
              y = i == 0
                  ? math.max(49.0, y)
                  : math.min(height - 24, math.max(122.0, y));
            }
            return Offset(width * .356,
                height < 48 ? height / 2 : y.clamp(24.0, height - 24));
          }
          return Offset(
              (width * ratio).clamp(relayWidth / 2, width - relayWidth / 2),
              math.min(height * .636, source.dy - 52));
        }

        final hubs = {
          for (final (i, name) in relays.keys.indexed) name: junction(i)
        };
        Offset endpoint(int i) {
          final six = paths.length == 6;
          if (horizontal) {
            final y = six
                ? const [.08, .239, .42, .58, .762, .92][i]
                : (i + .5) / paths.length;
            return Offset(width * (i.isEven ? .632 : .656), height * y);
          }
          // Stagger alternate labels on a narrow display. A book fold has
          // room for longer host names in a shallow arc.
          final x = !six
              ? (i + .5) / paths.length
              : slim
                  ? const [.106, .260, .418, .582, .740, .894][i]
                  : const [.085, .247, .415, .585, .753, .915][i];
          final y = six
              ? (slim
                  ? const [.327, .158, .315, .147, .315, .158][i]
                  : const [.293, .178, .244, .244, .178, .293][i])
              : stagger
                  ? (i.isEven ? .325 : .15)
                  : switch (paths.length) {
                      5 => const [.288, .174, .238, .174, .288][i],
                      4 => const [.28, .176, .176, .28][i],
                      3 => const [.247, .171, .247][i],
                      1 => .17,
                      _ => .22
                    };
          return Offset(
              width * x,
              small
                  ? 27
                  : math.max(
                      wrapped[i] != null
                          ? (slim ? 56.0 : 62.0)
                          : slim
                              ? 46.0
                              : 53.0,
                      height * y));
        }

        final endpoints = List.generate(paths.length, endpoint);
        final links = <_CircuitLink>[];
        final actions = <_CircuitEdge, VoidCallback>{};
        void connect(_CircuitEdge edge, Offset from, Offset to, Color ink,
            {required bool highlight, bool dashed = false, VoidCallback? tap}) {
          links.add((
            edge: edge,
            start: from,
            end: to,
            color: ink,
            horizontal: horizontal,
            dashed: dashed,
            selected: highlight,
            dimmed: focus != null && !highlight
          ));
          if (tap != null) actions[edge] = tap;
        }

        if (original != null) {
          final via = junction(1);
          // This branch is context only, never an observed transfer.
          for (final (a, b) in [(source, via), (via, endpoints.first)]) {
            links.add((
              edge: (null, original),
              start: a,
              end: b,
              color: NetPilotTheme.graphMuted,
              horizontal: horizontal,
              dashed: true,
              selected: false,
              dimmed: false
            ));
          }
        }
        for (final relay in relays.values) {
          connect((relay.relay, null), source, hubs[relay.relay]!,
              relay.direct ? _directInk : NetPilotTheme.brand,
              highlight: focus == relay.relay, tap: relay.onRelay);
        }
        for (final (i, path) in paths.indexed) {
          connect((path.relay, path.destination), hubs[path.relay]!,
              endpoints[i], path.color,
              dashed: path.problematic,
              highlight:
                  selected == i || selected == null && focus == path.relay,
              tap: path.onDestination);
        }
        void select(_CircuitEdge edge) {
          _motion.currentState?.select(edge);
          actions[edge]?.call();
        }

        void near(Offset hit) {
          _CircuitEdge? nearest;
          var distance = 20.0;
          for (final link in links) {
            if (!actions.containsKey(link.edge)) continue;
            final path = _circuitLinkPath(link.start, link.end, horizontal);
            if (!path.getBounds().inflate(distance).contains(hit)) continue;
            for (final metric in path.computeMetrics()) {
              for (var d = 0.0; d <= metric.length; d += 4) {
                final point = metric.getTangentForOffset(d)?.position;
                if (point == null) continue;
                final delta = (hit - point).distance;
                if (delta < distance) {
                  nearest = link.edge;
                  distance = delta;
                }
              }
            }
          }
          if (nearest != null) select(nearest);
        }

        Widget positioned(Offset at, double span, double above, double below,
            String label, Widget content, VoidCallback? tap,
            {bool dim = false, bool highlighted = false, Key? key}) {
          return Positioned(
            key: key,
            left: (at.dx - span / 2).clamp(0.0, math.max(0.0, width - span)),
            top: at.dy - above,
            width: span,
            height: above + below,
            child: Semantics(
              button: tap != null,
              selected: highlighted,
              label: label,
              onTap: tap,
              excludeSemantics: true,
              child: Tooltip(
                  message: label,
                  child: GestureDetector(
                      behavior: HitTestBehavior.opaque,
                      onTap: tap,
                      child: AnimatedOpacity(
                          duration: motion,
                          opacity: dim ? .33 : 1,
                          child: content))),
            ),
          );
        }

        Widget relayMarker(String name, Offset at, AccessCircuitPath? path) {
          final comparison = path == null;
          final ink = comparison
              ? const Color(0xff758aa6)
              : path.direct
                  ? _directInk
                  : NetPilotTheme.brand;
          final highlighted = !comparison && focus == name;
          final span = relayWidth;
          final badge = original == null
              ? null
              : comparison
                  ? targetText(context, '原配置', 'Original')
                  : targetText(context, '实际出口', 'Actual exit');
          final title = comparison ? name.split(' → ').last : name;
          final caption = path?.relayDetail;
          final chip = Container(
              height: compact
                  ? 32
                  : slim
                      ? 36
                      : 42,
              padding:
                  EdgeInsets.only(left: slim ? 4 : 8, right: slim ? 9 : 13),
              decoration: BoxDecoration(
                  color: comparison ? const Color(0xefffffff) : Colors.white,
                  borderRadius: BorderRadius.circular(24),
                  boxShadow: [
                    if (highlighted)
                      BoxShadow(
                          color: ink.withValues(alpha: .14), spreadRadius: 5),
                    ..._mapShadow
                  ],
                  border: Border.all(
                      color: highlighted ? ink : Colors.transparent, width: 2)),
              child: Row(mainAxisSize: MainAxisSize.min, children: [
                if (span >= 80) ...[
                  DecoratedBox(
                      decoration: BoxDecoration(
                          shape: BoxShape.circle,
                          color: comparison
                              ? Colors.transparent
                              : ink.withValues(alpha: .09)),
                      child: Padding(
                          padding: EdgeInsets.all(compact
                              ? 3
                              : slim
                                  ? 4
                                  : 5),
                          child: Icon(
                              comparison
                                  ? Icons.alt_route_rounded
                                  : path.direct
                                      ? Icons.language_rounded
                                      : Icons.dns_outlined,
                              size: compact
                                  ? 14
                                  : slim
                                      ? 15
                                      : 18,
                              color: ink))),
                  SizedBox(width: slim ? 5 : 8),
                ],
                Flexible(
                    child: Text(title,
                        style: TextStyle(
                            color: comparison
                                ? const Color(0xff536a89)
                                : NetPilotTheme.ink,
                            fontWeight:
                                compact ? FontWeight.w600 : FontWeight.w700,
                            fontSize: compact
                                ? 11.5
                                : slim
                                    ? 12
                                    : 13.5,
                            height: 1.15),
                        overflow: TextOverflow.ellipsis,
                        maxLines: 1)),
                if (caption != null && caption.length <= 4) ...[
                  Container(
                      height: 14,
                      width: 1,
                      margin: EdgeInsets.symmetric(horizontal: slim ? 5 : 7),
                      color: NetPilotTheme.hairline),
                  Text(caption,
                      style: TextStyle(
                          fontSize: slim ? 11 : 12,
                          color: const Color(0xff526889),
                          fontWeight: FontWeight.w600))
                ]
              ]));
          return positioned(
              at,
              span,
              badge == null ? 24 : 49,
              24,
              [if (badge != null) badge, name, if (caption != null) caption]
                  .join(' · '),
              Stack(alignment: Alignment.bottomCenter, children: [
                if (badge != null)
                  Positioned(
                      top: 0,
                      child: Container(
                          constraints: BoxConstraints(maxWidth: span),
                          padding: const EdgeInsets.symmetric(
                              horizontal: 9, vertical: 3),
                          decoration: BoxDecoration(
                              color: const Color(0xeaffffff),
                              borderRadius: BorderRadius.circular(20)),
                          child: Text(badge,
                              style: TextStyle(
                                  color: ink,
                                  fontSize: 11,
                                  height: 1.3,
                                  fontWeight: FontWeight.w700),
                              overflow: TextOverflow.ellipsis))),
                SizedBox(
                    height: 48,
                    child: Center(
                        child: comparison
                            ? CustomPaint(
                                foregroundPainter: const _OriginalOutline(),
                                child: chip)
                            : chip))
              ]),
              path?.onRelay == null ? null : () => select((name, null)),
              dim: !comparison && focus != null && !highlighted,
              highlighted: highlighted,
              key: comparison
                  ? const Key('circuit-original')
                  : ValueKey(('circuit-relay', name)));
        }

        Widget destination(int i) {
          final path = paths[i];
          final on = selected == i || selected == null && focus == path.relay;
          final color = path.color;
          final size = compact
              ? (horizontal ? 35.0 : 33.0)
              : slim
                  ? (width < 380 ? 36.0 : 39.0)
                  : 46.0;
          final label = path.compactDestination;
          final caption = wrapped[i] == null
              ? Text(label,
                  textAlign: horizontal ? TextAlign.start : TextAlign.center,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                      color: on ? color : NetPilotTheme.ink,
                      fontWeight:
                          compact && !on ? FontWeight.w600 : FontWeight.w700,
                      letterSpacing: -.2,
                      fontSize: compact
                          ? (horizontal ? 12 : 11.5)
                          : slim
                              ? 12
                              : 14))
              : SizedBox(
                  height: 29,
                  child: FittedBox(
                      fit: BoxFit.scaleDown,
                      child: Text(wrapped[i]!,
                          textAlign: TextAlign.center,
                          maxLines: 2,
                          style: TextStyle(
                              height: 1.10,
                              color: on ? color : NetPilotTheme.ink,
                              fontWeight: compact && !on
                                  ? FontWeight.w600
                                  : FontWeight.w700,
                              letterSpacing: -.2,
                              fontSize: compact
                                  ? 11.5
                                  : slim
                                      ? 12
                                      : 13))));
          final icon = Stack(clipBehavior: Clip.none, children: [
            Container(
              width: size,
              height: size,
              alignment: Alignment.center,
              decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  color: Colors.white,
                  boxShadow: [
                    if (path.rerouted && !path.problematic)
                      BoxShadow(
                          color: NetPilotTheme.selectedRoute
                              .withValues(alpha: .14),
                          spreadRadius: 3,
                          blurRadius: 3),
                    if (on)
                      BoxShadow(
                          color: color.withValues(alpha: .16), spreadRadius: 5),
                    ..._mapShadow
                  ],
                  border:
                      Border.all(width: 2.5, color: on ? color : Colors.white)),
              child: widget.destinationIcon?.call(i) ??
                  Icon(Icons.language_rounded, color: color, size: 22),
            ),
            if (path.problematic || path.rerouted)
              Positioned(
                  right: -4,
                  bottom: -2,
                  child: Container(
                      decoration: BoxDecoration(
                          shape: BoxShape.circle,
                          color: path.problematic
                              ? color
                              : NetPilotTheme.selectedRoute,
                          border: Border.all(color: Colors.white, width: 1.5)),
                      padding: const EdgeInsets.all(1),
                      child: Icon(
                          path.problematic
                              ? Icons.priority_high_rounded
                              : Icons.auto_awesome_rounded,
                          color: Colors.white,
                          size: compact ? 12 : 14))),
          ]);
          final at = endpoints[i];
          final span = horizontal
              ? width - at.dx + size * .5 - 8
              : math.min(
                  math.min(at.dx, width - at.dx) * 2 - (compact ? 16 : 0),
                  math.min(240.0, gap * (stagger ? 1.5 : 1) - (slim ? 4 : 12)));
          final description = [
            path.destination,
            path.relay,
            if (path.problematic) targetText(context, '需关注', 'Needs attention'),
            if (path.rerouted)
              targetText(context, 'NetPilot 选线', 'Selected by NetPilot')
          ].join(' · ');
          return positioned(
              horizontal ? Offset(at.dx + (span - size) / 2, at.dy) : at,
              span,
              horizontal
                  ? 24
                  : small
                      ? 27
                      : wrapped[i] != null
                          ? (slim ? 55 : 61)
                          : slim
                              ? 44
                              : 52,
              24,
              description,
              horizontal
                  ? Row(children: [
                      icon,
                      const SizedBox(width: 9),
                      Expanded(
                          child: Column(
                              mainAxisSize: MainAxisSize.min,
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                            caption,
                            if (widget.destinationDetail != null)
                              widget.destinationDetail!(i),
                          ]))
                    ])
                  : Stack(alignment: Alignment.center, children: [
                      if (!small)
                        Positioned(top: 0, left: 0, right: 0, child: caption),
                      if (!small)
                        Positioned(bottom: 24 - size / 2, child: icon)
                      else
                        // A very short pane only has room for a label. Mask
                        // the last few pixels of the line behind that label.
                        Center(
                          child: Container(
                            padding: const EdgeInsets.symmetric(
                                horizontal: 7, vertical: 4),
                            decoration: const ShapeDecoration(
                              color: Colors.white,
                              shape: StadiumBorder(),
                              shadows: _mapShadow,
                            ),
                            child: caption,
                          ),
                        ),
                    ]),
              () => select((path.relay, path.destination)),
              dim: focus != null && !on,
              highlighted: on,
              key: ValueKey(('circuit-target', i)));
        }

        final device = _CircuitOrigin(
            horizontal: horizontal,
            compact: compact,
            label: widget.deviceLabel);
        return Listener(
            onPointerDown: _startPinch,
            onPointerMove: _updatePinch,
            onPointerUp: _endPinch,
            onPointerCancel: _endPinch,
            child: Stack(children: [
              Positioned.fill(
                  child: IgnorePointer(
                      child: RepaintBoundary(
                          child: CustomPaint(
                              painter: _CircuitPainter(links),
                              isComplex: true)))),
              Positioned.fill(
                  child: _liveReading(
                      widget.liveReadings,
                      () => _CircuitMotionLayer(
                          key: _motion,
                          links: links,
                          scope: topology,
                          packets: {
                            for (final (i, p) in paths.indexed)
                              (p.relay, p.destination):
                                  p.active ? widget.packetAt(i) : null,
                          },
                          animate: motion != Duration.zero &&
                              TickerMode.valuesOf(context).enabled))),
              Positioned.fill(
                  child: GestureDetector(
                behavior: HitTestBehavior.opaque,
                excludeFromSemantics: true,
                onTapUp: (t) => near(t.localPosition),
              )),
              for (final entry in relays.entries)
                relayMarker(entry.key, hubs[entry.key]!, entry.value),
              if (original != null) relayMarker(original, junction(1), null),
              for (final (i, _) in paths.indexed) destination(i),
              _liveReading(
                  widget.liveReadings,
                  () => positioned(
                      source,
                      horizontal ? 62 : 96,
                      24,
                      horizontal ? 32 : 24,
                      '${widget.deviceLabel} · ${widget.engineLabel} · ${widget.engineDetail} · ${widget.readDeviceDetail?.call() ?? widget.deviceDetail}',
                      device,
                      widget.onDevice,
                      key: const Key('circuit-device'))),
            ]));
      }),
    );
  }

  // Observe a second pointer without claiming a one-finger page drag.
  final _touches = <int, Offset>{};
  double? _spread;
  double get _distance =>
      (_touches.values.first - _touches.values.last).distance;

  void _startPinch(PointerDownEvent e) {
    if (widget.onExpand == null) return;
    _touches[e.pointer] = e.position;
    _spread = _touches.length == 2 ? _distance : null;
  }

  void _updatePinch(PointerMoveEvent e) {
    if (!_touches.containsKey(e.pointer)) return;
    _touches[e.pointer] = e.position;
    if (_spread case final start?) {
      if (_distance > start + math.max(20.0, start * .18)) {
        _touches.clear();
        _spread = null;
        widget.onExpand?.call();
      }
    }
  }

  void _endPinch(PointerEvent e) {
    _touches.remove(e.pointer);
    _spread = null;
  }
}

class _CircuitOrigin extends StatelessWidget {
  const _CircuitOrigin({
    required this.horizontal,
    required this.compact,
    required this.label,
  });

  final bool horizontal, compact;
  final String label;

  @override
  Widget build(BuildContext context) {
    final size = horizontal ? (compact ? 30.0 : 34.0) : 22.0;
    final phone = Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        gradient: const LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [Color(0xff47a3ff), Color(0xff195fff), Color(0xff1043d3)],
        ),
        border: horizontal ? Border.all(color: Colors.white, width: 2) : null,
        boxShadow: horizontal ? _mapShadow : null,
      ),
      child: Icon(
          context
                      .dependOnInheritedWidgetOfExactType<AppStringsScope>()
                      ?.strings
                      .isDesktop ==
                  true
              ? Icons.computer_rounded
              : Icons.phone_android_rounded,
          size: horizontal ? 17 : 14,
          color: Colors.white),
    );
    final name = Text(label,
        maxLines: 1,
        softWrap: false,
        style: const TextStyle(
            height: 1.15,
            fontSize: 11.5,
            fontWeight: FontWeight.w600,
            color: Color(0xff355075)));
    if (horizontal) {
      return Stack(alignment: Alignment.topCenter, children: [
        Positioned(top: 24 - size / 2, child: phone),
        Positioned(
            top: 24 + size / 2 + 2,
            bottom: 0,
            left: 0,
            right: 0,
            child: FittedBox(fit: BoxFit.scaleDown, child: name)),
      ]);
    }
    return Center(
      child: Container(
        decoration: const ShapeDecoration(
            color: Colors.white, shape: StadiumBorder(), shadows: _mapShadow),
        padding: const EdgeInsets.fromLTRB(4, 4, 11, 4),
        child: Row(mainAxisSize: MainAxisSize.min, children: [
          phone,
          const SizedBox(width: 5),
          Flexible(child: FittedBox(fit: BoxFit.scaleDown, child: name)),
        ]),
      ),
    );
  }
}

class _OriginalOutline extends CustomPainter {
  const _OriginalOutline();
  @override
  void paint(Canvas canvas, Size size) {
    final path = Path()
      ..addRRect(RRect.fromRectAndRadius(
          Offset.zero & size, const Radius.circular(24)));
    final pen = Paint()
      ..color = NetPilotTheme.graphMuted
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1.3;
    for (final metric in path.computeMetrics()) {
      for (double i = 0; i < metric.length; i += 5) {
        canvas.drawPath(metric.extractPath(i, i + 2.8), pen);
      }
    }
  }

  @override
  bool shouldRepaint(_OriginalOutline oldDelegate) => false;
}

class _CircuitPainter extends CustomPainter {
  const _CircuitPainter(this.links);
  final List<_CircuitLink> links;

  @override
  void paint(Canvas canvas, Size size) {
    _paintDotMatrix(canvas, size, top: 12, color: const Color(0x324977ae));
    final large = size.width >= 560;
    for (final (i, link) in links.indexed) {
      final path = _circuitLinkPath(link.start, link.end, link.horizontal);
      final stroke = Paint()
        ..style = PaintingStyle.stroke
        ..strokeCap = StrokeCap.round;
      final color = link.color;
      final assisted = color == NetPilotTheme.selectedRoute;
      if (assisted && !link.dimmed) {
        canvas.drawPath(
            path,
            stroke
              ..color = color.withValues(alpha: .16)
              ..strokeWidth = 8);
      }
      canvas.drawPath(
          path,
          stroke
            ..color = (link.selected ? color : Colors.white).withValues(
                alpha: link.selected
                    ? .16
                    : link.dimmed
                        ? .15
                        : .6)
            ..strokeWidth = link.selected ? 11 : 5.4);
      stroke
        ..color = color.withValues(alpha: link.dimmed ? .2 : 1)
        ..strokeWidth = link.selected
            ? 4
            : assisted
                ? 3.2
                : large
                    ? 2.7
                    : 2.2;
      if (link.dashed) {
        for (final metric in path.computeMetrics()) {
          for (double offset = 0; offset < metric.length; offset += 10) {
            canvas.drawPath(metric.extractPath(offset, offset + 5), stroke);
          }
        }
      } else {
        canvas.drawPath(path, stroke);
        if (!link.dimmed) {
          // Waypoints are static. Only the separate packet layer animates.
          for (final metric in path.computeMetrics()) {
            final fraction = [.4, .52, .6, .45][i % 4];
            final point =
                metric.getTangentForOffset(metric.length * fraction)?.position;
            if (point == null || metric.length < 59) continue;
            final bead = Paint();
            canvas.drawCircle(
                point, 7.5, bead..color = color.withValues(alpha: .19));
            canvas.drawCircle(point, 5.2, bead..color = Colors.white);
            canvas.drawCircle(point, 3.2, bead..color = color);
          }
        }
      }
    }
  }

  @override
  bool shouldRepaint(_CircuitPainter old) => !listEquals(links, old.links);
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

typedef _CircuitComet = ({
  Offset start,
  Offset end,
  Color color,
  int stagger,
  bool horizontal
});

class _CircuitCometPainter extends CustomPainter {
  _CircuitCometPainter(
      List<_CircuitLink> links, Set<_CircuitEdge> edges, this.progress)
      : comets = [
          for (final (index, link) in links.indexed)
            if (edges.contains(link.edge) && !link.dimmed)
              (
                start: link.start,
                end: link.end,
                color: link.color,
                horizontal: link.horizontal,
                stagger: index % 3,
              ),
        ],
        super(repaint: progress);

  final Animation<double> progress;
  final List<_CircuitComet> comets;
  late final _trails = [
    for (final comet in comets)
      for (final metric
          in _circuitLinkPath(comet.start, comet.end, comet.horizontal)
              .computeMetrics())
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
