package contractschema

import (
	"google.golang.org/protobuf/reflect/protoreflect"
	"testing"
)

func TestDNSEvidenceContractKeepsHistoricalSourceAndBoundedActionSeparate(t *testing.T) {
	_, files := loadSchema(t)
	for name, fields := range map[string]map[protoreflect.Name]protoreflect.FieldNumber{
		"RuntimeDNSCaptureSource":         {"capture_id": 1, "owner_epoch": 2, "artifact_sha256": 3, "android_network_generation": 4, "network_generation": 5, "dns_epoch": 6, "network_context_id": 7, "dns_context_id": 8},
		"RuntimeDNSReportScope":           {"profile_id": 1, "configuration_revision": 2, "current_capture_source": 3},
		"ReportRuntimeDNSEvidenceRequest": {"report_scope": 1, "provenance": 2, "evidence_batch_id": 3, "buffer_snapshot": 4, "entries": 5},
		"RuntimeDNSRetainedRecord":        {"report_scope": 1, "event": 2, "content_sha256": 3, "evidence_class": 4, "retained_at_unix_ms": 5, "buffer_epoch": 6, "batch_token": 7, "sequence": 8},
		"RuntimeDNSEvidenceFirstPage":     {"profile_id": 1, "page_size": 2, "minimum_state_version": 3},
		"RuntimeDNSRecoveryTicket":        {"recovery_id": 1, "source": 2},
		"RuntimeDNSRecoveryBegin":         {"ticket": 1, "profile_id": 2, "trigger_operation_id": 3, "candidate_id": 4, "host": 5, "query_type": 6, "deadline_unix_ms": 7, "max_exchanges": 8},
	} {
		assertExactFields(t, messageDescriptor(t, files, protoreflect.Name(name)), fields)
	}
	for name, oneof := range map[protoreflect.Name]protoreflect.Name{"ReadRuntimeDNSEvidenceRequest": "selector", "RecoverRuntimeDNSRequest": "action"} {
		descriptor := messageDescriptor(t, files, name)
		if descriptor.Oneofs().Len() != 1 || descriptor.Oneofs().Get(0).Name() != oneof {
			t.Fatalf("%s lost its exact selector", name)
		}
	}
	for _, name := range []protoreflect.Name{"RuntimeDNSEvent", "RuntimeDNSRecoveryBegin"} {
		fields := messageDescriptor(t, files, name).Fields()
		for _, forbidden := range []protoreflect.Name{"json", "root_ca", "headers", "resolver_address", "rank_score", "website_success", "mutation_ref"} {
			if fields.ByName(forbidden) != nil {
				t.Fatalf("%s introduced an unauthorised escape hatch %s", name, forbidden)
			}
		}
	}
}
