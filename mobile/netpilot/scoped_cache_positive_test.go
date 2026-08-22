package netpilot

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

// This deterministic trusted in-process Native source proves Core issuance,
// SQLite and the real binary mobile bridge. It does not prove native sockets,
// Android/VPN routing or application completion (separately exercised natively).
type mobileScopedCacheSource struct {
	catalog appservice.RuntimeCatalogCapture
	graph   appservice.RuntimeEnhancementCapture
}

func (r *mobileScopedCacheSource) ReadRuntimeRouteCatalog(ctx context.Context) (appservice.RuntimeCatalogCapture, error) {
	return r.catalog, ctx.Err()
}
func (r *mobileScopedCacheSource) ValidateRuntimeRouteCatalog(ctx context.Context, id string, p appservice.RuntimeCatalogPublication) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if id != r.catalog.CaptureID || p != r.catalog.Publication {
		return appservice.ErrRuntimeCatalogSource
	}
	return nil
}
func (r *mobileScopedCacheSource) ReadRuntimeEnhancementCapture(ctx context.Context, id string, p appservice.RuntimeCatalogPublication) (appservice.RuntimeEnhancementCapture, error) {
	return r.graph, r.ValidateRuntimeRouteCatalog(ctx, id, p)
}
func (r *mobileScopedCacheSource) ValidateRuntimeEnhancementCapture(ctx context.Context, id, parent string, p appservice.RuntimeCatalogPublication) error {
	if err := r.ValidateRuntimeRouteCatalog(ctx, parent, p); err != nil {
		return err
	}
	if id != r.graph.CaptureID || time.Now().UnixMilli() >= r.graph.ValidUntilUnixMS {
		return appservice.ErrRuntimeCatalogSource
	}
	return nil
}
func (r *mobileScopedCacheSource) ValidateRuntimeEnhancementCaptureBinding(ctx context.Context, c appservice.RuntimeEnhancementCapture) error {
	if !reflect.DeepEqual(c, r.graph) {
		return appservice.ErrRuntimeCatalogSource
	}
	return r.ValidateRuntimeEnhancementCapture(ctx, c.CaptureID, c.CatalogCaptureID, c.Publication)
}
func (r *mobileScopedCacheSource) ValidateRuntimeEnhancementExecutionSource(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference) error {
	if ref.IssuedAtUnixMS != r.graph.IssuedAtUnixMS || ref.ValidUntilUnixMS != r.graph.ValidUntilUnixMS {
		return appservice.ErrRuntimeCatalogSource
	}
	return r.ValidateRuntimeEnhancementCapture(ctx, ref.CaptureID, ref.CatalogCaptureID, ref.Publication)
}

type mobileScopedCacheOutcome struct {
	lease *appservice.RuntimeEnhancementExecutionLease
	facts appservice.RuntimeEnhancementTargetOutcome
}

func (w *mobileScopedCacheOutcome) Current() bool { return w.lease != nil && w.lease.Current() }
func (w *mobileScopedCacheOutcome) Lease() *appservice.RuntimeEnhancementExecutionLease {
	return w.lease
}
func (w *mobileScopedCacheOutcome) Facts() appservice.RuntimeEnhancementTargetOutcome { return w.facts }

func assertMobileScopedCacheClearRestore(t *testing.T, profileID string, artifact *pb.PrepareTunnelArtifactResponse) {
	t.Helper()
	ctx, svc := context.Background(), appservice.DefaultService()
	config, err := svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatal(err)
	}
	hash := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	pub := appservice.RuntimeCatalogPublication{OwnerEpoch: "rm1:" + strings.Repeat("a", 32) + ":1", ArtifactSHA256: "sha256:" + artifact.ConfigHash, NativeEpoch: 1, RuleRevision: hash("b"), ProxyRevision: hash("c")}
	r := &mobileScopedCacheSource{catalog: appservice.RuntimeCatalogCapture{CaptureID: strings.Repeat("1", 32), Publication: pub, Complete: true, RuleObjectCount: 1,
		Rules: []appservice.RuntimeCatalogNativeRule{{RuleSpace: "main", RuleIndex: 0, BindingOrdinal: 0, RuleFingerprint: hash("d"), RuleKind: "Match", RuleDescriptorKnown: true,
			ResolutionKind: routing.RuleResolutionProfileFallback, OriginalAdapter: "SELECT", AdapterKind: "Selector", AdapterIsGroup: true, Disposition: routing.RouteCatalogRoute}}}}
	at := time.Now().UnixMilli()
	r.graph = appservice.RuntimeEnhancementCapture{SchemaVersion: 1, CaptureID: strings.Repeat("2", 32), CatalogCaptureID: r.catalog.CaptureID, Publication: pub,
		IssuedAtUnixMS: at, ValidUntilUnixMS: at + 30_000, Complete: true, ObjectCount: 3, SemanticSHA256: hash("a"),
		Roots: []appservice.RuntimeEnhancementRoot{{Name: "SELECT", ObjectID: "n0"}, {Name: "DIRECT", ObjectID: "n1"}, {Name: "mobile-node", ObjectID: "n2"}},
		Objects: []appservice.RuntimeEnhancementObject{
			{ObjectID: "n0", RuntimeIdentity: "rn1:" + strings.Repeat("a", 32), Name: "SELECT", Kind: "Selector", IsGroup: true, Complete: true, SemanticSHA256: hash("a"), MemberSetSHA256: hash("a"), SelectionMode: "selector", RawSelected: "DIRECT", EffectiveMembers: []string{"n1", "n2"}, Providers: []appservice.RuntimeEnhancementProvider{}},
			{ObjectID: "n1", RuntimeIdentity: "rn1:" + strings.Repeat("b", 32), Name: "DIRECT", Kind: "Direct", Complete: true, Direction: "direct", TCP: true, UDP: true, SemanticSHA256: hash("b"), EffectiveMembers: []string{}, Providers: []appservice.RuntimeEnhancementProvider{}},
			{ObjectID: "n2", RuntimeIdentity: "rn1:" + strings.Repeat("c", 32), Name: "mobile-node", Kind: "Shadowsocks", Complete: true, Direction: "proxy", TCP: true, UDP: true, SemanticSHA256: hash("c"), EffectiveMembers: []string{}, Providers: []appservice.RuntimeEnhancementProvider{}},
		}}
	admitted, err := svc.AdmitRuntimeRouteCatalog(ctx, appservice.RuntimeCatalogAdmissionRequest{ProfileID: profileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: at}, r)
	if err != nil {
		t.Fatal("public trusted-source admission", err)
	}
	permissions := &pb.EnhancementGrantPermissionIntent{WithinOriginalGroup: proto.Bool(true), DirectToProxy: proto.Bool(false), ProxyToDirect: proto.Bool(false), ActiveProbe: proto.Bool(false), Hedge: proto.Bool(false)}
	version := &pb.StateVersion{Lineage: admitted.SourceStateVersion.Lineage, Generation: admitted.SourceStateVersion.Generation}
	preview := executeMobileRead(t, "mobile-scoped-cache-review", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewEnhancementGrant{PreviewEnhancementGrant: &pb.PreviewEnhancementGrantRequest{
		ProfileId: profileID, ExpectedStateVersion: version, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySha256: admitted.Catalog.IdentitySHA256,
		Scope: &pb.PreviewEnhancementGrantRequest_Group{Group: &pb.EnhancementGrantGroupReference{GroupName: "SELECT"}}, Permissions: permissions}}})
	review := preview.GetExecute().GetPreviewEnhancementGrant().GetReview()
	if preview.GetError() != nil || review == nil {
		t.Fatal("public scope preview", preview)
	}
	confirmation := executeMobileMutation(t, pb.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT, &pb.ConfirmEnhancementGrantRequest{ProfileId: profileID, ReviewId: review.ReviewId, ReviewSha256: review.ReviewSha256, ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision}, 92001)
	if confirmation.GetError() != nil || confirmation.GetExecute().GetConfirmEnhancementGrant().GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal("public scope confirm", confirmation)
	}
	config, err = svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatal(err)
	}
	collection, err := svc.PrepareRuntimeEnhancementExecutionCollection(ctx, appservice.RuntimeEnhancementExecutionCollectionRequest{ProfileID: profileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256, NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 3, Revision: 2, Transport: "wifi", IPv4Available: true, DNSEpoch: 1, RouteEpoch: 1}})
	if err != nil || collection == nil || len(collection.Leases()) != 1 {
		t.Fatal("current opaque collection", collection, err)
	}
	learner, err := svc.PrepareRuntimeEnhancementTargetLearning(ctx, collection)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"bridge-cache.example", "bridge-other.example"} {
		now := time.Now().UnixMilli()
		query := appservice.RuntimeEnhancementTargetQuery{Target: routing.TargetDescriptor{Identity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: host, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved},
			DNSContextID: "trusted-mobile-dns:1", RuleSpace: "main", RuleFingerprint: r.catalog.Rules[0].RuleFingerprint, OriginalAdapter: "SELECT", BindingOrdinal: 0, Candidates: []routing.ScopedNativeRankCandidate{{Identity: "trusted-mobile:direct", Direction: "direct"}}}
		w := &mobileScopedCacheOutcome{lease: collection.Leases()[0], facts: appservice.RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: query.Candidates[0].Identity, AttemptID: "trusted-mobile:" + host, Kind: "transport_closed", StartedAtUnixMS: now, ObservedAtUnixMS: now, UploadBytes: 7, DownloadBytes: 11}}
		if result, err := learner.Ingest(ctx, []appservice.RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || result.Accepted != 1 {
			t.Fatal("authenticated target seed", result, err)
		}
	}
	read := func() *pb.ReadRuntimeEnhancementTargetCacheResponse {
		response := executeMobileRead(t, "mobile-scoped-cache-read", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: profileID, PageSize: 8}}}}})
		if response.GetError() != nil || response.GetExecute().GetReadRuntimeEnhancementTargetCache() == nil {
			t.Fatal(response)
		}
		return response.GetExecute().GetReadRuntimeEnhancementTargetCache()
	}
	before := read()
	if len(before.Entries) != 2 {
		t.Fatal("two target seed missing", before)
	}
	var target *pb.RuntimeTargetIdentity
	var original *pb.RuntimeEnhancementTargetCacheEntry
	for _, entry := range before.Entries {
		if entry.Target.Value == "bridge-cache.example" {
			target = entry.Target
			original = proto.Clone(entry).(*pb.RuntimeEnhancementTargetCacheEntry)
		}
	}
	cleared := executeMobileMutation(t, pb.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE, &pb.ClearRuntimeEnhancementTargetCacheRequest{ProfileId: profileID, ExpectedCacheRevision: before.CacheRevision, Scope: &pb.ClearRuntimeEnhancementTargetCacheRequest_Target{Target: target}}, 92002)
	result := cleared.GetExecute().GetClearRuntimeEnhancementTargetCache().GetResult()
	if cleared.GetError() != nil || result == nil || result.SnapshotId == "" || result.AffectedTargets != 1 {
		t.Fatal("exact durable clear omitted rollback snapshot", cleared)
	}
	afterClear := read()
	if len(afterClear.Entries) != 1 || afterClear.Entries[0].Target.Value != "bridge-other.example" {
		t.Fatal("clear affected other target", afterClear)
	}
	restored := executeMobileMutation(t, pb.Operation_OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE, &pb.RestoreRuntimeEnhancementTargetCacheRequest{ProfileId: profileID, ExpectedCacheRevision: afterClear.CacheRevision, SnapshotId: result.SnapshotId}, 92003)
	if restored.GetError() != nil || restored.GetExecute().GetRestoreRuntimeEnhancementTargetCache().GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal("real binary scoped restore", restored)
	}
	afterRestore := read()
	if len(afterRestore.Entries) != 2 {
		t.Fatal("restore did not restore target cache", afterRestore)
	}
	found := false
	for _, entry := range afterRestore.Entries {
		if entry.Target.Value == target.Value {
			found = proto.Equal(entry, original)
		}
	}
	if !found {
		t.Fatal("restoration changed original scope/source/deadline", afterRestore)
	}
	current, err := svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil || current.ConfigurationRevision != config.ConfigurationRevision || !reflect.DeepEqual(current.RuleOverlays, config.RuleOverlays) || !collection.Current() {
		t.Fatal("cache maintenance altered configuration/permission", err)
	}
}
