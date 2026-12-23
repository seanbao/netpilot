package mihomo

import (
	"context"
	"encoding/json"
	"time"

	"github.com/metacubex/mihomo/tunnel"
)

type scopedEnhancementExecutionStatus struct {
	SchemaVersion            uint32 `json:"schema_version"`
	Installed                bool   `json:"installed"`
	Current                  bool   `json:"current"`
	ScopeCount               int    `json:"scope_count"`
	OwnerEpoch               string `json:"owner_epoch"`
	LoadedArtifactSHA256     string `json:"loaded_artifact_sha256"`
	ValidUntilUnixMS         int64  `json:"valid_until_unix_ms"`
	TCPOnly                  bool   `json:"tcp_only"`
	UDPEnabled               bool   `json:"udp_enabled"`
	UDPSniffBlocked          bool   `json:"udp_sniff_blocked"`
	NetworkContextID         string `json:"network_context_id"`
	AndroidNetworkGeneration uint64 `json:"android_network_generation"`
	NetworkGeneration        uint64 `json:"network_generation"`
	DNSEpoch                 uint64 `json:"dns_epoch"`
	RouteEpoch               uint64 `json:"route_epoch"`
	NativeEpoch              uint64 `json:"native_epoch"`
	RuleRevision             string `json:"rule_revision"`
	ProxyRevision            string `json:"proxy_revision"`
}

// Status is detached display/maintenance metadata. It cannot export/recreate
// a lease, select a route, renew a capture or grant consent. Current describes
// the retained Core/native/network/DNS context fence, not a promise that any
// particular flow or unsupported branch will execute. The actual occurrence
// and branch guards remain mandatory on every selected flow.
func ScopedEnhancementExecutionStatusJSON() (encoded string, err error) {
	defer func() {
		if recover() != nil {
			encoded, err = "", ErrScopedEnhancementUnavailable
		}
	}()
	status := scopedEnhancementExecutionStatus{SchemaVersion: 1}
	set := installedScopedEnhancements.Load()
	if set == nil || len(set.sessions) == 0 {
		return encodeScopedEnhancementExecutionStatus(status)
	}
	if len(set.sessions) > MaxScopedEnhancementCollectionSessions || set.sessions[0] == nil {
		return "", ErrScopedEnhancementUnavailable
	}
	first := set.sessions[0]
	status.Installed, status.ScopeCount = true, len(set.sessions)
	status.OwnerEpoch, status.LoadedArtifactSHA256 = first.facts.OwnerEpoch, first.facts.ArtifactSHA256
	status.ValidUntilUnixMS = first.binding.ValidUntilUnixMS
	status.NetworkContextID = first.context.Network.OpaqueID
	status.AndroidNetworkGeneration, status.NetworkGeneration = first.context.Network.AndroidNetworkGeneration, first.context.Network.Generation
	status.DNSEpoch, status.RouteEpoch = first.context.Network.DNSEpoch, first.context.Network.RouteEpoch
	status.NativeEpoch, status.RuleRevision, status.ProxyRevision = first.facts.Source.NativeEpoch, first.facts.Source.RuleRevision, first.facts.Source.ProxyRevision
	for _, session := range set.sessions {
		if session == nil || session.native != first.native || session.dns != first.dns || session.owner != first.owner ||
			session.facts.Source != first.facts.Source || session.context.Network != first.context.Network {
			return "", ErrScopedEnhancementUnavailable
		}
		if session.binding.ValidUntilUnixMS < status.ValidUntilUnixMS {
			status.ValidUntilUnixMS = session.binding.ValidUntilUnixMS
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if set.collection != nil {
		status.Current = validateScopedEnhancementCollection(ctx, set.collection) == nil
	} else {
		status.Current = true
		for _, session := range set.sessions {
			if ctx.Err() != nil || !session.Current() {
				status.Current = false
				break
			}
		}
	}
	if ctx.Err() != nil {
		status.Current = false
	}
	if installedScopedEnhancements.Load() != set {
		return "", ErrScopedEnhancementCollectionConflict
	}
	if status.Current {
		for _, session := range set.sessions {
			if !session.hasScopedUDPLane() {
				continue
			}
			host := ""
			if session.facts.Target.Kind == "domain" {
				host = session.facts.Target.Value
			}
			available := tunnel.RouteScopedUDPAssociationLaneAvailable(host)
			// A rule scope can admit known targets even when its pure-IP
			// traffic still requires the native sniffer.
			status.UDPEnabled = status.UDPEnabled || available || session.facts.ScopeKind != "target"
			status.UDPSniffBlocked = status.UDPSniffBlocked || !available
		}
	}
	return encodeScopedEnhancementExecutionStatus(status)
}

func encodeScopedEnhancementExecutionStatus(status scopedEnhancementExecutionStatus) (string, error) {
	status.TCPOnly = !status.UDPEnabled
	value, err := json.Marshal(status)
	return string(value), err
}

// The normal renewal worker runs first. If it lost its one opportunity,
// leave the host half a second to re-read the actual installed owner before
// even the next full setup no longer fits. This is not an extended lease.
const ScopedSetupReviewLead = ScopedSetupWindow + 500*time.Millisecond

// Only exact installed metadata can move the host's maintenance wake. The
// second result is optional and must never be used for custody, execution or
// the lifetime of a presentation. No Current, graph read or renewal here.
func scopedEnhancementMaintenance(current *installedRoutePlanSnapshotState, deadline int64) (int64, int64) {
	set := installedScopedEnhancements.Load()
	if current == nil || current.catalog == nil || current.snapshot.CatalogExecution == nil || set == nil || set.collection == nil ||
		set.collection.set != set || !set.collection.installed.Load() || set.collection.retired.Load() ||
		len(set.sessions) == 0 || len(set.sessions) > MaxScopedEnhancementCollectionSessions || set.sessions[0] == nil {
		return deadline, 0
	}
	p, first, snapshot := set.collection, set.sessions[0], current.snapshot
	binding, network, execution := p.binding, first.context.Network, snapshot.CatalogExecution
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || owner != first.owner || owner.OwnerEpoch != binding.Publication.OwnerEpoch ||
		owner.ArtifactSHA256 != binding.Publication.ArtifactSHA256 || current.ownerEpoch != binding.Publication.OwnerEpoch ||
		snapshot.ProfileIdentity != first.context.Profile || snapshot.ProfileIdentity.ID != binding.ProfileID ||
		snapshot.ProfileIdentity.ContentSHA256 != binding.ProfileContentSHA256 || snapshot.GraphGeneration != first.context.Generation ||
		execution.CatalogIdentitySHA256 != binding.CatalogIdentitySHA256 || execution.Source.OwnerEpoch != binding.Publication.OwnerEpoch ||
		execution.Source.ArtifactSHA256 != binding.Publication.ArtifactSHA256 || execution.Source.NativeEpoch != binding.Publication.NativeEpoch ||
		execution.Source.RuleRevision != binding.Publication.RuleRevision || execution.Source.ProxyRevision != binding.Publication.ProxyRevision ||
		current.catalog.source != first.facts.Source || snapshot.NetworkContextID != network.OpaqueID ||
		snapshot.AndroidNetworkGeneration != network.AndroidNetworkGeneration || snapshot.NetworkGeneration != network.Generation ||
		snapshot.DNSEpoch != network.DNSEpoch || snapshot.PolicySHA256 != network.PolicySHA256 {
		return deadline, 0
	}
	// RouteEpoch has no separate snapshot scalar; the exact canonical
	// network:<hash> identity already commits it along with observed context.
	if p.deadline <= 0 || p.deadline > deadline {
		return deadline, 0
	}
	// A shorter user grant or plan cannot be repaired by a new inspection.
	// Never arm a repeated early wake on such a non-advancing boundary.
	if first.native != nil && first.native.header.ValidUntilUnixMS == p.deadline &&
		p.deadline > ScopedSetupReviewLead.Milliseconds() {
		return p.deadline, p.deadline - ScopedSetupReviewLead.Milliseconds()
	}
	return p.deadline, 0
}
