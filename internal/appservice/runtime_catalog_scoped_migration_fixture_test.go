package appservice

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Equivalent positive migration of the legacy catalog tests. Native facts are
// supplied only through a trusted in-process port; the complete authority path
// below is public Admit -> Preview -> Confirm -> collection -> learner. This
// is host/SQLite proof, not real native matching/socket/Android acceptance.
type scopedCatalogMigrationFixture struct {
	svc        *Service
	reader     *enhancementTargetReviewTestReader
	profile    string
	catalogID  string
	collection *RuntimeEnhancementExecutionCollection
	learner    *RuntimeEnhancementTargetLearner
	leases     map[uint32]*RuntimeEnhancementExecutionLease
	queries    map[uint32]RuntimeEnhancementTargetQuery
	commands   []CoreMutationExecuteRequest
}

func scopedCatalogMigrationNew(t *testing.T, store *stateStore, ordinals ...uint32) *scopedCatalogMigrationFixture {
	t.Helper()
	svc, q, reader, _ := enhancementTargetReviewFixture(t, store)
	// Freeze an actual typed fixture graph with a proxy leaf and DIRECT. Group
	// membership still does not authorize a direction change: the review below
	// independently requests ProxyToDirect for the original proxy group.
	proxy := RuntimeEnhancementObject{ObjectID: "n2", Name: "demo-ss-1", Kind: "Shadowsocks", Complete: true, TCP: true, UDP: true,
		Direction: "proxy", SemanticSHA256: "sha256:" + strings.Repeat("b", 64), RuntimeIdentity: "rn1:" + strings.Repeat("c", 32),
		EffectiveMembers: []string{}, Providers: []RuntimeEnhancementProvider{}}
	reader.graph.Objects = append(reader.graph.Objects, proxy)
	reader.graph.Roots = append(reader.graph.Roots, RuntimeEnhancementRoot{Name: proxy.Name, ObjectID: proxy.ObjectID})
	reader.graph.Objects[0].EffectiveMembers = []string{proxy.ObjectID, "n1"}
	reader.graph.Objects[0].RawSelected = proxy.Name
	reader.graph.ObjectCount = uint32(len(reader.graph.Objects))
	f := &scopedCatalogMigrationFixture{svc: svc, reader: reader, profile: q.ProfileID}
	f.admit(t)
	f.confirm(t, ordinals...)
	f.prepare(t)
	return f
}

func (f *scopedCatalogMigrationFixture) config(t *testing.T) *model.RuntimeConfig {
	t.Helper()
	config, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	return config
}

func (f *scopedCatalogMigrationFixture) admit(t *testing.T) {
	t.Helper()
	config := f.config(t)
	pub := f.reader.runtimeCatalogTestReader.capture.Publication
	admitted, err := f.svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: f.profile,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}, f.reader)
	if err != nil {
		t.Fatal("actual current typed native source admission failed", err)
	}
	f.catalogID = admitted.Catalog.IdentitySHA256
}

func (f *scopedCatalogMigrationFixture) confirm(t *testing.T, ordinals ...uint32) {
	t.Helper()
	for _, ordinal := range ordinals {
		config := f.config(t)
		permissions := EnhancementGrantPermissionIntent{WithinOriginalGroup: boolMigration(true), OtherGroupNames: []string{},
			DirectToProxy: boolMigration(false), ProxyToDirect: boolMigration(true), ActiveProbe: boolMigration(false), Hedge: boolMigration(false)}
		if f.reader.runtimeCatalogTestReader.capture.Rules[ordinal].OriginalAdapter == "DIRECT" {
			permissions.WithinOriginalGroup, permissions.DirectToProxy, permissions.ProxyToDirect = boolMigration(false), boolMigration(true), boolMigration(false)
		}
		review, err := f.svc.PreviewEnhancementRuleGrant(context.Background(), EnhancementRuleGrantReviewRequest{ProfileID: f.profile,
			ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
			CatalogIdentitySHA256: f.catalogID, BindingOrdinal: ordinal, Permissions: permissions})
		if err != nil {
			t.Fatal("public actual rule review failed", err)
		}
		command := mutationRequestForTest(t, time.Now(), 898000+int(ordinal)+len(f.commands)*10, CoreMutationConfirmEnhancementGrant,
			confirmEnhancementGrantMutationPayload{ProfileID: f.profile, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
				ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
		outcome, err := f.svc.ExecuteCoreMutation(context.Background(), command)
		if err != nil || outcome.State != MutationStateCommitted || outcome.Replayed {
			t.Fatal("fresh public explicit consent did not commit", outcome, err)
		}
		f.commands = append(f.commands, command)
	}
}

func boolMigration(v bool) *bool { return &v }

func (f *scopedCatalogMigrationFixture) prepare(t *testing.T) {
	t.Helper()
	config := f.config(t)
	collection, err := f.svc.PrepareRuntimeEnhancementExecutionCollection(context.Background(), RuntimeEnhancementExecutionCollectionRequest{
		ProfileID: f.profile, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalogID,
		NetworkContext:        &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 3, Revision: 2, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 1, RouteEpoch: 1}})
	if err != nil {
		t.Fatal("public current confirmed cohort failed", err)
	}
	learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), collection)
	if err != nil {
		t.Fatal(err)
	}
	f.collection, f.learner = collection, learner
	f.leases, f.queries = map[uint32]*RuntimeEnhancementExecutionLease{}, map[uint32]RuntimeEnhancementTargetQuery{}
	for _, lease := range collection.Leases() {
		binding := lease.Binding()
		if binding.Scope.Rule == nil {
			t.Fatal("helper inserted an unexpected group/target or private scope")
		}
		rule := binding.Scope.Rule
		q := RuntimeEnhancementTargetQuery{Target: routing.TargetDescriptor{Identity: routing.TargetIdentity{Kind: routing.TargetDomain,
			Value: rule.Value, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved},
			DNSContextID: "current-native-scoped-migration-dns", RuleSpace: rule.RuleSpace, RuleFingerprint: rule.RuleFingerprint, BindingOrdinal: rule.BindingOrdinal, OriginalAdapter: rule.OriginalAdapter}
		if rule.OriginalAdapter == "DIRECT" {
			q.Candidates = []routing.ScopedNativeRankCandidate{{Identity: "actual-direct/" + f.reader.graph.Objects[1].RuntimeIdentity, Direction: "direct"}}
		} else {
			q.Candidates = []routing.ScopedNativeRankCandidate{{Identity: "actual-proxy/" + f.reader.graph.Objects[2].RuntimeIdentity, Direction: "proxy"},
				{Identity: "actual-direct/" + f.reader.graph.Objects[1].RuntimeIdentity, Direction: "direct"}}
		}
		q.OriginalCandidateIdentity = q.Candidates[0].Identity
		f.leases[rule.BindingOrdinal], f.queries[rule.BindingOrdinal] = lease, q
	}
}

func (f *scopedCatalogMigrationFixture) ingest(t *testing.T, ordinal uint32, id, kind string, candidate int) RuntimeEnhancementTargetOutcome {
	t.Helper()
	now := time.Now().UnixMilli()
	lease, q := f.leases[ordinal], f.queries[ordinal]
	facts := RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[candidate].Identity, AttemptID: id, Kind: kind,
		StartedAtUnixMS: now, ObservedAtUnixMS: now, ElapsedMS: 0}
	if kind == "adapter_error" {
		facts.ErrorKind = "connection_refused"
	}
	if kind == "transport_closed" {
		facts.UploadBytes, facts.DownloadBytes = 7, 11
	}
	result, err := f.learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: facts}})
	if err != nil || result.Accepted != 1 || result.Ignored != 0 {
		t.Fatal("normal authenticated scoped receipt did not persist", result, err)
	}
	return facts
}

func (f *scopedCatalogMigrationFixture) rank(t *testing.T, ordinal uint32) (RuntimeEnhancementTargetHealth, routing.ScopedNativeRankResult) {
	t.Helper()
	q := f.queries[ordinal]
	now := time.Now().UnixMilli()
	health, ok := f.learner.Read(f.leases[ordinal], q, now)
	if !ok {
		t.Fatal("authenticated same-target health unavailable")
	}
	ranker, err := routing.PrepareScopedNativeRank(f.collection.Planning().Profile, f.collection.Planning().Generation, f.collection.Planning().Behavior, q.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	match, err := routing.RoutePlanTargetMatchKey(q.Target.Identity)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: f.leases[ordinal].Binding().ValidUntilUnixMS,
		Network: f.collection.Planning().Network, MatchKey: match, Health: health.Health, HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS})
	if err != nil {
		t.Fatal(err)
	}
	return health, decision
}

func scopedMigrationSQLiteSparseRecovery(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := scopedCatalogMigrationNew(t, store, 0)
	f.ingest(t, 0, "sparse-real-exchange", "transport_closed", 1)
	health, decision := f.rank(t, 0)
	if decision.OrderedCandidateIdentities[0] != f.queries[0].Candidates[1].Identity {
		t.Fatal("genuine target sample did not prefer authenticated direct candidate")
	}
	want := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	if len(want.Entries) != 1 || len(want.Entries[0].Snapshot.Records) != 1 || len(want.Entries[0].Snapshot.Leases) != 1 {
		t.Fatal("sparse scoped evidence became Cartesian")
	}
	oldCollection, oldLearner, oldLease := f.collection, f.learner, f.leases[0]
	oldBinding, oldReader := oldLease.Binding(), f.reader
	wantGrants, wantVersion := cloneEnhancementGrants(store.state.EnhancementGrants), store.versionLocked()
	var wantPayload []byte
	if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&wantPayload); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	resumed := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = resumed.Close() })
	if !reflect.DeepEqual(want, reopened.state.RuntimeScopedTargetCache) || len(reopened.enhancementGrantCommitted) != 0 || reopened.runtimeCatalogAccepted != nil || len(reopened.runtimeArtifactIssued) != 0 ||
		oldCollection.Current() || oldLearner.Current() || oldLease.Current() {
		t.Fatal("restart lost sparse raw facts or restored a private capability")
	}
	f.svc = resumed
	config := f.config(t)
	pub := oldReader.runtimeCatalogTestReader.capture.Publication
	admit := RuntimeCatalogAdmissionRequest{ProfileID: f.profile, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}
	if _, err := resumed.AdmitRuntimeRouteCatalog(context.Background(), admit, oldReader); !errors.Is(err, ErrRuntimeCatalogFence) {
		t.Fatal("restart fabricated a real artifact issuance", err)
	}
	artifact := prepareTunnelArtifactForTest(t, resumed, f.profile, config.StateVersion)
	if "sha256:"+artifact.ConfigHash != pub.ArtifactSHA256 {
		t.Fatal("recovery source changed imported bytes")
	}
	oldReader.runtimeCatalogTestReader.valid = false // The prior native owner is actually retired, not reused as new provenance.
	if _, err := resumed.AdmitRuntimeRouteCatalog(context.Background(), admit, oldReader); !errors.Is(err, ErrRuntimeCatalogSource) {
		t.Fatal("retired native source became current after real compile", err)
	}
	if lease, err := resumed.issueRuntimeEnhancementExecution(context.Background(), RuntimeEnhancementBindingRequest{ProfileID: f.profile,
		RecordID: oldBinding.RecordID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: oldBinding.CatalogIdentitySHA256}, time.Now); err == nil || lease != nil || len(reopened.enhancementGrantCommitted) != 0 {
		t.Fatal("real compile or stored consent alone recreated execution authority", err)
	}
	for _, command := range f.commands {
		if outcome, err := resumed.ExecuteCoreMutation(context.Background(), command); err != nil || !outcome.Replayed || len(reopened.enhancementGrantCommitted) != 0 {
			t.Fatal("terminal replay minted private authority", outcome, err)
		}
	}
	// Reuse the fresh-owner trusted-port helper. This admits a new owner and
	// capture with new runtime identities; it does not replay Preview/Confirm.
	native := enhancementResumeAdmit(t, resumed, f.profile, oldReader.enhancementExecutionTestReader, time.Now())
	f.reader = &enhancementTargetReviewTestReader{enhancementExecutionTestReader: native, valid: true}
	f.catalogID = reopened.runtimeCatalogAccepted.Catalog.IdentitySHA256
	if len(reopened.enhancementGrantCommitted) != 0 {
		t.Fatal("catalog admission alone minted an execution anchor")
	}
	f.prepare(t)
	if len(f.collection.Leases()) != 1 || f.leases[0] == nil {
		t.Fatal("new current native source did not revalidate the unchanged original permission")
	}
	binding := f.leases[0].Binding()
	if !f.leases[0].private.anchor.ResumedConsent || !f.leases[0].Current() || binding.RecordID != oldBinding.RecordID ||
		binding.RecordSHA256 != oldBinding.RecordSHA256 || binding.CollectionRevision != oldBinding.CollectionRevision || binding.SlotRevision != oldBinding.SlotRevision ||
		binding.Publication != native.capture.Publication || binding.Publication == oldBinding.Publication || reflect.DeepEqual(binding.Roots, oldBinding.Roots) ||
		binding.ValidUntilUnixMS > native.graph.ValidUntilUnixMS || oldCollection.Current() || oldLearner.Current() || oldLease.Current() {
		t.Fatal("resume changed original permission, revived old capability or borrowed old native identities")
	}
	var resumedPayload []byte
	if err := reopened.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&resumedPayload); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wantPayload, resumedPayload) || !reflect.DeepEqual(want, reopened.state.RuntimeScopedTargetCache) ||
		!reflect.DeepEqual(wantGrants, reopened.state.EnhancementGrants) || reopened.versionLocked() != wantVersion || len(reopened.enhancementGrantPreviews) != 0 {
		t.Fatal("fresh runtime recovery rewrote original payload, consent, sparse facts, timestamps or deadlines")
	}
	// This legacy fixture supplies neither stable branch semantics nor a real
	// underlay continuity proof. Revalidated permission cannot make its raw
	// historical observations current health.
	if _, ok := f.learner.Read(f.leases[0], f.queries[0], time.Now().UnixMilli()); ok {
		t.Fatal("revalidated consent promoted unqualified restored raw history into current native facts")
	}
	f.ingest(t, 0, "sparse-fresh-recovery-exchange", "transport_closed", 1)
	_, restored := f.rank(t, 0)
	if restored.OrderedCandidateIdentities[0] != f.queries[0].Candidates[1].Identity || len(reopened.state.RuntimeScopedTargetCache.Entries) != 2 ||
		!reflect.DeepEqual(want.Entries[0], reopened.state.RuntimeScopedTargetCache.Entries[0]) && !reflect.DeepEqual(want.Entries[0], reopened.state.RuntimeScopedTargetCache.Entries[1]) {
		t.Fatal("new authenticated native outcome did not restore useful behavior or preserve old sparse diagnostics")
	}
	if health.ValidUntilUnixMS > want.Entries[0].Snapshot.Records[0].Summary.ValidUntilUnixMS {
		t.Fatal("old health outlived its original evidence")
	}
}

func scopedMigrationExactTargetClear(t *testing.T) {
	t.Helper()
	f := scopedCatalogMigrationNew(t, nil, 0, 1)
	a := f.ingest(t, 0, "clear-a-before", "transport_closed", 1)
	f.ingest(t, 1, "clear-b-before", "transport_closed", 0)
	_, beforeB := f.rank(t, 1)
	qA := f.queries[0]
	read, err := f.svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(read.Entries) != 2 {
		t.Fatal(read, err)
	}
	// Normal JSON lexical canonicalization of the exact TargetIdentity arm;
	// this matches the public binary contract, not the model struct field order.
	target := qA.Target.Identity
	command := mutationRequestForTest(t, time.Now(), 898200, CoreMutationClearEnhancementTargetCache, map[string]any{
		"profile_id": f.profile, "expected_cache_revision": read.CacheRevision,
		"target": map[string]any{"family": target.Family, "kind": target.Kind, "port": target.Port, "protocol": target.Protocol, "value": target.Value}})
	out, err := f.svc.ExecuteCoreMutation(context.Background(), command)
	if err != nil || out.State != MutationStateCommitted {
		t.Fatal("public exact-target clear did not commit", out, err)
	}
	if receipt, err := DecodeRuntimeEnhancementTargetCacheMutationResult(out.Result); err != nil || receipt.AffectedTargets != 1 {
		t.Fatal("target clear compact receipt invalid", receipt, err)
	}
	if _, ok := f.learner.Read(f.leases[0], qA, time.Now().UnixMilli()); ok {
		t.Fatal("clear retained target A hot facts")
	}
	_, afterB := f.rank(t, 1)
	if !reflect.DeepEqual(beforeB, afterB) {
		t.Fatal("exact target clear changed unrelated original direct candidate")
	}
	a.AttemptID = "late-real-old-a"
	late, err := f.learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: f.leases[0], current: true, facts: a}})
	if err != nil || late.Accepted != 0 || late.Ignored != 1 {
		t.Fatal("old admitted receipt revived cleared target", late, err)
	}
	if cached, err := f.svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile, NowUnixMS: time.Now().UnixMilli()}); err != nil || len(cached.Entries) != 1 || cached.Entries[0].Target != f.queries[1].Target.Identity {
		t.Fatal("clear kept target A/Cartesian pairs or lost target B", cached, err)
	}
}

func scopedMigrationSamePublicationReadCapture(t *testing.T) {
	t.Helper()
	f := scopedCatalogMigrationNew(t, nil, 0)
	f.ingest(t, 0, "same-source-dial-1", "adapter_error", 0)
	f.ingest(t, 0, "same-source-dial-2", "adapter_error", 0)
	f.ingest(t, 0, "same-source-real-exchange", "transport_closed", 1)
	health, before := f.rank(t, 0)
	if before.OrderedCandidateIdentities[0] != f.queries[0].Candidates[1].Identity {
		t.Fatal("same-target failure did not select valid independently permitted candidate")
	}
	raw := cloneRuntimeEnhancementTargetCacheState(f.svc.stateStore().state.RuntimeScopedTargetCache)
	oldLease := f.leases[0]
	originalBinding := oldLease.Binding()
	f.reader.runtimeCatalogTestReader.capture.CaptureID = strings.Repeat("7", 32)
	f.reader.graph.CatalogCaptureID = f.reader.runtimeCatalogTestReader.capture.CaptureID
	f.reader.graph.CaptureID = strings.Repeat("8", 32)
	// This is a genuinely new typed native read slot for unchanged source,
	// with the SAME original issuance/deadline and retained branch identities.
	if oldLease.Current() {
		t.Fatal("obsolete private capture remained current")
	}
	f.admit(t)
	f.prepare(t)
	reused, after := f.rank(t, 0)
	if health.ObservedAtUnixMS != reused.ObservedAtUnixMS || health.ValidUntilUnixMS != reused.ValidUntilUnixMS ||
		!reflect.DeepEqual(before, after) || !reflect.DeepEqual(raw, f.svc.stateStore().state.RuntimeScopedTargetCache) ||
		f.leases[0].Binding().RecordID != originalBinding.RecordID || f.leases[0].Binding().ValidUntilUnixMS != originalBinding.ValidUntilUnixMS {
		t.Fatal("new same-publication capture erased learned candidate, expanded scope or renewed sample/deadline")
	}
	if oldLease.Current() {
		t.Fatal("new source read resurrected retired old lease")
	}
}
