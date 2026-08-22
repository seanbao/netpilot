import '../bridge/models.dart';

enum RuntimeTrafficShape {
  noTraffic,
  uploadOnly,
  downloadOnly,
  bidirectional,
}

enum RuntimeTransport {
  tcp,
  udp,
  unknown,
}

RuntimeTransport runtimeTransport(RuntimeObservationView observation) =>
    switch (observation.network.toLowerCase()) {
      'tcp' => RuntimeTransport.tcp,
      'udp' => RuntimeTransport.udp,
      _ => RuntimeTransport.unknown,
    };

RuntimeTrafficShape runtimeTrafficShape(RuntimeObservationView observation) {
  final hasUpload = observation.uploadBytes > 0;
  final hasDownload = observation.downloadBytes > 0;
  if (hasUpload && hasDownload) return RuntimeTrafficShape.bidirectional;
  if (hasUpload) return RuntimeTrafficShape.uploadOnly;
  if (hasDownload) return RuntimeTrafficShape.downloadOnly;
  return RuntimeTrafficShape.noTraffic;
}

final class RuntimeTrafficSummary {
  const RuntimeTrafficSummary({
    required this.total,
    required this.activeUploadOnly,
    required this.closedUploadOnly,
    required this.downloadOnly,
    required this.bidirectional,
    required this.noTraffic,
    required this.tcp,
    required this.udp,
    required this.unknownTransport,
  });

  final int total;
  final int activeUploadOnly;
  final int closedUploadOnly;
  final int downloadOnly;
  final int bidirectional;
  final int noTraffic;
  final int tcp;
  final int udp;
  final int unknownTransport;

  int get uploadOnly => activeUploadOnly + closedUploadOnly;

  static const empty = RuntimeTrafficSummary(
    total: 0,
    activeUploadOnly: 0,
    closedUploadOnly: 0,
    downloadOnly: 0,
    bidirectional: 0,
    noTraffic: 0,
    tcp: 0,
    udp: 0,
    unknownTransport: 0,
  );
}

RuntimeTrafficSummary summarizeRuntimeTraffic(
  Iterable<RuntimeObservationView> observations,
) {
  var total = 0;
  var activeUploadOnly = 0;
  var closedUploadOnly = 0;
  var downloadOnly = 0;
  var bidirectional = 0;
  var noTraffic = 0;
  var tcp = 0;
  var udp = 0;
  var unknownTransport = 0;
  for (final observation in observations) {
    total++;
    switch (runtimeTransport(observation)) {
      case RuntimeTransport.tcp:
        tcp++;
      case RuntimeTransport.udp:
        udp++;
      case RuntimeTransport.unknown:
        unknownTransport++;
    }
    switch (runtimeTrafficShape(observation)) {
      case RuntimeTrafficShape.uploadOnly:
        if (observation.active) {
          activeUploadOnly++;
        } else {
          closedUploadOnly++;
        }
        break;
      case RuntimeTrafficShape.downloadOnly:
        downloadOnly++;
        break;
      case RuntimeTrafficShape.bidirectional:
        bidirectional++;
        break;
      case RuntimeTrafficShape.noTraffic:
        noTraffic++;
        break;
    }
  }
  return RuntimeTrafficSummary(
    total: total,
    activeUploadOnly: activeUploadOnly,
    closedUploadOnly: closedUploadOnly,
    downloadOnly: downloadOnly,
    bidirectional: bidirectional,
    noTraffic: noTraffic,
    tcp: tcp,
    udp: udp,
    unknownTransport: unknownTransport,
  );
}
