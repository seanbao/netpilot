package appservice

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func targetPageForTest(t *testing.T, svc *Service, req RuntimeTargetPageRequest, now int64) *RuntimeTargetEvidencePage {
	t.Helper()
	page, err := svc.ListRuntimeTargetEvidencePage(context.Background(), req, time.UnixMilli(now))
	if err != nil {
		t.Fatal(err)
	}
	return page
}
func targetClearPayloadForTest(page *RuntimeTargetEvidencePage, summary RuntimeTargetPageItem) clearRuntimeTargetMutationPayload {
	target := summary.Lease.Target
	return clearRuntimeTargetMutationPayload{ProfileID: page.ProfileID, ExpectedConfigurationRevision: page.ConfigurationRevision,
		ExpectedScopeEpoch: page.Scope.Epoch, ExpectedScopeIdentitySHA256: page.Scope.IdentitySHA256, ExpectedTargetEpoch: summary.Lease.Epoch,
		Target: runtimeTargetMutationIdentity{Family: string(target.Family), Kind: string(target.Kind), Port: target.Port, Protocol: string(target.Protocol), Value: target.Value}}
}
func TestRuntimeTargetFrozenPagesRemainStableAcrossClearAndRejectForeignExpiredTokens(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	req.NowUnixMS = mutationTestNow.UnixMilli()
	base := req.NowUnixMS
	plan := runtimeTargetTestBuild(t, svc, req)
	for i, host := range []string{"a.example", "b.example", "c.example"} {
		event := runtimeTargetTestEvent(plan, host, "DIRECT", host+":1", "returned_connection", base+10+int64(i))
		if got := runtimeTargetTestReport(t, svc, req, base+30+int64(i), event); got.AcceptedCount != 1 {
			t.Fatal(got)
		}
	}
	before := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	first := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID, PageSize: 1}}, base+40)
	if first.TotalRetainedItems != 3 || first.Complete || first.CurrentNetworkVerified || first.ScopeStatus != "retained" || !first.Retention.RetainedScopeOnly {
		t.Fatalf("first %#v", first)
	}
	command := mutationRequestForTest(t, mutationTestNow, 9900, CoreMutationClearRuntimeTargetEvidence, targetClearPayloadForTest(first, first.Items[0]))
	result := executeMutationForTest(t, svc, command, mutationTestNow.Add(50*time.Millisecond))
	if result.TargetClear == nil {
		t.Fatalf("clear missing typed outcome: %#v", result)
	}
	next := targetPageForTest(t, svc, RuntimeTargetPageRequest{PageToken: first.NextPageToken}, base+60)
	if next.SourceStateVersion != first.SourceStateVersion || next.SnapshotID != first.SnapshotID || next.Offset != 1 || next.TotalRetainedItems != 3 {
		t.Fatal("continuation changed frozen source")
	}
	first.Scope.Scope.Profile.ID = "caller-mutated"
	again := targetPageForTest(t, svc, RuntimeTargetPageRequest{PageToken: first.NextPageToken}, base+61)
	if again.Scope.Scope.Profile.ID != req.ProfileID {
		t.Fatal("caller mutated frozen scope")
	}
	current := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	if current.ConfigurationRevision != before.ConfigurationRevision || current.StateVersion.Generation <= before.StateVersion.Generation {
		t.Fatal("clear must change evidence state only")
	}
	for _, token := range []string{first.NextPageToken + "x", "ro_c_foreign"} {
		if _, err := svc.ListRuntimeTargetEvidencePage(context.Background(), RuntimeTargetPageRequest{PageToken: token}, time.UnixMilli(base+62)); !errors.Is(err, ErrRuntimeTargetPageToken) {
			t.Fatalf("foreign token: %v", err)
		}
	}
	if _, err := svc.ListRuntimeTargetEvidencePage(context.Background(), RuntimeTargetPageRequest{PageToken: first.NextPageToken}, time.UnixMilli(base+120_100)); !errors.Is(err, ErrRuntimeTargetPageToken) {
		t.Fatalf("expired token: %v", err)
	}
}
func TestRuntimeTargetDetailsBindRawFactsAndDistinguishAbsentAndEmptyTarget(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	req.NowUnixMS = mutationTestNow.UnixMilli()
	base := req.NowUnixMS
	plan := runtimeTargetTestBuild(t, svc, req)
	for i := int64(0); i < 3; i++ {
		raw := runtimeTargetTestEvent(plan, "details.example", "DIRECT", string(rune('a'+i))+":1", "returned_connection", base+10+i*10)
		if got := runtimeTargetTestReport(t, svc, req, base+20+i*10, raw); got.AcceptedCount != 1 {
			t.Fatal(got)
		}
	}
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "details.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	page := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID, Target: &target, NetworkContext: req.NetworkContext}}, base+50)
	if !page.TargetFound || !page.CurrentNetworkVerified || page.ScopeStatus != "current" || len(page.Items) != 2 || page.Complete || page.TotalRetainedItems != 3 {
		t.Fatalf("details %#v", page)
	}
	for _, item := range page.Items {
		if item.RawEvent == nil || item.Observation == nil || item.RawEvent.AttemptID != item.Observation.AttemptID || item.Observation.TargetEpoch != 0 || item.Observation.CoreAdmission.TargetEpoch == 0 {
			t.Fatal("raw epoch/identity or cold admission altered")
		}
	}
	next := targetPageForTest(t, svc, RuntimeTargetPageRequest{PageToken: page.NextPageToken}, base+51)
	if !next.Complete || len(next.Items) != 1 || next.Offset != 2 {
		t.Fatal("detail bound")
	}
	command := mutationRequestForTest(t, mutationTestNow, 9901, CoreMutationClearRuntimeTargetEvidence, targetClearPayloadForTest(page, page.Items[0]))
	_ = executeMutationForTest(t, svc, command, mutationTestNow.Add(60*time.Millisecond))
	empty := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID, Target: &target}}, base+70)
	if !empty.TargetFound || len(empty.Items) != 0 || !empty.Complete {
		t.Fatalf("cleared target conflated with absent %#v", empty)
	}
	target.Value = "absent.example"
	absent := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID, Target: &target}}, base+71)
	if absent.TargetFound || len(absent.Items) != 0 {
		t.Fatal("fabricated target")
	}
	network := *req.NetworkContext
	network.DNSEpoch++
	changed := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID, NetworkContext: &network}}, base+72)
	if changed.CurrentNetworkVerified || changed.ScopeStatus != "network_changed" {
		t.Fatal("old network called current")
	}
}

func TestRuntimeTargetAddressLookupPaginatesOnlyMatchingPortsAndKeepsTheSelector(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	req.NowUnixMS = mutationTestNow.UnixMilli()
	base := req.NowUnixMS
	plan := runtimeTargetTestBuild(t, svc, req)
	for i, event := range []struct {
		host string
		port uint16
	}{{"other.example", 443}, {"target.example", 443}, {"target.example", 8443}} {
		raw := runtimeTargetTestEvent(plan, event.host, "DIRECT", string(rune('a'+i))+":1", "returned_connection", base+10+int64(i))
		raw.DestinationPort = event.port
		if got := runtimeTargetTestReport(t, svc, req, base+20+int64(i), raw); got.AcceptedCount != 1 {
			t.Fatal(got)
		}
	}
	address := routing.TargetAddressFilter{Kind: routing.TargetDomain, Value: "target.example"}
	first := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{
		ProfileID: req.ProfileID, Address: &address, PageSize: 1,
	}}, base+30)
	if first.TotalRetainedItems != 2 || first.Complete || len(first.Items) != 1 || !address.Matches(first.Items[0].Lease.Target) ||
		first.SelectedAddress == nil || *first.SelectedAddress != address || first.SelectedTarget != nil {
		t.Fatalf("invalid filtered first page: %+v", first)
	}
	first.SelectedAddress.Value = "caller-mutated"
	last := targetPageForTest(t, svc, RuntimeTargetPageRequest{PageToken: first.NextPageToken}, base+31)
	if last.SnapshotID != first.SnapshotID || last.SelectedAddress == nil || *last.SelectedAddress != address ||
		!last.Complete || len(last.Items) != 1 || !address.Matches(last.Items[0].Lease.Target) ||
		last.Items[0].Lease.Target.Port == first.Items[0].Lease.Target.Port {
		t.Fatalf("invalid filtered continuation: %+v", last)
	}
	address.Port = 8443
	exact := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{
		ProfileID: req.ProfileID, Address: &address,
	}}, base+32)
	if !exact.Complete || exact.TotalRetainedItems != 1 || exact.Items[0].Lease.Target.Port != 8443 {
		t.Fatalf("port narrowed result: %+v", exact)
	}
}
func TestRuntimeTargetJournalClearReplaysAndRejectsStaleCASWithoutClearingOtherTargets(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	req.NowUnixMS = mutationTestNow.UnixMilli()
	base := req.NowUnixMS
	plan := runtimeTargetTestBuild(t, svc, req)
	for _, host := range []string{"a.example", "b.example"} {
		if got := runtimeTargetTestReport(t, svc, req, base+20, runtimeTargetTestEvent(plan, host, "DIRECT", host+":seed", "returned_connection", base+10)); got.AcceptedCount != 1 {
			t.Fatal(got)
		}
	}
	req.NowUnixMS = base + 25
	warm := runtimeTargetTestBuild(t, svc, req)
	a := runtimeTargetTestEvent(warm, "a.example", "DIRECT", "a:late", "returned_connection", base+30)
	b := runtimeTargetTestEvent(warm, "b.example", "DIRECT", "b:late", "returned_connection", base+30)
	page := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID}}, base+40)
	var selected RuntimeTargetPageItem
	for _, item := range page.Items {
		if item.Lease.Target.Value == "a.example" {
			selected = item
		}
	}
	payload := targetClearPayloadForTest(page, selected)
	command := mutationRequestForTest(t, mutationTestNow, 9902, CoreMutationClearRuntimeTargetEvidence, payload)
	first := executeMutationForTest(t, svc, command, mutationTestNow.Add(50*time.Millisecond))
	replay := executeMutationForTest(t, svc, command, mutationTestNow.Add(51*time.Millisecond))
	if !reflect.DeepEqual(first.TargetClear, replay.TargetClear) || first.TargetClear == nil || first.TargetClear.TargetEpoch <= selected.Lease.Epoch || len(first.Result) > maxMutationResultBytes {
		t.Fatal("clear replay lost exact result")
	}
	query, err := svc.queryCoreMutationAt(context.Background(), CoreMutationQueryRequest{LogicalID: command.LogicalID}, mutationTestNow.Add(52*time.Millisecond))
	if err != nil || !reflect.DeepEqual(query.TargetClear, first.TargetClear) {
		t.Fatalf("query %#v %v", query, err)
	}
	stale := mutationRequestForTest(t, mutationTestNow, 9903, CoreMutationClearRuntimeTargetEvidence, payload)
	rejected := executeMutationForTest(t, svc, stale, mutationTestNow.Add(53*time.Millisecond))
	if rejected.TargetClear != nil || rejected.State != MutationStateRejectedTerminal {
		t.Fatalf("stale clear %#v", rejected)
	}
	got := runtimeTargetTestReport(t, svc, req, base+60, a, b)
	if got.AcceptedCount != 1 || got.RejectedCount != 1 || got.Receipts[1].AcceptedTargetEpoch != b.TargetEpoch {
		t.Fatalf("clear crossed target ownership %#v", got)
	}
}

func TestRuntimeTargetJournalClearSurvivesSQLiteReopenWithExactHistoricalEpoch(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, req := runtimeTargetTestService(t, store)
	req.NowUnixMS = mutationTestNow.UnixMilli()
	base := req.NowUnixMS
	plan := runtimeTargetTestBuild(t, svc, req)
	runtimeTargetTestReport(t, svc, req, base+20, runtimeTargetTestEvent(plan, "persist-clear.example", "DIRECT", "clear:seed", "returned_connection", base+10))
	page := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID}}, base+30)
	command := mutationRequestForTest(t, mutationTestNow, 9904, CoreMutationClearRuntimeTargetEvidence, targetClearPayloadForTest(page, page.Items[0]))
	original := executeMutationForTest(t, svc, command, mutationTestNow.Add(40*time.Millisecond))
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	replacement := newServiceWithStore(reopened)
	defer replacement.Close()
	history, err := replacement.queryCoreMutationAt(context.Background(), CoreMutationQueryRequest{LogicalID: command.LogicalID}, mutationTestNow.Add(50*time.Millisecond))
	if err != nil || original.TargetClear == nil || !reflect.DeepEqual(original.TargetClear, history.TargetClear) {
		t.Fatalf("recovery %#v %v", history, err)
	}
	replay := executeMutationForTest(t, replacement, command, mutationTestNow.Add(60*time.Millisecond))
	if !reflect.DeepEqual(original.TargetClear, replay.TargetClear) {
		t.Fatal("reopened replay incremented epoch")
	}
}
