import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';

import 'support/target_evidence_fixtures.dart';

TargetEvidenceItemView ordinarySummary(
        {TargetRawEventView? event, int count = 1}) =>
    TargetEvidenceItemView(
      target: TargetSummaryView(
        target: targetFixtureIdentity,
        epoch: 0,
        issuedAtUnixMs: 0,
        lastUsedUnixMs: 0,
        retainedRecordCount: 0,
        retainedEventCount: count,
        observationOnly: true,
      ),
      observationOnly: true,
      observationSourceSha256: targetFixtureHash,
      ordinaryEvent: event,
    );

TargetRawEventView ordinaryEvent({
  required int observedMs,
  int? startedMs,
  String attempt = 'ordinary-attempt',
  int? uid,
  String stage = 'completed',
  String outcome = 'returned_connection',
  String actual = 'reported-node',
  String failure = '',
  String ruleSpace = 'main',
  int? ruleIndex = 0,
  bool ruleIndexKnown = true,
  String resolutionKind = 'concrete_rule',
  String ruleType = '',
  String ruleProviderName = '',
  String configurationSourceKind = '',
  String configurationSourceName = '',
  String subscriptionUrlSha256 = '',
}) =>
    TargetRawEventView(
      attemptId: attempt,
      stage: stage,
      ownerEpoch: 'ordinary-owner',
      scopeEpoch: 0,
      targetEpoch: 0,
      planId: '',
      planGeneration: 0,
      ruleFingerprint: targetFixtureHash,
      originalAdapter: 'original-group',
      candidateAdapter: 'original-group',
      actualAdapter: actual,
      chain: actual.isEmpty ? [] : [actual, 'original-group'],
      disposition: stage == 'settled' ? 'winner' : '',
      errorClass: failure,
      startedUnixNs: '${(startedMs ?? observedMs - 1000) * 1000000}',
      observedUnixNs: '${observedMs * 1000000}',
      endedUnixNs: stage == 'started' ? '0' : '${observedMs * 1000000}',
      dialOutcome: outcome,
      ruleSpace: ruleSpace,
      ruleIndex: ruleIndex,
      ruleIndexKnown: ruleIndexKnown,
      ruleType: ruleType,
      ruleProviderName: ruleProviderName,
      resolutionKind: resolutionKind,
      settledUnixNs: stage == 'settled' ? '${observedMs * 1000000}' : '0',
      hostnameSource: 'sniffed',
      hostnameConfidence: 'observed',
      cancelled: false,
      ordinaryObservation: OrdinaryTargetObservationView(
        profileId: 'profile-a',
        profileContentSha256: targetFixtureHash,
        configurationRevision: targetFixtureHash,
        sourceSha256: targetFixtureHash,
        ownerEpoch: 'ordinary-owner',
        artifactSha256: targetFixtureHash,
        dnsContextId: 'ordinary-dns',
        issuedAtUnixMs: observedMs - 10000,
        validUntilUnixMs: observedMs + 20000,
        diagnosticUntilUnixMs: observedMs + 300000,
        inboundId: 'ordinary-inbound',
        uid: uid,
        peerIp: '',
        peerPort: 0,
        sentBytes: '0',
        receivedBytes: '0',
        matchedDatagram: false,
        configurationSourceKind: configurationSourceKind,
        configurationSourceName: configurationSourceName,
        subscriptionUrlSha256: subscriptionUrlSha256,
      ),
    );

TargetEvidencePageView ordinaryDetails(
  List<TargetRawEventView> events,
  int snapshotMs, {
  int? total,
  int offset = 0,
  int? recordCount,
  TargetRetentionView? retention,
  String scopeStatus = 'retained',
  bool pageObservationOnly = true,
  bool selected = true,
}) {
  final base = targetFixturePage(details: true);
  final retained = total ?? offset + events.length;
  final complete = retained == offset + events.length;
  return TargetEvidencePageView(
    profileId: base.profileId,
    sourceStateVersion: base.sourceStateVersion,
    configurationRevision: base.configurationRevision,
    scopeStatus: scopeStatus,
    currentNetworkVerified: false,
    retention: retention ?? base.retention,
    selectedTarget: selected ? targetFixtureIdentity : null,
    targetFound: selected,
    items: events.map((event) => ordinarySummary(
        event: selected ? event : null,
        count: recordCount ?? (selected ? retained : 1))),
    observationOnly: pageObservationOnly,
    snapshotId: 'ordinary-snapshot',
    snapshotUnixMs: snapshotMs,
    offset: offset,
    totalRetainedItems: retained,
    nextPageToken: complete ? '' : 'ordinary-next-page',
    complete: complete,
  );
}

Widget shell(Widget child, {AppLanguage language = AppLanguage.en}) =>
    AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(home: child));
Widget controls(BuildContext context,
        {required bool localOperationInProgress, required bool compact}) =>
    const SizedBox(height: 1);

Future<void> _expandObservations(WidgetTester tester, int count) async {
  final entries = find.byKey(const Key('target-observation-expand'));
  expect(entries, findsNWidgets(count));
  expect(find.textContaining('Adapter result:'), findsNothing);
  expect(find.textContaining('适配器结果:'), findsNothing);
  for (var i = count - 1; i >= 0; i--) {
    final row = entries.at(i);
    await tester.ensureVisible(row);
    await tester.pumpAndSettle();
    await tester.tap(row);
    await tester.pumpAndSettle();
    expect(find.descendant(of: row, matching: find.textContaining('UID:')),
        findsOneWidget);
  }
}

void main() {
  testWidgets(
      'foldable observation rows show neutral counts and open the loaded evidence',
      (tester) async {
    await tester.binding.setSurfaceSize(const Size(854, 604));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final client = TargetEvidenceFixtureClient();
    addTearDown(client.targetOperations.dispose);
    final observed = DateTime(2026, 10, 19, 3, 40, 5).millisecondsSinceEpoch;
    final row = ordinaryEvent(observedMs: observed);
    client.firstList = ordinaryDetails([row], observed + 100000,
        selected: false, recordCount: 60);
    client.firstDetails = ordinaryDetails(
        [row, ordinaryEvent(observedMs: observed + 10000)], observed + 100000,
        total: 60);
    client.continuation = ordinaryDetails([
      ordinaryEvent(observedMs: observed + 85000),
      ordinaryEvent(observedMs: observed - 3000),
    ], observed + 100000, total: 60, offset: 2);
    await tester.pumpWidget(shell(
        Scaffold(
            body: TargetEvidencePage(
                client: client,
                profile: client.profile,
                inlineDetails: true,
                onOpenDiagnostics: () {},
                onOpenConfiguration: () {},
                connectionControlsBuilder: controls)),
        language: AppLanguage.zh));
    await tester.pumpAndSettle();
    final host = find.text('example.test');
    final count = find.text('60 条记录');
    expect(count, findsOneWidget);
    expect(
        tester.getTopLeft(count).dx, greaterThan(tester.getTopRight(host).dx));
    expect(find.text('仅观察'), findsOneWidget);
    await tester.tap(host);
    await tester.pumpAndSettle();
    expect(find.text('共 60 条记录 · 已读 2 条'), findsOneWidget);
    expect(
        find.text('已读记录时间 · 2026-10-19 03:40:05 – 03:40:15'), findsOneWidget);
    expect(client.nextCalls, isEmpty);
    final more = find.byKey(const Key('target-observation-more'));
    await tester.ensureVisible(more);
    await tester.pumpAndSettle();
    await tester.tap(more);
    await tester.pumpAndSettle();
    expect(client.nextCalls, [client.firstDetails]);
    expect(find.text('共 60 条记录 · 已读 4 条'), findsOneWidget);
    expect(
        find.text('已读记录时间 · 2026-10-19 03:40:02 – 03:41:30'), findsOneWidget);
    expect(find.textContaining('应用访问待确认'), findsOneWidget);
    expect(find.text('暂无可用的访问记录'), findsNothing);
    expect(find.textContaining('检查通过'), findsNothing);
    expect(client.clearCalls, isEmpty);
    expect(tester.takeException(), isNull);
  });

  testWidgets('empty observation-only list has one actionable message',
      (tester) async {
    final client = TargetEvidenceFixtureClient()
      ..firstList = ordinaryDetails(const [], 1740000000000, selected: false);
    addTearDown(client.targetOperations.dispose);
    await tester.pumpWidget(shell(Scaffold(
        body: TargetEvidencePage(
            client: client,
            profile: client.profile,
            onOpenDiagnostics: () {},
            onOpenConfiguration: () {},
            connectionControlsBuilder: controls))));
    await tester.pumpAndSettle();
    expect(find.text('No retained access records'), findsOneWidget);
    expect(find.textContaining('Original-route observations'), findsNothing);
    expect(find.textContaining('Native connection facts'), findsNothing);
    expect(find.byKey(const Key('target-open-diagnostics')).hitTestable(),
        findsOneWidget);
  });

  testWidgets(
      'same target groups legacy and ordinary sources without hiding either',
      (tester) async {
    final client = TargetEvidenceFixtureClient();
    addTearDown(client.targetOperations.dispose);
    client.firstList = targetFixturePage(items: [
      TargetEvidenceItemView(
          target: targetFixtureSummary(targetFixtureIdentity)),
      ordinarySummary()
    ]);
    await tester.pumpWidget(shell(Scaffold(
        body: TargetEvidencePage(
            client: client,
            profile: client.profile,
            onOpenDiagnostics: () {},
            onOpenConfiguration: () {},
            connectionControlsBuilder: controls))));
    await tester.pumpAndSettle();
    expect(tester.takeException(), null);
    expect(find.text('Observation only · original configuration behavior'),
        findsOneWidget);
    expect(find.text('example.test'), findsOneWidget);
    expect(find.byKey(const ValueKey('target-domain-example.test:443-tcp-any')),
        findsOneWidget);
  });

  for (final language in [AppLanguage.en, AppLanguage.zh]) {
    for (final selected in [false, true]) {
      testWidgets(
          'ordinary rows keep truthful uninitialized global scope on ${selected ? 'details' : 'list'} in ${language.name}',
          (tester) async {
        final client = TargetEvidenceFixtureClient();
        addTearDown(client.targetOperations.dispose);
        final observed =
            DateTime(2026, 10, 19, 3, 40, 5).millisecondsSinceEpoch;
        final page = ordinaryDetails([
          ordinaryEvent(observedMs: observed, ruleType: 'Domain'),
        ], observed + 90000,
            scopeStatus: 'uninitialized',
            pageObservationOnly: false,
            selected: selected);
        if (selected) {
          client.firstDetails = page;
        } else {
          client.firstList = page;
        }
        final content = selected
            ? TargetDetailsPage(
                client: client,
                profile: client.profile,
                target: targetFixtureIdentity,
                connectionControlsBuilder: controls,
                onOpenDiagnostics: () {},
                onChanged: (_) {},
                isCurrentOwner: () => true)
            : Scaffold(
                body: TargetEvidencePage(
                    client: client,
                    profile: client.profile,
                    connectionControlsBuilder: controls,
                    onOpenDiagnostics: () {},
                    onOpenConfiguration: () {}));
        await tester.pumpWidget(shell(content, language: language));
        await tester.pumpAndSettle();
        final zh = language == AppLanguage.zh;
        expect(
            find.text(
                zh ? '尚未取得目标记录。' : 'Target records are not available yet.'),
            findsNothing);
        expect(
            find.text(zh
                ? '已读取普通观察 · 这份快照无目标学习范围'
                : 'Ordinary observations loaded · no learning scope in this snapshot'),
            findsOneWidget);
        expect(
            find.byKey(
                Key(selected ? 'target-detail-empty' : 'target-list-empty')),
            findsNothing);
        final scope = find.byKey(const Key('target-scope-message'));
        await tester.ensureVisible(scope);
        await tester.pumpAndSettle();
        await tester.tap(scope);
        await tester.pumpAndSettle();
        expect(
            find.textContaining(zh
                ? '但已读取原配置的普通观察'
                : 'but ordinary observations of the original profile behavior are loaded'),
            findsOneWidget);
        expect(
            find.textContaining(zh
                ? '当前网络可用或 TLS/HTTP/应用成功'
                : 'current network availability or TLS/HTTP/application success'),
            findsOneWidget);
        // Row facts must not rewrite the global snapshot's flags or fabricate
        // a learning scope to make the display work.
        expect(page.observationOnly, false);
        expect(page.scopeStatus, 'uninitialized');
        expect(page.scope, null);
        expect(page.items.single.observationOnly, true);
        expect(client.clearCalls, isEmpty);
        expect(tester.takeException(), null);
      });
    }
  }

  testWidgets(
      'mixed target preserves both clear entry points and cancellation submits nothing',
      (tester) async {
    final client = TargetEvidenceFixtureClient();
    final operations = client.targetOperations;
    addTearDown(operations.dispose);
    client.firstDetails = targetFixturePage(details: true, items: [
      TargetEvidenceItemView(
          target: targetFixtureSummary(targetFixtureIdentity),
          detail: targetFixtureDetail()),
      ordinarySummary()
    ]);
    await tester.pumpWidget(shell(TargetDetailsPage(
        client: client,
        profile: client.profile,
        target: targetFixtureIdentity,
        connectionControlsBuilder: controls,
        onOpenDiagnostics: () {},
        onChanged: (_) {},
        isCurrentOwner: () => true,
        targetOperations: operations)));
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.byKey(const Key('target-troubleshoot')));
    await tester.tap(find.byKey(const Key('target-troubleshoot')));
    await tester.pumpAndSettle();
    expect(find.textContaining('Manage this target’s retained records'),
        findsOneWidget);
    expect(find.textContaining('Manage saved learning here'), findsNothing);
    await tester
        .ensureVisible(find.byKey(const Key('target-clear-observation')));
    await tester.tap(find.byKey(const Key('target-clear-observation')));
    await tester.pumpAndSettle();
    expect(
        find.text('Clear this target’s connection records?'), findsOneWidget);
    expect(find.textContaining('routing are unchanged'), findsOneWidget);
    expect(find.textContaining('Automatic routing clues are not changed'),
        findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(client.clearCalls, isEmpty);
    await tester.ensureVisible(find.byKey(const Key('target-clear')));
    await tester.tap(find.byKey(const Key('target-clear')));
    await tester.pumpAndSettle();
    expect(find.text('Clear this target’s learned records?'), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(client.clearCalls, isEmpty);
    expect(operations.pending, null);
    expect(tester.takeException(), null);
  });

  testWidgets(
    'ordinary details preserve reported outlets and failure without claiming access success',
    (tester) async {
      final client = TargetEvidenceFixtureClient();
      addTearDown(client.targetOperations.dispose);
      final observed = DateTime(2026, 10, 19, 3, 40, 5).millisecondsSinceEpoch;
      client.firstDetails = ordinaryDetails([
        ordinaryEvent(observedMs: observed, attempt: 'returned-object'),
        ordinaryEvent(
          observedMs: observed + 10000,
          attempt: 'refused-call',
          outcome: 'failed',
          actual: '',
          failure: 'connection_refused',
          ruleSpace: '',
          ruleIndex: null,
          ruleIndexKnown: false,
          resolutionKind: '',
        ),
      ], observed + 90000);
      await tester.pumpWidget(
        shell(
          TargetDetailsPage(
            client: client,
            profile: client.profile,
            target: targetFixtureIdentity,
            connectionControlsBuilder: controls,
            onOpenDiagnostics: () {},
            onChanged: (_) {},
            isCurrentOwner: () => true,
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('2 connection records loaded'), findsOneWidget);
      expect(find.byKey(const Key('target-observation-more')), findsNothing);
      expect(find.textContaining('App access unconfirmed'), findsOneWidget);
      expect(find.text('No usable access records yet'), findsNothing);
      await tester.ensureVisible(find.byKey(const Key('target-observations')));
      await tester.tap(find.byKey(const Key('target-observations')));
      await tester.pumpAndSettle();
      await _expandObservations(tester, 2);
      expect(
        find.text(
          'Adapter-reported outbound: reported-node',
        ),
        findsOneWidget,
      );
      expect(
        find.text(
          'Adapter-reported outbound: Not recorded',
        ),
        findsOneWidget,
      );
      expect(find.text('Failure category: Connection refused'), findsOneWidget);
      expect(find.text('Routing resolution: Runtime rule matched'),
          findsOneWidget);
      expect(find.text('Routing resolution: Resolution category not recorded'),
          findsOneWidget);
      expect(find.text('Rule position: Main runtime table entry 1 (index 0)'),
          findsOneWidget);
      expect(find.text('Rule position: Not recorded'), findsOneWidget);
      expect(find.text('Matched rule type: Not recorded'), findsNWidgets(2));
      expect(find.text('Configuration source at observation: Not recorded'),
          findsNWidgets(2));
      expect(
        find.text('Failure category: No failure reason recorded'),
        findsNothing,
      );
      expect(
        find.text('Adapter result: Adapter returned a connection object'),
        findsOneWidget,
      );
      expect(find.text('Adapter result: Adapter call failed'), findsOneWidget);
      expect(
          find.descendant(
              of: find.byKey(const Key('target-observation-expand')),
              matching: find.text('2026-10-19 03:40:05')),
          findsOneWidget);
      expect(
          find.descendant(
              of: find.byKey(const Key('target-observation-expand')),
              matching: find.text('2026-10-19 03:40:15')),
          findsOneWidget);
      expect(
        find.textContaining('does not confirm optimized routing'),
        findsOneWidget,
      );
      expect(find.textContaining('This TLS check passed'), findsNothing);
      expect(find.textContaining('This HTTP check passed'), findsNothing);
      expect(client.clearCalls, isEmpty);
      expect(tester.takeException(), null);
    },
  );

  for (final language in [AppLanguage.en, AppLanguage.zh]) {
    testWidgets(
        'ordinary historical source and actual rule type stay explicit in ${language.name}',
        (tester) async {
      final client = TargetEvidenceFixtureClient();
      addTearDown(client.targetOperations.dispose);
      final observed = DateTime(2026, 10, 19, 3, 40, 5).millisecondsSinceEpoch;
      client.firstDetails = ordinaryDetails([
        ordinaryEvent(
            observedMs: observed,
            ruleType: 'RuleSet',
            ruleProviderName: 'office-domains',
            configurationSourceKind: 'file',
            configurationSourceName: '出差 2026.yaml'),
        ordinaryEvent(
            observedMs: observed + 10000,
            ruleType: 'Match',
            configurationSourceKind: 'subscription',
            subscriptionUrlSha256: targetFixtureHash),
      ], observed + 90000);
      await tester.pumpWidget(shell(
          TargetDetailsPage(
              client: client,
              profile: client.profile,
              target: targetFixtureIdentity,
              connectionControlsBuilder: controls,
              onOpenDiagnostics: () {},
              onChanged: (_) {},
              isCurrentOwner: () => true),
          language: language));
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.byKey(const Key('target-observations')));
      await tester.tap(find.byKey(const Key('target-observations')));
      await tester.pumpAndSettle();
      await _expandObservations(tester, 2);
      final zh = language == AppLanguage.zh;
      expect(find.text(zh ? '匹配规则类型: 规则集' : 'Matched rule type: Rule set'),
          findsOneWidget);
      expect(
          find.text(
              zh ? '匹配规则类型: 其余流量' : 'Matched rule type: Remaining traffic'),
          findsOneWidget);
      expect(
          find.text(
              zh ? '规则集名称: office-domains' : 'Rule set name: office-domains'),
          findsOneWidget);
      expect(
          find.text(zh
              ? '当时配置来源: 文件导入 · 出差 2026.yaml'
              : 'Configuration source at observation: File import · 出差 2026.yaml'),
          findsOneWidget);
      expect(
          find.text(zh
              ? '当时配置来源: 订阅'
              : 'Configuration source at observation: Subscription'),
          findsOneWidget);
      // The URL hash is available only when a user opens the technical fields.
      expect(find.textContaining('subscription URL SHA-256:'), findsNothing);
      expect(find.textContaining('https://'), findsNothing);
      final technicalFields =
          find.text(zh ? '查看原始观察字段' : 'Inspect observation fields').last;
      await tester.ensureVisible(technicalFields);
      await tester.pumpAndSettle();
      await tester.tap(technicalFields);
      await tester.pumpAndSettle();
      expect(
          find.textContaining('subscription URL SHA-256: $targetFixtureHash'),
          findsOneWidget);
      expect(find.textContaining('rule provider revision: not recorded'),
          findsOneWidget);
      expect(find.textContaining('configuration revision: $targetFixtureHash'),
          findsOneWidget);
      expect(find.textContaining('https://'), findsNothing);
      expect(client.clearCalls, isEmpty);
      expect(tester.takeException(), null);
    });
  }

  for (final language in [AppLanguage.en, AppLanguage.zh]) {
    testWidgets(
        'ordinary snapshot time and retention limits remain distinct from connection evidence in ${language.name}',
        (tester) async {
      final observed = DateTime(2026, 10, 19, 3, 40, 5).millisecondsSinceEpoch;
      final zh = language == AppLanguage.zh;
      final snapshotLine = zh
          ? '回读快照时间: 2026-10-19 03:41:45'
          : 'Read snapshot time: 2026-10-19 03:41:45';
      for (final limit in ['', 'capacity', 'history', 'raw']) {
        final client = TargetEvidenceFixtureClient();
        addTearDown(client.targetOperations.dispose);
        final base = targetFixturePage().retention;
        client.firstDetails = ordinaryDetails([
          ordinaryEvent(observedMs: observed),
        ], observed + 100000,
            retention: TargetRetentionView(
              targetLimit: base.targetLimit,
              targetPathLimit: base.targetPathLimit,
              eventsPerTargetPathLimit: base.eventsPerTargetPathLimit,
              rawEventLimit: base.rawEventLimit,
              capacitySaturated: limit == 'capacity',
              historyTrimmed: limit == 'history',
              rawRetentionSaturated: limit == 'raw',
              retainedScopeOnly: true,
            ));
        await tester.pumpWidget(shell(
            TargetDetailsPage(
              key: ValueKey('ordinary-scope-${language.name}-$limit'),
              client: client,
              profile: client.profile,
              target: targetFixtureIdentity,
              connectionControlsBuilder: controls,
              onOpenDiagnostics: () {},
              onChanged: (_) {},
              isCurrentOwner: () => true,
            ),
            language: language));
        await tester.pumpAndSettle();
        expect(
            find.textContaining(zh
                ? '原配置观察 · 网络待核对 · 应用访问待确认'
                : 'Original-route observations · Network unverified · App access unconfirmed'),
            findsOneWidget);
        expect(
            find.textContaining(zh ? '记录可能不完整' : 'Records may be incomplete'),
            limit.isEmpty ? findsNothing : findsOneWidget);
        expect(find.textContaining(snapshotLine), findsNothing);
        final observations = find.byKey(const Key('target-observations'));
        await tester.ensureVisible(observations);
        await tester.pumpAndSettle();
        await tester.tap(observations);
        await tester.pumpAndSettle();
        await _expandObservations(tester, 1);
        final details =
            find.text(zh ? '范围与保留边界' : 'Scope and retention details');
        await tester.ensureVisible(details);
        await tester.pumpAndSettle();
        await tester.tap(details);
        await tester.pumpAndSettle();
        expect(find.textContaining(snapshotLine), findsOneWidget);
        expect(
            find.descendant(
                of: find.byKey(const Key('target-observation-expand')),
                matching: find.text('2026-10-19 03:40:05')),
            findsOneWidget);
        expect(
            find.text(zh
                ? '来源捕获有效至: 2026-10-19 03:40:25'
                : 'Source capture valid until: 2026-10-19 03:40:25'),
            findsOneWidget);
        expect(
            find.text(zh
                ? '诊断读取有效至: 2026-10-19 03:45:05'
                : 'Diagnostic read valid until: 2026-10-19 03:45:05'),
            findsOneWidget);
        expect(
            find.textContaining(zh
                ? '不是固定统计周期或完整访问历史'
                : 'not a fixed statistics period or complete access history'),
            findsOneWidget);
        expect(client.clearCalls, isEmpty);
        expect(tester.takeException(), null);
      }
    });
  }

  testWidgets(
    'ordinary partial stage rows show sample span separately from snapshot and validity',
    (tester) async {
      tester.view.physicalSize = const Size(393, 650);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final client = TargetEvidenceFixtureClient();
      addTearDown(client.targetOperations.dispose);
      final observed = DateTime(2026, 10, 19, 3, 40, 5).millisecondsSinceEpoch;
      client.firstDetails = ordinaryDetails(
        [
          ordinaryEvent(
            observedMs: observed,
            startedMs: observed,
            stage: 'started',
            outcome: 'pending',
            actual: '',
          ),
          ordinaryEvent(
            observedMs: observed + 10000,
            startedMs: observed,
            stage: 'settled',
          ),
        ],
        observed + 100000,
        total: 3,
      );
      await tester.pumpWidget(
        shell(
          TargetDetailsPage(
            client: client,
            profile: client.profile,
            target: targetFixtureIdentity,
            connectionControlsBuilder: controls,
            onOpenDiagnostics: () {},
            onChanged: (_) {},
            isCurrentOwner: () => true,
          ),
        ),
      );
      await tester.pumpAndSettle();
      final detailsScroll = find.descendant(
          of: find.byKey(const Key('target-details-scroll')),
          matching: find.byType(Scrollable));
      final management = find.byKey(const Key('target-troubleshoot'));
      final observations = find.byKey(const Key('target-observations'));
      await tester.scrollUntilVisible(management, 160,
          scrollable: detailsScroll);
      await tester.pumpAndSettle();
      expect(management.hitTestable(), findsOneWidget);
      await tester.tap(management);
      await tester.pumpAndSettle();
      expect(
        find.textContaining('Manage this target’s retained records'),
        findsOneWidget,
      );
      expect(find.textContaining('Manage saved learning here'), findsNothing);
      expect(find.byKey(const Key('target-detail-count')), findsNothing);
      await tester.scrollUntilVisible(observations, 160,
          scrollable: detailsScroll);
      await tester.pumpAndSettle();
      expect(observations.hitTestable(), findsOneWidget);
      await tester.tap(observations);
      await tester.pumpAndSettle();
      expect(
          find.descendant(
              of: observations, matching: find.text('2 of 3 records loaded')),
          findsOneWidget);
      expect(
        find.text(
          'Loaded records · 2026-10-19 03:40:05 – 03:40:15',
        ),
        findsOneWidget,
      );
      expect(find.text('Attempt started'), findsOneWidget);
      expect(find.textContaining('Attempt settled'), findsOneWidget);
      await _expandObservations(tester, 2);
      expect(
        find.text(
          'Adapter result: No adapter result was recorded at this stage',
        ),
        findsOneWidget,
      );
      expect(
        find.text('Source capture valid until: 2026-10-19 03:40:25'),
        findsOneWidget,
      );
      expect(
        find.text('Diagnostic read valid until: 2026-10-19 03:45:05'),
        findsOneWidget,
      );
      await tester.ensureVisible(find.text('Scope and retention details'));
      await tester.pumpAndSettle();
      expect(find.text('Scope and retention details').hitTestable(),
          findsOneWidget);
      await tester.tap(find.text('Scope and retention details'));
      await tester.pumpAndSettle();
      expect(
        find.textContaining('not a fixed statistics period'),
        findsOneWidget,
      );
      expect(
        find.textContaining('One connection can span several stages'),
        findsOneWidget,
      );
      expect(find.textContaining('Times use this device’s time zone'),
          findsOneWidget);
      expect(
        find.textContaining('Read snapshot time: 2026-10-19 03:41:45'),
        findsOneWidget,
      );
      expect(find.text('Load more evidence'), findsOneWidget);
      expect(client.detailReads, 1);
      expect(client.nextCalls, isEmpty);
      expect(client.clearCalls, isEmpty);
      expect(tester.takeException(), null);
    },
  );
}
