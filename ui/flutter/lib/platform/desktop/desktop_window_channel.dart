import 'dart:async';
import 'dart:collection';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';

import '../../bridge/android_launch_handoff.dart';
import '../../bridge/control_v1_profile_file_adapter.dart'
    show validateProfileSourceName;
import '../../bridge/control_v1_transport.dart'
    show DesktopElevationStep, DesktopWindowTransport;
import '../../bridge/subscription_url_prefill.dart';
import 'desktop_handoff_file.dart';

typedef DesktopTrayState = ({
  String statusLabel,
  String tooltip,
  String showLabel,
  String toggleConnectionLabel,
  bool toggleConnectionEnabled,
  String systemProxyLabel,
  bool systemProxyChecked,
  bool systemProxyEnabled,
  String quitLabel,
  bool closeToTrayEnabled,
});

final _installLink =
    RegExp(r'^(?:clash|netpilot)://install-config/?\?([^#]+)$');
final _invalidName = RegExp(r'[\x00-\x1f\x7f-\x9f\u2028\u2029\ufffd]');
final _invalidYaml =
    RegExp(r'[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x84\x86-\x9f\ufffe\uffff]');

AndroidSubscriptionHandoff? _subscription(String arg) {
  if (arg.length > 16 * 1024 || hasInvalidHandoffUriCharacters(arg)) {
    return null;
  }
  final query = _installLink.firstMatch(arg)?.group(1);
  if (query == null) return null;
  final fields = query.split('&');
  String? value(String key) {
    final matches = fields.where((s) => s.startsWith('$key='));
    if (matches.length != 1) return null;
    final raw = matches.single.substring(key.length + 1);
    // URI launchers can supply a mixture of literal Unicode and percent escapes.
    final encoded = raw.replaceAllMapped(
        RegExp(r'[^\x00-\x7f]+'), (match) => Uri.encodeComponent(match[0]!));
    try {
      return Uri.decodeQueryComponent(encoded);
    } on FormatException {
      return null;
    }
  }

  final url = value('url');
  if (url == null ||
      url.contains('\ufffd') ||
      subscriptionPrefillUri(url)?.scheme != 'https') {
    return null;
  }
  final name = value('name')?.trim();
  return AndroidSubscriptionHandoff(
      url: url,
      name: name == null ||
              name.isEmpty ||
              utf8.encode(name).length > 256 ||
              _invalidName.hasMatch(name)
          ? null
          : name);
}

/// Converts external arguments to the same presentation inputs as Android.
/// No bridge mutations or network requests are available to this parser.
Future<AndroidLaunchHandoff?> parseDesktopLaunchHandoff(String arg) async {
  try {
    if (arg.startsWith('clash://') || arg.startsWith('netpilot://')) {
      return _subscription(arg);
    }
    if (arg.isEmpty || arg.length > 4096 || arg.contains('\x00')) return null;
    final File file;
    if (arg.startsWith('file://')) {
      if (hasInvalidHandoffUriCharacters(arg)) return null;
      final uri = Uri.parse(arg);
      if (uri.hasQuery ||
          uri.hasFragment ||
          (uri.authority.isNotEmpty && uri.authority != 'localhost')) {
        return null;
      }
      file = File.fromUri(uri.replace(host: ''));
    } else {
      file = File(arg);
    }
    if (!file.isAbsolute) return null;
    final name = file.uri.pathSegments.lastOrNull;
    if (name == null ||
        name.startsWith('.') ||
        !RegExp(r'\.ya?ml$', caseSensitive: false).hasMatch(name)) {
      return null;
    }
    validateProfileSourceName(name);
    final content = await readDesktopHandoffFile(file);
    if (content == null ||
        content.trim().isEmpty ||
        _invalidYaml.hasMatch(content)) {
      return null;
    }
    return AndroidYamlHandoff(name: name, content: content);
  } on FileSystemException {
    return null;
  } on FormatException {
    return null;
  } on ArgumentError {
    return null;
  } on UnsupportedError {
    return null;
  }
}

class DesktopWindowChannel {
  DesktopWindowChannel({
    this.transport =
        const DesktopWindowTransport(name: 'netpilot/desktop-window'),
    this.beforeQuit,
    this.beforeEndSession,
    this.onPowerResume,
    this.elevationOwner,
    this.prepareElevation,
    this.parseHandoff = parseDesktopLaunchHandoff,
  });

  final DesktopWindowTransport transport;
  final Future<void> Function()? beforeQuit;
  final Future<void> Function()? beforeEndSession;
  final Future<void> Function()? onPowerResume;
  final String? Function()? elevationOwner;
  final Future<void> Function(String? owner, DesktopElevationStep step)?
      prepareElevation;
  Future<bool> Function()? _confirmExit;
  bool get elevationPending => _elevating != null;
  final Future<AndroidLaunchHandoff?> Function(String) parseHandoff;
  static const maxQueuedFiles = 16;
  final _pending = Queue<String>();
  final _remaining = ValueNotifier<int>(0);
  ValueListenable<int> get remainingFiles => _remaining;
  Completer<void>? _arrival;
  bool _active = false;
  bool _disposed = false;
  int _nextId = 0;
  Future<void>? _quitting;
  Future<bool>? _elevating;
  Future<void> Function(String)? _trayAction;

  Future<void> requestQuit() async => _trayAction?.call('quit');

  late final Stream<AndroidLaunchDelivery> launchHandoffs = _readHandoffs();

  // The native runner checks the package again immediately before invoking pkexec.
  late final Future<bool> tunGrantAvailable = transport.canGrantTunPermission();
  Future<bool> grantTunPermission() => transport.grantTunPermission();

  Stream<AndroidLaunchDelivery> _readHandoffs() async* {
    while (!_disposed) {
      if (_pending.isEmpty) {
        _arrival = Completer<void>();
        await _arrival!.future;
        continue;
      }
      final arg = _pending.removeFirst();
      _active = true;
      _remaining.value = _pending.length;
      try {
        final handoff = await parseHandoff(arg);
        if (!_disposed && handoff != null) {
          // The home screen pauses here until the current review finishes.
          yield (handoffId: ++_nextId, handoff: handoff);
        }
      } finally {
        _active = false;
      }
    }
  }

  void cancelRemaining() {
    _pending.clear();
    _remaining.value = 0;
  }

  void listen(Future<void> Function(String) onTrayAction,
      {void Function(bool rejectedDrop)? onHandoffLimit,
      Future<bool> Function()? confirmExit}) {
    _confirmExit = confirmExit;
    _trayAction = onTrayAction;
    transport.listen((method, args) async {
      if (method == 'launchHandoff' && args is List && !_disposed) {
        final room = maxQueuedFiles - _pending.length - (_active ? 1 : 0);
        final accepted = args.take(room);
        if (accepted.any((arg) => arg is! String)) return;
        _pending.addAll(
            accepted.cast<String>().where((arg) => arg.length <= 16 * 1024));
        _remaining.value = _pending.length;
        if (_pending.isNotEmpty) {
          _arrival?.complete();
          _arrival = null;
        }
        if (args.length > room) onHandoffLimit?.call(false);
      } else if (method == 'powerResume' && !_disposed && _quitting == null) {
        await onPowerResume?.call();
      } else if (method == 'dropRejected') {
        onHandoffLimit?.call(true);
      } else if (method == 'trayAction' &&
          (args == 'toggle_connection' ||
              args == 'toggle_system_proxy' ||
              args == 'tray_host_unknown' ||
              args == 'quit' ||
              args == 'end_session')) {
        await onTrayAction(args as String);
      }
    });
  }

  Future<void> updateTrayState(DesktopTrayState state) => transport.update({
        'statusLabel': state.statusLabel,
        'tooltip': state.tooltip,
        'showLabel': state.showLabel,
        'toggleConnectionLabel': state.toggleConnectionLabel,
        'toggleConnectionEnabled': state.toggleConnectionEnabled,
        'systemProxyLabel': state.systemProxyLabel,
        'systemProxyChecked': state.systemProxyChecked,
        'systemProxyEnabled': state.systemProxyEnabled,
        'quitLabel': state.quitLabel,
        'closeToTrayEnabled': state.closeToTrayEnabled,
      });

  Future<bool> relaunchElevated() =>
      _elevating ??= _elevate().whenComplete(() => _elevating = null);

  Future<bool> _elevate() async {
    final confirm = _confirmExit;
    final readOwner = elevationOwner;
    final prepare = prepareElevation;
    if (_quitting != null ||
        confirm == null ||
        readOwner == null ||
        prepare == null ||
        !await confirm() ||
        _quitting != null) {
      return false;
    }
    final owner = readOwner();
    if (!await transport.relaunchElevated(resumeSession: owner != null)) {
      return false;
    }
    try {
      if (_quitting != null) {
        await transport.finishElevation(false);
        return false;
      }
      await prepare(owner, DesktopElevationStep.prepare);
      await transport.finishElevation(true);
    } catch (_) {
      try {
        await transport.finishElevation(false);
      } finally {
        await prepare(owner, DesktopElevationStep.cancel);
      }
      rethrow;
    }
    // The child can now wait for the mutex. Shut down normally so the daemon
    // restores the account proxy before giving up its listener.
    await quitApplication();
    return true;
  }

  Future<void> quitApplication({bool endSession = false}) =>
      _quitting ??= _quit(endSession);

  Future<void> _quit(bool endSession) async {
    try {
      final prepare = endSession ? beforeEndSession ?? beforeQuit : beforeQuit;
      await prepare?.call();
    } finally {
      await transport.quit();
    }
  }

  void dispose() {
    _trayAction = null;
    _confirmExit = null;
    transport.listen(null);
    _disposed = true;
    _pending.clear();
    _arrival?.complete();
    _arrival = null;
    _remaining.dispose();
  }
}
