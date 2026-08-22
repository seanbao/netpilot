import 'dart:io';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/home/ordinary_traffic_entry.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;

void main() {
  test(
      'home requires a returned connection on a reviewed comparison in the current scope',
      () {
    const path =
        'android/app/src/test/resources/scoped_transfer_repeated_review_current/proxy_to_direct/first-review-1.response.pb';
    final response =
        pb.ResponseEnvelope.fromBuffer(File(path).readAsBytesSync())
            .execute
            .readRuntimeEnhancementTargetCache;
    final target = response.entries.firstWhere((e) =>
        e.hasTransfer() &&
        e.transfer.adoptions
            .any((a) => a.selection.comparisonIdentitySha256.isNotEmpty));
    final source = target.source, now = response.snapshotUnixMs.toInt();
    final desired = pb.ReadEnhancementGrantsResponse(
        profileId: response.profileId,
        sourceStateVersion: response.sourceStateVersion,
        configurationRevision: source.configurationRevision,
        slots: [
          pb.EnhancementGrantSlot(
              profileId: response.profileId,
              scopeSha256: source.scopeSha256,
              desiredState: 'active',
              record: pb.EnhancementGrantRecord(
                  source: pb.EnhancementGrantSource(
                      profileId: response.profileId,
                      configurationRevision: source.configurationRevision),
                  identitySha256: source.recordSha256,
                  origin: 'explicit_review_confirm',
                  scope: pb.EnhancementGrantScope(
                      rule: pb.EnhancementGrantRuleBinding(
                          ruleSpace: 'main',
                          kind: 'Domain',
                          value: target.target.value,
                          originalAdapter: source.originalAdapter)),
                  permissions: pb.EnhancementGrantPermissions(
                      withinOriginalGroup: false,
                      activeProbe: false,
                      hedge: false,
                      proxyToDirect: true,
                      directToProxy: false)))
        ]);
    final page = EnhancementTargetCachePage(response,
        target: null, limit: 16, receivedUnixMs: now);
    final yes = latestDailyAdoption(page, desired,
        owner: source.publication.ownerEpoch,
        artifact: source.publication.artifactSha256,
        network: source.networkContextId,
        now: now);
    expect(yes?.target, target.target.value);
    expect(yes?.direction, 'direct');
    expect(
        latestDailyAdoption(page, desired,
            owner: source.publication.ownerEpoch,
            artifact: source.publication.artifactSha256,
            network: 'different',
            now: now),
        isNull);
    final cleared = response.deepCopy();
    for (final e in cleared.entries) {
      e.transfer.adoptions.clear();
    }
    expect(
        latestDailyAdoption(
            EnhancementTargetCachePage(cleared,
                target: null, limit: 16, receivedUnixMs: now),
            desired,
            owner: source.publication.ownerEpoch,
            artifact: source.publication.artifactSha256,
            now: now),
        isNull);
    desired.slots.single.desiredState = 'revoked';
    expect(
        latestDailyAdoption(page, desired,
            owner: source.publication.ownerEpoch,
            artifact: source.publication.artifactSha256,
            now: now),
        isNull);
  });
}
