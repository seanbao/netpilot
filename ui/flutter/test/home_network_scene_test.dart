import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_adapters.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as wire;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/home_live_connections.dart';
import 'package:netpilot/home/live_stall_hint.dart';
import 'package:netpilot/home/home_session_routing_wins.dart';
import 'package:netpilot/home/home_network_scene.dart';

final _version = CoreStateVersionView(lineage: 's1:${'a' * 32}', generation: 2);
final _owner = RuntimeEvidenceOwner(
  profileId: 'current',
  session: TunnelSessionCursorView(
    opaqueId: 'a' * 64,
    generation: 1,
    revision: 1,
    updatedAt: 1,
  ),
  artifact: TunnelArtifactIdentityView(
    configSha256: 'a' * 64,
    sourceStateVersion: _version,
    smartRouting: true,
  ),
);
final _producer = 'rm1:${'b' * 32}';
const _second = 1000000000;

RuntimeObservationView _connection(
  String id, {
  String host = 'example.test',
  String destination = '192.0.2.10:443',
  String network = 'tcp',
  String outbound = 'Office',
  List<String> chain = const ['Gateway', 'Office'],
  int revision = 1,
  int producerGeneration = 1,
  bool suspect = false,
  int? downloadBytes,
  bool probe = false,
  int at = 1004,
  bool closed = false,
  String reason = '',
}) =>
    RuntimeObservationView(
      id: id,
      profileId: _owner.profileId,
      state: closed ? 'closed' : 'active',
      network: network,
      host: host,
      destination: destination,
      rule: 'MATCH',
      outbound: outbound,
      outboundType: outbound == 'DIRECT' ? 'direct' : 'proxy',
      chain: chain,
      uploadBytes: 8,
      downloadBytes: downloadBytes ?? (suspect ? 0 : 32),
      createdAt: 1000,
      observedAt: at,
      closedAt: closed ? at : 0,
      suspect: suspect,
      reason: reason,
      provenance: RuntimeEvidenceProvenanceView(
        profileId: _owner.profileId,
        tunnelSession: TunnelSessionCursorView(
          opaqueId: _owner.session.opaqueId,
          generation: 1,
          revision: revision,
          updatedAt: _owner.session.updatedAt,
        ),
        tunnelArtifact: _owner.artifact,
        producerOpaqueId: probe ? 'mp1:${'b' * 32}' : _producer,
        producerGeneration: producerGeneration,
        producerKind: probe ? 'manual_probe' : 'connection_monitor',
      ),
    );

RuntimeConfigView _snapshot(List<RuntimeObservationView> rows) =>
    RuntimeConfigView(
      profileId: _owner.profileId,
      stateVersion: _version,
      runtimePolicy: RuntimePolicyView.fromJson(const {}),
      availablePaths: const [],
      ruleOverlays: const [],
      decisionCache: const [],
      observations: rows,
      observationTotal: rows.length,
      metricSamples: const [],
      metricSampleTotal: 0,
    );

wire.RuntimeObservation _wireTransfer({
  bool wrongTransferOwner = false,
  bool missingWindow = false,
}) {
  const download = [0, 256000, 512000, 576000, 640000];
  return wire.RuntimeObservation(
    id: 'measured-connection',
    profileId: _owner.profileId,
    state: 'active',
    network: 'tcp',
    host: 'download.example.test',
    destination: '192.0.2.10:443',
    outbound: 'DIRECT',
    outboundType: 'direct',
    chain: const ['DIRECT'],
    uploadBytes: Int64(400),
    downloadBytes: Int64(download.last),
    createdUnixSeconds: Int64(1000),
    observedUnixSeconds: Int64(1004),
    provenance: wire.RuntimeEvidenceProvenance(
      profileId: _owner.profileId,
      tunnelSession: wire.TunnelSessionCursor(
        ref: wire.TunnelSessionRef(
          opaqueId: _owner.session.opaqueId,
          generation: Int64.ONE,
        ),
        revision: Int64.ONE,
        updatedUnixMs: Int64.ONE,
      ),
      tunnelArtifact: wire.TunnelArtifactIdentity(
        configSha256: _owner.artifact.configSha256,
        sourceStateVersion: common.StateVersion(
          lineage: _version.lineage,
          generation: Int64(_version.generation),
        ),
        smartRouting: true,
      ),
      producer: wire.RuntimeEvidenceProducerRef(
        opaqueId: _producer,
        generation: Int64.ONE,
        kind: wire.RuntimeEvidenceProducerKind
            .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
      ),
    ),
    transfer: wire.RuntimeTransferObservation(
      nativeOwnerEpoch:
          wrongTransferOwner ? 'rm1:${'c' * 32}:1' : '$_producer:1',
      attemptId: '${'d' * 32}:1',
      windows: [
        for (var i = 0; i < 4; i++)
          wire.RuntimeTransferWindow(
            sequence: Int64(i + 1 + (missingWindow && i > 1 ? 1 : 0)),
            startedUnixNs: Int64((1000 + i) * _second),
            observedUnixNs: Int64((1001 + i) * _second),
            elapsedNs: Int64(i < 2 ? _second : 2 * _second),
            uploadStartBytes: Int64(i * 100),
            uploadEndBytes: Int64((i + 1) * 100),
            downloadStartBytes: Int64(download[i]),
            downloadEndBytes: Int64(download[i + 1]),
          ),
      ],
    ),
  );
}

void main() {
  test(
      'slowdown requires an absolute low rate and sustained demand for a stall',
      () {
    bool warned(int lateRate, bool demand) {
      final raw = _wireTransfer();
      var down = 0, up = 0;
      for (var i = 0; i < 4; i++) {
        final w = raw.transfer.windows[i];
        w.elapsedNs = Int64(_second);
        w.downloadStartBytes = Int64(down);
        w.uploadStartBytes = Int64(up);
        down += i < 2 ? 10 * 1024 * 1024 : lateRate;
        if (i < 2 || demand) up += 100;
        w.downloadEndBytes = Int64(down);
        w.uploadEndBytes = Int64(up);
      }
      raw
        ..downloadBytes = Int64(down)
        ..uploadBytes = Int64(up);
      return HomeNetworkScene.build(
              owner: _owner,
              snapshot: _snapshot([controlV1RuntimeObservationView(raw)]))
          .connections
          .single
          .transfer!
          .recentDownloadRateDropped;
    }

    expect(warned(2 * 1024 * 1024, true), isFalse);
    expect(warned(0, true), isTrue);
    expect(warned(128, true), isTrue);
    expect(warned(0, false), isFalse);
  });

  test('an active stalled connection clears attention on its first response',
      () {
    HomeNetworkScene sample(List<int> bytes) => HomeNetworkScene.build(
        owner: _owner,
        snapshot: _snapshot([
          for (final down in bytes)
            _connection('stall', suspect: true, downloadBytes: down)
        ]));
    expect(sample([0]).unresolvedSuspects, hasLength(1));
    for (final bytes in [
      [1],
      [0, 1],
      [1, 0]
    ]) {
      final recovered = sample(bytes);
      expect(recovered.connections.single.quality,
          HomeNetworkConnectionQuality.twoWay);
      expect(recovered.unresolvedSuspects, isEmpty);
    }
  });

  test(
      'only a newer two-way observation on the same target and route resolves live attention',
      () {
    final stall = _connection('stall', suspect: true, at: 1007);
    for (final (success, clears) in [
      (_connection('old', at: 1006), false),
      (_connection('tie', at: 1007), false),
      (_connection('elsewhere', at: 1009, chain: ['Other', 'Office']), false),
      (_connection('recovered', at: 1008), true)
    ]) {
      final scene = HomeNetworkScene.build(
          owner: _owner, snapshot: _snapshot([stall, success]));
      expect(scene.unresolvedSuspects.isEmpty, clears);
      expect(scene.connections.first.observation.suspect, isTrue);
    }
  });

  test(
      'reroute peaks use measured winning flows and exclude fast original and trial transfers',
      () {
    RuntimeObservationView row(String id, wire.RuntimeRouteSource source,
        wire.RuntimeRouteChangeReason reason, int factor) {
      final raw = _wireTransfer()
        ..id = id
        ..routeSource = source
        ..routeDecision = wire.RuntimeRouteDecision(
            originalAdapter: 'Original', reason: reason);
      for (final w in raw.transfer.windows) {
        w.downloadStartBytes *= Int64(factor);
        w.downloadEndBytes *= Int64(factor);
      }
      raw.downloadBytes *= Int64(factor);
      return controlV1RuntimeObservationView(raw);
    }

    const np = wire.RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_NETPILOT;
    const fallback =
        wire.RuntimeRouteChangeReason.RUNTIME_ROUTE_CHANGE_REASON_FALLBACK;
    final scene = HomeNetworkScene.build(
        owner: _owner,
        snapshot: _snapshot([
          row('win', np, fallback, 1),
          row(
              'trial',
              np,
              wire.RuntimeRouteChangeReason.RUNTIME_ROUTE_CHANGE_REASON_TRIAL,
              8),
          row('original', wire.RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_YAML,
              fallback, 12)
        ]));
    final wins = HomeSessionRoutingWins()..observe(scene, '$_producer:1');
    expect(
        (wins.reroutes, wins.trials, wins.peakDownloadBps), (1, 1, 256000 * 8));
  });

  testWidgets(
      'stall hints rate-limit by target and globally, fade at four seconds and pass taps through',
      (tester) async {
    final hints = LiveStallHintController();
    var taps = 0;
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: Scaffold(
                body: LiveStallHintOverlay(
                    hints: hints,
                    child: GestureDetector(
                        behavior: HitTestBehavior.opaque,
                        onTap: () => taps++))))));
    void observe(String host, int at, {bool recorded = false}) {
      final row = _connection('flow-$host',
          host: host,
          suspect: true,
          closed: recorded,
          at: at,
          reason: recorded
              ? 'zero_download_stall_fallback_recorded'
              : 'active_without_downstream_traffic');
      hints.observe(
          HomeNetworkScene.build(owner: _owner, snapshot: _snapshot([row])),
          '$_producer:1',
          at * 1000);
    }

    observe('one.test', 1006);
    await tester.pump();
    await tester.pump(LiveStallHintController.fade);
    expect(
        find.text(LiveStallHint.unresponsive.message(false)), findsOneWidget);
    await tester.tapAt(const Offset(100, 20));
    expect(taps, 1);
    await tester.pump(const Duration(milliseconds: 3640));
    expect(hints.fading, isTrue);
    await tester.pump(LiveStallHintController.fade);
    await tester.pump();
    expect(find.text(LiveStallHint.unresponsive.message(false)), findsNothing);
    observe('two.test', 1015);
    expect(hints.value, isNull);
    observe('one.test', 1017);
    expect(hints.value, isNull);
    observe('two.test', 1017, recorded: true);
    expect(hints.value, LiveStallHint.recordedFallback);
    hints.hide();
    observe('one.test', 1066);
    expect(hints.value, LiveStallHint.unresponsive);
    await tester.pumpWidget(const SizedBox.shrink());
    hints.dispose();
  });

  test('only the latest owned transfer window can supply a fresh packet', () {
    int? sample(wire.RuntimeObservation raw, int nowMs) {
      final row = controlV1RuntimeObservationView(raw);
      return HomeNetworkScene.build(snapshot: _snapshot([row]), owner: _owner)
          .connections
          .single
          .transfer
          ?.packetSampleAt(nowMs);
    }

    final raw = _wireTransfer();
    expect(sample(raw, 1004000), 1004 * _second);
    expect(sample(raw, 1016001), isNull);
    expect(sample(raw, 1003999), isNull);
    expect(sample(_wireTransfer(wrongTransferOwner: true), 1004000), isNull);
    final window = raw.transfer.windows.last;
    window.uploadEndBytes = window.uploadStartBytes;
    window.downloadEndBytes = window.downloadStartBytes;
    expect(sample(raw, 1004000), isNull);
  });

  test('connection keys are stable and preserve producer and exact row ID', () {
    const unusual = '1:"]\\京';
    final rows = [
      _connection(unusual),
      _connection(unusual, producerGeneration: 2),
      _connection('2:$unusual'),
      _connection(unusual),
    ];
    Set<String> keys(List<RuntimeObservationView> rows) =>
        HomeNetworkScene.build(snapshot: _snapshot(rows), owner: _owner)
            .connections
            .map((line) => line.id)
            .toSet();
    final ids = keys(rows);
    expect(ids, hasLength(3));
    expect(keys(rows.reversed.toList()), ids);
  });

  test('the scene separates configured inventory, observed hops and targets',
      () {
    final profile = ProfileView.fromJson({
      'id': _owner.profileId,
      'nodes': [
        {'display_name': 'Gateway', 'type': 'ss'},
        {'display_name': 'Idle', 'type': 'vmess'},
      ],
      'proxy_groups': [
        {'name': 'Office', 'type': 'select'},
      ],
    });
    final scene = HomeNetworkScene.build(
      owner: _owner,
      profile: profile,
      snapshot: _snapshot([
        _connection('proxy'),
        _connection('group-only', chain: []),
        _connection('direct',
            host: '',
            destination: '[2001:db8::1]:8443',
            network: 'udp',
            outbound: 'DIRECT',
            chain: const ['DIRECT'],
            suspect: true),
        _connection('provider', chain: const ['Provider leaf', 'Office']),
        _connection('wrong-cursor', revision: 2),
        _connection('probe', probe: true),
      ]),
    );
    final connections = {
      for (final row in scene.connections) row.observation.id: row
    };
    expect(connections.keys, ['proxy', 'group-only', 'direct', 'provider']);
    expect(connections['proxy']!.hops, ['Office', 'Gateway']);
    expect(connections['proxy']!.exitNodeId, 'proxy:Gateway');
    expect(connections['group-only']!.exitNodeId, isNull);
    expect(connections['direct']!.direct, isTrue);
    expect(connections['direct']!.exitNodeId, isNull);
    expect(connections['direct']!.target.value, '2001:db8::1');
    expect(connections['direct']!.target.port, 8443);
    expect(connections['direct']!.quality,
        HomeNetworkConnectionQuality.needsAttention);
    expect(connections['provider']!.exitNodeId, 'observedExit:Provider leaf');
    expect(scene.connectionsForNode('group:Office'), hasLength(3));
    expect(scene.connectionsForNode('proxy:Idle'), isEmpty);
    expect(HomeNetworkScene.build(profile: profile).nodes, hasLength(3));
  });

  test('native adapter windows produce a time-weighted average and recent dip',
      () {
    final row = controlV1RuntimeObservationView(_wireTransfer());
    final scene =
        HomeNetworkScene.build(snapshot: _snapshot([row]), owner: _owner);
    final transfer = scene.connections.single.transfer!;
    expect(transfer.averageDownloadBytesPerSecond, closeTo(640000 / 6, .001));
    expect(transfer.peakDownloadBytesPerSecond, 256000);
    expect(transfer.windowCount, 4);
    expect(transfer.recentDownloadRateDropped, isTrue);
  });

  testWidgets('live evidence exposes measured download rate and slowdown',
      (tester) async {
    final row = controlV1RuntimeObservationView(_wireTransfer());
    final scene =
        HomeNetworkScene.build(snapshot: _snapshot([row]), owner: _owner);
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(393, 873);
    addTearDown(tester.view.reset);
    var browsed = 0;
    HomeNetworkConnection? inspected;
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: SingleChildScrollView(
            padding: const EdgeInsets.all(10),
            child: HomeLiveConnections(
              scene: scene,
              sessionTraffic: null,
              onInspectNode: (_) {},
              onInspectLine: (line) => inspected = line,
              onBrowseNodes: () {},
              onBrowseLines: () => browsed++,
              onOpenMap: () {},
            ),
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();
    expect(find.text('1 connection needs attention'), findsOneWidget);
    await tester.tap(find.text('1 connection needs attention'));
    expect(inspected?.target, scene.connections.single.target);
    expect(find.text('Live paths'), findsOneWidget);
    final all = find.text('View all');
    await tester.ensureVisible(all);
    await tester.pumpAndSettle();
    expect(all.hitTestable(), findsOneWidget);
    expect(tester.getCenter(all).dy,
        closeTo(tester.getCenter(find.text('Live connection evidence')).dy, 1));
    await tester.tap(all);
    expect(browsed, 1);
    await tester.ensureVisible(find.text('Filter now'));
    await tester.tap(find.text('Filter now'));
    await tester.pumpAndSettle();
    final rate = find.text('↓ 853.3 Kbps');
    expect(rate, findsOneWidget);
    expect(tester.widget<Text>(rate).style?.fontFamily, 'monospace');
    expect(find.text('Download slowed'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  test(
      'different producer or gapped native windows leave transfer rates unavailable',
      () {
    for (final row in [
      _wireTransfer(wrongTransferOwner: true),
      _wireTransfer(missingWindow: true),
    ]) {
      final view = controlV1RuntimeObservationView(row);
      final scene =
          HomeNetworkScene.build(snapshot: _snapshot([view]), owner: _owner);
      expect(scene.connections.single.transfer, isNull);
      expect(scene.connections.single.quality,
          HomeNetworkConnectionQuality.twoWay);
    }
  });
}
