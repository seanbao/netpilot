import 'dart:async';
import 'dart:ui' show SemanticsAction, Tristate;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/temporary_target_route_panel.dart';
import 'package:netpilot/activity/temporary_target_route_review_page.dart';
import 'package:netpilot/activity/verification_path_result.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/control_v1_temporary_target_mutations.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/scoped_temporary_target_authorization.dart';
import 'package:netpilot/bridge/scoped_temporary_target_validation.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';

import 'scoped_temporary_target_core_fixture_test.dart';
import 'support/product_test_fonts.dart';
import 'support/scoped_temporary_target_fixtures.dart';
import 'support/target_evidence_fixtures.dart';
import 'temporary_target_operation_coordinator_test.dart'
    show TemporaryIntentStore;

class ScopedTemporaryMutations implements TemporaryTargetMutationClientPort {
  final sends = <PreparedTemporaryTargetMutation>[];
  final queries = <PreparedTemporaryTargetMutation>[];
  bool dropReply = false;
  void Function()? onApply;
  @override
  PreparedTemporaryTargetMutation prepare(pb.ExecuteRequest command) {
    final pair = scopedTemporaryCorePair(
        command.hasApplyRuntimeTemporaryTargetRoute()
            ? 'installed-apply'
            : 'installed-revoke');
    return PreparedTemporaryTargetMutation(
        command, NetPilotMutationHandle(pair.$1.mutationRef));
  }

  @override
  Future<pb.RuntimeTemporaryTargetRouteMutationResponse> sendPrepared(
      PreparedTemporaryTargetMutation command,
      {required Future<void> Function(PreparedTemporaryTargetMutation)
          persistBeforeSend}) async {
    await persistBeforeSend(command);
    sends.add(command);
    if (dropReply) {
      throw NetPilotMutationPendingException(
          handle: command.handle, message: 'UI fixture lost reply');
    }
    if (command.isApply) onApply?.call();
    return command.isApply
        ? scopedTemporaryCorePair('installed-apply')
            .$2
            .execute
            .applyRuntimeTemporaryTargetRoute
        : scopedTemporaryCorePair('installed-revoke')
            .$2
            .execute
            .revokeRuntimeTemporaryTargetRoute;
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedTemporaryTargetMutation command) async {
    queries.add(command);
    final response = scopedTemporaryCorePair(
            command.isApply ? 'installed-apply' : 'installed-revoke')
        .$2
        .execute;
    final result = command.isApply
        ? response.applyRuntimeTemporaryTargetRoute
        : response.revokeRuntimeTemporaryTargetRoute;
    return pb.QueryMutationResponse(
        receipt: result.mutation,
        temporaryTargetRoute: result.result,
        committedProfileId: command.profileId);
  }
}

class ScopedJourney {
  ScopedJourney() {
    grants = ScopedTemporaryGrants(routes);
    mutations.onApply =
        () => routes.readName = 'actual-opaque-holder-installed';
    operations = TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        enhancementGrantClient: grants,
        temporaryClient: mutations);
  }
  final routes = ScopedTemporaryRoutes();
  late final ScopedTemporaryGrants grants;
  final store = TemporaryIntentStore();
  final mutations = ScopedTemporaryMutations();
  late final TargetOperationCoordinator operations;
  final current = ValueNotifier(true);
  int authorizations = 0;
  Widget app(
          {bool panel = false,
          bool details = false,
          String comparison = '',
          String comparisonCandidate = '',
          String comparisonIdentity = '',
          AppLanguage language = AppLanguage.en}) =>
      AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: details
                      ? TargetDetailsPage(
                          client: TargetEvidenceFixtureClient(
                              profile: routes.profile)
                            ..firstDetails = targetFixturePage(
                                profile: routes.profile,
                                selected: routes.target,
                                revision: routes.configuration,
                                details: true,
                                found: false,
                                items: []),
                          profile: routes.profile,
                          target: routes.target,
                          targetOperations: operations,
                          temporaryClient: routes,
                          loadTemporaryAuthoritySource: grants.loadSource,
                          onOpenEnhancementGrant: (_) => authorizations++,
                          reviewedConfigurationRevision: routes.configuration,
                          isCurrentOwner: () => current.value,
                          authority: current,
                          nowUnixMs: routes.now,
                          connectionControlsBuilder: controls,
                          onOpenDiagnostics: () {},
                          onChanged: (_) {})
                      : panel
                          ? ListView(children: [
                              TemporaryTargetRoutePanel(
                                  client: routes,
                                  operations: operations,
                                  profile: routes.profile,
                                  target: routes.target,
                                  observation: null,
                                  configurationRevision: routes.configuration,
                                  loadAuthoritySource: grants.loadSource,
                                  onOpenEnhancementGrant: () =>
                                      authorizations++,
                                  isCurrentOwner: () => current.value,
                                  authority: current,
                                  nowMs: () => routes.now,
                                  connectionControlsBuilder: controls,
                                  onChanged: (_) {})
                            ])
                          : TemporaryTargetRouteReviewPage(
                              client: routes,
                              operations: operations,
                              profile: routes.profile,
                              target: routes.target,
                              configurationRevision: routes.configuration,
                              slotRevision: routes.slot,
                              loadAuthoritySource: grants.loadSource,
                              onOpenEnhancementGrant: () => authorizations++,
                              comparisonReference: comparison,
                              comparisonSelectedCandidateReference:
                                  comparisonCandidate,
                              comparisonIdentitySHA256: comparisonIdentity,
                              isCurrentOwner: () => current.value,
                              authority: current,
                              nowMs: () => routes.now,
                              connectionControlsBuilder: controls,
                              onChanged: (_) {})),
              builder: (context, child) => MediaQuery(
                  data: MediaQuery.of(context).copyWith(
                      textScaler: TextScaler.noScaling,
                      disableAnimations: true),
                  child: child!)));
  Widget controls(BuildContext context,
          {required bool localOperationInProgress, required bool compact}) =>
      const SizedBox(height: 20);
  void dispose() {
    operations.dispose();
    current.dispose();
  }
}

Future<void> tap(WidgetTester tester, Key key) async {
  final finder = find.byKey(key);
  await tester.scrollUntilVisible(finder, 220,
      scrollable: find.byType(Scrollable).last, maxScrolls: 30);
  await Scrollable.ensureVisible(tester.element(finder), alignment: 0.5);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

Future<void> review(WidgetTester tester, ScopedJourney h) async {
  final candidate = h.routes.template.scoped.selectedCandidate;
  final choiceKey =
      ValueKey('temporary-candidate-${candidate.candidateReference}');
  final choice = find.byKey(choiceKey);
  final sends = h.mutations.sends.length;
  expect(find.byKey(const Key('temporary-route-error')), findsNothing,
      reason: tester
          .widgetList<Text>(find.byType(Text))
          .map((t) => t.data)
          .join(' | '));
  expect(choice, findsOneWidget,
      reason: tester
          .widgetList<VerificationRouteLane>(find.byType(VerificationRouteLane))
          .map((t) => t.key)
          .join(' | '));
  await tap(tester, choiceKey);
  expect(tester.widget<VerificationRouteLane>(choice).selected, isTrue);
  expect(tester.widget<VerificationRouteLane>(choice).recorded, isFalse);
  await tap(tester, const Key('temporary-preview'));
  final proposal = find.byKey(const Key('temporary-preview-selected-route'));
  expect(tester.widget<VerificationRouteLane>(proposal).recorded, isFalse);
  expect(h.mutations.sends.length, sends);
}

void expectSelectedDisplay(pb.RuntimeTemporaryTargetScopedContext actual,
    pb.RuntimeTemporaryTargetScopedContext reviewed) {
  expect(actual.candidates, [reviewed.selectedCandidate]);
  // All target/grant/source/original references and selected chain facts are
  // retained byte-for-byte; only the other offered branches are omitted.
  expect(actual.deepCopy()..candidates.clear(),
      reviewed.deepCopy()..candidates.clear());
}

void main() {
  setUpAll(loadProductTestFonts);
  testWidgets('manual route review can select its last authorized member',
      (tester) async {
    final h = ScopedJourney();
    addTearDown(h.dispose);
    final context = h.routes.template.scoped;
    while (context.candidates.length < 81) {
      final name = 'backup-${context.candidates.length}';
      final candidate = context.candidates.last.deepCopy()
        ..candidateReference = name
        ..leafName = name;
      candidate.adapterChain[0] = name;
      context.candidates.add(candidate);
    }
    context.selectedCandidate = context.candidates.last;
    expect(
        () =>
            validateScopedTemporaryTargetContext(context, h.routes.profile.id),
        returnsNormally);
    await h.operations.refresh();
    await tester.pumpWidget(h.app());
    await tester.pumpAndSettle();
    final last = find.byKey(ValueKey(
        'temporary-candidate-${context.selectedCandidate.candidateReference}'));
    await tester.scrollUntilVisible(last, 1000,
        scrollable: find.byType(Scrollable).last);
    await Scrollable.ensureVisible(tester.element(last), alignment: 0.5);
    await tester.pumpAndSettle();
    await tester.tap(last);
    await tester.pumpAndSettle();
    expect(tester.widget<VerificationRouteLane>(last).selected, isTrue);
    expect(h.mutations.sends, isEmpty);
    context.candidates.add(
        context.candidates.last.deepCopy()..candidateReference = 'overflow');
    expect(
        () =>
            validateScopedTemporaryTargetContext(context, h.routes.profile.id),
        throwsFormatException);
  });
  test(
      'bounded pending display keeps selected branch from eight long UI candidate chains without sending',
      () {
    // Synthetic UI projection only; default Core PB and real candidate facts
    // remain unedited and are independently validated by the fixture suite.
    final h = ScopedJourney();
    addTearDown(h.dispose);
    final reviewed = h.routes.template.scoped.deepCopy();
    while (reviewed.candidates.length < 8) {
      final candidate = reviewed.candidates.first.deepCopy()
        ..candidateReference =
            'ui-fixture-branch-${reviewed.candidates.length}';
      candidate.adapterChain
        ..clear()
        ..addAll([
          candidate.rootName,
          for (var i = 0; i < 6; i++) 'long-user-name-$i-${'x' * 239}',
          candidate.leafName
        ]);
      reviewed.candidates.add(candidate);
    }
    expect(reviewed.writeToBuffer().length, greaterThan(12 * 1024));
    final command = h.mutations
        .prepare(scopedTemporaryCorePair('installed-apply').$1.execute);
    final pending = PendingTargetOperationView.temporaryRoute(
        command: command,
        reviewedScopedContext: reviewed,
        reviewedDurationSeconds: 900);
    expect(pending.facts.writeToBuffer().length, lessThanOrEqualTo(32 * 1024));
    expectSelectedDisplay(pending.reviewedScopedContext!, reviewed);
    expect(pending.temporaryCommand.command, command.command);
    expect(h.mutations.sends, isEmpty);
    final full = pending.facts.deepCopy()
      ..temporaryRouteApply.reviewedScopedContext = reviewed;
    final historical = PendingTargetOperationView(full);
    expect(historical.reviewedScopedContext, reviewed);
    expect(historical.temporaryCommand.command, command.command);
  });
  for (final duration in [300, 1800]) {
    testWidgets(
        'normal scoped review retains explicit ${duration ~/ 60} minute duration',
        (tester) async {
      final h = ScopedJourney();
      addTearDown(h.dispose);
      await h.operations.refresh();
      await tester.pumpWidget(h.app());
      await tester.pumpAndSettle();
      final chip = find.widgetWithText(ChoiceChip, '${duration ~/ 60} min');
      await tester.scrollUntilVisible(chip, 200,
          scrollable: find.byType(Scrollable).last);
      await Scrollable.ensureVisible(tester.element(chip), alignment: 0.5);
      await tester.pumpAndSettle();
      await tester.tap(chip);
      await tester.pumpAndSettle();
      await review(tester, h);
      expect(h.routes.previewRequests.last.durationSeconds, duration);
      expect(find.text('${duration ~/ 60} minutes · new connections only'),
          findsOneWidget);
      expect(h.mutations.sends, isEmpty);
      expect(h.store.creates, 0);
    });
  }
  testWidgets(
      'scoped candidate uses keyboard focus and exposes selected TalkBack semantics with reduced motion',
      (tester) async {
    final semantics = tester.ensureSemantics();
    try {
      final h = ScopedJourney();
      addTearDown(h.dispose);
      await h.operations.refresh();
      await tester.pumpWidget(h.app());
      await tester.pumpAndSettle();
      final key = ValueKey(
          'temporary-candidate-${h.routes.template.scoped.selectedCandidate.candidateReference}');
      final finder = find.byKey(key);
      await tester.scrollUntilVisible(finder, 220,
          scrollable: find.byType(Scrollable).last);
      bool focused() {
        var result = false;
        FocusManager.instance.primaryFocus?.context?.visitAncestorElements((e) {
          if (e.widget.key == key) {
            result = true;
            return false;
          }
          return true;
        });
        return result;
      }

      for (var i = 0; i < 20 && !focused(); i++) {
        await tester.sendKeyEvent(LogicalKeyboardKey.tab);
        await tester.pump();
      }
      expect(focused(), true);
      await tester.sendKeyEvent(LogicalKeyboardKey.enter);
      await tester.pump();
      expect(tester.widget<VerificationRouteLane>(finder).selected, true);
      final node = tester.getSemantics(finder);
      expect(
          node.getSemanticsData().flagsCollection.isSelected, Tristate.isTrue);
      expect(node.getSemanticsData().hasAction(SemanticsAction.tap), true);
      expect(MediaQuery.of(tester.element(finder)).disableAnimations, true);
      expect(h.mutations.sends, isEmpty);
    } finally {
      semantics.dispose();
    }
  });
  for (final kind in ['target', 'rule', 'group']) {
    test(
        'public reads resolve the exact unique $kind owner and actual observation',
        () async {
      final routes = ScopedTemporaryRoutes();
      final grants = ScopedTemporaryGrants(routes);
      if (kind == 'rule') {
        grants.owner.record.scope = pb.EnhancementGrantScope(
            rule: grants.owner.record.scope.target.rule.deepCopy());
      } else if (kind == 'group') {
        grants.owner.record.scope = pb.EnhancementGrantScope(
            group: pb.EnhancementGrantGroupBinding(
                name: routes.template.scoped.originalAdapter));
      }
      final actual = await readTemporaryTargetScopedReference(
          client: grants,
          loadSource: grants.loadSource,
          profile: routes.profile,
          target: routes.target,
          configurationRevision: routes.configuration,
          nowMs: () => routes.now);
      expect(actual, routes.reference);
      expect(grants.lastChoices!.target, routes.reference.target);
      expect(grants.lastChoices!.expectedStateVersion,
          routes.reference.expectedStateVersion);
      expect(grants.lastChoices!.expectedArtifactSha256,
          routes.template.scoped.grant.publication.artifactSha256);
      expect(grants.readCalls, 1);
      expect(grants.choicesCalls, 1);
    });
    test(
        'retained inactive $kind history preserves a unique current explicit owner',
        () async {
      final routes = ScopedTemporaryRoutes();
      final grants = ScopedTemporaryGrants(routes);
      if (kind == 'rule') {
        grants.owner.record.scope = pb.EnhancementGrantScope(
            rule: grants.owner.record.scope.target.rule.deepCopy());
      } else if (kind == 'group') {
        grants.owner.record.scope = pb.EnhancementGrantScope(
            group: pb.EnhancementGrantGroupBinding(
                name: routes.template.scoped.originalAdapter));
      }
      final historical = grants.owner.deepCopy()
        ..desiredState = 'invalidated'
        ..record.recordId = 'egr1:${'d' * 32}'
        ..record.source.configurationRevision = 'sha256:${'e' * 64}';
      grants.slots.insert(0, historical);
      final current = await readTemporaryTargetScopedReference(
          client: grants,
          loadSource: grants.loadSource,
          profile: routes.profile,
          target: routes.target,
          configurationRevision: routes.configuration,
          nowMs: () => routes.now);
      expect(current, routes.reference);
      expect(grants.slots, hasLength(2));
      expect(grants.slots.first, historical);
    });
  }
  for (final groupFirst in [true, false]) {
    test(
        'matching rule owns temporary route even with a group, group first = $groupFirst',
        () async {
      final routes = ScopedTemporaryRoutes();
      final grants = ScopedTemporaryGrants(routes);
      grants.owner.record.scope = pb.EnhancementGrantScope(
          rule: grants.owner.record.scope.target.rule.deepCopy());
      final group = grants.owner.deepCopy()
        ..record.recordId = 'egr1:${'d' * 32}'
        ..record.scope = pb.EnhancementGrantScope(
            group: pb.EnhancementGrantGroupBinding(
                name: routes.template.scoped.originalAdapter));
      grants.slots.insert(groupFirst ? 0 : 1, group);
      final actual = await readTemporaryTargetScopedReference(
          client: grants,
          loadSource: grants.loadSource,
          profile: routes.profile,
          target: routes.target,
          configurationRevision: routes.configuration,
          nowMs: () => routes.now);
      expect(actual, routes.reference);
    });
  }
  for (final reason in [
    'missing',
    'inactive-target',
    'conflicting-target',
    'implicit',
    'wrong-source',
    'no-observation'
  ]) {
    test(
        'scoped reference fails closed for $reason without lower-scope borrowing',
        () async {
      final routes = ScopedTemporaryRoutes();
      final grants = ScopedTemporaryGrants(routes);
      final lower = grants.owner.deepCopy()
        ..record.scope = pb.EnhancementGrantScope(
            group: pb.EnhancementGrantGroupBinding(
                name: routes.template.scoped.originalAdapter));
      switch (reason) {
        case 'missing':
          grants.slots.clear();
        case 'inactive-target':
          grants.owner.desiredState = 'revoked';
          grants.slots.add(lower);
        case 'conflicting-target':
          grants.slots.add(grants.owner.deepCopy());
        case 'implicit':
          grants.owner.record.origin = 'implicit_legacy';
        case 'wrong-source':
          grants.owner.record.source.contentSha256 = 'sha256:${'a' * 64}';
        case 'no-observation':
          grants.observationAvailable = false;
      }
      await expectLater(
          readTemporaryTargetScopedReference(
              client: grants,
              loadSource: grants.loadSource,
              profile: routes.profile,
              target: routes.target,
              configurationRevision: routes.configuration,
              nowMs: () => routes.now),
          throwsA(isA<TemporaryTargetAuthorizationUnavailable>()));
    });
  }
  for (final language in [AppLanguage.en, AppLanguage.zh]) {
    testWidgets(
        'normal temporary review confirms exact opaque branch and persists scoped context in $language',
        (tester) async {
      final h = ScopedJourney();
      addTearDown(h.dispose);
      await h.operations.refresh();
      await tester.pumpWidget(h.app(language: language));
      await tester.pumpAndSettle();
      expect(h.routes.previewRequests.single.hasScoped(), true);
      expect(h.routes.previewRequests.single.hasObservation(), false);
      expect(h.routes.previewRequests.single.hasSelectedPath(), false);
      await review(tester, h);
      final selected = h.routes.previewRequests.last;
      expect(selected.selectedCandidateReference,
          h.routes.template.scoped.selectedCandidate.candidateReference);
      expect(selected.hasSelectedPath(), false);
      await tap(tester, const Key('temporary-apply-confirm'));
      final intent = h.store.value.intent!;
      expect(intent.facts.temporaryRouteApply.hasReviewedScopedContext(), true);
      expect(intent.facts.temporaryRouteApply.hasReviewedPath(), false);
      expect(intent.facts.temporaryRouteApply.hasReviewedScope(), false);
      expectSelectedDisplay(
          intent.reviewedScopedContext!, h.routes.template.scoped);
      expect(h.mutations.sends.single.command,
          scopedTemporaryCorePair('installed-apply').$1.execute);
      expect(
          find.byKey(const Key('temporary-route-submitted')), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
  testWidgets(
      'normal panel opens scoped review without legacy learning observation',
      (tester) async {
    final h = ScopedJourney();
    addTearDown(h.dispose);
    await h.operations.refresh();
    await tester.pumpWidget(h.app(panel: true));
    await tester.pumpAndSettle();
    await tap(tester, const Key('temporary-route-choose'));
    expect(h.routes.previewRequests.single.hasScoped(), true);
    expect(h.routes.previewRequests.single.hasObservation(), false);
    expect(h.grants.choicesCalls, 1);
    expect(tester.takeException(), isNull);
  });
  testWidgets(
      'TargetDetails normal scoped journey reaches confirmed use and exact offline revoke recovery',
      (tester) async {
    final h = ScopedJourney();
    addTearDown(h.dispose);
    await h.operations.refresh();
    await tester.pumpWidget(h.app(details: true));
    await tester.pumpAndSettle();
    await tap(tester, const Key('temporary-route-choose'));
    await review(tester, h);
    await tap(tester, const Key('temporary-apply-confirm'));
    await tap(tester, const Key('temporary-complete-return'));
    expect(find.byType(TargetDetailsPage), findsOneWidget);
    expect(h.operations.canCreate, true);
    expect(h.mutations.sends.length, 1);
    h.routes.readName = 'actual-opaque-use-history';
    await tap(tester, const Key('temporary-route-refresh'));
    expect(find.text('Temporary route installed'), findsOneWidget,
        reason: tester
            .widgetList<Text>(find.byType(Text))
            .map((t) => t.data)
            .join(' | '));
    await tap(tester, const Key('temporary-route-explanation'));
    expect(find.textContaining('18446744073709551615 B'), findsWidgets);
    h.current.value = false;
    await tester.pumpAndSettle();
    await tap(tester, const Key('temporary-route-restore'));
    h.routes.readName = 'actual-holder-retirement-pending';
    await tester.tap(find.byKey(const Key('temporary-revoke-confirm')));
    await tester.pumpAndSettle();
    expect(h.mutations.sends.length, 2);
    expect(h.mutations.sends.last.command,
        scopedTemporaryCorePair('installed-revoke').$1.execute);
    expect(
        h.operations.pending!.facts.temporaryRouteRevoke
            .hasReviewedScopedContext(),
        true);
    expect(find.text('Ended; waiting for automatic routing'), findsOneWidget);
    h.routes.readName = 'actual-holder-confirmed-inactive';
    await tap(tester, const Key('temporary-route-refresh'));
    expect(find.text('Temporary route removal confirmed'), findsOneWidget);
    await h.operations.refresh();
    expect(h.mutations.queries.last.command, h.mutations.sends.last.command);
    expect(h.mutations.sends.length, 2);
    expect(tester.takeException(), isNull);
  });
  for (final language in AppLanguage.values) {
    for (final conflicting in [false, true]) {
      testWidgets(
          'temporary permission help distinguishes missing and conflicting scopes without sending $language $conflicting',
          (tester) async {
        final h = ScopedJourney();
        addTearDown(h.dispose);
        if (conflicting) {
          h.grants.slots.add(h.grants.owner.deepCopy());
        } else {
          h.grants.slots.clear();
        }
        await h.operations.refresh();
        await tester.pumpWidget(h.app(language: language));
        await tester.pumpAndSettle();
        final t = AppStrings(language);
        expect(t.reroutingPermissionConflict,
            isNot(t.reroutingPermissionUnavailable));
        expect(
            find.text(conflicting
                ? t.reroutingPermissionConflict
                : t.reroutingPermissionUnavailable),
            findsOneWidget);
        expect(find.text(t.reviewReroutingPermission), findsOneWidget);
        await tap(tester, const Key('temporary-open-authorization'));
        expect(h.authorizations, 1);
        expect(h.routes.previewRequests, isEmpty);
        expect(h.mutations.sends, isEmpty);
        expect(h.store.creates, 0);
      });
    }
  }
  for (final missing in ['candidate', 'identity', 'both']) {
    testWidgets(
        'incomplete scripted F13 tuple fails before listing when missing $missing',
        (tester) async {
      final h = ScopedJourney();
      addTearDown(h.dispose);
      await h.operations.refresh();
      await tester.pumpWidget(h.app(
          comparison: 'ui-completed-diagnostic-job',
          comparisonCandidate: missing == 'candidate' || missing == 'both'
              ? ''
              : h.routes.template.scoped.selectedCandidate.candidateReference,
          comparisonIdentity: missing == 'identity' || missing == 'both'
              ? ''
              : 'sha256:${'a' * 64}'));
      await tester.pumpAndSettle();

      expect(h.routes.previewRequests, isEmpty);
      expect(h.grants.readCalls, 0);
      expect(h.grants.choicesCalls, 0);
      expect(find.byKey(const Key('temporary-route-error')), findsOneWidget);
      expect(find.byKey(const Key('temporary-apply-confirm')), findsNothing);
      expect(h.mutations.sends, isEmpty);
      expect(h.store.creates, 0);
      expect(tester.takeException(), isNull);
    });
  }
  testWidgets(
      'scripted selected F13 tuple retains its original job reference without downgrade',
      (tester) async {
    final h = ScopedJourney();
    addTearDown(h.dispose);
    await h.operations.refresh();
    final candidate =
        h.routes.template.scoped.selectedCandidate.candidateReference;
    // UI handoff input only. This port deliberately owns no completed native
    // comparison, so even a complete tuple must fail without another preview.
    await tester.pumpWidget(h.app(
        comparison: 'ui-completed-diagnostic-job',
        comparisonCandidate: candidate,
        comparisonIdentity: 'sha256:${'a' * 64}'));
    await tester.pumpAndSettle();
    expect(h.routes.previewRequests, hasLength(1));
    final request = h.routes.previewRequests.single;
    expect(request.comparisonReference, 'ui-completed-diagnostic-job');
    expect(request.selectedCandidateReference, candidate);
    expect(request.hasScoped(), false);
    expect(h.grants.readCalls, 0);
    expect(h.grants.choicesCalls, 0);
    expect(find.byKey(const Key('temporary-route-error')), findsOneWidget);
    expect(find.byKey(const Key('temporary-apply-confirm')), findsNothing);
    expect(h.mutations.sends, isEmpty);
    expect(h.store.creates, 0);
    expect(tester.takeException(), isNull);
  });
  testWidgets('late review cannot restore consent after current owner changes',
      (tester) async {
    final h = ScopedJourney();
    addTearDown(h.dispose);
    await h.operations.refresh();
    await tester.pumpWidget(h.app());
    await tester.pumpAndSettle();
    final delayed = Completer<void>();
    h.routes.beforePreview = () => delayed.future;
    await tap(
        tester,
        ValueKey(
            'temporary-candidate-${h.routes.template.scoped.selectedCandidate.candidateReference}'));
    await tester.tap(find.byKey(const Key('temporary-preview')));
    await tester.pump();
    h.current.value = false;
    delayed.complete();
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('temporary-apply-confirm')), findsNothing);
    expect(h.mutations.sends, isEmpty);
  });
  test(
      'lost scoped reply survives restart and queries exact original journal command',
      () async {
    final h = ScopedJourney();
    addTearDown(h.dispose);
    await h.operations.refresh();
    h.mutations.dropReply = true;
    final command = scopedTemporaryCorePair('installed-apply').$1.execute;
    await expectLater(
        h.operations.changeTemporaryRoute(command,
            reviewedScopedContext: h.routes.template.scoped,
            reviewedDurationSeconds: 900,
            profileDisplayName: h.routes.profile.sourceName,
            canSendReviewed: () => true),
        throwsA(isA<NetPilotMutationPendingException>()));
    final saved = h.store.value.intent!;
    final restored = TargetOperationCoordinator(
        store: h.store,
        clearClient: null,
        verificationClient: null,
        temporaryClient: h.mutations);
    addTearDown(restored.dispose);
    await restored.refresh();
    expect(h.mutations.sends.length, 1);
    expect(h.mutations.queries.single.command, command);
    expect(restored.pending!.contentSha256, saved.contentSha256);
    expectSelectedDisplay(
        restored.pending!.reviewedScopedContext!, h.routes.template.scoped);
    expect(restored.temporaryStatus!.receipt.state,
        common.MutationState.MUTATION_STATE_COMMITTED);
    await restored.dismissReviewed(restored.snapshot!);
    expect(h.store.value.intent, isNull);
    expect(h.mutations.sends.length, 1);
  });
  for (final name in [
    'actual-opaque-holder-installed',
    'actual-opaque-use-history',
    'actual-holder-retirement-pending',
    'actual-holder-confirmed-inactive'
  ]) {
    testWidgets('normal panel presents actual scoped status/use: $name',
        (tester) async {
      final h = ScopedJourney();
      addTearDown(h.dispose);
      h.routes.readName = name;
      await h.operations.refresh();
      await tester.pumpWidget(h.app(panel: true));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('temporary-route-record')), findsOneWidget);
      if (name == 'actual-opaque-use-history') {
        await tap(tester, const Key('temporary-route-explanation'));
        expect(find.textContaining('18446744073709551615 B'), findsWidgets);
        expect(find.textContaining('not confirmation'), findsOneWidget);
      }
      expect(tester.takeException(), isNull);
    });
  }
}
