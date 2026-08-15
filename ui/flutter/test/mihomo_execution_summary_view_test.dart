import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_adapters.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/models.dart';

void main() {
  test('typed Mihomo execution summary round-trips without reading config YAML',
      () {
    final summary = MihomoExecutionSummaryView.fromJson({
      'tun_execution_mode': 'host_external_fd',
      'host_auto_route_enabled': true,
      'host_strict_route_enabled': false,
      'config_tun_enabled': false,
      'config_auto_route_enabled': false,
      'config_strict_route_enabled': false,
      'config_route_auto_detect_interface_enabled': false,
      'dns_hijack_enabled': true,
      'tun_stack': 'system',
      'tun_mtu': 9000,
      'route_rule_count': 12,
      'proxy_count': 4,
      'proxy_group_count': 2,
      'first_match_rule_target': 'AUTO',
    });

    expect(
      summary.tunExecutionMode,
      TunnelTunExecutionModeView.hostExternalFd,
    );
    expect(summary.configTunEnabled, isFalse);
    expect(summary.hostAutoRouteEnabled, isTrue);
    expect(summary.routeRuleCount, 12);
    expect(summary.firstMatchRuleTarget, 'AUTO');
    expect(
      MihomoExecutionSummaryView.fromJson(summary.toJson()).toJson(),
      summary.toJson(),
    );
  });

  test('typed Mihomo execution summary rejects unknown ownership and TUN shape',
      () {
    final valid = {
      'tun_execution_mode': 'host_external_fd',
      'dns_hijack_enabled': true,
      'tun_stack': 'system',
      'tun_mtu': 1500,
    };

    expect(
      () => MihomoExecutionSummaryView.fromJson({
        ...valid,
        'tun_execution_mode': 'engine_owned',
      }),
      throwsFormatException,
    );
    expect(
      () => MihomoExecutionSummaryView.fromJson({
        ...valid,
        'tun_stack': 'unknown',
      }),
      throwsFormatException,
    );
    expect(
      () => MihomoExecutionSummaryView.fromJson({
        ...valid,
        'tun_mtu': 0,
      }),
      throwsFormatException,
    );
  });

  test('OP109 adapter projects the typed Mihomo oneof without reading YAML',
      () {
    final result = controlV1TunnelArtifactCompileResult(
      reads.PrepareTunnelArtifactResponse(
        configYaml: 'this is deliberately not parsed as YAML',
        configHash: 'compiled-hash',
        executionSummary: reads.TunnelArtifactExecutionSummary(
          mihomo: reads.MihomoExecutionSummary(
            tunExecutionMode: reads.TunnelArtifactTunExecutionMode
                .TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD,
            hostAutoRouteEnabled: true,
            hostStrictRouteEnabled: true,
            configTunEnabled: false,
            configAutoRouteEnabled: false,
            configStrictRouteEnabled: false,
            configRouteAutoDetectInterfaceEnabled: false,
            dnsHijackEnabled: true,
            tunStack: 'system',
            tunMtu: 1500,
            routeRuleCount: 7,
            proxyCount: 3,
            proxyGroupCount: 2,
            firstMatchRuleTarget: 'AUTO',
          ),
        ),
      ),
    );

    expect(result.configYaml, 'this is deliberately not parsed as YAML');
    expect(
      result.executionSummary?.tunExecutionMode,
      TunnelTunExecutionModeView.hostExternalFd,
    );
    expect(result.executionSummary?.configTunEnabled, isFalse);
    expect(result.executionSummary?.hostAutoRouteEnabled, isTrue);
    expect(result.executionSummary?.firstMatchRuleTarget, 'AUTO');
    expect(result.executionSummary?.routeRuleCount, 7);
  });
}
