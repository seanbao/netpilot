import 'dart:async';

import 'package:flutter/widgets.dart';

import '../bridge/control_v1_enhancement_grants.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'ordinary_traffic_scope.dart' show ordinaryPermissionShape;

/// A single read feeds the permission counts and boundaries on a workspace.
class RoutingGrantStatus extends InheritedWidget {
  const RoutingGrantStatus(
      {super.key,
      required this.active,
      this.reviewCount = 0,
      this.needsFullReview = false,
      required super.child});

  /// Null until Core returns a snapshot for this profile and revision.
  final List<pb.EnhancementGrantRecord>? active;

  /// Earlier approvals suspended by a configuration change. These records
  /// explain why routing stopped, and never confer a current permission.
  final int reviewCount;

  /// A target, group or custom permission cannot be reviewed in the rule picker.
  final bool needsFullReview;

  static RoutingGrantStatus? maybeOf(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<RoutingGrantStatus>();

  @override
  bool updateShouldNotify(RoutingGrantStatus oldWidget) =>
      active != oldWidget.active ||
      reviewCount != oldWidget.reviewCount ||
      needsFullReview != oldWidget.needsFullReview;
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
      this.onActiveRead,
      required this.child});

  /// The status card needs the host snapshot as well as the saved
  /// permissions. Share the existing visible reader and its cadence.
  final VoidCallback? onActiveRead;
  final EnhancementGrantClientPort client;
  final String profileId, configurationRevision;
  final Widget child;

  @override
  State<RoutingGrantReader> createState() => _RoutingGrantReaderState();
}

class _RoutingGrantReaderState extends State<RoutingGrantReader> {
  List<pb.EnhancementGrantRecord>? _active;
  int _reviewCount = 0;
  bool _needsFullReview = false;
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
        oldWidget.configurationRevision != widget.configurationRevision ||
        (oldWidget.onActiveRead == null && widget.onActiveRead != null)) {
      _restart();
    }
  }

  void _restart() {
    _refresh?.cancel();
    _expiry?.cancel();
    _active = null;
    _reviewCount = 0;
    _needsFullReview = false;
    final generation = ++_generation;
    if (_visible && widget.configurationRevision.isNotEmpty) {
      unawaited(_read(generation));
    }
  }

  Future<void> _read(int generation) async {
    List<pb.EnhancementGrantSlot>? slots;
    try {
      final response = await widget.client.read(widget.profileId);
      if (!mounted || generation != _generation) return;
      if (response.profileId == widget.profileId &&
          response.configurationRevision == widget.configurationRevision) {
        slots = [
          for (final slot in response.slots)
            if (slot.profileId == response.profileId &&
                slot.record.origin == 'explicit_review_confirm' &&
                slot.record.source.profileId == response.profileId &&
                (slot.desiredState == 'active' &&
                        slot.record.source.configurationRevision ==
                            response.configurationRevision ||
                    slot.desiredState == 'needs_review' &&
                        slot.reason == 'configuration_changed' &&
                        slot.record.source.configurationRevision.isNotEmpty))
              slot,
        ];
      }
    } catch (_) {
      // Unknown permission state must never be reported as zero grants.
    }
    if (!mounted || generation != _generation) return;
    _publish(slots);
    _refresh = Timer(const Duration(seconds: 20), () => _read(generation));
    if (_active?.isNotEmpty == true) widget.onActiveRead?.call();
  }

  // Expirations also take effect while a refresh is waiting for Core.
  void _publish(List<pb.EnhancementGrantSlot>? slots) {
    _expiry?.cancel();
    final now = DateTime.now().millisecondsSinceEpoch;
    int? deadline;
    final active = <pb.EnhancementGrantRecord>[];
    var reviewCount = 0;
    var needsFullReview = false;
    for (final slot in slots ?? const <pb.EnhancementGrantSlot>[]) {
      final expiry = slot.record.expiresAtUnixMs.toInt();
      if (expiry != 0) {
        if (expiry <= now) continue;
        if (deadline == null || expiry < deadline) deadline = expiry;
      }
      if (slot.desiredState == 'active') {
        active.add(slot.record);
      } else {
        reviewCount++;
        if (!ordinaryPermissionShape(slot)) needsFullReview = true;
      }
    }
    setState(() {
      _active = slots == null ? null : active;
      _reviewCount = reviewCount;
      _needsFullReview = needsFullReview;
    });
    if (deadline != null) {
      _expiry =
          Timer(Duration(milliseconds: deadline - now), () => _publish(slots));
    }
  }

  @override
  void dispose() {
    _refresh?.cancel();
    _expiry?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => RoutingGrantStatus(
      active: _active,
      reviewCount: _reviewCount,
      needsFullReview: _needsFullReview,
      child: widget.child);
}
