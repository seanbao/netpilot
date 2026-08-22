package appservice

import (
	"context"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Positive expiry assertions require normal public Confirm and the trusted
// scoped outcome port; serialized catalog diagnostics are never authority.
func TestRuntimeCatalogTargetExpiryKeepsColdIssuanceAndRefreshesCache(t *testing.T) {
	_, learner, lease, query, _, clock := enhancementLearningFixture(t)
	query.Target.Source, query.Target.DNSValidUntilUnixMS = routing.TargetSourceDNS, clock.Load()+100
	enhancementLearningIngest(t, learner, lease, query, clock, "native:cold-expiry1", query.Candidates[1].Identity, "two_way", "")
	hot, ok := learner.Read(lease, query, clock.Load())
	if !ok {
		t.Fatal("confirmed actual two-way target did not become hot")
	}
	expires := hot.ValidUntilUnixMS
	source := lease.Binding()
	if source.ValidUntilUnixMS <= expires {
		t.Fatal("short target evidence revoked the still-valid cold source")
	}
	clock.Store(expires - 1)
	if live, ok := learner.Read(lease, query, clock.Load()); !ok || live.ValidUntilUnixMS != expires || lease.Binding().ValidUntilUnixMS != source.ValidUntilUnixMS {
		t.Fatal("live same-target cache was needlessly renewed", live)
	}
	clock.Store(expires)
	if _, ok := learner.Read(lease, query, clock.Load()); ok || !lease.Current() || !learner.Current() {
		t.Fatal("target expiry either reused stale evidence or retired independent current source")
	}
	query.Target.DNSValidUntilUnixMS = expires + 1000
	enhancementLearningIngest(t, learner, lease, query, clock, "native:cold-expiry2", query.Candidates[1].Identity, "two_way", "")
	refreshed, ok := learner.Read(lease, query, clock.Load())
	if !ok || refreshed.ObservedAtUnixMS <= hot.ObservedAtUnixMS || refreshed.ValidUntilUnixMS <= expires || refreshed.ValidUntilUnixMS > source.ValidUntilUnixMS || lease.Binding().RecordID != source.RecordID {
		t.Fatal("fresh cold actual outcome failed to refresh only target cache within original current source", refreshed)
	}
}

func TestRuntimeCatalogReportsEnforceEachIssuedDeadline(t *testing.T) {
	for _, kind := range []string{"cold-after-hot", "hot-started-before-expiry", "hot-at-expiry", "cold-at-catalog-expiry"} {
		t.Run(kind, func(t *testing.T) {
			_, learner, lease, query, _, clock := enhancementLearningFixture(t)
			query.Target.Source, query.Target.DNSValidUntilUnixMS = routing.TargetSourceDNS, clock.Load()+100
			enhancementLearningIngest(t, learner, lease, query, clock, "native:deadline-cold", query.Candidates[1].Identity, "two_way", "")
			hot, ok := learner.Read(lease, query, clock.Load())
			if !ok {
				t.Fatal("actual scoped positive fixture missing")
			}
			at, want := hot.ValidUntilUnixMS, 0
			switch kind {
			case "hot-started-before-expiry":
				at, want = hot.ValidUntilUnixMS-1, 1
			case "cold-after-hot":
				at, want = hot.ValidUntilUnixMS+53, 1
				query.Target.DNSValidUntilUnixMS = at + 1000
			case "cold-at-catalog-expiry":
				at = lease.Binding().ValidUntilUnixMS
				query.Target.DNSValidUntilUnixMS = at + 1000
			}
			clock.Store(at)
			witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: query.Candidates[1].Identity, AttemptID: "native:deadline2", Kind: "transport_closed", StartedAtUnixMS: at - 1, ObservedAtUnixMS: at, UploadBytes: 7, DownloadBytes: 11}}
			got, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
			if got.Accepted != want || want == 1 && err != nil || want == 0 && got.Ignored != 1 && err == nil {
				t.Fatalf("%s borrowed the wrong scoped source/DNS evidence deadline: %+v %v", kind, got, err)
			}
		})
	}
}

func TestRuntimeCatalogDiagnosticReturnedConnectionCannotCreateGlobalHotAuthority(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	cold := runtimeCatalogTestBuild(t, svc, req)
	event := runtimeCatalogTestEvent(t, cold, 0, "a.example", "AUTO", "cold:diagnostic", "returned_connection", req.NowUnixMS+10)
	if got := runtimeCatalogTestReport(t, svc, req, req.NowUnixMS+20, event); got.AcceptedCount != 1 {
		t.Fatal("diagnostic metadata admission unexpectedly failed", got)
	}
	req.NowUnixMS += 30
	if hot := runtimeCatalogTestBuild(t, svc, req); len(hot.TargetPlans) != 0 {
		t.Fatal("serialized returned_connection metadata minted implicit all-rules hot execution")
	}
}
