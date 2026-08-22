package mihomo

import (
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

type nativeTemporaryTargetRecordFence struct {
	revision uint64
	identity string
	deadline time.Time
}

// Immutable except the shared forward-only wall-clock floor. Prepared maps,
// deadlines and DNS capture identity are owned at install, never parsed at dial.
type nativeTemporaryTargetCollection struct {
	prepared    routing.PreparedTemporaryTargetRouteCollection
	identity    string
	deadline    time.Time
	records     map[string]nativeTemporaryTargetRecordFence
	clock       *atomic.Int64
	capture     *dnsCaptureState
	owner       *routeAuthorityOwner
	mapper      resolver.Enhancer
	authorities map[string]routing.TemporaryTargetRouteAuthority
}

type nativeTemporaryTargetHandle struct {
	execution routing.PreparedTemporaryTargetRouteExecution
	deadline  time.Time
}

// Guarded by routePlanSnapshotInstallMu. Clearing a snapshot does not forget
// its revocation epoch. Storage is bounded by the one current owner and 16
// active records; record revisions are allocated from Core's collection epoch.
var retainedTemporaryTargetFence *nativeTemporaryTargetCollection

func prepareNativeTemporaryTargetCollection(raw routing.TemporaryTargetRouteCollection, previous *nativeTemporaryTargetCollection,
	capture *dnsCaptureState, nowMS int64, steadyNow time.Time, snapshotDeadline int64) (*nativeTemporaryTargetCollection, error) {
	prepared, err := routing.PrepareTemporaryTargetRouteCollection(raw)
	if err != nil {
		return nil, err
	}
	if nowMS <= 0 || snapshotDeadline <= nowMS {
		return nil, routing.ErrTemporaryTargetRouteExpired
	}
	next := &nativeTemporaryTargetCollection{prepared: prepared, identity: raw.CatalogIdentitySHA256,
		deadline: steadyNow.Add(time.Duration(min(snapshotDeadline-nowMS, routing.MaxTemporaryTargetRouteLifetimeMS)) * time.Millisecond), records: make(map[string]nativeTemporaryTargetRecordFence), clock: new(atomic.Int64), capture: capture}
	next.clock.Store(nowMS)
	next.authorities = make(map[string]routing.TemporaryTargetRouteAuthority, len(raw.Entries))
	// A distinct native owner is a legitimate fresh incarnation. Under the
	// same owner, even network/catalog changes must preserve Core's epoch floor.
	if previous != nil && previous.prepared.Source().OwnerEpoch == raw.Source.OwnerEpoch {
		if raw.Epoch < previous.prepared.Epoch() || nowMS < previous.clock.Load() {
			return nil, routing.ErrTemporaryTargetRouteFence
		}
		next.clock = previous.clock
		if previous.prepared.Source() == raw.Source && previous.identity == raw.CatalogIdentitySHA256 && previous.prepared.Network() == raw.Network {
			if err := previous.prepared.ValidateSuccessor(prepared); err != nil {
				return nil, err
			}
		}
	} else {
		previous = nil
	}
	for _, entry := range raw.Entries {
		r := entry.Record
		binding := r.Authority.Rule
		key := catalogExecutionRowKey(binding.RuleSpace, binding.RuleIndex, binding.RuleFingerprint, routePlanPathTag(binding.OriginalPath))
		if previous, exists := next.authorities[key]; exists && previous != r.Authority {
			return nil, routing.ErrTemporaryTargetRouteFence
		}
		next.authorities[key] = r.Authority
		if r.Revision > raw.Epoch || nowMS < entry.IssuedAtUnixMS || nowMS >= entry.ValidUntilUnixMS || entry.ValidUntilUnixMS > snapshotDeadline {
			return nil, routing.ErrTemporaryTargetRouteExpired
		}
		fence := nativeTemporaryTargetRecordFence{revision: r.Revision, identity: r.IdentitySHA256, deadline: steadyNow.Add(time.Duration(r.ExpiresAtUnixMS-nowMS) * time.Millisecond)}
		if previous != nil {
			if old, exists := previous.records[r.RecordID]; exists {
				if old.revision != r.Revision || old.identity != r.IdentitySHA256 {
					return nil, routing.ErrTemporaryTargetRouteFence
				}
				if old.deadline.Before(fence.deadline) {
					fence.deadline = old.deadline
				}
			} else if r.Revision <= previous.prepared.Epoch() {
				// A removed immutable ID cannot reappear with a newer collection
				// label. New Core records always consume a fresh global revision.
				return nil, routing.ErrTemporaryTargetRouteFence
			}
		}
		if !steadyNow.Before(fence.deadline) {
			return nil, routing.ErrTemporaryTargetRouteExpired
		}
		next.records[r.RecordID] = fence
	}
	return next, nil
}

// Runs on the control lane with operations and the snapshot install mutex.
// An empty collection still carries revocations, including before DNS capture
// is ready; active records additionally require the actual physical DNS source.
func prepareInstalledTemporaryTargetCollection(snapshot routing.RoutePlanSnapshot, ownerEpoch string, nowMS int64, steadyNow time.Time) (*nativeTemporaryTargetCollection, error) {
	execution := snapshot.CatalogExecution
	var raw *routing.TemporaryTargetRouteCollection
	if execution != nil {
		raw = execution.TemporaryTargetRoutes
	}
	if raw == nil {
		if retainedTemporaryTargetFence != nil && retainedTemporaryTargetFence.prepared.Source().OwnerEpoch == ownerEpoch {
			// A real structural publication can legitimately switch away from
			// catalog optimization. Merely omitting the collection under the
			// same actual native source must not erase its revocation history.
			previous := retainedTemporaryTargetFence.prepared.Source()
			owner := currentRouteAuthorityOwner.Load()
			actual := ruleauthority.Read().Source()
			if owner == nil || !owner.currentLocked() || owner.OwnerEpoch != ownerEpoch || actual.NativeEpoch == 0 ||
				actual == (ruleauthority.Source{NativeEpoch: previous.NativeEpoch, RuleRevision: previous.RuleRevision, ProxyRevision: previous.ProxyRevision}) || !ruleauthority.IsCurrent(actual) {
				return nil, routing.ErrTemporaryTargetRouteFence
			}
		}
		return nil, nil
	}
	var capture *dnsCaptureState
	if len(raw.Entries) > 0 {
		capture = dnsCapture
		if capture == nil || capture.revoked.Load() || !dnsPublicationTokenPattern.MatchString(dnsSystemDNSPublicationToken) ||
			capture.source.OwnerEpoch != ownerEpoch || capture.source.ArtifactSHA256 != raw.Source.ArtifactSHA256 ||
			capture.source.AndroidNetworkGeneration != raw.Network.AndroidNetworkGeneration || capture.source.NetworkGeneration != raw.Network.Generation || capture.source.DNSEpoch != raw.Network.DNSEpoch {
			return nil, errRouteAuthorityReadStale
		}
		for _, entry := range raw.Entries {
			binding := entry.Record.Authority.Rule
			row, ok := tunnel.LookupRouteAuthorityBinding(tunnel.RouteResolution{AuthoritySource: ruleauthority.Source{NativeEpoch: raw.Source.NativeEpoch,
				RuleRevision: raw.Source.RuleRevision, ProxyRevision: raw.Source.ProxyRevision}, RuleSpace: binding.RuleSpace, RuleIndex: binding.RuleIndex,
				RuleIndexKnown: binding.RuleIndexKnown, RuleFingerprint: binding.RuleFingerprint, Kind: tunnel.RouteResolutionKind(binding.ResolutionKind), OriginalAdapter: routePlanPathTag(binding.OriginalPath)})
			if !ok || row.Disposition != "route" {
				return nil, routing.ErrTemporaryTargetRouteFence
			}
		}
	}
	prepared, err := prepareNativeTemporaryTargetCollection(*raw, retainedTemporaryTargetFence, capture, nowMS, steadyNow, routePlanSnapshotValidUntil(snapshot))
	if err != nil {
		return nil, err
	}
	prepared.owner, prepared.mapper = currentRouteAuthorityOwner.Load(), resolver.DefaultHostMapper
	return prepared, nil
}

func (c *nativeTemporaryTargetCollection) current(nowMS int64, steadyNow time.Time) bool {
	if c == nil || c.capture == nil || c.capture.revoked.Load() || !steadyNow.Before(c.deadline) {
		return false
	}
	return c.advanceClock(nowMS)
}

func (c *nativeTemporaryTargetCollection) liveAtInstall(steadyNow time.Time) bool {
	if !steadyNow.Before(c.deadline) || c.capture != nil && c.capture.revoked.Load() {
		return false
	}
	for _, record := range c.records {
		if !steadyNow.Before(record.deadline) {
			return false
		}
	}
	return true
}

func (c *nativeTemporaryTargetCollection) advanceClock(nowMS int64) bool {
	if nowMS <= 0 {
		return false
	}
	for {
		floor := c.clock.Load()
		if nowMS < floor {
			return false
		}
		if nowMS == floor || c.clock.CompareAndSwap(floor, nowMS) {
			return true
		}
	}
}

func (c *nativeTemporaryTargetCollection) selectRoute(input routing.TemporaryTargetRouteMatchInput, steadyNow time.Time) (nativeTemporaryTargetHandle, bool) {
	if !c.current(input.NowUnixMS, steadyNow) {
		return nativeTemporaryTargetHandle{}, false
	}
	execution, ok := c.prepared.Select(input)
	if !ok {
		return nativeTemporaryTargetHandle{}, false
	}
	deadline := steadyNow.Add(time.Duration(execution.ValidUntilUnixMS()-input.NowUnixMS) * time.Millisecond)
	if c.deadline.Before(deadline) {
		deadline = c.deadline
	}
	if record := c.records[execution.RecordID()]; record.deadline.Before(deadline) {
		deadline = record.deadline
	}
	return nativeTemporaryTargetHandle{execution: execution, deadline: deadline}, steadyNow.Before(deadline)
}

// Must be called against the CURRENT snapshot collection for each new attempt.
// Saved execution and record monotonic deadlines cannot be extended by refresh.
// Protocol/group unwrap and actual source checks remain the tunnel admission.
func (c *nativeTemporaryTargetCollection) allows(saved nativeTemporaryTargetHandle, input routing.TemporaryTargetRouteMatchInput, steadyNow time.Time) bool {
	if !c.current(input.NowUnixMS, steadyNow) || !steadyNow.Before(saved.deadline) || !c.prepared.Allows(saved.execution, input) {
		return false
	}
	record, ok := c.records[saved.execution.RecordID()]
	return ok && steadyNow.Before(record.deadline)
}
