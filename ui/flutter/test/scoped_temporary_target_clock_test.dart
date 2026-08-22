import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/scoped_temporary_target_authorization.dart';

import 'support/scoped_temporary_target_fixtures.dart';

class _Clock {
  _Clock(this.value);
  int value;
  int read() => value;
}

class _AwaitedCaptureGrants extends ScopedTemporaryGrants {
  _AwaitedCaptureGrants(super.routes, this.clock,
      {this.expireDuringGrantRead = false,
      this.expireGrantDuringRead = false,
      this.futureCapture = false,
      this.rollbackDuringRead = false});
  final _Clock clock;
  final bool expireDuringGrantRead;
  final bool expireGrantDuringRead;
  final bool futureCapture;
  final bool rollbackDuringRead;
  final order = <String>[];
  late int captureIssued;
  late int captureDeadline;

  @override
  TemporaryTargetAuthoritySource get loadSource => () async {
        order.add('source-start');
        await Future<void>.delayed(Duration.zero);
        clock.value += 7;
        final source = await super.loadSource();
        order.add('source-return');
        return source;
      };

  @override
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
      pb.ReadEnhancementGrantChoicesRequest request) async {
    order.add('choices-start');
    await Future<void>.delayed(Duration.zero);
    clock.value += 11;
    // Native mints the parent-bound capture during this read, rather than
    // copying the older original flow's observedAt into issuedAt.
    captureIssued = clock.value + (futureCapture ? 1000 : 0);
    captureDeadline = captureIssued + 100;
    final response = (await super.choices(request)).deepCopy();
    for (final target in response.targets) {
      target.issuedAtUnixMs = Int64(captureIssued);
      target.validUntilUnixMs = Int64(captureDeadline);
    }
    if (expireGrantDuringRead) {
      owner.record.expiresAtUnixMs = Int64(clock.value + 1);
    }
    order.add('capture-issued');
    return response;
  }

  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async {
    order.add('grant-start');
    await Future<void>.delayed(Duration.zero);
    clock.value = rollbackDuringRead
        ? captureIssued - 1
        : expireDuringGrantRead
            ? captureDeadline
            : clock.value + 13;
    final response = await super.read(profileId);
    order.add('grant-return');
    return response;
  }
}

void main() {
  test('new Native capture issued during awaited choices remains usable',
      () async {
    final routes = ScopedTemporaryRoutes();
    final clock = _Clock(routes.now);
    final enteredAt = clock.value;
    final grants = _AwaitedCaptureGrants(routes, clock);
    final reference = await readTemporaryTargetScopedReference(
        client: grants,
        loadSource: grants.loadSource,
        profile: routes.profile,
        target: routes.target,
        configurationRevision: routes.configuration,
        nowMs: clock.read);
    expect(grants.captureIssued, greaterThan(enteredAt));
    expect(clock.value, greaterThanOrEqualTo(grants.captureIssued));
    expect(clock.value, lessThan(grants.captureDeadline));
    expect(reference, routes.reference);
    expect(grants.order, [
      'source-start',
      'source-return',
      'choices-start',
      'capture-issued',
      'grant-start',
      'grant-return'
    ]);
    expect(grants.choicesCalls, 1);
    expect(grants.readCalls, 1);
    expect(routes.previewRequests, isEmpty);
  });

  for (final scenario in [
    'capture-expired',
    'grant-expired',
    'future',
    'rollback'
  ]) {
    test('awaited scoped reference rejects $scenario without preview or retry',
        () async {
      final routes = ScopedTemporaryRoutes();
      final clock = _Clock(routes.now);
      final grants = _AwaitedCaptureGrants(routes, clock,
          expireDuringGrantRead: scenario == 'capture-expired',
          expireGrantDuringRead: scenario == 'grant-expired',
          futureCapture: scenario == 'future',
          rollbackDuringRead: scenario == 'rollback');
      await expectLater(
          readTemporaryTargetScopedReference(
              client: grants,
              loadSource: grants.loadSource,
              profile: routes.profile,
              target: routes.target,
              configurationRevision: routes.configuration,
              nowMs: clock.read),
          throwsA(isA<TemporaryTargetAuthorizationUnavailable>()));
      expect(grants.choicesCalls, 1);
      expect(grants.readCalls, scenario == 'future' ? 0 : 1);
      expect(routes.previewRequests, isEmpty);
    });
  }
}
