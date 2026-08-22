package appservice

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestScopedProxySetupLiveMedianAndFrozenPagesDoNotBorrowExpiredSamplesOrClear(t *testing.T) {
	svc, learner, lease, query, _, clock := enhancementLearningFixture(t)
	query.OriginalCandidateIdentity = query.Candidates[0].Identity
	chain := scopedChainCustodyForTest(query.Candidates[0].Identity, 1)
	deadline := clock.Load() + 500
	for i := 0; i < 4; i++ {
		q := query
		ms := int64(42)
		if i == 0 {
			q.Target.DNSValidUntilUnixMS, ms = deadline, 1
		}
		now := clock.Add(50)
		id := fmt.Sprintf("mixed-setup-%d", i)
		facts := RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[0].Identity, AttemptID: id, Kind: "adapter_return",
			StartedAtUnixMS: now - ms - 2, ObservedAtUnixMS: now, ElapsedMS: ms + 2, NativeChain: chain}
		w := &proxySetupTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, valid: true,
			timing: RuntimeEnhancementProxySetupTiming{AttemptID: id, CandidateIdentity: facts.CandidateIdentity, Protocol: "http_connect", RequestedAddress: "same.example:443",
				StartedAtUnixMS: now - ms, FinishedAtUnixMS: now, Elapsed: time.Duration(ms) * time.Millisecond}}
		if result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || result.Accepted != 1 {
			t.Fatal(result, err)
		}
	}
	for i := 0; i < 3; i++ {
		enhancementLearningIngest(t, learner, lease, query, clock, fmt.Sprintf("mixed-bidi-%d", i), query.Candidates[0].Identity, "two_way", "")
	}
	clock.Store(deadline)
	row := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if len(row.SetupPriors) != 1 || row.SetupPriors[0].SampleCount != 3 || row.SetupPriors[0].WaitingP50MS != 42 || row.SetupPriors[0].ValidUntilUnixMS <= deadline {
		t.Fatal("public median pooled an expired DNS measurement into current samples", row.SetupPriors)
	}
	health, hot := learner.Read(lease, query, clock.Load())
	if !hot || len(health.Health) != 1 || health.Health[0].Health.ProxySetupSampleCount != 3 || health.Health[0].Health.ProxySetupLatencyP50MS != 42 {
		t.Fatal("current public median disagrees with actual private ranking", health)
	}
	other := query
	other.Target.Identity.Value = "other.example"
	enhancementLearningIngest(t, learner, lease, other, clock, "other-page-bidi", other.Candidates[0].Identity, "two_way", "")
	before, err := svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()})
	if err != nil || len(before.Entries) != 2 {
		t.Fatal("two actual independent target records required", before, err)
	}
	first, err := svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{First: &RuntimeEnhancementTargetCachePageFirst{
		ProfileID: lease.Binding().ProfileID, PageSize: 1}}, time.UnixMilli(clock.Load()))
	if err != nil || first.NextPageToken == "" || first.Complete {
		t.Fatal("actual frozen two-target read did not issue continuation", first, err)
	}
	if _, err := svc.ClearRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Add(10)}); err != nil {
		t.Fatal(err)
	}
	last, err := svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{PageToken: first.NextPageToken}, time.UnixMilli(clock.Load()))
	if err != nil || !last.Complete || last.SnapshotUnixMS != first.SnapshotUnixMS {
		t.Fatal("clear rewrote original frozen current/source times", last, err)
	}
	combined := append(first.Read.Entries, last.Read.Entries...)
	if !reflect.DeepEqual(combined, before.Entries) {
		t.Fatal("clear/continuation mutated original captured setup cohort")
	}
	if _, hot := learner.Read(lease, query, clock.Load()); hot {
		t.Fatal("frozen read cursor resurrected cleared private waiting authority")
	}
}

// Trusted-port Core controls; actual native sockets and complete OP162 bytes
// are separately covered by the mobile producer test, not by these witnesses.
func TestScopedProxySetupPublicReadKeepsUnknownCurrentAndHistoricalDistinct(t *testing.T) {
	for _, state := range []string{"unknown", "current", "source-revoked", "permission-revoked", "expired", "insufficient", "chain-changed", "dial-failed", "transfer-only-fence"} {
		t.Run(state, func(t *testing.T) {
			svc, learner, lease, query, base, clock := enhancementLearningFixture(t)
			query.OriginalCandidateIdentity = query.Candidates[0].Identity
			chain := scopedChainCustodyForTest(query.Candidates[0].Identity, 1)
			count := 3
			if state == "insufficient" {
				count = 1
			}
			for i := 0; i < count; i++ {
				now := clock.Add(50)
				id := fmt.Sprintf("read-setup-%d", i)
				facts := RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: query.Candidates[0].Identity, AttemptID: id,
					Kind: "adapter_return", StartedAtUnixMS: now - 45, ObservedAtUnixMS: now, ElapsedMS: 45, NativeChain: chain}
				w := &proxySetupTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, valid: true,
					timing: RuntimeEnhancementProxySetupTiming{AttemptID: id, CandidateIdentity: facts.CandidateIdentity, Protocol: "socks5_connect", RequestedAddress: "same.example:443",
						StartedAtUnixMS: now - 42, FinishedAtUnixMS: now, Elapsed: 42 * time.Millisecond}}
				if result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || result.Accepted != 1 {
					t.Fatal(result, err)
				}
			}
			for i := 0; i < 3; i++ {
				enhancementLearningIngest(t, learner, lease, query, clock, fmt.Sprintf("read-bidi-%d", i), query.Candidates[0].Identity, "two_way", "")
			}
			reader := &scopedTransferCurrentTestReader{enhancementExecutionTestReader: base, clock: clock.Load}
			reader.read = func(_ context.Context, request RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
				observation := RuntimeEnhancementTargetTransferCurrentObservation{ObservedAtUnixMS: clock.Load()}
				observation.SampleChains = scopedPageTrustedTestObservations(request.SampleChains)
				if state != "unknown" {
					value := state != "source-revoked"
					observation.SourceCurrent = &value
				}
				return observation, nil
			}
			config := runtimeConfigForMutationTest(t, svc, lease.Binding().ProfileID)
			publication := base.runtimeCatalogTestReader.capture.Publication
			if _, err := svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
				ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: publication.OwnerEpoch, ExpectedArtifactSHA256: publication.ArtifactSHA256, NowUnixMS: clock.Load()}, reader); err != nil {
				t.Fatal(err)
			}
			// Admission replaced the reader object. Reacquire ordinary public
			// source custody rather than using the now-stale original learner.
			collection := enhancementCollectionPrepare(t, svc, config.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
			var err error
			learner, err = svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
			if err != nil {
				t.Fatal(err)
			}
			lease = collection.Leases()[0]
			if state == "transfer-only-fence" {
				scopedTransferThree(t, learner, lease, query, clock, "independent-transfer-baseline", query.Candidates[0].Identity, nil, 64<<10)
			}
			initial := scopedTransferReadForTest(t, svc, lease, clock.Load())
			if len(initial.SetupPriors) != 1 {
				t.Fatal("same candidate setup observations absent from public read", initial.SetupPriors)
			}
			deadline := initial.SetupPriors[0].ValidUntilUnixMS
			if state == "chain-changed" {
				chain.current.Store(false)
			}
			if state == "dial-failed" {
				for i := 0; i < 2; i++ {
					enhancementLearningIngest(t, learner, lease, query, clock, fmt.Sprintf("later-refusal-%d", i), query.Candidates[0].Identity, "adapter_error", "connection_refused")
				}
			}
			if state == "transfer-only-fence" {
				key, ok := learner.private.key(lease, query, clock.Load())
				if !ok {
					t.Fatal("source key missing")
				}
				entry := learner.private.cache.view.Load().entries[key]
				// Isolated reducer control: failed transfer writes must not
				// redefine independent connection waiting or authorize trials.
				if entry.comparisonFence == nil {
					t.Fatal("normal published entry lost independent write fence")
				}
				entry.comparisonFence.withdraw()
			}
			if state == "permission-revoked" {
				// Same established source, publicly committed permission withdrawn.
				store := svc.stateStore()
				slot := store.state.EnhancementGrants.Slots[0]
				now := time.UnixMilli(clock.Load())
				command := mutationRequestForTest(t, now, 864990, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{
					ProfileID: lease.Binding().ProfileID, RecordID: slot.Record.ID, ExpectedRecordRevision: slot.Record.Revision, ExpectedRecordSHA256: slot.Record.IdentitySHA256,
					ExpectedCollectionRevision: enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage),
					ExpectedSlotRevision:       enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, lease.Binding().ProfileID, enhancementGrantScopeSHA256(slot.Record.Scope))})
				if outcome := executeMutationForTest(t, svc, command, now); outcome.State != MutationStateCommitted {
					t.Fatal("public revoke did not commit", outcome)
				}
			}
			if state == "expired" {
				before := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
				version := svc.stateStore().versionLocked()
				clock.Store(deadline)
				expired, err := svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()})
				if err != nil || len(expired.Entries) != 1 || len(expired.Entries[0].SetupPriors) != 1 {
					t.Fatal("expiry of the first sample discarded later independent facts or diagnostic history", expired, err)
				}
				prior := expired.Entries[0].SetupPriors[0]
				if prior.SampleCount != uint32(count-1) || prior.EligibleForRank == nil || *prior.EligibleForRank ||
					prior.FirstObservedUnixMS <= initial.SetupPriors[0].FirstObservedUnixMS || prior.LastObservedUnixMS != initial.SetupPriors[0].LastObservedUnixMS {
					t.Fatal("expired setup sample was reused, rebased or still supplied three-sample eligibility", prior)
				}
				clock.Store(initial.SetupPriors[0].LastObservedUnixMS + routing.DefaultTargetEvidenceLimits().TTLMS)
				historical, err := svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()})
				if err != nil || len(historical.Entries) != 1 || len(historical.Entries[0].SetupPriors) != 1 {
					t.Fatal("expired passive history was silently removed or renewed", historical, err)
				}
				old := historical.Entries[0].SetupPriors[0]
				if old.State != "historical" || old.EligibleForRank == nil || *old.EligibleForRank || old.ValidUntilUnixMS != deadline || old.SampleCount != uint32(count) {
					t.Fatal("expired original setup facts were promoted or their original deadline changed", old)
				}
				if _, hot := learner.Read(lease, query, clock.Load()); hot {
					t.Fatal("expired original scope still supplies ranking health")
				}
				if !reflect.DeepEqual(before, svc.stateStore().state.RuntimeScopedTargetCache) || version != svc.stateStore().versionLocked() {
					t.Fatal("natural prior expiry rewrote durable original facts or permission state")
				}
				return
			}
			before := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
			version := svc.stateStore().versionLocked()
			row := scopedTransferReadForTest(t, svc, lease, clock.Load())
			if len(row.SetupPriors) != 1 {
				t.Fatal("read erased still retained diagnostic history", row.SetupPriors)
			}
			prior := row.SetupPriors[0]
			if prior.SampleCount != uint32(count) || prior.WaitingP50MS != 42 || prior.ValidUntilUnixMS != deadline || prior.CandidateIdentity != query.Candidates[0].Identity {
				t.Fatal("read changed original measured waiting/target/candidate/deadline", prior)
			}
			switch state {
			case "unknown":
				if prior.SourceCurrent != nil || prior.EligibleForRank != nil || prior.State != "observed_only" {
					t.Fatal("unknown source became false or executable waiting prior", prior)
				}
			case "current", "transfer-only-fence":
				if prior.EligibleForRank == nil || !*prior.EligibleForRank || prior.State != "waiting_prior_current" {
					t.Fatal("current independently available prior not shown", prior)
				}
			case "insufficient", "dial-failed":
				if prior.EligibleForRank == nil || *prior.EligibleForRank || prior.State != "observed_only" {
					t.Fatal("one ACK acquired ranking eligibility", prior)
				}
			default:
				if prior.EligibleForRank == nil || *prior.EligibleForRank || prior.State != "historical" {
					t.Fatal("revoked/expired observations remained current", prior)
				}
			}
			if state == "chain-changed" || state == "dial-failed" || state == "transfer-only-fence" {
				health, _ := learner.Read(lease, query, clock.Load())
				used := false
				for _, value := range health.Health {
					used = used || value.Identity == query.Candidates[0].Identity && value.Health.ProxySetupSampleCount >= 3
				}
				if used != (state == "transfer-only-fence") {
					t.Fatal("public waiting eligibility disagrees with actual private Rank projection", state, used, prior)
				}
			}
			row.SetupPriors[0].WaitingP50MS = 999
			if row.SetupPriors[0].SourceCurrent != nil {
				*row.SetupPriors[0].SourceCurrent = !*row.SetupPriors[0].SourceCurrent
			}
			again := scopedTransferReadForTest(t, svc, lease, clock.Load())
			if again.SetupPriors[0].WaitingP50MS != 42 || !reflect.DeepEqual(before, svc.stateStore().state.RuntimeScopedTargetCache) || version != svc.stateStore().versionLocked() {
				t.Fatal("public waiting read aliases or persists samples/state")
			}
		})
	}
}
