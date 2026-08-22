package tunnel

import (
	"context"
	"errors"
	"net/netip"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
)

func TestCatalogLocalOriginalRetainsPublicationDeadlineAndRejectFences(t *testing.T) {
	for _, change := range []string{"source", "expiry", "original_reject", "candidate_replaced"} {
		t.Run(change, func(t *testing.T) {
			var calls, observations atomic.Int32
			fixture := catalogDialFixture(t, time.Now().Add(time.Minute), true, successfulRouteDial("ORIGINAL", &calls), successfulRouteDial("SECONDARY", &calls), successfulRouteDial("FALLBACK", &calls))
			m := fixture.metadata
			m.DstIP, m.RouteTargetOriginalIP, m.RouteTargetDestinationIsFakeIP = netip.MustParseAddr("192.168.1.7"), "198.18.0.4", true
			m.RouteTargetHostSource, m.RouteTargetHostConfidence = "fake_ip", "conflicted"
			identity, deadline, epoch := m.RouteTargetIdentity(), m.RoutePlanValidUntilUnixMS, m.RouteAuthorityEpoch
			selected, err := retainRouteCatalogLocalOriginal(context.Background(), m, fixture.secondary)
			if err != nil || selected != fixture.original || m.RouteCatalogIdentitySHA256 != "" || m.RoutePlanIdentity != "" || m.RoutePlanGeneration != 0 || m.RoutePlanSecondaryAdapter != "" || len(m.RoutePlanFallbackAdapters) != 0 || m.RoutePlanApplied {
				t.Fatalf("local original restoration failed: selected=%v err=%v metadata=%+v", selected, err, m)
			}
			if !m.RoutePlanEnforced || !m.RoutePlanSourceBound || m.RoutePlanValidUntilUnixMS != deadline || m.RouteAuthorityEpoch != epoch || m.RouteTargetIdentity() != identity {
				t.Fatal("restoration discarded publication/TTL fences or repaired untrusted DNS identity")
			}
			if err := admitRouteCatalogDial(context.Background(), m, selected); err != nil {
				t.Fatalf("current original local route was interrupted: %v", err)
			}
			switch change {
			case "source":
				UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
			case "expiry":
				m.RoutePlanValidUntilUnixMS = time.Now().Add(-time.Second).UnixMilli()
			case "original_reject":
				fixture.original.set(fixture.reject)
			case "candidate_replaced":
				configMux.Lock()
				proxies["ORIGINAL"] = fixture.fallback
				configMux.Unlock()
			}
			if err := SetRouteAttemptObserver(func(RouteAttemptObservation) { observations.Add(1) }); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(ClearRouteAttemptObserver)
			conn, _, _, err := dialTCPRoutePlan(context.Background(), selected, m, func(C.Proxy, error) {})
			if conn != nil || !errors.Is(err, errRouteCatalogDialRevoked) || calls.Load() != 0 || observations.Load() != 0 || len(m.RoutePlanFailedAdapters) != 0 {
				t.Fatalf("revoked original route dialed or learned a failure: err=%v calls=%d observations=%d", err, calls.Load(), observations.Load())
			}
		})
	}
}

func TestCatalogLocalOriginalDoesNotChangeOverlaysUnmanagedObserveOrPublic(t *testing.T) {
	for _, scope := range []string{"overlay", "unmanaged", "observe", "public"} {
		t.Run(scope, func(t *testing.T) {
			fixture := catalogDialFixture(t, time.Now().Add(time.Minute), true, successfulRouteDial("ORIGINAL", nil), successfulRouteDial("SECONDARY", nil), successfulRouteDial("FALLBACK", nil))
			m := fixture.metadata
			m.DstIP = netip.MustParseAddr("192.168.1.7")
			switch scope {
			case "overlay":
				m.RouteCatalogIdentitySHA256, m.RouteTemplateIdentitySHA256, m.RoutePlanSourceBound = "", "", true
			case "unmanaged":
				m.RouteCatalogIdentitySHA256, m.RouteTemplateIdentitySHA256, m.RoutePlanSourceBound, m.RoutePlanEnforced = "", "", false, false
			case "observe":
				m.RoutePlanEnforced = false
			case "public":
				m.DstIP, m.RouteTargetOriginalIP, m.RouteTargetDestinationIsFakeIP = netip.MustParseAddr("183.2.172.177"), "198.18.0.4", true
			}
			before := m.Clone()
			selected, err := retainRouteCatalogLocalOriginal(context.Background(), m, fixture.secondary)
			if err != nil || selected != fixture.secondary || !reflect.DeepEqual(m, before) {
				t.Fatalf("changed unrelated policy scope %s: %v %+v", scope, err, m)
			}
			if err := admitRouteCatalogDial(context.Background(), m, selected); err != nil {
				t.Fatalf("existing %s dial contract was blocked: %v", scope, err)
			}
		})
	}
}

func TestCatalogLocalGuardDeclineNeverEmitsAttemptFailure(t *testing.T) {
	var calls, observations atomic.Int32
	fixture := catalogDialFixture(t, time.Now().Add(time.Minute), true, successfulRouteDial("ORIGINAL", &calls), successfulRouteDial("SECONDARY", &calls), successfulRouteDial("FALLBACK", &calls))
	fixture.metadata.DstIP = netip.MustParseAddr("10.0.0.9")
	if err := SetRouteAttemptObserver(func(RouteAttemptObservation) { observations.Add(1) }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ClearRouteAttemptObserver)
	conn, _, _, err := dialTCPRoutePlan(context.Background(), fixture.primary, fixture.metadata, func(C.Proxy, error) {})
	if conn != nil || !errors.Is(err, errRouteCatalogDialRevoked) || calls.Load() != 0 || observations.Load() != 0 || len(fixture.metadata.RoutePlanFailedAdapters) != 0 {
		t.Fatalf("unprepared local candidate bypassed entry or became a failure: %v calls=%d observations=%d", err, calls.Load(), observations.Load())
	}
}
