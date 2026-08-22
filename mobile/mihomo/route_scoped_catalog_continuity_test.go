package mihomo

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

type scopedMigrationPriorActor struct {
	actor    *ScopedEnhancementExecution
	binding  appservice.RuntimeEnhancementBinding
	deadline time.Time
}

type scopedMigrationPriorCohort struct {
	native  *ScopedEnhancementExecutionCollection
	binding appservice.RuntimeEnhancementExecutionCollectionBinding
	until   int64
	actors  []scopedMigrationPriorActor
}

func (p scopedMigrationPriorCohort) assertRetired(t *testing.T) {
	t.Helper()
	if p.native.Current() || p.native.Installed() || p.native.ValidUntilUnixMS() != p.until ||
		!reflect.DeepEqual(p.native.private.core.Binding(), p.binding) {
		t.Fatal("successor revived or renewed the exact prior cohort")
	}
	for _, old := range p.actors {
		if old.actor.Current() || old.actor.lease.Current() || old.actor.deadline != old.deadline ||
			!reflect.DeepEqual(old.actor.lease.Binding(), old.binding) {
			t.Fatal("successor revived or renewed an exact prior actor/lease")
		}
	}
}

// A new control-lane source and normal Core issuance replace the exact old
// installation. This neither replays Confirm nor edits any old read deadline.
func scopedMigrationSuccessor(t *testing.T, f enhancementGrantNativeFixture, socks *scopedSOCKSFixture, planning ScopedEnhancementPlanningContext, old *ScopedEnhancementExecutionCollection) (*ScopedEnhancementExecutionCollection, *appservice.RuntimeEnhancementTargetLearner, scopedMigrationPriorCohort) {
	t.Helper()
	if old == nil || old.private == nil || !old.Installed() {
		t.Fatal("successor requires the exact retained prior installation")
	}
	prior := scopedMigrationPriorCohort{native: old, binding: old.private.core.Binding(), until: old.ValidUntilUnixMS()}
	for _, actor := range old.private.set.sessions {
		prior.actors = append(prior.actors, scopedMigrationPriorActor{actor: actor, binding: actor.lease.Binding(), deadline: actor.deadline})
	}
	grants, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	source := ruleauthority.Read()
	outer, inner := f.outer.Now(), f.inner.Now()
	connections, requests := socks.tcpConnects.Load(), socks.httpRequests.Load()
	operations.Lock()
	parent := currentRouteAuthorityRead
	parentMatches := parent != nil && parent.header.CaptureID == prior.binding.CatalogCaptureID
	operations.Unlock()
	if !parentMatches || !ruleauthority.Current(source) {
		t.Fatal("successor lost the original current catalog parent")
	}
	// The production reader rejects same-millisecond retired issuances. Wait
	// for the real clock rather than editing the existing source timestamps.
	nextEnhancementNativeIssuanceMillisecond(t, prior.binding.IssuedAtUnixMS)
	if _, err := BeginRouteNativeInspectionReadJSON(prior.binding.CatalogCaptureID); err != nil {
		t.Fatal("real successor native child capture", err)
	}
	next, learner := scopedMigrationRefresh(t, f, planning, old)
	binding := next.private.core.Binding()
	if !next.Current() || !next.Installed() || binding.CaptureID == prior.binding.CaptureID ||
		binding.IssuedAtUnixMS <= prior.binding.IssuedAtUnixMS || next.ValidUntilUnixMS() <= prior.until ||
		binding.ValidUntilUnixMS-binding.IssuedAtUnixMS > 30_000 ||
		binding.Publication != prior.binding.Publication || binding.CatalogCaptureID != prior.binding.CatalogCaptureID ||
		binding.CatalogIdentitySHA256 != prior.binding.CatalogIdentitySHA256 || binding.CollectionRevision != prior.binding.CollectionRevision ||
		binding.ProfileID != prior.binding.ProfileID || binding.ProfileContentSHA256 != prior.binding.ProfileContentSHA256 ||
		binding.ConfigurationRevision != prior.binding.ConfigurationRevision || next.Len() != len(prior.actors) {
		t.Fatal("fresh independent cohort changed the original authority or deadline bounds")
	}
	after, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	afterConfig := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	operations.Lock()
	parentUnchanged := currentRouteAuthorityRead == parent
	operations.Unlock()
	if err != nil || !reflect.DeepEqual(after, grants) || afterConfig.ConfigurationRevision != config.ConfigurationRevision ||
		!reflect.DeepEqual(afterConfig.Profile, config.Profile) || !parentUnchanged ||
		ruleauthority.Read() != source || f.outer.Now() != outer || f.inner.Now() != inner {
		t.Fatal("control-lane successor edited original grants/profile/manual/native source", err)
	}
	if socks.tcpConnects.Load() != connections || socks.httpRequests.Load() != requests {
		t.Fatal("metadata successor performed extra business requests")
	}
	prior.assertRetired(t)
	return next, learner, prior
}

func TestScopedCatalogNaturalChildExpiryPreservesSourceAndReissuesExactCohort(t *testing.T) {
	drainScopedTCPQueueForTest()
	socks := newScopedSOCKSFixture(t)
	socks.mu.Lock()
	socks.allowedTCP = map[string]bool{"a.example:80": true, "c.example:80": true}
	socks.mu.Unlock()
	yaml := strings.Replace(scopedSOCKSYAML(t, socks), "  - DOMAIN,direct.example,DIRECT\n  - DOMAIN,blocked.example,REJECT\n  - MATCH,Review", "  - DOMAIN,a.example,Review\n  - DOMAIN,b.example,DIRECT\n  - DOMAIN,c.example,Review\n  - MATCH,REJECT", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml)
	scopedMigrationBuildCatalog(t, f)
	scopedMigrationReadmit(t, &f)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	ordinal := uint32(0)
	old, learner := scopedMigrationInstall(t, f, planning, &ordinal, 47009)
	rows, _ := scopedMigrationBody(t, socks, "a.example", 80, 3)
	if got, err := learner.Ingest(context.Background(), rows); err != nil || got.Accepted != 3 {
		t.Fatal("original actual body/health admission", got, err)
	}
	grants, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	source := ruleauthority.Read()
	until := old.ValidUntilUnixMS()
	binding := old.private.core.Binding()
	if !old.Current() || old.private.retired.Load() {
		t.Fatal("natural expiry control must begin with an unretired current cohort")
	}
	wait := time.Until(time.UnixMilli(until + 25))
	if wait <= 0 || wait > 31*time.Second {
		t.Fatal("original natural deadline wait is not bounded", wait)
	}
	t.Logf("natural original child expiry until=%d wait=%s", until, wait)
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-t.Context().Done():
		t.Fatal(t.Context().Err())
	}
	if time.Now().UnixMilli() < until || old.Current() || !old.Installed() || old.ValidUntilUnixMS() != until ||
		!reflect.DeepEqual(old.private.core.Binding(), binding) || ruleauthority.Read() != source ||
		f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
		t.Fatal("natural child expiry changed original source or renewed the old actor")
	}
	// Persistent repair inspection owns a current parent and a fresh read-only
	// rule snapshot, not the expiring enhancement child. Expiry must not hide it.
	parentCapture := binding.CatalogCaptureID
	contentBinding, err := ReadRuntimePersistentRepairBinding(parentCapture, f.profile.ID, config.ConfigurationRevision)
	if err != nil || len(contentBinding) != 71 {
		t.Fatal("unchanged parent lost persistent inspection at child expiry", err)
	}
	raw, err := ReadRuntimePersistentRepairInspectionJSON(parentCapture, f.profile.ID, config.ConfigurationRevision)
	var input rulerepair.SnapshotInput
	if err != nil || json.Unmarshal([]byte(raw), &input) != nil {
		t.Fatal("unchanged parent lost read-only rule definitions", err)
	}
	snapshot, err := rulerepair.FreezeSnapshot(input)
	if err != nil || rulerepair.PersistentRepairSourceBinding(snapshot) != contentBinding {
		t.Fatal("persistent inspection changed under child expiry", err)
	}
	next, _, prior := scopedMigrationSuccessor(t, f, socks, planning, old)
	if !next.Current() || next.ValidUntilUnixMS() <= until {
		t.Fatal("original committed scope did not receive a genuinely current successor")
	}
	scopedMigrationBody(t, socks, "a.example", 80, 2)
	if socks.tcpConnects.Load() != 2 || socks.httpRequests.Load() != 2 {
		t.Fatal("metadata expiry/reissue added business or lost the two original bodies")
	}
	prior.assertRetired(t)
	after, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	afterConfig := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	if err != nil || !reflect.DeepEqual(after, grants) || ruleauthority.Read() != source ||
		afterConfig.ConfigurationRevision != config.ConfigurationRevision || !reflect.DeepEqual(afterConfig.Profile, config.Profile) {
		t.Fatal("natural expiry/successor/body changed original consent or profile", err)
	}
	tunnel.UpdateRules(tunnel.Rules(), nil, tunnel.RuleProviders())
	if next.Current() {
		t.Fatal("actual rule publication kept the successor executable")
	}
	if _, err := ReadRuntimePersistentRepairBinding(parentCapture, f.profile.ID, config.ConfigurationRevision); err == nil {
		t.Fatal("changed original parent kept persistent binding current")
	}
	if _, err := ReadRuntimePersistentRepairInspectionJSON(parentCapture, f.profile.ID, config.ConfigurationRevision); err == nil {
		t.Fatal("changed original parent kept persistent definitions current")
	}
}
