import 'package:fixnum/fixnum.dart';

import 'gen/netpilot/v1/control.pb.dart' as pb;

/// Validate the read-only projection independently from repair admission.
void validateTargetRuleExplanation(pb.VerifyRuntimeTargetResponse response) {
  if (!response.hasRuleExplanation()) return;
  void check(bool valid) {
    if (!valid) {
      throw const FormatException('target rule explanation is invalid');
    }
  }

  final value = response.ruleExplanation;
  check(response.comparisonIdentitySha256.isNotEmpty &&
      response.disposition == 'completed');
  if (value.status == 'unavailable') {
    check(const {'rule_context_unavailable', 'source_changed_or_expired'}
            .contains(value.reasonCode) &&
        value.snapshotSha256.isEmpty &&
        value.configurationRevision.isEmpty &&
        value.nativeRevision.isEmpty &&
        value.matchedIndex == 0 &&
        value.matchedFingerprint.isEmpty &&
        value.originalPath.isEmpty &&
        value.later.isEmpty &&
        value.totalRules == 0 &&
        !value.complete &&
        !value.rowsTruncated &&
        value.capturedAtUnixMs == Int64.ZERO &&
        value.validUntilUnixMs == Int64.ZERO);
    return;
  }
  final hash = RegExp(r'^sha256:[a-f0-9]{64}$');
  bool path(String text) =>
      text.trim().isNotEmpty &&
      text.length <= 512 &&
      !RegExp(r'[\x00-\x1f\x7f]').hasMatch(text);
  final endedMs = response.endedUnixNs ~/ Int64(1000000);
  check(value.status == 'available' &&
      value.reasonCode == 'same_match_snapshot' &&
      [
        value.snapshotSha256,
        value.configurationRevision,
        value.nativeRevision,
        value.matchedFingerprint
      ].every(hash.hasMatch) &&
      value.matchedFingerprint == response.ruleFingerprint &&
      path(value.originalPath) &&
      value.originalPath == response.originalAdapter &&
      value.totalRules >= 1 &&
      value.totalRules <= 4096 &&
      value.matchedIndex >= 0 &&
      value.matchedIndex < value.totalRules &&
      value.later.length <= 16 &&
      value.capturedAtUnixMs >= endedMs &&
      value.validUntilUnixMs > value.capturedAtUnixMs &&
      value.validUntilUnixMs - endedMs <= Int64(120000));
  for (var offset = 0; offset < value.later.length; offset++) {
    final row = value.later[offset];
    check(row.index == value.matchedIndex + offset + 1 &&
        row.index < value.totalRules &&
        hash.hasMatch(row.fingerprint) &&
        path(row.path) &&
        const {'matches', 'does_not_match', 'unknown'}
            .contains(row.predicateResult));
    if (row.predicateResult == 'unknown') {
      check(offset == value.later.length - 1 &&
          !value.complete &&
          !value.rowsTruncated);
    }
  }
  final remaining = value.totalRules - value.matchedIndex - 1;
  if (value.rowsTruncated) {
    check(value.later.length == 16 && remaining > value.later.length);
  } else if (value.complete) {
    check(value.later.length == remaining);
  } else {
    check(value.later.isNotEmpty &&
        value.later.last.predicateResult == 'unknown');
  }
}
