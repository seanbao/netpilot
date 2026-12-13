import 'dart:async';

import 'package:flutter/widgets.dart';

import '../bridge/control_v1_enhancement_grants.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;

/// A single read feeds the permission counts and boundaries on a workspace.
class RoutingGrantStatus extends InheritedWidget {
  const RoutingGrantStatus(
      {super.key, required this.active, required super.child});

  /// Null until Core returns a snapshot for this profile and revision.
  final List<pb.EnhancementGrantRecord>? active;

  static RoutingGrantStatus? maybeOf(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<RoutingGrantStatus>();

  @override
  bool updateShouldNotify(RoutingGrantStatus oldWidget) =>
      active != oldWidget.active;
}

bool permitsOtherGroups(pb.EnhancementGrantRecord record) {
  final scope = record.scope;
  final rule = scope.hasTarget() ? scope.target.rule : scope.rule;
  return record.permissions.otherGroups.isNotEmpty &&
      (scope.hasGroup() ||
          rule.originalAdapter.isNotEmpty && rule.originalAdapter != 'DIRECT');
}

class RoutingGrantReader extends StatefulWidget {
  const RoutingGrantReader(
      {super.key,
      required this.client,
      required this.profileId,
      required this.configurationRevision,
      required this.child});

  final EnhancementGrantClientPort client;
  final String profileId, configurationRevision;
  final Widget child;

  @override
  State<RoutingGrantReader> createState() => _RoutingGrantReaderState();
}

class _RoutingGrantReaderState extends State<RoutingGrantReader> {
  List<pb.EnhancementGrantRecord>? _active;
  Timer? _refresh, _expiry;
  int _generation = 0;
  bool _visible = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    // Cached primary tabs remain on the same ModalRoute while offstage.
    final visible = TickerMode.valuesOf(context).enabled &&
        (ModalRoute.isCurrentOf(context) ?? true);
    if (visible != _visible) {
      _visible = visible;
      _restart();
    }
  }

  @override
  void didUpdateWidget(RoutingGrantReader oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.client != widget.client ||
        oldWidget.profileId != widget.profileId ||
        oldWidget.configurationRevision != widget.configurationRevision) {
      _restart();
    }
  }

  void _restart() {
    _refresh?.cancel();
    _expiry?.cancel();
    _active = null;
    final generation = ++_generation;
    if (_visible && widget.configurationRevision.isNotEmpty) {
      unawaited(_read(generation));
    }
  }

  Future<void> _read(int generation) async {
    List<pb.EnhancementGrantRecord>? records;
    try {
      final response = await widget.client.read(widget.profileId);
      if (!mounted || generation != _generation) return;
      if (response.profileId == widget.profileId &&
          response.configurationRevision == widget.configurationRevision) {
        records = [
          for (final slot in response.slots)
            if (slot.profileId == response.profileId &&
                slot.desiredState == 'active' &&
                slot.record.origin == 'explicit_review_confirm' &&
                slot.record.source.profileId == response.profileId &&
                slot.record.source.configurationRevision ==
                    response.configurationRevision)
              slot.record,
        ];
      }
    } catch (_) {
      // Unknown permission state must never be reported as zero grants.
    }
    if (!mounted || generation != _generation) return;
    _publish(records);
    _refresh = Timer(const Duration(seconds: 20), () => _read(generation));
  }

  // Expirations also take effect while a refresh is waiting for Core.
  void _publish(List<pb.EnhancementGrantRecord>? records) {
    _expiry?.cancel();
    final now = DateTime.now().millisecondsSinceEpoch;
    int? deadline;
    final active = records?.where((record) {
      final expiry = record.expiresAtUnixMs.toInt();
      if (expiry == 0) return true;
      if (expiry <= now) return false;
      if (deadline == null || expiry < deadline!) deadline = expiry;
      return true;
    }).toList();
    setState(() => _active = active);
    if (deadline != null) {
      _expiry = Timer(
          Duration(milliseconds: deadline! - now), () => _publish(active));
    }
  }

  @override
  void dispose() {
    _refresh?.cancel();
    _expiry?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) =>
      RoutingGrantStatus(active: _active, child: widget.child);
}
