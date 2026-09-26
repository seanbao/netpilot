import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/diagnostics/diagnostic_export_policy.dart';

void main() {
  test('summary policy manifest excludes per-connection evidence', () {
    expect(
      diagnosticExportPolicyLines(DiagnosticExportEvidenceLevel.summary),
      const [
        'diagnostics_export_schema=netpilot.diagnostics-export.v1',
        'diagnostics_export_evidence_level=summary',
        'diagnostics_privacy_scope=operational_summary_without_connection_records',
        'diagnostics_export_domains_included=false',
        'diagnostics_export_target_addresses_included=false',
        'diagnostics_export_connection_timestamps_included=false',
        'diagnostics_export_technical_event_timestamps_included=true',
        'diagnostics_export_probe_targets_included=false',
        'diagnostics_export_rule_match_values_included=false',
        'diagnostics_export_profile_source_identifiers_included=false',
        'diagnostics_export_route_name_policy=report_local_aliases',
        'diagnostics_export_runtime_producer_identifiers_included=false',
        'diagnostics_export_ui_session_identifiers_included=false',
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
        'diagnostics_section_android_runtime_evidence_level=summary',
        'diagnostics_section_profile_evidence_level=summary',
        'diagnostics_section_path_probe_evidence_level=summary',
        'diagnostics_section_runtime_changes_evidence_level=summary',
        'diagnostics_section_runtime_connections_evidence_level=summary',
        'diagnostics_section_runtime_metrics_evidence_level=summary',
        'diagnostics_section_compiled_rules_evidence_level=summary',
      ],
    );
    expect(
      DiagnosticExportEvidenceLevel.summary.includesConnectionEvidence,
      isFalse,
    );
  });

  test('full policy manifest explicitly enables connection evidence', () {
    expect(
      diagnosticExportPolicyLines(
        DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      ),
      const [
        'diagnostics_export_schema=netpilot.diagnostics-export.v1',
        'diagnostics_export_evidence_level=full_connection_evidence',
        'diagnostics_privacy_scope=operational_and_full_connection_evidence',
        'diagnostics_export_domains_included=true',
        'diagnostics_export_target_addresses_included=true',
        'diagnostics_export_connection_timestamps_included=true',
        'diagnostics_export_technical_event_timestamps_included=true',
        'diagnostics_export_probe_targets_included=true',
        'diagnostics_export_rule_match_values_included=true',
        'diagnostics_export_profile_source_identifiers_included=false',
        'diagnostics_export_route_name_policy=report_local_aliases',
        'diagnostics_export_runtime_producer_identifiers_included=true',
        'diagnostics_export_ui_session_identifiers_included=true',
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
        'diagnostics_section_android_runtime_evidence_level=full_connection_evidence',
        'diagnostics_section_profile_evidence_level=full_connection_evidence',
        'diagnostics_section_path_probe_evidence_level=full_connection_evidence',
        'diagnostics_section_runtime_changes_evidence_level=full_connection_evidence',
        'diagnostics_section_runtime_connections_evidence_level=full_connection_evidence',
        'diagnostics_section_runtime_metrics_evidence_level=full_connection_evidence',
        'diagnostics_section_compiled_rules_evidence_level=full_connection_evidence',
      ],
    );
    expect(
      DiagnosticExportEvidenceLevel
          .fullConnectionEvidence.includesConnectionEvidence,
      isTrue,
    );
  });
}
