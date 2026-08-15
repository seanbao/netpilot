import '../bridge/models.dart';
import 'path_probe_coverage.dart';

enum ConnectionSelfTestState {
  unavailable,
  checking,
  notRun,
  allFailed,
  partialCoverage,
  hasResult,
}

class ConnectionSelfTestSummary {
  const ConnectionSelfTestSummary({
    required this.state,
    required this.canRun,
    required this.okCount,
    required this.testedCount,
    required this.totalCount,
    required this.coverageIncomplete,
    required this.url,
    required this.cacheUpdated,
    required this.reloadRequested,
    required this.previewItems,
  });

  final ConnectionSelfTestState state;
  final bool canRun;
  final int okCount;
  final int testedCount;
  final int totalCount;
  final bool coverageIncomplete;
  final String url;
  final bool cacheUpdated;
  final bool reloadRequested;
  final List<PathProbeItemView> previewItems;

  bool get allFailed => state == ConnectionSelfTestState.allFailed;
  bool get hasDetail => url.isNotEmpty;
}

ConnectionSelfTestSummary connectionSelfTestSummary({
  required TunnelStatusView tunnelStatus,
  required PathProbeResultView? result,
  required bool busy,
  required bool checking,
  int previewLimit = 3,
}) {
  final isRunning =
      tunnelStatus.lifecycle.state == TunnelLifecycleStateView.running;
  final items = result?.results ?? const <PathProbeItemView>[];
  final coverage = result == null ? null : PathProbeCoverage.fromResult(result);
  final okCount = coverage?.okCount ?? 0;
  final testedCount = coverage?.returnedCount ?? 0;
  final totalCount = coverage?.totalCount ?? 0;
  final coverageIncomplete = coverage?.incomplete ?? false;
  final state = _connectionSelfTestState(
    isRunning: isRunning,
    checking: checking,
    hasResult: result != null,
    testedCount: testedCount,
    okCount: okCount,
    coverageIncomplete: coverageIncomplete,
  );
  return ConnectionSelfTestSummary(
    state: state,
    canRun: !busy && !checking && isRunning,
    okCount: okCount,
    testedCount: testedCount,
    totalCount: totalCount,
    coverageIncomplete: coverageIncomplete,
    url: result?.url ?? '',
    cacheUpdated: result?.cacheUpdated ?? false,
    reloadRequested: result?.reloadRequested ?? false,
    previewItems: items.take(previewLimit).toList(growable: false),
  );
}

ConnectionSelfTestState _connectionSelfTestState({
  required bool isRunning,
  required bool checking,
  required bool hasResult,
  required int testedCount,
  required int okCount,
  required bool coverageIncomplete,
}) {
  if (!isRunning) {
    return ConnectionSelfTestState.unavailable;
  }
  if (checking && !hasResult) {
    return ConnectionSelfTestState.checking;
  }
  if (!hasResult) {
    return ConnectionSelfTestState.notRun;
  }
  if (testedCount > 0 && okCount == 0) {
    return ConnectionSelfTestState.allFailed;
  }
  if (coverageIncomplete) {
    return ConnectionSelfTestState.partialCoverage;
  }
  return ConnectionSelfTestState.hasResult;
}
