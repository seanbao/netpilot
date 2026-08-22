import 'dart:async';
import 'dart:ui' show SemanticsAction;

import 'dart:ui' show Tristate;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_recent_result.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/home/home_network_inspector.dart';
import 'package:netpilot/home/home_network_scene.dart';
import 'package:netpilot/home/home_traffic_overview.dart';

import 'support/target_evidence_fixtures.dart';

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
        {List<RuntimeObservationView> retained = const []}) =>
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
                state: 'active',
                network: 'tcp',
                host: row.host,
                destination: '${row.host}:443',
                rule: 'MATCH',
                outbound: row.exit,
                outboundType: row.exit == 'DIRECT' ? 'direct' : 'proxy',
                chain: [],
                uploadBytes: row.sent,
                downloadBytes: row.received,
                createdAt: 994,
                observedAt: 999,
                closedAt: 0,
                suspect: row.concern,
                reason: '',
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
                    Future.value((node: node, connections: [line])),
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
          zh: '只记录到发送，未见回传',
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
    final snapshot = trafficSnapshot(owner, const [
      (
        host: 'service.example',
        exit: 'Gateway',
        sent: 20,
        received: 0,
        concern: true,
        probe: false,
      ),
    ]);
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
    final viewRoutingRecords = find.byKey(const Key('network-line-target'));
    expect(find.text('View routing records'), findsOneWidget);
    await tester.ensureVisible(viewRoutingRecords);
    await tester.tap(viewRoutingRecords);
    await tester.pumpAndSettle();
    expect(opened.single, checks.single);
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
      expect(find.text('wireguard · No recent connections'), findsOneWidget);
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
            of: find.byType(BottomSheet),
            matching: find.text('Downloaded  20 B')),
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
