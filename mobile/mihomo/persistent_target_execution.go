package mihomo

import (
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

type nativePersistentTargetEntry struct {
	execution routing.PersistentTargetRouteExecution
	matcher   *rulerepair.PreparedPersistentExecution
	context   rulerepair.Context
}

type nativePersistentTargetCollection struct {
	raw        routing.PersistentTargetRouteCollection
	entries    []nativePersistentTargetEntry
	byID       map[string]int
	deadline   time.Time
	clock      *atomic.Int64
	capture    *dnsCaptureState
	owner      *routeAuthorityOwner
	mapper     resolver.Enhancer
	projection *ruleRepairProjection
}

// Guarded by routePlanSnapshotInstallMu; clear never erases revocation history.
var retainedPersistentTargetFence *nativePersistentTargetCollection

func prepareInstalledPersistentTargetCollection(snapshot routing.RoutePlanSnapshot, ownerEpoch string, now int64, steady time.Time) (*nativePersistentTargetCollection, error) {
	var raw *routing.PersistentTargetRouteCollection
	if snapshot.CatalogExecution != nil {
		raw = snapshot.CatalogExecution.PersistentTargetRoutes
	}
	previous := retainedPersistentTargetFence
	if raw == nil {
		if previous != nil && previous.raw.Source.OwnerEpoch == ownerEpoch {
			old := previous.raw.Source
			if ruleauthority.IsCurrent(ruleauthority.Source{NativeEpoch: old.NativeEpoch, RuleRevision: old.RuleRevision, ProxyRevision: old.ProxyRevision}) {
				return nil, routing.ErrPersistentTargetRoute
			}
		}
		return nil, nil
	}
	// Defensive ownership copy and complete bounds check occur only at install.
	owned, err := routing.BuildPersistentTargetRouteCollection(*raw)
	if err != nil || owned.IdentitySHA256 != raw.IdentitySHA256 {
		return nil, routing.ErrPersistentTargetRoute
	}
	if previous != nil {
		if err := routing.ValidatePersistentTargetSuccessor(previous.raw, owned); err != nil {
			return nil, err
		}
	}
	deadline := routePlanSnapshotValidUntil(snapshot)
	if now <= 0 || deadline <= now {
		return nil, routing.ErrPersistentTargetRoute
	}
	next := &nativePersistentTargetCollection{raw: owned, byID: map[string]int{}, clock: new(atomic.Int64), deadline: steady.Add(time.Duration(min(deadline-now, routing.MaxPersistentTargetExecutionMS)) * time.Millisecond),
		owner: currentRouteAuthorityOwner.Load(), mapper: resolver.DefaultHostMapper}
	if previous != nil && previous.raw.Source.OwnerEpoch == ownerEpoch {
		next.clock = previous.clock
	}
	if !next.advanceClock(now) {
		return nil, routing.ErrPersistentTargetRoute
	}
	if len(owned.Entries) == 0 {
		return next, nil
	}
	next.capture = dnsCapture
	if next.capture == nil || next.capture.revoked.Load() || !dnsPublicationTokenPattern.MatchString(dnsSystemDNSPublicationToken) ||
		next.capture.source.OwnerEpoch != ownerEpoch || next.capture.source.ArtifactSHA256 != raw.Source.ArtifactSHA256 ||
		next.capture.source.AndroidNetworkGeneration != raw.Network.AndroidNetworkGeneration || next.capture.source.NetworkGeneration != raw.Network.Generation || next.capture.source.DNSEpoch != raw.Network.DNSEpoch {
		return nil, errRouteAuthorityReadStale
	}
	next.projection, err = captureRuleRepairProjection(raw.Source.Profile.ID, raw.Source.ConfigurationRevision, raw.Source.ArtifactSHA256)
	if err != nil {
		return nil, err
	}
	for _, execution := range owned.Entries {
		if execution.IssuedAtUnixMS > now || execution.ValidUntilUnixMS <= now || execution.ValidUntilUnixMS > deadline {
			return nil, routing.ErrPersistentTargetRoute
		}
		matcher, err := rulerepair.PreparePersistentExecution(next.projection.snapshot, execution)
		if err != nil {
			return nil, err
		}
		entry := nativePersistentTargetEntry{execution: execution, matcher: matcher, context: rulerepair.Context{SnapshotIdentity: next.projection.snapshot.Identity(), OwnerEpoch: raw.Source.OwnerEpoch,
			NetworkContextID: next.capture.source.NetworkContextID, DNSContextID: next.capture.source.DNSContextID}}
		next.byID[execution.RecordID] = len(next.entries)
		next.entries = append(next.entries, entry)
	}
	if !next.projection.native.Current() || !next.liveAtInstall(time.Now()) {
		return nil, errRouteAuthorityReadStale
	}
	return next, nil
}

func (c *nativePersistentTargetCollection) advanceClock(now int64) bool {
	if c == nil || now <= 0 {
		return false
	}
	for {
		floor := c.clock.Load()
		if now < floor {
			return false
		}
		if now == floor || c.clock.CompareAndSwap(floor, now) {
			return true
		}
	}
}

func (c *nativePersistentTargetCollection) liveAtInstall(now time.Time) bool {
	return c != nil && (len(c.raw.Entries) == 0 || now.Before(c.deadline)) && (c.capture == nil || !c.capture.revoked.Load())
}

func (c *nativePersistentTargetCollection) ownerCurrent() bool {
	if c == nil || c.owner == nil || currentRouteAuthorityOwner.Load() != c.owner || !state.mu.TryRLock() {
		return false
	}
	current := state.initialized && state.configLoaded && state.tun == c.owner.tun
	state.mu.RUnlock()
	return current
}

func (c *nativePersistentTargetCollection) current(now time.Time) bool {
	source := c.raw.Source
	return c.capture != nil && c.liveAtInstall(now) && c.ownerCurrent() && c.advanceClock(now.UnixMilli()) &&
		ruleauthority.IsCurrent(ruleauthority.Source{NativeEpoch: source.NativeEpoch, RuleRevision: source.RuleRevision, ProxyRevision: source.ProxyRevision})
}
