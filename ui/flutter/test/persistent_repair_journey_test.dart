import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/persistent_repair_review_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_operation_outcome.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/persistent_repair_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/rules/persistent_repairs_panel.dart';
import 'package:netpilot/rules/persistent_repair_draft_store.dart';
import 'control_v1_persistent_repair_mutations_test.dart' as wire;
import 'persistent_repairs_panel_test.dart' show persistentDisplayFixture;
import 'support/product_test_fonts.dart';
import 'support/runtime_evidence_fixtures.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'support/target_evidence_fixtures.dart';
import 'temporary_target_operation_coordinator_test.dart'
    show TemporaryIntentStore;

// Presentation and binary-transport fixtures. These are not Core execution or
// native network evidence; the production mutation client is exercised here.
class ReviewReader implements PersistentRepairPreviewClientPort {
  ReviewReader(this.host)
      : savedRecordAtMs = DateTime.now().millisecondsSinceEpoch;
  final wire.PersistentWireHost host;
  int savedRecordAtMs;
  int _clockOffsetMs = 0;
  int get now => DateTime.now().millisecondsSinceEpoch + _clockOffsetMs;
  set now(int value) {
    _clockOffsetMs = value - DateTime.now().millisecondsSinceEpoch;
  }

  bool priority = false, staleAfterSave = false;
  final requests = <pb.PreviewRuntimePersistentRepairRequest>[];
  Completer<PersistentRepairPreviewView>? delayed;
  pb.RuntimePersistentRepairReview reviewed() {
    final at = now;
    final value = persistentDisplayFixture(profile: 'p', at: at)
        .records
        .single
        .reviewed
        .deepCopy();
    value.scope.addressPrefixes
      ..clear()
      ..add('183.2.172.177/32');
    value.scopeExpanded = false;
    value.createdAtUnixMs = Int64(at);
    value.reviewUntilUnixMs = Int64(at + 30000);
    return value;
  }

  pb.RuntimeTemporaryTargetObservationRef get observation =>
      pb.RuntimeTemporaryTargetObservationRef(
          target: reviewed().verifiedTarget,
          scopeIdentitySha256: wire.h(),
          scopeEpoch: Int64(1),
          targetEpoch: Int64(1),
          attemptId: 'settled-attempt',
          stage: 'settled');
  pb.PreviewRuntimePersistentRepairRequest request() =>
      pb.PreviewRuntimePersistentRepairRequest(
          profileId: 'p',
          expectedConfigurationRevision: wire.h(),
          expectedCollectionRevision: wire.h(),
          observation: observation,
          comparisonIdentitySha256: wire.h(),
          selectedPath: reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT));
  PersistentRepairPreviewView response(
      pb.PreviewRuntimePersistentRepairRequest p) {
    final r = reviewed();
    if (p.hasScope()) {
      r.scope = p.scope;
      r.scopeExpanded = r.scope != reviewed().scope;
    }
    return PersistentRepairPreviewView(
        p,
        pb.PreviewRuntimePersistentRepairResponse(
            profileId: 'p',
            sourceStateVersion: common.StateVersion(
                lineage: 's1:${'a' * 32}', generation: Int64(2)),
            collectionRevision: p.expectedCollectionRevision,
            previewId: 'prp1:${'b' * 32}',
            previewSha256: wire.h('b'),
            validUntilUnixMs: r.reviewUntilUnixMs,
            reviewed: r,
            potentialPriorityChanges: priority
                ? [
                    pb.RuntimePersistentRepairPriorityChange(
                        recordId: 'prr1:${'c' * 32}',
                        recordRevision: Int64(2),
                        recordSha256: wire.h('c'),
                        scope: reviewed().scope,
                        selectedPath: 'DIRECT')
                  ]
                : []));
  }

  @override
  Future<PersistentRepairPreviewView> preview(
      pb.PreviewRuntimePersistentRepairRequest request) async {
    requests.add(request.deepCopy()..freeze());
    return delayed?.future ?? response(request);
  }

  @override
  Future<PersistentRepairsView> readProfile(String profile) async {
    // A new read observes current state without renewing the saved review lease.
    final observedAt = Int64(now);
    final value =
        persistentDisplayFixture(profile: profile, at: savedRecordAtMs);
    value.observedAtUnixMs = observedAt;
    for (final record in value.records) {
      record.executionStatus.observedAtUnixMs = observedAt;
    }
    value.sourceStateVersion.lineage = 's1:${'a' * 32}';
    final result = host.result;
    if (result != null && !staleAfterSave) {
      value.sourceStateVersion.generation = Int64(8);
      value.collectionEpoch = result.collectionEpoch;
      value.collectionRevision = result.collectionRevision;
      final r = value.records.single;
      r.recordId = result.recordId;
      r.recordSha256 = result.recordSha256;
      r.recordRevision = result.recordRevision;
      r.savedRecordRevision = host.commands
              .any((v) => v.execute.hasSetRuntimePersistentRepairEnabled())
          ? Int64(2)
          : result.state == persistentEnabled
              ? result.recordRevision
              : Int64(2);
      r.state = result.state;
      if (r.state != persistentEnabled) {
        r.changedAtUnixMs = Int64(savedRecordAtMs);
      }
      r.executionStatus
        ..recordId = r.recordId
        ..recordRevision = r.savedRecordRevision
        ..recordSha256 = r.recordSha256
        ..collectionEpoch = result.collectionEpoch;
      if (r.state != persistentEnabled) {
        r.executionStatus.state = 'confirmed_inactive';
        r.executionStatus.executionSha256 = '';
      }
    }
    return PersistentRepairsView(profile, value);
  }
}

class Journey {
  Journey({this.drafts, this.realisticControls = false});
  final bool realisticControls;
  final PersistentRepairDraftStore? drafts;
  final store = TemporaryIntentStore();
  final host = wire.PersistentWireHost()..resultRevision = Int64(3);
  late final reader = ReviewReader(host);
  late final operations = TargetOperationCoordinator(
      store: store,
      clearClient: null,
      verificationClient: null,
      persistentClient: host.client().persistentRepairMutations,
      persistentReader: reader);
  final authority = ChangeNotifier();
  bool current = true;
  int changed = 0;
  Future<void> initialize() => operations.refresh();
  void dispose() {
    operations.dispose();
    authority.dispose();
  }

  Widget controls(BuildContext context,
      {required bool localOperationInProgress, required bool compact}) {
    void stop() {
      current = false;
      authority.notifyListeners();
    }

    if (realisticControls) {
      return ConnectionControlBar(
          profile: targetFixtureProfile('p'),
          tunnelStatus: runningTunnelStatusFixtureForOwner(
              runtimeEvidenceOwnerFixture(profileId: 'p')),
          busy: localOperationInProgress,
          compact: compact,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onStartTunnel: () {},
          onRunSecondaryTunnelAction: stop);
    }
    return TextButton(onPressed: stop, child: const Text('停止连接'));
  }

  Widget app({double scale = 1, bool panel = false}) => AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          theme: NetPilotTheme.data(),
          builder: (context, child) => MediaQuery(
              data: MediaQuery.of(context)
                  .copyWith(textScaler: TextScaler.linear(scale)),
              child: RepaintBoundary(
                  key: const Key('persistent-journey-image'), child: child!)),
          home: panel
              ? Scaffold(
                  body: ListView(children: [
                  PersistentRepairsPanel(
                      client: reader,
                      profileId: 'p',
                      profileDisplayName: '测试订阅',
                      operations: operations,
                      connectionControlsBuilder: controls)
                ]))
              : Builder(
                  builder: (context) => Scaffold(
                      body: TextButton(
                          key: const Key('open-review'),
                          onPressed: () => Navigator.of(context).push<void>(
                              MaterialPageRoute(
                                  builder: (_) => PersistentRepairReviewPage(
                                      draftStore: drafts,
                                      client: reader,
                                      operations: operations,
                                      profile: targetFixtureProfile('p'),
                                      configurationRevision: wire.h(),
                                      observation: reader.observation,
                                      comparisonIdentity: wire.h(),
                                      selectedPath: reads.PathRef(
                                          type:
                                              reads.PathType.PATH_TYPE_DIRECT),
                                      isCurrentOwner: () => current,
                                      authority: authority,
                                      connectionControlsBuilder: controls,
                                      nowMs: () => reader.now,
                                      onChanged: (_) => changed++))),
                          child: const Text('开始审阅'))))));
  Future<void> open(WidgetTester tester, {double scale = 1}) async {
    await initialize();
    await tester.pumpWidget(app(scale: scale));
    await tester.tap(find.byKey(const Key('open-review')));
    await tester.pumpAndSettle();
  }
}

Future<void> showVisible(WidgetTester tester, Finder finder) async {
  if (finder.evaluate().isEmpty) {
    final scroll = find
        .descendant(
            of: find.byKey(const Key('persistent-review-scroll')),
            matching: find.byType(Scrollable))
        .first;
    tester.state<ScrollableState>(scroll).position.jumpTo(0);
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(finder, 250, scrollable: scroll);
  }
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
}

Future<void> tapVisible(WidgetTester tester, Finder finder) async {
  await showVisible(tester, finder);
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadProductTestFonts);
  test(
      'production read and preview ports use negotiated binary operations and validate correlation',
      () async {
    final host = wire.PersistentWireHost(),
        reader = ReviewReader(wire.PersistentWireHost());
    host.readResponse = (c) {
      if (c.hasReadRuntimePersistentRepairs()) {
        return pb.ExecuteResponse(
            readRuntimePersistentRepairs:
                persistentDisplayFixture(profile: 'p', at: reader.now));
      }
      if (c.hasPreviewRuntimePersistentRepair()) {
        return pb.ExecuteResponse(
            previewRuntimePersistentRepair:
                reader.response(c.previewRuntimePersistentRepair).facts);
      }
      return null;
    };
    final port =
        host.client().persistentRepairs as PersistentRepairPreviewClientPort;
    expect((await port.readProfile('p')).facts.profileId, 'p');
    final preview = await port.preview(reader.request());
    expect(preview.facts.reviewed.scope, reader.reviewed().scope);
    expect(host.commands, hasLength(2));
    expect(host.commands.every((c) => !c.hasMutationRef()), isTrue);
    host.readResponse = (c) => pb.ExecuteResponse(
        previewRuntimePersistentRepair:
            reader.response(c.previewRuntimePersistentRepair).facts.deepCopy()
              ..reviewed.comparisonIdentity = wire.h('f'));
    await expectLater(port.preview(reader.request()),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  test(
      'uncertain save is restored by exact query without another submission or deletion',
      () async {
    final j = Journey();
    addTearDown(j.dispose);
    await j.initialize();
    j.host.dropResponses = true;
    await expectLater(
        j.operations.changePersistentRepair(wire.apply(),
            reviewed: j.reader.reviewed(),
            profileDisplayName: 'p',
            canSendReviewed: () => true),
        throwsA(isA<NetPilotMutationPendingException>()));
    final identity = j.operations.pending!.contentSha256;
    final writes = j.host.commands.length;
    final restored = TargetOperationCoordinator(
        store: j.store,
        clearClient: null,
        verificationClient: null,
        persistentClient: j.host.client().persistentRepairMutations);
    addTearDown(restored.dispose);
    await restored.refresh();
    await restored.refresh();
    expect(restored.pending!.contentSha256, identity);
    expect(restored.confirmedTerminal, isTrue);
    expect(
        j.host.commands.skip(writes).every((c) => c.execute.hasQueryMutation()),
        isTrue);
    expect(j.store.creates, 1);
    expect(j.store.deletes, 0);
  });
  test(
      'preview freezes correlated scope, rejects foreign comparison and missing acknowledgements',
      () {
    final reader = ReviewReader(wire.PersistentWireHost());
    final p = reader.request(), v = reader.response(reader.request());
    p.profileId = 'other';
    expect(v.request.profileId, 'p');
    for (final change
        in <void Function(pb.PreviewRuntimePersistentRepairResponse)>[
      (v) => v.reviewed.comparisonIdentity = wire.h('f'),
      (v) => v.reviewed.selectedPath = 'other',
      (v) => v.validUntilUnixMs += Int64(1),
      (v) => v.collectionRevision = wire.h('f'),
    ]) {
      final bad = v.facts.deepCopy();
      change(bad);
      expect(() => PersistentRepairPreviewView(v.request, bad),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
    final expanded = reader.request()
      ..scope = (reader.reviewed().scope.deepCopy()
        ..addressPrefixes.add('183.2.173.0/24'));
    final review = reader.response(expanded);
    expect(
        () => review.applyCommand(
            acknowledgeExpandedScope: false, acknowledgePriority: false),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  for (final apply in [true, false]) {
    test(
        '${apply ? 'save' : 'revoke'} stores immutable metadata before binary send and restores query only',
        () async {
      final j = Journey();
      addTearDown(j.dispose);
      await j.initialize();
      final command = apply ? wire.apply() : wire.revoke(revision: Int64(2));
      final result = await j.operations.changePersistentRepair(command,
          reviewed: j.reader.reviewed(),
          profileDisplayName: 'Original',
          canSendReviewed: () => true);
      final old = j.operations.pending!;
      expect(old.isPersistentApply, apply);
      expect(old.persistentReview.verifiedTarget.value, 'download.example');
      expect(j.store.value.intent!.facts, old.facts);
      expect(j.store.creates, 1);
      expect(j.store.deletes, 0);
      final restored = TargetOperationCoordinator(
          store: j.store,
          clearClient: null,
          verificationClient: null,
          persistentClient: j.host.client().persistentRepairMutations);
      addTearDown(restored.dispose);
      await restored.refresh();
      expect(restored.persistentStatus!.persistentRepair, result.result);
      expect(
          TargetOperationOutcome.from(restored),
          apply
              ? TargetOperationOutcome.persistentSaved
              : TargetOperationOutcome.persistentRemoved);
      expect(j.host.commands.where((v) => v.hasMutationRef()), hasLength(1));
      await restored.dismissReviewed(restored.snapshot!);
      expect(j.store.deletes, 1);
      expect(j.host.commands.where((v) => v.hasMutationRef()), hasLength(1));
    });
  }
  for (final after in [false, true]) {
    test(
        'storage failure ${after ? 'after' : 'before'} publication prevents binary mutation',
        () async {
      final j = Journey();
      addTearDown(j.dispose);
      await j.initialize();
      Future<void> fail() async => throw StateError('disk failure');
      if (after) {
        j.store.afterCreate = fail;
      } else {
        j.store.beforeCreate = fail;
      }
      await expectLater(
          j.operations.changePersistentRepair(wire.apply(),
              reviewed: j.reader.reviewed(),
              profileDisplayName: 'p',
              canSendReviewed: () => true),
          throwsStateError);
      expect(j.host.commands, isEmpty);
      expect(j.operations.canCreate, isFalse);
      expect(j.store.value.intent != null, after);
    });
  }
  test('changed owner while saving and duplicate click cannot submit',
      () async {
    final j = Journey();
    addTearDown(j.dispose);
    await j.initialize();
    final saved = Completer<void>();
    j.store.afterCreate = () => saved.future;
    Future<void> action() async {
      await j.operations.changePersistentRepair(wire.apply(),
          reviewed: j.reader.reviewed(),
          profileDisplayName: 'p',
          canSendReviewed: () => j.current);
    }

    final first = expectLater(action(), throwsStateError);
    await expectLater(action(), throwsStateError);
    j.current = false;
    saved.complete();
    await first;
    expect(j.host.commands, isEmpty);
    expect(j.store.creates, 1);
    expect(j.operations.locallyUnsent, isTrue);
  });
  test(
      'maximum legal scope and 64 priority references fit a frozen recovery slot',
      () {
    final j = Journey();
    addTearDown(j.dispose);
    final scope = pb.RuntimePersistentRepairScope(
        domains: [
          'download.example',
          ...List.generate(
              15,
              (i) =>
                  '${'a' * 63}.${'b' * 63}.${'c' * 63}.${i.toString().padLeft(61, 'd')}')
        ]..sort(),
        addressPrefixes: [
          '183.2.172.177/32',
          ...List.generate(
              31,
              (i) =>
                  '2001:db8:aaaa:bbbb:cccc:dddd:eeee:${i.toRadixString(16)}/128')
        ]..sort(),
        addressProviders: List.generate(8, (i) => '${'p' * 255}$i'));
    final reviewed = j.reader.reviewed()
      ..scope = scope
      ..scopeExpanded = true;
    final changes = List.generate(
        64,
        (i) => pb.RuntimePersistentRepairPriorityChange(
            recordId: 'prr1:${(i + 1).toRadixString(16).padLeft(32, '0')}',
            recordRevision: Int64(-1),
            recordSha256: wire.h(),
            selectedPath: 'x' * 512,
            scope: scope));
    final command = wire.apply()
      ..applyRuntimePersistentRepair.acknowledgeExpandedScope = true
      ..applyRuntimePersistentRepair.acknowledgePriority = true;
    final pending = PendingTargetOperationView.persistentRepair(
        command: j.operations.persistentClient!.prepare(command),
        reviewed: reviewed,
        priorityChanges: changes);
    expect(pending.facts.writeToBuffer().length, greaterThan(12 * 1024));
    expect(pending.facts.writeToBuffer().length, lessThanOrEqualTo(32 * 1024));
    expect(
        pending.facts.persistentRepairApply.potentialPriorityChanges
            .every((v) => !v.hasScope() && v.selectedPath.isEmpty),
        isTrue);
    expect(
        PendingTargetOperationView(pb.TargetOperationIntent.fromBuffer(
                pending.facts.writeToBuffer()))
            .facts,
        pending.facts);
    final bad = pending.facts.deepCopy()
      ..persistentRepairApply.potentialPriorityChanges.first.scope = scope;
    expect(() => PendingTargetOperationView(bad),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  for (final stale in [false, true]) {
    testWidgets(
        'save then Done keeps native confirmation separate, stale read=$stale',
        (tester) async {
      final j = Journey();
      addTearDown(j.dispose);
      j.reader.staleAfterSave = stale;
      await j.open(tester);
      expect(j.reader.requests.single.hasScope(), isFalse);
      await tapVisible(tester, find.byKey(const Key('persistent-save')));
      expect(j.changed, 1);
      expect(j.operations.confirmedTerminal, isTrue);
      expect(
          find.textContaining('正在生效'), stale ? findsNothing : findsOneWidget);
      await tapVisible(tester, find.byKey(const Key('persistent-done')));
      expect(j.operations.pending, isNull);
      expect(j.store.deletes, 1);
      expect(j.host.commands.where((v) => v.hasMutationRef()), hasLength(1));
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  testWidgets(
      'editing scope clears review and requires expanded and priority acknowledgements',
      (tester) async {
    final j = Journey();
    addTearDown(j.dispose);
    j.reader.priority = true;
    await j.open(tester);
    await showVisible(tester, find.byKey(const Key('persistent-save')));
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('persistent-save')))
            .onPressed,
        isNull);
    await tapVisible(tester, find.byKey(const Key('persistent-advanced')));
    await tapVisible(tester, find.byType(SwitchListTile));
    await tester.enterText(
        find.byKey(const ValueKey('persistent-scope-1')), 'cdn.example');
    await tester.enterText(
        find.byKey(const ValueKey('persistent-scope-2')), '183.2.172.0/24');
    await showVisible(tester, find.byKey(const ValueKey('persistent-scope-3')));
    await tester.enterText(
        find.byKey(const ValueKey('persistent-scope-3')), '运营商 IPv4 地址集');
    await tapVisible(tester, find.byKey(const Key('persistent-preview')));
    expect(
        j.reader.requests.last.scope.addressPrefixes.single, '183.2.172.0/24');
    expect(
        j.reader.requests.last.scope.addressProviders.single, '运营商 IPv4 地址集');
    await tapVisible(tester, find.byKey(const Key('persistent-expanded-ack')));
    expect(find.textContaining('cdn.example（含子域名）'), findsOneWidget);
    await showVisible(tester, find.byKey(const Key('persistent-save')));
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('persistent-save')))
            .onPressed,
        isNull);
    await tapVisible(tester, find.byKey(const Key('persistent-priority-ack')));
    await showVisible(tester, find.byKey(const Key('persistent-save')));
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('persistent-save')))
            .onPressed,
        isNotNull);
    await tapVisible(tester, find.byKey(const Key('persistent-save')));
    final c = j.host.commands.first.execute.applyRuntimePersistentRepair;
    expect(c.acknowledgeExpandedScope && c.acknowledgePriority, isTrue);
    expect(
        j.operations.pending!.facts.persistentRepairApply
            .potentialPriorityChanges.single
            .hasScope(),
        isFalse);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  for (final cause in ['expiry', 'background', 'owner']) {
    testWidgets('$cause withdraws save without affecting Stop', (tester) async {
      final j = Journey();
      addTearDown(j.dispose);
      await j.open(tester);
      if (cause == 'expiry') {
        j.reader.now += 31000;
        await tester.pump(const Duration(seconds: 1));
      }
      if (cause == 'background') {
        tester.binding
            .handleAppLifecycleStateChanged(AppLifecycleState.inactive);
        await tester.pump();
      }
      if (cause == 'owner') {
        await tester.tap(find.text('停止连接'));
        await tester.pump();
      }
      expect(
          tester
              .widget<FilledButton>(find.byKey(const Key('persistent-save')))
              .onPressed,
          isNull);
      expect(find.text('停止连接'), findsOneWidget);
      expect(j.host.commands, isEmpty);
      if (cause == 'background') {
        tester.binding
            .handleAppLifecycleStateChanged(AppLifecycleState.resumed);
        await tester.pump();
      }
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  testWidgets('late preview after background cannot restore save authority',
      (tester) async {
    final j = Journey();
    addTearDown(j.dispose);
    j.reader.delayed = Completer<PersistentRepairPreviewView>();
    await j.open(tester);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump();
    j.reader.delayed!.complete(j.reader.response(j.reader.requests.single));
    await tester.pumpAndSettle();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpAndSettle();
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('persistent-save')))
            .onPressed,
        isNull);
    expect(j.host.commands, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'Rules revoke saves exact collection and independently reads removal',
      (tester) async {
    final j = Journey();
    addTearDown(j.dispose);
    await j.initialize();
    await tester.pumpWidget(j.app(panel: true));
    await tester.pumpAndSettle();
    await tapVisible(tester, find.byType(ExpansionTile));
    await tapVisible(tester, find.text('撤销修复'));
    expect(find.text('停止连接'), findsOneWidget);
    await tapVisible(
        tester, find.byKey(const Key('persistent-confirm-revoke')));
    expect(j.operations.pending!.isPersistentRevoke, isTrue);
    expect(
        j.operations.pending!.persistentCommand.command
            .revokeRuntimePersistentRepair.expectedRecordRevision,
        Int64(2));
    expect(find.textContaining('正在生效'), findsNothing);
    expect(find.textContaining('已撤销'), findsWidgets);
    expect(j.host.commands.where((v) => v.hasMutationRef()), hasLength(1));
    await tester.pumpWidget(const SizedBox.shrink());
  });
  for (final scale in [1.0, 2.0]) {
    testWidgets(
        'Chinese review remains scrollable and keeps Stop at scale $scale',
        (tester) async {
      await tester.binding.setSurfaceSize(const Size(390, 844));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final j = Journey();
      addTearDown(j.dispose);
      await j.open(tester, scale: scale);
      expect(tester.takeException(), isNull);
      final directory = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
      if (directory != null) {
        final boundary = tester.renderObject<RenderRepaintBoundary>(
            find.byKey(const Key('persistent-journey-image')));
        await tester.runAsync(() async {
          final image = await boundary.toImage(pixelRatio: 1),
              bytes = await image.toByteData(format: ui.ImageByteFormat.png);
          await Directory(directory).create(recursive: true);
          await File('$directory/persistent-review-$scale.png')
              .writeAsBytes(bytes!.buffer.asUint8List());
          image.dispose();
        });
      }
      await showVisible(tester, find.byKey(const Key('persistent-save')));
      await tester.pumpAndSettle();
      expect(find.text('停止连接'), findsOneWidget);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
}
