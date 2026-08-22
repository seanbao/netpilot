package appservice

import (
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestRuntimeTargetSnapshotKeepsProxyForIPv6TargetOnIPv4Underlay(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	req.NetworkContext.IPv6Available = false
	cold := runtimeTargetTestBuild(t, svc, req)
	const ipv6 = "2001:4860:4860::8888"
	const ipv4 = "8.8.8.8"
	result := runtimeTargetTestReport(t, svc, req, 1_000_030,
		runtimeTargetTestEvent(cold, ipv6, "AUTO", "ipv6:proxy", "returned_connection", 1_000_010),
		runtimeTargetTestEvent(cold, ipv4, "DIRECT", "ipv4:direct", "returned_connection", 1_000_020))
	if result.AcceptedCount != 2 || result.RejectedCount != 0 {
		t.Fatalf("source-bound target evidence rejected: %#v", result)
	}
	req.NowUnixMS = 1_000_040
	warm := runtimeTargetTestBuild(t, svc, req)
	if _, err := routing.ParseCanonicalRoutePlanSnapshot(warm.CanonicalPayload); err != nil {
		t.Fatal(err)
	}
	found := map[string]routing.RoutePlanSnapshotEntry{}
	for _, entry := range warm.Snapshot.Entries {
		if entry.Target != nil {
			found[entry.Target.Identity.Value] = entry
		}
	}
	v6, ok := found[ipv6]
	if !ok || v6.Target.Identity.Family != routing.TargetFamilyIPv6 || v6.Plan.Primary.Name != "AUTO" {
		t.Fatalf("IPv6 target lost its allowed proxy plan on IPv4 underlay: %#v", found)
	}
	for _, candidate := range v6.Plan.OrderedCandidates {
		if candidate.Type == routing.PathTypeDirect {
			t.Fatal("unavailable IPv6 direct path entered the emitted target plan")
		}
	}
	if found[ipv4].Plan.Primary.Type != routing.PathTypeDirect {
		t.Fatal("the separate IPv4 target lost its available direct path")
	}
	if result.ConfigurationRevision != cold.Snapshot.LearningScope.Scope.ConfigurationRevision {
		t.Fatal("target planning changed the configuration")
	}
}
