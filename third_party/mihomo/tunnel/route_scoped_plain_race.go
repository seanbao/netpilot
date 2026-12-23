package tunnel

import (
	"context"
	"net"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// A plain opening borrows an already authenticated race. Only the first
// two actors may overlap. A challenger must provide a setup receipt.
// DialContext returning a local/lazy stream is not proof. A proxy
// CONNECT acknowledgement does not assert delivery or origin latency.
func (r *scopedTLSRace) plainOpening() (*scopedTLSRace, func()) {
	if r == nil || r.current == nil || r.connectOnly || len(r.actors) < 2 {
		return nil, nil
	}
	for index, p := range r.actors[:2] {
		if p == nil || p.execution == nil || !tlsRaceLeafSupported(p) {
			return nil, nil
		}
		switch p.branch[len(p.branch)-1].Type() {
		case C.Direct, C.Socks5, C.Http, C.Hysteria2:
		case C.Vless:
			// A VLESS stream can start the normal relay but cannot prove
			// origin readiness. Only let a confirmed alternative overtake
			// its unfinished setup. Never admit it as the extra dial.
			if index != 0 || !p.execution.original {
				return nil, nil
			}
		default:
			return nil, nil
		}
	}
	first, next := r.actors[0], r.actors[1]
	if first.execution.direction == next.execution.direction || !isRouteScopedCoreTicket(first.selectionTicket) {
		return nil, nil
	}
	t, ok := first.selectionTicket.(interface {
		ClaimPlainTCPRace(string, string) (time.Duration, func())
	})
	if !ok {
		return nil, nil
	}
	delay, release := t.ClaimPlainTCPRace(first.execution.candidateIdentity, next.execution.candidateIdentity)
	if release == nil {
		return nil, nil
	}
	// Core may vary the cold head start by up to half a window
	// using already completed, scoped delivery evidence.
	if delay < scopedTLSOpeningDelay/2 || delay > 3*scopedTLSOpeningDelay/2 {
		release()
		return nil, nil
	}
	return &scopedTLSRace{actors: r.actors[:2:2], stagger: delay, current: r.current, connectOnly: true}, release
}

// The ordinary connect observers bind the receipt to the actual stream
// and destination before the adapter wraps it. Never use their elapsed
// values to compare different protocol phases. The first full, authorized
// dial completion wins; only the promoted socket can publish evidence.
func (a *scopedTLSAttempt) readyForRelay(socket C.Conn) bool {
	p := a.actor
	if socket == nil || N.NeedHandshake(socket) || p == nil || len(p.branch) == 0 || !p.leafInvoked.Load() || p.attemptID.Load() == 0 {
		return false
	}
	switch p.branch[len(p.branch)-1].Type() {
	case C.Direct:
		r := p.directConnect.Load()
		return r != nil && r.BoundTo(p, p.attemptID.Load())
	case C.Hysteria2:
		return a.hysteriaReady && a.metadata.UnderlayGeneration == statistic.UnderlayGeneration()
	case C.Socks5, C.Http:
		r := p.proxySetup.Load()
		return r != nil && C.IsActualScopedProxySetupReceipt(r.receipt) && r.receipt.BoundTo(p, p.attemptID.Load()) && r.receipt.RequestedAddress() == a.metadata.RemoteAddress()
	}
	return false
}

func (a *scopedTLSAttempt) connect(ctx context.Context) error {
	if !a.authorized(ctx) {
		return C.ErrScopedExecutionRevoked
	}
	dial, cancel := context.WithTimeoutCause(ctx, RouteScopedTCPAttemptBudget, errRouteScopedTCPAttemptBudget)
	defer cancel()
	leaf := scopedTCPLeafAttempt{parent: ctx}
	socket, err := leaf.dial(dial, a.actor, a.metadata, a)
	if err != nil {
		return err
	}
	a.ready = a.readyForRelay(socket)
	// Lack of a proof can only withhold a speculative challenger.
	// A working normal primary remains usable by its original caller.
	if !a.ready && (a.peer != nil || a.actor.branch[len(a.actor.branch)-1].Type() == C.Hysteria2) {
		return errScopedPlainUnverified
	}
	return nil
}

// Called only after both workers have stopped and the winning socket has
// passed the original live guard. No inbound reader or client buffer can
// reach either worker. The ordinary relay owns the first business write.
func (r *scopedTLSRace) promoteReady(w *scopedTLSAttempt, attempts []*scopedTLSAttempt) *scopedTLSHandoff {
	p, m := w.actor, w.metadata
	p.attemptLane = "rank_selected"
	if len(attempts) == 2 && w.ready && attempts[1].overlappedPeer &&
		!attempts[1].dialStarted.IsZero() && attempts[1].dialStarted.Before(attempts[0].dialFinished) {
		p.attemptLane = "tcp_connect_race"
		m.RoutePlanHedged = true
	} else if p != r.actors[0] {
		p.attemptLane = "ordered_prebusiness_fallback"
	}
	m.RoutePlanWinnerAdapter = p.branch[len(p.branch)-1].Name()
	m.RoutePlanApplied = !p.execution.original
	conn := p.promoteTCPLeaf(m, w.conn, w.dialStarted)
	return &scopedTLSHandoff{conn: conn, metadata: m, actor: p}
}

// Called synchronously by the actual Hysteria2 leaf, before wrapping its
// stream. The context belongs to this attempt alone. A TLS attempt, serial
// dial or unrelated caller must retain the ordinary lazy write protocol.
func (p *routeScopedProxy) PrepareScopedHysteria2(ctx context.Context, m *C.Metadata, stream net.Conn, prepare func(context.Context, func() bool) error) error {
	a, _ := ctx.Value(scopedTLSAttemptKey{}).(*scopedTLSAttempt)
	if a == nil || !a.connectOnly {
		return nil
	}
	depth, _ := ctx.Value(routeScopedDepthKey{}).(int)
	if m == nil || p == nil || p.network != C.TCP || m.RouteScopedExecution != p || a.actor != p || a.metadata != m ||
		depth == 0 || depth != len(p.branch) || p.branch[depth-1].Type() != C.Hysteria2 || !p.leafInvoked.Load() ||
		p.attemptID.Load() == 0 || prepare == nil || !routeNativeConcrete(stream, "github.com/metacubex/mihomo/adapter/outbound", "scopedHysteria2Conn") ||
		!a.hysteriaStarted.CompareAndSwap(false, true) {
		return C.ErrScopedExecutionRevoked
	}
	current := func() bool { return m.UnderlayGeneration == statistic.UnderlayGeneration() && a.authorized(ctx) }
	if !current() {
		return C.ErrScopedExecutionRevoked
	}
	if err := prepare(ctx, current); err != nil {
		return err
	}
	if !current() {
		return C.ErrScopedExecutionRevoked
	}
	a.hysteriaReady = true
	return nil
}
