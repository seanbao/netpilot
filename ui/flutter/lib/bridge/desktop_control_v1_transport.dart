import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'control_v1_host_binding.dart';
import 'control_v1_transport.dart';
import 'daily_use_models.dart' show SubscriptionQuotaView;
import 'live_connection_telemetry.dart';
import 'models/runtime_models.dart'
    show RuntimeEvidenceOwner, LiveSelectorGroupView, LiveSelectorGroupsView;
import 'desktop_daemon_supervisor.dart';
import 'models/tunnel_models.dart' show RuntimeNodeTrafficView;
import 'gen/netpilot/v1/common.pb.dart' as common;

part 'desktop_runtime_inspections.dart';

const _requestLimit = 64 * 1024;
const _responseLimit = 2 * 1024 * 1024;

/// Decode incremental big-endian frames. Check the header before allocating
/// the payload, including when several frames arrive in the same socket read.
Stream<Uint8List> desktopIpcFrames(Stream<Uint8List> chunks) async* {
  final header = Uint8List(4);
  Uint8List? payload;
  var filled = 0;
  await for (final chunk in chunks) {
    var offset = 0;
    while (offset < chunk.length) {
      final dest = payload ?? header;
      final count = (dest.length - filled).clamp(0, chunk.length - offset);
      dest.setRange(filled, filled + count, chunk, offset);
      filled += count;
      offset += count;
      if (filled < dest.length) continue;
      filled = 0;
      if (payload == null) {
        final length = ByteData.sublistView(header).getUint32(0);
        if (length == 0 || length > _responseLimit) {
          throw FormatException('Invalid desktop IPC frame size: $length');
        }
        payload = Uint8List(length);
      } else {
        yield payload;
        payload = null;
      }
    }
  }
  if (filled != 0 || payload != null) {
    throw const FormatException('Truncated desktop IPC frame');
  }
}

/// Session-wide counters and proxy endpoint from the same daemon event.
final class DesktopProxySnapshot {
  DesktopProxySnapshot._(
      this.mixedProxy,
      this.systemProxyActive,
      this.systemProxyAvailable,
      this.restorePending,
      this.telemetry,
      this.tunReadiness,
      this.tunEnabled,
      this.tunActive,
      this.tunDnsConfigured,
      this.tunDnsWarning);
  final String? mixedProxy;
  final bool systemProxyActive;
  final bool systemProxyAvailable;
  final bool restorePending;
  final LiveConnectionTelemetrySnapshot telemetry;
  String? get owner =>
      telemetry.producerEpoch.isEmpty ? null : telemetry.producerEpoch;
  RuntimeNodeTrafficView? get traffic => telemetry.sessionTraffic;
  int? get connectionCount => telemetry.activeCount;
  Map<String, RuntimeNodeTrafficView> get connections => telemetry.connections;
  final DesktopTunReadiness tunReadiness;
  final bool tunEnabled;
  final bool tunActive;
  final bool? tunDnsConfigured;
  final String? tunDnsWarning;

  static DesktopProxySnapshot decode(Uint8List bytes,
      {DesktopProxySnapshot? previous, int? capturedMs}) {
    final event = jsonDecode(utf8.decode(bytes));
    if (event is! Map ||
        event['type'] != 'snapshot' ||
        event['status'] is! Map ||
        (event.containsKey('tun_enabled') && event['tun_enabled'] is! bool) ||
        (event['tun_dns_configured'] != null &&
            event['tun_dns_configured'] is! bool) ||
        (event['tun_dns_warning'] != null &&
            event['tun_dns_warning'] is! String) ||
        event['system_proxy_active'] is! bool) {
      throw const FormatException('Invalid desktop event snapshot');
    }
    final mixed = event['mixed_proxy'];
    if (mixed != null &&
        (mixed is! String || desktopLoopbackPort(mixed) == null)) {
      throw const FormatException('Invalid desktop mixed proxy address');
    }
    final owner = event['owner_epoch'];
    if (owner != null && owner is! String) {
      throw const FormatException('Invalid desktop owner epoch');
    }
    final upload = event['upload_bytes'];
    final download = event['download_bytes'];
    if ((upload != null || download != null) &&
        (upload is! int || download is! int || upload < 0 || download < 0)) {
      throw const FormatException('Invalid desktop session byte counters');
    }
    final count = event['connection_count'];
    if (event.containsKey('connection_count') && (count is! int || count < 0)) {
      throw const FormatException('Invalid desktop connection count');
    }
    final counters = <String, RuntimeNodeTrafficView>{};
    if (event.containsKey('connections')) {
      final rows = event['connections'];
      if (rows is! List ||
          rows.length > 128 ||
          count is int && rows.length > count) {
        throw const FormatException('Invalid desktop connection samples');
      }
      for (final row in rows) {
        if (row
            case {
              'id': final String id,
              'upload_bytes': final int up,
              'download_bytes': final int down
            }
            when id.trim().isNotEmpty &&
                !counters.containsKey(id) &&
                up >= 0 &&
                down >= 0) {
          counters[id] = (upload: up, download: down);
        } else {
          throw const FormatException('Invalid desktop connection counters');
        }
      }
    }
    final monitor = switch (event['status']) {
      {'runtime': {'monitor': final Map values}} => values,
      _ => null,
    };
    final rawReports = monitor?['observation_reports'];
    // Proto JSON encodes uint64 as a string and omits the zero value.
    final reports = switch (rawReports) {
      null when monitor != null => 0,
      final int n => n,
      final String s when s.length <= 20 && RegExp(r'^[0-9]+$').hasMatch(s) =>
        int.tryParse(s, radix: 10),
      _ => null,
    };
    if (rawReports != null && (reports == null || reports < 0)) {
      throw const FormatException('Invalid desktop observation counter');
    }
    final now = capturedMs ?? DateTime.now().millisecondsSinceEpoch;
    final moving = <String>{};
    LiveThroughputSample? speed;
    if (owner != null &&
        previous != null &&
        previous.owner == owner &&
        now > previous.telemetry.capturedMs) {
      final elapsedMs = now - previous.telemetry.capturedMs;
      final last = previous.traffic;
      if (upload is int &&
          download is int &&
          last != null &&
          upload >= last.upload &&
          download >= last.download) {
        speed = (
          upBytesPerSec: ((upload - last.upload) / elapsedMs * 1000).round(),
          downBytesPerSec:
              ((download - last.download) / elapsedMs * 1000).round(),
        );
      }
      for (final entry in counters.entries) {
        final old = previous.connections[entry.key];
        final next = entry.value;
        if (old != null &&
            next.upload >= old.upload &&
            next.download >= old.download &&
            next != old) {
          moving.add(entry.key);
        }
      }
    }
    return DesktopProxySnapshot._(
        mixed as String?,
        event['system_proxy_active'] as bool,
        event['system_proxy_available'] == true,
        event['system_proxy_restore_pending'] == true,
        LiveConnectionTelemetrySnapshot(
          producerEpoch: owner as String? ?? '',
          capturedMs: now,
          sessionTraffic: upload is int && download is int
              ? (upload: upload, download: download)
              : null,
          throughput: speed,
          activeCount: count as int?,
          observationReports: reports,
          connections: Map.unmodifiable(counters),
          movingConnections: Set.unmodifiable(moving),
        ),
        DesktopTunReadiness.fromRecord(event),
        event['tun_enabled'] == true,
        event['tun_active'] == true,
        event['tun_dns_configured'] as bool?,
        event['tun_dns_warning'] as String?);
  }
}

typedef DesktopSchemeOwnership = ({
  bool owned,
  bool registered,
  bool foreign,
  bool active,
  bool machineOwned
});

final class DesktopProtocolStatus {
  const DesktopProtocolStatus(this.netpilot, this.clash);
  final DesktopSchemeOwnership netpilot;
  final DesktopSchemeOwnership clash;

  bool get anyOwned => netpilot.owned || clash.owned;
  bool get allOwned =>
      netpilot.registered &&
      clash.registered &&
      netpilot.active &&
      clash.active;

  static DesktopProtocolStatus decode(Object? value) {
    // The original H channel returned a boolean.
    if (value is bool) {
      final scheme = (
        owned: value,
        registered: value,
        foreign: false,
        active: value,
        machineOwned: false
      );
      return DesktopProtocolStatus(scheme, scheme);
    }
    DesktopSchemeOwnership scheme(Object? entry) {
      if (entry
          case {
            'owned': final bool owned,
            'registered': final bool registered,
            'foreign': final bool foreign,
            'machine_owned': final bool machineOwned
          } when !registered || owned) {
        final active =
            entry['active'] ?? (!foreign && (registered || machineOwned));
        if (active is! bool || (active && foreign)) {
          throw const FormatException('Invalid effective protocol handler');
        }
        return (
          owned: owned,
          registered: registered,
          foreign: foreign,
          active: active,
          machineOwned: machineOwned
        );
      }
      throw const FormatException('Invalid desktop protocol ownership');
    }

    if (value case {'netpilot': final netpilot, 'clash': final clash}) {
      return DesktopProtocolStatus(scheme(netpilot), scheme(clash));
    }
    throw const FormatException('Desktop protocol setting unavailable');
  }
}

abstract interface class DesktopProxyController {
  String? get verifiedDaemonPath;
  DesktopProxySnapshot? get latestSnapshot;
  Stream<DesktopProxySnapshot> get events;
  DesktopDaemonInterruption? get interruption;
  Future<void> retryService();
  Future<void> setSystemProxy(DesktopProxySnapshot source, bool enabled);
  Future<void> setTunEnabled(bool enabled);
  Future<bool> readLaunchAtLogin();
  Future<bool> setLaunchAtLogin(bool enabled);
  Future<DesktopProtocolStatus> readProtocolHandlers();
  Future<DesktopProtocolStatus> setProtocolHandlers(bool enabled);
}

final class DesktopControlV1Transport
    with DesktopRuntimeInspections
    implements DesktopProxyController {
  DesktopControlV1Transport(this.supervisor) {
    _interruptions = supervisor.interruptions.listen((issue) {
      if (_closed) return;
      latestSnapshot = null;
      _lanConsent = null;
      _dropControls();
      _eventSocket?.destroy();
      _events.addError(issue);
    });
  }

  final DesktopDaemonSupervisor supervisor;
  @override
  String? get verifiedDaemonPath => supervisor.verifiedDaemonPath;
  late final StreamSubscription<DesktopDaemonInterruption> _interruptions;
  @override
  DesktopDaemonInterruption? get interruption => supervisor.interruption;
  final _controls = <Socket>{};
  int _controlGeneration = 0;
  Socket? _eventSocket;
  int _listenerGeneration = 0;
  bool _closed = false;
  Future<void>? _closing;
  @override
  DesktopProxySnapshot? latestSnapshot;
  late final _events = StreamController<DesktopProxySnapshot>.broadcast(
    onListen: () => unawaited(_readEvents(++_listenerGeneration)),
    onCancel: () {
      ++_listenerGeneration;
      _eventSocket?.destroy();
      _eventSocket = null;
      latestSnapshot = null;
    },
  );

  @override
  Stream<DesktopProxySnapshot> get events => _events.stream;
  Stream<void> get tunnelAuthorityChanges => events.map<void>((_) {});

  @override
  Future<void> retryService() async {
    if (_closed) throw StateError('Desktop transport is closed');
    final endpoint = supervisor.retry();
    if (_events.hasListener) {
      _eventSocket?.destroy();
      unawaited(_readEvents(++_listenerGeneration));
    }
    await endpoint;
  }

  ControlV1HostBinding get hostBinding => ControlV1HostBinding(
        platform: Platform.isWindows
            ? common.Platform.PLATFORM_WINDOWS
            : common.Platform.PLATFORM_LINUX,
        inlineProfileSourceName: 'desktop-inline',
        exchange: exchange,
        runtimeInspections: this,
        negotiationTimeout: const Duration(seconds: 30),
        requiredOperations: _desktopOperations,
        optionalOperations: const [
          common.Operation.OPERATION_PICK_PROFILE_FILE
        ],
      );

  Future<Uint8List> exchange(Uint8List request, Duration timeout) =>
      _exchange('C', request, timeout);

  Future<Uint8List> _exchange(
      String channel, Uint8List request, Duration timeout) {
    if (_closed) return Future.error(StateError('Desktop transport is closed'));
    if (request.isEmpty || request.length > _requestLimit) {
      return Future.error(
          FormatException('Invalid desktop request size: ${request.length}'));
    }
    // Each negotiated permit owns a socket so a slow subscription cannot
    // occupy the reserved Stop or authority-read channel.
    final generation = _controlGeneration;
    Socket? active;
    var expired = false;
    Future<Uint8List> send() async {
      final socket = await supervisor.connect(channel);
      try {
        if (expired || _closed || generation != _controlGeneration) {
          throw StateError('Desktop exchange ended before connection');
        }
        active = socket;
        _controls.add(socket);
        final header = ByteData(4)..setUint32(0, request.length);
        socket
          ..add(header.buffer.asUint8List())
          ..add(request);
        await socket.flush();
        return await desktopIpcFrames(socket).first;
      } finally {
        _controls.remove(socket);
        socket.destroy();
      }
    }

    return send().timeout(timeout, onTimeout: () {
      expired = true;
      active?.destroy();
      throw TimeoutException('Desktop control exchange timed out', timeout);
    });
  }

  @override
  Future<void> setSystemProxy(DesktopProxySnapshot source, bool enabled) async {
    if (!await _setting(
        'P', {'owner_epoch': source.owner, 'enabled': enabled})) {
      throw StateError('System proxy change failed');
    }
  }

  @override
  Future<void> setTunEnabled(bool enabled) async {
    final reply = await exchangeInspection('T', {'enabled': enabled});
    if (reply case {'ok': false, 'reason': final String reason}) {
      throw DesktopTunException(reason);
    }
    if (reply
        case {
          'ok': true,
          'tun_enabled': final bool desired,
          'tun_active': bool(),
          'restart_required': bool(),
        } when desired == enabled) {
      return;
    }
    throw const FormatException('Invalid desktop TUN response');
  }

  @override
  Future<bool> readLaunchAtLogin() => _setting('A', {});

  @override
  Future<bool> setLaunchAtLogin(bool enabled) =>
      _setting('A', {'enabled': enabled});

  @override
  Future<DesktopProtocolStatus> readProtocolHandlers() => _protocols(null);

  @override
  Future<DesktopProtocolStatus> setProtocolHandlers(bool enabled) =>
      _protocols(enabled);

  Future<DesktopProtocolStatus> _protocols(bool? enabled) async =>
      DesktopProtocolStatus.decode(await exchangeInspection(
          'H', {'details': true, if (enabled != null) 'enabled': enabled}));

  Future<void> prepareElevation(
      String? owner, DesktopElevationStep step) async {
    if (!await _setting('P', {
      'owner_epoch': owner ?? '',
      'elevation_handoff': step == DesktopElevationStep.prepare,
    })) {
      throw StateError('Could not hand off the current desktop session');
    }
  }

  Future<void> notifyPowerResume() async {
    final owner = latestSnapshot?.owner;
    if (_closed || interruption != null || owner == null) return;
    try {
      await _setting('W', {'owner_epoch': owner});
    } on Exception {
      // The daemon also detects resume while the GUI is reconnecting.
    } on StateError {
      // The supervisor may have started shutting down.
    }
  }

  Future<bool> _setting(String channel, Map<String, Object?> request) async {
    final result = await exchangeInspection(channel, request);
    if (result is bool) return result;
    throw StateError('Desktop setting unavailable');
  }

  @override
  Future<Object?> exchangeInspection(
      String channel, Map<String, Object?> request,
      {Duration timeout = const Duration(seconds: 12)}) async {
    final payload = utf8.encode(jsonEncode(request));
    if (payload.length > (channel == 'S' ? 32768 : 512)) {
      throw const FormatException('Desktop inspection request too large');
    }
    return jsonDecode(utf8.decode(await _exchange(channel, payload, timeout)));
  }

  void _dropControls() {
    _controlGeneration++;
    for (final socket in _controls) {
      socket.destroy();
    }
  }

  Future<void> _readEvents(int generation) async {
    bool listening() => !_closed && generation == _listenerGeneration;
    while (listening()) {
      Socket? socket;
      try {
        socket = await supervisor.connect('E');
        if (!listening()) return;
        _eventSocket = socket;
        DesktopProxySnapshot? previous;
        await for (final frame
            in desktopIpcFrames(socket).timeout(const Duration(seconds: 6))) {
          if (!listening()) return;
          final snapshot =
              DesktopProxySnapshot.decode(frame, previous: previous);
          previous = snapshot;
          latestSnapshot = snapshot;
          _events.add(snapshot);
        }
        if (listening()) {
          throw const SocketException('Desktop event stream closed');
        }
      } catch (error, stack) {
        if (listening()) {
          latestSnapshot = null;
          _events.addError(interruption ?? error, stack);
        }
      } finally {
        socket?.destroy();
        if (identical(_eventSocket, socket)) _eventSocket = null;
      }
      if (interruption?.exhausted == true) return;
      if (listening()) await Future<void>.delayed(const Duration(seconds: 1));
    }
  }

  Future<void> dispose() => _closing ??= _shutdown();

  Future<void> endSession() =>
      Future.any([dispose(), supervisor.proxyRestored]);

  Future<void> _shutdown() async {
    _closed = true;
    latestSnapshot = null;
    await _interruptions.cancel();
    _eventSocket?.destroy();
    _dropControls();
    // A paused subscriber must not delay daemon/OS cleanup.
    unawaited(_events.close());
    await supervisor.dispose();
  }
}

final class DesktopTunException implements Exception {
  const DesktopTunException(this.reason);
  final String reason;
}

// Only public UI operations implemented by the desktop host. In particular,
// never negotiate internal telemetry writers or Android Activity operations.
const _desktopOperations = <common.Operation>[
  common.Operation.OPERATION_IMPORT_PROFILE,
  common.Operation.OPERATION_SAVE_PROFILE,
  common.Operation.OPERATION_LIST_PROFILES,
  common.Operation.OPERATION_ACTIVATE_PROFILE,
  common.Operation.OPERATION_RENAME_PROFILE,
  common.Operation.OPERATION_DELETE_PROFILE,
  common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
  common.Operation.OPERATION_GET_RUNTIME_CONFIG,
  common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
  common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
  common.Operation.OPERATION_DELETE_RULE_OVERLAY,
  common.Operation.OPERATION_CLEAR_DECISION_CACHE,
  common.Operation.OPERATION_RESTORE_DECISION_CACHE,
  common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
  common.Operation.OPERATION_QUERY_MUTATION,
  common.Operation.OPERATION_LIST_MUTATIONS,
  common.Operation.OPERATION_GET_PROFILE_CONTENT,
  common.Operation.OPERATION_PUT_PROFILE_CONTENT,
  common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
  common.Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS,
  common.Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES,
  common.Operation.OPERATION_LIST_RUNTIME_CHANGES,
  common.Operation.OPERATION_GET_PROFILE_DETAIL,
  common.Operation.OPERATION_LIST_BUILT_IN_POLICIES,
  common.Operation.OPERATION_GET_PROFILE_LIFECYCLE,
  common.Operation.OPERATION_GET_PROFILE_REVISION,
  common.Operation.OPERATION_PREVIEW_PROFILE_UPDATE,
  common.Operation.OPERATION_APPLY_PROFILE_UPDATE,
  common.Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
  common.Operation.OPERATION_READ_RUNTIME_TARGET_EVIDENCE,
  common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
  common.Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE,
  common.Operation.OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS,
  common.Operation.OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
  common.Operation.OPERATION_READ_PROFILE_REPAIR_INPUTS,
  common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
  common.Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES,
  common.Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_READ_ENHANCEMENT_GRANTS,
  common.Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
  common.Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
  common.Operation.OPERATION_READ_LIVE_SELECTOR_GROUPS,
  common.Operation.OPERATION_PROBE_PATHS,
  common.Operation.OPERATION_LOAD_UI_PREFERENCES,
  common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
  common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
  common.Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
  common.Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
  common.Operation.OPERATION_START_TUNNEL,
  common.Operation.OPERATION_STOP_TUNNEL,
  common.Operation.OPERATION_GET_TUNNEL_STATUS,
  common.Operation.OPERATION_QUERY_HOST_COMMAND,
  common.Operation.OPERATION_GET_HOST_DIAGNOSTICS,
  common.Operation.OPERATION_GET_HOST_SNAPSHOT,
  common.Operation.OPERATION_FETCH_PROFILE_SUBSCRIPTION,
  common.Operation.OPERATION_VERIFY_RUNTIME_TARGET,
  common.Operation.OPERATION_TARGET_OPERATION_INTENT,
];
