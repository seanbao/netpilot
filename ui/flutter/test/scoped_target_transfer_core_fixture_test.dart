import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/scoped_target_result_panel.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/scoped_target_transfer_models.dart';

import 'support/product_test_fonts.dart';
import 'support/captured_fixture_replay.dart';

// Unedited real public OP162 exchanges from the scoped Core/Native producer.
// Their proxy/proxy host observations do not replace the broader historical
// target_transfer_core both-direction, review or frozen-pagination controls.
// This consumer does not rerun the producer or prove Android, a causal gain,
// application completion, or that any captured current facet is still live.
final _usesCapturedFixture = !Platform.environment
    .containsKey('NETPILOT_SCOPED_TRANSFER_F8_FIXTURE_DIR');
final _expectedFixtureFingerprint = _usesCapturedFixture
    ? capturedFixtureFingerprint
    : netPilotSchemaFingerprint;
final _folder =
    Platform.environment['NETPILOT_SCOPED_TRANSFER_F8_FIXTURE_DIR'] ??
        'android/app/src/test/resources/scoped_target_transfer_core_current';
// The final family is hierarchical; the explicitly selected early normal-only
// producer directory is flat. Neither form searches an older fixture family.
final _normalFolder =
    Directory('$_folder/normal').existsSync() ? '$_folder/normal' : _folder;
const _normalNames = [
  'baseline-1',
  'baseline-2',
  'baseline-3',
  'issued-original-trial',
  'issued-repeated-read',
  'same-source-refreshed-original-trial',
  'candidate-1',
  'candidate-2',
  'candidate-3',
  'comparison-actual-hot-actor',
];
const _negativeFamilies = {
  'source-busy': ['before', 'source-busy-unknown', 'source-recovered'],
  'source-loss': ['before', 'source-lost-historical'],
  'trial-refused': [
    'before',
    'actual-stopped-restored-baseline',
    'stopped-repeated-read'
  ],
  'own-timeout': [
    'before',
    'actual-stopped-restored-baseline',
    'stopped-repeated-read'
  ],
  'business-cancel': [
    'before',
    'actual-business-cancel-partial-not-completion'
  ],
  'actual-fallback': ['before', 'actual-original-failed-alternate-returned'],
  'inconsistent-requested-address': [
    'before',
    'inconsistent-actual-requested-address'
  ],
};

void _checkManifest(String directory, Iterable<String> names) {
  final proof = jsonDecode(
          File('$directory/source-and-fixture-proof.json').readAsStringSync())
      as Map<String, dynamic>;
  expect(proof['schema_fingerprint'], _expectedFixtureFingerprint);
  final hashes = proof['files_sha256'] as Map<String, dynamic>;
  for (final name in names) {
    for (final kind in ['request', 'response']) {
      final filename = '$name.$kind.pb';
      expect(
          sha256
              .convert(File('$directory/$filename').readAsBytesSync())
              .toString(),
          hashes[filename],
          reason: 'Unedited actual producer bytes: $filename');
    }
  }
}

(pb.RequestEnvelope, pb.ResponseEnvelope) _pair(String name) {
  final folder = _normalNames.contains(name) ? _normalFolder : _folder;
  final request = pb.RequestEnvelope.fromBuffer(
      File('$folder/$name.request.pb').readAsBytesSync());
  final response = pb.ResponseEnvelope.fromBuffer(
      File('$folder/$name.response.pb').readAsBytesSync());
  expect(request.protocolVersion, netPilotProtocolVersion);
  expect(response.protocolVersion, netPilotProtocolVersion);
  if (_usesCapturedFixture) {
    verifyCapturedFixture('scoped_target_transfer_core_current',
        _normalNames.contains(name) ? 'normal/$name' : name, request, response);
  }
  expect(request.schemaFingerprint, _expectedFixtureFingerprint);
  expect(response.schemaFingerprint, _expectedFixtureFingerprint);
  expect(response.requestId, request.requestId);
  expect(request.requestId, isNotEmpty);
  expect(request.hasMutationRef(), false);
  expect(request.hasExecute(), true);
  expect(request.execute.hasReadRuntimeEnhancementTargetCache(), true);
  expect(response.hasError(), false);
  expect(response.hasExecute(), true);
  expect(response.execute.hasReadRuntimeEnhancementTargetCache(), true);
  return (request, response);
}

Future<EnhancementTargetCachePage> _read(String name) async {
  final (request, response) = _pair(name);
  final original = request.execute.readRuntimeEnhancementTargetCache;
  expect(original.whichSelector(),
      pb.ReadRuntimeEnhancementTargetCacheRequest_Selector.first);
  final first = original.first;
  var calls = 0;
  final client = ControlV1EnhancementTargetCacheClient(
      (operation, command, result,
          {mutation = false,
          timeout,
          resumeHandle,
          profileContentLease,
          validateMutationResult}) async {
    calls++;
    expect(operation,
        common.Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE);
    expect(result, pb.ExecuteResponse_Result.readRuntimeEnhancementTargetCache);
    expect(command, request.execute);
    expect(mutation, false);
    expect(resumeHandle, isNull);
    return response.execute;
  },
      prepareHandle: (_, __) =>
          throw StateError('A read cannot prepare authority'),
      nowMs: () => response.completedUnixMs.toInt());
  final page = await client.read(first.profileId,
      target:
          first.hasTarget() ? enhancementCacheTargetView(first.target) : null,
      limit: first.pageSize);
  expect(calls, 1);
  expect(
      page.readUnixMs,
      response.execute.readRuntimeEnhancementTargetCache.snapshotUnixMs
          .toInt());
  expect(page.receivedUnixMs, response.completedUnixMs.toInt());
  expect(page.facts.isFrozen, true);
  return page;
}

Future<ScopedTargetTransferRecordView> _record(String name) async {
  final page = await _read(name);
  expect(page.facts.entries.length, 1);
  return ScopedTargetTransferRecordView(page.facts.entries.single);
}

void main() {
  setUpAll(loadProductTestFonts);
  test(
      'real scoped family is present and every captured PB matches producer SHA',
      () {
    // Missing resources are deliberately failures, never skipped or mocked.
    expect(Directory(_folder).existsSync(), true);
    _checkManifest(_normalFolder, _normalNames);
  });
  for (final name in _normalNames) {
    test('real public scoped read passes production strict decoder: $name',
        () async {
      final value = await _record(name);
      expect(value.facts.hasSource(), true);
      expect(value.source.hasPublication(), true);
      expect(value.source.originalAdapter, isNotEmpty);
      expect(value.source.networkContextId, isNotEmpty);
      expect(value.source.dnsContextId, isNotEmpty);
      expect(value.transfer!.historicalOnly, true);
      expect(value.facts.isFrozen, true);
      for (final path in value.facts.paths) {
        expect(path.identityKind, 'scoped_branch');
        expect(path.candidateIdentity, isNotEmpty);
        expect(path.candidateIdentity, isNot(path.path.name));
      }
      for (final adoption in value.transfer!.adoptions) {
        expect(adoption.selection.rankBasis, isNotEmpty);
        expect(
            adoption.selection.actualAttemptLane,
            isIn([
              'rank_selected',
              'ordered_prebusiness_fallback',
              'trial_candidate',
              'trial_restore_baseline'
            ]));
        expect(
            adoption.stage,
            isIn([
              'adapter_error',
              'adapter_return',
              'transport_opened',
              'transport_progress',
              'transport_closed'
            ]));
      }
    });
  }
  test('real original cohort grows to three without inventing native remaining',
      () async {
    for (var i = 1; i <= 3; i++) {
      final value = await _record('baseline-$i');
      final transfer = value.transfer!;
      expect(transfer.paths.single.sampleCount, i);
      expect(transfer.paths.single.trialSampleCount, 0);
      expect(transfer.paths.single.direction, 'proxy');
      expect(transfer.paths.single.consistentIdentity, true);
      expect(transfer.paths.single.adapterChain, isNotEmpty);
      expect(value.remaining, isNull);
      expect(value.active, isNull);
      expect(value.used, isNull);
      expect(transfer.state, i == 3 ? 'trial_issued' : 'collecting');
    }
  });
  test(
      'real repeated and same-source refresh preserve the original finite trial',
      () async {
    final original = await _record('issued-original-trial');
    final repeated = await _record('issued-repeated-read');
    final refreshed = await _record('same-source-refreshed-original-trial');
    final trial = original.transfer!.trial;
    expect(trial.identitySha256, isNot(trial.decisionTrialIdentitySha256));
    expect(trial.baselineIdentity, isNot(trial.candidateIdentity));
    expect(trial.maxNewConnections, 3);
    expect(trial.maxConcurrentConnections, 1);
    expect(trial.dialTimeoutMs, 1000);
    for (final value in [repeated, refreshed]) {
      expect(value.transfer!.trial, trial);
      expect(value.source.recordSha256, original.source.recordSha256);
      expect(value.source.scopeSha256, original.source.scopeSha256);
      expect(value.source.ruleFingerprint, original.source.ruleFingerprint);
      expect(value.source.networkContextId, original.source.networkContextId);
      expect(value.source.dnsContextId, original.source.dnsContextId);
      expect(value.remaining, isNull);
      expect(value.budgetRetired, isNull);
    }
  });
  test(
      'real candidate uses do not disguise the actor as the original Rank first',
      () async {
    for (var i = 1; i <= 3; i++) {
      final value = await _record('candidate-$i');
      final transfer = value.transfer!, trial = transfer.trial;
      final candidate = transfer.paths.singleWhere(
          (path) => path.candidateIdentity == trial.candidateIdentity);
      expect(candidate.sampleCount, i);
      expect(candidate.trialSampleCount, i);
      expect(value.used, i);
      expect(value.remaining, 3 - i);
      expect(value.active, 0);
      expect(value.budgetRetired, false);
      final actual = transfer.adoptions
          .where((a) => a.selection.actualAttemptLane == 'trial_candidate');
      expect(actual.length, i);
      for (final adoption in actual) {
        expect(adoption.candidateIdentity, trial.candidateIdentity);
        expect(adoption.selection.selectedCandidateIdentity,
            trial.baselineIdentity);
        expect(adoption.selection.trialIdentitySha256, trial.identitySha256);
        expect(adoption.selection.comparisonIdentitySha256, isEmpty);
      }
      expect(transfer.state, i == 3 ? 'comparison_ready' : 'trial_issued');
    }
  });
  test('real comparison readiness is not an actual comparison-use receipt',
      () async {
    final value = await _record('candidate-3');
    expect(value.transfer!.state, 'comparison_ready');
    expect(value.transfer!.comparisonIdentitySha256, isNotEmpty);
    expect(
        value.transfer!.adoptions
            .where((a) => a.selection.comparisonIdentitySha256.isNotEmpty),
        isEmpty);
    expect(value.remaining, 0);
    expect(value.transfer!.trial.maxNewConnections, 3);
  });
  test(
      'real hot actor links the qualified comparison without claiming HTTP/file',
      () async {
    final value = await _record('comparison-actual-hot-actor');
    final transfer = value.transfer!;
    final actual = transfer.adoptions.singleWhere((a) =>
        a.selection.comparisonIdentitySha256 ==
        transfer.comparisonIdentitySha256);
    expect(actual.selection.rankBasis, 'target_transfer_preferred');
    expect(actual.selection.actualAttemptLane, 'rank_selected');
    expect(
        actual.selection.selectedCandidateIdentity, actual.candidateIdentity);
    expect(actual.candidateIdentity, transfer.trial.candidateIdentity);
    expect(actual.adapterChain, isNotEmpty);
    expect(actual.uploadBytes, greaterThan(Int64.ZERO));
    expect(actual.downloadBytes, greaterThan(Int64.ZERO));
    expect(actual.stage, 'transport_closed');
    expect(value.sourceCurrent, true);
    expect(value.permissionCurrent, true);
    expect(value.receiptCurrent, true);
    expect(value.used, 3);
    expect(value.remaining, 0);
    expect(transfer.historicalOnly, true);
    expect(() => transfer.adoptions.clear(), throwsUnsupportedError);
  });
  test(
      'all real negative PB pairs match their producer and pass strict decoding',
      () async {
    for (final family in _negativeFamilies.entries) {
      _checkManifest('$_folder/${family.key}', family.value);
      for (final name in family.value) {
        final value = await _record('${family.key}/$name');
        expect(value.facts.hasSource(), true);
        expect(value.source.hasPublication(), true);
        expect(value.transfer!.historicalOnly, true);
      }
    }
  });
  test(
      'real busy source remains unknown and a pure reread cannot refill a trial',
      () async {
    final before = await _read('source-busy/before');
    final busy = await _record('source-busy/source-busy-unknown');
    final recovered = await _read('source-busy/source-recovered');
    final recoveredRecord =
        ScopedTargetTransferRecordView(recovered.facts.entries.single);
    expect(busy.sourceCurrent, isNull);
    expect(busy.budget, isNull);
    expect(busy.remaining, isNull);
    expect(busy.transfer!.historicalOnly, true);
    expect(recoveredRecord.sourceCurrent, true);
    expect(recoveredRecord.transfer!.trial,
        before.facts.entries.single.transfer.trial);
    expect(recovered.facts.cacheRevision, before.facts.cacheRevision);
  });
  test(
      'real source loss preserves history, not an invented current zero budget',
      () async {
    final before = await _record('source-loss/before');
    final lost = await _record('source-loss/source-lost-historical');
    expect(lost.sourceCurrent, false);
    expect(lost.transfer!.historicalOnly, true);
    expect(lost.transfer!.trial, before.transfer!.trial);
    expect(lost.budget, isNull);
    expect(lost.remaining, isNull);
    expect(lost.budgetRetired, isNull);
  });
  for (final scenario in ['trial-refused', 'own-timeout']) {
    test('real $scenario stops the same trial and records baseline restoration',
        () async {
      final before = await _record('$scenario/before');
      final page = await _read('$scenario/actual-stopped-restored-baseline');
      final stopped = ScopedTargetTransferRecordView(page.facts.entries.single);
      final repeated = await _read('$scenario/stopped-repeated-read');
      expect(stopped.transfer!.hasWithdrawal(), true);
      expect(stopped.transfer!.trial, before.transfer!.trial);
      expect(stopped.used, 1);
      expect(stopped.active, 0);
      expect(stopped.remaining, 0);
      expect(stopped.budgetRetired, true);
      final restored = stopped.transfer!.adoptions.where(
          (a) => a.selection.actualAttemptLane == 'trial_restore_baseline');
      expect(restored, isNotEmpty);
      for (final adoption in restored) {
        expect(adoption.candidateIdentity,
            stopped.transfer!.trial.baselineIdentity);
        expect(adoption.selection.comparisonIdentitySha256, isEmpty);
      }
      if (scenario == 'trial-refused') {
        expect(stopped.transfer!.withdrawal.reasonCode, 'connection_refused');
      } else {
        expect(stopped.transfer!.withdrawal.reasonCode, 'dial_timeout');
      }
      // A budget timeout stops only the trial, not target health, but must
      // retain its genuine attempted actor and original read-only receipt.
      final failed = stopped.transfer!.adoptions.singleWhere(
          (a) => a.attemptId == stopped.transfer!.withdrawal.attemptId);
      expect(failed.stage, 'adapter_error');
      expect(failed.selection.actualAttemptLane, 'trial_candidate');
      expect(
          failed.candidateIdentity, stopped.transfer!.trial.candidateIdentity);
      expect(failed.selection.selectedCandidateIdentity,
          stopped.transfer!.trial.baselineIdentity);
      expect(failed.selection.trialIdentitySha256,
          stopped.transfer!.trial.identitySha256);
      // Diagnostic trace cross-check only: JSON is never fed back into a
      // client command, permission, native Current or a reconstructed actor.
      final trace = jsonDecode(
          File('$_folder/$scenario/actual-native-outcome-trace.json')
              .readAsStringSync()) as List<dynamic>;
      final actual = trace.cast<Map<String, dynamic>>().singleWhere((a) =>
          a['kind'] == 'adapter_error' && a['attempt_id'] == failed.attemptId);
      expect(actual['error_kind'], stopped.transfer!.withdrawal.reasonCode);
      expect(actual['actual_candidate_identity'], failed.candidateIdentity);
      final selection = actual['selection'] as Map<String, dynamic>;
      expect(selection['RankBasis'], failed.selection.rankBasis);
      expect(
          selection['ActualAttemptLane'], failed.selection.actualAttemptLane);
      expect(selection['SelectedCandidateIdentity'],
          failed.selection.selectedCandidateIdentity);
      expect(selection['TrialIdentitySHA256'],
          failed.selection.trialIdentitySha256);
      final proof = jsonDecode(
          File('$_folder/$scenario/source-and-fixture-proof.json')
              .readAsStringSync()) as Map<String, dynamic>;
      expect(
          sha256
              .convert(
                  File('$_folder/$scenario/actual-native-outcome-trace.json')
                      .readAsBytesSync())
              .toString(),
          (proof['files_sha256']
              as Map<String, dynamic>)['actual-native-outcome-trace.json']);
      expect(repeated.facts.cacheRevision, page.facts.cacheRevision);
      expect(repeated.facts.snapshotId, isNot(page.facts.snapshotId));
      expect(repeated.facts.readRevision, isNot(page.facts.readRevision));
      final repeatedRecord =
          ScopedTargetTransferRecordView(repeated.facts.entries.single);
      expect(repeatedRecord.transfer!.trial, stopped.transfer!.trial);
      expect(repeatedRecord.remaining, 0);
      expect(repeatedRecord.used, 1);
    });
  }
  test('real application cancellation is partial transport, not target failure',
      () async {
    final before = await _record('business-cancel/before');
    final cancelled = await _record(
        'business-cancel/actual-business-cancel-partial-not-completion');
    expect(cancelled.transfer!.hasWithdrawal(), false);
    expect(cancelled.transfer!.historicalOnly, true);
    expect(cancelled.transfer!.trial, before.transfer!.trial);
    expect(cancelled.used, 1);
    expect(cancelled.active, 0);
    expect(cancelled.remaining, 2);
    expect(cancelled.budgetRetired, false);
    final actual = cancelled.transfer!.adoptions
        .where((a) => a.selection.actualAttemptLane == 'trial_candidate');
    expect(actual, isNotEmpty);
    expect(actual.every((a) => a.selection.comparisonIdentitySha256.isEmpty),
        true);
    expect(actual.every((a) => a.stage != 'http_success'), true);
  });
  test('real fallback actor does not borrow Rank-first comparison adoption',
      () async {
    final value = await _record(
        'actual-fallback/actual-original-failed-alternate-returned');
    final actual = value.transfer!.adoptions.where(
        (a) => a.selection.actualAttemptLane == 'ordered_prebusiness_fallback');
    expect(actual, isNotEmpty);
    for (final adoption in actual) {
      expect(adoption.candidateIdentity,
          isNot(adoption.selection.selectedCandidateIdentity));
      expect(adoption.selection.comparisonIdentitySha256, isEmpty);
      expect(adoption.adapterChain, isNotEmpty);
    }
  });
  test(
      'real mixed requested addresses retain counts but do not name the first origin',
      () async {
    final value = await _record(
        'inconsistent-requested-address/inconsistent-actual-requested-address');
    final paths = [...value.transfer!.paths, ...value.transfer!.reviewPaths]
        .where((p) => !p.consistentIdentity);
    expect(paths, isNotEmpty);
    for (final path in paths) {
      expect(path.sampleCount, greaterThan(0));
      expect(path.candidateIdentity, isNotEmpty);
      expect(path.adapterChain, isEmpty);
      expect(path.requestedAddress, isEmpty);
      expect(path.destinationIsFakeIp, false);
    }
  });
  for (final language in AppLanguage.values) {
    testWidgets(
        'real own-budget stop ${language.name} does not claim target failure',
        (tester) async {
      final page = await _read('own-timeout/actual-stopped-restored-baseline');
      final value = ScopedTargetTransferRecordView(page.facts.entries.single);
      tester.view.physicalSize = const Size(393, 873);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: Scaffold(
                  body: SingleChildScrollView(
                      child: ScopedTargetResultPanel(
                          record: value,
                          readUnixMs: page.readUnixMs,
                          nowUnixMs: page.readUnixMs))))));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(
          find.text(language == AppLanguage.zh
              ? '这次尝试未取得连接'
              : 'This attempt did not obtain a connection'),
          findsOneWidget);
      expect(
          find.textContaining(
              language == AppLanguage.zh ? '本轮建连预算耗尽' : 'exhausted its budget'),
          findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '最近读取的剩余额度: 0'
              : 'Remaining allowance at last read: 0'),
          findsOneWidget);
      expect(
          find.textContaining(
              language == AppLanguage.zh ? '目标不可达' : 'target unreachable'),
          findsNothing);
      expect(
          find.textContaining(
              language == AppLanguage.zh ? '下载失败' : 'download failed'),
          findsNothing);
    });
    testWidgets(
        'real scoped result ${language.name} keeps application success unknown',
        (tester) async {
      final page = await _read('comparison-actual-hot-actor');
      final value = ScopedTargetTransferRecordView(page.facts.entries.single);
      tester.view.physicalSize = const Size(393, 873);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: Scaffold(
                  body: SingleChildScrollView(
                      child: ScopedTargetResultPanel(
                          record: value,
                          readUnixMs: page.readUnixMs,
                          summarizeConfirmedOutcome: true,
                          nowUnixMs: page.readUnixMs))))));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(
          find.text(language == AppLanguage.zh
              ? '已按传输表现选路'
              : 'Route selected using transfer evidence'),
          findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '仍不代表应用成功'
              : 'application success remains unconfirmed'),
          findsOneWidget);
      final remaining = find.textContaining(language == AppLanguage.zh
          ? '最近读取的剩余额度: 0'
          : 'Remaining allowance at last read: 0');
      expect(remaining, findsNothing);
      final details =
          find.byKey(ValueKey('scoped-transfer-details:${value.facts.id}'));
      await tester.ensureVisible(details);
      await tester.pumpAndSettle();
      await tester.tap(details);
      await tester.pumpAndSettle();
      expect(remaining, findsOneWidget);
      expect(find.text(value.transfer!.trial.candidateIdentity), findsNothing);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '文件完成或日常提速'
              : 'file completion or everyday speed improvement'),
          findsOneWidget);
    });
  }
}
