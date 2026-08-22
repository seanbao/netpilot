import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;
import 'package:flutter/rendering.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_operation_pending_card.dart';
import 'package:netpilot/activity/temporary_target_route_panel.dart';
import 'package:netpilot/activity/temporary_target_route_review_page.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'support/temporary_target_fixtures.dart';
import 'support/scoped_temporary_target_fixtures.dart';
import 'support/product_test_fonts.dart';
import 'temporary_target_operation_coordinator_test.dart'
    show TemporaryIntentStore, changeTemporary;

Future<void> tapVisible(WidgetTester tester, Finder finder) async {
  if (finder.evaluate().isEmpty) {
    final scrollable = find.byType(Scrollable).last;
    tester.state<ScrollableState>(scrollable).position.jumpTo(0);
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(finder, 240,
        scrollable: scrollable, maxScrolls: 60);
  }
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

class RouteHarness {
  RouteHarness() {
    grants = ScopedTemporaryGrants(reviewRoutes);
    state = TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        temporaryClient: mutations,
        enhancementGrantClient: grants);
  }
  final store = TemporaryIntentStore();
  final mutations = ScriptedTemporaryMutations();
  late final TargetOperationCoordinator state;
  final owner = ValueNotifier<bool>(true);
  final routes = ScriptedTemporaryRoutes();
  final reviewRoutes = ScopedTemporaryRoutes();
  late final ScopedTemporaryGrants grants;
  final clockOffset = ValueNotifier<int>(0);
  int clockReads = 0;
  int stops = 0;
  void dispose() {
    state.dispose();
    owner.dispose();
    clockOffset.dispose();
  }

  Widget app(
      {bool panel = false,
      bool hasObservation = true,
      AppLanguage language = AppLanguage.en,
      bool comparison = false,
      reads.PathRef? verifiedPath,
      double scale = 1}) {
    Widget controls(BuildContext context,
            {required bool localOperationInProgress, required bool compact}) =>
        Material(
            child: OutlinedButton(
                key: const Key('test-stop'),
                onPressed: () => stops++,
                child: const Text('Disconnect')));
    return AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context).copyWith(
                    textScaler: TextScaler.linear(scale),
                    disableAnimations: true),
                child: RepaintBoundary(
                    key: const Key('temporary-visual'), child: child!)),
            home: Builder(
                builder: (context) => Scaffold(
                    bottomNavigationBar: controls(context,
                        localOperationInProgress: false, compact: true),
                    body: ListView(children: [
                      TargetOperationPendingCard(
                          coordinator: state,
                          connectionControlsBuilder: controls),
                      if (panel)
                        TemporaryTargetRoutePanel(
                            client: routes,
                            operations: state,
                            profile: routes.profile,
                            target: routes.target,
                            observation:
                                hasObservation ? routes.observation : null,
                            loadAuthoritySource:
                                hasObservation ? grants.loadSource : null,
                            configurationRevision: routes.configuration,
                            isCurrentOwner: () => owner.value,
                            connectionControlsBuilder: controls,
                            authority: owner,
                            onChanged: (_) {}),
                      TextButton(
                          key: const Key('open-review'),
                          onPressed: () => Navigator.of(context).push(
                              MaterialPageRoute<void>(
                                  builder: (_) =>
                                      TemporaryTargetRouteReviewPage(
                                          client: reviewRoutes,
                                          operations: state,
                                          profile: reviewRoutes.profile,
                                          target: reviewRoutes.target,
                                          configurationRevision: reviewRoutes
                                              .configuration,
                                          slotRevision: reviewRoutes.slot,
                                          loadAuthoritySource:
                                              grants.loadSource,
                                          observation: routes.observation,
                                          isCurrentOwner: () => owner.value,
                                          connectionControlsBuilder: controls,
                                          authority: owner,
                                          comparisonIdentitySHA256: comparison
                                              ? 'sha256:${'e' * 64}'
                                              : '',
                                          verifiedPath: comparison
                                              ? verifiedPath ??
                                                  routes.template.selectedPath
                                                      .path
                                              : null,
                                          onChanged: (_) {},
                                          nowMs: () {
                                            clockReads++;
                                            return reviewRoutes.now +
                                                clockOffset.value;
                                          }))),
                          child: const Text('Open review')),
                    ])))));
  }

  Future<void> open(WidgetTester tester, {bool expectsPreview = true}) async {
    await tapVisible(tester, find.byKey(const Key('open-review')));
    expect(reviewRoutes.previewRequests, hasLength(expectsPreview ? 1 : 0));
    if (expectsPreview) {
      expect(reviewRoutes.previewRequests.single.selectedCandidateReference,
          isEmpty);
    }
  }

  Future<void> choose(WidgetTester tester) async {
    final candidate = reviewRoutes.template.scoped.selectedCandidate;
    await tapVisible(
        tester,
        find.byKey(
            ValueKey('temporary-candidate-${candidate.candidateReference}')));
    await tapVisible(tester, find.byKey(const Key('temporary-preview')));
    expect(reviewRoutes.previewRequests.last.selectedCandidateReference,
        isNotEmpty);
  }
}

void main() {
  for (final mismatch in [
    reads.PathRef(type: reads.PathType.PATH_TYPE_NODE),
    reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT, name: 'OTHER'),
    reads.PathRef(type: reads.PathType.PATH_TYPE_NODE, name: 'OTHER'),
  ]) {
    testWidgets('comparison cannot substitute path $mismatch', (tester) async {
      final h = RouteHarness();
      addTearDown(h.dispose);
      await h.state.refresh();
      await tester.pumpWidget(h.app(comparison: true, verifiedPath: mismatch));
      await h.open(tester, expectsPreview: false);
      expect(find.byKey(const Key('temporary-route-error')), findsOneWidget);
      expect(find.byKey(const Key('temporary-apply-confirm')), findsNothing);
      expect(h.reviewRoutes.previewRequests, isEmpty);
      expect(h.mutations.sends, isEmpty);
      expect(tester.takeException(), isNull);
    });
  }
  testWidgets(
      'empty route keeps uncertainty and refresh secondary to the access check',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    h.routes.empty = true;
    await tester.pumpWidget(h.app(panel: true, hasObservation: false));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('temporary-route-choose')), findsNothing);
    expect(find.byKey(const Key('temporary-route-empty')), findsOneWidget);
    expect(find.textContaining('runtime status unconfirmed'), findsOneWidget);
    expect(find.textContaining('Use the original app'), findsNothing);
    expect(find.textContaining('A temporary route affects only'), findsNothing);
    expect(find.byKey(const Key('temporary-route-explanation')), findsNothing);
    final reads = h.routes.reads;
    await tapVisible(tester, find.byKey(const Key('temporary-route-refresh')));
    expect(h.routes.reads, reads + 1);
    expect(h.routes.previewRequests, isEmpty);
    expect(find.byKey(const Key('test-stop')).hitTestable(), findsOneWidget);
    expect(h.mutations.sends, isEmpty);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'historical direct PathRef cannot select a scoped prepared branch',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    final direct = h.routes.template.candidates
        .singleWhere((c) => c.path.path.type == reads.PathType.PATH_TYPE_DIRECT)
        .path
        .path;
    expect(direct.hasName(), isFalse);
    final verified =
        reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT, name: '');
    expect(verified,
        isNot(direct)); // Protobuf presence differs; route identity does not.
    await tester.pumpWidget(h.app(comparison: true, verifiedPath: verified));
    await h.open(tester, expectsPreview: false);
    expect(find.byKey(const Key('temporary-route-error')), findsOneWidget);
    expect(h.reviewRoutes.previewRequests, isEmpty);
    expect(h.mutations.sends, isEmpty);
    expect(h.store.value.intent, isNull);
    expect(tester.takeException(), isNull);
  });
  testWidgets(
      'historical comparison SHA without original Native job cannot narrow a scoped route',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app(comparison: true));
    await h.open(tester, expectsPreview: false);
    expect(find.byKey(const Key('temporary-route-error')), findsOneWidget);
    expect(h.reviewRoutes.previewRequests, isEmpty);
    expect(h.mutations.sends, isEmpty);
    expect(h.store.value.intent, isNull);
  });
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);
  for (final (language, scale) in [
    (AppLanguage.en, 1.0),
    (AppLanguage.zh, 1.0),
  ]) {
    testWidgets(
        'review scope, duration and recoverable commit at $scale in $language',
        (tester) async {
      await tester.binding.setSurfaceSize(const Size(360, 800));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final h = RouteHarness();
      addTearDown(h.dispose);
      await h.state.refresh();
      await tester.pumpWidget(h.app(language: language, scale: scale));
      await h.open(tester);
      await h.choose(tester);
      await captureTemporaryPreview(
          tester, '${language.name}-${scale}x-review-bottom');
      tester
          .state<ScrollableState>(find.byType(Scrollable).last)
          .position
          .jumpTo(0);
      await tester.pumpAndSettle();
      await captureTemporaryPreview(
          tester, '${language.name}-${scale}x-review-top');
      expect(h.mutations.sends, isEmpty);
      final stop = find.byKey(const Key('test-stop')).hitTestable();
      expect(stop, findsOneWidget);
      expect(tester.getRect(stop).bottom, lessThanOrEqualTo(800));
      await tapVisible(
          tester, find.byKey(const Key('temporary-apply-confirm')));
      expect(h.store.value.intent!.isTemporaryApply, isTrue);
      expect(h.mutations.sends, hasLength(1));
      expect(h.state.temporaryCommit, isNotNull);
      expect(
          find.byKey(const Key('temporary-route-submitted')), findsOneWidget);
      expect(find.text('Temporary route installed'), findsNothing);
      await tester.pageBack();
      await tester.pumpAndSettle();
      expect(h.state.pending, isNotNull);
      expect(h.mutations.sends, hasLength(1));
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets(
      'Done acknowledges the displayed commit and returns without a recovery detour',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app());
    await h.open(tester);
    await h.choose(tester);
    await tapVisible(tester, find.byKey(const Key('temporary-apply-confirm')));
    expect(h.state.pending, isNotNull);
    expect(h.store.deletes, 0);
    await tapVisible(
        tester, find.byKey(const Key('temporary-complete-return')));
    expect(h.state.canCreate, isTrue);
    expect(h.store.value.intent, isNull);
    expect(h.store.deletes, 1);
    expect(h.mutations.sends, hasLength(1));
    expect(find.byType(TemporaryTargetRouteReviewPage), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final replacement in [false, true]) {
    testWidgets(
        'Done preserves ${replacement ? 'a newer operation' : 'a conflicting stored result'}',
        (tester) async {
      final h = RouteHarness();
      addTearDown(h.dispose);
      await h.state.refresh();
      await tester.pumpWidget(h.app());
      await h.open(tester);
      await h.choose(tester);
      await tapVisible(
          tester, find.byKey(const Key('temporary-apply-confirm')));
      if (replacement) {
        await h.state.dismissReviewed(h.state.snapshot!);
        await changeTemporary(h.state, apply: false);
      } else {
        h.store.value = TargetOperationIntentSnapshotView(
            pb.TargetOperationIntentSnapshot(
                revision: 'pti1_${'f' * 32}',
                intent: h.store.value.intent!.facts));
      }
      final retained = h.store.value;
      final sends = h.mutations.sends.length;
      await tapVisible(
          tester, find.byKey(const Key('temporary-complete-return')));
      expect(h.store.value.facts, retained.facts);
      expect(h.state.pending, isNotNull);
      expect(h.state.canCreate, isFalse);
      expect(h.mutations.sends, hasLength(sends));
      expect(find.byType(TemporaryTargetRouteReviewPage), findsOneWidget);
      expect(find.byKey(const Key('temporary-route-error')), findsOneWidget);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets(
      'Uncertain send keeps recovery and cannot be acknowledged as Done',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    h.mutations.dropReply = true;
    await h.state.refresh();
    await tester.pumpWidget(h.app());
    await h.open(tester);
    await h.choose(tester);
    await tapVisible(tester, find.byKey(const Key('temporary-apply-confirm')));
    expect(find.byKey(const Key('temporary-complete-return')), findsNothing);
    await tapVisible(tester, find.text('Back to target details'));
    expect(h.state.pending, isNotNull);
    expect(h.store.deletes, 0);
    expect(h.mutations.sends, hasLength(1));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'local review countdown stops reading clocks after original expiry',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app());
    await h.open(tester);
    await h.choose(tester);
    final requests = h.reviewRoutes.previewRequests.length;
    final before = h.clockReads;
    h.clockOffset.value = 1000;
    await tester.pump(const Duration(seconds: 1));
    expect(h.clockReads, greaterThan(before));
    expect(find.byKey(const Key('temporary-preview-expiry')), findsOneWidget);
    h.clockOffset.value = 31000;
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('Preview expired; review again'), findsOneWidget);
    expect(
        tester
            .widget<FilledButton>(
                find.byKey(const Key('temporary-apply-confirm')))
            .onPressed,
        isNull);
    final expiredReads = h.clockReads;
    await tester.pump(const Duration(seconds: 5));
    expect(h.clockReads, expiredReads);
    expect(h.reviewRoutes.previewRequests, hasLength(requests));
    expect(h.mutations.sends, isEmpty);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'background resume never restores or refreshes the cleared review',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app());
    await h.open(tester);
    await h.choose(tester);
    final requests = h.reviewRoutes.previewRequests.length;
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pumpAndSettle();
    final hiddenReads = h.clockReads;
    await tester.pump(const Duration(seconds: 5));
    expect(h.clockReads, hiddenReads);
    h.clockOffset.value = 31000;
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpAndSettle();
    final resumedReads = h.clockReads;
    await tester.pump(const Duration(seconds: 5));
    expect(h.clockReads, resumedReads);
    expect(find.byKey(const Key('temporary-apply-confirm')), findsNothing);
    expect(h.reviewRoutes.previewRequests, hasLength(requests));
    expect(h.mutations.sends, isEmpty);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('owner loss cancels countdown without granting on owner return',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app());
    await h.open(tester);
    await h.choose(tester);
    final requests = h.reviewRoutes.previewRequests.length;
    h.owner.value = false;
    await tester.pumpAndSettle();
    final withdrawnReads = h.clockReads;
    await tester.pump(const Duration(seconds: 5));
    expect(h.clockReads, withdrawnReads);
    h.owner.value = true;
    await tester.pumpAndSettle();
    final returnedReads = h.clockReads;
    await tester.pump(const Duration(seconds: 5));
    expect(h.clockReads, returnedReads);
    expect(find.byKey(const Key('temporary-apply-confirm')), findsNothing);
    expect(h.reviewRoutes.previewRequests, hasLength(requests));
    expect(h.mutations.sends, isEmpty);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('disposing a live review cancels its local expiry callback',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app());
    await h.open(tester);
    await h.choose(tester);
    final requests = h.reviewRoutes.previewRequests.length;
    await tester.pumpWidget(const SizedBox.shrink());
    final disposedReads = h.clockReads;
    await tester.pump(const Duration(seconds: 31));
    expect(h.clockReads, disposedReads);
    expect(h.reviewRoutes.previewRequests, hasLength(requests));
    expect(h.mutations.sends, isEmpty);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'expired preview cannot submit; returning from background requires fresh review',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app());
    await h.open(tester);
    await h.choose(tester);
    h.clockOffset.value = 31000;
    await tester.pump(const Duration(seconds: 1));
    expect(
        tester
            .widget<FilledButton>(
                find.byKey(const Key('temporary-apply-confirm')))
            .onPressed,
        isNull);
    expect(find.text('Preview expired; review again'), findsOneWidget);
    expect(h.mutations.sends, isEmpty);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('temporary-apply-confirm')), findsNothing);
    expect(h.mutations.sends, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'preview reply arriving after background/resume cannot resurrect consent',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app());
    await h.open(tester);
    final delayed = Completer<void>();
    h.reviewRoutes.beforePreview = () => delayed.future;
    final candidate = h.reviewRoutes.template.scoped.selectedCandidate;
    await tapVisible(
        tester,
        find.byKey(
            ValueKey('temporary-candidate-${candidate.candidateReference}')));
    await tester.ensureVisible(find.byKey(const Key('temporary-preview')));
    await tester.tap(find.byKey(const Key('temporary-preview')));
    await tester.pump();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    delayed.complete();
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('temporary-apply-confirm')), findsNothing);
    expect(h.mutations.sends, isEmpty);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('owner change discards preview and blocks selection',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app());
    await h.open(tester);
    await h.choose(tester);
    h.owner.value = false;
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('temporary-apply-confirm')), findsNothing);
    await tester.scrollUntilVisible(
        find.byKey(const Key('temporary-preview')), 240,
        scrollable: find.byType(Scrollable).last);
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('temporary-preview')))
            .onPressed,
        isNull);
    expect(h.mutations.sends, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'Back during persistence prevents send and retains exact recovery intent',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app());
    await h.open(tester);
    await h.choose(tester);
    final saveReply = Completer<void>();
    h.store.afterCreate = () => saveReply.future;
    await tester
        .ensureVisible(find.byKey(const Key('temporary-apply-confirm')));
    await tester.tap(find.byKey(const Key('temporary-apply-confirm')));
    await tester.pump();
    expect(h.state.busy, isTrue);
    await tester.pageBack();
    await tester.pumpAndSettle();
    saveReply.complete();
    await tester.pumpAndSettle();
    expect(h.mutations.sends, isEmpty);
    expect(h.state.pending, isNotNull);
    expect(h.state.locallyUnsent, isTrue);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'Back after send preserves pending operation and Disconnect remains usable',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app());
    await h.open(tester);
    await h.choose(tester);
    final response = Completer<void>();
    h.mutations.afterSend = () => response.future;
    h.mutations.dropReply = true;
    await tester
        .ensureVisible(find.byKey(const Key('temporary-apply-confirm')));
    await tester.tap(find.byKey(const Key('temporary-apply-confirm')));
    await tester.pump();
    await tester.tap(find.byKey(const Key('test-stop')).hitTestable());
    expect(h.stops, 1);
    await tester.pageBack();
    await tester.pumpAndSettle();
    response.complete();
    await tester.pumpAndSettle();
    expect(h.mutations.sends, hasLength(1));
    expect(h.state.pending, isNotNull);
    await h.state.refresh();
    await tester.pumpAndSettle();
    expect(h.mutations.sends, hasLength(1));
    expect(h.mutations.queries, hasLength(1));
    expect(h.state.confirmedTerminal, isTrue);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'covered panel refreshes commit and acknowledgement without the five-second timer',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    h.routes.empty = true;
    await tester.pumpWidget(h.app(panel: true));
    await tester.pumpAndSettle();
    await h.open(tester);
    final before = h.routes.reads;
    h.routes.empty = false;
    h.routes.state = pb.RuntimeTemporaryTargetExecutionState
        .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL;
    h.routes.sourceVersion = temporaryWirePairs
        .firstWhere(
            (p) => p.response.execute.hasApplyRuntimeTemporaryTargetRoute())
        .response
        .execute
        .applyRuntimeTemporaryTargetRoute
        .mutation
        .stateVersion;
    await changeTemporary(h.state);
    await tester.pumpAndSettle();
    expect(h.routes.reads, before + 1);
    expect(find.text('Saved; waiting for installation', skipOffstage: false),
        findsOneWidget);
    expect(find.text('Temporary route installed', skipOffstage: false),
        findsNothing);
    h.routes.state = pb.RuntimeTemporaryTargetExecutionState
        .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE;
    await h.state.dismissReviewed(h.state.snapshot!);
    await tester.pumpAndSettle();
    expect(h.routes.reads, before + 2);
    expect(find.text('Temporary route installed', skipOffstage: false),
        findsOneWidget);
    expect(h.mutations.sends, hasLength(1));
    expect(h.mutations.queries, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'late pre-commit read cannot replace the refreshed installed route',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    final oldRead = Completer<void>();
    var capturedOld = false;
    h.routes.empty = true;
    h.routes.afterRead = (view) async {
      if (!capturedOld) {
        capturedOld = true;
        expect(view.records, isEmpty);
        await oldRead.future;
      }
    };
    await tester.pumpWidget(h.app(panel: true));
    await tester.pump();
    expect(capturedOld, isTrue);
    h.routes.empty = false;
    h.routes.sourceVersion = temporaryWirePairs
        .firstWhere(
            (p) => p.response.execute.hasApplyRuntimeTemporaryTargetRoute())
        .response
        .execute
        .applyRuntimeTemporaryTargetRoute
        .mutation
        .stateVersion;
    await changeTemporary(h.state);
    await tester.pumpAndSettle();
    expect(h.routes.reads, 2);
    expect(find.text('Temporary route installed'), findsOneWidget);
    oldRead.complete();
    await tester.pumpAndSettle();
    expect(find.text('Temporary route installed'), findsOneWidget);
    expect(find.text('Not set · runtime status unconfirmed'), findsNothing);
    expect(h.mutations.sends, hasLength(1));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('confirmed commit cannot make an older independent read current',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    await tester.pumpWidget(h.app(panel: true));
    await tester.pumpAndSettle();
    h.routes.sourceVersion = temporaryWirePairs
        .firstWhere(
            (p) => p.response.execute.hasApplyRuntimeTemporaryTargetRoute())
        .response
        .execute
        .applyRuntimeTemporaryTargetRoute
        .mutation
        .stateVersion
        .deepCopy();
    h.routes.sourceVersion!.generation -= 1;
    await changeTemporary(h.state);
    await tester.pumpAndSettle();
    expect(find.text('Temporary route installed'), findsNothing);
    expect(find.text('Installation status needs refresh'), findsOneWidget);
    expect(
        tester
            .widget<OutlinedButton>(
                find.byKey(const Key('temporary-route-restore')))
            .onPressed,
        isNull);
    expect(h.mutations.sends, hasLength(1));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'saved versus installed status is independent; old profile can restore automatic',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    h.owner.value = false;
    h.routes.state = pb.RuntimeTemporaryTargetExecutionState
        .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL;
    await tester.pumpWidget(h.app(panel: true));
    await tester.pumpAndSettle();
    expect(find.text('Saved; waiting for installation'), findsOneWidget);
    expect(find.text('Temporary route installed'), findsNothing);
    expect(
        tester
            .widget<OutlinedButton>(
                find.byKey(const Key('temporary-route-choose')))
            .onPressed,
        isNull);
    await tapVisible(tester, find.byKey(const Key('temporary-route-restore')));
    await tapVisible(tester, find.byKey(const Key('temporary-revoke-confirm')));
    expect(h.mutations.sends.single.isApply, isFalse);
    expect(h.state.pending!.isTemporaryRevoke, isTrue);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'stale or unavailable read retains records but blocks modifications',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    h.routes.stale = true;
    await tester.pumpWidget(h.app(panel: true));
    await tester.pumpAndSettle();
    expect(find.text('Installation status needs refresh'), findsOneWidget);
    expect(
        tester
            .widget<OutlinedButton>(
                find.byKey(const Key('temporary-route-restore')))
            .onPressed,
        isNull);
    h.routes.readError = StateError('scripted unavailable');
    await tapVisible(tester, find.byKey(const Key('temporary-route-refresh')));
    expect(find.byKey(const Key('temporary-route-restore')), findsOneWidget);
    expect(
        tester
            .widget<OutlinedButton>(
                find.byKey(const Key('temporary-route-choose')))
            .onPressed,
        isNull);
    expect(h.mutations.sends, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}

Future<void> captureTemporaryPreview(WidgetTester tester, String name) async {
  final dir = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
  if (dir == null) return;
  final boundary = tester.renderObject<RenderRepaintBoundary>(
      find.byKey(const Key('temporary-visual')));
  await tester.runAsync(() async {
    final image = await boundary.toImage();
    final data = await image.toByteData(format: ui.ImageByteFormat.png);
    await Directory(dir).create(recursive: true);
    await File('$dir/temporary-$name.png')
        .writeAsBytes(data!.buffer.asUint8List());
    image.dispose();
  });
}
