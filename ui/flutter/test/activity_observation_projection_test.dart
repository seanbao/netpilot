import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/activity_observation_projection.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'support/enhancement_cache_fixtures.dart';
import 'support/target_evidence_fixtures.dart';

EnhancementTargetCachePage _scopedPage(
    Iterable<pb.RuntimeEnhancementTargetCacheEntry> entries,
    {int? total}) {
  final response = cacheRead(entries: entries, total: total);
  response.sourceStateVersion.lineage = targetFixtureVersion.lineage;
  return EnhancementTargetCachePage(response,
      target: null, limit: 8, receivedUnixMs: cacheNow);
}

void main() {
  test('scoped-only closed H1 is discoverable without inventing app success',
      () {
    final entry = cacheEntry();
    entry.paths.single
      ..retainedEventCount = 0
      ..summary = pb.RuntimeTargetLayerSummary(state: 'unconfirmed');
    entry.validUntilUnixMs = Int64(cacheNow + 300000);
    entry.transfer = pb.RuntimeEnhancementTargetTransferEvidence(
        state: 'collecting',
        createdAtUnixMs: Int64(cacheNow),
        validUntilUnixMs: Int64(cacheNow + 300000),
        historicalOnly: true,
        adoptions: [
          pb.RuntimeEnhancementTargetTransferAdoption(
              attemptId: 'native-scoped-tcp-v1:1',
              stage: 'transport_closed',
              observedAtUnixMs: Int64(cacheNow),
              uploadBytes: Int64(259),
              downloadBytes: Int64.ZERO)
        ]);
    final ordinary = targetFixturePage(items: [], found: false);
    final scoped = _scopedPage([entry]);
    final projection = ActivityObservationProjection.fromLoaded(
        ordinaryPage: ordinary, scopedPage: scoped);

    final target = projection.targets.single;
    expect(target.identity, cacheTarget);
    expect(target.scopedOnly, isTrue);
    expect(target.ordinarySummary, isNull);
    expect(target.ordinaryItems, isEmpty);
    expect(target.scopedEntries.single, same(scoped.facts.entries.single));
    expect(
        () => target.scopedEntries.single.transfer.adoptions.single.stage =
            'changed',
        throwsUnsupportedError);
    expect(
        target.scopedEntries.single.paths.single.summary.state, 'unconfirmed');
    expect(target.scopedEntries.single.paths.single.retainedEventCount, 0);
    expect(target.scopedEntries.single.transfer.adoptions.single.downloadBytes,
        Int64.ZERO);
    expect(
        target.scopedEntries.single.validUntilUnixMs, Int64(cacheNow + 300000));
    expect(projection.ordinary.page, same(ordinary));
  });

  test('same address groups both typed sources without merging grants', () {
    final summary = targetFixtureSummary(cacheTarget, epoch: 7);
    final ordinaryItem = TargetEvidenceItemView(target: summary);
    final ordinary = targetFixturePage(items: [ordinaryItem]);
    final one = cacheEntry('b');
    final two = cacheEntry('c')..recordId = 'another-original-grant';
    final scoped = _scopedPage([one, two]);
    final projection = ActivityObservationProjection.fromLoaded(
        ordinaryPage: ordinary,
        scopedPage: scoped,
        scopedEntries: [one, one.deepCopy(), two]);

    final target = projection.targets.single;
    expect(target.hasOrdinary && target.hasScoped, isTrue);
    expect(target.scopedOnly, isFalse);
    expect(target.ordinarySummary, same(summary));
    expect(target.ordinarySummary!.epoch, 7);
    expect(target.ordinaryItems.single, same(ordinaryItem));
    expect(target.scopedEntries.map((entry) => entry.id), [one.id, two.id]);
    expect(target.scopedEntries.map((entry) => entry.recordId),
        [one.recordId, two.recordId]);
  });

  test(
      'source snapshot versions cursors completion and errors stay independent',
      () {
    final ordinary = targetFixturePage(
        items: [], complete: false, snapshot: 'ordinary-snapshot', total: 1);
    final scoped = _scopedPage([cacheEntry()], total: 2);
    final ordinaryFailure = StateError('ordinary unavailable');
    final projection = ActivityObservationProjection.fromLoaded(
        ordinaryPage: ordinary,
        scopedPage: scoped,
        ordinaryError: ordinaryFailure);

    expect(projection.ordinary.page, same(ordinary));
    expect(projection.scoped.page, same(scoped));
    expect(projection.ordinary.sourceStateVersion!.generation, 2);
    expect(projection.scoped.sourceStateVersion!.generation, 9);
    expect(projection.ordinary.snapshotId, 'ordinary-snapshot');
    expect(projection.scoped.snapshotId, scoped.facts.snapshotId);
    expect(projection.ordinary.nextPageToken, 'cursor-next');
    expect(projection.scoped.nextPageToken, scoped.facts.nextPageToken);
    expect(projection.ordinary.complete, isFalse);
    expect(projection.scoped.complete, isFalse);
    expect(projection.ordinary.error, same(ordinaryFailure));
    expect(projection.scoped.error, isNull);
    expect(projection.targets.single.scopedOnly, isTrue);
  });

  test('same entry id with changed source facts is rejected', () {
    final one = cacheEntry();
    final conflicting = one.deepCopy()..recordId = 'different-grant';
    expect(
        () => ActivityObservationProjection.fromLoaded(
            scopedPage: _scopedPage([one]), scopedEntries: [one, conflicting]),
        throwsFormatException);
  });

  test('projection retains source copies and exact endpoint identities', () {
    final one = cacheEntry();
    final other = cacheEntry('c', cacheOtherTarget);
    final projection = ActivityObservationProjection.fromLoaded(
        scopedPage: _scopedPage([one, other]), scopedEntries: [one, other]);
    one.recordId = 'changed-after-read';

    expect(projection.targets.map((target) => target.identity),
        [cacheTarget, cacheOtherTarget]);
    expect(projection.targets.first.scopedEntries.single.recordId,
        isNot('changed-after-read'));
    expect(() => projection.targets.clear(), throwsUnsupportedError);
    expect(() => projection.targets.first.scopedEntries.clear(),
        throwsUnsupportedError);
    expect(
        () => projection.targets.first.scopedEntries.single.recordId = 'edit',
        throwsUnsupportedError);
  });

  test('rows require their snapshot and cross-profile sources cannot be joined',
      () {
    final scoped = _scopedPage([cacheEntry()]);
    expect(
        () => ActivityObservationProjection.fromLoaded(ordinaryItems: [
              TargetEvidenceItemView(
                  target: targetFixtureSummary(targetFixtureIdentity))
            ]),
        throwsFormatException);
    expect(
        () => ActivityObservationProjection.fromLoaded(
            ordinaryPage:
                targetFixturePage(profile: targetFixtureProfile('other')),
            scopedPage: scoped),
        throwsFormatException);
  });
}
