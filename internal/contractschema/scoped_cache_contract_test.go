package contractschema

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestScopedCacheContractCarriesOnlyBoundedDiagnosticOrCurrentCASReferences(t *testing.T) {
	_, files := loadSchema(t)
	assertExactFields(t, messageDescriptor(t, files, "ReadRuntimeEnhancementTargetCacheRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"first": 7, "page_token": 8,
	})
	assertExactFields(t, messageDescriptor(t, files, "ReadRuntimeEnhancementTargetCacheResponse"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1, "source_state_version": 2, "cache_revision": 3, "entries": 4, "total_entries": 5, "next_offset": 6,
		"saved_snapshot_id": 7, "restore_valid_until_unix_ms": 8, "read_revision": 10, "saved_targets": 11,
		"snapshot_id": 12, "snapshot_unix_ms": 13, "offset": 14, "next_page_token": 15, "complete": 16, "selected_target": 17,
		"selected_address": 18,
	})
	assertExactFields(t, messageDescriptor(t, files, "RuntimeEnhancementTargetCachePageFirst"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1, "target": 2, "page_size": 3, "minimum_state_version": 4, "address": 5,
	})
	read := messageDescriptor(t, files, "ReadRuntimeEnhancementTargetCacheRequest")
	if selector := read.Oneofs().ByName("selector"); selector == nil || selector.Fields().Len() != 2 {
		t.Fatal("frozen cache read lost exclusive first/cursor selector")
	}
	request := messageDescriptor(t, files, "ClearRuntimeEnhancementTargetCacheRequest")
	assertExactFields(t, request, map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1, "expected_cache_revision": 2, "target": 3, "all": 4,
	})
	if scope := request.Oneofs().ByName("scope"); scope == nil || scope.Fields().Len() != 2 || request.Fields().ByName("all").Message().Fields().Len() != 0 {
		t.Fatal("cache clear lost explicit scope presence")
	}
	assertExactFields(t, messageDescriptor(t, files, "RestoreRuntimeEnhancementTargetCacheRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1, "expected_cache_revision": 2, "snapshot_id": 3,
	})
	assertExactFields(t, messageDescriptor(t, files, "RuntimeEnhancementTargetCacheMutationResult"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1, "snapshot_id": 2, "affected_targets": 3,
	})
	for _, name := range []protoreflect.Name{"ReadRuntimeEnhancementTargetCacheResponse", "RuntimeEnhancementTargetCacheEntry", "RuntimeEnhancementTargetCacheMutationResult"} {
		m := messageDescriptor(t, files, name)
		for _, forbidden := range []protoreflect.Name{"current", "execution_current", "lease", "native_runtime_token", "permissions", "receipt", "native_authenticated"} {
			if m.Fields().ByName(forbidden) != nil {
				t.Fatalf("diagnostic cache %s exposed executable %s", name, forbidden)
			}
		}
	}
}

func TestTargetAddressFilterCarriesOnlyReadMatchFields(t *testing.T) {
	_, files := loadSchema(t)
	assertExactFields(t, messageDescriptor(t, files, "RuntimeTargetAddressFilter"), map[protoreflect.Name]protoreflect.FieldNumber{
		"kind": 1, "value": 2, "port": 3,
	})
	for _, field := range []struct {
		container protoreflect.Name
		name      protoreflect.Name
		number    protoreflect.FieldNumber
	}{
		{"RuntimeTargetEvidenceFirstPage", "address", 6},
		{"ReadRuntimeTargetEvidenceResponse", "selected_address", 19},
		{"RuntimeEnhancementTargetCachePageFirst", "address", 5},
		{"ReadRuntimeEnhancementTargetCacheResponse", "selected_address", 18},
	} {
		m := messageDescriptor(t, files, field.container)
		f := m.Fields().ByName(field.name)
		if f == nil || f.Number() != field.number || f.Kind() != protoreflect.MessageKind ||
			f.Cardinality() != protoreflect.Optional || f.Message().FullName() != contractPackage+"RuntimeTargetAddressFilter" {
			t.Fatalf("address lookup contract drifted at %s.%s", field.container, field.name)
		}
	}
}
