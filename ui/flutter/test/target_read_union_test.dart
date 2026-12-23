import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/scoped_target_result_panel.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as wire;
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/target_verification_models.dart';

import 'enhancement_grants_page_test.dart' show config;
import 'ordinary_target_observation_page_test.dart'
    show ordinaryDetails, ordinaryEvent;
import 'ordinary_traffic_setup_test.dart' show OrdinaryHost, rule;
import 'support/enhancement_cache_fixtures.dart';
import 'support/product_test_fonts.dart';
import 'support/tunnel_status_fixtures.dart';
import 'package:netpilot/bridge/models.dart';
import 'support/target_address_finder.dart';
import 'support/target_evidence_fixtures.dart';

void main() {
  setUpAll(loadProductTestFonts);

  for (final details in [false, true]) {
    testWidgets(
        'only a real return to visible history refreshes local data, details=$details',
        (tester) async {
      final pair = _ReadPair();
      await pair.initialize();
      addTearDown(pair.operations.dispose);
      // The app shell disables tickers when paused, then enables them in
      // its first build after resume. An offstage tab stays disabled.
      final active = ValueNotifier(true);
      addTearDown(active.dispose);
      await tester.pumpWidget(ValueListenableBuilder<bool>(
          valueListenable: active,
          builder: (_, visible, child) =>
              TickerMode(enabled: visible, child: child!),
          child: _app(pair, details: details)));
      await tester.pumpAndSettle();
      int reads() =>
          details ? pair.ordinary.detailReads : pair.ordinary.listReads;
      final initial = reads();
      final scopedReads = pair.scoped.reads;
      expect(initial, greaterThan(0));
      var visibleTab = true;
      Future<void> lifecycle(AppLifecycleState state) async {
        active.value = visibleTab && state == AppLifecycleState.resumed;
        tester.binding.handleAppLifecycleStateChanged(state);
        await tester.pumpAndSettle();
      }

      await lifecycle(AppLifecycleState.inactive);
      await lifecycle(AppLifecycleState.resumed);
      expect(reads(), initial);
      await lifecycle(AppLifecycleState.inactive);
      await lifecycle(AppLifecycleState.hidden);
      await lifecycle(AppLifecycleState.paused);
      await lifecycle(AppLifecycleState.hidden);
      await lifecycle(AppLifecycleState.inactive);
      expect(reads(), initial);
      await lifecycle(AppLifecycleState.resumed);
      expect(reads(), initial + 1);
      expect(pair.scoped.reads, scopedReads + 1);
      visibleTab = false;
      await lifecycle(AppLifecycleState.inactive);
      await lifecycle(AppLifecycleState.hidden);
      await lifecycle(AppLifecycleState.inactive);
      await lifecycle(AppLifecycleState.resumed);
      expect(reads(), initial + 1);
      expect(pair.scoped.reads, scopedReads + 1);
      _expectReadOnly(pair);
      await tester.pumpWidget(const SizedBox.shrink());
      await lifecycle(AppLifecycleState.hidden);
      await lifecycle(AppLifecycleState.resumed);
      expect(reads(), initial + 1);
      expect(tester.takeException(), isNull);
    });
  }

  for (final (size, embedded, factor) in [
    (const Size(500, 470), true, 1.0),
    (const Size(393, 852), false, 1.0),
    (const Size(320, 608), true, 1.5),
  ]) {
    testWidgets('route, rule and target actions stay distinct: $size $factor',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = size;
      addTearDown(tester.view.reset);
      final profile = targetFixtureProfile('p');
      final pair =
          _ReadPair(ordinary: TargetEvidenceFixtureClient(profile: profile));
      pair.ordinary.firstDetails = targetFixturePage(
          profile: profile, details: true, found: false, items: []);
      final entry = cacheEntry('b', targetFixtureIdentity);
      entry.source.originalAdapter = '日常代理';
      final original = entry.paths.single;
      original.path.name = '日常代理';
      final alternate = original.deepCopy()
        ..candidateIdentity = 'actual-root/alternate'
        ..path.type = 'direct';
      entry.paths.add(alternate);
      entry.lastTlsHelloRace = wire.RuntimeEnhancementTLSHelloRace(
          primaryCandidateIdentity: original.candidateIdentity,
          secondaryCandidateIdentity: alternate.candidateIdentity,
          winnerCandidateIdentity: alternate.candidateIdentity,
          winnerAttemptId: 'winner-1',
          clientHelloToServerHelloUs: Int64(227700),
          observedAtUnixMs: Int64(cacheNow - 3000));
      pair.scoped.response =
          _scopedRead(profileId: profile.id, entries: [entry]);
      await pair.initialize();
      addTearDown(pair.operations.dispose);
      final status = tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: pair.ordinary.profile.id,
          monitor: RuntimeMonitorStatusView(
              connectionState: RuntimeMonitorConnectionStateView.connected,
              routeAuthoritySource: RouteAuthoritySourceView(
                  profileId: pair.ordinary.profile.id,
                  ownerEpoch: entry.source.publication.ownerEpoch,
                  artifactSha256: entry.source.publication.artifactSha256)));
      final catalog = OrdinaryHost([rule(0, kind: 'Match', exit: '日常代理')]);
      var permissions = 0, closed = 0, reviews = 0;
      const key = Key('target-capture');
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            theme: NetPilotTheme.data(),
            builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context)
                    .copyWith(textScaler: TextScaler.linear(factor)),
                child: RepaintBoundary(
                    key: key,
                    child: ColoredBox(
                        color: NetPilotTheme.graphBlue, child: child!))),
            home: TargetDetailsPage(
              embedded: embedded,
              onCloseDetail: () => closed++,
              client: pair.ordinary,
              profile: profile,
              target: targetFixtureIdentity,
              targetOperations: pair.operations,
              verificationClient: pair.verification,
              connectionControlsBuilder: (_,
                      {required bool localOperationInProgress,
                      required bool compact}) =>
                  const SizedBox.shrink(),
              reviewedConfigurationRevision: targetFixtureHash,
              readDailyTunnelStatus: () => status,
              dailyRoutingClient: catalog,
              onOpenDailyRule: (_) => reviews++,
              loadTemporaryAuthoritySource: () async =>
                  (config: config(), tunnel: status),
              nowUnixMs: cacheNow,
              onOpenDiagnostics: () {},
              onOpenEnhancementGrant: (target) {
                expect(target, targetFixtureIdentity);
                permissions++;
              },
              onChanged: (_) {},
              isCurrentOwner: () => true,
            ),
          )));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      final check = find.byKey(const Key('target-details-verify'));
      expect(check.hitTestable(), findsOneWidget);
      expect(find.text('检查访问'), findsOneWidget);
      expect(find.text('连接证据链'), findsNothing);
      final route = find.byKey(const Key('target-visit-route'));
      for (final label in ['NetPilot · TLS 握手竞速', '日常代理', '直连', '其余流量']) {
        expect(find.descendant(of: route, matching: find.text(label)),
            findsOneWidget);
      }
      expect(
        tester
            .widget<Text>(find.descendant(of: route, matching: find.text('直连')))
            .style
            ?.color,
        NetPilotTheme.selectedRoute,
      );
      final close = find.byKey(const Key('target-close-detail'));
      expect(close.hitTestable(), embedded ? findsOneWidget : findsNothing);
      await _captureTarget(tester, key, 'target-${size.width.toInt()}');
      expect(find.byType(ScopedTargetResultPanel), findsNothing);
      expect(find.byKey(const Key('target-observations')), findsNothing);
      expect(find.text('握手响应 227.7 ms'), findsOneWidget);
      if (embedded) await tester.tap(close);
      expect(closed, embedded ? 1 : 0);
      await _tap(tester, find.byKey(const Key('target-review-rule')));
      expect(reviews, 1);
      expect(permissions, 0);
      await _tap(
          tester, find.byKey(const Key('target-enhancement-permission')));
      expect(permissions, 1);
      await _tap(tester, find.byKey(const Key('target-scoped-observations')));
      expect(find.byType(ScopedTargetResultPanel), findsOneWidget);
      await _reveal(
          tester, find.byKey(const Key('target-scoped-observations')));
      await _captureTarget(tester, key, 'history-${size.width.toInt()}');
      if (embedded && factor == 1) {
        await tester.drag(find.byKey(const Key('target-details-scroll')),
            const Offset(0, -280));
        await tester.pumpAndSettle();
        expect(close.hitTestable(), findsOneWidget);
      }
      _expectReadOnly(pair);
      expect(tester.takeException(), isNull);
    });
  }
  for (final (size, language, scale) in [
    (const Size(393, 852), AppLanguage.zh, 1.0),
    (const Size(320, 608), AppLanguage.en, 1.4),
  ]) {
    testWidgets(
        'each original-route observation discloses its own fields at $size',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = size;
      addTearDown(tester.view.reset);
      final client = TargetEvidenceFixtureClient();
      addTearDown(client.targetOperations.dispose);
      client.firstDetails = ordinaryDetails([
        ordinaryEvent(
            observedMs: cacheNow - 1000,
            stage: 'settled',
            actual: 'DIRECT',
            ruleType: 'Match'),
        ordinaryEvent(
            observedMs: cacheNow - 2000,
            stage: 'completed',
            actual: 'unselected-outbound',
            ruleType: 'Match'),
      ], cacheNow);
      const key = Key('observation-capture');
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            theme: NetPilotTheme.data(),
            builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context)
                    .copyWith(textScaler: TextScaler.linear(scale)),
                child: RepaintBoundary(key: key, child: child!)),
            home: TargetDetailsPage(
              client: client,
              profile: client.profile,
              target: targetFixtureIdentity,
              connectionControlsBuilder: (_,
                      {required bool localOperationInProgress,
                      required bool compact}) =>
                  const SizedBox.shrink(),
              onOpenDiagnostics: () {},
              onChanged: (_) {},
              isCurrentOwner: () => true,
            ),
          )));
      await tester.pumpAndSettle();
      final exit = find.byKey(const Key('target-evidence-hop-4'));
      final direct = language == AppLanguage.zh ? '直连' : 'Direct';
      expect(find.descendant(of: exit, matching: find.text(direct)),
          findsOneWidget);
      expect(
        tester
            .widget<Text>(
                find.descendant(of: exit, matching: find.text(direct)))
            .style
            ?.color,
        NetPilotTheme.healthy,
      );
      expect(find.textContaining('unselected-outbound'), findsNothing);
      await _captureTarget(tester, key, 'observation-${size.width.toInt()}');
      await _tap(tester, find.byKey(const Key('target-observations')));
      final rows = find.byKey(const Key('target-observation-expand'));
      expect(rows, findsNWidgets(2));
      expect(
          find.descendant(
              of: rows.first, matching: find.textContaining(direct)),
          findsOneWidget);
      expect(find.textContaining('unselected-outbound'), findsNothing);
      await _tap(tester, rows.last);
      expect(
          find.descendant(
              of: rows.last,
              matching: find.textContaining('unselected-outbound')),
          findsOneWidget);
      expect(
          find.descendant(
              of: rows.first, matching: find.textContaining('UID:')),
          findsNothing);
      await _captureTarget(tester, key, 'record-${size.width.toInt()}');
      expect(client.clearCalls, isEmpty);
      expect(tester.takeException(), isNull);
    });
  }
  for (final order in [
    'newer TLS',
    'newer ordinary',
    'same time',
    'TLS adopted after ordinary',
    'TLS with upload alone',
    'newer setup failure',
    'same attempt setup failure',
    'same attempt different candidate',
  ]) {
    testWidgets('diagnosis and route use one visit: $order', (tester) async {
      final pair = _ReadPair();
      const at = cacheNow - 1000;
      final ordinaryAt = switch (order) {
        'newer ordinary' || 'TLS adopted after ordinary' => at + 100,
        'same time' => at,
        _ => at - 100,
      };
      pair.ordinary.firstDetails = ordinaryDetails([
        ordinaryEvent(
            observedMs: ordinaryAt,
            actual: 'Earlier exit',
            outcome: 'deadline',
            failure: 'timeout'),
      ], cacheNow);
      final entry = cacheEntry('b', targetFixtureIdentity)
        ..observedAtUnixMs = Int64(at);
      final original = entry.paths.single;
      final alternate = original.deepCopy()
        ..candidateIdentity = 'actual-root/alternate'
        ..path.type = 'direct';
      entry.paths.add(alternate);
      // A measurement from the other, proxy candidate cannot be labelled
      // as a measured rate on the DIRECT winner or the ordinary timeout.
      entry.transfer = pb.RuntimeEnhancementTargetTransferEvidence(
          state: 'collecting',
          historicalOnly: true,
          createdAtUnixMs: Int64(cacheNow - 10000),
          validUntilUnixMs: Int64(cacheNow + 60000),
          paths: [
            pb.RuntimeEnhancementTargetTransferPathSummary(
                identityKind: 'scoped_branch',
                candidateIdentity: original.candidateIdentity,
                direction: 'proxy',
                sampleCount: 1,
                minSampleDurationMs: Int64(3000),
                maxSampleDurationMs: Int64(3000),
                lowerBytesPerSecond: Int64(1000),
                upperBytesPerSecond: Int64(2000),
                firstObservedUnixMs: Int64(cacheNow - 9000),
                lastObservedUnixMs: Int64(cacheNow - 5000),
                consistentIdentity: true,
                adapterChain: ['Earlier exit', 'Gateway'])
          ]);
      entry.lastTlsHelloRace = wire.RuntimeEnhancementTLSHelloRace(
        primaryCandidateIdentity: original.candidateIdentity,
        secondaryCandidateIdentity: alternate.candidateIdentity,
        winnerCandidateIdentity: alternate.candidateIdentity,
        winnerAttemptId: 'winner-1',
        clientHelloToServerHelloUs: Int64(227700),
        observedAtUnixMs: Int64(at),
      );
      final adopted = order == 'TLS adopted after ordinary';
      final uploadOnly = order == 'TLS with upload alone';
      final setupFailed = order.endsWith('setup failure');
      final mismatched = order == 'same attempt different candidate';
      if (adopted || uploadOnly || setupFailed || mismatched) {
        final later = sampledTransfer().adoptions.single;
        later.attemptId =
            order == 'newer setup failure' ? 'new-attempt' : 'winner-1';
        later.observedAtUnixMs = Int64(at + 200);
        later.candidateIdentity = mismatched
            ? original.candidateIdentity
            : alternate.candidateIdentity;
        later.selection
          ..selectedCandidateIdentity = later.candidateIdentity
          ..actualAttemptLane = 'tls_hello_race';
        if (uploadOnly || setupFailed) later.downloadBytes = Int64.ZERO;
        if (setupFailed) {
          later.stage = 'adapter_error';
          later.uploadBytes = Int64.ZERO;
          later.adapterChain.clear();
        }
        if (mismatched) later.adapterChain[0] = 'Different node';
        entry.transfer.adoptions.add(later);
      }
      pair.scoped.response = _scopedRead(entries: [entry]);
      await pair.initialize();
      addTearDown(pair.operations.dispose);
      final status = tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: pair.ordinary.profile.id,
          monitor: RuntimeMonitorStatusView(
              connectionState: RuntimeMonitorConnectionStateView.connected,
              routeAuthoritySource: RouteAuthoritySourceView(
                  profileId: pair.ordinary.profile.id,
                  ownerEpoch: entry.source.publication.ownerEpoch,
                  artifactSha256: entry.source.publication.artifactSha256)));
      await tester.pumpWidget(
          _app(pair, details: true, tunnel: status, troubleshooting: true));
      await tester.pumpAndSettle();
      final card = find.byKey(const Key('target-diagnosis'));
      final exit = find.byKey(const ValueKey('target-evidence-hop-4'));
      expect(card, findsOneWidget);
      expect(
          find.descendant(
              of: card,
              matching: find.textContaining('No measured transfer rate')),
          findsOneWidget);
      expect(
          find.descendant(
              of: card,
              matching: find.textContaining('Actual exit · Earlier exit')),
          findsNothing);
      expect(
          find.descendant(of: card, matching: find.textContaining('timed out')),
          order == 'newer ordinary' ? findsOneWidget : findsNothing);
      expect(
          find.descendant(
              of: card, matching: find.text('Actual exit · Direct')),
          adopted ? findsOneWidget : findsNothing);
      final handshakeOnly = order == 'newer TLS' || uploadOnly;
      expect(
          find.descendant(
              of: card,
              matching: find.textContaining('Handshake winner · Direct')),
          handshakeOnly ? findsOneWidget : findsNothing);
      expect(find.descendant(of: exit, matching: find.text('Handshake winner')),
          handshakeOnly ? findsOneWidget : findsNothing);
      expect(find.descendant(of: exit, matching: find.text('Direct')),
          handshakeOnly || adopted ? findsOneWidget : findsNothing);
      expect(
          find.descendant(of: exit, matching: find.text('Connection failed')),
          setupFailed || order == 'newer ordinary'
              ? findsOneWidget
              : findsNothing);
      expect(find.descendant(of: exit, matching: find.text('Different node')),
          mismatched ? findsOneWidget : findsNothing);
      expect(
          find.descendant(
              of: find.byKey(const Key('target-visit-route')),
              matching: find.textContaining('TLS response')),
          handshakeOnly || adopted ? findsOneWidget : findsNothing);
      if (order == 'same time') {
        expect(
            find.descendant(
                of: card, matching: find.textContaining('Several visits')),
            findsOneWidget);
        expect(
            find.descendant(
                of: exit,
                matching: find.text('Concurrent visits · exit unconfirmed')),
            findsOneWidget);
      }
      _expectReadOnly(pair);
    });
  }

  for (final mode in [
    'same direct',
    'same relay',
    'another member',
    'another source',
    'unanswered',
    'stale owner',
  ]) {
    testWidgets('concurrent exits show only a shared confirmed route: $mode',
        (tester) async {
      final pair = _ReadPair();
      pair.ordinary.firstDetails =
          targetFixturePage(details: true, found: false, items: []);
      final proxy = mode == 'same relay' || mode == 'another member';
      final entry = cacheEntry('b', targetFixtureIdentity)
        ..transfer = sampledTransfer(originalProxy: proxy);
      final second = entry.transfer.adoptions.single.deepCopy()
        ..attemptId = 'sample-2';
      if (mode == 'another member') second.adapterChain[0] = 'Node 2';
      if (mode == 'unanswered') second.downloadBytes = Int64.ZERO;
      final entries = [entry];
      if (mode == 'another source') {
        entries.add(cacheEntry('c', targetFixtureIdentity)
          ..transfer = sampledTransfer());
        entries.last.transfer.adoptions.single.attemptId = 'sample-2';
      } else {
        entry.transfer.adoptions.add(second);
      }
      pair.scoped.response = _scopedRead(entries: entries);
      await pair.initialize();
      addTearDown(pair.operations.dispose);
      final status = tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: pair.ordinary.profile.id,
          monitor: RuntimeMonitorStatusView(
              connectionState: RuntimeMonitorConnectionStateView.connected,
              routeAuthoritySource: RouteAuthoritySourceView(
                  profileId: pair.ordinary.profile.id,
                  ownerEpoch: mode == 'stale owner'
                      ? 'rm1:other:1'
                      : entry.source.publication.ownerEpoch,
                  artifactSha256: entry.source.publication.artifactSha256)));
      await tester.pumpWidget(_app(pair, details: true, tunnel: status));
      await tester.pumpAndSettle();
      final route = find.byKey(const Key('target-visit-route'));
      await _reveal(tester, route);
      final shared = mode.startsWith('same');
      final exit = proxy ? 'Original Proxy → Node 1' : 'Direct';
      expect(lastRecordedTargetExit(tester.element(route), entries),
          shared || mode == 'stale owner' ? exit : isNull);
      expect(find.descendant(of: route, matching: find.text('Shared exit')),
          shared ? findsOneWidget : findsNothing);
      expect(find.descendant(of: route, matching: find.text(exit)),
          shared ? findsOneWidget : findsNothing);
      expect(
          find.descendant(
              of: route, matching: find.textContaining('NetPilot · ')),
          findsNothing);
      _expectReadOnly(pair);
    });
  }

  for (final (basis, originalProxy, sameOwner, mode) in [
    ('short_connection_exploration', false, true, 'New connection sample'),
    ('short_connection_exploration', true, true, 'New connection sample'),
    ('short_connection_exploration', false, false, null),
    ('post_hello_reply_preferred', false, true, 'Post-handshake response'),
    ('post_hello_reply_preferred', false, false, null),
    ('interaction_history_preferred', false, true, 'Faster recent responses'),
    ('interaction_history_preferred', true, true, 'Faster recent responses'),
    ('interaction_history_preferred', false, false, null),
    ('original_rule_preferred', true, true, 'Original rule preferred'),
    ('original_rule_preferred', false, true, null),
  ]) {
    testWidgets(
        'exact visit attributes $basis to original=$originalProxy, owner=$sameOwner',
        (tester) async {
      final pair = _ReadPair();
      pair.ordinary.firstDetails =
          targetFixturePage(details: true, found: false, items: []);
      final entry = cacheEntry('b', targetFixtureIdentity)
        ..transfer =
            sampledTransfer(basis: basis, originalProxy: originalProxy);
      pair.scoped.response = _scopedRead(entries: [entry]);
      await pair.initialize();
      addTearDown(pair.operations.dispose);
      final status = tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: pair.ordinary.profile.id,
          monitor: RuntimeMonitorStatusView(
              connectionState: RuntimeMonitorConnectionStateView.connected,
              routeAuthoritySource: RouteAuthoritySourceView(
                  profileId: pair.ordinary.profile.id,
                  ownerEpoch: sameOwner
                      ? entry.source.publication.ownerEpoch
                      : 'rm1:other:1',
                  artifactSha256: entry.source.publication.artifactSha256)));
      await tester.pumpWidget(_app(pair, details: true, tunnel: status));
      await tester.pumpAndSettle();
      final route = find.byKey(const Key('target-visit-route'));
      await _reveal(tester, route);
      expect(
          find.descendant(
              of: route,
              matching: mode == null
                  ? find.textContaining('NetPilot · ')
                  : find.text('NetPilot · $mode')),
          mode == null ? findsNothing : findsOneWidget);
      expect(
          find.descendant(
              of: route,
              matching:
                  find.textContaining('too early to tell which is faster')),
          mode == 'New connection sample' ? findsOneWidget : findsNothing);
      expect(
          find.descendant(
              of: route,
              matching: find.textContaining('repeatedly responded faster')),
          mode == 'Faster recent responses' ? findsOneWidget : findsNothing);
      expect(find.descendant(of: route, matching: find.text('Past record')),
          sameOwner ? findsNothing : findsOneWidget);
      _expectReadOnly(pair);
    });
  }

  for (final sameOwner in [true, false]) {
    testWidgets(
        'routing mode uses scoped fallback time only for the matching owner $sameOwner',
        (tester) async {
      final pair = _ReadPair();
      pair.ordinary.firstDetails =
          targetFixturePage(details: true, found: false, items: []);
      final entry = cacheEntry('b', targetFixtureIdentity);
      final capture = pb.ResponseEnvelope.fromBuffer(File(
              'android/app/src/test/resources/scoped_target_transfer_core_current/actual-fallback/actual-original-failed-alternate-returned.response.pb')
          .readAsBytesSync());
      final recorded = capture
          .execute.readRuntimeEnhancementTargetCache.entries.single.transfer;
      entry.transfer = recorded.deepCopy();
      final latest = entry.transfer.adoptions
          .reduce((a, b) => a.observedAtUnixMs > b.observedAtUnixMs ? a : b);
      entry.observedAtUnixMs = latest.observedAtUnixMs;
      pair.scoped.response = _scopedRead(entries: [entry]);
      await pair.initialize();
      addTearDown(pair.operations.dispose);
      final status = tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: pair.ordinary.profile.id,
          monitor: RuntimeMonitorStatusView(
              connectionState: RuntimeMonitorConnectionStateView.connected,
              routeAuthoritySource: RouteAuthoritySourceView(
                  profileId: pair.ordinary.profile.id,
                  ownerEpoch: sameOwner
                      ? entry.source.publication.ownerEpoch
                      : 'rm1:other:1',
                  artifactSha256: entry.source.publication.artifactSha256)));
      await tester.pumpWidget(_app(pair, details: true, tunnel: status));
      await tester.pumpAndSettle();
      final cell = find.byKey(const ValueKey('target-evidence-hop-3'));
      await _reveal(tester, cell);
      expect(
          find.descendant(
              of: cell, matching: find.text('NetPilot · Backup path')),
          sameOwner ? findsOneWidget : findsNothing);
      expect(find.descendant(of: cell, matching: find.text('Past record')),
          sameOwner ? findsNothing : findsOneWidget);
      expect(find.text('This HTTP check passed'), findsNothing);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  for (final (direct, named) in [
    (true, false),
    (false, true),
    (false, false)
  ]) {
    testWidgets(
        'scoped TLS winner shows the bound rule without claiming adoption direct=$direct named=$named',
        (tester) async {
      final profile = targetFixtureProfile('p');
      final pair =
          _ReadPair(ordinary: TargetEvidenceFixtureClient(profile: profile));
      pair.ordinary.firstDetails = targetFixturePage(
          profile: profile, details: true, found: false, items: []);
      final entry = cacheEntry('b', targetFixtureIdentity);
      final original = entry.paths.single;
      final alternate = original.deepCopy()
        ..candidateIdentity = 'actual-root/alternate';
      alternate.path.type = direct ? 'direct' : 'node';
      if (named) {
        entry.transfer = pb.RuntimeEnhancementTargetTransferEvidence(
            state: 'collecting',
            historicalOnly: true,
            createdAtUnixMs: Int64(cacheNow - 10000),
            validUntilUnixMs: Int64(cacheNow + 60000));
        entry.transfer.paths.add(pb.RuntimeEnhancementTargetTransferPathSummary(
            identityKind: 'scoped_branch',
            candidateIdentity: alternate.candidateIdentity,
            direction: 'proxy',
            sampleCount: 1,
            minSampleDurationMs: Int64(3000),
            maxSampleDurationMs: Int64(3000),
            lowerBytesPerSecond: Int64(1000),
            upperBytesPerSecond: Int64(2000),
            firstObservedUnixMs: Int64(cacheNow - 9000),
            lastObservedUnixMs: Int64(cacheNow - 5000),
            consistentIdentity: true,
            adapterChain: ['HK', 'Gateway']));
      }
      entry.paths
          .addAll([alternate, alternate.deepCopy()..level = 'bidirectional']);
      final observed = Int64(cacheNow - 3000);
      entry.lastTlsHelloRace = wire.RuntimeEnhancementTLSHelloRace(
          primaryCandidateIdentity: original.candidateIdentity,
          secondaryCandidateIdentity: alternate.candidateIdentity,
          winnerCandidateIdentity: alternate.candidateIdentity,
          winnerAttemptId: 'winner-1',
          clientHelloToServerHelloUs: Int64(227700),
          observedAtUnixMs: observed);
      pair.scoped.response =
          _scopedRead(profileId: profile.id, entries: [entry]);
      await pair.initialize();
      addTearDown(pair.operations.dispose);
      final status = tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: pair.ordinary.profile.id,
          monitor: RuntimeMonitorStatusView(
              connectionState: RuntimeMonitorConnectionStateView.connected,
              routeAuthoritySource: RouteAuthoritySourceView(
                  profileId: pair.ordinary.profile.id,
                  ownerEpoch: entry.source.publication.ownerEpoch,
                  artifactSha256: entry.source.publication.artifactSha256)));
      final catalog = named
          ? OrdinaryHost([
              rule(0, exit: entry.source.originalAdapter)
                ..value = 'example.test',
              rule(1, kind: 'Match')
            ])
          : null;
      await tester.pumpWidget(
          _app(pair, details: true, tunnel: status, catalog: catalog));
      await tester.pumpAndSettle();
      final cell = find.byKey(const ValueKey('target-evidence-hop-3'));
      await _reveal(tester, cell);
      final time = DateTime.fromMillisecondsSinceEpoch(observed.toInt())
          .toLocal()
          .toString()
          .split('.')
          .first;
      expect(
          find.descendant(
              of: cell, matching: find.text('NetPilot · TLS handshake race')),
          findsOneWidget);
      expect(
          find.descendant(of: cell, matching: find.text(time)), findsOneWidget);
      expect(
          find.descendant(
              of: find.byKey(const Key('target-visit-route')),
              matching: find.text('Original Proxy')),
          findsOneWidget);
      expect(
          find.descendant(
              of: find.byKey(const ValueKey('target-evidence-hop-4')),
              matching: find.text('Handshake winner')),
          findsOneWidget);
      expect(
          find.descendant(
              of: find.byKey(const ValueKey('target-evidence-hop-4')),
              matching: find.text(direct
                  ? 'Direct'
                  : named
                      ? 'Gateway → HK'
                      : 'Proxy (node name unavailable)')),
          findsOneWidget);
      expect(
          find.descendant(
              of: find.byKey(const ValueKey('target-evidence-hop-2')),
              matching: find.text(named
                  ? 'Exact domain example.test'
                  : 'Rule name unavailable')),
          findsOneWidget);
    });
  }

  testWidgets(
      'scoped-only passive target is discoverable and stays unconfirmed',
      (tester) async {
    final pair = _ReadPair();
    pair.ordinary
      ..firstList = targetFixturePage(items: [])
      ..firstDetails =
          targetFixturePage(details: true, found: false, items: []);
    final entry = cacheEntry('b', targetFixtureIdentity);
    entry.paths.add(entry.paths.single.deepCopy()..level = 'bidirectional');
    pair.scoped.response = _scopedRead(entries: [entry]);
    await pair.initialize();
    addTearDown(pair.operations.dispose);
    await tester.pumpWidget(_app(pair));
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('target-list-initial-empty')), findsNothing);
    await _tap(tester, targetAddressFinder('example.test:443'));
    expect(find.byType(TargetDetailsPage), findsOneWidget);
    expect(find.text('No usable access records yet'), findsNothing);
    expect(find.byKey(const Key('target-visit-route')), findsOneWidget);
    expect(find.text('This TLS check passed'), findsNothing);
    expect(find.text('This HTTP check passed'), findsNothing);
    expect(
        tester
            .widget<FilledButton>(
                find.byKey(const Key('target-details-verify')))
            .onPressed,
        isNotNull);
    await _reveal(tester, find.byKey(const Key('target-scoped-observations')));
    expect(find.byKey(const Key('target-scoped-observations')), findsOneWidget);
    expect(pair.scoped.readTargets.last, targetFixtureIdentity);
    _expectReadOnly(pair);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'reload more and Back keep independent read cursors without writes',
      (tester) async {
    final pair = _ReadPair();
    final ordinaryFirst = targetFixturePage(complete: false, total: 2);
    pair.ordinary
      ..firstList = ordinaryFirst
      ..continuation = targetFixturePage(offset: 1, total: 2, items: [
        TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
      ]);
    pair.scoped
      ..response = _scopedRead(total: 2)
      ..nextResponse = _scopedRead(
          entries: [cacheEntry('c', targetFixtureOther)], offset: 1, total: 2);
    await pair.initialize();
    addTearDown(pair.operations.dispose);
    await tester.pumpWidget(_app(pair));
    await tester.pumpAndSettle();

    await _tap(tester, find.byKey(const Key('target-load-more')));
    expect(pair.ordinary.nextCalls.single, same(ordinaryFirst));
    expect(pair.scoped.nextCalls, hasLength(1));
    expect(pair.scoped.nextCalls.single.facts.snapshotId, 'recps1_${'a' * 32}');
    expect(pair.scoped.nextCalls.single.facts.sourceStateVersion.generation,
        Int64(9));
    expect(ordinaryFirst.sourceStateVersion, targetFixtureVersion);
    await _reveal(tester, targetAddressFinder('[2001:db8::1]:8443'));
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsOneWidget);

    await _tap(tester, targetAddressFinder('example.test:443'));
    await _tap(tester, find.byKey(const Key('target-details-refresh')));
    await tester.pageBack();
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    _expectReadOnly(pair);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('ordinary clear leaves scoped evidence and names only its source',
      (tester) async {
    final pair = _ReadPair();
    await pair.initialize();
    addTearDown(pair.operations.dispose);
    await tester.pumpWidget(_app(pair, details: true));
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-troubleshoot')));
    await _tap(tester, find.byKey(const Key('target-clear')));
    await _tap(tester, find.byKey(const Key('target-clear-confirm')));

    expect(pair.ordinary.clearCalls, hasLength(1));
    await _reveal(tester, find.byKey(const Key('target-clear-success')));
    expect(find.byKey(const Key('target-clear-success')), findsOneWidget);
    expect(find.text('All records were cleared'), findsNothing);
    expect(find.text('No retained path evidence'), findsNothing);
    await _reveal(tester, find.byKey(const Key('target-scoped-observations')));
    expect(find.byKey(const Key('target-scoped-observations')), findsOneWidget);
    expect(pair.scoped.prepares, 0);
    expect(pair.scoped.sends, 0);
    expect(pair.scoped.queries, 0);
    expect(pair.verification.begins, 0);
    await _tap(tester, find.byKey(const Key('target-details-refresh')));
    expect(pair.ordinary.clearCalls, hasLength(1));
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('target history can read its frozen next page above the cards',
      (tester) async {
    final pair = _ReadPair();
    pair.scoped
      ..response = _scopedRead(entries: [
        cacheEntry('b', targetFixtureIdentity),
        cacheEntry('c', targetFixtureIdentity),
      ], total: 3)
      ..nextResponse = _scopedRead(
          entries: [cacheEntry('d', targetFixtureIdentity)],
          offset: 2,
          total: 3);
    await pair.initialize();
    addTearDown(pair.operations.dispose);
    await tester.pumpWidget(_app(pair, details: true));
    await tester.pumpAndSettle();
    final more = find.byKey(const Key('target-details-scoped-more'));
    final cards = find.byType(ScopedTargetResultPanel);
    await _reveal(tester, more);
    expect(tester.getTopLeft(more).dy,
        lessThan(tester.getTopLeft(cards.first).dy));
    await _tap(tester, more);
    expect(pair.scoped.nextCalls.single.seenEntryIds, hasLength(2));
    expect(pair.scoped.nextCalls.single.target, targetFixtureIdentity);
    expect(cards, findsNWidgets(3));
    expect(more, findsNothing);
    _expectReadOnly(pair);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a failed source reload does not block independent continuation',
      (tester) async {
    final pair = _ReadPair();
    final ordinaryFirst = targetFixturePage(complete: false, total: 2);
    pair.ordinary
      ..firstList = ordinaryFirst
      ..continuation = targetFixturePage(offset: 1, total: 2, items: [
        TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
      ]);
    pair.scoped.response = _scopedRead(total: 2);
    await pair.initialize();
    addTearDown(pair.operations.dispose);
    await tester.pumpWidget(_app(pair));
    await tester.pumpAndSettle();

    pair.scoped.readError = StateError('scoped first page unavailable');
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    final more = find.byKey(const Key('target-load-more'));
    await _tap(tester, more);
    expect(pair.ordinary.nextCalls.single, same(ordinaryFirst));
    expect(pair.scoped.nextCalls, isEmpty);
    await _reveal(tester, targetAddressFinder('[2001:db8::1]:8443'));
    expect(targetAddressFinder('example.test:443'), findsOneWidget);
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);

    pair.scoped
      ..readError = null
      ..response = _scopedRead();
    pair.ordinary.firstList = targetFixturePage();
    await _tap(tester, find.byKey(const Key('target-reload-from-pagination')));
    expect(pair.scoped.nextCalls, isEmpty);
    expect(pair.scoped.reads, 3);
    expect(find.byKey(const Key('target-list-error')), findsNothing);
    _expectReadOnly(pair);
  });

  testWidgets(
      'source failures and late owner pages never form a mixed snapshot',
      (tester) async {
    final oldList = Completer<TargetEvidencePageView>();
    final oldScoped = Completer<pb.ReadRuntimeEnhancementTargetCacheResponse>();
    final old = _ReadPair()
      ..ordinary.listWait = oldList
      ..scoped.onRead = (_) => oldScoped.future;
    await old.initialize();
    addTearDown(old.operations.dispose);
    await tester.pumpWidget(_app(old));
    await tester.pump();

    final profile = targetFixtureProfile('profile-b');
    final next =
        _ReadPair(ordinary: TargetEvidenceFixtureClient(profile: profile));
    next.ordinary.firstList =
        targetFixturePage(profile: profile, complete: false, total: 2, items: [
      TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
    ]);
    next.scoped.response = _scopedRead(
        profileId: profile.id,
        entries: [cacheEntry('b', targetFixtureOther)],
        total: 2);
    await next.initialize();
    addTearDown(next.operations.dispose);
    await tester.pumpWidget(_app(next));
    await tester.pumpAndSettle();
    oldList.complete(targetFixturePage());
    oldScoped.complete(_scopedRead());
    await tester.pumpAndSettle();
    expect(targetAddressFinder('example.test:443'), findsNothing);
    await _reveal(tester, targetAddressFinder('[2001:db8::1]:8443'));

    const leaked = TargetIdentityView(
        kind: 'domain',
        value: 'stale.example',
        port: 443,
        protocol: 'tcp',
        family: 'any');
    next.ordinary.continuation = targetFixturePage(
        profile: profile,
        snapshot: 'wrong-142-snapshot',
        offset: 1,
        total: 2,
        items: [TargetEvidenceItemView(target: targetFixtureSummary(leaked))]);
    next.scoped.nextResponse = _scopedRead(
        profileId: profile.id,
        snapshotId: 'recps1_${'c' * 32}',
        entries: [cacheEntry('c', leaked)],
        offset: 1,
        total: 2);
    await _tap(tester, find.byKey(const Key('target-load-more')));
    expect(targetAddressFinder('stale.example:443'), findsNothing);
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);

    next.ordinary.listError = StateError('142 unavailable');
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    await _reveal(tester, targetAddressFinder('[2001:db8::1]:8443'));
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsOneWidget);
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);
    next.ordinary.listError = null;
    next.scoped.readError = StateError('162 unavailable');
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    await _reveal(tester, targetAddressFinder('[2001:db8::1]:8443'));
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsOneWidget);
    expect(targetAddressFinder('example.test:443'), findsNothing);
    expect(targetAddressFinder('stale.example:443'), findsNothing);
    _expectReadOnly(old);
    _expectReadOnly(next);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}

pb.ReadRuntimeEnhancementTargetCacheResponse _scopedRead({
  String profileId = 'profile-a',
  List<pb.RuntimeEnhancementTargetCacheEntry>? entries,
  int offset = 0,
  int? total,
  String? snapshotId,
}) =>
    cacheRead(
        entries: entries ?? [cacheEntry('b', targetFixtureIdentity)],
        offset: offset,
        total: total,
        snapshotId: snapshotId)
      ..profileId = profileId
      ..sourceStateVersion = common.StateVersion(
          lineage: targetFixtureVersion.lineage, generation: Int64(9));

class _Cache extends CacheFixtureClient {
  _Cache() {
    response = _scopedRead();
  }
  pb.ReadRuntimeEnhancementTargetCacheResponse? nextResponse;
  final nextCalls = <EnhancementTargetCachePage>[];
  @override
  Future<EnhancementTargetCachePage> next(
      EnhancementTargetCachePage page) async {
    reads++;
    nextCalls.add(page);
    if (readError != null) throw readError!;
    final next = (nextResponse ?? response).deepCopy();
    if (page.target == null) {
      next.clearSelectedTarget();
    } else {
      next.selectedTarget = enhancementCacheTarget(page.target!);
    }
    return EnhancementTargetCachePage(next,
        target: page.target,
        limit: page.limit,
        receivedUnixMs: nowMs(),
        previousEntryIds: page.seenEntryIds);
  }
}

class _Verification extends Fake implements TargetVerificationClientPort {
  int begins = 0;
  @override
  Future<TargetVerificationReceiptView> begin(
      TargetVerificationCommandView command,
      {required Future<void> Function(TargetVerificationCommandView)
          persistBeforeBegin}) async {
    begins++;
    throw StateError('Read-only navigation must not begin verification');
  }
}

class _IntentStore extends TargetIntentFixtureStore {
  int creates = 0, deletes = 0;
  @override
  Future<TargetOperationIntentSnapshotView> create(
      String revision, PendingTargetOperationView intent) {
    creates++;
    return super.create(revision, intent);
  }

  @override
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView expected) {
    deletes++;
    return super.delete(expected);
  }
}

class _ReadPair {
  _ReadPair({TargetEvidenceFixtureClient? ordinary, _Cache? scoped})
      : ordinary = ordinary ?? TargetEvidenceFixtureClient(),
        scoped = scoped ?? _Cache();
  final TargetEvidenceFixtureClient ordinary;
  final _Cache scoped;
  final verification = _Verification();
  final store = _IntentStore();
  late final operations = TargetOperationCoordinator(
      store: store,
      clearClient: ordinary,
      verificationClient: verification,
      enhancementCacheClient: scoped);
  Future<void> initialize() => operations.refresh();
}

void _expectReadOnly(_ReadPair pair) {
  expect(pair.verification.begins, 0);
  expect(pair.ordinary.clearCalls, isEmpty);
  expect(pair.ordinary.queryCalls, isEmpty);
  expect(pair.scoped.prepares, 0);
  expect(pair.scoped.sends, 0);
  expect(pair.scoped.queries, 0);
  expect(pair.store.creates, 0);
  expect(pair.store.deletes, 0);
}

Widget _app(_ReadPair pair,
    {bool details = false,
    bool troubleshooting = false,
    TunnelStatusView? tunnel,
    OrdinaryHost? catalog}) {
  Widget controls(BuildContext context,
          {required bool localOperationInProgress, required bool compact}) =>
      const SizedBox.shrink();
  return AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: details
              ? TargetDetailsPage(
                  troubleshooting: troubleshooting,
                  client: pair.ordinary,
                  profile: pair.ordinary.profile,
                  target: targetFixtureIdentity,
                  targetOperations: pair.operations,
                  verificationClient: pair.verification,
                  connectionControlsBuilder: controls,
                  reviewedConfigurationRevision: targetFixtureHash,
                  readDailyTunnelStatus: () => tunnel,
                  dailyRoutingClient: catalog,
                  onOpenDailyRule: catalog == null ? null : (_) {},
                  loadTemporaryAuthoritySource:
                      catalog == null || tunnel == null
                          ? null
                          : () async => (config: config(), tunnel: tunnel),
                  nowUnixMs: cacheNow,
                  onOpenDiagnostics: () {},
                  onChanged: (_) {},
                  isCurrentOwner: () => true)
              : Scaffold(
                  body: TargetEvidencePage(
                      client: pair.ordinary,
                      profile: pair.ordinary.profile,
                      targetOperations: pair.operations,
                      verificationClient: pair.verification,
                      connectionControlsBuilder: controls,
                      configurationRevision: targetFixtureHash,
                      nowUnixMs: cacheNow,
                      onOpenDiagnostics: () {},
                      onOpenConfiguration: () {}))));
}

Future<void> _reveal(WidgetTester tester, Finder target) async {
  if (target.evaluate().isNotEmpty) {
    await tester.ensureVisible(target);
  } else {
    final details = find.descendant(
        of: find.byKey(const Key('target-details-scroll')),
        matching: find.byType(Scrollable));
    final list = find.descendant(
        of: find.byKey(const Key('target-list-scroll')),
        matching: find.byType(Scrollable));
    final scroll = (details.evaluate().isNotEmpty ? details : list).first;
    // A clear result is inserted above the already-scrolled management panel.
    // Search from the beginning so an unmounted earlier child is reachable.
    tester.state<ScrollableState>(scroll).position.jumpTo(0);
    await tester.pumpAndSettle();
    if (target.evaluate().isEmpty) {
      await tester.scrollUntilVisible(target, 200, scrollable: scroll);
    } else {
      await tester.ensureVisible(target);
    }
  }
  await tester.pumpAndSettle();
}

Future<void> _tap(WidgetTester tester, Finder target) async {
  await _reveal(tester, target);
  expect(target.hitTestable(), findsOneWidget);
  await tester.tap(target);
  await tester.pumpAndSettle();
}

Future<void> _captureTarget(WidgetTester tester, Key key, String name) async {
  final dir = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
  if (dir != null) {
    final boundary =
        tester.renderObject<RenderRepaintBoundary>(find.byKey(key));
    await tester.runAsync(() async {
      final shot = await boundary.toImage(pixelRatio: 2);
      final bytes = await shot.toByteData(format: ui.ImageByteFormat.png);
      await Directory(dir).create(recursive: true);
      await File('$dir/$name.png').writeAsBytes(bytes!.buffer.asUint8List());
      shot.dispose();
    });
  }
}
