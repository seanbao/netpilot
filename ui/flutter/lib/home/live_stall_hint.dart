import 'dart:async';

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/live_connection_telemetry.dart';
import '../bridge/target_evidence_models.dart';
import 'home_network_scene.dart';

enum LiveStallHint {
  recordedFallback;

  String message(bool zh) =>
      zh ? '响应超时，请回原应用重试' : 'Response timed out. Retry in the original app.';

  static LiveStallHint? forConnection(HomeNetworkConnection line) {
    final row = line.observation;
    if (!row.suspect ||
        row.active ||
        row.network != 'tcp' ||
        row.downloadBytes != 0 ||
        row.createdAt <= 0 ||
        row.closedAt < row.createdAt ||
        row.observedAt < row.closedAt) {
      return null;
    }
    // Only terminal events from this producer are eligible. Never promote a
    // lost race, an HTTP status, or a byte-count heuristic into an alert.
    return row.reason == 'zero_download_stall_fallback_recorded'
        ? recordedFallback
        : null;
  }
}

class LiveStallHintController extends ValueNotifier<LiveStallHint?> {
  LiveStallHintController() : super(null);
  final _cooldowns = <TargetIdentityView, int>{};
  int? _lastShown;
  String? _visibleId;
  Timer? _fadeOut, _dismiss;
  bool fading = false;
  static const fade = Duration(milliseconds: 180);

  // Ignore replayed snapshots when the app is opened from a background
  // notification. The producer timestamps have whole-second precision.
  int _foregroundSinceMs = 0;
  int _lastEvent = 0;
  void resume(int nowMs) {
    hide();
    _foregroundSinceMs = nowMs;
  }

  void observe(HomeNetworkScene scene, String epoch, int nowMs) {
    if (_visibleId == null && scene.unresolvedSuspects.isEmpty) return;
    final replyTimes = <TargetIdentityView, int>{};
    for (final line in scene.connections) {
      if (line.observation.downloadBytes <= 0 ||
          !matchesConnectionProducer(line.observation, epoch)) {
        continue;
      }
      // A reply on a backup route is sufficient to withhold an interruption.
      // The failed path's own record stays available in Access.
      if (line.evidenceAt > (replyTimes[line.target] ?? 0)) {
        replyTimes[line.target] = line.evidenceAt;
      }
    }
    var keepVisible = false;
    HomeNetworkConnection? newest;
    LiveStallHint? next;
    _cooldowns.removeWhere((_, until) => until <= nowMs);
    for (final line in scene.connections) {
      final at = line.evidenceAt;
      if (!scene.unresolvedSuspects.contains(line.id) ||
          !matchesConnectionProducer(line.observation, epoch) ||
          (replyTimes[line.target] ?? 0) >= at) {
        continue;
      }
      final kind = LiveStallHint.forConnection(line);
      if (kind == null) continue;
      if (_visibleId == line.id) keepVisible = true;
      final age = nowMs - at * 1000;
      if (age < 0 ||
          age > 10000 ||
          at * 1000 < _foregroundSinceMs ||
          at <= _lastEvent ||
          _cooldowns.containsKey(line.target)) {
        continue;
      }
      if (newest == null || at > newest.evidenceAt) {
        newest = line;
        next = kind;
      }
    }
    if (_visibleId != null && !keepVisible) hide();
    if (newest == null) return;
    // Do not queue suppressed messages for a later poll.
    _lastEvent = newest.evidenceAt;
    if (_lastShown != null && nowMs - _lastShown! < 10000) return;
    _lastShown = nowMs;
    _cooldowns[newest.target] = nowMs + 60000;
    fading = false;
    _visibleId = newest.id;
    value = next;
    _dismiss?.cancel();
    _fadeOut?.cancel();
    _fadeOut = Timer(const Duration(seconds: 4) - fade, () {
      fading = true;
      notifyListeners();
    });
    _dismiss = Timer(const Duration(seconds: 4), hide);
  }

  void hide() {
    _visibleId = null;
    _fadeOut?.cancel();
    _dismiss?.cancel();
    fading = false;
    value = null;
  }

  @override
  void dispose() {
    _fadeOut?.cancel();
    _dismiss?.cancel();
    super.dispose();
  }
}

class LiveStallHintOverlay extends StatelessWidget {
  const LiveStallHintOverlay(
      {super.key, required this.hints, required this.child});
  final LiveStallHintController hints;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final media = MediaQuery.of(context);
    final hasBottomNav = media.size.width - media.padding.horizontal <
        NetPilotLayout.navigationRailMinWidth;
    final bottom = hasBottomNav ? 88.0 : 16.0;
    // Passive hints must not overlay the main navigation, an active input,
    // or the session controls in an extremely short split-screen window.
    final roomForHint = media.viewInsets.bottom == 0 &&
        media.size.height - media.padding.vertical >= bottom + 240;
    final pill = ValueListenableBuilder<LiveStallHint?>(
      valueListenable: hints,
      builder: (context, hint, _) => hint == null
          ? const SizedBox.shrink()
          : AnimatedOpacity(
              opacity: hints.fading ? 0 : 1,
              duration: LiveStallHintController.fade,
              child: _StallPill(hint: hint)),
    );
    return Stack(fit: StackFit.expand, children: [
      child,
      if (roomForHint)
        Positioned.fill(
            child: IgnorePointer(
                child: SafeArea(
                    child: Padding(
                        padding: EdgeInsets.fromLTRB(12, 144, 12, bottom),
                        child: Align(
                            alignment: Alignment.bottomCenter, child: pill))))),
    ]);
  }
}

class _StallPill extends StatelessWidget {
  const _StallPill({required this.hint});
  final LiveStallHint hint;
  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Semantics(
      liveRegion: true,
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: colors.surfaceContainerLowest,
          border: Border.all(color: colors.outlineVariant),
          borderRadius: BorderRadius.circular(20),
          boxShadow: [
            BoxShadow(
                color: colors.shadow.withValues(alpha: .12),
                blurRadius: 16,
                offset: const Offset(0, 5))
          ],
        ),
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
            child: Row(mainAxisSize: MainAxisSize.min, children: [
              ExcludeSemantics(
                  child: Icon(Icons.info_outline_rounded,
                      size: 18, color: colors.primary)),
              const SizedBox(width: 8),
              Flexible(
                  child: Text(hint.message(context.t.isZh),
                      style: theme.textTheme.bodyMedium?.copyWith(
                          color: colors.onSurface,
                          fontWeight: FontWeight.w600))),
            ]),
          ),
        ),
      ),
    );
  }
}
