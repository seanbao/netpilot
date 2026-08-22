package mihomo

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
)

// Uses the real imported rules, Core permission, native catalog and DNS owner
// from the surrounding pipeline. The persisted-record identity is a MODEL
// fixture; separate Core tests prove journal membership, not these assertions.
func testPersistentTargetNativeExecution(t *testing.T, resolved appservice.RuntimeTemporaryTargetRouteContextResult, snapshot routing.RoutePlanSnapshot) {
	t.Helper()
	operations.Lock()
	previousSnapshot, previousPersistent, previousTemporary := installedRoutePlanSnapshot.Load(), retainedPersistentTargetFence, retainedTemporaryTargetFence
	defer func() {
		routePlanSnapshotInstallMu.Lock()
		installedRoutePlanSnapshot.Store(previousSnapshot)
		retainedPersistentTargetFence, retainedTemporaryTargetFence = previousPersistent, previousTemporary
		routePlanSnapshotInstallMu.Unlock()
		operations.Unlock()
	}()
	now := time.Now().UnixMilli()
	ctx := resolved.Context
	ctx.NowUnixMS = now
	projection, err := captureRuleRepairProjection(snapshot.ProfileIdentity.ID, snapshot.CatalogExecution.Source.ConfigurationRevision, snapshot.CatalogExecution.Source.ArtifactSHA256)
	if err != nil {
		t.Fatal(err)
	}
	target := *resolved.MatchScope.ExactTarget
	scope, err := rulerepair.ExactPersistentRepairScope(rulerepair.Target{Identity: target, Address: "183.2.172.177"})
	if err != nil {
		t.Fatal(err)
	}
	var path routing.BoundPathRef
	for _, p := range resolved.AllowedCandidates {
		if p.Type == routing.PathTypeDirect {
			path = p
		}
	}
	entry, err := routing.BuildPersistentTargetRouteExecution(ctx, routing.PersistentTargetRouteExecution{RecordID: "prr1:" + strings.Repeat("7", 32), RecordRevision: 2, RecordIdentitySHA256: "sha256:" + strings.Repeat("8", 64),
		SavedAtUnixMS: now, SourceBindingSHA256: rulerepair.PersistentRepairSourceBinding(projection.snapshot), Scope: scope, VerifiedTarget: target, VerifiedAddress: "183.2.172.177",
		Authority: resolved.Authority, SelectedPath: path, IssuedAtUnixMS: now, ValidUntilUnixMS: now + 10_000})
	if err != nil {
		t.Fatal(err)
	}
	makeCollection := func(epoch uint64, entries ...routing.PersistentTargetRouteExecution) routing.PersistentTargetRouteCollection {
		t.Helper()
		v, err := routing.BuildPersistentTargetRouteCollection(routing.PersistentTargetRouteCollection{Epoch: epoch, Source: ctx.Catalog.Source, CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256, Network: ctx.Network, Entries: entries})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	temporary := snapshot.CatalogExecution.TemporaryTargetRoutes
	build := func(collection *routing.PersistentTargetRouteCollection, generation uint64) string {
		t.Helper()
		value, err := routing.BuildRouteCatalogOnlySnapshot(routing.RoutePlanSnapshotBuildInput{Graph: ctx.Graph, Policy: ctx.Policy, Network: ctx.Network, Generation: generation, LearningScope: snapshot.LearningScope, Entries: []routing.RoutePlanSnapshotEntry{}}, ctx.Catalog,
			routing.RouteCatalogExecution{Source: ctx.Catalog.Source, CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256, EnforcementMode: routing.RouteEnforcementEnforce, ValidUntilUnixMS: now + 10_000,
				Templates: []routing.RouteColdTemplate{}, ExcludedBindings: []routing.RouteCatalogExcludedBinding{}, TargetPlans: []routing.RouteCatalogTargetPlan{}, TemporaryTargetRoutes: temporary, PersistentTargetRoutes: collection})
		if err != nil {
			t.Fatal(err)
		}
		b, err := routing.CanonicalRoutePlanSnapshotBytes(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	collection := makeCollection(2, entry)
	encoded := build(&collection, snapshot.Generation+100)
	if _, err := installRoutePlanSnapshotForOwnerAt(encoded, ctx.Catalog.Source.OwnerEpoch, now); err != nil {
		t.Fatalf("install persistent record: %v", err)
	}
	statusJSON, err := RoutePlanSnapshotStatusJSON()
	var nativeStatus RoutePlanSnapshotStatus
	if err != nil || json.Unmarshal([]byte(statusJSON), &nativeStatus) != nil || nativeStatus.PersistentPlanCount != 1 || nativeStatus.PlanCount != nativeStatus.TemplateCount+nativeStatus.TargetPlanCount+nativeStatus.OverlayPlanCount+nativeStatus.TemporaryPlanCount+nativeStatus.PersistentPlanCount {
		t.Fatalf("actual persistent class count: %s %v", statusJSON, err)
	}
	statusReader := runtimecatalog.NewTemporaryTargetReader(runtimecatalog.TemporaryTargetNativePort{ReadPersistentExecution: RuntimePersistentRepairExecutionJSON, ValidatePersistentExecution: ValidateRuntimePersistentRepairExecutionJSON}).(appservice.RuntimePersistentRepairExecutionReader)
	readInstalled := func() (appservice.RuntimePersistentRepairExecutionPublication, error) {
		operations.Unlock()
		defer operations.Lock()
		return statusReader.ReadRuntimePersistentRepairExecution(context.Background())
	}
	validateInstalled := func(v appservice.RuntimePersistentRepairExecutionPublication) error {
		operations.Unlock()
		defer operations.Lock()
		return statusReader.ValidateRuntimePersistentRepairExecution(context.Background(), v)
	}
	observed, err := readInstalled()
	if err != nil || len(observed.LiveRecordIDs) != 1 || observed.LiveRecordIDs[0] != entry.RecordID || observed.Collection.IdentitySHA256 != collection.IdentitySHA256 {
		t.Fatalf("actual native publication read: %+v %v", observed, err)
	}
	if err := validateInstalled(observed); err != nil {
		t.Fatalf("same native publication validation: %v", err)
	}
	b := entry.Authority.Rule
	r := tunnel.RouteResolution{SchemaVersion: 1, AuthoritySource: ruleauthority.Source{NativeEpoch: ctx.Catalog.Source.NativeEpoch, RuleRevision: ctx.Catalog.Source.RuleRevision, ProxyRevision: ctx.Catalog.Source.ProxyRevision},
		RuleSpace: b.RuleSpace, RuleIndex: b.RuleIndex, RuleIndexKnown: true, RuleFingerprint: b.RuleFingerprint, Kind: tunnel.RouteResolutionKind(b.ResolutionKind), Mode: "rule", Network: "tcp", Host: target.Value,
		DestinationPort: target.Port, HostSource: "explicit", HostConfidence: "observed", OriginalDestinationIP: "183.2.172.177", DestinationIP: "183.2.172.177", OriginalAdapter: routePlanPathTag(b.OriginalPath), MatchedAdapterDisposition: "route"}
	s := selectInstalledRoutePlan(r)
	if s.SelectionKind != "persistent" || s.PersistentAdmission == nil || s.Adapter != "DIRECT" || s.TemporaryAdmission != nil || s.TargetEpoch != 0 || s.TemplateIdentitySHA256 != "" {
		t.Fatalf("persistent selector: %+v", s)
	}
	m := &C.Metadata{NetWork: C.TCP, Type: C.TUN, Host: r.Host, DstPort: r.DestinationPort, DstIP: netip.MustParseAddr(r.DestinationIP), DNSMode: C.DNSMapping,
		RouteTargetHostSource: r.HostSource, RouteTargetHostConfidence: r.HostConfidence, RouteTargetOriginalIP: r.OriginalDestinationIP,
		RouteSelectionKind: s.SelectionKind, RoutePersistentRecordID: s.PersistentRecordID, RoutePersistentRecordRevision: s.PersistentRecordRevision, RoutePersistentExecutionSHA256: s.PersistentExecutionSHA256,
		RoutePersistentRoutesEpoch: s.PersistentRoutesEpoch, RoutePersistentAdmission: s.PersistentAdmission, RouteOwnerEpoch: s.OwnerEpoch, RoutePlanIdentity: s.PlanIdentitySHA256, RoutePlanGeneration: s.SnapshotGeneration,
		RouteCatalogIdentitySHA256: s.CatalogIdentitySHA256, RouteAuthorityEpoch: s.NativeEpoch, RouteAuthorityRuleRevision: s.RuleRevision, RouteAuthorityProxyRevision: s.ProxyRevision,
		RouteRuleSpace: b.RuleSpace, RouteRuleIndex: b.RuleIndex, RouteRuleIndexKnown: true, RouteRuleFingerprint: b.RuleFingerprint, RouteOriginalAdapter: r.OriginalAdapter, RouteResolutionKind: string(r.Kind), RouteResolutionMode: r.Mode}
	if !s.PersistentAdmission.Allows(m, "DIRECT") || !s.PersistentAdmission.Allows(m.Pure(), "DIRECT") {
		t.Fatal("valid live persistent record rejected")
	}
	for name, change := range map[string]func(*C.Metadata){
		"shared IP other domain": func(v *C.Metadata) { v.Host = "other.example" }, "other IP": func(v *C.Metadata) { v.DstIP = netip.MustParseAddr("8.8.8.8") },
		"local": func(v *C.Metadata) { v.DstIP = netip.MustParseAddr("127.0.0.1") }, "port": func(v *C.Metadata) { v.DstPort++ }, "UDP": func(v *C.Metadata) { v.NetWork = C.UDP },
		"old revision": func(v *C.Metadata) { v.RoutePersistentRecordRevision++ }, "different rule": func(v *C.Metadata) { v.RouteRuleIndex++ }, "learning": func(v *C.Metadata) { v.RouteTargetEpoch++ },
	} {
		copy := m.Clone()
		change(copy)
		if s.PersistentAdmission.Allows(copy, "DIRECT") {
			t.Fatal("changed target borrowed persistent rule: " + name)
		}
	}
	// An explicit temporary choice takes priority, including for a previously
	// selected persistent route whose first business attempt has not begun.
	temporaryEpoch := uint64(1)
	if temporary != nil {
		temporaryEpoch = temporary.Epoch
	}
	temporaryRecord, err := routing.BuildTemporaryTargetRouteRecord(routing.TemporaryTargetRouteBuildInput{Context: ctx, RecordID: "ttr1:" + strings.Repeat("b", 32), Revision: temporaryEpoch + 1, Rule: entry.Authority.Rule, MatchScope: routing.TemporaryTargetMatchScope{ExactTarget: &target}, SelectedPath: entry.Authority.Rule.OriginalPath})
	if err != nil {
		t.Fatal(err)
	}
	temporaryEntry, err := routing.BuildTemporaryTargetRouteExecution(temporaryRecord, now, now+10_000)
	if err != nil {
		t.Fatal(err)
	}
	temporaryCollection, err := routing.BuildTemporaryTargetRouteCollection(routing.TemporaryTargetRouteCollectionInput{Epoch: temporaryEpoch + 1, Source: ctx.Catalog.Source, CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256, Network: ctx.Network, Entries: []routing.TemporaryTargetRouteExecution{temporaryEntry}})
	if err != nil {
		t.Fatal(err)
	}
	temporary = &temporaryCollection
	if _, err := installRoutePlanSnapshotForOwnerAt(build(&collection, snapshot.Generation+101), ctx.Catalog.Source.OwnerEpoch, time.Now().UnixMilli()); err != nil {
		t.Fatalf("install temporary priority: %v", err)
	}
	if got := selectInstalledRoutePlan(r); got.SelectionKind != "temporary" || got.TemporaryRecordID != temporaryRecord.RecordID || s.PersistentAdmission.Allows(m, "DIRECT") {
		t.Fatal("persistent selection outranked new temporary choice")
	}
	temporaryCollection, err = routing.BuildTemporaryTargetRouteCollection(routing.TemporaryTargetRouteCollectionInput{Epoch: temporaryEpoch + 2, Source: ctx.Catalog.Source, CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256, Network: ctx.Network, Entries: []routing.TemporaryTargetRouteExecution{}})
	if err != nil {
		t.Fatal(err)
	}
	temporary = &temporaryCollection
	if _, err := installRoutePlanSnapshotForOwnerAt(build(&collection, snapshot.Generation+102), ctx.Catalog.Source.OwnerEpoch, time.Now().UnixMilli()); err != nil {
		t.Fatalf("remove temporary choice: %v", err)
	}
	if got := selectInstalledRoutePlan(r); got.SelectionKind != "persistent" || got.PersistentRecordID != entry.RecordID || !s.PersistentAdmission.Allows(m, "DIRECT") {
		t.Fatal("temporary removal altered unchanged persistent membership")
	}
	newer := entry
	newer.RecordID, newer.RecordRevision = "prr1:"+strings.Repeat("9", 32), 3
	newer.ActivationRevision = 3
	newer.RecordIdentitySHA256, newer.SelectedPath = "sha256:"+strings.Repeat("a", 64), entry.Authority.Rule.OriginalPath
	newer, err = routing.BuildPersistentTargetRouteExecution(ctx, newer)
	if err != nil {
		t.Fatal(err)
	}
	priority := makeCollection(3, entry, newer)
	if _, err := installRoutePlanSnapshotForOwnerAt(build(&priority, snapshot.Generation+103), ctx.Catalog.Source.OwnerEpoch, time.Now().UnixMilli()); err != nil {
		t.Fatalf("install newer priority: %v", err)
	}
	if next := selectInstalledRoutePlan(r); next.SelectionKind != "persistent" || next.PersistentRecordID != newer.RecordID || next.Adapter != r.OriginalAdapter {
		t.Fatal("newest matching review did not win")
	}
	if s.PersistentAdmission.Allows(m, "DIRECT") {
		t.Fatal("captured old selection bypassed newly reviewed priority before dialing")
	}
	empty := makeCollection(4)
	if _, err := installRoutePlanSnapshotForOwnerAt(build(&empty, snapshot.Generation+104), ctx.Catalog.Source.OwnerEpoch, time.Now().UnixMilli()); err != nil {
		t.Fatalf("install empty revocation: %v", err)
	}
	if s.PersistentAdmission.Allows(m.Pure(), "DIRECT") || selectInstalledRoutePlan(r).SelectionKind == "persistent" {
		t.Fatal("removed membership still allowed saved execution")
	}
	if err := validateInstalled(observed); err == nil {
		t.Fatal("old installed observation survived actual revocation")
	}
	removed, err := readInstalled()
	if err != nil || len(removed.LiveRecordIDs) != 0 || removed.Collection.Epoch != empty.Epoch || len(removed.Collection.Entries) != 0 {
		t.Fatalf("actual empty native revocation read: %+v %v", removed, err)
	}
	if err := validateInstalled(removed); err != nil {
		t.Fatalf("empty native publication validation: %v", err)
	}
	for _, epoch := range []uint64{2, 3, 4, 5} {
		old := makeCollection(epoch, entry)
		if _, err := installRoutePlanSnapshotForOwnerAt(build(&old, snapshot.Generation+105), ctx.Catalog.Source.OwnerEpoch, time.Now().UnixMilli()); err == nil {
			t.Fatal("revoked record revived")
		}
	}
	if _, err := installRoutePlanSnapshotForOwnerAt(build(nil, snapshot.Generation+105), ctx.Catalog.Source.OwnerEpoch, time.Now().UnixMilli()); err == nil {
		t.Fatal("omission erased native revocation fence")
	}
	// A fresh Core activation is distinct from replaying a removed execution.
	// It keeps immutable priority while invalidating the old pre-dial permit.
	resumed := entry
	resumed.ActivationRevision = empty.Epoch + 1
	resumed, err = routing.BuildPersistentTargetRouteExecution(ctx, resumed)
	if err != nil {
		t.Fatal(err)
	}
	resumedCollection := makeCollection(resumed.ActivationRevision, resumed)
	if _, err := installRoutePlanSnapshotForOwnerAt(build(&resumedCollection, snapshot.Generation+106), ctx.Catalog.Source.OwnerEpoch, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	selection := selectInstalledRoutePlan(r)
	if selection.SelectionKind != "persistent" || s.PersistentAdmission.Allows(m.Pure(), "DIRECT") {
		t.Fatal("resume reused the old admission")
	}
	fresh := m.Pure()
	fresh.RoutePersistentExecutionSHA256, fresh.RoutePlanIdentity = selection.PersistentExecutionSHA256, selection.PlanIdentitySHA256
	fresh.RoutePersistentRoutesEpoch, fresh.RoutePlanGeneration = selection.PersistentRoutesEpoch, selection.SnapshotGeneration
	if !selection.PersistentAdmission.Allows(fresh, "DIRECT") {
		t.Fatal("fresh activation could not authorize the next connection")
	}
}
