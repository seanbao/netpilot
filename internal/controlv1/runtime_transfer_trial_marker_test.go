package controlv1

import (
	"strings"
	"testing"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

// This is a binary DTO/read-projection check, not Core admission or native
// reservation proof. Those are exercised at their respective production seams.
func TestRuntimeTransferTrialMarkerWireAndReadProjectionPreserveExactIdentity(t *testing.T) {
	for _, identity := range []string{"", "sha256:" + strings.Repeat("a", 64)} {
		event := &contractv1.RuntimeTargetEvent{SchemaVersion: 1, AttemptId: strings.Repeat("b", 32) + ":18446744073709551615",
			TransferTrialIdentitySha256: identity, TargetEpoch: 1<<63 + 7, PlanGeneration: 1<<63 + 3, StartedUnixNs: 1<<54 + 99}
		wire, err := proto.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		var decoded contractv1.RuntimeTargetEvent
		if err := proto.Unmarshal(wire, &decoded); err != nil {
			t.Fatal(err)
		}
		mapped := modelRuntimeTargetEvent(&decoded)
		if mapped.TransferTrialIdentitySHA256 != identity || !proto.Equal(event, runtimeTargetEventMessage(mapped)) {
			t.Fatal("trial marker or exact identity changed at binary boundary")
		}
	}
}
