package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func scopedCollectionCore(t *testing.T, f enhancementGrantNativeFixture, planning ScopedEnhancementPlanningContext) *appservice.RuntimeEnhancementExecutionCollection {
	t.Helper()
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	n := planning.Network
	core, err := f.service.PrepareRuntimeEnhancementExecutionCollection(context.Background(), appservice.RuntimeEnhancementExecutionCollectionRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256,
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: n.AndroidNetworkGeneration, Revision: n.Generation,
			Transport: string(n.Transport), Metered: n.Metered, IPv4Available: n.IPv4Available, IPv6Available: n.IPv6Available,
			DNSEpoch: n.DNSEpoch, RouteEpoch: n.RouteEpoch, StableUnderlaySHA256: n.StableUnderlaySHA256}})
	if err != nil || core == nil || !core.Current() {
		t.Fatal("actual Core all-anchor collection", err)
	}
	return core
}

func scopedCollectionPrepare(t *testing.T, core *appservice.RuntimeEnhancementExecutionCollection) *ScopedEnhancementExecutionCollection {
	t.Helper()
	native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, nil)
	if err != nil || native == nil || !native.Current() {
		t.Fatal("actual opaque native collection", err)
	}
	return native
}

func scopedCollectionStatus(t *testing.T) scopedEnhancementExecutionStatus {
	t.Helper()
	encoded, err := ScopedEnhancementExecutionStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var status scopedEnhancementExecutionStatus
	if err := json.Unmarshal([]byte(encoded), &status); err != nil {
		t.Fatal(err)
	}
	return status
}

func TestPrivateGrantPreviewPreservesInstalledActualExecution(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46291)
	core := scopedCollectionCore(t, f, planning)
	native := scopedCollectionPrepare(t, core)
	if err := InstallScopedEnhancementExecutionCollection(t.Context(), native, nil); err != nil || !native.Current() {
		t.Fatal("actual installed execution is required", err)
	}
	before, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	operations.Lock()
	global, oldDeadline := currentRouteNativeInspection, currentRouteNativeInspection.header.ValidUntilUnixMS
	operations.Unlock()
	installation, nativeDeadline := installedScopedEnhancements.Load(), native.ValidUntilUnixMS()
	review := enhancementGrantNativePreview(t, f)
	private := f.privateReviewSession(t)
	operations.Lock()
	unchanged := currentRouteNativeInspection == global && currentRouteNativeInspection.header.ValidUntilUnixMS == oldDeadline
	operations.Unlock()
	if !unchanged || private == global || installedScopedEnhancements.Load() != installation || native.ValidUntilUnixMS() != nativeDeadline || !native.Current() || !core.Current() {
		t.Fatal("opening a fresh review retired or renewed installed execution")
	}
	// Cancel is absence of Confirm. Ordinary reads after abandoning this review
	// must leave desired grants and the actual original actor unchanged.
	after, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil || !reflect.DeepEqual(before, after) || !native.Current() || review.ReplacesRecordID == "" {
		t.Fatal("abandoned review changed actual consent or source", err)
	}
	privatePort, _ := newEnhancementReviewNativePort()
	if _, err := privatePort.InspectionBegin(strings.Repeat("9", 32)); err == nil || !native.Current() || installedScopedEnhancements.Load() != installation {
		t.Fatal("failed new review consumed actual installed execution", err)
	}
	f.inner.ForceSet("DIRECT")
	if native.Current() {
		t.Fatal("preserving an actor across preview weakened its genuine source fence")
	}
}

func TestScopedEnhancementCollectionExactAtomicReplacementAndStatus(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	if empty := scopedCollectionStatus(t); empty.SchemaVersion != 1 || empty.Installed || empty.Current || empty.ScopeCount != 0 || !empty.TCPOnly || empty.RuleRevision != "" {
		t.Fatal("empty scope registry borrowed legacy readiness", empty)
	}
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46201)
	core := scopedCollectionCore(t, f, planning)
	old := scopedCollectionPrepare(t, core)
	if old.Installed() || old.Len() != 1 || ScopedEnhancementExecutionRegistryEmpty() == false {
		t.Fatal("preparation published a scope collection")
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), old, nil); err != nil {
		t.Fatal(err)
	}
	status := scopedCollectionStatus(t)
	if !status.Installed || !status.Current || status.ScopeCount != 1 || status.OwnerEpoch != core.Binding().Publication.OwnerEpoch ||
		status.ValidUntilUnixMS != old.ValidUntilUnixMS() || status.NetworkContextID != core.Planning().Network.OpaqueID ||
		status.NetworkContextID == planning.Network.OpaqueID || !status.TCPOnly {
		t.Fatal("status is not exact installed canonical Core/native metadata", status)
	}
	if _, err := json.Marshal(old); err == nil {
		t.Fatal("opaque native collection exported authority")
	}
	var literal ScopedEnhancementExecutionCollection
	if err := json.Unmarshal([]byte(`{}`), &literal); err == nil || literal.Current() || literal.Installed() {
		t.Fatal("literal native collection reconstructed authority")
	}
	operations.Lock()
	contended := scopedCollectionStatus(t)
	operations.Unlock()
	if contended.Current || !contended.Installed || !old.Current() {
		t.Fatal("status contention allowed or consumed the collection", contended)
	}
	next := scopedCollectionPrepare(t, core)
	prior := installedScopedEnhancements.Load()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := InstallScopedEnhancementExecutionCollection(cancelled, next, old); err == nil || installedScopedEnhancements.Load() != prior || !old.Current() {
		t.Fatal("cancelled replacement consumed the prior collection")
	}
	scopedEnhancementInstallMu.Lock()
	err := InstallScopedEnhancementExecutionCollection(context.Background(), next, old)
	scopedEnhancementInstallMu.Unlock()
	if err == nil || installedScopedEnhancements.Load() != prior || !old.Current() || next.private.retired.Load() {
		t.Fatal("install contention consumed old or prepared collection")
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), next, nil); !errors.Is(err, ErrScopedEnhancementCollectionConflict) || installedScopedEnhancements.Load() != prior {
		t.Fatal("unknown initial collection replaced a live owned installation", err)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), next, old); err != nil || !next.Installed() || !next.Current() || old.Current() || old.Installed() {
		t.Fatal("exact replacement did not switch and retire as one collection", err)
	}
	for _, session := range prior.sessions {
		if !session.retired.Load() {
			t.Fatal("replaced actual actor remained reusable")
		}
		// Prove the exact published-set fence independently of the follow-up
		// retirement flag; a late old socket cannot use the publication gap.
		prior.collection.retired.Store(false)
		session.retired.Store(false)
		if session.Current() {
			t.Fatal("replaced actor relied only on the deferred retirement loop")
		}
		session.retired.Store(true)
		prior.collection.retired.Store(true)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), next, next); err == nil {
		t.Fatal("consumed installation token was reused")
	}
}

func TestScopedEnhancementCollectionFinalSharedDeadlineAndPublicationFence(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46214)
	core := scopedCollectionCore(t, f, planning)
	old := scopedCollectionPrepare(t, core)
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), old, nil); err != nil {
		t.Fatal(err)
	}
	p := old.private
	// Exact time-boundary injection exercises only the private completion
	// fence, not a claim that the real clock or native read has advanced.
	if !scopedEnhancementInstallationCurrent(p, p.deadline-1) || scopedEnhancementInstallationCurrent(p, p.deadline) ||
		scopedEnhancementInstallationCurrent(p, p.deadline+1) || scopedEnhancementInstallationCurrent(p, p.deadline-1) {
		t.Fatal("shared earliest expiry was inclusive or revived after rollback")
	}
	if !old.Installed() || old.Current() || old.RenewalDeadlineUnixMS() != 0 || !core.Current() {
		t.Fatal("observed shared expiry lost registry ownership or failed its independent fence")
	}
	if _, err := old.ReadContextForRenewal(t.Context()); err == nil {
		t.Fatal("an observed-expired ordinary cohort produced renewal authority")
	}
	next := scopedCollectionPrepare(t, core)
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), next, old); err != nil || !next.Current() {
		t.Fatal("controller could not replace exact expired-token ownership", err)
	}
	// Isolate publication identity from both deferred actor retirement and
	// observed expiry flags. Old completion still must fail without any Core
	// read or global proxy lookup, even though its original Core lease is live.
	p.expired.Store(false)
	p.retired.Store(false)
	for _, session := range p.set.sessions {
		session.retired.Store(false)
		if session.Current() || scopedEnhancementInstallationCurrent(p, p.deadline-1) {
			t.Fatal("old token completion survived a newer atomic publication")
		}
		session.retired.Store(true)
	}
	p.retired.Store(true)
}

func TestScopedEnhancementCollectionFailedPartialPreservesRegistry(t *testing.T) {
	// DIRECT and named manual roots are now supported. Keep the atomic
	// partial-failure contract against a genuine unimplemented named-dialer
	// native dependency, admitted from actual YAML before normal Confirm.
	yaml := strings.Replace(enhancementGrantNativeYAML, "proxies:\n", "proxies:\n  - {name: dialer-node, type: socks5, server: 127.0.0.1, port: 9, dialer-proxy: Review}\n", 1)
	yaml = strings.Replace(yaml, "DOMAIN,direct.example,DIRECT", "DOMAIN,direct.example,dialer-node", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46202)
	old := scopedCollectionPrepare(t, scopedCollectionCore(t, f, planning))
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), old, nil); err != nil {
		t.Fatal(err)
	}
	prior := installedScopedEnhancements.Load()
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	allow, deny := true, false
	review, err := f.service.PreviewEnhancementRuleGrant(context.Background(), appservice.EnhancementRuleGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: 0,
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &deny, OtherGroupNames: []string{"Review"},
			DirectToProxy: &allow, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}})
	if err != nil {
		t.Fatal(err)
	}
	_ = scopedEnhancementIssue(t, f, review, 46203)
	core := scopedCollectionCore(t, f, planning)
	if len(core.Leases()) != 2 {
		t.Fatal("Core omitted a confirmed unsupported declaration")
	}
	if partial, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, nil); err == nil || partial != nil ||
		installedScopedEnhancements.Load() != prior || prior.sessions[0].retired.Load() || !old.Installed() {
		t.Fatal("unsupported member partially replaced the old collection", err)
	}
	// The new desired collection epoch independently invalidates the old Core
	// lease. Preserving its registry is not a claim that it still may execute.
	if old.Current() || scopedCollectionStatus(t).Current {
		t.Fatal("preserved old collection ignored desired-state movement")
	}
}

func TestScopedEnhancementCollectionCASLegacyAndLifecycleRecovery(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46204)
	core := scopedCollectionCore(t, f, planning)
	old := scopedCollectionPrepare(t, core)
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), old, nil); err != nil {
		t.Fatal(err)
	}
	if err := InstallScopedEnhancementExecution(context.Background(), core.Leases()[0], planning); err != nil {
		t.Fatal(err)
	}
	legacy := installedScopedEnhancements.Load()
	next := scopedCollectionPrepare(t, core)
	if old.Installed() || ScopedEnhancementExecutionRegistryEmpty() {
		t.Fatal("singleton mutation remained owned by the stale collection token")
	}
	for _, expected := range []*ScopedEnhancementExecutionCollection{old, nil, {}} {
		if err := InstallScopedEnhancementExecutionCollection(context.Background(), next, expected); !errors.Is(err, ErrScopedEnhancementCollectionConflict) || installedScopedEnhancements.Load() != legacy {
			t.Fatal("stale/unknown collection clobbered a singleton operation", err)
		}
	}
	clearInstalledRoutePlanSnapshot()
	if !ScopedEnhancementExecutionRegistryEmpty() || next.Installed() {
		t.Fatal("lifecycle clear kept unknown scoped authority")
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), next, nil); err != nil || !next.Installed() {
		t.Fatal("exact empty lifecycle registry could not recover", err)
	}
}

func TestScopedEnhancementCollectionChildRefreshReissuesWithoutWidening(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46205)
	firstCore := scopedCollectionCore(t, f, planning)
	old := scopedCollectionPrepare(t, firstCore)
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), old, nil); err != nil {
		t.Fatal(err)
	}
	desired, err := f.service.ReadEnhancementGrants(context.Background(), f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	source := ruleauthority.Read()
	operations.Lock()
	currentRouteNativeInspection.revoked.Store(true)
	operations.Unlock()
	nextEnhancementNativeIssuanceMillisecond(t, firstCore.Binding().IssuedAtUnixMS)
	freshCore := scopedCollectionCore(t, f, planning)
	fresh := scopedCollectionPrepare(t, freshCore)
	if freshCore.Binding().CaptureID == firstCore.Binding().CaptureID || freshCore.Binding().Publication != firstCore.Binding().Publication ||
		freshCore.Binding().CollectionRevision != firstCore.Binding().CollectionRevision || firstCore.Current() || old.Current() {
		t.Fatal("metadata refresh revived a prior actor or changed confirmed source")
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), fresh, old); err != nil || !fresh.Current() || !fresh.Installed() {
		t.Fatal("fresh complete capture could not replace expired child metadata", err)
	}
	after, err := f.service.ReadEnhancementGrants(context.Background(), f.profile.ID)
	if err != nil || !reflect.DeepEqual(desired, after) || ruleauthority.Read() != source {
		t.Fatal("control-lane reissue widened permissions or changed original native authority", err)
	}
	f.inner.ForceSet("DIRECT")
	if fresh.Current() {
		t.Fatal("actual native source change retained current collection")
	}
	f.inner.ForceSet("local-proxy")
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	n := planning.Network
	if resumed, err := f.service.PrepareRuntimeEnhancementExecutionCollection(context.Background(), appservice.RuntimeEnhancementExecutionCollectionRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256,
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: n.AndroidNetworkGeneration, Revision: n.Generation,
			Transport: string(n.Transport), IPv4Available: n.IPv4Available, DNSEpoch: n.DNSEpoch, RouteEpoch: n.RouteEpoch}}); err == nil || resumed != nil {
		t.Fatal("native A-B-A was treated as mere metadata expiry")
	}
}

func TestScopedEnhancementCollectionEmptyClearRequiresCurrentCoreAndExactHandle(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	before := scopedCollectionCore(t, f, planning)
	if len(before.Leases()) != 0 {
		t.Fatal("empty fixture unexpectedly minted a confirmed anchor")
	}
	if next, err := PrepareScopedEnhancementExecutionCollection(context.Background(), before, nil); err == nil || next != nil || !ScopedEnhancementExecutionRegistryEmpty() {
		t.Fatal("empty cohort silently installed/cleared native scopes")
	}
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46206)
	core := scopedCollectionCore(t, f, planning)
	old := scopedCollectionPrepare(t, core)
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), old, nil); err != nil {
		t.Fatal(err)
	}
	prior := installedScopedEnhancements.Load()
	for _, empty := range []*appservice.RuntimeEnhancementExecutionCollection{nil, {}, before, core} {
		if err := ClearScopedEnhancementExecutionCollection(context.Background(), empty, old); err == nil || installedScopedEnhancements.Load() != prior || !old.Installed() {
			t.Fatal("unknown, stale or nonempty Core cohort cleared scopes")
		}
	}
	b := core.Leases()[0].Binding()
	payload, _ := json.Marshal(map[string]any{"profile_id": b.ProfileID, "record_id": b.RecordID, "expected_record_revision": b.RecordRevision,
		"expected_record_sha256": b.RecordSHA256, "expected_collection_revision": b.CollectionRevision, "expected_slot_revision": b.SlotRevision})
	out, err := f.service.ExecuteCoreMutation(context.Background(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeEnhancementGrant, payload, 46207))
	if err != nil || out == nil || out.State != appservice.MutationStateCommitted {
		t.Fatal("actual public revoke", err)
	}
	empty := scopedCollectionCore(t, f, planning)
	if len(empty.Leases()) != 0 || !empty.Current() {
		t.Fatal("public revoke did not issue a coherent current empty cohort")
	}
	if err := ClearScopedEnhancementExecutionCollection(context.Background(), empty, &ScopedEnhancementExecutionCollection{}); !errors.Is(err, ErrScopedEnhancementUnavailable) || installedScopedEnhancements.Load() != prior {
		t.Fatal("literal clear token consumed another installed cohort", err)
	}
	if err := ClearScopedEnhancementExecutionCollection(context.Background(), empty, old); err != nil || !ScopedEnhancementExecutionRegistryEmpty() || old.Installed() || old.Current() {
		t.Fatal("exact public revoke could not clear its owned collection", err)
	}
	status := scopedCollectionStatus(t)
	if status.Installed || status.Current || status.ScopeCount != 0 || status.OwnerEpoch != "" {
		t.Fatal("cleared registry still reports active scopes", status)
	}
}

func TestScopedEnhancementCollectionConcurrentReplacementIsWhole(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46208)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 46209)
	core := scopedCollectionCore(t, f, planning)
	old := scopedCollectionPrepare(t, core)
	if old.Len() != 2 {
		t.Fatal("confirmed overlap declaration was silently dropped")
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), old, nil); err != nil {
		t.Fatal(err)
	}
	a, b := scopedCollectionPrepare(t, core), scopedCollectionPrepare(t, core)
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, next := range []*ScopedEnhancementExecutionCollection{a, b} {
		wg.Add(1)
		go func(next *ScopedEnhancementExecutionCollection) {
			defer wg.Done()
			<-start
			results <- InstallScopedEnhancementExecutionCollection(context.Background(), next, old)
		}(next)
	}
	close(start)
	wg.Wait()
	close(results)
	passed := 0
	for err := range results {
		if err == nil {
			passed++
		}
	}
	set := installedScopedEnhancements.Load()
	if passed != 1 || len(set.sessions) != 2 || set != a.private.set && set != b.private.set || old.Installed() || old.Current() {
		t.Fatal("concurrent replacement published partial/mixed cohorts", passed)
	}
}

func TestScopedEnhancementCollectionActualTCPSocketAndRetainedOverlap(t *testing.T) {
	for _, overlap := range []bool{false, true} {
		t.Run(map[bool]string{false: "single", true: "group-rule-overlap"}[overlap], func(t *testing.T) {
			f, socks, planning := scopedSocketFixture(t)
			if _, _, err := scopedTCPExchange(t, "scope.example"); err == nil {
				t.Fatal("original actual branch unexpectedly healthy")
			}
			scopedAlternativeSample(t, socks, false)
			owner := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46210)
			if overlap {
				owner = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 46211)
			}
			core := scopedCollectionCore(t, f, planning)
			health := scopedSocketHealth{observed: time.Now().UnixMilli(), network: core.Planning().Network.OpaqueID, tcp: true}
			native, err := prepareScopedEnhancementExecutionCollection(context.Background(), core, health)
			if err != nil || native == nil {
				t.Fatal(err)
			}
			if err := InstallScopedEnhancementExecutionCollection(context.Background(), native, nil); err != nil {
				t.Fatal(err)
			}
			before := socks.tcpConnects.Load()
			body, m, err := scopedTCPExchange(t, "scope.example")
			if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil ||
				m.RouteGrantSHA256 != owner.Binding().RecordSHA256 || socks.tcpConnects.Load() != before+1 {
				t.Fatal("actual Core-derived collection did not deliver the complete TCP body through the unique owner", err)
			}
			if _, blocked, err := scopedTCPExchange(t, "blocked.example"); err == nil || blocked.RouteScopedExecution != nil || socks.tcpConnects.Load() != before+1 {
				t.Fatal("REJECT acquired a collection capability")
			}
			if overlap {
				if native.Len() != 2 {
					t.Fatal("an overlapping declaration was discarded")
				}
				for _, session := range native.private.set.sessions {
					if session.facts.ScopeKind == "rule" {
						session.lease = nil // Host-only unavailable-current fixture; not counterfeit consent.
					}
				}
				if _, changed, err := scopedTCPExchange(t, "scope.example"); err == nil || changed.RouteScopedExecution != nil || socks.tcpConnects.Load() != before+1 {
					t.Fatal("temporary rule-current failure let the group swallow its declaration")
				}
			}
		})
	}
}

func TestScopedEnhancementRuleLeavesOtherOccurrencesToGroup(t *testing.T) {
	drainScopedTCPQueueForTest()
	socks := newScopedSOCKSFixture(t)
	socks.mu.Lock()
	socks.allowedTCP = map[string]bool{"other.example:80": true}
	socks.mu.Unlock()
	// Both rules use the same original selector. Only the first has an
	// explicit rule grant. The catch-all should still use the group grant.
	yaml := strings.Replace(scopedSOCKSYAML(t, socks), "  - MATCH,Review", "  - DOMAIN,scope.example,Review\n  - MATCH,Review", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	group := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46231)
	rule := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 46232)
	scopedMigrationRefresh(t, f, planning, nil)
	for _, tc := range []struct {
		host  string
		owner *appservice.RuntimeEnhancementExecutionLease
	}{
		{"scope.example", rule}, {"other.example", group},
	} {
		body, m, err := scopedTCPExchange(t, tc.host)
		want := tc.owner.Binding().RecordSHA256
		if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteGrantSHA256 != want {
			t.Fatalf("wrong grant for %s: %v", tc.host, err)
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		if len(rows) == 0 {
			t.Fatal("missing actual connection outcomes")
		}
		for _, row := range rows {
			if row.Lease().Binding().RecordSHA256 != want {
				t.Fatal("outcome was attributed to a different scope")
			}
		}
	}
}

func TestScopedEnhancementCollectionHardCountAndLiteralNegative(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46212)
	core := scopedCollectionCore(t, f, planning)
	old := scopedCollectionPrepare(t, core)
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), old, nil); err != nil {
		t.Fatal(err)
	}
	prior := installedScopedEnhancements.Load()
	for _, literal := range []*appservice.RuntimeEnhancementExecutionCollection{nil, {}} {
		if value, err := PrepareScopedEnhancementExecutionCollection(context.Background(), literal, nil); err == nil || value != nil {
			t.Fatal("literal Core collection became authority")
		}
	}
	// Internal capacity-only shape is explicitly not a confirmed cohort. The
	// bound must reject before asking its real Core reference to qualify it.
	p := &scopedEnhancementExecutionCollection{core: core, set: &installedScopedEnhancementSet{sessions: make([]*ScopedEnhancementExecution, MaxScopedEnhancementCollectionSessions+1)}}
	bad := &ScopedEnhancementExecutionCollection{private: p}
	if bad.Current() || InstallScopedEnhancementExecutionCollection(context.Background(), bad, old) == nil || installedScopedEnhancements.Load() != prior || !old.Current() {
		t.Fatal("over-count shape changed or consumed a valid installed cohort")
	}
}

func TestScopedEnhancementCollectionSnapshotMaintenanceDeadlineOnly(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46213)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	n := planning.Network
	plans, err := f.service.BuildRuntimeCatalogRoutePlans(context.Background(), appservice.RuntimeCatalogPlanRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, NowUnixMS: time.Now().UnixMilli(),
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: n.AndroidNetworkGeneration, Revision: n.Generation,
			Transport: string(n.Transport), Metered: n.Metered, IPv4Available: n.IPv4Available, DNSEpoch: n.DNSEpoch, RouteEpoch: n.RouteEpoch}})
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := routing.CanonicalRoutePlanSnapshotBytes(plans.BaselineSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallRoutePlanSnapshotForOwnerJSON(string(canonical), f.catalog.Catalog.Source.OwnerEpoch); err != nil {
		t.Fatal("actual canonical baseline installation", err)
	}
	read := func() RoutePlanSnapshotStatus {
		encoded, err := RoutePlanSnapshotStatusJSON()
		if err != nil {
			t.Fatal(err)
		}
		var status RoutePlanSnapshotStatus
		if err := json.Unmarshal([]byte(encoded), &status); err != nil {
			t.Fatal(err)
		}
		return status
	}
	baseline := routing.RoutePlanSnapshotRefreshDeadline(plans.BaselineSnapshot)
	if status := read(); !status.Installed || status.ValidUntilUnixMS != baseline || status.ScopedReviewAtUnixMS != 0 {
		t.Fatal("no-scope baseline maintenance changed", status)
	}
	core := scopedCollectionCore(t, f, planning)
	collection := scopedCollectionPrepare(t, core)
	if baseline <= collection.ValidUntilUnixMS() {
		t.Fatal("actual native read-window fixture is not shorter than baseline maintenance", baseline, collection.ValidUntilUnixMS())
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), collection, nil); err != nil {
		t.Fatal(err)
	}
	operations.Lock()
	// Holding operations prevents Current/source-validator success. Maintenance
	// still comes from immutable exact registry metadata, not a readiness check.
	status := read()
	operations.Unlock()
	if !status.Installed || status.ValidUntilUnixMS != collection.ValidUntilUnixMS() || status.ContentSHA256 != plans.BaselineSnapshot.ContentSHA256 {
		t.Fatal("actual short scope window did not arm maintenance independently", status)
	}
	if status.ScopedReviewAtUnixMS != collection.ValidUntilUnixMS()-ScopedSetupReviewLead.Milliseconds() ||
		status.ScopedReviewAtUnixMS+ScopedSetupWindow.Milliseconds() >= status.ValidUntilUnixMS {
		t.Fatal("host review must precede the last usable setup without moving expiry", status)
	}
	installed := installedRoutePlanSnapshot.Load()
	shorterPlan := collection.ValidUntilUnixMS() - 1
	if got, wake := scopedEnhancementMaintenance(installed, shorterPlan); got != shorterPlan || wake != 0 {
		t.Fatal("a shorter non-renewable plan acquired an inspection wake", got, wake)
	}
	after, err := routing.CanonicalRoutePlanSnapshotBytes(installed.snapshot)
	if err != nil || sha256.Sum256(after) != sha256.Sum256(canonical) || routing.RoutePlanSnapshotRefreshDeadline(installed.snapshot) != baseline {
		t.Fatal("metadata maintenance clamp rewrote canonical snapshot bytes/hash/validity", err)
	}
	for _, reason := range []string{"owner", "profile", "content", "graph", "artifact", "catalog", "native-source", "rule-source", "proxy-source", "network", "android-generation", "network-generation", "dns-epoch", "policy"} {
		t.Run(reason, func(t *testing.T) {
			// Negative metadata-only shapes are not installed, authorizing
			// snapshots. They prove an unrelated snapshot cannot inherit wakeup.
			copy := *installed
			copy.snapshot = installed.snapshot
			execution := *installed.snapshot.CatalogExecution
			copy.snapshot.CatalogExecution = &execution
			switch reason {
			case "owner":
				copy.ownerEpoch += "-different"
			case "profile":
				copy.snapshot.ProfileIdentity.ID += "-different"
			case "content":
				copy.snapshot.ProfileIdentity.ContentSHA256 += "-different"
			case "graph":
				copy.snapshot.GraphGeneration++
			case "artifact":
				execution.Source.ArtifactSHA256 += "-different"
			case "catalog":
				execution.CatalogIdentitySHA256 += "-different"
			case "native-source":
				execution.Source.NativeEpoch++
			case "rule-source":
				execution.Source.RuleRevision += "-different"
			case "proxy-source":
				execution.Source.ProxyRevision += "-different"
			case "network":
				copy.snapshot.NetworkContextID += "-different"
			case "android-generation":
				copy.snapshot.AndroidNetworkGeneration++
			case "network-generation":
				copy.snapshot.NetworkGeneration++
			case "dns-epoch":
				copy.snapshot.DNSEpoch++
			case "policy":
				copy.snapshot.PolicySHA256 += "-different"
			}
			if got, wake := scopedEnhancementMaintenance(&copy, baseline); got != baseline || wake != 0 {
				t.Fatal("unrelated snapshot was clamped", reason, got)
			}
		})
	}
	set := installedScopedEnhancements.Load()
	installedScopedEnhancements.Store(&installedScopedEnhancementSet{sessions: set.sessions, collection: set.collection})
	if got, wake := scopedEnhancementMaintenance(installed, baseline); got != baseline || wake != 0 {
		t.Fatal("copied public registry shape inherited private installation relation")
	}
	installedScopedEnhancements.Store(set)
	clearInstalledScopedEnhancements()
	if status := read(); status.ValidUntilUnixMS != baseline || !status.Installed || status.ScopedReviewAtUnixMS != 0 {
		t.Fatal("removed scope changed unrelated baseline maintenance", status)
	}
}

func TestScopedCollectionPreparationClassifiesBusyWithoutChangingAuthority(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46291)
	core := scopedCollectionCore(t, f, planning)
	for _, mu := range []*sync.RWMutex{&operations, &state.mu} {
		mu.Lock()
		next, err := PrepareScopedEnhancementExecutionCollection(t.Context(), core, nil)
		mu.Unlock()
		if next != nil || !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) || !errors.Is(err, ErrScopedEnhancementUnavailable) {
			t.Errorf("failed one-shot source read lost contention classification: %v", err)
		}
		if !core.Current() {
			t.Fatal("busy control check retired original cohort")
		}
	}
	if !ScopedEnhancementExecutionRegistryEmpty() {
		t.Fatal("busy preparation installed actors")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if next, err := PrepareScopedEnhancementExecutionCollection(ctx, core, nil); next != nil || err == nil || errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) {
		t.Fatal("cancelled caller was classified as resource contention", err)
	}
	if !scopedCollectionPrepare(t, core).Current() {
		t.Fatal("cohort could not be prepared after contention")
	}
}

func TestScopedCollectionRejectsLearnerFromOtherIssuance(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46291)
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(t.Context(), core)
	if err != nil {
		t.Fatal(err)
	}
	other := scopedCollectionCore(t, f, planning)
	if !core.Current() || core == other || !reflect.DeepEqual(core.Binding(), other.Binding()) {
		t.Fatal("need equal public metadata and distinct live handles")
	}
	if got, err := PrepareScopedEnhancementExecutionCollection(t.Context(), other, ScopedEnhancementLearnerHealth(learner)); got != nil || err == nil {
		t.Fatal("bound a learner to a different cohort with the same metadata")
	}
	if got, err := PrepareScopedEnhancementExecutionCollection(t.Context(), core, ScopedEnhancementLearnerHealth(learner)); err != nil || got == nil || !got.Current() {
		t.Fatal("lost original learner", err)
	}
}
