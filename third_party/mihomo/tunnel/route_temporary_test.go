package tunnel

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
)

type temporaryTestAdmission struct {
	live       atomic.Bool
	panicOnUse bool
}

func (g *catalogDialTestGroup) Adapter() C.ProxyAdapter { return g }

func (g *temporaryTestAdmission) Allows(m *C.Metadata, candidate string) bool {
	if g.panicOnUse {
		panic("test admission failure")
	}
	return g.live.Load() && candidate == "SECONDARY" && !routeCatalogDialLocalDestination(m)
}

func temporaryDialFixture(t *testing.T, original, secondary, fallback func(context.Context, *C.Metadata) (C.Conn, error)) (catalogDialTestFixture, *temporaryTestAdmission) {
	t.Helper()
	f := catalogDialFixture(t, time.Now().Add(time.Minute), true, original, secondary, fallback)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	g := &temporaryTestAdmission{}
	g.live.Store(true)
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		return temporaryTestSelection(r, g)
	})
	m := &C.Metadata{NetWork: C.TCP, Host: "catalog-dial.example", DstPort: 443, DstIP: netip.MustParseAddr("183.2.172.177"), DNSMode: C.DNSMapping}
	selected, _, err := resolveMetadata(m)
	if err != nil || selected != f.secondary || m.RouteSelectionKind != "temporary" || m.RoutePlanSecondaryAdapter != "" || m.RouteTargetEpoch != 0 || m.RouteTemplateIdentitySHA256 != "" {
		t.Fatalf("temporary actual rule resolution failed: %v %+v", err, m)
	}
	f.metadata, f.primary = m, selected
	return f, g
}

func temporaryTestSelection(r RouteResolution, guard C.TemporaryRouteAdmission) RouteResolutionSelection {
	return RouteResolutionSelection{Adapter: "SECONDARY", Enforce: true, ValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli(),
		SnapshotGeneration: 2, PlanIdentitySHA256: "sha256:" + strings.Repeat("a", 64), CatalogIdentitySHA256: "sha256:" + strings.Repeat("b", 64),
		RuleSpace: r.RuleSpace, RuleIndex: r.RuleIndex, RuleIndexKnown: r.RuleIndexKnown, NativeEpoch: r.AuthoritySource.NativeEpoch,
		RuleRevision: r.AuthoritySource.RuleRevision, ProxyRevision: r.AuthoritySource.ProxyRevision, SelectionKind: "temporary",
		TemporaryRecordID: "ttr1:" + strings.Repeat("c", 32), TemporaryRecordRevision: 1, TemporaryRoutesEpoch: 1,
		TemporaryExecutionSHA256: "sha256:" + strings.Repeat("a", 64), TemporaryAdmission: guard}
}

func TestTemporaryRevokedBeforeFirstDialUsesCurrentChoice(t *testing.T) {
	for _, mode := range []string{"current_auto", "ordinary_yaml", "late_local", "source_changed"} {
		t.Run(mode, func(t *testing.T) {
			var original, secondary, fallback atomic.Int32
			f, guard := temporaryDialFixture(t, successfulRouteDial("ORIGINAL", &original), successfulRouteDial("SECONDARY", &secondary), successfulRouteDial("FALLBACK", &fallback))
			guard.live.Store(false)
			var rematches int
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				rematches++
				if r.Host != "catalog-dial.example" || r.OriginalAdapter != "ORIGINAL" {
					t.Fatal("Pure lost captured actual match")
				}
				if mode != "current_auto" {
					return RouteResolutionSelection{}
				}
				s := temporaryTestSelection(r, nil)
				s.Adapter, s.SelectionKind, s.TemporaryRecordID, s.TemporaryExecutionSHA256 = "FALLBACK", "", "", ""
				s.TemporaryRecordRevision, s.TemporaryRoutesEpoch = 0, 0
				s.TemplateIdentitySHA256 = "sha256:" + strings.Repeat("d", 64)
				return s
			})
			if mode == "late_local" {
				f.metadata.DstIP = netip.MustParseAddr("127.0.0.1")
			}
			if mode == "source_changed" {
				UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
			}
			m := f.metadata.Pure()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			selected, err := retainRouteCatalogLocalOriginal(ctx, m, f.primary)
			if mode == "source_changed" {
				if !errors.Is(err, errRouteCatalogDialRevoked) || rematches != 0 {
					t.Fatal("stale actual rule acquired fresh authority")
				}
				return
			}
			if err != nil || rematches != 1 || m.RouteSelectionKind != "" || m.RouteTemporaryAdmission != nil {
				t.Fatalf("retired temporary choice not cleared: %v %+v", err, m)
			}
			conn, _, _, err := dialTCPRoutePlan(ctx, selected, m, func(C.Proxy, error) {})
			if err != nil || conn == nil {
				t.Fatalf("current route unavailable: %v", err)
			}
			_ = conn.Close()
			if secondary.Load() != 0 || mode == "current_auto" && (fallback.Load() != 1 || original.Load() != 0) || mode != "current_auto" && (original.Load() != 1 || fallback.Load() != 0) {
				t.Fatalf("wrong actual adapter calls: original=%d temporary=%d current=%d", original.Load(), secondary.Load(), fallback.Load())
			}
		})
	}
}

func TestTemporaryRevokeInsideRetryStopsFurtherDialAndLearningIdentity(t *testing.T) {
	var original, secondary, fallback atomic.Int32
	var guard *temporaryTestAdmission
	f, g := temporaryDialFixture(t, successfulRouteDial("ORIGINAL", &original), func(context.Context, *C.Metadata) (C.Conn, error) {
		secondary.Add(1)
		guard.live.Store(false)
		return nil, syscall.ECONNREFUSED
	}, successfulRouteDial("FALLBACK", &fallback))
	guard = g
	var observed []RouteAttemptObservation
	if err := SetRouteAttemptObserver(func(e RouteAttemptObservation) { observed = append(observed, e) }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ClearRouteAttemptObserver)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, _, _, err := dialTCPRoutePlan(ctx, f.primary, f.metadata.Pure(), func(C.Proxy, error) {})
	if !errors.Is(err, errRouteCatalogDialRevoked) || secondary.Load() != 1 || original.Load() != 0 || fallback.Load() != 0 {
		t.Fatalf("revoked retry escaped guard: %v", err)
	}
	if len(observed) != 3 {
		t.Fatalf("expected one real attempt, got %d stages", len(observed))
	}
	for _, e := range observed {
		if e.RouteSelectionKind != "temporary" || e.TemporaryRecordID != f.metadata.RouteTemporaryRecordID || e.TemporaryExecutionIdentitySHA256 != f.metadata.RoutePlanIdentity || e.TemporaryRecordRevision != 1 || e.TemporaryRoutesEpoch != 1 || e.TargetEpoch != 0 || e.TargetScopeEpoch != 0 || e.TemplateIdentitySHA256 != "" {
			t.Fatal("temporary dial emitted automatic learning identity")
		}
	}
}

func TestTemporaryAdmissionFailureAndUDPControlCannotDial(t *testing.T) {
	var calls atomic.Int32
	f, guard := temporaryDialFixture(t, successfulRouteDial("ORIGINAL", &calls), successfulRouteDial("SECONDARY", &calls), successfulRouteDial("FALLBACK", &calls))
	guard.panicOnUse = true
	if err := admitRouteCatalogDial(context.Background(), f.metadata, f.primary); !errors.Is(err, errRouteCatalogDialRevoked) {
		t.Fatal("panic granted a dial")
	}
	guard.panicOnUse = false
	f.metadata.NetWork = C.UDP
	f.secondary.disableUDP.Store(true)
	if err := admitRouteCatalogDial(context.Background(), f.metadata, f.primary); !errors.Is(err, errRouteCatalogDialRevoked) {
		t.Fatal("unsupported UDP granted a dial")
	}
	f.secondary.disableUDP.Store(false)
	f.original.set(f.reject)
	if err := admitRouteCatalogDial(context.Background(), f.metadata, f.primary); !errors.Is(err, errRouteCatalogDialRevoked) {
		t.Fatal("actual reject route granted a dial")
	}
	if calls.Load() != 0 {
		t.Fatal("rejected admission performed network work")
	}
}
