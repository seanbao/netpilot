import 'dart:convert';

import '../bridge/daily_use_models.dart';
import 'rule_draft_store.dart';
import 'persistent_repair_draft_store.dart';

/// Serializes one editor's writes through the typed Host. Conditional writes
/// detect another editor/process; conditional deletion never erases a newer
/// draft after a delayed successful rule submission.
class HostRuleDraftStore implements RuleDraftStore {
  HostRuleDraftStore(this._client);
  final DailyUseClientPort _client;
  Future<void> _tail = Future.value();
  final Map<(String, String), String> _observedWrites = {};

  Future<T> _serial<T>(Future<T> Function() operation) {
    final result = _tail.then((_) => operation());
    _tail = result.then<void>((_) {}, onError: (Object _, StackTrace __) {});
    return result;
  }

  RuleDraftRecord _decode(
    RuleDraftDocumentView document, {
    required String profileId,
    String? ruleId,
  }) {
    if (document.profileId != profileId ||
        (ruleId != null && document.ruleId != ruleId)) {
      throw const FormatException(
          'saved draft response differs from requested owner');
    }
    final record = RuleDraftRecord.fromJson(
      (jsonDecode(utf8.decode(document.json)) as Map).cast<String, dynamic>(),
    );
    if (record.profileId != document.profileId ||
        record.ruleId != document.ruleId ||
        record.writeId != document.writeId ||
        record.updatedAtMs != document.updatedAtMs) {
      throw const FormatException('saved draft content differs from its owner');
    }
    return record;
  }

  @override
  Future<List<RuleDraftRecord>> list(String profileId) => _serial(() async {
        final documents = await _client.readRuleDrafts(profileId);
        if (documents.map((document) => document.ruleId).toSet().length !=
                documents.length ||
            documents.any((document) => document.profileId != profileId)) {
          throw const FormatException('duplicate saved rule draft slot');
        }
        // A list refresh is observation, not an editor checkout. It must not
        // advance the conditional-write baseline of an already open draft.
        return documents
            .where((document) => !isPersistentRepairDraftKey(document.ruleId))
            .map((document) => _decode(document, profileId: profileId))
            .toList(growable: false);
      });

  @override
  Future<RuleDraftRecord?> load(String profileId, String ruleId) =>
      _serial(() async {
        final documents =
            await _client.readRuleDrafts(profileId, ruleId: ruleId);
        if (documents.length > 1) {
          throw const FormatException('duplicate saved rule draft');
        }
        if (documents.isEmpty) {
          _observedWrites[(profileId, ruleId)] = '';
          return null;
        }
        final record =
            _decode(documents.single, profileId: profileId, ruleId: ruleId);
        _observedWrites[(profileId, ruleId)] = record.writeId;
        return record;
      });

  @override
  Future<void> save(RuleDraftRecord record) => _serial(() async {
        final key = (record.profileId, record.ruleId);
        if (!_observedWrites.containsKey(key)) {
          final current = await _client.readRuleDrafts(record.profileId,
              ruleId: record.ruleId);
          if (current.length > 1) {
            throw const FormatException('duplicate saved rule draft');
          }
          _observedWrites[key] = current.isEmpty
              ? ''
              : _decode(current.single,
                      profileId: record.profileId, ruleId: record.ruleId)
                  .writeId;
        }
        final encoded = utf8.encode(jsonEncode(record.toJson()));
        if (encoded.length > 48 * 1024) {
          throw const FormatException('rule draft exceeds 48 KiB');
        }
        await _client.writeRuleDraft(
            RuleDraftDocumentView(
                profileId: record.profileId,
                ruleId: record.ruleId,
                writeId: record.writeId,
                updatedAtMs: record.updatedAtMs,
                json: encoded),
            _observedWrites[key]!);
        _observedWrites[key] = record.writeId;
      });

  @override
  Future<void> remove(
          String profileId, String ruleId, String expectedWriteId) =>
      _serial(() async {
        await _client.deleteRuleDraft(profileId, ruleId, expectedWriteId);
        if (_observedWrites[(profileId, ruleId)] == expectedWriteId) {
          _observedWrites[(profileId, ruleId)] = '';
        }
      });
}
