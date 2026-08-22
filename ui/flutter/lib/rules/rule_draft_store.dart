import 'dart:convert';

import '../bridge/control_v1_errors.dart';
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/models.dart';

/// App-private working data, never an applied rule or runtime authority.
abstract interface class RuleDraftStore {
  Future<List<RuleDraftRecord>> list(String profileId);
  Future<RuleDraftRecord?> load(String profileId, String ruleId);
  Future<void> save(RuleDraftRecord record);

  /// Delete only this saved write, so a late completion cannot erase a newer edit.
  Future<void> remove(String profileId, String ruleId, String expectedWriteId);
}

typedef RuleDraftBaselineProvider = RuleDraftBaseline? Function();

class RuleDraftBaseline {
  RuleDraftBaseline({
    required this.profileId,
    required this.configurationRevision,
    required this.profileContentSha256,
    required this.policySha256,
    required List<PathRefView> availablePaths,
    required this.originalRule,
    this.runtimePolicy,
  }) : availablePaths = List.unmodifiable(availablePaths);

  final String profileId;

  /// Opaque Core revision. Telemetry does not advance this value.
  final String configurationRevision;
  final String profileContentSha256;
  final String policySha256;
  final List<PathRefView> availablePaths;
  final RuleOverlayDraft? originalRule;
  final RuntimePolicyView? runtimePolicy;

  bool sameOwner(RuleDraftBaseline? other) =>
      other != null &&
      hasAuthority &&
      other.hasAuthority &&
      profileId == other.profileId &&
      configurationRevision == other.configurationRevision;

  bool get hasAuthority =>
      profileId.isNotEmpty && configurationRevision.isNotEmpty;

  bool ruleChangedFrom(RuleDraftBaseline previous) =>
      jsonEncode(originalRule?.toJson()) !=
      jsonEncode(previous.originalRule?.toJson());

  Map<String, dynamic> toJson() => {
        'profile_id': profileId,
        'configuration_revision': configurationRevision,
        'profile_content_sha256': profileContentSha256,
        'policy_sha256': policySha256,
        'available_paths': availablePaths.map((path) => path.toJson()).toList(),
        'original_rule': originalRule?.toJson(),
        if (runtimePolicy != null) 'runtime_policy': runtimePolicy!.toJson(),
      };

  factory RuleDraftBaseline.fromJson(Map<String, dynamic> json) {
    final value = RuleDraftBaseline(
      profileId: json['profile_id'] as String,
      configurationRevision: json['configuration_revision'] as String,
      profileContentSha256: json['profile_content_sha256'] as String,
      policySha256: json['policy_sha256'] as String,
      availablePaths: (json['available_paths'] as List)
          .map((path) => PathRefView.fromJson((path as Map).cast()))
          .toList(),
      runtimePolicy: json['runtime_policy'] == null
          ? null
          : RuntimePolicyView.fromJson((json['runtime_policy'] as Map).cast()),
      originalRule: json['original_rule'] == null
          ? null
          : RuleOverlayView.fromJson((json['original_rule'] as Map).cast())
              .toDraft(),
    );
    if (!value.hasAuthority) {
      throw const FormatException('rule draft has no configuration owner');
    }
    return value;
  }
}

class RuleDraftRecord {
  const RuleDraftRecord({
    required this.baseline,
    required this.input,
    required this.writeId,
    required this.updatedAtMs,
  });

  final RuleDraftBaseline baseline;
  final RuleOverlayDraft input;
  final String writeId;
  final int updatedAtMs;

  String get profileId => baseline.profileId;
  String get ruleId => input.id;

  Map<String, dynamic> toJson() => {
        'schema_version': 1,
        'baseline': baseline.toJson(),
        'input': input.toJson(),
        'write_id': writeId,
        'updated_at_ms': updatedAtMs,
      };

  factory RuleDraftRecord.fromJson(Map<String, dynamic> json) {
    if (json['schema_version'] != 1) {
      throw const FormatException('unsupported rule draft schema');
    }
    final value = RuleDraftRecord(
      baseline: RuleDraftBaseline.fromJson((json['baseline'] as Map).cast()),
      input: RuleOverlayView.fromJson((json['input'] as Map).cast()).toDraft(),
      writeId: json['write_id'] as String,
      updatedAtMs: json['updated_at_ms'] as int,
    );
    if (value.writeId.isEmpty || value.updatedAtMs <= 0) {
      throw const FormatException('rule draft write identity is invalid');
    }
    return value;
  }
}

/// One editor's mutable review, owned by its coordinator. A re-review never
/// changes Profile and requires a fresh user confirmation before adoption.
class RuleDraftSession {
  RuleDraftSession({
    required this.store,
    required this.currentBaseline,
    required RuleDraftBaseline baseline,
    required this.ruleId,
  }) : _reviewedBaseline = baseline;

  final RuleDraftStore store;
  final RuleDraftBaselineProvider currentBaseline;
  final String ruleId;
  RuleDraftBaseline _reviewedBaseline;
  RuleDraftRecord? lastSaved;
  RuleDraftRecord? _attempted;
  bool _attemptOutcomeUnknown = false;
  Future<void> _tail = Future.value();

  Future<T> _serial<T>(Future<T> Function() operation) {
    final result = _tail.then((_) => operation());
    _tail = result.then<void>((_) {}, onError: (Object _, StackTrace __) {});
    return result;
  }

  RuleDraftBaseline get reviewedBaseline => _reviewedBaseline;
  bool get isCurrent => _reviewedBaseline.sameOwner(currentBaseline());

  /// Last acknowledged input cannot settle a later attempted write.
  bool get hasUnacknowledgedWrite => _attempted != null;

  bool adoptReview(RuleDraftBaseline reviewed) {
    if (reviewed.profileId != _reviewedBaseline.profileId ||
        !reviewed.sameOwner(currentBaseline())) {
      return false;
    }
    _reviewedBaseline = reviewed;
    return true;
  }

  Future<RuleDraftRecord?> load() => _serial(() async {
        if (_attempted != null) {
          throw StateError(
              'recover the attempted draft write before reloading');
        }
        final record = await store.load(_reviewedBaseline.profileId, ruleId);
        if (record != null &&
            (record.profileId != _reviewedBaseline.profileId ||
                record.ruleId != ruleId)) {
          throw const FormatException('rule draft belongs to another editor');
        }
        lastSaved = record;
        if (record != null) _reviewedBaseline = record.baseline;
        return record;
      });

  Future<void> save(RuleDraftRecord record) => _serial(() async {
        if (record.profileId != _reviewedBaseline.profileId ||
            record.ruleId != ruleId) {
          throw const FormatException('rule draft belongs to another editor');
        }
        // Reject local size errors before owning an attempt: corrected input must
        // not be held behind a document the Host can never accept.
        if (utf8.encode(jsonEncode(record.toJson())).length > 48 * 1024) {
          throw const FormatException('rule draft exceeds 48 KiB');
        }
        // The record is immutable. If its acknowledgement was lost, the Host's
        // same-write-ID/same-JSON check can settle only this exact payload. A newer
        // edit waits behind that acknowledgement without adopting any fresh slot.
        if (_attempted != null) await _acknowledgeAttempt();
        if (identical(lastSaved, record)) return;
        _attempted = record;
        _attemptOutcomeUnknown = false;
        await _acknowledgeAttempt();
      });

  Future<void> _acknowledgeAttempt() async {
    final record = _attempted!;
    try {
      await store.save(record);
    } catch (error) {
      // A definitive first-attempt NACK proves that call did not write. After
      // a prior unknown outcome, a NACK to its replay cannot prove the original
      // call did not commit (Host clock validation precedes same-ID replay).
      // Neither kind of failure advances the CAS base or adopts a fresh slot.
      if (!_attemptOutcomeUnknown &&
          error is NetPilotControlV1Exception &&
          error.origin == common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST &&
          !error.retryable &&
          const {
            common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          }.contains(error.code)) {
        _attempted = null;
      } else {
        _attemptOutcomeUnknown = true;
      }
      rethrow;
    }
    lastSaved = record;
    _attempted = null;
    _attemptOutcomeUnknown = false;
  }

  Future<void> discard() => _serial(() async {
        // An unknown first write cannot be treated as an absent draft. Settle its
        // exact identity before deleting; a later writer still fails the Host CAS.
        if (_attempted != null) await _acknowledgeAttempt();
        final record = lastSaved;
        if (record == null) return;
        await store.remove(record.profileId, record.ruleId, record.writeId);
        if (identical(lastSaved, record)) lastSaved = null;
      });
}
