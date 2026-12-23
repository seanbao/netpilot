package tunnel_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	G "github.com/metacubex/mihomo/adapter/outboundgroup"
	D "github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	R "github.com/metacubex/mihomo/rules"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

type scopedTestPermit struct {
	facts        RouteScopedPermitFacts
	live         atomic.Bool
	panicCurrent atomic.Bool
	observer     func(*RouteScopedTCPOutcome)
}

func (p *scopedTestPermit) ObserveRouteScopedTCPOutcome(o *RouteScopedTCPOutcome) {
	if p.observer != nil {
		p.observer(o)
	}
}

type scopedDirectTestResolver struct {
	resolver.Resolver
	address  netip.Addr
	calls    atomic.Int32
	onLookup func()
}

func (r *scopedDirectTestResolver) Invalid() bool { return true }
func (r *scopedDirectTestResolver) LookupIP(context.Context, string) ([]netip.Addr, error) {
	r.calls.Add(1)
	if r.onLookup != nil {
		r.onLookup()
	}
	return []netip.Addr{r.address}, nil
}
func (r *scopedDirectTestResolver) LookupIPv4(ctx context.Context, host string) ([]netip.Addr, error) {
	return r.LookupIP(ctx, host)
}
func (r *scopedDirectTestResolver) LookupIPv6(ctx context.Context, host string) ([]netip.Addr, error) {
	return r.LookupIP(ctx, host)
}

func TestScopedExecutionDirectLateDNSDeclinesBeforePrivateSocketAndOrdinaryPreserved(t *testing.T) {
	scopedTestConfig(t)
	oldResolver, oldConcurrent := resolver.DirectHostResolver, D.GetTcpConcurrent()
	t.Cleanup(func() { resolver.DirectHostResolver = oldResolver; D.SetTcpConcurrent(oldConcurrent) })
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	hits := &atomic.Int32{}
	accepted := make(chan struct{})
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		hits.Add(1)
		close(accepted)
	}()
	late := &scopedDirectTestResolver{address: netip.MustParseAddr("127.0.0.1")}
	resolver.DirectHostResolver = late
	direct := adapter.NewProxy(outbound.NewDirect())
	baseline := nativeInspectionLeaf(t, "baseline", "")
	_, rootProxy := nativeInspectionSelector(t, "root", "baseline", direct, []C.Proxy{baseline, direct})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "root")
	member := nativeInspectionNamed(t, rows, "DIRECT")
	e, permit := scopedTestPrepare(t, c, root, member.ObjectID, C.TCP)
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{ScopedExecution: e.Select(r)}
	})
	denials := func() [2]int64 {
		counts := map[string]int64{}
		AppendSelectionReviewCounts(counts)
		return [2]int64{counts["tcpDirectLoopbackBlocked"], counts["tcpDirectOtherAddressBlocked"]}
	}
	for _, check := range []struct {
		ip       string
		parallel bool
		blocked  int
	}{
		{"127.0.0.1", false, 0}, {"127.0.0.1", true, 0},
		{"0.0.0.0", false, 1}, {"0.0.0.0", true, 1},
	} {
		late.address = netip.MustParseAddr(check.ip)
		D.SetTcpConcurrent(check.parallel)
		before := denials()
		m := scopedTestMetadata(C.TCP)
		m.DstPort = uint16(ln.Addr().(*net.TCPAddr).Port)
		selected, err := ScopedExecutionTestResolve(m)
		if err != nil || selected == rootProxy {
			t.Fatal("DIRECT authorized branch not selected", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		conn, err := ScopedExecutionTestTCP(ctx, selected, m)
		cancel()
		if conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) || hits.Load() != 0 || m.DstIP != netip.MustParseAddr("192.0.2.90") {
			t.Fatal("late private DNS bypassed actualIP guard", err, hits.Load(), m.DstIP)
		}
		after := denials()
		if after[check.blocked] <= before[check.blocked] || after[1-check.blocked] != before[1-check.blocked] {
			t.Fatal("direct DNS guard category", check, before, after)
		}
	}
	counts := denials()
	if late.calls.Load() == 0 {
		t.Fatal("fixture never performed actual Direct DNS")
	}
	late.address = netip.MustParseAddr("192.0.2.91")
	late.onLookup = func() { permit.live.Store(false) }
	m := scopedTestMetadata(C.TCP)
	m.DstPort = uint16(ln.Addr().(*net.TCPAddr).Port)
	selected, err := ScopedExecutionTestResolve(m)
	if err != nil || selected == rootProxy {
		t.Fatal("revocation fixture could not select", err)
	}
	conn, err := ScopedExecutionTestTCP(context.Background(), selected, m)
	if conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) || hits.Load() != 0 {
		t.Fatal("lease withdrawn during DNS allocated actual socket", err)
	}
	permit.live.Store(true)
	late.address = netip.MustParseAddr("127.0.0.1")
	late.onLookup = nil
	ordinary := &C.Metadata{NetWork: C.TCP, Type: C.INNER, Host: "learning.example", DstPort: uint16(ln.Addr().(*net.TCPAddr).Port)}
	conn, err = direct.DialContext(context.Background(), ordinary)
	if err != nil {
		t.Fatal("ordinary native Direct DNS changed", err)
	}
	defer conn.Close()
	select {
	case <-accepted:
	case <-time.After(time.Second):
		t.Fatal("ordinary Direct was blanket blocked")
	}
	if hits.Load() != 1 {
		t.Fatal("scoped rejection reached local listener", hits.Load())
	}
	if denials() != counts {
		t.Fatal("authority retirement or ordinary direct was counted as an address rejection")
	}
}

func TestScopedExecutionUDPDeclinedAndNativeOriginalSocketPreserved(t *testing.T) {
	scopedTestConfig(t)
	port, hits, closed := scopedTestSocksPeer(t, nil)
	direct := adapter.NewProxy(outbound.NewDirect())
	leaf := scopedTestSocketLeaf(t, "native-original", port)
	_, rootProxy := nativeInspectionSelector(t, "root", "native-original", direct, []C.Proxy{leaf, direct})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "root")
	p := &scopedTestPermit{facts: scopedTestFacts(c, root)}
	p.live.Store(true)
	if e, err := PrepareRouteScopedExecution(context.Background(), p, c, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: root.EffectiveMembers[0], Network: C.UDP, AddressFamily: "any"}); e != nil || !errors.Is(err, ErrRouteNativeBranchUnsupported) || hits.Load() != 0 {
		t.Fatal("scoped UDP issued despite unsupported association-use fence", err)
	}
	m := scopedTestMetadata(C.UDP)
	selected, err := ScopedExecutionTestResolve(m)
	if err != nil || selected != rootProxy || m.RouteScopedExecution != nil {
		t.Fatal("ordinary UDP native selection changed", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	conn, err := ScopedExecutionTestUDP(ctx, selected, m)
	if err != nil || conn == nil {
		t.Fatal("ordinary original UDP allocation changed", err)
	}
	_ = conn.Close()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("ordinary UDP socket did not close")
	}
	if hits.Load() != 1 {
		t.Fatal("ordinary UDP original protocol path not used exactly once")
	}
}

func TestScopedExecutionDirectTFOPreflightDeclines(t *testing.T) {
	scopedTestConfig(t)
	direct := adapter.NewProxy(outbound.NewDirectWithOption(outbound.DirectOption{BasicOption: outbound.BasicOption{TFO: true}, Name: "tfo-direct"}))
	baseline := nativeInspectionLeaf(t, "baseline", "")
	_, rootProxy := nativeInspectionSelector(t, "root", "baseline", direct, []C.Proxy{baseline, direct})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "root")
	member := nativeInspectionNamed(t, rows, "tfo-direct")
	p := &scopedTestPermit{facts: scopedTestFacts(c, root)}
	p.live.Store(true)
	if e, err := PrepareRouteScopedExecution(context.Background(), p, c, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: member.ObjectID, Network: C.TCP, AddressFamily: "any"}); e != nil || !errors.Is(err, ErrRouteNativeBranchUnsupported) {
		t.Fatal("scoped Direct TFO deferred-socket capability issued", err)
	}
}

func (p *scopedTestPermit) Facts() RouteScopedPermitFacts { return p.facts }
func (p *scopedTestPermit) Current() bool {
	if p.panicCurrent.Load() {
		panic("trusted consumer panic")
	}
	return p.live.Load()
}

type scopedBindingContextTicket struct {
	mu           sync.Mutex
	live         atomic.Bool
	contextCalls atomic.Int32
}

func (p *scopedBindingContextTicket) Current() bool {
	if !p.mu.TryLock() {
		return false
	}
	defer p.mu.Unlock()
	return p.live.Load()
}
func (p *scopedBindingContextTicket) CurrentWithContextFor(ctx context.Context, original interface{ Current() bool }) bool {
	if original != p {
		return original.Current()
	}
	p.contextCalls.Add(1)
	for {
		if ctx.Err() != nil || !p.live.Load() {
			return false
		}
		if p.mu.TryLock() {
			p.mu.Unlock()
			return p.live.Load() && ctx.Err() == nil
		}
		timer := time.NewTimer(100 * time.Microsecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return false
		case <-timer.C:
		}
	}
}

func TestScopedTicketBindBorrowsOccurrenceBudgetAndNotSelectorChildLifetime(t *testing.T) {
	for _, mode := range []string{"released", "persistent_busy", "revoked", "cancelled", "shared_deadline"} {
		t.Run(mode, func(t *testing.T) {
			scopedTestConfig(t)
			direct := adapter.NewProxy(outbound.NewDirect())
			leaf := nativeInspectionLeaf(t, "baseline", "")
			_, rootProxy := nativeInspectionSelector(t, "root", "baseline", direct, []C.Proxy{leaf, direct})
			UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
			capture, rows := nativeBindingCapture(t)
			root := nativeInspectionNamed(t, rows, "root")
			member := nativeInspectionNamed(t, rows, "DIRECT")
			execution, _ := scopedTestPrepare(t, capture, root, member.ObjectID, C.TCP)
			ticket := &scopedBindingContextTicket{}
			ticket.live.Store(true)
			bound := false
			var released <-chan struct{}
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				owner := r.ScopedValidationContext()
				child, cancelChild := context.WithCancel(owner)
				selection := execution.SelectContext(child, r)
				cancelChild() // A normal selector child must not become the ticket lifetime.
				if selection == nil {
					t.Fatal("genuine native occurrence did not qualify")
				}
				if mode == "shared_deadline" {
					deadline, _ := owner.Deadline()
					if wait := time.Until(deadline.Add(-5 * time.Millisecond)); wait > 0 {
						time.Sleep(wait)
					}
				}
				ticket.mu.Lock()
				if ticket.Current() {
					t.Fatal("old one-shot ticket did not decline actual mutex contention")
				}
				done := make(chan struct{})
				released = done
				ctx, cancel := context.WithCancel(owner)
				defer cancel()
				hold := 2 * time.Millisecond
				if mode == "persistent_busy" {
					hold = MaxRouteScopedValidationDuration + 15*time.Millisecond
				}
				if mode == "shared_deadline" {
					hold = 20 * time.Millisecond
				}
				time.AfterFunc(hold, func() {
					if mode == "revoked" {
						ticket.live.Store(false)
					}
					if mode == "cancelled" {
						cancel()
					}
					ticket.mu.Unlock()
					close(done)
				})
				bound = BindRouteScopedTCPSelectionTicket(ctx, selection, ticket)
				if bound {
					return RouteResolutionSelection{ScopedExecution: selection}
				}
				return RouteResolutionSelection{}
			})
			proxy, err := ScopedExecutionTestResolve(scopedTestMetadata(C.TCP))
			if released != nil {
				<-released
			}
			if err != nil || bound != (mode == "released") || (proxy != rootProxy) != bound || ticket.contextCalls.Load() == 0 {
				t.Fatal("ticket bind renewed deadline, lost original ownership or ignored withdrawal", mode, bound, err, ticket.contextCalls.Load())
			}
		})
	}
}

func scopedTestConfig(t *testing.T) {
	t.Helper()
	preserveNativeInspectionConfig(t)
	ScopedExecutionTestPreserveRules(t)
	ClearRouteResolutionSelector()
	ClearRouteResolutionObserver()
	t.Cleanup(func() {
		ClearRouteResolutionSelector()
		ClearRouteResolutionObserver()
	})
}
func scopedTestFacts(c *RouteNativeInspection, root RouteNativeObject) RouteScopedPermitFacts {
	hash := "sha256:" + strings.Repeat("a", 64)
	return RouteScopedPermitFacts{RecordID: "egr1:actual-test", RecordRevision: 1, RecordSHA256: hash, ScopeSHA256: hash, ConfigurationRevision: "config-test",
		OwnerEpoch: "owner-test", ArtifactSHA256: hash, Source: c.Source(), ScopeKind: "group", OriginalRootName: root.Name,
		OriginalRootRuntimeIdentity: root.RuntimeIdentity, OriginalRootSemanticSHA256: root.SemanticSHA256,
		WithinOriginalGroup: true, DirectToProxy: true, ProxyToDirect: true, ValidUntilUnixMS: time.Now().Add(25 * time.Second).UnixMilli()}
}
func scopedTestPrepare(t *testing.T, c *RouteNativeInspection, root RouteNativeObject, member string, network C.NetWork) (*RouteScopedExecution, *scopedTestPermit) {
	t.Helper()
	p := &scopedTestPermit{facts: scopedTestFacts(c, root)}
	p.live.Store(true)
	e, err := PrepareRouteScopedExecution(context.Background(), p, c, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: member, Network: network, AddressFamily: "any"})
	if err != nil {
		t.Fatal(err)
	}
	return e, p
}
func scopedTestMetadata(network C.NetWork) *C.Metadata {
	return &C.Metadata{NetWork: network, Type: C.INNER, Host: "learning.example", DstIP: netip.MustParseAddr("192.0.2.90"), DstPort: 443}
}

func TestScopedExecutionActualOccurrenceNestedManualAndNoGlobalLookup(t *testing.T) {
	scopedTestConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	a, z := nativeInspectionLeaf(t, "same-name", ""), nativeInspectionLeaf(t, "z", "")
	inner, innerProxy := nativeInspectionSelector(t, "inner", "z", direct, []C.Proxy{a, z})
	_, rootProxy := nativeInspectionSelector(t, "root", "DIRECT", direct, []C.Proxy{direct, innerProxy})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct, "same-name": nativeInspectionLeaf(t, "same-name", "")}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "root")
	innerRow := nativeInspectionNamed(t, rows, "inner")
	e, _ := scopedTestPrepare(t, c, root, innerRow.ObjectID, C.TCP)
	var retained RouteResolution
	var selected *RouteScopedSelection
	SetRouteResolutionObserver(func(r RouteResolution) {
		if e.Select(r) != nil {
			t.Fatal("observer forged scoped selection")
		}
	})
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		retained = r
		selected = e.Select(r)
		if selected == nil {
			t.Fatal("actual native occurrence declined")
		}
		rt, entry, branch := ScopedExecutionTestFacts(selected)
		if rt != rootProxy || entry != innerProxy || len(branch) != 2 || branch[0] != innerProxy || branch[1] != z {
			t.Fatal("manual subtree flattened or globally substituted")
		}
		encoded, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var literal RouteResolution
		if json.Unmarshal(encoded, &literal) != nil || e.Select(literal) != nil {
			t.Fatal("JSON forged native occurrence")
		}
		changed := r
		changed.RuleFingerprint = "forged"
		if e.Select(changed) != nil {
			t.Fatal("edited receipt reused occurrence")
		}
		return RouteResolutionSelection{ScopedExecution: selected}
	})
	m := scopedTestMetadata(C.TCP)
	p, err := ScopedExecutionTestResolve(m)
	if err != nil || p == rootProxy || m.RouteScopedExecution == nil || m.RoutePlanEnforced || m.RoutePlanApplied {
		t.Fatal("independent scoped lane not applied", err)
	}
	if e.Select(retained) != nil {
		t.Fatal("retained inactive occurrence minted selection")
	}
	if _, err := json.Marshal(selected); err == nil {
		t.Fatal("opaque selection serialized")
	}
	SetRouteResolutionSelector(func(RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{ScopedExecution: selected}
	})
	if replay, err := ScopedExecutionTestResolve(scopedTestMetadata(C.TCP)); err != nil || replay != rootProxy {
		t.Fatal("retained selection replayed on another occurrence", err)
	}
	inner.ForceSet("same-name")
	inner.ForceSet("z")
	if ScopedExecutionTestCurrent(e, context.Background()) {
		t.Fatal("nested manual ABA revived scoped execution")
	}
}

type scopedSelectCountingPermit struct {
	*scopedTestPermit
	currentCalls, factsCalls int
}

func (p *scopedSelectCountingPermit) Current() bool {
	p.currentCalls++
	return p.scopedTestPermit.Current()
}
func (p *scopedSelectCountingPermit) Facts() RouteScopedPermitFacts {
	p.factsCalls++
	return p.scopedTestPermit.Facts()
}

func TestScopedCandidateSelectDiagnosticKeepsOriginalOccurrenceAndCallCounts(t *testing.T) {
	for _, scenario := range []string{"accepted", "literal", "edited", "source", "rule", "target", "expired", "deadline", "permit_panic"} {
		t.Run(scenario, func(t *testing.T) {
			var originalCurrent, originalFacts int
			for _, observe := range []bool{false, true} {
				t.Run(strconv.FormatBool(observe), func(t *testing.T) {
					scopedTestConfig(t)
					direct := adapter.NewProxy(outbound.NewDirect())
					_, rootProxy := nativeInspectionSelector(t, "root", "DIRECT", direct, []C.Proxy{direct})
					UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct}, nil)
					UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
					catalog, err := CaptureRouteAuthorityCatalog()
					if err != nil {
						t.Fatal(err)
					}
					bindings, err := catalog.Page(0, 1)
					if err != nil || len(bindings) != 1 {
						t.Fatal("actual rule binding", err)
					}
					c, rows := nativeBindingCapture(t)
					root := nativeInspectionNamed(t, rows, "root")
					facts := scopedTestFacts(c, root)
					if scenario == "rule" || scenario == "target" {
						facts.ScopeKind, facts.RuleSpace, facts.RuleFingerprint, facts.OriginalAdapter = "rule", bindings[0].RuleSpace, bindings[0].RuleFingerprint, "root"
						facts.ScopeBindingOrdinal = bindings[0].BindingOrdinal
						if scenario == "rule" {
							facts.ScopeBindingOrdinal++
						}
						if scenario == "target" {
							facts.ScopeKind = "target"
							facts.Target = RouteScopedCanonicalTarget{Kind: "domain", Value: "other.example", Port: 443, Protocol: "tcp", Family: "any"}
						}
					}
					p := &scopedSelectCountingPermit{scopedTestPermit: &scopedTestPermit{facts: facts}}
					p.live.Store(true)
					e, err := PrepareRouteScopedExecution(context.Background(), p, c, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, Network: C.TCP, AddressFamily: "any"})
					if err != nil {
						t.Fatal(err)
					}
					p.currentCalls, p.factsCalls = 0, 0
					var events []RouteSelectionDiagnosticResult
					if observe {
						t.Cleanup(SetRouteSelectionDiagnosticObserver(func(row RouteSelectionDiagnosticResult) {
							if row.EventKind == "scoped_select_return" {
								events = append(events, row)
							}
						}))
					}
					var qualified bool
					SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
						ctx := context.Background()
						switch scenario {
						case "literal":
							encoded, _ := json.Marshal(r)
							var detached RouteResolution
							_ = json.Unmarshal(encoded, &detached)
							r = detached
						case "edited":
							r.RuleFingerprint = "edited"
						case "source":
							UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, nil)
						case "expired":
							p.facts.ValidUntilUnixMS = time.Now().Add(-time.Second).UnixMilli()
						case "deadline":
							var cancel context.CancelFunc
							ctx, cancel = context.WithDeadline(ctx, time.Unix(0, 0))
							defer cancel()
						case "permit_panic":
							p.panicCurrent.Store(true)
						}
						s := e.SelectContext(ctx, r)
						qualified = s != nil
						return RouteResolutionSelection{ScopedExecution: s}
					})
					_, err = ScopedExecutionTestResolve(scopedTestMetadata(C.TCP))
					if err != nil || qualified != (scenario == "accepted") {
						t.Fatal("original native qualification changed", err, qualified)
					}
					if !observe {
						originalCurrent, originalFacts = p.currentCalls, p.factsCalls
						return
					}
					if p.currentCalls != originalCurrent || p.factsCalls != originalFacts || len(events) != 1 {
						t.Fatal("diagnostics added validation calls", p.currentCalls, originalCurrent, p.factsCalls, originalFacts, len(events))
					}
					event := events[0]
					if !event.StageAcceptedKnown || event.StageAccepted != qualified || event.ReturnedConnection || event.AdapterInvokedKnown {
						t.Fatal("candidate observation claimed socket/business authority", event)
					}
					if (scenario == "literal" || scenario == "edited" || scenario == "source" || scenario == "expired" || scenario == "deadline") && event.GuardCurrentKnown {
						t.Fatal("unexecuted Current was fabricated", event)
					}
					if scenario == "accepted" && (!event.GuardCurrentKnown || !event.GuardCurrent || event.OutcomeStage != "select_qualified") {
						t.Fatal("original accepted guard was not retained", event)
					}
					if scenario == "permit_panic" && (event.StageAccepted || event.GuardPermitStage != "permit_panic") {
						t.Fatal("original Current panic was not contained", event)
					}
				})
			}
		})
	}
}

func TestScopedExecutionPermissionsBoundsAndTransientCurrent(t *testing.T) {
	scopedTestConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	leaf := nativeInspectionLeaf(t, "proxy", "")
	_, rootProxy := nativeInspectionSelector(t, "root", "DIRECT", direct, []C.Proxy{direct, leaf})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "root")
	member := nativeInspectionNamed(t, rows, "proxy")
	baseFacts := scopedTestFacts(c, root)
	for _, test := range []struct {
		name   string
		change func(*RouteScopedPermitFacts)
		member string
	}{
		{"within", func(f *RouteScopedPermitFacts) { f.WithinOriginalGroup = false }, member.ObjectID},
		{"direction", func(f *RouteScopedPermitFacts) { f.DirectToProxy = false }, member.ObjectID},
		{"uuid", func(f *RouteScopedPermitFacts) { f.OriginalRootRuntimeIdentity = "forged" }, member.ObjectID},
		{"semantic", func(f *RouteScopedPermitFacts) { f.OriginalRootSemanticSHA256 = "sha256:" + strings.Repeat("b", 64) }, member.ObjectID},
		{"deadline", func(f *RouteScopedPermitFacts) { f.ValidUntilUnixMS = time.Now().Add(time.Minute).UnixMilli() }, member.ObjectID},
		{"target-not-issued", func(f *RouteScopedPermitFacts) {
			f.ScopeKind = "target"
			f.Target = RouteScopedCanonicalTarget{Kind: "domain", Value: "learning.example", Port: 443, Protocol: "tcp", Family: "any"}
		}, member.ObjectID},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := &scopedTestPermit{facts: baseFacts}
			p.live.Store(true)
			test.change(&p.facts)
			if _, err := PrepareRouteScopedExecution(context.Background(), p, c, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: test.member, Network: C.TCP, AddressFamily: "any"}); err == nil {
				t.Fatal("invalid binding admitted")
			}
		})
	}
	basePermit := &scopedTestPermit{facts: baseFacts}
	basePermit.live.Store(true)
	basePermit.facts.WithinOriginalGroup = false
	basePermit.facts.DirectToProxy = false
	if _, err := PrepareRouteScopedExecution(context.Background(), basePermit, c, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: root.EffectiveMembers[0], Network: C.TCP, AddressFamily: "any"}); err != nil {
		t.Fatal("unchanged cold native branch needs override consent", err)
	}
	e, p := scopedTestPrepare(t, c, root, member.ObjectID, C.TCP)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if ScopedExecutionTestCurrent(e, cancelled) || !ScopedExecutionTestCurrent(e, context.Background()) {
		t.Fatal("caller cancellation consumed shared execution")
	}
	p.live.Store(false)
	if ScopedExecutionTestCurrent(e, context.Background()) {
		t.Fatal("transient lease false admitted")
	}
	p.live.Store(true)
	p.panicCurrent.Store(true)
	if ScopedExecutionTestCurrent(e, context.Background()) {
		t.Fatal("permit panic admitted")
	}
	p.panicCurrent.Store(false)
	if !ScopedExecutionTestCurrent(e, context.Background()) {
		t.Fatal("contention/panic permanently consumed valid lease")
	}
	var concurrent sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		concurrent.Add(1)
		go func() {
			defer concurrent.Done()
			for i := 0; i < 40; i++ {
				_ = ScopedExecutionTestCurrent(e, context.Background())
			}
		}()
	}
	for i := 0; i < 40; i++ {
		p.live.Store(false)
		p.live.Store(true)
	}
	concurrent.Wait()
	p.live.Store(true)
	if !ScopedExecutionTestCurrent(e, context.Background()) {
		t.Fatal("concurrent transient fences consumed execution")
	}
	for i := 0; i < 30; i++ {
		p.live.Store(false)
		if ScopedExecutionTestCurrent(e, context.Background()) {
			t.Fatal("contention admitted")
		}
		p.live.Store(true)
		if !ScopedExecutionTestCurrent(e, context.Background()) {
			t.Fatal("valid execution failed after contention")
		}
	}
	var nilPermit *scopedTestPermit
	if _, err := PrepareRouteScopedExecution(context.Background(), nilPermit, c, RouteScopedExecutionRequest{}); err == nil {
		t.Fatal("typed nil permit admitted")
	}
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{ScopedExecution: e.Select(r)}
	})
	if selected, err := ScopedExecutionTestResolve(scopedTestMetadata(C.TCP)); err != nil || selected == rootProxy {
		t.Fatal("valid flow could not recover", err)
	}
}

// A loopback SOCKS protocol peer, not a public endpoint/probe. Target bytes are
// never sent or replayed. The peer retains the accepted control connection to
// prove a result rejected after success is actually closed.
func scopedTestSocksPeer(t *testing.T, beforeReply func(), afterReply ...func(net.Conn)) (int, *atomic.Int32, <-chan struct{}) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	hits := &atomic.Int32{}
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		hits.Add(1)
		header := make([]byte, 2)
		if _, err = io.ReadFull(conn, header); err != nil {
			return
		}
		methods := make([]byte, int(header[1]))
		if _, err = io.ReadFull(conn, methods); err != nil {
			return
		}
		if _, err = conn.Write([]byte{5, 0}); err != nil {
			return
		}
		request := make([]byte, 4)
		if _, err = io.ReadFull(conn, request); err != nil {
			return
		}
		size := 4
		switch request[3] {
		case 3:
			one := []byte{0}
			if _, err = io.ReadFull(conn, one); err != nil {
				return
			}
			size = int(one[0])
		case 4:
			size = 16
		}
		address := make([]byte, size+2)
		if _, err = io.ReadFull(conn, address); err != nil {
			return
		}
		if beforeReply != nil {
			beforeReply()
		}
		_, _ = conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 1, 1})
		if len(afterReply) != 0 && afterReply[0] != nil {
			afterReply[0](conn)
		}
		_, _ = io.Copy(io.Discard, conn)
	}()
	return ln.Addr().(*net.TCPAddr).Port, hits, closed
}
func scopedTestSocketLeaf(t *testing.T, name string, port int) C.Proxy {
	t.Helper()
	p, err := adapter.ParseProxy(map[string]any{"type": "socks5", "name": name, "server": "127.0.0.1", "port": port, "udp": true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p
}

func TestScopedExecutionRealTCPAdmissionAndPostSuccessRevocation(t *testing.T) {
	for _, network := range []C.NetWork{C.TCP} {
		for _, revoke := range []bool{false, true} {
			t.Run(network.String()+"/revoke="+strconv.FormatBool(revoke), func(t *testing.T) {
				scopedTestConfig(t)
				var permit *scopedTestPermit
				port, hits, closed := scopedTestSocksPeer(t, func() {
					if revoke {
						permit.live.Store(false)
					}
				})
				direct := adapter.NewProxy(outbound.NewDirect())
				actual := scopedTestSocketLeaf(t, "same-name", port)
				wrong := scopedTestSocketLeaf(t, "same-name", 1)
				_, inner := nativeInspectionSelector(t, "inner", "same-name", direct, []C.Proxy{actual})
				_, rootProxy := nativeInspectionSelector(t, "root", "DIRECT", direct, []C.Proxy{direct, inner})
				UpdateProxies(map[string]C.Proxy{"root": rootProxy, "same-name": wrong, "DIRECT": direct}, nil)
				UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
				c, rows := nativeBindingCapture(t)
				root := nativeInspectionNamed(t, rows, "root")
				in := nativeInspectionNamed(t, rows, "inner")
				e, p := scopedTestPrepare(t, c, root, in.ObjectID, network)
				permit = p
				SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
					return RouteResolutionSelection{ScopedExecution: e.Select(r)}
				})
				m := scopedTestMetadata(network)
				selected, err := ScopedExecutionTestResolve(m)
				if err != nil || selected == rootProxy {
					t.Fatal("actual selection failed", err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				if !revoke {
					for _, mutate := range []func(*C.Metadata){
						func(m *C.Metadata) { m.RouteRuleIndex++ }, func(m *C.Metadata) { m.RouteRuleSpace = "other" }, func(m *C.Metadata) { m.RouteRuleFingerprint = "forged" },
						func(m *C.Metadata) { m.RouteOriginalAdapter = "other" }, func(m *C.Metadata) { m.RouteMatchedAdapterDisposition = "reject" }, func(m *C.Metadata) { m.RouteResolutionKind = "unmatched" },
						func(m *C.Metadata) { m.NetWork = C.ALLNet }, func(m *C.Metadata) { m.DstPort++ }, func(m *C.Metadata) { m.Host = "other.example" }, func(m *C.Metadata) { m.RouteScopedExecution = nil },
					} {
						wrong := m.Clone()
						mutate(wrong)
						if network == C.TCP {
							if conn, err := ScopedExecutionTestTCP(ctx, selected, wrong); conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) {
								t.Fatal("edited metadata allocated TCP", err)
							}
						} else {
							if conn, err := ScopedExecutionTestUDP(ctx, selected, wrong); conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) {
								t.Fatal("edited metadata allocated UDP", err)
							}
						}
					}
					if hits.Load() != 0 {
						t.Fatal("control rejection allocated protocol socket")
					}
				}
				m = m.Clone()
				m.DNSMode = C.DNSMapping
				m = m.Pure()
				if network == C.TCP {
					conn, err := ScopedExecutionTestTCP(ctx, selected, m)
					if revoke {
						if conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) {
							t.Fatal("post-success stale TCP published", err)
						}
					} else {
						if err != nil || conn == nil {
							t.Fatal("actual TCP failed", err)
						}
						if got := conn.Chains(); len(got) != 3 || got[0] != "same-name" || got[1] != "inner" || got[2] != "root" {
							t.Fatal("native chains lost", got)
						}
						_ = conn.Close()
					}
				}
				if network == C.UDP {
					conn, err := ScopedExecutionTestUDP(ctx, selected, m)
					if revoke {
						if conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) {
							t.Fatal("post-success stale UDP published", err)
						}
					} else {
						if err != nil || conn == nil {
							t.Fatal("actual UDP failed", err)
						}
						_ = conn.Close()
					}
				}
				if hits.Load() != 1 {
					t.Fatal("actual provider branch not dialed once", hits.Load())
				}
				select {
				case <-closed:
				case <-time.After(2 * time.Second):
					t.Fatal("late accepted socket was not closed")
				}
			})
		}
	}
}

func TestScopedExecutionActualSubRuleOutputOrdinalNotRuleIndex(t *testing.T) {
	scopedTestConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	leaf := nativeInspectionLeaf(t, "leaf", "")
	_, rootProxy := nativeInspectionSelector(t, "root", "DIRECT", direct, []C.Proxy{direct, leaf})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct}, nil)
	subs := map[string][]C.Rule{"outputs": {RC.NewDomain("not-selected.example", "DIRECT"), RC.NewMatch("root")}}
	outer, err := R.ParseRule("SUB-RULE", "(DOMAIN-SUFFIX,example)", "outputs", nil, subs)
	if err != nil {
		t.Fatal(err)
	}
	UpdateRules([]C.Rule{outer}, subs, nil)
	catalog, err := CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "root")
	member := nativeInspectionNamed(t, rows, "leaf")
	entries, err := catalog.Page(0, 8)
	if err != nil {
		t.Fatal(err)
	}
	var binding RouteAuthorityRuleFacts
	for _, entry := range entries {
		if entry.RuleSpace == "main" && entry.OriginalAdapter == "root" {
			binding = entry.RouteAuthorityRuleFacts
		}
	}
	if binding.BindingOrdinal == binding.RuleIndex || binding.RuleFingerprint == "" {
		t.Fatal("fixture failed to distinguish output-row ordinal", binding)
	}
	f := scopedTestFacts(c, root)
	f.ScopeKind = "rule"
	f.ScopeBindingOrdinal = binding.BindingOrdinal
	f.RuleSpace = binding.RuleSpace
	f.RuleFingerprint = binding.RuleFingerprint
	f.OriginalAdapter = "root"
	p := &scopedTestPermit{facts: f}
	p.live.Store(true)
	request := RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: member.ObjectID, Network: C.TCP, AddressFamily: "any"}
	e, err := PrepareRouteScopedExecution(context.Background(), p, c, request)
	if err != nil {
		t.Fatal(err)
	}
	wrongPermit := &scopedTestPermit{facts: f}
	wrongPermit.live.Store(true)
	wrongPermit.facts.ScopeBindingOrdinal = binding.RuleIndex
	wrong, err := PrepareRouteScopedExecution(context.Background(), wrongPermit, c, request)
	if err != nil {
		t.Fatal(err)
	}
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		if r.RuleIndex != 0 || r.OriginalAdapter != "root" {
			t.Fatal("not actual outer first match", r)
		}
		if wrong.Select(r) != nil {
			t.Fatal("rule index substituted for actual output occurrence ordinal")
		}
		s := e.Select(r)
		if s == nil {
			t.Fatal("actual SUB-RULE output occurrence declined")
		}
		return RouteResolutionSelection{ScopedExecution: s}
	})
	if selected, err := ScopedExecutionTestResolve(scopedTestMetadata(C.TCP)); err != nil || selected == rootProxy {
		t.Fatal("actual rule scope not applied", err)
	}
}

func TestScopedLiveAutomaticDefaultSharesOneGenerationOnlyWithinTheOccurrence(t *testing.T) {
	scopedTestConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	first, other := nativeInspectionLeaf(t, "first", ""), nativeInspectionLeaf(t, "other", "")
	auto, _ := nativeBindingGroup(t, G.GroupCommonOption{Name: "auto"}, direct, []C.Proxy{first, other}, true)
	group := auto.Adapter().(*G.URLTest)
	choice := group.Now() // warm the real group cache
	UpdateProxies(map[string]C.Proxy{"auto": auto, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("auto")}, nil, nil)
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "auto")
	implicit, _ := scopedTestPrepare(t, c, root, "", C.TCP)
	explicit, _ := scopedTestPrepare(t, c, root, nativeInspectionNamed(t, rows, choice).ObjectID, C.TCP)
	for _, execution := range []*RouteScopedExecution{implicit, explicit} {
		if !ScopedExecutionTestSharedDefault(execution) || !execution.NativeCurrent() {
			t.Fatal("actual automatic child was not bound exactly once")
		}
	}
	otherName := "other"
	if choice == otherName {
		otherName = "first"
	}
	alternate, _ := scopedTestPrepare(t, c, root, nativeInspectionNamed(t, rows, otherName).ObjectID, C.TCP)
	if ScopedExecutionTestSharedDefault(alternate) || !alternate.NativeCurrent() {
		t.Fatal("an authorized sibling must retain its own binding")
	}
	group.ForceSet(otherName)
	group.ForceSet("")
	for _, execution := range []*RouteScopedExecution{implicit, explicit, alternate} {
		if execution.NativeCurrent() || ScopedExecutionTestCurrent(execution, context.Background()) {
			t.Fatal("manual choice ABA revived a retired automatic decision")
		}
	}
}

func TestScopedExecutionAutoDialerAndOversizedPublishedInputsDecline(t *testing.T) {
	scopedTestConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	a := nativeInspectionLeaf(t, "a", "")
	auto, _ := nativeBindingGroup(t, G.GroupCommonOption{Name: "auto"}, direct, []C.Proxy{a}, true)
	chain := nativeInspectionLeaf(t, "chain", "auto")
	_, autoRoot := nativeInspectionSelector(t, "auto-root", "auto", direct, []C.Proxy{auto})
	_, dialerRoot := nativeInspectionSelector(t, "dialer-root", "chain", direct, []C.Proxy{chain})
	large := []C.Proxy{}
	for i := 0; i < 65; i++ {
		large = append(large, nativeInspectionLeaf(t, "member-"+strconv.Itoa(i), ""))
	}
	_, largeRoot := nativeInspectionSelector(t, "large-root", "member-0", direct, large)
	UpdateProxies(map[string]C.Proxy{"auto": auto, "auto-root": autoRoot, "dialer-root": dialerRoot, "large-root": largeRoot, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("auto-root")}, nil, nil)
	c, rows := nativeBindingCapture(t)
	for _, name := range []string{"auto-root", "dialer-root", "large-root"} {
		root := nativeInspectionNamed(t, rows, name)
		p := &scopedTestPermit{facts: scopedTestFacts(c, root)}
		p.live.Store(true)
		if _, err := PrepareRouteScopedExecution(context.Background(), p, c, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: root.EffectiveMembers[0], Network: C.TCP, AddressFamily: "any"}); err == nil {
			t.Fatal("unfaithful/large native branch admitted", name)
		}
	}
}

func TestScopedExecutionObservedOverBudgetGroupBaseABANeverRevives(t *testing.T) {
	scopedTestConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	leaf := nativeInspectionLeaf(t, "leaf", "")
	rootSelector, rootProxy := nativeInspectionSelector(t, "root", "DIRECT", direct, []C.Proxy{direct, leaf})
	large := []C.Proxy{}
	for i := 0; i < 65; i++ {
		large = append(large, nativeInspectionLeaf(t, "large-"+strconv.Itoa(i), ""))
	}
	largeSelector, _ := nativeInspectionSelector(t, "large", "large-0", direct, large)
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "root")
	member := nativeInspectionNamed(t, rows, "leaf")
	e, _ := scopedTestPrepare(t, c, root, member.ObjectID, C.TCP)
	original := rootSelector.GroupBase
	rootSelector.GroupBase = largeSelector.GroupBase
	if ScopedExecutionTestCurrent(e, context.Background()) {
		t.Fatal("changed overbudget actual GroupBase accepted")
	}
	rootSelector.GroupBase = original
	if ScopedExecutionTestCurrent(e, context.Background()) {
		t.Fatal("observed structural A-B-A revived execution")
	}
}

func TestScopedExecutionSmallBranchDepthBoundKeepsNativeBaseline(t *testing.T) {
	for _, nodes := range []int{MaxRouteScopedBranchNodes, MaxRouteScopedBranchNodes + 1} {
		t.Run(strconv.Itoa(nodes), func(t *testing.T) {
			scopedTestConfig(t)
			direct := adapter.NewProxy(outbound.NewDirect())
			leaf := nativeInspectionLeaf(t, "leaf", "")
			current := leaf
			for level := nodes - 2; level >= 0; level-- {
				_, current = nativeInspectionSelector(t, "group-"+strconv.Itoa(level), current.Name(), direct, []C.Proxy{current})
			}
			UpdateProxies(map[string]C.Proxy{"group-0": current, "DIRECT": direct}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("group-0")}, nil, nil)
			c, rows := nativeBindingCapture(t)
			root := nativeInspectionNamed(t, rows, "group-0")
			p := &scopedTestPermit{facts: scopedTestFacts(c, root)}
			p.live.Store(true)
			e, err := PrepareRouteScopedExecution(context.Background(), p, c, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: root.EffectiveMembers[0], Network: C.TCP, AddressFamily: "any"})
			if nodes == MaxRouteScopedBranchNodes {
				if err != nil || e == nil {
					t.Fatal("exact small depth rejected", err)
				}
			} else {
				if err == nil || e != nil {
					t.Fatal("large branch admitted")
				}
				if original, err := ScopedExecutionTestResolve(scopedTestMetadata(C.TCP)); err != nil || original != current {
					t.Fatal("declined branch damaged native baseline", err)
				}
			}
		})
	}
}

type scopedPacketBindPermit struct{ *scopedTestPermit }

func (*scopedPacketBindPermit) AdmitRouteScopedUDPAssociation(*RouteScopedUDPAssociation) bool {
	return false
}
func (*scopedPacketBindPermit) ObserveRouteScopedUDPOutcome(*RouteScopedUDPOutcome) {}

type scopedBindRevocation struct {
	calls    int
	revokeAt int
}

func (t *scopedBindRevocation) Current() bool {
	t.calls++
	return t.calls != t.revokeAt
}

func TestScopedTicketBindingChecksEveryOccurrenceAndProtocol(t *testing.T) {
	for _, network := range []C.NetWork{C.TCP, C.UDP} {
		t.Run(network.String(), func(t *testing.T) {
			scopedTestConfig(t)
			direct := adapter.NewProxy(outbound.NewDirect())
			_, rootProxy := nativeInspectionSelector(t, "root", "DIRECT", direct, []C.Proxy{direct})
			UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
			c, rows := nativeBindingCapture(t)
			root := nativeInspectionNamed(t, rows, "root")
			p := &scopedPacketBindPermit{&scopedTestPermit{facts: scopedTestFacts(c, root)}}
			p.live.Store(true)
			e, err := PrepareRouteScopedExecution(context.Background(), p, c, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, Network: network, AddressFamily: "any"})
			if err != nil {
				t.Fatal(err)
			}
			bind, wrong := BindRouteScopedTCPSelectionTicket, BindRouteScopedUDPSelectionTicket
			if network == C.UDP {
				bind, wrong = wrong, bind
			}
			var previous *RouteScopedSelection
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				ctx := r.ScopedValidationContext()
				s := e.SelectContext(ctx, r)
				if s == nil || s == previous || previous != nil && previous.NativeAdmissionCurrent() {
					t.Fatal("occurrence custody lost")
				}
				previous = s
				if wrong(ctx, s, &scopedBindRevocation{}) {
					t.Error("ticket crossed transport")
					return RouteResolutionSelection{}
				}
				if bind(ctx, s, &scopedBindRevocation{revokeAt: 2}) {
					t.Error("revoked during binding")
					return RouteResolutionSelection{}
				}
				if !bind(ctx, s, &scopedBindRevocation{}) || bind(ctx, s, &scopedBindRevocation{}) {
					t.Fatal("failed bind consumed occurrence, or successful bind allowed replacement")
				}
				return RouteResolutionSelection{ScopedExecution: s}
			})
			for i := 0; i < 2; i++ {
				m := scopedTestMetadata(network)
				m.DstPort += uint16(i)
				proxy, err := ScopedExecutionTestResolve(m)
				if err != nil || proxy == rootProxy || m.RouteScopedExecution == nil {
					t.Fatalf("application %d rejected: %v", i, err)
				}
			}
		})
	}
}
