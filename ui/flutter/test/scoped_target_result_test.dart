import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/enhancement_target_cache_page.dart';
import 'package:netpilot/activity/scoped_target_result_panel.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/scoped_target_transfer_models.dart';
import 'package:netpilot/home/adaptive_routing_presentation.dart';
import 'control_v1_enhancement_target_cache_test.dart' show BinaryCacheHost;
import 'support/enhancement_cache_fixtures.dart';
import 'support/product_test_fonts.dart';

const baseline = 'actual-root/original-branch',
    alternate = 'actual-root/alternate-branch';
pb.RuntimeEnhancementTargetTransferPathSummary sample(String candidate,
        {bool trial = false}) =>
    pb.RuntimeEnhancementTargetTransferPathSummary(
        identityKind: 'scoped_branch',
        candidateIdentity: candidate,
        direction: 'proxy',
        sampleCount: 3,
        trialSampleCount: trial ? 3 : 0,
        lowerBytesPerSecond: Int64(65536),
        upperBytesPerSecond: Int64(131072),
        firstObservedUnixMs: Int64(cacheNow),
        lastObservedUnixMs: Int64(cacheNow + 9000),
        minSampleDurationMs: Int64(3000),
        maxSampleDurationMs: Int64(3000),
        consistentIdentity: true,
        adapterChain: ['actual-observed-leaf', 'Original Proxy'],
        requestedAddress: '203.0.113.20');
pb.RuntimeEnhancementTargetTransferEvidence transfer(
    {String state = 'trial_issued',
    bool known = false,
    String lane = 'rank_selected',
    String stage = 'adapter_return',
    bool adopted = false,
    bool zero = false}) {
  final trial = pb.RuntimeEnhancementTargetTransferTrialSummary(
      identitySha256: cacheHash('e'),
      decisionTrialIdentitySha256: cacheHash('f'),
      baselineIdentity: baseline,
      candidateIdentity: alternate,
      issuedAtUnixMs: Int64(cacheNow + 10000),
      validUntilUnixMs: Int64(cacheNow + 60000),
      maxNewConnections: 3,
      maxConcurrentConnections: 1,
      dialTimeoutMs: 1000);
  final value = pb.RuntimeEnhancementTargetTransferEvidence(
      state: state,
      createdAtUnixMs: Int64(cacheNow),
      validUntilUnixMs: Int64(cacheNow + 120000),
      historicalOnly: true,
      comparisonIdentitySha256: adopted ? cacheHash('c') : '',
      requestedDestinationRelation: adopted ? 'same' : '',
      paths: [sample(baseline), if (adopted) sample(alternate, trial: true)],
      trial: trial);
  if (known) {
    value.current = pb.RuntimeEnhancementTargetTransferCurrent(
        sourceCurrent: true,
        permissionCurrent: true,
        receiptCustodyCurrent: true,
        observedAtUnixMs: Int64(cacheNow + 20000),
        trial: pb.RuntimeEnhancementTrialBudgetObservation(
            identitySha256: trial.identitySha256,
            observedAtUnixMs: Int64(cacheNow + 20000),
            usedConnections: zero ? 3 : 1,
            activeConnections: zero ? 0 : 1,
            remainingConnections: zero ? 0 : 2,
            retired: zero));
  }
  if (adopted || lane != 'rank_selected') {
    value.adoptions.add(pb.RuntimeEnhancementTargetTransferAdoption(
        attemptId: 'actual-socket-1',
        stage: stage,
        candidateIdentity: alternate,
        observedAtUnixMs: Int64(cacheNow + 21000),
        adapterChain: ['actual-observed-leaf', 'Original Proxy'],
        uploadBytes: Int64(128),
        downloadBytes: Int64(65536),
        selection: pb.RuntimeEnhancementTargetSelectionFacts(
            rankBasis: adopted
                ? 'target_transfer_preferred'
                : 'transfer_trial_collecting',
            actualAttemptLane: lane,
            selectedCandidateIdentity:
                lane == 'rank_selected' ? alternate : baseline,
            comparisonIdentitySha256:
                adopted && lane == 'rank_selected' ? cacheHash('c') : '',
            trialIdentitySha256:
                lane == 'trial_candidate' ? trial.identitySha256 : '')));
  }
  return value;
}

pb.RuntimeEnhancementTargetCacheEntry entry(
        {String id = 'b',
        String network = 'network-a',
        pb.RuntimeEnhancementTargetTransferEvidence? value}) =>
    cacheEntry(id)
      ..source = cacheSource(network: network)
      ..transfer = value ?? transfer();
pb.RuntimeEnhancementTargetTransferEvidence actualDirectFallbackTransfer(
    {String stage = 'transport_closed'}) {
  final value = transfer(lane: 'ordered_prebusiness_fallback', stage: stage);
  value.adoptions.single.adapterChain
    ..clear()
    ..add('DIRECT');
  value.adoptions.single.selection.rankBasis = 'original_rule_preferred';
  return value;
}

Future<void> render(WidgetTester t, pb.RuntimeEnhancementTargetCacheEntry value,
    {AppLanguage language = AppLanguage.en,
    int nowUnixMs = cacheNow + 22000,
    bool capturedSnapshot = false,
    bool summarizeConfirmedOutcome = false}) async {
  t.view.physicalSize = const Size(393, 873);
  t.view.devicePixelRatio = 1;
  addTearDown(t.view.resetPhysicalSize);
  addTearDown(t.view.resetDevicePixelRatio);
  await t.pumpWidget(AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: Scaffold(
              body: SingleChildScrollView(
                  padding: const EdgeInsets.all(16),
                  child: ScopedTargetResultPanel(
                      record: ScopedTargetTransferRecordView(value),
                      readUnixMs: cacheNow + 22000,
                      capturedSnapshot: capturedSnapshot,
                      summarizeConfirmedOutcome: summarizeConfirmedOutcome,
                      nowUnixMs: nowUnixMs))))));
  await t.pumpAndSettle();
}

Future<void> openTechnical(WidgetTester tester) =>
    openDetails(tester, 'scoped-technical-details:');

Future<void> openDetails(WidgetTester tester, String prefix) async {
  final details = find.byWidgetPredicate(
      (w) => w is ExpansionTile && w.key.toString().contains(prefix));
  await tester.ensureVisible(details);
  await tester.pumpAndSettle();
  await tester
      .tap(find.descendant(of: details, matching: find.byType(ListTile)).first);
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadProductTestFonts);
  test('optional absence is unknown, not false or remaining zero', () {
    final view = ScopedTargetTransferRecordView(entry());
    expect(view.sourceCurrent, isNull);
    expect(view.permissionCurrent, isNull);
    expect(view.receiptCurrent, isNull);
    expect(view.remaining, isNull);
    expect(view.active, isNull);
    expect(view.used, isNull);
    expect(view.budgetRetired, isNull);
    final known = ScopedTargetTransferRecordView(
        entry(value: transfer(known: true, zero: true)));
    expect(known.remaining, 0);
    expect(known.budgetRetired, true);
  });
  test(
      'controlled binary read accepts mandatory Source, opaque IDs and optional transfer facets',
      () async {
    final host = BinaryCacheHost()
      // The captured read occurs after the original adoption, not before it.
      ..now = cacheNow + 21000
      ..read = cacheRead(snapshotUnixMs: cacheNow + 21000, entries: [
        entry(
            value: transfer(known: true, adopted: true)
              ..current.observedAtUnixMs = Int64(cacheNow + 21000))
      ]);
    final page = await host
        .client()
        .enhancementTargetCache
        .read('profile-a', target: cacheTarget);
    final view = ScopedTargetTransferRecordView(page.facts.entries.single);
    expect(view.transfer!.historicalOnly, true);
    expect(view.remaining, 2);
    expect(view.source.originalAdapter, 'Original Proxy');
    expect(view.facts.isFrozen, true);
    expect(host.requests.length, 1);
    expect(host.requests.single.hasMutationRef(), false);
  });
  test(
      'captured Current time is exact while native budget has its own bounded clock',
      () async {
    for (final mutate
        in <void Function(pb.RuntimeEnhancementTargetTransferEvidence)>[
      (v) => v.current.observedAtUnixMs += Int64.ONE,
      (v) => v.current.observedAtUnixMs -= Int64.ONE,
      (v) => v.current.trial.observedAtUnixMs = Int64(cacheNow + 22001),
      (v) => v.current.trial.observedAtUnixMs = Int64(cacheNow + 19999),
      (v) => v.adoptions.single.observedAtUnixMs = Int64(cacheNow + 21001),
    ]) {
      final value = transfer(known: true, adopted: true)
        ..current.observedAtUnixMs = Int64(cacheNow + 21000);
      mutate(value);
      final host = BinaryCacheHost()
        ..now = cacheNow + 21000
        ..read = cacheRead(
            snapshotUnixMs: cacheNow + 21000, entries: [entry(value: value)]);
      await expectLater(host.client().enhancementTargetCache.read('profile-a'),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
  test('cache path layers accept48 with8 candidates, never8 total rows',
      () async {
    final row = entry()..paths.clear();
    for (var c = 0; c < 8; c++) {
      for (final level in [
        'dns',
        'dial',
        'bidirectional',
        'tls',
        'http',
        'application'
      ]) {
        final p = cacheEntry().paths.single.deepCopy()
          ..candidateIdentity = 'actual-branch-$c'
          ..level = level;
        row.paths.add(p);
      }
    }
    final host = BinaryCacheHost()..read = cacheRead(entries: [row]);
    expect(
        (await host.client().enhancementTargetCache.read('profile-a'))
            .facts
            .entries
            .single
            .paths
            .length,
        48);
    row.paths.add(row.paths.first.deepCopy());
    host.read = cacheRead(entries: [row]);
    await expectLater(host.client().enhancementTargetCache.read('profile-a'),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  test(
      'duplicate candidate-layer pair, missing source and guessed opaque identity are rejected',
      () async {
    for (final mutate in <void Function(pb.RuntimeEnhancementTargetCacheEntry)>[
      (v) => v.clearSource(),
      (v) => v.source.clearPublication(),
      (v) => v.paths.single.identityKind = 'node_name',
      (v) => v.paths.add(v.paths.single.deepCopy()),
      (v) => v.source.ruleFingerprint = '',
    ]) {
      final row = entry();
      mutate(row);
      final host = BinaryCacheHost()..read = cacheRead(entries: [row]);
      await expectLater(host.client().enhancementTargetCache.read('profile-a'),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
  test(
      'actual fallback/trialactor may differ fromRankfirst but cannot borrow comparison adoption',
      () {
    for (final lane in [
      'ordered_prebusiness_fallback',
      'trial_candidate',
      'trial_restore_baseline'
    ]) {
      final v = entry(value: transfer(lane: lane));
      final view = ScopedTargetTransferRecordView(v);
      expect(view.transfer!.adoptions.single.candidateIdentity, alternate);
      expect(
          view.transfer!.adoptions.single.selection.selectedCandidateIdentity,
          baseline);
      v.transfer.adoptions.single.selection.comparisonIdentitySha256 =
          cacheHash('c');
      expect(() => ScopedTargetTransferRecordView(v),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
  test(
      'unrelated native budget/current result cannot be mixed into another trial',
      () {
    for (final mutate
        in <void Function(pb.RuntimeEnhancementTargetTransferEvidence)>[
      (v) => v.current.trial.identitySha256 = cacheHash('a'),
      (v) => v.current.trial.remainingConnections = 4,
      (v) => v.current.trial.usedConnections = 3,
      (v) => v.adoptions.add(v.adoptions.single.deepCopy()),
      (v) => v.historicalOnly = false,
      (v) => v.adoptions.single.stage = 'download_completed',
    ]) {
      final v = transfer(known: true, adopted: true);
      mutate(v);
      expect(() => ScopedTargetTransferRecordView(entry(value: v)),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
  testWidgets(
      'issued ceiling and unknown remaining remain separate, no hash is a node label',
      (t) async {
    await render(t, entry());
    expect(find.textContaining('Original issued ceiling'), findsOneWidget);
    expect(find.textContaining('Remaining allowance at last read: Unconfirmed'),
        findsOneWidget);
    expect(find.textContaining('Source at last read: Unconfirmed'),
        findsOneWidget);
    expect(find.textContaining('Original Proxy'), findsOneWidget);
    expect(find.text('actual-root/original-branch'), findsNothing);
    expect(find.textContaining('No correlated actual-use receipt'),
        findsOneWidget);
  });
  testWidgets(
      'Rank-selected correlated attempt is not HTTP/file or live target success',
      (t) async {
    await render(t, entry(value: transfer(known: true, adopted: true)));
    expect(find.text('Adapter returned a connection object'), findsOneWidget);
    expect(find.textContaining('Rank basis: This target’s transfer comparison'),
        findsOneWidget);
    expect(find.textContaining('Attempt method: Rank-selected attempt'),
        findsOneWidget);
    expect(find.textContaining('application success remains unconfirmed'),
        findsOneWidget);
    expect(
        find.textContaining('after comparing transfer records'), findsNothing);
    await openTechnical(t);
    expect(
        find.textContaining(
            'These checks apply to this record at the time it was read.'),
        findsOneWidget);
    expect(
        find.textContaining('remote TCP handshake, TLS, HTTP, file completion'),
        findsOneWidget);
  });
  for (final language in [AppLanguage.zh, AppLanguage.en]) {
    for (final stage in ['transport_progress', 'transport_closed']) {
      testWidgets(
          'actual DIRECT fallback tip is static ${language.name} $stage',
          (t) async {
        final value = entry(value: actualDirectFallbackTransfer(stage: stage));
        final before = value.deepCopy();
        final tipKey =
            ValueKey('scoped-direct-fallback-tip:${value.id}:actual-socket-1');
        final timestamp = DateTime.fromMillisecondsSinceEpoch(cacheNow + 21000)
            .toLocal()
            .toString()
            .split('.')
            .first;
        for (var rebuild = 0; rebuild < 3; rebuild++) {
          await render(t, value, language: language);
          expect(find.byKey(tipKey), findsOneWidget);
          final tip = t.widget<Text>(find.byKey(tipKey));
          expect(
              tip.data,
              contains(language == AppLanguage.zh
                  ? '首选线路未能连接，本次改走「直连」'
                  : 'The first path could not connect. This connection used Direct'));
          expect(tip.data, contains(timestamp));
          expect(
              tip.data,
              isNot(contains(
                  language == AppLanguage.zh ? '访问成功' : 'access succeeded')));
          expect(find.byType(SnackBar), findsNothing);
          expect(find.byType(AlertDialog), findsNothing);
          expect(
              find.textContaining(language == AppLanguage.zh
                  ? '连接对象或字节进展不能证明'
                  : 'A connection object or byte progress cannot establish'),
              findsOneWidget);
        }
        expect(value, before);
      });
    }
    testWidgets('DIRECT fallback tip keeps expired history ${language.name}',
        (t) async {
      final value = entry(value: actualDirectFallbackTransfer());
      final before = value.deepCopy();
      await render(t, value,
          language: language,
          nowUnixMs: cacheNow + 120001,
          capturedSnapshot: true);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '已过期的连接记录 · 首选线路未能连接，本次改走「直连」'
              : 'Expired connection record · The first path could not connect. This connection used Direct'),
          findsOneWidget);
      expect(
          find.text(language == AppLanguage.zh
              ? '这份传输历史已过期'
              : 'This transfer history expired'),
          findsOneWidget);
      await openTechnical(t);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '核对结果来自采集这条记录时的快照'
              : 'These checks were captured with this record'),
          findsOneWidget);
      expect(value, before);
    });
  }
  for (final language in [AppLanguage.zh, AppLanguage.en]) {
    testWidgets(
        'a new connection samples a route without claiming a speed win ($language)',
        (t) async {
      final zh = language == AppLanguage.zh;
      final value = entry(value: sampledTransfer());
      await render(t, value,
          language: language, summarizeConfirmedOutcome: true);
      expect(
          find.text(
              zh ? 'NetPilot · 新连接取样' : 'NetPilot · New connection sample'),
          findsOneWidget);
      expect(find.text(zh ? '实际出口' : 'Actual route'), findsOneWidget);
      expect(find.text(zh ? '直连' : 'Direct'), findsOneWidget);
      expect(
          find.textContaining(
              zh ? '暂不能判断哪条更快' : 'too early to tell which is faster'),
          findsOneWidget);
      expect(
          find.text(zh ? '已按传输表现选路' : 'Route selected using transfer evidence'),
          findsNothing);
      await render(t, value, language: language);
      expect(
          find.textContaining(
              zh ? '新连接取样 · 直连' : 'New connection sample · Direct'),
          findsOneWidget);
      expect(
          find.textContaining(zh
              ? '排序依据: 用新连接比较已授权线路'
              : 'Rank basis: New connections help compare authorized routes'),
          findsOneWidget);
      expect(t.takeException(), isNull);
    });
  }
  testWidgets('fallback and inconclusive attempts cannot claim a sampled route',
      (t) async {
    final fallback = sampledTransfer(originalProxy: true);
    fallback.adoptions.single.selection
      ..actualAttemptLane = 'ordered_prebusiness_fallback'
      ..selectedCandidateIdentity = 'DIRECT';
    await render(t, entry(value: fallback), summarizeConfirmedOutcome: true);
    expect(find.text('NetPilot · Backup path'), findsOneWidget);
    expect(find.text('Actual route'), findsOneWidget);
    expect(find.text('Original Proxy → Node 1'), findsOneWidget);
    expect(find.textContaining('New connection sample'), findsNothing);
    for (final incomplete in [
      sampledTransfer()..adoptions.single.clearDownloadBytes(),
      sampledTransfer()..adoptions.single.stage = 'adapter_return',
      sampledTransfer()..adoptions.single.adapterChain.clear(),
    ]) {
      await render(t, entry(value: incomplete),
          summarizeConfirmedOutcome: true);
      expect(find.textContaining('New connection sample'), findsNothing);
      expect(find.text('Actual route'), findsNothing);
    }
  });
  testWidgets('proxy fallback names the observed chain and pre-business cause',
      (t) async {
    final value = transfer(
        lane: 'ordered_prebusiness_fallback', stage: 'transport_closed');
    value.adoptions.single.adapterChain
      ..clear()
      ..addAll(['备选节点', '备选代理组']);
    await render(t, entry(value: value), language: AppLanguage.zh);
    final latest = find.textContaining('首选线路未能连接，本次改走「备选代理组 → 备选节点」');
    expect(latest, findsOneWidget);
    expect(t.getTopLeft(latest).dy,
        lessThan(t.getTopLeft(find.textContaining('原发放上限')).dy));
    expect(find.textContaining('NetPilot 对比传输记录后选了'), findsNothing);

    value.adoptions.single.candidateIdentity = baseline;
    await render(t, entry(value: value), language: AppLanguage.zh);
    expect(find.textContaining('本次改走'), findsNothing);
  });

  for (final delay in [0, 1]) {
    testWidgets(
        'a later or simultaneous failure cannot inherit a fallback ($delay)',
        (t) async {
      final v = actualDirectFallbackTransfer();
      final failed = v.adoptions.single.deepCopy()
        ..attemptId = 'newer-failure'
        ..observedAtUnixMs = Int64(cacheNow + 21000 + delay)
        ..stage = 'adapter_error'
        ..clearUploadBytes()
        ..clearDownloadBytes()
        ..adapterChain.clear();
      v.adoptions.add(failed);
      await render(t, entry(value: v), summarizeConfirmedOutcome: true);
      expect(find.text('NetPilot · Backup path'), findsNothing);
      expect(find.text('Actual route'), findsNothing);
      expect(
          find.textContaining(
              delay == 0 ? 'Several attempts share' : 'Could not connect'),
          findsOneWidget);
      expect(find.textContaining('This connection used Direct'), findsNothing);
      await openDetails(t, 'scoped-transfer-details:');
      expect(find.textContaining('This attempt did not obtain a connection'),
          findsOneWidget);
      expect(
          find.textContaining('This connection used Direct'), findsOneWidget);
    });
  }
  testWidgets('transfer preference needs observed traffic and exact comparison',
      (t) async {
    final value = transfer(
        state: 'comparison_ready', adopted: true, stage: 'transport_progress');
    final selection = value.adoptions.single.selection;
    const confirmed =
        'NetPilot chose Original Proxy → actual-observed-leaf after comparing transfer records';
    await render(t, entry(value: value));
    expect(find.textContaining(confirmed), findsOneWidget);
    expect(
        find.textContaining('The first path could not connect'), findsNothing);

    selection.comparisonIdentitySha256 = cacheHash('d');
    await render(t, entry(value: value));
    expect(find.textContaining(confirmed), findsNothing);

    selection.comparisonIdentitySha256 = cacheHash('c');
    value.adoptions.single.downloadBytes = Int64.ZERO;
    await render(t, entry(value: value));
    expect(find.textContaining(confirmed), findsNothing);
  });
  const consistencyReason = 'transfer_consistency_preferred';
  pb.RuntimeEnhancementTargetTransferEvidence consistentDownload() => transfer(
      state: 'comparison_ready', adopted: true, stage: 'transport_closed')
    ..adoptions.single.selection.rankBasis = consistencyReason;

  for (final language in [AppLanguage.zh, AppLanguage.en]) {
    testWidgets(
        'typical download rate shows the bound exit in ${language.name}',
        (t) async {
      final strings = AppStrings(language);
      final record = entry(value: consistentDownload());
      await render(t, record,
          language: language, summarizeConfirmedOutcome: true);
      expect(find.text(strings.isZh ? '实际出口' : 'Actual route'), findsOneWidget);
      expect(
          find.text('Original Proxy → actual-observed-leaf'), findsOneWidget);
      expect(
          find.textContaining(
              strings.isZh ? '访问结果待确认' : 'Access result unconfirmed'),
          findsOneWidget);
      final details =
          find.byKey(ValueKey('scoped-transfer-details:${record.id}'));
      await t.ensureVisible(details);
      await t.pumpAndSettle();
      await t.tap(details);
      await t.pumpAndSettle();
      expect(
          find.textContaining(strings.isZh
              ? '排序依据: 多次下载的典型速率更高'
              : 'Rank basis: Higher typical download rate'),
          findsOneWidget);
      expect(strings.cacheReason(consistencyReason),
          contains(strings.isZh ? '中位速率' : 'median download rate'));
      final summary = adaptiveRoutingConclusionBody(
          strings, AdaptiveRoutingConclusion.ruleRouting);
      expect(
          summary,
          contains(strings.isZh
              ? '仅限已明确授权'
              : 'limited to explicitly authorized scopes'));
      expect(
          '${strings.cacheReason(consistencyReason)} $summary',
          isNot(matches(
              RegExp('最快|绝对最优|fastest|guaranteed', caseSensitive: false))));
    });
  }
  testWidgets('a typical rate cannot borrow a previous comparison or a dial',
      (t) async {
    for (final change
        in <void Function(pb.RuntimeEnhancementTargetTransferAdoption)>[
      (a) => a.selection.comparisonIdentitySha256 = cacheHash('d'),
      (a) => a.selection.clearComparisonIdentitySha256(),
      (a) => a.stage = 'adapter_return',
      (a) => a.downloadBytes = Int64.ZERO,
    ]) {
      final value = consistentDownload();
      change(value.adoptions.single);
      await render(t, entry(value: value), summarizeConfirmedOutcome: true);
      expect(find.text('Route selected using transfer evidence'), findsNothing);
      expect(find.text('Actual route'), findsNothing);
      final reason =
          find.textContaining('Rank basis: Higher typical download rate');
      if (reason.evaluate().isEmpty) {
        await openDetails(t, 'scoped-transfer-details:');
      }
      expect(reason, findsOneWidget);
    }
  });
  test('a typical rate with an invalid comparison or candidate is rejected',
      () {
    for (final change
        in <void Function(pb.RuntimeEnhancementTargetSelectionFacts)>[
      (s) => s.comparisonIdentitySha256 = 'invalid',
      (s) => s.selectedCandidateIdentity = baseline,
    ]) {
      final value = consistentDownload();
      change(value.adoptions.single.selection);
      expect(() => ScopedTargetTransferRecordView(entry(value: value)),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
  testWidgets(
      'target details gives exact fallback a headline and folds evidence',
      (t) async {
    final value = entry(value: actualDirectFallbackTransfer());
    await render(t, value,
        language: AppLanguage.zh,
        capturedSnapshot: true,
        summarizeConfirmedOutcome: true);
    expect(find.text('NetPilot · 备用接管'), findsOneWidget);
    expect(find.textContaining('首选线路未能连接，这次用了获准的备用线路。'), findsOneWidget);
    expect(find.text('Original Proxy'), findsOneWidget);
    expect(find.text('直连'), findsOneWidget);
    expect(find.text('原配置出口'), findsOneWidget);
    expect(find.text('实际出口'), findsOneWidget);
    expect(
        find.text(DateTime.fromMillisecondsSinceEpoch(cacheNow + 21000)
            .toLocal()
            .toString()
            .substring(11, 19)),
        findsOneWidget);
    expect(find.textContaining('访问结果待确认'), findsOneWidget);
    final details = find.byKey(ValueKey('scoped-transfer-details:${value.id}'));
    expect(find.textContaining('读取时的回执有效性'), findsNothing);
    expect(find.textContaining('尝试方式'), findsNothing);
    await t.ensureVisible(details);
    await t.pumpAndSettle();
    await t.tap(details);
    await t.pumpAndSettle();
    expect(find.textContaining('读取时的回执有效性'), findsNothing);
    expect(find.textContaining('尝试方式: 业务发送前的有序备选'), findsOneWidget);
    await openTechnical(t);
    expect(find.textContaining('读取时的回执有效性'), findsOneWidget);
    expect(find.text('Original Proxy'), findsOneWidget);
    expect(t.takeException(), isNull);
  });
  testWidgets(
      'target details keeps evidence status when no exact outcome exists',
      (t) async {
    await render(t, entry(), summarizeConfirmedOutcome: true);
    expect(find.text('A finite trial was issued'), findsOneWidget);
    expect(find.text('NetPilot · Backup path'), findsNothing);
    expect(find.text('Route selected using transfer evidence'), findsNothing);
    expect(find.textContaining('No correlated actual-use receipt'),
        findsOneWidget);
  });
  final directFallbackNegativeCases =
      <String, void Function(pb.RuntimeEnhancementTargetTransferEvidence)>{
    'adapter object only': (v) => v.adoptions.single.stage = 'adapter_return',
    'opened object only': (v) => v.adoptions.single.stage = 'transport_opened',
    'failed attempt': (v) => v.adoptions.single.stage = 'adapter_error',
    'rank selected': (v) {
      final a = v.adoptions.single;
      a.selection
        ..actualAttemptLane = 'rank_selected'
        ..selectedCandidateIdentity = a.candidateIdentity;
    },
    'trial candidate': (v) =>
        v.adoptions.single.selection.actualAttemptLane = 'trial_candidate',
    'restored trial baseline': (v) => v.adoptions.single.selection
        .actualAttemptLane = 'trial_restore_baseline',
    'unchanged actual candidate': (v) => v.adoptions.single.candidateIdentity =
        v.adoptions.single.selection.selectedCandidateIdentity,
    'proxy egress': (v) => v.adoptions.single.adapterChain
      ..clear()
      ..add('Actual Proxy'),
    'ambiguous DIRECT chain': (v) =>
        v.adoptions.single.adapterChain.add('Actual Proxy'),
    'missing actual chain': (v) => v.adoptions.single.adapterChain.clear(),
    'zero upload': (v) => v.adoptions.single.uploadBytes = Int64.ZERO,
    'zero download': (v) => v.adoptions.single.downloadBytes = Int64.ZERO,
    'plan and current permission only': (v) {
      v.adoptions.clear();
      v.current = pb.RuntimeEnhancementTargetTransferCurrent(
          sourceCurrent: true,
          permissionCurrent: true,
          observedAtUnixMs: Int64(cacheNow + 20000));
    },
  };
  for (final testCase in directFallbackNegativeCases.entries) {
    testWidgets('DIRECT fallback tip excludes ${testCase.key}', (t) async {
      final value = actualDirectFallbackTransfer();
      testCase.value(value);
      await render(t, entry(value: value));
      expect(
          find.textContaining(
              'The first path could not connect. This connection used Direct'),
          findsNothing);
    });
  }
  for (final language in [AppLanguage.zh, AppLanguage.en]) {
    testWidgets('retained baseline is honest and localized ${language.name}',
        (t) async {
      final value = transfer(state: 'comparison_ready', adopted: true);
      value.adoptions.single.candidateIdentity = baseline;
      value.adoptions.single.selection
        ..rankBasis = 'transfer_baseline_retained'
        ..selectedCandidateIdentity = baseline;
      await render(t, entry(value: value), language: language);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '未证实下载更快，保持现有路径'
              : 'No confirmed transfer improvement; keeping the established path'),
          findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '排序依据未确认'
              : 'Rank basis unconfirmed'),
          findsNothing);
      expect(value.adoptions.single.selection.comparisonIdentitySha256,
          cacheHash('c'));
    });
  }
  testWidgets(
      'trial candidate displays actual lane separately and neverclaims comparison adoption',
      (t) async {
    await render(t, entry(value: transfer(lane: 'trial_candidate')));
    expect(find.textContaining('Attempt method: Finite trial candidate'),
        findsOneWidget);
    expect(find.textContaining('linked to this comparison'), findsNothing);
    expect(find.textContaining('remaining allowance'),
        findsNothing); // Never a lower-case invented sentence.
  });
  testWidgets(
      'valid source and permission without receipt custody cannot imply trial credit',
      (t) async {
    final value = transfer(known: true)
      ..current.receiptCustodyCurrent = false
      ..current.clearTrial();
    await render(t, entry(value: value));
    expect(find.textContaining('Source at last read: Valid'), findsOneWidget);
    expect(
        find.textContaining('Permission at last read: Valid'), findsOneWidget);
    await openTechnical(t);
    expect(find.textContaining('Receipt validity at last read: Not valid'),
        findsOneWidget);
    expect(find.textContaining('Remaining allowance at last read: Unconfirmed'),
        findsOneWidget);
    expect(
        find.textContaining('Original trial retired at last read: Unconfirmed'),
        findsOneWidget);
  });
  testWidgets(
      'stopped trial and genuine zero budget remain history, not a successful route',
      (t) async {
    final value = transfer(
        state: 'trial_stopped',
        known: true,
        zero: true,
        lane: 'trial_candidate',
        stage: 'adapter_error')
      ..withdrawal = pb.RuntimeEnhancementTargetTransferWithdrawal(
          reasonCode: 'dial_timeout',
          attemptId: 'candidate-attempt',
          observedAtUnixMs: Int64(cacheNow + 20000));
    await render(t, entry(value: value));
    expect(find.text('This trial was stopped'), findsOneWidget);
    expect(find.textContaining('Remaining allowance at last read: 0'),
        findsOneWidget);
    expect(find.textContaining('Original trial retired at last read: Retired'),
        findsOneWidget);
    expect(find.textContaining('exhausted its budget'), findsOneWidget);
    expect(
        find.text('This attempt did not obtain a connection'), findsOneWidget);
    expect(find.textContaining('unreachable'), findsNothing);
    expect(find.textContaining('download failed'), findsNothing);
    expect(find.textContaining('Original issued ceiling: 3'), findsOneWidget);
    expect(find.textContaining('linked to this comparison'), findsNothing);
  });
  testWidgets('retired preference is distinct from comparison readiness',
      (t) async {
    final value = transfer(state: 'preference_retired', adopted: true)
      ..withdrawal = pb.RuntimeEnhancementTargetTransferWithdrawal(
          reasonCode: 'contrary_active_progress',
          comparisonIdentitySha256: cacheHash('c'),
          observedAtUnixMs: Int64(cacheNow + 21000));
    // A retired preference requires an actual later ordinary review cohort,
    // not just a status string plus a withdrawal label.
    value.reviewPaths.add(sample(alternate)
      ..firstObservedUnixMs = Int64(cacheNow + 11000)
      ..lastObservedUnixMs = Int64(cacheNow + 20000)
      ..lowerBytesPerSecond = Int64(32768)
      ..upperBytesPerSecond = Int64(65536));
    await render(t, entry(value: value));
    expect(find.text('The original comparison preference was withdrawn'),
        findsOneWidget);
    expect(find.textContaining('no longer support the original advantage'),
        findsOneWidget);
    expect(find.textContaining('application success remains unconfirmed'),
        findsOneWidget);
  });
  testWidgets(
      'unknown rank basis remains unknown and expiry does not renew quota',
      (t) async {
    final value = transfer(state: 'trial_expired', adopted: true)
      ..adoptions.single.selection.rankBasis = 'future_reason_code';
    await render(t, entry(value: value));
    expect(find.text('The original trial deadline ended'), findsOneWidget);
    expect(find.textContaining('Rank basis: Rank basis unconfirmed'),
        findsOneWidget);
    expect(find.textContaining('Remaining allowance at last read: Unconfirmed'),
        findsOneWidget);
    final original = value.trial.deepCopy();
    await t.pump(const Duration(minutes: 5));
    expect(value.trial, original);
    expect(find.textContaining('Remaining allowance at last read: Unconfirmed'),
        findsOneWidget);
  });
  testWidgets('inconsistent path does not display first-sample chain or origin',
      (t) async {
    final value = transfer()
      ..paths.single.consistentIdentity = false
      ..paths.single.adapterChain.clear()
      ..paths.single.requestedAddress = '';
    await render(t, entry(value: value));
    final disclosure = find.text('View transfer segments');
    await t.ensureVisible(disclosure);
    await t.tap(disclosure);
    await t.pumpAndSettle();
    expect(find.textContaining('Path identity differs'), findsOneWidget);
    expect(find.textContaining('Observed egress chain'), findsNothing);
    expect(
        find.textContaining(
            'Requested address (not confirmed origin): Unconfirmed'),
        findsOneWidget);
    expect(find.textContaining('no transfer comparison'), findsNothing);
  });
  for (final language in AppLanguage.values) {
    testWidgets(
        'normal default-font ${language.name} touch keyboard and source semantics',
        (t) async {
      final semantics = t.ensureSemantics();
      await render(t, entry(value: transfer(adopted: true)),
          language: language);
      final disclosure =
          find.text(language == AppLanguage.zh ? '技术细节' : 'Technical details');
      await t.ensureVisible(disclosure);
      await t.tap(disclosure);
      await t.pumpAndSettle();
      expect(
          find.textContaining('actual-root/original-branch'), findsOneWidget);
      expect(
          find.textContaining(
              language == AppLanguage.zh ? '不是节点名称' : 'not node name'),
          findsOneWidget);
      await t.sendKeyEvent(LogicalKeyboardKey.tab);
      await t.pump();
      expect(FocusManager.instance.primaryFocus?.hasFocus, true);
      expect(FocusManager.instance.primaryFocus,
          isNot(same(FocusManager.instance.rootScope)));
      expect(t.takeException(), isNull);
      expect(
          find.bySemanticsIdentifier(
              'netpilot.scoped-result.${cacheHash('b')}'),
          findsOneWidget);
      semantics.dispose();
    });
  }
  testWidgets(
      'same endpoint distinct record/source rows remain independent through normal history page',
      (t) async {
    final client = CacheFixtureClient()
      ..response = cacheRead(
          entries: [entry(id: 'b'), entry(id: 'c', network: 'network-b')]);
    final operations = TargetOperationCoordinator(
        store: CacheIntentStore(),
        clearClient: null,
        verificationClient: null,
        enhancementCacheClient: client);
    await operations.refresh();
    t.view.physicalSize = const Size(1000, 2400);
    t.view.devicePixelRatio = 1;
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    await t.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: EnhancementTargetCachePageWidget(
                client: client,
                operations: operations,
                profileId: 'profile-a',
                profileName: 'Original',
                target: cacheTarget,
                isCurrent: () => true,
                nowMs: () => cacheNow + 22000))));
    await t.pumpAndSettle();
    expect(find.byType(ScopedTargetResultPanel), findsNWidgets(2));
    expect(client.reads, 1);
    expect(client.sends, 0);
    expect(client.prepares, 0);
    await t.pumpWidget(const SizedBox());
    operations.dispose();
  });
}
