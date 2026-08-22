package mihomo

import (
	"encoding/json"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestFixedRouteNativeInstallReportsIndependentRecordsAndDeadline(t *testing.T) {
	snapshot, _ := noScopeGrantPipelineFixture(t, model.RuleOverlay{Enabled: true, Kind: "MATCH", FixedPath: &model.PathRef{Type: "proxy_group", Name: "AUTO"}})
	installed := installedRoutePlanSnapshot.Load()
	if installed.fixed == nil || len(installed.fixed.entries) != 1 || !installed.fixed.current(time.Now()) {
		t.Fatal("canonical fixed program was not installed independently")
	}
	raw, err := RoutePlanSnapshotStatusJSON()
	var status RoutePlanSnapshotStatus
	if err != nil || json.Unmarshal([]byte(raw), &status) != nil || status.FixedOperationCount != 1 || status.AutomaticRoutingState != "migration_required" ||
		status.OverlayPlanCount != 0 || status.TargetPlanCount != 0 || status.ValidUntilUnixMS != snapshot.CatalogExecution.FixedRouteOperations.ValidUntilUnixMS ||
		routePlanSnapshotValidUntil(snapshot) != snapshot.CatalogExecution.FixedRouteOperations.ValidUntilUnixMS {
		t.Fatalf("manual fixed program reported as legacy row/grant or lost deadline: %s %v", raw, err)
	}
}

func TestFixedRouteNativeDeadlineCannotReviveAfterForwardWallStepOrRollback(t *testing.T) {
	for _, forward := range []bool{false, true} {
		t.Run(map[bool]string{false: "rollback", true: "forward-expired"}[forward], func(t *testing.T) {
			snapshot, _ := noScopeGrantPipelineFixture(t, model.RuleOverlay{Enabled: true, Kind: "MATCH", FixedPath: &model.PathRef{Type: "proxy_group", Name: "AUTO"}})
			c := installedRoutePlanSnapshot.Load().fixed
			now := time.Now()
			invalid := now.Add(-time.Hour)
			if forward {
				invalid = time.UnixMilli(c.raw.ValidUntilUnixMS)
			}
			if c.current(invalid) || c.current(now) {
				t.Fatal("invalidated fixed program revived when the clock returned")
			}
			wire, err := routing.CanonicalRoutePlanSnapshotBytes(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := InstallRoutePlanSnapshotForOwnerJSON(string(wire), snapshot.CatalogExecution.Source.OwnerEpoch); !errors.Is(err, ErrRoutePlanSnapshotStale) {
				t.Fatalf("same-content install revived revoked fixed validity: %v", err)
			}
		})
	}
}

func TestFixedRouteNativeActualAdmissionRejectsBorrowingPublicationAndOwner(t *testing.T) {
	lab := newFixedSocketLab(t)
	source := lab.yaml("rules:\n  - MATCH,AUTO")
	fixedSocketActivate(t, source)
	snapshot, _ := noScopeGrantPipelineFixtureWithYAML(t, source, "original-node", model.RuleOverlay{Enabled: true, Kind: "MATCH", FixedPath: &model.PathRef{Type: "proxy_group", Name: "FIXED"}})
	result := lab.request(t, "tcp", "positive.example", netip.MustParseAddr(fixedSocketVirtualIP), true)
	assertFixedSocketResult(t, snapshot, result, "tcp", "AUTO", "FIXED", "fixed-node", true)
	m := result.metadata
	if m.RouteFixedAdmission == nil || !m.RouteFixedAdmission.Allows(m, "FIXED") {
		t.Fatal("real fixed flow did not keep its authentic installed admission")
	}
	for _, mutate := range []func(){
		func() { m.DstPort++ },
		func() { m.RouteFixedRecordID += "borrowed" },
		func() { m.Host = "other.example" },
		func() { m.RouteAuthorityEpoch++ },
		func() { m.RouteTargetScopeEpoch = 1 },
	} {
		original := *m
		mutate()
		if m.RouteFixedAdmission.Allows(m, "FIXED") {
			t.Fatal("actual fixed admission allowed borrowed target/source/labels")
		}
		*m = original
	}
	installed := installedRoutePlanSnapshot.Load()
	copyInstalled := *installed
	installedRoutePlanSnapshot.Store(&copyInstalled)
	if m.RouteFixedAdmission.Allows(m, "FIXED") {
		t.Fatal("fixed admission followed another atomic publication")
	}
	installedRoutePlanSnapshot.Store(installed)
	owner := currentRouteAuthorityOwner.Load()
	currentRouteAuthorityOwner.Store(nil)
	if m.RouteFixedAdmission.Allows(m, "FIXED") {
		t.Fatal("fixed admission survived native owner removal")
	}
	currentRouteAuthorityOwner.Store(owner)
	installed.fixed.deadline = time.Now().Add(-time.Millisecond)
	if m.RouteFixedAdmission.Allows(m, "FIXED") {
		t.Fatal("fixed admission survived native monotonic deadline")
	}
	if lab.fixed.connections.Load() != 1 || lab.fixed.connects.Load() != 1 || lab.originTCP.Load() != 1 || lab.original.connections.Load() != 0 {
		t.Fatal("admission negatives executed another socket")
	}
}
