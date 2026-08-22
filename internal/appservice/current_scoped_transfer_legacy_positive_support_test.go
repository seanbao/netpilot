package appservice

import (
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Public Core scope consent and actual opaque flow/trial constructors over a
// trusted Native test port. Controlled clocks/windows do not prove wall-clock
// downloads, Native actor authenticity, device routing or throughput gains.
type legacyPositiveScopedTransfer struct {
	svc     *Service
	reader  *enhancementExecutionTestReader
	learner *RuntimeEnhancementTargetLearner
	lease   *RuntimeEnhancementExecutionLease
	query   RuntimeEnhancementTargetQuery
	clock   *atomic.Int64
	refresh uint64
}

func newLegacyPositiveScopedTransfer(t *testing.T, store *stateStore, directBaseline bool) *legacyPositiveScopedTransfer {
	t.Helper()
	svc, review, reader, now := enhancementExecutionFixture(t, store)
	proxy := RuntimeEnhancementObject{ObjectID: "n2", Name: "demo-ss-1", Kind: "Shadowsocks", Complete: true,
		TCP: true, UDP: true, Direction: "proxy", SemanticSHA256: "sha256:" + strings.Repeat("b", 64), RuntimeIdentity: "rn1:" + strings.Repeat("c", 32),
		EffectiveMembers: []string{}, Providers: []RuntimeEnhancementProvider{}}
	reader.graph.Objects = append(reader.graph.Objects, proxy)
	reader.graph.Roots = append(reader.graph.Roots, RuntimeEnhancementRoot{Name: "DIRECT", ObjectID: "n1"})
	reader.graph.Objects[0].EffectiveMembers = []string{"n1", "n2"}
	reader.graph.Objects[0].RawSelected = proxy.Name
	if directBaseline {
		reader.graph.Objects[0].RawSelected = "DIRECT"
	}
	reader.graph.ObjectCount = uint32(len(reader.graph.Objects))
	yes := true
	review.Permissions.ProxyToDirect, review.Permissions.DirectToProxy = &yes, &yes
	enhancementRuntimeTestConfirm(t, svc, review, now, 927801)
	if len(svc.stateStore().enhancementGrantCommitted) != 1 {
		t.Fatalf("public Confirm did not retain anchor before collection: slots=%+v clock=%d runtime-clock=%d", svc.stateStore().state.EnhancementGrants.Slots, svc.stateStore().state.EnhancementGrants.ClockUnixMS, svc.stateStore().enhancementRuntimeClockUnixMS)
	}
	clock := &atomic.Int64{}
	clock.Store(max(now.Add(5*time.Millisecond).UnixMilli(), time.Now().Add(5*time.Millisecond).UnixMilli()))
	collection := enhancementCollectionPrepare(t, svc, review.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	if len(collection.Leases()) != 1 {
		t.Fatalf("confirmed current scope did not produce exact one opaque lease: slots=%+v anchors=%d", svc.stateStore().state.EnhancementGrants.Slots, len(svc.stateStore().enhancementGrantCommitted))
	}
	learner, err := svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil {
		t.Fatal(err)
	}
	q := RuntimeEnhancementTargetQuery{Target: routing.TargetDescriptor{Identity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "download.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved},
		DNSContextID: "current-scoped-transfer-positive-dns", RuleSpace: "main", RuleFingerprint: "sha256:" + strings.Repeat("a", 64), OriginalAdapter: "AUTO", BindingOrdinal: 1,
		Candidates: []routing.ScopedNativeRankCandidate{{Identity: "actual-proxy/" + proxy.RuntimeIdentity, Direction: "proxy"}, {Identity: "actual-direct/" + reader.graph.Objects[1].RuntimeIdentity, Direction: "direct"}}}
	if directBaseline {
		q.Candidates[0], q.Candidates[1] = q.Candidates[1], q.Candidates[0]
	}
	q.OriginalCandidateIdentity = q.Candidates[0].Identity
	f := &legacyPositiveScopedTransfer{svc: svc, reader: reader, learner: learner, lease: collection.Leases()[0], query: q, clock: clock}
	b := f.lease.Binding()
	if !*b.Permissions.ProxyToDirect || !*b.Permissions.DirectToProxy || !f.lease.Current() {
		t.Fatal("explicit direction consent/current scope missing")
	}
	t.Cleanup(func() { _ = svc.Close() })
	return f
}

func (f *legacyPositiveScopedTransfer) freshCapture(t *testing.T) {
	t.Helper()
	f.refresh++
	f.reader.graph.CaptureID = fmt.Sprintf("%032x", 0x927800+f.refresh)
	f.reader.graph.IssuedAtUnixMS = f.clock.Load()
	f.reader.graph.ValidUntilUnixMS = f.clock.Load() + 29_000
	collection := enhancementCollectionPrepare(t, f.svc, f.lease.Binding().ProfileID, func() time.Time { return time.UnixMilli(f.clock.Load()) })
	learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil {
		t.Fatal("independent current same-source capture", err)
	}
	f.learner, f.lease = learner, collection.Leases()[0]
}

func (f *legacyPositiveScopedTransfer) opened(t *testing.T, id string, candidate int, trial *RuntimeEnhancementTransferTrial, address string, fake bool, chain []string) *RuntimeEnhancementTargetFlow {
	t.Helper()
	now := f.clock.Add(10)
	if chain == nil {
		chain = []string{f.query.Candidates[candidate].Identity, "AUTO"}
	}
	w := &scopedTransferTestAdmission{lease: f.lease, live: true, facts: RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: f.query.Candidates[candidate].Identity,
		AttemptID: id, Kind: "transport_opened", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, StartedUnixNS: now * 1_000_000, ObservedUnixNS: now * 1_000_000,
		AdapterChain: chain, RequestedAddress: address, DestinationIsFakeIP: fake, Trial: trial}}
	flow, err := f.learner.AdmitEstablishedFlow(w)
	if err != nil || flow == nil || !flow.Current() {
		t.Fatal("genuine opaque opened flow missing", err)
	}
	return flow
}

func (f *legacyPositiveScopedTransfer) stream(t *testing.T, id string, candidate int, trial *RuntimeEnhancementTransferTrial, address string, fake bool, chain []string, down int64) *RuntimeEnhancementTargetFlow {
	t.Helper()
	flow := f.opened(t, id, candidate, trial, address, fake, chain)
	for seq := int64(1); seq <= 3; seq++ {
		scopedTransferWindow(t, f.learner, flow, f.clock, seq, time.Second, down)
	}
	return flow
}

func (f *legacyPositiveScopedTransfer) health(t *testing.T) RuntimeEnhancementTargetHealth {
	t.Helper()
	h, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok {
		t.Fatal("current source health unavailable")
	}
	return h
}

func (f *legacyPositiveScopedTransfer) rank(t *testing.T, h RuntimeEnhancementTargetHealth) routing.ScopedNativeRankResult {
	t.Helper()
	r, err := routing.PrepareScopedNativeRank(f.learner.private.profile, f.learner.private.generation, f.learner.private.collection.Planning().Behavior, f.query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	match, _ := routing.RoutePlanTargetMatchKey(f.query.Target.Identity)
	result, err := r.Rank(routing.ScopedNativeRankInput{NowUnixMS: f.clock.Load(), ValidUntilUnixMS: f.lease.Binding().ValidUntilUnixMS,
		Network: f.learner.private.network, MatchKey: match, Health: h.Health,
		HealthObservedAtUnixMS: h.ObservedAtUnixMS, HealthValidUntilUnixMS: h.ValidUntilUnixMS, TransferTrialPreference: h.TransferTrialPreference,
		TransferCollectionPreference: h.TransferCollectionPreference, TransferComparison: h.TransferComparison})
	if err != nil {
		t.Fatal("single canonical scoped Rank", err)
	}
	return result
}

func currentScopedLegacyTransferPromotesBothDirections(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprintf("direct-baseline-%t", direct), func(t *testing.T) {
			f := newLegacyPositiveScopedTransfer(t, nil, direct)
			before := cloneStateFile(f.svc.stateStore().state)
			for i := 0; i < 3; i++ {
				f.stream(t, fmt.Sprintf("baseline-%d", i), 0, nil, "198.51.100.1", false, nil, 64<<10)
			}
			h := f.health(t)
			if h.Trial == nil || h.TransferTrialPreference == nil {
				t.Fatal("qualified three-stream baseline did not issue a bounded actual trial")
			}
			trial, metadata := h.Trial, h.Trial.Metadata()
			if metadata.MaxNewConnections != 3 || metadata.MaxConcurrentConnections != 1 || metadata.DialTimeoutMS != 1000 || metadata.BaselineIdentity != f.query.Candidates[0].Identity || metadata.CandidateIdentity != f.query.Candidates[1].Identity {
				t.Fatal("original finite trial credit/provenance changed", metadata)
			}
			for n := 1; n <= 3; n++ {
				f.stream(t, fmt.Sprintf("candidate-%d", n), 1, trial, "198.51.100.1", false, nil, 512<<10)
				h = f.health(t)
				ranked := f.rank(t, h)
				row := scopedTransferReadForTest(t, f.svc, f.lease, f.clock.Load())
				if row.Transfer == nil || row.Transfer.Trial == nil || row.Transfer.Trial.IdentitySHA256 != metadata.IdentitySHA256 || row.Transfer.Trial.ValidUntilUnixMS != metadata.ValidUntilUnixMS || len(row.Transfer.Paths) != 2 {
					t.Fatal("public detached read lost exact trial/path identity", row)
				}
				if n < 3 && (h.TransferComparison != nil || ranked.OrderedCandidateIdentities[0] != metadata.BaselineIdentity || row.Transfer.State == "comparison_ready") {
					t.Fatal("one/partial candidate sample changed baseline", n, ranked, row.Transfer)
				}
				if n == 3 && (h.TransferComparison == nil || h.TransferComparison.BaselineSamples != 3 || h.TransferComparison.CandidateSamples != 3 || ranked.OrderedCandidateIdentities[0] != metadata.CandidateIdentity || ranked.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || row.Transfer.State != "comparison_ready" || row.Transfer.RequestedDestinationRelation != "same") {
					t.Fatal("qualified independent comparison did not promote permitted faster direction", ranked, row.Transfer)
				}
			}
			after := f.svc.stateStore().state
			if !reflect.DeepEqual(before.Profiles, after.Profiles) || !reflect.DeepEqual(before.RuleOverlays, after.RuleOverlays) || !reflect.DeepEqual(before.MetricSamples, after.MetricSamples) || !reflect.DeepEqual(before.DecisionCache, after.DecisionCache) {
				t.Fatal("scoped transfer changed business settings/global evidence")
			}
		})
	}
}

func currentScopedLegacyTransferRelearning(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprintf("direct-baseline-%t", direct), func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			f := newLegacyPositiveScopedTransfer(t, store, direct)
			for i := 0; i < 3; i++ {
				f.stream(t, fmt.Sprintf("old-base-%d", i), 0, nil, "198.51.100.1", false, nil, 64<<10)
			}
			h := f.health(t)
			if h.Trial == nil {
				t.Fatal("original trial absent")
			}
			oldTrial, oldMeta := h.Trial, h.Trial.Metadata()
			key, _ := f.learner.private.key(f.lease, f.query, f.clock.Load())
			old := cloneScopedTransferState(f.learner.private.cache.view.Load().entries[key].transfer)
			f.clock.Store(old.Decision.ValidUntilUnixMS - 12_000)
			f.freshCapture(t)
			late := f.opened(t, "pre-expiry-retained-flow", 0, nil, "198.51.100.1", false, nil)
			for i := 0; i < 3; i++ {
				f.stream(t, fmt.Sprintf("pre-expiry-full-cohort-%d", i), 0, nil, "198.51.100.1", false, nil, 64<<10)
			}
			if !reflect.DeepEqual(old, f.learner.private.cache.view.Load().entries[key].transfer) {
				t.Fatal("extra pre-expiry connections rewrote/refilled the original full cohort")
			}
			f.clock.Store(old.Decision.ValidUntilUnixMS + 1)
			f.freshCapture(t)
			if oldTrial.Current() {
				t.Fatal("old trial resurrected at exact original expiry")
			}
			for i := 0; i < 3; i++ {
				f.stream(t, fmt.Sprintf("fresh-base-%d", i), 0, nil, "198.51.100.1", false, nil, 64<<10)
				if i < 2 && f.health(t).Trial != nil {
					t.Fatal("partial fresh cohort received a new trial before three independent flows")
				}
			}
			fresh := f.health(t)
			if fresh.Trial == nil || fresh.Trial.Metadata().IdentitySHA256 == oldMeta.IdentitySHA256 || fresh.Trial.Metadata().MaxNewConnections != 3 || fresh.Trial.Metadata().MaxConcurrentConnections != 1 {
				t.Fatal("three truly fresh flows failed to issue a new bounded trial", fresh)
			}
			entry := f.learner.private.cache.view.Load().entries[key]
			if entry.transfer.Decision.RelearnAfterUnixMS != old.Decision.ValidUntilUnixMS || len(entry.transfer.Decision.Samples) != 3 {
				t.Fatal("new cohort lost original admission boundary", entry.transfer.Decision)
			}
			for _, sample := range entry.transfer.Decision.Samples {
				if sample.StartedUnixNS <= old.Decision.ValidUntilUnixMS*1_000_000 {
					t.Fatal("pre-boundary connection became a fresh sample")
				}
			}
			before := cloneScopedTransferState(entry.transfer)
			// Report the older retained flow at the current controlled time; do not
			// move the Core clock backwards to its original start. Its first window
			// spans the real admitted pre-boundary lifetime without changing custody.
			elapsed := time.Duration(f.clock.Load()-late.private.facts.StartedAtUnixMS+1000) * time.Millisecond
			scopedTransferWindow(t, f.learner, late, f.clock, 1, elapsed, 64<<10)
			for seq := int64(2); seq <= 3; seq++ {
				scopedTransferWindow(t, f.learner, late, f.clock, seq, time.Second, 64<<10)
			}
			if !reflect.DeepEqual(before, f.learner.private.cache.view.Load().entries[key].transfer) {
				t.Fatal("late windows on a pre-boundary retained actual flow changed new cohort")
			}
			loaded, err := store.coreState.Load()
			if err != nil || !reflect.DeepEqual(store.state.RuntimeScopedTargetCache, loaded.state.RuntimeScopedTargetCache) {
				t.Fatal("SQLite lost exact fresh boundary/samples", err)
			}
			for _, cutoff := range []int64{-1, entry.transfer.Decision.CreatedUnixMS, entry.transfer.Decision.CreatedUnixMS + 1} {
				bad := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
				bad.Entries[0].Transfer.Decision.RelearnAfterUnixMS = cutoff
				state := cloneStateFile(store.state)
				state.RuntimeScopedTargetCache = bad
				if validateRuntimeEnhancementTargetCacheState(&state) == nil {
					t.Fatal("invalid persisted fresh admission boundary accepted")
				}
			}
		})
	}
}

func currentScopedLegacyTransferReuseMatrix(t *testing.T) {
	// Explicit reuse preserves original positive/negative capabilities. These
	// subtests are not additional unique coverage or real Native/download proof.
	for _, tc := range []struct {
		name string
		test func(*testing.T)
	}{
		{"idle-replay", TestScopedTransferWindowReplayAndNormalIdleDoNotCreateSampleOrStop},
		{"incomplete-trial-baseline", TestScopedTransferDNSExpiredTrialStopsOnlyAndDoesNotRenewBaselineOrHealthyFacts},
		{"own-budget-stop", TestScopedTransferDialBudgetFailureRetiresWithoutTargetFailureAndRetainsBaseline},
		{"contrary-later-progress", TestScopedTransferLaterNonOverlappingCandidateSegmentWithdrawsOriginalAdvantage},
		{"atomic-stop-retry", TestScopedTransferActualSQLiteFailedStopKeepsSameNativeWindowRetryableAndOldCreditSuspended},
		{"restart-inert-original-trial", TestScopedTransferOriginalIssuanceAndStopPersistInertAcrossActualSQLiteRestart},
		{"source-ABA-revoke", TestScopedTransferNativeSourceABAAndGrantRevokeRetireObservationIndependently},
	} {
		t.Run(tc.name, tc.test)
	}
}

func currentScopedLegacyTransferMixedSamples(t *testing.T) {
	for _, name := range []string{"valid-same", "valid-changed-requested-destination", "valid-remote-dns-unobserved", "missing marker", "different trial", "different leaf", "different address", "different fake IP provenance"} {
		t.Run(name, func(t *testing.T) {
			remote := name == "valid-remote-dns-unobserved"
			f := newLegacyPositiveScopedTransfer(t, nil, remote)
			for i := 0; i < 3; i++ {
				f.stream(t, fmt.Sprintf("mixed-base-%d", i), 0, nil, "198.51.100.1", false, nil, 64<<10)
			}
			h := f.health(t)
			if h.Trial == nil {
				t.Fatal("positive current baseline has no independently issued trial")
			}
			trial := h.Trial
			for i := 0; i < 3; i++ {
				marker, address, fake, chain := trial, "198.51.100.1", false, []string{f.query.Candidates[1].Identity, "AUTO"}
				switch name {
				case "valid-changed-requested-destination":
					address = "198.51.100.2"
				case "valid-remote-dns-unobserved":
					address = ""
				case "missing marker":
					marker = nil
				case "different trial":
					if i == 1 {
						// A forged/foreign trial cannot enter the original Core flow
						// factory; metadata alone never supplies a trial capability.
						now := f.clock.Add(10)
						w := &scopedTransferTestAdmission{lease: f.lease, live: true, facts: RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: f.query.Candidates[1].Identity, AttemptID: "foreign-trial", Kind: "transport_opened", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, StartedUnixNS: now * 1_000_000, ObservedUnixNS: now * 1_000_000, AdapterChain: chain, RequestedAddress: address, Trial: &RuntimeEnhancementTransferTrial{}}}
						if flow, err := f.learner.AdmitEstablishedFlow(w); err == nil || flow != nil {
							t.Fatal("literal trial entered real opened-flow constructor")
						}
						continue
					}
				case "different leaf":
					if i == 1 {
						chain = []string{"other-node", "AUTO"}
					}
				case "different address":
					if i == 1 {
						address = "198.51.100.2"
					}
				case "different fake IP provenance":
					if i == 1 {
						fake = true
					}
				}
				f.stream(t, fmt.Sprintf("mixed-candidate-%d", i), 1, marker, address, fake, chain, 512<<10)
			}
			h = f.health(t)
			if strings.HasPrefix(name, "valid-") {
				want := routing.TransferSameRequestedDestination
				if name == "valid-changed-requested-destination" {
					want = routing.TransferChangedRequestedDestination
				}
				if remote {
					want = routing.TransferOriginUnobserved
				}
				if h.TransferComparison == nil || h.TransferComparison.RequestedDestinationRelation != want {
					t.Fatal("genuine current comparison lost or mislabeled actual address relation", h.TransferComparison)
				}
			} else if h.TransferComparison != nil {
				t.Fatal("mixed/unattributed current flows formed an executable comparison", name, h.TransferComparison)
			}
			if trial.Metadata().MaxNewConnections != 3 || trial.Metadata().MaxConcurrentConnections != 1 {
				t.Fatal("negative sample handling changed original trial ceiling")
			}
		})
	}
}
