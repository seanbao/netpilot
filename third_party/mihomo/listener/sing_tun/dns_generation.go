package sing_tun

import "context"

// A query belongs to the binding observed when it entered the listener, not
// to the binding that happens to be active when its goroutine is scheduled.
type dnsGeneration struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func newDNSGeneration() *dnsGeneration {
	ctx, cancel := context.WithCancel(context.Background())
	return &dnsGeneration{ctx: ctx, cancel: cancel}
}

type dnsAdmission struct {
	gate       *StartupDispatchGate
	pending    *UnderlayHandoff
	generation *dnsGeneration
}

func (g *StartupDispatchGate) captureDNS() dnsAdmission {
	if g == nil {
		return dnsAdmission{}
	}
	generation := g.dns.Load()
	pending := g.handoff.Load()
	if pending != nil {
		generation = pending.dns
	}
	return dnsAdmission{gate: g, pending: pending, generation: generation}
}

func (a dnsAdmission) current() bool {
	if a.gate == nil {
		return true
	}
	if next := a.gate.handoff.Load(); next != nil && next != a.pending {
		return false
	}
	return a.generation != nil && a.gate.state.Load() == dispatchReleased &&
		a.gate.dns.Load() == a.generation && a.generation.ctx.Err() == nil
}

func (a dnsAdmission) wait(ctx context.Context) error {
	if h := a.pending; h != nil && !h.refreshing.Load() {
		if err := a.gate.waitForPublication(ctx, h, h.physical); err != nil {
			return err
		}
	}
	if !a.current() {
		return errUnderlayChanged
	}
	return ctx.Err()
}
