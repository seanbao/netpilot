import 'dart:async';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/persistent_repair_review_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_persistent_repairs.dart';
import 'package:netpilot/bridge/control_v1_persistent_repair_mutations.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/profile_repair_input_models.dart';
import 'package:netpilot/rules/persistent_repair_draft_store.dart';
import 'package:netpilot/rules/persistent_repair_drafts_card.dart';
import 'package:netpilot/rules/restored_repair_inputs_panel.dart';
import 'persistent_repair_draft_test.dart' show DraftHost;
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'scoped_persistent_repair_current_fixture_test.dart'
    show currentPersistentPair;
import 'temporary_target_operation_coordinator_test.dart'
    show TemporaryIntentStore;

Future<void> visible(WidgetTester tester, Finder finder) async {
  final scroll = find
      .descendant(
          of: find.byKey(const Key('persistent-review-scroll')),
          matching: find.byType(Scrollable))
      .first;
  tester.state<ScrollableState>(scroll).position.jumpTo(0);
  await tester.pump();
  await tester.scrollUntilVisible(finder, 180, scrollable: scroll);
  await Scrollable.ensureVisible(tester.element(finder), alignment: .2);
  await tester.pumpAndSettle();
}

// Actual immutable current binary data feeds the ordinary production review,
// client and coordinator. This scripted transport tests App behavior only:
// historical preparation metadata here is NOT a live actor or permission.
class CurrentScopedPersistentJourney {
  CurrentScopedPersistentJourney(
      {this.drafts,
      this.language = AppLanguage.en,
      this.loadPair = currentPersistentPair});
  final (pb.RequestEnvelope, pb.ResponseEnvelope) Function(String) loadPair;
  final PersistentRepairDraftStore? drafts;
  final AppLanguage language;
  final store = TemporaryIntentStore();
  final requests = <pb.ExecuteRequest>[];
  late final previewPair = loadPair('preview');
  late final applyPair = loadPair('apply');
  late final revokePair = loadPair('revoke');
  bool sent = false, lostReply = false, current = true, failPreview = false;
  bool used = false, revoked = false;
  String get readStage => revoked
      ? 'inactive'
      : used
          ? 'used'
          : sent
              ? 'active'
              : 'empty';
  late int now = previewPair.$2.completedUnixMs.toInt();
  late final reader = ControlV1PersistentRepairClient(execute);
  late final writer = ControlV1PersistentRepairMutationClient(execute,
      prepareHandle: (op, fingerprint) {
    final ref =
        (op == common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR
                ? revokePair
                : applyPair)
            .$1
            .mutationRef;
    expect(op, ref.operation);
    expect(fingerprint, ref.payloadFingerprint);
    return NetPilotMutationHandle(ref);
  });
  late final operations = TargetOperationCoordinator(
      store: store,
      clearClient: null,
      verificationClient: null,
      persistentReader: reader,
      persistentClient: writer);

  Future<pb.ExecuteResponse> execute(common.Operation op, pb.ExecuteRequest q,
      pb.ExecuteResponse_Result result,
      {bool mutation = false,
      Duration? timeout,
      NetPilotMutationHandle? resumeHandle,
      ProfileContentLeaseView? profileContentLease,
      void Function(pb.ExecuteResponse)? validateMutationResult}) async {
    requests.add(q.deepCopy()..freeze());
    if (q.hasPreviewRuntimePersistentRepair()) {
      expect(mutation, false);
      expect(q, previewPair.$1.execute);
      if (failPreview) throw TimeoutException('current preview unavailable');
      return previewPair.$2.execute;
    }
    if (q.hasReadRuntimePersistentRepairs()) {
      expect(mutation, false);
      final pair = loadPair(readStage);
      expect(q, pair.$1.execute);
      return pair.$2.execute;
    }
    if (q.hasApplyRuntimePersistentRepair()) {
      expect(store.value.intent!.persistentScopedReview,
          previewPair.$2.execute.previewRuntimePersistentRepair.scoped);
      expect(store.value.intent!.persistentCommand.command, q);
      expect(q, applyPair.$1.execute);
      expect(resumeHandle!.toProto(), applyPair.$1.mutationRef);
      expect(mutation, true);
      sent = true;
      if (lostReply) {
        throw TimeoutException('scripted lost current apply receipt');
      }
      return applyPair.$2.execute;
    }
    if (q.hasRevokeRuntimePersistentRepair()) {
      expect(mutation, true);
      expect(sent && !revoked, isTrue);
      expect(store.value.intent!.isPersistentRevoke, isTrue);
      expect(store.value.intent!.persistentCommand.command, q);
      expect(q, revokePair.$1.execute);
      expect(resumeHandle!.toProto(), revokePair.$1.mutationRef);
      revoked = true;
      return revokePair.$2.execute;
    }
    expect(q.hasQueryMutation(), true);
    expect(mutation, false);
    expect(q.queryMutation.ref, applyPair.$1.mutationRef);
    final original = applyPair.$2.execute.applyRuntimePersistentRepair;
    return pb.ExecuteResponse(
        queryMutation: pb.QueryMutationResponse(
            receipt: original.mutation,
            committedProfileId: original.profileId,
            persistentRepair: original.result));
  }

  Widget app({WidgetBuilder? rules}) {
    final p = previewPair.$1.execute.previewRuntimePersistentRepair;
    final r = previewPair.$2.execute.previewRuntimePersistentRepair.scoped;
    final choice = pb.RuntimeTemporaryTargetScopedCandidate(
        candidateReference: p.selectedCandidateReference,
        direction: r.recipe.selectedDirection,
        rootName: r.recipe.selectedRoot.name,
        leafName: r.recipe.hasFirstMember()
            ? r.recipe.firstMember.name
            : r.recipe.selectedRoot.name);
    return AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Builder(
                builder: (context) => Scaffold(
                        body: Column(children: [
                      TextButton(
                          key: const Key('open-current-persistent'),
                          onPressed: () => Navigator.of(context).push<void>(MaterialPageRoute(
                              builder: (_) => PersistentRepairReviewPage(
                                  client: reader,
                                  operations: operations,
                                  profile: ProfileView(
                                      id: p.profileId,
                                      sourceName: 'Actual current scoped data',
                                      configHash: r.profileContentSha256,
                                      contentSha256: r.profileContentSha256,
                                      engine: 'mihomo',
                                      nodes: [],
                                      proxyGroups: [],
                                      rules: [],
                                      warnings: []),
                                  configurationRevision: p
                                      .expectedConfigurationRevision,
                                  comparisonIdentity: '',
                                  scopedReference: p.scoped,
                                  comparisonReference: p.comparisonReference,
                                  scopedContext:
                                      pb.RuntimeTemporaryTargetScopedContext(
                                          target: r.evidence.target,
                                          originalAdapter:
                                              r.recipe.originalRoot.name,
                                          originalDirection:
                                              r.recipe.originalDirection),
                                  scopedCandidate: choice,
                                  draftStore: drafts,
                                  isCurrentOwner: () => current,
                                  nowMs: () => now,
                                  connectionControlsBuilder: (_,
                                          {required bool
                                              localOperationInProgress,
                                          required bool compact}) =>
                                      TextButton(
                                          onPressed: () => current = false,
                                          child: const Text('Stop connection')),
                                  onChanged: (_) {}))),
                          child: const Text('Review current repair')),
                      if (rules != null)
                        TextButton(
                            onPressed: () => Navigator.of(context)
                                .push<void>(MaterialPageRoute(builder: rules)),
                            child: const Text('Rules')),
                    ])))));
  }

  Future<void> open(WidgetTester tester, {WidgetBuilder? rules}) async {
    await operations.refresh();
    await tester.pumpWidget(app(rules: rules));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('open-current-persistent')));
    await tester.pumpAndSettle();
  }

  Future<void> review(WidgetTester tester) async {
    final required = find.byKey(const Key('persistent-required-permission'));
    await visible(tester, required);
    await tester.tap(required);
    await tester.pumpAndSettle();
    final preview = find.byKey(const Key('persistent-preview'));
    await visible(tester, preview);
    await tester.tap(preview);
    await tester.pumpAndSettle();
  }
}

void main() {
  for (final language in AppLanguage.values) {
    for (final failedPreview in [false, true]) {
      testWidgets(
          'first scoped edits survive Back until explicit discard $language failedPreview=$failedPreview',
          (tester) async {
        final host = DraftHost();
        final drafts = HostPersistentRepairDraftStore(host);
        final j =
            CurrentScopedPersistentJourney(drafts: drafts, language: language)
              ..failPreview = failedPreview;
        addTearDown(j.operations.dispose);
        await j.open(tester);
        if (failedPreview) await j.review(tester);
        await visible(tester, find.byKey(const Key('persistent-advanced')));
        await tester.tap(find.byKey(const Key('persistent-advanced')));
        await tester.pumpAndSettle();
        final custom = find.byType(SwitchListTile);
        await visible(tester, custom);
        await tester.tap(custom);
        await tester.pumpAndSettle();
        final field = find.byKey(const Key('persistent-scope-0'));
        await visible(tester, field);
        await tester.enterText(field, 'unfinished scope input');
        await tester.pumpAndSettle();
        expect(host.writes, isEmpty);
        await tester.pageBack();
        await tester.pumpAndSettle();
        expect(find.byType(PersistentRepairReviewPage), findsOneWidget);
        expect(tester.widget<TextField>(field).controller!.text,
            'unfinished scope input');
        expect(find.text('Edits are saved automatically. Continue from Rules.'),
            findsNothing);
        expect(find.text('编辑内容会自动保存，可从规则页继续。'), findsNothing);
        final leave = find.text(language == AppLanguage.en
            ? 'Leave with saved draft'
            : '退出，保留已保存草稿');
        await visible(tester, leave);
        await tester.tap(leave);
        await tester.pumpAndSettle();
        await tester.tap(
            find.text(language == AppLanguage.en ? 'Keep editing' : '继续编辑'));
        await tester.pumpAndSettle();
        expect(find.byType(PersistentRepairReviewPage), findsOneWidget);
        expect(tester.widget<TextField>(field).controller!.text,
            'unfinished scope input');
        await visible(tester, leave);
        await tester.tap(leave);
        await tester.pumpAndSettle();
        await tester
            .tap(find.text(language == AppLanguage.en ? 'Leave page' : '退出页面'));
        await tester.pumpAndSettle();
        expect(find.byType(PersistentRepairReviewPage), findsNothing);
        expect(host.writes, isEmpty);
        expect(j.sent, false);
        expect(j.store.value.intent, isNull);
        expect(j.requests.where((q) => q.hasApplyRuntimePersistentRepair()),
            isEmpty);
        expect(j.requests.where((q) => q.hasPreviewRuntimePersistentRepair()),
            hasLength(failedPreview ? 1 : 0));
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }
  }

  testWidgets('reverting first scoped edits can leave without a false save',
      (tester) async {
    final host = DraftHost();
    final j = CurrentScopedPersistentJourney(
        drafts: HostPersistentRepairDraftStore(host));
    addTearDown(j.operations.dispose);
    await j.open(tester);
    await visible(tester, find.byKey(const Key('persistent-advanced')));
    await tester.tap(find.byKey(const Key('persistent-advanced')));
    await tester.pumpAndSettle();
    final custom = find.byType(SwitchListTile);
    await visible(tester, custom);
    await tester.tap(custom);
    await tester.pumpAndSettle();
    final field = find.byKey(const Key('persistent-scope-0'));
    await visible(tester, field);
    await tester.enterText(field, 'changed');
    await tester.pumpAndSettle();
    await tester.enterText(field, '');
    await tester.pumpAndSettle();
    await visible(tester, custom);
    await tester.tap(custom);
    await tester.pumpAndSettle();
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.byType(PersistentRepairReviewPage), findsNothing);
    expect(host.writes, isEmpty);
    expect(j.requests, isEmpty);
    expect(j.store.value.intent, isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('first current scoped recipe makes subsequent raw edits durable',
      (tester) async {
    final host = DraftHost();
    final drafts = HostPersistentRepairDraftStore(host);
    final j = CurrentScopedPersistentJourney(drafts: drafts);
    addTearDown(j.operations.dispose);
    await j.open(tester);
    await j.review(tester);
    await visible(tester, find.byKey(const Key('persistent-advanced')));
    await tester.tap(find.byKey(const Key('persistent-advanced')));
    await tester.pumpAndSettle();
    await visible(tester, find.byType(SwitchListTile));
    await tester.tap(find.byType(SwitchListTile));
    await tester.pumpAndSettle();
    final field = find.byKey(const Key('persistent-scope-0'));
    await visible(tester, field);
    await tester.enterText(field, 'unfinished raw scope');
    await tester.pumpAndSettle();
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.byType(PersistentRepairReviewPage), findsNothing);
    final request = j.previewPair.$1.execute.previewRuntimePersistentRepair;
    final target = j.previewPair.$2.execute.previewRuntimePersistentRepair
        .scoped.evidence.target;
    final saved = await HostPersistentRepairDraftStore(host)
        .load(request.profileId, target);
    expect(saved!.fields[0], 'unfinished raw scope');
    expect(saved.scopedRecipe,
        j.previewPair.$2.execute.previewRuntimePersistentRepair.scoped.recipe);
    expect(saved.customScope, true);
    expect(j.sent, false);
    expect(j.store.value.intent, isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'ordinary Rules restored scoped recipe saves only an inert draft with no named-route choice or verification',
      (tester) async {
    final (q, first) = currentPersistentPair('page-first', portable: true);
    final (_, second) = currentPersistentPair('page-second', portable: true);
    final page = first.execute.readProfileRepairInputs;
    final input = page.inputs.first;
    final host = DraftHost();
    final store = HostPersistentRepairDraftStore(host);
    final intentStore = TemporaryIntentStore();
    final operations = TargetOperationCoordinator(
        store: intentStore, clearClient: null, verificationClient: null);
    addTearDown(operations.dispose);
    await operations.refresh();
    var reads = 0, continues = 0;
    final client = ControlV1ProfileRepairInputClient((op, sent, result,
            {mutation = false,
            timeout,
            resumeHandle,
            profileContentLease,
            validateMutationResult}) async {
      expect(op, common.Operation.OPERATION_READ_PROFILE_REPAIR_INPUTS);
      expect(mutation, false);
      return reads++ == 0 ? first.execute : second.execute;
    },
        prepareHandle: (_, __) =>
            throw StateError('restoration cannot create permission'));
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Scaffold(
                body: ListView(children: [
              RestoredRepairInputsPanel(
                  profile: ProfileView(
                      id: q.execute.readProfileRepairInputs.profileId,
                      sourceName: 'Actual SQLite restored input',
                      configHash: '',
                      contentSha256: '',
                      engine: 'mihomo',
                      nodes: [],
                      proxyGroups: [],
                      rules: [],
                      warnings: []),
                  configurationRevision: page.configurationRevision,
                  client: client,
                  operations: operations,
                  drafts: store,
                  connectionControlsBuilder: (_,
                          {required bool localOperationInProgress,
                          required bool compact}) =>
                      const SizedBox(height: 20),
                  onContinue: (_) => continues++)
            ])))));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Restored inputs to review'));
    await tester.pumpAndSettle();
    await tester.tap(find.text(input.target.value));
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.text('Edit draft'));
    await tester.tap(find.text('Edit draft'));
    await tester.pumpAndSettle();
    expect(find.byType(PersistentRepairDraftEditorPage), findsOneWidget);
    expect(find.text('Choose a draft route'), findsNothing);
    final saved = await store.load(page.profileId, input.target);
    expect(saved!.scopedRecipe, input.scopedRecipe);
    expect(saved.selectedPath.name, isEmpty);
    expect(intentStore.value.intent, isNull);
    expect(reads, 2);
    expect(host.writes, hasLength(1));
    final again = find.text('Open target and compare again');
    await tester.scrollUntilVisible(again, 180,
        scrollable: find
            .descendant(
                of: find.byType(PersistentRepairDraftEditorPage),
                matching: find.byType(Scrollable))
            .first);
    await tester.tap(again);
    await tester.pumpAndSettle();
    expect(continues, 1);
    expect(intentStore.value.intent, isNull);
    expect(reads, 2);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'ordinary scoped review asks only required consent and durable save, persists exact bytes before send, keeps installation independent',
      (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final j = CurrentScopedPersistentJourney();
    addTearDown(j.operations.dispose);
    await j.open(tester);
    expect(j.requests, isEmpty);
    expect(find.byKey(const Key('persistent-required-permission')),
        findsOneWidget);
    expect(
        find.byKey(const Key('persistent-required-direction')), findsNothing);
    expect(find.textContaining('Confirm this branch within'), findsOneWidget);
    await visible(tester, find.byKey(const Key('persistent-save')));
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('persistent-save')))
            .onPressed,
        isNull);
    await j.review(tester);
    expect(j.requests.where((v) => v.hasPreviewRuntimePersistentRepair()),
        hasLength(1));
    await visible(tester, find.byKey(const Key('persistent-save')));
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('persistent-save')))
            .onPressed,
        isNull);
    final ack = find.descendant(
        of: find.byKey(const Key('persistent-durable-ack')),
        matching: find.byType(Checkbox));
    await visible(tester, ack);
    await tester.tap(ack);
    await tester.pumpAndSettle();
    final save = find.byKey(const Key('persistent-save'));
    await visible(tester, save);
    await tester.tap(save);
    await tester.pumpAndSettle();
    expect(j.sent, true);
    expect(
        j.store.value.intent!.facts.persistentRepairApply.hasReviewed(), false);
    expect(j.store.value.intent!.facts.persistentRepairApply.hasScoped(), true);
    expect(j.requests.where((v) => v.hasApplyRuntimePersistentRepair()),
        hasLength(1));
    expect(find.text('Stop connection'), findsWidgets);
    // Captured current Native ACK is historical relative to the UI wall clock;
    // the normal panel must not silently retime it into current activation.
    await visible(tester, find.textContaining('Status needs refresh').first);
    expect(find.textContaining('Status needs refresh'), findsWidgets);
    expect(j.store.value.intent, isNotNull);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'lost scoped apply reply restores only the original Query and exact review, never a preview or consent',
      (tester) async {
    final j = CurrentScopedPersistentJourney()..lostReply = true;
    addTearDown(j.operations.dispose);
    await j.open(tester);
    await j.review(tester);
    final ack = find.descendant(
        of: find.byKey(const Key('persistent-durable-ack')),
        matching: find.byType(Checkbox));
    await visible(tester, ack);
    await tester.tap(ack);
    await tester.pumpAndSettle();
    await visible(tester, find.byKey(const Key('persistent-save')));
    await tester.tap(find.byKey(const Key('persistent-save')));
    await tester.pumpAndSettle();
    final saved = j.store.value.intent!;
    expect(saved.persistentScopedReview, isNotNull);
    final before = j.requests.length;
    final recovered = TargetOperationCoordinator(
        store: j.store,
        clearClient: null,
        verificationClient: null,
        persistentClient: j.writer,
        persistentReader: j.reader);
    addTearDown(recovered.dispose);
    await recovered.refresh();
    expect(j.requests.skip(before), isNotEmpty);
    expect(j.requests.skip(before).every((v) => v.hasQueryMutation()), true);
    expect(recovered.pending!.facts, saved.facts);
    expect(recovered.persistentStatus!.persistentRepair.recordId,
        j.applyPair.$2.execute.applyRuntimePersistentRepair.result.recordId);
    expect(j.requests.where((v) => v.hasApplyRuntimePersistentRepair()),
        hasLength(1));
    expect(j.requests.where((v) => v.hasPreviewRuntimePersistentRepair()),
        hasLength(1));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  test(
      'pending scoped review cannot carry legacy DTO, missing durable consent, or expanded priority DTOs',
      () {
    final j = CurrentScopedPersistentJourney();
    final prepared = PreparedPersistentRepairMutation(j.applyPair.$1.execute,
        NetPilotMutationHandle(j.applyPair.$1.mutationRef));
    final intent = PendingTargetOperationView.persistentRepair(
        command: prepared,
        scoped: j.previewPair.$2.execute.previewRuntimePersistentRepair.scoped);
    for (final changed in [
      intent.facts.deepCopy()
        ..persistentRepairApply.reviewed = pb.RuntimePersistentRepairReview(),
      intent.facts.deepCopy()
        ..persistentRepairApply.command.clearAcknowledgePersistent(),
      intent.facts.deepCopy()
        ..persistentRepairApply.command.acknowledgePersistent = false,
      intent.facts.deepCopy()
        ..persistentRepairApply.scoped.permissions.proxyToDirect = true,
    ]) {
      expect(() => PendingTargetOperationView(changed), throwsException);
    }
    final wide = intent.facts.deepCopy();
    wide.persistentRepairApply.potentialPriorityChanges.add(
        pb.RuntimePersistentRepairPriorityChange(
            recordId: 'prr1:${'a' * 32}',
            recordRevision: Int64.ONE,
            recordSha256: 'sha256:${'a' * 64}',
            scoped: intent.persistentScopedReview));
    expect(() => PendingTargetOperationView(wide), throwsException);
  });
}
