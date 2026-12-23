package mihomo

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

var ErrPersistentScopedCollectionConflict = errors.New("persistent scoped route: native holder changed")

type PersistentRepairScopedExecutionCollection struct{ private *nativePersistentScopedHolder }
type nativePersistentScopedHolder struct {
	core      *appservice.RuntimePersistentRepairScopedExecutionCollection
	binding   appservice.RuntimePersistentRepairScopedExecutionCollectionBinding
	leases    []*appservice.RuntimePersistentRepairScopedExecutionLease
	bindings  []*nativePersistentScopedBinding
	native    *routeNativeInspectionSession
	owner     *routeAuthorityOwner
	dns       *dnsCaptureState
	installed atomic.Bool
	retired   atomic.Bool
}

var installedPersistentScopedHolder atomic.Pointer[nativePersistentScopedHolder]
var persistentScopedInstallMu sync.Mutex

func (*PersistentRepairScopedExecutionCollection) MarshalJSON() ([]byte, error) {
	return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
}
func (*PersistentRepairScopedExecutionCollection) UnmarshalJSON([]byte) error {
	return appservice.ErrRuntimeTemporaryTargetRouteSource
}
func (c *PersistentRepairScopedExecutionCollection) Installed() bool {
	return c != nil && c.private != nil && c.private.nativeCurrent()
}
func PersistentRepairScopedExecutionRegistryEmpty() bool {
	return installedPersistentScopedHolder.Load() == nil
}

func (c *PersistentRepairScopedExecutionCollection) RenewalDeadlineUnixMS() int64 {
	if c == nil || c.private == nil || len(c.private.leases) == 0 || !c.private.nativeCurrent() || !c.private.core.Current() {
		return 0
	}
	until := c.private.binding.ValidUntilUnixMS
	for _, lease := range c.private.leases {
		if lease == nil || !lease.Current() {
			return 0
		}
		until = min(until, lease.ValidUntilUnixMS())
	}
	return until
}
func (h *nativePersistentScopedHolder) owns(p *nativePersistentScopedPermit, l *appservice.RuntimePersistentRepairScopedExecutionLease) bool {
	if h == nil || p == nil || l == nil {
		return false
	}
	for i, b := range h.bindings {
		if b.permit == p && h.leases[i] == l {
			return true
		}
	}
	return false
}
func (h *nativePersistentScopedHolder) sourceCurrent() bool {
	if h == nil || !h.installed.Load() || h.retired.Load() || installedPersistentScopedHolder.Load() != h || time.Now().UnixMilli() < h.binding.IssuedAtUnixMS || time.Now().UnixMilli() >= h.binding.ValidUntilUnixMS {
		return false
	}
	if h.native == nil || h.owner == nil || h.dns == nil || h.dns.revoked.Load() || time.Now().Before(h.native.created) || !time.Now().Before(h.native.deadline) || time.Now().UnixMilli() >= h.native.header.ValidUntilUnixMS || !ruleauthority.IsCurrent(h.native.header.Source) || !operations.TryRLock() {
		return false
	}
	valid := !h.native.revoked.Load() && currentRouteAuthorityOwner.Load() == h.owner && dnsCapture == h.dns && h.dns.source.OwnerEpoch == h.owner.OwnerEpoch && h.dns.source.ArtifactSHA256 == h.owner.ArtifactSHA256 && h.native.catalog == currentRouteAuthorityRead && h.native.owner == h.owner
	operations.RUnlock()
	return valid && installedPersistentScopedHolder.Load() == h && !h.retired.Load()
}

func (h *nativePersistentScopedHolder) nativeCurrent() bool {
	if !h.sourceCurrent() {
		return false
	}
	for _, b := range h.bindings {
		if !b.NativeCurrent() {
			return false
		}
	}
	return installedPersistentScopedHolder.Load() == h && !h.retired.Load()
}
func PreparePersistentRepairScopedExecutionCollection(ctx context.Context, core *appservice.RuntimePersistentRepairScopedExecutionCollection) (*PersistentRepairScopedExecutionCollection, error) {
	if ctx == nil || ctx.Err() != nil || core == nil || !core.Current() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	h := &nativePersistentScopedHolder{core: core, binding: core.Binding(), leases: core.Leases()}
	if len(h.leases) == 0 {
		if !operations.TryRLock() {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		catalog := currentRouteAuthorityRead
		parentCurrent := catalog != nil && catalog.currentLocked() && catalog.header.Source == (ruleauthority.Source{NativeEpoch: h.binding.Publication.NativeEpoch, RuleRevision: h.binding.Publication.RuleRevision, ProxyRevision: h.binding.Publication.ProxyRevision})
		refresh := parentCurrent && (currentRouteNativeInspection == nil || currentRouteNativeInspection.catalog != catalog || !currentRouteNativeInspection.currentLocked())
		captureID := ""
		if parentCurrent {
			captureID = catalog.header.CaptureID
		}
		operations.RUnlock()
		if !parentCurrent {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		if refresh {
			if _, err := BeginRouteNativeInspectionReadJSON(captureID); err != nil {
				return nil, err
			}
		}
	}
	if !operations.TryRLock() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	h.native, h.owner, h.dns = currentRouteNativeInspection, currentRouteAuthorityOwner.Load(), dnsCapture
	valid := h.native != nil && h.owner != nil && h.dns != nil && !h.dns.revoked.Load() && h.dns.source.OwnerEpoch == h.binding.Publication.OwnerEpoch && h.dns.source.ArtifactSHA256 == h.binding.Publication.ArtifactSHA256 && h.owner.OwnerEpoch == h.binding.Publication.OwnerEpoch && h.owner.ArtifactSHA256 == h.binding.Publication.ArtifactSHA256 && h.native.header.Source == (ruleauthority.Source{NativeEpoch: h.binding.Publication.NativeEpoch, RuleRevision: h.binding.Publication.RuleRevision, ProxyRevision: h.binding.Publication.ProxyRevision}) && h.native.currentLocked()
	operations.RUnlock()
	if !valid {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if h.binding.Epoch == 0 || len(h.leases) > 128 {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	for _, l := range h.leases {
		if l == nil || !l.Current() {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		b, ok := l.NativeBinding().(*nativePersistentScopedBinding)
		record := l.Record()
		if !ok || b == nil || record == nil || b.actor == nil || !b.NativeCurrent() || b.facts.Publication != h.binding.Publication || b.facts.ProfileID != h.binding.ProfileID ||
			record.ID != b.record.ID || record.IdentitySHA256 != b.record.IdentitySHA256 || record.Reviewed.Recipe.IdentitySHA256 != b.facts.RecipeIdentitySHA256 {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		prior := b.permit.execution.Load()
		if prior != nil && prior != l || prior == nil && !b.permit.execution.CompareAndSwap(nil, l) {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		h.bindings = append(h.bindings, b)
	}
	if !core.Current() || ctx.Err() != nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return &PersistentRepairScopedExecutionCollection{private: h}, nil
}
func InstallPersistentRepairScopedExecutionCollection(ctx context.Context, next, expected *PersistentRepairScopedExecutionCollection) error {
	if ctx == nil || ctx.Err() != nil || next == nil || next.private == nil || !persistentScopedInstallMu.TryLock() {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	defer persistentScopedInstallMu.Unlock()
	prior := installedPersistentScopedHolder.Load()
	if expected == nil && prior != nil || expected != nil && (expected.private == nil || prior != expected.private || !prior.installed.Load()) {
		return ErrPersistentScopedCollectionConflict
	}
	h := next.private
	if h.installed.Load() || h.retired.Load() || !h.core.Current() || ctx.Err() != nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	for _, b := range h.bindings {
		if !b.NativeCurrent() || b.permit.execution.Load() == nil || !b.permit.execution.Load().Current() {
			return appservice.ErrRuntimeTemporaryTargetRouteSource
		}
	}
	if prior != nil && prior.binding.Publication.OwnerEpoch == h.binding.Publication.OwnerEpoch && h.binding.Epoch < prior.binding.Epoch {
		return ErrPersistentScopedCollectionConflict
	}
	h.installed.Store(true)
	installedPersistentScopedHolder.Store(h)
	if prior != nil {
		prior.retired.Store(true)
	}
	return nil
}
func clearInstalledPersistentTargetScopedHolder() {
	persistentScopedInstallMu.Lock()
	if prior := installedPersistentScopedHolder.Swap(nil); prior != nil {
		prior.retired.Store(true)
	}
	persistentScopedInstallMu.Unlock()
}

type nativePersistentScopedInstallation struct {
	holder *nativePersistentScopedHolder
	facts  appservice.RuntimePersistentRepairScopedInstallationFacts
	leases []*appservice.RuntimePersistentRepairScopedExecutionLease
}

func (w *nativePersistentScopedInstallation) NativeCurrent() bool {
	return w != nil && w.holder != nil && w.holder.nativeCurrent()
}
func (w *nativePersistentScopedInstallation) Facts() appservice.RuntimePersistentRepairScopedInstallationFacts {
	if w == nil {
		return appservice.RuntimePersistentRepairScopedInstallationFacts{}
	}
	return persistentScopedDetached(w.facts)
}
func (w *nativePersistentScopedInstallation) Installed() []*appservice.RuntimePersistentRepairScopedExecutionLease {
	if w == nil {
		return nil
	}
	return append([]*appservice.RuntimePersistentRepairScopedExecutionLease(nil), w.leases...)
}
func ReadRuntimePersistentRepairScopedExecution(ctx context.Context, profile string) (appservice.RuntimePersistentRepairScopedInstallationWitness, error) {
	h := installedPersistentScopedHolder.Load()
	if ctx == nil || ctx.Err() != nil || h == nil || h.binding.ProfileID != profile || !h.nativeCurrent() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	w := &nativePersistentScopedInstallation{holder: h, facts: appservice.RuntimePersistentRepairScopedInstallationFacts{ProfileID: profile, CollectionRevision: h.binding.CollectionRevision, CatalogIdentitySHA256: h.binding.CatalogIdentitySHA256, Epoch: h.binding.Epoch, Publication: h.binding.Publication, RecordIDs: []string{}, ObservedAtUnixMS: time.Now().UnixMilli(), ValidUntilUnixMS: h.binding.ValidUntilUnixMS}}
	current, err := currentRepairLeases(h.leases)
	if err != nil {
		return nil, err
	}
	w.leases = current
	for _, l := range current {
		w.facts.RecordIDs = append(w.facts.RecordIDs, l.Record().ID)
	}
	if !w.NativeCurrent() || ctx.Err() != nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return w, nil
}

func selectPersistentTargetScopedRoute(ctx context.Context, r tunnel.RouteResolution) (tunnel.RouteResolutionSelection, bool) {
	h := installedPersistentScopedHolder.Load()
	if h == nil || ctx == nil || ctx.Err() != nil || r.Network != "tcp" {
		return tunnel.RouteResolutionSelection{}, false
	}
	now := time.Now().UnixMilli()
	t, err := routeResolutionTarget(r, now)
	unverified := unverifiedScopedDomain(r, t, now)
	declaration := r
	if unverified.Kind != "" {
		declaration.Host = unverified.Value
	}
	rule := persistentScopedResolutionRule(r)
	for i, b := range h.bindings {
		if rule != b.record.Reviewed.Rule {
			continue
		}
		if (unverified.Kind != "" || err != nil || r.DestinationIP == "" || r.DestinationIsFakeIP) && persistentScopedDomainDeclaration(b, declaration) {
			return tunnel.RouteResolutionSelection{}, true
		}
		if err != nil {
			continue
		}
		match := b.matcher.Match(t.Identity, r.DestinationIP, r.DestinationIsFakeIP)
		if match == rulerepair.Unknown {
			return tunnel.RouteResolutionSelection{}, true
		}
		if match != rulerepair.Matches {
			continue
		}
		// The bound actor validates this exact policy on both sides of its
		// native traversal. Keep the holder stable across that operation.
		if b.permit == nil || h.leases[i] == nil || b.permit.execution.Load() != h.leases[i] || !h.sourceCurrent() {
			return tunnel.RouteResolutionSelection{}, true
		}
		selection := b.actor.SelectContext(ctx, r)
		if selection == nil || ctx.Err() != nil || !h.sourceCurrent() || b.permit.execution.Load() != h.leases[i] {
			return tunnel.RouteResolutionSelection{}, true
		}
		return tunnel.RouteResolutionSelection{ScopedExecution: selection, DiagnosticReason: "confirmed_persistent_scoped_native_recipe"}, true
	}
	return tunnel.RouteResolutionSelection{}, false
}

func persistentScopedDomainDeclaration(b *nativePersistentScopedBinding, r tunnel.RouteResolution) bool {
	if b == nil || b.record == nil || r.Network != string(b.record.Reviewed.Evidence.Target.Identity.Protocol) || r.DestinationPort != b.record.Reviewed.Evidence.Target.Identity.Port {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(r.Host), ".")
	for _, domain := range b.record.Reviewed.Scope.Domains {
		if host == domain {
			return true
		}
	}
	for _, suffix := range b.record.Reviewed.Scope.DomainSuffixes {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
}
