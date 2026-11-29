import '../bridge/live_connection_telemetry.dart';
import '../bridge/models/runtime_models.dart';
import 'fastest_route_observations.dart';
import 'home_network_scene.dart';

/// Session totals outlive the native monitor's recent connection window.
class HomeSessionRoutingWins {
  static const _idLimit = 512;
  final _seen = <String>{};
  HomeNetworkScene? _lastScene;
  String? _epoch;
  List<FastestRouteObservation> recent = const [];
  int peakDownloadBps = 0;
  int _fallbacks = 0, _comparisons = 0, _authorized = 0;
  int get fallbacks => _fallbacks;
  int get comparisons => _comparisons;
  int get reroutes => _fallbacks + _comparisons + _authorized;
  int get retainedIdCount => _seen.length;
  bool matchesProducer(String? epoch) => _epoch == epoch;

  void clear() {
    _seen.clear();
    _fallbacks = _comparisons = _authorized = 0;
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
        RuntimeRouteChangeReason.unknown
            when decision!.grantSha256.isNotEmpty &&
                decision.originalAdapter.isNotEmpty =>
          FastestRouteObservationKind.authorized,
        _ => null,
      };
      if (kind == null || decision == null) continue;
      // Move every visible win to the newest end, including long-lived streams
      // that overlap many polls. Home requests at most 40 rows per snapshot.
      if (!_seen.remove(line.id)) {
        if (kind == FastestRouteObservationKind.fallback) {
          _fallbacks++;
        } else if (kind == FastestRouteObservationKind.learned) {
          _comparisons++;
        } else {
          _authorized++;
        }
        if (_seen.length == _idLimit) _seen.remove(_seen.first);
      }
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
