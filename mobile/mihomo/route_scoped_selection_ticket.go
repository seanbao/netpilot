package mihomo

import (
	"context"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Exact qualified Native actors and their original custody remain private.
// Core can inspect this source while holding its mutex without Core re-entry.
type scopedEnhancementSelectionAdmission struct {
	session    *ScopedEnhancementExecution
	selections []*tunnel.RouteScopedSelection
	facts      appservice.RuntimeEnhancementTargetSelectionAdmissionFacts
}

func (w *scopedEnhancementSelectionAdmission) NativeCurrent() bool {
	return w.nativeCurrentWithContext(context.Background())
}

func (w *scopedEnhancementSelectionAdmission) NativeCurrentWithContextFor(ctx context.Context, original interface{ NativeCurrent() bool }) bool {
	if ctx == nil || ctx.Err() != nil {
		return false
	}
	if original != w {
		return original.NativeCurrent()
	}
	return w.nativeCurrentWithContext(ctx)
}

func (w *scopedEnhancementSelectionAdmission) nativeCurrentWithContext(ctx context.Context) bool {
	if ctx == nil || ctx.Err() != nil {
		return false
	}
	_, bounded := ctx.Deadline()
	current := func(s *ScopedEnhancementExecution) bool {
		if bounded {
			return s.observationNativeCurrentWithContext(ctx)
		}
		return s.observationNativeCurrent()
	}
	if w == nil || w.session == nil || !current(w.session) || len(w.selections) != len(w.facts.CandidateChains) {
		return false
	}
	for i, s := range w.selections {
		valid := false
		if bounded {
			valid = s.NativeSourceCurrentWithContext(ctx)
		} else {
			valid = s.NativeSourceCurrent()
		}
		if !valid || s.CandidateIdentity() != w.facts.CandidateChains[i].CandidateIdentity ||
			s.ObservationCustody() != w.facts.CandidateChains[i].NativeChain {
			return false
		}
	}
	return ctx.Err() == nil
}
func (w *scopedEnhancementSelectionAdmission) Lease() *appservice.RuntimeEnhancementExecutionLease {
	if w == nil || w.session == nil {
		return nil
	}
	return w.session.lease
}
func (w *scopedEnhancementSelectionAdmission) Facts() appservice.RuntimeEnhancementTargetSelectionAdmissionFacts {
	if w == nil {
		return appservice.RuntimeEnhancementTargetSelectionAdmissionFacts{}
	}
	f := w.facts
	f.Query.Candidates = append(f.Query.Candidates[:0:0], w.facts.Query.Candidates...)
	f.CandidateChains = append(f.CandidateChains[:0:0], w.facts.CandidateChains...)
	return f
}

func (s *ScopedEnhancementExecution) selectionLearner() *appservice.RuntimeEnhancementTargetLearner {
	if s == nil {
		return nil
	}
	h := s.context.Health
	if h == nil {
		h, _ = s.context.health.(*ScopedEnhancementLearnerHealthHandle)
	}
	if h == nil {
		return nil
	}
	return h.learner
}

type scopedEnhancementSelectionAdoption struct {
	session *ScopedEnhancementExecution
	native  *tunnel.RouteScopedTCPFlow
	ticket  *appservice.RuntimeEnhancementTargetSelectionTicket
	flow    *appservice.RuntimeEnhancementTargetFlow
}

func (w *scopedEnhancementSelectionAdoption) NativeCurrent() bool {
	return w != nil && w.session != nil && w.native != nil && w.ticket != nil && w.flow != nil &&
		w.native.SelectionTicket() == w.ticket && w.native.NativeCurrent() && w.session.observationNativeCurrent() &&
		w.native.Facts().Permit == w.session.facts
}
func (w *scopedEnhancementSelectionAdoption) Ticket() *appservice.RuntimeEnhancementTargetSelectionTicket {
	return w.ticket
}
func (w *scopedEnhancementSelectionAdoption) Flow() *appservice.RuntimeEnhancementTargetFlow {
	return w.flow
}

func (w *scopedEnhancementSelectionAdoption) PendingOpeningWait(fetchOnly bool) time.Duration {
	if w == nil || w.native == nil || w.ticket == nil || w.native.SelectionTicket() != w.ticket {
		return 0
	}
	return w.native.PendingOpeningWait(fetchOnly)
}

func (s *ScopedEnhancementExecution) adoptSelection(native *tunnel.RouteScopedTCPFlow, flow *appservice.RuntimeEnhancementTargetFlow) {
	learner := s.selectionLearner()
	if native == nil || flow == nil {
		return
	}
	ticket, ok := native.SelectionTicket().(*appservice.RuntimeEnhancementTargetSelectionTicket)
	if !ok || ticket == nil {
		return
	}
	// One established flow gets one adoption. A trial, race or declined
	// prior must not hold a pending decision for a long-lived connection.
	defer ticket.CompleteSelection()
	if learner == nil || native.TrialPermit() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), tunnel.MaxRouteScopedValidationDuration)
	defer cancel()
	// This joins a genuinely returned actor with the original Core admitted
	// flow. Failure to remember metadata cannot replay or close business I/O.
	_, _ = learner.AdoptSelection(ctx, &scopedEnhancementSelectionAdoption{session: s, native: native, ticket: ticket, flow: flow})
}

func (c *scopedEnhancementNativeChainCustody) SupportsScopedTLSHelloRace() bool {
	return c != nil && c.native.SupportsScopedTLSHelloRace()
}

func (c *scopedEnhancementNativeChainCustody) StableSpeedPriorExit() bool {
	return c != nil && c.native != nil && c.native.StableSpeedPriorExit()
}

func scopedSpeedPriorDestination(r tunnel.RouteResolution, dnsContextID string) appservice.RuntimeSpeedPriorDestination {
	alias, origin, family := r.SpeedPriorDestination(dnsContextID)
	return appservice.RuntimeSpeedPriorDestination{TerminalCNAME: alias, OriginAddress: origin, Family: family, FakeIP: r.DestinationIsFakeIP}
}

// Only this session can rejoin native handles with the original Core ticket.
func (s *ScopedEnhancementExecution) ClaimRouteScopedTLSHelloRace(ctx context.Context, selected tunnel.RouteScopedTCPSelectionTicket, candidates []tunnel.RouteScopedTLSHelloCandidate) (time.Duration, func(context.Context) bool, string) {
	ticket, ok := selected.(*appservice.RuntimeEnhancementTargetSelectionTicket)
	if !ok || ticket == nil || s == nil || !s.facts.Hedge || len(candidates) < 2 || len(candidates) > tunnel.MaxRouteScopedTCPAttempts {
		return 0, nil, ""
	}
	branches := make([]appservice.RuntimeEnhancementTargetSelectionCandidate, len(candidates))
	for i, c := range candidates {
		chain, ok := c.Custody.(*scopedEnhancementNativeChainCustody)
		if !ok || chain == nil || chain.session != s {
			return 0, nil, ""
		}
		branches[i] = appservice.RuntimeEnhancementTargetSelectionCandidate{CandidateIdentity: c.Identity, NativeChain: chain}
	}
	return ticket.ClaimTLSHelloRaceWithReason(ctx, branches)
}
