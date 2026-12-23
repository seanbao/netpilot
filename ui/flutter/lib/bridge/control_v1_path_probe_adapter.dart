import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;

import 'models.dart';
import 'runtime_helpers.dart';

const int controlV1PathProbeDefaultMaxPaths = 16;
const int controlV1PathProbeMaxPaths = 64;
const int controlV1PathProbeMinTimeoutMs = 1000;
const int controlV1PathProbeMaxTimeoutMs = 30000;
const Duration controlV1PathProbeMaxBudget = Duration(seconds: 120);

Duration controlV1PathProbeTimeout(int timeoutMs, int maxPaths) {
  final budgetMs = timeoutMs * maxPaths + 5000;
  final boundedMs = budgetMs.clamp(
    10000,
    controlV1PathProbeMaxBudget.inMilliseconds,
  );
  return Duration(milliseconds: boundedMs);
}

typedef ControlV1PathProbeExecutor = Future<pb.ProbePathsResponse> Function(
  pb.ProbePathsRequest request,
);

pb.ProbePathsRequest controlV1PathProbeRequest({
  required String profileId,
  required String url,
  required int timeoutMs,
  required String expected,
  required bool recordSamples,
  int maxPaths = controlV1PathProbeDefaultMaxPaths,
}) {
  _requireCanonicalOptional(profileId, 'profileId');
  _requireCanonicalOptional(expected, 'expected');
  if (url.isNotEmpty) {
    _requireCanonicalOptional(url, 'url');
    final parsed = Uri.tryParse(url);
    if (parsed == null ||
        (parsed.scheme != 'http' && parsed.scheme != 'https') ||
        parsed.host.isEmpty) {
      throw ArgumentError.value(
          url, 'url', 'must be an HTTP(S) URL with a host');
    }
  }
  if (timeoutMs < controlV1PathProbeMinTimeoutMs ||
      timeoutMs > controlV1PathProbeMaxTimeoutMs) {
    throw RangeError.range(
      timeoutMs,
      controlV1PathProbeMinTimeoutMs,
      controlV1PathProbeMaxTimeoutMs,
      'timeoutMs',
    );
  }
  if (maxPaths < 1 || maxPaths > controlV1PathProbeMaxPaths) {
    throw RangeError.range(maxPaths, 1, controlV1PathProbeMaxPaths, 'maxPaths');
  }
  return pb.ProbePathsRequest(
    profileId: profileId.isEmpty ? null : profileId,
    url: url.isEmpty ? null : url,
    timeoutMs: timeoutMs,
    expected: expected.isEmpty ? null : expected,
    recordSamples: recordSamples,
    maxPaths: maxPaths,
  );
}

PathProbeResultView controlV1PathProbeResultView(
  pb.ProbePathsResponse response, {
  pb.ProbePathsRequest? request,
}) {
  _validateResponsePresence(response);
  _validateResponseIdentity(response);
  if (request != null) {
    _validateResponseAgainstRequest(response, request);
  }

  final source = _pathSource(response.pathSource);
  final manual = response.recordSamples;
  final expectedMode = manual
      ? pb.PathProbeSampleMode.PATH_PROBE_SAMPLE_MODE_MANUAL
      : pb.PathProbeSampleMode.PATH_PROBE_SAMPLE_MODE_STARTUP_SELF_TEST;
  final provenance = _pathProbeProvenance(response.provenance);
  final expectedProducerKind = manual ? 'manual_probe' : 'startup_self_test';
  if (response.sampleMode != expectedMode ||
      provenance.profileId != response.profileId ||
      provenance.producerKind != expectedProducerKind ||
      response.pathCount != response.results.length ||
      response.pathCount > response.maxPaths ||
      response.pathCountTotal < response.pathCount ||
      response.pathsTruncated !=
          (response.pathCount < response.pathCountTotal) ||
      response.sampleCount != (manual ? response.results.length : 0)) {
    throw const FormatException(
      'path probe response has inconsistent counts or modes',
    );
  }
  if (!manual &&
      (response.samplesRecorded ||
          response.sampleError.isNotEmpty ||
          response.cacheUpdated ||
          response.reloadRequested)) {
    throw const FormatException(
      'path probe response records side effects for disabled sampling',
    );
  }
  if (response.samplesRecorded &&
      (response.sampleCount == 0 || response.sampleError.isNotEmpty)) {
    throw const FormatException(
      'path probe response contradicts successful sample recording',
    );
  }
  if ((response.cacheUpdated && !response.samplesRecorded) ||
      (response.reloadRequested && !response.cacheUpdated)) {
    throw const FormatException(
      'path probe response has an invalid cache or reload transition',
    );
  }

  final items = response.results
      .map((result) => _pathProbeItem(result, response.expected))
      .toList(growable: false);
  return PathProbeResultView(
    profileId: response.profileId,
    url: response.url,
    expected: response.expected,
    pathSource: source,
    recordSamples: response.recordSamples,
    samplesRecorded: response.samplesRecorded,
    sampleCount: response.sampleCount,
    sampleError: response.sampleError,
    cacheUpdated: response.cacheUpdated,
    reloadRequested: response.reloadRequested,
    pathCountTotal: response.pathCountTotal,
    maxPaths: response.maxPaths,
    pathsTruncated: response.pathsTruncated,
    results: items,
    provenance: provenance,
  );
}

final class ControlV1PathProbeAdapter {
  const ControlV1PathProbeAdapter(this._execute);

  final ControlV1PathProbeExecutor _execute;

  Future<PathProbeResultView> probe({
    required String profileId,
    required String url,
    required int timeoutMs,
    required String expected,
    required bool recordSamples,
    int maxPaths = controlV1PathProbeDefaultMaxPaths,
  }) async {
    final request = controlV1PathProbeRequest(
      profileId: profileId,
      url: url,
      timeoutMs: timeoutMs,
      expected: expected,
      recordSamples: recordSamples,
      maxPaths: maxPaths,
    );
    final response = await _execute(request);
    return controlV1PathProbeResultView(response, request: request);
  }
}

void _validateResponsePresence(pb.ProbePathsResponse response) {
  if (!response.hasProfileId() ||
      !response.hasUrl() ||
      !response.hasTimeoutMs() ||
      !response.hasExpected() ||
      !response.hasPathSource() ||
      !response.hasPathCount() ||
      !response.hasPathCountTotal() ||
      !response.hasMaxPaths() ||
      !response.hasPathsTruncated() ||
      !response.hasRecordSamples() ||
      !response.hasSampleMode() ||
      !response.hasSamplesRecorded() ||
      !response.hasSampleCount() ||
      !response.hasSampleError() ||
      !response.hasCacheUpdated() ||
      !response.hasReloadRequested() ||
      !response.hasProvenance()) {
    throw const FormatException(
      'path probe response omitted required field presence',
    );
  }
}

RuntimeEvidenceProvenanceView _pathProbeProvenance(
  pb.RuntimeEvidenceProvenance provenance,
) {
  if (!provenance.hasTunnelSession() ||
      !provenance.tunnelSession.hasRef() ||
      !provenance.hasTunnelArtifact() ||
      !provenance.tunnelArtifact.hasSourceStateVersion() ||
      !provenance.tunnelArtifact.hasSmartRouting() ||
      !provenance.hasProducer()) {
    throw const FormatException(
      'path probe provenance omitted required fields',
    );
  }
  final producerKind = switch (provenance.producer.kind) {
    pb.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE =>
      'manual_probe',
    pb.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST =>
      'startup_self_test',
    _ => throw const FormatException(
        'path probe provenance producer kind is invalid',
      ),
  };
  return RuntimeEvidenceProvenanceView(
    profileId: provenance.profileId,
    tunnelSession: TunnelSessionCursorView(
      opaqueId: provenance.tunnelSession.ref.opaqueId,
      generation: provenance.tunnelSession.ref.generation.toInt(),
      revision: provenance.tunnelSession.revision.toInt(),
      updatedAt: provenance.tunnelSession.updatedUnixMs.toInt(),
    ),
    tunnelArtifact: TunnelArtifactIdentityView(
      configSha256: provenance.tunnelArtifact.configSha256,
      sourceStateVersion: CoreStateVersionView(
        lineage: provenance.tunnelArtifact.sourceStateVersion.lineage,
        generation:
            provenance.tunnelArtifact.sourceStateVersion.generation.toInt(),
      ),
      smartRouting: provenance.tunnelArtifact.smartRouting,
      routingPolicySha256: provenance.tunnelArtifact.routingPolicySha256,
    ),
    producerOpaqueId: provenance.producer.opaqueId,
    producerGeneration: provenance.producer.generation.toInt(),
    producerKind: producerKind,
  );
}

void _validateResponseIdentity(pb.ProbePathsResponse response) {
  final uri = Uri.tryParse(response.url);
  if (response.profileId.trim().isEmpty ||
      response.profileId != response.profileId.trim() ||
      uri == null ||
      (uri.scheme != 'http' && uri.scheme != 'https') ||
      uri.host.isEmpty ||
      response.expected.trim().isEmpty ||
      response.expected != response.expected.trim() ||
      response.timeoutMs < controlV1PathProbeMinTimeoutMs ||
      response.timeoutMs > controlV1PathProbeMaxTimeoutMs ||
      response.maxPaths < 1 ||
      response.maxPaths > controlV1PathProbeMaxPaths) {
    throw const FormatException(
      'path probe response has invalid identity or bounds',
    );
  }
}

void _validateResponseAgainstRequest(
  pb.ProbePathsResponse response,
  pb.ProbePathsRequest request,
) {
  if ((request.hasProfileId() && response.profileId != request.profileId) ||
      (request.hasUrl() && response.url != request.url) ||
      response.timeoutMs != request.timeoutMs ||
      response.maxPaths != request.maxPaths ||
      response.recordSamples != request.recordSamples ||
      (request.hasExpected() &&
          request.expected.toLowerCase() != 'auto' &&
          response.expected != request.expected)) {
    throw const FormatException(
      'path probe response contradicts its typed request',
    );
  }
}

PathProbeItemView _pathProbeItem(
  pb.PathProbeResult result,
  String responseExpected,
) {
  if (!result.hasPath() ||
      !result.hasTag() ||
      !result.hasElapsedMs() ||
      !result.hasOk() ||
      !result.hasExpected()) {
    throw const FormatException(
      'path probe result omitted required field presence',
    );
  }
  final path = _pathRef(result.path);
  final expectedTag = path.type == 'direct' ? 'direct' : path.name;
  // Android reports Mihomo's built-in DIRECT tag over Control V1.
  final tag = path.type == 'direct' && result.tag == 'DIRECT'
      ? expectedTag
      : result.tag;
  if (tag != expectedTag ||
      result.expected != responseExpected ||
      result.elapsedMs.isNegative) {
    throw const FormatException(
      'path probe result contradicts its path or response',
    );
  }
  if (result.hasStatusCode() &&
      (result.statusCode < 100 || result.statusCode > 599)) {
    throw const FormatException('path probe result has an invalid status code');
  }
  if (result.hasDelayMs() &&
      (result.delayMs.isNegative || result.delayMs.toInt() > 0x7fffffff)) {
    throw const FormatException('path probe result has an invalid delay');
  }
  if (result.ok) {
    if (!result.hasDelayMs() || result.hasError()) {
      throw const FormatException(
        'successful path probe result has invalid optional fields',
      );
    }
  } else if (!result.hasError() || result.error.trim().isEmpty) {
    throw const FormatException(
      'failed path probe result omitted its error',
    );
  }
  return PathProbeItemView(
    path: path,
    tag: tag,
    ok: result.ok,
    delayMs: result.hasDelayMs() ? result.delayMs.toInt() : -1,
    statusCode: result.hasStatusCode() ? result.statusCode : 0,
    expected: result.expected,
    error: result.hasError() ? normalizePathProbeError(result.error) : '',
  );
}

PathRefView _pathRef(pb.PathRef source) {
  if (source.type == pb.PathType.PATH_TYPE_DIRECT) {
    if (source.name.isNotEmpty) {
      throw const FormatException('direct path must not have a name');
    }
    return PathRefView(type: 'direct', name: '');
  }
  if (source.type == pb.PathType.PATH_TYPE_PROXY_GROUP ||
      source.type == pb.PathType.PATH_TYPE_NODE) {
    if (source.name.trim().isEmpty || source.name != source.name.trim()) {
      throw const FormatException('named path omitted its canonical name');
    }
    return PathRefView(
      type: source.type == pb.PathType.PATH_TYPE_PROXY_GROUP
          ? 'proxy_group'
          : 'node',
      name: source.name,
    );
  }
  throw const FormatException('path probe result has an unsupported path type');
}

String _pathSource(pb.PathProbeSource source) {
  if (source == pb.PathProbeSource.PATH_PROBE_SOURCE_REQUEST) return 'request';
  if (source == pb.PathProbeSource.PATH_PROBE_SOURCE_AVAILABLE_PATHS) {
    return 'available_paths';
  }
  if (source == pb.PathProbeSource.PATH_PROBE_SOURCE_RULE_OVERLAY_FIXED) {
    return 'rule_overlay_fixed';
  }
  if (source == pb.PathProbeSource.PATH_PROBE_SOURCE_RULE_OVERLAY) {
    return 'rule_overlay';
  }
  if (source == pb.PathProbeSource.PATH_PROBE_SOURCE_RUNTIME_POLICY) {
    return 'runtime_policy';
  }
  if (source == pb.PathProbeSource.PATH_PROBE_SOURCE_UNAVAILABLE) {
    return 'unavailable';
  }
  throw const FormatException('path probe response has an unsupported source');
}

void _requireCanonicalOptional(String value, String field) {
  if (value.isNotEmpty && (value.trim().isEmpty || value != value.trim())) {
    throw ArgumentError.value(value, field, 'must be canonical or empty');
  }
}
