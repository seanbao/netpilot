package contractschema

import (
	"google.golang.org/protobuf/reflect/protoreflect"
	"testing"
)

func TestResponseStartPriorIsIndependentCapturedPhaseWithOptionalCurrentFacets(t *testing.T) {
	_, files := loadSchema(t)
	prior := messageDescriptor(t, files, "RuntimeEnhancementResponseStartPrior")
	assertExactFields(t, prior, map[protoreflect.Name]protoreflect.FieldNumber{
		"identity_kind": 1, "candidate_identity": 2, "measurement_kind": 3, "sample_count": 4, "waiting_p50_ms": 5,
		"first_observed_unix_ms": 6, "last_observed_unix_ms": 7, "valid_until_unix_ms": 8, "state": 9, "source_current": 10, "permission_current": 11, "eligible_for_rank": 12,
	})
	for _, name := range []protoreflect.Name{"source_current", "permission_current", "eligible_for_rank"} {
		field := prior.Fields().ByName(name)
		if field.Kind() != protoreflect.BoolKind || !field.HasPresence() || !field.HasOptionalKeyword() {
			t.Fatalf("%s lost unknown presence", name)
		}
	}
	entry := messageDescriptor(t, files, "RuntimeEnhancementTargetCacheEntry")
	field := entry.Fields().ByName("response_start_priors")
	if field == nil || field.Number() != 10 || field.Cardinality() != protoreflect.Repeated || field.Message().FullName() != prior.FullName() {
		t.Fatal("response-start lost its independent entry field")
	}
	for _, forbidden := range []protoreflect.Name{"protocol", "target_tcp_connected", "tls_success", "http_success", "application_success", "lease", "receipt", "native_chain", "grant"} {
		if prior.Fields().ByName(forbidden) != nil {
			t.Fatalf("waiting exposed other phase or authority %s", forbidden)
		}
	}
}
