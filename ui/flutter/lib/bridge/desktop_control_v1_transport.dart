import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'control_v1_host_binding.dart';
import 'desktop_daemon_supervisor.dart';
import 'models/tunnel_models.dart' show RuntimeNodeTrafficView;
import 'gen/netpilot/v1/common.pb.dart' as common;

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
  DesktopProxySnapshot._(this.mixedProxy, this.systemProxyActive,
      this.systemProxyAvailable, this.owner, this.traffic);
  final String? mixedProxy;
  final bool systemProxyActive;
  final bool systemProxyAvailable;
  final String? owner;
  final RuntimeNodeTrafficView? traffic;

  static DesktopProxySnapshot decode(Uint8List bytes) {
    final event = jsonDecode(utf8.decode(bytes));
    if (event is! Map ||
        event['type'] != 'snapshot' ||
        event['status'] is! Map ||
        event['system_proxy_active'] is! bool) {
      throw const FormatException('Invalid desktop event snapshot');
    }
    final mixed = event['mixed_proxy'];
    if (mixed != null &&
        (mixed is! String || desktopLoopbackPort(mixed) == null)) {
      throw const FormatException('Invalid desktop mixed proxy address');
    }
    final upload = event['upload_bytes'];
    final download = event['download_bytes'];
    if ((upload != null || download != null) &&
        (upload is! int || download is! int || upload < 0 || download < 0)) {
      throw const FormatException('Invalid desktop session byte counters');
    }
    return DesktopProxySnapshot._(
        mixed as String?,
        event['system_proxy_active'] as bool,
        event['system_proxy_available'] == true,
        event['owner_epoch'] as String?,
        upload is int && download is int
            ? (upload: upload, download: download)
            : null);
  }
}

abstract interface class DesktopProxyController {
  DesktopProxySnapshot? get latestSnapshot;
  Stream<DesktopProxySnapshot> get events;
  DesktopDaemonInterruption? get interruption;
  Future<void> retryService();
  Future<void> setSystemProxy(DesktopProxySnapshot source, bool enabled);
}

final class DesktopControlV1Transport implements DesktopProxyController {
  DesktopControlV1Transport(this.supervisor) {
    _interruptions = supervisor.interruptions.listen((issue) {
      if (_closed) return;
      latestSnapshot = null;
      _dropControl();
      _eventSocket?.destroy();
      _events.addError(issue);
    });
  }

  final DesktopDaemonSupervisor supervisor;
  late final StreamSubscription<DesktopDaemonInterruption> _interruptions;
  @override
  DesktopDaemonInterruption? get interruption => supervisor.interruption;
  Future<void> _queue = Future.value();
  Socket? _control;
  StreamIterator<Uint8List>? _replies;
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
        negotiationTimeout: const Duration(seconds: 30),
        requiredOperations: _desktopOperations,
        optionalOperations: const [
          common.Operation.OPERATION_PICK_PROFILE_FILE
        ],
      );

  Future<Uint8List> exchange(Uint8List request, Duration timeout) {
    if (_closed) return Future.error(StateError('Desktop transport is closed'));
    if (request.isEmpty || request.length > _requestLimit) {
      return Future.error(
          FormatException('Invalid desktop request size: ${request.length}'));
    }
    final result = Completer<Uint8List>();
    var active = false;
    final timer = Timer(timeout, () {
      if (result.isCompleted) return;
      result.completeError(
          TimeoutException('Desktop control exchange timed out', timeout));
      // Closing the iterator can synchronously wake the pending exchange.
      if (active) _dropControl();
    });
    _queue = _queue.then((_) async {
      if (result.isCompleted) {
        return; // An expired queued mutation must never be sent.
      }
      active = true;
      try {
        if (_closed) throw StateError('Desktop transport is closed');
        if (_control == null) {
          final socket = await supervisor.connect('C');
          if (result.isCompleted || _closed) {
            socket.destroy();
            throw StateError('Desktop exchange ended before connection');
          }
          _control = socket;
          _replies = StreamIterator(desktopIpcFrames(socket));
        }
        final replies = _replies!;
        final header = ByteData(4)..setUint32(0, request.length);
        _control!
          ..add(header.buffer.asUint8List())
          ..add(request);
        await _control!.flush();
        if (!await replies.moveNext()) {
          throw const SocketException('Desktop control stream closed');
        }
        if (!result.isCompleted) result.complete(replies.current);
      } catch (error, stack) {
        // Never replay a mutation or let a late reply satisfy the next request.
        _dropControl();
        if (!result.isCompleted) result.completeError(error, stack);
      } finally {
        timer.cancel();
      }
    });
    return result.future;
  }

  @override
  Future<void> setSystemProxy(DesktopProxySnapshot source, bool enabled) async {
    final socket = await supervisor.connect('P');
    try {
      final request = utf8.encode(
          jsonEncode({'owner_epoch': source.owner, 'enabled': enabled}));
      socket.add(
          (ByteData(4)..setUint32(0, request.length)).buffer.asUint8List());
      socket.add(request);
      await socket.flush();
      final reply = await desktopIpcFrames(socket)
          .first
          .timeout(const Duration(seconds: 12));
      if (jsonDecode(utf8.decode(reply)) != true) {
        throw StateError('System proxy change failed');
      }
    } finally {
      socket.destroy();
    }
  }

  void _dropControl() {
    _control?.destroy();
    _control = null;
    final replies = _replies;
    _replies = null;
    if (replies != null) unawaited(replies.cancel());
  }

  Future<void> _readEvents(int generation) async {
    bool listening() => !_closed && generation == _listenerGeneration;
    while (listening()) {
      Socket? socket;
      try {
        socket = await supervisor.connect('E');
        if (!listening()) return;
        _eventSocket = socket;
        await for (final frame
            in desktopIpcFrames(socket).timeout(const Duration(seconds: 6))) {
          if (!listening()) return;
          final snapshot = DesktopProxySnapshot.decode(frame);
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

  Future<void> _shutdown() async {
    _closed = true;
    await _interruptions.cancel();
    _eventSocket?.destroy();
    _dropControl();
    // A paused subscriber must not delay daemon/OS cleanup.
    unawaited(_events.close());
    await supervisor.dispose();
  }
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
