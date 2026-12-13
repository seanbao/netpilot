import 'dart:async';
import 'dart:ui' show ImageFilter;

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/live_connection_telemetry.dart';
import '../bridge/target_evidence_models.dart';
import 'home_network_scene.dart';

enum LiveStallHint {
  recordedFallback;

  String message(bool zh) => zh
      ? '同一线路多次仅见上行。重试时可按授权尝试备用线路。'
      : 'Only outgoing data was seen on repeated attempts. A retry may use an authorized backup route.';
}

class LiveStallHintController extends ValueNotifier<LiveStallHint?> {
  LiveStallHintController() : super(null);
  final _cooldowns = <TargetIdentityView, int>{};
  int? _lastShown;
  String? _visibleId;
  Timer? _fadeOut, _dismiss;
  bool fading = false;
  static const fade = Duration(milliseconds: 180);

  void observe(HomeNetworkScene scene, String epoch, int nowMs) {
    if (_visibleId != null && !scene.unresolvedSuspects.contains(_visibleId)) {
      hide();
    }
    if (_lastShown != null && nowMs - _lastShown! < 10000) return;
    _cooldowns.removeWhere((_, until) => until <= nowMs);
    HomeNetworkConnection? newest;
    for (final line in scene.connections) {
      final row = line.observation;
      final at = line.evidenceAt;
      final age = nowMs - at * 1000;
      if (age < 0 ||
          age > 10000 ||
          at <= 0 ||
          !matchesConnectionProducer(row, epoch) ||
          !scene.unresolvedSuspects.contains(line.id) ||
          _cooldowns.containsKey(line.target) ||
          row.reason != 'zero_download_stall_fallback_recorded') {
        continue;
      }
      if (newest == null || at > newest.evidenceAt) {
        newest = line;
      }
    }
    if (newest == null) return;
    _lastShown = nowMs;
    _cooldowns[newest.target] = nowMs + 60000;
    fading = false;
    _visibleId = newest.id;
    value = LiveStallHint.recordedFallback;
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
  Widget build(BuildContext context) => ClipRRect(
        borderRadius: BorderRadius.circular(24),
        child: BackdropFilter(
            filter: ImageFilter.blur(sigmaX: 8, sigmaY: 8),
            child: Container(
                constraints: const BoxConstraints(maxWidth: 440),
                padding:
                    const EdgeInsets.symmetric(horizontal: 16, vertical: 9),
                color: const Color(0xEBF5F8FF),
                child: Semantics(
                    liveRegion: true,
                    child: Text(hint.message(context.t.isZh),
                        style: Theme.of(context).textTheme.bodySmall,
                        textAlign: TextAlign.center)))),
      );
}
