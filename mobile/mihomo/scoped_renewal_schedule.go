package mihomo

import "time"

// RenewalScheduleDeadlineUnixMS is passive timer metadata, not evidence that a
// cohort is executable. Source validation may inspect providers or enter Core;
// the observation worker must not do that while merely choosing its next timer.
// The renewal callback still uses RenewalDeadlineUnixMS, ReadContextForRenewal
// and the exact original collection before preparing or installing anything.
func (c *ScopedEnhancementExecutionCollection) RenewalScheduleDeadlineUnixMS() int64 {
	if !c.Installed() || c.private.expired.Load() || c.private.set == nil || len(c.private.set.sessions) == 0 {
		return 0
	}
	p := c.private
	first := p.set.sessions[0]
	now := time.Now()
	if first == nil || first.native == nil || first.owner == nil || currentRouteAuthorityOwner.Load() != first.owner ||
		now.Before(first.native.created) || now.UnixMilli() >= p.deadline {
		return 0
	}
	return p.deadline
}

// A STATE publication can retain an older target lease in addition to Core's
// newly prepared leases. Include each original immutable deadline without
// calling a lease or native witness's Current method.
func (c *TemporaryTargetScopedExecutionCollection) RenewalScheduleDeadlineUnixMS() int64 {
	if !c.Installed() || len(c.private.leases) == 0 || len(c.private.leases) > 16 {
		return 0
	}
	h := c.private
	if h.native == nil || h.owner == nil || h.dns == nil || h.dns.revoked.Load() || currentRouteAuthorityOwner.Load() != h.owner {
		return 0
	}
	until := min(h.binding.ValidUntilUnixMS, h.native.header.ValidUntilUnixMS)
	for _, lease := range h.leases {
		if lease == nil {
			return 0
		}
		until = min(until, lease.ValidUntilUnixMS())
	}
	now := time.Now().UnixMilli()
	if now < h.binding.IssuedAtUnixMS || now >= until {
		return 0
	}
	return until
}

// Installed() on this collection validates native bindings, so the timer path
// deliberately reads only the published registry pointer and atomic retirement.
func (c *PersistentRepairScopedExecutionCollection) RenewalScheduleDeadlineUnixMS() int64 {
	if c == nil || c.private == nil {
		return 0
	}
	h := c.private
	if !h.installed.Load() || h.retired.Load() || installedPersistentScopedHolder.Load() != h || len(h.leases) == 0 ||
		h.owner == nil || h.dns == nil || h.dns.revoked.Load() || currentRouteAuthorityOwner.Load() != h.owner {
		return 0
	}
	now := time.Now().UnixMilli()
	if now < h.binding.IssuedAtUnixMS || now >= h.binding.ValidUntilUnixMS {
		return 0
	}
	return h.binding.ValidUntilUnixMS
}
