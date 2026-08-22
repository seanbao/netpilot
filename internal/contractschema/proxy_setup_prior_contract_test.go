package contractschema

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestProxySetupPriorIsSeparateCapturedReadEvidenceWithOptionalCurrentFacets(t *testing.T) {
	_, files := loadSchema(t)
	prior := messageDescriptor(t, files, "RuntimeEnhancementProxySetupPrior")
	assertExactFields(t, prior, map[protoreflect.Name]protoreflect.FieldNumber{
		"identity_kind": 1, "candidate_identity": 2, "protocol": 3, "requested_address": 4,
		"sample_count": 5, "waiting_p50_ms": 6, "first_observed_unix_ms": 7,
		"last_observed_unix_ms": 8, "valid_until_unix_ms": 9, "state": 10,
		"source_current": 11, "permission_current": 12, "eligible_for_rank": 13,
	})
	for _, name := range []protoreflect.Name{"source_current", "permission_current", "eligible_for_rank"} {
		field := prior.Fields().ByName(name)
		if field.Kind() != protoreflect.BoolKind || !field.HasPresence() || !field.HasOptionalKeyword() {
			t.Fatalf("%s lost unknown vs explicit false presence", name)
		}
	}
	entry := messageDescriptor(t, files, "RuntimeEnhancementTargetCacheEntry")
	field := entry.Fields().ByName("setup_priors")
	if field == nil || field.Number() != 9 || field.Cardinality() != protoreflect.Repeated || field.Message().FullName() != prior.FullName() {
		t.Fatal("captured proxy command waiting no longer has its independent repeated read field")
	}
	for _, forbidden := range []protoreflect.Name{"target_tcp_connected", "tls_success", "http_success", "application_success", "lease", "receipt", "native_chain", "grant"} {
		if prior.Fields().ByName(forbidden) != nil {
			t.Fatalf("command waiting diagnostic exposed authority or fabricated target layer %s", forbidden)
		}
	}
}
