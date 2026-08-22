import 'dart:convert';
import 'dart:math';
import 'package:crypto/crypto.dart';
import '../bridge/daily_use_models.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import '../bridge/temporary_target_route_models.dart';
import '../bridge/scoped_persistent_repair_validation.dart';

const persistentRepairDraftPrefix = 'repair-scope-v1:';
bool isPersistentRepairDraftKey(String key) =>
    key.startsWith(persistentRepairDraftPrefix);

/// Editable text only. Never stores an observation, comparison, preview lease,
/// permission acknowledgement, mutation command or native execution authority.
class PersistentRepairDraft {
  PersistentRepairDraft(
      {required this.profileId,
      required this.configurationRevision,
      required pb.RuntimeTargetIdentity target,
      reads.PathRef? selectedPath,
      pb.RuntimeScopedPersistentPathRecipe? scopedRecipe,
      required List<String> fields,
      required this.customScope,
      required this.writeId,
      required this.updatedAtMs})
      : target = target.deepCopy()..freeze(),
        selectedPath = (selectedPath ?? reads.PathRef()).deepCopy()..freeze(),
        scopedRecipe =
            scopedRecipe == null ? null : (scopedRecipe.deepCopy()..freeze()),
        fields = List.unmodifiable(fields) {
    if (profileId.isEmpty ||
        utf8.encode(profileId).length > 128 ||
        !RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(configurationRevision) ||
        target.kind != 'domain' ||
        target.value.isEmpty ||
        utf8.encode(target.value).length > 253 ||
        target.port < 1 ||
        target.port > 65535 ||
        !['tcp', 'udp'].contains(target.protocol) ||
        !['any', 'ipv4', 'ipv6'].contains(target.family) ||
        fields.length != 4 ||
        !RegExp(r'^rdw1:[0-9a-f]{32}$').hasMatch(writeId) ||
        updatedAtMs <= 0) {
      throw const FormatException('invalid repair draft metadata');
    }
    if (this.scopedRecipe == null) {
      validateTemporaryTargetPath(this.selectedPath);
    } else {
      if (selectedPath != null) {
        throw const FormatException('mixed scoped draft path');
      }
      validateScopedPersistentRecipe(this.scopedRecipe!);
    }
    if (utf8.encode(jsonEncode(toJson())).length > 48 * 1024) {
      throw const FormatException(
          'repair draft exceeds private document capacity');
    }
  }
  final String profileId, configurationRevision, writeId;
  final pb.RuntimeTargetIdentity target;
  final reads.PathRef selectedPath;
  final pb.RuntimeScopedPersistentPathRecipe? scopedRecipe;
  final List<String> fields;
  final bool customScope;
  final int updatedAtMs;
  String get key => keyFor(profileId, target);
  static String keyFor(String profile, pb.RuntimeTargetIdentity target) =>
      '$persistentRepairDraftPrefix${sha256.convert(utf8.encode(jsonEncode([
            profile,
            target.kind,
            target.value,
            target.port,
            target.protocol,
            target.family
          ])))}';
  static String newWriteId() {
    final random = Random.secure();
    return 'rdw1:${List.generate(16, (_) => random.nextInt(256).toRadixString(16).padLeft(2, '0')).join()}';
  }

  Map<String, dynamic> toJson() => {
        'schema_version': scopedRecipe == null ? 1 : 2,
        'kind': 'persistent_repair_scope',
        'profile_id': profileId,
        'configuration_revision': configurationRevision,
        'write_id': writeId,
        'updated_at_ms': updatedAtMs,
        'target': {
          'kind': target.kind,
          'value': target.value,
          'port': target.port,
          'protocol': target.protocol,
          'family': target.family
        },
        'selected_path': {
          'type': selectedPath.type.value,
          'name': selectedPath.name
        },
        if (scopedRecipe != null)
          'scoped_recipe_bytes': base64Encode(scopedRecipe!.writeToBuffer()),
        'custom_scope': customScope,
        'fields': fields,
      };
  factory PersistentRepairDraft.fromJson(Map<String, dynamic> value) {
    final scoped = value['schema_version'] == 2;
    final keys = {
      'schema_version',
      'kind',
      'profile_id',
      'configuration_revision',
      'write_id',
      'updated_at_ms',
      'target',
      'selected_path',
      'custom_scope',
      'fields',
      if (scoped) 'scoped_recipe_bytes'
    };
    if (value.keys.toSet().difference(keys).isNotEmpty ||
        value.length != keys.length ||
        !{1, 2}.contains(value['schema_version']) ||
        value['kind'] != 'persistent_repair_scope') {
      throw const FormatException('unsupported repair draft fields');
    }
    final t = (value['target'] as Map).cast<String, dynamic>(),
        p = (value['selected_path'] as Map).cast<String, dynamic>();
    if (t.length != 5 ||
        t.keys.toSet().difference(
            {'kind', 'value', 'port', 'protocol', 'family'}).isNotEmpty ||
        p.length != 2 ||
        p.keys.toSet().difference({'type', 'name'}).isNotEmpty) {
      throw const FormatException('unsupported repair draft target');
    }
    final pathType = reads.PathType.valueOf(p['type'] as int);
    if (pathType == null) throw const FormatException('unknown draft path');
    if (scoped &&
        (pathType != reads.PathType.PATH_TYPE_UNSPECIFIED || p['name'] != '')) {
      throw const FormatException('scoped draft has a legacy path');
    }
    return PersistentRepairDraft(
        profileId: value['profile_id'] as String,
        configurationRevision: value['configuration_revision'] as String,
        target: pb.RuntimeTargetIdentity(
            kind: t['kind'] as String,
            value: t['value'] as String,
            port: t['port'] as int,
            protocol: t['protocol'] as String,
            family: t['family'] as String),
        selectedPath: scoped
            ? null
            : reads.PathRef(type: pathType, name: p['name'] as String),
        scopedRecipe: scoped
            ? pb.RuntimeScopedPersistentPathRecipe.fromBuffer(
                base64Decode(value['scoped_recipe_bytes'] as String))
            : null,
        fields: (value['fields'] as List).cast<String>(),
        customScope: value['custom_scope'] as bool,
        writeId: value['write_id'] as String,
        updatedAtMs: value['updated_at_ms'] as int);
  }
}

abstract interface class PersistentRepairDraftStore {
  Future<List<PersistentRepairDraft>> list(String profileId);
  Future<PersistentRepairDraft?> load(
      String profileId, pb.RuntimeTargetIdentity target);
  Future<void> save(PersistentRepairDraft draft,
      {required String expectedWriteId});
  Future<void> remove(PersistentRepairDraft draft);
}

/// Reuses the existing bounded, private Host document transport. Every editor
/// supplies its own exact CAS; listing cannot adopt a concurrent editor's write.
class HostPersistentRepairDraftStore implements PersistentRepairDraftStore {
  HostPersistentRepairDraftStore(this.client);
  final DailyUseClientPort client;
  PersistentRepairDraft _decode(RuleDraftDocumentView doc, String profileId) {
    if (doc.json.length > 48 * 1024 ||
        doc.profileId != profileId ||
        !isPersistentRepairDraftKey(doc.ruleId)) {
      throw const FormatException('foreign repair draft');
    }
    final draft = PersistentRepairDraft.fromJson(
        (jsonDecode(utf8.decode(doc.json)) as Map).cast<String, dynamic>());
    if (draft.profileId != profileId ||
        draft.key != doc.ruleId ||
        draft.writeId != doc.writeId ||
        draft.updatedAtMs != doc.updatedAtMs) {
      throw const FormatException('repair draft envelope mismatch');
    }
    return draft;
  }

  @override
  Future<List<PersistentRepairDraft>> list(String profileId) async {
    final docs = await client.readRuleDrafts(profileId);
    if (docs.length > 16 ||
        docs.map((v) => v.ruleId).toSet().length != docs.length ||
        docs.any((v) => v.profileId != profileId)) {
      throw const FormatException('invalid repair draft list');
    }
    return docs
        .where((v) => isPersistentRepairDraftKey(v.ruleId))
        .map((v) => _decode(v, profileId))
        .toList(growable: false);
  }

  @override
  Future<PersistentRepairDraft?> load(
      String profileId, pb.RuntimeTargetIdentity target) async {
    final key = PersistentRepairDraft.keyFor(profileId, target);
    final docs = await client.readRuleDrafts(profileId, ruleId: key);
    if (docs.length > 1 || docs.any((v) => v.ruleId != key)) {
      throw const FormatException('duplicate or foreign repair draft');
    }
    return docs.isEmpty ? null : _decode(docs.single, profileId);
  }

  @override
  Future<void> save(PersistentRepairDraft draft,
          {required String expectedWriteId}) =>
      client.writeRuleDraft(
          RuleDraftDocumentView(
              profileId: draft.profileId,
              ruleId: draft.key,
              writeId: draft.writeId,
              updatedAtMs: draft.updatedAtMs,
              json: utf8.encode(jsonEncode(draft.toJson()))),
          expectedWriteId);
  @override
  Future<void> remove(PersistentRepairDraft draft) =>
      client.deleteRuleDraft(draft.profileId, draft.key, draft.writeId);
}
