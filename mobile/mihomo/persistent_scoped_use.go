package mihomo

import (
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

type nativePersistentScopedFlow struct {
	permit     *nativePersistentScopedPermit
	execution  *appservice.RuntimePersistentRepairScopedExecutionLease
	collection *appservice.RuntimePersistentRepairScopedExecutionCollection
	epoch      uint64
	native     *tunnel.RouteScopedTCPFlow
	settled    atomic.Bool
	use        atomic.Pointer[nativePersistentScopedUse]
}
type nativePersistentScopedUse struct {
	flow   *nativePersistentScopedFlow
	native *tunnel.RouteScopedTCPOutcome
	facts  appservice.RuntimePersistentRepairScopedUseFacts
}

var persistentScopedUses = struct {
	mu   sync.Mutex
	rows map[*tunnel.RouteScopedTCPFlow]*nativePersistentScopedFlow
}{rows: map[*tunnel.RouteScopedTCPFlow]*nativePersistentScopedFlow{}}

var persistentScopedObservationSequence atomic.Uint64
var persistentScopedObservationAcknowledged atomic.Uint64

func signalRuntimePersistentScopedObservation(n *tunnel.RouteObservedTargetMatch) {
	h := installedPersistentScopedHolder.Load()
	if n == nil || n.SettledTCPAttempt() == nil || h == nil || len(h.bindings) == 0 || h.bindings[0].owner != currentRouteAuthorityOwner.Load() {
		return
	}
	// Only a relevant genuine original occurrence requests source maintenance.
	// Unrelated ordinary traffic cannot repeatedly recapture every persistent
	// recipe. This bounded read performs no Core callback, lookup or I/O.
	f := n.Facts()
	related := false
	for _, b := range h.bindings {
		r := b.record.Reviewed.Rule
		actual := f.Binding
		if actual.BindingOrdinal != r.BindingOrdinal || actual.RuleSpace != r.RuleSpace || actual.RuleIndex != r.RuleIndex || actual.RuleFingerprint != r.RuleFingerprint || actual.OriginalAdapter != r.OriginalAdapter {
			continue
		}
		if persistentScopedDomainDeclaration(b, f.Resolution) {
			related = true
			break
		}
	}
	if !related {
		return
	}
	persistentScopedObservationSequence.Add(1)
	select {
	case scopedTCPOutcomeQueue.wake <- struct{}{}:
	default:
	}
}
func RuntimePersistentRepairScopedObservationSequence() uint64 {
	return persistentScopedObservationSequence.Load()
}
func RuntimePersistentRepairScopedObservationPending() bool {
	return persistentScopedObservationSequence.Load() > persistentScopedObservationAcknowledged.Load()
}
func AcknowledgeRuntimePersistentRepairScopedObservation(sequence uint64) {
	for {
		old := persistentScopedObservationAcknowledged.Load()
		if sequence <= old || sequence > persistentScopedObservationSequence.Load() {
			return
		}
		if persistentScopedObservationAcknowledged.CompareAndSwap(old, sequence) {
			return
		}
	}
}

func (*nativePersistentScopedPermit) RequiresRouteScopedFirstWriteFence() bool      { return true }
func (*nativePersistentScopedPermit) RequiresRouteScopedActualDestinationIP() bool  { return true }
func (*nativePersistentScopedPermit) RetainRouteScopedTCPPrebusinessOutcomes() bool { return true }
func (p *nativePersistentScopedPermit) AdmitRouteScopedTCPFlow(flow *tunnel.RouteScopedTCPFlow) bool {
	if p == nil || flow == nil || !p.Current() || !flow.NativeCurrent() {
		return false
	}
	l := p.execution.Load()
	h := installedPersistentScopedHolder.Load()
	f := flow.Facts()
	if l == nil || h == nil || !h.owns(p, l) || f.Permit != p.facts || f.StartedAtUnixMS >= l.ValidUntilUnixMS() || !persistentScopedUses.mu.TryLock() {
		return false
	}
	defer persistentScopedUses.mu.Unlock()
	now := time.Now().UnixMilli()
	for native, old := range persistentScopedUses.rows {
		if old.settled.Load() || native.ClosedAtUnixMS() > 0 && now-native.ClosedAtUnixMS() >= 500 {
			delete(persistentScopedUses.rows, native)
		}
	}
	if len(persistentScopedUses.rows) >= 128 || persistentScopedUses.rows[flow] != nil {
		return false
	}
	persistentScopedUses.rows[flow] = &nativePersistentScopedFlow{permit: p, execution: l, collection: h.core, epoch: h.binding.Epoch, native: flow}
	return true
}
func (p *nativePersistentScopedPermit) ObserveRouteScopedTCPFlowOutcome(o *tunnel.RouteScopedTCPOutcome) {
	if p != nil && o != nil && o.EstablishedFlow() != nil && o.Facts().Kind == "transport_closed" {
		select {
		case scopedTCPOutcomeQueue.wake <- struct{}{}:
		default:
		}
	}
}
func (*nativePersistentScopedPermit) ObserveRouteScopedTCPOutcome(*tunnel.RouteScopedTCPOutcome) {}
func (w *nativePersistentScopedUse) Execution() *appservice.RuntimePersistentRepairScopedExecutionLease {
	if w == nil || w.flow == nil {
		return nil
	}
	return w.flow.execution
}
func (w *nativePersistentScopedUse) ScopedUseCollection() *appservice.RuntimePersistentRepairScopedExecutionCollection {
	if w == nil || w.flow == nil {
		return nil
	}
	return w.flow.collection
}
func (w *nativePersistentScopedUse) Facts() appservice.RuntimePersistentRepairScopedUseFacts {
	if w == nil {
		return appservice.RuntimePersistentRepairScopedUseFacts{}
	}
	return persistentScopedDetached(w.facts)
}
func (*nativePersistentScopedUse) MarshalJSON() ([]byte, error) {
	return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
}
func (w *nativePersistentScopedUse) NativeCurrent() bool {
	if w == nil || w.flow == nil || w.native == nil || w.flow.settled.Load() || w.flow.permit == nil || w.flow.native == nil || w.flow.native.TerminalOutcome() != w.native || w.native.EstablishedFlow() != w.flow.native || !w.flow.permit.binding.physicalCurrent() || !w.native.Current() {
		return false
	}
	f := w.native.Facts()
	return f.Kind == "transport_closed" && f.Permit == w.flow.permit.facts && f.AttemptID == w.facts.AttemptReference && f.BindingOrdinal == w.facts.Rule.BindingOrdinal && f.RequestedAddress == w.facts.DestinationIP && reflect.DeepEqual(f.AdapterChain, w.facts.AdapterChain)
}

// DrainRuntimePersistentRepairScopedUses keeps the original nil-on-contention contract.
func DrainRuntimePersistentRepairScopedUses(limit int) []appservice.RuntimePersistentRepairScopedUseWitness {
	rows, _ := DrainRuntimePersistentRepairScopedUsesWithStatus(limit)
	return rows
}

// DrainRuntimePersistentRepairScopedUsesWithStatus distinguishes a busy queue from an empty
// observation read. Busy means only the original queue mutex was not acquired;
// no receipt, authority, timestamp or durable acknowledgement is changed.
func DrainRuntimePersistentRepairScopedUsesWithStatus(limit int) ([]appservice.RuntimePersistentRepairScopedUseWitness, bool) {
	if limit <= 0 {
		return nil, false
	}
	if !persistentScopedUses.mu.TryLock() {
		return nil, true
	}
	defer persistentScopedUses.mu.Unlock()
	rows := make([]appservice.RuntimePersistentRepairScopedUseWitness, 0, min(limit, 128))
	now := time.Now().UnixMilli()
	for native, flow := range persistentScopedUses.rows {
		if flow == nil || flow.settled.Load() {
			delete(persistentScopedUses.rows, native)
			continue
		}
		o := native.TerminalOutcome()
		if o == nil {
			continue
		}
		f := o.Facts()
		if now-f.ObservedAtUnixMS >= 500 {
			delete(persistentScopedUses.rows, native)
			continue
		}
		use := flow.use.Load()
		if use == nil {
			r := flow.execution.Record()
			target, err := routeResolutionTarget(f.Resolution, f.StartedAtUnixMS)
			if r == nil || err != nil || f.Kind != "transport_closed" || f.Permit != flow.permit.facts {
				continue
			}
			outcome := "stream_complete"
			if f.CloseFailed || f.ErrorKind != "" {
				outcome = "stream_error"
			}
			use = &nativePersistentScopedUse{flow: flow, native: o, facts: appservice.RuntimePersistentRepairScopedUseFacts{AttemptReference: f.AttemptID, RecordID: r.ID, RecordRevision: r.Revision, ActivationRevision: flow.execution.ActivationRevision(), CollectionEpoch: flow.epoch, RecordSHA256: r.IdentitySHA256, Publication: flow.execution.Publication(), Rule: r.Reviewed.Rule, Target: target.Identity, DestinationIP: f.RequestedAddress, DestinationIsFakeIP: f.DestinationIsFakeIP, AdapterChain: append([]string(nil), f.AdapterChain...), StartedAtUnixMS: f.StartedAtUnixMS, EndedAtUnixMS: f.ObservedAtUnixMS, UploadBytes: f.UploadBytes, DownloadBytes: f.DownloadBytes, Outcome: outcome}}
			flow.use.CompareAndSwap(nil, use)
			use = flow.use.Load()
		}
		if len(rows) < min(limit, 128) {
			rows = append(rows, use)
		}
	}
	return rows, false
}
func AcknowledgeRuntimePersistentRepairScopedUses(rows []appservice.RuntimePersistentRepairScopedUseWitness, result appservice.RuntimePersistentRepairScopedUseReportResult) {
	for _, row := range rows {
		w, ok := row.(*nativePersistentScopedUse)
		if !ok || w == nil || w.flow == nil {
			continue
		}
		for _, ref := range result.AcceptedAttemptReferences {
			if ref == w.facts.AttemptReference {
				w.flow.settled.Store(true)
			}
		}
	}
}
func RuntimePersistentRepairScopedUsesPending(rows []appservice.RuntimePersistentRepairScopedUseWitness) bool {
	for _, row := range rows {
		if w, ok := row.(*nativePersistentScopedUse); ok && w != nil && w.flow != nil && !w.flow.settled.Load() && time.Now().UnixMilli()-w.facts.EndedAtUnixMS < 500 {
			return true
		}
	}
	return false
}
