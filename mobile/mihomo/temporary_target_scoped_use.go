package mihomo

import (
	"net/netip"
	"reflect"
	"sync/atomic"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// An actual native flow reserves its terminal slot before relay. The existing
// worker wake/queue owns these rows; a late Close never allocates routing rights.
type nativeTemporaryScopedFlow struct {
	permit  *nativeTemporaryScopedPermit
	choice  *nativeTemporaryScopedChoice
	native  *tunnel.RouteScopedTCPFlow
	settled atomic.Bool
	use     atomic.Pointer[nativeTemporaryScopedUse]
}

var temporaryScopedUses = repairTerminals[nativeTemporaryScopedFlow]{
	slots: make([]atomic.Pointer[nativeTemporaryScopedFlow], MaxScopedEnhancementTCPOutcomeQueue),
	state: func(row *nativeTemporaryScopedFlow) (*tunnel.RouteScopedTCPFlow, bool) {
		return row.native, row.settled.Load()
	},
}

type nativeTemporaryScopedUse struct {
	flow   *nativeTemporaryScopedFlow
	native *tunnel.RouteScopedTCPOutcome
	facts  appservice.RuntimeTemporaryTargetScopedUseFacts
}

var temporaryScopedObservationSequence atomic.Uint64
var temporaryScopedObservationAcknowledged atomic.Uint64

// The original real winner is already atomically settled. A bounded signal
// grants no allocation and carries no replacement Metadata/UID/route facts.
func signalRuntimeTemporaryTargetObservation(native *tunnel.RouteObservedTargetMatch) {
	holder := installedTemporaryScopedHolder.Load()
	if native == nil || native.SettledTCPAttempt() == nil || holder == nil || holder.owner != currentRouteAuthorityOwner.Load() || holder.dns == nil || holder.dns.revoked.Load() {
		return
	}
	// An installed empty collection acknowledges inactivity. Only a collection
	// with a pending slot or an executable lease has a target to refresh.
	if len(holder.slots) == 0 && len(holder.leases) == 0 {
		return
	}
	temporaryScopedObservationSequence.Add(1)
	select {
	case scopedTCPOutcomeQueue.wake <- struct{}{}:
	default:
	}
}
func RuntimeTemporaryTargetObservationSequence() uint64 {
	return temporaryScopedObservationSequence.Load()
}
func RuntimeTemporaryTargetObservationPending() bool {
	return temporaryScopedObservationSequence.Load() > temporaryScopedObservationAcknowledged.Load()
}
func AcknowledgeRuntimeTemporaryTargetObservation(sequence uint64) {
	for {
		old := temporaryScopedObservationAcknowledged.Load()
		if sequence <= old || sequence > temporaryScopedObservationSequence.Load() {
			return
		}
		if temporaryScopedObservationAcknowledged.CompareAndSwap(old, sequence) {
			return
		}
	}
}

func (*nativeTemporaryScopedUse) MarshalJSON() ([]byte, error) {
	return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
}
func (*nativeTemporaryScopedUse) UnmarshalJSON([]byte) error {
	return appservice.ErrRuntimeTemporaryTargetRouteSource
}
func (u *nativeTemporaryScopedUse) Execution() *appservice.RuntimeTemporaryTargetScopedExecutionLease {
	if u == nil || u.flow == nil {
		return nil
	}
	return u.flow.choice.lease
}
func (u *nativeTemporaryScopedUse) Facts() appservice.RuntimeTemporaryTargetScopedUseFacts {
	if u == nil {
		return appservice.RuntimeTemporaryTargetScopedUseFacts{}
	}
	f := u.facts
	f.AdapterChain = append([]string(nil), f.AdapterChain...)
	return f
}

// Observation retains the original allocated source after metadata expiry or
// revoke. It never calls Execution.Current/Grant.Current or renews allocation.
func (u *nativeTemporaryScopedUse) NativeCurrent() bool {
	if u == nil || u.flow == nil || u.native == nil || u.flow.settled.Load() || u.flow.permit == nil || u.flow.choice == nil || u.flow.choice.lease == nil ||
		u.flow.native == nil || u.flow.native.TerminalOutcome() != u.native || u.native.EstablishedFlow() != u.flow.native ||
		!u.flow.permit.prepared.nativeAllocatedSourceCurrent() || !u.native.Current() {
		return false
	}
	f := u.native.Facts()
	branch := u.flow.permit.prepared.branches[u.flow.choice.candidate.CandidateReference]
	return f.Permit == u.flow.permit.facts && f.AttemptID == u.facts.AttemptReference && f.Kind == "transport_closed" &&
		branch != nil && f.CandidateIdentity == branch.CandidateIdentity() &&
		reflect.DeepEqual(f.AdapterChain, u.flow.choice.candidate.NativeChain.AdapterChain)
}

func (*nativeTemporaryScopedPermit) RequiresRouteScopedFirstWriteFence() bool { return true }
func (p *nativeTemporaryScopedPermit) FixedRouteScopedDestinationIP() netip.Addr {
	if p != nil {
		if c := p.choice.Load(); c != nil {
			return c.address
		}
	}
	return netip.Addr{}
}
func (*nativeTemporaryScopedPermit) RetainRouteScopedTCPPrebusinessOutcomes() bool { return true }

// Only observation admission may retry on later activity of this same
// socket. No redial, replay, new actor or extension of the original window.
func (*nativeTemporaryScopedPermit) RetryRouteScopedTCPFlowObservation() bool { return true }
func (p *nativeTemporaryScopedPermit) AdmitRouteScopedTCPFlow(native *tunnel.RouteScopedTCPFlow) bool {
	if p == nil || native == nil || !p.Current() || !native.NativeCurrent() {
		return false
	}
	choice := p.choice.Load()
	if choice == nil {
		return false
	}
	candidate := choice.candidate
	branch := p.prepared.branches[candidate.CandidateReference]
	f := native.Facts()
	if branch == nil || f.Permit != p.facts || f.CandidateIdentity != branch.CandidateIdentity() ||
		!reflect.DeepEqual(f.AdapterChain, candidate.NativeChain.AdapterChain) || f.StartedAtUnixMS >= choice.lease.ValidUntilUnixMS() {
		return false
	}
	return temporaryScopedUses.reserve(&nativeTemporaryScopedFlow{permit: p, native: native, choice: choice})
}

// A Close only signals the same existing worker. The terminal raw pointer is
// published by the actual socket and remains reserved until its exact ACK.
func (p *nativeTemporaryScopedPermit) ObserveRouteScopedTCPFlowOutcome(native *tunnel.RouteScopedTCPOutcome) {
	if p == nil || native == nil || native.EstablishedFlow() == nil || native.Facts().Kind != "transport_closed" {
		return
	}
	select {
	case scopedTCPOutcomeQueue.wake <- struct{}{}:
	default:
	}
}
func (*nativeTemporaryScopedPermit) ObserveRouteScopedTCPOutcome(*tunnel.RouteScopedTCPOutcome) {}

// DrainRuntimeTemporaryTargetScopedUses keeps the original nil-on-contention contract.
func DrainRuntimeTemporaryTargetScopedUses(limit int) []appservice.RuntimeTemporaryTargetScopedUseWitness {
	rows, _ := DrainRuntimeTemporaryTargetScopedUsesWithStatus(limit)
	return rows
}

// DrainRuntimeTemporaryTargetScopedUsesWithStatus distinguishes a busy queue from an empty
// observation read. Busy means only the original queue mutex was not acquired;
// no receipt, authority, timestamp or durable acknowledgement is changed.
func DrainRuntimeTemporaryTargetScopedUsesWithStatus(limit int) ([]appservice.RuntimeTemporaryTargetScopedUseWitness, bool) {
	if limit <= 0 {
		return nil, false
	}
	if !temporaryScopedUses.mu.TryLock() {
		return nil, true
	}
	defer temporaryScopedUses.mu.Unlock()
	limit = min(limit, 128)
	var rows []appservice.RuntimeTemporaryTargetScopedUseWitness
	temporaryScopedUses.closed(func(flow *nativeTemporaryScopedFlow, o *tunnel.RouteScopedTCPOutcome) bool {
		f := o.Facts()
		use := flow.use.Load()
		if use == nil {
			record := flow.choice
			if record == nil || f.Kind != "transport_closed" || f.Permit != flow.permit.facts {
				return true
			}
			use = &nativeTemporaryScopedUse{flow: flow, native: o, facts: appservice.RuntimeTemporaryTargetScopedUseFacts{SchemaVersion: 1,
				AttemptReference: f.AttemptID, RecordID: record.recordID, RecordRevision: record.revision, RecordSHA256: record.digest,
				StartedAtUnixMS: f.StartedAtUnixMS, SettledAtUnixMS: f.ObservedAtUnixMS, DialOutcome: "returned_connection", CandidateReference: flow.choice.candidate.CandidateReference,
				AdapterChain: append([]string(nil), f.AdapterChain...), OriginalDestinationIP: f.Resolution.OriginalDestinationIP, DestinationIP: f.RequestedAddress,
				DestinationIsFakeIP: f.DestinationIsFakeIP, UploadBytes: f.UploadBytes, DownloadBytes: f.DownloadBytes}}
			flow.use.CompareAndSwap(nil, use)
			use = flow.use.Load()
		}
		// Native/source validation runs outside the queue lock on the control
		// consumer and Core. Dequeue never rebases receipt times or identities.
		rows = append(rows, use)
		return len(rows) < limit
	})
	return rows, false
}

func AcknowledgeRuntimeTemporaryTargetScopedUses(rows []appservice.RuntimeTemporaryTargetScopedUseWitness, result appservice.RuntimeTemporaryTargetScopedUseReportResult) {
	for i, row := range rows {
		use, ok := row.(*nativeTemporaryScopedUse)
		if !ok || use == nil || use.flow == nil || i >= len(result.Receipts) {
			continue
		}
		r := result.Receipts[i]
		if r.AttemptReference == use.facts.AttemptReference && (r.Disposition == "accepted" || r.Disposition == "duplicate") {
			use.flow.settled.Store(true)
		}
	}
}

func RuntimeTemporaryTargetScopedUsesPending(rows []appservice.RuntimeTemporaryTargetScopedUseWitness) bool {
	for _, row := range rows {
		if use, ok := row.(*nativeTemporaryScopedUse); ok && use != nil && use.flow != nil &&
			!use.flow.settled.Load() && use.flow.native.ClosedObservationWithin(repairUseRetention) {
			return true
		}
	}
	return false
}
