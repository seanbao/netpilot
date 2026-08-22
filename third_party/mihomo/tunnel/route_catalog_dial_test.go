package tunnel

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
)

type catalogDialTestProxy struct {
	*routeResolutionTestProxy
	dial func(context.Context, *C.Metadata) (C.Conn, error)
}

func (p *catalogDialTestProxy) DialContext(ctx context.Context, metadata *C.Metadata) (C.Conn, error) {
	return p.dial(ctx, metadata)
}

type catalogDialTestMember struct{ proxy C.Proxy }
type catalogDialTestGroup struct {
	*routeResolutionTestProxy
	member     atomic.Pointer[catalogDialTestMember]
	disableUDP atomic.Bool
}

func (g *catalogDialTestGroup) set(proxy C.Proxy) {
	g.member.Store(&catalogDialTestMember{proxy: proxy})
}
func (g *catalogDialTestGroup) Unwrap(*C.Metadata, bool) C.Proxy { return g.member.Load().proxy }
func (g *catalogDialTestGroup) DialContext(ctx context.Context, metadata *C.Metadata) (C.Conn, error) {
	return g.Unwrap(metadata, true).DialContext(ctx, metadata)
}
func (g *catalogDialTestGroup) SupportUDP() bool { return !g.disableUDP.Load() }

type catalogDialTestFixture struct {
	metadata                      *C.Metadata
	primary                       C.Proxy
	original, secondary, fallback *catalogDialTestGroup
	reject                        C.Proxy
}

func catalogDialFixture(t *testing.T, deadline time.Time, enforce bool, primaryDial, secondaryDial, fallbackDial func(context.Context, *C.Metadata) (C.Conn, error)) catalogDialTestFixture {
	t.Helper()
	preserveAuthorityConfig(t)
	makeGroup := func(name string, dial func(context.Context, *C.Metadata) (C.Conn, error)) *catalogDialTestGroup {
		leaf := &catalogDialTestProxy{routeResolutionTestProxy: &routeResolutionTestProxy{name: name + "-leaf", adapterType: C.Direct}, dial: dial}
		group := &catalogDialTestGroup{routeResolutionTestProxy: &routeResolutionTestProxy{name: name, adapterType: C.Selector}}
		group.set(leaf)
		return group
	}
	original, secondary, fallback := makeGroup("ORIGINAL", primaryDial), makeGroup("SECONDARY", secondaryDial), makeGroup("FALLBACK", fallbackDial)
	reject := &routeResolutionTestProxy{name: "REJECT", adapterType: C.Reject}
	UpdateProxies(map[string]C.Proxy{"ORIGINAL": original, "SECONDARY": secondary, "FALLBACK": fallback, "REJECT": reject}, nil)
	UpdateRules([]C.Rule{RC.NewDomain("catalog-dial.example", "ORIGINAL"), RC.NewMatch("REJECT")}, nil, nil)
	SetRouteResolutionSelector(func(resolution RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{Adapter: "ORIGINAL", SecondaryAdapter: "SECONDARY", FallbackAdapters: []string{"FALLBACK"},
			Enforce: enforce, HedgeDelayMS: 200, ValidUntilUnixMS: deadline.UnixMilli(), SnapshotGeneration: 1,
			PlanIdentitySHA256: "sha256:" + strings.Repeat("a", 64), CatalogIdentitySHA256: "sha256:" + strings.Repeat("b", 64), TemplateIdentitySHA256: "sha256:" + strings.Repeat("c", 64),
			RuleSpace: resolution.RuleSpace, RuleIndex: resolution.RuleIndex, RuleIndexKnown: true, NativeEpoch: resolution.AuthoritySource.NativeEpoch,
			RuleRevision: resolution.AuthoritySource.RuleRevision, ProxyRevision: resolution.AuthoritySource.ProxyRevision}
	})
	metadata := &C.Metadata{NetWork: C.TCP, Host: "catalog-dial.example", DstPort: 443}
	primary, _, err := resolveMetadata(metadata)
	if err != nil || primary != original || metadata.RouteCatalogIdentitySHA256 == "" || metadata.RoutePlanEnforced != enforce {
		t.Fatalf("actual match/final apply fixture invalid: %v %+v", err, metadata)
	}
	return catalogDialTestFixture{metadata: metadata, primary: primary, original: original, secondary: secondary, fallback: fallback, reject: reject}
}

func TestCatalogDialRechecksBeforeDelayedSecondaryAndCancelsExistingSetup(t *testing.T) {
	for _, change := range []string{"source", "overlay_source", "original_reject", "candidate_reject", "expiry"} {
		t.Run(change, func(t *testing.T) {
			entered, cancelled := make(chan struct{}), make(chan struct{})
			var secondaryCalls, fallbackCalls, secondaryObservations atomic.Int32
			deadline := time.Now().Add(time.Minute)
			if change == "expiry" {
				deadline = time.Now().Add(150 * time.Millisecond)
			}
			fixture := catalogDialFixture(t, deadline, true, func(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
				close(entered)
				<-ctx.Done()
				close(cancelled)
				return nil, ctx.Err()
			}, successfulRouteDial("SECONDARY", &secondaryCalls), successfulRouteDial("FALLBACK", &fallbackCalls))
			if change == "overlay_source" {
				fixture.metadata.RouteCatalogIdentitySHA256, fixture.metadata.RouteTemplateIdentitySHA256 = "", ""
				fixture.metadata.RoutePlanSourceBound = true
			}
			if err := SetRouteAttemptObserver(func(event RouteAttemptObservation) {
				if event.CandidateAdapter == "SECONDARY" {
					secondaryObservations.Add(1)
				}
			}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(ClearRouteAttemptObserver)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				conn, _, _, err := dialTCPRoutePlan(ctx, fixture.primary, fixture.metadata, func(C.Proxy, error) {})
				if conn != nil {
					_ = conn.Close()
				}
				done <- err
			}()
			<-entered
			switch change {
			case "source", "overlay_source":
				UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
			case "original_reject":
				fixture.original.set(fixture.reject)
			case "candidate_reject":
				fixture.secondary.set(fixture.reject)
			}
			if err := <-done; !errors.Is(err, errRouteCatalogDialRevoked) {
				t.Fatalf("revocation error = %v", err)
			}
			select {
			case <-cancelled:
			case <-time.After(time.Second):
				t.Fatal("existing setup did not receive cancellation")
			}
			if secondaryCalls.Load() != 0 || fallbackCalls.Load() != 0 || secondaryObservations.Load() != 0 || len(fixture.metadata.RoutePlanFailedAdapters) != 0 {
				t.Fatalf("revoked candidate dial or false evidence: secondary=%d fallback=%d observed=%d failed=%v", secondaryCalls.Load(), fallbackCalls.Load(), secondaryObservations.Load(), fixture.metadata.RoutePlanFailedAdapters)
			}
		})
	}
}

func TestCatalogDialRechecksBeforeSequentialFallback(t *testing.T) {
	for _, change := range []string{"source", "original_reject", "candidate_reject", "expiry"} {
		t.Run(change, func(t *testing.T) {
			entered, release := make(chan struct{}), make(chan struct{})
			var fallbackCalls atomic.Int32
			deadline := time.Now().Add(time.Minute)
			if change == "expiry" {
				deadline = time.Now().Add(120 * time.Millisecond)
			}
			fixture := catalogDialFixture(t, deadline, true,
				func(context.Context, *C.Metadata) (C.Conn, error) { return nil, syscall.ECONNREFUSED },
				func(context.Context, *C.Metadata) (C.Conn, error) {
					close(entered)
					<-release
					return nil, syscall.ECONNREFUSED
				},
				successfulRouteDial("FALLBACK", &fallbackCalls))
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				conn, _, _, err := dialTCPRoutePlan(ctx, fixture.primary, fixture.metadata, func(C.Proxy, error) {})
				if conn != nil {
					_ = conn.Close()
				}
				done <- err
			}()
			<-entered
			switch change {
			case "source":
				UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
			case "original_reject":
				fixture.original.set(fixture.reject)
			case "candidate_reject":
				fixture.fallback.set(fixture.reject)
			case "expiry":
				<-time.After(time.Until(deadline) + time.Millisecond)
			}
			close(release)
			if err := <-done; !errors.Is(err, errRouteCatalogDialRevoked) {
				t.Fatalf("revocation error = %v", err)
			}
			if fallbackCalls.Load() != 0 {
				t.Fatal("sequential fallback used revoked authority")
			}
			for _, name := range fixture.metadata.RoutePlanFailedAdapters {
				if name == "FALLBACK" {
					t.Fatal("unattempted fallback became network failure evidence")
				}
			}
		})
	}
}

func TestCatalogDialInitialAndRetryAdmissionNeverCreateUnattemptedEvidence(t *testing.T) {
	for _, change := range []string{"before_first", "before_retry"} {
		t.Run(change, func(t *testing.T) {
			var calls, observations atomic.Int32
			fixture := catalogDialFixture(t, time.Now().Add(time.Minute), true, func(context.Context, *C.Metadata) (C.Conn, error) {
				calls.Add(1)
				UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
				return nil, syscall.ECONNREFUSED
			}, successfulRouteDial("SECONDARY", nil), successfulRouteDial("FALLBACK", nil))
			fixture.metadata.RoutePlanSecondaryAdapter = ""
			if err := SetRouteAttemptObserver(func(RouteAttemptObservation) { observations.Add(1) }); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(ClearRouteAttemptObserver)
			if change == "before_first" {
				UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			conn, _, _, err := dialTCPRoutePlan(ctx, fixture.primary, fixture.metadata, func(C.Proxy, error) {})
			if conn != nil {
				_ = conn.Close()
				t.Fatal("revoked authority returned a connection")
			}
			if !errors.Is(err, errRouteCatalogDialRevoked) {
				t.Fatalf("admission error = %v", err)
			}
			if change == "before_first" && (calls.Load() != 0 || observations.Load() != 0) {
				t.Fatal("rejected first attempt performed work")
			}
			if change == "before_retry" && (calls.Load() != 1 || observations.Load() != 3) {
				t.Fatalf("retry invented an attempt: calls=%d events=%d", calls.Load(), observations.Load())
			}
		})
	}
}

func TestCatalogDialObserveOnlyPreservesOriginalAfterCatalogRevocation(t *testing.T) {
	var originalCalls, secondaryCalls atomic.Int32
	fixture := catalogDialFixture(t, time.Now().Add(time.Minute), false, successfulRouteDial("ORIGINAL", &originalCalls),
		successfulRouteDial("SECONDARY", &secondaryCalls), successfulRouteDial("FALLBACK", nil))
	UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
	fixture.metadata.RoutePlanValidUntilUnixMS = time.Now().Add(-time.Second).UnixMilli()
	conn, _, winner, err := dialTCPRoutePlan(context.Background(), fixture.primary, fixture.metadata, func(C.Proxy, error) {})
	if err != nil || conn == nil {
		t.Fatalf("observe-only imposed catalog execution gates: %v", err)
	}
	defer conn.Close()
	if winner != fixture.original || originalCalls.Load() != 1 || secondaryCalls.Load() != 0 {
		t.Fatal("observe-only altered the captured native original")
	}
}

func TestCatalogDialRevocationClosesLateConnectionFromUncooperativeSetup(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	late := make(chan *routeDialTestConn, 1)
	var secondaryCalls atomic.Int32
	fixture := catalogDialFixture(t, time.Now().Add(time.Minute), true, func(context.Context, *C.Metadata) (C.Conn, error) {
		close(entered)
		<-release
		conn := newRouteDialTestConn("ORIGINAL")
		late <- conn
		return conn, nil
	}, successfulRouteDial("SECONDARY", &secondaryCalls), successfulRouteDial("FALLBACK", nil))
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		conn, _, _, err := dialTCPRoutePlan(ctx, fixture.primary, fixture.metadata, func(C.Proxy, error) {})
		if conn != nil {
			_ = conn.Close()
		}
		done <- err
	}()
	<-entered
	UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
	err := <-done
	close(release)
	conn := <-late
	deadline := time.Now().Add(time.Second)
	for !conn.closed.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !errors.Is(err, errRouteCatalogDialRevoked) || secondaryCalls.Load() != 0 || !conn.closed.Load() {
		t.Fatalf("revoked setup did not drain: err=%v secondary=%d closed=%v", err, secondaryCalls.Load(), conn.closed.Load())
	}
}

func TestCatalogFinalApplyKeepsHealthyUDPGroupWithoutHedge(t *testing.T) {
	fixture := catalogDialFixture(t, time.Now().Add(time.Minute), true, successfulRouteDial("ORIGINAL", nil),
		successfulRouteDial("SECONDARY", nil), successfulRouteDial("FALLBACK", nil))
	metadata := &C.Metadata{NetWork: C.UDP, Host: "catalog-dial.example", DstPort: 443}
	primary, _, err := resolveMetadata(metadata)
	if err != nil || primary != fixture.original || !metadata.RoutePlanEnforced || metadata.RouteCatalogIdentitySHA256 == "" ||
		metadata.RoutePlanSecondaryAdapter != "" || metadata.RoutePlanHedgeDelayMS != 0 || len(metadata.RoutePlanFallbackAdapters) != 0 {
		t.Fatalf("healthy catalog UDP group changed semantics: %v %+v", err, metadata)
	}
}

func TestCatalogDialSourceBoundOverlayCannotBorrowLegacyBypass(t *testing.T) {
	var calls atomic.Int32
	fixture := catalogDialFixture(t, time.Now().Add(time.Minute), true, successfulRouteDial("ORIGINAL", &calls),
		successfulRouteDial("SECONDARY", nil), successfulRouteDial("FALLBACK", nil))
	// Selected overlays carry their independently issued legacy plan identity
	// plus an execution source marker, never an ordinary cold template identity.
	fixture.metadata.RouteCatalogIdentitySHA256, fixture.metadata.RouteTemplateIdentitySHA256 = "", ""
	fixture.metadata.RoutePlanSourceBound = true
	fixture.metadata.RoutePlanSecondaryAdapter = ""
	UpdateRules([]C.Rule{RC.NewMatch("REJECT")}, nil, nil)
	conn, _, _, err := dialTCPRoutePlan(context.Background(), fixture.primary, fixture.metadata, func(C.Proxy, error) {})
	if conn != nil {
		_ = conn.Close()
	}
	if !errors.Is(err, errRouteCatalogDialRevoked) || calls.Load() != 0 {
		t.Fatalf("source-bound overlay bypassed catalog execution guard: %v calls=%d", err, calls.Load())
	}
}

func TestCatalogPacketSetupRechecksCurrentUDPGroupCapability(t *testing.T) {
	fixture := catalogDialFixture(t, time.Now().Add(time.Minute), true, successfulRouteDial("ORIGINAL", nil),
		successfulRouteDial("SECONDARY", nil), successfulRouteDial("FALLBACK", nil))
	metadata := fixture.metadata.Clone()
	metadata.NetWork = C.UDP
	if err := admitRouteCatalogDial(context.Background(), metadata, fixture.secondary); err != nil {
		t.Fatalf("healthy UDP candidate rejected: %v", err)
	}
	fixture.secondary.disableUDP.Store(true)
	if err := admitRouteCatalogDial(context.Background(), metadata, fixture.secondary); !errors.Is(err, errRouteCatalogDialRevoked) {
		t.Fatalf("current UDP capability was not rechecked: %v", err)
	}
}
