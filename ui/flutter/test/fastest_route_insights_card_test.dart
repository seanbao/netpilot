import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart'
    show RuntimeEnhancementTLSHelloRace;
import 'package:netpilot/bridge/models.dart' show CoreStateVersionView;
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/home/fastest_route_insights_card.dart';
import 'package:netpilot/home/ordinary_traffic_entry.dart';

import 'support/product_test_fonts.dart';

const _profile = 'profile-a';
const _owner = 'monitor-owner';
const _artifact = 'artifact-a';
const _network = 'network-a';
const _revision = 'revision-a';

pb.RuntimeEnhancementTargetCacheSource _source() =>
    pb.RuntimeEnhancementTargetCacheSource(
      recordSha256: 'record-a',
      scopeSha256: 'scope-a',
      configurationRevision: _revision,
      networkContextId: _network,
      publication: pb.RuntimeEnhancementTargetCachePublication(
          ownerEpoch: _owner, artifactSha256: _artifact),
    );

pb.ReadEnhancementGrantsResponse _grants() => pb.ReadEnhancementGrantsResponse(
      profileId: _profile,
      configurationRevision: _revision,
      slots: [
        pb.EnhancementGrantSlot(
          desiredState: 'active',
          scopeSha256: 'scope-a',
          record: pb.EnhancementGrantRecord(
            identitySha256: 'record-a',
            origin: 'explicit_review_confirm',
            source: pb.EnhancementGrantSource(
                profileId: _profile, configurationRevision: _revision),
          ),
        )
      ],
    );

pb.ReadRuntimeEnhancementTargetCacheResponse _observed(int now) {
  final at = Int64(now - 100);
  final until = Int64(now + 30000);
  final race = pb.RuntimeEnhancementTargetCacheEntry(
    id: 'race',
    source: _source(),
    validUntilUnixMs: until,
    target: pb.RuntimeTargetIdentity(
        kind: 'domain',
        value: 'tls.example',
        port: 443,
        protocol: 'tcp',
        family: 'any'),
    paths: [
      pb.RuntimeEnhancementTargetCachePathSummary(
        candidateIdentity: 'primary',
        path: pb.RuntimeTargetPath(type: 'direct'),
      )
    ],
    lastTlsHelloRace: RuntimeEnhancementTLSHelloRace(
      primaryCandidateIdentity: 'primary',
      secondaryCandidateIdentity: 'backup',
      winnerCandidateIdentity: 'primary',
      winnerAttemptId: 'race-winner',
      clientHelloToServerHelloUs: Int64(18300),
      observedAtUnixMs: at,
    ),
  );
  final learned = pb.RuntimeEnhancementTargetCacheEntry(
    id: 'learned',
    source: _source(),
    validUntilUnixMs: until,
    target: pb.RuntimeTargetIdentity(
        kind: 'domain',
        value: 'download.example',
        port: 443,
        protocol: 'tcp',
        family: 'any'),
    transfer: pb.RuntimeEnhancementTargetTransferEvidence(
      state: 'comparison_ready',
      createdAtUnixMs: Int64(now - 2000),
      validUntilUnixMs: until,
      comparisonIdentitySha256: 'comparison',
      current: pb.RuntimeEnhancementTargetTransferCurrent(
          sourceCurrent: true,
          permissionCurrent: true,
          receiptCustodyCurrent: true),
      paths: [
        pb.RuntimeEnhancementTargetTransferPathSummary(
          candidateIdentity: 'learned-exit',
          direction: 'proxy',
          lowerBytesPerSecond: Int64(5000000),
        )
      ],
      adoptions: [
        pb.RuntimeEnhancementTargetTransferAdoption(
          observedAtUnixMs: at,
          stage: 'transport_progress',
          candidateIdentity: 'learned-exit',
          adapterChain: ['Edge Japan', 'Gateway'],
          selection: pb.RuntimeEnhancementTargetSelectionFacts(
            rankBasis: 'target_transfer_preferred',
            actualAttemptLane: 'rank_selected',
            comparisonIdentitySha256: 'comparison',
            selectedCandidateIdentity: 'learned-exit',
          ),
        )
      ],
    ),
  );
  return pb.ReadRuntimeEnhancementTargetCacheResponse(
      profileId: _profile,
      snapshotUnixMs: Int64(now),
      entries: [race, learned]);
}

class _Observations extends Fake implements EnhancementGrantClientPort {
  _Observations({required this.hasObservations});

  final bool hasObservations;
  pb.ReadEnhancementGrantsResponse? desired;

  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async =>
      desired ?? _grants();

  EnhancementTargetCachePage recent() {
    final now = DateTime.now().millisecondsSinceEpoch;
    final facts = _observed(now);
    if (!hasObservations) facts.entries.clear();
    return EnhancementTargetCachePage(facts,
        target: null, limit: 16, receivedUnixMs: now);
  }
}

// The two production read ports use different signatures for `read`.
class _Cache extends Fake implements EnhancementTargetCacheClientPort {
  _Cache(this.observations);
  final _Observations observations;
  Future<EnhancementTargetCachePage>? pending;

  @override
  Future<EnhancementTargetCachePage> read(String profileId,
          {TargetIdentityView? target,
          int? limit,
          CoreStateVersionView? minimumStateVersion}) async =>
      pending ?? Future.value(observations.recent());
}

void main() {
  setUpAll(loadProductTestFonts);

  testWidgets('reset acts on the learned target once and confirms completion',
      (tester) async {
    final now = DateTime.now().millisecondsSinceEpoch;
    final observations = latestFastestRouteInsights(
      EnhancementTargetCachePage(_observed(now),
          target: null, limit: 16, receivedUnixMs: now),
      _grants(),
      owner: _owner,
      artifact: _artifact,
      network: _network,
      now: now,
    ).map((item) => item.observation).toList();
    final cleared = <TargetIdentityView>[];
    final receipt = Completer<bool>();
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          home: Scaffold(
              body: FastestRouteInsightsCard(
        observations: observations,
        onClearTargetMemory: (target) {
          cleared.add(target);
          return receipt.future;
        },
      ))),
    ));
    final reset = find.text('Reset memory');
    expect(reset, findsOneWidget);
    expect(tester.getSize(find.byType(TextButton)).height,
        greaterThanOrEqualTo(48));
    await tester.tap(reset);
    await tester.tap(reset);
    await tester.pump();
    expect(cleared.map((target) => target.value), ['download.example']);
    receipt.complete(true);
    await tester.pumpAndSettle();
    expect(reset, findsNothing);
    expect(find.text('Route memory reset'), findsOneWidget);
  });

  test('insights require the current source and a matching learned selection',
      () {
    const now = 100000;
    final response = _observed(now);
    final grants = _grants();
    List<FastestRouteObservationKind> kinds(
            {String owner = _owner, String network = _network, int at = now}) =>
        latestFastestRouteInsights(
          EnhancementTargetCachePage(response,
              target: null, limit: 16, receivedUnixMs: now),
          grants,
          owner: owner,
          artifact: _artifact,
          network: network,
          now: at,
        ).map((row) => row.observation.kind).toList();
    expect(kinds(), FastestRouteObservationKind.values);
    final race = response.entries.first;
    race.paths.add(race.paths.single.deepCopy()..level = 'tls_hello');
    expect(kinds(), FastestRouteObservationKind.values);
    race.paths.clear();
    expect(kinds(), FastestRouteObservationKind.values);
    expect(kinds(owner: 'old'), isEmpty);
    expect(kinds(network: 'old'), isEmpty);
    expect(kinds(at: now + 30000), isEmpty);
    final selected = response.entries.last.transfer.adoptions.single.selection;
    selected.rankBasis = 'highest_weighted_score';
    expect(kinds(), [FastestRouteObservationKind.tlsHello]);
    selected.rankBasis = 'target_transfer_preferred';
    selected.selectedCandidateIdentity = 'another-exit';
    expect(kinds(), [FastestRouteObservationKind.tlsHello]);
    grants.slots.single.desiredState = 'revoked';
    expect(kinds(), isEmpty);
  });

  testWidgets('grant revocation clears insights while the cache read is pending',
      (tester) async {
    final grants = _Observations(hasObservations: true);
    final cache = _Cache(grants);
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(home: Scaffold(body: OrdinaryTrafficEntry(
        client: grants,
        cache: cache,
        profileId: _profile,
        configurationRevision: _revision,
        connected: true,
        owner: _owner,
        artifact: _artifact,
        network: _network,
        onInspectTarget: (_) {},
        onOpen: () async {},
      ))),
    ));
    await tester.pumpAndSettle();
    final insights = find.byType(FastestRouteInsightsCard);
    expect(insights, findsOneWidget);

    final desired = _grants();
    final other = desired.slots.single.deepCopy()..record.identitySha256 = 'other';
    desired.slots.single.desiredState = 'revoked';
    desired.slots.add(other);
    grants.desired = desired;
    final response = Completer<EnhancementTargetCachePage>();
    cache.pending = response.future;
    await tester.pump(const Duration(seconds: 20));
    await tester.pump();
    expect(insights, findsNothing);
    response.complete(grants.recent());
    await tester.pumpAndSettle();
    expect(insights, findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'current cache wins appear in Home with exact destination actions ${language.name}',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(360, 640);
      addTearDown(tester.view.reset);
      final opened = <TargetIdentityView>[];
      Future<void> show(
          {required bool hasObservations, bool connected = true}) async {
        final observations = _Observations(hasObservations: hasObservations);
        await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            theme: NetPilotTheme.data(),
            builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context)
                    .copyWith(textScaler: const TextScaler.linear(1.3)),
                child: child!),
            home: Scaffold(
                body: ListView(padding: const EdgeInsets.all(16), children: [
              OrdinaryTrafficEntry(
                client: observations,
                cache: _Cache(observations),
                profileId: _profile,
                configurationRevision: _revision,
                connected: connected,
                owner: _owner,
                artifact: _artifact,
                network: _network,
                onInspectTarget: opened.add,
                onOpen: () async {},
              ),
            ])),
          ),
        ));
        await tester.pumpAndSettle();
      }

      await show(hasObservations: false);
      expect(find.byType(FastestRouteInsightsCard), findsNothing);
      await show(hasObservations: true);
      final zh = language == AppLanguage.zh;
      expect(
          find.text(zh ? '极速选路洞察' : 'Fastest-route insights'), findsOneWidget);
      expect(find.text('tls.example:443'), findsOneWidget);
      expect(find.textContaining('TLS ClientHello'), findsOneWidget);
      expect(find.textContaining('18.30 ms'), findsOneWidget);
      expect(find.textContaining(zh ? '直连' : 'Direct'), findsOneWidget);
      expect(find.text('download.example:443'), findsOneWidget);
      expect(find.textContaining(zh ? 'Edge Japan (代理)' : 'Edge Japan (Proxy)'),
          findsOneWidget);
      expect(find.textContaining('40.0 Mbps'), findsOneWidget);
      final buttons = find.widgetWithText(
          TextButton, zh ? '查看目标详情' : 'Inspect destination');
      expect(buttons, findsNWidgets(2));
      for (final button in [buttons.first, buttons.last]) {
        await tester.ensureVisible(button);
        expect(tester.getSize(button).height, greaterThanOrEqualTo(48));
        await tester.tap(button);
      }
      expect(
          opened.map((target) => (target.value, target.port, target.protocol)),
          [
            ('tls.example', 443, 'tcp'),
            ('download.example', 443, 'tcp'),
          ]);
      expect(tester.takeException(), isNull);
      await show(hasObservations: true, connected: false);
      expect(find.byType(FastestRouteInsightsCard), findsNothing);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
}
