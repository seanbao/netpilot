import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'control_v1_transport.dart'
    show
        DesktopWindowTransport,
        WindowsLaunchPolicy,
        DesktopProtectedInstallRequired;

String selectWindowsDaemon(WindowsLaunchPolicy policy,
    {required bool privilegedTun, required String Function() ordinaryLookup}) {
  if (!policy.isElevated && !privilegedTun) return ordinaryLookup();
  if (!policy.isTrustedInstallPath || policy.daemonPath.isEmpty) {
    throw const DesktopProtectedInstallRequired();
  }
  return policy.daemonPath;
}

const packagedLinuxDaemon = '/opt/netpilot/netpilot-desktopd';
const _linuxTunLauncher = '/opt/netpilot/netpilot-tun-launch';

String packagedLinuxLaunchPath(
    String Function() readStatus, bool Function(String) exists) {
  if (exists(_linuxTunLauncher)) {
    try {
      final uid = RegExp(r'^Uid:[ \t]+([1-9][0-9]*)[ \t]', multiLine: true)
          .firstMatch(readStatus())
          ?.group(1);
      if (uid != null && exists('/var/lib/netpilot/tun-authorized-uids/$uid')) {
        return _linuxTunLauncher;
      }
    } on FileSystemException {
      // The ordinary daemon remains available if procfs is inaccessible.
    }
  }
  return packagedLinuxDaemon;
}

String? verifiedLinuxDaemonPath(String launchPath, String running) {
  if (launchPath == _linuxTunLauncher) {
    return running == packagedLinuxDaemon ? running : null;
  }
  if (!running.startsWith('/') ||
      !running.endsWith('/netpilot-desktopd') ||
      RegExp(r'[\x00-\x1f\x7f-\x9f\u2028\u2029\u202a-\u202e\u2066-\u2069]')
          .hasMatch(running) ||
      File(launchPath).resolveSymbolicLinksSync() != running) {
    return null;
  }
  return running;
}

int? desktopLoopbackPort(String address) {
  final match = RegExp(r'^127\.0\.0\.1:([0-9]{1,5})$').firstMatch(address);
  if (match == null) return null;
  final port = int.parse(match.group(1)!);
  return port >= 1 && port <= 65535 ? port : null;
}

enum DesktopTunReadiness {
  ready,
  requiresElevation,
  deviceUnavailable,
  driverUnavailable,
  unsupportedPlatform,
  unknown;

  static DesktopTunReadiness fromRecord(Map<Object?, Object?> record) =>
      switch ((record['tun_available'], record['tun_reason'])) {
        (true, 'ready') => ready,
        (false, 'requires_elevation') => requiresElevation,
        (false, 'device_unavailable') => deviceUnavailable,
        (false, 'driver_unavailable') => driverUnavailable,
        (false, 'unsupported_platform') => unsupportedPlatform,
        _ => unknown,
      };
}

/// The single version-one record printed by our child, before any IPC.
final class DesktopDaemonReady {
  DesktopDaemonReady._(this.transport, this.address, this.dataDirectory,
      this.tunReadiness, this.tokenFile, this._host, this._port, this._proof);

  final String transport;
  final String address;
  final String dataDirectory;
  final DesktopTunReadiness tunReadiness;
  final String? tokenFile;
  final InternetAddress _host;
  final int _port;
  final Uint8List? _proof;

  static Future<DesktopDaemonReady> parse(String line) async {
    final json = jsonDecode(line);
    if (json is! Map<String, dynamic> ||
        json['version'] != 1 ||
        json['address'] is! String ||
        json['data_dir'] is! String) {
      throw const FormatException('Invalid desktop daemon ready record');
    }
    final address = json['address'] as String;
    final data = json['data_dir'] as String;
    final tun = DesktopTunReadiness.fromRecord(json);
    if (!Directory(data).isAbsolute) {
      throw const FormatException(
          'Expected an absolute desktop data directory');
    }
    if (json['transport'] == 'unix' &&
        Platform.isLinux &&
        address.startsWith('/') &&
        json['token_file'] == null) {
      return DesktopDaemonReady._('unix', address, data, tun, null,
          InternetAddress(address, type: InternetAddressType.unix), 0, null);
    }
    final port = desktopLoopbackPort(address);
    final path = json['token_file'];
    if (json['transport'] != 'tcp' ||
        port == null ||
        path is! String ||
        !File(path).isAbsolute) {
      throw const FormatException('Invalid desktop IPC endpoint');
    }
    if (await FileSystemEntity.type(path, followLinks: false) !=
        FileSystemEntityType.file) {
      throw const FormatException('Expected a regular desktop session token');
    }
    final token = await File(path).open();
    try {
      final proof = await token.read(66);
      if (proof.length != 65 ||
          proof.last != 10 ||
          !RegExp(r'^[0-9a-f]{64}$')
              .hasMatch(ascii.decode(proof.sublist(0, 64)))) {
        throw const FormatException('Invalid desktop session token');
      }
      return DesktopDaemonReady._('tcp', address, data, tun, path,
          InternetAddress.loopbackIPv4, port, proof);
    } finally {
      await token.close();
    }
  }

  Future<Socket> _connect(String channel) async {
    const timeout = Duration(seconds: 3);
    final socket = await Socket.connect(_host, _port, timeout: timeout);
    try {
      if (_proof != null) socket.add(_proof);
      socket.add(ascii.encode(channel));
      await socket.flush().timeout(timeout);
      return socket;
    } catch (_) {
      socket.destroy();
      rethrow;
    }
  }
}

final class DesktopDaemonInterruption implements Exception {
  const DesktopDaemonInterruption(this.attempt, this.exhausted, this.reason);
  final int attempt;
  final bool exhausted;
  final Object reason;

  @override
  String toString() => exhausted
      ? 'Desktop service stopped. Retry the service. ($reason)'
      : 'Restarting desktop service (attempt $attempt).';
}

final class DesktopDaemonSupervisor {
  DesktopDaemonSupervisor({
    this.executable,
    this.dataDirectory,
    this.runtimeDirectory,
    this.useTcp = false,
    this.systemProxy = false,
    this.privilegedTun = false,
    this.resumeSession = false,
    this.environment = const {},
    this.startupTimeout = const Duration(seconds: 15),
  });

  final String? executable;
  final String? dataDirectory;
  final String? runtimeDirectory;
  final bool useTcp;
  final bool systemProxy;
  final bool privilegedTun;
  final bool resumeSession;
  bool _sessionResumed = false;
  final Map<String, String> environment;
  final Duration startupTimeout;
  Future<DesktopDaemonReady>? _starting;
  Future<bool>? _closing;
  final _proxyRestored = Completer<void>();
  Future<void> get proxyRestored => _proxyRestored.future;
  Process? _child;
  String? _launchPath;
  DesktopDaemonReady? _endpoint;
  static const _restartLimit = 2;
  int _restarts = 0;
  DesktopDaemonInterruption? _interruption;
  final _interruptions =
      StreamController<DesktopDaemonInterruption>.broadcast();

  int? get processId => _child?.pid;
  String? get verifiedDaemonPath {
    final pid = _child?.pid;
    final launchPath = _launchPath;
    if (!Platform.isLinux ||
        pid == null ||
        launchPath == null ||
        _endpoint == null ||
        _closing != null) {
      return null;
    }
    try {
      // procfs identifies the executable of this ready child, including when
      // the launch path was a symlink or the binary has since been replaced.
      return verifiedLinuxDaemonPath(
          launchPath, Link('/proc/$pid/exe').targetSync());
    } on FileSystemException {
      return null;
    }
  }

  DesktopDaemonInterruption? get interruption => _interruption;
  Stream<DesktopDaemonInterruption> get interruptions => _interruptions.stream;

  String _locateOrdinaryExecutable() {
    final override = environment['NETPILOT_DESKTOPD_BIN'] ??
        Platform.environment['NETPILOT_DESKTOPD_BIN'];
    if (override != null && override.isNotEmpty) {
      return File(override).absolute.path;
    }
    if (Platform.isLinux &&
        Platform.resolvedExecutable == '/opt/netpilot/netpilot') {
      return packagedLinuxLaunchPath(
          () => File('/proc/self/status').readAsStringSync(),
          (path) => File(path).existsSync());
    }
    final os = Platform.operatingSystem;
    final name =
        Platform.isWindows ? 'netpilot-desktopd.exe' : 'netpilot-desktopd';
    final sibling = File.fromUri(
        File(Platform.resolvedExecutable).parent.uri.resolve(name));
    if (sibling.existsSync()) return sibling.path;
    // flutter run / flutter test from a source checkout.
    for (var dir = Directory.current.absolute;; dir = dir.parent) {
      if (File.fromUri(dir.uri.resolve('cmd/netpilot-desktopd/main.go'))
          .existsSync()) {
        final dev = File.fromUri(dir.uri.resolve('bin/desktop/$os/$name'));
        if (dev.existsSync()) return dev.path;
        break;
      }
      if (dir.parent.path == dir.path) break;
    }
    throw StateError(
        'Missing $name beside the Flutter executable. Build desktop-daemon-$os or set NETPILOT_DESKTOPD_BIN.');
  }

  Future<DesktopDaemonReady> get ready {
    if (_closing != null) {
      return Future.error(StateError('Desktop daemon is closing'));
    }
    return _starting ??= Future.microtask(() => _startWithRecovery(null));
  }

  // Only an explicit user retry opens a new restart budget. Polling status or
  // attaching another event subscriber shares the same attempt and outcome.
  Future<DesktopDaemonReady> retry() {
    if (_interruption?.exhausted == true && _closing == null) {
      _restarts = 0;
      _starting = null;
      _interruption = null;
    }
    return ready;
  }

  Future<DesktopDaemonReady> _startWithRecovery(Object? reason) async {
    while (_closing == null) {
      if (reason != null) {
        final exhausted = _restarts >= _restartLimit;
        if (!exhausted) _restarts++;
        final issue = DesktopDaemonInterruption(_restarts, exhausted, reason);
        _interruption = issue;
        _interruptions.add(issue);
        if (exhausted) throw issue;
        await Future<void>.delayed(Duration(milliseconds: 350 * _restarts));
        if (_closing != null) break;
      }
      try {
        return await _start();
      } on DesktopProtectedInstallRequired catch (error) {
        final issue = DesktopDaemonInterruption(_restarts, true, error);
        _interruption = issue;
        _interruptions.add(issue);
        throw issue;
      } catch (error) {
        reason = error;
      }
    }
    throw StateError('Desktop daemon is closing');
  }

  Future<DesktopDaemonReady> _start() async {
    Process? child;
    final diagnostics = BytesBuilder();
    try {
      // The daemon creates and locks its own private per-user XDG/LocalAppData
      // directories, including Windows DACLs. Never pre-create them from Dart.
      String ordinaryLookup() => executable ?? _locateOrdinaryExecutable();
      final policy = Platform.isWindows
          ? await const DesktopWindowTransport(name: 'netpilot/desktop-window')
              .windowsLaunchPolicy()
          : null;
      final path = policy == null
          ? ordinaryLookup()
          : selectWindowsDaemon(policy,
              privilegedTun: privilegedTun || resumeSession,
              ordinaryLookup: ordinaryLookup);
      final protected = policy != null &&
          (policy.isElevated || privilegedTun || resumeSession);
      final childEnvironment = protected
          ? ({...Platform.environment, ...environment}..removeWhere(
              (key, _) => key.toUpperCase() == 'NETPILOT_DESKTOPD_BIN'))
          : environment;
      child = await Process.start(
          path,
          [
            '--print-ready-json',
            '--exit-on-stdin-close',
            '--adopt-routing-policy',
            '--gui-executable',
            Platform.resolvedExecutable,
            if (dataDirectory != null) ...['--data-dir', dataDirectory!],
            if (runtimeDirectory != null) ...[
              '--runtime-dir',
              runtimeDirectory!
            ],
            if (useTcp) ...['--listen', '127.0.0.1:0'],
            if (systemProxy) '--system-proxy',
            if (resumeSession && !_sessionResumed) '--resume-session',
          ],
          environment: childEnvironment,
          includeParentEnvironment: !protected);
      _child = child;
      _launchPath = path;
      final line = Completer<String>();
      final pending = BytesBuilder();
      final stderrDone = child.stderr.listen((bytes) {
        if (!line.isCompleted && diagnostics.length < 2048) {
          diagnostics.add(bytes.take(2048 - diagnostics.length).toList());
        }
      }).asFuture<void>();
      child.stdout.listen((bytes) {
        if (line.isCompleted) return;
        final lf = bytes.indexOf(10);
        final count = lf < 0 ? bytes.length : lf;
        if (pending.length + count > 16 * 1024) {
          line.completeError(
              const FormatException('Desktop ready record exceeded 16 KiB'));
          return;
        }
        pending.add(bytes.sublist(0, count));
        if (lf >= 0) {
          line.complete(Future.sync(() => utf8.decode(pending.takeBytes())));
        }
      }, onError: (Object e) {
        if (!line.isCompleted) line.completeError(e);
      }, onDone: () async {
        if (line.isCompleted) return;
        await stderrDone;
        if (!line.isCompleted) {
          line.completeError(
              StateError('Daemon closed stdout before readiness'));
        }
      });
      final endpoint = await line.future
          .then(DesktopDaemonReady.parse)
          .timeout(startupTimeout);
      _sessionResumed = true;
      _endpoint = endpoint;
      _interruption = null;
      final running = child;
      unawaited(running.exitCode.then((code) {
        if (identical(_child, running)) {
          _child = null;
          _endpoint = null;
          if (_closing == null) {
            final next = _startWithRecovery('netpilot-desktopd exited ($code)');
            _starting = next;
            // An exit can arrive while there are no pending client requests.
            next.ignore();
          }
        }
      }));
      return endpoint;
    } on DesktopProtectedInstallRequired {
      rethrow;
    } catch (error) {
      if (child != null) await _terminate(child);
      _child = null;
      _endpoint = null;
      final detail =
          utf8.decode(diagnostics.takeBytes(), allowMalformed: true).trim();
      throw StateError(
          'Could not start netpilot-desktopd: $error${detail.isEmpty ? '' : '\n$detail'}');
    }
  }

  Future<Socket> connect(String channel) async {
    if (!const {'C', 'E', 'P', 'T', 'A', 'H', 'S', 'K', 'U', 'L', 'W'}
        .contains(channel)) {
      throw ArgumentError.value(channel);
    }
    final endpoint = await ready;
    final socket = await endpoint._connect(channel);
    if (_closing == null && identical(_endpoint, endpoint)) return socket;
    socket.destroy();
    throw StateError('Desktop daemon closed while connecting');
  }

  /// Returns true when the child exits successfully via the IPC quit channel.
  Future<bool> dispose() => _closing ??= _shutdown().whenComplete(() {
        unawaited(_interruptions.close());
      });

  Future<bool> _shutdown() async {
    final starting = _starting;
    if (starting == null) return false;
    try {
      await starting;
    } catch (_) {
      return false; // Startup already reaped the child.
    }
    final child = _child;
    if (child == null) return false;
    Socket? quit;
    try {
      quit = await _endpoint!._connect('Q');
      quit.listen((bytes) {
        if (bytes.length == 1 &&
            bytes.first == 1 &&
            !_proxyRestored.isCompleted) {
          _proxyRestored.complete();
        }
      }, onError: (Object _) {});
      final code = await child.exitCode.timeout(const Duration(seconds: 5));
      return code == 0;
    } on TimeoutException {
      await _terminate(child);
    } on SocketException {
      await _terminate(child);
    } finally {
      quit?.destroy();
      await child.stdin.close();
    }
    return false;
  }

  static Future<void> _terminate(Process child) async {
    // EOF also requests graceful cleanup on Windows, where kill is forceful.
    await child.stdin.close();
    try {
      await child.exitCode.timeout(const Duration(seconds: 2));
    } on TimeoutException {
      child.kill();
      try {
        await child.exitCode.timeout(const Duration(seconds: 3));
      } on TimeoutException {
        child.kill(ProcessSignal.sigkill);
        await child.exitCode.timeout(const Duration(seconds: 3));
      }
    }
  }
}
