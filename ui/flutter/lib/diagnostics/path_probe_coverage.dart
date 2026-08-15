import '../bridge/models.dart';

class PathProbeCoverage {
  const PathProbeCoverage({
    required this.returnedCount,
    required this.totalCount,
    required this.okCount,
    required this.incomplete,
  });

  factory PathProbeCoverage.fromResult(PathProbeResultView result) {
    final returnedCount = result.results.length;
    final reportedTotal = result.pathCountTotal;
    final totalCount =
        reportedTotal > returnedCount ? reportedTotal : returnedCount;
    return PathProbeCoverage(
      returnedCount: returnedCount,
      totalCount: totalCount,
      okCount: result.results.where((item) => item.ok).length,
      incomplete: result.pathsTruncated || returnedCount < totalCount,
    );
  }

  final int returnedCount;
  final int totalCount;
  final int okCount;
  final bool incomplete;

  int get failedCount => returnedCount - okCount;
}
