import '../bridge/models.dart';

final class DiagnosticSmartRoutingAuthority {
  const DiagnosticSmartRoutingAuthority({
    required this.enabled,
    required this.source,
  });

  final bool enabled;
  final String source;
}

/// Resolves the routing switch shown in diagnostics without reviving the
/// retired Host preference as business authority after Core policy adoption.
DiagnosticSmartRoutingAuthority diagnosticSmartRoutingAuthority({
  required RuntimeConfigView? runtimeConfig,
  required bool? hostPreference,
  required bool frozenUiValue,
}) {
  final routingPolicy = runtimeConfig?.routingPolicy;
  if (routingPolicy?.authoritative == true) {
    return DiagnosticSmartRoutingAuthority(
      enabled: routingPolicy!.dynamicRulesEnabled!,
      source: 'core_routing_policy',
    );
  }
  if (hostPreference != null) {
    return DiagnosticSmartRoutingAuthority(
      enabled: hostPreference,
      source: 'host_preferences',
    );
  }
  return DiagnosticSmartRoutingAuthority(
    enabled: frozenUiValue,
    source: 'frozen_ui_snapshot',
  );
}
