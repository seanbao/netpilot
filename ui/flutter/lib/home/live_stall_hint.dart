import 'dart:async';
import 'dart:ui' show ImageFilter;

import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/live_connection_telemetry.dart';
import '../bridge/target_evidence_models.dart';
import 'home_network_scene.dart';

enum LiveStallHint {
  unresponsive,
  recordedFallback;

  String message(bool zh) => switch (this) {
        recordedFallback => zh
            ? '连接没有响应，已记录此次异常。重试时，新连接可按授权尝试备用线路。'
            : 'This connection stopped responding. The stall was recorded. A retry may use an available backup path if your rules allow it.',
        unresponsive => zh
            ? '连接暂时没有响应。可以重试，或在 NetPilot 中查看这条连接的线路和应用分流设置。'
            : 'This connection is not responding. Try again or check its route and app VPN settings in NetPilot.',
      };
}

class LiveStallHintController extends ValueNotifier<LiveStallHint?> {
  LiveStallHintController() : super(null);
  final _cooldowns = <TargetIdentityView, int>{};
  int? _lastShown;
  Timer? _fadeOut, _dismiss;
  bool fading = false;
  static const fade = Duration(milliseconds: 180);

  void observe(HomeNetworkScene scene, String epoch, int nowMs) {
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
          row.network != 'tcp' ||
          row.host.isEmpty ||
          row.uploadBytes <= 0 ||
          row.downloadBytes != 0 ||
          row.createdAt <= 0 ||
          at - row.createdAt < (row.active ? 6 : 2)) {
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
    value = !newest.observation.active &&
            newest.observation.reason == 'zero_download_stall_fallback_recorded'
        ? LiveStallHint.recordedFallback
        : LiveStallHint.unresponsive;
    _dismiss?.cancel();
    _fadeOut?.cancel();
    _fadeOut = Timer(const Duration(seconds: 4) - fade, () {
      fading = true;
      notifyListeners();
    });
    _dismiss = Timer(const Duration(seconds: 4), hide);
  }

  void hide() {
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
      Positioned(
          top: 0,
          left: 12,
          right: 12,
          child: IgnorePointer(
              child: SafeArea(
                  bottom: false,
                  child: Align(
                      alignment: Alignment.topCenter,
                      child: Padding(
                          padding: const EdgeInsets.only(top: 6),
                          child: pill))))),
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
