package controlv1

import (
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
	"testing"
	"time"
)

func verifyTargetReadAndClearBinaryForTest(t *testing.T, executor *Executor, now time.Time, profileID string, network *contractv1.RuntimeNetworkContextSnapshot, raw *contractv1.RuntimeTargetEvent) {
	t.Helper()
	target := &contractv1.RuntimeTargetIdentity{Kind: "domain", Value: "target.example", Port: 443, Protocol: "tcp", Family: "any"}
	read := func() *contractv1.ReadRuntimeTargetEvidenceResponse {
		envelope := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(now, "target-read", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: &contractv1.ReadRuntimeTargetEvidenceRequest{Selector: &contractv1.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &contractv1.RuntimeTargetEvidenceFirstPage{ProfileId: profileID, Target: target, PageSize: 2, NetworkContext: network}}}}}))
		if envelope.GetError() != nil {
			t.Fatal(envelope.GetError())
		}
		if proto.Size(envelope) > 64*1024 {
			t.Fatal("unbounded response")
		}
		return envelope.GetExecute().GetReadRuntimeTargetEvidence()
	}
	page := read()
	if !page.TargetFound || !page.Complete || !page.CurrentNetworkVerified || len(page.Items) != 1 || page.Scope == nil || page.SourceStateVersion == nil {
		t.Fatalf("read %#v", page)
	}
	detail := page.Items[0].GetDetail()
	recent := page.Items[0].Target.GetRecentResult()
	if recent == nil || recent.Level != detail.Level || recent.Outcome != detail.Observation.Outcome ||
		recent.ObservedAtUnixMs != detail.Observation.ObservedAtUnixMs || recent.ValidUntilUnixMs != detail.Observation.ValidUntilUnixMs ||
		recent.SameTimeCount != 1 || !proto.Equal(recent.Path, detail.Path) {
		t.Fatal("binary recent result changed the admitted evidence")
	}
	if !proto.Equal(detail.GetRawEvent(), raw) || detail.Observation.ProducerTargetEpoch != 0 || detail.Observation.CoreAdmittedTargetEpoch != page.Items[0].Target.Epoch || detail.Level != "dial" {
		t.Fatal("read relabelled producer or application outcome")
	}
	command := &contractv1.ClearRuntimeTargetEvidenceRequest{ProfileId: profileID, ExpectedConfigurationRevision: page.ConfigurationRevision, ExpectedScopeIdentitySha256: page.Scope.IdentitySha256, ExpectedScopeEpoch: page.Scope.Epoch, Target: target, ExpectedTargetEpoch: page.Items[0].Target.Epoch}
	// The journal uses its own real commit clock; subsequent reads must too.
	executor.Now = time.Now
	envelope := runtimeMutationEnvelopeForTest(t, now, "target-clear", contractv1.Operation_OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE, command, 9500)
	first := executeEnvelopeForTest(t, executor, envelope)
	if first.GetError() != nil {
		t.Fatal(first.GetError())
	}
	clear := first.GetExecute().GetClearRuntimeTargetEvidence()
	if clear.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED || clear.GetResult().GetTargetEpoch() <= command.ExpectedTargetEpoch || !clear.GetResult().GetAppliesToNewConnections() {
		t.Fatalf("clear %v", clear)
	}
	replay := executeEnvelopeForTest(t, executor, envelope).GetExecute().GetClearRuntimeTargetEvidence()
	if !proto.Equal(clear, replay) {
		t.Fatal("replay invented another clear")
	}
	queried := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(now, "target-query", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_QueryMutation{QueryMutation: &contractv1.QueryMutationRequest{Ref: envelope.MutationRef}}})).GetExecute().GetQueryMutation()
	if !proto.Equal(queried.GetTargetClear(), clear.Result) || queried.GetCommittedProfileId() != profileID {
		t.Fatalf("history omitted clear consequence %v", queried)
	}
	empty := read()
	if !empty.TargetFound || len(empty.Items) != 0 || empty.ConfigurationRevision != page.ConfigurationRevision {
		t.Fatal("clear lost identity or rewrote configuration")
	}
	stale := runtimeMutationEnvelopeForTest(t, now, "target-clear-stale", contractv1.Operation_OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE, command, 9501)
	if got := executeEnvelopeForTest(t, executor, stale).GetError().GetCode(); got != contractv1.ErrorCode_ERROR_CODE_CONFLICT {
		t.Fatalf("stale CAS %v", got)
	}
	noRef := proto.Clone(envelope).(*contractv1.RequestEnvelope)
	noRef.MutationRef = nil
	if got := executeEnvelopeForTest(t, executor, noRef).GetError().GetCode(); got != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("query masqueraded as mutation %v", got)
	}
}

func TestBinaryExactUDPControlOnEmptyPageAndOmittedOnList(t *testing.T) {
	f := newEnhancementControlFixture(t, true)
	target := &contractv1.RuntimeTargetIdentity{Kind: "domain", Value: "stream.example", Port: 443, Protocol: "udp", Family: "any"}
	for _, selected := range []*contractv1.RuntimeTargetIdentity{target, nil} {
		q := &contractv1.ReadRuntimeTargetEvidenceRequest{Selector: &contractv1.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &contractv1.RuntimeTargetEvidenceFirstPage{ProfileId: f.profile, Target: selected, PageSize: 2}}}
		r := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "wave3-read", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: q}}))
		if r.GetError() != nil {
			t.Fatal(r.GetError())
		}
		page := r.GetExecute().GetReadRuntimeTargetEvidence()
		if len(page.Items) != 0 || !proto.Equal(page.SelectedTarget, selected) || (page.TransferControl != nil) != (selected != nil) || page.TransferControl != nil && (page.TransferControl.Paused == nil || page.TransferControl.GetPaused()) {
			t.Fatal(page)
		}
	}
}
