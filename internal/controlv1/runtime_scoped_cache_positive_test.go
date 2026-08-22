package controlv1

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

// The old positive cache tests used automatic-probe DTOs as implicit learning
// permission. Their current equivalents use real public review/confirm and
// opaque collection/learner issuance. This trusted in-process native port
// proves binary/Core/SQLite behavior, not native sockets, DNS or Android TUN.
type scopedRuntimeOutcomeForExecutorTest struct {
	lease *appservice.RuntimeEnhancementExecutionLease
	facts appservice.RuntimeEnhancementTargetOutcome
}

func (w *scopedRuntimeOutcomeForExecutorTest) Current() bool {
	return w != nil && w.lease != nil && w.lease.Current()
}
func (w *scopedRuntimeOutcomeForExecutorTest) Lease() *appservice.RuntimeEnhancementExecutionLease {
	return w.lease
}
func (w *scopedRuntimeOutcomeForExecutorTest) Facts() appservice.RuntimeEnhancementTargetOutcome {
	return w.facts
}

type scopedRuntimeLearningForExecutorTest struct {
	collection *appservice.RuntimeEnhancementExecutionCollection
	confirm    *pb.RequestEnvelope
	learner    *appservice.RuntimeEnhancementTargetLearner
	lease      *appservice.RuntimeEnhancementExecutionLease
	query      appservice.RuntimeEnhancementTargetQuery
}

// A global policy/overlay edit invalidates the prior caller's catalog fences.
// Refresh through artifact preparation and actual catalog admission; never
// copy a durable cache row or repair a private confirmation anchor.
func refreshScopedRuntimeChoicesForExecutorTest(t *testing.T, f *enhancementControlFixture) {
	t.Helper()
	ctx := context.Background()
	config, err := f.svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	version, err := stateVersionMessage(config.StateVersion)
	if err != nil {
		t.Fatal(err)
	}
	artifactResult := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "scoped-positive-artifact", &pb.ExecuteRequest{
		Operation: &pb.ExecuteRequest_PrepareTunnelArtifact{PrepareTunnelArtifact: &pb.PrepareTunnelArtifactRequest{
			ProfileId: f.profile, MinimumStateVersion: version, Target: pb.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO,
			HostExecutionCapability: tunnelArtifactHostExecutionCapabilityForTest(), SmartRouting: proto.Bool(false),
		}},
	}))
	artifact := artifactResult.GetExecute().GetPrepareTunnelArtifact()
	if artifactResult.GetError() != nil || artifact == nil {
		t.Fatal("prepare current original artifact", artifactResult)
	}
	f.reader.catalog.Publication.ArtifactSHA256 = "sha256:" + artifact.ConfigHash
	f.reader.graph.Publication = f.reader.catalog.Publication
	f.reader.graph.IssuedAtUnixMS = time.Now().UnixMilli()
	f.reader.graph.ValidUntilUnixMS = f.reader.graph.IssuedAtUnixMS + 30_000
	config, err = f.svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	version, err = stateVersionMessage(config.StateVersion)
	if err != nil {
		t.Fatal(err)
	}
	f.choicesRequest.ExpectedStateVersion = version
	f.choicesRequest.ExpectedConfigurationRevision = config.ConfigurationRevision
	f.choicesRequest.ExpectedArtifactSha256 = f.reader.catalog.Publication.ArtifactSHA256
	// A prior catalog that no longer names the configuration must fail its
	// ordinary read. The trusted host explicitly admits the newly loaded source
	// before choices can reference it, using the fresh public CAS above.
	admitted, err := f.svc.AdmitRuntimeRouteCatalog(ctx, appservice.RuntimeCatalogAdmissionRequest{
		ProfileID: f.profile, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedArtifactSHA256: f.reader.catalog.Publication.ArtifactSHA256, ExpectedOwnerEpoch: f.reader.catalog.Publication.OwnerEpoch,
		NowUnixMS: time.Now().UnixMilli(),
	}, f.reader)
	if err != nil {
		t.Fatal("explicitly admit fresh trusted source", err)
	}
	f.choicesRequest.ExpectedStateVersion, err = stateVersionMessage(admitted.SourceStateVersion)
	if err != nil {
		t.Fatal(err)
	}
	response := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "scoped-positive-current-choices", &pb.ExecuteRequest{
		Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: f.choicesRequest},
	}))
	f.choices = response.GetExecute().GetReadEnhancementGrantChoices()
	if response.GetError() != nil || f.choices == nil || len(f.choices.Rules) != 3 {
		t.Fatal("admit current actual catalog", response)
	}
}

func seedScopedRuntimeLearningForExecutorTest(t *testing.T, f *enhancementControlFixture, host string, dnsTTL time.Duration, nonce int) scopedRuntimeLearningForExecutorTest {
	t.Helper()
	refreshScopedRuntimeChoicesForExecutorTest(t, f)
	if dnsTTL > 0 {
		// A retained native capture has a finite real source deadline. DNS
		// and target evidence may constrain it, never extend this capture.
		f.reader.graph.ValidUntilUnixMS = f.reader.graph.IssuedAtUnixMS + dnsTTL.Milliseconds()
	}
	review := f.preview(t, f.previewRequest(false))
	if review.Permissions.GetDirectToProxy() || review.Permissions.GetProxyToDirect() || review.Permissions.GetActiveProbe() || review.Permissions.GetHedge() {
		t.Fatal("scoped seed gained separate direction/probe/hedge authority", review)
	}
	confirm := enhancementControlConfirm(t, review, nonce)
	confirmed := executeEnvelopeForTest(t, f.e, confirm)
	commit := confirmed.GetExecute().GetConfirmEnhancementGrant()
	if confirmed.GetError() != nil || commit == nil || commit.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal("explicit scoped positive confirm", confirmed)
	}
	config, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	collection, err := f.svc.PrepareRuntimeEnhancementExecutionCollection(context.Background(), appservice.RuntimeEnhancementExecutionCollectionRequest{
		ProfileID: f.profile, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.choices.CatalogIdentitySha256,
		NetworkContext:        &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 3, Revision: 2, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 1, RouteEpoch: 1},
	})
	if err != nil || collection == nil || !collection.Current() || len(collection.Leases()) != 1 {
		t.Fatal("public scoped collection issuance", collection, err)
	}
	learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), collection)
	if err != nil {
		t.Fatal(err)
	}
	query := appservice.RuntimeEnhancementTargetQuery{
		Target:       routing.TargetDescriptor{Identity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: host, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved},
		DNSContextID: "trusted-control-dns:1", RuleSpace: f.reader.catalog.Rules[2].RuleSpace, RuleFingerprint: f.reader.catalog.Rules[2].RuleFingerprint,
		OriginalAdapter: f.reader.catalog.Rules[2].OriginalAdapter, BindingOrdinal: f.reader.catalog.Rules[2].BindingOrdinal,
		// One direct branch: two differently named DIRECT candidates collapse
		// to one canonical path and correctly fail Core evidence admission.
		Candidates: []routing.ScopedNativeRankCandidate{{Identity: "trusted-control:original-direct", Direction: "direct"}},
	}
	if dnsTTL > 0 {
		query.Target.Source = routing.TargetSourceDNS
		query.Target.DNSValidUntilUnixMS = f.reader.graph.ValidUntilUnixMS
	}
	seed := scopedRuntimeLearningForExecutorTest{collection: collection, confirm: confirm, learner: learner, lease: collection.Leases()[0], query: query}
	ingestScopedRuntimeOutcomeForExecutorTest(t, seed, "trusted-control:"+host)
	return seed
}

func ingestScopedRuntimeOutcomeForExecutorTest(t *testing.T, seed scopedRuntimeLearningForExecutorTest, attempt string) {
	t.Helper()
	at := time.Now().UnixMilli()
	witness := &scopedRuntimeOutcomeForExecutorTest{lease: seed.lease, facts: appservice.RuntimeEnhancementTargetOutcome{
		Query: seed.query, CandidateIdentity: seed.query.Candidates[0].Identity, AttemptID: attempt, Kind: "transport_closed",
		StartedAtUnixMS: at, ObservedAtUnixMS: at, UploadBytes: 7, DownloadBytes: 11,
	}}
	result, err := seed.learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{witness})
	if err != nil || result.Accepted != 1 || result.Ignored != 0 {
		t.Fatal("authenticated current scoped outcome ingestion", result, err)
	}
	if health, ok := seed.learner.Read(seed.lease, seed.query, time.Now().UnixMilli()); !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthHealthy {
		t.Fatal("positive scoped transport evidence did not create current health", health, ok)
	}
}

func scopedRuntimeCacheReadForExecutorTest(t *testing.T, f *enhancementControlFixture, requestID string, q *pb.ReadRuntimeEnhancementTargetCacheRequest) *pb.ReadRuntimeEnhancementTargetCacheResponse {
	t.Helper()
	response := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), requestID, &pb.ExecuteRequest{
		Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: q},
	}))
	read := response.GetExecute().GetReadRuntimeEnhancementTargetCache()
	if response.GetError() != nil || read == nil {
		t.Fatal("public scoped cache read", response)
	}
	return read
}

func scopedRuntimeCacheEntryForExecutorTest(t *testing.T, read *pb.ReadRuntimeEnhancementTargetCacheResponse, target string) *pb.RuntimeEnhancementTargetCacheEntry {
	t.Helper()
	for _, entry := range read.Entries {
		if entry.Target.Value == target {
			return entry
		}
	}
	t.Fatalf("actual scoped cache omitted target %q: %v", target, read)
	return nil
}

// The old OP140 positive removed probe-created global decisions. Current
// learning expires at its native source/DNS/target deadlines: inert history
// remains under its original raw CAS, while Rank and opaque execution refuse
// the expired source. OP140 retains its independent historical no-op contract.
func TestExecutorExpiresCurrentScopedLearningWithoutReactivatingOldSource(t *testing.T) {
	f := newEnhancementControlFixture(t, true)
	seed := seedScopedRuntimeLearningForExecutorTest(t, f, "expired-e2e.example", 2*time.Second, 893091)
	before := scopedRuntimeCacheReadForExecutorTest(t, f, "scoped-expiry-before", &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}})
	if len(before.Entries) != 1 || before.Entries[0].ValidUntilUnixMs != seed.lease.Binding().ValidUntilUnixMS || before.Entries[0].ValidUntilUnixMs > seed.query.Target.DNSValidUntilUnixMS {
		t.Fatal("learning extended original source or DNS deadline", before)
	}
	configBefore, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	health, ok := seed.learner.Read(seed.lease, seed.query, time.Now().UnixMilli())
	if !ok {
		t.Fatal("unexpired scoped evidence could not participate in Rank")
	}
	planning := seed.collection.Planning()
	ranker, err := routing.PrepareScopedNativeRank(planning.Profile, planning.Generation, planning.Behavior, seed.query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	input := routing.ScopedNativeRankInput{NowUnixMS: time.Now().UnixMilli(), ValidUntilUnixMS: seed.lease.Binding().ValidUntilUnixMS,
		Network: planning.Network, MatchKey: routing.RouteMatchKey{Kind: "MATCH"}, Health: health.Health,
		HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS}
	if ranked, err := ranker.Rank(input); err != nil || len(ranked.OrderedCandidateIdentities) != 1 || ranked.OrderedCandidateIdentities[0] != seed.query.Candidates[0].Identity {
		t.Fatal("actual Core Rank rejected current scoped health", ranked, err)
	}
	if wait := time.Until(time.UnixMilli(seed.lease.Binding().ValidUntilUnixMS)); wait > 0 {
		timer := time.NewTimer(wait + 5*time.Millisecond)
		defer timer.Stop()
		<-timer.C
	}
	input.NowUnixMS = time.Now().UnixMilli()
	if _, err := ranker.Rank(input); !errors.Is(err, routing.ErrRankFence) {
		t.Fatal("expired source entered actual Core Rank", err)
	}
	if seed.collection.Current() || seed.lease.Current() || seed.learner.Current() {
		t.Fatal("expired source retained a private executable collection/lease")
	}
	if _, hot := seed.learner.Read(seed.lease, seed.query, time.Now().UnixMilli()); hot {
		t.Fatal("expired current evidence still supplied executable health")
	}
	if lease, err := f.issue(t, seed.lease.Binding().RecordID); err == nil || lease != nil {
		t.Fatal("expired original source allocated a new execution lease", lease, err)
	}
	late := &scopedRuntimeOutcomeForExecutorTest{lease: seed.lease, facts: appservice.RuntimeEnhancementTargetOutcome{
		Query: seed.query, CandidateIdentity: seed.query.Candidates[0].Identity, AttemptID: "trusted-control:late-expired",
		Kind: "transport_closed", StartedAtUnixMS: before.Entries[0].ObservedAtUnixMs, ObservedAtUnixMS: before.Entries[0].ObservedAtUnixMs,
		UploadBytes: 7, DownloadBytes: 11,
	}}
	if result, err := seed.learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{late}); err == nil && result.Accepted != 0 {
		t.Fatal("late old private source reactivated expired learning", result)
	}
	if replay := executeEnvelopeForTest(t, f.e, seed.confirm); replay.GetError() != nil || replay.GetExecute().GetConfirmEnhancementGrant() == nil || seed.lease.Current() {
		t.Fatal("historical consent replay renewed source custody", replay)
	}
	after := scopedRuntimeCacheReadForExecutorTest(t, f, "scoped-expiry-after", &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}})
	if len(after.Entries) != 0 || after.TotalEntries != 0 || after.CacheRevision != before.CacheRevision || after.ReadRevision == before.ReadRevision || !proto.Equal(after.SourceStateVersion, before.SourceStateVersion) {
		t.Fatal("scoped expiry renewed/rewrote raw history or kept the old visible fence", after)
	}
	fenced := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "scoped-expiry-old-page", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{
		ReadRuntimeEnhancementTargetCache: &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_PageToken{PageToken: "recpc1_" + strings.Repeat("f", 32)}},
	}}))
	if fenced.GetError() == nil || fenced.GetExecute() != nil {
		t.Fatal("unknown frozen cursor resumed old source without a captured snapshot", fenced)
	}
	maintenance := executeEnvelopeForTest(t, f.e, reconcileExpiredDecisionCachesEnvelopeForTest(f.profile, time.Now(), "scoped-expiry-legacy-maintenance"))
	noOp := maintenance.GetExecute().GetReconcileExpiredDecisionCaches()
	if maintenance.GetError() != nil || noOp == nil || noOp.Changed || noOp.ExpiredDecisionCount != 0 || noOp.CommittedUnixSeconds != nil || noOp.NextDecisionExpiryUnixSeconds != nil || !proto.Equal(noOp.StateVersion, before.SourceStateVersion) {
		t.Fatal("historical OP140 changed separate scoped learning", maintenance)
	}
	configAfter, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || configAfter.StateVersion != configBefore.StateVersion || configAfter.ConfigurationRevision != configBefore.ConfigurationRevision || configAfter.Profile.ContentSHA256 != configBefore.Profile.ContentSHA256 {
		t.Fatal("expiry changed original configuration or its committed version", configAfter, err)
	}
	fresh := seedScopedRuntimeLearningForExecutorTest(t, f, "expired-e2e.example", 0, 893092)
	relearned := scopedRuntimeCacheReadForExecutorTest(t, f, "scoped-expiry-fresh-witness", &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}})
	if len(relearned.Entries) != 1 || relearned.Entries[0].ObservedAtUnixMs <= before.Entries[0].ObservedAtUnixMs || relearned.Entries[0].ValidUntilUnixMs <= before.Entries[0].ValidUntilUnixMs || relearned.CacheRevision == before.CacheRevision || seed.lease.Current() {
		t.Fatal("independent fresh confirmation/witness failed to relearn or revived old lease", relearned)
	}
	if result, err := fresh.learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{late}); err != nil || result.Accepted != 0 || result.Ignored != 1 {
		t.Fatal("late old source entered the fresh complete cohort", result, err)
	}
	final := scopedRuntimeCacheReadForExecutorTest(t, f, "scoped-expiry-final", &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}})
	if final.CacheRevision != relearned.CacheRevision || !proto.Equal(final.SourceStateVersion, relearned.SourceStateVersion) || final.Entries[0].ObservedAtUnixMs != relearned.Entries[0].ObservedAtUnixMs || final.Entries[0].ValidUntilUnixMs != relearned.Entries[0].ValidUntilUnixMs {
		t.Fatal("ignored old outcome renewed independent fresh facts", final)
	}
}
