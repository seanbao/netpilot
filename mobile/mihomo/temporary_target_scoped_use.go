package mihomo

import (
	"net/netip"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// An actual native flow reserves its terminal slot before relay. The existing
// worker wake/queue owns these rows; a late Close never allocates routing rights.
type nativeTemporaryScopedFlow struct {
	permit    *nativeTemporaryScopedPermit
	execution *appservice.RuntimeTemporaryTargetScopedExecutionLease
	native    *tunnel.RouteScopedTCPFlow
	candidate appservice.RuntimeTemporaryTargetScopedCandidate
	settled   atomic.Bool
	use       atomic.Pointer[nativeTemporaryScopedUse]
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
	return u.flow.execution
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
	if u == nil || u.flow == nil || u.native == nil || u.flow.settled.Load() || u.flow.permit == nil || u.flow.execution == nil ||
		u.flow.native == nil || u.flow.native.TerminalOutcome() != u.native || u.native.EstablishedFlow() != u.flow.native ||
		!u.flow.permit.prepared.nativeAllocatedSourceCurrent() || !u.native.Current() {
		return false
	}
	f := u.native.Facts()
	branch := u.flow.permit.prepared.branches[u.flow.candidate.CandidateReference]
	return f.Permit == u.flow.permit.facts && f.AttemptID == u.facts.AttemptReference && f.Kind == "transport_closed" &&
		branch != nil && f.CandidateIdentity == branch.CandidateIdentity() &&
		reflect.DeepEqual(f.AdapterChain, u.flow.candidate.NativeChain.AdapterChain)
}

func (*nativeTemporaryScopedPermit) RequiresRouteScopedFirstWriteFence() bool { return true }
func (p *nativeTemporaryScopedPermit) FixedRouteScopedDestinationIP() netip.Addr {
	if p == nil || p.execution.Load() == nil {
		return netip.Addr{}
	}
	r := p.execution.Load().Record()
	if r == nil || len(r.Source.VerifiedAddresses) != 1 {
		return netip.Addr{}
	}
	address, _ := netip.ParseAddr(r.Source.VerifiedAddresses[0].Address)
	return address
}
func (*nativeTemporaryScopedPermit) RetainRouteScopedTCPPrebusinessOutcomes() bool { return true }

func (p *nativeTemporaryScopedPermit) AdmitRouteScopedTCPFlow(native *tunnel.RouteScopedTCPFlow) bool {
	if p == nil || native == nil || !p.Current() || !native.NativeCurrent() {
		return false
	}
	execution := p.execution.Load()
	if execution == nil {
		return false
	}
	record := execution.Record()
	if record == nil || record.Source.SelectedCandidate == nil {
		return false
	}
	candidate := *record.Source.SelectedCandidate
	branch := p.prepared.branches[candidate.CandidateReference]
	f := native.Facts()
	if branch == nil || f.Permit != p.facts || f.CandidateIdentity != branch.CandidateIdentity() ||
		!reflect.DeepEqual(f.AdapterChain, candidate.NativeChain.AdapterChain) || f.StartedAtUnixMS >= execution.ValidUntilUnixMS() || !scopedTCPOutcomeQueue.mu.TryLock() {
		return false
	}
	defer scopedTCPOutcomeQueue.mu.Unlock()
	now := time.Now().UnixMilli()
	if scopedTCPOutcomeQueue.temporary == nil {
		scopedTCPOutcomeQueue.temporary = make(map[*tunnel.RouteScopedTCPFlow]*nativeTemporaryScopedFlow)
	}
	for n, old := range scopedTCPOutcomeQueue.temporary {
		if old.settled.Load() || n.ClosedAtUnixMS() > 0 && now-n.ClosedAtUnixMS() >= 300_000 {
			delete(scopedTCPOutcomeQueue.temporary, n)
		}
	}
	if scopedEnhancementOutcomeQueueLengthLocked() >= MaxScopedEnhancementTCPOutcomeQueue {
		return false
	}
	scopedTCPOutcomeQueue.temporary[native] = &nativeTemporaryScopedFlow{permit: p, execution: execution, native: native, candidate: candidate}
	return true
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
	if !scopedTCPOutcomeQueue.mu.TryLock() {
		return nil, true
	}
	defer scopedTCPOutcomeQueue.mu.Unlock()
	rows := make([]appservice.RuntimeTemporaryTargetScopedUseWitness, 0, min(limit, 128))
	now := time.Now().UnixMilli()
	for native, flow := range scopedTCPOutcomeQueue.temporary {
		if flow == nil || flow.settled.Load() {
			delete(scopedTCPOutcomeQueue.temporary, native)
			continue
		}
		o := native.TerminalOutcome()
		if o == nil {
			continue
		}
		// The same control worker retries only until original Close+500ms.
		// A retry cannot rebase Close or issue a replacement event.
		if now-o.Facts().ObservedAtUnixMS >= 500 {
			delete(scopedTCPOutcomeQueue.temporary, native)
			continue
		}
		use := flow.use.Load()
		if use == nil {
			f := o.Facts()
			record := flow.execution.Record()
			if record == nil || f.Kind != "transport_closed" || f.Permit != flow.permit.facts {
				continue
			}
			use = &nativeTemporaryScopedUse{flow: flow, native: o, facts: appservice.RuntimeTemporaryTargetScopedUseFacts{SchemaVersion: 1,
				AttemptReference: f.AttemptID, RecordID: record.RecordID, RecordRevision: record.Revision, RecordSHA256: record.IdentitySHA256,
				StartedAtUnixMS: f.StartedAtUnixMS, SettledAtUnixMS: f.ObservedAtUnixMS, DialOutcome: "returned_connection", CandidateReference: flow.candidate.CandidateReference,
				AdapterChain: append([]string(nil), f.AdapterChain...), OriginalDestinationIP: f.Resolution.OriginalDestinationIP, DestinationIP: f.RequestedAddress,
				DestinationIsFakeIP: f.DestinationIsFakeIP, UploadBytes: f.UploadBytes, DownloadBytes: f.DownloadBytes}}
			flow.use.CompareAndSwap(nil, use)
			use = flow.use.Load()
		}
		// Native/source validation runs outside the queue lock on the control
		// consumer and Core. Dequeue never rebases receipt times or identities.
		if len(rows) < min(limit, 128) {
			rows = append(rows, use)
		}
	}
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
	now := time.Now().UnixMilli()
	for _, row := range rows {
		if use, ok := row.(*nativeTemporaryScopedUse); ok && use != nil && use.flow != nil && !use.flow.settled.Load() && now-use.facts.SettledAtUnixMS < 500 {
			return true
		}
	}
	return false
}
