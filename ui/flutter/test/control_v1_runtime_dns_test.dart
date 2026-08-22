import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_runtime_dns.dart';
import 'package:netpilot/bridge/runtime_dns_models.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;

const now = 1735689600020;
pb.ReadRuntimeDNSEvidenceResponse pageFixture([String name = 'first']) => (pb
        .ResponseEnvelope()
      ..mergeFromProto3Json(jsonDecode(File(
              '../../contracts/netpilot/v1/testdata/read_runtime_dns_evidence/$name.response.json')
          .readAsStringSync())))
    .execute
    .readRuntimeDnsEvidence;
DnsRetainedRecordView trigger(
    {String operation = 'dns:1',
    int at = now,
    void Function(pb.RuntimeDNSRetainedRecord)? change}) {
  final r = pageFixture().records.single.deepCopy();
  r.event.operationId = operation;
  r.event.endedUnixNs = Int64(at - 1) * Int64(1000000);
  r.event.startedUnixNs = r.event.endedUnixNs - Int64(1000000);
  r.event.observedUnixNs = r.event.endedUnixNs;
  change?.call(r);
  return DnsRetainedRecordView(r,
      profileId: 'profile-home', configurationRevision: 'sha256:${'a' * 64}');
}

pb.RecoverRuntimeDNSResponse receipt(DnsRecoveryCommandView c,
        {String disposition = 'running', String reason = 'admitted'}) =>
    pb.RecoverRuntimeDNSResponse(
        ticket: c.facts.ticket.deepCopy(),
        profileId: c.profileId,
        triggerOperationId: c.facts.triggerOperationId,
        candidateId: 'configured_default',
        disposition: disposition,
        reasonCode: reason,
        startedUnixNs: Int64(now) * Int64(1000000),
        endedUnixNs: disposition == 'running'
            ? Int64.ZERO
            : Int64(now + 1) * Int64(1000000),
        exchangeAttempts: disposition == 'applied' ? 1 : 0,
        cacheApplied: disposition == 'applied');

class Host {
  int clock = now;
  final calls = <pb.ExecuteRequest>[];
  final operations = <common.Operation>[];
  pb.ReadRuntimeDNSEvidenceResponse page = pageFixture();
  late FutureOr<pb.RecoverRuntimeDNSResponse> Function(
      pb.RecoverRuntimeDNSRequest) reply;
  late final client =
      ControlV1DnsDiagnosticsClient(execute, nowMs: () => clock);
  Future<pb.ExecuteResponse> execute(common.Operation op, pb.ExecuteRequest q,
      pb.ExecuteResponse_Result result,
      {bool mutation = false,
      Duration? timeout,
      NetPilotMutationHandle? resumeHandle,
      ProfileContentLeaseView? profileContentLease,
      void Function(pb.ExecuteResponse)? validateMutationResult}) async {
    expect(mutation, isFalse);
    expect(resumeHandle, isNull);
    calls.add(q.deepCopy());
    operations.add(op);
    if (q.hasReadRuntimeDnsEvidence()) {
      expect(op, common.Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE);
      expect(result, pb.ExecuteResponse_Result.readRuntimeDnsEvidence);
      return pb.ExecuteResponse(readRuntimeDnsEvidence: page);
    }
    expect(op, common.Operation.OPERATION_RECOVER_RUNTIME_DNS);
    expect(result, pb.ExecuteResponse_Result.recoverRuntimeDns);
    return pb.ExecuteResponse(
        recoverRuntimeDns: await reply(q.recoverRuntimeDns));
  }
}

void main() {
  test('current captured DNS pages stay historical, immutable and read only',
      () async {
    final h = Host();
    final first = await h.client.read('profile-home');
    final original = first.records.single.host;
    h.page.records.single.event.host = 'changed.example';
    expect(first.records.single.host, original);
    expect(() => first.facts.profileId = 'other', throwsUnsupportedError);
    expect(() => first.records.single.facts.event.host = 'other',
        throwsUnsupportedError);
    h.page = pageFixture('continuation');
    final next =
        await h.client.read('profile-home', pageToken: first.nextPageToken);
    expect(next.facts.offset, 1);
    expect(next.complete, isTrue);
    expect(h.operations,
        everyElement(common.Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE));
    expect(h.client.retainedCommand, isNull);
  });

  test('reject mismatched source, phase class and frozen continuation',
      () async {
    for (final change in <void Function(pb.ReadRuntimeDNSEvidenceResponse)>[
      (p) => p.records.single.event.source.captureId = 'd' * 32,
      (p) => p.records.single.evidenceClass = 'mapping_check',
      (p) => p.records.single.reportScope.profileId = 'other',
      (p) => p.records.single.event.host = 'https://secret.example/token',
      (p) => p.records.single.event.responseTtlKnown = true,
    ]) {
      final h = Host();
      change(h.page);
      await expectLater(h.client.read('profile-home'), throwsFormatException);
      expect(
          h.operations, [common.Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE]);
    }
    final h = Host();
    final first = await h.client.read('profile-home');
    h.page = pageFixture('continuation')
      ..configurationRevision = 'sha256:${'b' * 64}';
    await expectLater(
        h.client.read('profile-home', pageToken: first.nextPageToken),
        throwsFormatException);
  });

  test(
      'prepare uses exact fresh failure, original resolver and unextended budget',
      () {
    final h = Host();
    final row = trigger(at: h.clock);
    final c = h.client.prepare(trigger: row, recoveryId: 'recover:one');
    expect(c.facts.ticket.source, row.facts.event.source);
    expect(c.facts.triggerOperationId, row.operationId);
    expect(c.facts.candidateId, 'configured_default');
    expect(c.facts.maxExchanges, 4);
    expect(c.deadlineUnixMs, h.clock + 5000);
    expect(h.calls, isEmpty);
    for (final r in [
      trigger(at: h.clock, change: (r) => r.event.queryType = 0),
      trigger(at: h.clock, change: (r) => r.event.host = '192.0.2.1'),
      trigger(at: h.clock, change: (r) => r.event.recoveryId = 'old'),
      trigger(at: h.clock, change: (r) => r.event.contextState = 'cancelled'),
      trigger(at: h.clock, change: (r) => r.event.phase = 'dns_upstream'),
      trigger(at: h.clock - 30000),
    ]) {
      expect(h.client.canPrepare(r), isFalse);
    }
    final near = Host()..clock = now + 29998;
    final old = trigger(at: now);
    expect(
        near.client.prepare(trigger: old, recoveryId: 'last:ms').deadlineUnixMs,
        old.endedUnixMs + 30000);
  });

  test(
      'uncertain Begin retained once; restore and old-source Q/C never issue Begin',
      () async {
    final h = Host();
    final c = h.client.prepare(trigger: trigger(), recoveryId: 'recover:once');
    h.reply = (_) {
      expect(h.client.retainedCommand, same(c));
      throw StateError('lost response');
    };
    await expectLater(h.client.begin(c), throwsStateError);
    await expectLater(h.client.begin(c), throwsFormatException);
    await expectLater(h.client.begin(DnsRecoveryCommandView.restore(c.encoded)),
        throwsFormatException);
    expect(h.calls.where((q) => q.recoverRuntimeDns.hasBegin()), hasLength(1));
    h.clock +=
        90000; // Stop/network/profile replacement is not a reason to rewrite an old ticket.
    final restored = DnsRecoveryCommandView.restore(c.encoded);
    h.reply = (q) {
      expect(q.hasBegin(), isFalse);
      expect(q.hasCancel() ? q.cancel : q.query, c.facts.ticket);
      return pb.RecoverRuntimeDNSResponse(
          ticket: c.facts.ticket,
          disposition: 'not_found',
          reasonCode: 'host_receipt_unavailable');
    };
    expect((await h.client.query(restored)).outcomeUnknown, isTrue);
    expect((await h.client.cancel(restored)).terminal, isFalse);
    expect(() => h.client.finish(c), throwsFormatException);
  });

  test(
      'explicit expired local closure sends nothing and never reuses original trigger',
      () async {
    final h = Host();
    final row = trigger();
    final c = h.client.prepare(trigger: row, recoveryId: 'recover:closed');
    h.reply = (_) =>
        receipt(c, disposition: 'unknown', reason: 'native_receipt_uncertain');
    final oldReceipt = await h.client.begin(c);
    final oldBytes = oldReceipt.facts.writeToBuffer();
    expect(() => h.client.closeLocalTracking(c), throwsFormatException);
    h.clock = c.deadlineUnixMs + 1;
    final count = h.calls.length;
    h.client.closeLocalTracking(c);
    expect(h.calls, hasLength(count));
    expect(h.client.retainedCommand, isNull);
    expect(oldReceipt.facts.writeToBuffer(), oldBytes);
    expect(h.client.canPrepare(row), isFalse);
    expect(() => h.client.prepare(trigger: row, recoveryId: 'new-id-old-fact'),
        throwsFormatException);
    expect(h.client.canPrepare(trigger(operation: 'dns:new', at: h.clock)),
        isTrue);
    await expectLater(h.client.begin(c), throwsFormatException);
  });

  test(
      'cancel while Begin pending and late running cannot overwrite actual terminal',
      () async {
    final h = Host();
    final c = h.client.prepare(trigger: trigger(), recoveryId: 'recover:race');
    final pending = Completer<pb.RecoverRuntimeDNSResponse>();
    h.reply = (q) => q.hasBegin()
        ? pending.future
        : receipt(c, disposition: 'applied', reason: 'native_cache_cas');
    final begin = h.client.begin(c);
    final applied = await h.client.cancel(c);
    expect(applied.cacheApplied,
        isTrue); // Cancel may observe that the original operation already applied.
    pending.complete(receipt(c));
    expect((await begin).cacheApplied, isTrue);
    expect(h.client.retainedReceipt!.cacheApplied, isTrue);
    h.client.finish(c);
    expect(h.client.retainedCommand, isNull);
    await expectLater(h.client.begin(c), throwsFormatException);
  });

  test(
      'explicit local closure cannot be resurrected by an old pending response',
      () async {
    final h = Host();
    final old = h.client.prepare(trigger: trigger(), recoveryId: 'recover:old');
    final pending = Completer<pb.RecoverRuntimeDNSResponse>();
    h.reply = (_) => pending.future;
    final oldCall = h.client.begin(old);
    h.clock = old.deadlineUnixMs + 1;
    h.client.closeLocalTracking(old);
    final newer = h.client.prepare(
        trigger: trigger(operation: 'dns:newer', at: h.clock),
        recoveryId: 'recover:newer');
    h.reply = (_) => receipt(newer);
    await h.client.begin(newer);
    pending.complete(
        receipt(old, disposition: 'applied', reason: 'native_cache_cas'));
    await oldCall;
    expect(h.client.retainedCommand, same(newer));
    expect(h.client.retainedReceipt!.command.facts, newer.facts);
    expect(h.client.retainedReceipt!.disposition, 'running');
  });

  test(
      'restored receipt correlation rejects relabelled or forged applied results',
      () async {
    for (final change in <void Function(pb.RecoverRuntimeDNSResponse)>[
      (r) => r.ticket.source.captureId = 'd' * 32,
      (r) => r.profileId = 'other',
      (r) => r.triggerOperationId = 'dns:other',
      (r) => r.exchangeAttempts = 5,
      (r) => r.reasonCode = 'source_revoked',
      (r) => r.clearEndedUnixNs(),
    ]) {
      final h = Host();
      final c =
          h.client.prepare(trigger: trigger(), recoveryId: 'recover:shape');
      final r = receipt(c, disposition: 'applied', reason: 'native_cache_cas');
      change(r);
      h.reply = (_) => r;
      await expectLater(h.client.begin(c), throwsFormatException);
      expect(h.client.retainedCommand, same(c));
    }
  });

  test(
      'expired spent/prepared markers do not impose a lifetime admission quota',
      () async {
    final h = Host();
    DnsRecoveryCommandView? first;
    for (var i = 0; i < 300; i++) {
      h.clock = now + i * 1001;
      final c = h.client.prepare(
          trigger: trigger(operation: 'dns:$i', at: h.clock),
          recoveryId: 'recover:$i');
      first ??= c;
      h.reply =
          (_) => receipt(c, disposition: 'rejected', reason: 'source_revoked');
      await h.client.begin(c);
      h.client.finish(c);
    }
    expect(h.client.canPrepare(trigger(operation: 'dns:next', at: h.clock)),
        isTrue);
    await expectLater(h.client.begin(first!), throwsFormatException);
  });
}
