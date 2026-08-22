package appservice

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Exercise the production admission/report/plan seam with elapsed fixture
// windows. These are Core facts, not claims of native download performance.
func promotedTransferFixture(t *testing.T, store *stateStore, row uint32) (*Service, RuntimeCatalogPlanRequest, *runtimeCatalogTestReader, RuntimeCatalogAdmissionRequest, RuntimeCatalogPlanResult, []model.RuntimeObservation) {
	t.Helper()
	svc, req, reader, admit, _ := catalogTransferSamples(t, store, row, false, nil)
	req.NowUnixMS = time.Now().UnixMilli()
	plans := runtimeCatalogTestBuild(t, svc, req)
	if len(plans.TargetPlans) == 0 {
		// Keep the unmigrated positive visibly red, without aborting the full
		// package with an index panic and concealing later capability failures.
		t.Fatal("legacy implicit transfer fixture has no executable target plan; migrate this positive to public scoped consent and opaque flow custody")
	}
	hot := plans.TargetPlans[0]
	trial := hot.TransferTrial
	if trial == nil {
		t.Fatal("trial missing")
	}
	reports := []model.RuntimeObservation{}
	for _, stream := range svc.stateStore().runtimeTargetTransfers {
		if stream.Last != nil {
			raw := cloneRuntimeObservations([]model.RuntimeObservation{*stream.Last})[0]
			raw.Provenance = nil // Host replay carries provenance on the batch.
			reports = append(reports, raw)
		}
	}
	for n := 0; n < 3; n++ {
		now := time.Now().UnixMilli()
		event := runtimeCatalogTestEvent(t, plans, row, hot.Binding.TargetIdentity.Value, runtimeTargetPathName(trial.Candidate), strings.Repeat("f", 32)+fmt.Sprintf(":%d", n+1), "returned_connection", now)
		event.TransferTrialIdentitySHA256 = trial.IdentitySHA256
		event.DestinationIP = "198.51.100.1"
		event.AdapterChain = []string{"DIRECT"}
		if trial.Candidate.Type != routing.PathTypeDirect {
			event.AdapterChain = []string{"node-a", "AUTO"}
			event.ActualAdapter = "node-a"
		}
		if r := runtimeCatalogTestReport(t, svc, req, now+10, event); r.AcceptedCount != 1 {
			t.Fatal("trial admission", r)
		}
		raw := catalogTransferRaw(event, req.ProfileID, 3)
		for w := range raw.Transfer.Windows {
			raw.Transfer.Windows[w].DownloadStartBytes *= 4
			raw.Transfer.Windows[w].DownloadEndBytes *= 4
		}
		raw.DownloadBytes *= 4
		// Reports validate against wall time; let each fixture window elapse.
		time.Sleep(time.Until(time.Unix(0, raw.Transfer.Windows[2].ObservedUnixNS)) + 10*time.Millisecond)
		reportTargetTransferFixture(t, svc, raw, false)
		reports = append(reports, raw)
	}
	req.NowUnixMS = time.Now().UnixMilli()
	plans = runtimeCatalogTestBuild(t, svc, req)
	if plans.TargetPlans[0].Plan.Primary != trial.Candidate || plans.TargetPlans[0].Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer {
		t.Fatal("fixture did not promote candidate")
	}
	return svc, req, reader, admit, plans, reports
}

func changedTransferReport(t *testing.T, svc *Service, req RuntimeCatalogPlanRequest, plans RuntimeCatalogPlanResult, row uint32, path routing.BoundPathRef, change, windowsFirst bool) model.RuntimeObservation {
	t.Helper()
	now := time.Now().UnixMilli()
	event := runtimeCatalogTestEvent(t, plans, row, plans.TargetPlans[0].Binding.TargetIdentity.Value, runtimeTargetPathName(path), strings.Repeat("e", 32)+":99", "returned_connection", now)
	event.DestinationIP = "198.51.100.1"
	event.AdapterChain = []string{"DIRECT"}
	if path.Type != routing.PathTypeDirect {
		event.AdapterChain = []string{"node-a", "AUTO"}
		event.ActualAdapter = "node-a"
	}
	if change {
		if path.Type == routing.PathTypeDirect {
			event.DestinationIP = "198.51.100.2"
		} else {
			event.AdapterChain = []string{"node-b", "AUTO"}
			event.ActualAdapter = "node-b"
		}
	}
	admit := func() {
		time.Sleep(time.Until(time.Unix(0, event.ObservedUnixNS)))
		if r := runtimeCatalogTestReport(t, svc, req, time.Now().UnixMilli(), event); r.AcceptedCount != 1 {
			t.Fatal("new flow admission", r)
		}
	}
	if !windowsFirst {
		admit()
	}
	raw := catalogTransferRaw(event, req.ProfileID, 3)
	raw.Destination = event.DestinationIP + ":443"
	if !change {
		for w := range raw.Transfer.Windows {
			raw.Transfer.Windows[w].DownloadStartBytes *= 4
			raw.Transfer.Windows[w].DownloadEndBytes *= 4
		}
		raw.DownloadBytes *= 4
	}
	time.Sleep(time.Until(time.Unix(0, raw.Transfer.Windows[2].ObservedUnixNS)) + 10*time.Millisecond)
	if windowsFirst {
		before := cloneRuntimeTargetLearning(svc.stateStore().state.RuntimeTargetLearning)
		reportTargetTransferFixture(t, svc, raw, false)
		if !reflect.DeepEqual(before.TransferDecisions, svc.stateStore().state.RuntimeTargetLearning.TransferDecisions) {
			t.Fatal("raw windows without native admission changed the cohort")
		}
		admit()
	}
	return raw
}

func TestTransferCohortNewPathIdentityRetiresComparisonWithoutRefillingTrial(t *testing.T) {
	currentScopedFreshnessIdentityMatrix(t, context.Background(), false)
}

func TestTransferCohortUnchangedAdoptedFlowsRetainTrialEvidence(t *testing.T) {
	current := currentPromotedScopedTransferFixture(t, nil)
	before := cloneRuntimeEnhancementTargetCacheState(current.svc.stateStore().state.RuntimeScopedTargetCache)
	original := before.Entries[0].Transfer.Decision
	flow := scopedTransferOpened(t, current.learner, current.lease, current.query, current.clock,
		"current-adopted-healthy", current.query.Candidates[1].Identity, nil)
	for seq := int64(1); seq <= 3; seq++ {
		scopedTransferWindow(t, current.learner, flow, current.clock, seq, time.Second, 512<<10)
	}
	read, ok := current.learner.Read(current.lease, current.query, current.clock.Load())
	after := current.svc.stateStore().state.RuntimeScopedTargetCache.Entries[0].Transfer.Decision
	if !ok || read.TransferComparison == nil || !reflect.DeepEqual(original.Samples, after.Samples) ||
		!reflect.DeepEqual(original.Trial, after.Trial) || original.ValidUntilUnixMS != after.ValidUntilUnixMS || after.RetiredAtUnixMS != 0 {
		t.Fatal("ordinary adopted flow erased finite original comparison", read)
	}
	if len(after.Reviews) != 1 || len(after.Reviews[0].Samples) != 0 || current.trial.Metadata() != current.originalTrial {
		t.Fatal("healthy flow failed to advance bounded review or refilled trial")
	}
	current.assertCandidateRank(t, read)
}

func TestTransferCohortFailedRetirementCannotReturnCachedPlan(t *testing.T) {
	currentScopedFreshnessIdentityMatrix(t, context.Background(), true)
}

func TestTransferCohortLateConnectionCannotRetireNewerCohort(t *testing.T) {
	path := routing.BoundPathRef{Type: routing.PathTypeProxyGroup, Name: "AUTO", GraphGeneration: 1}
	item := runtimeTransferDecision{}
	for n := int64(1); n <= 3; n++ {
		item.Samples = append(item.Samples, runtimeTransferSample{StreamSHA256: fmt.Sprint(n), Path: path, AdapterChain: []string{"new-node", "AUTO"}, RequestedAddress: "198.51.100.1", StartedUnixNS: n * 100, ObservedUnixNS: n*100 + 50})
	}
	late := runtimeTransferSample{StreamSHA256: "late-existing-stream", Path: path, AdapterChain: []string{"old-node", "AUTO"}, RequestedAddress: "198.51.100.2", StartedUnixNS: 400, ObservedUnixNS: 500}
	for _, admitted := range []int64{10, 350} {
		if _, keep := runtimeTransferSampleSlot(item, late, admitted); keep {
			t.Fatal("late progress of an older connection displaced new path evidence")
		}
	}
	if _, keep := runtimeTransferSampleSlot(item, late, 351); !keep {
		t.Fatal("actual later connection could not retire old path evidence")
	}
}
