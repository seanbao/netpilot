import 'models/runtime_models.dart';

enum LiveConnectionCloseResult { closed, alreadyClosed, failed }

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

/// Optional Android presentation data from the current native monitor.
final class AndroidLiveConnectionTelemetry {
  const AndroidLiveConnectionTelemetry({
    required this.producerEpoch,
    required this.capturedMs,
    this.throughput,
    this.sessionTraffic,
    this.owners = const {},
  });

  final String producerEpoch;
  final int capturedMs;
  final LiveThroughputSample? throughput;
  final ({int upload, int download})? sessionTraffic;
  final Map<String, AndroidConnectionOwnerView> owners;

  AndroidConnectionOwnerView? ownerFor(RuntimeObservationView observation) {
    return observation.active && matches(observation)
        ? owners[observation.id]
        : null;
  }

  bool matches(RuntimeObservationView observation) =>
      matchesConnectionProducer(observation, producerEpoch);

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
