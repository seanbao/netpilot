import 'dart:async';
import 'dart:convert';
import 'dart:io';

import '../../bridge/android_launch_handoff.dart';
import '../../bridge/control_v1_profile_file_adapter.dart'
    show validateProfileSourceName;
import '../../bridge/control_v1_transport.dart' show DesktopWindowTransport;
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
    this.pauseProxyForElevation,
    this.parseHandoff = parseDesktopLaunchHandoff,
  });

  final DesktopWindowTransport transport;
  final Future<void> Function()? beforeQuit;
  final Future<void> Function()? beforeEndSession;
  final Future<void> Function(bool)? pauseProxyForElevation;
  final Future<AndroidLaunchHandoff?> Function(String) parseHandoff;
  final _arguments = StreamController<List<String>>();
  int _nextId = 0;
  Future<void>? _quitting;
  Future<bool>? _elevating;

  late final Stream<AndroidLaunchDelivery> launchHandoffs =
      _arguments.stream.asyncExpand((args) async* {
    for (final arg in args) {
      final handoff = await parseHandoff(arg);
      if (handoff != null) yield (handoffId: ++_nextId, handoff: handoff);
    }
  });

  void listen(Future<void> Function(String) onTrayAction) {
    transport.listen((method, args) async {
      if (method == 'launchHandoff' &&
          args is List &&
          args.every((v) => v is String)) {
        _arguments.add(args.cast<String>());
      } else if (method == 'trayAction' &&
          (args == 'toggle_connection' ||
              args == 'toggle_system_proxy' ||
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
    if (_quitting != null) return false;
    var approved = false;
    try {
      await pauseProxyForElevation?.call(true);
      if (_quitting != null) return false;
      approved = await transport.relaunchElevated();
      if (approved) await quitApplication();
      return approved;
    } finally {
      if (!approved && _quitting == null) {
        await pauseProxyForElevation?.call(false);
      }
    }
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
    transport.listen(null);
    unawaited(_arguments.close());
  }
}
