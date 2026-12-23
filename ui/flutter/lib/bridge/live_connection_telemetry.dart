import 'models/runtime_models.dart';

enum LiveConnectionCloseResult { closed, alreadyClosed, failed }

enum LiveConnectionsCloseResult { closed, partial, error }

bool matchesConnectionProducer(
    RuntimeObservationView observation, String epoch) {
  final provenance = observation.provenance;
  return provenance != null &&
      epoch ==
          '${provenance.producerOpaqueId}:${provenance.producerGeneration}';
}

typedef LiveThroughputSample = ({int upBytesPerSec, int downBytesPerSec});

typedef AndroidConnectionOwnerView = ({
  int uid,
  String? packageName,
  String? label,
});

/// Presentation data from one capture of the current connection monitor.
class LiveConnectionTelemetrySnapshot {
  const LiveConnectionTelemetrySnapshot({
    required this.producerEpoch,
    required this.capturedMs,
    this.throughput,
    this.sessionTraffic,
    this.owners = const {},
    this.activeCount,
    this.observationReports,
    this.connections = const {},
    this.movingConnections = const {},
  });

  final String producerEpoch;
  final int capturedMs;
  final LiveThroughputSample? throughput;
  final ({int upload, int download})? sessionTraffic;
  int? get sessionUpload => sessionTraffic?.upload;
  int? get sessionDownload => sessionTraffic?.download;
  final int? activeCount;

  /// Acknowledged monitor batches for this producer. Missing on older hosts.
  /// A short connection may never appear in [connections].
  final int? observationReports;
  final Map<String, ({int upload, int download})> connections;
  final Set<String> movingConnections;
  final Map<String, AndroidConnectionOwnerView> owners;

  ({int upload, int download})? countersFor(RuntimeObservationView row) {
    if (!row.active || !matches(row)) return null;
    final live = connections[row.id];
    // The Core read can be newer than the last desktop event.
    return live != null &&
            live.upload >= row.uploadBytes &&
            live.download >= row.downloadBytes
        ? live
        : null;
  }

  int? packetSampleFor(RuntimeObservationView row) =>
      row.active && matches(row) && movingConnections.contains(row.id)
          ? capturedMs * 1000000
          : null;

  AndroidConnectionOwnerView? ownerFor(RuntimeObservationView observation) {
    return observation.active && matches(observation)
        ? owners[observation.id]
        : null;
  }

  bool matches(RuntimeObservationView observation) =>
      matchesConnectionProducer(observation, producerEpoch);
}

final class AndroidLiveConnectionTelemetry
    extends LiveConnectionTelemetrySnapshot {
  const AndroidLiveConnectionTelemetry({
    required super.producerEpoch,
    required super.capturedMs,
    super.throughput,
    super.sessionTraffic,
    super.owners,
    super.activeCount,
  });

  static final _epoch = RegExp(r'^rm1:[0-9a-f]{32}:[1-9][0-9]*$');
  static final _id = RegExp(r'^connection-[0-9a-f]{64}$');
  static final _package =
      RegExp(r'^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$');
  static final _control = RegExp(r'[\x00-\x1f\x7f-\x9f]');

  static AndroidLiveConnectionTelemetry? decode(Object? message) {
    if (message
        case {
          'producerEpoch': final String epoch,
          'capturedMs': final int captured,
          'hasTraffic': final bool hasTraffic,
          'upload': final int upload,
          'download': final int download,
          'owners': final Map rows,
        }
        when _epoch.hasMatch(epoch) &&
            captured >= 0 &&
            upload >= 0 &&
            download >= 0 &&
            rows.length <= 512) {
      final owners = <String, AndroidConnectionOwnerView>{};
      rows.forEach((id, row) {
        if (id is! String || !_id.hasMatch(id)) return;
        if (row case [final int uid, final String name, final String label]
            when uid > 0 && uid <= 0x7fffffff) {
          final package =
              name.length <= 255 && _package.hasMatch(name) ? name : null;
          owners[id] = (
            uid: uid,
            packageName: package,
            label: package != null &&
                    label.length <= 200 &&
                    !_control.hasMatch(label) &&
                    label.trim().isNotEmpty
                ? label.trim()
                : null,
          );
        }
      });
      return AndroidLiveConnectionTelemetry(
        producerEpoch: epoch,
        capturedMs: captured,
        activeCount: switch (message) {
          {'activeCount': final int count} when count >= 0 => count,
          _ => null,
        },
        sessionTraffic: switch (message) {
          {'sessionUpload': final int up, 'sessionDownload': final int down}
              when up >= 0 && down >= 0 =>
            (upload: up, download: down),
          _ => null,
        },
        throughput: hasTraffic
            ? (upBytesPerSec: upload, downBytesPerSec: download)
            : null,
        owners: Map.unmodifiable(owners),
      );
    }
    return null;
  }
}
