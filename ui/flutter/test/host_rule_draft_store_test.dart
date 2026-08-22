import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/host_rule_draft_store.dart';
import 'package:netpilot/rules/rule_draft_store.dart';

void main() {
  test('acknowledged w0 cannot hide unknown w1 before saving reverted input',
      () async {
    final host = _Host()..put(_record('w0', value: 'old.example'));
    final session = _session(host);
    await session.load();
    expect(session.hasUnacknowledgedWrite, isFalse);
    host.loseNextReply = true;
    await expectLater(session.save(_record('w1', value: 'new.example')),
        throwsA(isA<TimeoutException>()));
    expect(session.lastSaved!.writeId, 'w0');
    expect(session.hasUnacknowledgedWrite, isTrue);
    expect(host.records[('profile-a', '')]!.writeId, 'w1');

    await session.save(_record('w2', value: 'old.example'));
    expect(host.attempts.map((v) => v.writeId), ['w1', 'w1', 'w2']);
    expect(host.attempts[1].json, host.attempts[0].json);
    expect(host.expectedWrites, ['w0', 'w0', 'w1']);
    expect(session.lastSaved!.writeId, 'w2');
    expect(session.hasUnacknowledgedWrite, isFalse);
    expect((await HostRuleDraftStore(host).load('profile-a', ''))!.input.value,
        'old.example');
  });

  test('discard after known w0 settles unknown w1 and deletes its exact write',
      () async {
    final host = _Host()..put(_record('w0', value: 'old.example'));
    final session = _session(host);
    await session.load();
    host.loseNextReply = true;
    await expectLater(session.save(_record('w1', value: 'new.example')),
        throwsA(isA<TimeoutException>()));
    expect(session.lastSaved!.writeId, 'w0');
    expect(session.hasUnacknowledgedWrite, isTrue);
    await session.discard();
    expect(host.attempts.map((v) => v.writeId), ['w1', 'w1']);
    expect(host.attempts[1].json, host.attempts[0].json);
    expect(host.expectedWrites, ['w0', 'w0']);
    expect(host.deletions, ['w1']);
    expect(host.records, isEmpty);
    expect(session.lastSaved, isNull);
    expect(session.hasUnacknowledgedWrite, isFalse);
  });

  test('lost acknowledgement is replayed before a newer editor input',
      () async {
    final host = _Host()..loseNextReply = true;
    final session = _session(host);
    await session.load();
    final first = _record('first', value: 'first.example');
    final later = _record('later', value: '  later incomplete ');
    await expectLater(session.save(first), throwsA(isA<TimeoutException>()));
    expect(session.lastSaved, isNull);
    expect(host.records[('profile-a', '')]!.writeId, 'first');
    await session.save(later);
    expect(host.attempts.map((v) => v.writeId), ['first', 'first', 'later']);
    expect(host.attempts[1].json, host.attempts[0].json);
    expect(host.attempts[1].updatedAtMs, host.attempts[0].updatedAtMs);
    expect(host.expectedWrites, ['', '', 'first']);
    expect(session.lastSaved, same(later));
    expect((await HostRuleDraftStore(host).load('profile-a', ''))!.input.value,
        '  later incomplete ');
  });

  test('retrying the same record only acknowledges its original write',
      () async {
    final host = _Host()..loseNextReply = true;
    final session = _session(host);
    await session.load();
    final record = _record('first');
    await expectLater(session.save(record), throwsA(isA<TimeoutException>()));
    await session.save(record);
    expect(host.attempts.map((v) => v.writeId), ['first', 'first']);
    expect(session.lastSaved, same(record));
  });

  test('discard settles an unknown first write before exact deletion',
      () async {
    final host = _Host()..loseNextReply = true;
    final session = _session(host);
    await session.load();
    await expectLater(
        session.save(_record('first')), throwsA(isA<TimeoutException>()));
    host.loseNextReply = true;
    await expectLater(session.discard(), throwsA(isA<TimeoutException>()));
    expect(host.deletions, isEmpty);
    expect(host.records[('profile-a', '')]!.writeId, 'first');
    await session.discard();
    expect(host.attempts.map((v) => v.writeId), ['first', 'first', 'first']);
    expect(host.deletions, ['first']);
    expect(host.records, isEmpty);
    expect(session.lastSaved, isNull);
  });

  test('unknown write cannot adopt or erase a later foreign draft', () async {
    final host = _Host()..loseNextReply = true;
    final session = _session(host);
    await session.load();
    await expectLater(
        session.save(_record('first')), throwsA(isA<TimeoutException>()));
    host.put(_record('external', value: 'external.example'));
    await expectLater(session.load(), throwsStateError);
    await expectLater(session.save(_record('later')), throwsStateError);
    await expectLater(session.discard(), throwsStateError);
    expect(host.attempts.map((v) => v.writeId), ['first', 'first', 'first']);
    expect(host.deletions, isEmpty);
    expect(host.records[('profile-a', '')]!.writeId, 'external');
  });

  for (final code in [
    common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
    common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
  ]) {
    test('confirmed Host $code rejection permits corrected input, not rebasing',
        () async {
      final host = _Host()
        ..nextWriteError = NetPilotControlV1Exception('confirmed rejection',
            code: code, origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST);
      final session = _session(host);
      await session.load();
      await expectLater(session.save(_record('rejected')),
          throwsA(isA<NetPilotControlV1Exception>()));
      expect(host.records, isEmpty);
      expect(session.lastSaved, isNull);
      await session.save(_record('corrected'));
      expect(host.attempts.map((v) => v.writeId), ['rejected', 'corrected']);
      expect(host.expectedWrites, ['', '']);
      expect(host.records[('profile-a', '')]!.writeId, 'corrected');
    });
  }

  test('confirmed replay rejection never adopts the later foreign CAS base',
      () async {
    final host = _Host()..loseNextReply = true;
    final session = _session(host);
    await session.load();
    await expectLater(
        session.save(_record('first')), throwsA(isA<TimeoutException>()));
    host.put(_record('external'));
    host.nextWriteError = const NetPilotControlV1Exception('stale slot',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST);
    await expectLater(session.save(_record('later')),
        throwsA(isA<NetPilotControlV1Exception>()));
    await expectLater(session.save(_record('corrected')), throwsStateError);
    expect(host.expectedWrites, ['', '', '']);
    expect(host.attempts.map((v) => v.writeId), ['first', 'first', 'first']);
    expect(host.records[('profile-a', '')]!.writeId, 'external');
    expect(host.deletions, isEmpty);
  });

  test('NACK to replay does not disprove the earlier unknown commit', () async {
    final host = _Host()..loseNextReply = true;
    final session = _session(host);
    await session.load();
    await expectLater(
        session.save(_record('first')), throwsA(isA<TimeoutException>()));
    host.nextWriteError = const NetPilotControlV1Exception('clock guard',
        code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST);
    await expectLater(session.save(_record('later')),
        throwsA(isA<NetPilotControlV1Exception>()));
    await expectLater(session.load(), throwsStateError);
    expect(session.lastSaved, isNull);
    await session.save(_record('latest'));
    expect(host.attempts.map((v) => v.writeId),
        ['first', 'first', 'first', 'latest']);
    expect(host.attempts[2].json, host.attempts[0].json);
    expect(host.expectedWrites, ['', '', '', 'first']);
    expect(host.records[('profile-a', '')]!.writeId, 'latest');
  });

  for (final error in [
    const FormatException('malformed acknowledgement'),
    const NetPilotControlV1Exception('unclassified outcome'),
    const NetPilotControlV1Exception('another origin',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE),
    const NetPilotControlV1Exception('retryable Host outcome',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true),
  ]) {
    test('ambiguous $error retains the original attempted payload', () async {
      final host = _Host()..nextWriteError = error;
      final session = _session(host);
      await session.load();
      await expectLater(session.save(_record('first')), throwsA(same(error)));
      await session.save(_record('later'));
      expect(host.attempts.map((v) => v.writeId), ['first', 'first', 'later']);
      expect(host.expectedWrites, ['', '', 'first']);
    });
  }

  test('oversized local input does not poison the next valid write', () async {
    final host = _Host();
    final session = _session(host);
    await session.load();
    await expectLater(session.save(_record('large', value: 'x' * 50000)),
        throwsFormatException);
    expect(host.attempts, isEmpty);
    await session.save(_record('valid'));
    expect(host.attempts.single.writeId, 'valid');
  });

  test(
      'saved draft survives a new adapter and conditional deletion protects newer write',
      () async {
    final host = _Host();
    final store = HostRuleDraftStore(host);
    await store.save(_record('first'));
    await store.save(_record('second', value: '  incomplete example '));
    expect(host.expectedWrites, ['', 'first']);
    final reopened = HostRuleDraftStore(host);
    final loaded = await reopened.load('profile-a', '');
    expect(loaded!.input.value, '  incomplete example ');
    expect(loaded.baseline.configurationRevision, 'config-a');
    await expectLater(
        reopened.remove('profile-a', '', 'first'), throwsStateError);
    expect((await reopened.load('profile-a', ''))!.writeId, 'second');
    await reopened.remove('profile-a', '', 'second');
    expect(await reopened.load('profile-a', ''), isNull);
  });

  test('listing newer draft does not authorize a stale editor to overwrite it',
      () async {
    final host = _Host()..put(_record('first'));
    final store = HostRuleDraftStore(host);
    await store.load('profile-a', '');
    host.put(_record('external'));
    expect((await store.list('profile-a')).single.writeId, 'external');
    await expectLater(store.save(_record('stale-editor')), throwsStateError);
    expect(host.records[('profile-a', '')]!.writeId, 'external');
  });

  for (final method in ['load', 'list', 'save']) {
    test(
        '$method rejects a response for another Profile or rule even when JSON matches its envelope',
        () async {
      final host = _Host()
        ..overrideRead = [_document(_record('foreign', profile: 'profile-b'))];
      final store = HostRuleDraftStore(host);
      final operation = switch (method) {
        'load' => store.load('profile-a', ''),
        'list' => store.list('profile-a'),
        _ => store.save(_record('next'))
      };
      await expectLater(operation, throwsFormatException);
      expect(host.expectedWrites, isEmpty);
    });
  }

  test(
      'load rejects same-Profile wrong-rule response and list rejects duplicate slots',
      () async {
    final host = _Host()
      ..overrideRead = [_document(_record('foreign', rule: 'other-rule'))];
    final store = HostRuleDraftStore(host);
    await expectLater(store.load('profile-a', ''), throwsFormatException);
    host.overrideRead = [_document(_record('one')), _document(_record('two'))];
    await expectLater(store.list('profile-a'), throwsFormatException);
  });

  for (final field in ['profile', 'rule', 'write', 'timestamp']) {
    test('rejects mismatched JSON $field identity', () async {
      final record = _record('first');
      final good = _document(record);
      final altered = RuleDraftDocumentView(
          profileId: field == 'profile' ? 'other' : good.profileId,
          ruleId: field == 'rule' ? 'other' : good.ruleId,
          writeId: field == 'write' ? 'other' : good.writeId,
          updatedAtMs: field == 'timestamp' ? 2 : good.updatedAtMs,
          json: good.json);
      final host = _Host()..overrideRead = [altered];
      await expectLater(HostRuleDraftStore(host).load('profile-a', ''),
          throwsFormatException);
    });
  }

  test(
      'read and deletion wait for pending write, and failed write keeps its CAS baseline',
      () async {
    final host = _Host()..put(_record('first'));
    final store = HostRuleDraftStore(host);
    await store.load('profile-a', '');
    host.writeGate = Completer<void>();
    final write = store.save(_record('second'));
    var readFinished = false;
    final read = store.load('profile-a', '').then((value) {
      readFinished = true;
      return value;
    });
    await Future<void>.delayed(Duration.zero);
    expect(readFinished, isFalse);
    expect(host.records[('profile-a', '')]!.writeId, 'first');
    host.writeGate!.complete();
    await write;
    expect((await read)!.writeId, 'second');
    host.writeGate = null;
    host.failWrite = true;
    await expectLater(store.save(_record('failed')), throwsStateError);
    host.failWrite = false;
    await store.save(_record('third'));
    expect(host.expectedWrites, ['first', 'second', 'second']);
    await store.remove('profile-a', '', 'third');
    expect(host.records, isEmpty);
  });

  test('oversized working input is rejected before Host write', () async {
    final host = _Host();
    final store = HostRuleDraftStore(host);
    await expectLater(store.save(_record('oversize', value: 'x' * 50000)),
        throwsFormatException);
    expect(host.expectedWrites, isEmpty);
    expect(host.records, isEmpty);
  });
}

RuleDraftSession _session(_Host host) => RuleDraftSession(
    store: HostRuleDraftStore(host),
    currentBaseline: () => _record('baseline').baseline,
    baseline: _record('baseline').baseline,
    ruleId: '');

RuleDraftRecord _record(String write,
        {String profile = 'profile-a',
        String rule = '',
        String value = 'draft.example'}) =>
    RuleDraftRecord(
        baseline: RuleDraftBaseline(
            profileId: profile,
            configurationRevision: 'config-a',
            profileContentSha256: 'content',
            policySha256: 'policy',
            availablePaths: [PathRefView(type: 'direct', name: '')],
            originalRule: null),
        input: RuleOverlayDraft(
            id: rule,
            kind: 'DOMAIN',
            value: value,
            strategy: 'balanced',
            candidatePaths: [PathRefView(type: 'direct', name: '')]),
        writeId: write,
        updatedAtMs: 1);
RuleDraftDocumentView _document(RuleDraftRecord record) =>
    RuleDraftDocumentView(
        profileId: record.profileId,
        ruleId: record.ruleId,
        writeId: record.writeId,
        updatedAtMs: record.updatedAtMs,
        json: utf8.encode(jsonEncode(record.toJson())));

class _Host implements DailyUseClientPort {
  final records = <(String, String), RuleDraftDocumentView>{};
  final expectedWrites = <String>[];
  List<RuleDraftDocumentView>? overrideRead;
  Completer<void>? writeGate;
  bool failWrite = false;
  bool loseNextReply = false;
  Object? nextWriteError;
  final attempts = <RuleDraftDocumentView>[];
  final deletions = <String>[];

  void _reply() {
    if (loseNextReply) {
      loseNextReply = false;
      throw TimeoutException('reply lost after commit');
    }
  }

  void put(RuleDraftRecord record) {
    records[(record.profileId, record.ruleId)] = _document(record);
  }

  @override
  Future<List<RuleDraftDocumentView>> readRuleDrafts(String profileId,
          {String? ruleId}) async =>
      overrideRead ??
      records.values
          .where((record) =>
              record.profileId == profileId &&
              (ruleId == null || record.ruleId == ruleId))
          .toList();
  @override
  Future<void> writeRuleDraft(
      RuleDraftDocumentView document, String expectedWriteId) async {
    expectedWrites.add(expectedWriteId);
    attempts.add(document);
    if (writeGate != null) {
      await writeGate!.future;
    }
    if (failWrite) {
      throw StateError('Host persistence failure');
    }
    final error = nextWriteError;
    nextWriteError = null;
    if (error != null) throw error;
    final existing = records[(document.profileId, document.ruleId)];
    // Mirror AndroidRuleDraftStore's exact-write replay before its CAS check.
    if (existing?.writeId == document.writeId) {
      if (base64Encode(existing!.json) != base64Encode(document.json)) {
        throw StateError('write identity belongs to different content');
      }
      _reply();
      return;
    }
    if ((records[(document.profileId, document.ruleId)]?.writeId ?? '') !=
        expectedWriteId) {
      throw StateError('stale write');
    }
    records[(document.profileId, document.ruleId)] = document;
    _reply();
  }

  @override
  Future<void> deleteRuleDraft(
      String profileId, String ruleId, String expectedWriteId) async {
    deletions.add(expectedWriteId);
    if (records[(profileId, ruleId)]?.writeId != expectedWriteId) {
      throw StateError('stale delete');
    }
    records.remove((profileId, ruleId));
  }

  @override
  dynamic noSuchMethod(Invocation invocation) =>
      throw UnimplementedError(invocation.memberName.toString());
}
