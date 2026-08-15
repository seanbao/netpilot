import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/connection_self_test.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('marks self-test unavailable when tunnel is not running', () {
    final summary = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.stopped),
      result: null,
      busy: false,
      checking: false,
    );

    expect(summary.state, ConnectionSelfTestState.unavailable);
    expect(summary.canRun, isFalse);
    expect(summary.okCount, 0);
    expect(summary.totalCount, 0);
  });

  test('marks fresh running tunnel as not checked and runnable', () {
    final summary = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.running),
      result: null,
      busy: false,
      checking: false,
    );

    expect(summary.state, ConnectionSelfTestState.notRun);
    expect(summary.canRun, isTrue);
  });

  test('shows checking only before the first result exists', () {
    final firstCheck = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.running),
      result: null,
      busy: false,
      checking: true,
    );
    expect(firstCheck.state, ConnectionSelfTestState.checking);
    expect(firstCheck.canRun, isFalse);

    final withOldResult = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.running),
      result: probeResult([probeItem(ok: true)]),
      busy: false,
      checking: true,
    );
    expect(withOldResult.state, ConnectionSelfTestState.hasResult);
    expect(withOldResult.okCount, 1);
    expect(withOldResult.canRun, isFalse);
  });

  test('classifies all failed path probe results', () {
    final summary = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.running),
      result: probeResult([
        probeItem(ok: false),
        probeItem(ok: false),
      ]),
      busy: false,
      checking: false,
    );

    expect(summary.state, ConnectionSelfTestState.allFailed);
    expect(summary.allFailed, isTrue);
    expect(summary.okCount, 0);
    expect(summary.totalCount, 2);
  });

  test('summarizes partial success and probe details', () {
    final summary = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.running),
      result: probeResult(
        [
          probeItem(ok: true, delayMs: 101, pathName: 'Auto'),
          probeItem(ok: false, pathName: 'Proxy'),
          probeItem(ok: true, delayMs: 155, pathName: 'Fallback'),
          probeItem(ok: true, delayMs: 200, pathName: 'Extra'),
        ],
        url: 'https://example.com/generate_204',
        cacheUpdated: true,
        reloadRequested: true,
      ),
      busy: false,
      checking: false,
    );

    expect(summary.state, ConnectionSelfTestState.hasResult);
    expect(summary.okCount, 3);
    expect(summary.totalCount, 4);
    expect(summary.url, 'https://example.com/generate_204');
    expect(summary.cacheUpdated, isTrue);
    expect(summary.reloadRequested, isTrue);
    expect(summary.previewItems.map((item) => item.path.label), [
      'Auto',
      'Proxy',
      'Fallback',
    ]);
  });

  test('marks a truncated successful probe as incomplete coverage', () {
    final summary = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.running),
      result: probeResult(
        [probeItem(ok: true)],
        pathCountTotal: 2,
        maxPaths: 1,
        pathsTruncated: true,
      ),
      busy: false,
      checking: false,
    );

    expect(summary.state, ConnectionSelfTestState.partialCoverage);
    expect(summary.okCount, 1);
    expect(summary.testedCount, 1);
    expect(summary.totalCount, 2);
    expect(summary.coverageIncomplete, isTrue);
  });

  test('infers incomplete coverage when returned paths are below total', () {
    final summary = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.running),
      result: probeResult(
        [probeItem(ok: true)],
        pathCountTotal: 2,
        maxPaths: 2,
        pathsTruncated: false,
      ),
      busy: false,
      checking: false,
    );

    expect(summary.state, ConnectionSelfTestState.partialCoverage);
    expect(summary.testedCount, 1);
    expect(summary.totalCount, 2);
    expect(summary.coverageIncomplete, isTrue);
  });

  test('keeps truncated mixed results as partial coverage', () {
    final summary = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.running),
      result: probeResult(
        [
          probeItem(ok: true),
          probeItem(ok: false),
        ],
        pathCountTotal: 3,
        maxPaths: 2,
        pathsTruncated: true,
      ),
      busy: false,
      checking: false,
    );

    expect(summary.state, ConnectionSelfTestState.partialCoverage);
    expect(summary.okCount, 1);
    expect(summary.testedCount, 2);
    expect(summary.totalCount, 3);
  });

  test('keeps truncated all-failed results as failures', () {
    final summary = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.running),
      result: probeResult(
        [probeItem(ok: false)],
        pathCountTotal: 2,
        maxPaths: 1,
        pathsTruncated: true,
      ),
      busy: false,
      checking: false,
    );

    expect(summary.state, ConnectionSelfTestState.allFailed);
    expect(summary.allFailed, isTrue);
    expect(summary.coverageIncomplete, isTrue);
    expect(summary.testedCount, 1);
    expect(summary.totalCount, 2);
  });

  test('empty result remains a checked result instead of all-failed', () {
    final summary = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.running),
      result: probeResult(const []),
      busy: false,
      checking: false,
    );

    expect(summary.state, ConnectionSelfTestState.hasResult);
    expect(summary.allFailed, isFalse);
    expect(summary.okCount, 0);
    expect(summary.totalCount, 0);
  });

  test('busy state disables manual self-test without changing result state',
      () {
    final summary = connectionSelfTestSummary(
      tunnelStatus: tunnel(TunnelLifecycleStateView.running),
      result: probeResult([probeItem(ok: true)]),
      busy: true,
      checking: false,
    );

    expect(summary.state, ConnectionSelfTestState.hasResult);
    expect(summary.canRun, isFalse);
  });
}

TunnelStatusView tunnel(TunnelLifecycleStateView state) =>
    tunnelStatusFixture(state: state);

PathProbeResultView probeResult(
  List<PathProbeItemView> results, {
  String url = 'https://cp.cloudflare.com/generate_204',
  bool cacheUpdated = false,
  bool reloadRequested = false,
  int? pathCountTotal,
  int maxPaths = 0,
  bool pathsTruncated = false,
}) {
  return PathProbeResultView(
    url: url,
    expected: 'auto',
    pathSource: 'available_paths',
    recordSamples: false,
    samplesRecorded: false,
    sampleCount: 0,
    sampleError: '',
    cacheUpdated: cacheUpdated,
    reloadRequested: reloadRequested,
    pathCountTotal: pathCountTotal ?? results.length,
    maxPaths: maxPaths,
    pathsTruncated: pathsTruncated,
    results: results,
  );
}

PathProbeItemView probeItem({
  required bool ok,
  int delayMs = -1,
  String pathName = 'Proxy',
}) {
  return PathProbeItemView(
    path: PathRefView(type: 'selector', name: pathName),
    tag: pathName,
    ok: ok,
    delayMs: delayMs,
    statusCode: ok ? 200 : 0,
    expected: 'auto',
    error: ok ? '' : 'timeout',
  );
}
