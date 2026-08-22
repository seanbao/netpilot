package appservice

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	mihomocompiler "github.com/seanbao/netpilot/internal/compiler/mihomo"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Trusted Native metadata/custody ports are composition fixtures, not real
// sockets. Names describe fixture roles; only public review/confirm and the
// real opaque Core factories below issue current authority. Exact old bodies
// are retained under G/manual-overlay-test-migration-aKTjbV.
type currentManualFixture struct {
	selectionFixture
	profile string
	paths   []model.PathRef
	ruleID  string
}

func currentManual(t *testing.T, store *stateStore, content string, policy model.RuntimePolicy, overlays []model.RuleOverlay, scope string, target routing.TargetIdentity, paths []model.PathRef) currentManualFixture {
	t.Helper()
	_, _, template, _ := enhancementTargetReviewFixture(t, nil)
	if store == nil {
		store = newMemoryStore()
	}
	svc := newServiceWithStore(store)
	t.Cleanup(func() { _ = svc.Close() })
	p, err := svc.SaveProfile(t.Context(), model.ImportProfileRequest{SourceName: "current-manual-source.yaml", Content: content})
	if err != nil {
		t.Fatal(err)
	}
	command := func(n int, op CoreMutationOperation, body any) {
		q := mutationRequestForTest(t, time.Now(), n, op, body)
		o, err := svc.ExecuteCoreMutation(t.Context(), q)
		if err != nil || o.State != MutationStateCommitted {
			t.Fatal("current public configuration", o, err)
		}
	}
	command(934001, CoreMutationUpsertRuntimePolicy, runtimePolicyMutationPayloadForTest(t, svc, p.ID, policy))
	for i, rule := range overlays {
		rule.ID = ""
		command(934002+i, CoreMutationUpsertRuleOverlay, upsertRuleOverlayMutationPayload{ProfileID: p.ID, Create: runtimeRuleMutationCommandForTest(t, svc, p.ID, rule)})
	}
	config := runtimeConfigForMutationTest(t, svc, p.ID)
	artifact := prepareTunnelArtifactForTest(t, svc, p.ID, config.StateVersion)
	now := time.Now()
	h := "sha256:" + strings.Repeat("a", 64)
	reader := template
	root := "AUTO"
	if len(p.ProxyGroups) > 0 {
		root = p.ProxyGroups[0].Name
	}
	for _, g := range p.ProxyGroups {
		if g.Name == "SELECT" || g.Name == "Proxy" {
			root = g.Name
		}
	}
	reader.graph.Roots = []RuntimeEnhancementRoot{{Name: "DIRECT", ObjectID: "d"}}
	reader.graph.Objects = []RuntimeEnhancementObject{{ObjectID: "d", Name: "DIRECT", Kind: "Direct", Complete: true, Direction: "direct", SemanticSHA256: h}}
	leafIDs := []string{"d"}
	for i, node := range p.Nodes {
		id := fmt.Sprintf("leaf%d", i)
		leafIDs = append(leafIDs, id)
		nativeKind := map[string]string{"ss": "Shadowsocks", "vmess": "Vmess", "vless": "Vless", "hysteria2": "Hysteria2", "anytls": "AnyTLS"}[node.Type]
		if nativeKind == "" {
			t.Fatal("fixture needs exact Native kind mapping", node.Type)
		}
		reader.graph.Objects = append(reader.graph.Objects, RuntimeEnhancementObject{ObjectID: id, Name: node.DisplayName, Kind: nativeKind, Complete: true, Direction: "proxy", SemanticSHA256: h})
	}
	for i, g := range p.ProxyGroups {
		id := fmt.Sprintf("group%d", i)
		reader.graph.Roots = append(reader.graph.Roots, RuntimeEnhancementRoot{Name: g.Name, ObjectID: id})
		reader.graph.Objects = append(reader.graph.Objects, RuntimeEnhancementObject{ObjectID: id, Name: g.Name, Kind: "Selector", IsGroup: true, Complete: true, SemanticSHA256: h, MemberSetSHA256: h, SelectionMode: "selector", RawSelected: "DIRECT", EffectiveMembers: append([]string(nil), leafIDs...), Providers: []RuntimeEnhancementProvider{}})
	}
	reader.graph.ObjectCount = uint32(len(reader.graph.Objects))
	reader.graph.IssuedAtUnixMS = now.Add(-time.Millisecond).UnixMilli()
	reader.graph.ValidUntilUnixMS = now.Add(29 * time.Second).UnixMilli()
	reader.enhancementExecutionTestReader.capture.Publication.ArtifactSHA256 = "sha256:" + artifact.ConfigHash
	reader.graph.Publication = reader.enhancementExecutionTestReader.capture.Publication
	kind, value := "DOMAIN", target.Value
	if target.Kind != routing.TargetDomain {
		kind, value = "IP-CIDR", target.Value+"/32"
	}
	if len(overlays) > 0 {
		kind, value = overlays[0].Kind, overlays[0].Value
	}
	fingerprint, err := mihomocompiler.RuntimeRuleFingerprint(kind, value, model.PathRef{Type: "proxy_group", Name: root})
	if err != nil {
		t.Fatal(err)
	}
	row := RuntimeCatalogNativeRule{RuleSpace: "main", RuleIndex: 0, BindingOrdinal: 0, RuleDescriptorKnown: true, RuleKind: map[string]string{"DOMAIN": "Domain", "DOMAIN-SUFFIX": "DomainSuffix", "IP-CIDR": "IPCIDR"}[kind], RuleValue: value, RuleFingerprint: fingerprint, ResolutionKind: routing.RuleResolutionConcreteRule, OriginalAdapter: root, AdapterKind: "Selector", AdapterIsGroup: true, Disposition: routing.RouteCatalogRoute, Dependencies: []routing.RouteCatalogDependency{}}
	reader.enhancementExecutionTestReader.capture.Rules = []RuntimeCatalogNativeRule{row}
	reader.enhancementExecutionTestReader.capture.RuleObjectCount = 1
	enhancementRuntimeTestIDs(reader.enhancementReviewTestReader)
	for i := range reader.graph.Objects {
		reader.graph.Objects[i].RuntimeIdentity = fmt.Sprintf("rn1:%032x", i+1)
	}
	admitted, err := svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{ProfileID: p.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: reader.graph.Publication.OwnerEpoch, ExpectedArtifactSHA256: reader.graph.Publication.ArtifactSHA256, NowUnixMS: now.UnixMilli()}, reader)
	if err != nil {
		t.Fatal("fresh actual-source composition admission", err)
	}
	reader.capture = RuntimeEnhancementTargetCapture{SchemaVersion: 1, CaptureID: "current-manual-target", CatalogCaptureID: reader.enhancementExecutionTestReader.capture.CaptureID, EnhancementCaptureID: reader.graph.CaptureID, Publication: reader.graph.Publication, ObservationReference: "current-manual-observed", IssuedAtUnixMS: now.UnixMilli(), ValidUntilUnixMS: reader.graph.ValidUntilUnixMS, Complete: true, Target: routing.TargetDescriptor{Identity: target, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved}, DNSContextID: "current-manual-native-dns", Rule: row}
	reader.choices = []RuntimeEnhancementTargetCapture{reader.capture}
	if target.Kind != routing.TargetDomain {
		reader.capture.Target.Source = routing.TargetSourceIP
		reader.choices = []RuntimeEnhancementTargetCapture{reader.capture}
	}
	yes, no := true, false
	hasDirect, hasProxy := false, false
	for _, path := range paths {
		if path.Type == "direct" {
			hasDirect = true
		} else {
			hasProxy = true
		}
	}
	directToProxy, proxyToDirect := paths[0].Type == "direct" && hasProxy, paths[0].Type != "direct" && hasDirect
	permissions := EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &directToProxy, ProxyToDirect: &proxyToDirect, ActiveProbe: &no, Hedge: &no}
	seenGroups := map[string]bool{}
	for _, path := range paths {
		if path.Type == "proxy_group" && path.Name != root && !seenGroups[path.Name] {
			permissions.OtherGroupNames = append(permissions.OtherGroupNames, path.Name)
			seenGroups[path.Name] = true
		}
	}
	var review EnhancementGrantReview
	switch scope {
	case "rule":
		review, err = svc.PreviewEnhancementRuleGrant(t.Context(), EnhancementRuleGrantReviewRequest{ProfileID: p.ID, ExpectedStateVersion: admitted.SourceStateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256, BindingOrdinal: 0, Permissions: permissions})
	case "target":
		review, err = svc.PreviewEnhancementTargetGrant(t.Context(), EnhancementTargetGrantReviewRequest{ProfileID: p.ID, ExpectedStateVersion: admitted.SourceStateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256, ObservationReference: reader.capture.ObservationReference, Target: target, Permissions: permissions})
	default:
		review, err = svc.PreviewEnhancementGroupGrant(t.Context(), EnhancementGroupGrantReviewRequest{ProfileID: p.ID, ExpectedStateVersion: admitted.SourceStateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256, GroupName: root, Permissions: permissions})
	}
	if err != nil {
		t.Fatal("explicit scoped review", err)
	}
	command(934020, CoreMutationConfirmEnhancementGrant, confirmEnhancementGrantMutationPayload{ProfileID: p.ID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256, ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	clock := &atomic.Int64{}
	clock.Store(time.Now().Add(5 * time.Millisecond).UnixMilli())
	collection := enhancementCollectionPrepare(t, svc, p.ID, func() time.Time { return time.UnixMilli(clock.Load()) })
	learner, err := svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil || len(collection.Leases()) != 1 {
		grants, _ := svc.ReadEnhancementGrants(t.Context(), p.ID)
		t.Fatal("actual opaque scoped learner", err, "anchors", len(svc.stateStore().enhancementGrantCommitted), grants)
	}
	q := RuntimeEnhancementTargetQuery{Target: reader.capture.Target, DNSContextID: reader.capture.DNSContextID, RuleSpace: row.RuleSpace, RuleFingerprint: row.RuleFingerprint, OriginalAdapter: root, BindingOrdinal: 0}
	for i, path := range paths {
		direction := "proxy"
		if path.Type == "direct" {
			direction = "direct"
		}
		q.Candidates = append(q.Candidates, routing.ScopedNativeRankCandidate{Identity: fmt.Sprintf("native-manual-branch:%d", i), Direction: direction})
	}
	q.OriginalCandidateIdentity = q.Candidates[0].Identity
	a := &selectionTestAdmission{lease: collection.Leases()[0], facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}
	a.current.Store(true)
	f := currentManualFixture{selectionFixture: selectionFixture{svc: svc, learner: learner, lease: collection.Leases()[0], query: q, reader: reader.enhancementExecutionTestReader, clock: clock, admission: a, chains: map[string]*scopedChainTestCustody{}}, profile: p.ID, paths: paths}
	if len(config.RuleOverlays) > 0 {
		f.ruleID = config.RuleOverlays[0].ID
	}
	for _, c := range q.Candidates {
		chain := scopedChainCustodyForTest(c.Identity, 1)
		f.chains[c.Identity] = chain
		a.facts.CandidateChains = append(a.facts.CandidateChains, RuntimeEnhancementTargetSelectionCandidate{CandidateIdentity: c.Identity, NativeChain: chain})
	}
	return f
}
func (f currentManualFixture) selected(t *testing.T) model.PathRef {
	t.Helper()
	r, _ := f.prepare(t)
	if len(r.OrderedCandidateIdentities) == 0 || len(r.OrderedCandidateIdentities) > len(f.paths) {
		t.Fatal("rank escaped finite private actor scope", r)
	}
	for i, c := range f.query.Candidates {
		if c.Identity == r.OrderedCandidateIdentities[0] {
			return f.paths[i]
		}
	}
	t.Fatal("rank did not select an actual retained candidate")
	return model.PathRef{}
}
func (f currentManualFixture) sample(t *testing.T, candidate int, id, kind string, latency int64) {
	// Preserve the supplied actual duration while ensuring allocation precedes
	// this first terminal; the shared fixture advances only ten milliseconds.
	f.clock.Add(max(latency, 1))
	f.selectionFixture.sample(t, candidate, id, kind, latency)
}
func (f currentManualFixture) unchanged(t *testing.T, before stateFile) {
	t.Helper()
	after := f.svc.stateStore().state
	if !reflect.DeepEqual(before.Profiles, after.Profiles) || !reflect.DeepEqual(before.RuleOverlays, after.RuleOverlays) || !reflect.DeepEqual(before.MetricSamples, after.MetricSamples) || !reflect.DeepEqual(before.EnhancementGrants, after.EnhancementGrants) {
		t.Fatal("actual scoped learning changed original data or expanded permissions")
	}
}
func (f currentManualFixture) mutate(t *testing.T, op CoreMutationOperation, payload any, n int) {
	t.Helper()
	q := mutationRequestForTest(t, time.Now(), n, op, payload)
	o, err := f.svc.ExecuteCoreMutation(context.Background(), q)
	if err != nil || o.State != MutationStateCommitted {
		t.Fatal(o, err)
	}
}

func (f currentManualFixture) qualifiedPair(t *testing.T, candidate int, prefix string) {
	t.Helper()
	base := f.query.Candidates[0].Identity
	scopedChainThreeForTest(t, f.learner, f.lease, f.query, f.clock, prefix+"baseline-", base, nil, f.chains[base], 64<<10)
	h, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok || h.Trial == nil || h.Trial.Metadata().CandidateIdentity != f.query.Candidates[candidate].Identity {
		if h.Trial != nil {
			t.Fatal("actual Core-issued ordinary-business trial chose different qualified branch", h.Trial.Metadata(), "wanted", f.query.Candidates[candidate].Identity)
		}
		t.Fatal("actual Core-issued ordinary-business trial unavailable", h.Trial)
	}
	selected := f.query.Candidates[candidate].Identity
	scopedChainThreeForTest(t, f.learner, f.lease, f.query, f.clock, prefix+"candidate-", selected, h.Trial, f.chains[selected], 512<<10)
	h, ok = f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok || h.TransferComparison == nil || h.TransferComparison.BaselineSamples != 3 || h.TransferComparison.CandidateSamples != 3 {
		t.Fatal("actual independent 3+3 stream comparison absent", h)
	}
}
