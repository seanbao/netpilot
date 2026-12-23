import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_adapters.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/diagnostic_export_policy.dart';
import 'package:netpilot/diagnostics/diagnostic_report.dart';

const _prefix = 'android_vpn_continuity_';

HostDiagnosticsView _read([pb.AndroidVpnContinuityDiagnostics? continuity]) {
  final response = pb.HostDiagnosticsResponse(
    diagnostics: pb.HostDiagnosticsSnapshot(
      android: pb.AndroidHostDiagnostics(vpnContinuity: continuity),
    ),
  );
  return controlV1HostDiagnosticsView(
    pb.HostDiagnosticsResponse.fromBuffer(response.writeToBuffer()),
  );
}

String _report(HostDiagnosticsView host, DiagnosticExportEvidenceLevel level) =>
    buildDiagnosticReport(DiagnosticReportInput(
      renderContext: DiagnosticReportRenderContextV1(
        strings: const AppStrings(AppLanguage.en),
        languageTag: 'en',
        evidenceLevel: level,
        runtimeObservationExportLimit: 5,
        runtimeMetricSampleExportLimit: 5,
        generatedAtUnixMs: 1800000000100,
      ),
      status: TunnelStatusView.stopped(),
      hostDiagnostics: host,
      profile: null,
      runtimeConfig: null,
      pathProbeResult: null,
      smartRouting: null,
      compiledWarnings: const [],
      compiledRuntimeRules: const [],
      notificationPermission: null,
    ));

pb.AndroidVpnContinuitySample _prior() => pb.AndroidVpnContinuitySample(
      sampledUnixMs: Int64(1799999999000),
      startedUnixMs: Int64(1799999991000),
      readerSupported: true,
      readerExited: true,
      tcpAcceptExited: true,
      readFailures: 18,
      tcpAcceptFailures: 7,
      readBatches: Int64(4294967301),
      awaitingUnderlay: true,
      awaitingPlan: false,
      underlayChanges: Int64(10),
      handoffExpired: Int64(11),
      handoffResumed: Int64(12),
      wakeRefreshes: Int64(13),
      dnsUdpReceived: Int64(90),
      dnsUdpWritten: Int64(59),
      dnsUdpDeadlines: Int64(14),
      dnsUdpWriteErrors: Int64(15),
      dnsUdpHandoffFailed: Int64(16),
      dnsUdpServerFailure: Int64(17),
    );

void main() {
  test('old and empty captures do not invent a listener', () {
    final old = _read();
    final empty = _read(pb.AndroidVpnContinuityDiagnostics());
    expect(old.android?.vpnContinuity, isNull);
    expect(empty.android?.vpnContinuity?.current, isNull);
    expect(empty.android?.vpnContinuity?.previous, isNull);
    for (final level in DiagnosticExportEvidenceLevel.values) {
      expect(_report(old, level), isNot(contains(_prefix)));
      expect(_report(empty, level), _report(old, level));
    }
  });

  test('previous alone remains history and cannot change current findings', () {
    final view = _read(pb.AndroidVpnContinuityDiagnostics(previous: _prior()));
    expect(view.android?.vpnContinuity?.current, isNull);
    expect(view.android?.vpnContinuity?.previous?.readBatches, 4294967301);
    expect(view.android?.vpnDataPlane, isNull);
    for (final level in DiagnosticExportEvidenceLevel.values) {
      final report = _report(view, level);
      expect(report, isNot(contains('android_vpn_continuity_current_')));
      final lines = report.split('\n');
      final evidence = lines.where((line) => line.startsWith(_prefix)).map(
          (line) => line.replaceFirst('android_vpn_continuity_previous_', ''));
      expect(
          evidence,
          unorderedEquals([
            'sampled_unix_ms=1799999999000',
            'started_unix_ms=1799999991000',
            'reader_supported=true',
            'reader_exited=true',
            'tcp_accept_exited=true',
            'read_failures=18',
            'tcp_accept_failures=7',
            'read_batches=4294967301',
            'awaiting_underlay=true',
            'awaiting_plan=false',
            'underlay_changes=10',
            'handoff_expired=11',
            'handoff_resumed=12',
            'wake_refreshes=13',
            'dns_udp_received=90',
            'dns_udp_written=59',
            'dns_udp_deadlines=14',
            'dns_udp_write_errors=15',
            'dns_udp_handoff_failed=16',
            'dns_udp_server_failure=17',
          ]));
      expect(lines.where((line) => !line.startsWith(_prefix)).join('\n'),
          _report(_read(), level));
    }
  });

  test('binary current and previous samples stay independent at both levels',
      () {
    final current = pb.AndroidVpnContinuitySample(
      sampledUnixMs: Int64(1800000000030),
      startedUnixMs: Int64(1800000000000),
      readerSupported: true,
      readBatches: Int64(4),
      awaitingPlan: true,
    );
    final view = _read(pb.AndroidVpnContinuityDiagnostics(
      current: current,
      previous: _prior(),
    ));
    expect(view.android?.vpnContinuity?.previous?.readerExited, isTrue);
    expect(view.android?.vpnContinuity?.current?.readerExited, isFalse);
    for (final level in DiagnosticExportEvidenceLevel.values) {
      final report = _report(view, level);
      final lines =
          report.split('\n').where((line) => line.startsWith(_prefix));
      expect(lines, hasLength(40));
      expect(
          lines,
          containsAll([
            'android_vpn_continuity_current_sampled_unix_ms=1800000000030',
            'android_vpn_continuity_current_read_batches=4',
            'android_vpn_continuity_current_reader_exited=false',
            'android_vpn_continuity_current_awaiting_plan=true',
            'android_vpn_continuity_current_dns_udp_deadlines=0',
            'android_vpn_continuity_previous_read_batches=4294967301',
            'android_vpn_continuity_previous_reader_exited=true',
          ]));
      final currentOnly =
          _read(pb.AndroidVpnContinuityDiagnostics(current: current));
      expect(_report(currentOnly, level),
          isNot(contains('android_vpn_continuity_previous_')));
    }
  });
}
