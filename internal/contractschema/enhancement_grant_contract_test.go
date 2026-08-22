package contractschema

import (
	"regexp"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestEnhancementGrantCurrentReferenceOnlyConsentAndIndependentDesiredRead(t *testing.T) {
	_, files := loadSchema(t)
	for name, fields := range map[string]map[protoreflect.Name]protoreflect.FieldNumber{
		"ConfirmEnhancementGrantRequest":  {"expected_collection_revision": 1, "expected_slot_revision": 2, "profile_id": 3, "review_id": 4, "review_sha256": 5},
		"RevokeEnhancementGrantRequest":   {"expected_collection_revision": 1, "expected_record_revision": 2, "expected_record_sha256": 3, "expected_slot_revision": 4, "profile_id": 5, "record_id": 6},
		"ReadEnhancementGrantsRequest":    {"profile_id": 1},
		"ReadEnhancementGrantsResponse":   {"profile_id": 1, "source_state_version": 2, "configuration_revision": 3, "collection_revision": 4, "slots": 5},
		"PreviewEnhancementGrantRequest":  {"profile_id": 1, "expected_state_version": 2, "expected_configuration_revision": 3, "catalog_identity_sha256": 4, "permissions": 5, "group": 6, "rule": 7, "target": 8},
		"EnhancementGrantTargetReference": {"observation_ref": 1, "target": 2},
	} {
		assertExactFields(t, messageDescriptor(t, files, protoreflect.Name(name)), fields)
	}
	preview := oneofDescriptor(t, files, "PreviewEnhancementGrantRequest", "scope")
	if preview.Fields().Len() != 3 || preview.Fields().ByName("group") == nil || preview.Fields().ByName("rule") == nil || preview.Fields().ByName("target").Number() != 8 || preview.Fields().ByName("all_rules") != nil {
		t.Fatal("scope lane drifted or implicit all-rules permission exists")
	}
	for _, name := range []protoreflect.Name{"EnhancementGrantPermissionIntent", "EnhancementGrantPermissions"} {
		message := messageDescriptor(t, files, name)
		for _, field := range []protoreflect.Name{"within_original_group", "direct_to_proxy", "proxy_to_direct", "active_probe", "hedge"} {
			f := message.Fields().ByName(field)
			if f.Kind() != protoreflect.BoolKind || !f.HasOptionalKeyword() {
				t.Fatalf("%s.%s lost explicit denial presence", name, field)
			}
		}
	}
	ordinal := messageDescriptor(t, files, "EnhancementGrantRuleReference").Fields().ByName("binding_ordinal")
	if !ordinal.HasOptionalKeyword() || ordinal.Kind() != protoreflect.Uint32Kind {
		t.Fatal("first actual occurrence zero must have explicit presence")
	}
	for _, name := range []protoreflect.Name{"EnhancementGrantSlot", "EnhancementGrantMutationResult", "ReadEnhancementGrantsResponse"} {
		m := messageDescriptor(t, files, name)
		if m.Fields().ByName("execution_current") != nil || m.Fields().ByName("lease") != nil || m.Fields().ByName("native_graph") != nil {
			t.Fatal("desired metadata falsely exposes execution authority")
		}
	}
}

func validateCanonicalEnhancementGrantMutationResult(t *testing.T, request canonicalFixtureEnvelope, response protoreflect.Message, operation protoreflect.FieldDescriptor) {
	t.Helper()
	resultField := response.Descriptor().Fields().ByName("result")
	if resultField == nil || !response.Has(resultField) {
		t.Fatal("enhancement mutation omitted desired result")
	}
	r := response.Get(resultField).Message()
	q := request.message.Get(request.selected).Message().Get(operation).Message()
	get := func(m protoreflect.Message, name protoreflect.Name) protoreflect.Value {
		f := m.Descriptor().Fields().ByName(name)
		if f == nil {
			t.Fatalf("missing exact result field %s", name)
		}
		return m.Get(f)
	}
	if get(r, "profile_id").String() != get(q, "profile_id").String() {
		t.Fatal("enhancement receipt changed profile")
	}
	if match, _ := regexp.MatchString(`^egr1:[0-9a-f]{32}$`, get(r, "record_id").String()); !match {
		t.Fatal("receipt omitted exact record")
	}
	for _, field := range []protoreflect.Name{"record_sha256", "slot_revision"} {
		if match, _ := regexp.MatchString(`^sha256:[0-9a-f]{64}$`, get(r, field).String()); !match {
			t.Fatal("receipt omitted exact CAS hash")
		}
	}
	if get(r, "revision").Uint() == 0 || get(r, "collection_epoch").Uint() == 0 {
		t.Fatal("receipt omitted transition fences")
	}
	want := "active"
	if operation.Name() == "revoke_enhancement_grant" {
		want = "revoked"
		if get(r, "record_id").String() != get(q, "record_id").String() {
			t.Fatal("revocation changed record")
		}
	}
	if get(r, "desired_state").String() != want {
		t.Fatal("desired state confused with execution current")
	}
}
