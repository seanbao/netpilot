import 'dart:async';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/host_rule_draft_store.dart';
import 'package:netpilot/rules/rule_draft_store.dart';
import 'package:netpilot/rules/rule_drafts_card.dart';
import 'package:netpilot/rules/persistent_repair_draft_store.dart';
import 'persistent_repair_draft_test.dart' show DraftHost, draft;

RuleDraftRecord record(String profile) => RuleDraftRecord(
    baseline: RuleDraftBaseline(
        profileId: profile,
        configurationRevision: 'sha256:${'a' * 64}',
        profileContentSha256: 'sha256:${'b' * 64}',
        policySha256: 'sha256:${'c' * 64}',
        availablePaths: const [],
        originalRule: null),
    input: RuleOverlayDraft(
        kind: 'DOMAIN',
        value: '$profile.example',
        strategy: 'balanced',
        candidatePaths: const []),
    writeId: 'rule-write',
    updatedAtMs: 1000);

Widget app(RuleDraftStore rules, PersistentRepairDraftStore? repairs,
        {String profile = 'p',
        bool hideWhenEmpty = false,
        bool busy = false,
        Future<void> Function(RuleOverlayDraft)? resume,
        ValueChanged<PersistentRepairDraft>? continueRepair}) =>
    AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        home: Scaffold(
          body: ListView(children: [
            RuleDraftsCard(
              hideWhenEmpty: hideWhenEmpty,
              store: rules,
              repairStore: repairs,
              profileId: profile,
              configurationRevision: 'sha256:${'a' * 64}',
              busy: busy,
              onResume: resume ?? (_) async {},
              connectionControlsBuilder: (_,
                      {required bool compact,
                      required bool localOperationInProgress}) =>
                  const SizedBox.shrink(),
              onContinue: continueRepair ??
                  (_) => fail('Reading must never continue a repair'),
            ),
          ]),
        ),
      ),
    );

class DelayedRules implements RuleDraftStore {
  final reads = <String, Completer<List<RuleDraftRecord>>>{};
  @override
  Future<List<RuleDraftRecord>> list(String profile) =>
      (reads[profile] = Completer<List<RuleDraftRecord>>()).future;
  @override
  dynamic noSuchMethod(Invocation invocation) =>
      throw StateError('Inbox must not mutate drafts');
}

void main() {
  testWidgets(
      'daily inbox hides only successful emptiness and returns after an editor',
      (tester) async {
    final rules = DelayedRules();
    await tester.pumpWidget(app(rules, null, hideWhenEmpty: true));
    expect(find.text('Loading rule drafts…'), findsOneWidget);
    rules.reads['p']!.complete([]);
    await tester.pumpAndSettle();
    expect(find.byType(Card), findsNothing);
    final navigator = Navigator.of(tester.element(find.byType(ListView)));
    unawaited(navigator.push<void>(MaterialPageRoute(
        builder: (_) => const Scaffold(body: Text('Editor')))));
    await tester.pumpAndSettle();
    navigator.pop();
    await tester.pumpAndSettle();
    expect(find.text('Loading rule drafts…'), findsOneWidget);
    rules.reads['p']!.completeError(StateError('Unavailable'));
    await tester.pumpAndSettle();
    expect(find.text('Could not load rule drafts'), findsOneWidget);
    await tester.tap(find.text('Retry'));
    await tester.pump();
    rules.reads['p']!.complete([record('p')]);
    await tester.pumpAndSettle();
    expect(find.text('DOMAIN p.example'), findsOneWidget);
    expect(find.byType(Card), findsOneWidget);
  });
  testWidgets('return refresh does not cancel requested repair continuation',
      (tester) async {
    final rules = HostRuleDraftStore(DraftHost());
    final repairs = HostPersistentRepairDraftStore(DraftHost());
    await repairs.save(draft(1), expectedWriteId: '');
    PersistentRepairDraft? continued;
    await tester.pumpWidget(
        app(rules, repairs, continueRepair: (value) => continued = value));
    await tester.pumpAndSettle();
    await tester.tap(find.text('example.com'));
    await tester.pumpAndSettle();
    expect(find.text('Edit repair draft'), findsOneWidget);
    final resume = find.text('Open target and compare again');
    await tester.scrollUntilVisible(resume, 250,
        scrollable: find.byType(Scrollable).first);
    await tester.tap(resume);
    await tester.pumpAndSettle();
    expect(continued?.target.value, 'example.com');
    expect(find.text('example.com'), findsOneWidget);
  });

  testWidgets('return from another editor refreshes unchanged configuration',
      (tester) async {
    final rules = DelayedRules();
    await tester.pumpWidget(app(rules, null));
    final first = rules.reads['p']!;
    first.complete([]);
    await tester.pumpAndSettle();
    expect(find.text('No unfinished drafts'), findsOneWidget);
    final navigator = Navigator.of(tester.element(find.byType(RuleDraftsCard)));
    unawaited(navigator.push<void>(MaterialPageRoute(
        builder: (_) => const Scaffold(body: Text('Another editor')))));
    await tester.pumpAndSettle();
    navigator.pop();
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 350));
    final returned = rules.reads['p']!;
    expect(identical(returned, first), isFalse);
    expect(find.text('No unfinished drafts'), findsNothing);
    expect(find.text('Loading rule drafts…'), findsOneWidget);
    returned.complete([record('p')]);
    await tester.pumpAndSettle();
    expect(find.text('DOMAIN p.example'), findsOneWidget);
    expect(find.text('No unfinished drafts'), findsNothing);
  });

  testWidgets(
      'empty sources share one empty state; a failed source stays unknown',
      (tester) async {
    final rulesHost = DraftHost(), repairHost = DraftHost();
    final rules = HostRuleDraftStore(rulesHost),
        repairs = HostPersistentRepairDraftStore(repairHost);
    await tester.pumpWidget(app(rules, repairs));
    await tester.pumpAndSettle();
    expect(find.text('No unfinished drafts'), findsOneWidget);
    expect(find.byType(ExpansionTile), findsNothing);
    repairHost.failRead = true;
    await tester.tap(find.byTooltip('Refresh drafts'));
    await tester.pumpAndSettle();
    expect(find.text('No unfinished drafts'), findsNothing);
    expect(find.text('Could not load repair drafts'), findsOneWidget);
    repairHost.failRead = false;
    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();
    expect(find.text('No unfinished drafts'), findsOneWidget);
    expect(rulesHost.writes, isEmpty);
    expect(repairHost.writes, isEmpty);
  });

  testWidgets('mixed drafts remain discoverable while the other source fails',
      (tester) async {
    final rulesHost = DraftHost(), repairHost = DraftHost();
    final rules = HostRuleDraftStore(rulesHost),
        repairs = HostPersistentRepairDraftStore(repairHost);
    await rules.save(record('p'));
    await repairs.save(draft(1), expectedWriteId: '');
    final writes = rulesHost.writes.length + repairHost.writes.length;
    RuleOverlayDraft? opened;
    await tester
        .pumpWidget(app(rules, repairs, resume: (v) async => opened = v));
    await tester.pumpAndSettle();
    expect(find.text('DOMAIN p.example'), findsOneWidget);
    expect(find.text('example.com'), findsOneWidget);
    expect(find.text('No unfinished drafts'), findsNothing);
    await tester.tap(find.text('DOMAIN p.example'));
    await tester.pumpAndSettle();
    expect(opened!.value, 'p.example');
    rulesHost.failRead = true;
    await tester.tap(find.byTooltip('Refresh drafts'));
    await tester.pumpAndSettle();
    expect(find.text('Could not load rule drafts'), findsOneWidget);
    expect(find.text('DOMAIN p.example'), findsNothing);
    expect(find.text('example.com'), findsOneWidget);
    expect(rulesHost.writes.length + repairHost.writes.length, writes);
    await tester.pumpWidget(app(rules, repairs, busy: true));
    await tester.pumpAndSettle();
    expect(
        tester
            .widget<ListTile>(find.widgetWithText(ListTile, 'example.com'))
            .onTap,
        isNull);
  });

  testWidgets('late old-profile list cannot replace new-profile content',
      (tester) async {
    final rules = DelayedRules();
    await tester.pumpWidget(app(rules, null));
    expect(find.text('Loading rule drafts…'), findsOneWidget);
    expect(find.text('No unfinished drafts'), findsNothing);
    await tester.pumpWidget(app(rules, null, profile: 'next'));
    rules.reads['next']!.complete([]);
    await tester.pumpAndSettle();
    expect(find.text('No unfinished drafts'), findsOneWidget);
    rules.reads['p']!.complete([record('p')]);
    await tester.pumpAndSettle();
    expect(find.text('DOMAIN p.example'), findsNothing);
    expect(find.text('No unfinished drafts'), findsOneWidget);
  });
}
