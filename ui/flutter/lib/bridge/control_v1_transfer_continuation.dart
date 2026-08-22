import 'dart:convert';

import 'package:fixnum/fixnum.dart';

import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'target_transfer_models.dart';

// Decodes evidence only. A ready comparison grants no route or trial authority.
TargetTransferContinuationView decodeTransferContinuation(
    pb.RuntimeTargetTransferContinuationSummary v,
    {required void Function(bool, String) check,
    required int Function(Int64) time,
    required TargetTransferPathSummaryView Function(
            pb.RuntimeTargetTransferPathSummary)
        summary,
    required List<TargetTransferPathSummaryView> paths,
    required List<TargetTransferPathSummaryView> reviews,
    required TargetTransferTrialView? trial,
    required String state,
    required String targetKind,
    required int created,
    required int until}) {
  final hash = RegExp(r'^sha256:[0-9a-f]{64}$');
  check(
      trial != null &&
          {'preference_retired', 'incomparable', 'expired'}.contains(state) &&
          reviews.any((p) => p.sampleCount == 3) &&
          v.generation > 0 &&
          {'collecting', 'comparison_ready', 'incomparable', 'expired'}
              .contains(v.phase) &&
          v.latest.length == 2 &&
          v.pending.length <= 2,
      'target.transfer.continuation');
  final retired = time(v.firstRetiredAtUnixMs);
  check(
      retired >= created &&
          retired < until &&
          time(v.validUntilUnixMs) == until &&
          reviews.every((p) => p.lastObservedUnixMs <= retired) &&
          (state != 'expired' || v.phase == 'expired') &&
          (state != 'incomparable' ||
              {'incomparable', 'expired'}.contains(v.phase)),
      'target.transfer.continuation_time');
  bool identity(
          TargetTransferPathSummaryView a, TargetTransferPathSummaryView b) =>
      a.path == b.path &&
      a.consistentIdentity &&
      b.consistentIdentity &&
      jsonEncode(a.adapterChain) == jsonEncode(b.adapterChain) &&
      a.requestedAddress == b.requestedAddress &&
      a.destinationIsFakeIp == b.destinationIsFakeIp;
  bool same(TargetTransferPathSummaryView a, TargetTransferPathSummaryView b) =>
      identity(a, b) &&
      a.sampleCount == b.sampleCount &&
      a.trialSampleCount == b.trialSampleCount &&
      a.lowerBytesPerSecond == b.lowerBytesPerSecond &&
      a.upperBytesPerSecond == b.upperBytesPerSecond &&
      a.firstObservedUnixMs == b.firstObservedUnixMs &&
      a.lastObservedUnixMs == b.lastObservedUnixMs &&
      a.minSampleDurationMs == b.minSampleDurationMs &&
      a.maxSampleDurationMs == b.maxSampleDurationMs;
  final latest = <TargetTransferContinuationCohortView>[];
  for (final g in v.latest) {
    check(g.hasPath(), 'target.transfer.continuation_path');
    final p = summary(g.path);
    final original = paths.where((o) => o.path == p.path).toList();
    check(
        original.length == 1 &&
            p.sampleCount == 3 &&
            identity(p, original.single) &&
            (p.path == trial!.baseline || p.path == trial.candidate) &&
            g.sealedGeneration <= v.generation,
        'target.transfer.continuation_identity');
    switch (g.source) {
      case 'initial_baseline':
      case 'initial_trial':
        check(
            g.sealedGeneration == 0 &&
                same(p, original.single) &&
                (g.source == 'initial_baseline'
                    ? p.path == trial!.baseline && p.trialSampleCount == 0
                    : p.path == trial!.candidate && p.trialSampleCount == 3) &&
                !reviews.any((r) => r.path == p.path && r.sampleCount == 3),
            'target.transfer.continuation_initial');
      case 'first_review':
        check(g.sealedGeneration == 1 && reviews.any((r) => same(p, r)),
            'target.transfer.continuation_first');
      case 'ordinary_review':
        check(
            g.sealedGeneration >= 2 &&
                p.trialSampleCount == 0 &&
                p.firstObservedUnixMs > retired,
            'target.transfer.continuation_ordinary');
      default:
        check(false, 'target.transfer.continuation_source');
    }
    latest.add(
        TargetTransferContinuationCohortView(g.source, g.sealedGeneration, p));
  }
  check(
      latest.map((g) => g.path.path).toSet().length == 2 &&
          latest.any((g) => g.sealedGeneration == v.generation),
      'target.transfer.continuation_generation');
  final pending = v.pending.map(summary).toList(growable: false);
  final lastObserved = latest
      .map((g) => g.path.lastObservedUnixMs)
      .reduce((a, b) => a > b ? a : b);
  check(
      pending.map((p) => p.path).toSet().length == pending.length &&
          pending.every((p) =>
              p.sampleCount <= 2 &&
              p.trialSampleCount == 0 &&
              p.firstObservedUnixMs > lastObserved &&
              latest.any((g) => identity(g.path, p))),
      'target.transfer.continuation_pending');
  var comparisonUntil = 0;
  if (v.phase == 'comparison_ready') {
    comparisonUntil = time(v.comparisonValidUntilUnixMs);
    final a = latest[0].path, b = latest[1].path;
    final relation = a.requestedAddress.isEmpty ||
            b.requestedAddress.isEmpty ||
            a.destinationIsFakeIp ||
            b.destinationIsFakeIp
        ? 'unobserved'
        : a.requestedAddress == b.requestedAddress
            ? 'same'
            : 'changed';
    final oldest = a.firstObservedUnixMs < b.firstObservedUnixMs
        ? a.firstObservedUnixMs
        : b.firstObservedUnixMs;
    check(
        hash.hasMatch(v.currentComparisonIdentitySha256) &&
            (a.lowerBytesPerSecond > b.upperBytesPerSecond ||
                b.lowerBytesPerSecond > a.upperBytesPerSecond) &&
            v.requestedDestinationRelation == relation &&
            (targetKind == 'domain' || relation == 'same') &&
            comparisonUntil > lastObserved &&
            comparisonUntil ==
                (until < oldest + 300000 ? until : oldest + 300000),
        'target.transfer.continuation_comparison');
  } else {
    check(
        v.currentComparisonIdentitySha256.isEmpty &&
            v.requestedDestinationRelation.isEmpty &&
            v.comparisonValidUntilUnixMs == Int64.ZERO,
        'target.transfer.continuation_no_comparison');
  }
  var withdrawn = 0;
  if (v.lastWithdrawalIdentitySha256.isNotEmpty) {
    withdrawn = time(v.lastWithdrawalAtUnixMs);
    check(
        hash.hasMatch(v.lastWithdrawalIdentitySha256) &&
            v.lastWithdrawalIdentitySha256 !=
                v.currentComparisonIdentitySha256 &&
            v.lastWithdrawalGeneration > 0 &&
            v.lastWithdrawalGeneration < v.generation &&
            withdrawn >= retired &&
            withdrawn < until,
        'target.transfer.continuation_withdrawal');
  } else {
    check(
        v.lastWithdrawalGeneration == 0 &&
            v.lastWithdrawalAtUnixMs == Int64.ZERO,
        'target.transfer.continuation_no_withdrawal');
  }
  return TargetTransferContinuationView(
      generation: v.generation,
      phase: v.phase,
      currentComparisonIdentitySha256: v.currentComparisonIdentitySha256,
      requestedDestinationRelation: v.requestedDestinationRelation,
      firstRetiredAtUnixMs: retired,
      validUntilUnixMs: until,
      comparisonValidUntilUnixMs: comparisonUntil,
      latest: latest,
      pending: pending,
      lastWithdrawalIdentitySha256: v.lastWithdrawalIdentitySha256,
      lastWithdrawalGeneration: v.lastWithdrawalGeneration,
      lastWithdrawalAtUnixMs: withdrawn);
}
