import 'dart:async';
import 'dart:ui' show AppExitType;

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart' show SingleActivator;

import 'android_launch_handoff.dart';
import 'daily_use_models.dart' show SubscriptionQuotaView;
import 'control_v1_adapters.dart' show controlV1LiveSelectorGroups;
import 'gen/netpilot/v1/control.pb.dart' show ReadLiveSelectorGroupsResponse;
import 'live_connection_telemetry.dart';
import 'models/runtime_models.dart'
    show RuntimeEvidenceOwner, LiveSelectorGroupView, LiveSelectorGroupsView;

/// Platform clipboard access shares the bridge boundary. Call only after an
/// explicit copy action; this never reads or changes Core configuration.
Future<void> writePlatformClipboardText(String text,
    {bool sensitive = false}) async {
  if (sensitive && _androidSubscriptionWindow) {
    final result = await _subscriptionPrivacy.send(['copySensitive', text]);
    if (result == true) return;
    if (result == 'denied') throw StateError('Clipboard unavailable');
  }
  await Clipboard.setData(ClipboardData(text: text));
}

const _subscriptionPrivacy = BasicMessageChannel<Object?>(
    'netpilot/android-subscription-privacy', StandardMessageCodec());
bool get _androidSubscriptionWindow =>
    !kIsWeb && defaultTargetPlatform == TargetPlatform.android;

Future<void> setSubscriptionWindowSecure(bool secure) async {
  if (_androidSubscriptionWindow) {
    await _subscriptionPrivacy.send(['secureWindow', secure]);
  }
}

/// Call only while presenting an import form the user opened.
Future<String?> readPlatformClipboardText() async =>
    (await Clipboard.getData(Clipboard.kTextPlain))?.text;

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

/// Shared shortcuts for the desktop window and the expanded route map.
/// Keep modifier interpretation at the same boundary as Ctrl+1…4.
abstract final class DesktopNavigationShortcuts {
  static const back = [
    SingleActivator(LogicalKeyboardKey.escape),
    SingleActivator(LogicalKeyboardKey.arrowLeft, alt: true),
  ];
  static const previous = SingleActivator(LogicalKeyboardKey.pageUp);
  static const next = SingleActivator(LogicalKeyboardKey.pageDown);

  static bool isBack(KeyEvent event) =>
      event is KeyDownEvent &&
      back.any((key) => key.accepts(event, HardwareKeyboard.instance));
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

/// Native desktop windows use Flutter's standard method-call/envelope wire
/// format. This presentation channel is independent of the binary Core bridge.
typedef WindowsLaunchPolicy = ({
  bool isElevated,
  bool isTrustedInstallPath,
  String daemonPath,
});

class DesktopProtectedInstallRequired implements Exception {
  const DesktopProtectedInstallRequired();
  @override
  String toString() =>
      'Install the complete NetPilot bundle in a protected Program Files directory.';
}

typedef DesktopFileSelection = ({String path, bool allowOverwrite});

enum DesktopElevationStep { prepare, cancel }

class DesktopWindowTransport {
  const DesktopWindowTransport({required this.name, this.messenger});
  final String name;
  final BinaryMessenger? messenger;
  static const _codec = StandardMethodCodec();
  BinaryMessenger get _messages =>
      messenger ?? ServicesBinding.instance.defaultBinaryMessenger;

  void listen(Future<void> Function(String method, Object? args)? handler) {
    _messages.setMessageHandler(
        name,
        handler == null
            ? null
            : (bytes) async {
                if (bytes == null) return null;
                try {
                  final call = _codec.decodeMethodCall(bytes);
                  if (call.method != 'trayAction' &&
                      call.method != 'launchHandoff' &&
                      call.method != 'dropRejected' &&
                      call.method != 'powerResume') {
                    return null;
                  }
                  await handler(call.method, call.arguments);
                  return _codec.encodeSuccessEnvelope(null);
                } catch (_) {
                  return _codec.encodeErrorEnvelope(
                      code: 'desktop_window_action_failed');
                }
              });
  }

  Future<ByteData?>? _send(String method, [Object? args]) =>
      _messages.send(name, _codec.encodeMethodCall(MethodCall(method, args)));

  Future<bool> _invoke(String method, [Object? args]) async {
    final reply = await _send(method, args);
    if (reply == null) return false;
    _codec.decodeEnvelope(reply);
    return true;
  }

  /// A missing picker returns null. A user cancellation returns an empty path.
  Future<DesktopFileSelection?> chooseFile(String? suggestedSavePath) async {
    final reply = await _send(
        suggestedSavePath == null ? 'pickFile' : 'saveFile', suggestedSavePath);
    if (reply == null) return null;
    try {
      final value = _codec.decodeEnvelope(reply);
      if (value
          case {
            'path': final String path,
            'allowOverwrite': final bool replace
          }) {
        return (
          path: path,
          allowOverwrite: suggestedSavePath != null && replace
        );
      }
      // Older native pickers return a path without replacement consent.
      if (value is String || value == null) {
        return (path: value as String? ?? '', allowOverwrite: false);
      }
      return null;
    } on PlatformException {
      return null;
    }
  }

  Future<void> update(Map<String, Object> state) async {
    await _invoke('updateTrayState', state);
  }

  Future<void> showWindow() async {
    await _invoke('showWindow');
  }

  Future<bool> canGrantTunPermission() async {
    final reply = await _send('canGrantTunPermission');
    return reply != null && _codec.decodeEnvelope(reply) == true;
  }

  Future<bool> grantTunPermission() async {
    final reply = await _send('grantTunPermission');
    if (reply == null) throw StateError('Packaged TUN helper unavailable');
    return _codec.decodeEnvelope(reply) as bool;
  }

  Future<WindowsLaunchPolicy> windowsLaunchPolicy() async {
    final reply = await _send('windowsLaunchPolicy');
    final policy = reply == null ? null : _codec.decodeEnvelope(reply);
    if (policy
        case {
          'isElevated': final bool elevated,
          'isTrustedInstallPath': final bool trusted,
          'daemonPath': final String path,
        }) {
      return (
        isElevated: elevated,
        isTrustedInstallPath: trusted,
        daemonPath: path
      );
    }
    throw StateError('Windows could not verify the desktop launch policy');
  }

  Future<bool> relaunchElevated({required bool resumeSession}) async {
    final reply = await _send('relaunchElevated', resumeSession);
    if (reply == null) throw UnsupportedError('Windows elevation unavailable');
    try {
      return _codec.decodeEnvelope(reply) as bool;
    } on PlatformException catch (error) {
      if (error.code == 'protected_install_required') {
        throw const DesktopProtectedInstallRequired();
      }
      rethrow;
    }
  }

  Future<void> finishElevation(bool commit) async {
    if (!await _invoke('finishElevation', commit)) {
      throw StateError('Windows handoff unavailable');
    }
  }

  Future<void> quit() async {
    if (!await _invoke('quitApplication')) {
      // Runners without a native tray use Flutter's standard exit path.
      await ServicesBinding.instance.exitApplication(AppExitType.required);
    }
  }
}

const netPilotControlV1Channel = 'netpilot/control.v1';
const netPilotTunnelAuthorityEventsChannel =
    'netpilot/tunnel-authority-events.v1';

Stream<AndroidLaunchDelivery> androidLaunchHandoffs() =>
    const EventChannel('netpilot/android-launch-handoffs.v1')
        .receiveBroadcastStream()
        .map(decodeAndroidLaunchDelivery)
        .where((event) => event != null)
        .cast<AndroidLaunchDelivery>();

Future<void> acknowledgeAndroidLaunchHandoff(int handoffId) async {
  const channel = BasicMessageChannel<Object?>(
      'netpilot/android-launch-handoff-ack.v1', StandardMessageCodec());
  try {
    await channel.send(handoffId);
  } on PlatformException {
    // A detached Activity keeps the pending ID for the next listener.
  }
}

Future<AndroidSubscriptionHandoff?> scanAndroidSubscriptionQr(
    String language) async {
  const channel = BasicMessageChannel<Object?>(
      'netpilot/android-subscription-qr.v1', StandardMessageCodec());
  final result = AndroidLaunchHandoff.decode(await channel.send(language));
  return result is AndroidSubscriptionHandoff ? result : null;
}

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

typedef AndroidLanProxyStatus = ({
  bool enabled,
  String? address,
  String? interfaceName,
  String? reason,
});

enum AndroidLanProxyFailure { timeout, unavailable }

typedef AndroidLanProxyOutcome = ({
  AndroidLanProxyStatus? status,
  AndroidLanProxyFailure? failure,
});

typedef SelectorGroupProbe = ({
  LiveSelectorGroupsView selectors,
  Map<String, int?> delays,
  String? network,
});

abstract interface class NetPilotRuntimeInspections {
  /// Desktop matches the event's producer epoch. Android also checks the
  /// profile, session cursor and artifact supplied in [owner].
  Future<LiveConnectionTelemetrySnapshot?> readLiveConnectionTelemetry(
      String ownerEpoch,
      {RuntimeEvidenceOwner? owner});
  Future<SelectorGroupProbe?> probeSelectorGroup({
    required RuntimeEvidenceOwner owner,
    required String groupName,
    required LiveSelectorGroupView group,
    required String ownerEpoch,
    required BigInt proxyRevision,
    required String url,
    required int timeoutMs,
    required String expected,
  });
  Future<String?> readSelectorProbeNetwork();
  Future<LiveConnectionCloseResult> closeConnection(
      RuntimeEvidenceOwner owner, String producerEpoch, String observationId);
  Future<LiveConnectionsCloseResult> closeAllConnections(String ownerEpoch);
  Future<SubscriptionQuotaView?> readSubscriptionQuota(
      String profile, String source);
  Future<void> clearSubscriptionQuota(String profile, String source);
  Future<AndroidLanProxyOutcome> readLanProxyStatus();
  Future<AndroidLanProxyOutcome> setLanProxySharing(bool enabled);
}

SubscriptionQuotaView? decodeSubscriptionQuota(Object? value) {
  if (value is! Map || value['capturedMs'] is! int) return null;
  final captured = value['capturedMs'] as int;
  final remaining = value['remaining'];
  final total = value['total'];
  final expire = value['expire'];
  final hasQuota = remaining is int &&
      total is int &&
      total > 0 &&
      remaining >= 0 &&
      remaining <= total;
  final expires = expire is int && expire > 0 && expire <= 8640000000000
      ? DateTime.fromMillisecondsSinceEpoch(expire * 1000)
      : null;
  if ((!hasQuota && expires == null) ||
      captured <= 0 ||
      captured > 8640000000000000) {
    return null;
  }
  return (
    remaining: hasQuota ? remaining : null,
    total: hasQuota ? total : null,
    expires: expires,
    captured: DateTime.fromMillisecondsSinceEpoch(captured)
  );
}

AndroidLanProxyStatus? decodeLanProxyStatus(Object? value) {
  if (value is! Map) return null;
  final enabled = value['enabled'];
  final active = value['active'];
  final reason = value['reason'];
  if (enabled is! bool || active is! bool) return null;
  if (!active) {
    return (
      enabled: enabled,
      address: null,
      interfaceName: null,
      reason: reason is String ? reason : null,
    );
  }
  final ip = value['ip'] ?? value['address'];
  final port = value['port'];
  if (!enabled ||
      ip is! String ||
      !RegExp(r'^\d{1,3}(\.\d{1,3}){3}$').hasMatch(ip) ||
      port is! int ||
      port < 1 ||
      port > 65535) {
    return null;
  }
  final name = value['interface'] ?? value['interfaceName'];
  return (
    enabled: true,
    address: '$ip:$port',
    interfaceName: name is String ? name : null,
    reason: null
  );
}

/// Android-only presentation data that the Control-V1 read models do not
/// carry. A missing value leaves the standard Control-V1 surfaces available.
class NetPilotAndroidInspections implements NetPilotRuntimeInspections {
  const NetPilotAndroidInspections({
    BasicMessageChannel<Object?> channel = const BasicMessageChannel<Object?>(
      'netpilot/android-inspections',
      StandardMessageCodec(),
    ),
    BasicMessageChannel<Object?> lanChannel =
        const BasicMessageChannel<Object?>(
      'netpilot/android-lan-sharing',
      StandardMessageCodec(),
    ),
  })  : _channel = channel,
        _lanChannel = lanChannel;

  final BasicMessageChannel<Object?> _channel;
  final BasicMessageChannel<Object?> _lanChannel;

  Future<Object?> _inspect(List<Object?> request, Duration timeout) async {
    try {
      return await _channel.send(request).timeout(timeout);
    } on TimeoutException {
      return null;
    } on PlatformException {
      return null;
    }
  }

  @override
  Future<void> clearSubscriptionQuota(String profile, String source) async {
    await _inspect(['clearSubscriptionQuota', profile, source],
        const Duration(seconds: 2));
  }

  @override
  Future<SubscriptionQuotaView?> readSubscriptionQuota(
      String profile, String source) async {
    final value = await _inspect(
        ['subscriptionQuota', profile, source], const Duration(seconds: 2));
    return decodeSubscriptionQuota(value);
  }

  Future<String?> packageForUid(int uid) async {
    final value =
        await _inspect(['packageForUid', uid], const Duration(seconds: 2));
    return value is String && value.isNotEmpty ? value : null;
  }

  Future<void> clearInstalledAppCaches({required bool includeInventory}) async {
    await _inspect(['clearInstalledAppCaches', includeInventory],
        const Duration(seconds: 3));
  }

  Future<String?> loadInstalledAppLabel(String packageName) async {
    final value = await _inspect(
        ['installedAppLabel', packageName], const Duration(seconds: 3));
    return value is String && value.isNotEmpty ? value : null;
  }

  Future<Uint8List?> loadInstalledAppIcon(String packageName,
      {int? uid}) async {
    final response = await _inspect(
        ['installedAppIcon', packageName, uid], const Duration(seconds: 3));
    return response is Uint8List && response.length <= 64 * 64 * 5
        ? response
        : null;
  }

  Future<bool?> readNotificationLiveSpeed() async {
    final value = await _inspect(
        const ['notificationLiveSpeed'], const Duration(seconds: 3));
    return value is bool ? value : null;
  }

  Future<bool?> stallHints([bool? enabled]) async {
    final value = await _inspect(
        enabled == null ? const ['stallHints'] : ['setStallHints', enabled],
        const Duration(seconds: 3));
    return value is bool ? value : null;
  }

  Future<bool?> readVpnLockdownEnabled() async {
    final value = await _inspect(
        const ['vpnLockdownEnabled'], const Duration(seconds: 2));
    return value is bool ? value : null;
  }

  Future<bool?> setNotificationLiveSpeed(bool enabled) async {
    final value = await _inspect(
        ['setNotificationLiveSpeed', enabled], const Duration(seconds: 3));
    return value is bool ? value : null;
  }

  @override
  Future<AndroidLanProxyOutcome> readLanProxyStatus() =>
      _lanProxyStatus(const ['lanProxyStatus']);

  @override
  Future<AndroidLanProxyOutcome> setLanProxySharing(bool enabled) =>
      _lanProxyStatus(['setLanProxySharing', enabled]);

  Future<AndroidLanProxyOutcome> _lanProxyStatus(List<Object?> request) async {
    try {
      final value =
          await _lanChannel.send(request).timeout(const Duration(seconds: 3));
      final status = decodeLanProxyStatus(value);
      return (
        status: status,
        failure: status == null ? AndroidLanProxyFailure.unavailable : null
      );
    } on TimeoutException {
      return (status: null, failure: AndroidLanProxyFailure.timeout);
    } on PlatformException {
      return (status: null, failure: AndroidLanProxyFailure.unavailable);
    } on MissingPluginException {
      return (status: null, failure: AndroidLanProxyFailure.unavailable);
    }
  }

  @override
  Future<LiveConnectionCloseResult> closeConnection(RuntimeEvidenceOwner owner,
      String producerEpoch, String observationId) async {
    final result = await _inspect([
      'closeConnection',
      ..._connectionOwner(owner),
      producerEpoch,
      observationId,
    ], const Duration(seconds: 4));
    return switch (result) {
      'closed' => LiveConnectionCloseResult.closed,
      'already_closed' => LiveConnectionCloseResult.alreadyClosed,
      _ => LiveConnectionCloseResult.failed,
    };
  }

  @override
  Future<LiveConnectionsCloseResult> closeAllConnections(
      String ownerEpoch) async {
    final result = await _inspect(
        ['closeAllConnections', ownerEpoch], const Duration(seconds: 4));
    return switch (result) {
      {'status': 'closed'} => LiveConnectionsCloseResult.closed,
      {'status': 'partial'} => LiveConnectionsCloseResult.partial,
      _ => LiveConnectionsCloseResult.error,
    };
  }

  List<Object> _connectionOwner(RuntimeEvidenceOwner owner) => [
        owner.profileId,
        owner.session.opaqueId,
        owner.session.generation,
        owner.session.revision,
        owner.artifact.configSha256,
      ];

  Future<Map<String, bool>> installedAppKinds() async {
    try {
      final response = await _channel.send(const ['installedAppKinds']).timeout(
          const Duration(seconds: 3));
      if (response is Map && response.length <= 512) {
        return Map<String, bool>.from(response);
      }
    } on TimeoutException {
      // Installation kinds are optional for the application scope editor.
    }
    return const {};
  }

  @override
  Future<AndroidLiveConnectionTelemetry?> readLiveConnectionTelemetry(
      String ownerEpoch,
      {RuntimeEvidenceOwner? owner}) async {
    if (owner == null) return null;
    final response = await _inspect(
        ['liveConnectionTelemetry', ..._connectionOwner(owner), ownerEpoch],
        const Duration(seconds: 2));
    final sample = AndroidLiveConnectionTelemetry.decode(response);
    return ownerEpoch.isEmpty || sample?.producerEpoch == ownerEpoch
        ? sample
        : null;
  }

  @override
  Future<String?> readSelectorProbeNetwork() async {
    final value = await _inspect(
        const ['selectorProbeNetwork'], const Duration(seconds: 2));
    return value is String && value.isNotEmpty ? value : null;
  }

  @override
  Future<SelectorGroupProbe?> probeSelectorGroup({
    LiveSelectorGroupView? group,
    required RuntimeEvidenceOwner owner,
    required String groupName,
    required String ownerEpoch,
    required BigInt proxyRevision,
    required String url,
    required int timeoutMs,
    required String expected,
  }) async {
    final response = await _channel.send([
      'probeSelectorGroup',
      ..._connectionOwner(owner),
      groupName,
      ownerEpoch,
      proxyRevision.toString(),
      url,
      timeoutMs,
      expected,
    ]).timeout(const Duration(seconds: 35));
    if (response
        case {
          'profileId': final String profileId,
          'selectors': final Uint8List bytes,
          'delays': final Map delays
        }
        when profileId == owner.profileId &&
            delays.isNotEmpty &&
            delays.length <= 512) {
      final selectors = controlV1LiveSelectorGroups(
          ReadLiveSelectorGroupsResponse.fromBuffer(bytes));
      final group = selectors.groups[groupName];
      if (group != null &&
          selectors.groups.length == 1 &&
          selectors.tunnelRunning &&
          selectors.ownerEpoch == ownerEpoch &&
          selectors.proxyRevision == proxyRevision &&
          group.effectiveMembers.length == delays.length &&
          group.effectiveMembers.every(delays.containsKey) &&
          delays.values
              .every((delay) => delay == null || delay is int && delay >= 0)) {
        final network = response['network'];
        return (
          selectors: selectors,
          delays: Map<String, int?>.from(delays),
          network: network is String && network.isNotEmpty ? network : null
        );
      }
    }
    return null;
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
