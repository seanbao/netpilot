package mihomo

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// Only an actual native association/outcome can construct this witness. It
// shares the existing bounded TCP control queue, never a second worker/budget.
type ScopedEnhancementUDPOutcome struct {
	session *ScopedEnhancementExecution
	native  *tunnel.RouteScopedUDPOutcome
	facts   appservice.RuntimeEnhancementTargetOutcome
	settled atomic.Bool
}

type scopedEnhancementUDPRetention struct {
	session     *ScopedEnhancementExecution
	association *tunnel.RouteScopedUDPAssociation
	until       int64
}

func pruneScopedUDPRetentionLocked(now int64) {
	owner := currentRouteAuthorityOwner.Load()
	for association, item := range scopedTCPOutcomeQueue.udpPending {
		if item.session.observationSourceRetired(owner) {
			delete(scopedTCPOutcomeQueue.udpPending, association)
			continue
		}
		closed := association.ClosedAtUnixMS()
		receipt := scopedUDPAssociationReceipt(association)
		if receipt != nil && now-receipt.Facts().ObservedAtUnixMS >= 500 || receipt == nil && (now >= item.until || closed > 0 && now-closed >= 500) {
			delete(scopedTCPOutcomeQueue.udpPending, association)
		}
	}
}

func scopedUDPAssociationReceipt(a *tunnel.RouteScopedUDPAssociation) *tunnel.RouteScopedUDPOutcome {
	if matched := a.MatchedOutcome(); matched != nil {
		return matched
	}
	return a.QUICInitialTimeoutOutcome()
}

func (*ScopedEnhancementUDPOutcome) MarshalJSON() ([]byte, error) {
	return nil, ErrScopedEnhancementUnavailable
}
func (*ScopedEnhancementUDPOutcome) UnmarshalJSON([]byte) error {
	return ErrScopedEnhancementUnavailable
}
func (o *ScopedEnhancementUDPOutcome) Lease() *appservice.RuntimeEnhancementExecutionLease {
	if o == nil || o.session == nil {
		return nil
	}
	return o.session.lease
}
func (o *ScopedEnhancementUDPOutcome) Current() bool {
	return o != nil && o.session != nil && o.native != nil && o.native.Current() && o.session.Current() &&
		o.native.Facts().Permit == o.session.facts && o.facts.Query.DNSContextID == o.session.dns.source.DNSContextID
}

func (o *ScopedEnhancementUDPOutcome) CurrentForLearning(ctx context.Context, original appservice.RuntimeEnhancementTargetOutcomeWitness) bool {
	if ctx == nil || ctx.Err() != nil || original == nil {
		return false
	}
	if _, bounded := ctx.Deadline(); !bounded || original != o {
		return original.Current()
	}
	if o == nil || o.session == nil || o.native == nil || !o.native.CurrentForLearning(ctx) {
		return false
	}
	current, _ := o.session.CurrentWithContextFor(ctx, o.session)
	return current && o.native.Facts().Permit == o.session.facts &&
		o.facts.Query.DNSContextID == o.session.dns.source.DNSContextID && ctx.Err() == nil
}
func (o *ScopedEnhancementUDPOutcome) Facts() appservice.RuntimeEnhancementTargetOutcome {
	if o == nil {
		return appservice.RuntimeEnhancementTargetOutcome{}
	}
	f := o.facts
	f.Query.Candidates = append([]routing.ScopedNativeRankCandidate(nil), f.Query.Candidates...)
	f.AdapterChain = append([]string(nil), f.AdapterChain...)
	return f
}
func (o *ScopedEnhancementUDPOutcome) TargetDatagramExchange() (appservice.RuntimeEnhancementTargetDatagramExchange, bool) {
	return o.TargetDatagramProofForLearning(context.Background(), o, "datagram_bidirectional")
}

// The worker may wait only on the same native receipt and under its
// caller's remaining source-check budget. A wrapper cannot use this method
// to authenticate a replacement kind, peer, counter, lease or chain.
func (o *ScopedEnhancementUDPOutcome) TargetDatagramProofForLearning(ctx context.Context, owner appservice.RuntimeEnhancementTargetOutcomeWitness, kind string) (appservice.RuntimeEnhancementTargetDatagramExchange, bool) {
	var empty appservice.RuntimeEnhancementTargetDatagramExchange
	if o == nil || owner != o || o.facts.Kind != kind || !o.CurrentForLearning(ctx, owner) {
		return empty, false
	}
	switch kind {
	case "datagram_bidirectional":
		matched := o.native.Association().MatchedOutcome()
		if !matched.MatchedBidirectionalForLearning(ctx) || o.native != matched && o.native.Facts().Kind != "datagram_windows" {
			return empty, false
		}
		return scopedUDPExchange(matched.Facts()), true
	case routing.TargetFailureQUICInitialTimeout:
		if o.native.VerifiedQUICInitialTimeoutForLearning(ctx) {
			return scopedUDPExchange(o.native.Facts()), true
		}
	case "adapter_error":
		return empty, o.native.ConcreteSetupFailureForLearning(ctx)
	}
	return empty, false
}

func (o *ScopedEnhancementUDPOutcome) DatagramSelectionTicket() *appservice.RuntimeEnhancementTargetSelectionTicket {
	if o == nil || o.native == nil || o.native.Association() == nil {
		return nil
	}
	t, _ := o.native.Association().SelectionTicket().(*appservice.RuntimeEnhancementTargetSelectionTicket)
	return t
}

func (o *ScopedEnhancementUDPOutcome) QUICProgress() func() (uint32, int64, bool) {
	if o == nil {
		return nil
	}
	return o.native.QUICProgress()
}

func (o *ScopedEnhancementUDPOutcome) DatagramWindows() []appservice.RuntimeEnhancementDatagramWindow {
	if o == nil || o.native == nil {
		return nil
	}
	windows := o.native.EstablishedWindows()
	result := make([]appservice.RuntimeEnhancementDatagramWindow, len(windows))
	for i, w := range windows {
		result[i] = appservice.RuntimeEnhancementDatagramWindow{Sequence: w.Sequence, StartedUnixNS: w.StartedUnixNS, ElapsedNS: int64(w.Elapsed), UploadBytes: w.UploadBytes, DownloadBytes: w.DownloadBytes, UploadPackets: w.UploadPackets, DownloadPackets: w.DownloadPackets}
	}
	return result
}

func (o *ScopedEnhancementUDPOutcome) TargetQUICInitialTimeout() (appservice.RuntimeEnhancementTargetDatagramExchange, bool) {
	return o.TargetDatagramProofForLearning(context.Background(), o, routing.TargetFailureQUICInitialTimeout)
}

func scopedUDPExchange(f tunnel.RouteScopedUDPOutcomeFacts) appservice.RuntimeEnhancementTargetDatagramExchange {
	return appservice.RuntimeEnhancementTargetDatagramExchange{AttemptID: f.AttemptID, CandidateIdentity: f.CandidateIdentity,
		StartedAtUnixMS: f.StartedAtUnixMS, ObservedAtUnixMS: f.ObservedAtUnixMS, SentBytes: f.UploadBytes,
		ReceivedBytes: f.DownloadBytes, PeerIP: f.PeerIP, PeerPort: f.PeerPort,
		FirstReplyElapsedMS: f.FirstReplyElapsedMS, QUICInitialState: f.QUICInitialState,
		QUICInitialFallbackUsed: f.QUICInitialFallbackUsed, QUICInitialAttemptCount: f.QUICInitialAttemptCount}
}

func (o *ScopedEnhancementUDPOutcome) TargetDatagramSetupFailed() bool {
	return o != nil && o.facts.Kind == "adapter_error" && o.native.ConcreteSetupFailure()
}

func (s *ScopedEnhancementExecution) ObserveRouteScopedUDPOutcome(native *tunnel.RouteScopedUDPOutcome) {
	s.observeRouteScopedUDPOutcome(native, true)
}
func (s *ScopedEnhancementExecution) observeRouteScopedUDPOutcome(native *tunnel.RouteScopedUDPOutcome, signal bool) {
	if s == nil || native == nil {
		return
	}
	f := native.Facts()
	window := f.Kind == "datagram_windows"
	if window {
		matched := native.Association().MatchedOutcome()
		if !matched.MatchedBidirectional() {
			return
		}
		f = matched.Facts()
	}
	// Association allocation and silence/close carry no target-learning fact.
	// Retain their private slot, not an unlearnable Core transaction competing
	// with this association's unique actual matched reply.
	if f.Kind != "datagram_bidirectional" && f.Kind != "adapter_error" && f.Kind != routing.TargetFailureQUICInitialTimeout {
		if scopedTCPOutcomeQueue.mu.TryLock() {
			if f.Kind == "association_closed" && scopedUDPAssociationReceipt(native.Association()) == nil {
				delete(scopedTCPOutcomeQueue.udpPending, native.Association())
			}
			scopedTCPOutcomeQueue.mu.Unlock()
		}
		if signal {
			select {
			case scopedTCPOutcomeQueue.wake <- struct{}{}:
			default:
			}
		}
		return
	}
	if !native.Current() || !s.Current() {
		if signal {
			select {
			case scopedTCPOutcomeQueue.wake <- struct{}{}:
			default:
			}
		}
		return
	}
	if f.Permit != s.facts || f.Resolution.Network != "udp" {
		return
	}
	infos, found := scopedEnhancementActualCandidateInfos(f.Candidates, f.CandidateIdentity)
	query, ok := scopedEnhancementUDPTargetQuery(f.Resolution, infos, s.dns.source.DNSContextID, f.ObservedAtUnixMS)
	if !found || !ok || query.BindingOrdinal != f.BindingOrdinal {
		return
	}
	o := &ScopedEnhancementUDPOutcome{session: s, native: native, facts: appservice.RuntimeEnhancementTargetOutcome{
		Query: query, CandidateIdentity: f.CandidateIdentity, AttemptID: f.AttemptID, Kind: f.Kind, ErrorKind: f.ErrorKind,
		StartedAtUnixMS: f.StartedAtUnixMS, ObservedAtUnixMS: f.ObservedAtUnixMS,
		UploadBytes: f.UploadBytes, DownloadBytes: f.DownloadBytes, AdapterChain: append([]string(nil), f.AdapterChain...),
		RequestedAddress: f.RequestedAddress, DestinationIsFakeIP: f.Resolution.DestinationIsFakeIP}}
	if chain, ok := native.ObservationCustody().(*scopedEnhancementNativeChainCustody); ok && chain.session == s {
		o.facts.NativeChain = chain
	}
	if !o.Current() || !scopedTCPOutcomeQueue.mu.TryLock() {
		scopedTCPOutcomeQueue.dropped.Add(1)
		if signal {
			select {
			case scopedTCPOutcomeQueue.wake <- struct{}{}:
			default:
			}
		}
		return
	}
	reserved := scopedTCPOutcomeQueue.udpPending[native.Association()] != nil
	if scopedEnhancementOutcomeQueueLengthLocked() >= MaxScopedEnhancementTCPOutcomeQueue && !reserved {
		scopedTCPOutcomeQueue.mu.Unlock()
		scopedTCPOutcomeQueue.dropped.Add(1)
		return
	}
	if !native.Claim() {
		scopedTCPOutcomeQueue.mu.Unlock()
		return
	}
	if reserved {
		delete(scopedTCPOutcomeQueue.udpPending, native.Association())
	}
	scopedTCPOutcomeQueue.udpRows = append(scopedTCPOutcomeQueue.udpRows, o)
	scopedTCPOutcomeQueue.mu.Unlock()
	if !window {
		observedRoutes.recordDatagram(f)
	}
	if signal {
		select {
		case scopedTCPOutcomeQueue.wake <- struct{}{}:
		default:
		}
	}
}

func (o *ScopedEnhancementUDPOutcome) SettleTargetDatagramExchange(exact appservice.RuntimeEnhancementTargetDatagramExchange) {
	if o == nil {
		return
	}
	if o.native == nil {
		return
	}
	f := o.native.Facts()
	if (f.Kind == "datagram_bidirectional" || f.Kind == routing.TargetFailureQUICInitialTimeout) && scopedUDPExchange(f) == exact || f.Kind == "datagram_windows" && scopedUDPExchange(o.native.Association().MatchedOutcome().Facts()) == exact {
		o.settled.Store(true)
	}
}

func (o *ScopedEnhancementUDPOutcome) AcknowledgeCommittedTargetObservation() {
	if o != nil && o.facts.Kind == "adapter_error" {
		o.settled.Store(true)
	}
}

func (o *ScopedEnhancementUDPOutcome) TargetObservationPending() bool {
	return o != nil && o.facts.Kind == "adapter_error" && !o.settled.Load() &&
		!o.session.observationSourceRetired(currentRouteAuthorityOwner.Load()) && time.Now().UnixMilli() < o.TerminalObservationRetryUntilUnixMS()
}
func (o *ScopedEnhancementUDPOutcome) DatagramObservationPending() bool {
	return o != nil && o.native != nil && !o.settled.Load() &&
		(o.facts.Kind == "datagram_bidirectional" || o.facts.Kind == routing.TargetFailureQUICInitialTimeout) &&
		!o.session.observationSourceRetired(currentRouteAuthorityOwner.Load()) && time.Now().UnixMilli() < o.native.Facts().ObservedAtUnixMS+500
}
func (o *ScopedEnhancementUDPOutcome) TerminalObservationRetryUntilUnixMS() int64 {
	if o == nil {
		return 0
	}
	if o.facts.Kind == "adapter_error" {
		return o.facts.ObservedAtUnixMS + 500
	}
	if o.facts.Kind != "datagram_bidirectional" && o.facts.Kind != routing.TargetFailureQUICInitialTimeout {
		return 0
	}
	if o.native != nil && o.native.Facts().Kind == "datagram_windows" {
		return o.native.Facts().ObservedAtUnixMS + 500
	}
	return o.facts.ObservedAtUnixMS + 500
}

func DrainScopedEnhancementUDPOutcomes(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
	return drainScopedEnhancementUDPObservations(limit, false)
}

// DrainScopedEnhancementUDPObservations delivers failures and matched
// exchanges to the existing control worker under the shared outcome budget.
// Exchange readers can still drain only the original reply receipts.
func DrainScopedEnhancementUDPObservations(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
	return drainScopedEnhancementUDPObservations(limit, true)
}

func drainScopedEnhancementUDPObservations(limit int, includeFailures bool) []appservice.RuntimeEnhancementTargetOutcomeWitness {
	if limit <= 0 {
		return nil
	}
	if limit > MaxScopedEnhancementTCPOutcomeDrain {
		limit = MaxScopedEnhancementTCPOutcomeDrain
	}
	if !scopedTCPOutcomeQueue.mu.TryLock() {
		return nil
	}
	pruneScopedUDPRetentionLocked(time.Now().UnixMilli())
	retained := make([]*scopedEnhancementUDPRetention, 0, len(scopedTCPOutcomeQueue.udpPending))
	for _, item := range scopedTCPOutcomeQueue.udpPending {
		retained = append(retained, item)
	}
	scopedTCPOutcomeQueue.mu.Unlock()
	for _, item := range retained {
		if receipt := scopedUDPAssociationReceipt(item.association); receipt != nil && time.Now().UnixMilli()-receipt.Facts().ObservedAtUnixMS < 500 {
			item.session.observeRouteScopedUDPOutcome(receipt, false)
		}
	}
	if !scopedTCPOutcomeQueue.mu.TryLock() {
		return nil
	}
	now := time.Now().UnixMilli()
	rows := make([]*ScopedEnhancementUDPOutcome, 0, min(limit, len(scopedTCPOutcomeQueue.udpRows)))
	kept := scopedTCPOutcomeQueue.udpRows[:0]
	owner := currentRouteAuthorityOwner.Load()
	for _, row := range scopedTCPOutcomeQueue.udpRows {
		if row.session.observationSourceRetired(owner) {
			continue
		}
		failure := row.facts.Kind != "datagram_bidirectional"
		if failure && now >= row.facts.ObservedAtUnixMS+500 {
			continue
		}
		if len(rows) < limit && (includeFailures || !failure) {
			rows = append(rows, row)
		} else {
			kept = append(kept, row)
		}
	}
	clear(scopedTCPOutcomeQueue.udpRows[len(kept):])
	scopedTCPOutcomeQueue.udpRows = kept
	remaining := len(scopedTCPOutcomeQueue.udpRows) != 0
	scopedTCPOutcomeQueue.mu.Unlock()
	if remaining {
		select {
		case scopedTCPOutcomeQueue.wake <- struct{}{}:
		default:
		}
	}
	result := make([]appservice.RuntimeEnhancementTargetOutcomeWitness, 0, len(rows))
	for _, o := range rows {
		if o.Current() {
			result = append(result, o)
		} else if o.native != nil && !o.session.observationSourceRetired(currentRouteAuthorityOwner.Load()) &&
			time.Now().UnixMilli()-o.native.Facts().ObservedAtUnixMS < 500 && scopedTCPOutcomeQueue.mu.TryLock() {
			if scopedEnhancementOutcomeQueueLengthLocked() < MaxScopedEnhancementTCPOutcomeQueue {
				scopedTCPOutcomeQueue.udpRows = append(scopedTCPOutcomeQueue.udpRows, o)
				// A contended row is retried through the controller's pending
				// hint and 50ms backoff. Re-signalling it here would spin.
			}
			scopedTCPOutcomeQueue.mu.Unlock()
		}
	}
	return result
}

// Memory-only hint for the existing controller's 50ms bounded retry. A hint is
// never evidence or permission; drain/Core still revalidate the original fact.
func ScopedEnhancementUDPObservationPending() bool {
	if !scopedTCPOutcomeQueue.mu.TryLock() {
		// A competing drain or producer can own the last wake. Retry the
		// hint on the worker timer rather than assuming the queue is empty.
		return true
	}
	defer scopedTCPOutcomeQueue.mu.Unlock()
	now := time.Now().UnixMilli()
	pruneScopedUDPRetentionLocked(now)
	if len(scopedTCPOutcomeQueue.udpRows) != 0 {
		return true
	}
	for association := range scopedTCPOutcomeQueue.udpPending {
		if receipt := scopedUDPAssociationReceipt(association); receipt != nil && now-receipt.Facts().ObservedAtUnixMS < 500 {
			return true
		}
	}
	return false
}

func scopedEnhancementUDPTargetQuery(r tunnel.RouteResolution, candidates []ScopedEnhancementCandidate, dns string, now int64) (appservice.RuntimeEnhancementTargetQuery, bool) {
	if r.Network != "udp" || dns == "" || len(candidates) == 0 || len(candidates) > routing.MaxRoutePlanCandidates {
		return appservice.RuntimeEnhancementTargetQuery{}, false
	}
	target, err := routeResolutionTarget(r, now)
	binding, ok := tunnel.LookupRouteAuthorityBinding(r)
	if err != nil || !ok {
		return appservice.RuntimeEnhancementTargetQuery{}, false
	}
	q := appservice.RuntimeEnhancementTargetQuery{AutomaticGroupSHA256: scopedCandidateAutomaticGroupDigest(candidates), CandidateWindow: candidates[0].CandidateWindow, SpeedDestination: scopedSpeedPriorDestination(r, dns), Target: target, DNSContextID: dns, RuleSpace: r.RuleSpace,
		BindingOrdinal: binding.BindingOrdinal, RuleFingerprint: r.RuleFingerprint, OriginalAdapter: r.OriginalAdapter,
		RuleProviderSemanticSHA256: binding.RuleProviderSemanticSHA256}
	for _, c := range candidates {
		q.Candidates = append(q.Candidates, routing.ScopedNativeRankCandidate{Identity: c.Identity, Direction: c.Direction, SemanticSHA256: c.SemanticSHA256})
		if c.Original {
			q.OriginalCandidateIdentity = c.Identity
		}
	}
	return q, q.OriginalCandidateIdentity != ""
}

func init() {
	// This pure hint only avoids additional matching when no normal scoped UDP
	// lane exists. It grants no authority; the real occurrence/permit still does.
	tunnel.SetRouteScopedUDPLaneProbe(func() bool {
		set := installedScopedEnhancements.Load()
		if set == nil {
			return false
		}
		for _, s := range set.sessions {
			if s.hasScopedUDPLane() {
				return true
			}
		}
		return false
	})
}

func (s *ScopedEnhancementExecution) hasScopedUDPLane() bool {
	return s != nil && !s.retired.Load() && s.selectionLearner() != nil && len(s.networks["udp"].branches) != 0
}

// Observation admission is independent from transport continuation. Expired
// source/consent drops learning, not an already admitted QUIC socket.
func (s *ScopedEnhancementExecution) AdmitRouteScopedUDPAssociation(a *tunnel.RouteScopedUDPAssociation) bool {
	if s == nil || a == nil || s.selectionLearner() == nil || !s.Current() || !a.NativeCurrent() || a.Facts().Permit != s.facts || time.Now().UnixMilli() >= s.binding.ValidUntilUnixMS || !scopedTCPOutcomeQueue.mu.TryLock() {
		return false
	}
	defer scopedTCPOutcomeQueue.mu.Unlock()
	pruneScopedUDPRetentionLocked(time.Now().UnixMilli())
	if scopedEnhancementOutcomeQueueLengthLocked() >= MaxScopedEnhancementTCPOutcomeQueue {
		return false
	}
	if scopedTCPOutcomeQueue.udpPending == nil {
		scopedTCPOutcomeQueue.udpPending = make(map[*tunnel.RouteScopedUDPAssociation]*scopedEnhancementUDPRetention)
	}
	scopedTCPOutcomeQueue.udpPending[a] = &scopedEnhancementUDPRetention{session: s, association: a, until: s.binding.ValidUntilUnixMS}
	return true
}
