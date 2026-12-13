package mihomo

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

var ErrTemporaryScopedCollectionConflict = errors.New("temporary scoped route: native holder changed")

// Only Core's opaque full collection supplies the epoch/empty acknowledgement.
// Detached desired records, arbitrary epochs and serialized handles cannot
// publish an installation or select a native adapter.
type TemporaryTargetScopedExecutionCollection struct{ private *nativeTemporaryScopedHolder }
type nativeTemporaryScopedHolder struct {
	core      *appservice.RuntimeTemporaryTargetScopedExecutionCollection
	stateCore *appservice.RuntimeTemporaryTargetScopedStateCollection
	slots     []appservice.RuntimeTemporaryTargetScopedStateSlot
	expected  *nativeTemporaryScopedHolder
	binding   appservice.RuntimeTemporaryTargetScopedExecutionCollectionBinding
	leases    []*appservice.RuntimeTemporaryTargetScopedExecutionLease
	prepared  []*nativeTemporaryScopedPreparation
	owner     *routeAuthorityOwner
	dns       *dnsCaptureState
	native    *routeNativeInspectionSession
	reference string
	installed atomic.Bool
	retired   atomic.Bool
}
type nativeTemporaryScopedInstallation struct {
	holder    *nativeTemporaryScopedHolder
	facts     appservice.RuntimeTemporaryTargetScopedInstallationFacts
	installed []*appservice.RuntimeTemporaryTargetScopedExecutionLease
}

var installedTemporaryScopedHolder atomic.Pointer[nativeTemporaryScopedHolder]
var temporaryScopedInstallMu sync.Mutex
var temporaryScopedInstallSequence atomic.Uint64

func signalScopedLeaseMaintenance() {
	select {
	case scopedTCPOutcomeQueue.wake <- struct{}{}:
	default:
	}
}

func (TemporaryTargetScopedExecutionCollection) MarshalJSON() ([]byte, error) {
	return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
}
func (*TemporaryTargetScopedExecutionCollection) UnmarshalJSON([]byte) error {
	return appservice.ErrRuntimeTemporaryTargetRouteSource
}
func (c *TemporaryTargetScopedExecutionCollection) Installed() bool {
	return c != nil && c.private != nil && c.private.installed.Load() && !c.private.retired.Load() && installedTemporaryScopedHolder.Load() == c.private
}
func TemporaryTargetScopedExecutionRegistryEmpty() bool {
	return installedTemporaryScopedHolder.Load() == nil
}

// Scheduler metadata from this actual owned installation, never from a DTO.
// Renewing before this deadline prepares new Core/native leases; it does not
// alter a saved directive or grant permission for any business request.
func (c *TemporaryTargetScopedExecutionCollection) RenewalDeadlineUnixMS() int64 {
	if c == nil || c.private == nil || len(c.private.leases) == 0 || !c.private.nativeCurrent() || !c.private.authorityCurrent() {
		return 0
	}
	h := c.private
	until := min(h.binding.ValidUntilUnixMS, h.native.header.ValidUntilUnixMS)
	for _, lease := range h.leases {
		if lease == nil || !lease.Current() {
			return 0
		}
		until = min(until, lease.ValidUntilUnixMS())
	}
	return until
}

func (h *nativeTemporaryScopedHolder) sourceCurrent() bool {
	if h == nil || h.owner == nil || h.dns == nil || h.native == nil || h.dns.revoked.Load() || h.retired.Load() ||
		time.Now().UnixMilli() < h.native.header.IssuedAtUnixMS || time.Now().UnixMilli() >= h.native.header.ValidUntilUnixMS ||
		time.Now().Before(h.native.created) || !time.Now().Before(h.native.deadline) ||
		!ruleauthority.IsCurrent(h.native.header.Source) || !operations.TryLock() {
		return false
	}
	defer operations.Unlock()
	installed := h.installed.Load() && installedTemporaryScopedHolder.Load() == h
	if currentRouteAuthorityOwner.Load() != h.owner || dnsCapture != h.dns || !installed && currentRouteNativeInspection != h.native || h.native.revoked ||
		h.native.catalog != currentRouteAuthorityRead || h.native.owner != h.owner || h.owner.OwnerEpoch != h.binding.Publication.OwnerEpoch ||
		h.native.header.CaptureID != h.binding.CaptureID || h.native.header.CatalogCaptureID != h.binding.CatalogCaptureID ||
		h.native.header.Source != (ruleauthority.Source{NativeEpoch: h.binding.Publication.NativeEpoch, RuleRevision: h.binding.Publication.RuleRevision, ProxyRevision: h.binding.Publication.ProxyRevision}) ||
		h.owner.ArtifactSHA256 != h.binding.Publication.ArtifactSHA256 || h.owner.RuntimeToken != dnsRuntimeToken || h.owner.ArtifactSHA256 != dnsLoadedArtifactSHA256 {
		return false
	}
	if !state.mu.TryRLock() {
		return false
	}
	valid := state.initialized && state.configLoaded && state.tun == h.owner.tun
	state.mu.RUnlock()
	return valid
}
func (h *nativeTemporaryScopedHolder) allocationCurrent() bool {
	return h != nil && h.installed.Load() && installedTemporaryScopedHolder.Load() == h && h.sourceCurrent() && h.authorityCurrent()
}
func (h *nativeTemporaryScopedHolder) authorityCurrent() bool {
	if h == nil {
		return false
	}
	if h.stateCore != nil {
		return h.stateCore.Current()
	}
	return h.core != nil && h.core.Current()
}
func (h *nativeTemporaryScopedHolder) allocationCurrentFor(permit *nativeTemporaryScopedPermit, lease *appservice.RuntimeTemporaryTargetScopedExecutionLease) bool {
	return h.allocationReadStatusFor(permit, lease) == appservice.RuntimeScopedCurrentReady
}
func (h *nativeTemporaryScopedHolder) allocationReadStatusFor(permit *nativeTemporaryScopedPermit, lease *appservice.RuntimeTemporaryTargetScopedExecutionLease) appservice.RuntimeScopedCurrentStatus {
	// The complete cohort authenticates publication/empty ACK. Future sockets
	// consume their original exact target-slot lease. Another target's change
	// or metadata deadline cannot revoke this independent target's custody.
	if h == nil || !h.installed.Load() || installedTemporaryScopedHolder.Load() != h || !h.owns(permit, lease) || !h.sourceCurrent() {
		return appservice.RuntimeScopedCurrentUnavailable
	}
	return lease.CurrentReadStatus()
}
func (h *nativeTemporaryScopedHolder) owns(permit *nativeTemporaryScopedPermit, lease *appservice.RuntimeTemporaryTargetScopedExecutionLease) bool {
	if h == nil || permit == nil || lease == nil {
		return false
	}
	for i, p := range h.prepared {
		if p != nil && p.permit == permit && i < len(h.leases) && h.leases[i] == lease {
			return true
		}
	}
	return false
}
func (h *nativeTemporaryScopedHolder) nativeCurrent() bool {
	if h == nil || !h.installed.Load() || installedTemporaryScopedHolder.Load() != h || !h.sourceCurrent() {
		return false
	}
	return installedTemporaryScopedHolder.Load() == h && !h.retired.Load()
}

func PrepareTemporaryTargetScopedExecutionCollection(ctx context.Context, core *appservice.RuntimeTemporaryTargetScopedExecutionCollection) (*TemporaryTargetScopedExecutionCollection, error) {
	if ctx == nil || ctx.Err() != nil || core == nil || !core.Current() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return prepareTemporaryTargetScopedHolder(ctx, core, nil, core.Binding(), core.Leases(), nil, nil)
}

// Distinct Core STATE authority proves all desired current slots, including
// pending slots. Slots emit no actors. Only its original opaque leases or
// independently current exact already-published leases can remain executable.
func PrepareTemporaryTargetScopedStateCollection(ctx context.Context, state *appservice.RuntimeTemporaryTargetScopedStateCollection, expected *TemporaryTargetScopedExecutionCollection) (*TemporaryTargetScopedExecutionCollection, error) {
	if ctx == nil || ctx.Err() != nil || state == nil || !state.Current() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	var prior *nativeTemporaryScopedHolder
	if expected != nil {
		prior = expected.private
		if prior == nil || installedTemporaryScopedHolder.Load() != prior || !expected.Installed() {
			return nil, ErrTemporaryScopedCollectionConflict
		}
	}
	leases, slots := state.Leases(), state.Slots()
	seen := make(map[string]bool, len(leases))
	for _, lease := range leases {
		r := lease.Record()
		if r == nil {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		seen[r.RecordID] = true
	}
	if prior != nil {
		for _, lease := range prior.leases {
			if lease == nil || !lease.Current() {
				continue
			}
			r := lease.Record()
			if r == nil || seen[r.RecordID] {
				continue
			}
			for _, slot := range slots {
				if slot.RecordID == r.RecordID && slot.RecordRevision == r.Revision && slot.RecordSHA256 == r.IdentitySHA256 && slot.Target == r.Source.Source.Target.Identity && slot.ExpiresAtUnixMS == r.ExpiresAtUnixMS {
					leases = append(leases, lease)
					seen[r.RecordID] = true
					break
				}
			}
		}
	}
	return prepareTemporaryTargetScopedHolder(ctx, nil, state, state.Binding(), leases, slots, prior)
}

func prepareTemporaryTargetScopedHolder(ctx context.Context, core *appservice.RuntimeTemporaryTargetScopedExecutionCollection, stateCore *appservice.RuntimeTemporaryTargetScopedStateCollection, b appservice.RuntimeTemporaryTargetScopedExecutionCollectionBinding, leases []*appservice.RuntimeTemporaryTargetScopedExecutionLease, slots []appservice.RuntimeTemporaryTargetScopedStateSlot, expected *nativeTemporaryScopedHolder) (*TemporaryTargetScopedExecutionCollection, error) {
	if b.CollectionEpoch == 0 || len(leases) > 16 || !operations.TryLock() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	h := &nativeTemporaryScopedHolder{core: core, stateCore: stateCore, slots: append([]appservice.RuntimeTemporaryTargetScopedStateSlot(nil), slots...), expected: expected, binding: b, leases: append([]*appservice.RuntimeTemporaryTargetScopedExecutionLease(nil), leases...),
		owner: currentRouteAuthorityOwner.Load(), dns: dnsCapture, native: currentRouteNativeInspection,
		reference: temporaryScopedNativeReference("installation", []any{temporaryScopedInstallSequence.Add(1), b})}
	operations.Unlock()
	if !h.sourceCurrent() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	seen := make(map[string]bool, len(leases))
	for _, lease := range leases {
		if ctx.Err() != nil || lease == nil || !lease.Current() {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		p, ok := lease.NativePreparation().(*nativeTemporaryScopedPreparation)
		r := lease.Record()
		if !ok || p == nil || r == nil || r.Source.SelectedCandidate == nil || p.grant != lease.Grant() ||
			seen[r.RecordID] || r.ProfileID != b.ProfileID || r.Source.Grant.ConfigurationRevision != b.ConfigurationRevision ||
			r.Source.Grant.CatalogIdentitySHA256 != b.CatalogIdentitySHA256 || p.facts.Publication != b.Publication ||
			p.native.header.Source != h.native.header.Source || p.native.catalog != h.native.catalog || p.observed.owner != h.owner || p.observed.dns != h.dns || p.branches[r.Source.SelectedCandidate.CandidateReference] == nil || !p.NativeCurrent() {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		found := false
		for _, candidate := range p.facts.Candidates {
			found = found || reflect.DeepEqual(candidate, *r.Source.SelectedCandidate)
		}
		bound := p.permit.execution.Load()
		if !found || bound != nil && bound != lease || bound == nil && !p.permit.execution.CompareAndSwap(nil, lease) {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		p.permit.holder.CompareAndSwap(nil, h)
		seen[r.RecordID] = true
		h.prepared = append(h.prepared, p)
	}
	if !h.authorityCurrent() || !h.sourceCurrent() || ctx.Err() != nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return &TemporaryTargetScopedExecutionCollection{private: h}, nil
}

func InstallTemporaryTargetScopedExecutionCollection(ctx context.Context, next, expected *TemporaryTargetScopedExecutionCollection) error {
	if ctx == nil || ctx.Err() != nil || next == nil || next.private == nil || !temporaryScopedInstallMu.TryLock() {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	defer temporaryScopedInstallMu.Unlock()
	h := next.private
	prior := installedTemporaryScopedHolder.Load()
	if expected == nil && prior != nil || expected != nil && (expected.private == nil || prior != expected.private || !expected.private.installed.Load()) {
		return ErrTemporaryScopedCollectionConflict
	}
	if h.stateCore != nil && prior != h.expected {
		return ErrTemporaryScopedCollectionConflict
	}
	if h.installed.Load() || h.retired.Load() || !h.authorityCurrent() || !h.sourceCurrent() || ctx.Err() != nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	for _, p := range h.prepared {
		if !p.NativeCurrent() || !p.permit.execution.Load().Current() {
			return appservice.ErrRuntimeTemporaryTargetRouteSource
		}
	}
	if prior != nil && prior.owner == h.owner && h.binding.CollectionEpoch < prior.binding.CollectionEpoch {
		return ErrTemporaryScopedCollectionConflict
	}
	h.installed.Store(true)
	installedTemporaryScopedHolder.Store(h)
	if prior != nil {
		prior.retired.Store(true)
	}
	signalScopedLeaseMaintenance()
	return nil
}

func clearInstalledTemporaryTargetScopedHolder() {
	temporaryScopedInstallMu.Lock()
	if prior := installedTemporaryScopedHolder.Swap(nil); prior != nil {
		prior.retired.Store(true)
	}
	temporaryScopedInstallMu.Unlock()
	signalScopedLeaseMaintenance()
	AcknowledgeRuntimeTemporaryTargetObservation(RuntimeTemporaryTargetObservationSequence())
}

func (w *nativeTemporaryScopedInstallation) NativeCurrent() bool {
	if w == nil || w.holder == nil || !w.holder.nativeCurrent() {
		return false
	}
	for _, lease := range w.installed {
		p, ok := lease.NativePreparation().(*nativeTemporaryScopedPreparation)
		if !ok || p == nil || !w.holder.owns(p.permit, lease) || !p.NativeCurrent() {
			return false
		}
	}
	return true
}
func (w *nativeTemporaryScopedInstallation) Facts() appservice.RuntimeTemporaryTargetScopedInstallationFacts {
	if w == nil {
		return appservice.RuntimeTemporaryTargetScopedInstallationFacts{}
	}
	return w.facts
}
func (w *nativeTemporaryScopedInstallation) Installed() []*appservice.RuntimeTemporaryTargetScopedExecutionLease {
	if w == nil || w.holder == nil {
		return nil
	}
	return append([]*appservice.RuntimeTemporaryTargetScopedExecutionLease(nil), w.installed...)
}
func (w *nativeTemporaryScopedInstallation) CanConfirmScopedTargetAbsent(target routing.TargetIdentity) bool {
	if w == nil || w.holder == nil || !w.holder.nativeCurrent() {
		return false
	}
	for _, slot := range w.holder.slots {
		if slot.Target == target {
			return false
		}
	}
	// Inspect actual membership, including an ineligible retained actor. Its
	// absence cannot be inferred from the filtered current-lease projection.
	for _, p := range w.holder.prepared {
		if p != nil && p.facts.Target.Identity == target {
			return false
		}
	}
	return w.holder.nativeCurrent()
}
func (*nativeTemporaryScopedInstallation) MarshalJSON() ([]byte, error) {
	return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
}
func ReadRuntimeTemporaryTargetScopedExecution(ctx context.Context, profile string) (appservice.RuntimeTemporaryTargetScopedInstallationWitness, error) {
	h := installedTemporaryScopedHolder.Load()
	if ctx == nil || ctx.Err() != nil || h == nil || h.binding.ProfileID != profile || !h.nativeCurrent() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	w := &nativeTemporaryScopedInstallation{holder: h, facts: appservice.RuntimeTemporaryTargetScopedInstallationFacts{ProfileID: profile, ConfigurationRevision: h.binding.ConfigurationRevision,
		CatalogIdentitySHA256: h.binding.CatalogIdentitySHA256, Publication: h.binding.Publication, InstallationReference: h.reference, CollectionEpoch: h.binding.CollectionEpoch, ObservedAtUnixMS: time.Now().UnixMilli()}}
	// This optional Core read runs before the caller takes its Core status
	// mutex. Retain only actual eligible original actors; a changed A cannot
	// make its stale lease abort the status projection for unchanged B.
	for _, lease := range h.leases {
		if lease != nil && lease.Current() {
			w.installed = append(w.installed, lease)
		}
	}
	w.facts.ObservedAtUnixMS = time.Now().UnixMilli()
	if !w.NativeCurrent() || ctx.Err() != nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return w, nil
}

// Select only at a future actual synchronous match. A declined temporary
// declaration retains the original ordinary baseline; it cannot borrow broader
// enhancement permissions or rerank the explicitly chosen temporary branch.
func selectTemporaryTargetScopedRoute(ctx context.Context, r tunnel.RouteResolution) (tunnel.RouteResolutionSelection, bool) {
	h := installedTemporaryScopedHolder.Load()
	if h == nil || ctx == nil || ctx.Err() != nil || r.Network != "tcp" {
		return tunnel.RouteResolutionSelection{}, false
	}
	now := time.Now().UnixMilli()
	t, err := routeResolutionTarget(r, now)
	unverified := unverifiedScopedDomain(r, t, now)
	var match *nativeTemporaryScopedPreparation
	for _, p := range h.prepared {
		if p.facts.Rule.RuleSpace != r.RuleSpace || p.facts.Rule.RuleIndex != r.RuleIndex ||
			p.facts.Rule.RuleFingerprint != r.RuleFingerprint || p.facts.Rule.OriginalAdapter != r.OriginalAdapter {
			continue
		}
		if unverified.Kind != "" && p.facts.Target.Identity == unverified {
			return tunnel.RouteResolutionSelection{}, true
		}
		if err == nil && p.facts.Target.Identity == t.Identity {
			if match != nil {
				return tunnel.RouteResolutionSelection{}, true
			}
			match = p
		}
	}
	for _, slot := range h.slots {
		// A pending directive also reserves its target. A usable IP-only
		// slot cannot stand in for an unresolved domain directive.
		if (unverified.Kind != "" && slot.Target == unverified) ||
			(match == nil && err == nil && slot.Target == t.Identity) {
			return tunnel.RouteResolutionSelection{}, true
		}
	}
	if match == nil {
		return tunnel.RouteResolutionSelection{}, false
	}
	if !match.permit.Current() {
		return tunnel.RouteResolutionSelection{}, true
	}
	rc := match.permit.execution.Load().Record()
	if rc == nil || rc.Source.SelectedCandidate == nil {
		return tunnel.RouteResolutionSelection{}, true
	}
	if len(rc.Source.VerifiedAddresses) != 0 {
		if len(rc.Source.VerifiedAddresses) != 1 || r.DestinationIsFakeIP ||
			r.DestinationIP != rc.Source.VerifiedAddresses[0].Address || r.OriginalDestinationIP != rc.Source.VerifiedAddresses[0].Address {
			return tunnel.RouteResolutionSelection{}, true
		}
	}
	branch := match.branches[rc.Source.SelectedCandidate.CandidateReference]
	selection := branch.SelectContext(ctx, r)
	if selection == nil || !match.permit.Current() || ctx.Err() != nil {
		return tunnel.RouteResolutionSelection{}, true
	}
	return tunnel.RouteResolutionSelection{ScopedExecution: selection, DiagnosticReason: "confirmed_temporary_scoped_native_branch"}, true
}
