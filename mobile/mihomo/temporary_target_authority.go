package mihomo

import (
	"encoding/json"
	"errors"
	"net/netip"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

// This is an in-process read/CAS transport, not a UI-supplied authority. The
// matching Core adapter deliberately lives outside the native engine package.
type temporaryTargetAuthorityWire struct {
	OwnerEpoch                string                        `json:"owner_epoch"`
	ArtifactSHA256            string                        `json:"artifact_sha256"`
	NativeEpoch               uint64                        `json:"native_epoch"`
	RuleRevision              string                        `json:"rule_revision"`
	ProxyRevision             string                        `json:"proxy_revision"`
	SnapshotIdentitySHA256    string                        `json:"snapshot_identity_sha256"`
	SnapshotGeneration        uint64                        `json:"snapshot_generation"`
	DNSRuntimeToken           string                        `json:"dns_runtime_token"`
	SystemDNSPublicationToken string                        `json:"system_dns_publication_token"`
	DNSCapture                resolver.DNSObservationSource `json:"dns_capture"`
}

func temporaryTargetAuthorityLocked(now int64) (temporaryTargetAuthorityWire, error) {
	var zero temporaryTargetAuthorityWire
	installed := installedRoutePlanSnapshot.Load()
	owner := currentRouteAuthorityOwner.Load()
	if installed == nil || installed.catalog == nil || owner == nil || !owner.currentLocked() ||
		owner.OwnerEpoch != installed.ownerEpoch || dnsCapture == nil || dnsCapture.revoked.Load() ||
		!dnsPublicationTokenPattern.MatchString(dnsSystemDNSPublicationToken) ||
		!resolver.ValidDNSObservationSource(dnsCapture.source) ||
		dnsCapture.source.OwnerEpoch != owner.OwnerEpoch || dnsCapture.source.ArtifactSHA256 != owner.ArtifactSHA256 {
		return zero, errRouteAuthorityReadStale
	}
	snapshot := installed.snapshot
	execution := snapshot.CatalogExecution
	if execution == nil || execution.EnforcementMode != routing.RouteEnforcementEnforce ||
		routePlanSnapshotValidUntil(snapshot) <= now ||
		execution.Source.OwnerEpoch != owner.OwnerEpoch || execution.Source.ArtifactSHA256 != owner.ArtifactSHA256 ||
		dnsCapture.source.AndroidNetworkGeneration != snapshot.AndroidNetworkGeneration ||
		dnsCapture.source.NetworkGeneration != snapshot.NetworkGeneration || dnsCapture.source.DNSEpoch != snapshot.DNSEpoch {
		return zero, errRouteAuthorityReadStale
	}
	catalog, err := tunnel.CurrentRouteAuthorityCatalog()
	if err != nil || catalog.Source() != installed.catalog.source || !catalog.Current() {
		return zero, errRouteAuthorityReadStale
	}
	return temporaryTargetAuthorityWire{OwnerEpoch: owner.OwnerEpoch, ArtifactSHA256: owner.ArtifactSHA256,
		NativeEpoch: installed.catalog.source.NativeEpoch, RuleRevision: installed.catalog.source.RuleRevision, ProxyRevision: installed.catalog.source.ProxyRevision,
		SnapshotIdentitySHA256: snapshot.ContentSHA256, SnapshotGeneration: snapshot.Generation, DNSRuntimeToken: dnsRuntimeToken,
		SystemDNSPublicationToken: dnsSystemDNSPublicationToken, DNSCapture: dnsCapture.source}, nil
}

// RuntimeTemporaryTargetRouteAuthorityJSON reads the actual installed routing
// snapshot and DNS publication under the native lifecycle lock. It performs no
// catalog capture, DNS exchange, probe, configuration change or route install.
func RuntimeTemporaryTargetRouteAuthorityJSON() (string, error) {
	operations.Lock()
	defer operations.Unlock()
	current, err := temporaryTargetAuthorityLocked(time.Now().UnixMilli())
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(current)
	return string(encoded), err
}

// ValidateRuntimeTemporaryTargetRouteAuthorityJSON compares a prior read with
// live native state. A nonempty destination additionally checks the configured
// fake-IP pool (which need not use 198.18/16). It never looks up a host or turns
// this historical destination into a new DNS or verification lease.
func ValidateRuntimeTemporaryTargetRouteAuthorityJSON(expected, destination string) error {
	if len(expected) == 0 || len(expected) > 4096 || len(destination) > 64 {
		return errRouteAuthorityReadStale
	}
	operations.Lock()
	defer operations.Unlock()
	current, err := temporaryTargetAuthorityLocked(time.Now().UnixMilli())
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(current)
	if err != nil || string(encoded) != expected {
		return errRouteAuthorityReadStale
	}
	if destination != "" {
		ip, err := netip.ParseAddr(destination)
		if err != nil || ip.Zone() != "" || resolver.IsFakeIP(ip.Unmap()) {
			return errors.New("temporary target destination is invalid or synthetic")
		}
	}
	// Provider publications may advance outside operations; recheck after the
	// classifier as well, without replacing the source or retrying the read.
	after, err := temporaryTargetAuthorityLocked(time.Now().UnixMilli())
	if err != nil || after != current {
		return errRouteAuthorityReadStale
	}
	return nil
}
