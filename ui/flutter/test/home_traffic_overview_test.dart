import 'dart:async';
import 'dart:ui' show SemanticsAction;

import 'dart:ui' show Tristate;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart'
    show PictureLayer, RenderCustomPaint, RenderRepaintBoundary;
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/access_path_map.dart';
import 'package:netpilot/activity/target_recent_result.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/home/home_live_connections.dart';
import 'package:netpilot/home/home_network_inspector.dart';
import 'package:netpilot/home/home_network_scene.dart';
import 'package:netpilot/home/home_session_routing_wins.dart';
import 'package:netpilot/home/home_traffic_overview.dart';

import 'support/target_evidence_fixtures.dart';
import 'package:netpilot/rules/routing_grant_status.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;

void disableMotion(WidgetTester tester) {
  final platform = tester.binding.platformDispatcher;
  platform.accessibilityFeaturesTestValue =
      const FakeAccessibilityFeatures(disableAnimations: true);
  addTearDown(platform.clearAccessibilityFeaturesTestValue);
}

RuntimeEvidenceOwner trafficOwner(String digit) => RuntimeEvidenceOwner(
      profileId: 'profile-home',
      session: TunnelSessionCursorView(
          opaqueId: digit * 64, generation: 1, revision: 1, updatedAt: 1),
      artifact: TunnelArtifactIdentityView(
          configSha256: 'a' * 64,
          sourceStateVersion: targetFixtureVersion,
          smartRouting: true),
    );

RuntimeConfigView trafficSnapshot(
        RuntimeEvidenceOwner owner,
        List<
                ({
                  String host,
                  String exit,
                  int sent,
                  int received,
                  bool concern,
                  bool probe
                })>
            rows,
        {int observedAt = 999,
        List<RuntimeObservationView> retained = const [],
        RuntimeRouteSource routeSource = RuntimeRouteSource.unknown,
        Map<String, RuntimeRouteDecisionView> rerouted = const {},
        Map<String, RuntimeRouteDecisionView> kept = const {},
        bool closed = false,
        Set<String> observedNodes = const {}}) =>
    RuntimeConfigView(
        profileId: owner.profileId,
        stateVersion: targetFixtureVersion,
        runtimePolicy: RuntimePolicyView.fromJson(const {}),
        availablePaths: const [],
        ruleOverlays: const [],
        decisionCache: const [],
        observationTotal: rows.length + retained.length,
        metricSamples: const [],
        metricSampleTotal: 0,
        observations: [
          ...retained,
          for (final (i, row) in rows.indexed)
            RuntimeObservationView(
                id: 'activity-$i',
                profileId: owner.profileId,
                state: closed ? 'closed' : 'active',
                network: 'tcp',
                host: row.host,
                destination: '${row.host}:443',
                rule: 'MATCH',
                outbound: row.exit,
                outboundType: row.exit == 'DIRECT' ? 'direct' : 'proxy',
                chain: [if (observedNodes.contains(row.exit)) row.exit],
                uploadBytes: row.sent,
                downloadBytes: row.received,
                createdAt: observedAt - 5,
                observedAt: observedAt,
                closedAt: closed ? observedAt : 0,
                suspect: row.concern,
                reason: row.concern ? 'timeout' : '',
                routeSource: rerouted.containsKey(row.host)
                    ? RuntimeRouteSource.netpilot
                    : routeSource,
                routeDecision: rerouted[row.host] ?? kept[row.host],
                provenance: RuntimeEvidenceProvenanceView(
                    profileId: owner.profileId,
                    tunnelSession: owner.session,
                    tunnelArtifact: owner.artifact,
                    producerOpaqueId:
                        '${row.probe ? 'mp1' : 'rm1'}:${'d' * 32}',
                    producerGeneration: 1,
                    producerKind:
                        row.probe ? 'manual_probe' : 'connection_monitor')),
        ]);

void main() {
  testWidgets(
      'two confirmed exits survive Home remount and eviction from the recent window',
      (tester) async {
    final owner = trafficOwner('5');
    final wins = HomeSessionRoutingWins();
    final epoch = 'rm1:${'d' * 32}:1';
    final decision = RuntimeRouteDecisionView(
        originalAdapter: 'DIRECT',
        reason: RuntimeRouteChangeReason.fallback,
        grantSha256: 'sha256:${'a' * 64}');
    final snapshot = trafficSnapshot(owner, [
      for (final host in ['a.example', 'b.example'])
        (
          host: host,
          exit: 'HK',
          sent: 123,
          received: 456,
          concern: false,
          probe: false
        )
    ], rerouted: {
      'a.example': decision,
      'b.example': decision
    });
    Future<void> show(RuntimeConfigView read, String producer) async {
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: ListView(children: [
            HomeTrafficOverview(
                owner: owner,
                desktopOwnerEpoch: producer,
                sessionRoutingWins: wins,
                minimumStateVersion: targetFixtureVersion,
                liveWorkspace: true,
                read: (_) async => read)
          ])))));
      await tester.pumpAndSettle();
    }

    await show(snapshot, epoch);
    expect(wins.reroutes, 2);
    await tester.pumpWidget(const SizedBox());
    await show(trafficSnapshot(owner, []), epoch);
    expect(find.text('Smart routes 0'), findsOneWidget);
    expect(find.text('0 active now · 2 rerouted this session'), findsOneWidget);
    expect(wins.reroutes, 2);
    await tester.pumpWidget(const SizedBox());
    await show(trafficSnapshot(owner, []), 'rm1:${'e' * 32}:1');
    // A new empty session has no filter strip or previous session totals.
    expect(find.byKey(const ValueKey('live-connections-filter-rerouted')),
        findsNothing);
    expect(find.text('Smart routes 2'), findsNothing);
    expect(find.text('0 active now · 2 rerouted this session'), findsNothing);
    expect(wins.reroutes, 0);
  });

  testWidgets(
      'quiet Home action follows preference and active grants across busy, guide and unknown reads',
      (tester) async {
    final owner = trafficOwner('7');
    final snapshot = trafficSnapshot(owner, []);
    Future<void> show(
        {required bool enabled,
        required List<pb.EnhancementGrantRecord>? active,
        bool busy = false,
        bool guide = false}) async {
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: ListView(children: [
            RoutingGrantStatus(
                active: active,
                child: HomeRoutingGuideScope(
                    visible: guide,
                    child: HomeTrafficOverview(
                        owner: owner,
                        minimumStateVersion: targetFixtureVersion,
                        liveWorkspace: true,
                        smartRoutingEnabled: enabled,
                        onConfigureAdaptiveRouting: busy ? null : () {},
                        read: (_) async => snapshot)))
          ])))));
      await tester.pumpAndSettle();
    }

    final granted = [pb.EnhancementGrantRecord()];
    for (final (busy, guide) in [
      (false, false),
      (true, false),
      (false, true)
    ]) {
      await show(enabled: true, active: granted, busy: busy, guide: guide);
      expect(find.text('Expand map'), findsOneWidget);
      expect(find.byKey(const Key('live-connections-enable-adaptive')),
          findsNothing);
    }
    for (final (enabled, active, busy, guide) in [
      (false, granted, false, false),
      (true, <pb.EnhancementGrantRecord>[], false, false),
      (true, <pb.EnhancementGrantRecord>[], true, false),
      (true, null, false, false)
    ]) {
      await show(enabled: enabled, active: active, busy: busy, guide: guide);
      final setup = find.byKey(const Key('live-connections-enable-adaptive'));
      expect(
          find.descendant(
              of: setup,
              matching:
                  find.text(enabled ? 'Choose rules' : 'Routing settings')),
          findsOneWidget);
      expect(tester.widget<TextButton>(setup).onPressed == null, busy);
      expect(find.text('Expand map'), findsNothing);
    }
    // The onboarding card already contains the actionable rule picker.
    // The status strip keeps topology reachable, including during refresh.
    await show(enabled: true, active: null, guide: true);
    expect(find.text('Expand map'), findsOneWidget);
    expect(find.byKey(const Key('live-connections-enable-adaptive')),
        findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'zero reroutes explains current evidence and permissions in ${language.name}',
        (tester) async {
      final zh = language == AppLanguage.zh;
      tester.view.physicalSize =
          zh ? const Size(360, 740) : const Size(2248, 2480);
      tester.view.devicePixelRatio = zh ? 1 : 2.75;
      addTearDown(tester.view.reset);
      final owner = trafficOwner('7');
      final snapshot = trafficSnapshot(
          owner,
          [
            const (
              host: 'files.example',
              exit: 'DIRECT',
              sent: 120,
              received: 480,
              concern: false,
              probe: false
            )
          ],
          routeSource: RuntimeRouteSource.yaml);
      Future<void> show(bool enabled, List<pb.EnhancementGrantRecord>? grants,
          {int reviewCount = 0}) async {
        await tester.pumpWidget(AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                home: Scaffold(
                    body: SingleChildScrollView(
                        child: RoutingGrantStatus(
                            active: grants,
                            reviewCount: reviewCount,
                            child: HomeTrafficOverview(
                                owner: owner,
                                minimumStateVersion: targetFixtureVersion,
                                liveWorkspace: true,
                                smartRoutingEnabled: enabled,
                                read: (_) async => snapshot)))))));
        await tester.pumpAndSettle();
      }

      final legacy = pb.EnhancementGrantRecord(
          permissions: pb.EnhancementGrantPermissions(proxyToDirect: true));
      final grouped = legacy.deepCopy()..permissions.withinOriginalGroup = true;
      await show(true, []);
      final noGrants = find.textContaining(
          zh ? '还没有自动换线授权' : 'No rules in this profile have permission');
      expect(noGrants, findsOneWidget);
      final filter =
          find.byKey(const ValueKey('live-connections-filter-rerouted'));
      await tester.ensureVisible(filter);
      expect(tester.getSize(filter).height, greaterThanOrEqualTo(48));
      await tester.tap(filter);
      await tester.pumpAndSettle();
      expect(noGrants, findsNWidgets(2));
      await show(true, [], reviewCount: 1);
      expect(noGrants, findsNothing);
      expect(find.textContaining(zh ? '选路授权待确认' : 'Review routing permissions'),
          findsNWidgets(2));
      await show(true, [legacy]);
      final inMap = find.byKey(const Key('atlas-empty-selection-evidence'));
      expect(inMap, findsOneWidget);
      expect(tester.widget<Text>(inMap).data,
          contains(zh ? '未记录选路依据' : 'No recent selection evidence'));
      expect(find.textContaining(zh ? '未开启组内换线' : 'switching within a group'),
          findsNothing);
      await show(true, [grouped]);
      expect(tester.widget<Text>(inMap).data,
          contains(zh ? '未记录选路依据' : 'No recent selection evidence'));
      await show(false, [grouped]);
      expect(find.textContaining(zh ? '智能选路已暂停' : 'Smart routing is paused'),
          findsWidgets);
      await show(true, null);
      expect(noGrants, findsNothing);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox());
    });

    testWidgets(
        'a retained route explains a race separately from a candidate in ${language.name}',
        (tester) async {
      final zh = language == AppLanguage.zh;
      final owner = trafficOwner('7');
      addTearDown(tester.view.reset);
      tester.view.devicePixelRatio = 1;
      for (final (raced, skip, size) in [
        (true, '', const Size(856, 605)),
        (false, '', const Size(360, 740)),
        (false, 'unsupported_hello', const Size(814, 898)),
      ]) {
        tester.view.physicalSize = size;
        final decision = RuntimeRouteDecisionView(
            originalAdapter: 'Review',
            originalLeaf: 'Proxy',
            review: RuntimeRouteReview.read(
                network: 'tcp',
                basis: raced ? 'tls_race' : 'original',
                count: 2,
                directCandidate: true,
                directRaced: raced,
                serverHelloUs: raced ? 49000 : 0,
                tlsRaceSkip: skip));
        final snapshot = trafficSnapshot(
            owner,
            [
              for (final host in [
                'first.example',
                'second.example',
                'unreviewed.example'
              ])
                (
                  host: host,
                  exit: 'Proxy',
                  sent: 45,
                  received: 100,
                  concern: false,
                  probe: false
                )
            ],
            routeSource: RuntimeRouteSource.yaml,
            kept: {
              'first.example': decision,
              'second.example': decision,
            });
        await tester.pumpWidget(AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                home: Scaffold(
                    body: SingleChildScrollView(
                        child: HomeTrafficOverview(
                            owner: owner,
                            minimumStateVersion: targetFixtureVersion,
                            liveWorkspace: true,
                            smartRoutingEnabled: true,
                            read: (_) async => snapshot))))));
        await tester.pumpAndSettle();
        final filter =
            find.byKey(const ValueKey('live-connections-filter-rerouted'));
        expect(find.descendant(of: filter, matching: find.textContaining(' 0')),
            findsOneWidget);
        await tester.ensureVisible(filter);
        await tester.tap(filter);
        await tester.pumpAndSettle();
        final message = tester
            .widget<Text>(
                find.byKey(const Key('atlas-empty-selection-evidence')))
            .data!;
        expect(
            message,
            contains(
                zh ? '2 条连接' : 'Kept the original route on 2 connections'));
        final racedText = zh ? '直连与代理握手竞速' : 'racing direct against proxy';
        expect(message.contains(racedText), raced);
        if (skip.isNotEmpty) {
          expect(message, contains(zh ? '2 条可选直连但未竞速' : 'eligible on 2'));
          expect(message, contains(zh ? '此握手不适合并行比较' : 'Handshake unsuitable'));
          expect(
              find.textContaining(zh ? '全部连接  3' : 'All connections  3',
                  findRichText: true),
              findsOneWidget);
          final list = find.text(zh ? '查看全部' : 'View all').first;
          await tester.ensureVisible(list);
          await tester.tap(list);
          await tester.pumpAndSettle();
          expect(find.text(zh ? '近期线路' : 'Recent connections'), findsOneWidget);
          expect(find.textContaining('second.example'), findsWidgets);
          await tester.binding.handlePopRoute();
          await tester.pumpAndSettle();
        } else if (!raced) {
          expect(message, contains(zh ? '未记录直连竞速' : 'no direct race recorded'));
        }
        final review = find.byKey(const Key('atlas-review-routes'));
        await tester.ensureVisible(review);
        await tester.tap(review);
        await tester.pumpAndSettle();
        expect(
            find.text(zh ? '近期选路依据' : 'Recent route choices'), findsOneWidget);
        final summary = find.byKey(const Key('route-review-summary'));
        expect(summary, raced ? findsOneWidget : findsNothing);
        if (raced) {
          if (summary.hitTestable().evaluate().isEmpty) {
            await tester.ensureVisible(summary);
            await tester.pumpAndSettle();
          }
          await tester.tap(summary);
          await tester.pumpAndSettle();
          expect(find.descendant(of: summary, matching: find.text('49 ms')),
              findsOneWidget);
          expect(
              find.descendant(
                  of: summary,
                  matching: find.text(zh ? '代理先响应 2' : 'Proxy first 2')),
              findsOneWidget);
        }
        final unrecorded =
            find.byKey(const ValueKey('route-outcome-unrecorded'));
        expect(unrecorded, findsOneWidget);
        final category = find
            .byKey(ValueKey('route-outcome-${raced ? 'compared' : 'kept'}'));
        expect(category, findsOneWidget);
        expect(
            find.byKey(const Key('live-connections-close-all')), findsNothing);
        await tester.ensureVisible(unrecorded);
        await tester.tap(unrecorded);
        await tester.pumpAndSettle();
        expect(summary, findsNothing);
        // The live atlas remains behind the modal. Only the inspection
        // sheet should follow changes to its local evidence filter.
        Finder inSheet(String host) => find.descendant(
            of: find.byType(BottomSheet), matching: find.textContaining(host));
        expect(inSheet('unreviewed.example'), findsWidgets);
        expect(inSheet('first.example'), findsNothing);
        await tester.ensureVisible(category);
        await tester.tap(category);
        await tester.pumpAndSettle();
        expect(inSheet('first.example'), findsWidgets);
        expect(inSheet('unreviewed.example'), findsNothing);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      }
    });
  }

  testWidgets(
      'traffic updates retain the scene and keyed rows until a new read',
      (tester) async {
    final owner = trafficOwner('5');
    final profile = ProfileView(
      id: owner.profileId,
      sourceName: 'Many exits',
      configHash: 'preview',
      engine: 'mihomo',
      nodes: [
        for (var i = 520; i >= 0; i--)
          NodeView(
            displayName: 'node-${i.toString().padLeft(3, '0')}',
            type: 'vless',
            endpointHash: '$i',
          ),
      ],
      proxyGroups: [ProxyGroupView(name: 'A group', type: 'select')],
      rules: const [],
      warnings: const [],
    );
    const first = (
      host: 'first.example',
      exit: 'node-520',
      sent: 1,
      received: 4,
      concern: false,
      probe: false,
    );
    const second = (
      host: 'second.example',
      exit: 'node-520',
      sent: 2,
      received: 6,
      concern: false,
      probe: false,
    );
    var snapshot = trafficSnapshot(owner, [first], observedNodes: {'node-520'});
    final traffic = ValueNotifier<Map<String, RuntimeNodeTrafficView>?>(
        {'node-520': (upload: 1024, download: 4)});
    addTearDown(traffic.dispose);
    Widget app() => AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            home: Scaffold(
              body: SingleChildScrollView(
                child: HomeTrafficOverview(
                  owner: owner,
                  profile: profile,
                  minimumStateVersion: targetFixtureVersion,
                  liveWorkspace: true,
                  sessionNodeTraffic: traffic,
                  read: (_) async => snapshot,
                ),
              ),
            ),
          ),
        );
    await tester.pumpWidget(app());
    await tester.pumpAndSettle();
    HomeNetworkScene scene() => tester
        .widget<HomeLiveConnections>(find.byType(HomeLiveConnections))
        .scene;
    final initial = scene();
    final originalKey = ValueKey(initial.connections.single.id);
    final row = find.byKey(originalKey, skipOffstage: false);
    final originalRow = tester.element(row);
    final rankedNodes = [
      for (final widget in tester.allWidgets)
        if (widget.key case ValueKey<String>(:final value)
            when value == 'group:A group' || value.startsWith('proxy:node-'))
          value,
    ];
    expect(rankedNodes, [
      'group:A group',
      'proxy:node-520',
      'proxy:node-000',
      'proxy:node-001',
      'proxy:node-002',
      'proxy:node-003',
    ]);

    final rowWidget = originalRow.widget;
    final circuit = find.byType(AccessPathCircuit);
    final circuitWidget = tester.widget(circuit);
    final bar = find.descendant(
        of: find.byKey(const ValueKey('proxy:node-520')),
        matching: find.byKey(const ValueKey('home-node-traffic-fill')));
    final barPaint = tester.renderObject<RenderCustomPaint>(bar);
    final boundary = barPaint.parent! as RenderRepaintBoundary;
    final originalFill = barPaint.painter!;
    final nodeCards = {
      for (final id in rankedNodes) id: tester.widget(find.byKey(ValueKey(id))),
    };
    final barPicture = boundary.debugLayer!.firstChild;
    expect(barPicture, isA<PictureLayer>());
    for (var tick = 1; tick <= 10; tick++) {
      traffic.value = {'node-520': (upload: 2048 + tick, download: 4)};
      await tester.pump(const Duration(milliseconds: 100));
      expect(tester.widget(circuit), same(circuitWidget));
      expect(tester.widget(row), same(rowWidget));
      for (final node in nodeCards.entries) {
        expect(tester.widget(find.byKey(ValueKey(node.key))), same(node.value));
      }
      expect(barPaint.painter, same(originalFill));
    }
    await tester.pumpAndSettle();
    expect(scene(), same(initial));
    expect(tester.element(row), same(originalRow));
    expect(find.text('↑2.0 KB ↓4 B'), findsOneWidget);
    expect(barPaint.painter!.shouldRepaint(originalFill), isFalse);
    expect(boundary.debugLayer!.firstChild, same(barPicture));
    traffic.value = {
      'node-520': (upload: 2048, download: 4),
      'node-000': (upload: 8192, download: 0)
    };
    await tester.pump();
    await tester.pumpAndSettle();
    expect(barPaint.painter!.shouldRepaint(originalFill), isTrue);
    expect(boundary.debugLayer!.firstChild, isNot(same(barPicture)));

    // A separately decoded snapshot at the same version and with the same
    // custody, counters and path must leave the displayed evidence intact.
    snapshot = trafficSnapshot(owner, [first], observedNodes: {'node-520'});
    await tester.pump(const Duration(seconds: 8));
    await tester.pump();
    expect(scene(), same(initial));
    expect(tester.widget(row), same(rowWidget));

    snapshot = trafficSnapshot(owner, [first],
        observedNodes: {'node-520'}, routeSource: RuntimeRouteSource.yaml);
    await tester.pump(const Duration(seconds: 8));
    await tester.pump();
    expect(scene(), isNot(same(initial)));
    expect(scene().connections.single.observation.routeSource,
        RuntimeRouteSource.yaml);

    snapshot =
        trafficSnapshot(owner, [first, second], observedNodes: {'node-520'});
    await tester.pump(const Duration(seconds: 8));
    await tester.pump();
    expect(scene(), isNot(same(initial)));
    expect(scene().connections.length, 2);
    expect(row, findsOneWidget);
    expect(tester.element(row), same(originalRow));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('filters observed changes and restores the inspected permission',
      (tester) async {
    disableMotion(tester);
    final owner = trafficOwner('5');
    final decision = RuntimeRouteDecisionView(
      originalAdapter: 'Gateway',
      originalLeaf: 'node-a',
      reason: RuntimeRouteChangeReason.fallback,
      grantSha256: 'sha256:${'a' * 64}',
    );
    final snapshot = trafficSnapshot(
        owner,
        const [
          (
            host: 'original.example',
            exit: 'Gateway',
            sent: 1,
            received: 2,
            concern: false,
            probe: false
          ),
          (
            host: 'rerouted.example',
            exit: 'DIRECT',
            sent: 1,
            received: 2,
            concern: false,
            probe: false
          ),
          (
            host: 'rerouted.example',
            exit: 'DIRECT',
            sent: 3,
            received: 4,
            concern: false,
            probe: false
          ),
        ],
        routeSource: RuntimeRouteSource.yaml,
        rerouted: {'rerouted.example': decision});
    final restored = <HomeNetworkConnection>[];
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: SingleChildScrollView(
            child: HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              read: (_) async => snapshot,
              onRestoreRouting: restored.add,
            ),
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();
    expect(find.text('Rerouted only · 2'), findsOneWidget);
    expect(find.text('original.example'), findsOneWidget);
    await tester.tap(find.byKey(const Key('home-only-rerouted')));
    await tester.pumpAndSettle();
    expect(find.text('original.example'), findsNothing);
    final target = find.byKey(const ValueKey((
      'access-map-target',
      TargetIdentityView(
          kind: 'domain',
          value: 'rerouted.example',
          port: 443,
          protocol: 'tcp',
          family: 'any'),
    )));
    await tester.tap(target);
    await tester.pumpAndSettle();
    expect(find.text('Original route · Gateway → node-a'), findsOneWidget);
    final details = find.byKey(const Key('access-map-line-details'));
    await tester.ensureVisible(details);
    await tester.tap(details);
    await tester.pumpAndSettle();
    expect(
        find.text(
            'The first path could not connect. This connection used a backup.'),
        findsWidgets);
    expect(find.text('App access is unconfirmed.'), findsOneWidget);
    final restore = find.byKey(const Key('network-line-restore-routing'));
    await tester.ensureVisible(restore);
    await tester.tap(restore);
    await tester.pumpAndSettle();
    expect(restored.single.observation.routeDecision?.grantSha256,
        decision.grantSha256);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('confirmed changes are available by actual exit', (tester) async {
    disableMotion(tester);
    final owner = trafficOwner('4');
    ({
      String host,
      String exit,
      int sent,
      int received,
      bool concern,
      bool probe,
    }) row(String host, String exit) => (
          host: host,
          exit: exit,
          sent: 3,
          received: 8,
          concern: false,
          probe: false,
        );
    final snapshot = trafficSnapshot(
        owner,
        [
          row('original-direct.example', 'DIRECT'),
          row('original-node.example', 'Alpha'),
          row('new-direct.example', 'DIRECT'),
          row('new-alpha.example', 'Alpha'),
          row('new-beta.example', 'Beta'),
        ],
        routeSource: RuntimeRouteSource.yaml,
        observedNodes: {'Alpha', 'Beta'},
        rerouted: {
          'new-direct.example':
              const RuntimeRouteDecisionView(originalAdapter: 'Alpha'),
          'new-alpha.example':
              const RuntimeRouteDecisionView(originalAdapter: 'DIRECT'),
          'new-beta.example':
              const RuntimeRouteDecisionView(originalAdapter: 'Alpha'),
        });
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: SingleChildScrollView(
            child: HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              read: (_) async => snapshot,
            ),
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();
    expect(find.text('Rerouted only · 3'), findsOneWidget);
    expect(find.text('Switched to direct · 1 connection'), findsOneWidget);
    expect(find.text('Switched to nodes · 2 connections'), findsOneWidget);
    Finder inSheet(String label) => find.descendant(
        of: find.byType(BottomSheet), matching: find.text(label));
    await tester.tap(find.byKey(const Key('home-changed-to-direct')));
    await tester.pumpAndSettle();
    expect(inSheet('new-direct.example:443'), findsOneWidget);
    expect(inSheet('original-direct.example:443'), findsNothing);
    expect(inSheet('new-alpha.example:443'), findsNothing);
    await tester.enterText(find.byType(TextField), 'new-direct.example');
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle();
    expect(find.text('Connection details'), findsOneWidget);
    await tester.tap(find.byTooltip('Close connection details'));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('home-changed-to-node')));
    await tester.pumpAndSettle();
    expect(find.widgetWithText(ListTile, 'Beta'), findsOneWidget);
    await tester.tap(find.widgetWithText(ListTile, 'Alpha'));
    await tester.pumpAndSettle();
    expect(find.text('Switched to Alpha'), findsOneWidget);
    expect(inSheet('new-alpha.example:443'), findsOneWidget);
    expect(inSheet('original-node.example:443'), findsNothing);
    expect(inSheet('new-beta.example:443'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('inspectors have one usable close button on a narrow screen',
      (tester) async {
    tester.view.physicalSize = const Size(320, 600);
    tester.view.devicePixelRatio = 1;
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    final owner = trafficOwner('1');
    final profile = ProfileView.fromJson({
      'id': owner.profileId,
      'nodes': [
        {'display_name': 'Primary proxy', 'type': 'wireguard'},
      ],
    });
    final snapshot = trafficSnapshot(owner, [
      (
        host: 'long-destination.test.example',
        exit: 'Primary proxy',
        sent: 10,
        received: 20,
        concern: false,
        probe: false,
      ),
    ]);
    final scene = HomeNetworkScene.build(
        profile: profile, snapshot: snapshot, owner: owner);
    final line = scene.connections.single;
    final node = scene.nodes.single;
    final opened = <TargetIdentityView>[];
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: Builder(
            builder: (context) => ListView(
              children: [
                TextButton(
                  onPressed: () =>
                      showHomeLineDetails(context, line, onOpen: opened.add),
                  child: const Text('Inspect line'),
                ),
                TextButton(
                  onPressed: () => showHomeNodeDetails(
                    context,
                    Future.value((
                      node: node,
                      connections: [line],
                      sessionTraffic: null
                    )),
                  ),
                  child: const Text('Inspect node'),
                ),
                HomeTrafficOverview(
                  owner: owner,
                  profile: profile,
                  minimumStateVersion: targetFixtureVersion,
                  read: (_) async => snapshot,
                ),
              ],
            ),
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();

    Future<void> tapAndSettle(Finder target) async {
      await tester.tap(target);
      await tester.pumpAndSettle();
    }

    Future<void> closeSheet(String label) async {
      final sheet = find.byType(BottomSheet);
      final close = find.bySemanticsIdentifier(
        homeNetworkInspectionCloseSemanticsIdentifier,
      );
      expect(close, findsOneWidget);
      final closeData = tester.getSemantics(close).getSemanticsData();
      expect(closeData.label, label);
      expect(closeData.hasAction(SemanticsAction.tap), isTrue);
      expect(
        find.descendant(
          of: sheet,
          matching: find.bySemanticsLabel(
            MaterialLocalizations.of(tester.element(sheet))
                .modalBarrierDismissLabel,
          ),
        ),
        findsNothing,
      );
      expect(
        tester.getSize(find.byTooltip(label)).shortestSide,
        greaterThanOrEqualTo(NetPilotLayout.minimumTouchTarget),
      );
      expect(tester.takeException(), isNull);
      await tapAndSettle(find.byTooltip(label));
      expect(sheet, findsNothing);
    }

    await tapAndSettle(find.text('Browse connections'));
    await closeSheet('Close connection list');
    await tapAndSettle(find.text('Inspect line'));
    expect(find.text('Connection details'), findsOneWidget);
    await closeSheet('Close connection details');
    expect(opened, isEmpty);

    await tapAndSettle(find.text('Browse nodes'));
    await closeSheet('Close node list');
    await tapAndSettle(find.text('Inspect node'));
    await closeSheet('Close node traffic');
  });

  testWidgets(
      'recent connections search narrows lazy rows and pins Close above keyboard',
      (tester) async {
    tester.view.physicalSize = const Size(320, 600);
    tester.view.devicePixelRatio = 1;
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetViewInsets);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    final owner = trafficOwner('1');
    final snapshot = trafficSnapshot(owner, [
      for (var i = 0; i < 320; i++)
        (
          host: i == 319 ? 'fallback.test' : 'retained-$i.test',
          exit: i == 319 ? 'Reserve-Exit' : 'DIRECT',
          sent: 10,
          received: 20,
          concern: false,
          probe: false,
        ),
    ]);
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: ConnectionControlsScope(
            controlsBuilder: (context,
                    {required localOperationInProgress, required compact}) =>
                const SizedBox(height: 48, child: Text('VPN connected')),
            child: SingleChildScrollView(
              child: HomeTrafficOverview(
                owner: owner,
                minimumStateVersion: targetFixtureVersion,
                read: (_) async => snapshot,
              ),
            ),
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();

    final browse = find.text('Browse connections');
    await tester.tap(browse);
    await tester.pumpAndSettle();
    expect(find.byType(ListTile).evaluate().length, lessThan(24));
    final search = find.byType(TextField);
    final match = find.text('fallback.test:443');
    await tester.enterText(search, 'unknown target');
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller?.text, 'unknown target');
    expect(find.text('No matching records'), findsOneWidget);
    expect(find.byType(ListTile), findsNothing);
    await tester.enterText(search, ' FALLBACK.TEST:443 ');
    await tester.pumpAndSettle();
    expect(match, findsOneWidget);
    tester.view.viewInsets = const FakeViewPadding(bottom: 220);
    await tester.pumpAndSettle();
    final clear = find.byTooltip('Clear search');
    expect(clear.hitTestable(), findsOneWidget);
    await tester.tap(clear);
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller?.text, isEmpty);
    expect(find.text('No matching records'), findsNothing);
    final close = find
        .bySemanticsIdentifier(homeNetworkInspectionCloseSemanticsIdentifier);
    expect(close.hitTestable(), findsOneWidget);
    await tester.tap(close);
    await tester.pumpAndSettle();
    expect(find.byType(BottomSheet), findsNothing);

    tester.view.resetViewInsets();
    await tester.pumpAndSettle();
    await tester.tap(browse);
    await tester.pumpAndSettle();
    await tester.enterText(search, 'reserve-exit');
    await tester.pumpAndSettle();
    expect(match, findsOneWidget);
    expect(find.byType(ListTile), findsOneWidget);
    await tester.ensureVisible(match);
    await tester.pumpAndSettle();
    expect(match.hitTestable(), findsOneWidget);
    await tester.tap(match);
    await tester.pumpAndSettle();
    expect(find.text('Connection details'), findsOneWidget);
    final route = find
        .text('Actual route · This device → Reserve-Exit → fallback.test:443');
    await tester.scrollUntilVisible(route, 120,
        scrollable: find
            .descendant(
                of: find.byType(BottomSheet), matching: find.byType(Scrollable))
            .first);
    expect(route, findsOneWidget);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'map explains what was recorded for each transfer ${language.name}',
        (tester) async {
      final owner = trafficOwner('1');
      final cases = [
        (
          host: 'sent.example',
          sent: 50,
          received: 0,
          zh: '仅见发送，结果待确认',
          en: 'Sent data. No reply recorded.',
        ),
        (
          host: 'received.example',
          sent: 0,
          received: 30,
          zh: '只记录到接收',
          en: 'Only incoming data was recorded',
        ),
        (
          host: 'empty.example',
          sent: 0,
          received: 0,
          zh: '暂无收发数据记录',
          en: 'No data transfers recorded',
        ),
      ];
      await tester.pumpWidget(AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: Scaffold(
            body: HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              read: (_) async => trafficSnapshot(owner, [
                for (final sample in cases)
                  (
                    host: sample.host,
                    exit: '',
                    sent: sample.sent,
                    received: sample.received,
                    concern: false,
                    probe: false,
                  ),
              ]),
            ),
          ),
        ),
      ));
      await tester.pumpAndSettle();
      final legend = find.byKey(const ValueKey(
          ('access-map-legend', TargetResultCategory.unconfirmed)));
      expect(
          find.descendant(
              of: legend,
              matching: find.text(
                  language == AppLanguage.zh ? '未见双向数据' : 'No two-way data')),
          findsOneWidget);
      for (final sample in cases) {
        final target = TargetIdentityView(
          kind: 'domain',
          value: sample.host,
          port: 443,
          protocol: 'tcp',
          family: 'any',
        );
        await tester.tap(find.byKey(ValueKey(('access-map-target', target))));
        await tester.pumpAndSettle();
        final result = tester
            .widget<Text>(find.byKey(const Key('access-map-selected-result')));
        expect(result.data, language == AppLanguage.zh ? sample.zh : sample.en);
        final path = tester
            .widget<Text>(find.byKey(const Key('access-map-selected-path')));
        expect(path.data,
            language == AppLanguage.zh ? '未记录走哪条线路' : 'No route recorded');
      }
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets('home retains its selected target until a fresh owned read',
      (tester) async {
    tester.view.physicalSize = const Size(393, 803);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final owner = trafficOwner('1');
    final replies = List.generate(5, (_) => Completer<RuntimeConfigView>());
    final routingTargets = <TargetIdentityView>[];
    var reads = 0;
    Widget app(RuntimeEvidenceOwner owner, {bool confirmed = true}) =>
        AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Scaffold(
              body: HomeTrafficOverview(
                owner: owner,
                snapshotAuthorityConfirmed: confirmed,
                minimumStateVersion: targetFixtureVersion,
                read: (_) => replies[reads++].future,
                onCheck: (_) {},
                onAdjustRouting: routingTargets.add,
              ),
            ),
          ),
        );
    final snapshot = trafficSnapshot(owner, [
      for (final host in ['alpha.example', 'beta.example'])
        (
          host: host,
          exit: 'DIRECT',
          sent: 10,
          received: 0,
          concern: true,
          probe: false,
        ),
    ]);
    await tester.pumpWidget(app(owner));
    replies[0].complete(snapshot);
    await tester.pumpAndSettle();
    const beta = TargetIdentityView(
        kind: 'domain',
        value: 'beta.example',
        port: 443,
        protocol: 'tcp',
        family: 'any');
    await tester.tap(find.byKey(const ValueKey(('access-map-target', beta))));
    await tester.pumpAndSettle();
    final dock = find.byKey(const Key('access-map-inline-readout'));
    final selected =
        find.descendant(of: dock, matching: find.text('beta.example'));
    final notice = find.byKey(const Key('access-map-observation-notice'));
    final check = find.byKey(const Key('access-map-check-line'));
    final adjust = find.byKey(const Key('access-map-adjust-routing'));
    expect(selected, findsOneWidget);
    expect(check, findsOneWidget);
    await tester.tap(adjust);
    expect(routingTargets, [beta]);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await tester.pump(const Duration(seconds: 10));
    expect(reads, 1);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpAndSettle();
    expect(reads, 2);
    expect(selected, findsOneWidget);
    expect(notice, findsOneWidget);
    expect(check, findsNothing);
    expect(adjust, findsNothing);

    replies[1].completeError(StateError('transient read failure'));
    await tester.pumpAndSettle();
    expect(selected, findsOneWidget);
    expect(notice, findsOneWidget);
    expect(adjust, findsNothing);
    await tester.pump(const Duration(seconds: 8));
    expect(reads, 3);
    replies[2].complete(snapshot);
    await tester.pumpAndSettle();
    expect(selected, findsOneWidget);
    expect(notice, findsNothing);
    expect(check, findsOneWidget);
    expect(adjust, findsOneWidget);

    final missing = find.byKey(const Key('access-map-target-unavailable'));
    await tester.pump(const Duration(seconds: 8));
    replies[3].complete(trafficSnapshot(owner, const [],
        retained: snapshot.observations.take(1).toList()));
    await tester.pumpAndSettle();
    expect(selected, findsNothing);
    expect(missing, findsOneWidget);
    await tester.pump(const Duration(seconds: 8));
    replies[4].complete(snapshot);
    await tester.pumpAndSettle();
    expect(selected, findsOneWidget);
    expect(missing, findsNothing);

    await tester.pumpWidget(app(owner, confirmed: false));
    expect(selected, findsOneWidget);
    expect(notice, findsOneWidget);
    expect(check, findsNothing);
    expect(adjust, findsNothing);
    await tester.pumpWidget(app(trafficOwner('2'), confirmed: false));
    expect(selected, findsNothing);
    expect(find.text('beta.example'), findsNothing);
    expect(reads, 5);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('device, relay and line facts share the same map readout',
      (tester) async {
    disableMotion(tester);
    tester.view.physicalSize = const Size(393, 803);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final owner = trafficOwner('4');
    final profile = ProfileView.fromJson({
      'id': owner.profileId,
      'source_name': 'Harbor.yaml',
      'nodes': [
        {'display_name': 'Gateway', 'type': 'wireguard'},
      ],
    });
    final snapshot = trafficSnapshot(
        owner,
        const [
          (
            host: 'service.example',
            exit: 'Gateway',
            sent: 20,
            received: 0,
            concern: true,
            probe: false,
          ),
        ],
        routeSource: RuntimeRouteSource.netpilot);
    final checks = <TargetIdentityView>[];
    final opened = <TargetIdentityView>[];
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: HomeTrafficOverview(
            owner: owner,
            profile: profile,
            minimumStateVersion: targetFixtureVersion,
            read: (_) async => snapshot,
            onCheck: checks.add,
            onOpen: opened.add,
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();
    final dock = find.byKey(const Key('access-map-inline-readout'));
    Finder inside(String text) =>
        find.descendant(of: dock, matching: find.text(text));
    final canvas = find.byKey(const Key('access-map-canvas'));
    final overview = find.byKey(const Key('access-map-overview-select'));
    expect(overview, findsOneWidget);
    expect(dock, findsNothing);
    final before = tester.getRect(canvas);
    await tester.tap(overview);
    await tester.pumpAndSettle();
    expect(tester.getRect(canvas), before);
    expect(inside('20 B'), findsOneWidget);
    expect(inside('Sent'), findsOneWidget);
    expect(inside('Selected by NetPilot'), findsOneWidget);
    final relay =
        find.byKey(const ValueKey(('access-map-relay', 'proxy:Gateway')));
    final device = find.byKey(const Key('access-map-device'));
    final destination = find.byKey(const ValueKey((
      'access-map-target',
      TargetIdentityView(
        kind: 'domain',
        value: 'service.example',
        port: 443,
        protocol: 'tcp',
        family: 'any',
      )
    )));
    Tristate selection(Finder marker) => tester
        .getSemantics(marker)
        .getSemanticsData()
        .flagsCollection
        .isSelected;
    await tester.tap(relay);
    await tester.pumpAndSettle();
    expect(inside('Gateway'), findsOneWidget);
    expect(inside('Recent connections 1'), findsOneWidget);
    expect(find.byType(BottomSheet), findsNothing);
    expect(selection(relay), Tristate.isTrue);
    expect(selection(destination), Tristate.isFalse);
    await tester.tap(device);
    await tester.pumpAndSettle();
    expect(inside('Profile · Harbor'), findsOneWidget);
    expect(inside('1 observed destinations'), findsOneWidget);
    expect(selection(device), Tristate.isTrue);
    expect(selection(relay), Tristate.isFalse);
    await tester.tap(inside('Back to connections'));
    await tester.pumpAndSettle();
    expect(selection(destination), Tristate.isTrue);
    expect(selection(device), Tristate.isFalse);
    await tester.tap(find.byKey(const Key('access-map-check-line')));
    expect(checks.single.value, 'service.example');
    expect(checks.single.port, 443);
    await tester.tap(find.byKey(const Key('access-map-line-details')));
    await tester.pumpAndSettle();
    expect(
        find.text('Actual route · This device → Gateway → service.example:443'),
        findsOneWidget);
    expect(find.text('Matched rule · MATCH'), findsOneWidget);
    expect(
        find.descendant(
            of: find.byType(BottomSheet),
            matching: find.text('Selected by NetPilot')),
        findsOneWidget);
    final viewRoutingRecords = find.byKey(const Key('network-line-target'));
    expect(find.text('View routing records'), findsOneWidget);
    await tester.ensureVisible(viewRoutingRecords);
    await tester.tap(viewRoutingRecords);
    await tester.pumpAndSettle();
    expect(opened.single, checks.single);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('node byte totals survive the last recent connection expiring',
      (tester) async {
    final owner = trafficOwner('8');
    final profile = ProfileView.fromJson({
      'id': owner.profileId,
      'nodes': [
        {'display_name': 'Edge', 'type': 'socks5'},
      ],
    });
    const oldest = (
      host: 'closed.example',
      exit: 'Edge',
      sent: 7,
      received: 10,
      concern: false,
      probe: false,
    );
    const current = (
      host: 'direct.example',
      exit: 'DIRECT',
      sent: 1,
      received: 1,
      concern: false,
      probe: false,
    );
    var snapshot = trafficSnapshot(owner, const [oldest, current]);
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: HomeTrafficOverview(
            owner: owner,
            profile: profile,
            minimumStateVersion: targetFixtureVersion,
            sessionNodeTraffic: const AlwaysStoppedAnimation({
              'Edge': (upload: 123, download: 456),
            }),
            read: (_) async => snapshot,
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();
    await tester
        .tap(find.byKey(const ValueKey(('access-map-relay', 'proxy:Edge'))));
    await tester.pumpAndSettle();
    expect(find.text('Recent connections 1'), findsOneWidget);
    expect(find.text('Session upload  123 B'), findsOneWidget);
    expect(find.text('Session download  456 B'), findsOneWidget);

    snapshot = trafficSnapshot(owner, const [current]);
    await tester.pump(const Duration(seconds: 9));
    await tester.pumpAndSettle();
    expect(find.text('Recent connections 0'), findsOneWidget);
    expect(find.text('Session upload  123 B'), findsOneWidget);
    expect(find.text('Session download  456 B'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final width in [300.0, 393.0]) {
    testWidgets(
        'configured nodes are reachable during direct traffic at $width',
        (tester) async {
      tester.view.physicalSize = Size(width, 803);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final owner = trafficOwner('3');
      final profile = ProfileView.fromJson({
        'id': owner.profileId,
        'nodes': [
          {
            'display_name': 'Reserve',
            'type': 'wireguard',
          },
        ],
      });
      final history = trafficSnapshot(owner, const [
        (
          host: 'direct.example',
          exit: 'DIRECT',
          sent: 120,
          received: 5000,
          concern: false,
          probe: false
        ),
      ]);
      await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: Scaffold(
            body: HomeTrafficOverview(
              owner: owner,
              profile: profile,
              minimumStateVersion: targetFixtureVersion,
              read: (_) async => history,
            ),
          ),
        ),
      ));
      await tester.pumpAndSettle();
      final choose = width < 320
          ? find.text('Browse nodes')
          : find.byKey(const Key('network-map-nodes'));
      await tester.tap(choose);
      await tester.pumpAndSettle();
      final row = find.widgetWithText(ListTile, 'Reserve');
      expect(find.descendant(of: row, matching: find.text('WIREGUARD')),
          findsOneWidget);
      expect(
          find.descendant(
              of: row, matching: find.text('No recent connections')),
          findsOneWidget);
      await tester.tap(find.widgetWithText(ListTile, 'Reserve'));
      await tester.pumpAndSettle();
      expect(find.text('Configured node · wireguard'), findsOneWidget);
      expect(
          find.text('No recent connections through this node in this session'),
          findsOneWidget);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets(
      'home ignores late sessions and probes and opens the observed destination',
      (tester) async {
    tester.view.physicalSize = const Size(393, 803);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final previous = trafficOwner('1'), current = trafficOwner('2');
    final priorReply = Completer<RuntimeConfigView>();
    final newReply = Completer<RuntimeConfigView>();
    final opened = <TargetIdentityView>[];
    final checks = <TargetIdentityView>[];
    Widget app(RuntimeEvidenceOwner owner) => AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Scaffold(
              body: HomeTrafficOverview(
                  owner: owner,
                  minimumStateVersion: targetFixtureVersion,
                  read: (profileId) =>
                      owner == previous ? priorReply.future : newReply.future,
                  onCheck: checks.add,
                  onOpen: opened.add),
            )));
    await tester.pumpWidget(app(previous));
    await tester.pumpWidget(app(current));
    final retained = trafficSnapshot(previous, const [
      (
        host: 'old.example',
        exit: 'Old node',
        sent: 0,
        received: 1,
        concern: false,
        probe: false
      ),
    ]);
    priorReply.complete(retained);
    await tester.pump();
    expect(find.text('old.example'), findsNothing);
    newReply.complete(trafficSnapshot(
        current,
        [
          const (
            host: 'current.example',
            exit: 'Primary node',
            sent: 8,
            received: 20,
            concern: false,
            probe: false
          ),
          const (
            host: 'probe.example',
            exit: 'Test node',
            sent: 8,
            received: 20,
            concern: false,
            probe: true
          ),
          for (var i = 1; i <= 6; i++)
            (
              host: 'service$i.example',
              exit: 'Secondary node',
              sent: 0,
              received: 0,
              concern: false,
              probe: false
            ),
        ],
        retained: retained.observations));
    await tester.pumpAndSettle();
    expect(find.text('Recent connections'), findsOneWidget);
    expect(find.text('No confirmed recent reroutes'), findsOneWidget);
    expect(find.byKey(const Key('access-map-inline-readout')), findsNothing);
    await tester.tap(find.byKey(const ValueKey((
      'access-map-target',
      TargetIdentityView(
        kind: 'domain',
        value: 'current.example',
        port: 443,
        protocol: 'tcp',
        family: 'any',
      ),
    ))));
    await tester.pumpAndSettle();
    expect(
        find.descendant(
            of: find.byKey(const Key('access-map-selected-result')),
            matching: find.text('Data sent and received'),
            matchRoot: true),
        findsOneWidget);
    expect(find.text('probe.example'), findsNothing);
    expect(find.text('old.example'), findsNothing);
    expect(
        find.descendant(
            of: find.byKey(const Key('access-map-inline-readout')),
            matching: find.text('20 B')),
        findsOneWidget);
    await tester.tap(find.byKey(const Key('access-map-line-details')));
    await tester.pumpAndSettle();
    expect(find.text('Connection details'), findsOneWidget);
    expect(
        find.descendant(
            of: find.byType(BottomSheet), matching: find.text('20 B')),
        findsOneWidget);
    expect(find.text('Not enough data to calculate transfer speed'),
        findsOneWidget);
    expect(opened, isEmpty);
    await tester.tap(find.byKey(const Key('network-line-check')));
    await tester.pumpAndSettle();
    expect(checks.single.value, 'current.example');
    expect(checks.single.port, 443);
    expect(checks.single.protocol, 'tcp');
    await tester.tap(find.byKey(const Key('access-map-open')));
    expect(opened.map((target) => target.value), ['current.example']);
    expect(opened.single.port, 443);

    await tester.tap(find.byKey(const Key('access-map-pick')));
    await tester.pumpAndSettle();
    final destination = find.widgetWithText(ListTile, 'service6.example:443');
    await tester.scrollUntilVisible(destination.hitTestable(), 160,
        scrollable: find.descendant(
            of: find.byType(BottomSheet), matching: find.byType(Scrollable)));
    await tester.pumpAndSettle();
    expect(destination.hitTestable(), findsOneWidget);
    await tester.tap(destination);
    await tester.pumpAndSettle();
    expect(find.text('6 / 6'), findsOneWidget);
    expect(opened, hasLength(1));
    await tester.tap(find.byKey(const Key('access-map-open')));
    expect(opened.last.value, 'service6.example');
    await tester.pumpWidget(const SizedBox.shrink());
  });
}
