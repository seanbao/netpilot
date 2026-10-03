import 'dart:async';

import 'package:flutter/services.dart';

/// Platform clipboard access shares the bridge boundary. Call only after an
/// explicit copy action; this never reads or changes Core configuration.
Future<void> writePlatformClipboardText(String text) =>
    Clipboard.setData(ClipboardData(text: text));

enum PlatformHapticEffect {
  selectionClick,
  lightImpact,
  mediumImpact;

  Future<void> play() => switch (this) {
        selectionClick => HapticFeedback.selectionClick(),
        lightImpact => HapticFeedback.lightImpact(),
        mediumImpact => HapticFeedback.mediumImpact(),
      };
}

/// Reads the platform modifier state once for a desktop workspace key press.
String? desktopControlKey(KeyEvent event) {
  final keyboard = HardwareKeyboard.instance;
  if (event is! KeyDownEvent ||
      !keyboard.isControlPressed ||
      keyboard.isAltPressed ||
      keyboard.isMetaPressed ||
      keyboard.isShiftPressed) {
    return null;
  }
  return event.logicalKey.keyLabel;
}

const netPilotControlV1Channel = 'netpilot/control.v1';
const netPilotTunnelAuthorityEventsChannel =
    'netpilot/tunnel-authority-events.v1';

typedef NetPilotControlV1Exchange = Future<Uint8List> Function(
  Uint8List request,
  Duration timeout,
);

class NetPilotControlV1BinaryTransport {
  NetPilotControlV1BinaryTransport({
    BasicMessageChannel<ByteData?>? channel,
  }) : _channel = channel ??
            const BasicMessageChannel<ByteData?>(
              netPilotControlV1Channel,
              BinaryCodec(),
            );

  final BasicMessageChannel<ByteData?> _channel;

  Future<Uint8List> exchange(Uint8List request, Duration timeout) async {
    final message = ByteData.view(
      request.buffer,
      request.offsetInBytes,
      request.lengthInBytes,
    );
    final response = await _channel.send(message).timeout(
          timeout,
          onTimeout: () => throw TimeoutException(
            'binary bridge exchange timed out after ${timeout.inMilliseconds} ms',
            timeout,
          ),
        );
    if (response == null || response.lengthInBytes == 0) {
      throw const FormatException('binary bridge returned an empty response');
    }
    return Uint8List.fromList(
      response.buffer.asUint8List(
        response.offsetInBytes,
        response.lengthInBytes,
      ),
    );
  }
}

/// Presentation-only invalidation hints emitted after Android publishes a new
/// durable Host authority. Each hint triggers a fresh typed status read; event
/// payloads never become a second tunnel-state authority in Flutter.
class NetPilotTunnelAuthorityEventsTransport {
  NetPilotTunnelAuthorityEventsTransport({EventChannel? channel})
      : _channel =
            channel ?? const EventChannel(netPilotTunnelAuthorityEventsChannel);

  final EventChannel _channel;
  Stream<void>? _changes;

  Stream<void> get changes => _changes ??=
      _channel.receiveBroadcastStream().map<void>(_decodeInvalidation);

  static void _decodeInvalidation(Object? value) {
    if (value is! int || value < 0) {
      throw FormatException(
        'tunnel authority event must be a non-negative sequence',
        value,
      );
    }
  }
}
