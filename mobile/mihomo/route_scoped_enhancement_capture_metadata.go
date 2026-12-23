package mihomo

import (
	"encoding/json"
	"time"
)

// Only source identities retained by the installed native cohort are projected.
// No runtime token, native objects, paths, permission or execution handle leaves
// this trusted in-process diagnostic boundary.
type scopedEnhancementCaptureMetadata struct {
	SchemaVersion            uint32 `json:"schema_version"`
	ScopeCount               int    `json:"scope_count"`
	CatalogCaptureID         string `json:"catalog_capture_id"`
	CaptureID                string `json:"capture_id"`
	IssuedAtUnixMS           int64  `json:"issued_at_unix_ms"`
	ValidUntilUnixMS         int64  `json:"valid_until_unix_ms"`
	CollectionRevision       string `json:"collection_revision"`
	CatalogIdentitySHA256    string `json:"catalog_identity_sha256"`
	OwnerEpoch               string `json:"owner_epoch"`
	ArtifactSHA256           string `json:"artifact_sha256"`
	NativeEpoch              uint64 `json:"native_epoch"`
	RuleRevision             string `json:"rule_revision"`
	ProxyRevision            string `json:"proxy_revision"`
	NetworkContextID         string `json:"network_context_id"`
	AndroidNetworkGeneration uint64 `json:"android_network_generation"`
	NetworkGeneration        uint64 `json:"network_generation"`
	DNSEpoch                 uint64 `json:"dns_epoch"`
	RouteEpoch               uint64 `json:"route_epoch"`
	DNSNetworkContextID      string `json:"dns_network_context_id"`
	DNSContextID             string `json:"dns_context_id"`
}

// ScopedEnhancementCaptureMetadataJSON observes the exact installed collection's
// retained native source. It never creates a capture, permit, socket or lease,
// checks Core authority, advances a clock floor or retires a stale object.
// These ephemeral IDs are metadata, not execution permission. The trusted Host
// must still verify its own network and use normal Core grant/source/CAS checks
// when refreshing execution. This is not a public control.v1 or Flutter action.
func ScopedEnhancementCaptureMetadataJSON() (encoded string, err error) {
	defer func() {
		if recover() != nil {
			encoded, err = "", ErrScopedEnhancementUnavailable
		}
	}()
	if !scopedEnhancementInstallMu.TryLock() {
		return "", ErrScopedEnhancementUnavailable
	}
	defer scopedEnhancementInstallMu.Unlock()
	if !operations.TryRLock() {
		return "", ErrScopedEnhancementUnavailable
	}
	defer operations.RUnlock()
	if !state.mu.TryRLock() {
		return "", ErrScopedEnhancementUnavailable
	}
	defer state.mu.RUnlock()
	set := installedScopedEnhancements.Load()
	metadata, ok := scopedEnhancementCaptureMetadataLocked(set, time.Now())
	if !ok {
		return "", ErrScopedEnhancementUnavailable
	}
	value, err := json.Marshal(metadata)
	if err != nil {
		return "", err
	}
	// A deadline/source publication can change independently of the locks.
	// Recheck the same original frame without updating any currentness state.
	if _, ok := scopedEnhancementCaptureMetadataLocked(set, time.Now()); !ok || installedScopedEnhancements.Load() != set {
		return "", ErrScopedEnhancementUnavailable
	}
	return string(value), nil
}

// Caller owns the install, operations and state read locks. All called native
// Current methods below are pure source-token loads; no Core/session Current
// or native read-session currentLocked/validator is used.
func scopedEnhancementCaptureMetadataLocked(set *installedScopedEnhancementSet, now time.Time) (scopedEnhancementCaptureMetadata, bool) {
	var zero scopedEnhancementCaptureMetadata
	if set == nil || set.collection == nil || len(set.sessions) == 0 || len(set.sessions) > MaxScopedEnhancementCollectionSessions || set.sessions[0] == nil {
		return zero, false
	}
	p, first := set.collection, set.sessions[0]
	native, catalog, owner, dns := currentRouteNativeInspection, currentRouteAuthorityRead, currentRouteAuthorityOwner.Load(), dnsCapture
	if p.core == nil || p.set != set || !p.installed.Load() || p.retired.Load() || p.expired.Load() ||
		native == nil || catalog == nil || owner == nil || dns == nil || native.inspection == nil || catalog.catalog == nil ||
		native != first.native || catalog != native.catalog || owner != first.owner || owner != native.owner || dns != first.dns ||
		native.revoked.Load() || dns.revoked.Load() || !state.initialized || !state.configLoaded || state.tun == nil || state.tun != owner.tun || state.tun != catalog.tun {
		return zero, false
	}
	b, h, network := p.binding, native.header, first.context.Network
	if b.CaptureID != h.CaptureID || b.CatalogCaptureID != h.CatalogCaptureID || catalog.header.CaptureID != h.CatalogCaptureID ||
		!dnsPublicationTokenPattern.MatchString(h.CaptureID) || !dnsPublicationTokenPattern.MatchString(h.CatalogCaptureID) ||
		h.Mode != "rule" || catalog.header.Mode != "rule" || h.Source != first.facts.Source || h.Source != catalog.header.Source ||
		h.Source != native.inspection.Source() || h.Source != catalog.catalog.Source() || !native.inspection.Current() || !catalog.catalog.Current() ||
		h.OwnerEpoch != b.Publication.OwnerEpoch || h.LoadedArtifactSHA256 != b.Publication.ArtifactSHA256 ||
		h.Source.NativeEpoch != b.Publication.NativeEpoch || h.Source.RuleRevision != b.Publication.RuleRevision || h.Source.ProxyRevision != b.Publication.ProxyRevision ||
		owner.OwnerEpoch != h.OwnerEpoch || owner.ArtifactSHA256 != h.LoadedArtifactSHA256 || first.facts.OwnerEpoch != h.OwnerEpoch || first.facts.ArtifactSHA256 != h.LoadedArtifactSHA256 ||
		owner.RuntimeToken == "" || owner.RuntimeToken != dnsRuntimeToken || owner.RuntimeToken != h.NativeRuntimeToken || owner.RuntimeToken != catalog.header.NativeRuntimeToken ||
		owner.ArtifactSHA256 != dnsLoadedArtifactSHA256 || owner.ArtifactSHA256 != catalog.header.LoadedArtifactSHA256 ||
		dns.source.OwnerEpoch != owner.OwnerEpoch || dns.source.ArtifactSHA256 != owner.ArtifactSHA256 || dns.source.CaptureID == "" ||
		dns.source.NetworkContextID != first.dnsNetworkContextID || dns.source.DNSContextID != first.dnsContextID || first.dnsNetworkContextID == "" || first.dnsContextID == "" ||
		dns.source.AndroidNetworkGeneration != network.AndroidNetworkGeneration || dns.source.NetworkGeneration != network.Generation || dns.source.DNSEpoch != network.DNSEpoch ||
		first.context.Profile.ID != b.ProfileID || first.context.Profile.ContentSHA256 != b.ProfileContentSHA256 || network.ProfileContentSHA256 != b.ProfileContentSHA256 ||
		b.CollectionRevision == "" || b.CatalogIdentitySHA256 == "" || network.OpaqueID == "" ||
		h.IssuedAtUnixMS <= 0 || h.IssuedAtUnixMS != native.created.UnixMilli() || h.ValidUntilUnixMS != native.deadline.UnixMilli() ||
		native.deadline.Sub(native.created) != routeNativeInspectionReadLifetime || now.Before(native.created) || !now.Before(native.deadline) ||
		now.UnixMilli() < h.IssuedAtUnixMS || now.UnixMilli() >= h.ValidUntilUnixMS || b.IssuedAtUnixMS != h.IssuedAtUnixMS ||
		p.deadline != b.ValidUntilUnixMS || p.deadline <= b.IssuedAtUnixMS || p.deadline > h.ValidUntilUnixMS || now.UnixMilli() >= p.deadline {
		return zero, false
	}
	for _, session := range set.sessions {
		if session == nil || session.lease == nil || session.collection != p.core || session.installation != p || session.retired.Load() ||
			session.native != native || session.owner != owner || session.dns != dns || session.facts.Source != h.Source || session.context.Network != network ||
			session.dnsNetworkContextID != first.dnsNetworkContextID || session.dnsContextID != first.dnsContextID ||
			session.binding.ProfileID != b.ProfileID || session.binding.ProfileContentSHA256 != b.ProfileContentSHA256 || session.binding.ConfigurationRevision != b.ConfigurationRevision ||
			session.binding.CatalogIdentitySHA256 != b.CatalogIdentitySHA256 || session.binding.CollectionRevision != b.CollectionRevision || session.binding.Publication != b.Publication ||
			session.binding.CaptureID != b.CaptureID || session.binding.CatalogCaptureID != b.CatalogCaptureID || session.binding.IssuedAtUnixMS != b.IssuedAtUnixMS ||
			session.binding.ValidUntilUnixMS < p.deadline || session.binding.ValidUntilUnixMS > h.ValidUntilUnixMS ||
			session.facts.OwnerEpoch != h.OwnerEpoch || session.facts.ArtifactSHA256 != h.LoadedArtifactSHA256 ||
			now.Before(session.created) || !now.Before(session.deadline) || now.UnixMilli() < session.created.UnixMilli() ||
			now.UnixMilli() >= session.binding.ValidUntilUnixMS || now.UnixMilli() < session.lastUnixMS.Load() {
			return zero, false
		}
	}
	return scopedEnhancementCaptureMetadata{
		SchemaVersion: 1, ScopeCount: len(set.sessions), CatalogCaptureID: b.CatalogCaptureID, CaptureID: b.CaptureID,
		IssuedAtUnixMS: b.IssuedAtUnixMS, ValidUntilUnixMS: p.deadline, CollectionRevision: b.CollectionRevision, CatalogIdentitySHA256: b.CatalogIdentitySHA256,
		OwnerEpoch: h.OwnerEpoch, ArtifactSHA256: h.LoadedArtifactSHA256, NativeEpoch: h.Source.NativeEpoch, RuleRevision: h.Source.RuleRevision, ProxyRevision: h.Source.ProxyRevision,
		NetworkContextID: network.OpaqueID, AndroidNetworkGeneration: network.AndroidNetworkGeneration, NetworkGeneration: network.Generation, DNSEpoch: network.DNSEpoch, RouteEpoch: network.RouteEpoch,
		DNSNetworkContextID: first.dnsNetworkContextID, DNSContextID: first.dnsContextID,
	}, true
}
