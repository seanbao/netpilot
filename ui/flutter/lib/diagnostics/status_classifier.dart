class RuntimeStatusSignals {
  const RuntimeStatusSignals({
    required this.status,
    required this.message,
    required this.hostRuntimeActive,
    required this.tunActive,
    required this.commandServerActive,
    required this.monitorRunning,
    required this.pathProbeTotal,
    required this.pathProbeOk,
  });

  final String status;
  final String message;
  final bool hostRuntimeActive;
  final bool tunActive;
  final bool commandServerActive;
  final bool monitorRunning;
  final int pathProbeTotal;
  final int pathProbeOk;
}

String classifyRuntimeStatus(RuntimeStatusSignals signals) {
  if (signals.status == 'waiting_permission') {
    return 'waiting_system_vpn_confirmation';
  }
  if (signals.status == 'error') {
    if (signals.message.startsWith(
      'Android did not deliver VpnService start within',
    )) {
      return 'start_request_not_delivered';
    }
    if (signals.message.startsWith('VPN startup did not finish within')) {
      return 'vpn_core_start_timeout';
    }
    if (signals.message == 'vpn permission denied') {
      return 'vpn_permission_denied';
    }
    return 'error';
  }
  if (signals.status == 'running') {
    if (!signals.tunActive) {
      return 'running_without_tun';
    }
    if (!signals.commandServerActive) {
      return 'running_without_core';
    }
    if (!runtimeReadinessEvidenceComplete(
      hostRuntimeActive: signals.hostRuntimeActive,
      tunIngressReady: signals.tunActive,
      coreControlReady: signals.commandServerActive,
      monitorRunning: signals.monitorRunning,
    )) {
      return 'running_data_plane_unverified';
    }
    if (signals.pathProbeTotal > 0) {
      if (signals.pathProbeOk <= 0) {
        return 'path_probe_all_failed';
      }
      if (signals.pathProbeOk == signals.pathProbeTotal) {
        return 'running_data_plane_unverified';
      }
      return 'path_probe_partial_failure';
    }
    return 'running_data_plane_unverified';
  }
  if (signals.status == 'stopped') {
    return 'stopped';
  }
  return signals.status;
}

bool runtimeReadinessEvidenceComplete({
  required bool? hostRuntimeActive,
  required bool? tunIngressReady,
  required bool? coreControlReady,
  required bool? monitorRunning,
}) {
  return hostRuntimeActive == true &&
      tunIngressReady == true &&
      coreControlReady == true &&
      monitorRunning == true;
}

bool runtimeStatusNeedsAttention(String state) {
  return state == 'running_data_plane_unverified' ||
      runtimeStatusIsSevere(state);
}

bool runtimeStatusIsSevere(String state) {
  return state == 'running_without_tun' ||
      state == 'running_without_core' ||
      state == 'path_probe_all_failed';
}
