package mihomo

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

// Exercise expiry without a rebuild between connections. The real Core/control
// pipeline supplies the plans; the clock seam avoids a wall-clock sleep. This
// is native selection/issuance evidence, not an Android download result.
func testCatalogTargetExpiry(t *testing.T, snapshot routing.RoutePlanSnapshot, resolutions map[string]tunnel.RouteResolution, owner string, rebuild func(int64) routing.RoutePlanSnapshot) {
	t.Helper()
	execution := snapshot.CatalogExecution
	hot := execution.TargetPlans[0]
	expires := hot.Plan.ValidUntilUnixMS
	installed := installedRoutePlanSnapshot.Load()
	if got := selectInstalledCatalogRoutePlan(installed, resolutions["AUTO"], expires-1); got.DiagnosticReason != "catalog_target_plan" || got.ValidUntilUnixMS != expires {
		t.Fatalf("live target lost its bounded execution: %+v", got)
	}
	for _, at := range []int64{expires, expires + 53} {
		for _, path := range []string{"AUTO", "DIRECT"} {
			resolution := resolutions[path]
			if path == "DIRECT" {
				resolution.Host = "b.example"
			}
			got := selectInstalledCatalogRoutePlan(installed, resolution, at)
			if got.DiagnosticReason != "catalog_cold_template" || got.Adapter != path || got.TargetEpoch != 0 ||
				got.CatalogIdentitySHA256 != execution.CatalogIdentitySHA256 || got.PlanIdentitySHA256 != got.TemplateIdentitySHA256 ||
				!got.RuleIndexKnown || got.ValidUntilUnixMS <= at || got.TransferTrialAdmission != nil || got.TransferPathAdmission != nil {
				t.Fatalf("target expiry revoked valid original-rule binding at %d for %s: %+v", at, path, got)
			}
		}
	}
	if got := routing.RoutePlanSnapshotRefreshDeadline(snapshot); got != expires {
		t.Fatalf("host refresh skipped the target deadline: got %d want %d", got, expires)
	}
	statusJSON, err := RoutePlanSnapshotStatusJSON()
	var status RoutePlanSnapshotStatus
	if err != nil || json.Unmarshal([]byte(statusJSON), &status) != nil || status.ValidUntilUnixMS != expires {
		t.Fatalf("native status lost the Host refresh deadline: %s %v", statusJSON, err)
	}
	if got := selectInstalledCatalogRoutePlan(installed, resolutions["AUTO"], execution.ValidUntilUnixMS); got.Adapter != "" || got.DiagnosticReason != "catalog_snapshot_expired" {
		t.Fatalf("expired catalog kept execution authority: %+v", got)
	}
	foreign := resolutions["AUTO"]
	foreign.AuthoritySource.NativeEpoch++
	if got := selectInstalledCatalogRoutePlan(installed, foreign, expires); got.Adapter != "" || got.DiagnosticReason != "catalog_source_changed" {
		t.Fatalf("cold fallback borrowed another source: %+v", got)
	}
	wire, err := routing.CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := installRoutePlanSnapshotForOwnerAt(string(wire), owner, expires); !errors.Is(err, ErrRoutePlanSnapshotStale) {
		t.Fatalf("expired hot publication was reinstallable: %v", err)
	}
	// Expired publications remain non-replayable, while rebuilding unchanged
	// authority at its refresh deadline must replace the stale target plan.
	renewed := rebuild(expires)
	if renewed.ContentSHA256 == snapshot.ContentSHA256 || routing.RoutePlanSnapshotRefreshDeadline(renewed) <= expires {
		t.Fatal("Core cache returned an expired target publication")
	}
}
