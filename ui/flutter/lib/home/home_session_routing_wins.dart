import '../bridge/live_connection_telemetry.dart';
import '../bridge/models/runtime_models.dart';
import 'fastest_route_observations.dart';
import 'home_network_scene.dart';

/// Counts each witnessed connection once, even after it leaves the native
/// monitor's retained window. Only the eight newest rows retain target data.
class HomeSessionRoutingWins {
  final _seen = <String>{};
  HomeNetworkScene? _lastScene;
  String? _epoch;
  List<FastestRouteObservation> recent = const [];
  int peakDownloadBps = 0;
  int get reroutes => _seen.length;
  bool matchesProducer(String? epoch) => _epoch == epoch;

  void clear() {
    _seen.clear();
    recent = const [];
    peakDownloadBps = 0;
    _lastScene = null;
    _epoch = null;
  }

  void observe(
      HomeNetworkScene scene, String? epoch, LiveThroughputSample? throughput) {
    if (_epoch != epoch) {
      clear();
      _epoch = epoch;
    }
    void recordPeak(int rate) {
      if (rate > peakDownloadBps) peakDownloadBps = rate;
    }

    if (throughput != null) recordPeak(throughput.downBytesPerSec * 8);
    if (identical(scene, _lastScene)) return;
    _lastScene = scene;
    final byConnection = {for (final win in recent) win.attempt: win};
    for (final line in scene.connections) {
      final row = line.observation;
      if (epoch != null && !matchesConnectionProducer(row, epoch)) continue;
      final transfer = line.transfer;
      if (transfer != null) {
        recordPeak((transfer.peakDownloadBytesPerSecond * 8).round());
      }
      if (row.routeSource != RuntimeRouteSource.netpilot) continue;
      final decision = row.routeDecision;
      final kind = switch (decision?.reason) {
        RuntimeRouteChangeReason.fallback =>
          FastestRouteObservationKind.fallback,
        RuntimeRouteChangeReason.transferComparison =>
          FastestRouteObservationKind.learned,
        _ => null,
      };
      if (kind == null || decision == null) continue;
      _seen.add(line.id);
      final at = row.lastEventAt * 1000;
      final previous = byConnection[line.id];
      if (previous != null && previous.at > at) continue;
      byConnection[line.id] = FastestRouteObservation(
        target: line.target,
        at: at,
        attempt: line.id,
        kind: kind,
        original: decision.originalLeaf.isEmpty
            ? decision.originalAdapter
            : decision.originalLeaf,
        exit: line.hops.lastOrNull,
        direct: line.hops.isEmpty ? null : line.direct,
        downloadBytesPerSec: transfer?.averageDownloadBytesPerSecond.round() ??
            previous?.downloadBytesPerSec,
      );
    }
    final latest = byConnection.values.toList()..sort(recentRoutingWinsFirst);
    recent = latest.take(fastestRouteObservationLimit).toList(growable: false);
  }
}
