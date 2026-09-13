import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/host_rule_draft_store.dart';
import 'package:netpilot/rules/rule_draft_store.dart';
import 'package:netpilot/rules/rule_drafts_card.dart';
import 'package:netpilot/rules/rule_overlay_dialog.dart';

void main() {
  for (final discard in [false, true]) {
    testWidgets(
        'known w0 reverted after unknown w1 is settled before ${discard ? 'Discard' : 'Back'}',
        (tester) async {
      const t = AppStrings(AppLanguage.en);
      final host = _DraftHost()
        ..put(RuleDraftRecord(
            baseline: _baseline('a'),
            input: _draft('old.example'),
            writeId: 'w0',
            updatedAtMs: 1))
        ..put(RuleDraftRecord(
            baseline: _baseline('a', profile: 'profile-b'),
            input: _draft('private-other.example'),
            writeId: 'foreign-original',
            updatedAtMs: 1));
      final other = host.records[('profile-b', '')]!;
      final store = HostRuleDraftStore(host);
      final session = RuleDraftSession(
          store: store,
          currentBaseline: () => _baseline('a'),
          baseline: _baseline('a'),
          ruleId: '');
      RuleOverlayDraft? submitted;
      await tester.pumpWidget(_app(
          AppLanguage.en,
          Builder(
              builder: (context) => TextButton(
                  onPressed: () async {
                    submitted = await showRuleOverlayDraftDialog(
                        context: context,
                        draft: _draft('old.example'),
                        availablePaths: _paths,
                        draftSession: session,
                        isCurrent: () => session.isCurrent);
                  },
                  child: const Text('Open')))));
      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();
      expect(session.lastSaved!.writeId, 'w0');
      expect(session.hasUnacknowledgedWrite, isFalse);
      host.loseNextReply = true;
      await tester.enterText(find.byType(TextField).first, 'new.example');
      await tester.pumpAndSettle();
      final unknown = host.attempts.single;
      expect(find.text(t.ruleDraftSaveFailed), findsOneWidget);
      expect(session.lastSaved!.writeId, 'w0');
      expect(session.hasUnacknowledgedWrite, isTrue);
      expect(host.records[('profile-a', '')]!.writeId, unknown.writeId);

      // Equal to lastSaved does not settle the later, committed unknown write.
      await tester.enterText(find.byType(TextField).first, 'old.example');
      await tester.pumpAndSettle();
      expect(host.attempts, hasLength(3));
      expect(host.attempts[1].writeId, unknown.writeId);
      expect(host.attempts[1].json, unknown.json);
      final reverted = host.attempts.last;
      expect(reverted.writeId, isNot(unknown.writeId));
      expect(reverted.writeId, isNot('w0'));
      expect(host.expectedWrites, ['w0', 'w0', unknown.writeId]);
      expect(session.hasUnacknowledgedWrite, isFalse);
      expect(find.text(t.ruleDraftSaveFailed), findsNothing);
      expect(
          (await HostRuleDraftStore(host).load('profile-a', ''))!.input.value,
          'old.example');

      if (discard) {
        await tester.tap(find.byTooltip(t.ruleDraftActions));
        await tester.pumpAndSettle();
        await tester.tap(find.text(t.ruleDraftDiscard));
      } else {
        await tester.binding.handlePopRoute();
      }
      await tester.pumpAndSettle();
      expect(find.byType(RuleOverlayDialog), findsNothing);
      expect(submitted, isNull, reason: 'draft recovery never applies a rule');
      expect(host.attempts, hasLength(3),
          reason: 'Back needs no settled rewrite');
      if (discard) {
        expect(await HostRuleDraftStore(host).load('profile-a', ''), isNull);
        expect(host.deletions, [reverted.writeId]);
      } else {
        expect(
            (await HostRuleDraftStore(host).load('profile-a', ''))!.input.value,
            'old.example');
        expect(host.deletions, isEmpty);
      }
      expect(host.records[('profile-b', '')], same(other));
      expect(tester.takeException(), isNull);
    });
  }

  for (final discard in [false, true]) {
    testWidgets(
        'lost draft reply recovers before ${discard ? 'Discard' : 'new input and Back'}',
        (tester) async {
      const t = AppStrings(AppLanguage.en);
      final store = _Store()..loseNextReply = true;
      final session = RuleDraftSession(
          store: store,
          currentBaseline: () => _baseline('a'),
          baseline: _baseline('a'),
          ruleId: '');
      RuleOverlayDraft? submitted;
      await tester.pumpWidget(_app(
          AppLanguage.en,
          Builder(
              builder: (context) => TextButton(
                  onPressed: () async {
                    submitted = await showRuleOverlayDraftDialog(
                        context: context,
                        draft: _draft(''),
                        availablePaths: _paths,
                        draftSession: session,
                        isCurrent: () => session.isCurrent);
                  },
                  child: const Text('Open')))));
      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField).first, 'first.example');
      await tester.pumpAndSettle();
      expect(find.text(t.ruleDraftSaveFailed), findsOneWidget);
      final originalAttempt = store.attempts.single;
      expect(session.lastSaved, isNull);
      expect((await store.load('profile-a', ''))!.input.value, 'first.example');

      if (discard) {
        await tester.tap(find.byTooltip(t.ruleDraftActions));
        await tester.pumpAndSettle();
        await tester.tap(find.text(t.ruleDraftDiscard));
      } else {
        await tester.enterText(
            find.byType(TextField).first, '  later incomplete ');
        await tester.pumpAndSettle();
        expect(find.text(t.ruleDraftSaveFailed), findsNothing);
        await tester.binding.handlePopRoute();
      }
      await tester.pumpAndSettle();
      expect(find.byType(RuleOverlayDialog), findsNothing);
      expect(submitted, isNull, reason: 'draft recovery never applies a rule');
      expect(store.attempts[1], same(originalAttempt));
      expect(store.attempts[1].writeId, originalAttempt.writeId);
      final saved = await store.load('profile-a', '');
      if (discard) {
        expect(store.attempts, hasLength(2));
        expect(saved, isNull);
      } else {
        expect(store.attempts, hasLength(3));
        expect(saved!.input.value, '  later incomplete ');
      }
      expect(tester.takeException(), isNull);
    });
  }

  for (final clearInput in [false, true]) {
    testWidgets('incomplete edited draft is retained, cleared=$clearInput',
        (tester) async {
      const t = AppStrings(AppLanguage.en);
      final store = _Store();
      final session = RuleDraftSession(
          store: store,
          currentBaseline: () => _baseline('a'),
          baseline: _baseline('a'),
          ruleId: '');
      await tester.pumpWidget(_app(
          AppLanguage.en,
          Builder(
              builder: (context) => TextButton(
                  onPressed: () => showRuleOverlayDraftDialog(
                      context: context,
                      draft: _draft(''),
                      availablePaths: _paths,
                      draftSession: session),
                  child: const Text('Open')))));
      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField).first, ' unfinished ');
      await tester.pumpAndSettle();
      if (clearInput) {
        await tester.enterText(find.byType(TextField).first, '');
        await tester.pumpAndSettle();
      }
      await tester.tap(find.byTooltip(t.ruleDraftKeepAndClose));
      await tester.pumpAndSettle();
      final saved = await store.load('profile-a', '');
      expect(saved, isNotNull);
      expect(saved!.input.value, clearInput ? '' : ' unfinished ');
    });
  }

  for (final systemBack in [false, true]) {
    testWidgets(
        'untouched empty editor leaves no draft, systemBack=$systemBack',
        (tester) async {
      const t = AppStrings(AppLanguage.en);
      final store = _Store();
      final session = RuleDraftSession(
          store: store,
          currentBaseline: () => _baseline('a'),
          baseline: _baseline('a'),
          ruleId: '');
      await tester.pumpWidget(_app(
          AppLanguage.en,
          Builder(
              builder: (context) => TextButton(
                  onPressed: () => showRuleOverlayDraftDialog(
                      context: context,
                      draft: _draft(''),
                      availablePaths: _paths,
                      draftSession: session),
                  child: const Text('Open')))));
      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();
      if (systemBack) {
        await tester.binding.handlePopRoute();
      } else {
        await tester.tap(find.byTooltip(t.ruleDraftKeepAndClose));
      }
      await tester.pumpAndSettle();
      expect(find.byType(RuleOverlayDialog), findsNothing);
      expect(store.writes, 0);
      expect(await store.list('profile-a'), isEmpty);
    });
  }

  for (final language in AppLanguage.values) {
    testWidgets(
        'draft restores after editor restart and requires explicit revision review ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      final store = _Store();
      var current = _baseline('revision-a');
      RuleDraftSession session() => RuleDraftSession(
          store: store,
          currentBaseline: () => current,
          baseline: current,
          ruleId: '');
      var activeSession = session();
      RuleOverlayDraft? submitted;
      Future<void> mount() => tester.pumpWidget(_app(
          language,
          Builder(
              builder: (context) => TextButton(
                  onPressed: () async {
                    submitted = await showRuleOverlayDraftDialog(
                        context: context,
                        draft: _draft('initial.example'),
                        availablePaths: _paths,
                        draftSession: activeSession,
                        isCurrent: () => activeSession.isCurrent);
                  },
                  child: const Text('Open')))));
      await mount();
      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField).first, 'restored.example');
      await tester.pumpAndSettle();
      final writesBeforeClose = store.writes;
      await tester.tap(find.byTooltip(t.ruleDraftKeepAndClose));
      await tester.pumpAndSettle();
      expect(store.writes, writesBeforeClose,
          reason: 'closing must not rewrite an already durable input');
      expect(submitted, isNull);
      expect(
          (await store.load('profile-a', ''))!.input.value, 'restored.example');
      await tester.pumpWidget(const SizedBox());
      current = _baseline('revision-b', content: 'updated-content');
      activeSession = session();
      await mount();
      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();
      expect(find.text('restored.example'), findsOneWidget);
      expect(find.text(t.ruleDraftRestored), findsOneWidget);
      expect(
          find.widgetWithText(FilledButton, t.ruleDraftReview), findsOneWidget);
      expect(submitted, isNull);
      expect(find.text(t.ruleDraftNeedsReview), findsOneWidget);
      await tester.ensureVisible(find.text(t.ruleDraftReview));
      await tester.tap(find.text(t.ruleDraftReview));
      await tester.pumpAndSettle();
      expect(find.textContaining('updated-content'), findsNothing);
      await tester.ensureVisible(find.text(t.technicalDetails));
      await tester.tap(find.text(t.technicalDetails));
      await tester.pumpAndSettle();
      expect(find.text('updated-content'), findsOneWidget);
      expect(
          find.byTooltip(
              t.isZh ? '复制 现配置 SHA-256' : 'Copy Current profile SHA-256'),
          findsOneWidget);
      await tester.tap(find.text(t.ruleDraftAcceptReview));
      await tester.pumpAndSettle();
      expect(submitted, isNull, reason: 'review confirmation must not submit');
      expect(
          activeSession.reviewedBaseline.configurationRevision, 'revision-b');
      await tester.tap(find.widgetWithText(FilledButton, t.addRule));
      await tester.pumpAndSettle();
      expect(submitted!.value, 'restored.example');
    });
  }

  for (final language in AppLanguage.values) {
    testWidgets('persistent expired draft at 360x640 2x ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      final t = AppStrings(language);
      final store = _Store();
      var current = _baseline('a');
      final session = RuleDraftSession(
          store: store,
          currentBaseline: () => current,
          baseline: current,
          ruleId: '');
      await tester.pumpWidget(_app(
          language,
          Builder(
              builder: (context) => TextButton(
                  onPressed: () => showRuleOverlayDraftDialog(
                      context: context,
                      draft: _draft('small.example'),
                      availablePaths: _paths,
                      draftSession: session,
                      isCurrent: () => session.isCurrent),
                  child: const Text('Open')))));
      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();
      current = _baseline('b');
      await tester.tap(find.widgetWithText(FilledButton, t.addRule));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      await tester.ensureVisible(find.byType(TextField).first);
      await tester.pumpAndSettle();
      await tester.enterText(
          find.byType(TextField).first, 'edited.small.example');
      await tester.pumpAndSettle();
      expect(find.byTooltip(t.ruleDraftKeepAndClose).hitTestable(),
          findsOneWidget);
      await tester.tap(find.byTooltip(t.ruleDraftKeepAndClose));
      await tester.pumpAndSettle();
      expect(find.byType(RuleOverlayDialog), findsNothing);
      expect((await store.load('profile-a', ''))!.input.value,
          'edited.small.example');
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets(
      'removed selected path requires explicit replacement after review',
      (tester) async {
    const t = AppStrings(AppLanguage.en);
    final store = _Store();
    var current = _baseline('a');
    final session = RuleDraftSession(
        store: store,
        currentBaseline: () => current,
        baseline: current,
        ruleId: '');
    RuleOverlayDraft? result;
    await tester.pumpWidget(_app(
        AppLanguage.en,
        Builder(
            builder: (context) => TextButton(
                onPressed: () async {
                  result = await showRuleOverlayDraftDialog(
                      context: context,
                      draft: RuleOverlayDraft(
                          kind: 'DOMAIN',
                          value: 'fixed.example',
                          strategy: 'balanced',
                          candidatePaths: const [],
                          fixedPath: _paths.last),
                      availablePaths: _paths,
                      draftSession: session,
                      isCurrent: () => session.isCurrent);
                },
                child: const Text('Open')))));
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    current = RuleDraftBaseline(
        profileId: 'profile-a',
        configurationRevision: 'b',
        profileContentSha256: 'changed',
        policySha256: 'policy',
        availablePaths: [_paths.first],
        originalRule: null);
    await tester.tap(find.widgetWithText(FilledButton, t.addRule));
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.text(t.ruleDraftReview));
    await tester.tap(find.text(t.ruleDraftReview));
    await tester.pumpAndSettle();
    await tester.tap(find.text(t.ruleDraftAcceptReview));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, t.addRule));
    await tester.pumpAndSettle();
    expect(result, isNull);
    expect(find.text(t.ruleDraftMissingPaths), findsOneWidget);
    expect(
        (await store.load('profile-a', ''))!.input.fixedPath!.label, 'Proxy');
  });

  testWidgets(
      'failed save stays open and reports restart limitation, retry then discard works',
      (tester) async {
    const t = AppStrings(AppLanguage.en);
    final store = _Store()..failSave = true;
    final session = RuleDraftSession(
        store: store,
        currentBaseline: () => _baseline('a'),
        baseline: _baseline('a'),
        ruleId: '');
    await tester.pumpWidget(_app(
        AppLanguage.en,
        Builder(
            builder: (context) => TextButton(
                onPressed: () => showRuleOverlayDraftDialog(
                    context: context,
                    draft: _draft('initial'),
                    availablePaths: _paths,
                    draftSession: session,
                    isCurrent: () => session.isCurrent),
                child: const Text('Open')))));
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).first, 'unsaved.example');
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip(t.ruleDraftKeepAndClose));
    await tester.pumpAndSettle();
    expect(find.byType(RuleOverlayDialog), findsOneWidget);
    expect(find.text(t.ruleDraftSaveFailed), findsOneWidget);
    expect(await store.load('profile-a', ''), isNull);
    store.failSave = false;
    await tester.ensureVisible(find.text(t.retry));
    await tester.tap(find.text(t.retry));
    await tester.pumpAndSettle();
    expect((await store.load('profile-a', ''))!.input.value, 'unsaved.example');
    await tester.tap(find.byTooltip(t.ruleDraftActions));
    await tester.pumpAndSettle();
    await tester.tap(find.text(t.ruleDraftDiscard));
    await tester.pumpAndSettle();
    expect(find.byType(RuleOverlayDialog), findsNothing);
    expect(await store.load('profile-a', ''), isNull);
    store.failSave = true;
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).first, 'cannot-save.example');
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip(t.ruleDraftActions));
    await tester.pumpAndSettle();
    await tester.tap(find.text(t.ruleDraftCloseUnsaved));
    await tester.pumpAndSettle();
    expect(find.byType(RuleOverlayDialog), findsNothing);
    expect(await store.load('profile-a', ''), isNull);
  });

  testWidgets(
      'Profile switch during review cannot adopt or write another profile',
      (tester) async {
    const t = AppStrings(AppLanguage.en);
    final store = _Store();
    var current = _baseline('a');
    final session = RuleDraftSession(
        store: store,
        currentBaseline: () => current,
        baseline: current,
        ruleId: '');
    await tester.pumpWidget(_app(
        AppLanguage.en,
        Builder(
            builder: (context) => TextButton(
                onPressed: () => showRuleOverlayDraftDialog(
                    context: context,
                    draft: _draft('bound.example'),
                    availablePaths: _paths,
                    draftSession: session,
                    isCurrent: () => session.isCurrent),
                child: const Text('Open')))));
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    current = _baseline('b');
    await tester.tap(find.widgetWithText(FilledButton, t.addRule));
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.text(t.ruleDraftReview));
    await tester.tap(find.text(t.ruleDraftReview));
    await tester.pumpAndSettle();
    current = _baseline('other', profile: 'profile-b');
    await tester.tap(find.text(t.ruleDraftAcceptReview));
    await tester.pumpAndSettle();
    expect(session.reviewedBaseline.configurationRevision, 'a');
    expect(find.byType(RuleOverlayDialog), findsOneWidget);
    await tester.tap(find.byTooltip(t.ruleDraftKeepAndClose));
    await tester.pumpAndSettle();
    expect(await store.list('profile-b'), isEmpty);
    expect((await store.load('profile-a', ''))!.input.value, 'bound.example');
  });

  testWidgets('deleted-rule draft is discoverable and list isolates profiles',
      (tester) async {
    final store = _Store();
    for (final profile in ['profile-a', 'profile-b']) {
      await store.save(RuleDraftRecord(
          baseline: _baseline('old', profile: profile),
          input: _draft('$profile.example', id: 'deleted-rule'),
          writeId: profile,
          updatedAtMs: 1000));
    }
    RuleOverlayDraft? resumed;
    await tester.pumpWidget(_app(
        AppLanguage.en,
        RuleDraftsCard(
            store: store,
            profileId: 'profile-a',
            configurationRevision: 'new',
            busy: false,
            onResume: (draft) async => resumed = draft)));
    await tester.pumpAndSettle();
    expect(find.textContaining('profile-b.example'), findsNothing);
    await tester.tap(find.text('DOMAIN profile-a.example'));
    await tester.pumpAndSettle();
    expect(resumed!.id, 'deleted-rule');
    await tester.pumpWidget(_app(
        AppLanguage.en,
        RuleDraftsCard(
            store: store,
            profileId: 'profile-a',
            configurationRevision: '',
            busy: false,
            onResume: (draft) async => resumed = draft)));
    await tester.pumpAndSettle();
    expect(
        find.text(
            const AppStrings(AppLanguage.en).ruleDraftRevisionUnavailable),
        findsOneWidget);
    final tile = tester.widget<ListTile>(
        find.widgetWithText(ListTile, 'DOMAIN profile-a.example'));
    expect(tile.onTap, isNull,
        reason: 'legacy authority cannot silently restore an unreviewed draft');
  });

  test(
      'serialized incomplete draft retains text, order and exact baseline; stale deletion cannot erase newer draft',
      () async {
    final store = _Store();
    final record = RuleDraftRecord(
        baseline: _baseline('a'),
        input: _draft('  incomplete '),
        writeId: 'first',
        updatedAtMs: 1);
    await store.save(record);
    final restored = await store.load('profile-a', '');
    expect(restored!.input.value, '  incomplete ');
    expect(restored.baseline.configurationRevision, 'a');
    final session = RuleDraftSession(
        store: store,
        currentBaseline: () => _baseline('b'),
        baseline: _baseline('b'),
        ruleId: '');
    await session.load();
    expect(session.isCurrent, isFalse);
    await store.save(RuleDraftRecord(
        baseline: _baseline('a'),
        input: _draft('new'),
        writeId: 'second',
        updatedAtMs: 2));
    await session.discard();
    expect((await store.load('profile-a', ''))!.input.value, 'new');
  });
  for (final language in AppLanguage.values) {
    for (final laterWriter in [false, true]) {
      testWidgets(
          'draft actions cancel keeps editor and exact-WID discard protects other input '
          '${language.name} laterWriter=$laterWriter', (tester) async {
        final t = AppStrings(language);
        final host = _DraftHost()
          ..put(RuleDraftRecord(
              baseline: _baseline('a'),
              input: _draft('own.example'),
              writeId: 'own-w0',
              updatedAtMs: 1))
          ..put(RuleDraftRecord(
              baseline: _baseline('a', profile: 'profile-b'),
              input: _draft('foreign.example'),
              writeId: 'foreign-w0',
              updatedAtMs: 1));
        final own = host.records[('profile-a', '')]!;
        final foreign = host.records[('profile-b', '')]!;
        final session = RuleDraftSession(
            store: HostRuleDraftStore(host),
            currentBaseline: () => _baseline('a'),
            baseline: _baseline('a'),
            ruleId: '');
        RuleOverlayDraft? submitted;
        await tester.pumpWidget(_app(
            language,
            Builder(
                builder: (context) => TextButton(
                    onPressed: () async {
                      submitted = await showRuleOverlayDraftDialog(
                          context: context,
                          draft: _draft('own.example'),
                          availablePaths: _paths,
                          draftSession: session,
                          isCurrent: () => session.isCurrent);
                    },
                    child: const Text('Open')))));
        await tester.tap(find.text('Open'));
        await tester.pumpAndSettle();
        expect(session.lastSaved!.writeId, 'own-w0');
        await tester.tap(find.byTooltip(t.ruleDraftActions));
        await tester.pumpAndSettle();
        expect(find.byType(SimpleDialog), findsOneWidget);
        await tester.tap(find.text(t.cancel));
        await tester.pumpAndSettle();
        expect(find.byType(RuleOverlayDialog), findsOneWidget);
        expect(
            tester
                .widget<TextField>(find.byType(TextField).first)
                .controller!
                .text,
            'own.example');
        expect(host.attempts, isEmpty);
        expect(host.deletions, isEmpty);
        expect(host.records[('profile-a', '')], same(own));
        expect(host.records[('profile-b', '')], same(foreign));
        expect(submitted, isNull);
        if (laterWriter) {
          host.put(RuleDraftRecord(
              baseline: _baseline('a'),
              input: _draft('later.example'),
              writeId: 'own-w1',
              updatedAtMs: 2));
        }
        final retained = host.records[('profile-a', '')];
        await tester.tap(find.byTooltip(t.ruleDraftActions));
        await tester.pumpAndSettle();
        await tester.tap(find.text(t.ruleDraftDiscard));
        await tester.pumpAndSettle();
        if (laterWriter) {
          expect(find.byType(RuleOverlayDialog), findsOneWidget);
          expect(find.text(t.ruleDraftSaveFailed), findsOneWidget);
          expect(host.records[('profile-a', '')], same(retained));
          expect(host.deletions, isEmpty);
        } else {
          expect(find.byType(RuleOverlayDialog), findsNothing);
          expect(host.records.containsKey(('profile-a', '')), isFalse);
          expect(host.deletions, ['own-w0']);
        }
        expect(host.records[('profile-b', '')], same(foreign));
        expect(host.attempts, isEmpty);
        expect(submitted, isNull);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }
    testWidgets(
        'draft actions close unsaved remains explicit after save failure ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      final store = _Store()..failSave = true;
      final session = RuleDraftSession(
          store: store,
          currentBaseline: () => _baseline('a'),
          baseline: _baseline('a'),
          ruleId: '');
      RuleOverlayDraft? submitted;
      await tester.pumpWidget(_app(
          language,
          Builder(
              builder: (context) => TextButton(
                  onPressed: () async {
                    submitted = await showRuleOverlayDraftDialog(
                        context: context,
                        draft: _draft(''),
                        availablePaths: _paths,
                        draftSession: session,
                        isCurrent: () => session.isCurrent);
                  },
                  child: const Text('Open')))));
      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField).first, 'unsaved.example');
      await tester.pumpAndSettle();
      expect(find.text(t.ruleDraftSaveFailed), findsOneWidget);
      final attempts = store.attempts.length;
      await tester.tap(find.byTooltip(t.ruleDraftActions));
      await tester.pumpAndSettle();
      expect(find.text(t.ruleDraftCloseUnsaved), findsOneWidget);
      await tester.tap(find.text(t.cancel));
      await tester.pumpAndSettle();
      expect(find.byType(RuleOverlayDialog), findsOneWidget);
      expect(store.attempts, hasLength(attempts));
      await tester.tap(find.byTooltip(t.ruleDraftActions));
      await tester.pumpAndSettle();
      await tester.tap(find.text(t.ruleDraftCloseUnsaved));
      await tester.pumpAndSettle();
      expect(find.byType(RuleOverlayDialog), findsNothing);
      expect(store.attempts, hasLength(attempts));
      expect(await store.load('profile-a', ''), isNull);
      expect(submitted, isNull);
      expect(tester.takeException(), isNull);
    });
  }
}

final _paths = [
  PathRefView(type: 'direct', name: ''),
  PathRefView(type: 'proxy', name: 'Proxy')
];
RuleOverlayDraft _draft(String value, {String id = ''}) => RuleOverlayDraft(
    id: id,
    kind: 'DOMAIN',
    value: value,
    strategy: 'balanced',
    candidatePaths: _paths);
RuleDraftBaseline _baseline(String revision,
        {String profile = 'profile-a', String content = 'original-content'}) =>
    RuleDraftBaseline(
        profileId: profile,
        configurationRevision: revision,
        profileContentSha256: content,
        policySha256: 'policy',
        availablePaths: _paths,
        originalRule: null);
Widget _app(AppLanguage language, Widget child) => AppStringsScope(
    language: language,
    onLanguageChanged: (_) {},
    child: MaterialApp(home: Scaffold(body: child)));

class _Store implements RuleDraftStore {
  final Map<String, String> _records = {};
  bool failSave = false;
  bool loseNextReply = false;
  int writes = 0;
  final attempts = <RuleDraftRecord>[];
  String _key(String profile, String rule) => '$profile/$rule';
  @override
  Future<List<RuleDraftRecord>> list(String profileId) async => [
        for (final raw in _records.values)
          RuleDraftRecord.fromJson(jsonDecode(raw))
      ].where((record) => record.profileId == profileId).toList();
  @override
  Future<RuleDraftRecord?> load(String profileId, String ruleId) async {
    final raw = _records[_key(profileId, ruleId)];
    return raw == null ? null : RuleDraftRecord.fromJson(jsonDecode(raw));
  }

  @override
  Future<void> save(RuleDraftRecord record) async {
    attempts.add(record);
    if (failSave) throw StateError('storage unavailable');
    writes++;
    _records[_key(record.profileId, record.ruleId)] =
        jsonEncode(record.toJson());
    if (loseNextReply) {
      loseNextReply = false;
      throw TimeoutException('reply lost after commit');
    }
  }

  @override
  Future<void> remove(
      String profileId, String ruleId, String expectedWriteId) async {
    if ((await load(profileId, ruleId))?.writeId == expectedWriteId) {
      _records.remove(_key(profileId, ruleId));
    }
  }
}

/// Production HostRuleDraftStore consumer, with the Android store's exact-ID
/// replay before CAS. Only the response is lost, after installing the document.
class _DraftHost implements DailyUseClientPort {
  final records = <(String, String), RuleDraftDocumentView>{};
  final attempts = <RuleDraftDocumentView>[];
  final expectedWrites = <String>[];
  final deletions = <String>[];
  bool loseNextReply = false;

  void put(RuleDraftRecord record) {
    records[(record.profileId, record.ruleId)] = RuleDraftDocumentView(
        profileId: record.profileId,
        ruleId: record.ruleId,
        writeId: record.writeId,
        updatedAtMs: record.updatedAtMs,
        json: utf8.encode(jsonEncode(record.toJson())));
  }

  @override
  Future<List<RuleDraftDocumentView>> readRuleDrafts(String profileId,
          {String? ruleId}) async =>
      records.values
          .where((v) =>
              v.profileId == profileId &&
              (ruleId == null || v.ruleId == ruleId))
          .toList();

  @override
  Future<void> writeRuleDraft(
      RuleDraftDocumentView document, String expectedWriteId) async {
    attempts.add(document);
    expectedWrites.add(expectedWriteId);
    final key = (document.profileId, document.ruleId);
    final current = records[key];
    if (current?.writeId == document.writeId) {
      if (base64Encode(current!.json) != base64Encode(document.json)) {
        throw StateError('write identity belongs to different content');
      }
    } else {
      if ((current?.writeId ?? '') != expectedWriteId) {
        throw StateError('draft changed; newer input was kept');
      }
      records[key] = document;
    }
    if (loseNextReply) {
      loseNextReply = false;
      throw TimeoutException('reply lost after commit');
    }
  }

  @override
  Future<void> deleteRuleDraft(
      String profileId, String ruleId, String expectedWriteId) async {
    final key = (profileId, ruleId);
    final current = records[key];
    if (current == null) return;
    if (current.writeId != expectedWriteId) {
      throw StateError('draft changed; newer input was kept');
    }
    deletions.add(expectedWriteId);
    records.remove(key);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) =>
      throw UnimplementedError(invocation.memberName.toString());
}
