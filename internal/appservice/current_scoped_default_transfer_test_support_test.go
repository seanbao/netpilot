package appservice

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Public rule Preview/Confirm and the real Core opaque constructors over the
// existing trusted Native test port. Controlled clocks/windows prove Core and
// SQLite behavior, not Native reservation counters, sockets or device routing.
type defaultScopedTransferFixture struct {
	svc        *Service
	reader     *enhancementTargetReviewTestReader
	clock      *atomic.Int64
	collection *RuntimeEnhancementExecutionCollection
	learner    *RuntimeEnhancementTargetLearner
	lease      *RuntimeEnhancementExecutionLease
	query      RuntimeEnhancementTargetQuery
	row        uint32
	metered    bool
	refresh    uint64
	commands   []CoreMutationExecuteRequest
}

func newDefaultScopedTransfer(t *testing.T, store *stateStore, row uint32, metered bool, additional ...uint32) *defaultScopedTransferFixture {
	t.Helper()
	svc, request, reader, _ := enhancementTargetReviewFixture(t, store)
	reader.graph.Objects = append(reader.graph.Objects, RuntimeEnhancementObject{ObjectID: "n2", Name: "demo-ss-1", Kind: "Shadowsocks", Complete: true,
		TCP: true, UDP: true, Direction: "proxy", SemanticSHA256: "sha256:" + strings.Repeat("b", 64), RuntimeIdentity: "rn1:" + strings.Repeat("c", 32),
		EffectiveMembers: []string{}, Providers: []RuntimeEnhancementProvider{}})
	reader.graph.Roots = append(reader.graph.Roots, RuntimeEnhancementRoot{Name: "demo-ss-1", ObjectID: "n2"})
	reader.graph.Objects[0].EffectiveMembers = []string{"n2", "n1"}
	reader.graph.Objects[0].RawSelected = "demo-ss-1"
	reader.graph.ObjectCount = uint32(len(reader.graph.Objects))
	f := &defaultScopedTransferFixture{svc: svc, reader: reader, clock: &atomic.Int64{}, row: row, metered: metered}
	profile := request.ProfileID
	config := runtimeConfigForMutationTest(t, svc, profile)
	pub := reader.runtimeCatalogTestReader.capture.Publication
	accepted, err := svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{ProfileID: profile,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}, reader)
	if err != nil {
		t.Fatal("current actual source re-admission", err)
	}
	for _, ordinal := range append([]uint32{row}, additional...) {
		config = runtimeConfigForMutationTest(t, svc, profile)
		yes, no := true, false
		permissions := EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{},
			DirectToProxy: &no, ProxyToDirect: &yes, ActiveProbe: &no, Hedge: &no}
		if ordinal == 1 {
			permissions.WithinOriginalGroup, permissions.ProxyToDirect = &no, &no
			permissions.DirectToProxy, permissions.OtherGroupNames = &yes, []string{"AUTO"}
		}
		review, err := svc.PreviewEnhancementRuleGrant(t.Context(), EnhancementRuleGrantReviewRequest{ProfileID: profile,
			ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
			CatalogIdentitySHA256: accepted.Catalog.IdentitySHA256, BindingOrdinal: ordinal, Permissions: permissions})
		if err != nil || review.Scope.Kind != "rule" || review.Scope.Rule == nil || review.Scope.Rule.BindingOrdinal != ordinal {
			t.Fatal("exact original occurrence public rule review", review, err)
		}
		command := mutationRequestForTest(t, time.Now(), 974600+int(ordinal), CoreMutationConfirmEnhancementGrant,
			confirmEnhancementGrantMutationPayload{ProfileID: profile, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
				ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
		outcome, err := svc.ExecuteCoreMutation(t.Context(), command)
		if err != nil || outcome.State != MutationStateCommitted || outcome.Replayed {
			t.Fatal("independent current rule consent did not commit", outcome, err)
		}
		f.commands = append(f.commands, command)
	}
	f.clock.Store(time.Now().Add(5 * time.Millisecond).UnixMilli())
	f.prepare(t, profile)
	t.Cleanup(func() { _ = svc.Close() })
	return f
}

func (f *defaultScopedTransferFixture) prepare(t *testing.T, profile string) {
	t.Helper()
	request := enhancementCollectionRequest(t, f.svc, profile)
	request.NetworkContext.Metered = f.metered
	collection, err := f.svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return time.UnixMilli(f.clock.Load()) })
	if err != nil || collection == nil || !collection.Current() {
		t.Fatal("real opaque current rule collection", err)
	}
	learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil {
		t.Fatal(err)
	}
	for _, lease := range collection.Leases() {
		binding := lease.Binding()
		if binding.Scope.Rule != nil && binding.Scope.Rule.BindingOrdinal == f.row {
			f.lease = lease
		}
	}
	if f.lease == nil || !f.lease.Current() || collection.Planning().Network.Metered != f.metered {
		t.Fatal("scope or metered context was borrowed")
	}
	binding := f.lease.Binding()
	rule := binding.Scope.Rule
	if rule.OriginalAdapter != []string{"AUTO", "DIRECT"}[f.row] || *binding.Permissions.ActiveProbe || *binding.Permissions.Hedge ||
		f.row == 0 && (!*binding.Permissions.ProxyToDirect || *binding.Permissions.DirectToProxy || len(binding.Permissions.OtherGroups) != 0) ||
		f.row == 1 && (!*binding.Permissions.DirectToProxy || *binding.Permissions.ProxyToDirect || *binding.Permissions.WithinOriginalGroup || len(binding.Permissions.OtherGroups) != 1 || binding.Permissions.OtherGroups[0].Name != "AUTO") {
		t.Fatal("rule direction and other-group permissions were inferred", binding)
	}
	candidates := []routing.ScopedNativeRankCandidate{{Identity: "actual-proxy/" + f.reader.graph.Objects[2].RuntimeIdentity, Direction: "proxy"},
		{Identity: "actual-direct/" + f.reader.graph.Objects[1].RuntimeIdentity, Direction: "direct"}}
	if f.row == 1 {
		candidates[0], candidates[1] = candidates[1], candidates[0]
	}
	f.query = RuntimeEnhancementTargetQuery{Target: routing.TargetDescriptor{Identity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: rule.Value,
		Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved},
		DNSContextID: "current-default-transfer-dns", RuleSpace: rule.RuleSpace, RuleFingerprint: rule.RuleFingerprint, BindingOrdinal: rule.BindingOrdinal,
		OriginalAdapter: rule.OriginalAdapter, OriginalCandidateIdentity: candidates[0].Identity, Candidates: candidates}
	f.collection, f.learner = collection, learner
}

func (f *defaultScopedTransferFixture) forRow(t *testing.T, row uint32) *defaultScopedTransferFixture {
	t.Helper()
	c := *f
	c.row, c.lease = row, nil
	c.prepare(t, f.lease.Binding().ProfileID)
	return &c
}

func (f *defaultScopedTransferFixture) freshCapture(t *testing.T) {
	t.Helper()
	f.refresh++
	f.reader.graph.CaptureID = fmt.Sprintf("%032x", 0x974600+f.refresh)
	f.reader.graph.IssuedAtUnixMS, f.reader.graph.ValidUntilUnixMS = f.clock.Load(), f.clock.Load()+29_000
	f.prepare(t, f.lease.Binding().ProfileID)
}

func (f *defaultScopedTransferFixture) admission(id string, candidate int, trial *RuntimeEnhancementTransferTrial) *scopedTransferTestAdmission {
	now := f.clock.Add(10)
	chain := []string{"demo-ss-1", "AUTO"}
	if f.query.Candidates[candidate].Direction == "direct" {
		chain = []string{"DIRECT"}
	}
	return &scopedTransferTestAdmission{lease: f.lease, live: true, facts: RuntimeEnhancementTargetOutcome{Query: f.query,
		CandidateIdentity: f.query.Candidates[candidate].Identity, AttemptID: id, Kind: "transport_opened", StartedAtUnixMS: now - 5,
		ObservedAtUnixMS: now, StartedUnixNS: now * 1_000_000, ObservedUnixNS: now * 1_000_000,
		AdapterChain: chain, RequestedAddress: "198.51.100.1", Trial: trial}}
}

func (f *defaultScopedTransferFixture) open(t *testing.T, id string, candidate int, trial *RuntimeEnhancementTransferTrial) *RuntimeEnhancementTargetFlow {
	t.Helper()
	flow, err := f.learner.AdmitEstablishedFlow(f.admission(id, candidate, trial))
	if err != nil || flow == nil || !flow.Current() {
		t.Fatal("normal opaque original flow custody", err)
	}
	return flow
}

func (f *defaultScopedTransferFixture) window(t *testing.T, flow *RuntimeEnhancementTargetFlow, seq int64, down int64) RuntimeEnhancementTargetOutcome {
	t.Helper()
	return scopedTransferWindow(t, f.learner, flow, f.clock, seq, time.Second, down)
}

func (f *defaultScopedTransferFixture) three(t *testing.T) ([]*RuntimeEnhancementTargetFlow, RuntimeEnhancementTargetOutcome, model.StateVersion) {
	t.Helper()
	var flows []*RuntimeEnhancementTargetFlow
	var last RuntimeEnhancementTargetOutcome
	var before model.StateVersion
	for i := 0; i < 3; i++ {
		flow := f.open(t, fmt.Sprintf("baseline-%d", i), 0, nil)
		for seq := int64(1); seq <= 3; seq++ {
			before = f.svc.stateStore().versionLocked()
			last = f.window(t, flow, seq, 256_000)
		}
		flows = append(flows, flow)
	}
	return flows, last, before
}

func (f *defaultScopedTransferFixture) entry(t *testing.T) runtimeEnhancementTargetLearningEntry {
	t.Helper()
	key, ok := f.learner.private.key(f.lease, f.query, f.clock.Load())
	if !ok {
		t.Fatal("same current source key absent")
	}
	return f.learner.private.cache.view.Load().entries[key]
}

func (f *defaultScopedTransferFixture) health(t *testing.T) RuntimeEnhancementTargetHealth {
	t.Helper()
	h, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok {
		t.Fatal("current qualified original target read absent")
	}
	return h
}

func (f *defaultScopedTransferFixture) rank(t *testing.T, h RuntimeEnhancementTargetHealth) routing.ScopedNativeRankResult {
	t.Helper()
	prepared, err := routing.PrepareScopedNativeRank(f.collection.Planning().Profile, f.collection.Planning().Generation, f.collection.Planning().Behavior, f.query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	match, _ := routing.RoutePlanTargetMatchKey(f.query.Target.Identity)
	ranked, err := prepared.Rank(routing.ScopedNativeRankInput{NowUnixMS: f.clock.Load(), ValidUntilUnixMS: f.lease.Binding().ValidUntilUnixMS,
		Network: f.collection.Planning().Network, MatchKey: match, Health: h.Health, HealthObservedAtUnixMS: h.ObservedAtUnixMS, HealthValidUntilUnixMS: h.ValidUntilUnixMS,
		TransferTrialPreference: h.TransferTrialPreference, TransferCollectionPreference: h.TransferCollectionPreference, TransferComparison: h.TransferComparison})
	if err != nil {
		t.Fatal(err)
	}
	return ranked
}

func (f *defaultScopedTransferFixture) replay(t *testing.T, facts RuntimeEnhancementTargetOutcome) {
	t.Helper()
	before := f.svc.stateStore().versionLocked()
	r, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{
		lease: facts.Flow.private.lease, current: true, facts: facts}})
	if err != nil || r.Accepted != 0 || r.Ignored != 1 || f.svc.stateStore().versionLocked() != before {
		t.Fatal("exact native window replay renewed original allowance", r, err)
	}
}

func defaultScopedTransferRehash(entry *runtimeEnhancementTargetCacheStoredEntry) {
	trial := entry.Transfer.Decision.Trial
	trial.IdentitySHA256 = routing.RouteTransferTrialIdentitySHA256(*trial)
	bound, _ := json.Marshal(entry.Key)
	entry.Transfer.OpaqueIdentitySHA256 = "sha256:" + sha256Hex(append([]byte(trial.IdentitySHA256), bound...))
}

func defaultScopedTransferStoredEntry(t *testing.T, f *defaultScopedTransferFixture) runtimeEnhancementTargetCacheStoredEntry {
	t.Helper()
	entry := f.entry(t)
	for _, stored := range f.svc.stateStore().state.RuntimeScopedTargetCache.Entries {
		if reflect.DeepEqual(stored.Transfer, entry.transfer) && stored.Key.Target == f.query.Target.Identity {
			return cloneRuntimeEnhancementTargetCacheState(&runtimeEnhancementTargetCacheState{Entries: []runtimeEnhancementTargetCacheStoredEntry{stored}}).Entries[0]
		}
	}
	t.Fatal("actual persisted scoped trial entry absent")
	return runtimeEnhancementTargetCacheStoredEntry{}
}

func defaultScopedTransferIngest(f *defaultScopedTransferFixture, facts RuntimeEnhancementTargetOutcome) (RuntimeEnhancementTargetIngestResult, error) {
	return f.learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: facts.Flow.private.lease, current: true, facts: facts}})
}
