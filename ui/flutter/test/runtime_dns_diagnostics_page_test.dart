import 'dart:async';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/runtime_dns_diagnostics_page.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/runtime_dns_models.dart';
import 'support/product_test_fonts.dart';

const revision =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
ProfileView profile([String id = 'profile-a']) => ProfileView.fromJson({
      'id': id,
      'source_name': '$id.yaml',
      'content_sha256': revision,
    });
pb.RuntimeDNSCaptureSource source([int generation = 1]) =>
    pb.RuntimeDNSCaptureSource(
        captureId: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
        ownerEpoch: 'rm1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa:1',
        artifactSha256: revision,
        androidNetworkGeneration: Int64(generation),
        networkGeneration: Int64(generation),
        dnsEpoch: Int64(generation),
        networkContextId: 'network-$generation',
        dnsContextId: 'dns-$generation');
pb.RuntimeDNSRetainedRecord record(int now,
        {String host = 'example.com',
        String operation = 'dns:1',
        String failure = 'timeout',
        String phase = 'dns_exchange',
        String outcome = 'failed',
        String context = '',
        String cache = 'not_checked',
        int age = 1000,
        int query = 1}) =>
    pb.RuntimeDNSRetainedRecord(
        reportScope: pb.RuntimeDNSReportScope(
            profileId: 'profile-a',
            configurationRevision: revision,
            currentCaptureSource: source()),
        event: pb.RuntimeDNSEvent(
            source: source(),
            schemaVersion: 1,
            operationId: operation,
            host: host,
            phase: phase,
            stage: 'completed',
            queryType: query,
            queryClass: 1,
            startedUnixNs: Int64(now - age - 10) * Int64(1000000),
            observedUnixNs: Int64(now - age) * Int64(1000000),
            endedUnixNs: Int64(now - age) * Int64(1000000),
            outcome: outcome,
            failureKind: failure,
            contextState: context,
            cacheState: cache),
        retainedAtUnixMs: Int64(now),
        evidenceClass: 'configured_resolver_result');

class DnsHost implements DnsDiagnosticsClientPort {
  int now = 1800000000000;
  int prepares = 0, begins = 0, finishes = 0, closes = 0;
  final reads = <String?>[],
      queries = <DnsRecoveryCommandView>[],
      cancels = <DnsRecoveryCommandView>[];
  final spent = <String>{};
  late List<pb.RuntimeDNSRetainedRecord> records = [record(now)];
  DnsRecoveryCommandView? command;
  DnsRecoveryReceiptView? receipt;
  Completer<DnsRecoveryReceiptView>? beginReply;
  Completer<DnsEvidencePageView>? readReply;
  bool failBegin = false, badContinuation = false;
  String queryDisposition = 'running', cancelDisposition = 'running';
  @override
  DnsRecoveryCommandView? get retainedCommand => command;
  @override
  DnsRecoveryReceiptView? get retainedReceipt => receipt;
  DnsEvidencePageView page(
          {String snapshot = 'dns-snapshot',
          int offset = 0,
          String next = '',
          List<pb.RuntimeDNSRetainedRecord>? items}) =>
      DnsEvidencePageView(pb.ReadRuntimeDNSEvidenceResponse(
          profileId: 'profile-a',
          configurationRevision: revision,
          historicalScopeOnly: true,
          snapshotId: snapshot,
          snapshotUnixMs: Int64(now),
          offset: offset,
          totalRetainedRecords: records.length,
          nextPageToken: next,
          complete: next.isEmpty,
          records: items ?? records));
  @override
  Future<DnsEvidencePageView> read(String id, {String? pageToken}) async {
    reads.add(pageToken);
    if (readReply != null) return readReply!.future;
    if (pageToken != null && badContinuation) {
      return page(
          snapshot: 'foreign-snapshot',
          offset: 1,
          items: [record(now, host: 'foreign.example')]);
    }
    return page();
  }

  @override
  bool canPrepare(DnsRetainedRecordView trigger) =>
      command == null &&
      trigger.eligibleTriggerAt(now) &&
      !spent.contains(trigger.operationId);
  @override
  DnsRecoveryCommandView prepare(
      {required DnsRetainedRecordView trigger, required String recoveryId}) {
    if (!canPrepare(trigger)) throw StateError('trigger not available');
    prepares++;
    return DnsRecoveryCommandView(pb.RuntimeDNSRecoveryBegin(
        ticket: pb.RuntimeDNSRecoveryTicket(
            recoveryId: recoveryId, source: trigger.facts.event.source),
        profileId: trigger.profileId,
        triggerOperationId: trigger.operationId,
        candidateId: 'configured_default',
        host: trigger.host,
        queryType: trigger.queryType,
        deadlineUnixMs: Int64(now + 5000),
        maxExchanges: 4));
  }

  DnsRecoveryReceiptView result(DnsRecoveryCommandView c, String disposition) =>
      DnsRecoveryReceiptView(
          pb.RecoverRuntimeDNSResponse(
              ticket: c.facts.ticket,
              profileId: c.profileId,
              triggerOperationId: c.facts.triggerOperationId,
              candidateId: 'configured_default',
              disposition: disposition,
              reasonCode: disposition == 'applied'
                  ? 'native_cache_cas'
                  : disposition == 'not_found'
                      ? 'host_receipt_unavailable'
                      : 'admitted',
              cacheApplied: disposition == 'applied',
              exchangeAttempts: disposition == 'applied' ? 1 : 0),
          command: c);
  DnsRecoveryReceiptView keep(DnsRecoveryReceiptView value) {
    if (command == value.command && receipt?.terminal != true) receipt = value;
    return value;
  }

  @override
  Future<DnsRecoveryReceiptView> begin(DnsRecoveryCommandView c) async {
    begins++;
    command = c;
    spent.add(c.facts.triggerOperationId);
    if (failBegin) throw TimeoutException('original Begin reply unavailable');
    return keep(
        beginReply == null ? result(c, 'running') : await beginReply!.future);
  }

  @override
  Future<DnsRecoveryReceiptView> query(DnsRecoveryCommandView c) async {
    queries.add(c);
    return keep(result(c, queryDisposition));
  }

  @override
  Future<DnsRecoveryReceiptView> cancel(DnsRecoveryCommandView c) async {
    cancels.add(c);
    return keep(result(c, cancelDisposition));
  }

  @override
  void finish(DnsRecoveryCommandView c) {
    if (command != c || receipt?.terminal != true) {
      throw StateError('not terminal');
    }
    finishes++;
    command = null;
    receipt = null;
  }

  @override
  void closeLocalTracking(DnsRecoveryCommandView c) {
    if (command != c || now < c.deadlineUnixMs || receipt?.terminal == true) {
      throw StateError('not closable');
    }
    closes++;
    command = null;
    receipt = null;
  }
}

Widget app(DnsHost host,
        {AppLanguage language = AppLanguage.en,
        bool Function()? owner,
        ValueNotifier<int>? authority,
        ProfileView? selected,
        VoidCallback? stop}) =>
    AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Builder(
                builder: (context) => Scaffold(
                    body: TextButton(
                        onPressed: () => Navigator.of(context).push<void>(
                            MaterialPageRoute(
                                builder: (_) => RuntimeDnsDiagnosticsPage(
                                    client: host,
                                    profile: selected ?? profile(),
                                    configurationRevision: revision,
                                    isCurrentOwner: owner ?? () => true,
                                    authority: authority,
                                    nowMs: () => host.now,
                                    connectionControlsBuilder: (context,
                                            {required localOperationInProgress,
                                            required compact}) =>
                                        Visibility(
                                            visible: ModalRoute.of(context)?.isCurrent ?? true,
                                            child: TextButton(key: const Key('dns-test-stop'), onPressed: stop ?? () {}, child: const Text('Safe Stop')))))),
                        child: const Text('Open DNS'))))));
Future<void> open(WidgetTester tester, DnsHost host,
    {AppLanguage language = AppLanguage.en,
    bool Function()? owner,
    ValueNotifier<int>? authority,
    VoidCallback? stop}) async {
  addTearDown(() async {
    await tester.pumpWidget(const SizedBox.shrink());
  });
  await tester.pumpWidget(app(host,
      language: language, owner: owner, authority: authority, stop: stop));
  await tester.tap(find.text('Open DNS'));
  await tester.pumpAndSettle();
}

Future<void> tap(WidgetTester tester, Key key) async {
  await tester.ensureVisible(find.byKey(key));
  await tester.pumpAndSettle();
  await tester.tap(find.byKey(key));
  await tester.pumpAndSettle();
}

Future<void> review(WidgetTester tester) =>
    tap(tester, const ValueKey('dns-review-0'));
Future<void> begin(WidgetTester tester) async {
  await review(tester);
  await tap(tester, const Key('dns-recovery-confirm'));
}

void viewport(WidgetTester tester) {
  tester.view.physicalSize = const Size(393, 873);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

const obscuredHost = 'alpha.business.5ddc5c616b7fa896.targetlab.test';
List<pb.RuntimeDNSRetainedRecord> recordsWithObscuredFailure(DnsHost host) => [
      for (var i = 0; i < 3; i++)
        record(host.now,
            host: obscuredHost,
            operation: 'dns:context-$i',
            context: 'context_unavailable',
            age: 1000 + i * 1000,
            cache: i == 0 ? 'not_checked' : 'miss'),
      record(host.now,
          host: obscuredHost,
          operation: 'dns:original-failure',
          age: 6000,
          failure: 'resolver_failure',
          cache: 'miss'),
    ];

void main() {
  testWidgets(
      'DNS waits for the push and shows an empty state only after an empty reply',
      (tester) async {
    final host = DnsHost()
      ..records = []
      ..readReply = Completer();
    await tester.pumpWidget(app(host));
    await tester.tap(find.text('Open DNS'));
    await tester.pump();
    final empty = find.text('No retained DNS records');
    expect(host.reads, isEmpty);
    expect(empty, findsNothing);
    await tester.pump(const Duration(milliseconds: 350));
    await tester.pump();
    expect(host.reads, [null]);
    await tester.pump(const Duration(milliseconds: 200));
    expect(find.byKey(const Key('experience-load-skeleton')), findsOneWidget);
    expect(empty, findsNothing);
    host.readReply!.complete(host.page());
    await tester.pumpAndSettle();
    expect(empty, findsOneWidget);
    expect(find.byKey(const Key('experience-load-skeleton')), findsNothing);
  });
  setUpAll(loadProductTestFonts);
  testWidgets(
      'DNS records build on demand, filter, and copy the displayed hostname',
      (tester) async {
    viewport(tester);
    final host = DnsHost();
    host.records = List.generate(
        150,
        (i) => record(host.now,
            host: 'host-$i.test',
            operation: 'dns:$i',
            outcome: i.isEven ? 'failed' : 'resolved'));
    final writes = <String>[];
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') {
        writes.add(call.arguments['text'] as String);
      }
      return null;
    });
    addTearDown(() =>
        messenger.setMockMethodCallHandler(SystemChannels.platform, null));
    await open(tester, host);
    final scroll = tester
        .widget<CustomScrollView>(find.byKey(const Key('dns-records-scroll')));
    expect(scroll.keyboardDismissBehavior,
        ScrollViewKeyboardDismissBehavior.onDrag);
    expect(find.byKey(const ValueKey('dns-record-0')), findsOneWidget);
    expect(find.byKey(const ValueKey('dns-record-148')), findsNothing);
    expect(find.byKey(const ValueKey('dns-record-149')), findsNothing);
    expect(find.text('Showing 150 of 150 records'), findsOneWidget);
    await tester.enterText(
        find.byKey(const Key('dns-diagnostics-search')), 'HOST-149');
    await tester.pumpAndSettle();
    expect(find.text('Showing 1 of 150 records'), findsOneWidget);
    final row = find.byKey(const ValueKey('dns-record-149'));
    final copy =
        find.descendant(of: row, matching: find.byTooltip('Copy hostname'));
    await tester.ensureVisible(copy);
    await tester.pumpAndSettle();
    final size = tester.getSize(copy);
    expect(size.width, greaterThanOrEqualTo(48));
    expect(size.height, greaterThanOrEqualTo(48));
    await tester.tap(copy);
    await tester.pumpAndSettle();
    expect(writes, ['host-149.test']);
    expect(find.text('Hostname copied'), findsOneWidget);
    expect(host.reads, [null]);
    expect(host.begins, 0);
  });
  for (final size in [const Size(360, 640), const Size(1070, 760)]) {
    for (final scale in [1.0, 1.3]) {
      for (final language in AppLanguage.values) {
        testWidgets(
            'filters retained DNS records at $size / $scale / ${language.name}',
            (tester) async {
          tester.view.devicePixelRatio = 1;
          tester.view.physicalSize = size;
          tester.platformDispatcher.textScaleFactorTestValue = scale;
          addTearDown(tester.view.reset);
          addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
          final zh = language == AppLanguage.zh;
          final host = DnsHost();
          final resolved = record(host.now,
              host: 'cache.example',
              query: 28,
              outcome: 'resolved',
              failure: '',
              operation: 'dns:2');
          resolved.event.addresses.add('2001:db8::42');
          final failed = record(host.now, host: 'edge.example');
          failed.event
            ..addressesOmitted = true
            ..addresses.add('192.0.2.123');
          host.records = [failed, resolved];
          await open(tester, host, language: language);
          final field = find.byKey(const Key('dns-diagnostics-search'));
          Finder count(int n) =>
              find.text(zh ? '显示 $n / 共 2 条' : 'Showing $n of 2 records');
          final clearLabel = zh ? '清除筛选' : 'Clear filter';
          expect(count(2), findsOneWidget);
          for (final (term, expected) in [
            (' EDGe ', 0),
            ('DB8::42', 1),
            ('A', 0),
            ('aaaa', 1),
            ('TimeOut', 0),
            ('RESOLVED', 1),
            (zh ? '未在期限内' : 'within its deadline', 0),
          ]) {
            await tester.enterText(field, term);
            await tester.pumpAndSettle();
            expect(count(1), findsOneWidget);
            expect(
                find.byKey(ValueKey('dns-record-$expected')), findsOneWidget);
            expect(find.byKey(ValueKey('dns-record-${1 - expected}')),
                findsNothing);
          }
          await tester.tap(find.byTooltip(clearLabel));
          await tester.pumpAndSettle();
          expect(count(2), findsOneWidget);
          await tester.enterText(field, '192.0.2.123');
          await tester.pumpAndSettle();
          expect(count(0), findsOneWidget);
          expect(find.text(zh ? '没有匹配的 DNS 记录' : 'No matching DNS records'),
              findsOneWidget);
          await tester.ensureVisible(find.text(clearLabel));
          await tester.tap(find.text(clearLabel));
          await tester.pumpAndSettle();
          expect(tester.widget<TextField>(field).controller!.text, isEmpty);
          expect(count(2), findsOneWidget);
          expect(host.reads, [null]);
          expect(host.prepares, 0);
          expect(host.begins, 0);
          expect(tester.takeException(), isNull);
        });
      }
    }
  }

  testWidgets(
      'a filter with no loaded matches still allows reading the next page',
      (tester) async {
    final host = DnsHost()..readReply = Completer();
    host.records = [
      record(host.now, host: 'first.example'),
      record(host.now, host: 'second.example', operation: 'dns:2'),
    ];
    host.readReply!
        .complete(host.page(next: 'next', items: [host.records.first]));
    await open(tester, host);
    await tester.enterText(
        find.byKey(const Key('dns-diagnostics-search')), 'second');
    await tester.pumpAndSettle();
    expect(find.text('Showing 0 of 2 records'), findsOneWidget);
    expect(find.textContaining('1 loaded'), findsOneWidget);
    host.readReply = Completer()
      ..complete(host.page(offset: 1, items: [host.records.last]));
    await tap(tester, const Key('dns-records-more'));
    expect(find.text('Showing 1 of 2 records'), findsOneWidget);
    expect(find.text('second.example'), findsOneWidget);
    expect(host.reads, [null, 'next']);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'eligible fourth failure is visible before newer context records in ${language.name}',
        (tester) async {
      viewport(tester);
      final h = DnsHost();
      h.records = recordsWithObscuredFailure(h);
      await open(tester, h, language: language);
      final button = find.byKey(const ValueKey('dns-review-3'));
      expect(button.hitTestable(), findsOneWidget);
      expect(tester.widget<TextButton>(button).onPressed, isNotNull);
      expect(
          find.text(language == AppLanguage.en
              ? 'Recent failures available for review'
              : '可审阅的近期失败'),
          findsOneWidget);
      expect(h.reads, [null]);
      expect(h.prepares, 0);
      expect(h.begins, 0);
      expect(h.records.last.event.operationId, 'dns:original-failure');
      await tester.tap(button);
      await tester.pumpAndSettle();
      expect(find.text('$obscuredHost · A · IPv4'), findsOneWidget);
      expect(h.prepares, 0);
      expect(h.begins, 0);
      await tester.tap(find.text(language == AppLanguage.en ? 'Cancel' : '取消'));
      await tester.pumpAndSettle();
      await tap(tester, const ValueKey('dns-record-details-3'));
      final original = find.byKey(const ValueKey('dns-record-3'));
      expect(
          find.descendant(
              of: original,
              matching: find.text(language == AppLanguage.en
                  ? 'Cache miss at capture'
                  : '采集时未命中缓存')),
          findsOneWidget);
      expect(h.prepares, 0);
      expect(h.begins, 0);
      expect(h.queries, isEmpty);
      expect(tester.takeException(), isNull);
    });
    testWidgets(
        'opening ${language.name} is read-only and a cancelled review sends nothing',
        (tester) async {
      viewport(tester);
      final h = DnsHost();
      var stops = 0;
      await open(tester, h, language: language, stop: () => stops++);
      expect(h.reads, [null]);
      expect(h.prepares, 0);
      expect(h.begins, 0);
      expect(h.queries, isEmpty);
      await review(tester);
      expect(
          find.textContaining(language == AppLanguage.en
              ? 'at most 4 exchanges and 5 seconds'
              : '最多 4 次查询，最长 5 秒'),
          findsOneWidget);
      expect(find.text('example.com · A · IPv4'), findsOneWidget);
      expect(h.prepares, 0);
      await tester.tap(find.byKey(const Key('dns-test-stop')));
      await tester.pumpAndSettle();
      expect(stops, 1);
      await tester.tap(find.text(language == AppLanguage.en ? 'Cancel' : '取消'));
      await tester.pumpAndSettle();
      expect(h.prepares, 0);
      expect(h.begins, 0);
      expect(h.cancels, isEmpty);
      expect(tester.takeException(), isNull);
    });
  }
  testWidgets(
      'priority ends at the original failure deadline without a recheck',
      (tester) async {
    viewport(tester);
    final h = DnsHost();
    h.records = recordsWithObscuredFailure(h);
    await open(tester, h);
    expect(find.byKey(const ValueKey('dns-review-3')).hitTestable(),
        findsOneWidget);
    h.now += 24001;
    await tester.pump(const Duration(milliseconds: 24002));
    await tester.pumpAndSettle();
    expect(find.text('Recent failures available for review'), findsNothing);
    await tester.scrollUntilVisible(
        find.byKey(const ValueKey('dns-review-3')), 200,
        scrollable: find.byType(Scrollable).first);
    expect(
        tester
            .widget<TextButton>(find.byKey(const ValueKey('dns-review-3')))
            .onPressed,
        isNull);
    expect(h.reads, [null]);
    expect(h.prepares, 0);
    expect(h.begins, 0);
  });
  testWidgets(
      'lost current scope removes priority and disables the old failure',
      (tester) async {
    viewport(tester);
    var current = true;
    final authority = ValueNotifier(0);
    addTearDown(authority.dispose);
    final h = DnsHost();
    h.records = recordsWithObscuredFailure(h);
    await open(tester, h, owner: () => current, authority: authority);
    expect(find.byKey(const ValueKey('dns-review-3')).hitTestable(),
        findsOneWidget);
    current = false;
    authority.value++;
    await tester.pumpAndSettle();
    expect(find.text('Recent failures available for review'), findsNothing);
    expect(find.text('Current connection not confirmed'), findsOneWidget);
    await tester.scrollUntilVisible(
        find.byKey(const ValueKey('dns-review-3')), 200,
        scrollable: find.byType(Scrollable).first);
    expect(
        tester
            .widget<TextButton>(find.byKey(const ValueKey('dns-review-3')))
            .onPressed,
        isNull);
    expect(h.reads, [null]);
    expect(h.prepares, 0);
    expect(h.begins, 0);
  });
  testWidgets(
      'records distinguish timeout, missing mapping, changed source and missing host',
      (tester) async {
    final h = DnsHost();
    h.records = [
      record(h.now),
      record(h.now,
          operation: 'dns:2',
          host: '',
          phase: 'pre_match_mapping',
          failure: 'fake_ip_mapping_missing',
          cache: 'stale'),
      record(h.now,
          operation: 'dns:3', context: 'network_changed', cache: 'fresh')
    ];
    await open(tester, h);
    expect(find.text('This lookup did not finish within its deadline'),
        findsOneWidget);
    await tester.scrollUntilVisible(
        find.text('Synthetic address has no valid domain mapping'), 200,
        scrollable: find.byType(Scrollable).first);
    await tester.pumpAndSettle();
    expect(find.text('Synthetic address has no valid domain mapping'),
        findsOneWidget);
    expect(find.text('Domain not recorded'), findsOneWidget);
    expect(find.text('Cache expired at capture'), findsOneWidget);
    await tester.scrollUntilVisible(find.text('Captured context changed'), 200,
        scrollable: find.byType(Scrollable).first);
    await tester.pumpAndSettle();
    expect(find.text('Captured context changed'), findsOneWidget);
    expect(h.begins, 0);
    expect(h.reads, [null]);
  });
  testWidgets(
      'empty read is uncertainty and reload is only another evidence read',
      (tester) async {
    final h = DnsHost()..records = [];
    await open(tester, h);
    expect(find.text('No retained DNS records'), findsOneWidget);
    await tester.tap(find.byKey(const Key('dns-records-reload')));
    await tester.pumpAndSettle();
    expect(h.reads, [null, null]);
    expect(h.begins, 0);
    expect(h.prepares, 0);
  });
  testWidgets('old or unsupported records never offer a new Begin',
      (tester) async {
    viewport(tester);
    final h = DnsHost();
    h.records = [
      record(h.now, age: 30000),
      record(h.now, query: 0, operation: 'dns:2')
    ];
    await open(tester, h);
    await tester.scrollUntilVisible(
        find.byKey(const ValueKey('dns-review-0')), 200,
        scrollable: find.byType(Scrollable).first);
    expect(find.byKey(const ValueKey('dns-review-0')), findsOneWidget);
    expect(
        tester
            .widget<TextButton>(find.byKey(const ValueKey('dns-review-0')))
            .onPressed,
        isNull);
    await tester.scrollUntilVisible(
        find.byKey(const ValueKey('dns-review-1')), 200,
        scrollable: find.byType(Scrollable).first);
    expect(find.byKey(const ValueKey('dns-review-1')), findsOneWidget);
    expect(
        tester
            .widget<TextButton>(find.byKey(const ValueKey('dns-review-1')))
            .onPressed,
        isNull);
    expect(h.prepares, 0);
    expect(h.begins, 0);
  });
  testWidgets(
      'original trigger expiry during review cannot create or send a command',
      (tester) async {
    final h = DnsHost();
    await open(tester, h);
    await review(tester);
    h.now += 30000;
    await tap(tester, const Key('dns-recovery-confirm'));
    expect(h.prepares, 0);
    expect(h.begins, 0);
    expect(find.text('This review is no longer valid'), findsOneWidget);
  });
  testWidgets('owner loss during review blocks Begin but retains safe Stop',
      (tester) async {
    var current = true;
    final authority = ValueNotifier(0);
    addTearDown(authority.dispose);
    final h = DnsHost();
    await open(tester, h, owner: () => current, authority: authority);
    await review(tester);
    current = false;
    authority.value++;
    await tester.pump();
    await tap(tester, const Key('dns-recovery-confirm'));
    expect(h.begins, 0);
    expect(h.prepares, 0);
    expect(find.text('Current connection not confirmed'), findsOneWidget);
    expect(find.byKey(const Key('dns-test-stop')), findsOneWidget);
  });
  testWidgets(
      'one confirmed Begin can be cancelled while its reply is delayed; late running cannot erase terminal',
      (tester) async {
    final h = DnsHost()..beginReply = Completer();
    await open(tester, h);
    await review(tester);
    final confirm = find.byKey(const Key('dns-recovery-confirm'));
    await tester.ensureVisible(confirm);
    final position = tester.getCenter(confirm.hitTestable());
    await tester.tap(confirm.hitTestable());
    // A second finger tap lands at the same spot after the review has closed.
    await tester.tapAt(position);
    await tester.pumpAndSettle();
    final original = h.command!;
    expect(h.begins, 1);
    expect(find.byType(RuntimeDnsDiagnosticsPage), findsOneWidget);
    expect(original.facts.maxExchanges, 4);
    expect(original.deadlineUnixMs, h.now + 5000);
    expect(original.facts.candidateId, 'configured_default');
    await tap(tester, const Key('dns-recovery-cancel'));
    expect(h.cancels, hasLength(1));
    expect(h.cancels.single, same(original));
    expect(
        find.text(
            'Cancellation was requested but is not confirmed. Query the original receipt.'),
        findsOneWidget);
    expect(find.text('This bounded recheck ended'), findsNothing);
    h.queryDisposition = 'cancelled';
    await tap(tester, const Key('dns-recovery-query'));
    expect(find.text('This bounded recheck ended'), findsOneWidget);
    h.beginReply!.complete(h.result(original, 'running'));
    await tester.pumpAndSettle();
    expect(find.text('This bounded recheck ended'), findsOneWidget);
    expect(h.begins, 1);
    await tap(tester, const Key('dns-recovery-finish'));
    expect(h.finishes, 1);
    expect(h.begins, 1);
    expect(tester.takeException(), isNull);
  });
  testWidgets(
      'lost Begin reply and not-found retain the exact ticket across Back without replay',
      (tester) async {
    var current = true;
    final a = ValueNotifier(0);
    addTearDown(a.dispose);
    final h = DnsHost()..failBegin = true;
    await open(tester, h, owner: () => current, authority: a);
    await begin(tester);
    final original = h.command!;
    expect(find.text('Recheck outcome unconfirmed'), findsOneWidget);
    expect(find.byKey(const Key('dns-recovery-finish')), findsNothing);
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(h.command, same(original));
    expect(h.cancels, isEmpty);
    expect(h.begins, 1);
    current = false;
    h.queryDisposition = 'not_found';
    await tester.tap(find.text('Open DNS'));
    await tester.pumpAndSettle();
    expect(h.queries, hasLength(1));
    expect(h.queries.single, same(original));
    expect(h.begins, 1);
    expect(find.byKey(const Key('dns-recovery-finish')), findsNothing);
    await tap(tester, const Key('dns-recovery-cancel'));
    expect(h.cancels, hasLength(1));
    expect(h.cancels.single, same(original));
    expect(h.command!.facts.ticket, original.facts.ticket);
    expect(h.prepares, 1);
  });
  testWidgets(
      'applied is only a cache result; ordinary completion and finish need no new Begin',
      (tester) async {
    final h = DnsHost();
    await open(tester, h);
    await begin(tester);
    h.queryDisposition = 'applied';
    await tap(tester, const Key('dns-recovery-query'));
    expect(find.text('This recheck updated the cache'), findsOneWidget);
    expect(
        find.text(
            'The original configuration cache was updated; later real requests still need verification.'),
        findsOneWidget);
    await tap(tester, const Key('dns-recovery-finish'));
    expect(h.finishes, 1);
    expect(h.begins, 1);
    expect(h.cancels, isEmpty);
  });
  testWidgets(
      'unknown tracking closes only after original deadline and explicit confirmation; spent trigger stays blocked',
      (tester) async {
    final h = DnsHost()..failBegin = true;
    await open(tester, h);
    await begin(tester);
    expect(find.byKey(const Key('dns-recovery-close-local')), findsNothing);
    h.now += 5001;
    await tester.pump(const Duration(seconds: 6));
    await tester.pumpAndSettle();
    await tap(tester, const Key('dns-recovery-close-local'));
    expect(h.closes, 0);
    expect(find.textContaining('neither cancelled nor resent'), findsOneWidget);
    await tester.tap(find.text('Keep record'));
    await tester.pumpAndSettle();
    expect(h.closes, 0);
    await tap(tester, const Key('dns-recovery-close-local'));
    await tap(tester, const Key('dns-close-local-confirm'));
    expect(h.closes, 1);
    expect(h.cancels, isEmpty);
    expect(h.begins, 1);
    expect(
        tester
            .widget<TextButton>(find.byKey(const ValueKey('dns-review-0')))
            .onPressed,
        isNull);
    h.records = [record(h.now, operation: 'dns:new')];
    await tester.tap(find.byKey(const Key('dns-records-reload')));
    await tester.pumpAndSettle();
    expect(
        tester
            .widget<TextButton>(find.byKey(const ValueKey('dns-review-0')))
            .onPressed,
        isNotNull);
    expect(h.begins, 1);
  });
  testWidgets(
      'Back during pending Begin drops page callbacks but retains this process ticket',
      (tester) async {
    final h = DnsHost()..beginReply = Completer();
    await open(tester, h);
    await begin(tester);
    final original = h.command!;
    await tester.pageBack();
    await tester.pumpAndSettle();
    h.beginReply!.complete(h.result(original, 'applied'));
    await tester.pumpAndSettle();
    expect(find.text('Open DNS'), findsOneWidget);
    expect(h.command, same(original));
    expect(h.begins, 1);
    expect(h.cancels, isEmpty);
    expect(tester.takeException(), isNull);
  });
  testWidgets(
      'foreign continuation cannot replace the retained original snapshot',
      (tester) async {
    final h = DnsHost()..readReply = Completer();
    await tester.pumpWidget(app(h));
    addTearDown(() async {
      await tester.pumpWidget(const SizedBox.shrink());
    });
    await tester.tap(find.text('Open DNS'));
    await tester.pump();
    h.readReply!.complete(h.page(next: 'dns-next'));
    await tester.pumpAndSettle();
    h.readReply = null;
    h.badContinuation = true;
    await tester.scrollUntilVisible(
        find.byKey(const Key('dns-records-more')), 200,
        scrollable: find.byType(Scrollable).first);
    await tap(tester, const Key('dns-records-more'));
    expect(h.reads, [null, 'dns-next']);
    expect(find.text('foreign.example'), findsNothing);
    await tester.drag(
        find.byKey(const Key('dns-records-scroll')), const Offset(0, 1000));
    await tester.pumpAndSettle();
    expect(find.text('DNS records could not be fully read'), findsOneWidget);
    expect(h.begins, 0);
  });
  testWidgets(
      'late original read after profile replacement stays historical and cannot Begin',
      (tester) async {
    final h = DnsHost()..readReply = Completer();
    Widget direct(ProfileView selected) => AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: RuntimeDnsDiagnosticsPage(
                client: h,
                profile: selected,
                configurationRevision: revision,
                isCurrentOwner: () => true,
                nowMs: () => h.now,
                connectionControlsBuilder: (_,
                        {required localOperationInProgress,
                        required compact}) =>
                    const Text('Safe Stop'))));
    addTearDown(() async {
      await tester.pumpWidget(const SizedBox.shrink());
    });
    await tester.pumpWidget(direct(profile()));
    await tester.pumpWidget(direct(profile('profile-b')));
    h.readReply!.complete(h.page());
    await tester.pumpAndSettle();
    expect(find.text('profile-a.yaml'), findsOneWidget);
    expect(find.text('profile-b.yaml'), findsNothing);
    expect(find.text('Current connection not confirmed'), findsOneWidget);
    await tester.scrollUntilVisible(
        find.byKey(const ValueKey('dns-review-0')), 200,
        scrollable: find.byType(Scrollable).first);
    expect(
        tester
            .widget<TextButton>(find.byKey(const ValueKey('dns-review-0')))
            .onPressed,
        isNull);
    expect(h.reads, [null]);
    expect(h.prepares, 0);
    expect(h.begins, 0);
  });
}
