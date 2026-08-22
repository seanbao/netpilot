import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;
import 'package:netpilot/bridge/target_verification_models.dart';

import 'scoped_target_comparison_test.dart' show ComparisonHost;

// Pure client contract checks using the existing scripted UI fixture. 9269 ms
// is the remaining interval at the original successful P9 candidate response;
// no captured native source, clock, grant or live permission is rewritten.
void main() {
  test('scoped default budget fits a valid nine second source window',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    host.routes.template.scoped.validUntilUnixMs = Int64(host.clock + 9269);
    final choices = await host.choices();
    final source = choices.facts.writeToBuffer();
    final context = await host.client.context(host.routes.source.profile.id);
    final command = host.client.prepareScoped(
        context: context,
        choices: choices,
        selectedCandidateReference: host.routes.selected,
        verificationId: 'tv1:short-source-window');
    expect(command.facts.timeoutMs, 9269);
    expect(
        command.facts.deadlineUnixMs, choices.scopedContext.validUntilUnixMs);
    expect(choices.facts.writeToBuffer(), source);
    expect(host.calls.every((request) => request.hasContext()), true);
    expect(host.store.value.intent, isNull);
  });

  test('scoped explicit request is capped by the earlier context deadline',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    host.routes.template.scoped.validUntilUnixMs = Int64(host.clock + 9269);
    final choices = await host.choices();
    final original = await host.client.context(host.routes.source.profile.id);
    final facts = original.facts.deepCopy()
      ..context.validUntilUnixMs = Int64(host.clock + 1400);
    final context = TargetVerificationContextView(facts);
    final command = host.client.prepareScoped(
        context: context,
        choices: choices,
        selectedCandidateReference: host.routes.selected,
        verificationId: 'tv1:short-context-window',
        timeoutMs: 5000);
    expect(command.facts.timeoutMs, 1400);
    expect(command.facts.deadlineUnixMs.toInt(), host.clock + 1400);
    expect(host.calls.every((request) => request.hasContext()), true);
    expect(host.store.value.intent, isNull);
  });

  test('scoped requested budget remains bounded before source clamping',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    host.routes.template.scoped.validUntilUnixMs = Int64(host.clock + 9269);
    final choices = await host.choices();
    final context = await host.client.context(host.routes.source.profile.id);
    final small = host.client.prepareScoped(
        context: context,
        choices: choices,
        selectedCandidateReference: host.routes.selected,
        verificationId: 'tv1:smaller-requested-budget',
        timeoutMs: 500);
    expect(small.facts.timeoutMs, 500);
    expect(small.facts.deadlineUnixMs.toInt(), host.clock + 500);
    for (final invalid in [-1, 0, 99, 15001]) {
      expect(
          () => host.client.prepareScoped(
              context: context,
              choices: choices,
              selectedCandidateReference: host.routes.selected,
              verificationId: 'tv1:invalid-requested-budget',
              timeoutMs: invalid),
          throwsFormatException);
    }
    expect(host.calls.every((request) => request.hasContext()), true);
  });

  for (final sourceIsEarlier in [true, false]) {
    test(
        'scoped subminimum ${sourceIsEarlier ? 'source' : 'context'} window rejects',
        () async {
      final host = ComparisonHost();
      addTearDown(host.dispose);
      if (sourceIsEarlier) {
        host.routes.template.scoped.validUntilUnixMs = Int64(host.clock + 99);
      }
      final choices = await host.choices();
      final original = await host.client.context(host.routes.source.profile.id);
      final facts = original.facts.deepCopy();
      if (!sourceIsEarlier) {
        facts.context.validUntilUnixMs = Int64(host.clock + 99);
      }
      expect(
          () => host.client.prepareScoped(
              context: TargetVerificationContextView(facts),
              choices: choices,
              selectedCandidateReference: host.routes.selected,
              verificationId: 'tv1:subminimum-remaining-window'),
          throwsFormatException);
      expect(host.calls.every((request) => request.hasContext()), true);
      expect(host.store.value.intent, isNull);
    });
  }

  test('scoped exact minimum window remains within its original source',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    host.routes.template.scoped.validUntilUnixMs = Int64(host.clock + 100);
    final choices = await host.choices();
    final context = await host.client.context(host.routes.source.profile.id);
    final command = host.client.prepareScoped(
        context: context,
        choices: choices,
        selectedCandidateReference: host.routes.selected,
        verificationId: 'tv1:minimum-remaining-window');
    expect(command.facts.timeoutMs, 100);
    expect(
        command.facts.deadlineUnixMs, choices.scopedContext.validUntilUnixMs);
    expect(host.calls.every((request) => request.hasContext()), true);
  });
}
