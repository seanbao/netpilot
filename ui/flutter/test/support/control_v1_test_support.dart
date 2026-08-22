import 'dart:async';
import 'dart:typed_data';

import 'package:netpilot/bridge/control_v1_activity_request_adapter.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_diagnostics_export_adapter.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/control_v1_profile_file_adapter.dart';
import 'package:netpilot/bridge/control_v1_transport.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/host_control_coordinator.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/bridge/profile_catalog_loader.dart';
import 'package:netpilot/platform/android/android_control_v1_host_binding.dart';

common.TunnelArtifactHostExecutionCapability
    testTunnelArtifactHostExecutionCapability({
  common.Platform platform = common.Platform.PLATFORM_ANDROID,
  String capabilityId = 'netpilot.test.tun',
}) {
  return common.TunnelArtifactHostExecutionCapability(
    capabilityId: capabilityId,
    revision: 1,
    platform: platform,
    ingressMode:
        common.TunnelArtifactIngressMode.TUNNEL_ARTIFACT_INGRESS_MODE_TUN,
    tun: common.TunnelArtifactTunExecutionCapability(
      addresses: const ['172.19.0.1/30'],
      mtu: 9000,
      dnsCaptureMode: common
          .TunnelArtifactDNSCaptureMode.TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK,
      dnsAddresses: const ['172.19.0.2'],
      autoRoute: true,
      strictRoute: true,
      stack: 'system',
    ),
    routeAutoDetectInterface: true,
    ruleSetPolicy: common.TunnelArtifactRuleSetPolicy
        .TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE,
    ownerRuleResolution: common.TunnelArtifactOwnerRuleResolution
        .TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE,
  );
}

ControlV1HostBinding testControlV1HostBinding({
  NetPilotControlV1Exchange exchange = _unusedExchange,
  common.Platform platform = common.Platform.PLATFORM_ANDROID,
  String inlineProfileSourceName = 'test-inline',
  Duration negotiationTimeout = const Duration(seconds: 5),
}) {
  return ControlV1HostBinding(
    platform: platform,
    exchange: exchange,
    inlineProfileSourceName: inlineProfileSourceName,
    negotiationTimeout: negotiationTimeout,
    requiredOperations: androidControlV1RequiredOperations,
    optionalOperations: androidControlV1OptionalOperations,
  );
}

NetPilotControlV1Client testControlV1Client({
  required NetPilotControlV1Exchange exchange,
  common.Platform platform = common.Platform.PLATFORM_ANDROID,
  String clientName = 'netpilot-flutter-test',
  String clientVersion = '0.1.0',
  int Function()? nowMs,
  String Function()? requestId,
  Duration negotiationTimeout = const Duration(seconds: 5),
  ControlV1ActivityRequestNonce? activityRequestNonce,
  Future<void> Function(Duration delay)? activityRequestDelay,
  Duration activityRequestPollInterval = const Duration(seconds: 1),
  int activityRequestMaxQueries = controlV1ActivityRequestDefaultMaxQueries,
  int profileFileMaxQueries = controlV1ProfileFileDefaultMaxQueries,
  int diagnosticsExportMaxQueries = controlV1DiagnosticsExportDefaultMaxQueries,
  int profileCatalogPageSize = ProfileCatalogLoader.defaultPageSize,
}) {
  return NetPilotControlV1Client(
    hostBinding: testControlV1HostBinding(
      exchange: exchange,
      platform: platform,
      negotiationTimeout: negotiationTimeout,
    ),
    clientName: clientName,
    clientVersion: clientVersion,
    nowMs: nowMs,
    requestId: requestId,
    activityRequestNonce: activityRequestNonce,
    activityRequestDelay: activityRequestDelay,
    activityRequestPollInterval: activityRequestPollInterval,
    activityRequestMaxQueries: activityRequestMaxQueries,
    profileFileMaxQueries: profileFileMaxQueries,
    diagnosticsExportMaxQueries: diagnosticsExportMaxQueries,
    profileCatalogPageSize: profileCatalogPageSize,
  );
}

MockNetPilotControlV1Client testMockControlV1Client({
  MockControlBeforeStartTunnel? beforeStartTunnel,
  int profileCatalogPageSize = ProfileCatalogLoader.defaultPageSize,
}) {
  return MockNetPilotControlV1Client(
    hostBinding: testControlV1HostBinding(),
    beforeStartTunnel: beforeStartTunnel,
    profileCatalogPageSize: profileCatalogPageSize,
  );
}

NetPilotBridge testNetPilotBridge({
  NetPilotControlV1ClientPort? controlV1Client,
  HostControlCoordinator? hostControlCoordinator,
  String inlineProfileSourceName = 'test-inline',
  Stream<void>? tunnelAuthorityChanges,
}) {
  return NetPilotBridge(
    controlV1Client: controlV1Client ?? testMockControlV1Client(),
    inlineProfileSourceName: inlineProfileSourceName,
    hostControlCoordinator: hostControlCoordinator,
    tunnelAuthorityChanges: tunnelAuthorityChanges,
  );
}

Future<Uint8List> _unusedExchange(
  Uint8List request,
  Duration timeout,
) async {
  throw UnsupportedError('test binding does not have a transport');
}
