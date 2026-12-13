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
  int trials = 0;
  int get fallbacks => _fallbacks;
  int get comparisons => _comparisons;
  int get reroutes => _fallbacks + _comparisons + _authorized;
  int get retainedIdCount => _seen.length;
  bool matchesProducer(String? epoch) => _epoch == epoch;

  void clear() {
    _seen.clear();
    _fallbacks = _comparisons = _authorized = trials = 0;
    recent = const [];
    peakDownloadBps = 0;
    _lastScene = null;
    _epoch = null;
  }

  bool _remember(String id) {
    final fresh = !_seen.remove(id);
    if (_seen.length == _idLimit) _seen.remove(_seen.first);
    _seen.add(id);
    return fresh;
  }

  void observe(HomeNetworkScene scene, String? epoch) {
    // The same session may temporarily lose telemetry between foreground reads.
    epoch ??= _epoch;
    if (_epoch != epoch) {
      clear();
      _epoch = epoch;
    }
    void recordPeak(int rate) {
      if (rate > peakDownloadBps) peakDownloadBps = rate;
    }

    if (identical(scene, _lastScene)) return;
    _lastScene = scene;
    Map<String, FastestRouteObservation>? byConnection;
    for (final line in scene.connections) {
      final row = line.observation;
      if (epoch != null && !matchesConnectionProducer(row, epoch)) continue;
      final transfer = line.transfer;
      if (row.routeSource != RuntimeRouteSource.netpilot) continue;
      final decision = row.routeDecision;
      if (decision?.reason == RuntimeRouteChangeReason.trial) {
        if (_remember(line.id)) trials++;
        continue;
      }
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
      if (transfer != null) {
        recordPeak((transfer.peakDownloadBytesPerSecond * 8).round());
      }
      // Move every visible win to the newest end, including long-lived streams
      // that overlap many polls. Home requests at most 40 rows per snapshot.
      if (_remember(line.id)) {
        if (kind == FastestRouteObservationKind.fallback) {
          _fallbacks++;
        } else if (kind == FastestRouteObservationKind.learned) {
          _comparisons++;
        } else {
          _authorized++;
        }
      }
      final at = row.lastEventAt * 1000;
      byConnection ??= {for (final win in recent) win.attempt: win};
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
    if (byConnection == null) return;
    final latest = byConnection.values.toList()..sort(recentRoutingWinsFirst);
    recent = latest.take(fastestRouteObservationLimit).toList(growable: false);
  }
}
