import 'dart:convert';
import 'dart:io';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_target_verification.dart';
import 'package:netpilot/bridge/target_verification_models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;

pb.VerifyRuntimeTargetResponse response(String action) => (pb.ResponseEnvelope()
      ..mergeFromProto3Json(jsonDecode(File(
              '../../contracts/netpilot/v1/testdata/verify_runtime_target/$action.response.json')
          .readAsStringSync())))
    .execute
    .verifyRuntimeTarget;
pb.RuntimeTargetVerificationBegin beginFixture() => (pb.RequestEnvelope()
      ..mergeFromProto3Json(jsonDecode(File(
              '../../contracts/netpilot/v1/testdata/verify_runtime_target/begin.request.json')
          .readAsStringSync())))
    .execute
    .verifyRuntimeTarget
    .begin;

class Host {
  final calls = <pb.VerifyRuntimeTargetRequest>[];
  bool persisted = false;
  var now = 1735689600000;
  late pb.VerifyRuntimeTargetResponse Function(pb.VerifyRuntimeTargetRequest)
      reply;
  late final client =
      ControlV1TargetVerificationClient(execute, nowMs: () => now);
  Future<pb.ExecuteResponse> execute(common.Operation op,
      pb.ExecuteRequest request, pb.ExecuteResponse_Result result,
      {bool mutation = false,
      Duration? timeout,
      NetPilotMutationHandle? resumeHandle,
      ProfileContentLeaseView? profileContentLease,
      void Function(pb.ExecuteResponse)? validateMutationResult}) async {
    expect(op, common.Operation.OPERATION_VERIFY_RUNTIME_TARGET);
    expect(result, pb.ExecuteResponse_Result.verifyRuntimeTarget);
    expect(mutation, isFalse);
    expect(resumeHandle, isNull);
    if (request.verifyRuntimeTarget.hasBegin()) expect(persisted, isTrue);
    calls.add(request.verifyRuntimeTarget.deepCopy());
    return pb.ExecuteResponse(
        verifyRuntimeTarget: reply(request.verifyRuntimeTarget));
  }

  Future<void> persist(TargetVerificationCommandView command) async {
    persisted = true;
  }
}

void main() {
  test('rule selection survives restoration and rejects expanded results',
      () async {
    final host = Host();
    final begin = beginFixture()
      ..candidateTags.clear()
      ..useRulePaths = true;
    final command = TargetVerificationCommandView.restore(
        TargetVerificationCommandView(begin).encoded);
    final good = response('query')
      ..originalAdapter = 'DIRECT'
      ..planIdentitySha256 = 'sha256:${'a' * 64}';
    host.reply = (_) => good;
    expect((await host.client.query(command)).results.length, 1);
    expect(command.facts.useRulePaths, isTrue);
    for (final change in <void Function(pb.VerifyRuntimeTargetResponse)>[
      (r) => r.originalAdapter = 'OTHER',
      (r) => r.clearPlanIdentitySha256(),
      (r) {
        for (final path in ['A', 'B']) {
          r.results.add(good.results.first.deepCopy()
            ..path = path
            ..actualAdapter = path);
        }
      },
    ]) {
      final invalid = good.deepCopy();
      change(invalid);
      host.reply = (_) => invalid;
      await expectLater(host.client.query(command), throwsFormatException);
    }
    final mixed = TargetVerificationCommandView(
        begin.deepCopy()..candidateTags.add('DIRECT'));
    expect(() => host.client.query(mixed), throwsFormatException);
    expect(host.calls.every((r) => r.hasQuery()), isTrue);
  });

  test('comparison references require a completed fixed-address pair',
      () async {
    final host = Host();
    final begin = beginFixture()
      ..fixedDestinationIp = '8.8.8.8'
      ..candidateTags.add('AUTO');
    final command = TargetVerificationCommandView(begin);
    final good = response('query')
      ..fixedDestinationIp = '8.8.8.8'
      ..originalAdapter = 'AUTO'
      ..comparisonIdentitySha256 = 'sha256:${'c' * 64}';
    good.results.add(pb.RuntimeTargetVerificationResult(
        path: 'AUTO',
        actualAdapter: 'AUTO',
        target: begin.target,
        contextValid: true,
        layers: [
          pb.RuntimeTargetVerificationLayer(
              name: 'adapter', outcome: 'failed', failure: 'transport_failed')
        ]));
    host.reply = (_) => good;
    expect((await host.client.query(command)).facts.comparisonIdentitySha256,
        good.comparisonIdentitySha256);
    for (final change in <void Function(pb.VerifyRuntimeTargetResponse)>[
      (r) => r.comparisonIdentitySha256 = 'invented',
      (r) => r.disposition = 'cancelled',
      (r) => r.clearFixedDestinationIp(),
      (r) => r.dnsExchanges = 1,
      (r) => r.results.removeLast(),
    ]) {
      final invalid = good.deepCopy();
      change(invalid);
      host.reply = (_) => invalid;
      await expectLater(host.client.query(command), throwsFormatException);
    }
  });
  test(
      'fixed address receipt cannot downgrade or switch address after restoration',
      () async {
    final host = Host();
    final frozen = beginFixture()..fixedDestinationIp = '8.8.8.8';
    final command = TargetVerificationCommandView.restore(
        TargetVerificationCommandView(frozen).encoded);
    expect(command.facts.fixedDestinationIp, '8.8.8.8');
    host.reply = (_) => response('query')..fixedDestinationIp = '8.8.8.8';
    expect(
        (await host.client.query(command)).facts.fixedDestinationIp, '8.8.8.8');
    for (final address in ['', '1.1.1.1']) {
      host.reply = (_) => response('query')..fixedDestinationIp = address;
      await expectLater(host.client.query(command), throwsFormatException);
    }
    expect(host.calls.every((request) => request.hasQuery()), isTrue);
  });
  test(
      'context read prepares a frozen source and command without starting traffic',
      () async {
    final host = Host()..reply = (_) => response('context');
    final context = await host.client.context('profile-home');
    final paths = ['DIRECT'];
    final command = host.client.prepare(
        context: context,
        verificationId: 'verification:1',
        target: const TargetIdentityView(
            kind: 'domain',
            value: 'example.com',
            port: 443,
            protocol: 'tcp',
            family: 'any'),
        candidateTags: paths,
        timeoutMs: 4000);
    paths.add('Proxy');
    expect(command.candidateTags, ['DIRECT']);
    expect(command.facts, beginFixture());
    expect(TargetVerificationCommandView.restore(command.encoded).facts,
        command.facts);
    expect(host.calls.single.hasContext(), isTrue);
    expect(() => command.facts.profileId = 'other', throwsUnsupportedError);
  });
  test(
      'persistence failure prevents Begin and uncertain reply resumes through query only',
      () async {
    final host = Host();
    final command = TargetVerificationCommandView(beginFixture());
    await expectLater(
        host.client.begin(command,
            persistBeforeBegin: (_) async => throw StateError('disk full')),
        throwsA(isA<TargetVerificationNotSentException>()));
    expect(host.calls, isEmpty);
    host.reply = (_) => throw const NetPilotControlV1Exception('reply lost');
    await expectLater(
        host.client.begin(command, persistBeforeBegin: host.persist),
        throwsA(isA<NetPilotControlV1Exception>()));
    host.reply = (_) => response('query');
    host.now +=
        100000; // An expired context never causes automatic re-admission.
    final recovered = await host.client
        .query(TargetVerificationCommandView.restore(command.encoded));
    expect(recovered.terminal, isTrue);
    expect(host.calls.where((c) => c.hasBegin()).length, 1);
    expect(host.calls.last.query, command.facts.ticket);
  });
  test(
      'cancel before admission retains exact ticket without invented target or results',
      () async {
    final host = Host()..reply = (_) => response('cancel');
    final command = TargetVerificationCommandView(beginFixture());
    final cancelled = await host.client.cancel(command);
    expect(cancelled.terminal, isTrue);
    expect(cancelled.facts.hasTarget(), isFalse);
    expect(cancelled.results, isEmpty);
    expect(host.calls.single.cancel, command.facts.ticket);
  });
  test(
      'not found and unknown are not terminal or failure and never start again',
      () async {
    final host = Host();
    final command = TargetVerificationCommandView(beginFixture());
    for (final status in ['not_found', 'unknown']) {
      host.reply = (_) => pb.VerifyRuntimeTargetResponse(
          ticket: command.facts.ticket,
          disposition: status,
          reasonCode: 'receipt_unavailable',
          manualScope: 'manual_target_no_app_identity');
      final receipt = await host.client.query(command);
      expect(receipt.terminal, isFalse);
      expect(receipt.outcomeUnknown, isTrue);
    }
    expect(host.calls.every((c) => c.hasQuery()), isTrue);
  });
  test(
      'source relabeling candidate expansion and fabricated TLS or HTTP are rejected',
      () async {
    final host = Host();
    final command = TargetVerificationCommandView(beginFixture());
    final changes = <void Function(pb.VerifyRuntimeTargetResponse)>[
      (r) => r.ticket.routeSnapshotGeneration = Int64(99),
      (r) => r.results.single.path = 'unauthorized',
      (r) => r.results.single.layers.first.outcome = 'verified',
      (r) => r.results.single.certificateSha256 = '',
      (r) => r.results.single.layers.add(
          pb.RuntimeTargetVerificationLayer(name: 'http', outcome: 'verified')),
      (r) => r.nativeCallsPending = true,
      (r) => r.results.single.readBytes = 131073,
    ];
    for (final change in changes) {
      host.reply = (_) {
        final r = response('query');
        change(r);
        return r;
      };
      await expectLater(host.client.query(command), throwsFormatException);
    }
  });
  test(
      'HTTP verified requires complete content, exact frozen contract, and verified TLS',
      () async {
    final host = Host();
    final begin = beginFixture()
      ..httpContract = pb.RuntimeTargetVerificationHTTPContract(
          path: '/health',
          statusCode: 200,
          bodySha256: 'a' * 64,
          bodyLimit: 128);
    final command = TargetVerificationCommandView(begin);
    pb.VerifyRuntimeTargetResponse verified() {
      final r = response('query');
      final row = r.results.single;
      row.layers.add(
          pb.RuntimeTargetVerificationLayer(name: 'http', outcome: 'verified'));
      row.httpContractId =
          'db25f89811bcf7912754a8c985cd009b1ea24d3fcaf6450f11672adb6e68f20a';
      row.httpStatus = 200;
      row.bodyComplete = true;
      row.bodyBytes = 3;
      row.bodySha256 = 'a' * 64;
      return r;
    }

    host.reply = (_) => verified();
    expect(
        (await host.client.query(command)).results.single.bodyComplete, isTrue);
    for (final change in <void Function(pb.RuntimeTargetVerificationResult)>[
      (r) => r.bodyComplete = false,
      (r) => r.bodySha256 = 'b' * 64,
      (r) => r.httpContractId = 'c' * 64,
      (r) => r.bodyBytes = 129,
    ]) {
      host.reply = (_) {
        final r = verified();
        change(r.results.single);
        return r;
      };
      await expectLater(host.client.query(command), throwsFormatException);
    }
  });
  test('invalid or expired input never reaches transport', () async {
    final host = Host();
    final request = beginFixture()..timeoutMs = 15001;
    await expectLater(
        host.client.begin(TargetVerificationCommandView(request),
            persistBeforeBegin: host.persist),
        throwsA(isA<TargetVerificationNotSentException>()));
    host.now += 5000;
    await expectLater(
        host.client.begin(TargetVerificationCommandView(beginFixture()),
            persistBeforeBegin: host.persist),
        throwsA(isA<TargetVerificationNotSentException>()));
    expect(host.calls, isEmpty);
  });
  test(
      'deadline consumed by successful persistence proves first Execute was not sent',
      () async {
    final host = Host();
    final command = TargetVerificationCommandView(beginFixture());
    await expectLater(
        host.client.begin(command, persistBeforeBegin: (_) async {
          host.now += 5000;
        }),
        throwsA(isA<TargetVerificationNotSentException>()));
    expect(host.calls, isEmpty);
  });
}
