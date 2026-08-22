import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/persistent_repair_review_page.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/persistent_repair_models.dart';
import 'package:netpilot/bridge/scoped_persistent_repair_validation.dart';
import 'scoped_target_comparison_test.dart' show ComparisonHost;
import 'scoped_persistent_repair_current_fixture_test.dart'
    show currentPersistentPair;
import 'scoped_persistent_repair_journey_test.dart' show visible;
import 'control_v1_persistent_repair_mutations_test.dart'
    show PersistentWireHost;
import 'support/target_evidence_fixtures.dart';

// Scripted App behavioral projection, not a trusted Native source or actor.
// Independent exact current raw producer tests cover the binary/source layer.
class ProblemPersistentReader implements PersistentRepairPreviewClientPort {
  ProblemPersistentReader(this.host);
  final ComparisonHost host;
  final requests = <pb.PreviewRuntimePersistentRepairRequest>[];
  @override
  Future<PersistentRepairsView> readProfile(String profile) async {
    final empty = currentPersistentPair('empty')
        .$2
        .execute
        .readRuntimePersistentRepairs
        .deepCopy()
      ..profileId = profile
      ..configurationRevision = host.routes.source.configuration
      ..observedAtUnixMs = Int64(host.clock);
    return PersistentRepairsView(profile, empty);
  }

  @override
  Future<PersistentRepairPreviewView> preview(
      pb.PreviewRuntimePersistentRepairRequest p) async {
    requests.add(p.deepCopy()..freeze());
    expect(p.hasObservation(), false);
    expect(p.hasSelectedPath(), false);
    expect(p.comparisonIdentitySha256, isEmpty);
    expect(p.comparisonReference, host.original!.ticket.verificationId);
    expect(p.selectedCandidateReference, host.routes.selected);
    final source = host.routes.template.scoped,
        choice = host.routes.alternative;
    final within = choice.rootName == source.originalAdapter;
    final r = currentPersistentPair('preview')
        .$2
        .execute
        .previewRuntimePersistentRepair
        .scoped
        .deepCopy()
      ..profileId = p.profileId
      ..profileContentSha256 = source.grant.profileContentSha256
      ..configurationRevision = p.expectedConfigurationRevision
      ..createdAtUnixMs = Int64(host.clock)
      ..reviewUntilUnixMs = Int64(host.clock + 30000);
    final original = r.recipe.originalRoot.deepCopy()
      ..name = source.originalAdapter;
    final selected = within
        ? original.deepCopy()
        : (original.deepCopy()..name = choice.rootName);
    final recipe = pb.RuntimeScopedPersistentPathRecipe(
        schemaVersion: 1,
        kind: within ? 'original_group_member' : 'native_root',
        originalRoot: original,
        selectedRoot: selected,
        firstMember: within
            ? (r.recipe.firstMember.deepCopy()..name = choice.leafName)
            : null,
        nestedBehavior: 'native',
        originalDirection: source.originalDirection,
        selectedDirection: choice.direction);
    recipe.identitySha256 = scopedPersistentRecipeIdentity(recipe);
    r.recipe = recipe;
    r.rule.originalAdapter = source.originalAdapter;
    r.permissions = pb.RuntimeScopedPersistentPermissions(
        withinOriginalGroup: within,
        allowSelectedOtherRoot: !within,
        directToProxy:
            source.originalDirection == 'direct' && choice.direction == 'proxy',
        proxyToDirect: source.originalDirection == 'proxy' &&
            choice.direction == 'direct');
    final receipt = host.completed(host.original!);
    r.evidence
      ..comparisonReference = p.comparisonReference
      ..observationReference = source.observationReference
      ..originalCandidateReference = source.originalCandidateReference
      ..selectedCandidateReference = choice.candidateReference
      ..target = source.target
      ..destinationIp = source.observation.destinationIp
      ..original = receipt.results.first
      ..selected = receipt.results.last
      ..verifiedAtUnixMs = Int64(host.clock)
      ..validUntilUnixMs = Int64(host.clock + 30000)
      ..clearHttpContract();
    r.scope = pb.RuntimePersistentRepairScope(domains: [
      source.target.value
    ], addressPrefixes: [
      '${source.observation.destinationIp}/${source.observation.destinationIp.contains(':') ? 128 : 32}'
    ]);
    return PersistentRepairPreviewView(
        p,
        pb.PreviewRuntimePersistentRepairResponse(
            profileId: p.profileId,
            sourceStateVersion:
                host.routes.source.reference.expectedStateVersion,
            collectionRevision: p.expectedCollectionRevision,
            previewId: 'prp1:${'9' * 32}',
            previewSha256: 'sha256:${'9' * 64}',
            validUntilUnixMs: r.reviewUntilUnixMs,
            scoped: r));
  }
}

void main() {
  testWidgets(
      'normal target problem explicit comparison reaches scoped persistent review without named paths or auto permission',
      (tester) async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    final reader = ProblemPersistentReader(host);
    final operations = TargetOperationCoordinator(
        store: host.store,
        clearClient: null,
        verificationClient: host.client,
        enhancementGrantClient: host.grants,
        persistentReader: reader,
        persistentClient:
            PersistentWireHost().client().persistentRepairMutations);
    addTearDown(operations.dispose);
    await operations.refresh();
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: TargetDetailsPage(
                client: TargetEvidenceFixtureClient(
                    profile: host.routes.source.profile)
                  ..firstDetails = targetFixturePage(
                      profile: host.routes.source.profile,
                      selected: host.routes.source.target,
                      revision: host.routes.source.configuration,
                      details: true,
                      found: false,
                      items: []),
                profile: host.routes.source.profile,
                target: host.routes.source.target,
                targetOperations: operations,
                verificationClient: host.client,
                temporaryClient: host.routes,
                loadTemporaryAuthoritySource: host.grants.loadSource,
                reviewedConfigurationRevision: host.routes.source.configuration,
                nowUnixMs: host.clock,
                isCurrentOwner: () => host.current,
                authority: host.authority,
                connectionControlsBuilder: (_,
                        {required bool localOperationInProgress,
                        required bool compact}) =>
                    const SizedBox(height: 20),
                onOpenDiagnostics: () {},
                onChanged: (_) {}))));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('target-details-verify')));
    await tester.pumpAndSettle();
    final compare = find.byKey(const Key('verification-compare-paths'));
    await tester.ensureVisible(compare);
    await tester.tap(compare);
    await tester.pumpAndSettle();
    final choice = find
        .byKey(ValueKey('verification-scoped-choice-${host.routes.selected}'));
    await tester.ensureVisible(choice);
    await tester.tap(choice);
    await tester.pumpAndSettle();
    final start = find.byKey(const Key('verification-start'));
    await tester.ensureVisible(start);
    await tester.tap(start);
    await tester.pumpAndSettle();
    final review = find.byKey(const Key('verification-review-repair'));
    await tester.ensureVisible(review);
    await tester.tap(review);
    await tester.pumpAndSettle();
    final persistent = find.byKey(const Key('open-persistent-review'));
    await tester.ensureVisible(persistent);
    await tester.tap(persistent);
    await tester.pumpAndSettle();
    expect(find.byType(PersistentRepairReviewPage), findsOneWidget);
    final page = tester.widget<PersistentRepairReviewPage>(
        find.byType(PersistentRepairReviewPage));
    expect(page.selectedPath, isNull);
    expect(page.observation, isNull);
    expect(page.scopedReference, isNull);
    expect(page.scopedContext!.observationReference,
        host.routes.source.reference.observationReference);
    expect(page.comparisonReference, host.original!.ticket.verificationId);
    expect(page.scopedCandidate!.candidateReference, host.routes.selected);
    expect(reader.requests, isEmpty);
    expect(host.calls.where((v) => v.hasBegin()), hasLength(1));
    final permission = find.byKey(const Key('persistent-required-permission'));
    await visible(tester, permission);
    await tester.tap(permission);
    await tester.pumpAndSettle();
    if (page.scopedContext!.originalDirection !=
        page.scopedCandidate!.direction) {
      final direction = find.byKey(const Key('persistent-required-direction'));
      await visible(tester, direction);
      await tester.tap(direction);
      await tester.pumpAndSettle();
    }
    final refresh = find.byKey(const Key('persistent-preview'));
    await visible(tester, refresh);
    await tester.tap(refresh);
    await tester.pumpAndSettle();
    expect(reader.requests, hasLength(1));
    expect(find.byKey(const Key('persistent-durable-ack')), findsOneWidget);
    expect(host.calls.where((v) => v.hasBegin()), hasLength(1));
    expect(host.store.value.intent, isNull);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}
