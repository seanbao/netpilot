import 'dart:async';
import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_verification_page.dart';
import 'package:netpilot/activity/temporary_target_route_review_page.dart';
import 'package:netpilot/activity/verification_path_result.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/control_v1_target_verification.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/target_verification_models.dart';
import 'package:netpilot/bridge/temporary_target_route_models.dart';

import 'support/scoped_temporary_target_fixtures.dart';
import 'support/target_evidence_fixtures.dart';
import 'temporary_target_operation_coordinator_test.dart'
    show TemporaryIntentStore;

// Scripted App behavior uses the current Core source projection, with explicit
// DNS source markers for a point-in-time context. This port provides no native
// actors, probe authorization, Android evidence or real application completion.
class ComparisonRoutes implements TemporaryTargetRouteClientPort {
  ComparisonRoutes() {
    template = source.template.deepCopy();
    template.scoped.networkContextId = 'dns-network-v1:3:7';
    template.scoped.dnsContextId = 'dns-network-v1:3:7:dns:2';
  }
  final source = ScopedTemporaryRoutes();
  late final pb.PreviewRuntimeTemporaryTargetRouteResponse template;
  final requests = <pb.PreviewRuntimeTemporaryTargetRouteRequest>[];
  String admittedComparison = '';
  int? reviewAt;
  Completer<void>? previewGate;
  VoidCallback? beforePreview;
  int get now => source.now;
  String get selected => template.scoped.candidates.last.candidateReference;
  pb.RuntimeTemporaryTargetScopedCandidate get alternative =>
      template.scoped.candidates.last;
  @override
  Future<TemporaryTargetRoutesView> readTarget(
      String profileId, TargetIdentityView target) async {
    final value = await source.readTarget(profileId, target);
    if (reviewAt == null) return value;
    final facts = value.facts.deepCopy()..observedAtUnixMs = Int64(reviewAt!);
    if (facts.hasEmptySlotExecutionStatus()) {
      facts.emptySlotExecutionStatus.observedAtUnixMs = Int64(reviewAt!);
    }
    return TemporaryTargetRoutesView(value.selector, facts);
  }

  @override
  Future<TemporaryTargetRoutesView> readRecord(
          String profileId, String recordId) =>
      source.readRecord(profileId, recordId);
  @override
  Future<TemporaryTargetRoutesView> readProfile(String profileId) =>
      throw UnimplementedError();
  @override
  Future<TemporaryTargetPreviewView> preview(
      pb.PreviewRuntimeTemporaryTargetRouteRequest request) async {
    requests.add(request.deepCopy()..freeze());
    await previewGate?.future;
    beforePreview?.call();
    final result = template.deepCopy()
      ..durationSeconds = request.durationSeconds;
    if (request.selectedCandidateReference.isEmpty) {
      result.scoped.clearSelectedCandidate();
      result.clearPreviewId();
      result.clearPreviewSha256();
      result.clearPreviewValidUntilUnixMs();
    } else {
      expect(request.selectedCandidateReference, selected);
    }
    if (request.comparisonReference.isNotEmpty) {
      if (request.comparisonReference != admittedComparison) {
        throw StateError('foreign comparison');
      }
      result.scoped.verifiedAddresses.add(
          pb.RuntimeTemporaryTargetVerifiedAddress(
              address: result.scoped.observation.destinationIp,
              verificationIdentitySha256: 'sha256:${'c' * 64}',
              verifiedAtUnixMs: Int64(now),
              validUntilUnixMs: Int64(now + 120000)));
      if (reviewAt case final issued?) {
        // Scripted current preparation after reading a completed result. The
        // original observation/DNS timestamps are deliberately not moved.
        result.scoped
          ..issuedAtUnixMs = Int64(issued)
          ..validUntilUnixMs = Int64(issued + 30000);
        result.scoped.grant
          ..issuedAtUnixMs = Int64(issued)
          ..validUntilUnixMs = Int64(issued + 30000);
        result.previewValidUntilUnixMs = Int64(issued + 30000);
      }
    }
    return TemporaryTargetPreviewView(request, result);
  }
}

class ComparisonHost {
  ComparisonHost() {
    grants = ScopedTemporaryGrants(routes.source);
    clock = routes.now;
    operations = TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: client,
        enhancementGrantClient: grants);
  }
  final routes = ComparisonRoutes();
  final store = TemporaryIntentStore();
  late final ScopedTemporaryGrants grants;
  late final TargetOperationCoordinator operations;
  final calls = <pb.VerifyRuntimeTargetRequest>[];
  late int clock;
  bool current = true, dropReply = false, plainSnapshotAvailable = false;
  int authorizationOpens = 0;
  final authority = ChangeNotifier();
  pb.RuntimeTargetVerificationBegin? original;
  late final client =
      ControlV1TargetVerificationClient(execute, nowMs: () => clock);
  pb.VerifyRuntimeTargetResponse? replyOverride;
  pb.VerifyRuntimeTargetResponse contextResponse() =>
      pb.VerifyRuntimeTargetResponse(
          profileId: routes.source.profile.id,
          disposition: 'ready',
          reasonCode: 'source_current',
          manualScope: 'manual_target_no_app_identity',
          context: pb.RuntimeTargetVerificationContext(
              profileId: routes.source.profile.id,
              routeSnapshotSha256:
                  plainSnapshotAvailable ? targetFixtureHash : '',
              routeSnapshotGeneration:
                  plainSnapshotAvailable ? Int64.ONE : Int64.ZERO,
              source: pb.RuntimeDNSCaptureSource(
                  captureId: 'b' * 32,
                  ownerEpoch: routes.template.scoped.publication.ownerEpoch,
                  artifactSha256:
                      routes.template.scoped.publication.artifactSha256,
                  androidNetworkGeneration: Int64(3),
                  networkGeneration: Int64(7),
                  dnsEpoch: Int64(2),
                  networkContextId: routes.template.scoped.networkContextId,
                  dnsContextId: routes.template.scoped.dnsContextId),
              validUntilUnixMs: routes.template.scoped.validUntilUnixMs));
  pb.VerifyRuntimeTargetResponse completed(
      pb.RuntimeTargetVerificationBegin begin) {
    if (!TargetVerificationCommandView(begin).isScoped) {
      return pb.VerifyRuntimeTargetResponse(
          ticket: begin.ticket,
          profileId: begin.profileId,
          target: begin.target,
          manualScope: 'manual_target_no_app_identity',
          disposition: 'completed',
          reasonCode: 'checks_finished',
          originalAdapter: 'DIRECT',
          fixedDestinationIp: begin.fixedDestinationIp,
          planIdentitySha256: targetFixtureHash,
          startedUnixNs: Int64(clock) * Int64(1000000),
          endedUnixNs: Int64(clock + 1) * Int64(1000000),
          results: [
            pb.RuntimeTargetVerificationResult(
                path: 'DIRECT',
                actualAdapter: 'DIRECT',
                actualChain: ['DIRECT'],
                target: begin.target,
                contextValid: true,
                certificateSha256: 'f' * 64,
                layers: [
                  pb.RuntimeTargetVerificationLayer(
                      name: 'adapter', outcome: 'returned_connection'),
                  pb.RuntimeTargetVerificationLayer(
                      name: 'tls', outcome: 'verified')
                ])
          ]);
    }
    final scoped = routes.template.scoped;
    final selected = routes.alternative;
    return pb.VerifyRuntimeTargetResponse(
        ticket: begin.ticket,
        profileId: begin.profileId,
        target: begin.target,
        manualScope: 'manual_target_observed_native_context',
        disposition: 'completed',
        reasonCode: 'checks_finished',
        fixedDestinationIp: scoped.observation.destinationIp,
        originalAdapter: scoped.originalAdapter,
        startedUnixNs: Int64(clock) * Int64(1000000),
        endedUnixNs: Int64(clock + 1) * Int64(1000000),
        comparisonIdentitySha256: 'sha256:${'c' * 64}',
        results: [
          pb.RuntimeTargetVerificationResult(
              path: scoped.originalCandidateReference,
              actualAdapter: scoped.originalAdapter,
              target: begin.target,
              contextValid: true,
              layers: [
                pb.RuntimeTargetVerificationLayer(
                    name: 'adapter',
                    outcome: 'failed',
                    failure: 'transport_failed')
              ]),
          pb.RuntimeTargetVerificationResult(
              path: selected.candidateReference,
              actualAdapter: selected.rootName,
              actualChain: selected.adapterChain.reversed,
              elapsedMs: Int64(120),
              readBytes: 1024,
              target: begin.target,
              contextValid: true,
              certificateSha256: 'f' * 64,
              layers: [
                pb.RuntimeTargetVerificationLayer(
                    name: 'adapter', outcome: 'returned_connection'),
                pb.RuntimeTargetVerificationLayer(
                    name: 'tls', outcome: 'verified')
              ])
        ]);
  }

  Future<pb.ExecuteResponse> execute(common.Operation op,
      pb.ExecuteRequest request, pb.ExecuteResponse_Result result,
      {bool mutation = false,
      Duration? timeout,
      NetPilotMutationHandle? resumeHandle,
      ProfileContentLeaseView? profileContentLease,
      void Function(pb.ExecuteResponse)? validateMutationResult}) async {
    expect(op, common.Operation.OPERATION_VERIFY_RUNTIME_TARGET);
    expect(mutation, isFalse);
    final v = request.verifyRuntimeTarget;
    calls.add(v.deepCopy()..freeze());
    if (v.hasContext()) {
      return pb.ExecuteResponse(
          verifyRuntimeTarget: replyOverride ?? contextResponse());
    }
    if (v.hasBegin()) {
      expect(store.value.intent?.verificationCommand.encoded,
          TargetVerificationCommandView(v.begin).encoded);
      original = v.begin.deepCopy()..freeze();
      if (TargetVerificationCommandView(v.begin).isScoped) {
        routes.admittedComparison = v.begin.ticket.verificationId;
      }
      if (dropReply) {
        throw StateError('lost Begin reply');
      }
    }
    if (v.hasCancel()) {
      return pb.ExecuteResponse(
          verifyRuntimeTarget: completed(original!)
            ..disposition = 'cancelled'
            ..reasonCode = 'cancelled'
            ..clearComparisonIdentitySha256());
    }
    final out = replyOverride ?? completed(original!);
    return pb.ExecuteResponse(verifyRuntimeTarget: out);
  }

  Future<TemporaryTargetPreviewView> choices() async =>
      routes.preview(pb.PreviewRuntimeTemporaryTargetRouteRequest(
          profileId: routes.source.profile.id,
          expectedConfigurationRevision: routes.source.configuration,
          expectedSlotRevision: routes.source.slot,
          scoped: routes.source.reference,
          durationSeconds: 900));
  Future<TargetVerificationCommandView> command() async => client.prepareScoped(
      context: await client.context(routes.source.profile.id),
      choices: await choices(),
      selectedCandidateReference: routes.selected,
      verificationId: 'tv1:scoped-ui-comparison');
  void dispose() {
    operations.dispose();
    authority.dispose();
  }

  Widget app() => AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: TargetDetailsPage(
              client:
                  TargetEvidenceFixtureClient(profile: routes.source.profile)
                    ..firstDetails = targetFixturePage(
                        profile: routes.source.profile,
                        selected: routes.source.target,
                        revision: routes.source.configuration,
                        details: true,
                        found: false,
                        items: []),
              profile: routes.source.profile,
              target: routes.source.target,
              targetOperations: operations,
              verificationClient: client,
              temporaryClient: routes,
              loadTemporaryAuthoritySource: grants.loadSource,
              reviewedConfigurationRevision: routes.source.configuration,
              nowUnixMs: clock,
              isCurrentOwner: () => current,
              authority: authority,
              connectionControlsBuilder: (_,
                      {required bool localOperationInProgress,
                      required bool compact}) =>
                  const SizedBox(height: 20),
              onOpenDiagnostics: () {},
              onOpenEnhancementGrant: (_) => authorizationOpens++,
              onChanged: (_) {})));
}

void main() {
  test(
      'review proof keeps historical DNS and rejects missing or late verification and oversized new leases',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    final original = host.routes.template.scoped.deepCopy();
    host.routes.admittedComparison = 'tv1:completed-owned-review';
    host.routes.reviewAt = original.observationValidUntilUnixMs.toInt() + 1000;
    final request = pb.PreviewRuntimeTemporaryTargetRouteRequest(
        profileId: host.routes.source.profile.id,
        expectedConfigurationRevision: host.routes.source.configuration,
        expectedSlotRevision: host.routes.source.slot,
        comparisonReference: host.routes.admittedComparison,
        selectedCandidateReference: host.routes.selected,
        durationSeconds: 300);
    final actual = await host.routes.preview(request);
    expect(
        actual.scopedContext.dnsValidUntilUnixMs, original.dnsValidUntilUnixMs);
    expect(actual.scopedContext.observationValidUntilUnixMs,
        original.observationValidUntilUnixMs);
    expect(actual.canApplyAt(host.routes.reviewAt!), true);
    for (final change
        in <void Function(pb.RuntimeTemporaryTargetScopedContext)>[
      (v) => v.verifiedAddresses.clear(),
      (v) => v.verifiedAddresses.single.verifiedAtUnixMs =
          v.observationValidUntilUnixMs,
      (v) => v.verifiedAddresses.single.validUntilUnixMs =
          v.verifiedAddresses.single.verifiedAtUnixMs + Int64(120001),
      (v) => v.validUntilUnixMs = v.issuedAtUnixMs + Int64(30001),
      (v) => v.grant.validUntilUnixMs = v.validUntilUnixMs - Int64.ONE,
      (v) => v.verifiedAddresses.single.address = '8.8.4.4',
    ]) {
      final changed = actual.facts.deepCopy();
      change(changed.scoped);
      expect(() => TemporaryTargetPreviewView(request, changed),
          throwsFormatException);
    }
    final unsigned = request.deepCopy()..clearComparisonReference();
    expect(() => TemporaryTargetPreviewView(unsigned, actual.facts),
        throwsFormatException);
  });
  test(
      'current scoped source freezes both opaque references without snapshot or global path authority',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    final command = await host.command();
    expect(command.isScoped, true);
    expect(command.facts.scopedCaptureReference,
        host.routes.template.scoped.captureReference);
    expect(
        command.facts.scopedSelectedCandidateReference, host.routes.selected);
    expect(command.facts.ticket.routeSnapshotSha256, isEmpty);
    expect(command.facts.ticket.routeSnapshotGeneration, Int64.ZERO);
    expect(command.candidateTags, isEmpty);
    expect(command.facts.useRulePaths, false);
    expect(command.facts.fixedDestinationIp, isEmpty);
    expect(host.calls.every((c) => c.hasContext()), true);
    final pending = PendingTargetOperationView.verification(
        command: command, createdUnixMs: host.clock);
    final restored = PendingTargetOperationView(
        pb.TargetOperationIntent.fromBuffer(pending.facts.writeToBuffer()));
    expect(restored.verificationCommand.encoded, command.encoded);
    for (final change in <void Function(pb.RuntimeTargetVerificationBegin)>[
      (b) => b.clearScopedCaptureReference(),
      (b) => b.clearScopedSelectedCandidateReference(),
      (b) => b.ticket.routeSnapshotSha256 = targetFixtureHash,
      (b) => b.ticket.routeSnapshotGeneration = Int64.ONE,
      (b) => b.candidateTags.add('DIRECT'),
      (b) => b.useRulePaths = true,
      (b) => b.fixedDestinationIp = '8.8.8.8',
    ]) {
      final invalid = command.facts.deepCopy();
      change(invalid);
      expect(() => host.client.query(TargetVerificationCommandView(invalid)),
          throwsFormatException);
      expect(
          () => PendingTargetOperationView.verification(
              command: TargetVerificationCommandView(invalid),
              createdUnixMs: host.clock),
          throwsFormatException);
    }
  });

  test(
      'fresh context cannot relabel source, choose original/foreign branch, or renew original TTL',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    final context = await host.client.context(host.routes.source.profile.id);
    final choices = await host.choices();
    for (final ref in [
      choices.scopedContext.originalCandidateReference,
      'foreign'
    ]) {
      expect(
          () => host.client.prepareScoped(
              context: context,
              choices: choices,
              selectedCandidateReference: ref,
              verificationId: 'test'),
          throwsFormatException);
    }
    final changed = context.facts.deepCopy()
      ..context.source.ownerEpoch = 'rm1:${'d' * 32}:1';
    expect(
        () => host.client.prepareScoped(
            context: TargetVerificationContextView(changed),
            choices: choices,
            selectedCandidateReference: host.routes.selected,
            verificationId: 'test'),
        throwsFormatException);
    host.clock = choices.scopedContext.validUntilUnixMs.toInt() - 99;
    expect(
        () => host.client.prepareScoped(
            context: context,
            choices: choices,
            selectedCandidateReference: host.routes.selected,
            verificationId: 'test'),
        throwsFormatException);
    expect(host.calls.every((r) => r.hasContext()), true);
  });

  test(
      'point context accepts absent or complete snapshots but rejects partial snapshot pairs',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    final absent = host.contextResponse();
    host.replyOverride = absent;
    expect(
        (await host.client.context(host.routes.source.profile.id)).ready, true);
    final paired = absent.deepCopy();
    paired.context.routeSnapshotSha256 = targetFixtureHash;
    paired.context.routeSnapshotGeneration = Int64.ONE;
    host.replyOverride = paired;
    expect(
        (await host.client.context(host.routes.source.profile.id)).ready, true);
    for (final partial in [
      absent.deepCopy()..context.routeSnapshotSha256 = targetFixtureHash,
      absent.deepCopy()..context.routeSnapshotGeneration = Int64.ONE,
    ]) {
      host.replyOverride = partial;
      await expectLater(host.client.context(host.routes.source.profile.id),
          throwsFormatException);
    }
    expect(host.calls.every((r) => r.hasContext()), true);
  });

  test(
      'opaque results preserve real root and leaf-first chain; content is not the authority key',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    final command = await host.command();
    host.original = command.facts;
    final good = host.completed(command.facts);
    expect((await host.client.query(command)).results.last.actualAdapter,
        host.routes.alternative.rootName);
    for (final change in <void Function(pb.VerifyRuntimeTargetResponse)>[
      (r) => r.manualScope = 'manual_target_no_app_identity',
      (r) => r.results.last.path = 'DIRECT',
      (r) => r.results.last.actualChain.clear(),
      (r) => r.results.first.actualChain.add('invented-connection'),
      (r) => r.results.last.contextValid = false,
      (r) => r.fixedDestinationIp = '',
      (r) => r.dnsExchanges = 1,
      (r) => r.results.last.layers.last.outcome = 'unknown',
    ]) {
      final invalid = good.deepCopy();
      change(invalid);
      host.replyOverride = invalid;
      await expectLater(host.client.query(command), throwsFormatException);
    }
  });

  test(
      'pre-admission rejection, cancellation, missing and unknown retain honest scope and no invented IP',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    final command = await host.command();
    host.original = command.facts;
    for (final disposition in [
      'rejected',
      'cancelled',
      'not_found',
      'unknown'
    ]) {
      final cancelled = disposition == 'cancelled';
      final receipt = pb.VerifyRuntimeTargetResponse(
          ticket: command.facts.ticket,
          profileId: disposition == 'rejected' ? command.profileId : '',
          target: disposition == 'rejected' ? command.facts.target : null,
          manualScope: 'manual_target_no_app_identity',
          disposition: disposition,
          reasonCode:
              cancelled ? 'cancelled_before_admission' : 'source_revoked',
          startedUnixNs: cancelled ? Int64(host.clock) * Int64(1000000) : null,
          endedUnixNs: cancelled ? Int64(host.clock) * Int64(1000000) : null);
      host.replyOverride = receipt;
      expect(
          (await host.client.query(command)).facts.fixedDestinationIp, isEmpty);
      if (disposition == 'unknown') {
        host.replyOverride = receipt.deepCopy()
          ..profileId = command.profileId
          ..target = command.facts.target;
        expect((await host.client.query(command)).outcomeUnknown, true);
      }
      for (final change in <void Function(pb.VerifyRuntimeTargetResponse)>[
        (r) => r.fixedDestinationIp = '8.8.8.8',
        (r) => r.comparisonIdentitySha256 = targetFixtureHash,
        (r) => r.nativeCallsPending = true,
      ]) {
        final invalid = receipt.deepCopy();
        change(invalid);
        host.replyOverride = invalid;
        await expectLater(host.client.query(command), throwsFormatException);
      }
    }
  });

  test(
      'scoped HTTP requires exact frozen GET content contract and completed body',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    final command = host.client.prepareScoped(
        context: await host.client.context(host.routes.source.profile.id),
        choices: await host.choices(),
        selectedCandidateReference: host.routes.selected,
        verificationId: 'tv1:scoped-http',
        httpContract: TargetVerificationHTTPContractView(
            path: '/health',
            statusCode: 200,
            bodySha256: 'd' * 64,
            bodyLimit: 128));
    host.original = command.facts;
    final target = command.facts.target, contract = command.facts.httpContract;
    final id = sha256
        .convert(utf8.encode(jsonEncode({
          'Target': {
            'kind': target.kind,
            'value': target.value,
            'port': target.port,
            'protocol': target.protocol,
            'family': target.family
          },
          'Method': 'GET',
          'Contract': {
            'id': '',
            'path': contract.path,
            'status_code': contract.statusCode,
            'body_sha256': contract.bodySha256,
            'body_limit': contract.bodyLimit
          }
        })))
        .toString();
    final good = host.completed(command.facts);
    final selected = good.results.last;
    selected.layers.add(
        pb.RuntimeTargetVerificationLayer(name: 'http', outcome: 'verified'));
    selected.httpContractId = id;
    selected.httpStatus = 200;
    selected.bodySha256 = contract.bodySha256;
    selected.bodyBytes = 64;
    selected.bodyComplete = true;
    host.replyOverride = good;
    expect((await host.client.query(command)).results.last.bodyComplete, true);
    for (final change in <void Function(pb.RuntimeTargetVerificationResult)>[
      (r) => r.clearHttpContractId(),
      (r) => r.bodyComplete = false,
      (r) => r.bodySha256 = 'f' * 64,
      (r) => r.httpStatus = 201,
      (r) => r.bodyBytes = 129,
      (r) => r.layers[1].outcome = 'unknown',
    ]) {
      final invalid = good.deepCopy();
      change(invalid.results.last);
      host.replyOverride = invalid;
      await expectLater(host.client.query(command), throwsFormatException);
    }
  });

  test(
      'lost scoped Begin reply persists binary before first Execute and restored coordinator only queries',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    final command = await host.command();
    host.dropReply = true;
    await expectLater(
        host.client.begin(command,
            persistBeforeBegin: (c) => host.operations
                .persistVerificationBeforeBegin(c,
                    profileDisplayName: 'Current source')),
        throwsStateError);
    final before = host.calls.length;
    final restored = TargetOperationCoordinator(
        store: host.store, clearClient: null, verificationClient: host.client);
    addTearDown(restored.dispose);
    await restored.refresh();
    expect(
        host.calls
            .skip(before)
            .every((r) => r.hasQuery() && r.query == command.facts.ticket),
        true);
    expect(host.calls.where((r) => r.hasBegin()), hasLength(1));
    expect(restored.pending!.verificationCommand.encoded, command.encoded);
    expect(restored.queryError, isNull);
  });

  test('failed durable scoped persistence cannot reach first Begin Execute',
      () async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    final command = await host.command();
    await expectLater(
        host.client.begin(command,
            persistBeforeBegin: (_) async =>
                throw StateError('durable store unavailable')),
        throwsA(isA<TargetVerificationNotSentException>()
            .having((e) => e.cause, 'cause', isA<StateError>())));
    expect(host.calls.every((r) => r.hasContext()), true);
    expect(host.original, isNull);
  });

  testWidgets(
      'restored scoped page queries original bytes without acquiring or renewing source choices',
      (tester) async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    final command = await host.command();
    host.original = command.facts;
    await host.operations.persistVerificationBeforeBegin(command,
        profileDisplayName: 'Current source');
    final before = host.calls.length, previews = host.routes.requests.length;
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: TargetVerificationPage.historical(
                client: host.client,
                profileID: command.profileId,
                profileDisplayName: 'Saved source',
                targetOperations: host.operations,
                initialCommand: command,
                connectionControlsBuilder: (_,
                        {required bool localOperationInProgress,
                        required bool compact}) =>
                    const SizedBox.shrink()))));
    await tester.pumpAndSettle();
    expect(
        host.calls
            .skip(before)
            .every((r) => r.hasQuery() && r.query == command.facts.ticket),
        true);
    expect(host.calls.skip(before), isNotEmpty);
    expect(host.routes.requests.length, previews);
    expect(host.grants.choicesCalls, 0);
    expect(find.byKey(const Key('verification-compare-paths')), findsNothing);
    expect(
        find.byKey(const Key('verification-use-current-rules')), findsNothing);
    expect(host.calls.where((r) => r.hasBegin()), isEmpty);
    expect(
        host.store.value.intent!.verificationCommand.encoded, command.encoded);
    expect(find.text('Certificate identity verified'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'restored scoped command with comparison capability cannot switch mode or repeat Begin',
      (tester) async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    final command = await host.command();
    host.original = command.facts;
    await host.operations.persistVerificationBeforeBegin(command,
        profileDisplayName: 'Saved scoped check');
    host.replyOverride = host.completed(command.facts)
      ..disposition = 'running'
      ..reasonCode = 'admitted'
      ..clearComparisonIdentitySha256()
      ..clearEndedUnixNs();
    final before = host.calls.length;
    final previews = host.routes.requests.length;
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: TargetVerificationPage(
                client: host.client,
                profile: host.routes.source.profile,
                initialTarget: host.routes.source.target,
                initialCommand: command,
                targetOperations: host.operations,
                allowComparisonReview: true,
                temporaryClient: host.routes,
                loadTemporaryAuthoritySource: host.grants.loadSource,
                reviewedConfigurationRevision: host.routes.source.configuration,
                nowMs: () => host.clock,
                isCurrentOwner: () => true,
                connectionControlsBuilder: (_,
                        {required bool localOperationInProgress,
                        required bool compact}) =>
                    const SizedBox.shrink()))));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('verification-compare-paths')), findsNothing);
    expect(
        find.byKey(const Key('verification-use-current-rules')), findsNothing);
    expect(host.routes.requests.length, previews);
    expect(host.grants.choicesCalls, 0);
    expect(host.calls.skip(before), isNotEmpty);
    expect(
        host.calls
            .skip(before)
            .every((r) => r.hasQuery() && r.query == command.facts.ticket),
        true);
    await tester.tap(find.byKey(const Key('verification-cancel')));
    await tester.pumpAndSettle();
    expect(host.calls.where((r) => r.hasBegin()), isEmpty);
    expect(host.calls.where((r) => r.hasCancel()).single.cancel,
        command.facts.ticket);
    expect(
        host.store.value.intent!.verificationCommand.encoded, command.encoded);
    expect(host.operations.verificationReceipt!.disposition, 'cancelled');
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('leaving an unsubmitted comparison rejects a late candidate read',
      (tester) async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    host.routes.previewGate = Completer<void>();
    await tester.pumpWidget(host.app());
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('target-details-verify')));
    await tester.pumpAndSettle();
    final compare = find.byKey(const Key('verification-compare-paths'));
    await tester.ensureVisible(compare);
    await tester.tap(compare);
    await tester.pumpAndSettle();
    expect(host.routes.requests, hasLength(1));
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('verification-start')))
            .onPressed,
        isNull);
    final ordinary = find.byKey(const Key('verification-use-current-rules'));
    await tester.ensureVisible(ordinary);
    await tester.tap(ordinary);
    await tester.pumpAndSettle();
    host.routes.previewGate!.complete();
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('verification-current-path')), findsOneWidget);
    expect(
        find.byKey(
            ValueKey('verification-scoped-choice-${host.routes.selected}')),
        findsNothing);
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('verification-start')))
            .onPressed,
        isNotNull);
    expect(host.calls, isEmpty);
    expect(host.store.value.intent, isNull);
    expect(host.grants.choicesCalls, 1);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'editing past source expiry keeps HTTP inputs and sends no probe when fresh source is unavailable',
      (tester) async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: TargetVerificationPage(
                client: host.client,
                profile: host.routes.source.profile,
                initialTarget: host.routes.source.target,
                targetOperations: host.operations,
                allowComparisonReview: true,
                temporaryClient: host.routes,
                loadTemporaryAuthoritySource: host.grants.loadSource,
                reviewedConfigurationRevision: host.routes.source.configuration,
                nowMs: () => host.clock,
                isCurrentOwner: () => host.current,
                connectionControlsBuilder: (_,
                        {required bool localOperationInProgress,
                        required bool compact}) =>
                    const SizedBox.shrink()))));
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
    final options = find.text('Check options');
    await tester.ensureVisible(options);
    await tester.pumpAndSettle();
    await tester.tap(options);
    await tester.pumpAndSettle();
    final toggle = find.text('Also verify known HTTP content');
    await tester.ensureVisible(toggle);
    await tester.pumpAndSettle();
    await tester.tap(toggle);
    await tester.pumpAndSettle();
    final path = find.byKey(const Key('verification-http-path'));
    final hash = find.byKey(const Key('verification-http-sha'));
    await tester.ensureVisible(path);
    await tester.pumpAndSettle();
    await tester.enterText(path, '/known');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.ensureVisible(hash);
    await tester.pumpAndSettle();
    await tester.enterText(hash, 'a' * 64);
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    final hostField = find.byKey(const Key('verification-host'));
    final inputBeforeExpiry = tester.widget<TextFormField>(hostField);
    expect(find.textContaining('This source expired.'), findsNothing);
    host.clock =
        host.routes.template.scoped.observationValidUntilUnixMs.toInt() + 1;
    host.routes.reviewAt = host.clock;
    host.grants.observationAvailable = false;
    await tester.pump(const Duration(seconds: 1));
    expect(find.textContaining('This source expired.'), findsOneWidget);
    expect(tester.widget<TextFormField>(hostField), same(inputBeforeExpiry));
    final start = find.byKey(const Key('verification-start'));
    expect(tester.widget<FilledButton>(start).onPressed, isNotNull);
    await tester.ensureVisible(start);
    await tester.pumpAndSettle();
    await tester.tap(start);
    await tester.pumpAndSettle();
    expect(
        tester.allStates
            .whereType<FormFieldState<dynamic>>()
            .where((s) => s.hasError)
            .map((s) => '${s.widget.key}: ${s.errorText}'),
        isEmpty);
    expect(host.grants.choicesCalls, 2);
    expect(host.calls, isEmpty);
    expect(host.store.value.intent, isNull);
    expect(
        tester
            .widget<TextFormField>(
                find.byKey(const Key('verification-http-path')))
            .controller!
            .text,
        '/known');
    expect(
        tester
            .widget<TextFormField>(
                find.byKey(const Key('verification-http-sha')))
            .controller!
            .text,
        'a' * 64);
    expect(find.textContaining('No current original-path observation'),
        findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'Start rechecks a selected branch and requires review again when its actual native leaf changed',
      (tester) async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(host.app());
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
    host.routes.beforePreview = () {
      host.routes.template.scoped.candidates.last
        ..candidateReference = 'native-fresh-selected-branch'
        ..leafName = 'new-native-leaf';
    };
    final start = find.byKey(const Key('verification-start'));
    await tester.ensureVisible(start);
    await tester.tap(start);
    await tester.pumpAndSettle();
    expect(host.calls, isEmpty);
    expect(host.grants.choicesCalls, 2);
    expect(host.store.value.intent, isNull);
    await tester.scrollUntilVisible(
        find.byKey(const Key('verification-error')), 160,
        scrollable: find
            .descendant(
                of: find.byKey(const Key('target-verification-scroll')),
                matching: find.byType(Scrollable))
            .first);
    expect(find.textContaining('The address, rule, or path changed'),
        findsOneWidget);
    expect(tester.widget<FilledButton>(start).onPressed, isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'completed comparison opens repair after observation expiry without reloading observations or sending Begin',
      (tester) async {
    final host = ComparisonHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    final original = host.routes.template.scoped.deepCopy();
    host.routes.admittedComparison = 'tv1:completed-owned-comparison';
    host.clock = original.observationValidUntilUnixMs.toInt() + 1000;
    host.routes.reviewAt = host.clock;
    host.grants.observationAvailable = false;
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: TemporaryTargetRouteReviewPage(
                client: host.routes,
                operations: host.operations,
                profile: host.routes.source.profile,
                target: host.routes.source.target,
                configurationRevision: host.routes.source.configuration,
                slotRevision: host.routes.source.slot,
                comparisonReference: host.routes.admittedComparison,
                comparisonIdentitySHA256: 'sha256:${'c' * 64}',
                comparisonSelectedCandidateReference: host.routes.selected,
                loadAuthoritySource: () =>
                    throw StateError('old source must not be read'),
                nowMs: () => host.clock,
                isCurrentOwner: () => host.current,
                connectionControlsBuilder: (_,
                        {required bool localOperationInProgress,
                        required bool compact}) =>
                    const SizedBox.shrink(),
                onChanged: (_) {}))));
    await tester.pumpAndSettle();
    expect(host.grants.choicesCalls, 0);
    expect(host.calls, isEmpty);
    expect(host.routes.requests.single.hasScoped(), false);
    expect(host.routes.requests.single.comparisonReference,
        host.routes.admittedComparison);
    expect(find.byKey(const Key('temporary-route-error')), findsNothing);
    final preview = find.byKey(const Key('temporary-preview'));
    await tester.scrollUntilVisible(preview, 200,
        scrollable: find
            .descendant(
                of: find.byKey(const Key('temporary-route-review-scroll')),
                matching: find.byType(Scrollable))
            .first);
    await Scrollable.ensureVisible(tester.element(preview), alignment: 0.5);
    await tester.pumpAndSettle();
    await tester.tap(preview);
    await tester.pumpAndSettle();
    expect(host.routes.requests.length, 2);
    expect(host.routes.requests.every((r) => !r.hasScoped()), true);
    expect(find.byKey(const Key('temporary-apply-confirm')), findsOneWidget);
    expect(host.routes.template.scoped.observationValidUntilUnixMs,
        original.observationValidUntilUnixMs);
    expect(host.store.value.intent, isNull);
    expect(host.calls, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'normal empty-details problem flow reads public choices, explicitly compares, then previews exact job and branch',
      (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final host = ComparisonHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(host.app());
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('target-details-verify')));
    await tester.pumpAndSettle();
    expect(find.byType(TargetVerificationPage), findsOneWidget);
    expect(host.calls, isEmpty);
    expect(host.grants.choicesCalls, 0);
    expect(host.routes.requests, isEmpty);
    expect(find.byKey(const Key('verification-current-path')), findsOneWidget);
    expect(find.byKey(const Key('verification-choose-paths')), findsNothing);
    final compare = find.byKey(const Key('verification-compare-paths'));
    await tester.ensureVisible(compare);
    await tester.tap(compare);
    await tester.pumpAndSettle();
    expect(host.grants.choicesCalls, 1);
    expect(host.routes.requests.single.selectedCandidateReference, isEmpty);
    expect(host.routes.requests.single.comparisonReference, isEmpty);
    final start = find.byKey(const Key('verification-start'));
    expect(tester.widget<FilledButton>(start).onPressed, isNull);
    final choice = find
        .byKey(ValueKey('verification-scoped-choice-${host.routes.selected}'));
    expect(tester.widget<VerificationRouteLane>(choice).recorded, isFalse);
    await tester.ensureVisible(choice);
    await tester.tap(choice);
    await tester.pumpAndSettle();
    expect(tester.widget<VerificationRouteLane>(choice).selected, isTrue);
    expect(host.calls, isEmpty);
    await tester.ensureVisible(start);
    await tester.tap(start);
    await tester.pumpAndSettle();
    expect(host.calls.where((r) => r.hasBegin()), hasLength(1));
    final frozen = host.original!;
    expect(frozen.scopedSelectedCandidateReference, host.routes.selected);
    expect(host.store.value.intent!.verificationCommand.facts, frozen);
    expect(find.text('Path connection failed'), findsOneWidget);
    expect(find.text('Certificate identity verified'), findsOneWidget);
    expect(find.byKey(const Key('verification-spatial-deck')), findsOneWidget);
    final original = find.byKey(ValueKey((
      'route-face',
      host.routes.template.scoped.originalCandidateReference
    )));
    expect(tester.widget<VerificationRouteLane>(original).recorded, isFalse);
    final next = find.byKey(const Key('spatial-deck-next'));
    await tester.ensureVisible(next);
    await tester.tap(next);
    await tester.pumpAndSettle();
    final alternative =
        find.byKey(ValueKey(('route-face', host.routes.selected)));
    expect(tester.widget<VerificationRouteLane>(alternative).recorded, isTrue);
    expect(tester.widget<VerificationRouteLane>(alternative).viaNode, isTrue);
    await tester.ensureVisible(alternative);
    await tester.tap(alternative);
    await tester.pumpAndSettle();
    expect(
        find.byKey(ValueKey('verification-evidence-${host.routes.selected}')),
        findsOneWidget);
    expect(find.textContaining('This check took 120 ms'), findsOneWidget);
    expect(find.textContaining('Traffic from this check ↓ 1024 B'),
        findsOneWidget);
    expect(host.calls.where((r) => r.hasBegin()), hasLength(1));
    final review = find.byKey(const Key('verification-review-repair'));
    await tester.ensureVisible(review);
    await tester.tap(review);
    await tester.pumpAndSettle();
    expect(find.byType(TemporaryTargetRouteReviewPage), findsOneWidget);
    final page = tester.widget<TemporaryTargetRouteReviewPage>(
        find.byType(TemporaryTargetRouteReviewPage));
    expect(page.comparisonReference, frozen.ticket.verificationId);
    expect(page.comparisonSelectedCandidateReference, host.routes.selected);
    expect(page.verifiedPath, isNull);
    expect(host.store.value.intent, isNull);
    expect(find.byKey(const Key('temporary-apply-confirm')), findsNothing);
    final preview = find.byKey(const Key('temporary-preview'));
    await tester.scrollUntilVisible(preview, 220,
        scrollable: find
            .descendant(
                of: find.byKey(const Key('temporary-route-review-scroll')),
                matching: find.byType(Scrollable))
            .first);
    await Scrollable.ensureVisible(tester.element(preview), alignment: 0.5);
    await tester.pumpAndSettle();
    await tester.tap(preview);
    await tester.pumpAndSettle();
    expect(host.routes.requests.last.comparisonReference,
        frozen.ticket.verificationId);
    expect(host.routes.requests.last.selectedCandidateReference,
        frozen.scopedSelectedCandidateReference);
    final confirm = find.byKey(const Key('temporary-apply-confirm'));
    await tester.scrollUntilVisible(confirm, 220,
        scrollable: find
            .descendant(
                of: find.byKey(const Key('temporary-route-review-scroll')),
                matching: find.byType(Scrollable))
            .first);
    expect(confirm, findsOneWidget);
    expect(host.calls.where((r) => r.hasBegin()), hasLength(1));
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final missingObservation in [false, true]) {
    testWidgets(
        'explicit comparison blocks missing ${missingObservation ? 'observation' : 'authorization'} and returns to an ordinary check',
        (tester) async {
      final host = ComparisonHost();
      host.plainSnapshotAvailable = true;
      addTearDown(host.dispose);
      await host.operations.refresh();
      if (missingObservation) {
        host.grants.observationAvailable = false;
      } else {
        host.grants.slots = [];
      }
      await tester.pumpWidget(host.app());
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('target-details-verify')));
      await tester.pumpAndSettle();
      expect(host.calls, isEmpty);
      expect(host.grants.choicesCalls, 0);
      expect(host.routes.requests, isEmpty);
      expect(host.store.value.intent, isNull);
      expect(
          find.byKey(const Key('verification-current-path')), findsOneWidget);
      final hostField = find.byKey(const Key('verification-host'));
      await tester.enterText(hostField, 'edited.example');
      await tester.testTextInput.receiveAction(TextInputAction.done);
      final compare = find.byKey(const Key('verification-compare-paths'));
      await tester.ensureVisible(compare);
      await tester.tap(compare);
      await tester.pumpAndSettle();
      expect(host.grants.choicesCalls, 1);
      expect(find.byKey(const Key('verification-current-path')), findsNothing);
      final start = find.byKey(const Key('verification-start'));
      expect(tester.widget<FilledButton>(start).onPressed, isNull);
      if (missingObservation) {
        expect(find.textContaining('No current original-path observation'),
            findsOneWidget);
        expect(find.byKey(const Key('verification-open-authorization')),
            findsNothing);
      } else {
        final review = find.byKey(const Key('verification-open-authorization'));
        await tester.scrollUntilVisible(review, 180,
            scrollable: find
                .descendant(
                    of: find.byKey(const Key('target-verification-scroll')),
                    matching: find.byType(Scrollable))
                .first);
        await tester.tap(review);
        await tester.pumpAndSettle();
        expect(host.authorizationOpens, 1);
      }
      expect(host.calls, isEmpty);
      expect(host.routes.requests, isEmpty);
      expect(host.store.value.intent, isNull);
      final ordinary = find.byKey(const Key('verification-use-current-rules'));
      await tester.ensureVisible(ordinary);
      await tester.tap(ordinary);
      await tester.pumpAndSettle();
      expect(find.text('Use current routing rules'), findsOneWidget);
      expect(tester.widget<TextFormField>(hostField).controller!.text,
          'edited.example');
      expect(tester.widget<FilledButton>(start).onPressed, isNotNull);
      expect(host.grants.choicesCalls, 1);
      expect(host.calls, isEmpty);
      await tester.ensureVisible(start);
      await tester.tap(start);
      await tester.pumpAndSettle();
      expect(host.calls.where((r) => r.hasBegin()), hasLength(1));
      expect(host.original!.useRulePaths, true);
      expect(TargetVerificationCommandView(host.original!).isScoped, false);
      expect(host.original!.target.value, 'edited.example');
      expect(host.routes.requests, isEmpty);
      expect(host.grants.choicesCalls, 1);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
}
