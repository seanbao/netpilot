enum DiagnosticExportEvidenceLevel {
  summary,
  fullConnectionEvidence;

  bool get includesConnectionEvidence =>
      this == DiagnosticExportEvidenceLevel.fullConnectionEvidence;

  String get wireName => switch (this) {
        DiagnosticExportEvidenceLevel.summary => 'summary',
        DiagnosticExportEvidenceLevel.fullConnectionEvidence =>
          'full_connection_evidence',
      };
}

/// Stable privacy and section-coverage manifest written into every export.
///
/// `summary` keeps operational state, counts, hashes and completeness metadata,
/// while suppressing per-target network evidence. The full level adds typed
/// connection evidence after an explicit UI choice, while free text, opaque
/// tunnel tokens, and non-origin URL components remain excluded.
List<String> diagnosticExportPolicyLines(DiagnosticExportEvidenceLevel level,
    {bool desktop = false}) {
  final connectionLevel = level.wireName;
  final includesConnectionEvidence = level.includesConnectionEvidence;
  return [
    'diagnostics_export_schema=netpilot.diagnostics-export.v1',
    'diagnostics_export_evidence_level=${level.wireName}',
    'diagnostics_privacy_scope=${includesConnectionEvidence ? 'operational_and_full_connection_evidence' : 'operational_summary_without_connection_records'}',
    'diagnostics_export_domains_included=$includesConnectionEvidence',
    'diagnostics_export_target_addresses_included=$includesConnectionEvidence',
    'diagnostics_export_connection_timestamps_included=$includesConnectionEvidence',
    'diagnostics_export_technical_event_timestamps_included=true',
    'diagnostics_export_probe_targets_included=$includesConnectionEvidence',
    'diagnostics_export_rule_match_values_included=$includesConnectionEvidence',
    'diagnostics_export_profile_source_identifiers_included=false',
    'diagnostics_export_route_name_policy=report_local_aliases',
    'diagnostics_export_runtime_producer_identifiers_included=$includesConnectionEvidence',
    'diagnostics_export_ui_session_identifiers_included=$includesConnectionEvidence',
    'diagnostics_export_free_text_included=false',
    'diagnostics_export_free_text_policy=presence_marker_only',
    'diagnostics_export_free_text_credentials_included=false',
    'diagnostics_export_tunnel_session_opaque_tokens_included=false',
    'diagnostics_export_url_userinfo_included=false',
    'diagnostics_export_url_path_included=false',
    'diagnostics_export_url_query_included=false',
    'diagnostics_export_url_fragment_included=false',
    'diagnostics_export_device_system_metadata_included=true',
    'diagnostics_section_host_authority_evidence_level=summary',
    if (desktop)
      'diagnostics_section_desktop_runtime_evidence_level=$connectionLevel'
    else
      'diagnostics_section_android_runtime_evidence_level=$connectionLevel',
    'diagnostics_section_profile_evidence_level=$connectionLevel',
    'diagnostics_section_path_probe_evidence_level=$connectionLevel',
    'diagnostics_section_runtime_changes_evidence_level=$connectionLevel',
    'diagnostics_section_runtime_connections_evidence_level=$connectionLevel',
    'diagnostics_section_runtime_metrics_evidence_level=$connectionLevel',
    'diagnostics_section_compiled_rules_evidence_level=$connectionLevel',
  ];
}
