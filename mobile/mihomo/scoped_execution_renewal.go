package mihomo

import (
	"context"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

type ScopedExecutionRenewalReference struct {
	CatalogCaptureID string
	Publication      appservice.RuntimeCatalogPublication
	RefreshRequired  bool
}

// This is only a maintenance deadline for the exact installed, still-current
// whole Core cohort. Reading it neither extends a lease nor issues a capture.
func (c *ScopedEnhancementExecutionCollection) RenewalDeadlineUnixMS() int64 {
	if c == nil || c.private == nil || !c.Installed() || !c.Current() || !c.Installed() {
		return 0
	}
	return c.private.deadline
}

func (c *ScopedEnhancementExecutionCollection) ReadContextForRenewal(ctx context.Context) (ScopedExecutionRenewalReference, error) {
	if ctx == nil || ctx.Err() != nil || c == nil || c.private == nil || c.RenewalDeadlineUnixMS() <= 0 {
		return ScopedExecutionRenewalReference{}, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	p := c.private
	if p.set == nil || len(p.set.sessions) == 0 || p.set.sessions[0] == nil {
		return ScopedExecutionRenewalReference{}, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	s := p.set.sessions[0]
	ref, err := scopedCollectionReadContext(ctx, s.owner, s.native, p.binding.Publication, p.deadline)
	if err != nil || !c.Installed() {
		return ScopedExecutionRenewalReference{}, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return ref, nil
}

func (c *TemporaryTargetScopedExecutionCollection) ReadContextForRenewal(ctx context.Context) (ScopedExecutionRenewalReference, error) {
	if c == nil || c.private == nil || c.RenewalDeadlineUnixMS() <= 0 {
		return ScopedExecutionRenewalReference{}, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	h := c.private
	return scopedCollectionReadContext(ctx, h.owner, h.native, h.binding.Publication, h.binding.ValidUntilUnixMS)
}

func (c *PersistentRepairScopedExecutionCollection) ReadContextForRenewal(ctx context.Context) (ScopedExecutionRenewalReference, error) {
	if c == nil || c.private == nil || c.RenewalDeadlineUnixMS() <= 0 {
		return ScopedExecutionRenewalReference{}, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	h := c.private
	return scopedCollectionReadContext(ctx, h.owner, h.native, h.binding.Publication, h.binding.ValidUntilUnixMS)
}

// Read the exact whole-cohort renewal input. Only Core's explicit trusted
// Refresher subsequently updates its own cached reader and performs ONE native
// inspection. Missing old slots are never relabelled as natural expiry here.
func scopedCollectionReadContext(ctx context.Context, owner *routeAuthorityOwner, original *routeNativeInspectionSession, publication appservice.RuntimeCatalogPublication, deadline int64) (ScopedExecutionRenewalReference, error) {
	var zero ScopedExecutionRenewalReference
	if ctx == nil || ctx.Err() != nil || owner == nil || original == nil || !operations.TryRLock() {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	defer operations.RUnlock()
	if currentRouteAuthorityOwner.Load() != owner || !owner.currentLocked() || original.owner != owner || original.catalog != currentRouteAuthorityRead ||
		original.header.OwnerEpoch != publication.OwnerEpoch || original.header.LoadedArtifactSHA256 != publication.ArtifactSHA256 ||
		time.Now().UnixMilli() >= deadline || !original.catalog.currentLocked() {
		return zero, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	result := ScopedExecutionRenewalReference{CatalogCaptureID: original.header.CatalogCaptureID, Publication: publication, RefreshRequired: true}
	current := currentRouteNativeInspection
	if current != nil && current.catalog == original.catalog && current.owner == owner && current.currentLocked() && current.header.ValidUntilUnixMS > deadline {
		result.RefreshRequired = false
	}
	return result, nil
}

// operations is held. Only an actual still-installed private cohort can retain
// an exact old execution source until its ORIGINAL deadline. Public inspection
// reads keep using the one current slot; this lookup creates no new actor.
func installedScopedInspectionForSourceLocked(ref appservice.RuntimeEnhancementExecutionSourceReference) *routeNativeInspectionSession {
	instant := time.Now()
	now := instant.UnixMilli()
	match := func(s *routeNativeInspectionSession) bool {
		return s != nil && !s.revoked.Load() && s.header.CaptureID == ref.CaptureID && s.header.CatalogCaptureID == ref.CatalogCaptureID &&
			s.header.IssuedAtUnixMS == ref.IssuedAtUnixMS && s.header.ValidUntilUnixMS == ref.ValidUntilUnixMS &&
			now >= s.header.IssuedAtUnixMS && now < s.header.ValidUntilUnixMS
	}
	if set := installedScopedEnhancements.Load(); set != nil && len(set.sessions) <= MaxScopedEnhancementCollectionSessions {
		for _, s := range set.sessions {
			if installedScopedEnhancementSessionLocked(s, instant) && s.binding.Publication == ref.Publication && match(s.native) {
				return s.native
			}
		}
	}
	if h := installedTemporaryScopedHolder.Load(); h != nil && h.installed.Load() && !h.retired.Load() && h.binding.Publication == ref.Publication &&
		now < h.binding.ValidUntilUnixMS && len(h.prepared) <= 16 {
		for i, p := range h.prepared {
			if p != nil && p.permit != nil && i < len(h.leases) && h.leases[i] != nil && p.permit.executionLease() == h.leases[i] && match(p.native) {
				return p.native
			}
		}
	}
	if h := installedPersistentScopedHolder.Load(); h != nil && h.installed.Load() && !h.retired.Load() && h.binding.Publication == ref.Publication &&
		now < h.binding.ValidUntilUnixMS && len(h.bindings) <= 128 {
		for i, b := range h.bindings {
			if b != nil && b.permit != nil && i < len(h.leases) && h.leases[i] != nil && b.permit.execution.Load() == h.leases[i] && match(b.native) {
				return b.native
			}
		}
	}
	return nil
}

// Only the exact actor in the current bounded private installation may retain
// its original inspection while another cohort refreshes the public read slot.
// No Core callbacks run under operations. The caller still checks the real
// source, owner, DNS, branch and opaque Core lease before any execution.
func installedScopedEnhancementSessionLocked(s *ScopedEnhancementExecution, now time.Time) bool {
	set := installedScopedEnhancements.Load()
	if s == nil || set == nil || s.lease == nil || s.retired.Load() ||
		len(set.sessions) == 0 || len(set.sessions) > MaxScopedEnhancementCollectionSessions ||
		now.Before(s.created) || !now.Before(s.deadline) || now.UnixMilli() < s.created.UnixMilli() ||
		now.UnixMilli() >= s.binding.ValidUntilUnixMS || now.UnixMilli() < s.lastUnixMS.Load() {
		return false
	}
	if p := set.collection; p != nil {
		if p.set != set || s.installation != p || s.collection != p.core || !p.installed.Load() ||
			!scopedEnhancementInstallationCurrent(p, now.UnixMilli()) {
			return false
		}
	} else if s.installation != nil || s.collection != nil {
		return false
	}
	for _, actual := range set.sessions {
		if actual == s {
			return true
		}
	}
	return false
}
