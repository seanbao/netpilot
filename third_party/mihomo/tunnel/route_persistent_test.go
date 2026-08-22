package tunnel

import (
	"context"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

func persistentTestSelection(r RouteResolution, guard C.PersistentRouteAdmission) RouteResolutionSelection {
	s := temporaryTestSelection(r, nil)
	s.SelectionKind = "persistent"
	s.TemporaryRecordID, s.TemporaryExecutionSHA256 = "", ""
	s.TemporaryRecordRevision, s.TemporaryRoutesEpoch = 0, 0
	s.PersistentRecordID = "prr1:" + strings.Repeat("c", 32)
	s.PersistentRecordRevision, s.PersistentRoutesEpoch = 1, 1
	s.PersistentExecutionSHA256 = s.PlanIdentitySHA256
	s.PersistentAdmission = guard
	return s
}

func TestPersistentActualResolveDialAndRevocationBeforeBusinessAttempt(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		t.Run(map[bool]string{false: "selected", true: "revoked_before_first_attempt"}[revoke], func(t *testing.T) {
			var original, secondary, fallback atomic.Int32
			f := catalogDialFixture(t, time.Now().Add(time.Minute), true, successfulRouteDial("ORIGINAL", &original), successfulRouteDial("SECONDARY", &secondary), successfulRouteDial("FALLBACK", &fallback))
			if _, err := CaptureRouteAuthorityCatalog(); err != nil {
				t.Fatal(err)
			}
			guard := &temporaryTestAdmission{}
			guard.live.Store(true)
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				if !guard.live.Load() {
					return RouteResolutionSelection{}
				}
				return persistentTestSelection(r, guard)
			})
			m := &C.Metadata{NetWork: C.TCP, Host: "catalog-dial.example", DstPort: 443, DstIP: netip.MustParseAddr("183.2.172.177"), DNSMode: C.DNSMapping}
			selected, _, err := resolveMetadata(m)
			if err != nil || selected != f.secondary || m.RouteSelectionKind != "persistent" || m.RoutePersistentAdmission == nil || m.RouteTemporaryAdmission != nil {
				t.Fatalf("actual resolution failed: %v %+v", err, m)
			}
			if revoke {
				guard.live.Store(false)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			pure := m.Pure()
			selected, err = retainRouteCatalogLocalOriginal(ctx, pure, selected)
			if err != nil {
				t.Fatal(err)
			}
			var events []RouteAttemptObservation
			var mu sync.Mutex
			if err := SetRouteAttemptObserver(func(e RouteAttemptObservation) { mu.Lock(); defer mu.Unlock(); events = append(events, e) }); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(ClearRouteAttemptObserver)
			conn, _, _, err := dialTCPRoutePlan(ctx, selected, pure, func(C.Proxy, error) {})
			if err != nil || conn == nil {
				t.Fatal("dial failed", err)
			}
			_ = conn.Close()
			mu.Lock()
			defer mu.Unlock()
			if len(events) != 3 {
				t.Fatalf("missing real dial stages: %d", len(events))
			}
			for _, e := range events {
				if !revoke && (e.RouteSelectionKind != "persistent" || e.PersistentRecordID != pure.RoutePersistentRecordID || e.PersistentRecordRevision != 1 || e.PersistentRoutesEpoch != 1 || e.PersistentExecutionIdentitySHA256 != pure.RoutePlanIdentity || e.PlanIdentity != pure.RoutePlanIdentity || e.TemporaryRecordID != "" || e.TargetEpoch != 0 || e.TargetScopeEpoch != 0 || e.TemplateIdentitySHA256 != "") {
					t.Fatal("persistent dial lost exclusive execution identity")
				}
				if revoke && (e.PersistentRecordID != "" || e.PersistentRecordRevision != 0 || e.PersistentRoutesEpoch != 0 || e.PersistentExecutionIdentitySHA256 != "") {
					t.Fatal("original path falsely attributed to revoked repair")
				}
			}

			if fallback.Load() != 0 || revoke && (secondary.Load() != 0 || original.Load() != 1 || pure.RoutePersistentAdmission != nil) || !revoke && (secondary.Load() != 1 || original.Load() != 0) {
				t.Fatal("retired or unrelated route received an attempt")
			}
		})
	}
}

func TestPersistentSelectionRejectsMixedAndMissingCapabilities(t *testing.T) {
	guard := &temporaryTestAdmission{}
	guard.live.Store(true)
	s := persistentTestSelection(RouteResolution{}, guard)
	if !validTemporaryRouteSelection(s) {
		t.Fatal("valid exclusive selection rejected")
	}
	for _, change := range []func(*RouteResolutionSelection){func(v *RouteResolutionSelection) { v.TemporaryAdmission = guard }, func(v *RouteResolutionSelection) { v.PersistentAdmission = nil }, func(v *RouteResolutionSelection) { v.TargetEpoch = 1 }, func(v *RouteResolutionSelection) { v.SecondaryAdapter = "FALLBACK" }, func(v *RouteResolutionSelection) { v.PersistentRoutesEpoch = 0 }} {
		copy := s
		change(&copy)
		if validTemporaryRouteSelection(copy) {
			t.Fatal("malformed persistent capability accepted")
		}
	}
	m := &C.Metadata{RouteSelectionKind: "persistent", RoutePersistentAdmission: guard}
	guard.panicOnUse = true
	if targetRouteAdmissionAllows(m, "SECONDARY") {
		t.Fatal("panicking admission granted a dial")
	}
}
