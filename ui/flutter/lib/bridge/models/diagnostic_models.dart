import '../json_helpers.dart';
import '../runtime_helpers.dart';

import 'runtime_models.dart';

enum UiTelemetryDispositionView {
  accepted,
  persisted,
  coalesced,
  ended,
  alreadyEnded,
}

class UiTelemetryReceiptView {
  const UiTelemetryReceiptView({
    required this.sessionId,
    required this.acceptedSequence,
    required this.disposition,
    required this.acceptedUnixMs,
    this.durableSequence,
    this.endedSequence,
  });

  final String sessionId;
  final int acceptedSequence;
  final UiTelemetryDispositionView disposition;
  final int acceptedUnixMs;
  final int? durableSequence;
  final int? endedSequence;
}

class AndroidProcessExitView {
  const AndroidProcessExitView({
    required this.reason,
    required this.reasonCode,
    required this.timestamp,
    required this.importance,
    required this.status,
    required this.pssKb,
    required this.rssKb,
    required this.description,
  });

  final String reason;
  final int reasonCode;
  final int timestamp;
  final int importance;
  final int status;
  final int pssKb;
  final int rssKb;
  final String description;

  factory AndroidProcessExitView.fromJson(Map<String, dynamic> json) {
    return AndroidProcessExitView(
      reason: json['reason'] as String? ?? '',
      reasonCode: jsonInt(json['reason_code']),
      timestamp: jsonInt(json['timestamp']),
      importance: jsonInt(json['importance']),
      status: jsonInt(json['status']),
      pssKb: jsonInt(json['pss_kb']),
      rssKb: jsonInt(json['rss_kb']),
      description: json['description'] as String? ?? '',
    );
  }
}

class PathProbeResultView {
  PathProbeResultView({
    this.profileId = '',
    required this.url,
    required this.expected,
    required this.pathSource,
    required this.recordSamples,
    required this.samplesRecorded,
    required this.sampleCount,
    required this.sampleError,
    required this.cacheUpdated,
    required this.reloadRequested,
    required this.pathCountTotal,
    required this.maxPaths,
    required this.pathsTruncated,
    required List<PathProbeItemView> results,
    this.provenance,
  }) : results = List<PathProbeItemView>.unmodifiable(results);

  final String profileId;
  final String url;
  final String expected;
  final String pathSource;
  final bool recordSamples;
  final bool samplesRecorded;
  final int sampleCount;
  final String sampleError;
  final bool cacheUpdated;
  final bool reloadRequested;
  final int pathCountTotal;
  final int maxPaths;
  final bool pathsTruncated;
  final List<PathProbeItemView> results;
  final RuntimeEvidenceProvenanceView? provenance;

  PathProbeResultView? withoutGroupMeasurements() {
    final retained =
        results.where((item) => item.path.type != 'proxy_group').toList();
    if (retained.length == results.length) return this;
    if (retained.isEmpty) return null;
    return PathProbeResultView(
      profileId: profileId,
      url: url,
      expected: expected,
      pathSource: pathSource,
      recordSamples: recordSamples,
      samplesRecorded: samplesRecorded,
      sampleCount: sampleCount,
      sampleError: sampleError,
      cacheUpdated: cacheUpdated,
      reloadRequested: reloadRequested,
      pathCountTotal: pathCountTotal,
      maxPaths: maxPaths,
      pathsTruncated: pathsTruncated,
      results: retained,
      provenance: provenance,
    );
  }

  factory PathProbeResultView.fromJson(Map<String, dynamic> json) {
    return PathProbeResultView(
      profileId: json['profile_id'] as String? ?? '',
      url: json['url'] as String? ?? '',
      expected: json['expected'] as String? ?? '',
      pathSource: json['path_source'] as String? ?? 'available_paths',
      recordSamples: json['record_samples'] as bool? ?? true,
      samplesRecorded: json['samples_recorded'] as bool? ?? false,
      sampleCount: jsonInt(json['sample_count']),
      sampleError: json['sample_error'] as String? ?? '',
      cacheUpdated: json['cache_updated'] as bool? ?? false,
      reloadRequested: json['reload_requested'] as bool? ?? false,
      pathCountTotal: jsonInt(json['path_count_total']),
      maxPaths: jsonInt(json['max_paths']),
      pathsTruncated: json['paths_truncated'] as bool? ?? false,
      results:
          jsonMapList(json['results']).map(PathProbeItemView.fromJson).toList(),
      provenance: json['provenance'] == null
          ? null
          : RuntimeEvidenceProvenanceView.fromJson(json['provenance']),
    );
  }
}

class PathProbeItemView {
  PathProbeItemView({
    required this.path,
    required this.tag,
    required this.ok,
    required this.delayMs,
    required this.statusCode,
    required this.expected,
    required this.error,
  });

  final PathRefView path;
  final String tag;
  final bool ok;
  final int delayMs;
  final int statusCode;
  final String expected;
  final String error;

  factory PathProbeItemView.fromJson(Map<String, dynamic> json) {
    return PathProbeItemView(
      path: PathRefView.fromJson(
        (json['path'] as Map?)?.cast<String, dynamic>() ?? const {},
      ),
      tag: json['tag'] as String? ?? '',
      ok: json['ok'] as bool? ?? false,
      delayMs: json.containsKey('delay_ms') ? jsonInt(json['delay_ms']) : -1,
      statusCode: jsonInt(json['status_code']),
      expected: json['expected'] as String? ?? '',
      error: normalizePathProbeError(json['error'] as String? ?? ''),
    );
  }
}
