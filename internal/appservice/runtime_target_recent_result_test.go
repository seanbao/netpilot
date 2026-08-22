package appservice

import (
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestTargetRecentResultUsesFullFrozenTargetAndKeepsReadScope(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	base := req.NowUnixMS
	plan := runtimeTargetTestBuild(t, svc, req)
	events := []RuntimeTargetEvent{
		runtimeTargetTestEvent(plan, "a.example", "DIRECT", "a:old", "returned_connection", base+10),
		runtimeTargetTestEvent(plan, "a.example", "DIRECT", "a:failed", "failed", base+20),
		runtimeTargetTestEvent(plan, "a.example", "AUTO", "a:new", "returned_connection", base+30),
		runtimeTargetTestEvent(plan, "b.example", "DIRECT", "b:failed", "failed", base+25),
	}
	if got := runtimeTargetTestReport(t, svc, req, base+40, events...); got.AcceptedCount != 4 {
		t.Fatal(got)
	}
	before := runtimeConfigForMutationTest(t, svc, req.ProfileID).StateVersion
	first := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID, PageSize: 1, NetworkContext: req.NetworkContext}}, base+45)
	a := first.Items[0].RecentResult
	if !first.CurrentNetworkVerified || a == nil || a.Level != routing.TargetEvidenceDial || a.Source != routing.TargetEvidencePassive ||
		a.Path.Name != "AUTO" || a.Outcome != routing.TargetEvidenceSuccess || a.SameTimeCount != 1 {
		t.Fatalf("unexpected recent observation: %+v", a)
	}
	target := first.Items[0].Lease.Target
	details := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID, Target: &target, PageSize: 1}}, base+46)
	if details.Complete || !reflect.DeepEqual(details.Items[0].RecentResult, a) {
		t.Fatal("detail summary used only its first loaded observation")
	}
	if got := runtimeConfigForMutationTest(t, svc, req.ProfileID).StateVersion; got != before {
		t.Fatal("reading a summary changed Core state")
	}
	if got := runtimeTargetTestReport(t, svc, req, base+70, runtimeTargetTestEvent(plan, "b.example", "DIRECT", "b:new", "returned_connection", base+60)); got.AcceptedCount != 1 {
		t.Fatal(got)
	}
	next := targetPageForTest(t, svc, RuntimeTargetPageRequest{PageToken: first.NextPageToken}, base+71)
	if next.Items[0].RecentResult.Outcome != routing.TargetEvidenceFailure {
		t.Fatal("continuation silently refreshed the target result")
	}
	next.Items[0].RecentResult.Outcome = routing.TargetEvidenceSuccess
	again := targetPageForTest(t, svc, RuntimeTargetPageRequest{PageToken: first.NextPageToken}, base+72)
	if again.Items[0].RecentResult.Outcome != routing.TargetEvidenceFailure {
		t.Fatal("caller mutated frozen recent result")
	}
	network := *req.NetworkContext
	network.DNSEpoch++
	changed := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID, NetworkContext: &network}}, base+73)
	if changed.CurrentNetworkVerified || changed.ScopeStatus != "network_changed" || !reflect.DeepEqual(changed.Items[0].RecentResult, a) {
		t.Fatal("retained observation lost its network boundary")
	}
	expired := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID}}, base+400_000)
	for _, item := range expired.Items {
		if item.RecentResult != nil {
			t.Fatal("expired or raw-only evidence became a current result")
		}
	}
}

func TestTargetRecentResultPreservesLevelAndSimultaneousAmbiguity(t *testing.T) {
	for _, level := range []routing.TargetEvidenceLevel{routing.TargetEvidenceDNS, routing.TargetEvidenceDial,
		routing.TargetEvidenceBidirectional, routing.TargetEvidenceTLS, routing.TargetEvidenceHTTP, routing.TargetEvidenceApplication} {
		event := routing.TargetObservation{Key: routing.TargetEvidenceKey{Level: level}, Outcome: routing.TargetEvidenceSuccess,
			ObservedAtUnixMS: 100, ValidUntilUnixMS: 200}
		one := runtimeTargetRecentResult(nil, event, 150)
		if one.Level != level || one.Outcome != event.Outcome || one.SameTimeCount != 1 {
			t.Fatal("summary promoted an evidence level")
		}
		failure := event
		failure.Outcome = routing.TargetEvidenceFailure
		left := runtimeTargetRecentResult(one, failure, 150)
		right := runtimeTargetRecentResult(runtimeTargetRecentResult(nil, failure, 150), event, 150)
		if left.SameTimeCount != 2 || !reflect.DeepEqual(left, right) || one.SameTimeCount != 1 {
			t.Fatal("same-time results depend on record order or mutate a published value")
		}
		newer := event
		newer.ObservedAtUnixMS = 110
		if value := runtimeTargetRecentResult(left, newer, 150); value.SameTimeCount != 1 || value.ObservedAtUnixMS != 110 {
			t.Fatal("a later unique result retained old ambiguity")
		}
		for _, at := range []int64{99, 200, 201} {
			if runtimeTargetRecentResult(nil, event, at) != nil {
				t.Fatal("future or expired observation published")
			}
		}
	}
}
