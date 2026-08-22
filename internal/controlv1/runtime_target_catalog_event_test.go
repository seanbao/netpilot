package controlv1

import (
	"strings"
	"testing"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

func TestCatalogEventBinaryCoreReadRoundTripPreservesNativeAuthority(t *testing.T) {
	for _, known := range []bool{false, true} {
		original := &contractv1.RuntimeTargetEvent{SchemaVersion: 1, AttemptId: "attempt", OwnerEpoch: "rm1:" + strings.Repeat("a", 32) + ":1",
			CatalogIdentitySha256: "sha256:" + strings.Repeat("b", 64), TemplateIdentitySha256: "sha256:" + strings.Repeat("c", 64),
			RuleSpace: "main", RuleIndex: 0, RuleIndexKnown: known, NativeEpoch: 9007199254740993,
			RuleType: "RuleSet", RuleProviderName: "original-provider", RuleProviderRevision: "sha256:" + strings.Repeat("f", 64),
			RuleRevision: "sha256:" + strings.Repeat("d", 64), ProxyRevision: "sha256:" + strings.Repeat("e", 64), TargetEpoch: 0}
		wire, err := proto.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		var decoded contractv1.RuntimeTargetEvent
		if err := proto.Unmarshal(wire, &decoded); err != nil {
			t.Fatal(err)
		}
		model := modelRuntimeTargetEvent(&decoded)
		if model.RuleIndex != 0 || model.RuleIndexKnown != known || model.NativeEpoch != 9007199254740993 || model.TargetEpoch != 0 ||
			model.RuleType != "RuleSet" || model.RuleProviderName != "original-provider" || model.RuleProviderRevision != original.RuleProviderRevision {
			t.Fatalf("capture identity coerced or unknown zero inferred as known: %#v", model)
		}
		if output := runtimeTargetEventMessage(model); !proto.Equal(output, original) {
			t.Fatalf("Core raw event read loses catalog authority: %v", output)
		}
	}
}

func TestTemporaryEventBinaryCoreReadRoundTripHasIndependentIdentity(t *testing.T) {
	original := &contractv1.RuntimeTargetEvent{SchemaVersion: 1, AttemptId: "temporary-attempt", RouteSelectionKind: "temporary",
		TemporaryRecordId: "ttr1:" + strings.Repeat("a", 32), TemporaryRecordRevision: ^uint64(0) - 1, TemporaryRoutesEpoch: ^uint64(0),
		TemporaryExecutionIdentitySha256: "sha256:" + strings.Repeat("b", 64), PlanIdentity: "sha256:" + strings.Repeat("b", 64)}
	wire, err := proto.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded contractv1.RuntimeTargetEvent
	if err := proto.Unmarshal(wire, &decoded); err != nil {
		t.Fatal(err)
	}
	model := modelRuntimeTargetEvent(&decoded)
	if model.RouteSelectionKind != "temporary" || model.TemporaryRecordRevision != ^uint64(0)-1 || model.TemporaryRoutesEpoch != ^uint64(0) ||
		model.TargetEpoch != 0 || model.TargetScopeEpoch != 0 || model.TargetScopeIdentity != "" || model.TemplateIdentitySHA256 != "" {
		t.Fatal("temporary identity lost or turned into learning identity")
	}
	if !proto.Equal(runtimeTargetEventMessage(model), original) {
		t.Fatal("temporary event binary round trip changed")
	}
}

func TestPersistentEventBinaryCoreReadRoundTripHasIndependentIdentity(t *testing.T) {
	original := &contractv1.RuntimeTargetEvent{SchemaVersion: 1, AttemptId: "persistent-attempt", RouteSelectionKind: "persistent",
		PersistentRecordId: "prr1:" + strings.Repeat("a", 32), PersistentRecordRevision: ^uint64(0) - 1, PersistentRoutesEpoch: ^uint64(0),
		PersistentExecutionIdentitySha256: "sha256:" + strings.Repeat("b", 64), PlanIdentity: "sha256:" + strings.Repeat("b", 64)}
	wire, err := proto.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded contractv1.RuntimeTargetEvent
	if err := proto.Unmarshal(wire, &decoded); err != nil {
		t.Fatal(err)
	}
	model := modelRuntimeTargetEvent(&decoded)
	if model.RouteSelectionKind != "persistent" || model.PersistentRecordRevision != ^uint64(0)-1 || model.PersistentRoutesEpoch != ^uint64(0) ||
		model.TargetEpoch != 0 || model.TargetScopeEpoch != 0 || model.TargetScopeIdentity != "" || model.TemplateIdentitySHA256 != "" {
		t.Fatal("persistent identity lost or turned into learning identity")
	}
	if !proto.Equal(runtimeTargetEventMessage(model), original) {
		t.Fatal("persistent event binary round trip changed")
	}
}
