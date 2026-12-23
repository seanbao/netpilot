import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/desktop_control_v1_transport.dart';
import 'package:netpilot/bridge/desktop_daemon_supervisor.dart';
import 'package:netpilot/bridge/factory.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as wire;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/daily_use_models.dart'
    show SubscriptionQuotaClientPort;
import 'package:netpilot/bridge/live_connection_telemetry.dart';
import 'package:netpilot/diagnostics/runtime_session_scope.dart';
import 'package:netpilot/diagnostics/diagnostic_findings.dart';
import 'package:netpilot/diagnostics/diagnostic_report.dart';
import 'package:netpilot/diagnostics/diagnostic_export_policy.dart';

const _yaml = '''
mode: rule
proxy-groups:
  - name: Choice
    type: select
    proxies: [DIRECT, REJECT]
rules:
  - MATCH,Choice
''';

Future<Directory> _daemonTestDirectory(String prefix) async {
  if (!Platform.isLinux) return Directory.systemTemp.createTemp(prefix);
  // The daemon rejects group-writable ancestors even under a permissive umask.
  final result = await Process.run(
      'mktemp', ['-d', '--', '${Directory.systemTemp.path}/${prefix}XXXXXXXX']);
  if (result.exitCode != 0) throw StateError(result.stderr.toString());
  return Directory(result.stdout.toString().trimRight());
}

void main() {
  test(
      'desktop snapshots validate optional counters and measure same-owner deltas',
      () {
    DesktopProxySnapshot decode(Map<String, Object?> fields,
            {int ms = 1000, DesktopProxySnapshot? previous}) =>
        DesktopProxySnapshot.decode(
            utf8.encode(jsonEncode({
              'type': 'snapshot',
              'status': {},
              'system_proxy_active': false,
              'owner_epoch': 'current',
              ...fields
            })),
            previous: previous,
            capturedMs: ms);
    final legacy = decode({});
    expect(legacy.telemetry.observationReports, isNull);
    DesktopProxySnapshot monitor(Map<String, Object?> values) => decode({
          'status': {
            'runtime': {'monitor': values}
          }
        });
    expect(monitor({}).telemetry.observationReports, 0);
    expect(monitor({'observation_reports': '27'}).telemetry.observationReports,
        27);
    expect(
        monitor({'observation_reports': 28}).telemetry.observationReports, 28);
    for (final invalid in [-1, '-2', 2.3, true, '0x20', '1.5', ' ']) {
      expect(() => monitor({'observation_reports': invalid}),
          throwsFormatException);
    }
    expect(legacy.tunEnabled, isFalse);
    final desired = decode({'tun_enabled': true, 'tun_active': false});
    expect(desired.tunEnabled, isTrue);
    expect(desired.tunActive, isFalse);
    expect(legacy.connectionCount, isNull);
    expect(legacy.connections, isEmpty);
    final row = {'id': 'tracker', 'upload_bytes': 12, 'download_bytes': 30};
    final fields = {
      'upload_bytes': 100,
      'download_bytes': 500,
      'connections': [row],
      'connection_count': 129,
    };
    final first = decode(fields);
    final next = decode({
      ...fields,
      'upload_bytes': 400,
      'download_bytes': 1250,
      'connections': [
        {...row, 'download_bytes': 50}
      ]
    }, previous: first, ms: 2500);
    expect(next.connectionCount, 129);
    expect(next.connections['tracker'], (upload: 12, download: 50));
    expect(
        next.telemetry.throughput, (upBytesPerSec: 200, downBytesPerSec: 500));
    expect(next.telemetry.movingConnections, {'tracker'});
    expect(
        decode(fields, previous: next, ms: 3500).telemetry.throughput, isNull);
    final switched =
        decode({...fields, 'owner_epoch': 'next'}, previous: first, ms: 2000);
    expect(switched.telemetry.throughput, isNull);
    expect(switched.telemetry.movingConnections, isEmpty);
    for (final invalid in <Map<String, Object?>>[
      {'tun_enabled': 'true'},
      {'connection_count': -1},
      {'connection_count': '1'},
      {'connection_count': null},
      {'connections': null},
      {'connections': {}},
      {
        'connections': [null]
      },
      {
        'connections': [row, row]
      },
      {
        'connections': [row],
        'connection_count': 0
      },
      for (final value in [
        {'id': ''},
        {'upload_bytes': -1},
        {'download_bytes': 3.5}
      ])
        {
          'connections': [
            {...row, ...value}
          ]
        },
    ]) {
      expect(() => decode(invalid), throwsFormatException);
    }
  });

  test('frames survive fragmented headers, bodies and coalesced frames',
      () async {
    final chunks = [
      [0],
      [0, 0, 2, 1],
      [2, 0, 0, 0, 1, 3]
    ].map(Uint8List.fromList);
    expect(await desktopIpcFrames(Stream.fromIterable(chunks)).toList(), [
      [1, 2],
      [3]
    ]);
    for (final bytes in [
      [0, 0, 0, 0],
      [0, 32, 0, 1],
      [0],
      [0, 0, 0, 2, 1]
    ]) {
      await expectLater(
          desktopIpcFrames(Stream.value(Uint8List.fromList(bytes)))
              .drain<void>(),
          throwsFormatException);
    }
  });

  test('rejects off-loopback endpoints and malformed session proof', () async {
    final dir = await Directory.systemTemp.createTemp('np6b-');
    addTearDown(() => dir.delete(recursive: true));
    final token = File('${dir.path}/session.token');
    await token.writeAsString('bad\n');
    for (final address in ['192.0.2.1:1234', '127.0.0.1:0', '127.0.0.1:1234']) {
      await expectLater(
          DesktopDaemonReady.parse(jsonEncode({
            'version': 1,
            'transport': 'tcp',
            'address': address,
            'token_file': token.path,
            'data_dir': dir.path,
          })),
          throwsFormatException);
    }
  });

  if (Platform.isLinux || Platform.isWindows) {
    late Directory build;
    late String daemon;
    setUpAll(() async {
      build = await Directory.systemTemp.createTemp('np6b-build-');
      final override = Platform.environment['NETPILOT_DESKTOPD_BIN'];
      daemon = override ??
          '${build.path}/netpilot-desktopd${Platform.isWindows ? '.exe' : ''}';
      if (override == null) {
        final output = await Process.run(
            'go',
            [
              'build',
              '-buildvcs=false',
              '-o',
              daemon,
              './cmd/netpilot-desktopd'
            ],
            workingDirectory: '../..');
        expect(output.exitCode, 0, reason: output.stderr.toString());
      }
    });
    tearDownAll(() => build.delete(recursive: true));

    test('authenticated TUN toggle round trips the stopped preference',
        () async {
      final dir = await _daemonTestDirectory('np-tun-');
      final supervisor = DesktopDaemonSupervisor(
          executable: daemon,
          useTcp: true,
          dataDirectory: '${dir.path}/data',
          runtimeDirectory: '${dir.path}/run',
          environment: {'XDG_CONFIG_HOME': dir.path, 'LOCALAPPDATA': dir.path});
      final transport = DesktopControlV1Transport(supervisor);
      addTearDown(() async {
        await transport.dispose();
        await dir.delete(recursive: true);
      });
      final ready = await supervisor.ready;
      await transport.setTunEnabled(false);
      if (ready.tunReadiness == DesktopTunReadiness.ready) {
        await transport.setTunEnabled(true);
        final event = await transport.events.first;
        expect(event.tunEnabled, isTrue);
        expect(event.tunActive, isFalse);
      } else {
        await expectLater(
            transport.setTunEnabled(true), throwsA(isA<DesktopTunException>()));
        expect((await transport.events.first).tunEnabled, isFalse);
      }
    });

    if (Platform.isLinux) {
      test(
          'permission guidance follows the ready child and rejects a retargeted launcher',
          () async {
        final dir = await _daemonTestDirectory("np-owner's bundle-");
        final binary = await File(daemon).copy('${dir.path}/netpilot-desktopd');
        final launcher = await Link('${dir.path}/launcher').create(binary.path);
        final supervisor = DesktopDaemonSupervisor(
            executable: launcher.path,
            dataDirectory: '${dir.path}/data',
            runtimeDirectory: '${dir.path}/run');
        addTearDown(() async {
          await supervisor.dispose();
          await dir.delete(recursive: true);
        });
        expect(supervisor.verifiedDaemonPath, isNull);
        await supervisor.ready;
        expect(
            supervisor.verifiedDaemonPath, binary.resolveSymbolicLinksSync());
        await launcher.update('/bin/true');
        expect(supervisor.verifiedDaemonPath, isNull);
        await supervisor.dispose();
        expect(supervisor.verifiedDaemonPath, isNull);
      });

      test('login IPC persists the GUI entry and rejects a replacement symlink',
          () async {
        final dir = await _daemonTestDirectory('np-login-');
        final supervisor = DesktopDaemonSupervisor(
            executable: daemon,
            dataDirectory: '${dir.path}/data',
            runtimeDirectory: '${dir.path}/run',
            environment: {'XDG_CONFIG_HOME': '${dir.path}/config'});
        final transport = DesktopControlV1Transport(supervisor);
        addTearDown(() async {
          await transport.dispose();
          await dir.delete(recursive: true);
        });
        final entry =
            File('${dir.path}/config/autostart/app.netpilot.NetPilot.desktop');
        expect(await transport.readLaunchAtLogin(), false);
        expect(await entry.parent.exists(), false);
        expect(await transport.setLaunchAtLogin(true), true);
        expect(await entry.readAsString(),
            contains('X-GNOME-Autostart-enabled=true'));
        expect(await transport.readLaunchAtLogin(), true);
        expect(await transport.setLaunchAtLogin(false), false);
        expect(await entry.exists(), false);
        final outside = File('${dir.path}/outside');
        await outside.writeAsString('unchanged');
        await Link(entry.path).create(outside.path);
        await expectLater(transport.readLaunchAtLogin(), throwsStateError);
        await expectLater(transport.setLaunchAtLogin(true), throwsStateError);
        await expectLater(transport.setLaunchAtLogin(false), throwsStateError);
        expect(await outside.readAsString(), 'unchanged');
      });
    }

    test('closing the GUI during restart backoff leaves the daemon stopped',
        () async {
      final dir = await _daemonTestDirectory('np6d-close-');
      final supervisor = DesktopDaemonSupervisor(
          executable: daemon,
          dataDirectory: '${dir.path}/data',
          runtimeDirectory: '${dir.path}/run',
          environment: {'XDG_CONFIG_HOME': dir.path, 'LOCALAPPDATA': dir.path});
      addTearDown(() async {
        await supervisor.dispose();
        await dir.delete(recursive: true);
      });
      await supervisor.ready;
      final interrupted = supervisor.interruptions.first;
      expect(
          Process.killPid(
              supervisor.processId!,
              Platform.isWindows
                  ? ProcessSignal.sigterm
                  : ProcessSignal.sigkill),
          true);
      expect(
          (await interrupted.timeout(const Duration(seconds: 5))).attempt, 1);
      expect(await supervisor.dispose(), false);
      expect(supervisor.processId, isNull);
      await expectLater(supervisor.ready, throwsStateError);
    });

    test(
        'daemon crash reconnects control and events twice, then waits for a user retry',
        () async {
      final dir = await _daemonTestDirectory('np6d-');
      final supervisor = DesktopDaemonSupervisor(
          executable: daemon,
          useTcp: true,
          dataDirectory: '${dir.path}/data',
          runtimeDirectory: '${dir.path}/run',
          environment: {
            'XDG_CONFIG_HOME': '${dir.path}/config',
            'LOCALAPPDATA': dir.path
          });
      final transport = DesktopControlV1Transport(supervisor);
      final bridge = createNetPilotBridge(
          hostBinding: transport.hostBinding,
          tunnelAuthorityChanges: transport.tunnelAuthorityChanges);
      var snapshot = Completer<DesktopProxySnapshot>();
      final subscription = transport.events.listen((event) {
        if (!snapshot.isCompleted) snapshot.complete(event);
      }, onError: (Object _) {});
      addTearDown(() async {
        await subscription.cancel();
        await transport.dispose();
        await dir.delete(recursive: true);
      });
      const timeout = Duration(seconds: 8);
      await snapshot.future.timeout(timeout);
      final profile =
          await bridge.saveProfile(_yaml, sourceName: 'recovery.yaml');
      await bridge.activateProfile(profile.profileId);
      final started = await bridge.startTunnel(
          profileId: profile.profileId, smartRouting: false);
      expect(started.runtime.ingressActive, true);
      var ready = await supervisor.ready;
      for (var attempt = 1; attempt <= 3; attempt++) {
        final previousPid = supervisor.processId!;
        final token = await File(ready.tokenFile!).readAsString();
        final interrupted = supervisor.interruptions.first;
        expect(
            Process.killPid(
                previousPid,
                Platform.isWindows
                    ? ProcessSignal.sigterm
                    : ProcessSignal.sigkill),
            true);
        final issue = await interrupted.timeout(timeout);
        expect(issue.attempt, attempt.clamp(1, 2));
        expect(issue.exhausted, attempt == 3);
        snapshot = Completer();
        if (issue.exhausted) {
          for (var i = 0; i < 3; i++) {
            await expectLater(supervisor.ready, throwsA(same(issue)));
          }
          await Future<void>.delayed(const Duration(milliseconds: 1200));
          expect(supervisor.processId, isNull);
          expect(transport.latestSnapshot, isNull);
          await transport.retryService();
        }
        // Wait for unsolicited events first: reads must not be what restarts the child.
        expect((await snapshot.future.timeout(timeout)).mixedProxy, isNull);
        ready = await supervisor.ready;
        expect(supervisor.processId, isNot(previousPid));
        expect(await File(ready.tokenFile!).readAsString(), isNot(token));
        expect((await bridge.tunnelStatus()).lifecycle.state,
            TunnelLifecycleStateView.stopped);
      }
      expect(
          (await bridge.startTunnel(
                  profileId: profile.profileId, smartRouting: false))
              .runtime
              .ingressActive,
          true);
      await transport.dispose();
      expect(await supervisor.dispose(), true);
      expect(supervisor.processId, isNull);
    });

    for (final tcp in [if (Platform.isLinux) false, true]) {
      test(
          'real desktop bridge over ${tcp ? 'authenticated TCP' : 'Unix'} imports, switches, stops and quits',
          () async {
        final dir = await _daemonTestDirectory('np6b-');
        final supervisor = DesktopDaemonSupervisor(
          executable: daemon,
          dataDirectory: '${dir.path}/data',
          runtimeDirectory: '${dir.path}/run',
          useTcp: tcp,
          environment: {
            'XDG_STATE_HOME': dir.path,
            'XDG_DATA_HOME': dir.path,
            'LOCALAPPDATA': dir.path
          },
        );
        final transport = DesktopControlV1Transport(supervisor);
        addTearDown(() async {
          await transport.dispose();
          await dir.delete(recursive: true);
        });
        final bridge = createNetPilotBridge(
            hostBinding: transport.hostBinding,
            tunnelAuthorityChanges: transport.tunnelAuthorityChanges);
        expect(bridge.dailyUse, isNotNull);
        expect(bridge.localDrafts, isNull);
        expect(bridge.targetOperationIntentClient, isNotNull);
        expect(
            (await bridge.targetOperationIntentClient!.read()).intent, isNull);
        expect(bridge.supportsPathProbes, isTrue);
        final ready = await supervisor.ready;
        expect(ready.transport, tcp ? 'tcp' : 'unix');
        final ipc = ready.tokenFile ?? ready.address;
        expect(await FileSystemEntity.type(ipc),
            isNot(FileSystemEntityType.notFound));
        if (tcp) {
          expect(await File(ipc).length(), 65);
          final wrong = await Socket.connect(InternetAddress.loopbackIPv4,
              int.parse(ready.address.split(':').last));
          wrong.add(ascii.encode('${'0' * 64}\n'));
          await wrong.flush();
          expect(
              await wrong.isEmpty.timeout(const Duration(seconds: 3)), isTrue);
          wrong.destroy();
        }
        final events = StreamIterator(transport.events);
        addTearDown(events.cancel);
        Future<DesktopProxySnapshot> nextSnapshot(
            {required bool running}) async {
          while (await events.moveNext()) {
            final snapshot = events.current;
            if ((snapshot.mixedProxy != null) == running) return snapshot;
          }
          throw StateError('Daemon closed the event channel prematurely');
        }

        final stopped = await nextSnapshot(running: false)
            .timeout(const Duration(seconds: 5));
        expect(stopped.systemProxyActive, isFalse);
        expect(stopped.tunActive, isFalse);
        expect(stopped.tunReadiness, ready.tunReadiness);
        final inspections = bridge.runtimeInspections!;
        expect(bridge.androidInspections, isNull);
        final large = {'network_only': true, 'padding': 'x' * 5000};
        expect(await transport.exchangeInspection('S', large), {'network': ''});
        await expectLater(
            transport.exchangeInspection('S', {'padding': 'x' * 32768}),
            throwsFormatException);
        await expectLater(
            transport.exchangeInspection('L', large), throwsFormatException);
        expect(
            (await inspections.setLanProxySharing(true)).status?.reason, 'off');
        expect((await inspections.readLanProxyStatus()).status?.enabled, false);
        expect((await inspections.setLanProxySharing(true)).status?.reason,
            'vpn_inactive');
        final initial =
            await Future.wait([bridge.tunnelStatus(), bridge.tunnelStatus()]);
        expect(
            initial.every(
                (s) => s.lifecycle.state == TunnelLifecycleStateView.stopped),
            isTrue);
        expect((await bridge.hostDiagnostics()).app?.applicationId,
            'netpilot-desktopd');
        expect(
            (await bridge.importProfile(_yaml, sourceName: 'choice.yaml'))
                .proxyGroups
                .single
                .name,
            'Choice');
        final saved =
            await bridge.saveProfile(_yaml, sourceName: 'choice.yaml');
        await bridge.activateProfile(saved.profileId);
        final configAtStart = await bridge.runtimeConfig(saved.profileId);
        final policy = configAtStart.routingPolicy!.policySha256;
        expect(policy, isNotEmpty);
        final started = await bridge.startTunnel(
            profileId: saved.profileId,
            smartRouting: false,
            expectedRoutingPolicySha256: policy);
        expect(started.lifecycle.state, TunnelLifecycleStateView.running);
        expect(started.runtime.ingressActive, isTrue);
        expect(diagnosticState(started, null, desktopHost: true),
            'running_data_plane_unverified');
        expect(
            (await nextSnapshot(running: true)
                    .timeout(const Duration(seconds: 5)))
                .mixedProxy,
            startsWith('127.0.0.1:'));
        final origin = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
        final held = Completer<HttpResponse>();
        final serving = origin.listen((request) {
          if (request.uri.path == '/wait') {
            held.complete(request.response);
            return;
          }
          request.response.statusCode = HttpStatus.noContent;
          unawaited(request.response.close());
        });
        addTearDown(() async {
          await origin.close(force: true);
          await serving.cancel();
        });
        final owner = currentRuntimeEvidenceOwner(
            profileId: saved.profileId, tunnelStatus: started)!;
        expect(owner.artifact.routingPolicySha256, policy);
        expect(TunnelArtifactIdentityView.fromJson(owner.artifact.toJson()),
            owner.artifact);
        final legacy = owner.artifact.toJson()..remove('routing_policy_sha256');
        expect(
            TunnelArtifactIdentityView.fromJson(legacy), isNot(owner.artifact));
        expect(TunnelArtifactIdentityView.fromJson(legacy).toJson(), legacy);
        for (final invalid in ['malformed', policy.substring(7), 1, null]) {
          expect(
              () => TunnelArtifactIdentityView.fromJson(
                  {...legacy, 'routing_policy_sha256': invalid}),
              throwsFormatException);
        }
        final live =
            await bridge.readLiveSelectorGroups(profileId: saved.profileId);
        final measured = await inspections.probeSelectorGroup(
            owner: owner,
            groupName: 'Choice',
            group: live.groups['Choice']!,
            ownerEpoch: live.ownerEpoch,
            proxyRevision: live.proxyRevision,
            url: 'http://127.0.0.1:${origin.port}/test',
            timeoutMs: 1000,
            expected: '204');
        expect(measured!.delays['DIRECT'], greaterThanOrEqualTo(0));
        expect(measured.delays['REJECT'], isNull);
        expect(measured.network, await inspections.readSelectorProbeNetwork());
        final source = 'sha256:${'a' * 64}';
        expect(await inspections.readSubscriptionQuota(saved.profileId, source),
            isNull);
        await (bridge.dailyUse! as SubscriptionQuotaClientPort)
            .clearQuota(saved.profileId, source);

        final localPort =
            desktopLoopbackPort(transport.latestSnapshot!.mixedProxy!)!;
        final conn =
            await Socket.connect(InternetAddress.loopbackIPv4, localPort);
        final stream = StreamIterator(conn);
        try {
          conn.write(
              'CONNECT 127.0.0.1:${origin.port} HTTP/1.1\r\nHost: 127.0.0.1:${origin.port}\r\n\r\n');
          await conn.flush();
          expect(await stream.moveNext().timeout(const Duration(seconds: 3)),
              true);
          expect(ascii.decode(stream.current), contains('200'));
          conn.write(
              'HEAD /test HTTP/1.1\r\nHost: 127.0.0.1:${origin.port}\r\n\r\n');
          await conn.flush();
          expect(await stream.moveNext().timeout(const Duration(seconds: 3)),
              isTrue);
          String? tracker;
          for (var i = 0; tracker == null && i < 40; i++) {
            await Future<void>.delayed(const Duration(milliseconds: 100));
            final config = await bridge.runtimeConfig(saved.profileId);
            tracker = config.observations
                .where((row) =>
                    row.active && row.destination.endsWith(':${origin.port}'))
                .firstOrNull
                ?.id;
          }
          final batch = await bridge.runtimeObservationSnapshot(owner,
              minimumStateVersion: configAtStart.stateVersion);
          expect(
              batch.observations
                  .any((e) => e.id == tracker && e.provenance?.owner == owner),
              isTrue);
          expect(
              (await bridge.tunnelStatus()).runtime.monitor?.reportFailures, 0);
          expect(tracker, isNotNull);
          await transport.events
              .firstWhere((event) =>
                  event.owner == live.ownerEpoch &&
                  event.connections.containsKey(tracker))
              .timeout(const Duration(seconds: 5));
          expect(
              await inspections.readLiveConnectionTelemetry('stale'), isNull);
          final sample =
              (await inspections.readLiveConnectionTelemetry(live.ownerEpoch))!;
          expect(sample.activeCount, greaterThan(0));
          expect(sample.connections[tracker]!.upload, greaterThan(0));
          expect(sample.connections[tracker]!.download, greaterThan(0));
          expect(await inspections.closeAllConnections('stale'),
              LiveConnectionsCloseResult.error);
          expect(await inspections.closeConnection(owner, 'stale', tracker!),
              LiveConnectionCloseResult.failed);
          expect(
              await inspections.closeConnection(
                  owner, live.ownerEpoch, tracker),
              LiveConnectionCloseResult.closed);
          expect(
              await inspections.closeConnection(
                  owner, live.ownerEpoch, tracker),
              LiveConnectionCloseResult.alreadyClosed);
          expect(await inspections.closeAllConnections(live.ownerEpoch),
              LiveConnectionsCloseResult.closed);
        } finally {
          conn.destroy();
          await stream.cancel();
        }
        final probe = await bridge.probePaths(saved.profileId,
            url: 'http://127.0.0.1:${origin.port}/test',
            expected: '204',
            timeoutMs: 1000,
            maxPaths: 1);
        expect(probe.results.single.ok, isTrue);
        expect(probe.samplesRecorded, isTrue);
        final slowRequest = wire.RequestEnvelope(
            protocolVersion: netPilotProtocolVersion,
            schemaFingerprint: netPilotSchemaFingerprint,
            requestId: 'desktop-timeout',
            deadlineUnixMs:
                Int64(DateTime.now().millisecondsSinceEpoch + 10000),
            execute: wire.ExecuteRequest(
                probePaths: reads.ProbePathsRequest(
                    profileId: saved.profileId,
                    url: 'http://127.0.0.1:${origin.port}/wait',
                    maxPaths: 1,
                    timeoutMs: 5000,
                    recordSamples: false)));
        final expired = expectLater(
            transport.exchange(
                slowRequest.writeToBuffer(), const Duration(seconds: 1)),
            throwsA(isA<TimeoutException>()));
        final response = await held.future.timeout(const Duration(seconds: 3));
        await expired;
        response.statusCode = 204;
        await response.close();
        // The next exchange opens a fresh control stream while the old read settles.
        final platform =
            Platform.isWindows ? TargetPlatform.windows : TargetPlatform.linux;
        final report = buildDiagnosticReport(DiagnosticReportInput(
          renderContext: DiagnosticReportRenderContextV1(
              strings: AppStrings(AppLanguage.en, desktopPlatform: platform),
              languageTag: 'en',
              evidenceLevel: DiagnosticExportEvidenceLevel.summary,
              runtimeObservationExportLimit: 2,
              runtimeMetricSampleExportLimit: 2,
              generatedAtUnixMs: DateTime.now().millisecondsSinceEpoch),
          status: await bridge.tunnelStatus(),
          hostDiagnostics: await bridge.hostDiagnostics(),
          profile: null,
          runtimeConfig: await bridge.runtimeConfig(saved.profileId),
          pathProbeResult: probe,
          smartRouting: false,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          notificationPermission: null,
        ));
        expect(report, contains('desktop_platform=${platform.name}'));
        expect(report, contains('desktop_ingress_active=true'));
        expect(report, isNot(contains('\ntun_active=')));
        expect(report, contains('desktop_native_owner_confirmed=true'));
        expect(
            report, isNot(contains('section_android_runtime_evidence_level')));
        expect((await bridge.updateUiLanguage('en')).language, 'en');
        Future<String?> selection() async =>
            (await bridge.readLiveSelectorGroups(profileId: saved.profileId))
                .groups['Choice']
                ?.now;
        expect(await selection(), 'DIRECT');
        final config = await bridge.runtimeConfig(saved.profileId);
        await bridge.setSelectorGroupSelection(saved.profileId,
            expectedConfigurationRevision: config.configurationRevision,
            expectedControlRevision: config.selectorOverrides.controlRevision,
            action: const SelectorGroupSelectionAction.select(
                groupName: 'Choice', memberName: 'REJECT'),
            closeExistingConnections: false);
        expect(await selection(), 'REJECT');
        expect((await bridge.stopTunnel()).lifecycle.state,
            TunnelLifecycleStateView.stopped);
        await nextSnapshot(running: false).timeout(const Duration(seconds: 5));
        await transport.dispose();
        expect(await supervisor.dispose(), isTrue,
            reason: 'Q must exit the daemon before the stdin/kill fallback');
        expect(await FileSystemEntity.type(ipc), FileSystemEntityType.notFound);
        await expectLater(
            transport.exchange(Uint8List(1), const Duration(seconds: 1)),
            throwsStateError);
      });
    }
  }
}
