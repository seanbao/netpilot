package controlv1

import (
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

// Detached wire projection tests. DTO literals cannot authorize execution.
func TestScopedTransferProjectionUnknownAndKnownZeroStayDistinctAndDetached(t *testing.T) {
	known, zero := false, uint32(0)
	v := &appservice.RuntimeEnhancementTargetTransferEvidence{State: "trial_issued", HistoricalOnly: true,
		Current: &appservice.RuntimeEnhancementTargetTransferCurrent{SourceCurrent: &known, ObservedAtUnixMS: 17,
			Trial: &appservice.RuntimeEnhancementTrialBudgetObservation{IdentitySHA256: "opaque", ObservedAtUnixMS: 19, RemainingConnections: &zero}},
		Paths: []appservice.RuntimeEnhancementTargetTransferPathSummary{{IdentityKind: "scoped_branch", CandidateIdentity: "opaque-branch", AdapterChain: []string{"actual-leaf", "original-root"}}}}
	out := enhancementTargetTransferMessage(v)
	if out.Current.SourceCurrent == nil || *out.Current.SourceCurrent || out.Current.PermissionCurrent != nil ||
		out.Current.Trial.RemainingConnections == nil || *out.Current.Trial.RemainingConnections != 0 || out.Current.Trial.UsedConnections != nil {
		t.Fatal("unknown source/allowance became false or zero, or known zero was omitted")
	}
	data, err := proto.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var decoded pb.RuntimeEnhancementTargetTransferEvidence
	if err = proto.Unmarshal(data, &decoded); err != nil || !proto.Equal(out, &decoded) {
		t.Fatal("optional presence changed in binary projection", err)
	}
	known, zero = true, 2
	v.Paths[0].AdapterChain[0] = "edited-source"
	if *out.Current.SourceCurrent || *out.Current.Trial.RemainingConnections != 0 || out.Paths[0].AdapterChain[0] != "actual-leaf" {
		t.Fatal("read-only output retained mutable pointers/slices to Core facts")
	}
}

func TestScopedTransferReadFenceIgnoresReadClockNotSourceBudgetUseOrHistory(t *testing.T) {
	q := &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: "profile", PageSize: 1}
	falseValue, zero := false, uint32(0)
	hash := "sha256:" + strings.Repeat("a", 64)
	read := appservice.RuntimeEnhancementTargetCacheReadResult{
		SourceStateVersion: model.StateVersion{Lineage: "s1:" + strings.Repeat("a", 32), Generation: 1}, CacheRevision: hash,
		Entries: []appservice.RuntimeEnhancementTargetCacheEntry{{ID: hash, RecordID: "egr1:" + strings.Repeat("a", 32),
			Source: appservice.RuntimeEnhancementTargetCacheSource{RuleSpace: "actual-space", BindingOrdinal: 7},
			Transfer: &appservice.RuntimeEnhancementTargetTransferEvidence{State: "trial_issued", HistoricalOnly: true,
				Current: &appservice.RuntimeEnhancementTargetTransferCurrent{ObservedAtUnixMS: 17, SourceCurrent: &falseValue,
					Trial: &appservice.RuntimeEnhancementTrialBudgetObservation{ObservedAtUnixMS: 19, RemainingConnections: &zero}},
				Adoptions: []appservice.RuntimeEnhancementTargetTransferAdoption{{AttemptID: "real-attempt", Stage: "adapter_return", ObservedAtUnixMS: 11}}}}}}
	baseline, err := enhancementTargetCacheReadRevision(q, read)
	if err != nil {
		t.Fatal(err)
	}
	v := read.Entries[0].Transfer
	v.Current.ObservedAtUnixMS, v.Current.Trial.ObservedAtUnixMS = 117, 119
	unchanged, _ := enhancementTargetCacheReadRevision(q, read)
	if unchanged != baseline || v.Current.ObservedAtUnixMS != 117 || v.Current.Trial.ObservedAtUnixMS != 119 {
		t.Fatal("read clock churned the page fence or hashing mutated Core facts")
	}
	mutations := []func(){
		func() { v.Current.SourceCurrent = nil },
		func() { v.Current.Trial.RemainingConnections = nil },
		func() { v.Adoptions[0].ObservedAtUnixMS++ },
		func() { v.Adoptions[0].Stage = "transport_progress" },
		func() { read.Entries[0].Source.BindingOrdinal++ },
	}
	previous := unchanged
	for i, mutate := range mutations {
		mutate()
		next, err := enhancementTargetCacheReadRevision(q, read)
		if err != nil || next == previous {
			t.Fatal("source/unknown-vs-zero/actual-use change did not fence continuation", i, err)
		}
		previous = next
	}
}
