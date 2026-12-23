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
  String rule = 'MATCH',
  int created = 1000,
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
      rule: rule,
      outbound: outbound,
      outboundType: outbound == 'DIRECT' ? 'direct' : 'proxy',
      chain: chain,
      uploadBytes: 8,
      downloadBytes: downloadBytes ?? (suspect ? 0 : 32),
      createdAt: created,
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

const _sustained = 'sustained_without_downstream_traffic';
const _fallback = 'zero_download_stall_fallback_recorded';

RuntimeObservationView _wait(String id, int at,
        {String host = 'example.test', String reason = _sustained}) =>
    _connection(id,
        host: host,
        created: at - 7,
        at: at,
        closed: true,
        suspect: true,
        reason: reason);

HomeNetworkScene _scene(List<RuntimeObservationView> rows, int now) =>
    HomeNetworkScene.build(
        owner: _owner, snapshot: _snapshot(rows), nowSeconds: now);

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
    bool warned(int lateRate, bool demand, {bool burst = false}) {
      final raw = _wireTransfer();
      var down = 0, up = 0;
      for (var i = 0; i < 4; i++) {
        final w = raw.transfer.windows[i];
        w.elapsedNs = Int64(_second);
        w.downloadStartBytes = Int64(down);
        w.uploadStartBytes = Int64(up);
        down += i < 2 ? (burst && i == 1 ? 0 : 10 * 1024 * 1024) : lateRate;
        if (i < 2 || demand) up += 100;
        w.downloadEndBytes = Int64(down);
        w.uploadEndBytes = Int64(up);
      }
      raw
        ..downloadBytes = Int64(down)
        ..uploadBytes = Int64(up);
      return HomeNetworkScene.build(
              owner: _owner,
              nowSeconds: 1004,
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
    expect(warned(8192, false), isFalse);
    expect(warned(8192, true, burst: true), isFalse);
  });

  test('the live map ages only terminal observations, keeping history intact',
      () {
    final scene = _scene([
      _wait('media', 1000, host: 'media.test'),
      _connection('issue',
          host: 'issue.test',
          closed: true,
          at: 1000,
          suspect: true,
          reason: 'timeout'),
      _connection('old-active',
          host: 'active.test',
          at: 1000,
          outbound: 'DIRECT',
          chain: const ['DIRECT']),
      _connection('success',
          host: 'media.test',
          closed: true,
          at: 1020,
          outbound: 'DIRECT',
          chain: const ['DIRECT']),
    ], 1120);
    expect(scene.unresolvedSuspects, hasLength(1));
    final boundary = scene.recentAt(1120);
    expect(boundary.connections, hasLength(4));
    expect(boundary.nextAttentionExpiry, 1121);
    final current = scene.recentAt(1121);
    expect(current.connections.map((line) => line.observation.id),
        ['old-active', 'success']);
    expect(current.nodes, isEmpty);
    expect(current.unresolvedSuspects, isEmpty);
    expect(current.nextAttentionExpiry, 1141);
    final quiet = scene.recentAt(2000);
    expect(quiet.connections.single.observation.id, 'old-active');
    expect(quiet.nextAttentionExpiry, isNull);
    expect(scene.connections, hasLength(4));
    expect(scene.nodes, isNotEmpty);
    expect(scene.unresolvedSuspects, hasLength(1));
  });

  test(
      'a single no-reply signal remains neutral and a late reply clears it even on close',
      () {
    HomeNetworkScene sample(List<int> bytes) => HomeNetworkScene.build(
        owner: _owner,
        snapshot: _snapshot([
          for (final down in bytes)
            _connection('stall',
                suspect: true,
                downloadBytes: down,
                reason: 'active_without_downstream_traffic',
                closed: down > 0)
        ]));
    expect(sample([0]).unresolvedSuspects, isEmpty);
    expect(sample([0]).connections.single.quality,
        HomeNetworkConnectionQuality.unconfirmed);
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

  test('only a sequential pair on the exact path promotes the newest close',
      () {
    final first = _wait('one', 1008);
    final second = _wait('two', 1017);
    for (final rows in [
      [first, second],
      [second, first]
    ]) {
      final scene = _scene(rows, 1018);
      final issue =
          scene.connections.singleWhere((l) => l.observation.id == 'two');
      expect(scene.unresolvedSuspects, {issue.id});
      expect(issue.quality, HomeNetworkConnectionQuality.needsAttention);
      expect(scene.nextAttentionExpiry, 1068);
      expect(_scene(rows, 1068).unresolvedSuspects, isEmpty);
      expect(_scene(rows, 1016).unresolvedSuspects, isEmpty);
    }
    for (final other in [
      _wait('two', 1017),
      _wait('one', 1013),
      _wait('one', 1010),
      _wait('one', 1008, reason: 'closed without downstream traffic'),
      _wait('one', 1008, reason: 'closed_without_downstream_traffic'),
      _wait('one', 1008, reason: ''),
      _wait('one', 1008, host: 'other.test'),
      _connection('one', suspect: true, at: 1008, reason: _sustained),
      _connection('one',
          suspect: true,
          at: 1008,
          closed: true,
          reason: _sustained,
          destination: '192.0.2.10:80'),
      _connection('one',
          suspect: true,
          at: 1008,
          closed: true,
          reason: _sustained,
          network: 'udp'),
      _connection('one',
          suspect: true,
          at: 1008,
          closed: true,
          reason: _sustained,
          rule: 'DOMAIN,example.test'),
      _connection('one',
          suspect: true,
          at: 1008,
          closed: true,
          reason: _sustained,
          chain: ['Other', 'Office']),
      _connection('one',
          suspect: true,
          at: 1008,
          closed: true,
          reason: _sustained,
          producerGeneration: 2),
    ]) {
      expect(_scene([other, second], 1018).unresolvedSuspects, isEmpty,
          reason: other.reason);
    }
    for (final at in [1008, 1012, 1017, 1018]) {
      expect(
          _scene([first, second, _connection('ok', at: at)], 1019)
              .unresolvedSuspects,
          isEmpty);
    }
    expect(
        _scene([
          first,
          second,
          _connection('ok', at: 1019, destination: '192.0.2.10:80')
        ], 1019)
            .unresolvedSuspects,
        hasLength(1));
  });

  test('active and close snapshots of one attempt never count as two retries',
      () {
    final scene = _scene([
      _connection('one', at: 1008, suspect: true, reason: _sustained),
      _wait('one', 1017),
      _wait('one', 1017),
    ], 1018);
    expect(scene.connections, hasLength(1));
    expect(scene.unresolvedSuspects, isEmpty);
  });

  test('all known no-reply reasons recover without masking a separate error',
      () {
    for (final reason in [
      _sustained,
      _fallback,
      'active_without_downstream_traffic',
      'closed without downstream traffic',
      'closed_without_downstream_traffic'
    ]) {
      final recovered = _scene([
        _wait('a', 1008),
        _connection('b',
            created: 1010,
            at: 1017,
            suspect: true,
            reason: reason,
            closed: true,
            downloadBytes: 3600)
      ], 1017);
      expect(recovered.connections.last.quality,
          HomeNetworkConnectionQuality.twoWay);
      expect(recovered.unresolvedSuspects, isEmpty);
    }
    final failure = _scene([
      _connection('b',
          at: 1017,
          suspect: true,
          reason: 'connection reset',
          closed: true,
          downloadBytes: 3600)
    ], 1017);
    expect(failure.unresolvedSuspects, hasLength(1));
  });

  test(
      'only a newer two-way observation on the same target and route resolves live attention',
      () {
    final stall = _connection('stall',
        suspect: true, at: 1007, reason: 'connection reset');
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

  test('wire setup comparison carries neither a TLS time nor a past gap', () {
    final raw = _wireTransfer()
      ..routeSource = wire.RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_YAML
      ..routeDecision = wire.RuntimeRouteDecision(
          originalAdapter: 'Original',
          selectionBasis: wire
              .RuntimeRouteSelectionBasis.RUNTIME_ROUTE_SELECTION_BASIS_RANKED,
          candidateCount: 3,
          directCandidate: true,
          selectionDetail: wire
              .RuntimeSelectionDetail.RUNTIME_SELECTION_DETAIL_TCP_CONNECT_RACE,
          tlsRaceSkip: wire.RuntimeTLSRaceSkip.RUNTIME_TLS_RACE_SKIP_NON_TLS);
    RuntimeRouteReview? read() => controlV1RuntimeObservationView(
            wire.RuntimeObservation.fromBuffer(raw.writeToBuffer()))
        .routeDecision
        ?.review;
    final parsed = read()!;
    expect(parsed.detail, RuntimeSelectionDetail.tcpConnectRace);
    expect(
        (parsed.serverHelloUs, parsed.priorDeliveryGapMs, parsed.directRaced),
        (0, 0, false));
    raw.routeDecision.clearTlsRaceSkip();
    expect(read()?.detail, isNull);
  });

  test('only a serial TCP record may explain a skipped handshake', () {
    final raw = _wireTransfer()
      ..routeSource = wire.RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_YAML
      ..routeDecision = wire.RuntimeRouteDecision(
          originalAdapter: 'Original',
          selectionBasis: wire.RuntimeRouteSelectionBasis
              .RUNTIME_ROUTE_SELECTION_BASIS_ORIGINAL,
          candidateCount: 3,
          directCandidate: true,
          tlsRaceSkip:
              wire.RuntimeTLSRaceSkip.RUNTIME_TLS_RACE_SKIP_MEASURED_LEAD);
    expect(
        controlV1RuntimeObservationView(raw).routeDecision?.review?.tlsRaceSkip,
        RuntimeTlsRaceSkip.measuredLead);
    raw.network = 'udp';
    expect(
        controlV1RuntimeObservationView(raw).routeDecision?.review?.tlsRaceSkip,
        isNull);
    raw.network = 'tcp';
    raw.routeDecision.clearTlsRaceSkip();
    expect(
        controlV1RuntimeObservationView(raw).routeDecision?.review?.tlsRaceSkip,
        isNull);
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
      'only repeated waits with recorded fallback show a fresh, throttled, non-blocking hint',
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
    void observe(String host, int at,
        {bool recorded = true,
        bool pair = true,
        int? now,
        int generation = 1}) {
      final rows = [
        if (pair) _wait('first-$host', at - 10, host: host),
        _wait('flow-$host', at,
            host: host, reason: recorded ? _fallback : _sustained),
      ];
      hints.observe(_scene(rows, now ?? at), '$_producer:$generation',
          (now ?? at) * 1000);
    }

    observe('one.test', 970, pair: false);
    observe('one.test', 980, recorded: false);
    observe('one.test', 990, now: 1002);
    observe('one.test', 1004, generation: 2);
    expect(hints.value, isNull);
    observe('one.test', 1006);
    await tester.pump();
    await tester.pump(LiveStallHintController.fade);
    final hint = find.text(LiveStallHint.recordedFallback.message(false));
    expect(hint, findsOneWidget);
    expect(tester.getRect(hint).top, greaterThan(144));
    await tester.tapAt(tester.getCenter(hint));
    expect(taps, 1);
    await tester.pump(const Duration(milliseconds: 3640));
    expect(hints.fading, isTrue);
    await tester.pump(LiveStallHintController.fade);
    await tester.pump();
    expect(hint, findsNothing);
    observe('two.test', 1015);
    expect(hints.value, isNull);
    observe('one.test', 1017);
    expect(hints.value, isNull);
    observe('two.test', 1017);
    expect(hints.value, LiveStallHint.recordedFallback);
    hints.observe(
        _scene([_connection('ok', at: 1018)], 1018), '$_producer:1', 1018000);
    expect(hints.value, isNull);
    observe('one.test', 1066);
    expect(hints.value, LiveStallHint.recordedFallback);
    await tester.pumpWidget(const SizedBox.shrink());
    hints.dispose();
  });

  test('a retry on a different route clears the hint, not the failed path', () {
    final hints = LiveStallHintController();
    addTearDown(hints.dispose);
    final failures = [
      _wait('first', 1002),
      _wait('repeated', 1012, reason: _fallback),
    ];
    void observe(List<RuntimeObservationView> rows, int at) {
      hints.observe(_scene(rows, at), '$_producer:1', at * 1000);
    }

    observe(failures, 1012);
    expect(hints.value, LiveStallHint.recordedFallback);
    observe([
      ...failures,
      _connection('other', host: 'other.test', created: 1012, at: 1013),
      _connection('port',
          destination: '192.0.2.10:80', created: 1012, at: 1013),
      _connection('unrelated', producerGeneration: 2, created: 1012, at: 1013),
    ], 1013);
    expect(hints.value, LiveStallHint.recordedFallback);
    final rows = [
      ...failures,
      _connection('retry',
          outbound: 'DIRECT', chain: ['DIRECT'], created: 1012, at: 1013),
    ];
    expect(_scene(rows, 1013).unresolvedSuspects, hasLength(1));
    observe(rows, 1013);
    expect(hints.value, isNull);
  });

  test('same-second recovery, resumed history and suppressed bursts stay quiet',
      () {
    final hints = LiveStallHintController();
    addTearDown(hints.dispose);
    List<RuntimeObservationView> attempts(String host, int at) => [
          _wait('a$host', at - 10, host: host),
          _wait('b$host', at, host: host, reason: _fallback),
        ];
    void observe(List<RuntimeObservationView> rows, int now) =>
        hints.observe(_scene(rows, now), '$_producer:1', now * 1000);
    observe([
      ...attempts('example.test', 1004),
      _connection('ok',
          created: 1003, at: 1004, outbound: 'DIRECT', chain: ['DIRECT'])
    ], 1004);
    expect(hints.value, isNull);
    hints.resume(1006001);
    observe(attempts('prior.test', 1006), 1007);
    expect(hints.value, isNull);
    observe(attempts('show.test', 1008), 1008);
    expect(hints.value, LiveStallHint.recordedFallback);
    hints.hide();
    observe(attempts('muted.test', 1016), 1016);
    observe(attempts('muted.test', 1016), 1019);
    expect(hints.value, isNull);
    observe(attempts('fresh.test', 1020), 1020);
    expect(hints.value, LiveStallHint.recordedFallback);
    hints.observe(
        _scene(attempts('fresh.test', 1020), 1020), '$_producer:2', 1020000);
    expect(hints.value, isNull);
  });

  test(
      'only an unresolved timeout with an actual backup record reaches the hint',
      () {
    final hints = LiveStallHintController();
    addTearDown(hints.dispose);
    for (final reason in [
      'http 403',
      'timeout',
      'connection refused',
      'canceled',
      'pre-connect candidate failed before winner',
      'tcp_response_timeout',
      'quic_initial_timeout',
      'unsupported_hello',
      _sustained
    ]) {
      hints.observe(
          _scene([_wait('a', 1004), _wait('b', 1014, reason: reason)], 1014),
          '$_producer:1',
          1014000);
      expect(hints.value, isNull, reason: reason);
    }
  });

  testWidgets('the hint respects text size, keyboard, height and dark colors',
      (tester) async {
    final hints = LiveStallHintController();
    addTearDown(hints.dispose);
    hints.observe(
        _scene([_wait('a', 1004), _wait('b', 1014, reason: _fallback)], 1014),
        '$_producer:1',
        1014000);
    final message = LiveStallHint.recordedFallback.message(true);
    Future<void> show(Size size, {double keyboard = 0}) async {
      await tester.binding.setSurfaceSize(size);
      await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: ThemeData.dark(),
            home: MediaQuery(
              data: MediaQueryData(
                  size: size,
                  textScaler: const TextScaler.linear(2),
                  viewInsets: EdgeInsets.only(bottom: keyboard)),
              child:
                  LiveStallHintOverlay(hints: hints, child: const Scaffold()),
            )),
      ));
      await tester.pump();
    }

    addTearDown(() => tester.binding.setSurfaceSize(null));
    await show(const Size(320, 620));
    expect(find.text(message), findsOneWidget);
    expect(tester.takeException(), isNull);
    await show(const Size(320, 620), keyboard: 240);
    expect(find.text(message), findsNothing);
    await show(const Size(650, 240));
    expect(find.text(message), findsNothing);
    await show(const Size(850, 560));
    expect(find.text(message), findsOneWidget);
    expect(tester.takeException(), isNull);
    await tester.pump(const Duration(seconds: 4));
    expect(hints.value, isNull);
    await tester.pumpWidget(const SizedBox.shrink());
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
        HomeNetworkConnectionQuality.unconfirmed);
    expect(connections['provider']!.exitNodeId, 'observedExit:Provider leaf');
    expect(scene.connectionsForNode('group:Office'), hasLength(3));
    expect(scene.connectionsForNode('proxy:Idle'), isEmpty);
    expect(HomeNetworkScene.build(profile: profile).nodes, hasLength(3));
  });

  test('native adapter windows produce a time-weighted average and recent dip',
      () {
    final row = controlV1RuntimeObservationView(_wireTransfer());
    final scene = _scene([row], 1004);
    final transfer = scene.connections.single.transfer!;
    expect(transfer.averageDownloadBytesPerSecond, closeTo(640000 / 6, .001));
    expect(transfer.peakDownloadBytesPerSecond, 256000);
    expect(transfer.windowCount, 4);
    expect(transfer.recentDownloadRateDropped, isTrue);
    expect(scene.nextAttentionExpiry, 1016);
    expect(
        _scene([row], 1016)
            .connections
            .single
            .transfer!
            .recentDownloadRateDropped,
        isFalse);
    expect(
        _scene([row], 1003)
            .connections
            .single
            .transfer!
            .recentDownloadRateDropped,
        isFalse);
  });

  testWidgets('live evidence exposes measured download rate and slowdown',
      (tester) async {
    final row = controlV1RuntimeObservationView(_wireTransfer());
    final scene = _scene([row], 1004);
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
              onExpandSelection: (focus) async => focus,
            ),
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();
    expect(find.text('1 connection needs attention'), findsOneWidget);
    await tester.tap(find.text('1 connection needs attention'));
    expect(inspected?.target, scene.connections.single.target);
    expect(find.byKey(const Key('route-legend')), findsOneWidget);
    expect(find.byTooltip('Open full path map'), findsOneWidget);
    final all = find.text('View all');
    await tester.ensureVisible(all);
    await tester.pumpAndSettle();
    expect(all.hitTestable(), findsOneWidget);
    expect(tester.getCenter(all).dy,
        closeTo(tester.getCenter(find.text('Connection activity')).dy, 1));
    await tester.tap(all);
    expect(browsed, 1);
    await tester.ensureVisible(find.text('Show issues'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Show issues'));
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
