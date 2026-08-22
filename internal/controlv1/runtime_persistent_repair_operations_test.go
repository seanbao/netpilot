package controlv1

import (
	"crypto/sha256"
	"fmt"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
	"strings"
	"testing"
	"time"
)

func TestPersistentRepairEmptyReadHasDurableCollectionAndNoInstallationClaim(t *testing.T) {
	_, profile, _, e := runtimeHostExecutorForTest(t)
	e.Now = time.Now
	request := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimePersistentRepairs{ReadRuntimePersistentRepairs: &contractv1.ReadRuntimePersistentRepairsRequest{ProfileId: profile}}}
	envelope := coreReadEnvelopeForTest(time.Now(), "persistent-read", request)
	response := executeEnvelopeForTest(t, e, envelope)
	value := response.GetExecute().GetReadRuntimePersistentRepairs()
	if response.GetError() != nil || value == nil || !value.Complete || value.CollectionRevision == "" || value.CollectionEpoch == 0 || len(value.Records) != 0 {
		t.Fatal(response)
	}
	again := executeEnvelopeForTest(t, e, envelope).GetExecute().GetReadRuntimePersistentRepairs()
	if again.CollectionRevision != value.CollectionRevision {
		t.Fatal("read changed empty collection")
	}
	malformed := proto.Clone(envelope).(*contractv1.RequestEnvelope)
	malformed.GetExecute().GetReadRuntimePersistentRepairs().ProfileId = ""
	if got := executeEnvelopeForTest(t, e, malformed).GetError().GetCode(); got != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatal(got)
	}
}
func TestPersistentRepairMutationCannotExecuteWithoutExactTypedReference(t *testing.T) {
	_, profile, _, e := runtimeHostExecutorForTest(t)
	e.Now = time.Now
	for _, request := range []*contractv1.ExecuteRequest{
		{Operation: &contractv1.ExecuteRequest_ApplyRuntimePersistentRepair{ApplyRuntimePersistentRepair: &contractv1.ApplyRuntimePersistentRepairRequest{ProfileId: profile}}},
		{Operation: &contractv1.ExecuteRequest_RevokeRuntimePersistentRepair{RevokeRuntimePersistentRepair: &contractv1.RevokeRuntimePersistentRepairRequest{ProfileId: profile}}},
	} {
		envelope := coreReadEnvelopeForTest(time.Now(), "persistent-no-ref", request)
		if got := executeEnvelopeForTest(t, e, envelope).GetError().GetCode(); got != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatal(got)
		}
		envelope.MutationRef = &contractv1.MutationRef{Operation: contractv1.Operation_OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE}
		if got := executeEnvelopeForTest(t, e, envelope).GetError().GetCode(); got != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatal(got)
		}
	}
}

func TestPersistentRepairTypedAcknowledgementsMatchCoreCanonicalPayload(t *testing.T) {
	_, profile, _, e := runtimeHostExecutorForTest(t)
	e.Now = time.Now
	for i, flags := range [][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
		command := &contractv1.ApplyRuntimePersistentRepairRequest{ProfileId: profile, PreviewId: "prp1:" + strings.Repeat("a", 32), PreviewSha256: "sha256:" + strings.Repeat("b", 64), ExpectedCollectionRevision: "sha256:" + strings.Repeat("c", 64), AcknowledgeExpandedScope: proto.Bool(flags[0]), AcknowledgePriority: proto.Bool(flags[1])}
		canonical, err := CanonicalMutationPayload(command)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(canonical), fmt.Sprintf(`"acknowledge_expanded_scope":%t`, flags[0])) || !strings.Contains(string(canonical), fmt.Sprintf(`"acknowledge_priority":%t`, flags[1])) {
			t.Fatal("explicit false was omitted")
		}
		now := time.Now()
		envelope := coreReadEnvelopeForTest(now, "persistent-flags", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ApplyRuntimePersistentRepair{ApplyRuntimePersistentRepair: command}})
		created, expires := now.Add(-time.Minute).UnixMilli(), now.Add(time.Hour).UnixMilli()
		envelope.MutationRef = &contractv1.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, 21000+i), Operation: contractv1.Operation_OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR, PayloadFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(canonical)), CreatedUnixMs: created, ExpiresUnixMs: expires}
		// The transport and Core agree on the exact payload; no retained native
		// preview exists here, so the actual Core journal must reject its authority.
		if got := executeEnvelopeForTest(t, e, envelope).GetError().GetCode(); got != contractv1.ErrorCode_ERROR_CODE_CONFLICT {
			t.Fatal("typed acknowledgement fingerprint differs from Core", got)
		}
	}
}
