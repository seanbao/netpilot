package appservice

import (
	"context"
	"slices"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// These are identity fences, never executable recipes. They belong to the
// same immutable publication as the catalog, committed grants and profile.
// No request, flow, native pointer, address list or use history is copied.
// The nil case (no active scoped repairs) allocates nothing.
type runtimeRepairAuthority struct {
	temporary     map[string]temporaryRepairIdentity
	persistent    map[string]persistentRepairIdentity
	epoch         uint64
	configuration string
}

type temporaryRepairIdentity struct {
	revision     uint64
	digest, slot string
}

type persistentRepairIdentity struct {
	revision uint64
	digest   string
}

func committedRepairAuthority(state stateFile, profile, lineage string) *runtimeRepairAuthority {
	var out *runtimeRepairAuthority
	if v := state.RuntimeTemporaryTargetRoutes; v != nil && len(v.Records) <= runtimeTemporaryTargetActiveLimit+runtimeTemporaryTargetTerminalLimit {
		// Slot revision includes non-scoped records and retained tombstones
		// for the same target. Index their transitions in one pass.
		var latest map[routing.TargetIdentity]uint64
		for _, row := range v.Records {
			if row.Scoped == nil || row.Scoped.ProfileID != profile || row.State != RuntimeTemporaryTargetActive {
				continue
			}
			if out == nil {
				out = &runtimeRepairAuthority{temporary: make(map[string]temporaryRepairIdentity)}
				latest = make(map[routing.TargetIdentity]uint64)
			}
			target := temporaryStoredTarget(row)
			if _, exists := latest[target]; exists {
				return nil
			}
			latest[target] = row.Revision
		}
		if out != nil {
			for _, row := range v.Records {
				if temporaryStoredProfileID(row) != profile {
					continue
				}
				target := temporaryStoredTarget(row)
				if last, ok := latest[target]; ok && row.Revision > last {
					latest[target] = row.Revision
				}
			}
			for _, row := range v.Records {
				if row.Scoped == nil || row.Scoped.ProfileID != profile || row.State != RuntimeTemporaryTargetActive {
					continue
				}
				target, id := temporaryStoredTarget(row), row.Scoped.RecordID
				if _, exists := out.temporary[id]; exists || len(out.temporary) >= runtimeTemporaryTargetActiveLimit || latest[target] == 0 {
					return nil
				}
				out.temporary[id] = temporaryRepairIdentity{row.Revision, row.Scoped.IdentitySHA256, temporaryTargetSlotDigest(lineage, profile, target, latest[target])}
			}
		}
	}
	if v := state.RuntimePersistentRepairs; v != nil && len(v.Records) <= runtimePersistentRepairActiveLimit+runtimePersistentRepairHistoryLimit {
		for _, row := range v.Records {
			if row.Scoped == nil || row.ProfileID() != profile || row.State != RuntimePersistentRepairEnabled {
				continue
			}
			if out == nil {
				out = &runtimeRepairAuthority{}
			}
			if out.persistent == nil {
				config, err := profileConfigurationRevision(state, profile, lineage)
				if err != nil {
					return nil
				}
				out.configuration, out.epoch = config, v.Epoch
				out.persistent = make(map[string]persistentRepairIdentity)
			}
			id := row.RecordID()
			if _, exists := out.persistent[id]; exists || len(out.persistent) >= runtimePersistentRepairActiveLimit {
				return nil
			}
			out.persistent[id] = persistentRepairIdentity{row.Revision, row.RecordSHA256()}
		}
	}
	return out
}

// A real socket borrows the caller's deadline. A busy/uncertain publication
// may decline this attempt, but never renews or replaces the retained actor.
func allocationHead(ctx context.Context, store *stateStore, profile, lineage string) *runtimeEnhancementAuthorityHead {
	if ctx == nil || ctx.Err() != nil {
		return nil
	}
	if until, ok := ctx.Deadline(); !ok || !time.Now().Before(until) {
		return nil
	}
	h, ok := readRuntimeEnhancementAuthority(store)
	if !ok || h.lifecycle != stateLifecycleOpen || h.durabilityUncertain || !h.shapeValid || h.version.Lineage != lineage || h.catalog == nil || h.catalogProfileID != profile || h.repairs == nil {
		return nil
	}
	return h
}

// CurrentForAllocation checks this exact slot and opaque grant on both
// sides of the live native check. An unrelated target changing its slot
// cannot revoke this one; a newer directive cannot lend it permission.
func (l *RuntimeTemporaryTargetScopedExecutionLease) CurrentForAllocation(ctx context.Context) bool {
	if l == nil || l.private == nil {
		return false
	}
	p := l.private
	if p.store == nil || p.store.runtimeAuthority == nil || p.stored.Scoped == nil || p.retired.Load() || p.custody == nil || p.custody.Grant == nil || p.custody.Witness == nil || p.custody.Witness.Grant() != p.custody.Grant {
		return false
	}
	g := p.custody.Grant.private
	if g == nil || g.store != p.store || g.retired.Load() {
		return false
	}
	generation := g.lastGeneration.Load()
	row := p.stored.Scoped
	expected := temporaryRepairIdentity{p.stored.Revision, row.IdentitySHA256, p.slotRevision}
	current := func(h *runtimeEnhancementAuthorityHead, now time.Time) bool {
		return h != nil && !g.retired.Load() && !p.retired.Load() && h.version.Generation >= generation &&
			!now.Before(p.issued) && now.UnixMilli() < p.validUntil && now.UnixMilli() < row.ExpiresAtUnixMS &&
			h.repairs.temporary[row.RecordID] == expected && runtimeEnhancementExecutionHeadCurrent(g, h, now)
	}
	h := allocationHead(ctx, p.store, row.ProfileID, p.lineage)
	if h == nil {
		return false
	}
	floor := p.store.runtimeAuthority.clockFloor.Load()
	temporaryFloor := p.store.runtimeTemporaryTargetClockUnixMS.Load()
	now := p.clock()
	if now.UnixMilli() < floor || now.UnixMilli() < h.grantClock {
		poisonRuntimeEnhancementAuthorityClock(p.store)
		p.retired.Store(true)
		return false
	}
	if now.UnixMilli() < temporaryFloor || !current(h, now) {
		p.retired.Store(true)
		return false
	}
	if !temporaryScopedNativeCurrent(p.custody.Witness) || ctx.Err() != nil {
		return false
	}
	lastFloor := p.store.runtimeTemporaryTargetClockUnixMS.Load()
	after := p.clock()
	if after.Before(now) || after.UnixMilli() < lastFloor || after.UnixMilli() >= p.validUntil {
		p.retired.Store(true)
		return false
	}
	if !runtimeEnhancementAuthorityRaiseClock(p.store.runtimeAuthority, after.UnixMilli()) {
		return false
	}
	latest := allocationHead(ctx, p.store, row.ProfileID, p.lineage)
	return current(latest, after) && after.UnixMilli() >= latest.grantClock && runtimeEnhancementRaiseGeneration(&g.lastGeneration, latest.version.Generation) && ctx.Err() == nil
}

// Persistent repairs form a complete policy. Check every original member,
// including the selected actor's own clock, without rebuilding or hashing
// that policy on every adapter hop. The collection constructor has already
// rejected duplicate leases, IDs, nonmembers and incomplete sets.
func (c *RuntimePersistentRepairScopedExecutionCollection) CurrentForAllocation(ctx context.Context, selected *RuntimePersistentRepairScopedExecutionLease) bool {
	if c == nil || c.private == nil || selected == nil || selected.private == nil || !slices.Contains(c.private.leases, selected) {
		return false
	}
	p, l := c.private, selected.private
	if l.store == nil || l.store != p.store || p.retired.Load() || l.retired.Load() {
		return false
	}
	h := allocationHead(ctx, p.store, p.binding.ProfileID, p.lineage)
	if h == nil {
		return false
	}
	floor := p.store.runtimePersistentRepairClockUnixMS.Load()
	started, now := l.clock(), p.clock()
	if started.Before(l.issued) || started.UnixMilli() >= l.validUntil || started.UnixMilli() < floor {
		l.retired.Store(true)
		return false
	}
	if !p.currentPolicy(h, now, floor) {
		return false
	}
	for _, member := range p.leases {
		if ctx.Err() != nil || !persistentScopedNativeCurrent(member.private.binding) {
			return false
		}
	}
	floor = p.store.runtimePersistentRepairClockUnixMS.Load()
	after, end := l.clock(), p.clock()
	if after.Before(started) || after.UnixMilli() >= l.validUntil || after.UnixMilli() < floor {
		l.retired.Store(true)
		return false
	}
	return !end.Before(now) && p.currentPolicy(allocationHead(ctx, p.store, p.binding.ProfileID, p.lineage), end, floor) && ctx.Err() == nil
}

func (p *runtimePersistentRepairScopedExecutionCollection) currentPolicy(h *runtimeEnhancementAuthorityHead, now time.Time, floor int64) bool {
	if h == nil || h.catalog != p.catalog || h.publication != p.binding.Publication || p.retired.Load() || now.Before(p.issued) || now.UnixMilli() < floor ||
		now.UnixMilli() >= p.binding.ValidUntilUnixMS || h.repairs.epoch != p.binding.Epoch || h.repairs.configuration != p.binding.ConfigurationRevision ||
		len(p.leases) != len(h.repairs.persistent) {
		return false
	}
	for _, member := range p.leases {
		l := member.private
		if l.retired.Load() || now.Before(l.issued) || now.UnixMilli() >= l.validUntil ||
			h.repairs.persistent[l.stored.RecordID()] != (persistentRepairIdentity{l.stored.Revision, l.stored.RecordSHA256()}) {
			return false
		}
	}
	return true
}
