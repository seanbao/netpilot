import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/runtime_traffic_summary.dart';

void main() {
  test('traffic summary separates pending upload-only from closed suspect', () {
    final summary = summarizeRuntimeTraffic([
      _observation(state: 'active', network: 'tcp', upload: 10, download: 0),
      _observation(state: 'closed', network: 'tcp', upload: 20, download: 0),
      _observation(state: 'closed', network: 'udp', upload: 20, download: 30),
      _observation(state: 'closed', network: 'udp', upload: 0, download: 30),
      _observation(state: 'closed', network: '', upload: 0, download: 0),
    ]);

    expect(summary.total, 5);
    expect(summary.uploadOnly, 2);
    expect(summary.activeUploadOnly, 1);
    expect(summary.closedUploadOnly, 1);
    expect(summary.bidirectional, 1);
    expect(summary.downloadOnly, 1);
    expect(summary.noTraffic, 1);
    expect(summary.tcp, 2);
    expect(summary.udp, 2);
    expect(summary.unknownTransport, 1);
  });
}

RuntimeObservationView _observation({
  required String state,
  required String network,
  required int upload,
  required int download,
}) =>
    RuntimeObservationView(
      state: state,
      network: network,
      host: 'example.test',
      destination: '192.0.2.1:443',
      rule: '',
      outbound: 'DIRECT',
      outboundType: 'direct',
      chain: const ['DIRECT'],
      uploadBytes: upload,
      downloadBytes: download,
      createdAt: 1,
      observedAt: 2,
      closedAt: state == 'closed' ? 2 : 0,
      suspect: state == 'closed' && upload > 0 && download == 0,
      reason: '',
    );
