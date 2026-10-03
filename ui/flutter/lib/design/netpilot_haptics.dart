import 'dart:io';

import 'package:flutter/foundation.dart';

import '../bridge/control_v1_transport.dart' show PlatformHapticEffect;

class NetPilotHaptics {
  const NetPilotHaptics() : _androidOverride = null;

  @visibleForTesting
  const NetPilotHaptics.forTesting({required bool isAndroid})
      : _androidOverride = isAndroid;

  final bool? _androidOverride;

  Future<void> selectionClick() => _play(PlatformHapticEffect.selectionClick);

  Future<void> selection() => selectionClick();

  Future<void> lightImpact() => _play(PlatformHapticEffect.lightImpact);

  Future<void> mediumImpact() => _play(PlatformHapticEffect.mediumImpact);

  Future<void> _play(PlatformHapticEffect effect) async {
    if (!(_androidOverride ?? (!kIsWeb && Platform.isAndroid))) return;
    try {
      await effect.play();
    } catch (_) {
      // Haptic feedback is optional and must never interrupt the action.
    }
  }
}
