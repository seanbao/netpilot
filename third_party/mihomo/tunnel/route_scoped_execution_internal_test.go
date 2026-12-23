package tunnel

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

type scopedContextOwnerTicket struct {
	contextCalls atomic.Int32
}

func (p *scopedContextOwnerTicket) Current() bool { return true }
func (p *scopedContextOwnerTicket) CurrentWithContextFor(ctx context.Context, original interface{ Current() bool }) bool {
	if original != p {
		return original.Current()
	}
	p.contextCalls.Add(1)
	return ctx.Err() == nil
}

type scopedDeniedPromotedTicket struct{ *scopedContextOwnerTicket }

func (*scopedDeniedPromotedTicket) Current() bool { return false }

type scopedContextOwnerTrial struct{ currentCalls, reserveCalls atomic.Int32 }

func (*scopedContextOwnerTrial) Current() bool             { return true }
func (*scopedContextOwnerTrial) CandidateIdentity() string { return "candidate" }
func (*scopedContextOwnerTrial) BaselineIdentity() string  { return "baseline" }
func (*scopedContextOwnerTrial) DialTimeoutMS() uint32     { return 1000 }
func (*scopedContextOwnerTrial) Retire()                   {}
func (p *scopedContextOwnerTrial) Reserve() (func(), bool) {
	p.reserveCalls.Add(1)
	return func() {}, true
}
func (p *scopedContextOwnerTrial) CurrentWithContextFor(ctx context.Context, original interface{ Current() bool }) bool {
	if original != p {
		return original.Current()
	}
	p.currentCalls.Add(1)
	return ctx.Err() == nil
}
func (p *scopedContextOwnerTrial) ReserveWithContextFor(ctx context.Context, original interface{ Reserve() (func(), bool) }) (func(), bool) {
	if original != p {
		return original.Reserve()
	}
	if ctx.Err() != nil {
		return nil, false
	}
	return p.Reserve()
}

type scopedDeniedPromotedTrial struct{ *scopedContextOwnerTrial }

func (*scopedDeniedPromotedTrial) Current() bool           { return false }
func (*scopedDeniedPromotedTrial) Reserve() (func(), bool) { return nil, false }

func TestScopedContextFacetCannotBypassPromotedOwnerOrOrdinaryObserver(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), MaxRouteScopedValidationDuration)
	defer cancel()
	owner := &scopedContextOwnerTicket{}
	denied := &scopedDeniedPromotedTicket{owner}
	if routeScopedSelectionTicketCurrentWithContext(ctx, denied) || owner.contextCalls.Load() != 0 {
		t.Fatal("promoted ticket context facet bypassed the original Current=false")
	}
	var trace []string
	p, m := scopedApplyNegativeActor(&trace)
	p.selectionTicket = denied
	if p.current(ctx, m) || owner.contextCalls.Load() != 0 {
		t.Fatal("a deadline alone enabled waiting in the ordinary observer/current lane")
	}
	if !routeScopedSelectionTicketCurrentWithContext(ctx, owner) || owner.contextCalls.Load() != 1 {
		t.Fatal("explicit bounded ticket check did not use its exact owner once")
	}
	trial := &scopedContextOwnerTrial{}
	deniedTrial := &scopedDeniedPromotedTrial{trial}
	if routeScopedTrialCurrent(ctx, deniedTrial) || trial.currentCalls.Load() != 0 {
		t.Fatal("promoted trial facet bypassed Current=false")
	}
	if release, ok := routeScopedTrialReserve(ctx, deniedTrial); ok || release != nil || trial.reserveCalls.Load() != 0 {
		t.Fatal("promoted reservation facet bypassed original Reserve=false")
	}
}

func TestClosedObservationHonorsPublishedMillisecondExpiry(t *testing.T) {
	for _, retention := range []time.Duration{500 * time.Millisecond, 2 * time.Second} {
		for _, fraction := range []time.Duration{0, time.Nanosecond, 823 * time.Microsecond, time.Millisecond - time.Nanosecond} {
			closed := time.UnixMilli(123456789).Add(fraction)
			expiry := time.UnixMilli(closed.UnixMilli() + retention.Milliseconds())
			if closedObservationWithin(closed, closed.Add(-time.Nanosecond), retention) ||
				!closedObservationWithin(closed, closed, retention) ||
				!closedObservationWithin(closed, expiry.Add(-time.Nanosecond), retention) ||
				closedObservationWithin(closed, expiry, retention) ||
				closedObservationWithin(closed, expiry.Add(time.Nanosecond), retention) {
				t.Errorf("close fraction %v and retention %v disagree with exclusive receipt expiry", fraction, retention)
			}
		}
	}
	// No millisecond deadline exists for a caller specifying a finer bound.
	closed := time.UnixMilli(123456789).Add(970 * time.Microsecond)
	if !closedObservationWithin(closed, closed.Add(49*time.Microsecond), 50*time.Microsecond) ||
		closedObservationWithin(closed, closed.Add(50*time.Microsecond), 50*time.Microsecond) {
		t.Fatal("precision was lost for a sub-millisecond retention")
	}
}

func TestClosedObservationClockBoundDoesNotMintNativeAuthority(t *testing.T) {
	const retention = 2 * time.Second
	var missing *RouteScopedTCPFlow
	if missing.ClosedObservationWithin(retention) || (&RouteScopedTCPFlow{}).ClosedObservationWithin(retention) {
		t.Fatal("nil/unclosed literal gained closed custody")
	}
	for _, test := range []struct {
		name     string
		offset   time.Duration
		mismatch bool
		want     bool
	}{
		{"within", -100 * time.Millisecond, false, true},
		{"expired", -3 * time.Second, false, false},
		{"future_clock", time.Second, false, false},
		{"clock_anchor_mismatch", -100 * time.Millisecond, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			// Detached clock model only; it cannot manufacture a source/permit.
			closed := time.Now().Add(test.offset)
			flow := &RouteScopedTCPFlow{}
			flow.closedAtMonotonic.Store(&closed)
			wall := closed.UnixMilli()
			if test.mismatch {
				wall++
			}
			flow.closedAtUnixMS.Store(wall)
			if flow.ClosedObservationWithin(retention) != test.want || flow.ClosedObservationWithin(0) ||
				flow.NativeCurrent() || flow.TerminalOutcome() != nil || flow.ClosedAtUnixMS() != wall {
				t.Fatal("closed clock model changed bounds/authority/anchor")
			}
		})
	}
}

func ScopedExecutionTestPreserveRules(t *testing.T) {
	t.Helper()
	configMux.RLock()
	oldRules, oldSubs, oldProviders := rules, subRules, ruleProviders
	configMux.RUnlock()
	t.Cleanup(func() { UpdateRules(oldRules, oldSubs, oldProviders) })
}

// Test-only fault injection preserves the real retained native leaf/socket
// and guards, then exercises the legal C.Proxy (connection,error) contract.
// No implementation, factory or authority bypass exists in production.
func ScopedExecutionTestInjectReturnedConnectionError(p C.Proxy, fault error, closes *atomic.Int32, afterReturn func()) {
	actor := p.(*routeScopedProxy)
	actor.entry = &scopedReturnedConnectionErrorProxy{Proxy: actor.entry, fault: fault, closes: closes, afterReturn: afterReturn}
}

type scopedReturnedConnectionErrorProxy struct {
	C.Proxy
	fault       error
	closes      *atomic.Int32
	afterReturn func()
}

func (p *scopedReturnedConnectionErrorProxy) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	conn, err := p.Proxy.DialContext(ctx, m)
	if err != nil || conn == nil {
		return conn, err
	}
	if p.afterReturn != nil {
		p.afterReturn()
	}
	return &scopedReturnedConnectionCloseCounter{Conn: conn, closes: p.closes}, p.fault
}

type scopedReturnedConnectionCloseCounter struct {
	C.Conn
	closes *atomic.Int32
}

func (c *scopedReturnedConnectionCloseCounter) Close() error { c.closes.Add(1); return c.Conn.Close() }

// Test-only bridges exercise the real private native match and socket workers,
// not a manufactured RouteResolution or a second rule matcher.
func ScopedExecutionTestResolve(m *C.Metadata) (C.Proxy, error) {
	p, _, err := resolveMetadata(m)
	return p, err
}
func ScopedExecutionTestTCP(ctx context.Context, p C.Proxy, m *C.Metadata) (C.Conn, error) {
	c, _, _, err := dialTCPRoutePlan(ctx, p, m, func(C.Proxy, error) { panic("scoped control entered legacy learner") })
	return c, err
}
func ScopedExecutionTestUDP(ctx context.Context, p C.Proxy, m *C.Metadata) (C.PacketConn, error) {
	c, _, err := listenRoutePacket(ctx, p, m)
	return c, err
}
func ScopedExecutionTestSharedDefault(e *RouteScopedExecution) bool {
	return e != nil && e.baseline == e.candidate && e.baselineChain == e.chain &&
		e.chain != nil && e.chain.binding == e.candidate && !e.chain.fixedChoices
}

func ScopedExecutionTestCurrent(e *RouteScopedExecution, ctx context.Context) bool {
	return e.current(ctx)
}
func ScopedExecutionTestFacts(s *RouteScopedSelection) (C.Proxy, C.Proxy, []C.Proxy) {
	return s.actor.Proxy, s.actor.entry, append([]C.Proxy{}, s.actor.branch...)
}
func TestScopedExecutionZeroSelectionDoesNotAuthorize(t *testing.T) {
	if (&RouteScopedSelection{}).apply(&C.Metadata{}, nil, RouteResolution{}) != nil {
		t.Fatal("empty opaque selection authorized a route")
	}
	if (&RouteScopedExecution{}).Select(RouteResolution{}) != nil {
		t.Fatal("empty execution authorized literal receipt")
	}
}

// Interpose only after the real guarded adapter has opened a real socket.
// Tests use this to observe local Close and to delay an adapter's return.
func ScopedTLSRaceTestWrapLeaf(s *RouteScopedSelection, wrap func(context.Context, C.Conn) C.Conn) {
	s.actor.entry = &scopedTLSRaceTestLeaf{Proxy: s.actor.entry, wrap: wrap}
}

type scopedTLSRaceTestLeaf struct {
	C.Proxy
	wrap func(context.Context, C.Conn) C.Conn
}

func (p *scopedTLSRaceTestLeaf) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	c, err := p.Proxy.DialContext(ctx, m)
	if err != nil {
		return c, err
	}
	return p.wrap(ctx, c), nil
}

func TestScopedTLSHelloSecondaryCountsOnlyAnActualPendingDial(t *testing.T) {
	primary := &scopedTLSAttempt{}
	secondary := &scopedTLSAttempt{peer: primary, dialing: make(chan struct{})}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if secondary.beginDial(cancelled) || !secondary.dialStarted.IsZero() {
		t.Fatal("cancelled timer worker counted as a secondary dial")
	}
	primary.finished = true
	if secondary.beginDial(context.Background()) || !secondary.dialStarted.IsZero() {
		t.Fatal("secondary started after primary completed")
	}
	primary.transportFailed = true
	fallback := &scopedTLSAttempt{peer: primary, dialing: make(chan struct{})}
	if !fallback.beginDial(context.Background()) || fallback.dialStarted.IsZero() || fallback.overlappedPeer {
		t.Fatal("scheduled dial after primary failure must be an ordered fallback")
	}
	primary.finished = false
	if !secondary.beginDial(context.Background()) || secondary.dialStarted.IsZero() || !secondary.overlappedPeer {
		t.Fatal("actual secondary dial while primary pending was lost")
	}
	primary.finished, primary.transportFailed = true, false
	third := &scopedTLSAttempt{peer: primary, replacement: true, dialing: make(chan struct{})}
	primary.response.wire = []byte{22}
	if third.beginDial(context.Background()) {
		t.Fatal("replacement dialed after its surviving peer won")
	}
	primary.response = scopedServerHello{}
	if !third.beginDial(context.Background()) || third.overlappedPeer {
		t.Fatal("a failed peer and a malformed peer must leave the claimed fallback available")
	}
}
