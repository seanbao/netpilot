import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_path_probe_adapter.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;

void main() {
  test('typed path probe timeout preserves bounded per-path budget', () {
    expect(controlV1PathProbeTimeout(5000, 1), const Duration(seconds: 10));
    expect(controlV1PathProbeTimeout(5000, 4), const Duration(seconds: 25));
    expect(controlV1PathProbeTimeout(30000, 64), controlV1PathProbeMaxBudget);
  });

  test('typed request maps canonical fields and fixes the UI budget at 16', () {
    final request = controlV1PathProbeRequest(
      profileId: 'profile-1',
      url: 'https://www.google.com/generate_204',
      timeoutMs: 5000,
      expected: 'auto',
      recordSamples: true,
    );

    expect(request.profileId, 'profile-1');
    expect(request.url, 'https://www.google.com/generate_204');
    expect(request.timeoutMs, 5000);
    expect(request.expected, 'auto');
    expect(request.recordSamples, isTrue);
    expect(request.maxPaths, controlV1PathProbeDefaultMaxPaths);
    expect(request.hasMaxPaths(), isTrue);

    final defaults = controlV1PathProbeRequest(
      profileId: '',
      url: '',
      timeoutMs: 1000,
      expected: '',
      recordSamples: false,
      maxPaths: 64,
    );
    expect(defaults.hasProfileId(), isFalse);
    expect(defaults.hasUrl(), isFalse);
    expect(defaults.hasExpected(), isFalse);
    expect(defaults.hasTimeoutMs(), isTrue);
    expect(defaults.hasRecordSamples(), isTrue);
    expect(defaults.maxPaths, 64);
  });

  test('typed request rejects invalid budget timeout URL and canonical text',
      () {
    pb.ProbePathsRequest build({
      String profileId = 'profile-1',
      String url = 'https://example.com',
      int timeoutMs = 5000,
      int maxPaths = 16,
    }) {
      return controlV1PathProbeRequest(
        profileId: profileId,
        url: url,
        timeoutMs: timeoutMs,
        expected: 'auto',
        recordSamples: true,
        maxPaths: maxPaths,
      );
    }

    expect(() => build(maxPaths: 0), throwsRangeError);
    expect(() => build(maxPaths: 65), throwsRangeError);
    expect(() => build(timeoutMs: 999), throwsRangeError);
    expect(() => build(timeoutMs: 30001), throwsRangeError);
    expect(() => build(url: 'ftp://example.com'), throwsArgumentError);
    expect(() => build(url: 'https:///missing-host'), throwsArgumentError);
    expect(() => build(profileId: ' profile-1'), throwsArgumentError);
  });

  test('typed response preserves partial probe and sample report failures', () {
    final response = validResponse(
      samplesRecorded: false,
      sampleError: 'store offline',
    );

    final view = controlV1PathProbeResultView(response);

    expect(view.profileId, 'profile-1');
    expect(view.url, 'https://www.google.com/generate_204');
    expect(view.expected, '204');
    expect(view.pathSource, 'runtime_policy');
    expect(view.recordSamples, isTrue);
    expect(view.samplesRecorded, isFalse);
    expect(view.sampleCount, 2);
    expect(view.sampleError, 'store offline');
    expect(view.cacheUpdated, isFalse);
    expect(view.reloadRequested, isFalse);
    expect(view.pathCountTotal, 2);
    expect(view.maxPaths, 16);
    expect(view.pathsTruncated, isFalse);
    expect(view.results, hasLength(2));

    final failed = view.results.first;
    expect(failed.path.type, 'direct');
    expect(failed.tag, 'direct');
    expect(failed.ok, isFalse);
    expect(failed.delayMs, -1);
    expect(failed.statusCode, 503);
    expect(failed.error, 'probe URL unreachable through this path');

    final succeeded = view.results.last;
    expect(succeeded.path.type, 'proxy_group');
    expect(succeeded.path.name, 'Proxy');
    expect(succeeded.ok, isTrue);
    expect(succeeded.delayMs, 123);
    expect(succeeded.statusCode, 200);
    expect(succeeded.error, isEmpty);
  });

  test('typed response accepts the Android DIRECT tag alongside named paths',
      () {
    final response = validResponse();
    response.results.first.tag = 'DIRECT';

    final view = controlV1PathProbeResultView(response);

    expect(view.results.first.tag, 'direct');
    expect(view.results.last.tag, 'Proxy');
    expect(view.results.last.delayMs, 123);
  });

  test('adapter executes generated request and validates response correlation',
      () async {
    pb.ProbePathsRequest? captured;
    final adapter = ControlV1PathProbeAdapter((request) async {
      captured = request;
      return validResponse();
    });

    final view = await adapter.probe(
      profileId: 'profile-1',
      url: 'https://www.google.com/generate_204',
      timeoutMs: 5000,
      expected: 'auto',
      recordSamples: true,
    );

    expect(captured, isNotNull);
    expect(captured!.maxPaths, 16);
    expect(captured!.recordSamples, isTrue);
    expect(view.results, hasLength(2));

    final mismatched = ControlV1PathProbeAdapter((_) async {
      return validResponse()..maxPaths = 8;
    });
    await expectLater(
      mismatched.probe(
        profileId: 'profile-1',
        url: 'https://www.google.com/generate_204',
        timeoutMs: 5000,
        expected: 'auto',
        recordSamples: true,
      ),
      throwsFormatException,
    );
  });

  test('typed response rejects missing presence and inconsistent invariants',
      () {
    expect(
      () => controlV1PathProbeResultView(validResponse()..clearProfileId()),
      throwsFormatException,
    );
    expect(
      () => controlV1PathProbeResultView(validResponse()..pathCount = 1),
      throwsFormatException,
    );
    expect(
      () => controlV1PathProbeResultView(validResponse()..maxPaths = 0),
      throwsFormatException,
    );
    expect(
      () => controlV1PathProbeResultView(
        validResponse()..pathsTruncated = true,
      ),
      throwsFormatException,
    );
    expect(
      () => controlV1PathProbeResultView(
        validResponse()
          ..samplesRecorded = false
          ..cacheUpdated = true,
      ),
      throwsFormatException,
    );
    expect(
      () => controlV1PathProbeResultView(
        validResponse()
          ..cacheUpdated = false
          ..reloadRequested = true,
      ),
      throwsFormatException,
    );

    final missingDelay = validResponse();
    missingDelay.results.last.clearDelayMs();
    expect(
      () => controlV1PathProbeResultView(missingDelay),
      throwsFormatException,
    );

    final failedWithoutError = validResponse();
    failedWithoutError.results.first.clearError();
    expect(
      () => controlV1PathProbeResultView(failedWithoutError),
      throwsFormatException,
    );

    final mismatchedTag = validResponse();
    mismatchedTag.results.first.tag = 'other';
    expect(
      () => controlV1PathProbeResultView(mismatchedTag),
      throwsFormatException,
    );

    final unsupportedPath = validResponse();
    unsupportedPath.results.first.path.type = pb.PathType.PATH_TYPE_UNSPECIFIED;
    expect(
      () => controlV1PathProbeResultView(unsupportedPath),
      throwsFormatException,
    );
  });

  test('typed response maps every supported authoritative path source', () {
    final cases = <pb.PathProbeSource, String>{
      pb.PathProbeSource.PATH_PROBE_SOURCE_REQUEST: 'request',
      pb.PathProbeSource.PATH_PROBE_SOURCE_AVAILABLE_PATHS: 'available_paths',
      pb.PathProbeSource.PATH_PROBE_SOURCE_RULE_OVERLAY_FIXED:
          'rule_overlay_fixed',
      pb.PathProbeSource.PATH_PROBE_SOURCE_RULE_OVERLAY: 'rule_overlay',
      pb.PathProbeSource.PATH_PROBE_SOURCE_RUNTIME_POLICY: 'runtime_policy',
      pb.PathProbeSource.PATH_PROBE_SOURCE_UNAVAILABLE: 'unavailable',
    };

    for (final entry in cases.entries) {
      final view = controlV1PathProbeResultView(
        validResponse()..pathSource = entry.key,
      );
      expect(view.pathSource, entry.value);
    }
    expect(
      () => controlV1PathProbeResultView(
        validResponse()
          ..pathSource = pb.PathProbeSource.PATH_PROBE_SOURCE_UNSPECIFIED,
      ),
      throwsFormatException,
    );
  });
}

pb.ProbePathsResponse validResponse({
  bool samplesRecorded = true,
  String sampleError = '',
}) {
  return pb.ProbePathsResponse(
    profileId: 'profile-1',
    url: 'https://www.google.com/generate_204',
    timeoutMs: 5000,
    expected: '204',
    pathSource: pb.PathProbeSource.PATH_PROBE_SOURCE_RUNTIME_POLICY,
    pathCount: 2,
    pathCountTotal: 2,
    maxPaths: 16,
    pathsTruncated: false,
    recordSamples: true,
    sampleMode: pb.PathProbeSampleMode.PATH_PROBE_SAMPLE_MODE_MANUAL,
    samplesRecorded: samplesRecorded,
    sampleCount: 2,
    sampleError: sampleError,
    cacheUpdated: false,
    reloadRequested: false,
    provenance: _manualProbeProvenance(),
    results: [
      pb.PathProbeResult(
        path: pb.PathRef(type: pb.PathType.PATH_TYPE_DIRECT),
        tag: 'direct',
        elapsedMs: Int64(7),
        ok: false,
        expected: '204',
        statusCode: 503,
        error: '{"message":"An error occurred in the delay test"}',
      ),
      pb.PathProbeResult(
        path: pb.PathRef(
          type: pb.PathType.PATH_TYPE_PROXY_GROUP,
          name: 'Proxy',
        ),
        tag: 'Proxy',
        elapsedMs: Int64(9),
        ok: true,
        expected: '204',
        statusCode: 200,
        delayMs: Int64(123),
      ),
    ],
  );
}

pb.RuntimeEvidenceProvenance _manualProbeProvenance() =>
    pb.RuntimeEvidenceProvenance(
      profileId: 'profile-1',
      tunnelSession: pb.TunnelSessionCursor(
        ref: pb.TunnelSessionRef(
          opaqueId:
              '1111111111111111111111111111111111111111111111111111111111111111',
          generation: Int64(7),
        ),
        revision: Int64(3),
        updatedUnixMs: Int64(1700000000000),
      ),
      tunnelArtifact: pb.TunnelArtifactIdentity(
        configSha256:
            'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        sourceStateVersion: common.StateVersion(
          lineage: 's1:22222222222222222222222222222222',
          generation: Int64(12),
        ),
        smartRouting: true,
      ),
      producer: pb.RuntimeEvidenceProducerRef(
        opaqueId: 'mp1:33333333333333333333333333333333',
        generation: Int64(5),
        kind: pb.RuntimeEvidenceProducerKind
            .RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE,
      ),
    );
